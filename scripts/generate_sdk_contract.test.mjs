// @ts-check

import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { load } from "js-yaml";
import { generateSDKContract, NONBLANK_PATTERN } from "./generate_sdk_contract.mjs";

function exampleDocument() {
  return {
    openapi: "3.1.0",
    "x-llm-proxy-sdk-application": {
      prefix: "/api/llm", authorization: "bearer", error: { $ref: "#/components/schemas/ApplicationErrorEnvelope" },
      headErrorHeaders: { code: "X-App-Error-Code", message: "X-App-Error-Message", request_id: "X-App-Request-ID" },
    },
    paths: {
      "/example/{id}": {
        get: {
          operationId: "readExample",
          "x-llm-proxy-sdk-audience": "application",
          security: [{ TenantBearerKey: [] }],
          parameters: [
            { in: "path", name: "id", required: true, schema: { type: "string" } },
            { $ref: "#/components/parameters/Authorization" },
            { in: "query", name: "page", schema: { type: "integer" } },
            { in: "header", name: "Accept", schema: { type: "string" } },
          ],
          responses: {
            "200": {
              headers: { "Retry-After": { schema: { type: "integer" } } },
              content: { "application/json": { schema: { $ref: "#/components/schemas/Example" } } },
            },
          },
        },
      },
    },
    components: {
      securitySchemes: { TenantBearerKey: { type: "http", scheme: "bearer" } },
      parameters: { Authorization: { in: "header", name: "Authorization", required: true, schema: { type: "string" } } },
      schemas: {
        ApplicationErrorEnvelope: { type: "object", properties: { error: { type: "object" } } },
        Example: { type: "object", properties: { count: { type: "integer" } } },
        MediaOperationRequest: { oneOf: [{ $ref: "#/components/schemas/Example" }] },
      },
    },
  };
}

test("generates exact paths, authentication, parameters and response metadata", () => {
  const document = exampleDocument();
  const profile = generateSDKContract(document, "source bytes");
  assert.match(profile.sha256, /^[0-9a-f]{64}$/);
  assert.deepEqual(profile.application, document["x-llm-proxy-sdk-application"]);
  assert.deepEqual(profile.schemas.ApplicationErrorEnvelope, document.components.schemas.ApplicationErrorEnvelope);
  assert.equal(profile.operations.readExample.method, "GET");
  assert.equal(profile.operations.readExample.path, "/example/{id}");
  assert.equal(profile.operations.readExample.authentication, "bearer");
  assert.deepEqual(profile.operations.readExample.pathParameters, [
    { name: "id", required: true, schema: { type: "string" } },
  ]);
  assert.deepEqual(profile.operations.readExample.queryParameters, [
    { name: "page", required: false, schema: { type: "integer" } },
  ]);
  assert.equal(profile.operations.readExample.request, null);
  assert.deepEqual(profile.operations.readExample.responses["200"].headers, ["Retry-After"]);
  assert.deepEqual(profile.mediaVariants, ["Example"]);
  assert.deepEqual(profile.schemas.Example, document.components.schemas.Example);
});

test("requires classification of every operation including non-SDK surfaces", () => {
  const document = exampleDocument();
  document.paths["/example/{id}"].get["x-llm-proxy-sdk-audience"] = "runtime";
  const profile = generateSDKContract(document, "");
  assert.deepEqual(profile.operations, {});
  delete /** @type {Record<string, unknown>} */ (document.paths["/example/{id}"].get)["x-llm-proxy-sdk-audience"];
  assert.throws(() => generateSDKContract(document, ""), /sdk_operation_audience_invalid/);
});

test("rejects unknown classifications, duplicate operation IDs and foreign refs", () => {
  const document = exampleDocument();
  document.paths["/example/{id}"].get["x-llm-proxy-sdk-audience"] = "browser-sdk";
  assert.throws(() => generateSDKContract(document, ""), /sdk_operation_audience_invalid/);
  document.paths["/example/{id}"].get["x-llm-proxy-sdk-audience"] = "application";
  /** @type {Record<string, unknown>} */ (document.paths)["/duplicate"] = document.paths["/example/{id}"];
  assert.throws(() => generateSDKContract(document, ""), /sdk_operation_id_duplicate/);
  delete /** @type {Record<string, unknown>} */ (document.paths)["/duplicate"];
  document.paths["/example/{id}"].get.parameters[1] = { $ref: "elsewhere.yaml#/TenantKey" };
  assert.throws(() => generateSDKContract(document, ""), /sdk_reference_invalid/);
});

test("resolves request media types and bearer authentication", () => {
  const document = exampleDocument();
  const operation = document.paths["/example/{id}"].get;
  /** @type {Record<string, unknown>} */ (document.components.securitySchemes).TenantBearerKey = { type: "http", scheme: "bearer" };
  /** @type {Record<string, unknown>} */ (operation).security = [{ TenantBearerKey: [] }];
  /** @type {Record<string, unknown>} */ (operation).requestBody = {
    required: true,
    content: {
      "application/octet-stream": { schema: { type: "string", format: "binary" } },
      "application/json": { schema: { $ref: "#/components/schemas/Example" } },
    },
  };
  operation.parameters = operation.parameters.filter((parameter) => !("$ref" in parameter));
  const generated = generateSDKContract(document, "").operations.readExample;
  assert.equal(generated.authentication, "bearer");
  assert.deepEqual(generated.request?.contentTypes, ["application/json", "application/octet-stream"]);
  assert.deepEqual(generated.request?.content["application/octet-stream"], { type: "string", format: "binary" });
});

