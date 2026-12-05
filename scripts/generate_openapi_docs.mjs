// @ts-check

import { createHash } from "node:crypto";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { dirname } from "node:path";
import { load } from "js-yaml";
import {
  assertPublicDocumentShell,
  LOOPAWARE_PIXEL_URL,
  renderPublicFooter,
  renderPublicHeader,
  renderPublicShellHeadAssets,
} from "./public_site_shell.mjs";

const CONTRACT_PATH = "docs/openapi.yaml";
const OUTPUT_PATH = "site/docs/index.html";
const PUBLIC_URL = "https://llm-proxy.mprlab.com/docs/";
const API_ORIGIN = "https://llm-proxy-api.mprlab.com";
const SOURCE_URL = "https://github.com/tyemirov/llm-proxy/blob/master/docs/openapi.yaml";
const PUBLIC_SCHEMA_PATH = "/openapi.yaml";
const DOWNLOAD_FILENAME = "llm-proxy-openapi.yaml";
const REFERENCE_ASSET_VERSION = "20261204referencefixes";
const HTTP_METHODS = new Set(["get", "post", "put", "delete", "patch", "head", "options", "trace"]);
const CHECK_ARGUMENT = "--check";
const ANTHROPIC_OPERATION = "createAnthropicMessage";
const PUBLIC_CATALOG_OPERATION = "getPublicCapabilities";
const OPENAI_OPERATIONS = new Map([
  ["createChatCompletion", "Create a chat completion"],
  ["createResponse", "Create a response"],
  ["listClientModels", "List tenant models"],
  ["createTranscription", "Transcribe audio"],
]);
const FEATURED_PROXY_OPERATIONS = new Set([PUBLIC_CATALOG_OPERATION, "postV2Messages", "getHealth"]);

/** @typedef {{ path: string, method: string, operationId: string, operation: Record<string, unknown> }} Operation */

const exampleModel = "openai/gpt-6.2-sol";
const examplePrompt = "Reply with Hello.";
const exampleMessages = [{ role: "user", content: examplePrompt }];
/** @type {Map<string, { request: Record<string, unknown>, response: string | Record<string, unknown> }>} */
const textExamples = new Map([
  ["createChatCompletion", {
    request: { model: exampleModel, messages: exampleMessages },
    response: { id: "chatcmpl-example", choices: [{ message: { role: "assistant", content: "Hello." }, finish_reason: "stop" }] },
  }],
  ["createResponse", {
    request: { model: exampleModel, input: examplePrompt },
    response: { id: "resp_example", status: "completed", output: [{ type: "message", content: [{ type: "output_text", text: "Hello." }] }] },
  }],
  [ANTHROPIC_OPERATION, {
    request: { model: exampleModel, max_tokens: 64, messages: exampleMessages },
    response: {
      id: "msg_example",
      type: "message",
      role: "assistant",
      model: exampleModel,
      content: [{ type: "text", text: "Hello." }],
      stop_reason: "end_turn",
      stop_sequence: null,
      usage: { input_tokens: 12, output_tokens: 2 },
    },
  }],
  ["postV2Messages", {
    request: { messages: exampleMessages },
    response: "Hello.",
  }],
]);

const unexpectedArguments = process.argv.slice(2).filter((argument) => argument !== CHECK_ARGUMENT);
if (unexpectedArguments.length > 0) {
  throw new Error(`openapi_docs_unknown_argument: ${unexpectedArguments.join(",")}`);
}

const contractSource = await readFile(CONTRACT_PATH, "utf8");
const parsedDocument = load(contractSource);
const document = objectValue(parsedDocument, "document");
validateDocument(document);
const sourceDigest = createHash("sha256").update(contractSource).digest("hex");
const renderedDocument = renderDocument(document, sourceDigest, contractSource);

