# Changelog

All notable changes to this project will be documented in this file.

## Unreleased

- Changed the local stack to create its TAuth tenant through the TAuth management API, because current TAuth servers reject tenant YAML.
  Upgrade note: set `TAUTH_TENANT_ENCRYPTION_KEY`, `TAUTH_CONSOLE_JWT_SIGNING_KEY`, and `TAUTH_CONSOLE_OWNER_PASSWORD` in `configs/.env.local` to `__GENERATE_ON_FIRST_MAKE_UP__`. See the [local TAuth tenant](docs/local-setup.md#local-tauth-tenant).
- Fixed `503` responses to all authenticated MCP calls in the local Compose stack. The API container could not reach the TAuth signing keys at `https://localhost:4179`.
- Changed the local stack to HTTPS. `make up` creates a local certificate, and a Caddy edge serves the frontend, TAuth, and the API.
  Upgrade note: change the `LLM_PROXY_MANAGEMENT_*_ORIGIN` values in `configs/.env.local` to `https://`, trust the certificate, and add `https://localhost:4179` to the Google client. See [HTTPS](docs/local-setup.md#https).
- Fixed `401` responses to valid tokens on the MCP endpoint when the gateway could not read the TAuth signing keys. Clients then started a new sign-in, which did not help, and the log had no entry.
  `POST /mcp` now returns `503` without a challenge in this case, and the public ingress counts these requests against a separate limit. Invalid tokens still receive `401`.
  Operator note: configure an alert for the log message `MCP authorization keys unavailable`.
- Limited Higgs speech and Dictator voice extraction to tenants that the operator lists in `server.higgs_evaluation_tenant_ids`. The list is empty by default. Prepaid access cannot include these operations.
  Upgrade note: before you deploy the gateway, add the owner's dedicated tenant to the list. Without the grant, these requests return `422`, and their earlier results return `404`. See [owner access to Higgs](docs/local-setup.md#owner-access-to-higgs).
- Added the text format `higgs_control_tokens` for `higgs-tts-3`. See [expressive Higgs speech](docs/speech-workflows.md#expressive-higgs-speech).
- Added `error.provider_code` to media requests that fail Dictator speech validation.
  Upgrade note: earlier Swift and Android SDKs reject this field. Update clients that create Dictator media operations before you deploy the gateway.
- Added `error.moderation_categories` to media operations that an image provider blocked. It lists the reported content categories, such as `violence` or `sexual`.
  Upgrade note: earlier Go and Python clients and earlier Swift and Android SDKs reject this field. Update clients that read media operations before you deploy the gateway.
- Removed the Dictator speech model `silero-ru` and the text format `ssml`. The default Dictator speech model is now `pocket-tts`.
  Saved `silero-ru` defaults change to `pocket-tts` at the first start. A new request for `silero-ru` now returns `422`, and a request with `ssml` or with a Silero voice returns `400`. The voice list does not contain Silero voices.
  Upgrade note: finish or cancel all `silero-ru` operations before the deployment. The gateway does not start with a queued or running `silero-ru` operation, and an earlier release cannot use the changed database. See the [procedure](docs/speech-workflows.md#removal-of-silero).
- Replaced the Dictator speech model `qwen3-tts` with `higgs-tts-3`. It reads text with an extracted reference voice.
  Extracted voices keep their IDs, and saved `qwen3-tts` defaults change to `higgs-tts-3` at the first start. A new request for `qwen3-tts` now returns `422`.
  The Higgs license permits only the use of the service owner, so prepaid access does not include this model. See [permitted use](docs/speech-workflows.md#permitted-use).
  Upgrade note: finish or cancel all `qwen3-tts` operations, make a database backup, and deploy the Dictator release with Higgs TTS 3 first. The gateway does not start with a queued or running `qwen3-tts` operation, and an earlier release cannot use the changed database. See the [procedure](docs/speech-workflows.md#replacement-of-qwen3).
- Voice extraction through Dictator now rejects `duration_seconds` above 28 and a transcript that contains `<|` with `400`. Higgs TTS 3 cannot use such a reference.
  An extraction that produces a recording longer than 30 seconds now fails with `provider_error`.
- Fixed the Dictator voice list. Dictator release `26.1223.84711` added the Pocket TTS voices, and `GET /model/v1/voices?provider=dictator` then returned `502` with `media_voice_provider_error`.
  The gateway now leaves out voices of speech engines that it does not offer and returns the other Dictator voices.
- Added the speech model `pocket-tts` through Dictator. One female narrator reads English, French, Spanish, and Russian without a reference recording.
  See the [activation order](docs/speech-workflows.md#activation-order).
- Added `compatible_models` to each Dictator voice in `GET /model/v1/voices` and `GET /model/v1/voices/{voice_id}`. It lists the speech models that the tenant can use with the voice. Voices of other providers do not change.
  Upgrade note: earlier Go and Python client releases reject this field. Update clients that read Dictator voices before you deploy the gateway.
- Changed the Dictator voice list to return only presets that Dictator lists at that time and that have an available speech model. Before, a removed preset stayed in the list and the gateway accepted speech with it.
  A Dictator voice cursor now returns `400` when the earlier pages changed. Before, the next page could skip a voice.
- Changed `GET /model/v1/capabilities` for tenants with prepaid access. It now lists only the models of the tenant's grant.
- Replaced the retired Dictator Go SDK with bindings from the pinned Speech v1 schemas. `make check-dictator-bindings` compares them.
- Fixed an outage that a blocked log caused. When the container runtime stopped its read of the log, each request waited forever, but `/healthz` still returned `200`.
  Log calls now use a bounded queue in memory and never wait for standard error. The service reports the number of lost entries with the message `log entries lost`.
  `/healthz` now returns `503` with the reason `log_output` when the log is blocked, and with the reason `database` when the database fails. Requests continue when the log is blocked.
  The service also stops when a serve error occurs with a blocked log. It records the error as `proxy stopped` and no longer prints the command usage.
  Database and router log entries now go to standard error. Before, they went to standard output. The `GRPC_GO_LOG_*` variables no longer have an effect.
- Fixed a slow start that made the API unavailable. The service read each saved structured response before it opened its port, and one production start took about 11 minutes.
  HTTP now starts first. Requests apply a restart or an expiry to the record that they use, and a background check processes the other records at startup and every 24 hours.
  A request whose result could not be saved now becomes `uncertain` at once. Before, it stayed `dispatched` until the next restart.
  A damaged response file no longer prevents the start. Operator note: configure an alert for the log message `saved structured response check failed`.
- Changed the retention of asynchronous structured requests. The service now deletes each succeeded or failed record after two retention periods, which is 96 hours by default. Before, it kept the record forever. A record with an uncertain outcome still stays.
  Between 48 and 96 hours, an expired result still returns `410`. After that, a status read returns `404`, and a submission with the same key starts new provider work.
- Fixed prepaid funds that stayed held after failed or unfinished requests.
  Failed provider work, dropped connections, timeouts, and server stops now cost the customer nothing, and the complete reservation returns. A customer who cancels pays only the usage that the provider reports.
  A request that the full upstream queue refuses, or that expires in the queue, also returns its complete reservation.
  Failed quoted requests follow the same rule. Before, the customer paid their known usage.
- Fixed prepaid Vertex and Kimi requests that never settled because the provider omits zero token counts.
- Fixed a background financial failure that stopped the complete service. Each quote, reservation, checkout, and payment event now fails alone and retries.
  HTTP starts before the first financial pass. A slow checkout no longer delays payment credits, and a busy database rejects new prepaid work with `503` and `financial_admission_unavailable`.
  Operator note: configure alerts for the log message `financial reconciliation failed` and for the new signals `absorbed_requests`, `unresolved_payment_events`, and `unresolved_checkouts`.
- Fixed prepaid requests that failed with `502` or `503` under parallel load because the database was locked.
  Database transactions now run in arrival order, and response files reach the disk outside the database lock.
- Fixed lost answers when the upstream queue is full. A refused status poll ended the running OpenAI or Gemini response with `502` and `provider_error`, so clients sent and paid for the request again.
  The proxy now polls again until it reads the result or the request context ends. Refused Gemini cleanup requests also repeat and no longer discard a completed answer at once. They share one five-second limit, and a queue that stays full returns `503`.
  A refused status read no longer discards an uploaded Gemini file or suspends a qualification budget.
- Raised the canonical OpenAI allocation from 8 to 24 active requests for the origin, each tenant, and each account.
  The tenant and account admitted limits are now 48, and the global limits are 48 active and 755 admitted requests.
  The tenant limit also covers accepted media operations, so one tenant can have 48 of them queued or running.
  The shared media limit rises from 24 to 40 active requests, so OpenAI media work leaves the same 17 slots for other origins.
- GitHub Actions runs only the Go unit suite, with its 100% coverage requirement, for every pull request and every push to `master` through `.github/workflows/unit-tests.yml`.
  The nine test passes run in parallel jobs, and one final job checks the combined coverage. Browser, Python, and the other `make test` checks run in `make ci` during `make deploy`.
  The workflow replaces the path-filtered `Test` workflow and its `ci-backend`, `ci-backend-checks`, and `ci-frontend` partitions, which are removed.
  The iOS and Android SDK conformance jobs no longer run in GitHub Actions. Development checks cover the affected behavior. Full CI runs through `make deploy` or on explicit user request.
- Raised the buffered request body limit from 8 MiB to 32 MiB, so a client can send a whole document's page images in one request.
  The limit applies to `POST /v2`, `POST /mcp`, the Anthropic-compatible `POST /v1/messages`, and financial quotes.
  The OpenAI-compatible text routes keep the `server.max_prompt_bytes` limit.
  A request above the limit still returns `413` with `prompt payload too large` before JSON decoding.
  When the sum of `server.max_prompt_bytes` and the largest catalog `inline_request_bytes` value is smaller, that sum still applies.
  Each route still enforces its own provider media limits.
  For example, a Gemini route rejects inline media above 20 MB with `413` and `provider_media_limit_exceeded` before the provider call.
- Added the buffered request memory budget `server.request_memory_budget_bytes`, with a 1 GiB default.
  Before the proxy reads a body on these routes, it charges the declared `Content-Length`, or the body limit for a chunked body, times 10.
  When the budget cannot admit a request within two seconds, the proxy returns `503` with `Retry-After: 2` and `request_memory_capacity_exceeded`, or the Anthropic `overloaded_error`.
  An asynchronous structured request keeps its charge until its worker ends, so the budget also bounds running workers.
  A declared `Content-Length` above the route limit receives the route's `413` at once, without a memory charge or wait.
  Operator note: the production manifest sets `GOMEMLIMIT=1536MiB`. A budget below one maximum request (320 MiB) is rejected at startup.

- Assigning a provider connection or prepaid access to a tenant now sets each unset text, transcription, and speech default to that provider's default model.
  Existing defaults are never replaced. The dashboard reports the defaults that the assignment set and labels the default control `Use as default`.
  Breaking for API callers: because the assignment now saves defaults for the provider, `DELETE /api/management/tenants/{tenant_id}/connections/{provider}` returns `409` unless the request adds `clear_defaults=true` or another provider supplies those defaults first.
- Added `GET /v1/models?operation=text|dictation|typed_decision` to list only the models that support an operation for the tenant.
  Quickstarts now say to call `GET /v1/models?operation=text` and use any returned `id`.
  Breaking for SDK callers: `OpenAIError.param` is a string or `null`. The Go `OpenAIError.Param` field is now `Field[string]`, and the Swift field is now `Nullable<String>`.
- Operator note: `make live-test`, `llm-proxy-client`, the examples, and the documentation read the tenant API key only from `LLM_PROXY_API_KEY`.
  Rename `LLM_PROXY_DEFAULT_TENANT_KEY`, `LLM_PROXY_CLIENT_KEY`, and `LLM_PROXY_TENANT_KEY` in your environments. The CLI flag `--secret` is now `--api-key`.
  User-facing text calls the tenant credential "API key", and copied request examples read it from `$LLM_PROXY_API_KEY`.
  Error text now matches: client protocols return `An API key is required.` or `The API key is invalid.`, and native routes return the plain-text `403` body `unknown API key` instead of `unknown client key`.
- The app header links to the Developers guide and the API reference, and the new API key dialog links to both.
- The app recovers automatically from a retryable load failure on focus, visibility, reconnection, and with bounded backoff, and shows that a retry is pending.
- Billing panels appear only when they apply: the prepaid setup offer without a billing account, grants only when the tenant has them, and payment history and the usage journal after their first record.
- Fixed the connection creation notice, the Tokens chart empty state for requests without token measurements, and tenant names and readable times in billing records.
  Model task filters now show text labels.

- Added the shared application SDK profile for Go, Python, Node.js, Swift, and Kotlin.
  Generated operation-specific inputs and results for 32 operations and 17 media variants.
  Added bounded reconciliation and typed native completion metadata. Unified authenticated SDK calls on tenant bearer credentials.
  Verified typed operations, recovery, and resource isolation with clean package consumers and the authenticated application adapter.

- Preserved unknown, partial, complete, and historical token evidence through operational usage reports.
  Kept measured zero separate from absent usage in account and administrator summaries.
  Retained evidence through saved completions, media usage, and database restart.

- Added HeyGen v3 services for lip sync, translation, avatar creation, and avatar video generation.
  Kept native identifiers private and retained tenant avatar ownership after creation jobs expired.
  Added ordered translation assets, persisted job recovery, and separate account balance observations.
  Added typed Go client methods, Python discovery support, and OpenAPI schemas.
  Publication, activation, and the MediaOps consumer migration remain separate work.

- Limited the MediaOps migration to model and provider access.
  Kept all MediaOps applications, browser workflows, local processing, and application data in MediaOps.
  Removed the proposed destination Frame Picker implementation before publication or activation.

- Ran Python client checks at the same time as Go integration and admission race checks.
  Preserved all CI gates, child failure statuses, temporary file removal, and completion receipts.

- Added `image.edit` with ordered tenant assets and optional PNG masks.
  Added catalog-selected Images and Responses routes with explicit controls.
  Stored progressive image assets with durable output and partial ordinals.
  Kept native response handles private and bound follow-ups to the accepted tenant, connection, route, and models.
  Added background retrieval, restart recovery, and provider-confirmed cancellation without duplicate submissions.
  Extended the Go and Python clients, OpenAPI, browser discovery, and image examples.
  Audited retained source records and provider snapshots without source changes or provider calls.

- Added terminal `image.generate` through the existing OpenAI connection.
  The catalog selects `gpt-image-2`, explicit generation controls, and image limits.
  The gateway verifies ordered PNG, JPEG, and WebP artifacts and retains private integrity metadata.
  Lost responses produce `uncertain` without another provider submission.
  Added a typed Go client method, image example, API schemas, and browser discovery.
  Local protocol tests cover a second catalog provider, restart, cancellation, isolation, and concurrent text progress.
  Client publication, deployment, and live acceptance remain separate release evidence.

- Added the private Dictator media-provider boundary for transcription,
  diarization, alignment, subtitles, speech generation, and voice extraction.
  The gateway validates exact operation inputs, retains native jobs and voice
  references privately, publishes results as tenant assets, and assigns opaque
  tenant voice identifiers. Dictator uses deployment-owned gRPC configuration
  and an isolated worker pool. The production transport remains gated on the
  released Dictator SDK contract.
- Extended provider catalog schema version 4 with deployment-owned providers,
  gRPC targets, Boolean deployment settings, gRPC bearer authentication, and
  asynchronous jobs. Added the Dictator speech offering and updated the public
  capability contract, OpenAPI schema, Go client, and Python client.

- Added durable tenant-owned media operations under `/model/v1`. The service
  persists accepted intent, route, catalog revision, claim generations, asset
  references, cancellation evidence, idempotency tombstones, and deduplicated
  usage delivery in the managed SQLite database. It resumes outstanding work
  after restart and keeps native provider evidence private.
- Added authenticated asset metadata and bounded content reads, active-reference
  deletion protection, caller-safe media operation failures, the complete
  OpenAPI contract, official Go client methods, and a real-service client
  example. Controlled provider tests cover duplicate convergence, tenant
  isolation, cancellation, stale workers, recovery, expiry, and output checks.

- Split provider transports into request codec, response codec,
  authentication, and execution components. Schema version 3 now composes and
  validates each route at startup. Shared acceptance now proves codec reuse
  across different authentication kinds and execution lifecycles.

- Reduced provider catalog transports to one protocol reference and typed variation.
  Codec definitions now own fixed request, response, finish, error, and usage facts.
  Schema version 2 rejects the removed protocol fields and obsolete parameter blocks.

- Added shared local acceptance for each current text and dictation protocol adapter.
  The tests use disposable provider definitions, the real service, and the official Go client.
  Added negative controls for endpoint, field, result, credential, and usage drift.

- P011 specified the media API, SQLite operation store, first consumer, provider sequence, and acceptance gates.
  Updated F022 and related migration issues to use one idempotent operation creation contract.

- Recorded the approved media gateway strategy. Implementation remains open.
  Split durable operations, provider capabilities, private Dictator access, and staging into separate delivery issues.
  Reclassified migration cleanup as I244 and corrected MediaOps issue dependencies.
- Added explicit rejected, succeeded, and failed request dispositions for
  managed usage. Requests that cannot reach provider dispatch remain visible
  in a separate rejection report and no longer affect execution or failure
  metrics. Unconfigured provider routes now return `409
  provider_not_configured`.
- Hardened request-disposition storage and reporting. The schema upgrade now
  copies large histories in fixed-size batches. Startup validates distinct
  disposition and outcome pairs. Invalid timeout headers are recorded as
  rejections. Asset-store errors are recorded as proxy failures. Corrupt usage
  data now returns a store error instead of causing a panic.
- Corrected the Usage chart view box so its UTC X axis remains visible.
- Set the management application document title to `LLM Proxy`. Removed the
  redundant `used` label from provider cards. Moved one icon-only chart toggle
  into each usage breakdown card and made their selections independent.
- Added one canonical repository release version and set it to `v1.4.1`.
  Added one command that updates the canonical version, Python project, and
  Python lock metadata. CI and the release decision validator now reject a
  version difference.
- Excluded unresolved and invalid routes from provider and model usage
  dimensions. Invalid requests remain in totals, status, outcome, latency, and
  failure reports. Added a bounded store migration that clears only invalid
  provider and model dimensions.
- Set the next official client version to `v1.4.0`. Fixed the application
  release policy at major version `1` for Go module compatibility.
- Made provider card settings compact and automatic. Each card now starts with
  the Default tenant and keeps its tenant selector available. The card collapses
  its system prompt and accepts pasted replacement keys directly. Key links and
  deletion controls now stay beside their related fields. Removed the repeated
  tenant heading. Isolated each tenant change to the open card and preserved
  the management site context. Corrected new cards to use the Default tenant
  after the Settings modal retains another tenant.
- Separated provider API, model family, and capability labels on Usage Overview
  cards. Added explicit API service titles, media analysis capabilities, and API
  key settings gear controls. Added request volume bars with one shared scale.
- Added a shared Bar graph or Donut chart view for provider and model request
  breakdowns. Added visible UTC and metric-specific integer axes to the
  Requests and Tokens line charts without changing the management API.
- Added catalog-owned provider cards to Usage Overview with exact interval
  activity, tenant-bound key and provider profile settings, safe official key
  links, transient key verification, and credential-only deletion. Removed the
  duplicate provider editor from Settings.
- Replaced the obsolete generic tenant-key environment variable with
  `LLM_PROXY_DEFAULT_TENANT_KEY` across the CLI, live tests, and documentation.

## [v1.3.0] - 2026-09-01

- Added a separate media execution lifecycle to each media-capable provider
  offering. The public capability resource and official Go client now expose
  this lifecycle.
- Changed Gemini media Interactions to use synchronous completion. Gemini text
  Interactions continue to use a stored, pollable resource.
- Added contract and live-harness checks for the media execution lifecycle.
- Updated the TAuth session validator, frontend runtime and test dependencies,
  and Python development tools to their current supported releases.

## [v1.2.2] - 2026-08-31

- Set the application, Go client, and Python client release to `v1.2.2`.
  Added an application-owned validator for the exact gateway release decision.
  Required that decision to match the official client version.
- **Breaking:** Removed caller-provided content hashes from inline media,
  tenant asset uploads, asset references, responses, and the official Go and
  Python client contracts. Media now uses semantic metadata and opaque owner
  identifiers. Private checksums still protect stored bytes and provider file
  uploads. This change made the prior and current media contracts incompatible
  in both directions. It rejected version 1 tenant asset files. Added README
  steps for client edits, asset store preparation, and the media traffic update.
- Added typed public capability discovery to the official Go client. Model
  applications can now use the supplied client for the complete request flow.
- Added an authenticated tenant identity endpoint and require an exact tenant
  match before the paid production provider matrix starts.
- Added disposable local Compose acceptance for paid provider smoke requests,
  with file-only provider credentials and a unique project for each run.
- Increase shared continuation budgets after zero-text output-limit responses.
  Cap each new budget at the catalog or platform integer limit.
- **Breaking:** Gemini Interactions now rejects assistant history and returns a provider error for incomplete output without replay.
- **Breaking:** Removed all Gemini 2.5 routes and the synchronous Gemini Interactions transport. Gemini now exposes only 3.x pollable routes and defaults to Gemini 3.5 Flash. Managed schema version 10 migrates stored 2.5 selections once.
- Added Meta Muse Spark 1.2 as a selectable Standard-tier text model. Muse Spark 1.1 remains the Meta default.
- Removed schema versioning from the selected application manifest.
- Added provider-enforced JSON Schema output and tenant-bound durable reconciliation for canonical `POST /v2` requests.
- Added all seven documented MiniMax M2 text routes with current limits and standard PAYG prices.
- Added Qwen 3.7 Max, Qwen 3.7 Plus, and Qwen 3.6 Flash text routes for Singapore DashScope workspaces.
- Added the canonical public landing page and model-centered capability catalog from the validated runtime registry.
- Added the generated provider-to-model routing graph below the landing hero.
- Moved public-page rendering to the frontend-owned renderer and backend public-capability REST resource.
- Restored one MPR UI and TAuth browser authentication flow across the public landing page and authenticated application.
- Added the shared MPR header and compact footer to public pages, resource pages, legal pages, and the application.
- Migrated Gemini text routing to the native Interactions API with stored background execution.
- Added provider-neutral image and audio attachments to canonical `POST /v2` requests for compatible models.
- Added tenant asset uploads, asset-backed message attachments, published provider media limits, and automatic Gemini inline or Files API media transport.
- Added shared missing-suffix continuation for provider output-budget stops and sanitized provider failure responses.
- Added typed, sanitized non-success HTTP failures to the official Go client.
- Make every public frontend validation path install the pinned npm graph and project-local Chromium before use, including clean `make test` and `make ci` executions.
- **Breaking:** `GET /` now accepts `web_search` only as exact `true` or `false`; former aliases and malformed supplied values return HTTP 400. The bundled Go package, Go CLI, and Python package remain on `POST /v2` and serialize `web_search` as a native JSON boolean.
- Remove Moonshot's unavailable former default model and promote the verified `kimi-k2.6` model as the sole canonical default without an alias or fallback.
- Verify every nonempty managed provider key against its exact provider and selected text model before atomic persistence, with automatic paste verification, safe stable failures, stale-attempt cancellation, and live-harness coverage.
- Persist managed usage after response flush through one bounded FIFO writer, with explicit drop-newest overflow, at-most-once process-local durability, and safe failure logging.
- Migrate the app-owned lifecycle manifest to schema v3, remove the parallel
  dependency list and unused Compose profiles, and let the gateway derive
  TAuth requirements from the typed tenant resource.
- Bind deployment-private values to exact keys in `.mprlab/deploy/.env`, use
  closed TAuth, Caddy, and Pages outputs, and remove the whole-file service
  environment contract.
- Add the bounded `X-LLM-Proxy-Request-Timeout-Seconds` contract across text and dictation routes, including effective response headers and canonical `400 invalid_request_timeout` and `504 request_timeout` JSON errors.
- Move Go and Python timeout selection from client configuration onto each messages request, replace the CLI `--timeout` flag with `--request-timeout-seconds`, and remove the arbitrary 390-second bundled-client deadline.
- Add `server.max_request_timeout_seconds`, one ingress-owned deadline shared by body parsing, queue admission, provider calls, and OpenAI polling, plus safe terminal-outcome logging.
- Keep response construction and managed-usage persistence under request cancellation, classify queue saturation as `proxy_overload`, reject explicit null timeout configuration, and synchronize Python client distribution metadata at `0.2.0`.
- Replace app-owned production lifecycle machinery with one schema-v3 resource declaration and thin `make release`, `make publish`, and `make deploy` entrypoints into the exact sibling `mprlab-gateway`; render Pages with Go and declare no production Node dependency.
- Give the asynchronous local orchestration contract its own bounded startup/shutdown timeout so `make release` does not fail under ordinary CI load.
- Remove tracked generated Python `*.egg-info` metadata so a clean CI/release gate remains clean.

## [v0.2.54] - 2026-07-29

- Merge pull request #237 from tyemirov/bugfix/B096-self-contained-deploy
- fix(deploy): make app deployment self-contained

## [v0.2.53] - 2026-07-29

- Merge pull request #236 from tyemirov/bugfix/B095-app-owned-deploy-bundle
- fix(deploy): isolate llm-proxy from sibling repositories
- fix(deploy): own pinned target transaction

## [v0.2.52] - 2026-07-29

- test: cover deployment contract with sealed release and tag checks
- test: update operational deploy tests for removed --skip-ci and add sealed release helper
- refactor(deploy.sh): require exact sealed release for deploy, remove ci gate
- docs: clarify release and deployment flow in provider routing plan
- docs: clarify deploy requirements and explicit no-CI for post-release stages
- docs(issues): document B094 to run full CI suite once per release lifecycle

## [v0.2.51] - 2026-07-28

- Merge pull request #235 from tyemirov/bugfix/B093-oci-platform-publication
- Fix B093 OCI platform publication

## [v0.2.50] - 2026-07-28

- Merge pull request #234 from tyemirov/bugfix/B092-container-inspection-test
- Merge pull request #233 from tyemirov/bugfix/B091-release-gate-orchestration
- Fix B092 container inspection test determinism
- Fix B091 release gate orchestration determinism
- feat(gitrelease): make release publication convergent and immutable
- docs: clarify retry-safe release process and artifact reuse in README
- docs(ISSUES): document P0 fix for convergent release and deployment retries

## [v0.2.49] - 2026-07-28

- Merge pull request #229 from tyemirov/tyemirov/improvement/I042-sqlite-wal-concurrency
- Merge pull request #230 from tyemirov/tyemirov/improvement/I043-bounded-usage-writer
- Merge pull request #231 from tyemirov/improvement/I036-verify-provider-keys
- Merge pull request #232 from tyemirov/bugfix/B089-provider-error-contract
- fix: ensure saveProviderKey honors request context cancellation
- docs(issues): enumerate provider wire contract lifecycle refactors and audits
- Merge I036 verification into B089 provider errors
- Merge I043 usage writer into I036 key verification
- Merge I042 concurrency into I043 usage writer
- Sanitize and correlate provider errors
- Verify provider keys and repair Moonshot default
- feat(management): bound asynchronous usage persistence
- Improve managed SQLite request concurrency

## [v0.2.48] - 2026-07-27

- Merge pull request #228 from tyemirov/gix/add-paid-credential-safe-live-test-for-default-tenant
- chore: add live production API test script for all main providers
- test: add contract tests for production live-test with default tenant secret
- docs: clarify output-budget continuation and error contract in API docs
- fix: handle incomplete LLM responses with continuation instead of error
- docs: clarify provider-agnostic output-budget recovery and max_tokens contract
- docs: document missing-suffix output-continuation and live-test target
- chore(makefile): add live-test target to run scripts/live_test.sh
- docs(issues): track live-test boundary coverage, B085 output-completion, and release v0.2.47 verification

## [v0.2.47] - 2026-07-27

- Merge pull request #226 from tyemirov/gix/support-multi-tenant-management-api-and-publish
- docs: update OpenAPI source SHA-256 in API reference index page
- test: add finish_reason to mock response in management routing test
- docs: update issue log for regenerated API reference and OpenAI completion fix
- Merge pull request #227 from tyemirov/bugfix/B080-reject-incomplete-openai-responses
- Merge branch 'gix/support-multi-tenant-management-api-and-publish' into bugfix/B080-reject-incomplete-openai-responses
- test: expand UI and integration tests for system prompt and provider editor interactions
- fix(ui): restrict routing defaults to keyed providers only
- chore(up.sh): require explicit local .env, remove auto-generation logic
- fix: validate routing defaults against per-tenant managed provider settings
- docs: update provider-routing and dictation plans for new default eligibility
- docs: update .env.example and .env.sample to clarify non-operational usage
- docs: clarify managed defaults, schema migration, local env, and size limits
- docs(issues): document resolved env, routing, dictation, and UI prompt issues
- test(openai): prove polled usage snapshot replaces earlier counts
- fix: reject incomplete provider responses with partial text
- test: update management UI/tenant e2e assertions for revised tenant access UX
- refactor(ui): replace tenant revoke with confirmable client key replacement
- docs(security): update generated secret rotation to emphasize replacement
- refactor: remove explicit secret revocation endpoint and related tests
- docs: update client secret rotation wording and remove revoke endpoint from OpenAPI
- docs: clarify Settings tenant/key/secret behavior and rotation lifecycle
- docs(issues): add B080 to track incomplete OpenAI response rejection
- test: add e2e coverage for critical application asset failures in UI
- feat(ui): add runtime failure handling for application startup errors
- test: update management UI asset expectations for versioned JS bundles
- docs: clarify application startup guard and CDN dependency handling
- chore(dev-env): add default Cache-Control:no-store response header in compose
- docs: clarify behavior for module caching and Alpine CDN failures in README
- docs(ISSUES): document visible failure for blocked management app runtime
- test: update management UI tests for dedicated usage/settings tenant selectors
- feat(ui): add all-tenant usage/failure views and decouple settings tenant
- refactor(scripts): improve usage dashboard docs and local up checks
- feat(management): add account-level usage failures endpoint and tests
- feat: add account-wide usage endpoints and docs for multi-tenant dashboards
- chore(dev): update docker-compose.local.yml for improved proxy config and env vars
- chore(config): remove unused variables from .env.local.example
- docs: update README for account-wide usage, tenant model, and local auth changes
- docs(ISSUES): clarify B076 scope, add B077 guidance, update dependent issues
- test: expand tenant settings, toolbar, and key action layout assertions
- feat(ui): implement inline tenant identity, rename, and protection chip UI
- docs(issues): resolve tenant context and outcome migration issues
- fix(proxy): treat statusClientClosedRequest as request timeout outcome
- docs: update outcome code mapping for historical HTTP status `499`
- docs: clarify schema migration handling for status 499 and 504
- docs(issues): add migration plan for persisted caller-cancellation outcomes
- docs(migration): add note on SQLite index continuity and preserved volumes
- docs(seo): add SQLite index continuity to migration feature list
- test: validate legacy index renames and migration rollback safety
- docs: clarify F014 index rename and rollback requirements in routing plan
- docs: clarify migration step to include legacy GORM index renaming in README
- docs(issues): document SQLite index migration bugfix and resolution
- test: add 499 status code coverage for management UI and update DB env vars
- docs: update documentation for SQLite-only persistence and clarify API contract
- refactor(management): remove PostgreSQL migration support and update docs
- refactor: remove deprecated Postgres support from management persistence
- chore: remove unused postgres and test module dependencies from go.sum
- chore: remove unused postgres driver and indirect dependencies from go.mod
- docs: update management persistence references to SQLite and clarify API key param
- refactor(config): consolidate DB dialect and DSN into database_path env var
- refactor(cli): simplify management config to use database_path only
- docs: update README to reflect SQLite-only management persistence config
- chore(makefile): remove legacy test-management-postgres target and script references
- docs(issues): record SQLite-only GORM contract and mgmt bugfixes, update migration/history to drop Postgres references
- ci: remove Postgres service and env from test workflow
- test: expand multi-tenant and user auth scenarios for management API
- feat(ui): add multi-tenant key management and usage failure insights
- feat: add OpenAPI contract publishing and API reference generation scripts
- test: validate Python client v2 requests against canonical OpenAPI contract
- test: validate Go client requests and responses against OpenAPI contract
- chore: update frontend:lint script to check OpenAPI doc generation
- test: add OpenAPI contract conformance checks for CLI v2 exchange
- test: add openapi contract test package and validate contract loading
- docs: update provider-routing-plan for F014 workspace/account migration
- chore(config): remove legacy_token_migration from management config
- refactor(cli): remove legacy_token_migration configuration handling
- docs: update README for F014 multi-workspace, OpenAPI, and usage failures
- build(makefile): add management postgres and OpenAPI pages tests to test target
- docs(issues): mark B069, F014, I029, I031 as resolved with completion details
- ci: add PostgreSQL 17 test service and DSN for integration tests

## [v0.2.46] - 2026-07-25

- docs(issues): add I033 to specify automatic tenant usage dashboard freshness

## [v0.2.45] - 2026-07-25

- docs(issues): add I032 for dashboard activity breakdown presentation modes

## [v0.2.44] - 2026-07-25

- Merge pull request #225 from tyemirov/gix/remove-gateway-timeout-env-handoff-and-clean-up-python
- test: remove timeout-capacity handoff checks in operational contract tests
- refactor(scripts): remove request-timeout capacity checks from deploy.sh
- test(client.py): remove distribution metadata version check
- chore(python): remove pyproject.toml configuration file
- docs: clarify deployment flow and local development steps in README
- test(makefile): add python-package-install-test and verify metadata version
- docs(issues): document packaging and flag-free gateway contract cleanups
- chore: update .gitignore to exclude coverage files and build directory
- Merge pull request #224 from tyemirov/gix/make-per-request-timeout-explicit-contract-with-header
- test: verify gateway deployment receives configured request timeout
- chore(deploy): set LLM_PROXY_MAX_REQUEST_TIMEOUT_SECONDS for gateway deploy
- test: verify distribution metadata matches published client version
- refactor(proxy): add context support to tenant store database methods
- chore(deps): update golang.org/x/sync to direct dependency in go.mod
- fix(config): reject null and missing request timeout fields as invalid
- docs: clarify upstream request evidence and managed usage persistence
- docs: update changelog for cancellation handling and Python client sync
- docs(ISSUES): clarify success selection, queue overload, and usage persistence
- test: update deploy contract test to check deployment and capacity contracts
- test: expand integration tests for request timeout contract and enforcement
- docs(clients): document per-request proxy work budget and timeout envelope
- feat(deploy): verify gateway contract against max request timeout capacity
- feat(python): add per-request timeout header/kwarg to client API
- feat(go-client): add request_timeout_seconds support to messages API
- feat(cli): replace --timeout with --request-timeout-seconds flag
- feat(proxy): centralize request timeout enforcement in router
- docs: clarify ingress-owned request-timeout header and config on all routes
- config: add max_request_timeout_seconds to server settings
- feat(cli): validate and support max_request_timeout_seconds in config
- docs: document configurable request timeout header and API changes
- feat: implement per-request timeout contract and controls across all APIs
- docs(issues): formalize per-request timeout as explicit public contract
- Merge pull request #223 from tyemirov/gix/archive-resolved-issues-and-summarize-in-issues-md
- docs: clarify v2 reasoning_effort option and update client usage
- docs: document route-bound reasoning_effort and public telemetry in resources
- docs: document static-page telemetry and reasoning_effort parameter behavior
- docs: document per-request reasoning_effort override for all client APIs
- chore(issues): archive resolved items to .mprlab/ISSUES-ARCHIVE.md

## [v0.2.43] - 2026-07-24

- docs(issues): document I031 for tenant-scoped usage failure details and triage update
- Merge pull request #222 from tyemirov/gix/add-public-guide-for-llm-proxy-client-authentication
- test: add SEO coverage for LLM Proxy client authentication resource
- feat(site): add client authentication resource and link from homepage
- feat(seo): add client authentication resource and repo usage examples
- docs(seo): add LLM Proxy client authentication resource to cluster report
- docs: clarify client authentication and configuration boundary in README
- docs: publish public client authentication/configuration ownership guide

## [v0.2.42] - 2026-07-24

- Merge pull request #221 from tyemirov/bugfix/B068-request-reasoning-effort
- refactor: unify reasoning_effort input handling and validation
- docs: clarify reasoning_effort field behavior and request-level overrides
- docs: clarify handling of null reasoning_effort in issue notes
- Docs: record I029 OpenAPI conformance follow-up
- Fix B068 request-level reasoning effort

## [v0.2.41] - 2026-07-23

- feat(environment): enhance local environment preparation for deterministic readiness
- Merge pull request #220 from tyemirov/gix/add-selectable-usage-dashboard-intervals-and-adopt
- Merge remote-tracking branch 'origin/gix/add-selectable-usage-dashboard-intervals-and-adopt' into gix/add-selectable-usage-dashboard-intervals-and-adopt
- fix(management): stream usage events in batches to avoid memory exhaustion
- Merge branch 'master' into gix/add-selectable-usage-dashboard-intervals-and-adopt
- Merge pull request #219 from tyemirov/improvement/I028-ga4-reporting
- test: update UI tests for client key replace button and interval styles
- style(client-key): use Material icon and update styles for replace key button
- docs(issues): record contrast and key replacement UI improvements
- test: add usage interval selection and state handling to management UI specs
- feat(ui): add interval selection controls to usage dashboard
- docs: update usage dashboard descriptions and add TAUTH_SESSION_PATH var
- chore: remove mpr-ui from devDependencies in package.json
- chore(deps): remove mpr-ui from package-lock.json
- feat(management): add usage interval selection and refined usage summary API
- chore(deps): update golang.org/x/* modules to latest versions in go.sum
- chore(deps): update golang.org/x/* dependencies to latest versions
- docs: extend provider routing plan with canonical MPR UI contract details
- feat(config): add session_path support for management tauth endpoints
- feat(cli): add support for management.session_path in config and tests
- docs: document dashboard usage intervals and mpr-ui@latest shell usage
- docs(issues): close M018, B063, F013; add M020; update triage and P005 blockers
- Add I028 LLM Proxy GA4 reporting

## [v0.2.40] - 2026-07-23

- test: add check for PROXY_PID_CAPTURE file in curl operational script
- docs(issues): document deterministic harness proxy ownership coverage fix
- test(management-ui): improve notice auto-dismiss timing with clock controls
- docs(issues): run 2026-07-23 triage, resolve B008, add B063 and B062

## [v0.2.39] - 2026-07-23

- Merge pull request #218 from tyemirov/gix/compact-provider-settings-and-client-key-rows-with
- test: add Settings race condition, enforcement, and orchestration startup tests
- fix(ui): improve concurrency, state handling for key management settings
- refactor(scripts): split local .env into per-service files in up.sh
- docs: clarify management Settings mutation serialization and retry behavior
- chore: update docker-compose.local.yml to use service-specific env files
- chore(config): add GOOGLE_CLIENT_ID to .env.local.example
- docs: clarify local management env projections and compose up readiness
- docs(issues): describe serialized Settings mutations and isolated orchestration secrets
- test: update management tests to expect autosave provider settings
- feat(ui): autosave provider and routing defaults in settings
- docs: update SEO resource generation for autosave and key masking semantics
- refactor(proxy): remove openai_responses_base profile and update GPT-5-mini handling
- docs: update management UI docs for autosave and settings persistence
- feat(config): add reasoning_effort config for gpt-5-mini model
- test(cli): update provider profile validation and test cases for retired profiles
- docs: update README for OpenAI model catalog, UI autosave, and security
- docs(issues): document provider autosave, GPT-5 mini effort, and routing-default autosave
- test: verify client key UI, provider editor, and SEO resource content refactor
- feat(ui): require provider and client key before leaving Settings
- feat(seo): add repo-evidenced onboarding, rotation, and example resource info
- docs(seo): update cluster report for client key, section titles, and copyable curl
- docs: clarify automatic client key creation and setup flow in README
- docs(ISSUES): document onboarding, settings, and provider-key UX flows
- feat: add docker-compose.local.yml for local development environment
- chore(config): add local .env and tauth config examples for dev setup
- chore: add .dockerignore to exclude sensitive and build files from images
- test: expand management UI and operational contract for local orchestration
- fix(ui): move client key create button and improve row layout responsiveness
- refactor(scripts): migrate up.sh to Docker Compose local orchestration
- docs: clarify local stack orchestration and readiness in README
- chore(makefile): decouple build step from up command
- docs(issues): document full local browser orchestration and UI alignment work
- chore(scripts): add up.sh for local proxy startup with readiness checks
- test: verify `make up` launches and checks local proxy with canonical config
- docs: document `make up` as canonical local service entrypoint in README
- feat(makefile): add 'up' target to run scripts/up.sh after build
- docs(issues): record standard `make up` local service command addition
- test: update management UI tests for new provider key field and visibility logic
- refactor(ui): redesign client key management UI and update constants
- docs(issues): record compact provider settings and client access UX changes

## [v0.2.38] - 2026-07-22

- Merge pull request #217 from tyemirov/gix/isolate-live-harness-from-unrelated-listeners-and-add
- test: verify live harness allocates ports and reaps child processes
- chore(scripts): dynamically allocate default port in test_live_providers.sh
- docs: clarify loopback port allocation and cleanup in preflight contract
- docs: clarify live test harness port allocation and cleanup behavior
- docs(ISSUES): record B049—robust harness port allocation for live-provider test

## [v0.2.37] - 2026-07-21

- test: verify client probe in coverage script uses explicit --prompt argument
- chore(scripts): set prompt for client coverage probe in check_coverage.sh
- docs(issues): document fix for coverage client probe independence from stdin EOF
- test: allow custom usage values and assert Requests card updates after refresh
- docs(issues): update with synchronized replacement proof and port note

## [v0.2.36] - 2026-07-21

- Merge pull request #216 from tyemirov/gix/add-bounded-docker-pages-readiness-checks-to-release-and
- fix(gitrelease): bound inspection timeouts and build selection logic
- docs: document CONTAINER_REGISTRY_VERIFY_ATTEMPT_TIMEOUT_SECONDS in README
- docs(ISSUES): clarify Pages artifact handling and Docker manifest timeouts
- test(management-ui): improve reasoning effort, notice, and sign-in coverage
- refactor: simplify reasoning effort controls and clean up settings grid UI
- fix(management): validate reasoning effort for specific provider/model pair
- docs: clarify managed effort validation and update UI/routing-defaults behavior
- feat(config): expand reasoning_effort efforts for GPT-5 models
- test(cli): reject stale provider-level reasoning_effort in config files
- docs: clarify reasoning_effort as route-bound and update OpenAI model options
- docs(issues): document routing effort, header notice, and auto-dismiss tasks
- feat(gitrelease): verify public marker after Pages build, not branch push
- refactor(deploy): use external script for container manifest digest resolution
- docs: clarify GitHub Pages build state and marker verification steps
- docs: clarify publish and deploy wait logic and public readiness boundaries
- docs(issues): record authoritative readiness contracts for GHCR and Pages

## [v0.2.35] - 2026-07-21

- Merge pull request #215 from tyemirov/gix/add-reasoning-effort-default-and-header-notification
- test: expand and update management UI E2E coverage for header, copy, notices
- feat: add Reasoning Effort support to routing, types, and UI styles
- feat(management): expose reasoning effort options and capability metadata
- docs: describe reasoning_effort default routing and UI contract enhancements
- feat(config): add reasoning_effort to gpt-5 and 5.x provider configs
- feat(config): add reasoning_effort support to config file and model catalog
- docs: document catalog reasoning_effort and tenant default contract
- docs(issues): add B041 header notification, B042 header brand, B043 copy icon

## [v0.2.34] - 2026-07-21

- Merge pull request #204 from tyemirov/maintenance/M001R-backlog-hygiene
- Merge pull request #214 from tyemirov/bugfix/B040-web-search-log-privacy
- fix(logging): keep web search query values out of logs
- Merge pull request #205 from tyemirov/bugfix/B036-routing-default-pairs
- Merge pull request #206 from tyemirov/bugfix/B035-notification-placement
- Merge pull request #207 from tyemirov/improvement/I025-reveal-provider-keys
- Merge pull request #208 from tyemirov/maintenance/M004R-dependency-security-audit
- Merge pull request #209 from tyemirov/bugfix/B039-path-only-request-logs
- Merge pull request #210 from tyemirov/maintenance/M014-go-security-toolchain
- Merge pull request #211 from tyemirov/maintenance/M015-qpack-security-update
- Merge pull request #212 from tyemirov/maintenance/M016-pgx-security-update
- Merge pull request #213 from tyemirov/maintenance/M017-mapstructure-security-update
- chore(deps): patch mapstructure security update
- chore(deps): patch pgx security update
- chore(deps): patch QPACK dependency
- chore(deps): patch Go toolchain security release
- fix(logging): remove query content from request logs
- chore(issues): record M004 security audit findings
- feat(management): reveal saved provider keys
- fix(ui): move workspace notices above footer
- fix(routing): enforce managed default pairs
- docs(issues): normalize backlog identifiers
- Merge pull request #203 from tyemirov/gix/add-reloadable-per-user-model-profiles-to-go-python
- fix(client): normalize all model profile reader failures before HTTP request
- test(llmproxyclient): reject model profile files with invalid UTF-8 encoding
- docs(issues): note UTF-8 profile checks and Python error handling improvements
- feat: add support for dynamic model profiles via JSON file in client config
- feat: support dynamic model profiles with atomic reload and config validation
- feat(cli): add --model-profile option and tests for dynamic provider/model selection
- docs: clarify model-profile config, runtime override, and exclusivity rules
- docs: document application-user model profile support in Go and Python clients
- chore(makefile): add LLMProxyModelProfileError to python import test
- docs(issues): capture and resolve F015 reloadable client model-profile contract

## [v0.2.33] - 2026-07-20

- Merge pull request #202 from tyemirov/gix/add-qwen-cloud-and-minimax-as-selectable-text-providers
- test: add coverage for qwencloud and minimax env keys in live config
- docs(resources): add Qwen Cloud and MiniMax routes, update provider list
- feat: add Qwen Cloud and MiniMax live provider support in scripts
- feat: add Qwen Cloud and MiniMax provider support
- docs: document Qwen Cloud Token Plan and MiniMax provider support
- feat(config): add QwenCloud and MiniMax providers to config.yml
- feat(cli/config): add QwenCloud and MiniMax provider config parsing and tests
- docs: document Qwen Cloud Token Plan and MiniMax provider support
- docs(issues): track addition of Qwen Cloud and MiniMax text providers
- Merge pull request #201 from tyemirov/gix/refresh-provider-catalogs-with-current-model-releases
- test: update DashScope model references to Qwen Plus and exclude old models
- chore(config): remove qwen3.7-max and qwen3.7-plus from qwen models list
- docs(readme): remove qwen3.7-max and qwen3.7-plus references
- docs(issues): add resolution for DashScope catalog and endpoint validity
- test: add coverage for Moonshot K3, K2.7, Zhipu GLM-5.2, and model limits
- docs: clarify Kimi K3 and GLM-5.2 routing and control behavior
- chore(config): add kimi-k3, kimi-k2.7-code, and glm-5.2 model configs
- docs: document addition of Kimi K3, Kimi code models, and GLM-5.2 with limits
- docs(issues): document addition of GLM-5.2 and Kimi K3 models to catalogs
- test: update test to use gpt-5.6 for temperature suppression scenario
- test: verify support for current model catalog across providers
- docs: clarify model catalog sync and token limits in provider routing plan
- feat(config): add latest model variants for OpenAI, Qwen, Gemini, Claude, and Grok
- docs: refresh model catalog and capability matrix in README
- docs(issues): document model catalog refresh for all supported providers
- docs(issues): add user-revealable provider keys, notification placement, usage intervals
- Merge pull request #200 from tyemirov/bugfix/B037-app-owned-orchestration-manifest
- Merge pull request #199 from tyemirov/improvement/I020-declare-tauth-tenant
- Fix B037 app-owned orchestration manifest
- improvement(I020): declare app-owned TAuth tenant

## [v0.2.32] - 2026-07-15

- Merge pull request #198 from tyemirov/gix/hydrate-dashboard-from-canonical-mpr-ui-auth-lifecycle
- test: cover MPR UI auth event, contrast ratio, and error fallback flows
- fix(ui): improve error handling for profile loading and unauthenticated state
- docs(seo): clarify legacy tenant claim and replacement conditions
- fix(management): allow legacy tenant claim to replace empty destination accounts
- docs: clarify MPR UI browser authentication boundaries and session flow
- docs: clarify browser auth flow, management claim migration, and tests in README
- docs(issues): record completed MPR UI auth, legacy migration, and contrast fixes

## [v0.2.31] - 2026-07-13

- Merge pull request #197 from tyemirov/gix/exercise-real-tauth-session-boundary-with-local-stack
- test: refactor management-auth blackbox spec for Playwright browser integration
- docs: clarify management auth blackbox test flow in README
- docs(issues): add real-stack browser sign-in scenario and resolution
- test: add Playwright config for blackbox tests
- test(blackbox): add local stack harness and frontend auth E2E test
- feat(ui): support new mpr-ui auth-change events and orchestrator readiness
- chore: add new test files to syntax check and update mpr-ui stylesheet version
- chore: add mpr-ui dependency and frontend:test:blackbox script to package.json
- chore: add mpr-ui dev dependency to package-lock.json
- test: update management page test for mpr-ui v3.11.1 bundle reference
- docs: clarify management UI session restoration and sign-out behavior
- docs: document session boundary and blackbox management auth test instructions
- chore(makefile): add management auth blackbox test target to test suite
- docs(issues): add session, sign-in, and auth black-box test resolutions
- ci: trigger test workflow on any change in tests directory

## [v0.2.30] - 2026-07-13

- Merge pull request #196 from tyemirov/gix/use-canonical-tauth-sessionvalidator-align-deployment-go
- test: add deployment contract tests for gateway integration scenarios
- test: extract gateway repo fixture setup into reusable helper
- feat(deploy): enforce gateway contract and branch state before deployment
- fix(proxy): improve management session validator error handling and test coverage
- docs: update deploy section to clarify gateway and preflight contract steps
- chore(makefile): remove unused GATEWAY_DEPLOY_TARGET variable from deploy target
- docs(ISSUES): document contract coupling and gateway deployment checks
- refactor(proxy): delegate session validation to tauth/sessionvalidator
- chore(deps): update Go module dependencies in go.sum
- chore(deps): update Go to 1.25.4 and upgrade dependencies in go.mod
- docs: document backend use of tauth sessionvalidator and rollout coordination
- docs: clarify TAuth session validation and deployment contract in README
- build: update Dockerfile to use golang:1.25-bookworm as builder image
- docs(issues): document session validation and deployment contract unification
- ci: update Go version to 1.25.4 in test workflow

## [v0.2.29] - 2026-07-12

- Merge pull request #195 from tyemirov/gix/retry-management-profile-after-mpr-ui-authenticated
- test(management-ui): verify MPR dashboard loads after authentication refresh
- refactor(ui): migrate mpr-ui shell integration to auto orchestration
- chore: update build-pages-artifact.sh for stricter artifact validation
- test(management): update required and forbidden fragments for index.html
- docs: clarify static management UI config contract and app orchestration
- feat(cli): validate and inject --site-config-url in static site renders
- docs: clarify static UI config injection and PAGES_CONFIG_URL handling in README
- build: add PAGES_CONFIG_URL to Makefile and pass to pages-artifact target
- docs(issues): record fix for management profile retry on delayed auth event

## [v0.2.28] - 2026-07-12

- chore: update release script, tests, and documentation
- Merge pull request #194 from tyemirov/gix/enforce-help-output-contract-and-heredoc-prohibition-for
- refactor(gitrelease): simplify usage/help output and prefer python3 -c in scripts
- test: broaden operational contract coverage for shell script and container
- refactor(scripts): simplify heredoc usage to builtin printf for consistency
- docs: resolve B023 and B024 in issues log with implemented validation details
- Merge pull request #193 from tyemirov/gix/add-loopaware-traffic-pixel-to-all-site-and-resource
- test: validate .nojekyll and marker contract for Pages artifact deploys
- test(e2e): update management-ui tests for open attribute and asset route mocking
- feat(site): add analytics pixel to all index/resource pages
- feat(seo): inject Loopaware analytics pixel into generated resources
- docs: update SEO resource cluster report date to 2026-07-11
- docs(issues): document Pages marker preservation and LoopAware pixel addition
- Merge pull request #192 from tyemirov/gix/accurately-track-upstream-rate-limit-wait-durations-and
- test: validate Pages deploy logic for pushInsteadOf and remote mutation
- docs(issues): document Pages deployment push URL validation and enforcement
- refactor(gitrelease): extract and improve Pages artifact validation logic
- test: add operational and integration coverage for release tag and preflight logic
- docs: clarify role of upstream_rate_limits in reliability resources
- chore(scripts): validate release tag and require python3 in deploy.sh
- fix(proxy): improve rate limit wait time accounting in limited_http.doer
- chore(makefile): add --remote flag to publish-release target
- docs(issues): clarify upstream rate limit enforcement after worker acquisition
- Merge pull request #188 from tyemirov/gix/add-meta-model-api-support-and-upstream-http-rate
- Merge remote-tracking branch 'origin/master' into gix/add-meta-model-api-support-and-upstream-http-rate
- feat(release): add immutable release toolchain and black-box tests
- test: add operational contract and rate limit integration test coverage
- docs: update resource metadata dates and sitemap for July 9, 2026
- chore: improve release, deployment, and live provider test automation
- feat: add support for legacy tenant migration in management mode
- docs: document static-tenant validation, release implementation, migration flow
- refactor(config): remove old tenant and provider api_key config, enable legacy token migration
- test: add legacy_token_migration config to managementConfiguration struct
- docs: update README for stateless management migration and live test harness
- build(makefile): update targets and variables for new release tooling
- docs(issues): record Meta, upstream-rate, release regression fixes and token migration
- ci: trigger tests on changes in tools/gitrelease directory
- Merge pull request #191 from tyemirov/issues-md-1783632219288
- Update ISSUES.md
- Merge pull request #190 from tyemirov/issues-md-1783632144494
- Update ISSUES.md
- Merge pull request #189 from tyemirov/issues-md-1783632087239
- Update ISSUES.md
- test: add e2e and integration tests for Meta provider and upstream rate limits
- docs(resources): add Meta Muse Spark reference to provider lists and usage samples
- refactor(scripts): unify Pages release pipeline and update for Meta Muse
- feat(proxy): add support for Meta provider and configurable upstream rate limits
- docs: document Meta support and upstream rate limit configuration
- feat(config): add Meta provider and MODEL_API_KEY support in config files
- feat(cli): support and test Meta provider and upstream rate limit config
- docs: add Meta Muse Spark support and upstream rate limit docs
- chore(makefile): refactor release and publish targets for new artifact workflow
- docs(issues): document upstream HTTP rate limiting and Meta provider support
- ci: remove GitHub Actions release workflow

## [v0.2.27] - 2026-07-06

### Changes
- Merge pull request #187 from tyemirov/gix/add-45-repo-grounded-seo-resource-pages-hub-sitemap-and
- docs: add SEO resource cluster report for LLM Proxy use-case planning
- test(e2e): add SEO crawlability, sitemap, robots checks for resource pages
- feat(site): add public resources hub with repo-grounded implementation guides
- chore(scripts): add generate_seo_resources script for SEO resource generation
- docs: track SEO resource cluster and social campaign deliverables in ISSUES.md

## [v0.2.26] - 2026-07-03

### Changes
- Merge pull request #186 from tyemirov/gix/ensure-settings-modal-layers-above-mpr-header-footer
- test: add assertions for notice layer and z-index in settings modal overlay
- fix(ui): lower z-index of notice overlay to 2100
- docs: clarify notice and modal overlay stacking in Settings resolution
- test: verify settings modal overlays MPR header/footer with correct stacking
- fix(ui): update z-index for settings overlay and notices for better stacking
- docs(issues): mark settings modal layout as complete and add resolution details
- chore(gitignore): ignore Playwright output directory
- Merge pull request #185 from tyemirov/gix/fold-settings-request-examples-as-a-single-usage-segment
- Merge remote-tracking branch 'origin/master' into gix/fold-settings-request-examples-as-a-single-usage-segment
- test: expand request examples section in settings before asserting visibility
- feat(ui): add collapsible usage examples section to management UI
- chore(deploy): remove obsolete Ansible resources definition
- feat(ui): fold Settings request examples into collapsible usage segment
- Merge pull request #184 from tyemirov/issues-md-1783111819653
- Update ISSUES.md
- Update ISSUES.md
- Update ISSUES.md

## [v0.2.25] - 2026-06-30

### Changes
- feat: update key management UI and provider routing documentation

## [v0.2.24] - 2026-06-30

### Changes
- Merge pull request #183 from tyemirov/gix/store-per-provider-text-model-and-system-prompt-in
- test: add management UI tests for settings request examples and secret generation
- feat(ui): add provider model and system prompt editing to settings panel
- feat(management): support tenant text model and system prompt per provider
- docs: update provider key record/storage contract for model and system prompt
- docs: clarify provider key UI, text model, and system prompt management
- feat: enable per-provider model and prompt settings in management UI

## [v0.2.23] - 2026-06-30

### Changes
- Merge pull request #182 from tyemirov/gix/make-management-admin-config-plural-and-env-backed
- test: update management UI E2E to assert config url is not exposed
- refactor(frontend): simplify config URL detection and remove placeholder attribute
- chore(scripts): add publish_pages.sh for static GitHub Pages publishing
- refactor: remove unused ManagementConfigUIURL function
- docs: clarify GitHub Pages deployment and artifacts in management UI section
- refactor(cli): decouple static site render from backend config, update tests
- docs: clarify GitHub Pages branch setup, publishing, and runtime config
- build(makefile): add publish-pages target and support for pages env vars
- docs(issues): record B015 Pages deployment exit from Actions, backend-owned config
- ci: remove GitHub Pages workflow and references from test workflow
- docs: clarify admin email env placeholder in management config section
- feat(config): add .env.sample and allow multiple admin emails via env variable
- test(cli): add support for multiple management admin emails in config
- docs: update admin_emails config usage and environment placeholder guidance
- docs(issues): document fix for plural and deployable management admin config

## [v0.2.22] - 2026-06-30

### Changes
- test: improve coverage and assertions in client main_test.go
- Merge pull request #180 from tyemirov/feature/F007-dashboard-settings-modal
- Merge branch 'master' into feature/F007-dashboard-settings-modal
- Merge pull request #181 from tyemirov/issues-md-1782774534841
- Apply ISSUES.md execution changes
- Update ISSUES.md
- test: verify usage refresh clears stale metrics on summary reload failure
- fix(key-management): reset usage summary on fetch error
- fix(proxy): record usage validation failures and add missing usage indexes
- docs(issues): document usage dashboard validation and index fixes in B012
- test: add admin users dashboard and asset route coverage to management UI
- feat: add admin dashboard view with managed user usage and UI polish
- feat(management): add admin user listing and encrypted provider key support
- docs: document admin_emails and provider_key_encryption_key requirements
- feat(config): add admin_emails and provider_key_encryption_key to management config
- feat(cli): add provider_key_encryption_key to management config
- docs: document admin_emails and provider_key_encryption_key config fields
- docs(issues): record B011 usage fixes, I015 icon, I016 key encryption, F009 admin UI
- ci: add admin email and provider key encryption to Pages workflow env
- test(e2e): add management UI end-to-end tests for dashboard and settings modal
- feat(scripts): add frontend JavaScript syntax check script
- chore: add Playwright config for end-to-end tests
- chore: add package.json with frontend lint and test scripts
- chore: add package-lock.json to lock dependencies versions
- feat(ui): add usage dashboard and settings menu integration
- feat(management): add usage summary API and usage event recording
- docs: add usage-focused details for authenticated management landing view
- docs: update management mode usage dashboard and API details
- build: add frontend lint and test targets to Makefile
- feat(management): add usage dashboard and Settings modal in avatar menu
- chore: update .gitignore to exclude node_modules and test artifacts
- ci: add Node.js and Playwright setup to test workflow

## [v0.2.21] - 2026-06-29

### Changes
- Merge pull request #179 from tyemirov/gix/align-management-header-avatar-to-right-edge-in-llm
- style: align header actions to the right in llm-proxy UI
- docs: document header avatar alignment to right edge in static site CSS

## [v0.2.20] - 2026-06-29

### Changes
- docs: update GitHub Pages workflow and documentation files

## [v0.2.19] - 2026-06-28

### Changes
- Merge pull request #178 from tyemirov/gix/add-self-service-tenant-management-ui-and-db-migration
- fix: set Content-Type header only for non-GET requests in backendClient.js
- feat(management): add mutation middleware to enforce CORS and JSON content type
- fix: reject invalid origins and content types in management API mutations
- fix(ui): remove unused noDictationDefault copy and option element
- validate tenant defaults separately for runtime and catalog management modes
- docs: add detailed management mode issues and resolutions in .mprlab/ISSUES.md
- feat: integrate MPR UI shell with dynamic YAML config loading
- feat(management): add UI config YAML endpoint and expand management settings
- docs: update management UI and API hosting details in provider-routing-plan.md
- chore: add new management server config options to config.yml
- feat(cli): add management UI config and site rendering command
- docs: update management UI config and GitHub Pages deployment instructions
- chore: move management frontend to GitHub Pages with API-served config
- chore: update .gitignore to exclude new config and site files
- ci: enhance GitHub Pages workflow to build site from CLI
- docs: add detailed recurring maintenance issues to ISSUES.md
- fix: update Google client ID in UI config for authentication integration
- chore: replace gorm.io/driver/sqlite with github.com/glebarez/sqlite in proxy packages
- chore: update dependencies and replace go-sqlite3 with glebarez/go-sqlite
- chore: replace mattn/go-sqlite3 with glebarez/sqlite and update deps
- docs: clarify management mode SQLite driver and config environment requirements
- fix(ansible): update llm-proxy resource names and hosts to llm-proxy-api
- chore: parameterize management config with environment variables
- test: enhance root command test for management environment config
- docs: update README with environment variable placeholders and deployment notes
- fix: update default gateway deploy target in Makefile to backend
- docs: add forward-only contract discipline to AGENTS.md
- chore: remove AGENTS.md, update AGENTS.GO.md and POLICY.md for DB and libs
- feat(site): add key management UI and backend client integration
- add Ansible resource definitions for llm-proxy deployment
- fix: update default deploy target and env var handling in deploy and release scripts
- fix: increase default client timeout from 260s to 390s
- chore: increase default timeout from 260s to 390s in llm-proxy-client
- feat(management): add authenticated management API and configuration support
- chore: update go.sum with new dependencies and module versions
- chore: add JWT and GORM dependencies to go.mod for auth and DB support
- docs: document management mode config, validation, and UI deployment details
- config: increase request timeout and add management API config section
- feat: add management API config support with validation and tests
- docs: add detailed self-service management UI and split-origin setup instructions
- chore: enforce GORM-only DB access and update data driver in backend guidance
- chore: ignore SQLite database files in configs directory
- ci: add GitHub Actions workflow to deploy GitHub Pages

## [v0.2.18] - 2026-06-10

### Changes
- Merge pull request #177 from tyemirov/gix/update-default-gateway-deploy-target-to-deploy-llm-proxy
- fix(deploy): update default gateway target to deploy-llm-proxy
- docs: correct default deploy target to deploy-llm-proxy in README
- fix Makefile default deploy target to deploy-llm-proxy
- docs: update ISSUE.md with live retry and gateway timeout analysis

## [v0.2.17] - 2026-06-09

### Changes
- Merge pull request #175 from tyemirov/gix/support-resumable-openai-background-responses-with
- test: verify timeout releases queue slot before worker acquisition in coverage provider
- docs: add issue B005 describing PR merge CI limiter coverage gap and fix
- fix: clarify model label in live provider smoke test logs
- refactor: migrate client to llm-proxy v2 messages-only JSON POST API
- refactor: remove legacy JSON POST support and enforce v2 messages-only API
- refactor(llm-proxy-client): switch to v2 JSON POST request format
- refactor(openai): unify response handling with snapshot abstraction
- docs: clarify provider default model and bundled client POST /v2 usage
- test(cli): add case for blank gemini text default model validation error
- docs: update README to reflect v2-only client API changes
- fix: correct import names in python-root-import-test Makefile target
- docs: update issue tracker with OpenAI polling fix and default model handling
- test: add integration test for concurrency and queue behavior
- feat(proxy): add concurrency-limited HTTP client for upstream requests
- docs: clarify server.workers and server.queue_size limits in routing plan
- docs: clarify server.workers and server.queue_size concurrency limits
- docs: add detailed issue I010 on decoupling OpenAI polling from worker occupancy
- Merge branch 'master' into gix/support-resumable-openai-background-responses-with
- Merge pull request #176 from tyemirov/issues-md-1781049635220
- Update ISSUES.md
- Update ISSUES.md
- test: remove UpstreamPollTimeoutSeconds and simplify semantic review tests
- refactor: remove background response resume logic and lower default timeout
- refactor: remove background response resume logic and related tests
- chore: reduce default timeout from 600s to 260s in llm-proxy-client
- refactor: remove deprecated upstream poll timeout feature and related code
- docs: clarify OpenAI Responses polling and timeout behavior in provider routing plan
- chore: increase server request timeout from 180s to 240s
- refactor: remove UpstreamPollTimeoutSeconds from server config
- docs: clarify REST contract and update request timeout in README
- fix: remove manual timeout tuning for OpenAI background semantic-review calls
- test: add integration tests for background semantic review responses
- feat(client): add support for resumable OpenAI background responses
- feat: add support for resuming OpenAI background responses on 504 Gateway Timeout
- chore: increase default timeout from 120s to 600s in llm-proxy-client
- feat(proxy): add resume endpoint for polling incomplete OpenAI responses
- docs: document OpenAI Responses background polling and resumable 504 errors
- docs: document resumable OpenAI background response 504 handling
- fix: enable resumable OpenAI background responses to avoid manual timeout tuning
- Merge pull request #174 from tyemirov/gix/make-static-provider-config-explicit-and-add-dynamic
- docs: clarify config loader behavior for missing provider api_key placeholders
- fix(config): error on missing config placeholders except optional API keys
- docs: clarify handling of missing provider API key placeholders
- docs: add detailed issue B002 on long semantic-review POST transport failures
- test: unify integration test router setup with integrationConfiguration helper
- test_live_providers.sh: allow empty model override and improve logging
- test: unify tests to use explicit provider model catalogs
- docs: clarify config validation and provider API key requirements
- fix: revert default Gemini model to gemini-2.5-flash in config.yml
- fix: enforce API key validation for tenant default providers with aliases
- docs: update README to reflect Gemini default model change and API key handling
- docs: update ISSUES.md with provider config improvements and API key rules
- chore: add comprehensive default configuration file with providers and models
- test: remove deprecated adaptive tools tests and add web_search capability rejection test
- test: unify live provider smoke tests into a single script
- feat: add provider model catalog and enhance config with OpenAI URLs
- docs: update provider routing plan with multi-provider model catalog config
- feat(config): add comprehensive provider config validation and model catalogs
- docs: update README with detailed provider model catalog schema and defaults
- build: add test-live-providers target to Makefile
- chore: update ISSUES.md with completed provider config and live test improvements
- Runbook consolidated

## [v0.2.16] - 2026-06-08

### Changes
- Merge pull request #173 from tyemirov/gix/add-canonical-post-v2-messages-only-chat-endpoint-and
- docs: update ISSUES.md with recent bugfixes, improvements, and features
- feat: add Anthropic provider support with message-based API client
- docs: update provider routing plan with Anthropic and Grok details
- feat(cli): add Anthropic and Grok providers to config and tests
- docs: add Anthropic and Grok provider support details to README
- docs: add detailed feature spec for self-service API key and tenant UI
- feat: add v2 messages-only API support with ClientMessage and validation
- feat: add v2 messages API support with ordered chat messages
- feat: add /v2 messages-only API with explicit ordering and OpenRouter support
- feat(proxy): add structured chat message handling with validation and ordering
- docs: update provider routing plan for multi-provider and message ordering
- docs: update README with canonical POST /v2 chat messages endpoint
- test: add ClientMessagesRequest to python-root-import-test check

## [v0.2.15] - 2026-06-06

### Changes
- Merge pull request #172 from tyemirov/gix/replace-global-defaults-with-per-tenant-secrets-and
- docs: clarify model default selection between tenant and provider in README
- test: update tests to use Tenants config instead of ServiceSecret
- fix: update test configs to use tenants structure for coverage and live tests
- feat: add tenant-authenticated defaults with per-tenant secrets and settings
- refactor: replace service secret with multi-tenant configuration support
- docs: update provider routing plan for tenant-based defaults and validation
- refactor(cli): replace global defaults with per-tenant configuration
- docs: update README to use tenant secrets and tenant-based defaults

## [v0.2.14] - 2026-06-06

### Changes
- chore: remove stale Python bytecode files from repository

## [v0.2.13] - 2026-06-06

### Changes
- Merge pull request #171 from tyemirov/gix/refactor-slow-release-gate-tests-for-deterministic
- test: improve integration tests for queue, long requests, and retries
- scripts: add coverage probe timeout and reduce CI default timeouts to 350s
- docs: update ISSUES.md with refactor plan for slow release-gate tests
- test: improve timeout handling and error mapping in proxy tests and utils
- docs: update default timeout for release lifecycle commands to 350s
- Merge pull request #170 from tyemirov/gix/extend-release-lifecycle-scripts-with-configurable-make
- chore: add pyproject.toml for llm-proxy-client packaging
- ci(scripts): add configurable CI timeout with validation for deploy, publish, release
- ci: extend and unify local CI timeout in release, publish, deploy scripts
- docs: update README with Python test, lint, and release timeout info
- test: add python-root-import-test to verify root imports in python-test
- chore: update .gitignore to exclude Python cache and egg-info files
- Merge pull request #169 from tyemirov/gix/add-importable-python-llm-proxy-client-package
- handle TimeoutError as LLMProxyTransportError in client requests
- docs: update resolution note to include timeout coverage improvement
- ci: add Python setup and uv install to GitHub Actions test workflow
- feat: add Python client for llm-proxy JSON POST text requests
- feat: add importable Python llm-proxy client package with dataclasses and tests
- docs: add Python client package usage and local development instructions
- build: add Python lint and test targets to Makefile
- chore: ignore Python environment and cache directories in .gitignore
- Merge pull request #168 from tyemirov/gix/add-installable-llm-proxy-client-command-and-reusable-go
- feat: add llmproxyclient package with HTTP JSON POST client
- feat: add llm-proxy-client command to send JSON POST prompt requests
- fix: update import paths from temirov to tyemirov in test files
- build: add client coverage to check_coverage.sh script
- feat: add installable llm-proxy-client command and reusable Go client library
- fix: update import paths from temirov to tyemirov across codebase
- chore: update module path to github.com/tyemirov/llm-proxy
- fix: update import paths from temirov to tyemirov in CLI package
- docs: add usage instructions for installable llm-proxy-client prompt client

## [v0.2.12] - 2026-06-05

### Changes
- Merge pull request #167 from tyemirov/gix/switch-to-yaml-config-file-for-service-configuration
- test: update expected error messages in integration2_test.go
- test: improve coverage checks and live Gemini test config handling
- chore: complete config.yml as sole service configuration source
- refactor(config): add validated flag and unify configuration validation
- docs: update provider routing plan with detailed config.yml schema
- refactor: replace CLI config helpers with unified YAML config file loader
- docs: update README to use YAML config file for service configuration

## [v0.2.11] - 2026-06-04

### Changes
- Merge pull request #166 from tyemirov/gix/exclude-thought-parts-and-enforce-finishreason-in
- test: add default OpenAI API key and dictation provider in Gemini live test script
- docs: clarify live Gemini test setup with placeholder OpenAI key
- add script to test live Gemini generateContent API with llm-proxy
- fix: stop sending Gemini response-only `thought` fields in requests
- fix(gemini): update request/response structs and omit 'thought' in requests
- docs: add make target for live Gemini testing in README.md
- build: add test-live-gemini target to Makefile
- fix(gemini): return only final answer text and error on partial output

## [v0.2.10] - 2026-06-03

### Changes
- Merge pull request #165 from tyemirov/gix/enforce-provider-specific-max-tokens-limits-for-gemini
- docs: add detailed ISSUES.md backlog with Gemini POST response bug B001 analysis
- feat(gemini): enforce finishReason validation and filter internal thoughts
- docs: document max_tokens validation and Gemini token ceiling limit
- docs: document Gemini max_tokens limit and 400 Bad Request behavior

## [v0.2.9] - 2026-06-03

### Changes
- Merge pull request #164 from tyemirov/gix/remove-global-max-output-tokens-config-and-add-per
- test: update semantic review test and remove unused token config
- docs: update issues.md with max_tokens config removal and request-level usage
- feat(proxy): support max_tokens query and JSON param mapping to max_output_tokens
- docs: document optional max_tokens parameter in provider routing plan
- remove max_output_tokens config flag and environment binding from CLI root command
- docs: document per-request max_tokens output length cap

## [v0.2.8] - 2026-06-03

### Changes
- Merge pull request #163 from tyemirov/gix/add-gemini-provider-support-with-native-generatecontent
- docs: add Gemini native text provider feature to issues.md
- feat: add Gemini provider support for text generation
- docs: add Gemini provider to routing plan and configuration
- feat(cli): add Gemini API key and base URL configuration flags
- docs: add Gemini provider details and usage examples to README

## [v0.2.7] - 2026-06-03

### Changes
- feat: add normalized token usage headers and JSON usage field

## [v0.2.6] - 2026-06-03

### Changes
- test: update coverage_edges_test.go and ISSUES.md for accuracy
- Merge pull request #162 from tyemirov/sync/llm-proxy/internal
- test: add integration test for gateway context timeout canceling upstream request
- fix: cancel upstream text generation on downstream request timeout
- fix: propagate context for OpenAI requests and improve poll timeout handling
- Merge pull request #161 from tyemirov/sync/llm-proxy/readme
- docs: document request timeout knobs for gateway alignment
- docs: add request_timeout and upstream_poll_timeout to README variables table

## [v0.2.5] - 2026-05-25

### Changes
- Merge pull request #160 from tyemirov/bugfix/B405-large-semantic-review-budget
- Fix B405 large semantic review budget

## [v0.2.4] - 2026-05-24

### Changes
- fix proxy constants and improve test coverage for router and openai modules

## [v0.2.3] - 2026-05-24

### Changes
- test: add extensive coverage tests for proxy request handling and formats

## [v0.2.2] - 2026-05-24

### Changes
- Merge pull request #159 from tyemirov/codex/multi-provider-default-provider-and-env-renames
- fix repository gitignore defaults
- fix multi-provider review follow-ups
- add multi-provider default and env var updates
- Merge pull request #157 from tyemirov/maintenance/issues-md-init/master
- Merge pull request #158 from tyemirov/improvement/B001-llm-proxy-model-aliases-json-body
- Standardize Makefile automation targets
- Improve model support and JSON chat request handling
- Future development
- Future development
- chore: seed planning templates
- chore: seed planning templates
- ci: validate changelog before building release image

## [v0.2.1] - 2026-02-22 

### Bug Fixes 🐛                                                                                                                                      - Fill up for the missed puch of CHANGELOG fore v0.2.0

## [v0.2.0] - 2026-02-22 

### Features ✨
- Add authenticated `/dictate` POST endpoint for audio transcription with model override support
- Support multipart form-data audio upload with size limits and shared-secret authentication

### Improvements ⚙️
- Enhance README with `/dictate` endpoint documentation and usage examples
- Add new configuration options for dictation model default and max audio input size
- Extend CLI flags and environment variables for dictation endpoint settings
- Introduce implementation plan document for the dictation endpoint

### Bug Fixes 🐛
- _No changes._

### Testing 🧪
- Add comprehensive unit and integration tests for `/dictate` handler, including validation and upstream error handling
- Verify reasoning fields and model compatibility for GPT-5 web search testing

### Docs 📚
- Document GPT-5 web search support and new dictation endpoint in README
- Add implementation planning document outlining `/dictate` endpoint design and test plan

## [v0.1.0] - 2025-09-06

### Added
- HTTP service that forwards prompts to OpenAI's Responses API.
- Per-request model selection, regular prompt handling, and optional web search.
- Responses available as plain text, JSON, XML, or CSV.

### Limitations
- Supports only OpenAI models; no other providers currently.
