// @ts-check

import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import { readSDKContract } from "./generate_sdk_contract.mjs";
import { goModels, nodeModels } from "./generate_typed_sdk.mjs";

test("generate operation requests, results, and schema variants for every server SDK", async () => {
  const profile = await readSDKContract();
  const go = goModels(profile);
  const python = await readFile(new URL("../python/llm_proxy_client/models.py", import.meta.url), "utf8");
  const node = nodeModels(profile);
  for (const operationId of Object.keys(profile.operations)) {
    const name = operationId[0].toUpperCase() + operationId.slice(1);
    assert.match(go, new RegExp(`Typed${name} =`));
    assert.match(python, new RegExp(`class ${name}Input\\(`));
    assert.match(node, new RegExp(`\\b${operationId}: *\\{`));
  }
  for (const variant of profile.mediaVariants) {
    assert.match(go, new RegExp(`func NewMediaOperationRequestFrom${variant}\\(`));
    assert.match(python, new RegExp(`\\b${variant}\\b`));
    assert.match(node, new RegExp(`\\b${variant}\\b`));
  }
  assert.match(go, /WebSearch\s+Field\[bool\]/);
  assert.match(python, /web_search: NotRequired\[bool\]/);
  assert.match(node, /"web_search"\?: boolean/);
  assert.match(node, /"text\/event-stream".*BufferedEventStream/);
  assert.match(node, /"application\/json".*StructuredRequestStatus/);
});

test("asset download results expose binary data even for application/json", async () => {
  const profile = await readSDKContract();
  const upload = profile.operations.uploadTenantAsset.request?.content["application/json"];
  const download = profile.operations.downloadTenantAsset.responses["200"].content["application/json"];
  assert.deepEqual(download, { type: "string", format: "binary" });
  assert.deepEqual(upload, download);
  assert.match(goModels(profile), /type DownloadTenantAssetResult = TypedResult\[NoBody, NoBody\]/);
  const python = await readFile(new URL("../python/llm_proxy_client/models.py", import.meta.url), "utf8");
  assert.match(python, /DownloadTenantAssetResult: TypeAlias = "bytes"/);
  assert.match(nodeModels(profile), /downloadTenantAsset: \{\s+input: .*?\s+outcome: .*?"application\/json"; value: Uint8Array/);
});
