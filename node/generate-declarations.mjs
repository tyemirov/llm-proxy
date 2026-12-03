// @ts-check
import { spawnSync } from "node:child_process";
import { copyFile, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const root=fileURLToPath(new URL("../",import.meta.url));
const temporary=await mkdtemp(join(tmpdir(),"llm-proxy-node-declarations-"));
const args=process.argv.slice(2);
if (args.length>1 || (args.length===1 && args[0]!=="--check")) throw new Error("usage: node node/generate-declarations.mjs [--check]");
try {
  const source=join(temporary,"source");
  const output=join(temporary,"output");
  await mkdir(source);
  await Promise.all(["package.json","index.js","operations.js","operations.d.ts","typed.js","recovery.js","models.d.ts"].map((name)=>
    copyFile(join(root,"node",name),join(source,name))));
  const result=spawnSync(process.execPath,[
    join(root,"node_modules/typescript/bin/tsc"),
    "--allowJs","--checkJs","--strict","--declaration","--emitDeclarationOnly",
    "--target","ES2023","--module","NodeNext","--moduleResolution","NodeNext",
    "--types","node","--typeRoots",join(root,"node_modules/@types"),"--skipLibCheck","--outDir",output,
    join(source,"index.js"),
  ],{cwd:root,encoding:"utf8"});
  if (result.status!==0) throw new Error(result.stdout+result.stderr);
  for (const name of ["index.d.ts","typed.d.ts","recovery.d.ts"]) {
    const declarations=await readFile(join(output,name),"utf8");
    const generated=name==="index.d.ts"?`${declarations}export type * from "./models.js";\n`:declarations;
    const target=new URL(`./${name}`,import.meta.url);
    if (args[0]==="--check") {
      if (generated!==await readFile(target,"utf8")) throw new Error(`stale Node SDK declaration ${name}; run node node/generate-declarations.mjs`);
    } else await writeFile(target,generated);
  }
} finally { await rm(temporary,{recursive:true,force:true}); }
