# Request execution and errors

The [OpenAPI contract](openapi.yaml) defines the HTTP interface.
This guide explains execution, reconciliation, budgets, telemetry, and provider errors.

## REST Contract

llm-proxy exposes a blocking REST contract for text generation. Canonical
`POST /v2` also accepts optional media evidence and structured requests. An
ordinary request returns its final formatted answer in the same HTTP response.
The structured request contract also provides durable reconciliation.

The authenticated `/model/v1` contract provides durable media operations.
`GET /model/v1/capabilities` returns routes that have a catalog offering and a
configured media operation adapter. `POST /model/v1/operations` requires one
tenant-bound `Idempotency-Key`. The caller reads status, requests explicit
cancellation, and downloads result assets through separate authenticated
resources. A disconnected creation or status request does not cancel accepted
work.

The service stores the accepted request, selected route, catalog revision, and
private credential-version reference before dispatch. The public operation
states are `queued`, `running`, `succeeded`, `failed`, `cancelled`, and
`uncertain`. A repeated key with the same intent returns the retained operation.
A changed intent returns `409` before provider dispatch. Terminal detail and
output bytes expire together. A tenant-lifetime tombstone keeps the key bound
after detail expiry.

The [official Go media example](../examples/media-operations/main.go) exercises
capability discovery, operation creation, waiting, metadata reads, and verified
byte download against a running service. The canonical request and response
schemas remain in [OpenAPI](openapi.yaml).

OpenAI `gpt-image-2` supports `image.generate` and `image.edit` through the existing
tenant connection. Select the explicit `images` or `responses` surface.
Supply the model, prompt, quality, size, background, output
format, and output count. JPEG and WebP also require explicit compression from
`0` through `100`. PNG must omit compression. Read exact route limits from
`GET /model/v1/capabilities`.

