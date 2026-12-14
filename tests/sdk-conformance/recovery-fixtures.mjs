// @ts-check

/** @typedef {import("./harness.mjs").Fixture} Fixture */
/** @typedef {{maxReads:number, timeoutMs:number}} Policy */
/** @typedef {{operationId:string, request:Fixture["request"]}} Submission */
/** @typedef {{outcome:string, status?:number, observedOperation?:string}} Observation */
/** @typedef {{id:string, operationId:string, request:Fixture["request"], identity:string, policy:Policy, submission?:Submission, allowConfirmedRetry?:boolean, cancelAfterMs?:number}} Scenario */
/** @typedef {{input:Scenario, steps:(Fixture & {disconnect?:boolean, truncate?:boolean, minimumDelayMs?:number})[], expected:Observation}} RecoveryFixture */

const native = "postV2Messages";
const structured = "getV2StructuredRequest";
const media = "getTenantMediaOperation";
const quoted = "getQuotedExecution";
const defaultPolicy = { maxReads: 4, timeoutMs: 5000 };

/** @param {number} status @param {unknown} value @param {Record<string,string>} [headers] @returns {Fixture["response"]} */
const jsonResponse = (status, value, headers = {}) => ({ status, headers: { "Content-Type": "application/json", ...headers }, body: { json: value } });

/** @param {string} id @param {string} operationId @param {Fixture["request"]} request @param {Fixture["response"]} response */
const exchange = (id, operationId, request, response) => ({ id, operationId, request, response });

/** @param {string} identity */
function nativeRequest(identity) {
  return {
    headers: { "Idempotency-Key": identity }, contentType: "application/json",
    body: { json: { messages: [{ role: "user", content: "Return the decision." }], structured_output: { schema: { type: "object", required: ["decision"], properties: { decision: { type: "boolean" } }, additionalProperties: false } } } },
  };
}

