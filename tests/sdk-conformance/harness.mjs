// @ts-check

import assert from "node:assert/strict";
import { createServer } from "node:http";
import { recoveryFixtures } from "./recovery-fixtures.mjs";

/** @typedef {{json?: unknown, text?: string, base64?: string, multipart?: MultipartPart[]}} FixtureBody */
/** @typedef {{name: string, filename?: string, contentType?: string, text?: string, base64?: string}} MultipartPart */
/** @typedef {{id: string, operationId: string, variant?: string, request: {path?: Record<string,string>, query?: Record<string,string>, headers?: Record<string,string>, contentType?: string, body?: FixtureBody}, response: {status: number, headers: Record<string,string>, body?: FixtureBody}}} Fixture */
/** @typedef {{id: string, operationId: string, status: number, headers: Record<string,string>, body?: FixtureBody}} FixtureResult */
/** @typedef {{name: string, required: boolean}} Parameter */
/** @typedef {{method: string, path: string, authentication: string, pathParameters: Parameter[], queryParameters: Parameter[], requestHeaders: Parameter[], request: null | {required: boolean, contentTypes: string[]}, responses: Record<string,{contentTypes: string[], headers: string[]}>}} Operation */
/** @typedef {{sha256: string, application: {prefix: string, authorization: string}, operations: Record<string,Operation>, mediaVariants: string[], schemas?: Record<string,unknown>}} Profile */

const CONTROL_PREFIX = "/__sdk_conformance__";
const TENANT_CREDENTIAL = "sdk-fixture-tenant-key";
const APPLICATION_CREDENTIAL = "sdk-fixture-application-token";
const MAX_REQUEST_BYTES = 8 * 1024 * 1024;

/** @param {string | undefined} value */
function mediaType(value) {
  return value?.split(";", 1)[0].trim().toLowerCase();
}

/** @param {Record<string,string>} headers */
function normalizedHeaders(headers) {
  return Object.fromEntries(Object.entries(headers).map(([name, value]) => [name.toLowerCase(), value]));
}

/** @param {FixtureBody | undefined} body @param {string} subject */
function validateBody(body, subject) {
  if (body === undefined) return;
  assert.equal(typeof body, "object", `${subject}: body must be an object`);
  const keys = Object.keys(body);
  assert.equal(keys.length, 1, `${subject}: body requires exactly one representation`);
  assert.ok(["json", "text", "base64", "multipart"].includes(keys[0]), `${subject}: unknown body representation`);
  if (body.text !== undefined) assert.equal(typeof body.text, "string", `${subject}: text body must be a string`);
  if (body.base64 !== undefined) {
    assert.equal(typeof body.base64, "string", `${subject}: base64 body must be a string`);
    assert.equal(Buffer.from(body.base64, "base64").toString("base64"), body.base64, `${subject}: invalid base64`);
  }
  if (body.multipart !== undefined) {
    assert.ok(Array.isArray(body.multipart), `${subject}: multipart body must be an array`);
    for (const part of body.multipart) {
      assert.ok(part.name, `${subject}: multipart part requires a name`);
      assert.equal(Number(part.text !== undefined) + Number(part.base64 !== undefined), 1, `${subject}: multipart part requires text or base64`);
    }
  }
}

/**
 * Validate fixtures independently of a runner's claimed operation support.
 * @param {Profile} profile
 * @param {{cases: Fixture[]}} document
 * @param {{operations?: string[], variants?: string[], complete?: boolean}} [required]
 */
