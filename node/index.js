// @ts-check

import { readFileSync } from "node:fs";
import { Operation } from "./operations.js";
import { typedRequest, typedResult } from "./typed.js";

export { Operation };
export { BufferedEventStream } from "./typed.js";
export { RecoveryError, recoverStatus, submitAndRecoverNative } from "./recovery.js";

/** @typedef {null | boolean | number | bigint | string | JSONValue[] | {[name: string]: JSONValue}} JSONValue */
/** @typedef {{name: string, filename?: string, contentType?: string, text?: string, base64?: string}} MultipartPart */
/** @typedef {{json: JSONValue} | {text: string} | {base64: string} | {multipart: readonly MultipartPart[]}} SDKBody */
/** @typedef {{path?: Readonly<Record<string,string>>, query?: Readonly<Record<string,string>>, headers?: Readonly<Record<string,string>>, contentType?: string, body?: SDKBody, signal?: AbortSignal}} SDKRequest */
/** @typedef {{name: string, required: boolean}} Parameter */
/** @typedef {{method: string, path: string, authentication: string, pathParameters: Parameter[], queryParameters: Parameter[], requestHeaders: Parameter[], request: null | {required: boolean, contentTypes: string[]}, responses: Record<string,{contentTypes: string[], headers: string[]}>}} OperationProfile */
/** @typedef {{sha256: string, application: {prefix: string, authorization: string}, operations: Record<string,OperationProfile>, schemas: Record<string,JSONValue>, mediaVariants: string[]}} SDKProfile */
/** @typedef {{baseURL: string, secret: string, provider?: string, modelProfilePath?: string, modelProfileReader?: (path:string)=>Promise<string>}} ClientConfigInput */
/** @typedef {{role: "system"|"user"|"assistant", content: string, order?: number}} MessageInput */
/** @typedef {{messages: readonly ClientMessage[], model?: string, webSearch?: boolean, maxTokens?: number, reasoningEffort?: string, requestTimeoutSeconds?: number}} MessagesRequestInput */

const profile = /** @type {SDKProfile} */ (JSON.parse(readFileSync(new URL("./sdk-profile.json", import.meta.url), "utf8")));

/** Return the generated OpenAPI operation and schema profile. */
export function applicationContract() {
  return structuredClone(profile);
}
const bodyQueryKeys = new Set(["prompt","system_prompt","messages","model","web_search","max_tokens","reasoning_effort","structured_output","request_timeout_seconds"]);
const configValues = new WeakMap();
const messageValues = new WeakMap();
const requestValues = new WeakMap();
const responseValues = new WeakMap();
const httpErrorResponses = new WeakMap();
const forbiddenHeaders = new Set(["authorization","cookie","host","connection","content-length","proxy-authorization"]);
const exactJSON = /** @type {{
 * rawJSON: (text: string) => object,
 * parse: (text: string, reviver: (key: string, value: unknown, context: {source?: string}) => unknown) => unknown
 * }} */ (/** @type {unknown} */ (JSON));

/** @param {string} source @returns {bigint | undefined} */
function integralNumber(source) {
  const [coefficient, exponent = "0"] = source.toLowerCase().split("e");
  const [whole, fraction = ""] = coefficient.split(".");
  const digits = BigInt(whole + fraction);
  const scale = Number(exponent) - fraction.length;
  if (scale >= 0) return digits * 10n ** BigInt(scale);
  const divisor = 10n ** BigInt(-scale);
  return digits % divisor === 0n ? digits / divisor : undefined;
}

/** @param {JSONValue} value */
function stringifyJSON(value) {
  return JSON.stringify(value, (_key, item) =>
    typeof item === "bigint" ? exactJSON.rawJSON(item.toString()) : item,
  );
}

/** @param {string} source @returns {JSONValue} */
function parseJSON(source) {
  return /** @type {JSONValue} */ (exactJSON.parse(source, (_key, value, context) => {
    if (typeof value === "number" && Number.isInteger(value) && !Number.isSafeInteger(value) && context.source) {
      return integralNumber(context.source) ?? value;
    }
    return value;
  }));
}

