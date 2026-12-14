// @ts-check
import assert from "node:assert/strict";
import { test } from "node:test";
import { Client, ClientConfig, ClientMessage, ClientMessagesRequest, LLMProxyClientError, LLMProxyHTTPError, LLMProxyModelProfileError, LLMProxyTransportError, Operation } from "./index.js";

test("native messages preserve Unicode, omission, false, ordering and one-attempt transport", async () => {
  const calls = [];
  const client = new Client(new ClientConfig({baseURL:"https://proxy.example/base/?provider=gemini&model=discarded&trace=kept", secret:"fixture-secret"}), async (url, options) => {
    calls.push({url: new URL(url), options});
    return new Response("東京 café", {status:200});
  });
  const request = new ClientMessagesRequest({messages:[new ClientMessage({role:"user",content:"東京",order:1}),new ClientMessage({role:"system",content:"Guide",order:0})],webSearch:false,requestTimeoutSeconds:900});
  assert.equal(await client.postMessages(request), "東京 café");
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url.pathname, "/base/v2");
  assert.equal(calls[0].url.searchParams.get("key"), null);
  assert.equal(new Headers(calls[0].options.headers).get("Authorization"),"Bearer fixture-secret");
  assert.equal(calls[0].url.searchParams.get("provider"), "gemini");
  assert.equal(calls[0].url.searchParams.get("trace"), "kept");
  assert.equal(calls[0].url.searchParams.has("model"), false);
  assert.equal(calls[0].options.redirect, "manual");
  assert.equal(new Headers(calls[0].options.headers).get("X-LLM-Proxy-Request-Timeout-Seconds"),"900");
  assert.deepEqual(JSON.parse(calls[0].options.body),{messages:[{role:"user",content:"東京",order:1},{role:"system",content:"Guide",order:0}],web_search:false});
});

test("typed operation calls retain binary bytes, pending responses and retry metadata", async () => {
  let last;
  let status=200;
  const client = new Client(new ClientConfig({baseURL:"https://proxy.example/",secret:"fixture-secret"}),async (url,options) => {
    last={url:new URL(url), options};
    return new Response(new Uint8Array([0,255,3]), {status,headers:{"Content-Type":"image/png","Retry-After":"2"}});
  });
  const result=await client.call(Operation.DownloadTenantAsset,{path:{asset_id:"ast_01234567890123456789012345678901"}});
  assert.deepEqual([...result.bytes],[0,255,3]);
  assert.equal(new Headers(last.options.headers).get("Authorization"),"Bearer fixture-secret");
  assert.equal(last.url.search,"");
  status=429;
  await assert.rejects(client.call(Operation.GetV2StructuredRequest,{headers:{"Idempotency-Key":"request-1"}}), (error) => error instanceof LLMProxyHTTPError && error.status===429 && error.response.headers["retry-after"]==="2");
});

test("typed JSON asset downloads return the exact bytes", async () => {
  const bytes = new TextEncoder().encode('{\n  "answer": "café"\n}\n');
  const client = new Client(new ClientConfig({baseURL: "https://proxy.example", secret: "fixture-secret"}), async () =>
    new Response(bytes, {headers: {"Content-Type": "application/json"}}));
  const result = await client.callTyped(Operation.DownloadTenantAsset, {path: {asset_id: "ast_01234567890123456789012345678901"}});
  assert.equal(result.mediaType, "application/json");
  assert.deepEqual(result.value, bytes);
});

test("typed HEAD keeps representation metadata and returns an empty result", async () => {
  const contentType = "application/json; charset=utf-8";
  const client = new Client(new ClientConfig({baseURL: "https://proxy.example", secret: "fixture-secret"}), async (_url, options) => {
    assert.equal(options.method, "HEAD");
    return new Response(null, {headers: {"Content-Type": contentType}});
  });
  const result = await client.callTyped(Operation.GetProviderDiagnosticsHeaders, {path: {provider: "openai"}});
  assert.equal(result.mediaType, "");
  assert.equal(result.value, undefined);
  assert.equal(result.response.headers["content-type"], contentType);
});

test("request edge rejects unrecognized operations, parameters and caller credentials", async () => {
  let calls=0;
  const client=new Client(new ClientConfig({baseURL:"https://proxy.example",secret:"fixture-secret"}),async()=>{calls++;return new Response("{}");});
  await assert.rejects(client.call("arbitrary",{}), LLMProxyClientError);
  await assert.rejects(client.call(Operation.ListClientModels,{query:{key:"other"}}), LLMProxyClientError);
  await assert.rejects(client.call(Operation.ListClientModels,{headers:{Authorization:"other"}}), LLMProxyClientError);
  await assert.rejects(client.call(Operation.DownloadTenantAsset,{}), LLMProxyClientError);
  assert.equal(calls,0);
});