export function validateFixtures(profile, document, required = {}) {
  assert.ok(Array.isArray(document.cases), "fixture cases must be an array");
  const seen = new Set();
  for (const fixture of document.cases) {
    assert.ok(typeof fixture.id === "string" && fixture.id.length > 0, "fixture requires a case id");
    assert.ok(!seen.has(fixture.id), `duplicate case ${fixture.id}`);
    seen.add(fixture.id);
    const operation = profile.operations[fixture.operationId];
    assert.ok(operation, `${fixture.id}: unknown operation ${fixture.operationId}`);
    if (fixture.variant) assert.ok(profile.mediaVariants.includes(fixture.variant) || Object.hasOwn(profile.schemas ?? {}, fixture.variant), `${fixture.id}: unknown variant ${fixture.variant}`);
    const response = operation.responses[String(fixture.response.status)];
    assert.ok(response, `${fixture.id}: undocumented status ${fixture.response.status}`);
    const responseContentType = mediaType(normalizedHeaders(fixture.response.headers)["content-type"]);
    if (operation.method === "HEAD") assert.equal(fixture.response.body, undefined, `${fixture.id}: unexpected HEAD response body`);
    else if (responseContentType) assert.ok(response.contentTypes.includes(responseContentType), `${fixture.id}: undocumented response content type`);
    for (const parameter of operation.pathParameters) {
      if (parameter.required) assert.ok(Object.hasOwn(fixture.request.path ?? {}, parameter.name), `${fixture.id}: missing path parameter ${parameter.name}`);
    }
    for (const parameter of operation.queryParameters) {
      if (parameter.required) assert.ok(Object.hasOwn(fixture.request.query ?? {}, parameter.name), `${fixture.id}: missing query parameter ${parameter.name}`);
    }
    const headers = normalizedHeaders(fixture.request.headers ?? {});
    for (const parameter of operation.requestHeaders) {
      if (parameter.required) assert.ok(Object.hasOwn(headers, parameter.name.toLowerCase()), `${fixture.id}: missing request header ${parameter.name}`);
    }
    if (operation.request?.required) assert.ok(fixture.request.body !== undefined, `${fixture.id}: missing request body`);
    if (fixture.request.contentType) assert.ok(operation.request?.contentTypes.includes(mediaType(fixture.request.contentType) ?? ""), `${fixture.id}: undocumented request content type`);
    validateBody(fixture.request.body, `${fixture.id} request`);
    validateBody(fixture.response.body, `${fixture.id} response`);
  }
  for (const operationId of required.operations ?? []) assert.ok(document.cases.some((fixture) => fixture.operationId === operationId), `missing operation ${operationId}`);
  for (const variant of required.variants ?? []) assert.ok(document.cases.some((fixture) => fixture.variant === variant), `missing variant ${variant}`);
  if (required.complete) {
    for (const [operationId, operation] of Object.entries(profile.operations)) {
      assert.ok(document.cases.some((fixture) => fixture.operationId === operationId && fixture.response.status >= 200 && fixture.response.status < 300), `missing success operation ${operationId}`);
      if (Object.keys(operation.responses).some((status) => /^\d+$/.test(status) && Number(status) >= 400)) {
        assert.ok(document.cases.some((fixture) => fixture.operationId === operationId && fixture.response.status >= 400), `missing rejection operation ${operationId}`);
      }
    }
    for (const variant of profile.mediaVariants) {
      assert.ok(document.cases.some((fixture) => fixture.variant === variant && fixture.response.status < 300), `missing success variant ${variant}`);
      assert.ok(document.cases.some((fixture) => fixture.variant === variant && fixture.response.status >= 400), `missing rejection variant ${variant}`);
    }
  }
  return document.cases;
}

/** @param {Fixture} fixture @param {FixtureResult} result */
function validateResult(fixture, result) {
  assert.equal(result.operationId, fixture.operationId, `${fixture.id}: operation result mismatch`);
  assert.equal(result.status, fixture.response.status, `${fixture.id}: response status mismatch`);
  const actualHeaders = normalizedHeaders(result.headers);
  for (const [name, value] of Object.entries(fixture.response.headers)) {
    const actual = actualHeaders[name.toLowerCase()];
    if (name.toLowerCase() === "content-type") assert.equal(mediaType(actual), mediaType(value), `${fixture.id}: response ${name}`);
    else assert.equal(actual, value, `${fixture.id}: response ${name}`);
  }
  assert.deepEqual(result.body, fixture.response.body, `${fixture.id}: response body mismatch`);
}

/**
 * Check externally reported results against both expected cases and server observations.
 * @param {Fixture[]} fixtures
 * @param {FixtureResult[]} results
 * @param {string[]} observations
 */
export function validateReport(fixtures, results, observations) {
  const expected = new Map(fixtures.map((fixture) => [fixture.id, fixture]));
  const seen = new Set();
  for (const result of results) {
    assert.ok(!seen.has(result.id), `duplicate result ${result.id}`);
    seen.add(result.id);
    const fixture = expected.get(result.id);
    assert.ok(fixture, `unexpected case ${result.id}`);
    assert.equal(observations.filter((id) => id === result.id).length, 1, `unobserved case or repeated request ${result.id}`);
    validateResult(fixture, result);
  }
  for (const fixture of fixtures) assert.ok(seen.has(fixture.id), `missing case ${fixture.id}`);
  for (const id of observations) assert.ok(expected.has(id), `unexpected observed case ${id}`);
  return { cases: results.map(({ id, operationId }) => ({ id, operationId })) };
}

/** @param {FixtureBody | undefined} body */
function responseBytes(body) {
  if (body === undefined) return Buffer.alloc(0);
  if (Object.hasOwn(body, "json")) return Buffer.from(JSON.stringify(body.json));
  if (body.text !== undefined) return Buffer.from(body.text);
  assert.ok(body.base64 !== undefined, "multipart responses are not supported");
  return Buffer.from(body.base64, "base64");
}

/** @param {import('node:http').IncomingMessage} request */
async function readBytes(request) {
  const chunks = [];
  let size = 0;
  for await (const chunk of request) {
    size += chunk.length;
    assert.ok(size <= MAX_REQUEST_BYTES, "fixture request exceeds body limit");
    chunks.push(chunk);
  }
  return Buffer.concat(chunks);
}