/** @param {unknown} value @param {string} subject @returns {string} */
function nonblank(value, subject) {
  if (typeof value !== "string" || value.trim() === "") throw new LLMProxyClientError(`invalid ${subject}`);
  return value.trim();
}

/** @param {object} value @param {string[]} allowed @param {string} subject */
function keys(value, allowed, subject) {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new LLMProxyClientError(`invalid ${subject}`);
  for (const key of Object.keys(value)) {
    if (!allowed.includes(key)) throw new LLMProxyClientError(`unknown ${subject} field`);
  }
}

/** @param {Parameter[]} parameters @param {Readonly<Record<string,string>>} supplied @param {string} subject */
function parameters(parameters, supplied, subject) {
  const names = new Set(parameters.map(({name}) => name.toLowerCase()));
  const present = new Set(Object.keys(supplied).map((name) => name.toLowerCase()));
  for (const [name, value] of Object.entries(supplied)) {
    if (!names.has(name.toLowerCase()) || typeof value !== "string") throw new LLMProxyClientError(`invalid ${subject} parameter`);
  }
  for (const parameter of parameters) {
    if (parameter.required && !present.has(parameter.name.toLowerCase())) throw new LLMProxyClientError(`missing ${subject} parameter ${parameter.name}`);
  }
}

/** @param {string} value @returns {Uint8Array<ArrayBuffer>} */
function decodeBase64(value) {
  const bytes=Buffer.from(value,"base64");
  if (bytes.toString("base64") !== value) throw new LLMProxyClientError("invalid base64 body");
  return new Uint8Array(bytes);
}

/** @param {SDKBody | undefined} body @param {Headers} headers @returns {BodyInit | undefined} */
function bodyValue(body, headers) {
  if (body === undefined) return undefined;
  keys(body, ["json","text","base64","multipart"], "body");
  if (Object.keys(body).length !== 1) throw new LLMProxyClientError("body requires one representation");
  if ("json" in body) return stringifyJSON(body.json);
  if ("text" in body) {
    if (typeof body.text !== "string") throw new LLMProxyClientError("invalid text body");
    return body.text;
  }
  if ("base64" in body) return decodeBase64(body.base64);
  if (!Array.isArray(body.multipart)) throw new LLMProxyClientError("invalid multipart body");
  const form = new FormData();
  for (const part of body.multipart) {
    keys(part, ["name","filename","contentType","text","base64"], "multipart");
    nonblank(part.name, "multipart name");
    if ((part.text !== undefined) === (part.base64 !== undefined)) throw new LLMProxyClientError("multipart part requires one representation");
    if (part.text !== undefined) form.append(part.name, part.text);
    else form.append(part.name, new Blob([/** @type {Uint8Array<ArrayBuffer>} */ (decodeBase64(/** @type {string} */ (part.base64)))], {type:part.contentType ?? "application/octet-stream"}), part.filename ?? "file");
  }
  headers.delete("Content-Type");
  return form;
}

export class LLMProxyClientError extends Error {
  /** @param {string} message */
  constructor(message) { super(`llm_proxy_client_invalid_request: ${message}`); this.name="LLMProxyClientError"; }
}

export class LLMProxyModelProfileError extends LLMProxyClientError {
  /** @param {string} message */
  constructor(message) { super(message); this.name="LLMProxyModelProfileError"; }
}

export class LLMProxyTransportError extends Error {
  /** @param {unknown} cause */
  constructor(cause) { super("llm_proxy_client_transport_failure", {cause}); this.name="LLMProxyTransportError"; }
}