test("profile is reread and malformed duplicate profiles fail before dispatch", async () => {
  let profile='{"provider":"gemini","model":"model-one"}';
  const calls=[];
  const client=new Client(new ClientConfig({baseURL:"https://proxy.example",secret:"fixture-secret",modelProfilePath:"profile.json",modelProfileReader:async()=>profile}),async (url, options)=>{calls.push({url:new URL(url),body:JSON.parse(options.body)});return new Response("result");});
  const request=new ClientMessagesRequest({messages:[new ClientMessage({role:"user",content:"Prompt"})]});
  await client.postMessages(request);
  profile='{"provider":"openai","model":"model-two"}';
  await client.postMessages(request);
  assert.equal(calls[0].body.model,"model-one");
  assert.equal(calls[1].body.model,"model-two");
  profile='{"provider":"openai","provider":"gemini","model":"model-three"}';
  await assert.rejects(client.postMessages(request),LLMProxyModelProfileError);
  assert.equal(calls.length,2);
});

test("constructors reject conflicting configuration and invalid message invariants", () => {
  assert.throws(()=>new ClientConfig({baseURL:"file:///tmp/file",secret:"x"}),LLMProxyClientError);
  assert.throws(()=>new ClientConfig({baseURL:"https://proxy.example",secret:" "}),LLMProxyClientError);
  assert.throws(()=>new ClientConfig({baseURL:"https://proxy.example?provider=x",secret:"x",modelProfilePath:"p",modelProfileReader:async()=>""}),LLMProxyClientError);
  assert.throws(()=>new ClientMessagesRequest({messages:[new ClientMessage({role:"assistant",content:"x"})]}),LLMProxyClientError);
  assert.throws(()=>new ClientMessagesRequest({messages:[new ClientMessage({role:"user",content:"x",order:0}),new ClientMessage({role:"system",content:"x"})]}),LLMProxyClientError);
  assert.throws(()=>new ClientMessagesRequest({messages:[new ClientMessage({role:"user",content:"x"})],requestTimeoutSeconds:0}),LLMProxyClientError);
});

test("transport failures and redirects retain safe errors", async () => {
  const config=new ClientConfig({baseURL:"https://proxy.example",secret:"fixture-secret"});
  const redirectClient=new Client(config,async()=>new Response("",{status:302,headers:{Location:"https://other.example"}}));
  await assert.rejects(redirectClient.call(Operation.ListClientModels),LLMProxyHTTPError);
  const cause=new TypeError("failure");
  const client=new Client(config,async()=>{throw cause;});
  await assert.rejects(client.call(Operation.ListClientModels),(error)=>error instanceof LLMProxyTransportError && error.cause===cause && !String(error).includes("fixture-secret"));
});

test("all operation bindings construct their declared method, route and credential boundary", async () => {
  const {readFile}=await import("node:fs/promises");
  const profile=JSON.parse(await readFile(new URL("./sdk-profile.json",import.meta.url),"utf8"));
  let last;
  const client=new Client(new ClientConfig({baseURL:"https://proxy.example",secret:"fixture-secret"}),async(url,options)=>{
    last={url:new URL(url),options};
    return new Response(null,{status:204});
  });
  assert.equal(Object.keys(profile.operations).length,32);
  for (const [operationID,operation] of Object.entries(profile.operations)) {
    const path=Object.fromEntries(operation.pathParameters.map(({name})=>[name,"identity"]));
    const query=Object.fromEntries(operation.queryParameters.filter(({required})=>required).map(({name})=>[name,"value"]));
    const headers=Object.fromEntries(operation.requestHeaders.filter(({required})=>required).map(({name})=>[name,"key-1"]));
    const request={path,query,headers};
    if (operation.request?.required) {
      request.contentType=operation.request.contentTypes[0];
      request.body=request.contentType==="application/json"?{json:{}}:{base64:"AA=="};
    }
    await client.call(operationID,request);
    assert.equal(last.options.method,operation.method,operationID);
    assert.equal(last.url.pathname,operation.path.replace(/\{[^}]+\}/g,"identity"),operationID);
    assert.equal(last.url.searchParams.get("key"),operation.authentication==="query"?"fixture-secret":null,operationID);
    assert.equal(new Headers(last.options.headers).get("Authorization"),operation.authentication==="bearer"?"Bearer fixture-secret":null,operationID);
  }
});

test("asset uploads preserve declarations and opaque bytes, including JSON assets", async () => {
  for (const contentType of ["Audio/X-Future; profile=MixedCase", "application/json"]) {
    const asset = {
      asset_id:"ast_01234567890123456789012345678901", mime_type:contentType, size_bytes:3, state:"available",
      created_at:"2026-08-11T10:00:00Z", expires_at:"2026-08-13T10:00:00Z",
    };
    const client = new Client(new ClientConfig({baseURL:"https://proxy.example",secret:"fixture-secret"}), async (_url, options) => {
      assert.equal(new Headers(options.headers).get("Content-Type"), contentType);
      assert.deepEqual(options.body, new Uint8Array([0, 255, 3]));
      return Response.json(asset, {status:201});
    });
    const result = await client.callTyped(Operation.UploadTenantAsset, {contentType, body:{base64:"AP8D"}});
    assert.equal(result.status, 201);
    assert.deepEqual(result.value, asset);
  }
});

