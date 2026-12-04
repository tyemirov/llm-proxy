// @ts-check

import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { readSDKContract } from "../../scripts/generate_sdk_contract.mjs";
import { startConformanceServer, validateFixtures, validateReport } from "./harness.mjs";

/** @type {{cases: import('./harness.mjs').Fixture[]}} */
const fixtureDocument = JSON.parse(await readFile(new URL("./fixtures.json", import.meta.url), "utf8"));
/** @type {import('./harness.mjs').Profile} */
const generatedProfile = await readSDKContract();

function seedProfile() {
  return generatedProfile;
}

test("fixture validation rejects unknown operations and missing required coverage", () => {
  assert.equal(validateFixtures(seedProfile(), fixtureDocument).length, fixtureDocument.cases.length);
  assert.throws(() => validateFixtures(seedProfile(), { cases: [{ ...fixtureDocument.cases[0], operationId: "removedOperation" }] }), /unknown operation/);
  assert.throws(() => validateFixtures(seedProfile(), { cases: [] }, { operations: ["getTenantAsset"] }), /missing operation/);
  assert.throws(() => validateFixtures(seedProfile(), { cases: [] }, { variants: ["ImageGenerationOperationRequest"] }), /missing variant/);
  assert.throws(() => validateFixtures(seedProfile(), { cases: [fixtureDocument.cases[0], fixtureDocument.cases[0]] }), /duplicate case/);
});

test("report validation rejects missing, duplicate, unexpected and unobserved cases", () => {
  const fixture = fixtureDocument.cases[0];
  const result = { id: fixture.id, operationId: fixture.operationId, ...fixture.response };
  assert.throws(() => validateReport([fixture], [], []), /missing case/);
  assert.throws(() => validateReport([fixture], [result, result], [fixture.id]), /duplicate result/);
  assert.throws(() => validateReport([fixture], [{ ...result, id: "invented" }], [fixture.id]), /unexpected case/);
  assert.throws(() => validateReport([fixture], [result], []), /unobserved case/);
  assert.throws(() => validateReport([fixture], [{ ...result, body: { text: "invented" } }], [fixture.id]), /body/);
  assert.equal(validateReport([fixture], [result], [fixture.id]).cases.length, 1);
});

for (const mode of /** @type {const} */ (["tenant", "application"])) {
  test(`loopback harness validates actual ${mode} requests and external runner results`, async () => {
    const fixture = fixtureDocument.cases[0];
    const server = await startConformanceServer(seedProfile(), { cases: [fixture] }, { mode });
    try {
      const manifestResponse = await fetch(`${server.origin}/__sdk_conformance__/manifest`);
      const manifest = await manifestResponse.json();
      assert.equal(manifest.mode, mode);
      assert.equal(manifest.cases[0].operationId, fixture.operationId);
      await fetch(`${server.origin}/__sdk_conformance__/case`, { method: "POST", body: JSON.stringify({ id: fixture.id }) });
      const url = new URL(mode === "application" ? "/api/llm/v2" : "/v2", server.origin);
      url.searchParams.set("format", "text/plain");
      const headers = { "Content-Type": "application/json", Authorization: `Bearer ${manifest.credential}` };
      assert.ok(fixture.request.body);
      const response = await fetch(url, { method: "POST", headers, body: JSON.stringify(fixture.request.body.json) });
      assert.equal(response.status, fixture.response.status);
      const result = { id: fixture.id, operationId: fixture.operationId, status: response.status, headers: Object.fromEntries(response.headers.entries()), body: { text: await response.text() } };
      const saved = await fetch(`${server.origin}/__sdk_conformance__/result`, { method: "POST", body: JSON.stringify(result) });
      assert.equal(saved.status, 204, await saved.text());
      const report = await fetch(`${server.origin}/__sdk_conformance__/report`);
      assert.equal(report.status, 200, await report.text());
    } finally {
      await server.close();
    }
  });
}

test("request mismatches remain failures even when a runner reports expected output", async () => {
  const fixture = fixtureDocument.cases[0];
  const server = await startConformanceServer(seedProfile(), { cases: [fixture] });
  try {
    server.beginCase(fixture.id);
    const response = await fetch(`${server.origin}/v2?format=text/plain`, { method: "POST", headers: { "Content-Type": "application/json", Authorization: "Bearer sdk-fixture-tenant-key" }, body: JSON.stringify({ messages: [] }) });
    assert.equal(response.status, 409);
    assert.throws(() => server.recordResult({ id: fixture.id, operationId: fixture.operationId, ...fixture.response }), /request body/);
  } finally {
    await server.close();
  }
});

