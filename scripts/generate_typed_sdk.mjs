// @ts-check

import { execFileSync } from "node:child_process";
import { isBinarySchema } from "./generate_sdk_contract.mjs";

/** @typedef {Record<string, any>} Schema */
/** @typedef {{ name: string, required: boolean, schema: Schema }} Parameter */
/** @typedef {{ request: null|{ required: boolean, content: Record<string, Schema> }, responses: Record<string,{ content: Record<string, Schema> }>, pathParameters: Parameter[], queryParameters: Parameter[], requestHeaders: Parameter[] }} Binding */
/** @typedef {{ operations: Record<string, Binding>, schemas: Record<string, Schema> }} Profile */

const generated = "Generated from OpenAPI by scripts/generate_typed_sdk.mjs.";
const json = "application/json";
const multipart = "multipart/form-data";
const stream = "text/event-stream";
const parameterGroups = [
  /** @type {const} */ (["path", "pathParameters"]),
  /** @type {const} */ (["query", "queryParameters"]),
  /** @type {const} */ (["headers", "requestHeaders"]),
];

/** @param {string} value */
const pascal = (value) => value.split(/[^a-zA-Z0-9]+/).map((part) => part.slice(0, 1).toUpperCase() + part.slice(1)).join("");
/** @param {string} value */
const goField = (value) => pascal(value).replace(/Id(?=$|[A-Z])|Url(?=$|[A-Z])|Mime(?=$|[A-Z])|Json(?=$|[A-Z])/g, (part) => part.toUpperCase());
/** @param {Schema} schema */
const reference = (schema) => schema.$ref?.split("/").at(-1);
/** @param {Parameter[]} parameters */
const parameterSchema = (parameters) => ({
  properties: Object.fromEntries(parameters.map(({ name, schema }) => [name, schema])),
  required: parameters.filter(({ required }) => required).map(({ name }) => name),
});

/** @param {Schema} schema @param {Record<string, Schema>} schemas @param {Set<string>} [seen] @returns {Schema} */
function mergeObject(schema, schemas, seen = new Set()) {
  const name = reference(schema);
  if (name) {
    if (seen.has(name)) throw new Error(`circular allOf model ${name}`);
    return mergeObject(schemas[name], schemas, new Set([...seen, name]));
  }
  const fragments = (schema.allOf ?? []).map((/** @type {Schema} */ branch) => mergeObject(branch, schemas, seen));
  return {
    ...schema,
    properties: Object.assign({}, ...fragments.map((/** @type {Schema} */ fragment) => fragment.properties), schema.properties),
    required: [...new Set(fragments.flatMap((/** @type {Schema} */ fragment) => fragment.required ?? []).concat(schema.required ?? []))],
  };
}

/** @param {Schema} schema @param {Record<string, Schema>} schemas @returns {boolean} */
function nullable(schema, schemas) {
  const name = reference(schema);
  if (name) return nullable(schemas[name], schemas);
  return schema.type === "null" || schema.type?.includes?.("null") || schema.const === null
    || (schema.oneOf ?? schema.anyOf ?? []).some((/** @type {Schema} */ option) => option.type === "null" || option.const === null);
}

/** @param {Binding} binding */
function successRepresentations(binding) {
  return Object.entries(binding.responses).filter(([status]) => /^2\d\d$/.test(status)).flatMap(([status, response]) => {
    const mediaTypes = Object.entries(response.content);
    return mediaTypes.length ? mediaTypes.map(([mediaType, schema]) => ({ status, mediaType, schema })) : [{ status, mediaType: "", schema: {} }];
  });
}

/** @param {Schema} schema @returns {string} */
function tsType(schema) {
  if (reference(schema)) return reference(schema);
  if (Object.hasOwn(schema, "const")) return JSON.stringify(schema.const);
  if (schema.enum) return schema.enum.map((/** @type {unknown} */ entry) => JSON.stringify(entry)).join(" | ");
  if (schema.oneOf || schema.anyOf) return (schema.oneOf ?? schema.anyOf).map(tsType).join(" | ");
  if (schema.allOf && !schema.properties) return schema.allOf.map((/** @type {Schema} */ value) => `(${tsType(value)})`).join(" & ");
  if (Array.isArray(schema.type)) return schema.type.map((/** @type {string} */ type) => tsType({ ...schema, type })).join(" | ");
  if (schema.properties) return `{ ${Object.entries(/** @type {Record<string, Schema>} */ (schema.properties)).map(([key, value]) =>
    `readonly ${JSON.stringify(key)}${schema.required?.includes(key) ? "" : "?"}: ${tsType(value)}`).join("; ")} }`;
  if (schema.type === "array") return `ReadonlyArray<${tsType(schema.items ?? {})}>`;
  if (schema.type === "object" && schema.additionalProperties && schema.additionalProperties !== true) return `Readonly<Record<string, ${tsType(schema.additionalProperties)}>>`;
  if (schema.type === "integer") return schema.format === "int64" || schema.format === "uint64" ? "number | bigint" : "number";
  if (["null", "number", "string", "boolean"].includes(schema.type)) return schema.type;
  return "JSONValue";
}