export class SDKResponse {
  /** @param {number} status @param {Record<string,string>} headers @param {Uint8Array} bytes */
  constructor(status, headers, bytes) {
    this.status=status;
    this.headers=Object.freeze({...headers});
    responseValues.set(this,new Uint8Array(bytes));
    Object.freeze(this);
  }
  /** @returns {Uint8Array} */
  get bytes() { return new Uint8Array(responseValues.get(this)); }
  text() { return new TextDecoder("utf-8", {fatal:true}).decode(this.bytes); }
  /** @returns {JSONValue} */
  json() { return parseJSON(this.text()); }
  get pending() { return this.status === 202; }
  /** @returns {string | undefined} */
  get retryAfter() { return this.headers["retry-after"]; }
  /** The resolved route and measured counts on a native completion. */
  get completion() {
    if (this.headers["x-llm-proxy-completion-state"] !== "completed") return undefined;
    return Object.freeze({
      requestId:this.headers["x-llm-proxy-request-id"], provider:this.headers["x-llm-proxy-resolved-provider"],
      model:this.headers["x-llm-proxy-resolved-model"], state:/** @type {const} */ ("completed"),
      inputTokens:measuredCount(this.headers["x-llm-proxy-request-tokens"]),
      outputTokens:measuredCount(this.headers["x-llm-proxy-response-tokens"]),
      totalTokens:measuredCount(this.headers["x-llm-proxy-total-tokens"]),
    });
  }
}

/** @param {string | undefined} value */
function measuredCount(value) {
  if (!value || !/^\d{1,19}$/.test(value)) return undefined;
  const count=BigInt(value);
  if (count>9223372036854775807n) return undefined;
  return count>BigInt(Number.MAX_SAFE_INTEGER) ? count : Number(count);
}

export class LLMProxyHTTPError extends Error {
  /** @param {SDKResponse} response */
  constructor(response) {
    super(`llm_proxy_client_http_failure: status=${response.status}`);
    this.name="LLMProxyHTTPError";
    this.status=response.status;
    httpErrorResponses.set(this,response);
  }
  /** @returns {SDKResponse} */
  get response() { return httpErrorResponses.get(this); }

  /** The stable code when the operation returns a structured HTTP failure. */
  get code() {
    try {
      const value=this.response.json();
      const error=value && typeof value === "object" && !Array.isArray(value) ? value.error : undefined;
      return error && typeof error === "object" && !Array.isArray(error) && typeof error.code === "string" ? error.code : undefined;
    } catch { return undefined; }
  }
}

export class ClientConfig {
  /** @param {ClientConfigInput} input */
  constructor(input) {
    keys(input,["baseURL","secret","provider","modelProfilePath","modelProfileReader"],"configuration");
    let baseURL;
    try { baseURL=new URL(input.baseURL); } catch { throw new LLMProxyClientError("invalid baseURL"); }
    if (!["http:","https:"].includes(baseURL.protocol) || !baseURL.hostname || baseURL.username || baseURL.password || baseURL.hash) throw new LLMProxyClientError("invalid baseURL");
    const secret=nonblank(input.secret,"secret");
    const provider=input.provider === undefined ? undefined : nonblank(input.provider,"provider");
    const modelProfilePath=input.modelProfilePath === undefined ? undefined : nonblank(input.modelProfilePath,"modelProfilePath");
    if (Boolean(modelProfilePath) !== Boolean(input.modelProfileReader)) throw new LLMProxyClientError("model profile requires its injected reader");
    if (modelProfilePath && (provider || baseURL.searchParams.has("provider") || baseURL.searchParams.has("model"))) throw new LLMProxyClientError("model profile conflicts with route selection");
    configValues.set(this,{baseURL:baseURL.href,secret,provider,modelProfilePath,modelProfileReader:input.modelProfileReader});
    Object.freeze(this);
  }
}

export class ClientMessage {
  /** @param {MessageInput} input */
  constructor(input) {
    keys(input,["role","content","order"],"message");
    if (!["system","user","assistant"].includes(input.role)) throw new LLMProxyClientError("invalid message role");
    if (typeof input.content !== "string" || input.content.trim() === "") throw new LLMProxyClientError("empty message content");
    if (input.order !== undefined && (!Number.isSafeInteger(input.order) || input.order < 0)) throw new LLMProxyClientError("invalid message order");
    messageValues.set(this,Object.freeze({...input}));
    Object.freeze(this);
  }
}