if (process.argv.includes(CHECK_ARGUMENT)) {
  const committedDocument = await readFile(OUTPUT_PATH, "utf8").catch(() => "");
  if (committedDocument !== renderedDocument) {
    throw new Error(`openapi_docs_out_of_date: run node scripts/generate_openapi_docs.mjs`);
  }
  console.log(`verified ${OUTPUT_PATH} from ${CONTRACT_PATH}`);
} else {
  await mkdir(dirname(OUTPUT_PATH), { recursive: true });
  await writeFile(OUTPUT_PATH, renderedDocument, "utf8");
  console.log(`generated ${OUTPUT_PATH} from ${CONTRACT_PATH}`);
}

/**
 * @param {Record<string, unknown>} document
 */
function validateDocument(document) {
  if (document.openapi !== "3.1.0") {
    throw new Error(`openapi_docs_version_invalid: ${String(document.openapi)}`);
  }
  const servers = arrayValue(document.servers, "servers");
  if (servers.length !== 1 || objectValue(servers[0], "servers[0]").url !== API_ORIGIN) {
    throw new Error("openapi_docs_server_invalid");
  }
  const operations = documentOperations(document);
  const operationIDs = operations.map((operation) => operation.operationId);
  if (new Set(operationIDs).size !== operationIDs.length) {
    throw new Error("openapi_docs_duplicate_operation_id");
  }
  for (const operation of operations) {
    if (Object.keys(objectValue(operation.operation.responses, `${operation.operationId}.responses`)).length === 0) {
      throw new Error(`openapi_docs_responses_missing: operation=${operation.operationId}`);
    }
  }
  const v2Operation = operations.find((operation) => operation.operationId === "postV2Messages");
  if (!v2Operation) {
    throw new Error("openapi_docs_v2_operation_missing");
  }
  const v2RequestSchema = operationRequestSchema(document, v2Operation.operation);
  const v2Properties = objectValue(v2RequestSchema.properties, "postV2Messages.properties");
  if (!Object.hasOwn(v2Properties, "reasoning_effort")) {
    throw new Error("openapi_docs_v2_reasoning_effort_missing");
  }
  const catalog = operations.find((item) => item.operationId === PUBLIC_CATALOG_OPERATION);
  if (catalog?.method !== "get" || arrayValue(catalog.operation.security, "public catalog security").length !== 0) {
    throw new Error("openapi_docs_public_catalog_must_allow_anonymous_get");
  }
}

/**
 * @param {Record<string, unknown>} document
 * @param {string} sourceDigest
 * @param {string} contractSource
 * @returns {string}
 */