/** @param {Fixture[]} cases @returns {RecoveryFixture[]} */
export function recoveryFixtures(cases) {
  const pending = cases.find(({ id }) => id === "structured-request-pending");
  const mediaCase = cases.find(({ id }) => id === "operation-getTenantMediaOperation");
  const quote = cases.find(({ id }) => id === "operation-getQuotedExecution");
  if (!pending || !mediaCase || !quote) throw new Error("recovery fixture prerequisites are missing");
  const success = jsonResponse(200, { decision: true });
  const notFound = jsonResponse(404, { error: { code: "structured_request_not_found" } });
  const providerError = jsonResponse(429, { error: {
    code: "provider_rate_limited", provider: "openai", upstream_status: 429, retryable: true,
    request_id: "sdk-recovery-request", retry_after: null,
  } }, { "X-LLM-Proxy-Request-ID": "sdk-recovery-request" });
  /** @param {number} status */
  const gatewayFailure = (status) => jsonResponse(502, { error: {
    code: "provider_error", provider: "openai", upstream_status: status, retryable: true,
    request_id: "sdk-recovery-request", retry_after: "120",
  } }, { "X-LLM-Proxy-Request-ID": "sdk-recovery-request", "X-LLM-Proxy-Request-Timeout-Seconds": "10", "Retry-After": "120" });
  const retainedError = { error: { code: "structured_request_failed", state: "failed", proxy_request_id: "sdk-recovery-request" } };
  const uncertain = jsonResponse(409, { error: {
    code: "structured_request_outcome_unknown", state: "uncertain", proxy_request_id: "sdk-recovery-request",
  } }, { "Cache-Control": "no-store", "X-LLM-Proxy-Structured-Request-State": "uncertain" });
  const cooldown = jsonResponse(503, { error: { ...retainedError.error, cause: "service_unavailable" } }, {
    "Cache-Control": "no-store", "X-LLM-Proxy-Structured-Request-State": "failed",
    "X-LLM-Proxy-Retry-Allowed": "same-intent", "Retry-After": "120",
  });
  const conflict = jsonResponse(409, { error: { code: "structured_request_intent_conflict" } });
  const mediaIdentity = mediaCase.request.path?.operation_id ?? "";
  const mediaRunning = /** @type {Record<string,unknown>} */ (mediaCase.response.body?.json);
  const quoteIdentity = quote.request.path?.quote_id ?? "";
  const queued = jsonResponse(200, mediaRunning, { "Retry-After": "2" });

  /** @param {string} id @param {boolean} submit @param {Partial<Scenario>} [options] */
  function nativeCase(id, submit, options = {}) {
    const identity = `sdk-${id}`;
    return /** @type {Scenario} */ ({
      id, operationId: structured, request: { headers: { "Idempotency-Key": identity } }, identity, policy: defaultPolicy,
      ...(submit ? { submission: { operationId: native, request: nativeRequest(identity) } } : {}), ...options,
    });
  }

  const lost = nativeCase("accepted-response-lost", true);
  const ambiguous = nativeCase("ambiguous-application-submission", true, { allowConfirmedRetry: true });
  const throttled = nativeCase("throttled-status", false);
  const throttledStop = nativeCase("throttle-budget-exhausted", false, { policy: { maxReads: 1, timeoutMs: 5000 } });
  const coded = nativeCase("coded-transient-status", false);
  const unresolved = nativeCase("unknown-no-resubmission", true, { policy: { maxReads: 2, timeoutMs: 5000 } });
  const partial = nativeCase("accepted-then-disconnected", true, { policy: { maxReads: 1, timeoutMs: 5000 } });
  const permitted = nativeCase("confirmed-safe-retry", true, { allowConfirmedRetry: true });
  const delayed = nativeCase("provider-cooldown-beyond-deadline", true, { allowConfirmedRetry: true, policy: { maxReads: 2, timeoutMs: 650 } });
  const gateway = nativeCase("gateway-timeout-unknown", true, { allowConfirmedRetry: true });
  const retained = nativeCase("failed-attempt-retained", true, { allowConfirmedRetry: true });
  const restarted = nativeCase("uncertain-after-restart", false);
  const changed = nativeCase("conflicting-intent", true);
  /** @param {Scenario} scenario @param {Fixture["response"]} response */
  const submit = (scenario, response) => exchange(`${scenario.id}-submit`, native, /** @type {Submission} */ (scenario.submission).request, response);
  /** @param {Scenario} scenario @param {Fixture["response"]} response */
  const read = (scenario, response) => exchange(`${scenario.id}-read`, scenario.operationId, scenario.request, response);
  const mediaWait = { id: "media-pending-to-succeeded", operationId: media, request: mediaCase.request, identity: mediaIdentity, policy: defaultPolicy };
  const mediaUncertain = { ...mediaWait, id: "media-retains-terminal-uncertainty" };
  const deadline = { ...mediaWait, id: "deadline-retains-identity", policy: { maxReads: 4, timeoutMs: 650 } };
  const cancellation = { ...mediaWait, id: "cancel-retains-identity", cancelAfterMs: 650 };
  const expired = { id: "quote-result-expired", operationId: quoted, request: quote.request, identity: quoteIdentity, policy: defaultPolicy };

  return [
    { input: lost, steps: [{ ...submit(lost, success), disconnect: true }, read(lost, pending.response), read(lost, success)], expected: { outcome: "completed", status: 200, observedOperation: structured } },
    { input: ambiguous, steps: [submit(ambiguous, jsonResponse(502, { error: {
      source: "application", code: "application_request_uncertain", message: "Bad Gateway", request_id: "app-recovery-fixture",
    } }, { "X-LLM-Proxy-Request-ID": "app-recovery-fixture" })), read(ambiguous, success)], expected: { outcome: "completed", status: 200, observedOperation: structured } },
    { input: throttled, steps: [read(throttled, { status: 429, headers: { "Retry-After": "1" } }), { ...read(throttled, success), minimumDelayMs: 900 }], expected: { outcome: "completed", status: 200, observedOperation: structured } },
    { input: throttledStop, steps: [read(throttledStop, { status: 429, headers: { "Retry-After": "0" } })], expected: { outcome: "uncertain", status: 429, observedOperation: structured } },
    { input: coded, steps: [read(coded, jsonResponse(500, { error: { code: "structured_request_store_error" } })), read(coded, success)], expected: { outcome: "completed", status: 200, observedOperation: structured } },
    { input: unresolved, steps: [{ ...submit(unresolved, success), disconnect: true }, read(unresolved, notFound), read(unresolved, notFound)], expected: { outcome: "uncertain", status: 404, observedOperation: structured } },
    { input: partial, steps: [submit(partial, pending.response), { ...read(partial, success), truncate: true }], expected: { outcome: "uncertain", status: 202, observedOperation: native } },
    { input: permitted, steps: [submit(permitted, providerError), read(permitted, jsonResponse(429, retainedError, { "X-LLM-Proxy-Retry-Allowed": "same-intent", "Retry-After": "1" })), { ...submit(permitted, success), minimumDelayMs: 900 }], expected: { outcome: "completed", status: 200, observedOperation: native } },
    { input: delayed, steps: [submit(delayed, gatewayFailure(503)), read(delayed, cooldown)], expected: { outcome: "deadline", status: 503, observedOperation: structured } },
    { input: gateway, steps: [submit(gateway, gatewayFailure(504)), read(gateway, uncertain)], expected: { outcome: "uncertain", status: 409, observedOperation: structured } },
    { input: retained, steps: [submit(retained, providerError), read(retained, jsonResponse(502, retainedError))], expected: { outcome: "http_failure", status: 502, observedOperation: structured } },
    { input: restarted, steps: [read(restarted, uncertain)], expected: { outcome: "uncertain", status: 409, observedOperation: structured } },
    { input: changed, steps: [submit(changed, conflict)], expected: { outcome: "http_failure", status: 409, observedOperation: native } },
    { input: mediaWait, steps: [read(mediaWait, mediaCase.response), read(mediaWait, jsonResponse(200, { ...mediaRunning, state: "succeeded" }))], expected: { outcome: "completed", status: 200, observedOperation: media } },
    { input: mediaUncertain, steps: [read(mediaUncertain, jsonResponse(200, { ...mediaRunning, state: "uncertain" }))], expected: { outcome: "completed", status: 200, observedOperation: media } },
    { input: deadline, steps: [read(deadline, queued)], expected: { outcome: "deadline", status: 200, observedOperation: media } },
    { input: cancellation, steps: [read(cancellation, queued)], expected: { outcome: "cancelled", status: 200, observedOperation: media } },
    { input: expired, steps: [read(expired, jsonResponse(410, { error: { code: "hosted_result_expired" } }))], expected: { outcome: "http_failure", status: 410, observedOperation: quoted } },
  ];
}