/** @param {Profile} profile */
export function nodeModels(profile) {
  const lines = [
    `// ${generated}`, 'import type { JSONValue, MultipartPart } from "./index.js";',
    'import type { BufferedEventStream } from "./typed.js";', "",
    ...Object.entries(profile.schemas).map(([name, schema]) => `export type ${name} = ${tsType(mergeObjectForType(schema, profile.schemas))};`),
    "", "export interface OperationTypes {",
  ];
  for (const [operationId, operation] of Object.entries(profile.operations)) {
    const body = operation.request?.content ?? {};
    const bodyTypes = Object.entries(body).map(([mediaType, schema]) => {
      if (mediaType === json && reference(schema)) return `{ json: ${tsType(schema)} }`;
      if (mediaType === multipart) return "{ multipart: readonly MultipartPart[] }";
      return mediaType === json && !isBinarySchema(schema) ? "{ json: JSONValue } | { base64: string }" : "{ base64: string } | { text: string }";
    });
    if (operationId === "postSystemOne") bodyTypes.push("{ base64: string }");
    const inputFields = parameterGroups.flatMap(([field, key]) => {
      const parameters = operation[key];
      if (parameters.length === 0) return `${field}?: never`;
      const optional = parameters.some(({ required }) => required) ? "" : "?";
      return `${field}${optional}: ${tsType(parameterSchema(parameters))}`;
    });
    const outcome = successRepresentations(operation).map(({ status, mediaType, schema }) => {
      let value = "Uint8Array";
      if (mediaType === "") value = "undefined";
      else if (!isBinarySchema(schema)) {
        if (mediaType === json) value = tsType(schema);
        else if (mediaType === stream) value = "BufferedEventStream";
        else if (mediaType.startsWith("text/") || mediaType === "application/xml") value = "string";
      }
      return `{ status: ${status}; mediaType: ${JSON.stringify(mediaType)}; value: ${value} }`;
    });
    lines.push(`  ${operationId}: {`,
      `    input: { ${inputFields.join("; ")}; body${operation.request?.required ? "" : "?"}: ${[...new Set(bodyTypes)].join(" | ") || "never"}; contentType?: string; signal?: AbortSignal };`,
      `    outcome: ${outcome.join(" | ")};`, "  };");
  }
  return [...lines, "}", ""].join("\n");
}

/** @param {Schema} schema @param {Record<string, Schema>} schemas */
function mergeObjectForType(schema, schemas) {
  if (schema.allOf && Object.keys(mergeObject(schema, schemas).properties).length > 0) {
    return mergeObject(schema, schemas);
  }
  return schema;
}

