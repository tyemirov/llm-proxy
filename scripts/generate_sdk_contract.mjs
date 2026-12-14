// @ts-check

import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { load } from "js-yaml";

const DOCUMENT_PATH = new URL("../docs/openapi.yaml", import.meta.url);
const AUDIENCE_FIELD = "x-llm-proxy-sdk-audience";
const APPLICATION_FIELD = "x-llm-proxy-sdk-application";
const AUDIENCES = new Set(["application", "management", "mcp", "runtime"]);
const HTTP_METHODS = new Set(["get", "post", "put", "patch", "delete", "head", "options", "trace"]);
const MEDIA_DECLARATIONS = new Set([
  "ImageMessageAttachment", "AudioMessageAttachment",
  "ImageAssetMessageAttachment", "AudioAssetMessageAttachment", "TenantAsset",
]);

// Use Unicode White_Space explicitly because the SDK regex engines define \s differently.
export const NONBLANK_PATTERN = "[^\t-\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]";
const MEDIA_DECLARATION = { type: "string", minLength: 1, pattern: NONBLANK_PATTERN };

/** @param {{format?: string, contentEncoding?: string} | null} schema */
export function isBinarySchema(schema) {
  return schema?.format === "binary" || schema?.contentEncoding === "binary";
}

/** @typedef {Record<string, any>} JSONObject */
/** @typedef {{name: string, required: boolean, schema: JSONObject}} Parameter */
/** @typedef {{required: boolean, contentTypes: string[], content: JSONObject}} Request */
/** @typedef {{contentTypes: string[], headers: string[], content: JSONObject, eventContracts?: Record<string, string>}} Response */
/** @typedef {{method: string, path: string, authentication: string, pathParameters: Parameter[], queryParameters: Parameter[], requestHeaders: Parameter[], request: Request | null, responses: Record<string, Response>}} Operation */
/** @typedef {{$ref: string}} SchemaReference */
/** @typedef {{code: string, message: string, request_id: string}} ApplicationHeadErrorHeaders */
/** @typedef {{sha256: string, application: {prefix: string, authorization: string, error: SchemaReference, headErrorHeaders: ApplicationHeadErrorHeaders}, operations: Record<string, Operation>, mediaVariants: string[], schemas: JSONObject}} SDKContract */

/** @param {unknown} value @param {string} context @returns {JSONObject} */
function object(value, context) {
  if (value === null || typeof value !== "object" || Array.isArray(value)) {
    throw new Error(`sdk_object_invalid: ${context}`);
  }
  return /** @type {JSONObject} */ (value);
}

/** @param {JSONObject} document @param {unknown} input @returns {JSONObject} */
function dereference(document, input) {
  let value = object(input, "reference");
  const visited = new Set();
  while (Object.hasOwn(value, "$ref")) {
    const reference = value.$ref;
    if (typeof reference !== "string" || !reference.startsWith("#/") || visited.has(reference)) {
      throw new Error(`sdk_reference_invalid: ${String(reference)}`);
    }
    visited.add(reference);
    let target = document;
    for (const segment of reference.slice(2).split("/")) {
      const key = segment.replaceAll("~1", "/").replaceAll("~0", "~");
      target = object(target[key], reference);
    }
    value = target;
  }
  return value;
}

/** @param {JSONObject} representation @returns {JSONObject} */
function contentSchemas(representation) {
  const content = object(representation.content ?? {}, "content");
  return Object.fromEntries(Object.keys(content).sort().map((mime) => [
    mime, object(content[mime], mime).schema ?? {},
  ]));
}

/** @param {JSONObject} document @param {JSONObject} operation @returns {{kind: string, credentials: Set<string>}} */
function authentication(document, operation) {
  const requirements = operation.security ?? document.security ?? [];
  if (!Array.isArray(requirements)) throw new Error("sdk_security_invalid");
  if (requirements.length === 0) return { kind: "none", credentials: new Set() };
  const kinds = new Set();
  const credentials = new Set();
  for (const requirement of requirements) {
    for (const name of Object.keys(object(requirement, "security requirement"))) {
      const scheme = object(document.components?.securitySchemes?.[name], `security scheme ${name}`);
      if (scheme.type === "http" && String(scheme.scheme).toLowerCase() === "bearer") {
        kinds.add("bearer");
        credentials.add("header:authorization");
      } else {
        throw new Error(`sdk_application_security_unsupported: ${name}`);
      }
    }
  }
  if (kinds.size !== 1) throw new Error("sdk_security_ambiguous");
  return { kind: [...kinds][0], credentials };
}

