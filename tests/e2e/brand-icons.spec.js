// @ts-check

import { expect, test } from "@playwright/test";
import { execFile } from "node:child_process";
import { cp, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { promisify } from "node:util";
import { fileURLToPath } from "node:url";
import { load, dump } from "js-yaml";
import { readBrandIconManifest } from "../../scripts/brand_icon_validation.mjs";

const executeFile = promisify(execFile);
const root = fileURLToPath(new URL("../..", import.meta.url));
const brandIconManifest = await readBrandIconManifest(path.join(root, "site"));

test("brand icons build validates the complete private catalog", async () => {
  const catalog = load(await readFile(path.join(root, "configs/providers.yml"), "utf8"));
  const result = await executeFile("node", ["scripts/validate_brand_icons.mjs"], { cwd: root });
  expect(result.stdout).toContain(`${catalog.providers.length} providers, ${catalog.families.length} families, ${Object.keys(brandIconManifest.assets).length} SVGs`);
});

for (const scenario of ["unknown provider", "unknown family", "obsolete mapping", "missing asset", "changed asset", "invalid reference", "invalid path"]) {
  test(`brand icons build rejects ${scenario}`, async () => {
    const directory = await mkdtemp(path.join(tmpdir(), "llm-proxy-brands-"));
    try {
      const catalog = load(await readFile(path.join(root, "configs/providers.yml"), "utf8"));
      const manifest = structuredClone(brandIconManifest);
      const [assetID, asset] = Object.entries(manifest.assets)[0];
      const family = catalog.families[0].id;
      const assets = path.join(directory, "assets");
      await cp(path.join(root, "site/assets/llm-proxy/img/brands"), assets, { recursive: true });
      let message = "";
      switch (scenario) {
        case "unknown provider":
          catalog.providers.push({ id: "new-provider" });
          message = "brand_icon_catalog_mismatch: providers";
          break;
        case "unknown family":
          catalog.families.push({ id: "new-family" });
          message = "brand_icon_catalog_mismatch: families";
          break;
        case "obsolete mapping":
          manifest.providers.obsolete = assetID;
          message = "brand_icon_catalog_mismatch: providers";
          break;
        case "missing asset":
          await rm(path.join(assets, asset.file));
          message = asset.file;
          break;
        case "changed asset":
          await writeFile(path.join(assets, asset.file), "<svg></svg>");
          message = `brand_icon_asset_digest_mismatch: ${assetID}`;
          break;
        case "invalid reference":
          manifest.families[family] = "missing";
          message = `brand_icon_asset_reference_invalid: families=${family}`;
          break;
        case "invalid path":
          asset.file = `../${asset.file}`;
          message = `brand_icon_asset_metadata_invalid: ${assetID}`;
          break;
      }
      const catalogPath = path.join(directory, "providers.yml");
      const manifestPath = path.join(directory, "manifest.json");
      await writeFile(catalogPath, dump(catalog));
      await writeFile(manifestPath, JSON.stringify(manifest));
      await expect(executeFile("node", ["scripts/validate_brand_icons.mjs", "--catalog", catalogPath, "--assets", assets, "--manifest", manifestPath], { cwd: root })).rejects.toThrow(message);
    } finally {
      await rm(directory, { recursive: true, force: true });
    }
  });
}