OpenAI [retires GPT Image 2](https://developers.openai.com/api/docs/deprecations) on February 10, 2027. Move explicit callers and both catalog defaults before the cutoff. The 2.6 offerings require the `images` surface. Check requests that use Responses or a previous response before switching them.

OpenAI `gpt-image-2.6-sunburst` and `gpt-image-2.6-flare` expose raster generation and editing on the `images` surface. Both add `xhigh` and `max` quality and use the provider's default `high` complexity. Their PNG, JPEG, and WebP routes share the declared 16-pixel dimension multiple, 3,840-pixel edge limit, 655,360–8,294,400-pixel range, and 3:1 maximum aspect ratio. [OpenAI image generation](https://developers.openai.com/api/docs/guides/image-generation)

On November 28, 2026, each exact model passed a paid generation and edit via a disposable proxy tenant. The checks decoded 640 × 1,024 assets and recovered the same completed operation and output on idempotent replay. A controlled managed-usage test verifies two requests per exact model after replay. The hosted Images meter tests verify token subdivisions for generation and editing. The live usage summary probe returned HTTP 400 for the invalid `interval=week` filter.

| Model | Generation | Edit |
| --- | --- | --- |
| Sunburst | `mop_1b3cfb8aba176ab60b0efd412b2e0d81`, `xhigh` PNG | `mop_ec1e39bfeb154d5276857584ef12049c`, `low` JPEG |
| Flare | `mop_f6138554aed4dbbde86c3131902261d2`, `max` WebP | `mop_422493bef46a6756fcd47719563888ca`, `low` PNG |

Both direct Images price schedules use USD per million tokens of $5 for text input, $8 for image input, and $30 for image output. The model pages also publish cache-read prices of $1.25 for text and $2 for images. Direct Images metering covers ordinary input and output. Hosted reservations also require independently established native token ceilings. [Sunburst rates](https://developers.openai.com/api/docs/models/gpt-image-2.6-sunburst) [Flare rates](https://developers.openai.com/api/docs/models/gpt-image-2.6-flare)

[Gemini Nano Banana 3](https://aistudio.google.com/docs/models/gemini-nano-banana-3) uses the tenant's Gemini API connection. Select `provider=gemini`, `model=gemini-nano-banana-3` and one of the exact `size` values returned by capability discovery. For example, a 3:2 landscape illustration can use the following controls.

```json
{"surface":"images","quality":"auto","size":"1248x832","background":"opaque","output_format":"png","output_count":1}
```

Use `image.generate` for a prompt alone. For an unmasked `image.edit`, supply one to fourteen ordered tenant assets totaling up to 67,108,864 bytes. Each occurrence counts toward the limit. The gateway sends sets of up to 14,000,000 bytes inline. For larger sets it uploads each original through the [Gemini Files API](https://aistudio.google.com/docs/files) on the same connection, verifies each receipt and submits the file references in the original order. The encoded Interactions request must fit within 20,000,000 bytes.

A [masked edit](https://aistudio.google.com/docs/image-generation#hard-mask-editing) takes one opaque PNG base at the requested size and a matching PNG mask. Fully transparent mask pixels select the edit. Fully opaque mask pixels protect the rest. The gateway converts these pixels to white and black respectively and rejects partial transparency or an empty selection. Each original must fit within 14,000,000 bytes. The base and converted mask together must also fit within 14,000,000 bytes.

Gemini returns one final PNG. The gateway submits one synchronous Interactions request with storage disabled. A failed upload or an invalid file receipt stops the edit before generation. The gateway attempts to delete verified temporary files even after cancellation or an error. Cleanup failure preserves the generation outcome. On an interrupted submission, query the original operation. A missing provider result stays uncertain. Local protocol tests cover both transports, masked edits, cancellation and idempotent replay. Live provider qualification remains pending.

OpenAI editing accepts ordered tenant `image_asset_ids`. The Images surface also accepts
a PNG `mask_asset_id`. The Responses surface requires a catalog `responses_model`
and produces one image. Use `previous_operation_id` for a follow-up request.
The parent must be a successful Responses operation from the same tenant,
connection version, route, image model, and text model. Native identifiers remain
private. Both surfaces support `stream` and up to three `partial_images`.
Operation reads expose verified previews in `partial_outputs`.

An accepted operation waits for upstream admission before each upload and the generation request.
The gateway rechecks cancellation and the accepted connection version after admission.
If its deadline passes before generation, it produces `failed` with `operation_not_started`.
Cancellation before generation produces `cancelled` and a shutdown returns the operation to `queued`.
A hosted operation keeps its funds hold while it is queued.
Local admission rejection before image submission produces `failed` with `media_operation_unavailable`.
The service releases input assets after these definite outcomes.
The same idempotency key identifies the failed operation without another provider call.
A transport error after provider dispatch can produce `uncertain` because provider execution is not known.

The [typed Go image example](../examples/image-generation/main.go) reads all image
choices from `IMAGE_GENERATION_INPUT_JSON`. Set `LLM_PROXY_BASE_URL`,
`LLM_PROXY_API_KEY`, `MEDIA_OPERATION_IDEMPOTENCY_KEY`, and an existing
`IMAGE_OUTPUT_DIRECTORY`. The example prints the accepted operation ID and
saves each verified output. See the [image client examples](../examples/image-generation/README.md)
for surface selection, previews, and follow-up edits. Reuse the same key and intent to recover the
operation. A lost Images response produces `uncertain`. Stored Responses jobs
use retrieval after a stream interruption or worker restart. Their background
cancellation requires provider confirmation. The gateway does not submit accepted
work again. Source tests use local providers. Client
publication, deployment, and live provider acceptance require separate evidence.

Each accepted cloud operation runs when the service claims it.
Upstream admission bounds its provider requests.
Accepted operations use at most `active` minus `interactive_reserve` requests on an origin and no origin queue slots.
`server.upstream_capacity.media.admitted` limits queued and running accepted operations for the service.
`server.upstream_capacity.tenant.admitted` limits them for one tenant.
A request beyond either limit receives `429` with `media_operation_capacity_exceeded`.

The media worker settings are explicit under `server`:

| Setting | Default | Meaning |
| --- | ---: | --- |
| `dictator_media_operation_workers` | `1` | Isolated workers that claim accepted Dictator operations. |
| `media_operation_lifetime_seconds` | `900` | Execution authority from acceptance. |
| `media_operation_claim_seconds` | `60` | Worker claim lifetime. |
| `media_operation_claim_renewal_seconds` | `20` | Claim renewal and maintenance interval. |

### Canonical OpenAPI ownership

[`docs/openapi.yaml`](openapi.yaml) is the sole hand-maintained HTTP wire
contract for every llm-proxy-owned proxy, browser-configuration, and management
operation. It defines exact paths, methods, authentication, parameters, bodies,
multipart parts, response headers, media types, schemas, and intentional status
codes. TAuth-owned operations are deliberately excluded.

Every server or bundled-client wire change must update that artifact in the
same change. CI compares the real router inventory bidirectionally with it and
validates representative real-handler, Go package, Python package, and Go CLI
exchanges against it. Prose and command examples in this guide are explanatory,
not a second contract.

The Pages release copies those committed bytes to
[`/openapi.yaml`](https://llm-proxy.mprlab.com/openapi.yaml) and publishes a
human-readable reference derived from them at
[`/docs/`](https://llm-proxy.mprlab.com/docs/). The contract names
`https://llm-proxy-api.mprlab.com` as its API server; the API origin does not
serve another schema location. The public OpenAPI navigation opens the schema
actions on `/docs/`: visitors can view the complete YAML in the generated
reference or download the same canonical bytes as `llm-proxy-openapi.yaml`.

### `web_search` boolean migration

Direct `GET /` callers must send the optional query parameter as exact
`web_search=true` or `web_search=false`. Omission means false. Former spellings
such as `1`, `0`, `t`, `f`, `y`, `n`, `yes`, and `no`, along with blank,
uppercase, or whitespace-padded values, now return HTTP 400 instead of being
coerced or silently treated as false.

JSON callers continue to send a native boolean body field on `POST /` or
`POST /v2`. The official Go package exposes `MessagesRequestInput.WebSearch`,
the Go CLI exposes the boolean `--web-search` flag, and the Python package
exposes `ClientMessagesRequest.web_search: bool`. All bundled clients use
`POST /v2`, remove any `web_search` query value inherited from a configured
base URL, and serialize the request body as `"web_search": true` or
`"web_search": false`.

An ordinary request does not stream tokens, poll a job endpoint, or use a
resume token.

For ordinary requests, OpenAI Responses and Gemini 3-series Interactions use
pollable upstream lifecycles. The proxy sends background requests and holds the client
connection. It polls a nonblank resource id through `status=queued` and
`status=in_progress`. The shared `pollable_resource` lifecycle makes the first
resource read immediately. The selected transport declares the retry statuses,
interval, and limit for a resource that is not visible yet. OpenAI permits one
retry after two seconds for `403` or `404`. Gemini permits six retries after
five-second intervals for `400`, `403`, or `404`. The lifecycle releases the
upstream worker during each wait. The request context bounds each wait.
For customer-owned credentials, provider resource ids remain in the active request lifecycle.
For hosted work, the journal keeps private provider resource identifiers for recovery.
The proxy does not expose these provider identifiers.

OpenAI Responses request storage inherits from the connection and defaults to
`true`. The connection checkbox saves automatically. Clearing it sets `false`.
Checking it restores inheritance. `POST /v2?store=false` or a Responses
request with `"store": false` overrides the connection for that request.
The same value applies to any synthesis continuation. OpenAI can keep
temporary response state for background polling. Its project data controls
govern abuse-monitoring retention. Proxy request recovery and result retention
use their existing lifecycles. [OpenAI data controls](https://developers.openai.com/api/docs/guides/your-data)

If OpenAI exhausts the visibility retries for a missing response resource,
hosted recovery retains the original attempt and reconciles its unknown usage.

Every current text route uses one provider-neutral completion coordinator.
An omitted `max_tokens` delegates sizing to the selected offering. If the catalog
declares an output ceiling, the coordinator supplies it to the native codec.
An explicit caller limit remains the validated initial allowance. If the output ceiling
is unknown, omission preserves the upstream default; the Proxy invents no limit.
The native context and output limits remain provider constraints. Caller output
limits apply to individual responses, not aggregate workflow usage.

The coordinator starts a new request only when the selected transport declares
continuation actions. OpenAI Responses `status=incomplete` with
`reason=max_output_tokens`, Chat Completions `finish_reason=length`, and
Anthropic `stop_reason=max_tokens` use those actions. The coordinator retains
the original messages and appends the visible output and one missing-suffix
instruction. Gemini declares no continuation actions. A Gemini
`status=incomplete` result causes a provider error after interaction cleanup.
Safety filters, refusals, tool/intermediate states, malformed responses, and
missing or unknown signals remain `502` failures and never trigger this loop.

A `504 Gateway Timeout` means the proxy request budget expired before a final
answer. For hosted or structured text, reconcile the idempotency key before a new
submission.

### Structured JSON output and reconciliation

Canonical `POST /v2` accepts an optional `structured_output.schema` object.
The object contains the caller-owned JSON Schema. A structured request requires
exactly one valid `Idempotency-Key` header.
For customer-owned provider credentials, the proxy rejects either input when the other input is absent.
The hosted text contract requires the key for all requests, including requests without a schema.

F070 development acceptance passed. Production activation and actual processor qualification remain separate.
See [hosted text identity](hosted-billing.md#hosted-text-identity) for replay and result expiry.

The proxy compiles the schema and validates the selected provider subset before
provider dispatch. The offering declares the admitted subset in its catalog policy.
The shared codec maps the schema to Chat Completions `response_format.json_schema`,
OpenAI or DashScope Responses `text.format`, Gemini Interactions `response_format`,
or Anthropic Messages `output_config.format`.
The proxy validates the final JSON against the same schema before durable
success. Other provider protocols reject structured requests before provider
work.

A structured request does not use output continuation or a repair inference.
Invalid provider JSON causes one terminal provider failure. This rule prevents
a malformed response from causing a second paid inference.

The idempotency key binds one request intent to one authenticated tenant. The
intent includes the resolved provider, model, canonical request body, explicit
storage override and effective OpenAI execution mode. A
different intent with the same key returns `409 Conflict`. Request-timeout and
transport settings are not part of the request intent.

The durable record has these states:

- `not_dispatched`: The proxy saved the request intent before provider work.
- `dispatched`: The proxy started provider work.
- `succeeded`: The proxy saved the validated JSON result.
- `failed`: The proxy saved a known provider failure.
- `uncertain`: The proxy cannot prove the result after provider dispatch.

Use authenticated `GET /v2/requests` with the same `Idempotency-Key` header.
A successful record returns the exact saved JSON with status `200`. An active
record returns safe timestamps and elapsed time with status `202`. A failed
record returns its safe failure with the recorded status. This can be a
`429` with `error.code: structured_request_failed` and `error.state: failed`.
An uncertain record returns `409 structured_request_outcome_unknown`.
Durable status responses set `Cache-Control: no-store`.

An empty `429` with `Retry-After` means ingress throttled the status read.
The original request state remains unconfirmed. Repeat the status read with
the original `Idempotency-Key` after the indicated cooldown.

The SDK recovery policy bounds elapsed time and the number of status reads across the original submission and reconciliation. Status reads honor `Retry-After`. A local deadline or cancellation returns the original key or resource ID and the last complete response. Request media cancellation with the explicit cancellation operation.

The proxy submits a structured generation once per attempt. A lost response,
a truncated success body, or an upstream HTTP 500, 502, or 504 can leave the
generation outcome unknown. The proxy records `uncertain`. A status read or
same-key submission then returns `409 structured_request_outcome_unknown`,
including after a restart.

For a synchronous customer-owned request, the status read can return
`X-LLM-Proxy-Retry-Allowed: same-intent` after a confirmed temporary rejection
of the submission.

| Rejection | Status read | Recorded cause |
| --- | --- | --- |
| Provider 429 | 429 | `provider_rate_limited` |
| Provider 425 or 503, or a local queue refusal before dispatch | 503 | `service_unavailable` |
| Provider 408 for an incomplete request | 504 | `request_timeout` |

A poll or cleanup failure cannot authorize another generation.
A terminal provider output failure returns
`502 structured_request_failed` with `error.cause` set to `provider_error` and
omits the retry header. Hosted and asynchronous records retain their attempt
after a terminal failure.

The proxy saves the provider's retry deadline with the rejection. Until that
deadline, a status read or same-key submission returns the saved failure and
`Retry-After` with the remaining seconds rounded up. The proxy keeps the record
through the cooldown even if its usual retention period expires earlier. An
opted-in SDK waits for the delay before one additional submission with the
same key, validated intent, and execution preference.

The initial `POST /v2` can report `502` for several upstream failures.
Use the status read and its retry permission header to decide whether to repeat the submission.
The `retryable` field in the original provider error describes the upstream condition only.

An identical `POST /v2` submission reuses a succeeded or active record.
For customer-owned credentials, a failed synchronous record permits an explicit new attempt with the same request intent after any provider cooldown.
Hosted failed records retain their execution identity and do not start another provider call.
An uncertain record never starts provider work again. After a process restart,
each interrupted `dispatched` record changes to `uncertain` before its first use.

Customer-owned structured requests can send `Prefer: respond-async` to start
the same operation asynchronously. Use it without
`X-LLM-Proxy-Request-Timeout-Seconds`. The proxy acknowledges accepted work
with `202 Accepted` and `Preference-Applied: respond-async`. Use the original
idempotency key to read `GET /v2/requests` until it returns a terminal result.
The HTTP admission deadline covers only the submission. An expired or canceled
submission that has yet to claim dispatch leaves its key eligible for a later
submission. The accepted worker has no overall execution deadline and continues
after the HTTP connection closes.
Changing the execution preference for a retained key causes an intent conflict.
An asynchronous key identifies one provider attempt. Replaying the submission
returns its retained state, including a saved terminal error. The proxy retains
the identity for one more retention period after the result expires and returns
`410` during that period. The proxy then deletes the record. A status read returns
`404`, and a submission with the same key starts new provider work.

For structured OpenAI Responses requests using customer-owned credentials,
the optional `X-LLM-Proxy-Execution-Mode` header controls one upstream call.
It works with either synchronous or asynchronous admission and preserves the
effective `store` value, schema and images.

| Header value | OpenAI execution |
| --- | --- |
| Omitted or `background` | The proxy sends `background: true` and polls a pending response. Each wait releases the upstream slot. |
| `foreground` | The proxy sends `background: false` and holds the slot until the response closes. |

A foreground reply of `queued` or `in_progress` leaves the outcome `uncertain`.
Reads and replays return `409 structured_request_outcome_unknown` without
polling or resubmitting to OpenAI. Changing the effective mode on the same
key returns `409 structured_request_intent_conflict`. Unsupported routes,
duplicate headers and other values return `400` before dispatch.

The proxy stores private records under
`server.asset_store_path/structured-requests`. A record contains tenant, key, and intent hashes. It
also contains routing, timing, state, safe failure, and successful result data.
It does not contain prompts, schemas, credentials, or raw provider bodies.

Terminal records use `server.asset_retention_seconds`, which is 48 hours by default.
The proxy deletes a synchronous record after one period and an asynchronous record
after two periods. The same periods apply to a request that never started. Uncertain records remain
available because automatic removal would erase the no-resubmit decision. A
structured record does not contain a provider resource id and cannot restart
uncertain provider work.

HTTP starts before the proxy checks the saved records. Each request applies an
interruption or an expiry to the record that it uses. A background check applies
the same changes to all records at startup and every 24 hours. It keeps a damaged
file, continues with the other files, and logs `saved structured response check failed`.
A request for a damaged record returns `500 structured_request_store_error`.
A dispatched record without a running execution is also interrupted, for example after a failed save of its result.

One process owns the store. Do not run two processes on one store. The second process changes the running
customer-owned work of the first process to `uncertain`, and an asynchronous result of that work is lost.

See [structured persistence concurrency](structured-persistence-concurrency.md) for identity locks, durability boundaries, and measured limits.

### Request work budgets

Every authenticated operation that can run long work accepts one optional
header:

```text
X-LLM-Proxy-Request-Timeout-Seconds: N
```

`N` is the positive whole-number wall-clock budget, in seconds, for that
request. The budget begins before body parsing and covers validation, asset
upload, queue admission, every provider call, OpenAI background polling, and
response construction for `GET /`, `POST /`, `POST /v2`,
`POST /model/v1/assets`, and `POST /dictate`.

If the header is omitted, `server.request_timeout_seconds` is the effective
budget. A supplied value must be in the inclusive range
`1..server.max_request_timeout_seconds`; the proxy never rounds, clamps, or
replaces it. A blank, repeated, signed, fractional, nonnumeric, zero, negative,
or over-limit value returns this exact `400 application/json` response before
queue admission:

```json
{"error":{"code":"invalid_request_timeout","max_request_timeout_seconds":3600}}
```

Every accepted response, including errors, echoes the effective value in
`X-LLM-Proxy-Request-Timeout-Seconds`. If that budget expires, the proxy cancels
the remaining queued, provider, or polling work and returns:

```json
{"error":{"code":"request_timeout","request_timeout_seconds":900}}
```

with `504 application/json`. The value shown is the effective budget for that
request.

This server work budget is not a client transport timeout. A caller may still
cancel sooner with a Go context, a process signal, or an explicitly configured
HTTP transport policy, and no response is guaranteed after caller cancellation.
The bundled clients impose no separate total-response deadline by default.

Accepted upstream requests emit safe terminal evidence with the effective
budget and one of `validation_failure`, `success`, `proxy_timeout`,
`proxy_overload`, `provider_failure`, or `caller_cancelled`. Queue-capacity
rejection is proxy overload, not a provider failure.

Every routed proxy request also emits one `proxy request phase summary`
structured event keyed by the same `request_id` returned in
`X-LLM-Proxy-Request-ID`. It carries the query-free `endpoint`, canonical
`provider` and `model`, `request_timeout_seconds`, terminal `status` and
`outcome`, `total_latency_ms`, and these explicit phase totals:

- `authentication_ms`: static or managed tenant authentication.
- `upstream_admission_ms`: bounded queue admission and worker acquisition.
- `upstream_rate_limit_wait_ms`: time waiting for configured origin windows.
- `provider_http_ms`: observed provider HTTP work through response-body close.
- `provider_poll_wait_ms`: proxy-owned sleeps between provider resource polls.
- `continuation_wait_ms`: proxy-owned sleeps between missing-suffix attempts.
- `response_formatting_ms`: construction and writing of the selected proxy response.
- `managed_usage_enqueue_ms`: synchronous construction and non-blocking enqueue
  of a managed usage event; detached persistence is outside the request.

An unused phase is present with zero. The totals use one request-scoped
monotonic accumulator. They describe proxy-observed boundaries, not provider
execution time or billing, and unclassified orchestration time must not be
derived by subtracting phase totals from total latency.

OpenAI create and poll observations and every provider-neutral continuation
attempt emit `proxy provider progress` under the same request ID. These events
contain canonical provider and model values, `progress_kind`, a count,
`completion_signal`, and `elapsed_ms`. OpenAI progress also contains
`provider_state`, `current_output_bytes`, and `accumulated_output_bytes`.
Gemini create, poll, cancel, and delete operations use the same event. Gemini
progress contains `provider_state` and validated `provider_error_codes` for a
terminal fault. It does not contain a provider message or interaction ID. The
event contains no prompt, message, generated text, provider body, credential,
cookie, or API key. Phase fields stay in structured logs. They do not
extend responses, OpenAPI, bundled clients, or managed usage persistence.

For managed tenants, the proxy writes and flushes the selected response before
it attempts a non-blocking usage enqueue. Each management runtime has one FIFO
channel bounded by `management.usage_queue_size` and starts one writer goroutine
when the first event is accepted. The writer attempts each accepted insert once
under a detached five-second budget, in acceptance order, without per-event
goroutines or retries. A dedicated database-write gate sequences usage inserts
with management mutations without acquiring the management mutation mutex.
Authentication bypasses both, so database latency neither retains the request
handler nor serializes authentication for another request, and it cannot change
an already selected response.

When the channel is full, the newest event is dropped, previously accepted work
stays queued, and the proxy emits one `managed_usage_queue_full` warning with
safe request metadata. Accepted events are process-local, at-most-once work
until their database insert commits. Queue contents are not crash-durable, and
an insert failure or process termination can lose an uncommitted event. Managed
usage is operational telemetry, not a billing, accounting, or provider-job
ledger; summaries may briefly lag completed proxy responses.

Each summary aggregate includes per-quantity `token_coverage` for measured, partial, unknown, and historical execution events.
Numeric quantities remain retained subtotals. Coverage does not establish invoice completeness.
The dashboard distinguishes measured zero from unknown usage and labels incomplete subtotals.
See the [operational token evidence contract](token-measurement-evidence.md) for persistence, completion, and recovery rules.

`server.upstream_capacity` bounds upstream HTTP requests by origin, tenant, and provider account.
An active request retains its permit until the caller closes the response body.
The scheduler releases active capacity between remote-job polls.
When the queue refuses a poll of an accepted provider response, the proxy polls again after 500 milliseconds until the request context ends.
A refused status read of an uploaded Gemini file repeats in the same way.
Refused Gemini cleanup requests also repeat. One five-second limit covers the cancellation and deletion of an interaction, and another covers the deletion of its files.
If the queue still refuses the cleanup of a completed answer at that limit, the request returns `503`.
Network admission does not store provider jobs or supply durable recovery.

## Canonical endpoint reference

Use the derived [API reference](https://llm-proxy.mprlab.com/docs/) for the
complete operation inventory and the exact query, header, JSON, multipart,
authentication, media-type, response-header, and status contracts. Use the
[committed OpenAPI artifact](openapi.yaml) for tooling and review.

The request examples in [Usage](client-guide.md) demonstrate common calls without
duplicating that inventory. In particular, dictation has one canonical incoming
multipart file part, `audio`; the obsolete `file` alias is rejected.

### Status codes

* `200 OK` - success
* `400 Bad Request` - missing/invalid parameters, invalid request timeout, invalid multipart audio form, unknown provider/model, or unsupported provider capability. Invalid timeout headers return `{"error":{"code":"invalid_request_timeout","max_request_timeout_seconds":M}}`.
* `403 Forbidden` - missing or invalid `key`
* `413 Payload Too Large` - compatibility JSON exceeds `max_prompt_bytes`, a
  `/v2` JSON envelope exceeds its service or catalog-derived ingress limit,
  dictation audio exceeds `max_input_audio_bytes`, an asset upload exceeds
  `max_asset_bytes`, or media exceeds the selected provider offering's
  transport limit. Provider media failures use
  `provider_media_limit_exceeded`.
* `429 Too Many Requests` - upstream provider rate limit; returns the sanitized `provider_rate_limited` JSON contract
* `409 Conflict` - selected provider credential is not configured. The proxy
  returns `provider_not_configured` before provider dispatch.
* `503 Service Unavailable` - the shared upstream operation queue is full, or
  the buffered request memory budget (`request_memory_budget_bytes`) cannot
  admit the request within two seconds. A memory budget rejection occurs before
  the body is read, sets `Retry-After: 2`, and returns
  `{"error":{"code":"request_memory_capacity_exceeded"}}`.
* `504 Gateway Timeout` - an expired proxy work budget returns `{"error":{"code":"request_timeout","request_timeout_seconds":N}}`. A provider transport timeout before that budget expires can return a `provider_error` response.
* `502 Bad Gateway` - upstream provider API or response-protocol failure; returns the sanitized `provider_error` JSON contract

Provider failures use one stable response shape:

```json
{
  "error": {
    "code": "provider_error",
    "provider": "gemini",
    "upstream_status": 503,
    "retryable": true,
    "request_id": "PROXY_GENERATED_REQUEST_ID",
    "retry_after": "120"
  }
}
```

All six fields are present. `upstream_status` is the exact provider HTTP status.
It is `null` when no usable unsuccessful upstream HTTP response exists. The
proxy preserves upstream `429` as public `429` and normally reports upstream
5xx responses as public `502`. `retryable` is true for upstream HTTP
`408`, `425`, `429`, `500`, `502`, `503`, and `504`. It is also true for a
failed Gemini Interaction when every URI code has a retryable final path
segment. An unknown final segment sets `retryable` to false. The value
classifies the provider condition. It does not make an LLM request idempotent
or remove duplicate-work and billing risk. `retry_after` is `null` unless the
provider supplied a valid delta-seconds or HTTP-date value. The proxy also
returns that normalized value in the standard `Retry-After` header.

`request_id` is generated by the proxy, returned in
`X-LLM-Proxy-Request-ID`, and recorded in structured proxy logs. Provider
failure responses and logs never include the provider's raw response body or
error message. For a failed Gemini Interaction, structured logs can include
validated `provider_error_codes`. Public responses do not include these codes.

For large Gemini inputs, the proxy checks the upload receipt before it sends a file URI for review.
Gemini [encodes the lowercase hexadecimal SHA-256 digest in base64](https://github.com/googleapis/js-genai/issues/381#issuecomment-3168010728).
The receipt must match the uploaded bytes, size, provider MIME type and resource URI.
During processing, each status response must identify that same file.
The proxy uses only the validated upload identity for cleanup.

Synchronous and asynchronous requests record these private codes under `provider_error_codes`.

| Code | Check that failed |
| --- | --- |
| `gemini_file.response` | The upload or status response could not be decoded. |
| `gemini_file.identity` | The file name or URI was invalid or changed during polling. |
| `gemini_file.size` | The byte count differed from the input. |
| `gemini_file.mime_type` | The receipt specified a different media type. |
| `gemini_file.digest_encoding` | The digest had an invalid representation. |
| `gemini_file.digest_mismatch` | The digest identified different content. |
| `gemini_file.state` | The provider finished processing without making the file active. |

Local structured output failures add fixed codes to the existing `provider_error_codes` log field.
The codes are `structured_output.not_json`, `structured_output.multiple_json_values`, and `structured_output.schema_violation`.
Schema failures can also include up to eight sorted `json_schema.<keyword>` codes.
The diagnostic processes at most 64 validation nodes with a maximum depth of 16.
Only standard schema keywords enter this metadata.

Locations, property names, schema definitions, provider output, prompts, media, and values remain excluded.
These codes do not change public errors, strict validation, retained failure state, or explicit retries.

## Security

* Native text, dictation, OpenAI client, and media routes use the tenant's API key in the bearer header. The `key` query parameter is rejected.
* Management uses the TAuth session. MCP uses an account OAuth token and an explicit tenant identifier.
* Client requests must not include upstream provider API keys; public proxy endpoints reject provider-key-like query, JSON, and multipart form fields.
* Request logs record only the query-free path plus method, status, latency, client IP, proxy request ID, and tenant metadata; they do not record query strings, request bodies, cookies, or authorization headers.
* Provider credentials are accepted through TAuth-protected connection operations. Management responses show masked values.
* Public static pages load Google Analytics and LoopAware page-view scripts. The canonical `/privacy/` policy discloses those integrations without making unsupported collection, retention, consent, or opt-out claims. Do not put API keys or other sensitive values in public-page URLs.
* Do not expose this service to the public internet without appropriate network controls.