/** @param {Buffer} bytes @param {string} contentType */
async function multipartParts(bytes, contentType) {
  const request = new Request("http://localhost/", { method: "POST", headers: { "Content-Type": contentType }, body: new Uint8Array(bytes) });
  const form = await request.formData();
  const parts = [];
  for (const [name, value] of form.entries()) {
    if (typeof value === "string") parts.push({ name, text: value });
    else parts.push({ name, filename: value.name, contentType: value.type, base64: Buffer.from(await value.arrayBuffer()).toString("base64") });
  }
  return parts;
}

/** @param {FixtureBody | undefined} expected @param {Buffer} bytes @param {string} contentType @param {string} id */
async function assertRequestBody(expected, bytes, contentType, id) {
  if (expected === undefined) assert.equal(bytes.length, 0, `${id}: unexpected request body`);
  else if (Object.hasOwn(expected, "json")) assert.deepEqual(JSON.parse(bytes.toString("utf8")), expected.json, `${id}: request body`);
  else if (expected.multipart) assert.deepEqual(await multipartParts(bytes, contentType), expected.multipart, `${id}: multipart request body`);
  else assert.deepEqual(bytes, responseBytes(expected), `${id}: request body`);
}

/**
 * Start a loopback protocol server with control endpoints for any external SDK runner.
 * @param {Profile} profile
 * @param {{cases: Fixture[]}} document
 * @param {{mode?: 'tenant'|'application', host?: string, port?: number, complete?: boolean}} [options]
 */
