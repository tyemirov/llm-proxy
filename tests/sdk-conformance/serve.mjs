// @ts-check

import { readFile } from "node:fs/promises";
import { readSDKContract } from "../../scripts/generate_sdk_contract.mjs";
import { startConformanceServer } from "./harness.mjs";

const options = new Map();
for (let index = 2; index < process.argv.length; index += 2) {
  const key = process.argv[index];
  const value = process.argv[index + 1];
  if (!["--mode", "--host", "--port", "--fixtures", "--coverage"].includes(key) || value === undefined) throw new Error(`invalid conformance argument ${key}`);
  options.set(key, value);
}
const mode = options.get("--mode") ?? "tenant";
if (mode !== "tenant" && mode !== "application") throw new Error(`invalid conformance mode ${mode}`);
const coverage = options.get("--coverage") ?? "complete";
if (coverage !== "seed" && coverage !== "complete") throw new Error(`invalid conformance coverage ${coverage}`);
const profile = await readSDKContract();
const fixtures = JSON.parse(await readFile(options.get("--fixtures") ?? new URL("./fixtures.json", import.meta.url), "utf8"));
const server = await startConformanceServer(profile, fixtures, { mode, host: options.get("--host") ?? "127.0.0.1", port: Number(options.get("--port") ?? "0"), complete: coverage === "complete" });
process.stdout.write(`${JSON.stringify({ origin: server.origin, manifest: `${server.origin}/__sdk_conformance__/manifest` })}\n`);
for (const signal of ["SIGINT", "SIGTERM"]) process.once(signal, async () => { await server.close(); });