test("asset uploads preserve the API rejection status, error code and body", async () => {
  const failure = '{"error":{"code":"asset_invalid"}}';
  for (const contentType of ["audio/x-future", "invalid", "audio/wav, audio/mpeg", ";profile=MixedCase"]) {
    const client = new Client(new ClientConfig({baseURL:"https://proxy.example",secret:"fixture-secret"}), async (_url, options) => {
      assert.equal(new Headers(options.headers).get("Content-Type"), contentType);
      assert.deepEqual(options.body, new Uint8Array([0, 255, 3]));
      return new Response(failure, {status:400, headers:{"Content-Type":"application/json"}});
    });
    await assert.rejects(client.call(Operation.UploadTenantAsset, {contentType, body:{base64:"AP8D"}}), (error) => {
      assert.ok(error instanceof LLMProxyHTTPError, contentType);
      assert.equal(error.status, 400);
      assert.equal(error.code, "asset_invalid");
      assert.deepEqual(error.response.bytes, new TextEncoder().encode(failure));
      return true;
    });
  }
});

test("missing and unsafe upload headers and unsupported message representations fail before transport", async () => {
  let calls = 0;
  const client = new Client(new ClientConfig({baseURL:"https://proxy.example",secret:"fixture-secret"}), async () => {
    calls++;
    return new Response("{}");
  });
  for (const contentType of [undefined, "", " \t", "audio/wav\r\n", "audio/wav\0", "\x01audio/wav", "audio/wav\x7f"]) {
    await assert.rejects(client.call(Operation.UploadTenantAsset, {contentType, body:{base64:"AP8D"}}), LLMProxyClientError);
  }
  await assert.rejects(client.call(Operation.PostV2Messages, {contentType:"audio/x-future", body:{json:{}}}), LLMProxyClientError);
  assert.equal(calls, 0);
});

test("multipart files preserve bytes and scalar fields while Fetch supplies the boundary", async () => {
  let captured;
  const client=new Client(new ClientConfig({baseURL:"https://proxy.example",secret:"fixture-secret"}),async(url,options)=>{
    captured=options;
    return new Response('{"text":"transcript"}',{status:200,headers:{"Content-Type":"application/json"}});
  });
  const result=await client.call(Operation.CreateTranscription,{contentType:"multipart/form-data",body:{multipart:[
    {name:"model",text:"openai/gpt-transcribe"},
    {name:"file",filename:"sample.wav",contentType:"audio/wav",base64:"AP8D"},
  ]}});
  assert.equal(new Headers(captured.headers).has("Content-Type"),false);
  const file=captured.body.get("file");
  assert.equal(file.name,"sample.wav");
  assert.deepEqual([...new Uint8Array(await file.arrayBuffer())],[0,255,3]);
  assert.equal(captured.body.get("model"),"openai/gpt-transcribe");
  assert.deepEqual(result.json(),{text:"transcript"});
});

test("pending response remains typed and response bytes are immutable", async () => {
  const source=new Uint8Array([1,2,3]);
  const client=new Client(new ClientConfig({baseURL:"https://proxy.example",secret:"fixture-secret"}),async()=>new Response(source,{status:202,headers:{"Retry-After":"5"}}));
  const result=await client.call(Operation.GetV2StructuredRequest,{headers:{"Idempotency-Key":"request-1"}});
  assert.equal(result.pending,true);
  assert.equal(result.retryAfter,"5");
  const copy=result.bytes;
  copy[0]=255;
  assert.equal(result.bytes[0],1);
  assert.throws(()=>{result.headers["retry-after"]="0";});
});

test("caller cancellation reaches injected transport and malformed body fails before dispatch", async () => {
  const controller=new AbortController();
  controller.abort();
  let calls=0;
  const client=new Client(new ClientConfig({baseURL:"https://proxy.example",secret:"fixture-secret"}),async(url,options)=>{
    calls++;
    options.signal.throwIfAborted();
    return new Response("{}");
  });
  await assert.rejects(client.call(Operation.ListClientModels,{signal:controller.signal}),LLMProxyTransportError);
  await assert.rejects(client.call(Operation.UploadTenantAsset,{contentType:"image/png",body:{base64:"not base64"}}),LLMProxyClientError);
  assert.equal(calls,1);
});

test("int64 bounds decode as bigint and serialize without loss", async () => {
  const encoded='{"minimum":-9223372036854775808,"maximum":9223372036854775807,"safe":9007199254740991,"scaled":9.223372036854775807e18}';
  let body;
  const client=new Client(new ClientConfig({baseURL:"https://proxy.example",secret:"fixture-secret"}),async(url,options)=>{
    body=options.body;
    return new Response(encoded,{headers:{"Content-Type":"application/json"}});
  });
  const response=await client.call(Operation.PostV2Messages,{body:{json:{messages:[{role:"user",content:"test"}],minimum:-9223372036854775808n,maximum:9223372036854775807n}}});
  assert.equal(body,'{"messages":[{"role":"user","content":"test"}],"minimum":-9223372036854775808,"maximum":9223372036854775807}');
  assert.deepEqual(response.json(),{minimum:-9223372036854775808n,maximum:9223372036854775807n,safe:9007199254740991,scaled:9223372036854775807n});
});