export async function startConformanceServer(profile, document, options = {}) {
  const fixtures = validateFixtures(profile, document, { complete: options.complete });
  const recovery = options.complete ? recoveryFixtures(fixtures) : [];
  /** @type {Map<string, object>} */ const recoveryResults = new Map();
  /** @type {{ fixture: import('./recovery-fixtures.mjs').RecoveryFixture, next: number, lastCompleted: number } | undefined} */
  let activeRecovery;
  const mode = options.mode ?? "tenant";
  const credential = mode === "tenant" ? TENANT_CREDENTIAL : APPLICATION_CREDENTIAL;
  /** @type {FixtureResult[]} */
  const results = [];
  /** @type {string[]} */
  const observations = [];
  /** @type {string[]} */
  const failures = [];
  /** @type {Fixture | undefined} */
  let current;

  /** @param {string} id */
  function beginCase(id) {
    assert.ok(!activeRecovery, "the current recovery scenario has no result");
    const fixture = fixtures.find((entry) => entry.id === id);
    assert.ok(fixture, `unexpected case ${id}`);
    assert.ok(!observations.includes(id), `repeated case ${id}`);
    if (current) assert.ok(results.some((result) => result.id === current?.id), `previous case ${current.id} has no result`);
    current = fixture;
  }

  /** @param {FixtureResult} result */
  function recordResult(result) {
    assert.equal(failures.length, 0, failures.join("\n"));
    assert.ok(current && result.id === current.id, `unexpected result ${result.id}`);
    assert.ok(!results.some((entry) => entry.id === result.id), `duplicate result ${result.id}`);
    assert.equal(observations.filter((id) => id === result.id).length, 1, `unobserved case ${result.id}`);
    validateResult(current, result);
    results.push(result);
  }

  function report() {
    assert.equal(failures.length, 0, failures.join("\n"));
    for (const { input } of recovery) assert.ok(recoveryResults.has(input.id), `missing recovery scenario ${input.id}`);
    return { mode, sha256: profile.sha256, ...validateReport(fixtures, results, observations), recovery: [...recoveryResults.values()] };
  }

  /** @param {import('node:http').IncomingMessage} request @param {import('node:http').ServerResponse} response */
  async function handle(request, response) {
    const url = new URL(request.url ?? "/", "http://localhost");
    if (url.pathname.startsWith(CONTROL_PREFIX)) {
      if (url.pathname === `${CONTROL_PREFIX}/manifest` && request.method === "GET") {
        response.setHeader("Content-Type", "application/json");
        response.end(JSON.stringify({ mode, credential, application: profile.application, sha256: profile.sha256, cases: fixtures, recovery: recovery.map(({ input }) => input) }));
      } else if (url.pathname === `${CONTROL_PREFIX}/case` && request.method === "POST") {
        beginCase(JSON.parse((await readBytes(request)).toString("utf8")).id);
        response.writeHead(204).end();
      } else if (url.pathname === `${CONTROL_PREFIX}/result` && request.method === "POST") {
        recordResult(JSON.parse((await readBytes(request)).toString("utf8")));
        response.writeHead(204).end();
      } else if (url.pathname === `${CONTROL_PREFIX}/recovery` && request.method === "POST") {
        const { id } = JSON.parse((await readBytes(request)).toString("utf8"));
        const fixture = recovery.find(({ input }) => input.id === id);
        assert.ok(fixture && !activeRecovery && !recoveryResults.has(id), `unexpected recovery scenario ${id}`);
        assert.ok(!current || results.some((entry) => entry.id === current?.id), "the current fixture has no result");
        current = undefined;
        activeRecovery = { fixture, next: 0, lastCompleted: 0 };
        response.writeHead(204).end();
      } else if (url.pathname === `${CONTROL_PREFIX}/recovery-result` && request.method === "POST") {
        const result = JSON.parse((await readBytes(request)).toString("utf8"));
        assert.equal(failures.length, 0, failures.join("\n"));
        assert.ok(activeRecovery, "recovery scenario is inactive");
        const { fixture, next } = activeRecovery;
        assert.equal(next, fixture.steps.length, `${fixture.input.id}: missing recovery exchange`);
        assert.deepEqual(result, { id: fixture.input.id, identity: fixture.input.identity, ...fixture.expected });
        recoveryResults.set(result.id, result);
        activeRecovery = undefined;
        response.writeHead(204).end();
      } else if (url.pathname === `${CONTROL_PREFIX}/report` && request.method === "GET") {
        response.setHeader("Content-Type", "application/json");
        response.end(JSON.stringify(report()));
      } else response.writeHead(404).end();
      return;
    }
    const sequence = activeRecovery;
    const step = sequence?.fixture.steps[sequence.next];
    const fixture = sequence ? step : current;
    assert.ok(fixture, `unexpected ${request.method} request outside the selected exchanges${sequence ? ` for ${sequence.fixture.input.id}` : ""}`);
    if (sequence) {
      if (step?.minimumDelayMs) assert.ok(performance.now() - sequence.lastCompleted >= step.minimumDelayMs, `${fixture.id}: Retry-After not honored`);
      sequence.next++;
    } else {
      observations.push(fixture.id);
      assert.equal(observations.filter((id) => id === fixture.id).length, 1, `${fixture.id}: repeated request`);
    }
    const operation = profile.operations[fixture.operationId];
    const path = operation.path.replace(/\{([^}]+)\}/g, (_, name) => encodeURIComponent(fixture.request.path?.[name] ?? ""));
    assert.equal(request.method, operation.method, `${fixture.id}: request method`);
    assert.equal(url.pathname, (mode === "application" ? profile.application.prefix : "") + path, `${fixture.id}: request path`);
    const query = { ...(fixture.request.query ?? {}) };
    assert.deepEqual([...url.searchParams.entries()].sort(), Object.entries(query).sort(), `${fixture.id}: request query`);
    const expectedAuthorization = mode === "application" || operation.authentication === "bearer" ? `Bearer ${credential}` : undefined;
    assert.equal(request.headers.authorization, expectedAuthorization, `${fixture.id}: request authorization`);
    if (fixture.request.contentType) {
      const actual = request.headers["content-type"];
      const expected = fixture.request.contentType;
      assert.equal(expected.includes(";") ? actual : mediaType(actual), expected, `${fixture.id}: request content type`);
    }
    for (const [name, value] of Object.entries(fixture.request.headers ?? {})) assert.equal(request.headers[name.toLowerCase()], value, `${fixture.id}: request ${name}`);
    await assertRequestBody(fixture.request.body, await readBytes(request), String(request.headers["content-type"] ?? ""), fixture.id);
    if (sequence) sequence.lastCompleted = performance.now();
    if (step?.disconnect) {
      response.destroy();
      return;
    }
    if (step?.truncate) {
      const bytes = responseBytes(fixture.response.body);
      response.writeHead(fixture.response.status, { ...fixture.response.headers, "Content-Length": String(bytes.length) });
      response.write(bytes.subarray(0, 3), () => response.destroy());
      return;
    }
    response.writeHead(fixture.response.status, fixture.response.headers);
    response.end(responseBytes(fixture.response.body));
  }

  const server = createServer((request, response) => {
    handle(request, response).catch((error) => {
      const message = error instanceof Error ? error.message : String(error);
      if (!request.url?.startsWith(CONTROL_PREFIX)) failures.push(message);
      response.writeHead(409, { "Content-Type": "text/plain" }).end(message);
    });
  });
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(options.port ?? 0, options.host ?? "127.0.0.1", () => {
      server.removeListener("error", reject);
      resolve(undefined);
    });
  });
  const address = server.address();
  assert.ok(address && typeof address !== "string", "fixture listener has no TCP address");
  return {
    origin: `http://${address.address}:${address.port}`,
    beginCase,
    recordResult,
    report,
    close: () => new Promise((resolve, reject) => server.close((error) => error ? reject(error) : resolve(undefined))),
  };
}
