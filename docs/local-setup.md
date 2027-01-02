# Local setup and configuration

Run commands in this guide from the repository root.
The browser stack requires Docker Compose v2, Python 3, curl, and OpenSSL.
It includes the static frontend, backend API, TAuth, and a Caddy edge that serves them over HTTPS.
For an existing service, use the [client guide](client-guide.md) instead.

## Running

Before the first run, create the ignored private `configs/.env.local` file.
Populate the file with real local values.
The tracked `configs/.env.local.example` file documents local fields.
The tracked `configs/.env.sample` file documents direct runtime fields.

Both files contain deliberately unrealistic values. Never copy or source them
as runtime configuration. `make up` fails before contacting Docker when the
private file is absent. These fields accept the explicit
`__GENERATE_ON_FIRST_MAKE_UP__` marker, and `make up` generates each marked value once:

- `LLM_PROXY_MANAGEMENT_JWT_SIGNING_KEY`
- `LLM_PROXY_MANAGEMENT_PROVIDER_KEY_ENCRYPTION_KEY`
- `TAUTH_TENANT_ENCRYPTION_KEY`
- `TAUTH_CONSOLE_JWT_SIGNING_KEY`
- `TAUTH_CONSOLE_OWNER_PASSWORD`

`make up` then writes ignored, service-scoped environment projections for ghttp,
llm-proxy, and TAuth.

Run the local services:

```sh
make up
```

