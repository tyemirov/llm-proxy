# Client guide

Examples with `http://localhost:8080` use a directly started service. The `make up` stack uses `https://localhost:8080` and a [local certificate](local-setup.md#https).

Use the [README first request](../README.md#first-request) for account and tenant setup.
For the SDK you already use, see [OpenAI client setup](client-protocols.md#connect-an-openai-client) or [Anthropic client setup](client-protocols.md#connect-an-anthropic-client).

## Application SDKs

Go, Python, Node.js, Swift, and Kotlin expose the same application operations and JSON fields through types generated from OpenAPI. Each operation declares its path, query, headers, request body, and result representations. Results retain the original HTTP status, headers, and bytes. [OpenAPI contract](openapi.yaml)

| Runtime | Package and entry point |
| --- | --- |
| Go | Use an operation such as `llmproxysdk.TypedGetTenantAsset.Call(ctx, client, input)` with `llmproxysdk.GetTenantAssetInput`. |
| Python | Use `TypedOperations.GET_TENANT_ASSET.call(client, {"path": {"asset_id": asset_id}})`. Request and result types are in `llm_proxy_client.models`. |
| Node.js | Await `client.callTyped(Operation.GetTenantAsset, {path: {asset_id: assetId}})`. The package exports TypeScript models and status-specific results. [Node package](../node/README.md) |
| iOS | Await `client.getTenantAsset` with `GetTenantAssetRequest`. Provide the application origin and access-token callback. [Swift package](../sdk/swift/README.md) |
| Android | Call `client.getTenantAsset` with the generated request in a coroutine. Provide the application origin and access-token callback. [Android package](../sdk/android/README.md) |

Backend clients take the tenant's API key from application configuration. Mobile clients route each operation through the application backend under `/api/llm`. Use the Go application adapter with the app's session validator, route and budget authorization, and ORM connection. The adapter resolves the gateway client from the authenticated scope and binds request identities and private resources before returning them. [Go application adapter](../pkg/llmproxyapp/adapter.go).

The adapter authorizes resource-bearing JSON using the documented field names. A provider-specific `video.generate` input can reference a gateway asset through the exact top-level `asset_id` field. Its other input fields and controls carry provider data.

For `uploadTenantAsset`, send the file bytes and set `Content-Type`. Use the raw request interface for a format that has no named upload variant in your SDK. All five SDKs accept new MIME strings in message attachments, asset metadata, partial outputs, and the image formats in the public catalog. Supply at least one non-whitespace character in each declaration. In Swift and Kotlin, the attachment and asset `mimeType` fields and each entry in `imageMimeTypes` use `String`.

Uploads and successful `downloadTenantAsset` responses preserve the exact file bytes, even for `application/json`. Use `Data` in Swift and `ByteArray` in Kotlin for these files. The SDKs decode asset metadata and JSON errors separately.

The application adapter returns HTTP 400 with `invalid_request` for an empty upload or a missing, blank, or repeated `Content-Type` header. The gateway checks MIME syntax and format support. A malformed or unsupported upload declaration returns HTTP 400 with `asset_invalid`. The adapter passes this response through to the caller.

When the application adapter rejects a request, Swift and Kotlin decode an `ApplicationErrorEnvelope` with a stable code, message, and request ID. For `HEAD`, the adapter sends those fields in response headers. The typed result preserves the observed status, headers, and bytes. Gateway errors keep the representations declared for the operation.

Call `GET /v1/models?operation=text` through the typed `listClientModels` operation for tenant-authorized text offerings, and use any returned `id` as the exact model ID. Each record's `llm_proxy_text_offering` describes its controls, reasoning values, and limits. Native completion metadata includes the resolved provider and model, request ID, completion state, and measured token counts when available.

Go, Python, Node.js, Swift, and Kotlin support opt-in, bounded recovery for eligible operations. Use the original request key or resource ID to check accepted work. Status reads honor `Retry-After` and keep the last complete response on deadline or cancellation. Media cancellation uses the cancellation operation.

An explicit option permits one repeat of the same native request when the status read returns `X-LLM-Proxy-Retry-Allowed: same-intent`. Wait for the remaining `Retry-After` delay on that response. An uncertain submission keeps its original key for reconciliation. See [request execution](request-execution.md) for the failure codes and retry rules.

Run `make test-sdk-conformance` for the clean Go, Python, and Node consumers. Run `make test-sdk-conformance-ios` on macOS with Xcode and `make test-sdk-conformance-android` with the Android SDK and an emulator image. The corpus validates every application operation and media request variant through the installed package's public interface. [Conformance suite](../tests/sdk-conformance/README.md).

## Usage

### Client authentication and configuration boundary

The installable `llm-proxy-client` command does not discover a user-level or
system-level YAML configuration file. It accepts `--base-url` and `--api-key`,
with `LLM_PROXY_BASE_URL` and `LLM_PROXY_API_KEY` as their environment
counterparts; the Go and Python libraries accept the same values through
application-supplied configuration. The only optional file-based client
configuration input is an application-owned JSON model profile for per-user
provider/model selection. Service `config.yml` remains server-side operator
configuration and is never loaded by a bundled client.

Native text, dictation, asset, media, and OpenAI client calls authenticate with
`Authorization: Bearer <API key>`. The obsolete `key` query parameter is rejected,
including when a valid bearer header is present.
The dashboard's copyable request reads the key from `$LLM_PROXY_API_KEY` in the
bearer header. Copy the one-time API key separately and store it in that variable.
MCP uses account OAuth authorization.

The MPR UI/TAuth session instead authorizes management actions such as
creating an API key or saving a provider key. It does not authenticate a
direct `POST /v2` request. Upstream provider API keys stay only in
authenticated tenant management storage. A client must never send them.

For an end-to-end first request and the boundary between these credentials, see
the [client authentication guide](https://llm-proxy.mprlab.com/resources/llm-proxy-client-authentication/).

### Installable prompt client

Install the reusable JSON POST client:

```shell
go install github.com/tyemirov/llm-proxy/llm-proxy-client@latest
```

Use it with explicit flags:

```shell
llm-proxy-client \
  --base-url "http://localhost:8080/?provider=gemini" \
  --api-key "$LLM_PROXY_API_KEY" \
  --prompt "Summarize this"
```

Or read configuration and prompt text from environment/stdin:

```shell
export LLM_PROXY_BASE_URL="http://localhost:8080/"
export LLM_PROXY_API_KEY="..."
printf 'large prompt...\n' | llm-proxy-client --max-tokens 4096
```

For a route whose catalog declares the value, override the tenant default for
one request with `--reasoning-effort`:

```shell
llm-proxy-client \
  --base-url "http://localhost:8080/?provider=openai" \
  --api-key "$LLM_PROXY_API_KEY" \
  --model gpt-6.2-sol \
  --reasoning-effort high \
  --request-timeout-seconds 900 \
  --prompt "Summarize this"
```

The client always uses canonical `POST /v2` with a JSON body. It keeps
non-payload query parameters such as `provider`, strips body-owned query fields
such as `prompt` and `model`, and sends the prompt as a v2 `user` message.
`--system-prompt` becomes a v2 `system` message. Optional `model`,
`web_search`, `max_tokens`, and `reasoning_effort` values remain body fields.
When `--model` is omitted, the body omits `model` so llm-proxy uses the selected
provider's configured default model. `--request-timeout-seconds` is instead
serialized as `X-LLM-Proxy-Request-Timeout-Seconds`; omitting the flag omits the
header and selects the server default. The obsolete `--timeout` flag is not an
alias and is rejected.

The Go package under `pkg/llmproxyclient` uses native `/v2` by default.
It also provides the selected [OpenAI Responses protocol](client-protocols.md#go-client-protocol-selection).
For native messages, construct a
`MessagesRequest` with `NewMessagesRequest` and send it with
`Client.PostMessages`. `MessagesRequestInput.ReasoningEffort` is an optional
nonblank request override; the proxy validates it against the exact resolved
provider/model capability before it calls upstream.

Use `Client.GetPublicCapabilities` to read provider offerings and media limits.
The client owns the public resource path, response boundary, and typed offering
contract. Applications must not reproduce that HTTP operation.

Set `MessagesRequestInput.RequestTimeoutSeconds` when one request needs a
specific proxy work budget:

```go
requestTimeoutSeconds := 900
request, err := llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{
    Messages: []llmproxyclient.MessageInput{
        {Role: "user", Content: "Summarize this"},
    },
    RequestTimeoutSeconds: &requestTimeoutSeconds,
})
if err != nil {
    return err
}
text, err := client.PostMessages(ctx, request)
```

For a route whose model catalog declares image input, construct media through
the official client and attach it to a user message:

```go
frameBytes, err := os.ReadFile("frame.png")
if err != nil {
    return err
}
frame, err := llmproxyclient.NewImageAttachment(llmproxyclient.ImageAttachmentInput{
    MIMEType: "image/png",
    Data:     frameBytes,
})
if err != nil {
    return err
}
request, err := llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{
    Messages: []llmproxyclient.MessageInput{{
        Role:        "user",
        Content:     "Inspect this exact frame.",
        Attachments: []llmproxyclient.MessageAttachment{frame},
    }},
    Model: "gemini-3.6-flash",
})
if err != nil {
    return err
}
text, err := client.PostMessages(ctx, request)
```

The API decides which formats it can store and which a model can receive.
A format can be valid for storage and still be rejected in a message.
For example, the API stores Ogg audio and rejects Ogg message attachments
with HTTP 400 before contacting a provider.

`UploadAsset` sends the supplied bytes under the declared MIME type.
`NewImageAttachment` and `NewAudioAttachment` copy nonempty bytes and encode
them as base64. The asset constructors send the asset ID and declared type.
The clients require a nonblank declaration. For uploads, they also check
that the HTTP transport can send the header. They preserve case, parameter
values, and attachment order. The API validates the declaration, checks
the media bytes and message roles, and determines model support before
dispatch. It accepts any ASCII letter case for supported bare attachment
types such as `IMAGE/PNG` and `Audio/MP4`. It stores these types in lowercase.
Use the type returned by the API for a stored asset. A different type on the
attachment can cause HTTP 400 with `asset_mime_mismatch`.

For Gemini Interactions, send audio-only AAC recordings in M4A containers as
[`audio/mp4`](https://www.rfc-editor.org/rfc/rfc4337#section-2) in either attachment form.
The proxy checks the MP4 tracks before dispatch and reports HTTP 400 for video,
unsupported audio codecs, or malformed container metadata. It sends the same
bytes as [`audio/m4a` to Gemini](https://aistudio.google.com/api-reference/interactions-api#Resource:AudioContent).
The asset ID and MIME type stay unchanged. Vertex AI accepts `audio/m4a`,
`audio/mpeg`, and `audio/wav` for audio messages.

Use `UploadAsset` when the application needs a reusable tenant asset. The
returned record contains the opaque asset id, MIME type, byte count, state,
and expiry. Construct the attachment from that exact record:

```go
asset, err := client.UploadAsset(ctx, llmproxyclient.AssetUploadInput{
    MIMEType: "image/png",
    Data:     frameBytes,
})
if err != nil {
    return err
}
frame, err := llmproxyclient.NewImageAssetAttachment(
    llmproxyclient.ImageAssetAttachmentInput{
        AssetID:  asset.AssetID,
        MIMEType: asset.MIMEType,
    },
)
```

`NewAudioAssetAttachment` provides the corresponding audio constructor. Both
asset constructors serialize `asset_id` instead of `data` and preserve the
same attachment union.

The request value controls only the proxy budget header. `ctx` remains the Go
caller's independent cancellation authority, and the injected `HTTPDoer` may
have its own explicitly selected transport policy. The package does not add a
total-response timeout.

Every completed non-2xx response returns an `*llmproxyclient.HTTPFailure`.
Use `errors.As` to read its `StatusCode()` and recognized stable
`ProxyErrorCode()` values; `errors.Is(err,
llmproxyclient.ErrClientHTTPFailure)` also remains true. Raw response bodies
are never included in or exposed by the returned error. Transport and response
read failures preserve `ErrClientHTTPFailure` without fabricating a completed
HTTP status.

For a structured request, retain its original `MessagesRequestInput.IdempotencyKey`
and tenant configuration. By default, `GetStructuredRequest(ctx, originalKey)`
sends one `GET /v2/requests` with that exact key. A pending `202` read returns a
`StructuredRequestResult`; a pending `202` POST returns a
`StructuredRequestPendingError`, whose `Snapshot()` carries the same metadata.

To submit a customer-owned structured request asynchronously, set
`MessagesRequestInput.RespondAsync` in Go or `ClientMessagesRequest.respond_async`
in Python. Supply the structured output schema and idempotency key and omit the
request timeout. A `202` is reported through `StructuredRequestPendingError` in
Go or `LLMProxyRequestPendingError` in Python. Read the original key with
`GetStructuredRequest` or `get_text_request` until the request reaches a terminal
state.

For structured OpenAI requests using your own credentials, select the
[upstream execution mode](request-execution.md#structured-json-output-and-reconciliation)
independently. Omission and `background` enable polling. To accept a job
immediately and have the proxy wait for the original OpenAI response, send
these headers on `POST /v2` along with the usual API key and idempotency key.

```http
Prefer: respond-async
X-LLM-Proxy-Execution-Mode: foreground
```

In Go, set `MessagesRequestInput.RespondAsync` to `true` and
`MessagesRequestInput.ExecutionMode` to `"foreground"`. In Python, set
`respond_async=True` and `execution_mode="foreground"` on `ClientMessagesRequest`.
Keep the same mode for replays. Only the original key is needed for status reads.

Both `HTTPFailure.RetryAfter(now)` and `StructuredRequestResult.RetryAfter(now)`
return a future deadline from the response's `Retry-After` header, or zero when
no future deadline is available. This includes empty-body HTTP failures such as
an ingress `429`. If a status read receives an empty `429` with `Retry-After`,
keep the request unresolved and read the same key after the indicated cooldown.
The snapshot retains this timing after a response-body read
failure and when the caller handles a classified error. Delta seconds are
relative to the supplied `now`. HTTP dates retain their absolute deadline.
Malformed values, zero seconds and past dates give zero. Delta seconds too
large for `time.Duration` saturate at its maximum positive value.

To opt in to retries for failed reads, set `StructuredReadRetry` when you
create the Go client's configuration. Three retries allow up to four GETs.
The client returns the first valid response, including a pending snapshot.
When retries are exhausted, it returns the last error. The caller's context
controls cancellation during the read and backoff. Use `errors.Is` to recognize
cancellation and deadline errors, including on the final read.

```go
const maxReadRetries = 3
config, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{
    BaseURL:             baseURL,
    Secret:              apiKey,
    StructuredReadRetry: llmproxyclient.RetryPolicy{MaxRetries: maxReadRetries},
})
if err != nil {
    return err
}
client, err := llmproxyclient.NewClient(config, httpClient)
if err != nil {
    return err
}
result, err := client.GetStructuredRequest(ctx, originalKey)
```

The policy applies only to reads with the original key. It retries transport
and response-read errors, invalid status payloads, HTTP `408`, `429`, and
`5xx`, and a `404 structured_request_not_found` while a receipt may still
become visible. Credential errors, an expired result, and a recorded provider
failure or uncertain outcome return immediately.

For a durable scheduler, use the single-attempt client and ask the same
policy when to schedule the next retry.

```go
policy := llmproxyclient.RetryPolicy{MaxRetries: maxReadRetries}
result, err := client.GetStructuredRequest(ctx, originalKey)
decision := policy.AfterStructuredRead(time.Now(), consecutiveFailures, result, err)
```

Persist `decision.ConsecutiveFailures` and `decision.NextRetryAt` with the
original key when a retry is due. With a zero retry time, handle the returned
result or error. A valid pending snapshot clears the failure count. Use
`StructuredRequestPollAt(now, pollNumber, result, nil)` to schedule the next
poll of a pending request.

Retries and pending polls use minimum delays of 10, 20, 40, and 60 seconds,
then 60 seconds for subsequent attempts. A valid `Retry-After` raises the
minimum, including above 60 seconds. Use `ResponseRetryAfter(now, err)` to
check for an explicit wait after a submission or a quoted execution call. It
reads wrapped errors and retains the deadline when a response body is
truncated or a pending payload is invalid.

### Python structured request recovery

Set `structured_request_retries` when constructing the Python client to opt in
to recovery. A value of three allows three retries after the initial attempt.
The default is zero. Supply a stable key for each distinct review and a JSON
schema for its output.

```python
from llm_proxy_client import Client, ClientConfig, ClientMessage, ClientMessagesRequest, ClientStructuredOutput

client = Client(ClientConfig(
    base_url=base_url, secret=api_key, structured_request_retries=3,
))
request = ClientMessagesRequest(
    messages=(ClientMessage(role="user", content=review_prompt),),
    model=model,
    structured_output=ClientStructuredOutput(schema=review_schema),
    idempotency_key=review_key,
    request_timeout_seconds=work_budget_seconds,
)
review = client.post_messages(request)
```

When a gateway times out, the client checks the original key. It returns saved
output immediately and polls work that the proxy reports as pending. Failed
status reads use incremental backoff and honor a longer `Retry-After`. The
configured request budget also bounds each reconciliation window. The default
window is 900 seconds when the caller omits a budget.

The client submits again with the same key only when the saved failure confirms
a timeout, provider rate limit, or temporary service outage. A customer-owned
synchronous request can then start a new attempt. A hosted request retains its
failed execution. An uncertain or expired execution ends recovery. A content
or schema rejection is terminal. Each call shares its retry budget across
failed reads and additional submissions.

## Image failure diagnostics

Read `error.code` on the image operation. A repeated read or submission with
the same idempotency key returns the recorded decision.
Update clients with closed error enums, including the Swift SDK, before
serving these codes. Older enums cannot decode the four new image values.

| Code | Evidence |
| --- | --- |
| `image_moderation_input` | The provider blocked the prompt or input images. |
| `image_moderation_output` | The provider blocked a generated result. |
| `image_moderation_blocked` | The provider confirmed moderation and did not identify a stage. |
| `image_request_invalid` | The provider identified an invalid request. Check the parameters and assets. |
| `provider_error` | The provider failed without a more specific public classification. The cause can be unrelated to content. |

For an image moderation code, `error.moderation_categories` lists the content
that the provider reported: `violence`, `sexual`, `self-harm`, `hate`,
`harassment` or `illicit`. The field is absent when the provider reports no
recognized category. Use it to change only the blocked content.
Earlier Go and Python clients and earlier Swift and Android SDKs reject this
field. Update clients that read media operations before you deploy the gateway.

Use the operation ID to find the private `image provider failure` log entry.
It records the HTTP status, recognized provider code, validated request ID,
moderation stage and recognized categories when available. It omits the
provider message, prompt and image data. A timeout or server error can
leave the operation uncertain. Reconcile that operation before considering
another submission.

## Media client cutover

This media contract change requires one coordinated server and client update.
The prior server rejects current media clients. The current server rejects prior
media clients.

For text-only applications, this media change does not require a source change.
Inline media helpers keep their function signatures, but their serialized form
changes. Complete these steps before you resume media traffic:

1. Stop media requests to the prior server.
2. Update each Go application to `llmproxyclient@latest`.
3. Remove `SHA256` from `ImageAssetAttachmentInput` and
   `AudioAssetAttachmentInput` values.
4. Stop reading `Asset.SHA256` from asset upload results.
5. Update each Python application to this repository release.
6. Remove the third argument from `image_asset_attachment` and
   `audio_asset_attachment` calls.
7. Stop reading `ClientAsset.sha256` from asset upload results.
8. For direct HTTP integrations, remove `sha256` from each attachment.
9. Remove `X-LLM-Proxy-Asset-SHA256` from each direct asset upload.
10. Remove `sha256` from each expected asset response.
11. Update fake server fixtures to use the exact current request and response
    shapes.
12. Run each application's fake server tests against the updated official
    client.
13. Stop the prior server.
14. Move root-level `ast_*.json` and `ast_*.data` files from
    `server.asset_store_path` to a private backup directory.
15. Keep the `structured-requests` directory unchanged.
16. Start the current server and the updated applications.
17. Upload retained source media again and replace each stored prior `asset_id`.
18. Resume media traffic after the server and all applications pass acceptance
    checks.

Do not deploy a current media client against the prior server. Do not deploy
the current server while a prior media client remains active. Do not add a
dual-shape client or server bridge.

Applications that use `GetPublicCapabilities` must update their fake responses.
Each response must contain nonempty offerings with `wire_contract`,
`execution_lifecycle`, and all required media limit records. The client returns
`ErrClientHTTPFailure` for an incomplete successful response.

To upgrade the Go package and CLI:

```shell
go get github.com/tyemirov/llm-proxy/pkg/llmproxyclient@latest
go install github.com/tyemirov/llm-proxy/llm-proxy-client@latest
```

Remove `ConfigInput.Timeout` from existing Go integrations and move the desired
proxy budget to `MessagesRequestInput.RequestTimeoutSeconds`. Use a caller
context only when the application intentionally needs an independent,
potentially shorter cancellation deadline.

#### Model selection without application redeployment

Every bundled client deliberately leaves `model` out of a request when the
caller does not set it. This is the correct integration when LLM Proxy owns
model selection: a managed-tenant owner can change that tenant's routing
default in the LLM Proxy dashboard, and the next model-omitting request uses
the saved default without an application code or deployment change. An explicit
`--model` or request `model` pins that one request and does not follow a tenant
default.

Changing an offering's `default_operations` in service configuration affects
only requests that resolve through that provider default. It does not rewrite
a managed tenant's saved routing default or saved provider setting.

#### Application-user model profiles

For application-owned, per-user selection, configure one client instance with
that user's JSON model-profile path. The document contains exactly these two
nonblank string fields and never contains credentials or TAuth material:

```json
{
  "provider": "gemini",
  "model": "gemini-3.6-flash"
}
```

The client reads this file for every outbound v2 request. An application can
write a replacement in the same filesystem and atomically rename it onto the
user's profile path; the next request from the existing client instance then
uses the new provider/model pair. The application continues to own the user
identity, authorization, storage, and atomic publication of that file.

Use the profile directly from the installable CLI:

```shell
llm-proxy-client \
  --base-url "http://localhost:8080/" \
  --api-key "$LLM_PROXY_API_KEY" \
  --model-profile "/var/lib/my-app/users/42/model.json" \
  --prompt "Summarize this"
```

For the Go package, inject the application's file reader when creating the
validated config once:

```go
config, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{
    BaseURL:            "http://localhost:8080/",
    Secret:             apiKey,
    ModelProfilePath:   userModelProfilePath,
    ModelProfileReader: os.ReadFile,
})
if err != nil {
    return err
}
client, err := llmproxyclient.NewClient(config, http.DefaultClient)
if err != nil {
    return err
}
```

`Config.MessagesPostURL` also resolves the current profile and therefore returns
`(string, error)` in profile-capable client versions.

The profile is the sole provider/model source in this mode. Do not combine it
with `--model`, a request `model`, `--provider`, `ConfigInput.Provider`, or a
`provider` or `model` query parameter on the base URL. The clients reject those
competing inputs; they never choose a winner or retain a previous parsed
profile. A missing, unreadable, malformed, incomplete, or unsupported profile
also fails that request before HTTP with `ErrInvalidModelProfile` (Go) or
`LLMProxyModelProfileError` (Python). The proxy remains responsible for
validating whether the resulting provider/model pair is supported.

Without a profile path, the model-omitting tenant/provider-default path above
remains the separate normal contract.

### Python client package

Python 3.11 and later can install the selected release wheel directly.

```shell
uv pip install /path/to/llm_proxy_client-<version>-py3-none-any.whl
```

Select the wheel or source distribution for the approved `v1.X.X` repository release. Both Python artifacts carry the version without the `v` prefix. Hosts with multiple providers can import the client when the LLM Proxy provider is enabled.

Build both artifacts locally with `make python-sdk-artifacts`. Test the backend and plugin configuration models with the packaged consumers. [Go application example](../examples/sdk-parity/goapp/service.go), [Python plugin example](../examples/sdk-parity/python_plugin.py)

```python
import os

from llm_proxy_client import (
    Client,
    ClientConfig,
    ClientMessage,
    ClientMessagesRequest,
    image_asset_attachment,
)

client = Client(
    ClientConfig(
        base_url="http://localhost:8080/?provider=gemini",
        secret=os.environ["LLM_PROXY_API_KEY"],
    )
)

text = client.post_messages(
    ClientMessagesRequest(
        messages=(ClientMessage(role="user", content="Summarize this"),),
        max_tokens=512,
        request_timeout_seconds=900,
    )
)
```

The Python client has the same asset contract:

```python
asset = client.upload_asset(frame_bytes, "image/png")
frame = image_asset_attachment(asset.asset_id, asset.mime_type)
text = client.post_messages(
    ClientMessagesRequest(
        messages=(
            ClientMessage(
                role="user",
                content="Inspect this exact frame.",
                attachments=(frame,),
            ),
        ),
        model="gemini-3.6-flash",
    )
)
```

`ClientMessagesRequest.reasoning_effort` is the same optional per-request
override. Supply a nonblank value only for a resolved provider/model route that
declares it; omit the field to retain the tenant default.
`ClientMessagesRequest.request_timeout_seconds` serializes the canonical proxy
work-budget header. Omit it to use the server default.

The current Python client does not accept `ClientConfig.timeout_seconds`. Move that value to
each `ClientMessagesRequest` that needs it. The default urllib transport is
called without a total-response timeout; applications that intentionally need
an independent transport deadline can continue to inject an opener that owns
that policy.

The Python package is v2-only. For chat-transcript callers, send the same
`post_messages` request with multiple messages:

```python
chat_text = client.post_messages(
    ClientMessagesRequest(
        messages=(
            ClientMessage(role="user", content="Summarize this", order=2),
            ClientMessage(role="system", content="Be concise.", order=1),
        ),
        model="deepseek-flash",
    )
)
```

Pass `model` only when an application intentionally pins one request instead
of using the tenant or selected-provider default.

To give one application user a reloadable model choice, configure that user's
profile path and reader once. The client does not cache its parsed contents:

```python
import os
from pathlib import Path


def read_model_profile(path: str) -> str:
    return Path(path).read_text(encoding="utf-8")


user_client = Client(
    ClientConfig(
        base_url="http://localhost:8080/",
        secret=os.environ["LLM_PROXY_API_KEY"],
        model_profile_path="/var/lib/my-app/users/42/model.json",
        model_profile_reader=read_model_profile,
    )
)
```

Publish a complete replacement JSON document atomically at that path after the
user selects a new provider/model pair. Do not set `provider` on the config or
base URL, or `model` on the request, when this profile is configured.

The optional `order` field is for callers that do not want to rely on array
position. When any message includes `order`, every submitted message must
include a unique non-negative integer `order`; the proxy sorts ascending before
provider routing and echoes provided order values in JSON responses.

For local development from the repository root, target the canonical `python/`
package project explicitly:

```shell
uv pip install -e ./python
make python-test
make python-lint
```

### Basic request (default provider and model, no web search)

```shell
curl --get \
  --data-urlencode "prompt=Hello, how are you?" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  "http://localhost:8080/"
```

### Choose a provider

```shell
curl --get \
  --data-urlencode "prompt=Summarize this cheaply" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  --data-urlencode "provider=deepseek" \
  --data-urlencode "model=deepseek-flash" \
  "http://localhost:8080/"
```

Current Qwen text generation through the tenant's saved Alibaba Cloud workspace:

```shell
curl --get \
  --data-urlencode "prompt=Summarize this with Qwen" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  --data-urlencode "provider=dashscope" \
  --data-urlencode "model=qwen3.7-plus" \
  --data-urlencode "max_tokens=512" \
  "http://localhost:8080/"
```

Gemini text generation:

```shell
curl --get \
  --data-urlencode "prompt=Summarize this with Gemini" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  --data-urlencode "provider=gemini" \
  --data-urlencode "model=gemini-3.6-flash" \
  --data-urlencode "max_tokens=512" \
  "http://localhost:8080/"
```

Anthropic Claude text generation:

```shell
curl --get \
  --data-urlencode "prompt=Summarize this with Claude" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  --data-urlencode "provider=anthropic" \
  --data-urlencode "model=claude-sonnet-4-6" \
  --data-urlencode "max_tokens=512" \
  "http://localhost:8080/"
```

xAI Grok text generation:

```shell
curl --get \
  --data-urlencode "prompt=Summarize this with Grok" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  --data-urlencode "provider=xai" \
  --data-urlencode "model=grok-4.3" \
  --data-urlencode "max_tokens=512" \
  "http://localhost:8080/"
```

Meta Muse Spark 1.2 text generation:

```shell
curl --get \
  --data-urlencode "prompt=Summarize this with Muse Spark" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  --data-urlencode "provider=meta" \
  --data-urlencode "model=muse-spark-1.2" \
  --data-urlencode "max_tokens=512" \
  "http://localhost:8080/"
```

### Large text request

Use `POST /` with a JSON body when the prompt is too large for a URL query
parameter or when the caller already has a chat transcript. Authentication
uses `Authorization: Bearer <API key>` with the tenant's API key.
Provider selection also stays in the query parameter. Do not send upstream
provider secrets in the request body; the proxy reads them from server-side
configuration. The JSON body is capped by `server.max_prompt_bytes`.

```shell
curl -X POST \
  -H "Content-Type: application/json" \
  --data '{"prompt":"large text...","model":"gpt-6.2-sol","web_search":false,"system_prompt":"optional","max_tokens":4096,"reasoning_effort":"high"}' \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  "http://localhost:8080/"
```

Chat transcript on `POST /`:

```shell
curl -X POST \
  -H "Content-Type: application/json" \
  --data '{"messages":[{"role":"user","content":"Summarize this","order":2},{"role":"system","content":"Be concise.","order":1}],"model":"deepseek-flash","max_tokens":4096}' \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  "http://localhost:8080/?provider=deepseek"
```

Canonical v2 chat transcript:

```shell
curl -X POST \
  -H "Content-Type: application/json" \
  --data '{"messages":[{"role":"user","content":"Summarize this","order":2},{"role":"system","content":"Be concise.","order":1}],"model":"deepseek-flash","max_tokens":4096}' \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  "http://localhost:8080/v2?provider=deepseek"
```

The authoritative body-field list, required/optional distinction, nested message
shape, and response schemas are rendered directly from OpenAPI in the
[`POST /` API reference](https://llm-proxy.mprlab.com/docs/#operation-postText)
and
[`POST /v2` API reference](https://llm-proxy.mprlab.com/docs/#operation-postV2Messages).
The examples above are intentionally illustrative rather than a separately
maintained field inventory.

For `POST /`, `provider` remains a query parameter. Query `model` may override
the JSON body only when the body omits `model` or provides the same value;
conflicting values return `400 Bad Request`.
Bodies that provide both `prompt` and `messages`, empty `messages`, unsupported
message roles, empty message content, partially specified `order`, duplicate
or negative `order`, or both `system_prompt` and a system message return
`400 Bad Request` before any upstream call.
The proxy returns `400 Bad Request` before upstream dispatch for MiniMax M2
values above `204800` and current Qwen or Gemini values above `65536`. The same
response applies to values above the configured Claude model output limit.

`POST /v2` is the canonical chat endpoint. Its exact accepted fields come from
the OpenAPI schema, including the omission-versus-explicit-value contract for
`reasoning_effort`. It rejects `prompt` and body `system_prompt`; send a
`system` role message instead. The tenant default system prompt is still
prepended when the submitted messages do not include a system message.
Only `POST /v2` user messages may include `attachments`; compatibility
`POST /`, `GET /`, and `/dictate` do not accept that field. Each attachment
is one exact union variant. An inline attachment contains `type`, `mime_type`,
and canonical padded base64 `data`. An asset attachment contains `type`,
`asset_id`, and `mime_type`. The proxy validates tenant ownership, asset state,
expiry, MIME type, byte count, and stored-byte integrity before provider
dispatch. The proxy calculates private checksums for integrity validation.
These checksums are not public asset identity or response fields.
`server.max_prompt_bytes` applies to compatibility `POST /`. Canonical
`POST /v2` accepts an encoded JSON envelope of 32 MiB or less. A smaller
catalog-derived limit applies when its configured text and inline media limits
have a smaller sum. The proxy applies the selected provider offering's
published media limits and transport rules.
Upload larger media through `POST /model/v1/assets` and send its asset
reference through `/v2`.

Before the proxy reads a `/v2`, `/v1/messages`, `/mcp`, or financial quote
body, it admits the request against the buffered request memory budget,
`server.request_memory_budget_bytes`. The default budget is 1 GiB. The proxy
charges the declared `Content-Length`, or the body limit for a chunked body,
times 10. A synchronous request keeps its charge until its response ends. An
asynchronous structured request keeps its charge until its worker ends. When
the budget cannot admit a request within two seconds, the proxy returns
`503 Service Unavailable` with `Retry-After: 2` and does not read the body.
Native `/v2`, `/mcp`, and financial quote routes return
`{"error":{"code":"request_memory_capacity_exceeded"}}`. The Anthropic
Messages route returns its `overloaded_error` representation. Retry the same
request after the `Retry-After` delay. A request whose declared
`Content-Length` exceeds the route body limit receives the route's `413`
response at once, without a memory charge or wait.

Upload an asset with the exact media content type:

```shell
curl -X POST \
  -H "Content-Type: image/png" \
  --data-binary @./frame.png \
  "http://localhost:8080/model/v1/assets" \
  -H "Authorization: Bearer $LLM_PROXY_API_KEY"
```

Use the returned asset record in the canonical message:

```json
{
  "messages": [
    {
      "role": "user",
      "content": "Inspect this exact frame.",
      "attachments": [
        {
          "type": "image",
          "asset_id": "ast_0123456789abcdef0123456789abcdef",
          "mime_type": "image/png"
        }
      ]
    }
  ],
  "model": "gemini-3.6-flash"
}
```

`DELETE /model/v1/assets/{asset_id}` with tenant Bearer authentication deletes the tenant asset. The
default store retains an available asset for 48 hours.

### Choose an OpenAI model

```shell
curl --get \
  --data-urlencode "prompt=Summarize quantum error correction" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  --data-urlencode "model=gpt-6.2-sol" \
  "http://localhost:8080/"
```

### Enable web search

```shell
curl --get \
  --data-urlencode "prompt=What changed in the 2025 child tax credit?" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  --data-urlencode "web_search=true" \
  "http://localhost:8080/"
```

You can enable web search with GPT-6.2 Sol by specifying the model:

```shell
curl --get \
  --data-urlencode "prompt=Latest research on quantum gravity" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  --data-urlencode "model=gpt-6.2-sol" \
  --data-urlencode "web_search=true" \
  "http://localhost:8080/"
```

### Dictation request

```shell
curl -X POST \
  -F "audio=@./recording.webm" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  "http://localhost:8080/dictate"
```

SiliconFlow dictation:

```shell
curl -X POST \
  -F "audio=@./recording.webm" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  "http://localhost:8080/dictate?provider=siliconflow"
```

Optional model override:

```shell
curl -X POST \
  -F "audio=@./recording.webm" \
  --header "Authorization: Bearer $LLM_PROXY_API_KEY" \
  "http://localhost:8080/dictate?model=gpt-transcribe"
```

### Response formats

You can request alternative formats using either the `format` query parameter or
the `Accept` header. Supported values are:

* `text/csv` - the reply as a single CSV cell with internal quotes doubled
  and a trailing newline
* `application/json` - JSON object containing `request` and `response` fields,
  plus `usage` when upstream token usage is available
* `application/xml` - XML document `<response request="...">...</response>`

If no supported value is provided, `text/plain` is returned.

When upstream text providers return token usage, the proxy also sets these
response headers without changing the plain text, XML, or CSV response bodies:

| Header | Description |
|--------|-------------|
| `X-LLM-Proxy-Request-Tokens` | Normalized request/input token count |
| `X-LLM-Proxy-Response-Tokens` | Normalized response/output token count |
| `X-LLM-Proxy-Total-Tokens` | Normalized total token count |

JSON-format LLM responses include the same normalized counts:

```json
{
  "request": "Hello",
  "response": "Hi",
  "object": "chat.completion",
  "model": "gpt-6.2-sol",
  "choices": [
    {
      "index": 0,
      "finish_reason": "stop",
      "message": {
        "role": "assistant",
        "content": "Hi"
      }
    }
  ],
  "messages": [
    {
      "role": "user",
      "content": "Hello"
    }
  ],
  "usage": {
    "request_tokens": 1,
    "response_tokens": 1,
    "total_tokens": 2
  }
}
```

The response `messages` field echoes only caller-visible request messages.
Server-injected tenant default system prompts are sent upstream when applicable,
but are not returned in response metadata.

## Output budgets and web search

Web search is per request and currently supported only on OpenAI models that
support the OpenAI web search tool.
Text output length is per upstream attempt: pass `max_tokens` to set the
initial attempt's budget, which is reused for missing-suffix attempts. If an
output-budget stop contains no visible progress and the model has a configured
output limit, the coordinator increases the next attempt's budget toward that
limit. When omitted, the proxy does not send a provider max-token field, except
Anthropic Messages where `max_tokens` is required upstream and the proxy sends
the selected model's configured output limit.
Provider-specific output-token limits are enforced at the request edge when
known. MiniMax M2 routes reject `max_tokens` above `204800`. Gemini text models
currently reject values above `65536`. Claude models reject values above the
configured synchronous Messages output limit. Those errors return `400 Bad
Request` before any upstream provider call.