/** @param {JSONObject} document @param {JSONObject} pathItem @param {JSONObject} operation @param {Set<string>} credentials */
function parameters(document, pathItem, operation, credentials) {
  /** @type {Map<string, JSONObject>} */
  const merged = new Map();
  for (const parameterInput of [...(pathItem.parameters ?? []), ...(operation.parameters ?? [])]) {
    const parameter = dereference(document, parameterInput);
    if (typeof parameter.name !== "string" || !["path", "query", "header", "cookie"].includes(parameter.in)) {
      throw new Error("sdk_parameter_invalid");
    }
    const identity = parameter.in === "header"
      ? `header:${parameter.name.toLowerCase()}`
      : `${parameter.in}:${parameter.name}`;
    if (!credentials.has(identity)) merged.set(identity, parameter);
  }
  /** @param {string} location @returns {Parameter[]} */
  const select = (location) => [...merged.values()]
    .filter((parameter) => parameter.in === location)
    .map((parameter) => ({
      name: parameter.name,
      required: parameter.required === true,
      schema: parameter.schema ?? {},
    }))
    .sort((left, right) => left.name.localeCompare(right.name, "en"));
  return { pathParameters: select("path"), queryParameters: select("query"), requestHeaders: select("header") };
}

/** @param {JSONObject} document @param {Record<string, Operation>} operations @param {string[]} mediaVariants @param {SchemaReference} applicationError */
function reachableSchemas(document, operations, mediaVariants, applicationError) {
  const definitions = object(document.components?.schemas, "components.schemas");
  /** @type {JSONObject} */
  const schemas = {};
  const pending = [...mediaVariants];
  for (const operation of Object.values(operations)) {
    for (const response of Object.values(operation.responses)) {
      pending.push(...Object.values(response.eventContracts ?? {}));
    }
  }
  /** @param {unknown} value */
  function collect(value) {
    if (Array.isArray(value)) {
      value.forEach(collect);
    } else if (value !== null && typeof value === "object") {
      const entry = /** @type {JSONObject} */ (value);
      if (typeof entry.$ref === "string") {
        if (!entry.$ref.startsWith("#/components/schemas/")) {
          throw new Error(`sdk_schema_reference_invalid: ${entry.$ref}`);
        }
        pending.push(entry.$ref.slice("#/components/schemas/".length));
      }
      Object.values(entry).forEach(collect);
    }
  }
  collect(operations);
  collect(applicationError);
  while (pending.length > 0) {
    const name = /** @type {string} */ (pending.pop());
    if (Object.hasOwn(schemas, name)) continue;
    const schema = structuredClone(object(definitions[name], `schema ${name}`));
    // The API owns the format lists. SDKs require a declaration and retain the surrounding schema.
    if (MEDIA_DECLARATIONS.has(name)) {
      schema.properties.mime_type = { ...MEDIA_DECLARATION };
    } else if (name === "PublicProviderOffering") {
      schema.properties.image_mime_types.items = { ...MEDIA_DECLARATION };
    }
    schemas[name] = schema;
    collect(schema);
  }
  return Object.fromEntries(Object.keys(schemas).sort().map((name) => [name, schemas[name]]));
}

/** Derive the SDK profile from the canonical OpenAPI document.
 * @param {unknown} input @param {string} source @returns {SDKContract}
 */