test("complete coverage fails when an operation, error case, or media variant disappears", () => {
  assert.equal(validateFixtures(generatedProfile, fixtureDocument, { complete: true }).length, fixtureDocument.cases.length);
  assert.throws(() => validateFixtures(generatedProfile, { cases: fixtureDocument.cases.filter((fixture) => fixture.operationId !== "getTenantAsset") }, { complete: true }), /missing success operation/);
  assert.throws(() => validateFixtures(generatedProfile, { cases: fixtureDocument.cases.filter((fixture) => fixture.id !== "rejection-getTenantAsset") }, { complete: true }), /missing rejection operation/);
  assert.throws(() => validateFixtures(generatedProfile, { cases: fixtureDocument.cases.filter((fixture) => fixture.variant !== "ProviderDictionaryOperationRequest") }, { complete: true }), /missing success variant/);
  assert.throws(() => validateFixtures(generatedProfile, { cases: fixtureDocument.cases.filter((fixture) => fixture.id !== "rejection-ProviderDictionaryOperationRequest") }, { complete: true }), /missing rejection variant/);
});

test("multipart parsing compares fields, filenames, types, and exact bytes", async () => {
  const fixture = fixtureDocument.cases.find((entry) => entry.id === "transcription-multipart-exact-binary");
  assert.ok(fixture?.request.body?.multipart);
  const server = await startConformanceServer(seedProfile(), { cases: [fixture] });
  try {
    server.beginCase(fixture.id);
    const body = new FormData();
    for (const part of fixture.request.body.multipart) {
      if (part.text !== undefined) body.append(part.name, part.text);
      else {
        assert.ok(part.base64);
        body.append(part.name, new Blob([Buffer.from(part.base64, "base64")], { type: part.contentType }), part.filename);
      }
    }
    const response = await fetch(`${server.origin}/v1/audio/transcriptions`, { method: "POST", headers: { Authorization: "Bearer sdk-fixture-tenant-key" }, body });
    assert.equal(response.status, 200, await response.clone().text());
    server.recordResult({ id: fixture.id, operationId: fixture.operationId, status: response.status, headers: Object.fromEntries(response.headers.entries()), body: { json: await response.json() } });
    assert.equal(server.report().cases.length, 1);
  } finally {
    await server.close();
  }
});

test("pre-encoded multipart verifies the declared boundary", async () => {
  const fixture = fixtureDocument.cases.find((entry) => entry.id === "typesafe-gzip-multipart");
  assert.ok(fixture?.request.body?.base64);
  const server = await startConformanceServer(seedProfile(), { cases: [fixture] });
  try {
    server.beginCase(fixture.id);
    const response = await fetch(`${server.origin}/v1/systemone`, {
      method: "POST",
      headers: {
        ...fixture.request.headers,
        Authorization: "Bearer sdk-fixture-tenant-key",
        "Content-Type": "multipart/form-data; boundary=replaced",
      },
      body: Buffer.from(fixture.request.body.base64, "base64"),
    });
    assert.equal(response.status, 409);
    assert.match(await response.text(), /typesafe-gzip-multipart: request content type/);
  } finally {
    await server.close();
  }
});

test("binary exchanges preserve exact bytes and headers", async () => {
  const fixtures = fixtureDocument.cases.filter((fixture) => fixture.id.startsWith("asset-"));
  const server = await startConformanceServer(seedProfile(), { cases: fixtures });
  try {
    for (const fixture of fixtures) {
      server.beginCase(fixture.id);
      const operation = seedProfile().operations[fixture.operationId];
      const path = operation.path.replace("{asset_id}", fixture.request.path?.asset_id ?? "");
      const response = await fetch(`${server.origin}${path}`, { method: operation.method, headers: { Authorization: "Bearer sdk-fixture-tenant-key", ...(fixture.request.contentType ? { "Content-Type": fixture.request.contentType } : {}) }, body: fixture.request.body?.base64 ? Buffer.from(fixture.request.body.base64, "base64") : undefined });
      assert.ok(fixture.response.body);
      const body = fixture.response.body.base64 ? { base64: Buffer.from(await response.arrayBuffer()).toString("base64") } : { json: await response.json() };
      server.recordResult({ id: fixture.id, operationId: fixture.operationId, status: response.status, headers: Object.fromEntries(response.headers.entries()), body });
    }
    assert.equal(server.report().cases.length, fixtures.length);
  } finally {
    await server.close();
  }
});