export class ClientMessagesRequest {
  /** @param {MessagesRequestInput} input */
  constructor(input) {
    keys(input,["messages","model","webSearch","maxTokens","reasoningEffort","requestTimeoutSeconds"],"messages request");
    if (!Array.isArray(input.messages) || input.messages.length===0 || input.messages.some((message)=>!messageValues.has(message))) throw new LLMProxyClientError("messages require validated ClientMessage values");
    const messages=input.messages.map((message)=>messageValues.get(message));
    if (!messages.some((message)=>message.role==="user")) throw new LLMProxyClientError("messages require a user message");
    const orders=messages.map((message)=>message.order).filter((order)=>order!==undefined);
    if (orders.length && (orders.length !== messages.length || new Set(orders).size !== orders.length)) throw new LLMProxyClientError("message ordering must be complete and unique");
    if (input.webSearch !== undefined && typeof input.webSearch !== "boolean") throw new LLMProxyClientError("invalid webSearch");
    for (const value of [input.maxTokens,input.requestTimeoutSeconds]) if (value !== undefined && (!Number.isSafeInteger(value) || value<=0)) throw new LLMProxyClientError("invalid request budget");
    const model=input.model === undefined ? undefined : nonblank(input.model,"model");
    const reasoningEffort=input.reasoningEffort === undefined ? undefined : nonblank(input.reasoningEffort,"reasoningEffort");
    requestValues.set(this,Object.freeze({...input,messages:Object.freeze(messages),model,reasoningEffort}));
    Object.freeze(this);
  }
}