function renderDocument(document, sourceDigest, contractSource) {
  const info = objectValue(document.info, "info");
  const title = "LLM Proxy API Reference | OpenAI and Anthropic";
  const description = "API reference for OpenAI-compatible Chat Completions and Responses, Anthropic Messages, and LLM Proxy native operations for text and media.";
  const operations = documentOperations(document);
  const operationMarkup = renderProtocolOperations(document, operations);
  const renderedDocument = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>${title}</title>
    <meta name="description" content="${description}">
    <link rel="canonical" href="${PUBLIC_URL}">
    <meta property="og:title" content="${title}">
    <meta property="og:description" content="${description}">
    <meta property="og:type" content="website">
    <meta property="og:url" content="${PUBLIC_URL}">
    <meta name="twitter:card" content="summary">
    <meta name="openapi-source-sha256" content="${sourceDigest}">
    <link rel="icon" type="image/svg+xml" href="/assets/llm-proxy/img/favicon.svg">
${renderPublicShellHeadAssets()}
    <script defer src="${LOOPAWARE_PIXEL_URL}"></script>
    <link rel="stylesheet" href="/assets/llm-proxy/styles.css">
    <link rel="stylesheet" href="/assets/llm-proxy/resources.css?v=${REFERENCE_ASSET_VERSION}">
    <script type="module" src="/assets/llm-proxy/js/ui/apiReference.js?v=${REFERENCE_ASSET_VERSION}"></script>
  </head>
  <body class="resource-page api-reference-page" data-openapi-source-sha256="${sourceDigest}">
${renderPublicHeader()}
    <main class="resource-shell resource-article api-reference" data-api-reference>
      <section id="openapi-schema" class="resource-hero">
        <p class="eyebrow">Canonical API contract</p>
        <h1>${escapeHTML(String(info.title))}</h1>
        <p class="resource-deck">Browse OpenAI, Anthropic, and LLM Proxy endpoints. Expand an operation for its authentication, request fields, and responses.</p>
        <div class="api-contract-meta" aria-label="Contract provenance">
          <span>OpenAPI ${escapeHTML(String(document.openapi))}</span>
          <span>API server ${escapeHTML(API_ORIGIN)}</span>
        </div>
        <div class="resource-actions" aria-label="OpenAPI schema actions">
          <a class="resource-button" href="${PUBLIC_SCHEMA_PATH}" download="${DOWNLOAD_FILENAME}">Download YAML</a>
          <a class="resource-button" href="#openapi-yaml">View YAML</a>
          <a class="resource-link" href="${SOURCE_URL}">View committed source</a>
        </div>
        <p>Use the <a href="/developers/">developer quickstarts</a> to configure your <a href="/developers/#openai-client">OpenAI SDK</a>, <a href="/developers/#anthropic-client">Anthropic SDK</a>, or <a href="/developers/#clients">LLM Proxy client</a>.</p>
      </section>
      <section id="api-operations" aria-labelledby="operation-index-title">
        <h2 id="operation-index-title">Browse operations</h2>
        <nav class="api-protocol-navigation" aria-label="Client protocols">
          <a href="#api-openai">OpenAI</a>
          <a href="#api-anthropic">Anthropic</a>
          <a href="#api-llm-proxy">LLM Proxy</a>
        </nav>
        <label class="api-search" hidden>
          <span>Search operations</span>
          <input type="search" placeholder="Method, path, or name">
        </label>
        <p class="api-search-status" role="status" data-api-search-status></p>
      </section>
      ${operationMarkup}
      <details class="api-document-source">
        <summary>OpenAPI YAML</summary>
        <section id="openapi-yaml" aria-labelledby="openapi-yaml-title">
          <h2 id="openapi-yaml-title">Canonical OpenAPI source</h2>
          <p>${escapeHTML(String(info.description))}</p>
          <p>Source SHA-256 <code>${sourceDigest}</code></p>
          <pre class="api-schema-source" tabindex="0"><code>${escapeHTML(contractSource)}</code></pre>
        </section>
      </details>
    </main>
${renderPublicFooter()}
  </body>
</html>
`;
  assertPublicDocumentShell(renderedDocument, PUBLIC_URL);
  return renderedDocument;
}

/**
 * @param {Record<string, unknown>} document
 * @param {Operation[]} operations
 */
function renderProtocolOperations(document, operations) {
  /** @type {Operation[]} */
  const openai = [];
  /** @type {Operation[]} */
  const anthropic = [];
  /** @type {Operation[]} */
  const featured = [];
  /** @type {Map<string, Operation[]>} */
  const proxyCategories = new Map();
  for (const item of operations) {
    if (OPENAI_OPERATIONS.has(item.operationId)) {
      openai.push(item);
    } else if (item.operationId === ANTHROPIC_OPERATION) {
      anthropic.push(item);
    } else if (FEATURED_PROXY_OPERATIONS.has(item.operationId)) {
      featured.push(item);
    } else {
      const category = proxyCategory(item);
      const items = proxyCategories.get(category) || [];
      items.push(item);
      proxyCategories.set(category, items);
    }
  }
  /** @param {Operation[]} items */
  const renderItems = (items) => items.map((item) => renderOperation(document, item)).join("\n");
  const categories = [...proxyCategories].map(([category, items]) => `<details class="api-operation-category" data-api-category>
          <summary>${escapeHTML(category)} <span class="api-category-count">${items.length}</span></summary>
          ${renderItems(items)}
        </details>`).join("\n        ");
  return `<section id="api-openai" class="api-protocol-section" aria-labelledby="api-openai-title" data-api-protocol>
        <h2 id="api-openai-title">OpenAI</h2>
        <p>Chat Completions, Responses, model listing, and audio transcription. <a href="/developers/#openai-client">OpenAI SDK setup</a></p>
        ${renderItems(openai)}
      </section>
      <section id="api-anthropic" class="api-protocol-section" aria-labelledby="api-anthropic-title" data-api-protocol>
        <h2 id="api-anthropic-title">Anthropic</h2>
        <p>For Messages, select the <code>id</code> of a record with <code>llm_proxy_text_offering</code> in the <a href="#operation-listClientModels">tenant model list</a>. The example selects an OpenAI offering. <a href="/developers/#anthropic-client">Anthropic SDK setup</a></p>
        ${renderItems(anthropic)}
      </section>
      <section id="api-llm-proxy" class="api-protocol-section" aria-labelledby="api-llm-proxy-title" data-api-protocol>
        <h2 id="api-llm-proxy-title">LLM Proxy</h2>
        <p>Discover public capabilities, send native messages, or browse media, recovery, and management operations. <a href="/developers/#clients">LLM Proxy SDK setup</a></p>
        ${renderItems(featured)}
        ${categories}
      </section>`;
}

/** @param {Operation} item */
function proxyCategory(item) {
  const [tag] = stringArray(item.operation.tags || [], `${item.operationId}.tags`);
  switch (tag) {
    case "Proxy":
      return "Native text, assets, and media";
    case "Client protocols":
      return "TypeSafe";
    default:
      if (tag) return tag;
      return item.path.endsWith("/mcp") ? "MCP" : "Financial requests and quotes";
  }
}

/**
 * @param {Record<string, unknown>} document
 * @param {Operation} item
 * @returns {string}
 */
function renderOperation(document, item) {
  const operation = item.operation;
  const parameters = operationParameters(document, operation);
  const requestSchema = operation.requestBody ? operationRequestSchema(document, operation) : null;
  const requestProperties = requestSchema ? objectValue(requestSchema.properties || {}, `${item.operationId}.properties`) : {};
  const requiredProperties = new Set(requestSchema ? stringArray(requestSchema.required || [], `${item.operationId}.required`) : []);
  const responses = objectValue(operation.responses, `${item.operationId}.responses`);
  const descriptionMarkup = operation.description
    ? `<p>${escapeHTML(String(operation.description))}</p>`
    : "";
  const requiredContentTypeMarkup = operation["x-llm-proxy-required-request-content-type"]
    ? `<p class="api-security"><strong>Required Content-Type:</strong> <code>${escapeHTML(String(operation["x-llm-proxy-required-request-content-type"]))}</code></p>`
    : "";
  const operationID = escapeAttribute(item.operationId);
  const summary = escapeHTML(String(operation.summary || OPENAI_OPERATIONS.get(item.operationId) || item.operationId));
  const details = [
    descriptionMarkup,
    `<p class="api-security"><strong>Authentication:</strong> ${escapeHTML(operationSecurity(document, operation))}</p>`,
    requiredContentTypeMarkup,
    renderTextExample(document, item, parameters),
    item.operationId === PUBLIC_CATALOG_OPERATION ? renderPublicCatalogTry(item.path) : "",
    renderParameterTable(document, parameters),
    renderRequestFields(document, requestProperties, requiredProperties),
    renderResponses(document, responses),
    `<a class="resource-link api-operation-link" href="#operation-${operationID}">Link to operation</a>`,
  ].filter(Boolean).join("\n          ");
  return `<details class="api-operation-row" data-api-operation="${operationID}">
        <summary class="api-operation-heading">
          <span class="api-method api-method-${item.method}">${escapeHTML(item.method.toUpperCase())}</span>
          <code>${escapeHTML(item.path)}</code>
          <span>${summary}</span>
        </summary>
        <section class="api-operation" id="operation-${operationID}">
          ${details}
        </section>
      </details>`;
}

/**
 * @param {Record<string, unknown>} document
 * @param {Operation} item
 * @param {Record<string, unknown>[]} parameters
 */
function renderTextExample(document, item, parameters) {
  const example = textExamples.get(item.operationId);
  if (!example) return "";
  const headers = ['-H "Authorization: Bearer $LLM_PROXY_CLIENT_KEY"', "-H 'Content-Type: application/json'"];
  if (item.operationId === ANTHROPIC_OPERATION) {
    const version = parameters.find((parameter) => parameter.name === "anthropic-version");
    const versionSchema = resolveReference(document, objectValue(version?.schema, "Anthropic version schema"));
    headers[0] = '-H "x-api-key: $LLM_PROXY_CLIENT_KEY"';
    headers.push(`-H 'anthropic-version: ${String(versionSchema.const)}'`);
  }
  const script = [
    `curl --fail-with-body ${new URL(item.path, API_ORIGIN).href}`,
    ...headers,
    `--data '${JSON.stringify(example.request).replaceAll("'", "'\\''")}'`,
  ].join(" \\\n  ");
  const response = typeof example.response === "string" ? example.response : JSON.stringify(example.response, null, 2);
  const responseNote = typeof example.response === "string" || item.operationId === ANTHROPIC_OPERATION
    ? ""
    : "<p>Excerpt of the JSON response.</p>";
  return `<div class="api-contract-block api-example">
          <div class="api-example-heading">
            <h3>Example request</h3>
            <button class="resource-button" type="button" hidden data-api-copy>Copy request</button>
            <span role="status" data-api-copy-status></span>
          </div>
          <p>Use a tenant client key and an eligible model. For hosted text, supply the <code>Idempotency-Key</code> described in the operation.</p>
          <pre class="usage-snippet"><code data-api-request>${escapeHTML(script)}</code></pre>
          <details class="api-example-response">
            <summary>Example response</summary>
            ${responseNote}<pre class="usage-snippet"><code>${escapeHTML(response)}</code></pre>
          </details>
        </div>`;
}

/** @param {string} path */
function renderPublicCatalogTry(path) {
  const url = new URL(path, API_ORIGIN).href;
  return `<div class="api-contract-block api-live-catalog" data-api-live-catalog="${escapeAttribute(url)}">
          <a class="resource-link" href="${escapeAttribute(url)}">Open public catalog JSON</a>
          <button class="resource-button" type="button" hidden>Try public capabilities</button>
          <p role="status"></p>
          <section aria-label="Live response" hidden>
            <pre class="usage-snippet api-live-output" tabindex="0"><code></code></pre>
          </section>
        </div>`;
}

/**
 * @param {Record<string, unknown>} document
 * @param {Record<string, unknown>[]} parameters
 * @returns {string}
 */
function renderParameterTable(document, parameters) {
  if (parameters.length === 0) {
    return `<div class="api-contract-block"><h3>Parameters</h3><p>None.</p></div>`;
  }
  return `<div class="api-contract-block">
          <h3>Parameters</h3>
          <div class="resource-table-wrap" role="region" aria-label="Parameters table" tabindex="0">
            <table>
              <thead><tr><th>Name</th><th>Location</th><th>Required</th><th>Type</th><th>Description</th></tr></thead>
              <tbody>
                ${parameters
                  .map((parameter) => {
                    const schema = resolveReference(document, objectValue(parameter.schema || {}, "parameter.schema"));
                    return `<tr><td><code>${escapeHTML(String(parameter.name))}</code></td><td>${escapeHTML(String(parameter.in))}</td><td>${parameter.required === true ? "Yes" : "No"}</td><td>${escapeHTML(schemaType(schema))}</td><td>${escapeHTML(String(parameter.description || ""))}</td></tr>`;
                  })
                  .join("\n")}
              </tbody>
            </table>
          </div>
        </div>`;
}

/**
 * @param {Record<string, unknown>} document
 * @param {Record<string, unknown>} properties
 * @param {Set<string>} requiredProperties
 * @returns {string}
 */
function renderRequestFields(document, properties, requiredProperties) {
  const propertyEntries = Object.entries(properties);
  if (propertyEntries.length === 0) {
    return `<div class="api-contract-block"><h3>Request body</h3><p>None.</p></div>`;
  }
  return `<div class="api-contract-block">
          <h3>Request fields</h3>
          <div class="resource-table-wrap" role="region" aria-label="Request fields table" tabindex="0">
            <table>
              <thead><tr><th>Field</th><th>Required</th><th>Type</th><th>Description</th></tr></thead>
              <tbody>
                ${propertyEntries
                  .map(([propertyName, rawSchema]) => {
                    const schema = resolveReference(document, objectValue(rawSchema, `property.${propertyName}`));
                    return `<tr><td><code>${escapeHTML(propertyName)}</code></td><td>${requiredProperties.has(propertyName) ? "Yes" : "No"}</td><td>${escapeHTML(schemaType(schema))}</td><td>${escapeHTML(String(schema.description || ""))}</td></tr>`;
                  })
                  .join("\n")}
              </tbody>
            </table>
          </div>
        </div>`;
}

/**
 * @param {Record<string, unknown>} document
 * @param {Record<string, unknown>} responses
 * @returns {string}
 */
function renderResponses(document, responses) {
  return `<div class="api-contract-block">
          <h3>Responses</h3>
          <div class="resource-table-wrap" role="region" aria-label="Responses table" tabindex="0">
            <table>
              <thead><tr><th>Status</th><th>Content types</th><th>Headers</th><th>Description</th></tr></thead>
              <tbody>
                ${Object.entries(responses)
                  .map(([status, rawResponse]) => {
                    const response = resolveReference(document, objectValue(rawResponse, `response.${status}`));
                    const content = objectValue(response.content || {}, `response.${status}.content`);
                    const headers = objectValue(response.headers || {}, `response.${status}.headers`);
                    return `<tr><td><code>${escapeHTML(status)}</code></td><td>${escapeHTML(Object.keys(content).join(", ") || "none")}</td><td>${escapeHTML(Object.keys(headers).join(", ") || "none")}</td><td>${escapeHTML(String(response.description || ""))}</td></tr>`;
                  })
                  .join("\n")}
              </tbody>
            </table>
          </div>
        </div>`;
}

/**
 * @param {Record<string, unknown>} document
 * @returns {Operation[]}
 */
function documentOperations(document) {
  const paths = objectValue(document.paths, "paths");
  return Object.entries(paths)
    .flatMap(([path, rawPathItem]) => {
      const pathItem = objectValue(rawPathItem, `paths.${path}`);
      return Object.entries(pathItem)
        .filter(([method]) => HTTP_METHODS.has(method))
        .map(([method, rawOperation]) => {
          const operation = objectValue(rawOperation, `paths.${path}.${method}`);
          const operationId = String(operation.operationId || "");
          if (!operationId) {
            throw new Error(`openapi_docs_operation_id_missing: method=${method} path=${path}`);
          }
          return { path, method, operationId, operation };
        });
    })
    .sort((left, right) => left.path.localeCompare(right.path) || left.method.localeCompare(right.method));
}

/**
 * @param {Record<string, unknown>} document
 * @param {Record<string, unknown>} operation
 * @returns {Record<string, unknown>[]}
 */
function operationParameters(document, operation) {
  return arrayValue(operation.parameters || [], "operation.parameters").map((parameter, parameterIndex) =>
    resolveReference(document, objectValue(parameter, `operation.parameters[${parameterIndex}]`)),
  );
}

/**
 * @param {Record<string, unknown>} document
 * @param {Record<string, unknown>} operation
 * @returns {Record<string, unknown>}
 */
function operationRequestSchema(document, operation) {
  const requestBody = resolveReference(document, objectValue(operation.requestBody, "operation.requestBody"));
  const content = objectValue(requestBody.content, "operation.requestBody.content");
  const firstMediaContract = Object.values(content)[0];
  const mediaContract = objectValue(firstMediaContract, "operation.requestBody.content media");
  return resolveReference(document, objectValue(mediaContract.schema, "operation.requestBody.schema"));
}

/**
 * @param {Record<string, unknown>} document
 * @param {Record<string, unknown>} operation
 * @returns {string}
 */
function operationSecurity(document, operation) {
  const security = arrayValue(operation.security || [], "operation.security");
  if (security.length === 0) {
    return "None";
  }
  const schemes = objectValue(objectValue(document.components, "components").securitySchemes, "components.securitySchemes");
  return security
    .flatMap((rawRequirement) => Object.keys(objectValue(rawRequirement, "security requirement")))
    .map((schemeName) => {
      const scheme = objectValue(schemes[schemeName], `security scheme ${schemeName}`);
      if (scheme.type === "http") return `${schemeName} (Authorization: Bearer <tenant-client-key>)`;
      return `${schemeName} (${String(scheme.in)} ${String(scheme.name)})`;
    })
    .join(", ");
}

/**
 * @param {Record<string, unknown>} document
 * @param {Record<string, unknown>} value
 * @returns {Record<string, unknown>}
 */
function resolveReference(document, value) {
  const reference = value.$ref;
  if (reference === undefined) {
    return value;
  }
  if (typeof reference !== "string" || !reference.startsWith("#/")) {
    throw new Error(`openapi_docs_reference_invalid: ${String(reference)}`);
  }
  /** @type {unknown} */
  let resolved = document;
  for (const encodedSegment of reference.slice(2).split("/")) {
    const segment = encodedSegment.replaceAll("~1", "/").replaceAll("~0", "~");
    resolved = objectValue(resolved, `reference ${reference}`)[segment];
  }
  return objectValue(resolved, `reference ${reference}`);
}

/**
 * @param {Record<string, unknown>} schema
 * @returns {string}
 */
function schemaType(schema) {
  const type = String(schema.type || "object");
  if (type === "array") {
    const items = objectValue(schema.items || {}, "array.items");
    const itemReference = typeof items.$ref === "string" ? items.$ref.split("/").at(-1) : items.type;
    return `array<${String(itemReference || "object")}>`;
  }
  return type;
}

/**
 * @param {unknown} value
 * @param {string} context
 * @returns {Record<string, unknown>}
 */
function objectValue(value, context) {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new Error(`openapi_docs_object_required: ${context}`);
  }
  return /** @type {Record<string, unknown>} */ (value);
}

/**
 * @param {unknown} value
 * @param {string} context
 * @returns {unknown[]}
 */
function arrayValue(value, context) {
  if (!Array.isArray(value)) {
    throw new Error(`openapi_docs_array_required: ${context}`);
  }
  return value;
}

/**
 * @param {unknown} value
 * @param {string} context
 * @returns {string[]}
 */
function stringArray(value, context) {
  const values = arrayValue(value, context);
  if (!values.every((item) => typeof item === "string")) {
    throw new Error(`openapi_docs_string_array_required: ${context}`);
  }
  return /** @type {string[]} */ (values);
}

/**
 * @param {string} value
 * @returns {string}
 */
function escapeHTML(value) {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

/**
 * @param {string} value
 * @returns {string}
 */
function escapeAttribute(value) {
  return escapeHTML(value.replaceAll(" ", "-"));
}