/** @param {Profile} profile */
export function goModels(profile) {
  /** @param {Schema} schema @returns {string} */
  function goType(schema) {
    if (reference(schema)) return reference(schema);
    const alternatives = schema.oneOf ?? schema.anyOf;
    if (alternatives?.some((/** @type {Schema} */ variant) => variant.type === "null" || variant.const === null)) {
      const present = alternatives.filter((/** @type {Schema} */ variant) => variant.type !== "null" && variant.const !== null);
      if (present.length === 1) return goType(present[0]);
    }
    if (Array.isArray(schema.type)) {
      const present = schema.type.filter((type) => type !== "null");
      if (present.length === 1) return goType({ ...schema, type: present[0] });
    }
    if (schema.type === "array") return `[]${goType(schema.items ?? {})}`;
    if (schema.type === "integer") return "int64";
    if (schema.type === "number") return "json.Number";
    if (schema.type === "boolean" || typeof schema.const === "boolean") return "bool";
    if (schema.type === "string" || typeof schema.const === "string" || schema.enum?.every((/** @type {unknown} */ value) => typeof value === "string")) return "string";
    if (schema.type === "object" && schema.additionalProperties && schema.additionalProperties !== true && !schema.properties) return `map[string]${goType(schema.additionalProperties)}`;
    const merged = mergeObject(schema, profile.schemas);
    return Object.keys(merged.properties).length > 0 ? goRecord(merged) : "json.RawMessage";
  }
  /** @param {Schema} schema @returns {string} */
  function goRecord(schema) {
    const properties = Object.entries(/** @type {Record<string, Schema>} */ (schema.properties));
    if (properties.length === 0) return "NoFields";
    const fields = properties.map(([name, property]) => {
      const required = schema.required?.includes(name);
      const type = goType(property);
      const fieldType = required && !nullable(property, profile.schemas) ? type : `Field[${type}]`;
      return `  ${goField(name)} ${fieldType} \`json:"${name}${required ? "" : ",omitzero"}"\``;
    });
    return `struct {\n${fields.join("\n")}\n}`;
  }
  const lines = [`// Code generated by scripts/generate_typed_sdk.mjs. DO NOT EDIT.`, "", "package llmproxysdk", "", 'import "encoding/json"', ""];
  /** @param {string} name @param {Schema} schema */
  function writeModel(name, schema) {
    const type = goType(schema);
    if (type === "json.RawMessage" && (schema.oneOf || schema.anyOf)) {
      lines.push(`// ${name} holds one of the representations declared in OpenAPI.`, `type ${name} struct { JSONUnion }`, "");
      for (const [index, option] of (schema.oneOf ?? schema.anyOf).entries()) {
        const variant = reference(option);
        if (!variant) continue;
        const suffix = variant === name ? `Variant${index + 1}` : variant;
        lines.push(`// New${name}From${suffix} selects the ${variant} representation.`,
          `func New${name}From${suffix}(value ${variant}) (${name}, error) {`,
          "  encoded, err := makeJSONUnion(value)", `  return ${name}{encoded}, err`, "}", "",
          `// As${suffix} decodes the union as ${variant}.`,
          `func (value ${name}) As${suffix}() (${variant}, error) {`,
          `  return decodeJSONUnion[${variant}](value.JSONUnion, ${JSON.stringify(variant)})`, "}", "");
      }
    } else {
      lines.push(`// ${name} is the OpenAPI ${name} schema.`, `type ${name} ${type === "json.RawMessage" ? "= " : ""}${type}`, "");
    }
  }
  for (const [name, schema] of Object.entries(profile.schemas)) writeModel(name, schema);
  /** @type {string[]} */ const entries = [];
  /** @type {string[]} */ const failureDecoders = [];
  for (const [operationId, operation] of Object.entries(profile.operations)) {
    const name = pascal(operationId);
    const [pathType, queryType, headerType] = parameterGroups.map(([group, key]) => {
      if (operation[key].length === 0) return "NoFields";
      const typeName = `${name}${pascal(group)}Fields`;
      lines.push(`// ${typeName} contains the declared ${group} fields.`, `type ${typeName} ${goRecord(parameterSchema(operation[key]))}`, "");
      return typeName;
    });
    const bodies = operation.request?.content ?? {};
    let input = "NoBody";
    if (bodies[json]) input = reference(bodies[json]) ?? `${name}Body`;
    if (bodies[json] && !reference(bodies[json]) && Object.keys(bodies).length === 1) {
      lines.push(`// ${input} is the JSON request for ${operationId}.`, `type ${input} ${goType(bodies[json])}`, "");
    }
    if (bodies[multipart]) input = bodies[json] ? `JSONOrMultipart[${input}]` : "MultipartBody";
    if (Object.keys(bodies).some((mediaType) => mediaType !== json && mediaType !== multipart)) input = "BinaryBody";
    const successes = successRepresentations(operation);
    const finalJSON = successes.find(({ status, mediaType, schema }) => status !== "202" && mediaType === json && !isBinarySchema(schema));
    let result = finalJSON ? goType(finalJSON.schema) : "NoBody";
    if (finalJSON && (finalJSON.schema.oneOf ?? finalJSON.schema.anyOf)?.every(reference)) {
      result = `${name}ResponseBody`;
      writeModel(result, finalJSON.schema);
    }
    const decoders = Object.entries(operation.responses).flatMap(([status, response]) => {
      if (!/^[45]\d\d$/.test(status)) return [];
      const schema = response.content[json];
      if (!schema) return [];
      let failure = goType(schema);
      if ((schema.oneOf ?? schema.anyOf)?.every(reference)) {
        failure = `${name}Status${status}Error`;
        writeModel(failure, schema);
      }
      return `${status}: decodeErrorModel[${failure}],`;
    });
    if (decoders.length) failureDecoders.push(`${name}: {${decoders.join(" ")}},`);
    const pending = successes.find(({ status, mediaType }) => status === "202" && mediaType === json);
    const pendingType = pending ? goType(pending.schema) : "NoBody";
    const inputName = `${name}Input`;
    lines.push(`// ${inputName} contains the request fields for ${operationId}.`,
      `type ${inputName} = TypedRequest[${pathType}, ${queryType}, ${headerType}, ${input}]`, "",
      `// ${name}Result contains the typed response representations of ${operationId}.`,
      `type ${name}Result = TypedResult[${result}, ${pendingType}]`, "",
      `// Typed${name} executes ${operationId} with its declared input and result types.`,
      `var Typed${name} = typedOperation[${pathType}, ${queryType}, ${headerType}, ${input}, ${result}, ${pendingType}]{id: ${name}}`, "");
    entries.push(`  ${name}: Typed${name}.callWire,`);
  }
  lines.push("var typedWireCalls = map[Operation]typedWireCall{", ...entries, "}", "",
    "var typedErrorDecoders = map[Operation]map[int]func(Response) (any, error){", ...failureDecoders, "}", "");
  return execFileSync(process.env.GOFMT || "gofmt", { encoding: "utf8", input: lines.join("\n") });
}