[Trust the local certificate](#https) once, then open `https://localhost:4179/` after the command reports readiness.
Stop the stack with `Ctrl-C`, or run this command from another terminal:

```sh
make down
```

### HTTPS

The local stack uses HTTPS only, as production does.
`make up` creates a certificate for `localhost`, `127.0.0.1`, and `::1`, and the local authority that issued it, in the ignored `configs/tls.local/` directory.
It deletes the authority key at once, so the authority cannot issue another certificate. The files last 820 days, and `make up` replaces them in the last week.

Trust `configs/tls.local/local-ca.pem` in each client:

| Client | Setting |
| --- | --- |
| Browsers on macOS | `security add-trusted-cert -r trustRoot -k ~/Library/Keychains/login.keychain-db configs/tls.local/local-ca.pem` |
| Node.js clients | `NODE_EXTRA_CA_CERTS=<absolute path to local-ca.pem>` |
| curl | `--cacert configs/tls.local/local-ca.pem` |

`make up` does not change the trust settings of the computer. After a replacement, remove the old `LLM Proxy local authority` and trust the new file.

Every `LLM_PROXY_MANAGEMENT_*_ORIGIN` value in `configs/.env.local` must use `https://`. `make up` stops with the field name if one does not.
For Google sign-in, add `https://localhost:4179` to the authorized JavaScript origins of the Google client.

### Local TAuth tenant

TAuth keeps its tenants in its database. `make up` prepares them in this order:

1. `tauth-console` stores the reserved console tenant from `configs/tauth.console.local.yml` in a new database.
2. `tauth` starts with the service settings in `configs/tauth.local.yml`.
3. `tauth-tenant` runs `scripts/local_tauth_tenant.mjs`. It signs in as the console owner, then creates, configures, and activates the tenant from `configs/tauth.tenant.local.json` through the TAuth management API. It revokes its provisioning credential before it stops.

The next `make up` keeps an unchanged tenant and activates a changed one.
TAuth rejects a new signing key or new cookie names for an active tenant.
Keep `LLM_PROXY_MANAGEMENT_JWT_SIGNING_KEY` and the cookie names while you keep the database.
Also keep the three generated `TAUTH_*` values, because TAuth cannot read the database with a different encryption key.

An environment file from before this contract needs the three generated `TAUTH_*` fields.
Set each one to the marker. Remove `TAUTH_CONFIG_FILE`, `TAUTH_LISTEN_ADDR`, `TAUTH_DATABASE_URL`, `TAUTH_ENABLE_CORS`, `TAUTH_CORS_EXCEPTION_1`, and `TAUTH_ALLOW_INSECURE_HTTP`, which have no effect.
TAuth uses the new file `/data/tauth.db` in the local data volume and leaves an earlier database file unchanged. Local users sign in again and receive new TAuth user IDs, so they do not see the local management data of their earlier IDs.

### Service inputs

ghttp receives only its `GHTTP_*` inputs. TAuth receives only its server and
tenant inputs, including the signing key it shares with the API. The edge receives
`configs/Caddyfile.local` and the certificate. Only llm-proxy
receives the provider-key encryption configuration; aggregate dotenv files and
live provider smoke-test credentials are not injected into auxiliary
containers. The API image is built from the current source and runs the
generated `configs/config.local.yml` configuration. Each preparation regenerates
that ignored file from `configs/config.yml` with `payments: null`. All other
configuration stays unchanged. The local stack requires no Paddle inputs.
Invalid source configuration stops preparation before container startup.

Local and production orchestration do not bind an Alibaba Cloud URL. Each Alibaba Cloud connection
stores its Singapore Model Studio workspace URL and API key.
The stack has these explicit browser-facing endpoints:

- Public landing: `https://localhost:4179/`, served by ghttp from the rendered
  local site artifact.
- Management UI: `https://localhost:4179/app/`, served from the same static artifact.
- API reference: `https://localhost:4179/docs/`, generated from the canonical
  schema with explicit raw-view and exact-YAML download actions.
- OpenAPI schema: `https://localhost:4179/openapi.yaml`, served through the
  frontend from the canonical read-only `docs/openapi.yaml` mount.
- Backend API: `https://localhost:8080/`, including the proxy and
  `/api/management/*` endpoints.

`make up` starts the API, verifies its public capability resource, and runs a
one-shot frontend site-builder. That builder fetches
`/api/public/capabilities`, renders the validated provider registry into the
public routing tree and capability matrix, and writes an isolated static
artifact for ghttp to serve read-only. Startup rejects a failed API resource or
site build, and shutdown removes the temporary artifact.

The edge sends the same-origin `/auth/*`, `/me`, `/oauth/*`, and OAuth discovery
routes to the internal TAuth service and all other frontend requests to ghttp, which
proxies `https://localhost:4179/config-ui.yaml` to the API. TAuth trusts the edge to
report HTTPS, as it trusts Caddy in production. The API container shares the edge
network and trusts the local authority, so it reads the TAuth signing keys at the
same `https://localhost:4179` address as the browser. The
browser receives `https://localhost:4179` as its TAuth origin and the direct API
origin from that one runtime configuration. Production keeps its explicit
split-origin topology; local authentication stays on the front door so another
host process cannot intercept a TAuth port through a different `localhost`
address family. Use the `localhost` UI URL rather than `127.0.0.1`, because the
tenant declares only the `localhost` origin. TAuth omits the `Secure` cookie
attribute for a tenant with a `localhost` origin, also over HTTPS. The local ghttp front door sends `Cache-Control: no-store` so
an ordinary reload reads one current set of mounted HTML, CSS, and ES modules
instead of combining files cached from different working-tree states.

Compose first completes image pulls/builds and reports all five services
running, and the one-shot services complete, through `docker compose up --wait`; only then does the bounded HTTP
readiness budget begin. Readiness proves static content (`200`), the canonical
OpenAPI mount (`200`), the ghttp-served runtime config (`200`), the
unauthenticated API boundary (`403`), the same-origin TAuth session (`204`) and
nonce (`200`) boundaries, and the unauthenticated management API boundary
(`401`). It does not call a paid provider. After readiness, Compose logs remain
attached in the foreground. Use `Ctrl-C` there or run `make down` from another
terminal to stop the same local containers, project network, and orphaned
services. Both shutdown paths retain the named local data volumes so local
TAuth and management state remain available for the next run.

Browser startup additionally loads the pinned Alpine 3.13.5 module from
`https://cdn.jsdelivr.net`. `make up` cannot override a Chrome extension,
privacy filter, or browser policy that blocks that client-side request. If the
page reports **Unable to open LLM Proxy**, allow `cdn.jsdelivr.net` for
`https://localhost:4179` in the blocking browser control and select **Reload LLM
Proxy**. The same failure screen replaces an incoherent or rejected first-party
module graph. LLM Proxy does not try another CDN or a bundled fallback; the
failure screen completes the shared MPR transition without making a protected
management request.

Select **Create connection** on the dashboard to save provider credentials.
Select a tenant and use **Connect** to attach an existing connection.
Select a model and save its text, transcription, or speech default.
Supported text routes also expose reasoning effort controls.
A supported request value overrides the saved effort for that request.

Use **API access** in tenant details to create or replace the tenant's API key.
Applications store this value as `LLM_PROXY_API_KEY`.

## Configuration

The service provides `debug` and `info` logging levels.

The service reads service configuration from `config.yml`. The default path is
`config.yml` in the current working directory. Use `--config /path/config.yml`
to select a different file.

The loader also reads `providers.yml` from the selected configuration
directory. That file is the only source for supported providers, exact models,
provider offerings, operations, controls, limits, and prices.

Before parsing YAML, the loader expands `${NAME}` placeholders from process
environment variables and from an optional `.env` file in the same directory as
the selected config file. Process environment values override `.env` values.
Missing placeholders in `config.yml` fail startup. The loader does not mutate
the process environment. Runtime code receives only validated configuration.

The complete service configuration is in
[configs/config.yml](../configs/config.yml). The complete provider catalog is in
[configs/providers.yml](../configs/providers.yml). See the
[provider catalog reference](provider-catalog.md) for its field mapping
and provider procedure.

`server.upstream_capacity` is required. All limits are explicit positive integers.
An `active` limit bounds requests that hold an upstream response body.
An `admitted` limit includes active and queued requests.
Each origin declares its own `active` and `queued` limits.

| Field | Capacity ownership |
| --- | --- |
| `global` | All upstream HTTP requests in the process. |
| `tenant` | One authenticated tenant within one origin. |
| `account` | One saved provider connection within one origin, including its assigned tenants. |
| `media` | Media submission requests across all origins. |
| `status` | Provider status requests across all origins. |
| `transfer` | Provider artifact transfers across all origins. |
| `interactive_reserve` | Active and admitted capacity unavailable to media, status, and transfer requests within each shared limit. |
| `origins` | Exact origin allocations. Each entry requires `origin`, `active`, and `queued`. |

The sum of origin allocations must not exceed `global.admitted`.
Each allocation contains the origin's active and queued limits.
Thus, one origin cannot consume another origin's admission allocation.

The canonical OpenAI allocation has 24 active slots and 24 queued slots.
It supports the 48-request tenant and account admission limits. Global admitted capacity is 755.
The shared `media` limit has 40 active slots. OpenAI media requests can use at most 23 of them, so 17 remain for other origins.
The configured Singapore DashScope workspace has four active slots and 24 queued slots.
The Cerebras origin also has four active slots and 24 queued slots.

Ready origins and tenants receive capacity in turn.
An exhausted allocation returns `503 request queue full` to an HTTP request.
An accepted media operation and a status poll of an accepted provider response wait for that capacity instead.

Startup rejects missing, duplicate, unknown, and contradictory origin rules.
Every saved HTTP connection must resolve to declared origins at startup.
It also rejects the removed `workers` and `queue_size` fields.
The checked-in configuration declares the catalog's configured HTTP origins.

Before you configure a connection URL, add its exact origin to `origins`.
For a connection-specific origin, also set `provider` to its catalog provider identifier.
The provider must declare an HTTP endpoint supplied by a connection field.
For example, a DashScope workspace rule uses `provider: dashscope` and its exact HTTPS origin.
Restart the service after you change these allocations.

An active request retains capacity until its response body closes.
A media worker releases HTTP capacity between remote-job polls.
Each accepted cloud operation starts when the service claims it.
Its provider requests wait in upstream admission until the origin has capacity.
Waiting tenants receive released capacity in turn.
Accepted operations use at most `active` minus `interactive_reserve` requests on an origin.
They do not use origin queue slots, so the queue stays available to HTTP requests.
`media.admitted` limits the queued and running accepted operations of the service.
`tenant.admitted` limits them for one tenant.
An origin, tenant, or account whose `active` limit equals `interactive_reserve` rejects accepted operations.

The `upstream HTTP admission` event records each decision and work class.
It includes the origin, global active and admitted counts, and origin active and queued counts.
HTTP requests carry a `request_id`. Media workers carry an `operation_id`.
The event excludes prompts, credentials, connection fields, and provider error bodies.

`server.upstream_rate_limits` applies rolling-window call limits to the shared HTTP layer.
Rules match an exact normalized origin (`scheme://host[:port]`).
Providers that use the same origin share one rate budget.
Different origins have independent budgets.

A delayed call retains its origin's bounded admission but does not occupy active capacity.
Every upstream attempt, including each retry, consumes one call.
The scheduler reserves a rate slot only when both active capacity and the rate window permit dispatch.
An absent or empty list disables rate limits.
Invalid and duplicate rules fail startup.

```yaml
server:
  upstream_rate_limits:
    - origin: "https://api.openai.com"
      max_requests: 60
      interval: "1m"
```

`origin` accepts an exact `http` or `https` origin without user info, path, query, or fragment.
`max_requests` must be positive.
`interval` must be a positive Go duration such as `500ms`, `1s`, or `1m`.
The delay event records the origin, limit, interval, and wait duration.
The event also includes the proxy request identifier when the request has telemetry.
Context cancellation emits a warning and preserves the request-timeout error mapping.

## Owner access to Higgs

The gateway disables Higgs speech and Dictator voice extraction by default.
For a personal [owner evaluation](speech-workflows.md#permitted-use), create a dedicated tenant
that only the service owner controls. Assign a [self-managed Dictator connection](tenant-connections.md#dictator-speech-connections)
to that tenant. Copy the exact tenant ID from the management account.

In the operator's private `config.yml`, add the list under the existing `server` key.
Replace the example ID with the dedicated tenant ID.

```yaml
server:
  higgs_evaluation_tenant_ids:
    - managed-123456789abcdef0123456789abcdef0
```

Each entry must be a unique, case-sensitive tenant ID. The gateway rejects blank values,
surrounding whitespace, wildcard patterns and duplicate IDs. A shared connection, a tenant
name and a customer subscription confer no access. Keep the tenant and its API key private.
Startup rejects hosted scopes for Higgs synthesis and Dictator voice extraction.

Restart every gateway instance. With the owner tenant's key, check that
`GET /model/v1/capabilities` includes `audio.voice.extract` and the Higgs speech model.
Check that another tenant using the same connection sees only the permitted routes,
including Pocket TTS and Whisper transcription.

To revoke access, remove the tenant ID and restart every instance. An empty list or
an omitted field disables access for all tenants. The gateway keeps the owner's voice
metadata and hides previews, model choices, operation results and generated assets.
Queued work fails before dispatch. A dispatched job retains its receipt and an
`uncertain` outcome. Revocation does not recall copies already downloaded.

## Management configuration

Required hosted values are profile-specific:

| Field | Purpose |
|-------|---------|
| `management.public_origin` | Static frontend origin allowed for credentialed management CORS, for example `https://llm-proxy.mprlab.com`. |
| `management.ui_description` | Browser-facing MPR UI environment description. |
| `management.ui_origins` | Browser-facing MPR UI allowed origins served from `/config-ui.yaml`. |
| `management.admin_emails` | Exact administrator email addresses. In public config, populate this from `${LLM_PROXY_MANAGEMENT_ADMIN_EMAILS}` as a YAML flow sequence such as `["admin@example.invalid","ops@example.invalid"]` so personal admin addresses stay out of the repository. |
| `management.tauth_url` | Browser-facing TAuth API origin served from `/config-ui.yaml`. |
| `management.tauth_tenant_id` | TAuth tenant id that issues accepted sessions. |
| `management.google_client_id` | Browser-facing Google OAuth web client id for the `llm-proxy` TAuth tenant. |
| `management.login_path` | Browser-facing TAuth Google login path. |
| `management.logout_path` | Browser-facing TAuth logout path. |
| `management.nonce_path` | Browser-facing TAuth nonce path. |
| `management.session_path` | Browser-facing TAuth session restore path, normally `/auth/session`. |
| `management.jwt_signing_key` | Internal signing key used to validate the TAuth session cookie. |
| `management.jwt_issuer` | JWT issuer, normally `tauth`. |
| `management.session_cookie_name` | Exact app/environment TAuth session cookie name. |
| `management.database_path` | Required SQLite location for provider connections, provider profiles, defaults, generated-secret digests, and usage events. |
| `management.usage_queue_size` | Positive capacity of the process-local FIFO for asynchronous managed usage persistence. Defaults to `1024`. This queue is independent from upstream network admission. |
| `management.provider_key_encryption_key` | Required base64-encoded 32-byte key used for AES-GCM encryption of account connection credentials at rest. Generate with `openssl rand -base64 32` and store it with backend deployment secrets. |
| `management.management_api_origin` | Browser-facing management API origin served from `/config-ui.yaml` under `llmProxy.managementApiOrigin`. |
| `management.proxy_origin` | Browser-facing public proxy origin served from `/config-ui.yaml` under `llmProxy.proxyOrigin` for generated examples. Use the HTTP or HTTPS origin as the browser serializes it, with a lowercase host and only a nondefault port. Omit the path, trailing slash, query, and fragment. The service appends `/mcp` for the OAuth resource. |
