// @ts-check

/** @typedef {import("./index.js").SDKResponse} SDKResponse */
/** @typedef {import("./index.js").SDKRequest} SDKRequest */
/** @typedef {import("./models.js").OperationTypes} OperationTypes */
/** @typedef {keyof OperationTypes} OperationID */

/** A buffered event stream with the exact server representation. */
export class BufferedEventStream {
  /** @param {string} text */
  constructor(text) {
    this.text = text;
    Object.freeze(this);
  }
}

/** @template {OperationID} ID
 * @typedef {OperationTypes[ID]["outcome"] & { response: SDKResponse }} TypedOperationResult
 */

/** @param {Record<string, unknown>} [values] */
function wireFields(values) {
  return Object.fromEntries(Object.entries(values ?? {}).map(([name, value]) => [name, String(value)]));
}

/** Encode a typed request with the operation's wire parameter names.
 * @template {OperationID} ID
 * @param {OperationTypes[ID]["input"]} input
 * @returns {SDKRequest}
 */
export function typedRequest(input) {
  const contentType = input.contentType ?? (input.body && "multipart" in input.body ? "multipart/form-data" : undefined);
  return {
    .../** @type {SDKRequest} */ (/** @type {unknown} */ (input)),
    path: wireFields(input.path), query: wireFields(input.query), headers: wireFields(input.headers), contentType,
  };
}

/** Decode an operation's typed result from its status and representation.
 * @template {OperationID} ID
 * @param {ID} operationId
 * @param {SDKResponse} response
 * @returns {TypedOperationResult<ID>}
 */
export function typedResult(operationId, response) {
  const bytes = response.bytes;
  const mediaType = bytes.byteLength === 0 ? "" : response.headers["content-type"]?.split(";", 1)[0]?.trim().toLowerCase() ?? "";
  /** @type {unknown} */ let value;
  if (bytes.byteLength === 0) value = undefined;
  else if (operationId === "downloadTenantAsset") value = bytes;
  else if (mediaType === "application/json") value = response.json();
  else if (mediaType === "text/event-stream") value = new BufferedEventStream(response.text());
  else if (mediaType.startsWith("text/") || mediaType === "application/xml") value = response.text();
  else value = bytes;
  return /** @type {TypedOperationResult<ID>} */ ({ status: response.status, mediaType, value, response });
}
