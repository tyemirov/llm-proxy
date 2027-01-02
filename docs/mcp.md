# MCP access

The account MCP URL is `https://llm-proxy-api.mprlab.com/mcp`.
The server supports `2026-07-28`, `2025-11-25`, `2025-06-18`, and `2025-03-26`.
All four revisions use the same stateless Streamable HTTP endpoint with JSON responses.
See the [agent protocol map](mcp-clients.md) for measured client versions and vendor documentation.
Each request selects its tenant. The connection has no active tenant or MCP session.

## Supported MCP revisions

This table describes the current repository implementation.
Client research and local tests do not establish production acceptance.

| Revision | Connection method | Client use and local checks |
| --- | --- | --- |
| `2026-07-28` | `server/discover` with protocol metadata on each request | Antigravity reports and Claude Code documentation show client use. Local Go SDK and MCP Inspector checks passed. |
| `2025-11-25` | `initialize` and `notifications/initialized` | Local Claude Code and OpenCode requests selected this revision. Authenticated HTTP tests passed. |
| `2025-06-18` | `initialize` and `notifications/initialized` | Codex 0.153.4 selected this revision. Gemini CLI 0.59.0 connection code selects it. Local Codex tool calls passed. |
| `2025-03-26` | `initialize` and `notifications/initialized` | Authenticated HTTP tests passed. Current Windsurf use requires a new capture. This is also the SDK default for an absent version header. |

All listed revisions use `/mcp`, OAuth authorization, JSON responses, and explicit tenant selection.
The source list is `mcpProtocolVersions` in `internal/proxy/mcp.go`.
The [client map](mcp-clients.md) records builds, sources, and limits for each client result.
The source currently includes March 2025 support. The research does not establish a current client requirement for that revision.

## Connect a client

1. Sign in to the application.
2. Open **Settings** and select **Copy MCP URL**.
3. Add that URL as a Streamable HTTP server in a client that supports one listed revision and OAuth.
4. Complete the TAuth login and consent steps in the browser.
5. Call `llm_proxy.list_tenants` with `{}`.
6. Select a returned tenant ID for generation or route discovery.

The copy action and tenant discovery work before provider setup.
Generation requires a configured text route in the selected tenant.
Set the provider credentials and defaults through the application.

For MCP Inspector 2.5.0, use this server configuration:

```json
{
  "mcpServers": {
    "llm-proxy": {
      "type": "http",
      "url": "https://llm-proxy-api.mprlab.com/mcp",
      "protocolEra": "modern"
    }
  }
}
```

Use a TAuth-registered OAuth client or an HTTPS Client ID Metadata Document that TAuth accepts.
The document must declare the client's redirect URI and permitted grant.
The client stores and refreshes its OAuth tokens.
Do not put an API key or provider credential in the MCP configuration.

Codex 0.153.4 passed local tenant discovery, route reads, and generation with a TAuth-issued token.
OpenCode 1.18.28 passed local connection and tool discovery checks.
MCP Inspector 2.5.0 and the official Go SDK v1.7.0 passed local connection checks.

## Protocol negotiation

The official Go SDK handles both protocol families.
The `2026-07-28` revision uses `server/discover` and protocol metadata on each request.
The three `2025` revisions use `initialize`, followed by `notifications/initialized`.
The server returns the requested supported handshake revision.
For another offered handshake revision, it returns `2025-11-25` for client agreement.

The initial handshake can omit `MCP-Protocol-Version`.
Subsequent clients send the negotiated version in that header.
When the header is absent, the SDK applies the protocol-defined `2025-03-26` default.
An explicit unsupported header receives HTTP `400`.
The endpoint rejects repeated version headers, query parameters, and session IDs.
Authentication and tenant ownership checks apply to all revisions.
Every response retains `Cache-Control: no-store`.

The endpoint provides no standalone SSE stream. A GET receives HTTP `405`.
Earlier protocol dates in this support list use Streamable HTTP, without a separate SSE endpoint.

## Ingress limits

The production ingress applies independent limits of 90 admitted requests per
source IP over a rolling 60-second window to MCP connection reads, authorized
MCP POSTs, unauthorized MCP POSTs, and MCP POSTs during a signing key outage. OAuth metadata reads, `GET /mcp`, and
unsupported methods or child paths share the connection-read limit. The OAuth
validation result selects the POST limit. Authorized POSTs include protocol
negotiation, resource and tool discovery, and generation.

Exhausted connection reads return an empty HTTP `429` with `Retry-After` while
the same IP can continue submitting model work through native, OpenAI-compatible,
and MCP routes within their own limits. Each admitted request releases its
slot after 60 seconds. Throttled requests retain the existing expiry. An
exhausted unauthorized POST limit leaves the authorized POST limit available.

