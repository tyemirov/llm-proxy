# Client protocols

The application SDKs expose operation-specific request and result types generated from OpenAPI. Each text protocol retains its documented result representation. Native `/v2` completions also return the resolved provider, model, request ID, completion state, and known token counts in response headers. The typed `/v1/models` result supplies `llm_proxy_text_offering` for text routes eligible for the authenticated tenant. [Client guide](client-guide.md#application-sdks)

LLM Proxy accepts native messages, Anthropic Messages, OpenAI client protocols, and TypeSafe System One requests.
The text protocol adapters use the same completion coordinator.
Provider credentials remain on the server. The client executes each caller tool.

`docs/openapi.yaml` defines all HTTP fields and responses. This document explains the supported subset.

Keep the OpenAI or Anthropic SDK you use for calls covered by the proxy contract. Both use the tenant's LLM Proxy API key. For text requests, call `GET /v1/models?operation=text` and use any returned `id`. For typed operations and opt-in recovery, see the [LLM Proxy application SDKs](client-guide.md#application-sdks).

## Connect a TypeSafe client

Use `POST /v1/systemone` with the TypeSafe request body and the tenant's API key in the bearer header.
Keep TypeSafe model names unchanged.
Set the official TypeScript SDK base URL to the proxy API origin, without a `/v1` suffix.
The [System One guide](typesafe-system-one.md) defines setup, compression, images, errors, and SDK acceptance.
This endpoint uses its own TypeSafe protocol path, separate from the text completion coordinator.

## Connect an OpenAI client

1. Set the base URL to the API origin followed by `/v1`.
2. Supply the tenant's LLM Proxy API key as the SDK API key.
3. Call `GET /v1/models?operation=text` with the API key. Set `LLM_PROXY_MODEL` to any returned `id`.

The example uses the `openai` JavaScript package and an account-owned provider connection. Use `client.chat.completions.create` for Chat Completions or `client.responses.create` for Responses. See the upstream [OpenAI Chat Completions API](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create) and [OpenAI Responses API](https://developers.openai.com/api/reference/resources/responses/methods/create).

```javascript
import OpenAI from "openai";

const client = new OpenAI({
  baseURL: "https://llm-proxy-api.mprlab.com/v1",
  apiKey: process.env.LLM_PROXY_API_KEY,
});

const result = await client.chat.completions.create({
  model: process.env.LLM_PROXY_MODEL,
  messages: [{ role: "user", content: "Reply with Hello." }],
});
console.log(result.choices[0].message.content);
```

The OpenAI endpoints require `Authorization: Bearer <API key>`.
The OpenAI handlers reject credentials in request bodies and query parameters other than `operation` on `GET /v1/models`.
The API key selects a tenant. It never becomes a provider credential.

## Supported fields

The server rejects unsupported fields before provider dispatch.
Each selected offering must support the requested controls.

| Endpoint | Supported inputs |
| --- | --- |
| `POST /v1/chat/completions` | `model`, text `messages`, `max_tokens` or `max_completion_tokens`, `reasoning_effort`, function `tools`, `tool_choice`, `parallel_tool_calls`, `response_format`, `stream`, `stream_options.include_usage`, `store: false`. |
| `POST /v1/responses` | `model`, text or item-array `input`, `instructions`, `max_output_tokens`, `reasoning.effort`, function `tools`, `tool_choice`, `parallel_tool_calls`, `text.format`, `stream`, `store` for OpenAI Responses routes. |
| `POST /v1/messages` | `model`, `max_tokens`, `messages`, `system`, `stream`, and offering-specific controls. [Anthropic Messages](#connect-an-anthropic-client) |
| `GET /v1/models` | API key in the bearer header. Optional `operation` query parameter with the value `text`, `dictation`, or `typed_decision` returns only the routes for that operation. An unknown, empty, or repeated `operation` parameter returns `400`. Other query parameters and a request body are rejected. |
| `POST /v1/audio/transcriptions` | Multipart `model`, one `file`, and optional `response_format: json`. |

Chat messages support `system`, `developer`, `user`, `assistant`, and `tool` roles.
Text content can be a string or an array of text parts.
Assistant history can contain function calls and `refusal: null`.
A tool result requires the exact identifier of an earlier assistant call.

Responses input supports text messages, `function_call`, and `function_call_output` items.
The client supplies complete history on each turn.
`store: true`, `previous_response_id`, resource retrieval, and encrypted reasoning state are unsupported.
An empty `include` array selects no extra output fields.
Null `prompt_cache_key`, `reasoning.summary`, and `text.verbosity` values select no control.

Both OpenAI text endpoints support named function selection, `auto`, `none`, and `required`.
An offering must declare `caller_tools` in the public capability catalog.

JSON Schema output requires `response_format.type: json_schema` or `text.format.type: json_schema`.
The selected provider must support the canonical structured request schema.
Caller tools and structured output cannot be combined in one request.
The OpenAI text endpoints reject sampling controls, provider web tools, images, and audio message parts.
Use `/v2` for canonical media inputs and supported provider web search.

## Connect an Anthropic client

Use the official `@anthropic-ai/sdk` package with the proxy API origin as `baseURL`.
Set `apiKey` to the tenant's LLM Proxy API key.
Set `anthropic-version` to `2023-06-01` explicitly in the SDK's default headers.
Call `GET /v1/models?operation=text` with the API key. Set `LLM_PROXY_MODEL` to any returned `id`.
The example uses an account-owned provider connection. See the upstream [Anthropic Messages API](https://platform.claude.com/docs/en/api/messages/create).

```javascript
import Anthropic from "@anthropic-ai/sdk";

const client = new Anthropic({
  baseURL: "https://llm-proxy-api.mprlab.com",
  apiKey: process.env.LLM_PROXY_API_KEY,
  defaultHeaders: { "anthropic-version": "2023-06-01" },
});

const request = {
  model: process.env.LLM_PROXY_MODEL,
  max_tokens: 256,
  messages: [{ role: "user", content: "Reply with Hello." }],
};
const message = await client.messages.create(request);
console.log(message.content);
```

An HTTP client can send the API key in `x-api-key`.

```sh
curl --fail-with-body \
  --header "x-api-key: $LLM_PROXY_API_KEY" \
  --header 'anthropic-version: 2023-06-01' \
  --header 'Content-Type: application/json' \
  --data '{"model":"openai/gpt-6.2-sol","max_tokens":256,"messages":[{"role":"user","content":"Summarize this idea in one sentence."}]}' \
  "$LLM_PROXY_BASE_URL/v1/messages"
```

Use `POST /v1/messages` to create a Message. A request includes `model`, positive `max_tokens`, and a nonempty `messages` array. Supply the conversation history on each request. Send exactly one credential header, either `Authorization: Bearer` or `x-api-key`, and one `anthropic-version` header. The route rejects mixed credentials, beta headers, query parameters, and undeclared fields. The API contract limits the supported content and controls to the following set. [Anthropic API versions](https://platform.claude.com/docs/en/api/versioning)

| Messages input | Offering capability |
| --- | --- |
| `messages` with `user` and `assistant` roles and string or array text content | Text. Gemini Interactions rejects assistant history. |
| Top-level `system` string or text-block array | Text routes that accept system instructions. |
| `image` blocks in user messages with `source.type: base64` | Image input. Check `image_mime_types` and `media_limits` on the offering. |
| Custom `tools`, `tool_choice`, assistant `tool_use`, and user `tool_result` | `caller_tools`. Use a choice declared by the offering. Anthropic `any` maps to catalog `required`, and a named `tool` maps to `function`. |
| `output_config.format` with `type: json_schema` and `schema` | `structured_output`. Submit caller tools and structured output in separate requests. |
| `output_config.effort` | An entry in `reasoning_efforts`. Messages accepts `low`, `medium`, `high`, `xhigh`, or `max`. |
| `temperature`, `top_p`, `top_k`, and `stop_sequences` | Individual entries in `controls`. Use either `temperature` or `top_p` in one request. The offering supplies numeric bounds. |

When a Message returns `tool_use`, run the declared function in your application. Copy its `id` to the corresponding `tool_result.tool_use_id` in the next request. Place `tool_result` blocks before text or images in that user message. The result content can be a string or a text-block array. Set `disable_parallel_tool_use` on `auto`, `any`, or `tool` when you need at most one tool call.

### Anthropic result, streaming, and recovery

The result has a proxy-owned `msg_` ID, exact `provider/model`, content blocks, stop reason, and input and output usage. Reaching the output limit returns `max_tokens` and preserves visible text and tool calls that the provider marked complete. Truncated structured output returns a provider error. The `request-id` header identifies the current HTTP request and matches `request_id` in an Anthropic error body.

`stream: true` returns buffered server-sent events after the completion coordinator finishes. The SDK can assemble them with `client.messages.stream(request).finalMessage()`. Successful events run from `message_start` through each block's start, delta, and stop, then `message_delta` and `message_stop`. A failed stream terminates with an `error` event. [Anthropic streaming guide](https://platform.claude.com/docs/en/build-with-claude/streaming)

The proxy reports input and output token measurements independently. An unavailable or partial count is zero in the Messages representation. The corresponding `X-LLM-Proxy-Request-Tokens` or `X-LLM-Proxy-Response-Tokens` header appears only for a complete measurement, including a measured zero. Accounting retains the underlying measurement state.

Supply `X-LLM-Proxy-Request-Timeout-Seconds` to select the work budget. Use a stable `Idempotency-Key` for hosted requests and omit it for account-owned provider connections. A completed replay keeps the original Message ID and receives a fresh `request-id`. An active duplicate returns `409` with the original execution ID in `X-LLM-Proxy-Request-ID` and its state in `X-LLM-Proxy-Structured-Request-State`. Use `GET /v2/requests` with the original key and the tenant's API key to reconcile the execution. [Hosted text identity](hosted-billing.md#hosted-text-identity)

### Qualify an Anthropic client route

1. Run `make test-client-protocols` against the controlled upstream fixtures. The matrix exercises JSON and server-sent events through the public listener for each active text protocol family. The offering sweep verifies the exact model, typed SSE completion, and one upstream dispatch for each enabled text offering.
2. For live qualification, discover each eligible `provider/model` using the target tenant's `GET /v1/models` result. Select the exact catalog capabilities and configured credentials for the route. Record the runtime, SDK version, model, and date.
3. Send the SDK example to each selected model and repeat with `client.messages.stream(request).finalMessage()`. Check the Message ID, route, content, stop reason, request ID, and available usage. Use the required idempotency key on hosted routes and exercise one completed replay.
4. For each declared capability, send its smallest representative request. Include a caller-tool round trip, a one-image prompt, a small JSON Schema, a supported named effort, or a sampling control as applicable. Confirm that an undeclared control returns a typed client error. Record the request IDs, response fields, and measured usage for each outcome.

## OpenCode examples

The examples use standard provider packages. They require no custom provider code.

1. Set `LLM_PROXY_API_KEY` in the process environment.
2. Copy one example to your project as `opencode.json`.
3. Set `baseURL` to the selected proxy runtime.
4. Start OpenCode in that project.

| Example | Package | Model | Acceptance |
| --- | --- | --- | --- |
| [Chat Completions](../examples/opencode/chat-completions.json) | `@ai-sdk/openai-compatible` | `openai/gpt-5.6` | Text and a local file read. |
| [Responses](../examples/opencode/responses.json) | `@ai-sdk/openai` | `openai/gpt-6.2-sol` | Text and a local file read. |

OpenCode `1.18.28` adds encrypted reasoning controls to its GPT-5 Responses requests.
Those controls are outside this API subset. Use the Chat Completions example for that OpenCode model.
The Responses example disables provider cache-key injection with `setCacheKey: false`.
Its token limits constrain the example session. They do not declare catalog limits.

## Results and errors

Non-streaming OpenAI calls return standard Chat Completions or Responses objects.
All response and output-item resource identifiers belong to the proxy.
Function call identifiers, names, and JSON argument text remain exact.
The server never executes a caller function.

`stream: true` returns a buffered server-sent event sequence after the coordinator completes.
This behavior is not provider token streaming.
Chat emits a role chunk, content or function chunks, a finish chunk, optional usage, and `[DONE]`.
Responses emits creation, progress, item, content or function-argument, item-completion, and response-completion events.
Each Responses event has a sequential `sequence_number`.
Caller cancellation and the request timeout stop active provider work.

Usage uses the canonical token counts. Unavailable usage is null.
One accepted request produces one managed usage event, regardless of its number of output items or events.
Errors use an OpenAI error object with a proxy request identifier.
Provider errors, credentials, prompts, function arguments, and generated content remain outside logs.

Hosted text requires one tenant-scoped `Idempotency-Key` under the development billing contract.
Native text, Chat Completions, and Responses use the same normalized request intent.
An active duplicate returns HTTP `202` with the original execution identifier.
A completed duplicate returns its saved result and keeps the accepted result identifier and timestamp.
Changed intent and uncertain outcomes return HTTP `409`. Expired hosted results return HTTP `410`.
Use `GET /v2/requests` to read the retained request state.
Hosted execution remains disabled until F070 acceptance passes.
See [hosted text identity](hosted-billing.md#hosted-text-identity) for the current implementation limits.

Hosted transcription also requires `Idempotency-Key`.
Native `/dictate` and client `/v1/audio/transcriptions` share an identity for identical audio, format, provider, and model.
Concurrent requests return HTTP `202`. Changed intent and uncertain outcomes return HTTP `409`.
Expired saved transcripts return HTTP `410` without another provider call.
`GET /v2/requests` returns the saved transcript in its `text` field.
See [hosted dictation](hosted-billing.md#hosted-dictation) for usage evidence and acceptance limits.

Model discovery lists only usable tenant routes in identifier order.
`owned_by` comes from the model publisher in the catalog.
`created` records catalog entry creation from repository history. It does not claim a model release date.

## Native clients

The Go package, Python package, and CLI continue to use `/v2`.
Native messages retain media attachments, tenant defaults, provider web search, and durable structured request reconciliation.
The new native fields are `tools`, `tool_choice`, `parallel_tool_calls`, assistant `tool_calls`, and `tool_call_id`.
A native tool result returns JSON with `type: tool_calls`, `text`, `tool_calls`, and `usage`.
A normal text result retains its current format.
The Go and Python clients expose these request fields. Their text methods return the response body.

## Hosted Request Keys

Each hosted text request requires a stable key for its complete request intent.
Go uses `MessagesRequestInput.IdempotencyKey` for native and Responses requests.
Python uses `ClientMessagesRequest.idempotency_key`.
These fields send the `Idempotency-Key` header. They do not require a structured-output schema.
The server rejects a key on unstructured text that uses customer-owned provider credentials.

```python
from llm_proxy_client import ClientMessage, ClientMessagesRequest, ClientStructuredOutput

request = ClientMessagesRequest(
    messages=(ClientMessage(role="user", content="Summarize this result."),),
    model="gpt-6.2-sol",
    idempotency_key="report-42",
)

structured_request = ClientMessagesRequest(
    messages=(ClientMessage(role="user", content="Return a decision."),),
    model="gpt-6.2-sol",
    structured_output=ClientStructuredOutput(schema={"type": "object"}),
    idempotency_key="decision-42",
)
```

`ClientStructuredOutput` contains only the schema. The enclosing request owns its key.
The CLI accepts the same key through `--idempotency-key`:

```bash
llm-proxy-client --provider openai --model gpt-6.2-sol \
  --prompt 'Summarize this result.' --idempotency-key report-42
```

An identical request reuses the accepted execution across these clients.
The clients do not create keys or retry provider work automatically.
Go reports HTTP `202` through `StructuredRequestPendingError` and its `Snapshot()` method.
Python reports `LLMProxyRequestPendingError` with a `snapshot` field.
The CLI reports a pending error and exits without generated text.

Go `GetStructuredRequest` and Python `get_text_request` read `GET /v2/requests` without provider dispatch.
A successful hosted status read contains the saved JSON completion envelope.
An expired result remains a failure with HTTP `410` and `hosted_result_expired`.
Go exposes recognized codes through `HTTPFailure.ProxyErrorCode()`.
Python exposes them through `LLMProxyHTTPError.proxy_error_code`.
The journal keeps the accepted identity after result expiry.

Run `make test-hosted-clients` for service, package, CLI, and Python installation checks.
The service tests use controlled provider responses. They do not prove production financial admission.

## Go client protocol selection

`ConfigInput.Protocol` selects the message completion protocol.
`ProtocolNative` is the default and uses the native `/v2` text contract.
`ProtocolOpenAIResponses` uses `POST /v1/responses` with Bearer authentication.
An unknown protocol causes a configuration error. Protocol selection is fixed for each client.

For OpenAI Responses, set these client fields:

```go
llmproxyclient.ConfigInput{
    Protocol: llmproxyclient.ProtocolOpenAIResponses,
    BaseURL:  "https://llm-proxy.example.com",
    Secret:   apiKey,
    Provider: "openai",
}
```

Use a service-root BaseURL without credentials, query parameters, or a fragment.
Select the exact model in `MessagesRequestInput.Model` or the current model profile.
The client sends `provider/model` in the standard `model` field.
It sends ordered messages in `input`, the output budget in `max_output_tokens`, and effort in `reasoning.effort`.
`MessagesRequestInput.Store` overrides OpenAI response storage for one request.
The Responses result envelope reports `store: false` for the Proxy response resource. The request field controls the upstream OpenAI resource.
The client uses the proxy timeout header for the work budget.

`PostMessages` returns text through the selected protocol.
`PostMessagesCompletion` also returns optional model and usage data for OpenAI Responses.
Native completion results contain text with unknown measurements.
The Responses client supports synchronous text completion. It rejects media, caller tools, web search, and durable structured requests before dispatch.
Use the documented client contracts for those requests.

## Go completion measurements

The Responses client reads completed `output` messages and their `output_text` content.
It reads `model` and the standard `usage.input_tokens`, `usage.output_tokens`, and `usage.total_tokens` fields.
This client enhancement requires no new proxy response header or server deployment.

Read `Text()` after success. Read `ResolvedModel()` and `Usage()` when available.
An empty model means unknown identity. A nil usage value means unknown counts.
A measured zero remains zero. Missing metadata does not change text completion success.
The proxy response identifies the selected catalog route. It does not identify a provider-reported revision.
Keep the requested model in a different field.

`MetadataError()` reports invalid optional metadata. This diagnostic does not change completion success.
Valid text remains available. The diagnostic excludes response content.
Invalid usage remains unknown. Other valid metadata remains available.
HTTP failures, incomplete responses, refusals, and unsupported output return a completion error.
The proxy keeps its existing failure accounting.

## Validation

Run `make test-protocol-acceptance` for the shared local provider qualification.
The target starts the real service and uses the official Go client.
It also runs the OpenAI SDK, native client, OpenCode, connection, persistence, media, lifecycle, and usage scenarios.
The tests use fake provider servers and isolated local data.
OpenAI SDK `7.10.0` and OpenCode `1.18.28` are pinned in test dependencies.

## Qualify another provider

Use this procedure when a provider can use a current protocol adapter.

1. Add a disposable provider definition to the test catalog.
2. Select request and response codecs, typed variations, authentication,
   lifecycle, operation, request profile, controls, and media inputs in the
   test case.
3. Supply test connection values through `ManagedTenantTestConfiguration`.
4. Use the real HTTP service and the official Go client for the request.
5. Verify public discovery, connection fields, secret masking, routing, tenant isolation, restart behavior, and usage.
6. Verify that unsupported controls and invalid credentials cause no provider request.
7. Verify wrong endpoints, malformed results, and incorrect usage totals with the negative controls.
8. Run `make test-protocol-acceptance`.
9. Add the provider definition to `configs/providers.yml` only after the local qualification passes.
10. Run `make test-provider-catalog` after the catalog change.

Do not add a production provider constant for the disposable definition.
Keep live-provider qualification in the live-provider harness.

The protocol references are the [OpenAI Responses API](https://developers.openai.com/api/reference/typescript/resources/responses/methods/create)
and [OpenCode provider configuration](https://opencode.ai/docs/providers/).


## Asset uploads and Python media waits

The Go and Python asset clients send the tenant's API key in the Authorization header.
They remove query credentials from the upload URL, including credentials in the configured base URL.
The asset route rejects query credentials.

Both clients accept every asset MIME type that the gateway declares in OpenAPI.
These types include JPEG, PNG, WebP, M4A (`audio/mp4` or `audio/m4a`), MPEG audio, WAV, FLAC, Ogg, MP4 video, WebM, JSON, SubRip, and raw binary audio.
Asset uploads preserve exact bytes. Message attachments retain their separate type constraints.
Gemini Interactions routes accept `audio/mp4` narration attachments.
ElevenLabs alignment, HeyGen audio inputs, and Dictator audio operations accept `audio/m4a`, `audio/mpeg`, `audio/wav`, `audio/flac`, and `audio/ogg` assets.
Upload responses include the resolved request-timeout header. Metadata responses do not require that header.

The Python media wait checks its deadline before each status request.
It supplies the remaining timeout to the HTTP transport and stops polling when the budget expires.
A custom Python response opener must accept the keyword argument `timeout` and apply it to its HTTP request.
The argument is a number of seconds or `None` for a request without a client timeout.
The opener returns `ClientHTTPResponse(status_code, body, headers)`.
The response retains HTTP status and immutable headers as well as decoded text.
All Python client operations use this response contract.

Speech generation and conversion use the common media operation API. See [provider speech](provider-speech.md) for inputs and output artifacts.

## Hosted financial requests

F091 adds tenant-owned financial reads for existing hosted requests.
These resources require the tenant's API key.
They do not require a management session or account owner authority.

| Resource | Required identity |
| --- | --- |
| `GET /model/v1/financial-requests` | `Idempotency-Key` header |
| `GET /model/v1/financial-requests/{request_id}` | Retained request ID |

Go provides `GetFinancialRequest` and `GetFinancialRequestByID`.
Python provides `get_financial_request` and `get_financial_request_by_id`.
The SDKs return typed financial evidence and reject inconsistent receipts.
Each method reads once without provider dispatch or automatic retries.

The response separates `pending`, `uncertain`, `settled`, and `definitely_undispatched_released` states.
Only a settled request has an original settlement receipt.
A failed request with provider work settles with a zero receipt. Its `execution_state` is `failed` or `uncertain`.
A customer-cancelled request with known usage settles with its measured charge. A request without provider work has no receipt. See [Failed Work Settlement](hosted-billing.md#failed-work-settlement).
The receipt retains its exact rational charge, posted cents, and settlement time.
Account fractions can make posted cents differ from the rounded request charge.
Later credits and corrections remain separate from the original receipt.

Financial evidence remains available after execution payload deletion or grant revocation while the tenant's API key remains valid.
Other tenants receive HTTP 404, including tenants that share the billing account.
An ordinary request without a hosted reservation has no hosted financial receipt.
These reads do not create a quote before execution.
F092 tracks the separate quote and bound execution contract.

## Quoted hosted execution

F092 adds a separate execution contract with a mandatory quote.
Existing native and media resources keep their current contracts.
The new resources require the application tenant's API key.

| Resource | Operation |
| --- | --- |
| `POST /model/v1/financial-quotes` | Reserve a quote for a typed intent and processing digest. |
| `GET /model/v1/financial-quotes` | Recover the original quote with `Idempotency-Key`. |
| `GET /model/v1/financial-quotes/{quote_id}` | Read retained quote state. |
| `PATCH /model/v1/financial-quotes/{quote_id}` | Release an unconsumed quote with its revision. |
| `POST /model/v1/financial-quotes/{quote_id}/executions` | Consume the quote for the exact original intent. |
| `GET /model/v1/financial-quotes/{quote_id}/executions` | Read the original result without provider work. |

Quote creation uses one tenant-scoped idempotency key.
The typed intent selects `native_v2` or `media_operation`.
Native requests require an explicit model and structured output schema.
Media requests support image generation and editing through the existing image adapters.
The processing digest is the application's exact recipe identity.
The server retains an opaque request digest that includes normalized inputs and materialized asset identities.

Quote creation reserves the catalog's enforceable maximum in integer USD cents.
It does not call a provider or create a queued operation.
The quote expires five minutes after creation.
Expiry recovery releases only unconsumed reservations.
Reads do not process expiry, release funds, or start work.

A quote has `reserved`, `consumed`, `expired`, or `released` state.
Key replay returns the original quote, including its final state.
It does not create another reservation.
A released or expired quote proves that its reservation cannot fund execution.
A consumed quote requires execution and financial reconciliation.
A lost response alone does not prove a zero charge.

Execution requires the same processing digest and normalized intent.
It uses the original hold and price snapshot.
The server checks current grant, assignment, account authority, and the pinned attempt bound before provider work.

Expiry applies before consumption.
It does not release an active execution's hold.
The execution response headers bind the quote ID, processing digest, and request digest.
Model output does not supply these trusted identifiers.

Go uses `NewNativeFinancialQuoteInput`, `NewMediaFinancialQuoteInput`, and the client's financial quote methods.
Python uses `FinancialQuoteInput.native`, `FinancialQuoteInput.media`, and `QuotedClient`.
Both SDKs keep quote handles and submitted input immutable.
The SDKs reject changed intent, foreign quote identities, and inconsistent execution headers.
Quote and financial reads require no original candidate payload.

A quoted financial request includes `quote.id` and `quote.processing_digest`.
A reserved quote has `execution_state=quote_reserved` and an empty `execution_id`.
An unconsumed released or expired quote also has no execution ID.
Only consumption creates an execution identity.
After result expiry, execution reads return HTTP 410 while quote and financial evidence remain readable.

Failed quoted processing settles with a zero charge and returns the complete reservation.
Customer-cancelled processing with known usage settles with its measured charge. See [Failed Work Settlement](hosted-billing.md#failed-work-settlement).
Completed processing with unknown or excessive measurements retains financial uncertainty and the reservation.
An uncertain media result also retains the reservation.
The original receipt keeps exact rational charges separate from posted integer cents.
Later credits remain separate from that immutable receipt.
