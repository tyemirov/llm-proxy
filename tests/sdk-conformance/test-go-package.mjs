// @ts-check

import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { copyFile, mkdir, mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { readSDKContract } from "../../scripts/generate_sdk_contract.mjs";
import { startConformanceServer } from "./harness.mjs";

const root = fileURLToPath(new URL("../../", import.meta.url));
const temporary = await mkdtemp(join(tmpdir(), "llm-proxy-go-consumer-"));
const moduleName = "github.com/tyemirov/llm-proxy";

/** @param {string} command @param {string[]} args @param {string} cwd @param {NodeJS.ProcessEnv} [environment] */
async function execute(command, args, cwd, environment = process.env) {
  const child = spawn(command, args, { cwd, env: environment, stdio: ["ignore", "pipe", "pipe"] });
  let output = "";
  for (const stream of [child.stdout, child.stderr]) stream.on("data", (chunk) => { output += chunk; });
  const code = await new Promise((resolve, reject) => { child.on("error", reject); child.on("close", resolve); });
  assert.equal(code, 0, `${command} ${args.join(" ")}\n${output}`);
  return output;
}

let server;
try {
  const snapshot = join(temporary, "snapshot");
  const sourceFiles = ["go.mod", "go.sum", "examples/sdk-parity/goapp/service.go"];
  for (const directory of ["internal/clientretry", "pkg/llmproxyclient", "pkg/llmproxycontract", "pkg/llmproxysdk"]) {
    const files = await readdir(join(root, directory));
    sourceFiles.push(...files.filter((name) => (name.endsWith(".go") && !name.endsWith("_test.go")) || name === "profile.json").map((name) => `${directory}/${name}`));
  }
  const digest = createHash("sha256");
  for (const file of sourceFiles.sort()) {
    const bytes = await readFile(join(root, file));
    digest.update(file).update(bytes);
    const target = join(snapshot, file);
    await mkdir(dirname(target), { recursive: true });
    await writeFile(target, bytes);
  }
  const version = `v1.0.0-sdk.${digest.digest("hex").slice(0, 16)}`;
  const moduleProxy = join(temporary, "proxy");
  const publication = join(moduleProxy, moduleName, "@v");
  await mkdir(publication, { recursive: true });
  await copyFile(join(snapshot, "go.mod"), join(publication, `${version}.mod`));
  await writeFile(join(publication, `${version}.info`), JSON.stringify({ Version: version, Time: "2026-12-03T00:00:00Z" }));
  await writeFile(join(publication, "list"), version + "\n");
  await execute("python3", ["-c", [
    "import pathlib, sys, zipfile",
    "root = pathlib.Path(sys.argv[1])",
    "with zipfile.ZipFile(sys.argv[2], 'w', compression=zipfile.ZIP_DEFLATED) as archive:",
    "    for file in sorted(root.rglob('*')):",
    "        if file.is_file():",
    "            archive.write(file, sys.argv[3] + '/' + file.relative_to(root).as_posix())",
  ].join("\n"), snapshot, join(publication, `${version}.zip`), `${moduleName}@${version}`], temporary);

  const consumer = join(temporary, "consumer");
  await mkdir(consumer);
  const goVersion = /\ngo ([^\n]+)/.exec(await readFile(join(root, "go.mod"), "utf8"))?.[1];
  assert.ok(goVersion, "repository module has no Go version");
  await writeFile(join(consumer, "go.mod"), `module sdk-conformance-consumer\n\ngo ${goVersion}\n\nrequire ${moduleName} ${version}\n`);
  await copyFile(new URL("./go-consumer.go.txt", import.meta.url), join(consumer, "main.go"));
  const referenceTest = await readFile(join(root, "examples/sdk-parity/goapp/service_test.go"), "utf8");
  await writeFile(join(consumer, "reference_test.go"), referenceTest.replace("package goapp_test", "package main_test"));
  const environment = {
    ...process.env,
    GOPROXY: `${pathToFileURL(moduleProxy).href},https://proxy.golang.org`,
    // Go reads an empty value from the user configuration, so "none" selects the prepared proxy.
    GONOPROXY: "none",
    GONOSUMDB: moduleName,
    GOWORK: "off",
    GOFLAGS: "-mod=mod",
  };
  const installed = JSON.parse(await execute("go", ["mod", "download", "-json", `${moduleName}@${version}`], consumer, environment));
  assert.equal(installed.Version, version);
  assert.ok(installed.Zip && installed.Dir, "module was not installed from the prepared archive");
  assert.equal(installed.Replace, undefined);
  await execute("go", ["test", ".", "-run", "^TestGoSDKReferenceHonorsHostConfiguration$", "-count=1"], consumer, environment);
  const profile = await readSDKContract();
  const fixtures = JSON.parse(await readFile(new URL("./fixtures.json", import.meta.url), "utf8"));
  server = await startConformanceServer(profile, fixtures, { complete: true });
  const report = JSON.parse(await execute("go", ["run", ".", server.origin], consumer, environment));
  assert.equal(report.cases.length, fixtures.cases.length);
  assert.equal(report.sha256, profile.sha256);
  server.report();
  process.stdout.write(`Go module archive consumer passed ${report.cases.length} typed cases and ${report.recovery.length} recovery scenarios at ${version}.\n`);
} finally {
  if (server) await server.close();
  await rm(temporary, { recursive: true, force: true });
}