test("rejects obsolete query authentication on application operations", () => {
  const document = exampleDocument();
  /** @type {Record<string, unknown>} */ (document.components.securitySchemes).TenantBearerKey = { type: "apiKey", in: "query", name: "key" };
  assert.throws(() => generateSDKContract(document, ""), /sdk_application_security_unsupported/);
});

test("inherits shared path parameters and resolves referenced requests and responses", () => {
  const document = exampleDocument();
  const path = document.paths["/example/{id}"];
  const operation = path.get;
  /** @type {Record<string, unknown>} */ (path).parameters = [
    { in: "query", name: "page", required: true, schema: { type: "string" } },
    { in: "header", name: "X-Trace-ID", required: true, schema: { type: "string" } },
  ];
  /** @type {Record<string, unknown>} */ (document.components).requestBodies = {
    Example: { required: true, content: { "application/json": { schema: { $ref: "#/components/schemas/Example" } } } },
  };
  /** @type {Record<string, unknown>} */ (document.components).responses = {
    Empty: { description: "Completed", headers: { "Cache-Control": { schema: { type: "string" } } } },
  };
  /** @type {Record<string, unknown>} */ (operation).requestBody = { $ref: "#/components/requestBodies/Example" };
  /** @type {Record<string, unknown>} */ (operation.responses)["204"] = { $ref: "#/components/responses/Empty" };
  const generated = generateSDKContract(document, "").operations.readExample;
  assert.deepEqual(generated.queryParameters, [{ name: "page", required: false, schema: { type: "integer" } }]);
  assert.deepEqual(generated.requestHeaders.map((parameter) => parameter.name), ["Accept", "X-Trace-ID"]);
  assert.equal(generated.request?.required, true);
  assert.deepEqual(generated.responses["204"], { contentTypes: [], headers: ["Cache-Control"], content: {} });
});

test("rejects invalid application mounts, missing schema definitions and duplicate media variants", () => {
  const document = exampleDocument();
  document["x-llm-proxy-sdk-application"].prefix = "https://example.com/api/llm";
  assert.throws(() => generateSDKContract(document, ""), /sdk_application_binding_invalid/);
  document["x-llm-proxy-sdk-application"].prefix = "/api/llm";
  document.components.schemas.MediaOperationRequest.oneOf.push({ $ref: "#/components/schemas/Example" });
  assert.throws(() => generateSDKContract(document, ""), /sdk_media_variant_duplicate/);
  document.components.schemas.MediaOperationRequest.oneOf.pop();
  delete /** @type {Record<string, unknown>} */ (document.components.schemas).Example;
  assert.throws(() => generateSDKContract(document, ""), /sdk_object_invalid: schema Example/);
});

test("SDK media declarations stay open without changing the server or attachment shapes", async () => {
  const source = await readFile(new URL("../docs/openapi.yaml", import.meta.url), "utf8");
  const document = /** @type {Record<string, any>} */ (load(source));
  const original = structuredClone(document.components.schemas);
  const { schemas } = generateSDKContract(document, source);
  assert.deepEqual(document.components.schemas, original);
  const declaration = { type: "string", minLength: 1, pattern: NONBLANK_PATTERN };
  for (const name of ["ImageMessageAttachment", "AudioMessageAttachment",
    "ImageAssetMessageAttachment", "AudioAssetMessageAttachment", "TenantAsset"]) {
    const field = original[name].properties.mime_type;
    if (name === "TenantAsset") {
      assert.ok(field.enum.length > 0);
    } else {
      const family = name.startsWith("Image") ? "Image" : "Audio";
      assert.equal(field.$ref, `#/components/schemas/${family}AttachmentMediaType`);
      assert.ok(original[`${family}AttachmentMediaType`].pattern);
    }
    original[name].properties.mime_type = declaration;
  }
  original.PublicProviderOffering.properties.image_mime_types.items = declaration;
  for (const name of Object.keys(schemas)) {
    assert.deepEqual(schemas[name], original[name], name);
  }
  const nonblank = new RegExp(schemas.TenantAsset.properties.mime_type.pattern);
  for (const value of ["", "   ", "\t\r\n", "\u0085\u00a0", "\u2003\u2028\u3000"]) {
    assert.equal(nonblank.test(value), false, JSON.stringify(value));
  }
  for (const value of ["unfamiliar", "Audio/X-Future; profile=MixedCase", " text/plain "]) {
    assert.equal(nonblank.test(value), true, value);
  }
});

test("the committed profile covers the current application operations and media variants", async () => {
  const source = await readFile(new URL("../docs/openapi.yaml", import.meta.url), "utf8");
  const profile = generateSDKContract(load(source), source);
  assert.equal(Object.keys(profile.operations).length, 32);
  assert.equal(profile.mediaVariants.length, 17);
  assert.equal(profile.operations.postV2Messages.path, "/v2");
  assert.equal(profile.operations.downloadTenantAsset.request, null);
  assert.equal(profile.operations.getProviderDiagnosticsHeaders.method, "HEAD");
  assert.ok(profile.operations.createTenantMediaOperation.request?.content["application/json"]);
  assert.deepEqual(JSON.parse(await readFile(new URL("../pkg/llmproxysdk/profile.json", import.meta.url), "utf8")), profile);
});
test("retains documented event contracts and their schemas", async () => {
  const source = await readFile(new URL("../docs/openapi.yaml", import.meta.url), "utf8");
  const profile = generateSDKContract(load(source), source);
  for (const [operation, schema] of [
    ["createChatCompletion", "OpenAIChatChunk"],
    ["createResponse", "OpenAIResponseEvent"],
  ]) {
    assert.equal(profile.operations[operation].responses["200"].eventContracts?.["text/event-stream"], schema);
    assert.ok(profile.schemas[schema]);
  }
});