export function generateSDKContract(input, source) {
  const document = object(input, "document");
  if (document.openapi !== "3.1.0") throw new Error("sdk_openapi_version_invalid");
  const application = object(document[APPLICATION_FIELD], APPLICATION_FIELD);
  if (typeof application.prefix !== "string" || !/^\/[a-z0-9/-]+$/.test(application.prefix)
    || application.prefix.endsWith("/") || application.authorization !== "bearer") {
    throw new Error("sdk_application_binding_invalid");
  }
  const applicationError = application.error?.$ref;
  if (typeof applicationError !== "string" || !applicationError.startsWith("#/components/schemas/")) {
    throw new Error("sdk_application_error_reference_invalid");
  }
  const error = { $ref: applicationError };
  const { code, message, request_id } = object(application.headErrorHeaders, "application HEAD error headers");
  const headers = [code, message, request_id];
  if (headers.some((header) => typeof header !== "string" || !/^[a-z][a-z0-9-]+$/i.test(header))) {
    throw new Error("sdk_application_head_error_headers_invalid");
  }
  if (new Set(headers.map((header) => header.toLowerCase())).size !== headers.length) {
    throw new Error("sdk_application_head_error_header_duplicate");
  }
  const headErrorHeaders = { code, message, request_id };
  const paths = object(document.paths, "paths");
  /** @type {Record<string, Operation>} */
  const operations = {};
  const identifiers = new Set();
  for (const path of Object.keys(paths).sort()) {
    const pathItem = dereference(document, paths[path]);
    for (const method of Object.keys(pathItem).filter((key) => HTTP_METHODS.has(key)).sort()) {
      const operation = object(pathItem[method], `${method} ${path}`);
      const identifier = operation.operationId;
      if (typeof identifier !== "string" || identifier.length === 0) throw new Error("sdk_operation_id_invalid");
      if (identifiers.has(identifier)) throw new Error(`sdk_operation_id_duplicate: ${identifier}`);
      identifiers.add(identifier);
      if (!AUDIENCES.has(operation[AUDIENCE_FIELD])) {
        throw new Error(`sdk_operation_audience_invalid: ${identifier}`);
      }
      if (operation[AUDIENCE_FIELD] !== "application") continue;
      const security = authentication(document, operation);
      /** @type {Request | null} */
      let request = null;
      if (operation.requestBody) {
        const body = dereference(document, operation.requestBody);
        const content = contentSchemas(body);
        request = { required: body.required === true, contentTypes: Object.keys(content), content };
      }
      /** @type {Record<string, Response>} */
      const responses = {};
      for (const status of Object.keys(object(operation.responses, `responses ${identifier}`)).sort()) {
        const response = dereference(document, operation.responses[status]);
        const content = contentSchemas(response);
        responses[status] = { contentTypes: Object.keys(content), headers: Object.keys(response.headers ?? {}).sort(), content };
        const events = Object.fromEntries(Object.keys(content).flatMap((mediaType) => {
          const schema = response.content[mediaType]["x-event-contract"];
          if (schema === undefined) return [];
          if (typeof schema !== "string" || schema.length === 0) throw new Error(`sdk_event_contract_invalid: ${identifier}`);
          return [[mediaType, schema]];
        }));
        if (Object.keys(events).length > 0) responses[status].eventContracts = events;
      }
      operations[identifier] = {
        method: method.toUpperCase(), path, authentication: security.kind,
        ...parameters(document, pathItem, operation, security.credentials),
        request, responses,
      };
    }
  }
  const mediaRequest = object(document.components?.schemas?.MediaOperationRequest, "MediaOperationRequest");
  if (!Array.isArray(mediaRequest.oneOf)) throw new Error("sdk_media_variants_invalid");
  const mediaVariants = mediaRequest.oneOf.map((variant) => {
    const reference = object(variant, "media variant").$ref;
    if (typeof reference !== "string" || !reference.startsWith("#/components/schemas/")) {
      throw new Error("sdk_media_variant_reference_invalid");
    }
    return reference.slice("#/components/schemas/".length);
  }).sort();
  if (new Set(mediaVariants).size !== mediaVariants.length) throw new Error("sdk_media_variant_duplicate");
  return {
    sha256: createHash("sha256").update(source).digest("hex"),
    application: { prefix: application.prefix, authorization: application.authorization, error, headErrorHeaders },
    operations: Object.fromEntries(Object.keys(operations).sort().map((identifier) => [identifier, operations[identifier]])),
    mediaVariants, schemas: reachableSchemas(document, operations, mediaVariants, error),
  };
}

/** Read the current OpenAPI contract for SDK generation and conformance. */
export async function readSDKContract() {
  const source = await readFile(DOCUMENT_PATH, "utf8");
  return generateSDKContract(load(source), source);
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  if (process.argv.length > 2) throw new Error("usage: node scripts/generate_sdk_contract.mjs");
  process.stdout.write(JSON.stringify(await readSDKContract()) + "\n");
}
