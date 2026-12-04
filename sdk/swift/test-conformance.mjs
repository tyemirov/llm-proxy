// @ts-check
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { cp, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { readSDKContract } from "../../scripts/generate_sdk_contract.mjs";
import { recoveryFixtures } from "../../tests/sdk-conformance/recovery-fixtures.mjs";
import { startConformanceServer, validateFixtures } from "../../tests/sdk-conformance/harness.mjs";

const root=fileURLToPath(new URL("../../",import.meta.url));
const temporary=await mkdtemp(join(tmpdir(),"llm-proxy-swift-consumer-"));
const simulator=process.argv.includes("--ios");
/** @param {string} command @param {string[]} args @param {string} cwd */
async function execute(command,args,cwd) {
  const child=spawn(command,args,{cwd,stdio:["ignore","pipe","pipe"]});
  let output="";
  for (const stream of [child.stdout,child.stderr]) stream.on("data",(chunk)=>{output+=chunk;});
  const code=await new Promise((resolve,reject)=>{child.on("error",reject);child.on("close",resolve);});
  if (code !== 0) {
    const diagnostics=output.split("\n").filter((line)=>/error:|failed|failure|threw|TEST FAILED/i.test(line));
    throw new Error(`${command} ${args.join(" ")}\n${(diagnostics.length?diagnostics.slice(-24):output.split("\n").slice(-32)).join("\n")}`);
  }
  return output;
}
let server;
let simulatorID;
let qualificationRuntime="macOS";
try {
  const profile=await readSDKContract();
  const fixtures=JSON.parse(await readFile(join(root,"tests/sdk-conformance/fixtures.json"),"utf8"));
  validateFixtures(profile,fixtures,{operations:Object.keys(profile.operations),variants:profile.mediaVariants});
  const artifact=join(temporary,"package");
  await mkdir(artifact);
  await cp(join(root,"Package.swift"),join(artifact,"Package.swift"));
  await cp(join(root,"sdk/swift/Sources"),join(artifact,"sdk/swift/Sources"),{recursive:true});
  await cp(join(root,"sdk/swift/Tests"),join(artifact,"sdk/swift/Tests"),{recursive:true});
  const consumer=join(temporary,"consumer");
  await mkdir(join(consumer,"Sources/SDKConsumer"),{recursive:true});
  await mkdir(join(consumer,"Tests/SDKConsumerTests/Resources"),{recursive:true});
  await writeFile(join(consumer,"Package.swift"),[
    "// swift-tools-version: 6.0",
    "import PackageDescription",
    "let package = Package(name: \"SDKConsumer\", platforms: [.iOS(.v16), .macOS(.v13)],",
    "products: [.library(name: \"SDKConsumer\", targets: [\"SDKConsumer\"])],",
    `dependencies: [.package(path: ${JSON.stringify(artifact)})],`,
    "targets: [.target(name: \"SDKConsumer\"),",
    ".testTarget(name: \"SDKConsumerTests\", dependencies: [\"SDKConsumer\", .product(name: \"LLMProxyClient\", package: \"package\")], resources: [.process(\"Resources\")])])",
  ].join("\n"));
  await writeFile(join(consumer,"Sources/SDKConsumer/Consumer.swift"),"public enum Consumer {}\n");
  await cp(join(root,"sdk/swift/Conformance.swift"),join(consumer,"Tests/SDKConsumerTests/Conformance.swift"));
  await writeFile(join(consumer,"Tests/SDKConsumerTests/ConformanceTests.swift"),[
    "import Foundation", "import XCTest",
    "final class ConformanceTests: XCTestCase {",
    "func testAllPackagedSDKFixtures() async throws {",
    "let path = Bundle.module.url(forResource: \"fixture-origin\", withExtension: \"txt\")!",
    "let origin = try String(contentsOf: path, encoding: .utf8)",
    "let count = try await FixtureRunner.run(origin: origin)",
    `XCTAssertEqual(count, ${fixtures.cases.length})`,
    "}", "}",
  ].join("\n"));
  server=await startConformanceServer(profile,fixtures,{mode:"application",complete:true});
  await writeFile(join(consumer,"Tests/SDKConsumerTests/Resources/fixture-origin.txt"),server.origin);
  if (simulator) {
    const devices=JSON.parse(await execute("xcrun",["simctl","list","devicetypes","--json"],root));
    const device=devices.devicetypes.find((/** @type {{name:string}} */ value)=>value.name.startsWith("iPhone"));
    const runtimes=JSON.parse(await execute("xcrun",["simctl","list","runtimes","--json"],root));
    const runtimeID=process.env.LLM_PROXY_IOS_RUNTIME;
    const runtime=runtimes.runtimes.find((/** @type {{identifier:string,name:string,isAvailable:boolean}} */ value)=>
      value.isAvailable && (runtimeID ? value.identifier===runtimeID : value.name.startsWith("iOS")));
    assert.ok(device && runtime,"iOS simulator runtime and iPhone device type are required");
    qualificationRuntime=`${runtime.name} simulator`;
    simulatorID=(await execute("xcrun",["simctl","create","LLM Proxy SDK Conformance",device.identifier,runtime.identifier],root)).trim();
    await execute("xcrun",["simctl","boot",simulatorID],root);
    await execute("xcrun",["simctl","bootstatus",simulatorID,"-b"],root);
    await execute("xcodebuild",[
      "test","-scheme","SDKConsumer","-destination",`platform=iOS Simulator,id=${simulatorID}`,
      "-derivedDataPath",join(temporary,"DerivedData"),"-parallel-testing-enabled","NO",
      "CODE_SIGNING_ALLOWED=NO",
    ],consumer);
  } else await execute("swift",["test","--scratch-path",join(temporary,"Build")],consumer);
  const report=server.report();
  assert.equal(report.cases.length,fixtures.cases.length);
  assert.deepEqual(report.recovery.map((value)=>{
    assert.ok("id" in value && typeof value.id === "string", "recovery result requires a string id");
    return value.id;
  }).sort(),recoveryFixtures(fixtures.cases).map(({input})=>input.id).sort());
  process.stdout.write(`Swift packaged consumer passed ${report.cases.length} conformance cases and ${report.recovery.length} recovery scenarios on ${qualificationRuntime}.\n`);
} finally {
  if (simulatorID) {
    spawnSync("xcrun",["simctl","shutdown",simulatorID],{stdio:"ignore"});
    const deleted=spawnSync("xcrun",["simctl","delete",simulatorID],{encoding:"utf8"});
    assert.equal(deleted.status,0,deleted.stderr);
  }
  if (server) await server.close();
  await rm(temporary,{recursive:true,force:true});
}