The proxy cannot verify a token during a [signing key outage](#signing-key-outage).
The separate outage limit keeps retries with a valid token out of the authorized
and unauthorized limits, so the client can use both complete limits after the
keys return. It also limits requests with invalid tokens during the outage.
The [deployment guide](deployment.md#ingress-rate-limits) describes public
ingress throttling for other API routes.

## Authorization

An unauthenticated `POST /mcp` returns `401` with a Bearer challenge.
Its `resource_metadata` field identifies `/.well-known/oauth-protected-resource/mcp` on the API origin.
That public metadata supplies the TAuth issuer and the `llm-proxy:use` scope.
The OAuth resource identifier and token audience are the exact MCP endpoint,
`https://llm-proxy-api.mprlab.com/mcp` in production.
Use this same URL as `resource` during authorization, code exchange, and refresh.
A grant for the API origin requires a fresh connection and consent for the MCP endpoint.
See [RFC 9728, section 3.3](https://www.rfc-editor.org/rfc/rfc9728.html#section-3.3).

TAuth owns authorization-code issuance, PKCE, login, consent, refresh, and revocation.
The proxy uses TAuth's `pkg/oauthvalidator` to validate the access token on each request.
Validation checks the signature, issuer, subject, exact audience, expiry, and scope.
The proxy also checks the configured TAuth tenant ID.
A token with an incorrect scope receives `403`.

### Signing key outage

The validator reads the public signing keys from `/oauth/jwks` on the TAuth origin and caches them.
When it cannot get a key that it needs, `POST /mcp` returns `503` with an empty body.
The response has no `WWW-Authenticate` challenge, because the token can be valid and a new sign-in does not help.
Retry the request with the same token.
A request without a well-formed bearer token still receives `401` with the challenge.

Each such `503` response writes one error entry, `MCP authorization keys unavailable`, with the request ID and the cause.
The entry does not contain the token.
Tokens that use a cached key remain valid until the cached keys expire.
After a failed read, the validator waits five seconds before the next read, so the outage can last five seconds longer at the proxy.

The grant permits access to every tenant that the account currently owns.
The proxy checks ownership for each generation and resource read.
Tenant creation, renaming, and deletion change subsequent discovery results.
A foreign tenant and a missing tenant produce the same error.
TAuth refresh-token revocation prevents another refresh.
An issued access token remains valid until expiry, which is five minutes under the declared TAuth policy.

## Tools and resources

`llm_proxy.list_tenants` accepts an empty object and returns this structured shape:

```json
{
  "tenants": [
    {
      "id": "managed-example",
      "name": "Project",
      "has_secret": false,
      "created_at": "2026-09-08T00:00:00Z",
      "updated_at": "2026-09-08T00:00:00Z"
    }
  ]
}
```

Discovery uses the same summary query and fields as `GET /api/management/account`.
It creates no account, tenant, API key, provider request, or usage event.
An account without tenants receives `{"tenants":[]}`.
The REST account endpoint retains TAuth session authentication and account setup.

`llm_proxy.generate_text` requires `tenant_id` and canonical `/v2` messages:

```json
{
  "tenant_id": "managed-example",
  "messages": [{"role": "user", "content": "Explain the result."}],
  "request_timeout_seconds": 60
}
```

Optional controls are `provider`, `model`, `web_search`, `max_tokens`, `reasoning_effort`, and `request_timeout_seconds`.
Hosted text also requires `idempotency_key`.
The key has the same format and tenant scope as the native `Idempotency-Key` header.
Customer-owned text does not accept this field.
Use the canonical ordered image and audio attachment fields on user messages.
The selected route must support the requested media and controls.
Omitted route controls use the selected tenant's defaults.
Unknown fields and null optional controls are rejected.

A successful tool result contains a text block and structured fields:
`text`, `request_id`, `provider`, `model`, `usage`, and `request_timeout_seconds`.
The `usage` value is null when the provider supplies no token counts.
An accepted call that fails returns `isError: true` and a structured `code`.
Codes include `not_found`, `invalid_request`, `invalid_request_timeout`, `provider_not_configured`,
`rate_limited`, `service_unavailable`, `request_timeout`, `upstream_error`, and `proxy_error`.
The error contains no upstream response body or prompt.

### Hosted Text Identity

Hosted MCP and native requests use the same journal admission and text executor.
An identical request with the same tenant and key returns the accepted execution without another provider call.
Its `request_id` remains the original execution identifier across protocols and retries.
Changed intent returns `isError: true` with `usage_journal_conflict`.
Missing or invalid keys return `invalid_request` before journal admission.

A concurrent duplicate returns a successful tool result with this structured shape:

```json
{
  "state": "dispatched",
  "request_id": "original-execution-identifier",
  "provider": "openai",
  "model": "gpt-6.2-sol",
  "request_timeout_seconds": 60
}
```

This result contains no generated text because execution remains in progress.
Repeat the same complete request and key to read the result.
An uncertain outcome returns `structured_request_outcome_unknown`, `state: uncertain`, and the retained `request_id` with `isError: true`.
A failed execution returns `structured_request_failed`, `state: failed`, and the retained `request_id`.
Neither state starts another provider call.
After response expiry, `hosted_result_expired` reports that the result is no longer available.
Grant revocation prevents new work and preserves access to saved results.
Hosted execution remains disabled in production until financial admission and complete service acceptance pass.

### Route Resources

Read `llm-proxy://tenants/{tenant_id}/routes` to obtain `tenant_id`, `defaults`, and `routes`.
Defaults contain `provider`, `model`, and `reasoning_effort`.
Each route contains `provider`, `model`, `web_search`, `media_inputs`, and `reasoning_efforts`.
The resource includes only configured text routes.
It contains no system prompt, provider credential, or API key.

Generation can create provider charges.
REST and MCP share route validation, media handling, admission, queues, rate limits, continuation, cancellation, and usage submission.
Usage records use endpoint `mcp` and the logical proxy status.
For example, queue rejection records `503` even when the MCP transport returns `200`.
Schema rejection and discovery create no generation usage event.
Management mutations remain outside this MCP interface.
Media operations use the durable tools below. Their usage retains the common media-operation contract.

The server applies the configured message limit to each authenticated request body, with a maximum of 32 MiB.
Before it reads the body, the server admits the request against the buffered request memory budget.
When the budget cannot admit the request within two seconds, the server returns HTTP `503` with `Retry-After: 2` and `request_memory_capacity_exceeded`.
The upload must finish within `server.request_timeout_seconds`.
An upload timeout returns HTTP `408` before SDK dispatch and creates no generation usage event.
Request cancellation stops the upload read.
The server clears the upload deadline before tool execution.
Generation then uses its separate `request_timeout_seconds` budget, or the server default if omitted.

## Runtime and local acceptance

The server uses `management.tauth_url` as its issuer and appends `/mcp` to `management.proxy_origin` for its audience.
The LLM Proxy manifest supplies the TAuth URL and declares the Caddy routes for
`/mcp` and its metadata endpoint. The installed `fwd` runtime applies those routes.
The [TAuth tenant configuration](deployment.md#split-origin-setup) supplies the resource and scope.

For local Compose, set `TAUTH_OAUTH_ES256_PRIVATE_KEY_BASE64` in the private `configs/.env.local` input.
The value is base64-encoded PKCS8 PEM for an ES256 private key.
`configs/tauth.local.yml` reads this key. `configs/tauth.tenant.local.json` declares the same resource and scope for the [local TAuth tenant](local-setup.md#local-tauth-tenant).
The local HTTPS edge serves `/oauth/*` and `/.well-known/oauth-authorization-server` from TAuth.
The local MCP URL uses the API origin and `/mcp`: `https://localhost:8080/mcp`. The client must [trust the local certificate](local-setup.md#https).
The API container shares the network of the edge, so it reads the signing keys at the issuer address, `https://localhost:4179`.

Run `make test-mcp` for public HTTP and SDK integration checks.
Run `make test-mcp-oauth` for the real local TAuth browser flow.
That command uses ephemeral keys, a local provider fixture, the official Go client, and MCP Inspector.
It verifies the Bearer challenge and protected resource metadata, then uses the discovered resource for PKCE, consent, generation, refresh rotation, and revocation.
It uses the same TAuth service settings and tenant declaration as local Compose, and adds password accounts and one native OAuth client.
It also verifies the pinned OpenCode client connection.
Run `make test-mcp-versions` for the three handshake revisions, authorization, isolation, generation, and version negotiation.
Run `make test-mcp-codex` with Codex installed for actual Codex MCP calls after the local TAuth flow.
This target creates an ephemeral client context and runs no model turn.
These commands do not provide production acceptance evidence.

For `2026-07-28`, low-level callers must send the method headers and per-request `_meta` fields.
The handshake revisions use their negotiated version header without those modern fields.
Use an SDK to construct the fields for the selected revision.
The generated OpenAPI reference describes the HTTP envelope and generation schema.

## Durable Media Tools

`llm_proxy.create_media_operation` accepts these required fields:
`tenant_id`, `idempotency_key`, `capability`, `provider`, `model`, `input`, and `controls`.
The operation fields use the current HTTP media contract.
The same tenant, idempotency key, and complete request identify one accepted operation.
A changed request with the same key returns `media_operation_intent_conflict`.

`llm_proxy.get_media_operation` and `llm_proxy.cancel_media_operation` require `tenant_id` and `operation_id`.
All three tools return the current public operation representation as structured content.
Poll status until `state` is terminal. A disconnected MCP client does not cancel accepted work.
Cancellation reports the observed result and can remain unresolved at the provider boundary.

Each tool verifies account ownership before access to the tenant's resources.
Foreign and absent tenants return `not_found`.
Media failures use the public `media_operation_*` codes. Store failures contain no database details.
Provider credentials and native job, voice, and artifact identifiers remain private.
Upload inputs and download outputs through the official client or CLI.
See [Speech Workflows](speech-workflows.md) for extraction controls and recovery steps.

Unknown tool calls return an SDK protocol error. The server continues to accept new requests.
