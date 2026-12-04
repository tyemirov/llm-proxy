// @ts-check
import { applicationContract, BufferedEventStream, Client, ClientConfig, LLMProxyHTTPError, RecoveryError, recoverStatus, submitAndRecoverNative } from "llm-proxy-client";

const origin=process.argv[2];
if (!origin) throw new Error("usage: node run-conformance.mjs <fixture-origin>");
const control=origin+"/__sdk_conformance__";
const manifest=await fetch(control+"/manifest").then((response)=>response.json());
if (manifest.mode!=="tenant") throw new Error("Node conformance requires the tenant transport");
const contract=applicationContract();
if (contract.sha256!==manifest.sha256 || !contract.schemas.MediaOperationRequest) throw new Error("Node package profile mismatch");
const client=new Client(new ClientConfig({baseURL:origin,secret:manifest.credential}));
/** @param {string} action @param {object} input */
async function record(action,input) {
  const response=await fetch(control+"/"+action,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(input)});
  if (!response.ok) throw new Error(await response.text());
}
for (const fixture of manifest.cases) {
  await record("case",{id:fixture.id});
  let response;
  let typed;
  try { typed=await client.callTyped(fixture.operationId,fixture.request); response=typed.response; }
  catch (error) {
    if (!(error instanceof LLMProxyHTTPError)) throw error;
    response=error.response;
  }
  let body;
  const encoding=fixture.response.body;
  if (encoding !== undefined) {
    if (Object.hasOwn(encoding,"json")) body={json:typed ? typed.value : response.json()};
    else if (Object.hasOwn(encoding,"text")) body={text:typed?.value instanceof BufferedEventStream ? typed.value.text : response.text()};
    else body={base64:Buffer.from(response.bytes).toString("base64")};
  }
  await record("result",{
    id:fixture.id,operationId:fixture.operationId,status:response.status,headers:response.headers,...(body===undefined?{}:{body}),
  });
}
for (const scenario of manifest.recovery) {
  await record("recovery",{id:scenario.id});
  const controller=new AbortController();
  const cancellation=scenario.cancelAfterMs ? setTimeout(()=>controller.abort(),scenario.cancelAfterMs) : undefined;
  const options={signal:controller.signal,allowConfirmedRetry:scenario.allowConfirmedRetry};
  let observation;
  let outcome="completed";
  try {
    observation=scenario.submission
      ? await submitAndRecoverNative(client,scenario.submission.request,scenario.policy,options)
      : await recoverStatus(client,{operationId:scenario.operationId,identity:scenario.identity},scenario.policy,options);
  } catch(error) {
    if (!(error instanceof RecoveryError)) throw error;
    observation=error.observation;
    outcome=error.outcome;
  } finally { clearTimeout(cancellation); }
  await record("recovery-result",{id:scenario.id,identity:observation.identity,outcome,status:observation.response?.status,observedOperation:observation.observedOperation});
}
const report=await fetch(control+"/report");
if (!report.ok) throw new Error(await report.text());
process.stdout.write(await report.text()+"\n");