/** @param {string} text @returns {{provider:string,model:string}} */
function modelProfile(text) {
  let parsed;
  try {
    parsed=JSON.parse(text);
    keys(parsed,["provider","model"],"model profile");
    const fields=[...text.matchAll(/("(?:[^"\\]|\\.)*")\s*:/g)].map((match)=>JSON.parse(match[1]));
    if (fields.length!==2 || new Set(fields).size!==2) throw new Error("duplicate model profile fields");
    return {provider:nonblank(parsed.provider,"provider"),model:nonblank(parsed.model,"model")};
  } catch { throw new LLMProxyModelProfileError("invalid model profile"); }
}

export class Client {
  #config;
  #fetch;
  /** @param {ClientConfig} config @param {typeof fetch} [fetchImplementation] */
  constructor(config,fetchImplementation=globalThis.fetch) {
    if (!configValues.has(config) || typeof fetchImplementation!=="function") throw new LLMProxyClientError("client requires validated configuration and transport");
    this.#config=configValues.get(config);
    this.#fetch=fetchImplementation;
  }

  /** @param {import("./operations.js").Operation} operationID @param {SDKRequest} [request] */
  async call(operationID,request={}) {
    const operation=profile.operations[operationID];
    if (!operation) throw new LLMProxyClientError("unknown application operation");
    keys(request,["path","query","headers","contentType","body","signal"],"operation request");
    const path=request.path ?? {};
    const query=request.query ?? {};
    const suppliedHeaders=request.headers ?? {};
    parameters(operation.pathParameters,path,"path");
    parameters(operation.queryParameters,query,"query");
    parameters(operation.requestHeaders,suppliedHeaders,"header");
    for (const name of Object.keys(suppliedHeaders)) if (forbiddenHeaders.has(name.toLowerCase())) throw new LLMProxyClientError("caller credential or transport header");
    const url=new URL(this.#config.baseURL);
    const provider=this.#config.provider ?? url.searchParams.get("provider");
    let route=operation.path;
    for (const [name,value] of Object.entries(path)) {
      if (!value || value==="." || value==="..") throw new LLMProxyClientError("invalid path value");
      route=route.replace(`{${name}}`,encodeURIComponent(value));
    }
    url.pathname=url.pathname.replace(/\/$/,"").replace(/\/v2$/,"")+route;
    url.search="";
    if (provider && !Object.hasOwn(query,"provider") && operation.queryParameters.some((parameter)=>parameter.name==="provider")) {
      url.searchParams.set("provider",provider);
    }
    for (const [name,value] of Object.entries(query)) url.searchParams.set(name,value);
    const headers=new Headers(suppliedHeaders);
    if (operation.authentication==="bearer") headers.set("Authorization",`Bearer ${this.#config.secret}`);
    if (operation.request?.required && request.body===undefined) throw new LLMProxyClientError("missing request body");
    if (request.body!==undefined && !operation.request) throw new LLMProxyClientError("unexpected request body");
    if (request.body!==undefined) {
      const contentType=request.contentType ?? ("json" in request.body ? "application/json" : undefined);
      const mediaType = typeof contentType === "string" ? contentType.split(";", 1)[0].trim().toLowerCase() : "";
      if (typeof contentType !== "string" || !mediaType || /[\r\n\0]/.test(contentType)
          || (operationID !== Operation.UploadTenantAsset && !operation.request?.contentTypes.includes(mediaType))) {
        throw new LLMProxyClientError("invalid request content type");
      }
      headers.set("Content-Type",contentType);
    }
    const body=bodyValue(request.body,headers);
    return this.#send(url,{method:operation.method,headers,body,signal:request.signal,redirect:"manual"});
  }

  /** Execute a generated operation with its operation-specific input and result.
   * @template {keyof import("./models.js").OperationTypes} ID
   * @param {ID} operationId
   * @param {import("./models.js").OperationTypes[ID]["input"]} input
   */
  async callTyped(operationId,input) {
    const request=typedRequest(input);
    if (operationId === Operation.PostSystemOne) {
      const encoding=Object.entries(request.headers ?? {}).find(([name])=>name.toLowerCase()==="content-encoding")?.[1] ?? "";
      const encoded=request.body !== undefined && "base64" in request.body;
      if (encoded !== ["gzip","x-gzip","zstd"].includes(encoding)) throw new LLMProxyClientError("encoded System One body requires matching Content-Encoding");
    }
    return typedResult(operationId,await this.call(operationId,request));
  }

  /** @param {ClientMessagesRequest} request @param {{signal?:AbortSignal}} [options] */
  async postMessages(request,options={}) {
    const validated=requestValues.get(request);
    if (!validated) throw new LLMProxyClientError("postMessages requires a validated request");
    const config=this.#config;
    let provider=config.provider;
    let model=validated.model;
    if (config.modelProfilePath) {
      if (model) throw new LLMProxyModelProfileError("request model conflicts with model profile");
      let profileText;
      try { profileText=await config.modelProfileReader(config.modelProfilePath); } catch { throw new LLMProxyModelProfileError("read model profile failed"); }
      const current=modelProfile(profileText);
      provider=current.provider;
      model=current.model;
    }
    const url=new URL(config.baseURL);
    url.pathname=url.pathname.replace(/\/$/,"").replace(/\/v2$/,"")+"/v2";
    for (const key of bodyQueryKeys) url.searchParams.delete(key);
    url.searchParams.delete("key");
    url.searchParams.set("format","text/plain");
    if (provider) url.searchParams.set("provider",provider);
    /** @type {Record<string,JSONValue>} */
    const payload={messages:validated.messages,web_search:validated.webSearch ?? false};
    if (model!==undefined) payload.model=model;
    if (validated.maxTokens!==undefined) payload.max_tokens=validated.maxTokens;
    if (validated.reasoningEffort!==undefined) payload.reasoning_effort=validated.reasoningEffort;
    const headers=new Headers({"Accept":"text/plain","Content-Type":"application/json; charset=utf-8","Authorization":`Bearer ${config.secret}`});
    if (validated.requestTimeoutSeconds!==undefined) headers.set("X-LLM-Proxy-Request-Timeout-Seconds",String(validated.requestTimeoutSeconds));
    const response=await this.#send(url,{method:"POST",headers,body:JSON.stringify(payload),signal:options.signal,redirect:"manual"});
    return response.text();
  }

  /** @param {URL} url @param {RequestInit} options */
  async #send(url,options) {
    let response;
    let bytes;
    try {
      response=await this.#fetch(url,options);
      bytes=new Uint8Array(await response.arrayBuffer());
    } catch (cause) { throw new LLMProxyTransportError(cause); }
    const result=new SDKResponse(response.status,Object.fromEntries(response.headers.entries()),bytes);
    if (response.status<200 || response.status>=300) throw new LLMProxyHTTPError(result);
    return result;
  }
}
