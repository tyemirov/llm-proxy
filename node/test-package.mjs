// @ts-check
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { copyFile, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { readSDKContract } from "../scripts/generate_sdk_contract.mjs";
import { startConformanceServer, validateFixtures } from "../tests/sdk-conformance/harness.mjs";

const root=fileURLToPath(new URL("../",import.meta.url));
const temporary=await mkdtemp(join(tmpdir(),"llm-proxy-node-consumer-"));
/** @param {string} command @param {string[]} args @param {string} cwd */
async function execute(command,args,cwd) {
  const child=spawn(command,args,{cwd,stdio:["ignore","pipe","pipe"]});
  let output="";
  for (const stream of [child.stdout,child.stderr]) stream.on("data",(chunk)=>{output+=chunk;});
  const code=await new Promise((resolve,reject)=>{child.on("error",reject);child.on("close",resolve);});
  assert.equal(code,0,`${command} ${args.join(" ")}\n${output}`);
  return output;
}
let server;
try {
  const profile=await readSDKContract();
  const fixtures=JSON.parse(await readFile(join(root,"tests/sdk-conformance/fixtures.json"),"utf8"));
  validateFixtures(profile,fixtures);
  const packed=JSON.parse(await execute("npm",["pack","--json","--ignore-scripts","--pack-destination",temporary],join(root,"node")));
  const files=packed[0].files.map(({path})=>path).sort();
  assert.deepEqual(files,["LICENSE","README.md","index.d.ts","index.js","models.d.ts","operations.d.ts","operations.js","package.json","recovery.d.ts","recovery.js","sdk-profile.json","typed.d.ts","typed.js"]);
  await writeFile(join(temporary,"package.json"),JSON.stringify({private:true,type:"module"}));
  await execute("npm",["install","--offline","--ignore-scripts","--no-audit","--no-fund",join(temporary,packed[0].filename)],temporary);
  await writeFile(join(temporary,"consumer.ts"),[
    'import {Client,ClientConfig,Operation} from "llm-proxy-client";',
    'const client=new Client(new ClientConfig({baseURL:"https://example.test",secret:"test"}));',
    'const result=await client.callTyped(Operation.GetTenantAsset,{path:{asset_id:"ast_id"}});',
    'const size: number | bigint = result.value.size_bytes;',
    'const download=await client.callTyped(Operation.DownloadTenantAsset,{path:{asset_id:"ast_id"}});',
    'if (download.mediaType === "application/json") {',
    '  const bytes: Uint8Array = download.value;',
    '  void bytes.byteLength;',
    '}',
    'const media=await client.callTyped(Operation.CreateTenantMediaOperation,{headers:{"Idempotency-Key":"record-id"},body:{json:{capability:"audio.dictionary.create",provider:"elevenlabs",controls:{},input:{name:"Example",rules:[{type:"alias",string_to_replace:"example",alias:"specimen"}]}}}});',
    'void [size, media];',
  ].join("\n"));
  await execute(process.execPath,[join(root,"node_modules/typescript/bin/tsc"),"--strict","--noEmit","--target","ES2023","--module","NodeNext","--moduleResolution","NodeNext","--skipLibCheck","consumer.ts"],temporary);
  await copyFile(join(root,"node/run-conformance.mjs"),join(temporary,"run-conformance.mjs"));
  server=await startConformanceServer(profile,fixtures,{complete:true});
  const output=await execute(process.execPath,["run-conformance.mjs",server.origin],temporary);
  const report=JSON.parse(output);
  assert.equal(report.cases.length,fixtures.cases.length);
  process.stdout.write(`Node packed-consumer conformance passed ${report.cases.length} typed cases, ${report.recovery.length} recovery scenarios, and TypeScript compilation.\n`);
} finally {
  if (server) await server.close();
  await rm(temporary,{recursive:true,force:true});
}
