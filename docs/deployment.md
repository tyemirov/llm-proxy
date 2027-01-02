# Deployment and release

Run lifecycle commands from the repository root.
For local execution, use [local setup](local-setup.md).

## Split-origin setup

Production is split-origin:

| Hostname | Owner | Purpose |
|----------|-------|---------|
| `llm-proxy.mprlab.com` | GitHub Pages | Public landing at `/`; noindex self-service app at `/app/`. |
| `llm-proxy-api.mprlab.com` | Caddy and the LLM Proxy backend | LLM Proxy API, management API, `/`, `/v2`, and `/dictate`. |
| `tauth-api.mprlab.com` | TAuth backend | Google login, nonce, logout, `/auth/session`, and session-cookie issuance. |

Add these DNS records:

1. `CNAME llm-proxy.mprlab.com -> tyemirov.github.io`
2. Point `llm-proxy-api.mprlab.com` at the public Caddy endpoint. Use a
   `CNAME` for a hostname or `A`/`AAAA` records for a public IP address.

Then configure GitHub Pages for this repository:

1. Use branch publishing from `gh-pages` at `/`.
2. Set the Pages custom domain to `llm-proxy.mprlab.com`.
3. Supply the private inputs declared by the selected manifest before lifecycle execution.
   See [Production lifecycle](#production-lifecycle) for the input names.
   The service declaration supplies `management.database_path` as `/data/llm-proxy-management.sqlite`.
4. Use `make deploy` for the complete lifecycle through the installed `fwd` runtime.
   `fwd` builds the declared Pages container and publishes its immutable artifact.
   It activates that artifact on `gh-pages` and verifies the matching Pages build and `/.mprlab-release.json` marker.
5. Do not store browser runtime config in the Pages branch. Production browser
   config is served only by `https://llm-proxy-api.mprlab.com/config-ui.yaml`
   from the running backend's loaded management config. The declared Pages
   container writes that canonical URL into `mpr-header[data-config-url]` and
   validates the declarative mpr-ui bundle marker.

Configure TAuth for tenant `llm-proxy` with:

- allowed tenant origin `https://llm-proxy.mprlab.com`
- browser-facing API origin `https://tauth-api.mprlab.com`
- session cookie name matching `management.session_cookie_name`
- cookie domain `.mprlab.com`
- HTTPS-only cookies
- JWT signing key matching `management.jwt_signing_key`
- OAuth resource and corresponding client grants set to `https://llm-proxy-api.mprlab.com/mcp`
- scope `llm-proxy:use` and `allow_client_metadata_documents` enabled for native MCP clients

For the pending production change, deploy TAuth with native `localhost` callback support first.
Stage the new tenant revision and coordinate its activation with the LLM Proxy deployment.
Verify [MCP discovery](mcp.md#authorization), fresh consent, tenant discovery, and refresh.
Clients with grants for the bare origin must reconnect.

TAuth owns tenant configuration and session issuance.
LLM Proxy declares its TAuth URL, tenant ID, session paths, and signing input in the runtime environment.
`fwd` reconciles the declared runtime and Pages resources.
It requires the declared terminal HTTP observations before deployment success.

The same boundary is executable locally without Google OAuth or deployed
services:

```bash
make test-management-auth-blackbox
```

The target builds the TAuth version pinned in `go.mod` and the current
llm-proxy binary, starts both behind HTTPS on disposable local ports, and opens the real
static management app in Playwright. A Google Identity test adapter activates
the visible MPR UI control and maps its provider exchange to a TAuth password
account that the test stack creates, via the same-origin frontend proxy. TAuth issues the configured
HttpOnly access and refresh cookies, and MPR UI drives the authenticated
lifecycle and documented redirect without an application-owned auth script or
manual auth event. The test proves the
public **Log In** control is owned by MPR UI, proves an anonymous direct
`/app/` visit returns to `/`, and proves the anonymous/authorized behavior of
`/api/management/account`. The browser makes no protected account or tenant
request before MPR UI authentication, restores the real TAuth session on
`/app/`, then loads the selected dashboard tenant and its usage. It
creates two tenants for one real TAuth subject, proves both secrets remain
independently routable, proves the default account-wide usage and safe
tenant-attributed failure page include both, and signs in a second real subject
to prove foreign tenant ids return `404` without disclosure. It waits for the
`mpr-ui@latest` shell plus the
dashboard to report the authenticated state, then proves an ordinary reload
stays authenticated, removes only the access cookie and proves `/auth/session`
recovers it from the refresh cookie without returning to the public page, and
uses the visible **Sign out** action to prove `/auth/logout` clears both cookies
and returns TAuth plus the management API to anonymous responses. The MPR UI
application assets are loaded through their literal `@latest` CDN contract;
MPR UI's shell and lifecycle, TAuth's session/refresh/logout routes, and the
management API routes are exercised as real boundaries. Only the external
Google provider exchange is replaced by the local password adapter.

Normal navigation, page refreshes, and access-cookie expiration do not sign the
user out. MPR UI silently restores the TAuth session while its rotating refresh
cookie remains valid and reports the resulting lifecycle. Only the explicit
**Sign out** action asks MPR UI to clear the browser session; LLM Proxy does not
own a second session store or an automatic logout path.

Route `llm-proxy-api.mprlab.com` through Caddy to the LLM Proxy service.
GitHub Pages owns `llm-proxy.mprlab.com` exclusively. The backend
must run with `management.public_origin: "https://llm-proxy.mprlab.com"` so
`/config-ui.yaml` and `/api/management/*` return credentialed CORS headers only
to the static frontend.

### Ingress rate limits

Caddy applies a separate 60-second limit per source IP to these handlers for
traffic outside the manifest's trusted networks.

| API handler | Requests per 60 seconds |
|-------------|-------------------------|
| Dashboard management (`/api/management`) | 90 |
| Dashboard startup configuration (`/config-ui.yaml`) | 90 |
| Dashboard model discovery (`/api/public/capabilities`) | 90 |
| Health (`/healthz`) | 90 |
| Structured request status (`/v2/requests`) | 30 |
| System One (`/v1/systemone`) | 90 |
| Media operations (`/model/v1/operations`), including submissions, status reads, and cancellations | None |
| Default API handler, including model submissions | 90 |

The media operation status read contract has no `429` response, and clients
poll active operations until they finish. The handler prefix also covers
submissions and cancellations, so none of these requests has an ingress limit.
Every request requires tenant authentication. Only submissions pass the
accepted-operation capacity check.

An exhausted handler returns an empty `429` with `Retry-After`. The browser
origin receives credentialed CORS headers that expose `Retry-After`. A dashboard
limit leaves the health and model submission limits available to the same IP.
When the app cannot load because of a network failure or an HTTP `408`, `429`,
or `5xx` response, it shows that a retry is pending. It retries after 5 seconds
and doubles the delay after each failure up to 5 minutes. Window focus, page
visibility, and network reconnection retry at once. No retry starts before the
`Retry-After` deadline. Other load failures stay on the error panel.

The System One handler uses Caddy's default HTTP transport and connect timeout.
It waits for the upstream response until completion or caller cancellation.

The `/mcp` and `/.well-known/oauth-protected-resource/mcp` handlers use the
application's private MCP listener at `llm-proxy-mcp:8081`. The application
applies independent 90-request, 60-second limits for connection reads,
authorized MCP POSTs, unauthorized MCP POSTs, and MCP POSTs during a
[signing key outage](mcp.md#signing-key-outage). Connection reads include OAuth
metadata reads, `GET /mcp`, and unsupported methods or child paths. The limits
count admitted requests. A rejected request retains the original expiry and
returns `Retry-After`.
The private listener stops reading an unfinished upload when it throttles the
request. Public HTTP/1.1 responses can still wait for Caddy to finish reading
the client upload.
Each process tracks up to 4,096 source IPs per MCP limit. When all entries
hold unexpired request reservations, a new source IP receives `429` until an
entry expires.

The selected manifest supplies `LLM_PROXY_MCP_INGRESS` with the listener port,
the same-host capability's `gateway_network_alias`, and the exempt client
networks. At startup the alias must resolve to one address on a local private
IPv4 interface. The listener binds that address and uses its current interface
subnet to validate ingress peers. This listener has no published host port.
Caddy replaces incoming public forwarding headers before supplying one
authoritative `X-Forwarded-For` client IP. The exemption check uses that IP.
Members of the ingress bridge share this forwarding trust boundary.
OAuth validation and tenant authorization still apply to MCP POST calls.

Configure an alert for the log message `MCP authorization keys unavailable`.
It means that LLM Proxy cannot read the TAuth signing keys and rejects MCP POSTs
with `503`.


## Production lifecycle

Run the complete production lifecycle from the application checkout.

```shell
make deploy
```

`make deploy` calls `fwd deploy --app-root` with the application Git root.
Use `make release` to stop after preparation or `make publish` to stop after publication.
Those targets call `fwd release` and `fwd publish` with the same root.

Use the [fwd installation guide](https://github.com/MarcoPoloResearchLab/fwd/blob/master/docs/runtime-installation.md) for installation and upgrades.
The installed package supplies its own assets and dependencies.
Make selects `fwd` from `PATH` by default. Set `FWD_EXECUTABLE` to select another installed executable.
Use `fwd version --json` to inspect the default runtime or `"$FWD_EXECUTABLE" version --json` for an explicit path.
`FWD_OPERATOR_ROOT` selects the inventory and private operator inputs. It defaults to `$HOME/.config/fwd`.
Run `make test-installed-fwd` to check the Make targets and plan the tracked manifest locally with synthetic inputs.

The complete deployment command prepares and publishes the selected release when those phases are incomplete.
Valid sealed preparation is reused without another CI run or build.
Publication and activation consume that exact release.
Retries reuse completed state and reject conflicting immutable state.
The selected app transaction reads no unrelated app repository.

The production manifest is `.mprlab/deploy/resources.yml`.
The Compose service selects the `llm-proxy-image` artifact and the
`llm-proxy-registry` entry in `resources.ghcr.repositories`. This entry
references the existing `ghcr.io/tyemirov/llm-proxy` repository.
The GitHub Pages site declares its snapshot in `targets.github_pages.sites[].snapshot`.
It keeps the `website` binding for immutable snapshots and activates the site
on the `gh-pages` branch of `tyemirov/llm-proxy`.

The manifest also declares the retained data volume, HTTP endpoints, Caddy
route, public health observations, and private inputs.
Runtime readiness uses the existing `http` endpoint at `llm-proxy:8080/healthz`.
It requires HTTP 200 through the same alias that public API routing uses.
The API route keeps the resource ID `llm-proxy-public-api` for reconciliation of the existing shared configuration.
The route declares its Caddy deployment policy locally. Application-wide execution settings remain independent.

The manifest selects the ignored `.mprlab/deploy/.env` file through `environment.source`.
This field is optional.
When the manifest omits `environment.source`, `fwd` uses only process values.
Process values take precedence when both sources supply an input.
An unreadable selected file or a missing required input stops the operation.

`fwd` resolves the inputs once during manifest processing and validates them before CI,
builds, host access, or provider operations. It passes the validated configuration to
each phase and generates one service environment.

The manifest declares nine private inputs.

- `LLM_PROXY_MANAGEMENT_ADMIN_EMAILS`
- `LLM_PROXY_MANAGEMENT_GOOGLE_CLIENT_ID`
- `LLM_PROXY_MANAGEMENT_JWT_SIGNING_KEY`
- `LLM_PROXY_MANAGEMENT_PROVIDER_KEY_ENCRYPTION_KEY`
- `LLM_PROXY_QUALIFICATION_BUDGET`
- `DEPLOY_SUDO_PASSWORD_TUTOSH`
- `PADDLE_API_KEY`
- `PADDLE_CLIENT_TOKEN`
- `PADDLE_WEBHOOK_SECRET`

`LLM_PROXY_QUALIFICATION_BUDGET` is `null` during ordinary operation. An active
qualification supplies the bounded policy described in
[operator qualification budgets](qualification-budgets.md).

`fwd` resolves the Pages origin and declared endpoint references.
The runtime environment explicitly supplies the TAuth client configuration.

`fwd` validates the schema, resolves resource outputs, seals and publishes artifacts,
and uses its Ansible inventory to reconcile and verify the deployment.
The application manifest supplies the private input references.

The runtime retains the explicit cleanup declaration for `mprlab-nginx-gateway/llm-proxy`.
`fwd` selects that cleanup through the exact Compose project and service labels.
The current runtime uses the separate project `mprlab-llm-proxy-runtime`.
The named data volume `mprlab-nginx-gateway_llm-proxy-data` retains the application data.

The API route keeps the resource ID `llm-proxy-public-api`.
Its local deployment policy matches the current shared Caddy configuration policy.
The [November 2026 manifest audit](gateway-manifest-audit.md) records the runtime and declarations at the time of that audit.

The Pages declaration uses `docker/pages/Dockerfile`. A compiled Go backend
serves the secret-free `/api/public/capabilities` resource during the build.
The Node frontend renderer fetches that resource. It renders model families,
exact models, provider offerings, and route filters in the route explorer. It
keeps publishers in the capability matrix. It also renders
request limits and injects the browser configuration URL into
every generated auth-aware HTML page. The final Pages image contains only the
static artifact. Application runtime code has no Caddy deployment knowledge, and
its TAuth knowledge remains limited to the published client/session
integration.

## Releasing

The repository declares its release policy in the manifest.
`fwd` selects the version from current remote release markers under that policy.
It uses the selected version for release artifacts, tags, and receipts.
An exact release retry reuses the stored decision.

`fwd` runs the committed `scripts/validate-release-decision` program.
The validator accepts only `mprlab.version-decision/v3` and checks the manifest's SemVer policy and major version `1`.
Python package metadata consumes the resulting release tag.
The package build does not select or change a release version.

The [`setuptools-scm` configuration](https://setuptools-scm.readthedocs.io/en/stable/config/)
reads major-version-1 tags from the repository root.
Source distributions keep the selected version for later builds without Git metadata.
Untagged development commits produce development versions, not release versions.

CI fetches the complete Git history and tags before Python builds.
uv includes Git commits and tags in package cache keys.
A release does not require a separate version update command or a stored version declaration.

When preparation is required, `fwd` runs the declared CI command, builds the
multi-platform container and Pages artifact from committed source, and seals the release.
Publication creates missing remote artifacts and rejects conflicts.
Deployment reconciles this application's declared resources and verifies the backend and Pages site.

This repository owns the application's version policy, version history,
artifact names, migration, cutover, and cleanup sequence.
