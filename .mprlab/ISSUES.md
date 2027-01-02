# ISSUES

[repo:Dictator]: https://github.com/tyemirov/dictator
[repo:MediaOps]: https://github.com/MarcoPoloResearchLab/MediaOps

Entries record newly discovered requests or changes.

Read @AGENTS.md (Workflow section), @POLICY.md, and relevant stack guides before implementing changes.

For cross-repository dependencies, read [Dependency References](DEPENDENCY-REFERENCES.md).

Format: `- [ ] [B042] (P1) {I007} Title`

- `[ ]` open, `[-]` taken, `[!]` blocked, `[x]` closed.
- Blocked issues (`[!]`) must include a `Blocked:` line in the body.

Issue work tracks the development SDLC. Development completion requires the
specified repository changes and repository validation.

Use the [repository CI requirements](POLICY.md#repository-ci-requirements)
to select checks for every issue, including older entries that specify full CI.

Production state is outside development completion. An issue can include
production state only when its goal explicitly specifies an activation issue
or production acceptance. Keep repository validation separate from production
acceptance. An activation issue depends only on unresolved development work.

Resolved history is in `.mprlab/ISSUES-ARCHIVE.md`. The archive contains the
initial `v0.2.43` index and complete entries from later archive passes.

Current dependencies name unresolved prerequisites only. Archived issue bodies
retain satisfied historical dependencies.

Migration scope (2026-09-23):
LLM Proxy owns all media-provider API access. MediaOps provides one API and processing service.
TelePrompter is the separate timeline and prompt website. Frame Picker and other retained interfaces stay in MediaOps.
Umbrellas coordinate executable dependencies. Complete dependency issues before closing their umbrella.
The media migration sequence starts with I274.
MediaOps I093 owns its backend, I094 owns TelePrompter, and I092 owns final acceptance.

Provider priority (2026-11-13):
The user selected Alibaba Model Studio access as the first provider priority.
Use the cost order and issue review in `docs/backend-execution-plan.md`.
The F064 inventory and initial connection milestone passed local and live smoke acceptance.
The user subsequently selected Qwen 3.8 and Qwen 4 as the production targets.
Prioritize F095 Flash tenant acceptance and F094 production access. F093 is deferred.
Keep I038, I226, and F095 live qualification separate from regional implementation.

## BugFixes

- [!] [B430] (P0) Settle prepaid Vertex requests that omit zero token counts.
  Every ordinary prepaid request to the four `vertex-project` offerings succeeds but never settles. The maximum charge stays held until an operator records a financial resolution.
  Evidence (2026-12-22 audit): Vertex omits `cachedContentTokenCount` and `toolUsePromptTokenCount` when they are zero. The retained live responses in `docs/evidence/vertex-gemini-2026-09-07.json` and `docs/evidence/gemini-vertex-capacity-2026-09-08-session-2.json` show this shape. The meter records the absent counts as `not_reported`, and the rating returns `unresolved` for `tool_input_tokens` and `cache_read_tokens`. An absent `thoughtsTokenCount` also leaves `output_tokens` unresolved.
  With this response shape, `TestHostedRuntimeTextCatalogFinancialAcceptance` settles 292 of 324 catalog requests and then times out. The current fixture sends explicit zero counts, so the test passes.
  At the current prices, one short request without an output limit holds USD 1.29 to USD 2.58. The funding amount is USD 5.
  Requirements:
  - Define, for each provider protocol, which absent counts mean zero. Record the provider documentation or live evidence for each rule.
  - Keep contradictory and malformed counts unresolved.
  Validation:
  - The catalog acceptance test uses the recorded live response shape of each packaged protocol.
  - A live request to each Vertex offering settles its charge and releases the unused reservation.
  Blocked: The validation needs one paid live request to each Vertex offering. The operator must approve the calls.
  Progress (2026-12-22): The code is complete. The Vertex meter records zero for an omitted output, cached input, reasoning, or tool input count when `totalTokenCount` equals the sum of the reported counts. Other absent counts stay unknown. `docs/hosted-billing.md` defines the rules and names their provider sources. The catalog acceptance test and the meter tests use the omitted-count shape. They failed before the change and pass after it.

- [!] [B431] (P0) Settle prepaid Kimi requests that omit the cached token count.
  The [Kimi API guide](https://platform.kimi.ai/docs/api/chat) shows a completed `kimi-k3.1-pro` response whose `prompt_tokens_details` contains only `cache_write_tokens`. The meter requires `cached_tokens`, so this shape produces `usage_unresolved` and holds the maximum charge.
  Evidence (2026-12-22 audit): A rating test with the documented fields returns `unresolved` for `cache_read_tokens` on both Moonshot offerings. No live usage record confirms the shape yet. One short request without an output limit holds USD 1.72 for `kimi-k3.1-pro` and USD 3.44 for `kimi-k3.1-pro-highspeed`.
  Requirements:
  - Confirm the live response shape for a request without a cache read.
  - Apply the rule that B430 defines for absent counts.
  - Check the same field in live `zai` and `meta` responses. Their offerings also need `cached_tokens`.
  Validation:
  - Rating tests use the recorded live response shape for each provider.
  Blocked: The validation needs recorded live responses from Moonshot, Z.AI, and Meta. The operator must approve the paid calls.
  Progress (2026-12-22): The code is complete. The Chat Completions meter records zero cached input when the count is absent and the input count is known. It also reads the top-level `usage.cached_tokens` field of Kimi and rejects two different values. The documented Kimi shape failed before the change and settles after it. Kimi also reports `cache_write_tokens`, and the catalog has no Kimi cache-write rate. B439 covers this gap only for OpenAI.

- [x] [B432] (P0) Release prepaid funds when a request never reached the provider.
  `hostedTextExecution` marks an attempt as dispatched before the request enters the upstream queue. A full queue or a deadline in the queue returns `errUpstreamNotDispatched`, but the journal records the attempt as uncertain. The maximum charge stays held until an operator acts.
  Evidence (2026-12-22 audit): With one active and one queued slot, the refused request received `503` and the queued request received `504`. The provider received one call in total. Both failed requests kept their reservation in `reconciliation_required`.
  Requirements:
  - Record provider dispatch after queue admission, or close an attempt that has `errUpstreamNotDispatched` as not dispatched.
  - Release the complete reservation, and permit a new request with a new idempotency key.
  Validation:
  - HTTP tests cover a full queue and a deadline in the queue. Both return the complete balance without operator action.
  Resolution (2026-12-22): The journal records the dispatch when a request leaves the upstream queue. A full queue or a deadline in the queue keeps a prepared attempt, and the complete reservation returns without operator action.
  Validation: HTTP tests cover a full queue and a deadline in the queue. They failed before the change and pass after it.

- [x] [B433] (P0) Keep LLM Proxy running when one background money operation fails.
  Funds and payment reconciliation run every second in the same process group as the HTTP servers. The first returned error stops the complete service for every customer. Startup runs the same work before it listens, so a permanent error produces a restart loop. A restart also interrupts active prepaid requests and holds their funds.
  Evidence (2026-12-22 audit):
  - Under 16 parallel prepaid callers on a busy workstation, the service stopped in one of two runs with `lock usage delivery ...: database is locked (5) (SQLITE_BUSY)`.
  - An injected write failure for one payment event stopped the server. The valid payment of a second customer was not credited in five passes.
  The current tests assert that a financial failure stops HTTP, so the fix changes a documented decision.
  Requirements:
  - Isolate a failure to its own request, order, or event. Continue with the remaining work.
  - Retry a transient database error. Retain and report a permanent error.
  - Define which failures must stop new prepaid admission, and keep other traffic available.
  Validation:
  - Tests cover a locked database, one permanent bad record, and startup with a permanent bad record.
  Resolution (2026-12-22): Each quote, usage delivery, reservation, interrupted execution, checkout, and payment event fails alone and keeps its state for the next pass. A payment event with a technical failure waits 30 seconds. HTTP starts before the first pass and stays available. Checkout delivery and payment credits run separately, so a slow processor call for one checkout delays no credit. Admission fails only when its own financial transaction fails, and a busy database returns `503`. Each pass logs `financial reconciliation failed` at most once per minute. The new signals `unresolved_payment_events` and `unresolved_checkouts` report payment work that needs an operator.
  Validation: Tests cover a locked database, one permanent bad record beside valid records, startup with a permanent bad record, HTTP during the first pass, one unreadable record, a failed payment event beside a valid payment, and a checkout that waits for the processor. In two 20-second load runs with 16 parallel callers, the service stayed available. B434 owns the remaining busy-database request failures.

- [x] [B434] (P1) Keep prepaid funds correct when the database is busy after a provider response.
  With 16 parallel prepaid callers, SQLite returned `database is locked (5) (SQLITE_BUSY)` after its five-second wait. In one 20-second run, 763 requests succeeded, 14 failed, and 4 of these had already reached the provider and kept their maximum charge in `reconciliation_required`. No request failed with 4 callers. The workstation carried other load, so production limits need their own measurement.
  Requirements:
  - Find which transactions hold or starve the SQLite writer.
  - Retry the usage observation of a completed provider response before the request becomes uncertain.
  Progress (2026-12-22): After B432, B433, and I355, two 20-second runs with 16 callers completed 554 and 459 requests. They failed 29 and 25 requests with `502` or `503`. The service stayed available, and no reservation needed an operator. Four reservations in the second run were still held three seconds after the load. The platform absorbs the provider cost of a request that fails after dispatch.
  Validation:
  - A load test at the configured tenant capacity completes without a locked-database failure or a held reservation.
  Resolution (2026-12-22): Response publication synchronized files while it held the SQLite writer, for 67% to 79% of the run. SQLite also does not serve waiting writers in order, so some requests waited for the complete five seconds. A queue below GORM now runs the transactions of one process in arrival order. Publication synchronizes files outside the writer and records the receipt after the directory sync. The service repeats provider usage records while another process holds the writer.
  Evidence: On the same workstation, 10-second runs with 16 and 64 callers completed all 416 and 449 requests without a locked-database error. Settlement fell behind at this saturation, and all reservations settled within two seconds after the load. With a one-second provider delay, 24 and 48 callers completed all 205 and 303 requests. A maintained test runs 48 parallel callers and requires zero failures and zero held reservations. Production limits need their own measurement.

- [ ] [B435] (P1) Prevent one customer from filling the queue of a provider.
  The tenant and account limits (24 active, 48 admitted) are at least as large as each complete provider origin. OpenAI has 24 active and 24 queued slots. Anthropic has 4 active and 24 queued slots. One project can occupy an origin, also with its own provider API key. Other customers then receive `503`. With B432, their prepaid funds also stay held.
  Evidence (2026-12-22 audit): With the production limits, the scheduler admitted 28 Anthropic and 48 OpenAI requests for one tenant and refused a second tenant. All prepaid customers also share one account limit for each platform connection.
  Requirements:
  - Reserve capacity in each origin for other tenants.
  - Separate the capacity of customer-owned provider connections from prepaid provider access.
  Validation:
  - Scheduler and HTTP tests show that a second tenant completes a request while the first tenant submits its maximum load.

- [ ] [B436] (P1) Prevent stalled uploads from blocking the request memory budget.
  The request memory guard charges ten times the declared `Content-Length` before it reads the body. The HTTP server has no read timeout, and the budget has no tenant share. Four stalled connections from one account use the complete 1 GiB budget. `/v2`, `/mcp`, Anthropic Messages, and financial quotes then return `503` for every customer.
  Evidence (2026-12-22 audit): Three requests that declared 32 MiB and one that declared 6,710,886 bytes each sent one byte. A second account received `request_memory_capacity_exceeded` on four attempts in 12 seconds. The production ingress was not tested.
  Requirements:
  - Limit the time to receive a request body, separately from the work deadline.
  - Limit the budget share of one account.
  Validation:
  - HTTP tests show that a second account completes `/v2` requests during stalled uploads.

- [ ] [B437] (P1) Limit the stored assets of each account.
  `POST /model/v1/assets` has no count or byte limit for a project, an account, or the service. One file can have 2 GB, and retention is 48 hours. Assets and the financial database share the `/data` volume. A full volume stops admissions, settlement, and payment webhooks for every customer.
  Evidence (2026-12-22 audit): An account without funds stored 150 of 150 uploads (600 MiB).
  Requirements:
  - Set byte and count limits for each account, and a free-space reserve for the financial database.
  - Remove the metadata files of deleted assets.
  Validation:
  - HTTP tests cover each limit, deletion, and expiry.

- [ ] [B438] (P1) Charge Qwen cached input at the provider cached rate.
  Alibaba applies implicit caching automatically and charges cached input at a lower rate. The DashScope prices have no cached rate, so customers pay the full input rate for cached tokens. This exceeds the approved price of 1.30 times the provider price.
  Evidence (2026-12-22 audit): For 100,000 input tokens with 90,000 cached tokens, `qwen3.7-max` charges USD 0.3250 instead of USD 0.0910, `qwen3.8-flash` USD 0.0195 instead of USD 0.0038, and `qwen3.8-27b` USD 0.0650 instead of USD 0.0182. The official cached rates are USD 0.50, USD 0.016, and USD 0.10 for each million tokens. The Alibaba console has the `qwen4-max` rate.
  Requirements:
  - Add the cached rate of each DashScope offering, and rate the reported `cached_tokens`.
  - Remove prepaid access to an offering whose cached rate is not known.
  Validation:
  - Rating tests cover a cache hit for each DashScope offering.

- [ ] [B439] (P1) Charge the cache write rate of the prepaid OpenAI offerings.
  OpenAI charges cache writes at 1.25 times the input rate for the six prepaid OpenAI offerings. It reports them in `usage.input_tokens_details.cache_write_tokens`, which the meter ignores. Customers pay the plain input rate, so the platform margin on these tokens is 4% instead of 30%. I357 records this gap only for `gpt-6-astra` and `gpt-6-luna`.
  Requirements:
  - Meter and price cache writes, or disable them in each request.
  Validation:
  - Rating tests cover a request with a cache write, a cache read, and plain input.

- [ ] [B440] (P1) Credit or prevent a changed quantity at checkout.
  Paddle lets the payer change the quantity in overlay checkout unless the price has a maximum quantity of 1. LLM Proxy accepts only quantity 1. A paid checkout with another quantity never credits the balance.
  Evidence (2026-12-22 audit): A controlled completed payment for quantity 2 stayed at `transaction_event_mismatch`. The order stayed `pending` with a zero balance. `docs/evidence/paddle-live-2026-11-19.md` records "quantity 1" for the live price but does not state its quantity limits.
  Requirements:
  - Read the live funding price, and set its minimum and maximum quantity to 1 if necessary.
  - Reject a funding price with other quantity limits at startup or before checkout delivery.
  Validation:
  - A Paddle protocol test covers a price without a quantity limit. Record the live limits without credentials.

- [ ] [B441] (P2) Keep assets available after one failed expiry.
  `expireAsset` stores its first error in `cleanupError`. Every later upload and read then fails for every tenant until a restart.
  Evidence (2026-12-22 audit): One simulated locked-database error during the expiry of tenant A made three uploads of tenant B fail.
  Requirements:
  - Retry the failed expiry, and keep uploads and reads of other assets available.
  Validation:
  - A unit test covers a transient expiry error with two tenants.

- [ ] [B442] (P2) Hash stored assets without the shared asset lock.
  `resolve` holds `referenceMutex` while it hashes a file of up to 2 GB. Asset reads and media operations of other tenants wait.
  Evidence (2026-12-22 audit): The read of a second tenant stayed blocked until the first hash finished.
  Requirements:
  - Hash outside the shared lock, and keep the protection against concurrent deletion.
  Validation:
  - A unit test shows two concurrent reads by different tenants.

- [ ] [B443] (P2) Limit management API request bodies.
  `decodeManagementJSON` has no size limit. A signed-in user sent a 256 MiB project name, and the service read it into memory before rejection. I367 owns the blocked ingress limit.
  Requirements:
  - Reject a management body above a documented limit before the complete read.
  Validation:
  - An HTTP test covers the limit.

- [ ] [B444] (P2) Restrict the network targets of customer Dictator connections.
  A signed-in user can set any host and port as a Dictator address. The server then connects to it, including loopback and private hosts.
  Evidence (2026-12-22 audit): A loopback listener received the HTTP/2 preface of the server. Open and closed ports return the same error, so the response does not disclose which port is open.
  Open decision: which private targets customers can use.
  Validation:
  - Connection tests cover loopback, private, and public targets, and a hostname that resolves to a private address.

- [x] [B445] (P1) Start HTTP before LLM Proxy checks the saved structured responses.
  Startup reads each file below `structured-requests` before the listener opens. The time grows with the number of files, and asynchronous records stay on disk forever.
  Evidence (2026-12-22): The v1.12.42 start in production wrote one journal lookup for each saved response, at about 12 files each second. The health check passed about 11 minutes after the process start. All requests failed during this time.
  Requirements:
  - Open the listener without a read of the saved responses. Check them in the background.
  - Apply an interruption or an expiry to a record before a request uses it, also when the background check did not reach the file.
  - Keep the state of work that the running process dispatched, and of prepaid work that the journal owns.
  - Report a damaged file and continue with the other files.
  - Delete an asynchronous record after two retention periods. A read of a deleted record returns `404`.
  Validation:
  - HTTP tests answer during a blocked background check, and return the correct state for an interrupted record.
  - Tests cover owned work, live prepaid text and dictation, a damaged file, asynchronous deletion, and a stop during the check.
  Resolution (2026-12-22): Startup only validates the store directory. A background check starts with HTTP and repeats every 24 hours. It locks one record at a time and uses no database transaction. Requests, prepaid admission, and the check share one rule for interruption and expiry. The process records each running execution, so another dispatched record is interrupted. The journal protects prepaid work, now also dictation. Succeeded and failed asynchronous records leave the disk after two retention periods. Uncertain records stay.
  Validation: The startup test failed before the change and passes after it. An independent review found that a prepaid request ignored an expired customer-owned record with the same key, and that a failed save kept ownership. Both have regression tests. Five code mutations confirm that the tests detect a missing lock, a missing stop, and each missing prepaid rule. With 8,000 saved records on the workstation, application construction took 28 ms, and 610 ms before the change. The production start time needs its own measurement after the next deployment.

- [x] [B446] (P0) Keep LLM Proxy serving requests when its log output is blocked.
  Each request writes a log line before its handler runs. The write goes directly to standard error. When the container runtime stops the read of that output, the write never returns, and each request waits forever. `GET /healthz` writes no log line on success, so it still returned `200`.
  Evidence (2026-12-23): The production container stopped the record of log lines at 05:03:31 UTC. At about 06:45 UTC, all routes except `/healthz` stopped. The health endpoint reported a healthy service until the operator replaced the container about three hours later.
  A process test with a full output pipe reproduces the defect. The server does not open its port.
  Requirements:
  - Startup, request work, and a normal stop never wait longer than one second for the log destination. This includes the log lines of the libraries.
  - Exit after a serve error, also when the destination is blocked.
  - Limit the memory for queued log entries. Count the entries that do not fit, and report the count when the destination accepts entries again.
  - Return `503` from `/healthz` when the destination is blocked or refuses entries. Name the failed check in the response, because the log cannot show it.
  Validation:
  - A process test starts the server with a full output pipe, reads other routes, reads `503` from `/healthz`, and then reads `200` after the pipe drains.
  - Process tests stop the server with a blocked log, and make a serve error with a blocked log.
  - Unit tests cover the order of entries, the memory limit, the lost count, a refused write, a slow destination, and the library logs.
  Resolution (2026-12-23): Log calls add entries to a queue of 8 MiB, and one writer sends them to standard error. The Go log package, Gin, GORM, and gRPC use the same queue. `/healthz` waits at most one second for the queued entries. It returns `503` with the reason `log_output` or `database`. The process log records a serve error, because Cobra writes errors directly to standard error. `docs/health.md` specifies the log contract.
  Validation: The process test failed before the change and passes after it. An independent review found that a serve error with a blocked log did not end the process, and that continuous entries caused a false `503`. Both have regression tests that failed first. The race, lint, OpenAPI, SDK, and Pages checks pass. The trigger in the container runtime is outside this repository and stays open.

- [x] [B447] (P0) Keep the Dictator voice list available when Dictator adds a speech engine.
  Dictator release `26.1223.84711` lists the Pocket TTS narrator in four languages. The gateway rejects the complete list when one voice has an engine that it does not know. `GET /model/v1/voices?provider=dictator` returns `502` with `media_voice_provider_error`, also for the Silero voices.
  Evidence (2026-12-23): A gateway test with the voice list of that Dictator release returned `502`. The production route was not called.
  Requirements:
  - Return the voices of each engine that the gateway offers. Leave out the voices of other engines.
  - Reject a list with a missing voice identifier or an unspecified engine.
  Validation:
  - The account connection test reads the voices from a local Dictator server that also lists the four narrators.
  - Unit tests cover mixed lists, lists without an offered engine, reference voices, and malformed voices.
  Resolution (2026-12-23): One table maps each offered speech model to its engine. Voice discovery and speech submission use this table. [F137] adds the Pocket TTS engine to it.
  Validation: Both tests failed before the change and pass after it. The Dictator, provider voice, and hosted voice tests pass with full coverage of the changed functions. An independent review found a second engine list in speech submission, which is removed, and malformed reference voices that the gateway accepted. The new cases for these voices failed first.

- [x] [B448] (P1) Keep the packaged Go SDK check independent of the user's Go configuration.
  The check publishes the SDK module to a temporary module proxy. When the user's Go configuration sets `GONOPROXY=github.com/tyemirov/*`, Go skips that proxy and reads GitHub. The temporary version is not on GitHub, so the check fails with `unknown revision`.
  Evidence (2026-12-25): `make deploy` stopped in the stage "Packaged SDK conformance". `make test-go-sdk-package` failed with the same error.
  Resolution (2026-12-25): The check sets `GONOPROXY` to `none` for its Go commands. The user's configuration does not change.
  Validation: `make test-go-sdk-package` failed before the change. It passes after the change with this user configuration, and with `GONOPROXY` and `GOPRIVATE` set in the environment.

- [x] [B450] (P2) {I395} Accept local TAuth tokens at the MCP endpoint of the Compose stack.
  In the local Compose stack, every authenticated MCP call returned `503`. The API reads the signing keys at `https://localhost:4179/oauth/jwks`. In its container, `localhost` was the container itself, so the connection was refused. The HTTP stack had the same fault.
  Resolution: The API container shares the network of the `edge` service and adds the local certificate authority to its trusted roots. The issuer address is now the same for the browser, the MCP client, and the API.
  Validation: A disposable copy of the stack ran `make up` with the published TAuth image. A Chromium sign-in and consent gave a real access token. Before the fix, `initialize` and `tools/list` returned `503` with that token. After the fix they return `200`, and a changed token returns `401`. The container still verifies public provider certificates. `go test ./tests` covers the Compose contract.

- [x] [B449] (P1) Return `503` from the MCP endpoint when the TAuth signing keys are unavailable.
  `POST /mcp` returned `401` with a sign-in challenge for each token that the gateway could not check. During a key outage, clients with valid tokens started a new sign-in, which did not help, and the log had no entry.
  Evidence (2027-01-01): An HTTP test with a closed key server and a valid token returned `401`.
  Requirements:
  - Return `503` without `WWW-Authenticate`, and write one error entry with the cause and without the token.
  - Keep `401` with the challenge for invalid tokens.
  - Count these requests outside the authorized and unauthorized ingress limits, and keep a limit.
  Validation:
  - HTTP tests cover a closed key server, a malformed token during the outage, and a token with a foreign signature.
  - An ingress test fills the outage limit, and then uses the complete authorized limit from the same IP.
  Resolution (2027-01-01): The gateway uses `oauthvalidator.ErrKeySourceUnavailable` from TAuth commit `e470d0a`. TAuth has no later v1 tag, and its v2 tags do not fit its module path. Key outages have their own ingress limit, because no token is verified during the outage. `docs/mcp.md` specifies the contract.
  The update also changes the TAuth server module, which now rejects tenant YAML. The browser tests pin their server to `v1.2.7`. I395 tracks the current tenant contract.
  Validation: The outage test and the ingress test failed before the change and pass after it. The MCP, hosted MCP identity, and OpenAPI tests pass.

- [x] [B429] (P1) Report a refused voice list separately from a provider failure.
  `GET /model/v1/voices` returned `502` and `media_voice_provider_error` for every provider failure. A client could not separate a revoked ElevenLabs API key from a short outage. TellTale repeated the read for 30 minutes before it failed a narration.
  A refused read now returns `424` and `media_voice_provider_refused`. ElevenLabs refuses with a `4xx` status other than `408`, `425`, and `429`. Dictator refuses with `UNAUTHENTICATED` or `PERMISSION_DENIED`. Outages, rate limits, and invalid pages still return `502`.
  The HTTP tests for both providers failed with `502` before the change and pass now. The OpenAPI, SDK, Python client, and Pages checks pass.

- [x] [B428] (P1) Make two dashboard refresh tests independent of load time and font size.
  `make test` fails on the Linux runner since the capability defaults change. One test read the model cards before the dashboard loaded them. The other allowed a fixed 60 pixels for a shorter page after a refresh, and the runner needs 109.
  The first test now waits for the cards. The second test now expects the previous position, or the end of the page if the page became shorter.

- [x] [B427] (P1) Keep a running provider response when the upstream queue refuses a status poll.
  A background structured request failed with `502` and `provider_error` when another request held the active slot and the queue was full. The provider response continued without a reader, and the client had to send the request again.
  The refusal precedes dispatch and shows nothing about the accepted response. The polling lifecycle now polls again after 500 milliseconds until the context ends. This covers OpenAI and Gemini responses, OpenAI images, and alignment usage reads.
  A refused Gemini cleanup request discarded a completed answer for the same reason. It now repeats. One five-second limit covers the cancellation and deletion of an interaction, and another covers the deletion of its files. A queue that stays full still returns `503`.
  A refused status read of an uploaded Gemini file also repeats. A refused poll no longer suspends a qualification budget, and the running work keeps its reservation.
  A refusal of the first submission still returns `503`. Provider errors still end the poll.
  The HTTP integration test failed before the change with the reported state. It now reads the answer of the running response after one submission. Unit tests cover refusals on the first and later polls, a provider error, both deadlines, Gemini interaction and file cleanup, the Gemini file status read, and the qualification budget.
  A second HTTP integration test holds the Gemini queue full past the request deadline. The client receives its `504` after one cleanup limit.

- [x] [B426] (P2) Keep keyboard focus and announce the selected connection on the dashboard.
  An automatic refresh returned focus to the button that had it when the refresh started, even after the user moved on. Tenant and connection selection dropped focus, and the connection button did not expose its selection.
  The refresh now leaves focus where the user moved it, in every management panel. A dashboard redraw returns focus to the rebuilt button, and the selected connection has `aria-pressed`.
  Browser tests reproduced the focus return and the missing state, and now cover both selections.

- [x] [B425] (P1) Keep the reasoning effort when a prepaid text default is saved.
  The prepaid form has no effort control, so its save sent an empty reasoning effort and cleared the saved value.
  The save now keeps the effort when the selected model supports it. The F132 browser test reproduced the loss with `high`.

- [x] [B424] (P1) Keep unsaved prompt and effort edits after unrelated dashboard actions.
  A copied MCP URL, a cancelled dialog, or a saved provider prompt rebuilt the details and discarded the other edits. Only a failed action kept them.
  A redraw now keeps the edited fields while the tenant, connection, and model stay the same. The browser test covers all three actions and a later refresh.

- [x] [B423] (P1) Apply a click that arrives during an automatic dashboard refresh.
  Window focus starts a refresh, and the dashboard ignored each click until the refresh finished. The first click after a return to the window often had no effect.
  The dashboard now holds the last click and applies it when the refresh finishes. The browser test holds the profile read, and also checks that a later save uses the model that the page shows.

- [x] [B422] (P1) Keep newer prompts and reasoning effort when a default is saved.
  An automatic refresh updated the tenant profile but left old values in the open model form. Saving a default then sent those values and replaced a system prompt or reasoning effort saved in another session.
  The refresh now shows newer saved values in the tenant prompt, provider prompt, and reasoning effort controls. Controls that the user edited keep their drafts.
  Chromium first showed an empty effort after the saved value changed to `high`. The regression test covers the saved request, line endings, and edited drafts.
  Refreshes pause while an editor has focus, so a save after a long edit could still replace newer values. Default and provider prompt saves now read the tenant profile first. A second regression test covers a newer transcription default, reasoning effort, and provider text model.

- [x] [B421] (P2) Update tenant default labels on automatic refresh.
  An automatic profile refresh updated the provider default labels but left the tenant default star and teal card on the previous model.
  Chromium reproduced the stale label after the text default changed to `gpt-6-sol`. The refresh now updates the tenant labels, card styles, wires, footer, model order, and the open model's status. The model row keeps focus and stays in view, the list and page keep their scroll positions, and the reasoning effort draft stays in place.
  When another session detaches or attaches the connection, the refresh redraws the map and details with the footer.
  The regression test passes. I378 changed the same labels and wires.

- [x] [B420] (P1) Restore deployment planning for the LLM Proxy image and GitHub Pages site.
  FWD v9.3.42 rejected the `publications` catalog and both target references.
  Compose now selects the image and existing GHCR repository directly.
  The Pages site keeps its binding, branch, domain, and release marker in
  its snapshot. The Make recipe exits if Git cannot find the application root.
  The installed planner, lifecycle, release policy, and wrapper checks passed.
  Validation used focused deployment checks. The standalone CI run was canceled.

- [x] [B419] (P2) Keep the accepted Dictator engine across catalog changes.
  A restart accepted a swap of the native Whisper engines under unchanged public model IDs. The worker also marked the job dispatched with the wrong engine.
  Dictator now saves the native engine in the execution binding. Startup checks queued and running jobs. The worker checks the binding before dispatch.
  The restart and race tests passed. A label change preserves the queue. The original job finishes once and the engine can then change. All 16 CI gates passed with 100.0% Go statement coverage.

- [x] [B418] (P2) Classify asynchronous queue exhaustion as proxy overload.
  The asynchronous worker now checks the request outcome before logging a
  provider failure. A regression test reproduced the false warning and
  verified that a full queue preserves HTTP 503 and `service_unavailable`
  without a provider warning. Provider errors still emit one warning.

- [x] [B417] (P1) Validate Gemini file receipts for large recordings.
  Nine narration reviews stopped at the file upload stage. A local M4A
  fixture reproduced HTTP 502 with a valid Gemini file receipt. The adapter
  expected binary digest bytes inside base64. It now checks the lowercase
  hexadecimal digest inside base64 and binds status checks and cleanup to
  the original upload. Private diagnostics identify invalid receipt fields.
  The public error contract stays unchanged.

  Focused race tests covered uploads, polling, swapped file identities,
  cancellation, partial failure and synchronous and asynchronous logging.
  Local provider tests exercised 20 original recordings through the public
  request handler. Both decisions for each recording replayed without new
  provider calls. All 30 temporary files were removed.

- [x] [B414] (P2) Accept supported mixed-case attachment types in OpenAPI.
  The gateway accepts an image declared as `IMAGE/PNG`. The published
  attachment schema rejects it. Match the gateway for inline and stored
  image and audio declarations while keeping each media family distinct.
  The four attachment schemas now share two case-aware type definitions.
  The OpenAPI tests accept supported ASCII spellings and reject the wrong
  media family, unlisted types and non-ASCII lookalikes.

- [x] [B415] (P2) Preserve exact bytes in JSON-labeled asset transfers.
  The adapter accepts arbitrary bytes under `application/json`. Typed
  mobile asset downloads try to decode them as JSON. Preserve the bytes
  on upload and download and keep JSON error objects typed.
  The schema now identifies both file bodies as binary. Shared fixtures
  verified the bytes on all five packaged SDKs. Swift and Android tests
  also verified typed JSON errors.

- [x] [B416] (P2) Reject blank MIME declarations in generated SDK models.
  Whitespace passes the SDK schema and reaches message authorization.
  Swift also decodes assets with an empty type. Require a nonblank string
  while letting the API determine format support.
  The SDK schema and Swift codecs now reject blank strings, including
  Unicode whitespace. Tests verified rejection before authorization in
  the adapter and preservation of unfamiliar declarations in both mobile
  clients.

- [x] [B412] (P2) Return HTTP 400 for invalid application asset uploads.
  An empty upload with a declared audio type returns HTTP 502 and records
  an uncertain attempt even though the gateway received no request.
  Check the upload envelope before reservation, forward exact asset bytes,
  and distinguish gateway rejection from a lost response.
  The adapter checks the upload before reserving an attempt and preserves
  the bytes even for JSON assets. HTTP tests verified local 400 responses,
  gateway error details, and a 502 for a dropped gateway response.

- [x] [B413] (P2) Keep Android message validation when media formats change.
  An empty message list reaches transport because the SDK bypasses the
  entire message schema. Retain message and attachment shape validation
  while letting the gateway decide which media types it accepts.
  Android now validates message shape. The SDK profile keeps MIME
  declarations open while the server schema retains its accepted types.
  Android unit tests and adapter tests verified message validation and
  ownership checks for attachments with new formats.

- [x] [B411] Identify the installed deployment runtime as `fwd` throughout Make and CI.
  The lifecycle selected `fwd` but a missing command printed
  `Gateway runtime is unavailable`. The first CI stage and the operator
  guides also used the former runtime name. Verify the default command,
  explicit path, error output, installed planner and CI stage order.
  The Make targets now share one `fwd` diagnostic. CI starts with
  `make test-installed-fwd`. The installed planner accepted the manifest
  with synthetic inputs. The wrapper and CI tests passed under the race
  detector with a conflicting parent command selection.
  All 16 CI gates passed with 100.0% Go statement coverage.

- [x] [B406] (P1) Preserve an uncertain outcome after a lost provider submission response.
  A repeated provider POST can return 503 after the first generation completed.
  Keep the original request uncertain on reconciliation and same-key replay.
  Verify provider call counts and retry permission through the HTTP API.
  The original test counted two provider calls after a lost response.
  The proxy now submits once. Reconciliation and replay return HTTP 409
  across a restart after response loss or upstream 500, 502 or 504.
  Only a confirmed transient rejection permits an automatic retry.
  The hosted recovery test now uses the journal record and its identifiers
  to simulate a failed lookup. Startup and replay tests passed under the
  race detector.
  OpenAI storage tests verify one structured submission with `store=false`,
  no new call on replay and a terminal 502 for reasoning-only output.
  All 16 CI gates passed.

- [x] [B407] (P2) Retain provider cooldowns during structured request recovery.
  A provider 503 with `Retry-After: 120` loses its delay on the status read.
  Persist the deadline and return the remaining delay to the SDK.
  Verify the OpenAPI contract, restart behavior and retry timing.
  The proxy now saves the retry deadline and enforces it on replays.
  Clock tests verified 120, 80 and 1 remaining seconds across status reads.
  All five SDKs retained the 503 when the delay exceeded their deadline.
  All 16 CI gates passed.

- [x] [B408] (P2) Require valid movie and media timing headers for MP4 audio.
  A missing header or zero timescale can reach Gemini. Reject these recordings
  with HTTP 400 before dispatch for direct and stored attachments.
  Ten invalid requests reached the test provider before the fix.
  The proxy now checks both timing headers and their timescales. Direct
  and stored recordings with invalid timing return HTTP 400 before dispatch.
  All 16 CI gates passed.

- [x] [B409] (P2) Stop MP4 validation when the request ends.
  The validator continues reading stored recordings after cancellation or
  budget expiry. Interrupt scanning, sample validation and fragment processing.
  The proxy now checks the request context during asset hashing, metadata
  reads and sample validation. Focused race tests verified closed files,
  HTTP 499 on cancellation and HTTP 504 on timeout. All 16 CI gates passed.

- [x] [B410] Accept extended-size MP4 metadata headers.
  The decoder rejects valid AAC recordings with an extended-size movie or
  padding box. Verify the original recording bytes and metadata bounds.
  The validator now reads extended sizes and preserves file offsets.
  FFmpeg verified identical decoded audio and FFprobe verified all three
  AAC packets. Direct, stored and nested header tests passed.
  All 16 CI gates passed.

- [x] [B405] Keep Retry beside the usage error on narrow screens.
  During B404 validation, Chromium reported `Retry at 390px` in the failed
  request dialog. The mobile layout stacked the button below the error.
  The close icon test supplied all-tenant rows to a single-tenant request
  and checked the layout while the error dialog was closing.
  Resolved: The dialog keeps Retry beside its message. Chromium tests
  verified this layout at 390 px, loaded matching rows for both reports,
  and waited for the dialog to close. All 16 CI gates passed.

- [x] [B404] (P1) Accept audio-only MP4 recordings for Gemini narration review.
  On December 13, 2026, four Kamu reviews stopped before upload. Creative
  Director supplied verified M4A recordings as `audio/mp4`. The LLM Proxy
  Go SDK v1.12.28 rejected the type in `UploadAsset` before sending HTTP.
  Repeating all four requests produced the same result. Gemini received
  no audio. The server also excludes this type from its audio attachments.

  Reproduce with an audio-only AAC recording in an M4A container. Call
  `UploadAsset` with `MIMEType: "audio/mp4"` and use the asset in a
  `POST /v2` audio message for `gemini-3.8-flash`. The SDK returns
  `unsupported asset MIME type` at the first step.

  LLM Proxy must handle provider-specific MIME requirements. Accept the
  [standard audio-only MP4 type](https://www.rfc-editor.org/rfc/rfc4337#section-2)
  in the SDK and server. Preserve the asset's bytes, identity and reported
  type. Send verified M4A as `audio/m4a` where the
  [Gemini Interactions API](https://aistudio.google.com/api-reference/interactions-api)
  requires that spelling. Keep each route's supported types explicit.

  Verify direct and stored attachments through the Go SDK and HTTP API
  using a local provider fixture. Check that the provider receives identical
  bytes, existing `audio/m4a` requests still work, and video or unsupported
  audio receives a specific error before provider dispatch.

  Resolved: The Go and Python clients and the HTTP API accept `audio/mp4`. The proxy
  verifies AAC audio-only tracks before sending the original bytes to Gemini
  as `audio/m4a`. Local Gemini 3.8 Flash tests cover direct and stored inputs,
  Files uploads, asset identity, and rejection before dispatch. All 16 CI
  gates passed with 100% Go statement coverage.

- [x] [B395] (P1) Keep the connection creation notice after assignment.
  Creating a connection sets `Connection created. Use Connect to attach it to this tenant.` and then replaces it with `Connection saved.` after the tenant reload. The notice must state whether the new connection was connected to the selected tenant.
  Resolved: the dashboard sets the connected notice as soon as the assignment succeeds, so a failed reload keeps it and appends the failure. Playwright covers the unattached, attached, and failed-reload cases.

- [x] [B396] (P1) Show the Tokens chart empty state when requests have no token measurements.
  The Tokens chart hides its plot when the interval has requests without a token subtotal. Its empty state depends on request count, so the panel renders blank. Show an explicit empty state for this case.
  Resolved: the Tokens chart shows an empty state whenever the interval has no token subtotal, independent of the request count.

- [x] [B397] (P1) Recover the app after a failed profile load.
  The profile-load error panel has no recovery path. The bootstrap retries only after a rate-limited configuration read. Recover automatically from every retryable load failure on focus, visibility, and reconnection, and retry with bounded backoff while the page stays open. Show the pending state. The product policy prohibits a manual reload control.
  Resolved: retryable load failures retry with backoff from 5 seconds to 5 minutes and at once on focus, visibility, and reconnection, and honor `Retry-After`. `Retrying automatically.` shows only while a retry is scheduled. Non-retryable failures stay terminal.

- [x] [B398] (P2) Show tenant names and readable times in billing records.
  The usage journal shows raw tenant IDs. The usage journal and payment history show raw ISO 8601 timestamps. Show tenant names and formatted times, and keep the machine-readable `datetime` attribute.
  Resolved: the usage journal shows escaped tenant names, and both panels format times in UTC and keep the `datetime` attribute.

- [-] [B399] (P1) Accept concurrent media submissions without store errors.
  Evidence: On 2026-12-08 the TellTale tenant submitted Eleven v4 and v4 Turbo speech operations through the media operation API. Three concurrent submissions returned HTTP 500 `media_operation_store_error`. Operation wait reads returned HTTP 429 while the tenant's operations were active. The B369 CI recovery recorded the same store error in `TestImageGenerationKeepsTextCapacityAndProvesCancellationAuthority`, which passed in isolation.
  Requirements:
  - Find and fix the cause of the store error for concurrent submissions within tenant capacity.
  - Find why wait reads returned HTTP 429. Fix it if the read contract does not allow that response.
  Validation:
  - Reproduce the store error with three or four concurrent speech submissions from one tenant through the public API before the fix.
  - Verify that the same submissions and their wait reads succeed after the fix.
  Store error cause: for a tenant with its own provider connection, the acceptance transaction read the idempotency identity and active counts before it inserted the operation. In SQLite WAL mode, a worker commit between the read and the insert made the insert fail with `database is locked (517)`. The prepaid path already took the writer first. Acceptance now takes the writer before its reads. `TestMediaOperationAcceptanceSurvivesConcurrentWorkerWrite` reproduced the 517 failure before the change and passes after it.
  Status read cause: the proxy status handler cannot return `429`, and the read contract has no `429`. The gateway default handler limits each client IP to 90 requests per 60 seconds for all API paths, including status polls. The manifest now declares a `media-operations` handler for `/model/v1/operations` without an ingress limit. The prefix also covers submissions and cancellations. Before relying on this cause, confirm that the TellTale `429` responses had the gateway shape: an empty body with `Retry-After`. Production deployment and the public API check remain pending. I363 tracks the same read-first pattern in maintenance transactions.

- [ ] [B400] (P2) Correct the Anthropic inline request byte limit in the provider catalog.
  Evidence: On 2026-12-09 `configs/providers.yml` set `inline_request_bytes` to 32000000 for each Anthropic offering. The current Claude vision documentation (https://platform.claude.com/docs/en/build-with-claude/vision) states a 128 MB request size limit on the first-party Claude API. The catalog therefore rejects valid inline image requests between 32 MB and the 32 MiB service body limit with `provider_media_limit_exceeded`.
  Requirements:
  - Set each first-party Anthropic offering's `inline_request_bytes` value, `source`, and `last_verified` from the current provider documentation.
  - Keep the per-image limit and image count limits consistent with the same documentation.
  Validation:
  - Add a catalog test that fails on the old value and passes on the corrected value.
  - Verify that an inline image request above 32 MB and below the service body limit reaches a test Anthropic upstream with unchanged bytes.

- [x] [B401] (P1) Synchronize the MCP memory budget test with server admission.
  The deployment CI on 2026-12-09 failed when `TestMCPRejectsRequestsAboveTheMemoryBudgetWithTypedError` received HTTP 400 with a JSON-RPC parse error and an empty `Retry-After` header.
  The test used a client-side pipe write to start the second request. The client could consume the byte before the server admitted the first request.
  The test waits for the server to read the chunked request body before sending the second request. It checks HTTP 503, `Retry-After: 2`, and `request_memory_capacity_exceeded` through the MCP HTTP route.
  The MCP suite passed. The memory budget test passed 32 runs under the Go race detector with `GOMAXPROCS` set to one and two.
  Local `make ci` passed all 16 gates with 100.0% Go statement coverage.
  Changed `internal/proxy/mcp_test.go`.

- [x] [B402] (P2) Show the payment link guidance when checkout stops at the Paddle script boundary.
  Evidence: `openPaddleCheckout` stops checkout when the address contains `funding_order_id` or `_ptxn` before or after the Paddle script loads. It throws `The payment link could not be verified. Reopen this page before checkout.` The funding checkout widget replaces every error that is not a `BackendClientError` with `Unable to complete checkout. Retry this funding request or check its payment status.` The user does not see the instruction to reopen the page.
  Requirements:
  - Show the payment link guidance when checkout stops at the Paddle script boundary, both before and after the script download.
  - Keep the generic checkout message for other failures that do not come from the backend client, such as a failed Paddle script download.
  - Use a typed error contract. Do not compare message text.
  Validation:
  - The routine test `checkout re-checks the address for payment identifiers at the Paddle script boundary` asserts the exact guidance text. It fails before the fix.
  Resolved: `paddleCheckout.js` throws the typed `PaymentLinkAddressError` at the Paddle script boundary, and the funding checkout widget shows its message. Other errors that do not come from the backend client keep the generic message. The boundary test failed before the fix with the generic message and passes after it. The 16 routine checkout tests, the module revision test, and `make frontend-lint` pass.

- [x] [B403] (P1) Keep connection card content inside each card when the dashboard stacks its columns.
  Evidence: On 2026-12-10, below the 48em breakpoint, the Connections list with 16 provider connections drew each card 28px high. The provider label and tenant count of each card overlapped the next card, and the connector rails ended between cards. The list rows resolved to the `min-height` of the card instead of its content height. The `auto` grid rows of a scrolling list stop growing at the list `max-height`. At 1440px the same rows had their 52px content height.
  Resolved: `.cw-list` sizes its rows with `grid-auto-rows: max-content`, so each tenant, connection, and model card keeps its content height in a scrolling list. The routine test `scrolling dashboard lists keep every card's content inside its own card` checks every card at 1440px, 633px, 468px, and 320px. It failed at 633px before the fix and passes after it.

- [x] [B394] {I341} Expose empty API reference status regions.
  The search, copy, and public catalog status regions entered the accessibility tree only when populated. The initial search status lookup found no element. The change to `resources.css` keeps all three empty regions accessible in Chromium.

- [x] [B393] {I340,I341} Identify text-eligible models in protocol quickstarts.
  The OpenAI and Anthropic text setup steps directed readers to any model ID from discovery, including transcription-only routes. The developer hub, client protocol guide, API reference, and generated protocol pages now specify the `id` of a record with `llm_proxy_text_offering`.
  The original browser assertions could not find this instruction. The corrected hub and resource pages passed with JavaScript disabled.

- [x] [B392] {I341} Validate the API reference's live catalog response.
  The reference reported `HTTP 200 · Public capability catalog` for error and incomplete bodies. The public catalog module now validates the response with the decoder shared by the docs demo and homepage build before displaying it.
  Chromium passed the invalid-body, HTTP error, redirect, and successful response cases. An anonymous live request passed with 99 models and 103 offerings. The independent follow-up confirmed the dashboard projection.
  Final `make ci` passed all 16 gates for B391 through B394, including 207 frontend browser cases and 100% Go statement coverage.

- [x] [B391] {I341} Include client protocol names in API reference search.
  The initial Chromium search for OpenAI showed zero of four OpenAI operations. The search in `apiReference.js` now indexes each operation's protocol label, shows all four, and matches combined protocol and operation terms. Direct links and keyboard activation passed.

- [x] [B390] {F075} Validate the Anthropic Messages event sequence.
  The OpenAPI response test accepted a successful stream without final usage and accepted deltas without an open content block.
  The validator checks block indices, delta types, and transitions and requires final usage before a successful stop. Focused tests accept complete and failed streams and reject malformed sequences.

- [x] [B389] {F075} Include the current request ID on Anthropic method errors.
  An unsupported method bypassed authentication and omitted `X-Request-ID`.
  The Messages error response supplies the header. The HTTP 405 test verifies all three request ID headers and `Allow: POST`.

- [x] [B388] {F075} Preserve text blocks in Responses conversation turns.
  Multiple Anthropic text blocks in one turn became separate messages in an upstream Responses request.
  Contiguous text blocks share one role-bearing item. The HTTP tool round trip verifies user and assistant text blocks on both sides of the relevant call boundary.

- [x] [B387] {F075} Replay hosted Anthropic requests with equivalent tool inputs.
  JSON member order or spacing in tool history changed the request digest and caused a conflict.
  Tool arguments use canonical JSON. The hosted HTTP test verifies equivalent replay with one upstream call and rejects changes to array order or precise numeric values.

- [x] [B386] {I339} Link the Swift quickstarts to source that supports the current catalog.
  The linked v1.12.28 Swift source rejected the `string_list` control kind.
  The hub and guide link the verified immutable source revision. Both typed catalog operations decoded the current control in a local Swift consumer. The package compiled for iOS Simulator and both quickstart link checks passed in Chromium.

- [x] [B385] Declare JSON asset downloads as bytes in Node.js.
  The generated TypeScript result describes JSON asset downloads as decoded values. The runtime returns bytes. Align the declaration with the runtime and compile a packaged consumer that uses the declared byte representation.
  The installed package exposes `Uint8Array` for JSON asset downloads. The TypeScript consumer compiled and the byte-preservation test passed.

- [x] [B384] Refresh the selected connection's OpenAI storage setting.
  The connection dashboard can retain stale storage settings after reconnection or return. Update the selected connection while preserving pending edits and their persistence state.
  Foreground and reconnect refreshes read the selected connection. Pending storage changes use the refreshed version, and unsaved prompts survive refresh. The focused browser check and full frontend suite passed.

- [x] [B383] Bind native request identity to execution inputs.
  The application adapter includes response format and work timeout in the native request fingerprint. Allow the same intent with different transport settings and preserve conflicts for changed route, body, or execution preference.
  The application adapter reconciles the same key across changes to `Accept`, response format, and timeout. Tests confirm that changing the route, body, storage setting, or execution preference changes the request identity.

- [x] [B382] Preserve compressed multipart TypeSafe content metadata.
  Swift and Node.js reject the boundary parameter on compressed multipart requests. Validate the media type and preserve the complete wire header.
  Swift and Node.js preserve the declared multipart boundary and compressed entity. All five packaged clients passed the added shared fixture.

- [x] [B381] Expose application authorization errors in the native SDKs.
  Swift and Kotlin attempt to decode application access failures as gateway operation results. Preserve the application error code, original HTTP status, and response metadata.
  Swift and Kotlin preserve typed application errors on JSON and HEAD responses. HEAD gateway results preserve the original headers and empty body. Android reconciles ambiguous native submissions using the original key. All five packages passed 107 operation fixtures and 16 recovery scenarios on the same OpenAPI revision, including runs on the iOS simulator and Android emulator.

- [x] [B380] Preserve binary voice previews in the Android SDK.
  The Android generator decodes preview payloads as text when the schema declares binary content encoding. Return bytes for each documented audio media type and verify byte preservation.
  The Android generator returns `ByteArray` for both binary schema spellings. The MPEG and WAV byte checks and emulator conformance passed.

- [x] [B379] Limit structured recovery to recorded transient failures.
  A terminal provider output failure can advertise retry permission because the status handler treats every 502 alike. Derive permission from confirmed transient failure evidence and verify that invalid output remains terminal during SDK recovery.
  Retry permission requires a matching recorded cause and HTTP status for rate limiting, service unavailability, or timeout. Provider output failures retain their terminal status. The gateway regression and shared recovery cases passed.

- [x] [B378] Keep Python client credentials on the configured origin.
  The default native transport follows redirects after setting the bearer header. Block redirects and preserve the existing HTTP error status, body, and headers.
  Both default Python transports stop at the redirect response before parsing its destination. Focused checks preserved the original status, body, and headers, including for malformed destinations.

- [x] [B377] Align resource authorization with application request decoding.
  The application adapter and gateway can interpret the same resource-bearing JSON fields differently. Authorize the canonical request before forwarding and preserve valid caller-defined JSON in opaque fields.
  The application adapter validates the six resource-bearing requests against the canonical schemas before authorization. Video adapters must agree with the declared asset and persist the same canonical reference. The real-gateway boundary tests and independent review passed. Final CI passed all 16 gates with 100.0% Go statement coverage.

- [x] [B376] Align the dashboard request example with bearer authentication.
  After the I291 cutover, the dashboard still generated `key` in the example URL. Substituting a valid key from the dialog returned HTTP 403. Put the placeholder in the bearer header and verify both the copied command and the authenticated gateway request.
  The copied command contains the bearer placeholder. The black-box test substituted the one-time key in the header and received HTTP 200 from the gateway. All 200 frontend and 24 black-box browser tests passed.

- [x] [B375] Isolate OpenCode qualification from Go coverage.
  The OpenCode Responses subprocess reached its 45-second deadline before sending a gateway request during the Go coverage pass. Run it in the required protocol lane with offline npm settings and captured startup diagnostics. Verify both protocols and retain the Go coverage gate.
  Both protocol cases passed in the dedicated lane. Focused router tests cover all 2,197 Go coverage blocks exercised by the OpenCode subprocess. The coverage and frontend dependency contract checks passed.

- [x] [B374] Preserve caller-owned TypeSafe state through the application adapter.
  Caller-owned JSON fields such as `state.request_id` previously triggered a gateway resource ownership check. Scope reference extraction to the operations and fields that declare gateway resources. Verify TypeSafe state preservation and reject foreign assets referenced by native messages.
  The application-boundary tests preserve caller-owned TypeSafe state and reject native messages that reference another principal's asset.

- [x] [B373] Honor Python recovery deadlines during an active response.
  A 100 ms recovery budget previously waited 704 ms for a response that streamed small chunks. Bound the caller's wait by the monotonic deadline and retain identity on cancellation. Verify both outcomes through the default HTTP transport.
  The default HTTP transport tests verify deadline and cancellation during an active response. The recovery error retains the original identity in both cases.

- [x] [B372] Keep lost SDK submissions in the recovery policy.
  A rewindable Go request with an idempotency key could be resent by the HTTP transport after a lost response. Prevent write replay and reconcile the original key before an explicit confirmed repeat. Count the original submission and status reads in the package conformance suite.
  The installed Go package reconciled the original key after one submission. The real gateway recorded one upstream dispatch after the accepted response was lost.

- [x] [B371] Keep route explorer model family labels readable at intermediate widths.
  At a 768 px Chromium viewport, the published route explorer gave the `Claude Fable` label 26 px for 62 px of text. The label overlapped its model count by 28 px while the explorer retained five columns.
  Make model family labels and counts readable on separate or sufficiently wide tracks. Keep the selected route, keyboard controls, and connector behavior available through the layout transition.
  Verify label and count geometry at 700, 768, and 900 px and at 200 percent browser zoom. Check the single-column layout at 390 px and the desktop layout at 1280 px.
  The regression reproduced overlapping labels at 768 px. The adaptive family grid and wrapping labels pass from 320 to 1280 px. Chromium verified that 200 and 400 percent page zoom enlarge the homepage heading and reflow the route explorer without document-wide horizontal scrolling.
  Final full CI passed with I334.
  Changed `landing.css` and `management-ui.spec.js`. The route explorer uses its existing event contracts.

- [x] [B370] Keep OpenAPI YAML scrolling inside the API reference viewer.
  At a 390 px Chromium viewport, the rendered `/docs/` document was 4566 CSS px wide. The unbroken YAML lines expanded the page grid, including the heading and operation list.
  Constrain the document grid to the viewport and give long YAML lines a local scrollbar. Preserve the exact displayed and downloadable contract.
  Verify the document width, keyboard access to the viewer, and the exact YAML at 320, 390, and 1280 px and at 200 percent browser zoom.
  The regression measured a 4537 px document at a 390 px viewport before the fix. The constrained grid passes the width, keyboard scroll, exact displayed YAML, and exact download checks. Chromium verified local viewer scrolling at 200 and 400 percent page zoom. The Pages artifact check passed.
  Final full CI passed with I334.
  Changed `resources.css` and `management-ui.spec.js`. The viewer serves the canonical OpenAPI bytes.

- [x] [B369] Show the selected tenant's assigned connections first.
  Observed: The selected tenant shows four assignments, but unrelated cards separate its assigned connections. The map initially draws one assigned branch and exposes more branches only after the connection list scrolls.
  Requirements: Put assigned connections together at the top of the selected tenant's list. Keep the account inventory and existing search available below it. Keep each wire attached to its visible card as the list scrolls.
  Validation: Reproduce the incomplete map in narrow Chromium with four assignments interleaved with other connections. Verify assigned order and wire geometry before and after scrolling.
  Result: The Chromium regression observed one of four branches at 468 px before the fix. Afterward it sees all four immediately, verifies wire endpoints through scrolling, and sees the assigned group again after attaching a fifth connection from the bottom of the list. The authenticated dashboard workflow passed.
  CI recovery: The first full run stopped with `no space left on device` during Go integration tests. Clearing the rebuildable Go compiler cache restored available space. `TestOperationalLiveConfigWritesWithoutProviderKeys` passed with `GOFLAGS=-p=1` and `GOMEMLIMIT=1GiB`.
  The retry stopped when `TestImageGenerationKeepsTextCapacityAndProvesCancellationAuthority` returned HTTP 500 `media_operation_store_error`. The test passed five isolated runs. Both failing cases passed with temporary data on a task-owned RAM disk.
  The RAM-backed run passed Go coverage, frontend browser tests, and Pages packaging. The authenticated dashboard test timed out before startup while a Google Fonts stylesheet request was pending. The test now fulfills that request locally and passed three consecutive runs.
  Resolution: The final full `make ci` run passed, including authenticated Chromium, with 100.0 percent Go statement coverage.
  Files: `connectionDashboard.js`, `management-ui.spec.js`, `connection-dashboard.spec.js`, `docs/tenant-connections.md`, and the coordinated dashboard asset revision references.

- [x] [B368] Keep connection names readable beside assignment status.
  Observed: At 468 px, the `Provider already connected` status squeezes connection names such as `Social Threader` into fragments with arbitrary line breaks.
  Requirements: Give the connection name room to wrap at word boundaries and move the long status to the next line when the row is narrow.
  Validation: Verify the name and status geometry at 320 and 468 px in Chromium.
  Result: The name occupied three lines before the fix at 468 px. It fits on one line at both widths with the status below it. Frontend lint passed.
  Resolution: The final full `make ci` run passed with the narrow viewport regression.
  Files: `styles.css`, `management-ui.spec.js`, and `docs/tenant-connections.md`.

- [x] [B367] (P1) Keep Funding history controls in sync with background refresh.
  The hosted-service browser trace shows an enabled View receipt button clicked during a funding-orders refresh. Funding history discarded the click before sending a receipt request.
  Reflect the refresh in the Funding history controls and verify the receipt action with a held funding-orders response.
  Funding history updates its busy indicator and action buttons around automatic refreshes. The first regression run observed aria-busy="false" during the held refresh. The focused hosted-service test passed with a held backend response and verified that one click afterward returned HTTP 200 and displayed the $5.00 receipt credit. Frontend lint passed.
  The first full CI run reported "unexpected npm command order" because report-path arguments reached the dependency-contract fixtures. Checkout-scoped browser report paths passed the focused dependency contract.
  Final make ci passed all 15 gates, including all 24 management black-box tests and 100% Go statement coverage.
  Changed site/assets/llm-proxy/js/ui/paymentHistory.js and tests/blackbox/hosted-service.spec.js.

- [x] [B366] (P1) Isolate health checks and model submissions from dashboard throttling.
  The public `GET /healthz` returned HTTP 429 on November 29, 2026. A later public check and a direct check both returned HTTP 200. The health contract uses HTTP 200 for a healthy backend and HTTP 503 for a failed database check.
  The active v1.12.21 Caddy route shares a 90-request, 60-second source IP limit among dashboard reads, model submissions, and health checks. A local fixture using the deployed Caddy image accepted 90 dashboard reads, then rejected the first health check and first model submission with empty 429 responses and `Retry-After: 60`. Direct backend health remained 200. Structured status reads used their separate 30-request limit.
  Give health checks an independent ingress policy and isolate model submissions from dashboard traffic. Keep ingress limits bounded and preserve `Retry-After` for throttled requests.
  Verify that saturating the dashboard route leaves health and model submissions available from the same source IP. Verify each route's limit and response through isolated Caddy with a controlled backend.
  Added independent 90-request limits for dashboard management, startup configuration, model discovery, and health. The default handler accepts 90 requests and structured status accepts 30 in their own 60-second windows.
  The lifecycle regression reported two rate-limited handlers where it expected six, then passed after the manifest change. The installed Gateway accepted the corrected manifest. A local fixture used the deployed Caddy image and the installed Gateway template. It reproduced HTTP 429 on health and model submissions after 90 mixed dashboard requests. The corrected configuration returned 429 on all three exhausted dashboard paths while serving health with 200 and forwarding native, OpenAI-compatible, and media model submissions from the same test IP. The fixture exercised each handler's own limit and verified CORS and `Retry-After` on throttled dashboard reads and preflights.
  Independent review cleared the change. Final `CI=1 make ci` passed all 15 gates with 100.0% Go statement coverage.
  Files: `.mprlab/deploy/resources.yml`, `docs/deployment.md`, `tests/lifecycle_contract_test.go`.

- [x] [B365] (P2) List the exact active Gemini Developer routes in the catalog guide.
  The overview and Route execution sections listed 3.7 Flash as active and 3.8 Flash as disabled. The Developer catalog exposes exact 3.6 and 3.8 Flash.
  Both sections now list the active Developer routes and identify Vertex separately. The focused provider catalog checks verify discovery and exact dispatch.

- [x] [B364] (P2) Check hosted text grant scope before migrating provider profiles.
  A Gemini 3.7 Flash provider profile migrated with a source-only text grant when the tenant default used DeepSeek. The replacement could not be authorized for a request that specified Gemini and omitted its model.
  Version 19 requires exact replacement text scope for affected hosted defaults and previously authorized hosted profiles. Startup tests check exact operation scope, grant preservation, and zero writes after a preflight failure.

- [x] [B363] (P1) Scope cutover effort checks to assigned provider profiles.
  Startup rejected a detached Sonnet 4.5 profile when the tenant selected DeepSeek V4 Pro with `none` effort.
  Version 19 migrates the saved profile while preserving the tenant's default, prompt, and assignments. Startup tests cover detached profiles, assigned profile conflicts, and effort validation after predecessor conversion.

- [x] [B362] (P1) Migrate retired model selectors saved with case or whitespace variations.
  The management API accepted mixed case and surrounding whitespace. Version 19 missed those values and startup rejected the retained retired selector.
  Cutover lookup follows the text resolver's normalization. Guarded updates match the stored representation. Startup tests cover current and predecessor profiles, repeated startup, and rejection after the migration marker.

- [-] [B361] (P2) Restore ElevenLabs voice discovery for current US preview URLs.
  During F112, the native premade voice search for George returned HTTP 200 with a preview URL on `api.us.elevenlabs.io`. The same query through the proxy returned HTTP 502. The current ElevenLabs voice binding declares only the Google Cloud Storage preview origin. The premade Sarah query succeeds through the proxy with a preview on the declared origin.
  Verify the documented API preview origin and provider-authority requirements. Add focused coverage for the current preview, allowed origin and path checks, credential isolation, and continued rejection of unrelated origins.
  TellTale evidence: On 2026-12-08 the default account voice list pages for the TellTale tenant returned HTTP 502 `media_voice_provider_error`. Reads with `page_size=1` and name searches returned 17 of the 35 account voices. The preview origin is a possible cause.
  ElevenLabs documents `https://api.us.elevenlabs.io` as a US production API server. [ElevenLabs server location](https://elevenlabs.io/docs/developer-guides/specifying-server-location) The voice transport now declares it as a preview origin with a matching upstream allocation. `TestElevenLabsVoicePreviewsUseCheckedInOrigins` uses the checked-in catalog and capacity. It verifies both declared origins, a preview read without provider credentials, and rejection of lookalike, plain HTTP, and unrelated origins. The live preview path and its authentication requirement are not verified: reading the documented MediaOps credential was not permitted in this session. The test uses an invented preview path. After the live check, restrict the API origin to the observed preview path prefix, because the origin is an API host rather than a storage bucket.

- [-] [B360] (P1) Move Moonshot connection verification off restricted Kimi K2.6.
  Production advertises `kimi-k2.6` and the catalog selects it for both Moonshot text defaults and connection verification. The account connection handler always uses the catalog verification selector on creation and credential changes. Kimi restricts K2 access to accounts registered before November 1, 2026, so eligible K3 accounts can fail verification on the K2 probe. [Kimi model list](https://platform.kimi.ai/docs/models)
  Qualify the already enabled `kimi-k3` for verification and the provider text default. Prove that a provider fixture with K3 access and no K2 access can create and update a connection and use the current default. M031R tracks retirement of the K2 selectors.
  The K3-only provider fixture reproduced HTTP 422 `provider_key_rejected` before the cutover. The source now selects `kimi-k3` for verification and the provider text default. The same fixture passes connection creation, credential rotation, and omitted-model routing. The initial cutover kept K2 explicit. M031R removed those selections on December 14, 2026.
  The existing Moonshot credential passed account model discovery, connection verification, and exact `kimi-k3` generation through a disposable tenant. The generation returned HTTP 200 and 124 measured tokens (request `FLUZ5TST2INXQLPS4OHBEC6RP3`). The private assignment now uses `MOONSHOT_API_KEY`. Final CI remains pending.

- [-] [B359] (P1) Replace redirected Gemini Developer API model selectors.
  Production advertises `gemini/gemini-3.5-flash` and `gemini/gemini-3.7-flash` as exact models. Google routes those API calls to `gemini-3.6-flash` and `gemini-3.8-flash`, respectively. The Developer API verification and provider text default still select 3.5 Flash. The exact Developer API offering for 3.8 Flash remains disabled under F047. [Google Gemini API deprecations](https://aistudio.google.com/docs/deprecations#gemini-3-models)
  Move verification and the provider default to a qualified exact Developer API offering. Qualify the 3.8 Flash replacement through F047 before migrating its workloads. Validate exact dispatch, compatible controls, price provenance, and bounded migration of saved selections. Scope the cutover to the Developer API and preserve the separately documented Vertex offerings.
  Live disposable-proxy qualification passed key verification and the full reasoning matrix for exact 3.6 and 3.8 Flash. The 3.8 route also passed ordered image input, native schema output, structured WAV recognition, and the direct stored lifecycle. The source selects 3.6 for verification and the default. The startup migration updates both Developer selections with their compatible efforts and preserves Vertex routes, usage, and retained requests. The live harness now accepts Gemini's metered thought tokens in the provider total and tracks returned interaction IDs for cleanup immediately. Final CI remains pending.

- [-] [B358] (P1) Correct the direct DeepSeek Flash model identity.
  Production advertises `deepseek/deepseek-v4-flash` and the catalog uses it for verification and default text. DeepSeek retired the original model and serves that ID with DeepSeek V4.1 Flash 1017. `deepseek-flash` is the documented current API selector. Baidu still lists its own V4 Flash offering. [DeepSeek model details](https://api-docs.deepseek.com/quick_start/pricing/#model-details), [Baidu international model list](https://intl.cloud.baidu.com/en/doc/qianfan/s/7m95lyy43-intl-en)
  Qualify exact `deepseek-flash` dispatch, controls, limits, and applicable price evidence. Migrate direct-provider selections, default, and verification in a bounded operation. Verify that historical usage and the Baidu route retain their correct provider and model identities.
  The authenticated model inventory lists `deepseek-flash` and `deepseek-v4-pro`. The exact Flash route passed key verification and omitted, `none`, `low`, `high`, and `max` text requests through the disposable proxy. The source catalog and bounded migration select the exact route for direct DeepSeek. Local HTTP reproduces the obsolete dispatch and now verifies rejection alongside retained Baidu dispatch. The provider's timed prices are recorded in the retirement guide, and catalog quoting is unavailable for that schedule. Final CI remains pending.

- [-] [B357] (P1) Remove retired Grok Build and reconcile Code Fast selectors.
  Production still advertises `xai/grok-build-0.1`, which xAI shut down on November 19, 2026. The earlier `grok-code-fast-1` migration redirected to Grok Build. Production also exposes `grok-code-fast` and `grok-code-fast-1-0825`. The current targets of all three Code Fast selectors require account-scoped verification. [xAI release notes](https://docs.x.ai/developers/release-notes), [xAI Code Fast migration](https://docs.x.ai/developers/migration/may-15-retirement)
  Remove the retired offering, resolve each Code Fast selector against the current account-visible model inventory, and migrate saved selections to an approved, qualified exact offering. Verify public rejection of retired selectors, successful replacement routing, and retained historical usage and accepted request identities.
  The authenticated inventory returned HTTP 404 for Grok Build, all three Code Fast selectors, and `grok-latest`. The source catalog removes all five. The startup migration selects qualified exact `grok-4.5` for Build and Code Fast and the exact provider default `grok-4.3` for `grok-latest`. Live text passed for both. Focused tests pass current and predecessor migrations, unchanged accounting and request identities, and public discovery and dispatch. Final CI remains pending.

- [x] [B352] (P1) Resolve every browser checkout through current funding admission.
  Evidence: Ordinary resume can open a retained Paddle transaction with cached funding offers after the live gate closes. A saved link resolves the same order through a separate flow that reloads offers.
  Requirements: Use one owned-order checkout resolver. Verify the saved link against the retained transaction. Keep current offers authoritative for each opening, including history and resume, and preserve creation identity, status polling, signed fulfillment, and receipt visibility.
  The browser now uses one resolver for new orders, resume, history, and links. It binds the owned order and checkout to current funding offers before opening Paddle. Terminal status remains readable when checkout is closed.
  The browser regressions first reproduced an overlay opening after offers returned 503 and a preparing history order losing its selection. All 13 payment browser cases pass through the normal application after the correction, including reload of the selected order, ambiguous creation key retention, closed admission, and signed settlement. Independent review cleared the correction.
  The shared B352–B356 validation includes `make test-hosted-payments`, the focused payment runtime tests with race detection, and the frontend static checks in `npm run frontend:lint`. Each passes on the corrected payment implementation.
  The first `CI=1 make ci` passed the first five gates and stopped at frontend static analysis with `brand_icon_catalog_mismatch: families`. The hosted-service fixture reported `Cannot set properties of undefined (setting 'output_token_limit')` for the retired `gpt-4.1` offering. The landing catalog test also expected the retired model.
  The F103 follow-up removes the stale `gpt-4` icon mapping, updates the catalog count to 36 families, and moves current browser selections to retained routes. It preserves migration inputs and historical usage. The ownership migration test initially expected the predecessor text model and now verifies the migrated GPT-6.2 Sol selection. Qualification tests use a current alternate offering to exercise rejection.
  All four affected authenticated browser cases and the 26-case final icon, history, and usage check pass. The broader browser check's sole failure expected the former 37-family count, which passes after correction. Catalog and migration race tests, protocol acceptance, admission race tests, operational harness, controlled provider preflight, frontend lint, and independent review pass.
  The first rerun passed the frontend gate and exposed three more Go fixtures with stale assumptions. GPT-6.2 Sol sent `max_output_tokens:128000` where two omission cases expected no cap. The reasoning rejection case received HTTP 504 and recorded 19 upstream attempts because its selected models accepted the requested efforts. Tests with an unspecified output limit, absent reasoning capability, and a current route with an incompatible effort now pass through the public entry points.
  The remaining Go groups reproduced two migration shape checks returning a nil error, a rollback failpoint stopping in `preflight_openai_cutover`, an obsolete GPT-4 provider card expectation, and reasoning reaching a route the fixture treated as unsupported. The corrected tests use explicit invalid migration records, isolate the capability rollback check, verify the retained families, and inject an actual route without reasoning control. Their focused rerun passes, and all 24 authenticated browser tests pass.
  The next full run passed all Go test groups and reported `uncovered coverage blocks remain` for six migration error paths despite the rounded 100.0% total. The failure fixtures now target the predecessor version read, keyed defaults, connection preloads, and the cutover marker after connection migration. Focused coverage records an execution of each of the six blocks, including a complete predecessor rollback after the marker failure. The retirement race tests and OpenAPI Pages artifact check also pass.
  Final `CI=1 make ci` passed all 15 gates in 836 seconds for B352–B356. Go statement coverage is exactly 100.0% with every block exercised. All 190 frontend browser cases and 24 authenticated browser cases passed. Validation input contents matched before and after the run.
  The change is in the funding checkout module, payment browser tests, application module references, and hosted billing guide.

- [x] [B353] (P2) Generate the early payment URL capture once and protect SDK loading.
  Evidence: Both entry pages contain an independently authored capture script. The SDK adapter checks the URL after making the external script request.
  Requirements: Generate the synchronous inline capture for both entry pages before external script execution. Strip identifiers before storage or validation. Check the current URL before loading and before initializing the SDK.
  Both entry documents now render one synchronous capture from the public shell generator. The continuation reader validates the captured values, and the Paddle adapter checks the URL at the SDK boundary.
  The dirty-URL regression first observed one Paddle SDK request before rejection. The passing browser cases verify that analytics sees clean entry URLs, dirty URLs stop SDK loading, and a URL modified during the SDK download stops initialization and checkout.
  Final CI passed with B352.
  The change is in the public shell generator, browser entry documents, payment continuation module, Paddle adapter, module references, and browser tests.

- [x] [B354] (P1) Select the Paddle API origin from the configured environment.
  Evidence: Production configuration accepts an arbitrary HTTPS API origin even with a live client token. Sandbox also accepts arbitrary remote HTTPS origins.
  Requirements: Select exactly one Paddle origin from the configured environment. Reserve the explicit loopback HTTP origin for controlled sandbox fixtures, with no remote override. Keep one runtime, credentials contract, and separate environment bindings.
  The shared runtime selects the official API origin from the environment. An explicit loopback IP over HTTP remains available for controlled sandbox fixtures.
  Startup tests first reproduced invalid origins reaching database initialization. They now reject overrides in production, remote sandbox origins, and fixture URLs with paths, queries, or fragments. The runtime race tests use both configurations with controlled processor responses and verify the selected origin, one transaction and one 500-cent credit after signed replay, a matching receipt, and rejection of the opposite environment on the retained database.
  The first payment suite run reported `api_base_url is only available for a sandbox loopback HTTP origin` before reaching the qualification guard for API overrides. The corrected test uses a valid loopback fixture and passes through the guard. The change is in payment runtime configuration, Go payment and qualification tests, and the hosted billing guide.
  Final CI passed with B352.

- [x] [B355] (P1) Keep Paddle requests at the selected origin.
  Evidence: The shared application HTTP client uses the default redirect policy. A redirected request can leave the configured origin and a redirect can replay a transaction POST.
  Requirements: Stop redirects at the existing transport boundary. Preserve the one dispatch intent and reconcile an uncertain outcome without repeating creation.
  The shared Paddle HTTP client stops redirects. The order retains its original dispatch intent for reconciliation.
  The first runtime test observed one redirected request per case. The passing race test covers GET 302 and POST 307 and 308, verifies zero requests to the redirect destination, and confirms that reconciliation does not repeat creation.
  Final CI passed with B352.
  The change is in the hosted payment runtime, its controlled HTTP tests, and the hosted billing guide.

- [x] [B356] (P2) Apply the saved funding intent boundary to each checkout entry.
  Evidence: Malformed stored intent disables click actions but automatic link and history handlers can replace it.
  Requirements: Verify saved intent before accepting any checkout action. Preserve the stored intent and linked order while the session state is invalid.
  The funding component validates saved intent before accepting any entry action for the account.
  The two browser cases first reproduced history and link actions suppressing the intent error. The passing regressions verify preservation of the intent and link, no checkout activity, and continued access to history.
  Final CI passed with B352.
  The change is in the funding checkout module, its browser tests, and the hosted billing guide.

- [x] [B344] (P1) Keep live funding closed until the Paddle destination is verified.
  Evidence: With payment processing configured, the live runtime exposes funding offers before the Paddle destination is active. The controlled runtime reproduced HTTP 200 where the closed checkout requires 503.
  Resolution: The production config leaves `payments.checkout_enabled` false. The signed webhook and event worker run independently of checkout admission and delivery. The activation handoff requires positive signed delivery before opt-in.
  Validation: The normal service returns 503 for offers and creation, leaves a queued order undispatched, rejects an unsigned event, and settles a signed refund while checkout is closed. The opt-in service still creates and fulfills a funding order. The CLI rejects a nonboolean gate. CI found a checkout cancellation fixture that reported `runtime did not start its financial read`. The shared full-payment fixture now opts in explicitly so cancellation and recovery still exercise checkout delivery.
  Final validation: Local `CI=1 make ci` passed all 15 gates for B344 through B351 in 881 seconds, with 100.0% Go statement coverage, 190 frontend browser cases, and 21 authenticated browser cases.
  Files: Payment runtime, funding-order handlers, router, CLI config, production config, Paddle test fixture, OpenAPI reference, and activation and billing guides.

- [x] [B345] (P2) Defer events with corrupt retained payment observations.
  Evidence: Equal-revision payment events with a digest mismatch or undecodable retained evidence aborted the ordered inbox batch.
  Resolution: Defer the affected event with `transaction_observation_integrity`. Its regular retry schedule and retained reason allow reconciliation while later events continue.
  Validation: Signed lifecycle and refund events leave the affected account unchanged, a later completion credits another account, and the deferred event applies after evidence repair at its scheduled retry time.
  Files: Payment state and processing code, payment protocol fixtures, inbox regression, and billing guide.

- [x] [B346] (P2) Allow switching between known funding orders.
  Evidence: After an overlay closed, selecting another known pending order left the browser on the first order.
  Resolution: History and checkout links can select another known order. An unresolved order creation retains its original idempotency key.
  Validation: The browser switches between retained orders without another order creation and preserves the original key for an ambiguous creation.
  Files: Browser funding checkout module, application module revisions, and payment browser tests.

- [x] [B347] (P2) Remove payment link identifiers before analytics scripts run.
  Evidence: With the external continuation bootstrap blocked, Google Analytics and LoopAware saw `funding_order_id` and `_ptxn` in the current URL.
  Resolution: Both browser entry documents capture and strip the parameters inline before loading external scripts.
  Validation: The rendered-page check verifies matching inline capture, and controlled Google Analytics and LoopAware scripts observe clean URLs with the former bootstrap URL blocked. Initial CI reported `paymentContinuationBootstrap.js: No such file or directory` when the fixture copied the deleted source from the index. The installed Gateway check passes with the obsolete bootstrap removed from the working tree.
  Files: Browser entry HTML, application module revisions, static-page and browser tests, and the installed Gateway fixture that copies tracked working-tree files.

- [x] [B348] (P2) Run local startup preparation on Python 3.9.
  Evidence: Python 3.9.6 raises `TypeError: unsupported operand type(s) for |` while importing the non-payment configuration renderer, before `make up` starts Compose.
  Resolution: Postpone annotation evaluation in the renderer.
  Validation: The renderer and controlled `make up` and `make down` contracts pass with Python 3.9.6 selected as the host `python3`.
  Files: `scripts/render_nonpayment_config.py`.

- [x] [B349] (P2) Use portable Cerebras limits for unclassified connections.
  Evidence: The router dispatched an omitted output cap as 40,960 tokens, above the 32,768-token Free Trial ceiling. The shared connection accepts keys without tier classification.
  Resolution: Declare 32,768 output tokens and 65,536 context tokens for the shared offering. The explicit paid qualification harness retains its separate scope.
  Validation: Discovery and explicit and omitted cap tests verify the portable limits. Qualification budget tests use the current catalog and still enforce admission and settlement.
  Files: Provider catalog, Cerebras guide, router and protocol tests, and qualification budget tests.

- [x] [B350] Document the actual DashScope 27B output limit.
  Evidence: The model guide described a 65,536-token ceiling for 27B. The active catalog and router use 131,072.
  Resolution: Document Flash and 27B independently with their accepted ranges and exact caps on omission.
  Validation: Router tests verify 65,536 for Flash and 131,072 for 27B on omission.
  Files: Qwen model guide and output ceiling tests.

- [x] [B351] (P2) Preserve paid checkout confirmation during dashboard startup.
  Evidence: Final CI reached the authenticated browser suite and received HTTP 200 for the paid order and its matching checkout. A subsequent startup render replaced the funding widget. The browser expected `Payment verified: paid` and found `Choose funding amount` instead. Twenty other authenticated cases passed.
  Requirements: Keep the owned payment link available until the dashboard's initial funding widget can show the verified status. Preserve checkout ownership and duplicate-order protection.
  Resolution: Preserve the initial disabled routing controls and mount billing widgets on the completed dashboard render.
  Validation: Holding the real initial assignments response reproduced an early checkout mount. The regression now keeps checkout unmounted until startup completes and verifies the paid confirmation. An initial fix delayed all controls and failed the existing held tenant profile test with `element(s) not found`. After narrowing the startup change to billing widgets, all 21 authenticated browser cases and seven related management browser cases passed.
  Files: `site/assets/llm-proxy/js/ui/connectionDashboard.js` and `tests/blackbox/hosted-payments.spec.js`.

- [x] [B343] Isolate non-payment runtimes from production Paddle configuration.
  Evidence: F101 final CI reproduces provider-harness generated configuration retaining `api_key:` and all three production payment placeholders. Local Compose also mounts that production configuration while its scoped environment excludes payment inputs; the tagged recovery fixture copies the same block.
  Requirements: Explicitly disable payments in provider qualification, local Compose, and non-payment recovery fixtures. Keep production payment configuration and the explicit local payment protocol scenarios intact. Preserve all other service configuration.
  Validation: The two provider output tests failed with retained production payment fields before correction. Renderer output and invalid-input tests pass (0.708s); local startup/shutdown, regeneration, and isolated Compose contracts pass (3.526s); all provider config cases pass (0.582s). Controlled provider preflight and tagged recovery CLI pass (2.051s recovery), with payments and unused qualification budgeting explicitly disabled in that fixture. Strict Python lint, formatting, shell syntax, and diff checks pass. Independent review cleared the current-layout renderer and failure propagation. Selected final CI passed with F101.
  Final validation: Local `make ci` passed all 15 gates in 958 seconds with exact 100.0% Go statement coverage, 190 frontend browser tests, and all 19 authenticated browser cases. Source content was unchanged throughout the gate.


- [x] [B342] Keep static public footers within the narrow viewport.
  Evidence: F101's Chromium at 390px purchase-page check reproduces document overflow when shared UI loading fails. The static footer uses 100% content width plus horizontal padding. Independent review confirmed the layout cause.
  Resolution: Include padding within the footer width. Validate public purchase and legal pages with external scripts blocked and the hydrated public shell separately. Final CI passed with F101.
  Final validation: Local `make ci` passed all 15 gates in 958 seconds with exact 100.0% Go statement coverage, 190 frontend browser tests, and all 19 authenticated browser cases. Source content was unchanged throughout the gate.


- [x] [B341] (P2) Align qualification budget fixtures with current catalog limits.
  Resolution: Qualification fixtures use a 140000-microUSD concurrency cap and 139993 settled remainder, preserve one-request admission and isolation, reject oversized catalog defaults before explicit-128 success, and test excessive input at the frozen ceiling plus one. Failure cleanup releases blocked handlers.
  Evidence: The remaining Go group times out at `TestQualificationBudgetXA1DConcurrentCapAndTenantIsolation` waiting for upstream entry. Its existing explicit 128-token request now requires 129,953 microUSD against the current Cerebras context and rates, exceeding the old 70,000 fixture cap.
  Requirements: Preserve one admitted active request, rejection of a concurrent selected-tenant request, isolation of the other tenant, and exact settlement. Report premature HTTP completion instead of waiting indefinitely for upstream entry.
  Validation: Independently reviewed the reservation math. Actual premature HTTP completion and omitted-limit rejections reproduce before correction. Complete XA1D focused race checks pass in 74.535 seconds. The remaining-group run found an excessive-input fixture within the new context; ceiling-plus-one boundary checks pass with race detection in 7.496 seconds. Cleanup and final review are clear.
  Final validation: Final local `make ci` passed all 15 gates in 799 seconds, with exact 100.0% Go statement coverage, 188 frontend browser cases, and all 13 authenticated browser cases.

- [x] [B340] (P2) Align Gemini routing acceptance with automatic output sizing.
  Resolution: Gemini polling acceptance requires only the exact catalog-selected default output allowance and preserves response, polling, and deletion assertions.
  Evidence: Focused real HTTP routing fails `generation_config must be omitted by default: map[max_output_tokens:65536]`. The current router and canonical API contract select the catalog ceiling for an omitted allowance.
  Requirements: Verify the exact default output allowance while preserving Gemini polling, response usage, and cleanup assertions.
  Validation: Bounded independent review confirmed other omission assertions remain valid. Exact Gemini default, polling, and cleanup checks pass with race detection.
  Final validation: Final local `make ci` passed all 15 gates in 799 seconds, with exact 100.0% Go statement coverage, 188 frontend browser cases, and all 13 authenticated browser cases.

- [x] [B339] (P2) Include the active DashScope 27B offering in media catalog acceptance.
  Resolution: Exact active model sets, family labels, media projections, and HTTP image limits include DashScope 27B. Browser acceptance requires its presence without changing the persisted Flash default.
  Evidence: F087 final CI passed hosted payments but failed `TestDashScopeMediaCatalog` with `image offerings=4`; the current catalog enables `dashscope/qwen3.8-27b` alongside the three existing image offerings.
  Requirements: Verify all four exact DashScope image models, current management model families, and public media projections. Preserve catalog activation, limit values, sources, and dates.
  Validation: Include 27B in existing real HTTP image-count and data-URI boundary tests, then run focused race checks and final CI.
  Final validation: Final local `make ci` passed all 15 gates in 799 seconds, with exact 100.0% Go statement coverage, 188 frontend browser cases, and all 13 authenticated browser cases.

- [x] [B338] (P2) Regenerate the API reference after canonical output allowance edits.
  Resolution: The generated API reference and source digests now match the existing canonical output-allowance descriptions; source edits were preserved.
  Evidence: F087 final CI passed its first five gates, then frontend static analysis failed with `openapi_docs_out_of_date`. Existing canonical OpenAPI edits change three output allowance descriptions without their generated page.
  Requirements: Regenerate the API reference from the current canonical source and preserve the source edits.
  Validation: Run the existing generator, frontend static analysis, Pages artifact acceptance, and final CI.
  Final validation: Final local `make ci` passed all 15 gates in 799 seconds, with exact 100.0% Go statement coverage, 188 frontend browser cases, and all 13 authenticated browser cases.

- [x] [B337] (P1) Accept generated Paddle checkout links after account setting changes.
  Resolution: Revision equality excludes generated checkout URL values while preserving checkout presence, raw evidence, and all financial fields. The newly configured and original refunded orders reconcile and restore with zero differences.
  Evidence: F087 changed the sandbox default link from PoodleScanner to LLM Proxy. Paddle's API immediately reports the new `checkout.url` for the original refunded transaction while keeping its `updated_at` unchanged. Native reconciliation rejects it as `processor_snapshot_conflict`.
  Requirements: Exclude the generated checkout URL from canonical transaction-revision comparison. Preserve full retained evidence and digests, original money, captures, identity, lifecycle, and independently ordered refund history.
  Validation: Reproduce through HTTP-backed payment reconciliation before and after a generated-link change, including refunded transactions, signed lifecycle events, replay, and unchanged balances. Retry the actual retained sandbox orders after correction.
  Final validation: Final local `make ci` passed all 15 gates in 799 seconds, with exact 100.0% Go statement coverage, 188 frontend browser cases, and all 13 authenticated browser cases.

- [x] [B336] (P1) Separate Paddle transaction revisions from computed refund totals.
  Resolution: Processing and reconciliation share transaction-revision comparison without computed refund aggregates, retain complete evidence, and independently verify adjustment history. Actual partial and full refund checkpoints have zero differences.
  Evidence: F087 partial approval changes only transaction `details.adjusted_totals` and `details.adjusted_payout_totals`, while `updated_at` stays at the original completion revision. After B335, full-snapshot equality rejects the approved adjustment as `financial_state_conflict`. Payment reconciliation repeats the same incorrect equality rule.
  Requirements: Preserve complete raw evidence and digests. Exclude only the represented computed adjusted totals from equal-revision transaction comparisons. Keep strict original transaction identity, lifecycle, money, capture, revision ordering, and independent adjustment-history checks.
  Validation: Hold the transaction revision constant through pending and approved refunds. Verify one principal reversal, replay and restart, exact public balances and receipts, and zero reconciliation differences. Reject corrupt retained evidence and uncorroborated or regressed adjustment history.
  Final validation: Final local `make ci` passed all 15 gates in 799 seconds, with exact 100.0% Go statement coverage, 188 frontend browser cases, and all 13 authenticated browser cases.

- [x] [B335] (P1) Accept signed retained fees in Paddle adjusted transaction evidence.
  Resolution: Adjusted retained-fee parsing accepts canonical signed evidence while customer principal and adjustment validation remain unsigned. Actual approved refunds settle correctly.
  Evidence: During F087, Paddle approved partial refund `adj_01m7senfqge4svqcphbg8c4hvt`. The transaction API reports adjusted `retained_fee: "-31"`; the adjustment itself reports `retained_fee: "31"`. The unsigned transaction-fee validator leaves the event in `adjustment_evidence_unavailable` and preserves its pending hold.
  Requirements: Accept canonical signed integer evidence for the adjusted transaction retained fee. Preserve unsigned customer principal, tax, fee, and adjustment validation, exact evidence retention, and corroborated refund calculations.
  Validation: Reproduce through signed HTTP events and public balances and receipts. Verify the approved principal reversal, malformed fee rejection, replay, and restart. Resume F087 against the existing transaction and refund.
  Final validation: Final local `make ci` passed all 15 gates in 799 seconds, with exact 100.0% Go statement coverage, 188 frontend browser cases, and all 13 authenticated browser cases.

- [x] [B334] (P1) Accept matching Paddle snapshots across webhook timestamp precision.
  Resolution: Webhook/API comparison uses microsecond revision ordering with the conflicting-state safeguard; original evidence remains exact. Actual sandbox delivery and replay grant funds once.
  Evidence: F087 actual sandbox transaction `txn_01m7se638xj3fjwx2ge41fzgmp` completed, but its webhook reports `2026-11-19T08:20:47.02610139Z` and the transaction API reports `2026-11-19T08:20:47.026101Z`. Exact revision ordering leaves the verified event in `transaction_snapshot_stale`, the order pending, and funds unavailable.
  Requirements: Compare webhook and transaction API revisions at microsecond precision. Preserve original evidence, exact financial digests, capture validation, and retained API revision ordering. Reject an earlier API status that conflicts with its webhook within the same microsecond.
  Validation: Reproduce through signed HTTP events and public financial reads. Verify one credit after replay and restart, older revisions, conflicting states, and changed financial evidence. Resume the retained F087 transaction after correction.
  Final validation: Final local `make ci` passed all 15 gates in 799 seconds, with exact 100.0% Go statement coverage, 188 frontend browser cases, and all 13 authenticated browser cases.

- [x] [B333] (P2) Disable prepaid balance actions during automatic refresh.
  Goal: Make financial-history controls reflect whether their handler can accept input.
  Evidence: PR 368 run 44064613419 passes all 188 frontend cases but fails the hosted payment browser flow at `hosted-payments.spec.js:64`. The history click occurs while the balance refresh sets `busy`; the existing button remains enabled and the handler drops the click.
  Requirements: Synchronize existing controls and busy accessibility state during background reads, preserve edits and focus, and keep the current refresh interval and test deadlines.
  Resolution: Automatic balance reads synchronize existing action buttons and accessibility busy state before awaiting the response, then restore controls without replacing focused inputs. The application module graph advances to `20261117b333`.
  Validation: The controlled real-browser regression first failed with `Expected: disabled; Received: enabled`. The corrected refund flow preserves the spending-limit draft and focus. Final local `make ci` passed all 15 gates in 769 seconds with 100.0% Go statement coverage, 188 frontend browser cases, and all 13 authenticated browser cases. Hosted run 44064613419 remains failed on pre-patch commit `efba8181`; its backend jobs passed and the payment-history case was the sole root failure. Hosted validation of this patch requires a new run after publication.

- [x] [B330] (P2) Keep qualification database mechanisms inside the persistence boundary.
  Goal: Apply the repository persistence contract to the qualification journal.
  Evidence: `TestPersistenceBoundaryOwnsDatabaseMechanisms` rejects its SQLite opener, integrity SQL, and no-op locks in qualification workflow files.
  Requirements: Move mechanisms into existing connection and transaction helpers while preserving journal behavior and transaction ownership.
  Resolution: Qualification connections and integrity SQL now use `managed_store_connections.go`; named registry and budget locks use `managed_store_transactions.go`. Workflow transactions and errors are preserved.
  Validation: Persistence-boundary, complete qualification-budget, focused race, static-analysis, and formatting checks pass. Final `make ci` passed all 15 gates in 809 seconds with 100.0% Go statement coverage.

- [x] [B331] (P2) Reconcile Gemini routing acceptance with current lifecycle declarations.
  Evidence: The final Go shard failed `TestProviderRoutingEnumeratesConfiguredTextRouteCapabilities`: `gemini-3.5-flash-lite` declares `synchronous_completion`, but the test requires `pollable_resource` for every Gemini offering.
  Requirements: Verify synchronous Flash-Lite and stored background Gemini routes through real HTTP, including request flags and cleanup. Preserve runtime catalog activation.
  Resolution: Route acceptance distinguishes Flash-Lite synchronous POST-only requests from stored background Gemini requests and verifies exact request flags and cleanup paths.
  Validation: The focused routing test reproduced `synchronous_completion want=pollable_resource` before the correction. Routing and current Gemini acceptance pass with race detection. Final `make ci` passed all 15 gates in 809 seconds with 100.0% Go statement coverage.

- [x] [B332] (P2) Scope Qwen acceptance to exact provider offerings.
  Evidence: The final Go shard failed `TestQwenCurrentHTTP`, `TestQwenCurrentImages`, `TestQwenCurrentCatalog`, and `TestQwenCurrentFlashActivation` for `qwen3.8-27b`, including HTTP 400, unexpected reasoning efforts, and discovery of a model the tests classify as unqualified.
  Requirements: Activate only the intended DashScope candidates in the isolated test catalog. Scope capability, price, and discovery assertions to exact provider/model pairs; preserve production activation and shared Cerebras discovery.
  Resolution: The test catalog explicitly activates DashScope offerings. Capability and price lookups include the provider; discovery parses provider-qualified routes. An authorized Cerebras tenant preserves 27B discovery while a DashScope 27B request is rejected before dispatch.
  Validation: `make test-qwen-current` reproduced all four failures, then passed after the corrections. Qwen, Gemini routing, and Cerebras client acceptance pass with race detection. Final `make ci` passed all 15 gates in 809 seconds with 100.0% Go statement coverage. Browser validation passed 188 frontend and 13 authentication cases.

- [x] [B329] (P2) Validate public provider counts against the canonical catalog.
  Goal: Keep CLI and real HTTP acceptance aligned with current provider discovery.
  Evidence: Final CI failed with `root_test.go:476: provider count=19 want=18`; the HTTP/OpenAPI test also failed with `public capability providers=19 want=18`.
  Requirements: Compare returned counts with the canonical fixture catalog, retaining response validation and public limit assertions.
  Resolution: CLI and real HTTP assertions derive the expected provider count from the canonical catalog.
  Validation: Both corrected public-entry-point checks pass with race detection. Final `make ci` passed all 15 gates in 809 seconds with 100.0% Go statement coverage.

- [x] [B328] (P2) Supply the inactive qualification budget in the installed Gateway fixture.
  Goal: Keep selected-manifest qualification self-contained after the budget input became part of the deployment contract.
  Evidence: Final `make ci` failed at `TestOperationalInstalledGatewayPlansCurrentTrackedManifest` with `manifest.environment.private_inputs[5]: undefined environment reference LLM_PROXY_QUALIFICATION_BUDGET`.
  Requirements: Clear inherited budget policy and supply the canonical `null` value in the synthetic fixture environment. Include the policy input in manifest and local API environment assertions.
  Resolution: The fixture clears inherited policy and supplies `LLM_PROXY_QUALIFICATION_BUDGET=null` through its own environment file. Current manifest and scoped API environment assertions include that input.
  Validation: `make test-installed-gateway` and the manifest/local-environment checks pass, including focused race runs. Final `make ci` passed all 15 gates in 809 seconds with 100.0% Go statement coverage.

- [x] [B326] (P2) Release qualification reservations after proven admission rejection.
  Goal: Preserve the allowance when the initial generation never reaches the provider.
  Requirements: Release the reservation atomically, preserve the admission error, and avoid suspension. Retain reservations for failed observations of already dispatched work.
  Resolution: Proven initial non-dispatch settles at zero cost and atomically restores the reservation. Failed polls retain existing work; failed release writes roll back and suspend.
  Validation: Real-admission regressions first held 65,072 microUSD and suspended without provider work. Queue rejection, waiting expiry, subsequent generation, release-write rollback, and pending-poll checks pass with race detection. Final `make ci` passed all 15 gates in 809 seconds with 100.0% Go statement coverage.

- [x] [B327] (P2) Inspect qualification accounting in one database snapshot.
  Goal: Prevent concurrent reservations or settlements from appearing as journal corruption.
  Requirements: Read and validate state and collect operator output in one consistent transaction.
  Resolution: Operator actions validate state, accounting, and output within one journal transaction. Mutations obtain the write lock before reading.
  Validation: Deterministic reservation and settlement commits reproduced false conservation errors and mixed output before the fix. Snapshot and operator rollback checks pass with race detection. Final `make ci` passed all 15 gates in 809 seconds with 100.0% Go statement coverage.

- [-] [B325] (P2) Make shared rate-limit acceptance independent of incidental SQL time.
  Goal: Verify one shared limiter across text and dictation through real HTTP without relying on both operations finishing inside a 120 ms wall-clock window.
  Evidence: CI correctly admitted the second operation without delay after response and SQLite work consumed the interval. Holding the first provider response beyond that interval reproduced the same missing-log assertion.
  Requirements: Inject the existing scheduler clock through an optional Go-only dependency, retain the system clock as the canonical default, and advance synchronized test time after observable rate-wait entry. Preserve production limits, context cancellation, and other real-clock coverage.
  Validation: Independent review approved the timing seam. The selected real HTTP case passes 20 consecutive race runs; broader admission/rate race checks, changed-statement coverage, static analysis, and formatting pass. Final CI remains pending.

- [-] [B324] (P1) Disable connection buttons while tenant data load.
  Goal: Show connection selection as available only when its existing handler can accept the input.
  Evidence: A controlled browser check clicked an enabled-looking ElevenLabs connection during hydration. The existing busy guard ignored the click; completion selected its normal first attached media connection and the expected speech task was absent.
  Requirements: Make connection-name buttons follow busy state in rendered markup and updates to existing controls. Retain the existing handler guard, tenant ownership checks, and routing defaults.
  Validation: The real-browser regression reproduces the enabled-state mismatch. Controlled busy-state selection, three related UI cases, 17 model-task cases, and static checks pass. Independent review is clear. Final CI remains pending.

- [-] [B323] (P1) Recover dashboard bootstrap after a rate-limited configuration read.
  Goal: Open the authenticated dashboard after a transient public configuration failure without a manual reload.
  Evidence: The deployed configuration endpoint returned HTTP 429 with Retry-After 6; later configuration and shared authentication succeeded, but the application cached the rejected promise and never requested its account.
  Requirements: Honor the server deadline across coalesced recovery events, retain terminal schema errors, cancel obsolete work on sign-out/disposal, and keep MPR UI as the authentication authority.
  Validation: The focused real-page regression reproduced the permanent error state before the fix. Recovery, authentication, and rendered module-revision checks pass, including 14 final browser/renderer cases and 17 model-task cases. Independent review found no unresolved source issue. Final CI remains pending.

- [x] [B322] (P2) Prepare alignment recovery fixtures before replacement workers start.
  Goal: Make accepted-output recovery qualification deterministic.
  Evidence: The recovery fixture starts a replacement worker before dropping its publication-failure trigger and expiring the prior claim; CI observed an unexpected terminal uncertain state.
  Requirements: Change the trigger and claim only after the original router closes and before the replacement router starts. Preserve the five-second test deadline and all production recovery behavior.
  Resolution: A test-only restart callback prepares the trigger and expired claim while the original router is closed, then starts one replacement runtime. Production recovery behavior and the five-second deadline are unchanged.
  Validation: The recovery test passed 100 repetitions; the final non-hosted Go shard passed. Full `make ci` passed all 15 gates with 100.0% Go statement coverage in 781 seconds.

- [x] [B321] (P1) Retain incomplete response reasons and reasoning-token diagnostics.
  Goal: Diagnose Qwen incomplete responses without treating every interruption as output exhaustion.
  Requirements:
  - Continue ordinary text only when the provider reports `max_output_tokens`.
  - Retain safe provider incomplete reasons and nullable reasoning-token counts in request logs and durable usage events.
  - Preserve unknown measurements, reported zero, existing usage totals, and historical rows through startup migration.
  Resolution: Reason-specific classification, safe incomplete reason codes, and nullable reasoning counts now survive provider-attempt logs and durable usage records. Startup migration preserves historical nulls; public API and SDK usage shapes are unchanged.
  Validation: Public HTTP diagnostics, structured failures, continuation aggregation, database reopen, upgrade, and migration rollback checks passed. Full `make ci` passed all 15 gates with 100.0% Go statement coverage in 781 seconds.

- [x] [B320] (P0) Match the API route configuration policy to its shared provider.
  Goal: Reconcile the API route with the current Caddy execution policy.
  Evidence: Gateway v9.2.0 rejects v1.12.9 with `deployment_graph.configuration_policy_conflict`.
  The route inherits application defaults that differ from the current Caddy provider policy.
  The provider policy from iRoom v1.0.39 reproduces its current stored fingerprint exactly.
  Source: https://github.com/MarcoPoloResearchLab/iroom/blob/v1.0.39/.mprlab/deploy/resources.yml
  Requirements:
  - Declare the matching deployment policy on `llm-proxy-public-api` only.
  - Keep the application-wide timeouts and polling unchanged.
  - Preserve the Gateway policy guard and current route identity.
  Implementation: The route now declares the matching timeout and polling values.
  Regression assertions cover inherited mismatch, scoped equality, root scope isolation, and changed timeout or polling values.
  Independent source review and the focused Gateway regression passed.
  Validation: The focused Gateway regression and full application CI passed.
  All 15 CI gates passed in 737 seconds with 100.0% Go statement coverage.
  Publication and production activation have separate results.

- [x] [B319] (P0) Preserve the deployed API route identity.
  Goal: Reconcile the current API route without an unintended removal.
  Evidence: Gateway v9.2.0 rejects removal of `llm-proxy-public-api` during deployment of v1.12.8.
  The manifest names the same route `public-api` instead.
  Current state retains `llm-proxy-public-api` on `tutosh` with the same hostname and upstream.
  Requirements:
  - Keep `llm-proxy-public-api` as the route ID.
  - Preserve the declared hostname, upstream, access policy, and TLS configuration.
  - Preserve Gateway removal guards for shared configuration.
  - Add no compatibility mapping or migration.
  Implementation: The manifest and repository contract test now require the stable route ID.
  Gateway regression coverage distinguishes stable identity from an unverified route removal.
  Cases cover native stdio and Ansible, single and set admission, and missing and stale observations.
  Independent source review and the focused Gateway regression passed.
  Validation: The focused Gateway regression and full application CI passed.
  All 15 CI gates passed in 737 seconds with 100.0% Go statement coverage.
  Publication and production activation have separate results.

- [x] [B318] (P2) Return the specified media errors from quoted execution.
  Goal: Return HTTP 429 for capacity rejection and HTTP 410 for expired media results.
  Evidence: Quoted execution returns HTTP 503 for each condition.
  Requirements:
  - Return the typed media error code and the specified HTTP status.
  - Keep the same quote and prevent repeated provider calls.
  Validation: Add HTTP regression tests and run `make test-hosted-quotes` and `make ci`.
  Resolution: Quoted execution now uses the media error handler for capacity rejection and expired results.
  Validation result: HTTP tests first failed with HTTP 503 instead of HTTP 429 and HTTP 410.
  The quote tests passed with race detection after the correction.
  Final `make ci` passed all 15 gates in 747 seconds with 100.0% Go statement coverage.

- [x] [B317] (P1) Use the current Gateway v9 lifecycle commands.
  Goal:
  Make the repository lifecycle targets call the installed Gateway command contract.
  Evidence:
  The Makefile sends `app-release`, `app-publish`, and `app-deploy`.
  Installed Gateway v9 exposes `release`, `publish`, and `deploy` instead.
  Requirements:
  - Send the current command name and exact application root for each lifecycle target.
  - Preserve operator selection, executable paths with spaces, and native failure diagnostics.
  - Document the installed runtime as the lifecycle authority.
  Validation:
  - Confirm that the command integration test fails before the Makefile correction.
  - Installed Gateway integration passed after the correction.
  - Final `make ci` passed all 15 gates in 856 seconds with 100.0% Go statement coverage.
  Resolution:
  The Makefile now sends `release`, `publish`, and `deploy` with the exact application root.
  Integration checks preserve operator selection, executable paths with spaces, and native command failures.
  The lifecycle documentation now identifies the installed Gateway v9 commands.
  The Governor checker still requires retired command prefixes. Its three command errors conflict with the verified installed runtime contract.

- [!] [B316] (P1) Reuse the deployed HTTP endpoint for runtime readiness.
  Goal:
  Preserve runtime health observation through the selected manifest transition.
  Evidence:
  The deployment planner probes `runtime-llm-proxy-readiness` against the existing v1.12.4 container.
  That alias does not resolve. The public API returns HTTP 200 from `/healthz`.
  The existing `http` endpoint declares `llm-proxy:8080` with the same health contract.
  Requirements:
  - Reference `http` from the service readiness declaration.
  - Remove the additional readiness endpoint.
  - Preserve the private LAN endpoint and HTTP health status contract.
  - Keep pending-resource protection and retained deployment records intact.
  Validation:
  - Confirm that the readiness test fails before the manifest correction.
  - Validate the edited manifest with the installed Gateway planner and repository CI.
  - Verify the production pending-resource result after the corrected source reaches its required lifecycle state.
  Current result:
  The readiness contract test failed before the manifest correction and passed after the correction.
  The installed Gateway v9 planner accepted the edited manifest in an isolated integration fixture.
  Production verification stopped before graph inspection with `repository requires a clean master synchronized with origin/master`.
  The live planner has not evaluated the corrected manifest against the pending graph.
  Local validation:
  Final `make ci` passed all 15 gates in 856 seconds with 100.0% Go statement coverage.
  Blocked: Production planning requires the corrected source in clean, synchronized `master` and its current release records.

- [x] [B315] (P1) Permit the qualified HeyGen avatar video origins.
  Goal:
  Download completed avatar videos from the current exact provider origins.
  Evidence:
  Read-only account observations found 41 completed videos on `https://files2.heygen.ai`.
  They also found 15 completed videos on `https://resource2.heygen.ai`.
  The checked-in avatar transport and origin allocation omit both origins.
  Requirements:
  - Add both exact HTTPS origins to `avatar_video` only.
  - Keep the existing origins and all other transport scopes unchanged.
  - Give each new origin four active requests and 24 queued requests.
  - Increase the global admitted budget from 596 to 652 for these exact allocations.
  - Keep all other capacity limits unchanged.
  Validation:
  Load the checked-in provider catalog and origin allocation without fixture changes.
  Use the public gateway HTTP API with only the outbound network transport replaced.
  Verify both downloads and reject unknown, lookalike, and HTTP origins before transport.
  Complete focused HeyGen and source config contract tests.
  Result:
  The public HTTP regression passed with both checked-in contracts unchanged in the test.
  Both qualified downloads completed. Unknown, lookalike, and HTTP origins did not reach the network transport.
  Catalog and startup failures were captured before the exact config corrections.
  `make test-heygen`, `make test-provider-catalog`, and the focused upstream admission target passed.
  The primary agent owns complete CI and production activation.


- [x] [B314] (P1) Poll the native HeyGen video status `waiting`.
  Goal:
  Continue an accepted native video operation until its terminal result.
  Evidence:
  The current HeyGen audio-to-video guide specifies status `waiting` after acceptance.
  The avatar status reader rejects that status as an uncertain result.
  Requirements:
  - Treat status `waiting` as nonterminal.
  - Keep the native provider identifier and the existing polling interval.
  - Keep one native submission through the status sequence.
  Validation:
  Use the public gateway HTTP API with native GET statuses `waiting`, `processing`, and `completed`.
  Verify the completed output and one native submission.
  Result:
  Public HTTP tests passed for both provider identities through all three GET statuses.
  The video output completed with one native video submission.
  `make test-heygen` passed. All affected functions have 100 percent statement coverage.
  The primary agent owns complete CI and production activation.


- [x] [B313] (P1) Accept the current HeyGen WAV receipt MIME type.
  Goal:
  Complete native WAV uploads without changing the public asset MIME type.
  Evidence:
  The qualified upload returned HTTP 200 with the exact input size and a valid native asset identifier.
  Its receipt MIME type was `audio/x-wav`. The public input MIME type was `audio/wav`.
  Requirements:
  - Keep the outbound multipart MIME type `audio/wav`.
  - Compare WAV receipts with the current native MIME type `audio/x-wav`.
  - Keep all other MIME comparisons exact.
  - Keep native identifiers and credentials private.
  Validation:
  Use the public gateway HTTP API with a local native protocol server.
  Verify the public MIME type, exact bytes, and strict receipt comparisons.
  Complete focused HeyGen tests and affected function coverage.
  Result:
  The public HTTP regression passed with the qualified native WAV receipt.
  The public MIME type and outbound multipart MIME type stayed unchanged.
  Invalid WAV and non-WAV receipt MIME types were rejected.
  `make test-heygen` passed. All affected functions have 100 percent statement coverage.
  The primary agent owns complete CI and production activation.


- [x] [B312] (P1) Synchronize the live harness termination test.
  Goal:
  Verify owned proxy cleanup after harness termination without a fixed request delay.
  Evidence:
  Release CI stopped before the preflight marker after 5.01 seconds.
  The test used the help-command deadline for complete preflight startup.
  Its request fixture also used a fixed two-second delay before completion.
  The release output does not identify which startup operation consumed the deadline.
  Requirements:
  - Use the local credential fixture for the termination scenario.
  - Wait for an explicit request marker and confirm that the owned proxy is alive.
  - Send SIGTERM before the fixture request can complete.
  - Release the request explicitly and require exit status 143.
  - Verify owned proxy cleanup and retain the five-second shutdown deadline.
  - Keep the separate normal preflight cleanup scenario.
  Deliverables:
  - A request handshake in the fixture and a synchronized termination test.
  - The existing orchestration deadline for startup, separate from the shutdown deadline.
  Validation:
  - The revised test failed before the fixture handshake existed.
  - The corrected cleanup target passed in 1.221 seconds.
  - All live operation contract tests passed in 20.685 seconds. The cleanup race check passed in 2.395 seconds.
  - Final `make ci` passed all 15 gates in 788 seconds with 100.0% Go statement coverage.
  - All 172 frontend browser tests and 13 TAuth browser tests passed.
  Resolution:
  The fixture now holds verification until the test sends SIGTERM and explicitly releases the request.
  The test confirms that its owned proxy is alive before termination and absent after exit status 143.
  Startup uses the existing orchestration deadline. Shutdown retains its five-second deadline.
  The runtime harness and separate preflight cleanup scenario are unchanged.

- [ ] [B311] (P1) Correct the intermittent Python build stall.
  Goal:
  Make the Python package build complete during release validation.
  Evidence:
  The October 29 release stopped at `Building llm-proxy-client` for several minutes.
  Gateway then stopped Python static analysis with process status 124.
  Two separate `make python-lint` runs also stopped at the package build.
  A process sample shows Python inside `os.write` during `get_requires_for_build_editable`.
  The sample does not identify the file descriptor or the Python call stack.
  Subsequent builds passed, including 60 builds with Python traceback capture enabled.
  Five package contract tests passed. Git input tests also passed.
  A successful build trace identifies writes to Git stdin during `git check-attr` execution.
  This trace does not prove that Git caused the observed failure.
  Requirements:
  - Capture the Python call stack and the write destination during a stalled build.
  - Capture the related Git process state before process termination.
  - Confirm the cause before a dependency or build configuration change.
  - Preserve package versions from Git tags and source distribution metadata.
  Deliverables:
  - A correction for the confirmed cause and an integration test for the failure.
  Validation:
  - Run the failing integration test before the correction.
  - Run `make python-lint`, `make python-package-install-test`, and the required final `make ci`.
  Current state:
  The cause is not confirmed. No code correction is applied.

- [x] [B310] (P2) Wait for the balance refresh before browser fixture changes.
  Goal:
  Make the hosted-access browser fixture wait for the previous balance response before it replaces the balance route.
  Requirements:
  - Await the `prepaid-balance` component's idle state before the balance mock changes.
  - Use this state only for fixture synchronization. Keep public assertions on rendered results.
  - Keep the timer interval, assertion timeout, and product behavior unchanged.
  - Retain exact amount, error, history, and automatic-update assertions.
  Deliverables:
  - A synchronized hosted-access browser fixture.
  Validation:
  - Run `make test-management-auth-blackbox BLACKBOX_TEST_ARGS=tests/blackbox/hosted-access.spec.js` and `make ci`.
  Evidence:
  I259 CI expected `$90071992547404.93` but received `$0.00` in the first mocked balance assertion.
  The trace shows the previous balance request pending when the test advances its clock.
  The automatic-update component skips that timer tick. No request reaches the new balance mock.

  Resolution:
  - Added a native browser assertion for the component's actual idle state before fixture replacement.
  - Kept the public result assertions, timer interval, and timeout values.
  - Focused browser validation passed. Final `make ci` passed all 15 gates.
  - The final authentication suite passed all 13 browser tests, including this scenario.

- [x] [B309] (P1) Separate installed Gateway qualification from portable hosted checks
  Evidence: Hosted run 39314080053 failed because the backend runner did not contain `mprlab-gateway`.
  Requirements: Keep hosted checks portable. Require the real installed planner before other local and lifecycle CI stages.
  Validation: Runner tests verify execution and failure before later stages when the executable is absent. Focused installed and hosted checks passed.
  Result: The `installed_gateway` tag selects the real planner. The portable facade test remains in the default suite.
  Validation: Final local CI passed all 15 gates in 831 seconds with 100 percent Go statement coverage.
  Hosted run 39321695159 and independent review passed.

- [x] [B308] (P1) Validate HTTP error fields without scanning the request identifier
  Evidence: Hosted run 39308421779 rejected a valid error response because its random request identifier contained `EOF`.
  Requirements: Check the closed error fields. Preserve zero dispatch, balance rollback, and successful recovery assertions.
  Validation: The real HTTP scenario passed 100 repetitions with the race detector. Final CI passed all 14 gates with 100% Go coverage.
  Result: Strict error field checks preserve the opaque request identifier. Service startup tests report child output after process exit on failure.

- [x] [B307] (P1) Keep the public footer within its height limit
  Goal: Keep all four utility links and the theme control within 56 pixels at a 390-pixel viewport.
  Validation: The browser reported 62.08 pixels before the CSS change. The phone and desktop browser scenario and final `make ci` passed.
  Result: Public layout styles keep the complete footer within 56 pixels. The dropdown label wraps at narrow widths.

- [x] [B306] (P1) Use the current Gateway release decision contract.
  Goal:
  Permit the current Gateway release decision through the application validator.
  Evidence:
  Gateway v5.1.0 supplies `mprlab.version-decision/v3`. The application validator requires the retired `/v2` contract.
  Requirements:
  - Accept only the current `/v3` decision contract.
  - Keep the SemVer policy and major version `1` checks.
  - Reject the retired `/v2` decision contract.
  Validation:
  The CLI regression tests fail before the validator change.
  `make test-release-policy` and all five Python package tests pass after the validator change.
  Full `make ci` passed all 14 gates in 858 seconds with 100.0 percent Go coverage.
  All 172 frontend browser cases and 11 authentication browser cases passed.
  Resolution:
  The validator and package fixtures use the current `/v3` contract. The CLI tests reject the retired `/v2` contract.
  The independent architect review found no actionable defects. Publication and deployment remain separate results.

- [x] [B305] (P1) Preserve unknown token measurements through operational usage reports.
  Evidence:
  LP-C01-S1 retained identical zero quantities for missing usage and measured zero.
  Requirements:
  - Preserve per-count measurement evidence through normalization, continuation, persistence, and restart.
  - Keep historical quantities unverified. Do not infer measurements from old zeros.
  - Expose coverage in existing scoped summaries and token displays.
  - Preserve authorization and the operational telemetry boundary.
  Validation:
  - Verify absent, zero, partial, historical, mixed, restart, API, and browser states with local fixtures.
  - Run full repository CI. Report unrelated failures and preserve concurrent work.
  Release:
  The user selects a combined release of the current B305 and HeyGen changes in the primary checkout.
  Release requires a clean default branch and the exact combined source validation.
  Progress:
  The local implementation preserves per-count evidence through persistence and restart.
  Public summaries and displays distinguish unknown, partial, historical, and measured zero.
  Focused backend, six browser cases, six Meta route cases, and 24 benchmark observations pass.
  Full `make ci` passed all 14 gates in 684 seconds. Go statement coverage is 100.0 percent with no uncovered blocks.
  The independent final review found no unresolved defects.
  Execution evidence: `.mprlab/B305-VALIDATION.md` and `.mprlab/evidence/B305/`.
  Resolution:
  Development completion includes current media usage evidence and its public restart regression.
  The exact combined source passes all 14 CI gates with 100.0 percent Go coverage and no uncovered blocks.
  The lifecycle contract test accepts and verifies the required manifest policy.
  Release, publication, and production acceptance remain separate results in `.mprlab/combined-release-2026-10-06.md`.
  Governor retains six preexisting managed-file differences.

- [x] [B304] (P1) Wait for the usage commit before request identity restoration.
  Evidence:
  PR 348 backend coverage failed in `TestHostedFundsRecoveryRejectsEmptyStoredRequestIdentity`.
  Fixture restoration returned `database is locked (517)` after the rejected HTTP request.
  The response completes before the asynchronous usage writer commits its record.
  GitHub log: https://github.com/tyemirov/llm-proxy/actions/runs/37086501991/job/111097813542
  Requirements:
  - Wait for the usage commit before restoration of the request identity.
  - Use the existing test callback and preserve the financial assertions.
  Validation:
  The affected HTTP test passed 100 consecutive runs with coverage after the fix.
  Complete CI passed all 14 gates in 1153 seconds with 100.0 percent Go statement coverage.
  Resolution:
  The test uses the existing usage commit callback before it restores the request identity.
  The provider, financial, and recovery assertions remain unchanged.
  Evidence files: `/tmp/llm-proxy-pr348-identity-after.log` and `/tmp/llm-proxy-pr348-ci.log`.
  Files: `internal/proxy/hosted_funds_request_identity_internal_test.go`.
  New event contracts: None.

- [x] [B303] (P1) Wait for usage record commits before funds fixture setup.
  Evidence:
  Faster reference construction exposes concurrent usage writes and fixture funding in the integration tests.
  `TestHostedFundsDictationUsesOneHoldAcrossProtocols` failed at funds setup with `SQLITE_BUSY` in the complete CI gate.
  Three catalog dictation scenarios failed at the same boundary during the initial measurement.
  HTTP response completion does not establish completion of the asynchronous usage writer.
  Requirements:
  - Wait for committed usage records before funds setup in the affected HTTP and MCP scenarios.
  - Keep real usage writes, database isolation, provider assertions, and financial assertions.
  - Keep production retry policy and timeout values unchanged.
  Resolution:
  Four unfunded scenarios use a shared callback after the database commit or rollback.
  Each scenario waits for its exact number of usage records and reports write errors on the test thread.
  All four scenarios passed three consecutive runs. Complete CI passed with all 14 gates and 100.0 percent Go coverage.
  Evidence files: `/tmp/llm-proxy-I309-ci.log`, `/tmp/llm-proxy-I309-ci-final.log`, and `/tmp/llm-proxy-I309-funding-barriers.log`.
  Files: `internal/proxy/hosted_funds_admission_internal_test.go`, `internal/proxy/hosted_funds_protocols_internal_test.go`,
  and `internal/proxy/hosted_funds_dictation_catalog_internal_test.go`.
  New event contracts: None.


- [x] [B302] (P2) Split remaining coverage before the native test deadline.
  Evidence: PR 347 passes all six hosted groups, then the remaining group reaches its ten-minute limit.
  The active oversized-body test runs for less than one second before the group times out.
  Requirements:
  - Split the non-hosted tests into three disjoint complete passes.
  - Include examples and tests outside the two selected name ranges in the final pass.
  - Merge all profiles with the existing hosted groups and executable probes.
  - Preserve every package, test, native deadline, job budget, and coverage requirement.
  - Update the runner contract and current automation documentation.
  Validation: Run the public coverage contract and all three real non-hosted coverage groups.
  GitHub log: https://github.com/tyemirov/llm-proxy/actions/runs/36840782335/job/110299130017
  Files: `scripts/check_coverage.sh`, `tests/operational_contract_test.go`, and `README.md`.
  New event contracts: None.
  Resolution: Three disjoint passes replace the remaining pass. The coverage merge includes all three profiles.
  The final pass includes examples and test names outside the selected ranges.
  Native test deadlines, the job budget, and the 100 percent coverage gate stay unchanged.
  Validation: The old runner failed the updated contract. The corrected public runner contract passed.
  All three real proxy coverage groups passed in 132.811, 68.866, and 82.719 seconds.
  Every declared test and example belongs to exactly one of the nine groups. Go analysis and format checks passed.
  Logs: `/tmp/llm-proxy-pr347-remaining-after.log`, `/tmp/llm-proxy-pr347-remaining-first.log`,
  `/tmp/llm-proxy-pr347-remaining-middle.log`, and `/tmp/llm-proxy-pr347-remaining-final.log`.

- [x] [B301] (P2) Split other hosted coverage before the native test deadline.
  Evidence: PR 347 completes funds, payments, media, and runtime coverage, then the other hosted group times out.
  The active result publication test runs for eight seconds before the group reaches its ten-minute limit.
  Requirements:
  - Split the other hosted tests into two disjoint complete passes.
  - Merge both profiles with the existing coverage groups and executable probes.
  - Preserve every package, test, native deadline, and coverage requirement.
  - Allocate 60 minutes for the seven passes, setup, compilation, and executable probes.
  - Update the runner contract and current automation documentation.
  Validation: Run the public coverage contract and both real hosted coverage groups.
  GitHub log: https://github.com/tyemirov/llm-proxy/actions/runs/36835857992/job/110282979252
  Files: `scripts/check_coverage.sh`, `tests/operational_contract_test.go`, `.github/workflows/test.yml`, `tests/hosted_ci_contract_test.go`, and `README.md`.
  New event contracts: None.
  Resolution: Two disjoint passes replace the other hosted pass. The coverage merge includes both profiles.
  The overall job budget is 60 minutes. Native test deadlines and the 100 percent coverage gate stay unchanged.
  Validation: The old runner failed the updated contract. The corrected runner and hosted workflow contracts passed.
  Both real hosted groups passed in 216.808 and 123.523 seconds. Go analysis and format checks passed.
  Logs: `/tmp/llm-proxy-pr347-partition-after.log`, `/tmp/llm-proxy-pr347-hosted-first.log`, and `/tmp/llm-proxy-pr347-hosted-remaining.log`.

- [x] [B300] (P2) Install the snapshot dependency before hosted backend coverage.
  Evidence: PR 347 backend coverage fails with `/bin/bash: line 1: uv: command not found`.
  The financial backup test runs `make snapshot-managed-database`, which requires `uv`.
  Requirements:
  - Install `uv` after Python setup and before backend coverage.
  - Use the same installation command as the existing backend supporting job.
  - Preserve all qualification targets and job deadlines.
  Validation: Run the database snapshot scenario and the hosted workflow contract.
  GitHub log: https://github.com/tyemirov/llm-proxy/actions/runs/36829903605/job/110263886150
  Files: `.github/workflows/test.yml`.
  New event contracts: None.
  Resolution: The backend job installs `uv` after Python setup and before coverage.
  Validation: Both snapshot tests, the financial backup test, and the hosted workflow contract passed.
  Logs: `/tmp/llm-proxy-pr347-snapshot.log` and `/tmp/llm-proxy-pr347-workflow.log`.

- [x] [B299] (P2) Render prepaid request denials in usage status summaries.
  Evidence: An automatic usage update throws `app_integrity_error` after an unfunded request returns HTTP 402.
  The browser status labels omit HTTP 402 and HTTP 403, which prepaid requests currently return.
  Requirements:
  - Add explicit labels for both current statuses.
  - Verify the labels after real unfunded and suspended requests.
  - Keep automatic usage updates and failure details usable.
  Validation: Use the real management browser scenario and final CI.
  Initial log: `/tmp/llm-proxy-new-annotations-ci-bounded.log`.
  Initial focused error: The HTTP 402 summary has no `Payment required` label.
  Log: `/tmp/llm-proxy-b299-before.log`.
  Progress: Both status summaries and failed request details pass after real unfunded and suspended requests.
  Focused log: `/tmp/llm-proxy-b299-after.log`.
  Files: `constants.js`, `hosted-service.spec.js`, and `docs/tenant-connections.md`.
  New event contracts: None.
  Resolution: Usage summaries and failed request details label both current prepaid denial statuses.
  Final validation: `make ci` passed all 14 gates with 100.0 percent Go statement coverage.
  Final log: `/tmp/llm-proxy-annotations-ci-accepted.log`.
  Browser evidence: Chromium at viewport widths from 320 to 1440 pixels. All 165 frontend and 11 real management scenarios passed.
  Documentation review: No findings in changed prose. The checker reports 197 existing findings outside the changed lines.


- [x] [B298] (P2) Keep dashboard system prompts out of view until selected.
  Evidence: Annotation 2 shows an expanded provider prompt on initial selection.
  Expected: Tenant and provider prompt editors start collapsed, as specified by I034.
  Requirements:
  - Put both prompt editors in native disclosures.
  - Remove the disclosure `open` attribute after its tenant, connection, or model context changes.
  - Keep expanded editors and their drafts available after a failed save.
  Validation: Verify initial state, keyboard access, context changes, saved values, and failed saves through the browser.
  Progress: The browser check failed because the tenant prompt was visible. Both editors now use native disclosures.
  Keyboard access, tenant and connection changes, model changes, saved values, and both failed save retries passed in the real management browser test.
  Logs: `/tmp/llm-proxy-b298-before.log`, `/tmp/llm-proxy-b298-final-browser.log`, and `/tmp/llm-proxy-annotations-ci-final.log`.
  Resolution: Both editors start collapsed and retain expanded drafts after failed saves.
  Final `make ci` passed all 14 gates, including 165 frontend browser tests and 11 real management browser tests.
  Deliverables: `connectionDashboard.js`, `styles.css`, `connection-dashboard.spec.js`, `management-ui.spec.js`, `docs/tenant-connections.md`, and repository terminology.
  API and event contracts remain unchanged.

- [x] [B296] (P1) Accept documented Paddle payment timestamps.
  Evidence:
  Completed transactions without `completed_at` remain pending with `transaction_event_mismatch`.
  Requirements:
  - Use successful payment captures for the receipt time.
  - Examine webhook and API evidence without an undocumented transaction field.
  - Make sure repeated events and database restarts produce one credit.
  Resolution:
  The receipt uses the latest successful `captured_at` value. The transaction `updated_at` value establishes snapshot freshness.
  Go and browser fixtures use documented Paddle timestamps.
  The initial HTTP test left the order pending. The corrected payment regression passed in 147.051 seconds.
  Additional completion tests passed in 8.664 seconds.
  Logs: `/tmp/llm-proxy-b296-before.log`, `/tmp/llm-proxy-b296-after.log`, and `/tmp/llm-proxy-b296-capture.log`.
  Focused race checks passed in 25.096 seconds. The log is `/tmp/llm-proxy-review-focused-race.log`.
  The broader race selection reached the default 10-minute timeout during the existing startup test matrix.
  It reported no data race. The timeout log is `/tmp/llm-proxy-review-race.log`.
  All 14 CI gates passed in 1338 seconds. Go statement coverage is 100.0%.
  The CI log is `/tmp/llm-proxy-review-ci.log`.

- [x] [B297] (P1) Prevent service shutdown after a payment reversal.
  Evidence:
  A payment reversal during request execution causes settlement to return `insufficient funds` and stops the listener.
  Requirements:
  - Record the deficit as a reconciliation case for the affected account.
  - Keep the reservation, usage evidence, and account remainder.
  - Make sure the service stays available and records stay unchanged across restarts.
  Resolution:
  The initial refund and chargeback tests stopped the service with `post settled charge ...: insufficient funds`.
  Settlement now uses an atomic transaction. Insufficient funds produce a `settlement_insufficient_funds` reconciliation case.
  The hold, usage evidence, and account remainder stay unchanged. Storage errors still propagate.
  The HTTP regression passed in 3.927 seconds, including service availability and two database restarts.
  Logs: `/tmp/llm-proxy-b297-before.log` and `/tmp/llm-proxy-b297-after.log`.
  Focused race checks passed in 25.096 seconds. The log is `/tmp/llm-proxy-review-focused-race.log`.
  The broader race selection reached the default 10-minute timeout during the existing startup test matrix.
  It reported no data race. The timeout log is `/tmp/llm-proxy-review-race.log`.
  All 14 CI gates passed in 1338 seconds. Go statement coverage is 100.0%.
  The CI log is `/tmp/llm-proxy-review-ci.log`.

- [x] [B295] (P1) Reject corrupt prior usage credits before a funds correction.
  Evidence:
  Public correction requests accept a retained zero credit, an invalid reason, or a missing timestamp.
  Three integration cases returned `status=200 want=500` and created another credit.
  The initial log is `/tmp/llm-proxy-b295-before.log`.
  Requirements:
  - Share retained credit validation between charge reads and correction authorization.
  - Reject corrupt records without changes to balances, Ledger entries, receipts, or account remainders.
  - Restore valid records and verify one correction across repeated requests and reopened databases.
  Validation:
  Run public credit regression, race checks, and static checks. Preserve the initial failing result.
  Resolution:
  Charge reads and correction authorization now share retained usage credit validation.
  Six HTTP cases verify rejection without financial effects, restoration, and one correction across repeated requests and reopened databases.
  Focused checks passed in 3.513 seconds. Credit regression passed in 39.615 seconds. Race checks passed in 59.435 seconds.
  Go format and static checks passed. Logs use `/tmp/llm-proxy-b295-` as their prefix.
  The public API and event contracts remain unchanged. F070 still requires final stack validation.

- [x] [B294] (P1) Reject invalid native transcription response shapes.
  Evidence:
  A provider JSON array becomes HTTP 200 with `{"text":"[]"}` through the public dictation route.
  The parser also accepts raw text and substitutes `transcript` or `output_text` for the required `text` field.
  The initial log is `/tmp/llm-proxy-b266-dictation-boundaries-response.log`.
  Requirements:
  - Require a JSON object with a nonempty string `text` field for the multipart transcription protocol.
  - Preserve provider metadata, retained failed requests, held funds, and replay without another provider call.
  - Remove alternative response paths.
  Validation:
  Run public dictation regression, race checks, and static checks. Retain the initial failing result.
  Resolution:
  The parser now requires the canonical JSON text field and preserves provider metadata.
  Twelve HTTP cases verify rejected responses, retained failed requests, held funds, and stable replay without another provider call.
  Focused checks passed in 11.559 seconds. Dictation regression passed in 26.631 seconds. Race checks passed in 160.220 seconds.
  Endpoint construction checks passed in 0.747 seconds. Go format and static checks passed.
  Logs use `/tmp/llm-proxy-b294-` as their prefix. F070 still requires the shared final stack gate.

- [ ] [B292] (P1) Define unavailable service prices inside the rating test fixture.
  Evidence:
  The complete Go target failed in `TestCatalogRatingUnavailableServiceRetainsItsReason` after alignment received its qualified catalog rate.
  The test still assumes that the canonical alignment price is unavailable.
  The reported selection has `UnavailableReason:exact_price_unavailable`, but the configured route now has an available price.
  The initial log is `/tmp/llm-proxy-f070-current-stack-go-test.log`.
  Progress:
  The test now constructs an explicit unavailable alignment price and verifies its reason, source, and date.
  Rating regression passed in 30.337 seconds. Go format and static checks passed.
  Production pricing remains unchanged. The shared final stack gate remains open.
  Requirements:
  - Give the unavailable-price scenario an explicit controlled price and reason before catalog construction.
  - Verify reason, source, and verification date through the public catalog API.
  - Keep the qualified alignment rate unchanged.
  Validation:
  Run catalog rating regression and static checks before the shared final stack gate.

- [ ] [B293] (P1) Isolate coverage contract output from the parent coverage report.
  Evidence:
  The coverage script fixture inherits `COVERAGE_FILE` from the parent process.
  The complete Go target left synthetic `funds.go`, `fake.go`, and `shared.go` blocks in its requested report after another test failed.
  The fixture output is `/tmp/llm-proxy-f070-current-stack.coverprofile`.
  Progress:
  A retained parent report reproduced the overwrite through the coverage script and two frontend setup scenarios.
  Both fixtures now set their own report path. Their checks verify that the parent report remains unchanged.
  Coverage, frontend setup, and CI runner checks passed in 0.970, 4.698, and 2.212 seconds.
  Go format and static checks passed. The shared final stack gate remains open.
  Initial logs are `/tmp/llm-proxy-b293-coverage-before.log` and `/tmp/llm-proxy-b293-frontend-before.log`.
  Requirements:
  - Keep coverage and frontend setup fixture output inside each temporary directory.
  - Verify that an inherited report path retains its original contents.
  - Keep all coverage groups, executable probes, and coverage requirements unchanged.
  Validation:
  Run the coverage contract target and static checks before the shared final stack gate.

- [ ] [B291] (P1) Remove inapplicable cache measurements from direct Images usage.
  Evidence:
  Complete direct Images measurements retain unknown cache quantities and report incomplete usage.
  The current OpenAI image guide states that cached input pricing applies only to the Responses image tool.
  Direct Images requests, including edits, do not use that pricing contract.
  HTTP generation and editing tests reproduce the incorrect unknown usage state.
  The initial log is `/tmp/llm-proxy-f070-direct-image-cache-before.log`.
  Progress:
  The direct Images meter now omits the inapplicable cache quantities and uses revision `openai_images:2`.
  Complete native usage reports complete usage. Missing and invalid native counts remain unknown.
  Combined image, media worker, and financial regression passed in 30.592 seconds.
  Direct Images usage and financial race checks passed in 133.448 seconds. Go format and static checks passed.
  B291 remains open for the shared final stack gate.
  Requirements:
  - Remove the inapplicable cache quantities from the direct Images meter.
  - Keep missing and invalid native token measurements unknown.
  - Keep unknown cache quantities for the Responses image tool.
  - Verify generation, editing, publication failures, replay, and exact financial effects.
  Validation:
  Run image and funds regression, race checks, static checks, and the shared final stack gate.

- [ ] [B290] (P1) Keep dispatched media recovery under the media worker.
  Evidence:
  Funded alignment retained its output receipt and released its worker claim during shutdown.
  Startup funds reconciliation changed the executing journal request to uncertain before the media worker resumed it.
  The new worker then failed with `usage_journal_claim_lost`. The operation stayed running without another usage read.
  The public runtime test is `TestHostedAlignmentPendingUsageSurvivesShutdown`.
  The diagnostic log is `/tmp/llm-proxy-f070-alignment-shutdown-diagnostic.log`.
  Progress:
  Funds reconciliation now leaves dispatched media requests under the media worker.
  The reservation and journal remain available for recovery through the retained receipt.
  Corrected funded alignment and shutdown tests passed in 3.935 seconds.
  All 27 alignment financial cases passed in 30.381 seconds. Complete funds regression passed in 166.568 seconds.
  Expanded financial and catalog race checks passed in 159.478 seconds, including stable settlement after two further restarts.
  Go format and static checks passed. B290 remains open for the shared final stack gate.
  Requirements:
  - Keep dispatched media requests under the existing media worker until the worker records an outcome.
  - Keep Ledger funds reserved while media recovery remains active.
  - Keep expiry of undispatched reservations and terminal financial reconciliation unchanged.
  - Verify restart, exact settlement, and replay without another paid submission.
  Validation:
  Run funded runtime recovery, financial regression, race checks, and the shared final stack gate.

- [ ] [B289] (P1) Stop hosted polling retries after a financial boundary failure.
  Evidence:
  A provider status response changed the identity retained by its original dispatch.
  The funded HTTP request returned `504 request_timeout` instead of `409 usage_journal_conflict` after repeated provider polls.
  Failed polling authorization also returned HTTP 504 instead of the storage failure response.
  The initial log is `/tmp/llm-proxy-b266-text-boundaries.log`.
  The diagnostic stack shows retries in `PerformHTTPRequest` and `performResponsesRequest`.
  The hosted billing contract prohibits another provider call after an identity conflict.
  Progress:
  Local execution boundary errors now retain their classification through both retry layers.
  The correction keeps provider transport retries for read-only status requests.
  The isolated initial cases returned HTTP 504 instead of HTTP 502 and HTTP 409.
  Normal polling and transport recovery passed before the correction in 2.519 seconds.
  Corrected regression passed in 4.776 seconds. All six new cases passed race checks in 69.303 seconds.
  Text, dictation, recovery, and provider error regression passed in 80.936 seconds.
  OpenAI lifecycle regression passed in 19.074 seconds. Additional boundary regression passed in 4.090 seconds.
  Go format and static checks passed. B289 remains open until the shared final stack gate passes.
  Requirements:
  - Distinguish local financial boundary errors from provider transport errors.
  - Stop every retry layer after a local financial boundary error, with the original error classification intact.
  - Keep existing retry behavior for provider transport failures and supported read-only status requests.
  - Keep the original provider identity, financial hold, and journal evidence unchanged after rejection.
  - Verify recovery and replay without another paid dispatch.
  Validation:
  - Exercise failed polling authorization and changed provider identities through authenticated funded HTTP requests.
  - Verify normal polling and a transient provider transport failure through the same public entry point.
  - Run focused regression, race checks, and the final stack gate.

- [ ] [B288] (P1) Reject resolution receipts that disagree with their settlement.
  Evidence:
  A saved resolution amount changed from `3/200` to `999/200` while its settlement remained unchanged.
  The authenticated GET returned HTTP 200 with `999/200` and one settled cent. The test expected HTTP 500.
  The initial log is `/tmp/llm-proxy-b288-resolution-initial.log`.
  Requirements:
  - Validate the saved resolution and settlement together at the database boundary.
  - Reject invalid amounts and inconsistent cent effects without a partial financial response.
  - Keep receipts, Ledger entries, funds, and account remainders unchanged after a rejected read.
  - Permit reads and idempotent replay after the original evidence is restored.
  Progress:
  All 13 invalid receipt cases reproduced HTTP 200 before the database-boundary correction.
  The corrected regression passed in 21.629 seconds. The corruption matrix passed race checks in 59.440 seconds.
  The first corrected cent-effect assertion compared intentional corruption with the original account summary.
  It now compares state before and after the rejected read, then verifies original values after restoration.
  Corrected stack CI passed all four Go groups, then failed with `coverage total 98.7%, want 100.0%`.
  B266 retains the coverage correction. B288 remains open until the complete validation gate passes.
  Validation:
  Use authenticated HTTP, controlled database corruption, restart, and financial snapshots.
  Complete the financial regression and final stack validation before closure.

- [x] [B287] (P1) Complete hosted billing acceptance within each package timeout.
  Evidence:
  `make test-hosted-billing` failed with `panic: test timed out after 10m0s` and `internal/proxy 600.625s`.
  The active speech test ran for five seconds before the timeout. The target put every hosted Go test in one package invocation.
  The CLI checks passed. The log is `/tmp/llm-proxy-f070-dictator-hosted-billing.log`.
  Requirements:
  - Divide Go acceptance into disjoint funds, payments, and remaining groups, as B285 does for coverage.
  - Preserve every selected test and the existing default timeouts.
  - Preserve client, database backup, and browser acceptance after the Go groups.
  Validation:
  The corrected complete target passed. Its three Go groups passed in 136.841, 132.132, and 353.065 seconds.
  Client and database restoration checks passed. All four browser scenarios passed in 40.4 seconds.
  Resolution:
  The Make target now runs three disjoint Go groups with unchanged test selection and timeouts.
  The billing runbook records this execution contract. No public API or event contract changed.
  B266 and final F070 stack validation remain open.

- [x] [B286] (P1) Include audited request credits in customer charge totals.
  Evidence:
  A public operator command credited USD 0.001 to a completed funded request.
  The public charge summary still reported zero credits and the original net charge of USD 0.00364.
  The browser uses these totals. Its controlled summary fixtures did not expose this missing financial read.
  Requirements:
  - Include audited request credits and charge-level adjustments in one exact request summary.
  - Preserve original charges, provider costs, unresolved states, and one database snapshot.
  - Validate retained credit effects through the existing database decoder.
  - Preserve replay, restart, account isolation, and financial records during reads.
  Validation:
  - Verify partial and full credits through the public operator and customer endpoints.
  - Verify corrupt evidence, storage failures, concurrent credits, and restored reads.
  - Run financial regression, race checks, browser checks, Go lint, and formatting.
  The initial failure is `/tmp/llm-proxy-b266-request-credit-summary-before-verified.log`.
  Resolution:
  Customer summaries now include validated request credits in one database snapshot.
  Financial exposure retains the original usage totals and authorization limits.
  Financial regression passed in 172.691 seconds. Race checks passed in 392.002 seconds.
  The funded browser scenario passed in 10.4 seconds. Go lint, frontend lint, and formatting passed.
  B286 is resolved locally. B266 and final F070 acceptance remain open.

- [x] [B285] (P1) Keep complete coverage groups within the native test deadline.
  Evidence:
  After B284, the hosted coverage group timed out after 601.078 seconds without a test assertion failure.
  The active result-replay test elapsed time was two seconds. The dump retained 27 goroutines.
  The runner stops before its remaining test group and coverage merge.
  Progress:
  - The runner now uses four disjoint complete groups and merges all group profiles with the existing binary probes.
  - The updated runner contract first failed with `coverage test group missing`, then passed in 2.067 seconds.
  - Go lint and formatting passed. All three hosted groups passed in 162.280, 158.143, and 298.861 seconds.
  - The remaining group exposed a cleanup panic in the invalid-catalog fixture. B284 owns that fixture correction.
  - The complete profile and binary probes remain pending. Session `62984` ended with exit 2.
  - B284 corrected the fixture. Its complete non-hosted proxy group passed in 278.047 seconds.
  - The corrected complete runner finished. All four test groups and executable probes passed without a timeout or assertion failure.
  - The proxy groups passed in 134.146, 129.904, 281.520, and 277.581 seconds.
  - The complete profile has 335 uncovered statements across 21202 statements. The unchanged 100% gate failed at 98.4%.
  - B285 is resolved locally. B266 retains coverage completion. The log is `/tmp/llm-proxy-b285-corrected-go-test.log`.
  Requirements:
  - Split hosted funds, hosted payments, other hosted tests, and remaining tests into disjoint complete groups.
  - Preserve every package, test, coverage statement, and binary probe in the aggregate result.
  - Keep the native timeout and the 100% coverage gate unchanged.
  - Verify group selection and the complete profile merge through the runner entry point.
  Validation:
  - First make the runner contract test reject the incomplete group selection.
  - Run the corrected runner contract and the complete Go component.
  The failed run is `/tmp/llm-proxy-b284-go-test.log`.


- [x] [B284] (P1) Release managed usage writers and owned databases during shutdown.
  Evidence:
  The B266 Go component timed out after 601.139 seconds before the coverage merge.
  Its goroutine dump retained 635 managed usage writers and 1313 SQL connection openers.
  The active speech test elapsed time was one second. The dump does not establish a deadlock in that test.
  `Router.Close()` calls `proxyApplication.close()`, which stops only media workers.
  `managedUsageWriter.run()` waits on a queue that has no shutdown operation.
  Progress:
  - A public HTTP regression reproduced premature close during an accepted usage write.
  - Router shutdown now drains usage, closes owned storage, and returns cleanup errors. Concurrent close calls share one result.
  - Failed construction releases owned resources. Shared fixtures close their borrowed resources at the owning boundary.
  - The resource checks passed in 1.208 seconds. Lifecycle race checks passed in 62.925 seconds.
  - Runtime and financial recovery regression passed in 81.132 seconds. Go lint and formatting passed.
  - The later aggregate timeout retained 27 goroutines, including one usage writer and two SQL connection openers.
  - The active test elapsed time was two seconds. B285 owns coverage groups that exceed the native deadline.
  - The B285 run passed all three hosted groups, then exposed a missing shutdown dependency in the invalid-catalog fixture.
  - The corrected fixture uses the normal store constructor and requires the specific catalog error. Its focused check passed in 0.790 seconds.
  - The complete non-hosted proxy group passed in 278.047 seconds. Go lint and formatting passed after the fixture correction.
  - B284 is resolved locally. Complete coverage and final stack CI remain open.
  Requirements:
  - Reproduce retained resources through the public router lifecycle before a production change.
  - Stop request admission before shutdown. Complete accepted usage writes before the owned database closes.
  - Release resources from failed construction and successful shutdown at their owning boundary.
  - Preserve repeated close, financial evidence, and restart behavior without longer test timeouts.
  - Close fixture-owned database instances through their shared fixture lifecycle.
  Validation:
  - Verify repeated HTTP service creation, usage, shutdown, and restart without retained workers or lost accepted writes.
  - Run focused lifecycle checks before the next complete Go coverage component.
  The diagnostic log is `/tmp/llm-proxy-b266-current-go.log`.
  Its timeout did not produce a new complete profile. The exact effect of retained resources on elapsed time remains unconfirmed.


- [x] [B283] (P1) Reject audited credit receipts with inconsistent financial effects.
  Evidence:
  Eight HTTP scenarios returned status 200 for credits that did not match their recorded cents or exact remainder transition.
  A retained USD 0.007 credit could report USD 0.001 or two credited cents without rejection.
  Invalid, excessive, or changed before and after remainders also passed receipt reads.
  Requirements:
  - Validate retained audited credits against their cent and remainder effects at the database boundary.
  - Reuse this validation for receipt reads, replay, and later credit authorization.
  - Preserve financial state after rejection and permit recovery after evidence restoration.
  Validation:
  - Verify owner and operator reads, replay, subsequent credit requests, and restart through HTTP.
  - Run focused financial regression, race, lint, and formatting checks.
  Initial evidence: `/tmp/llm-proxy-b266-credit-effect-before.log`.
  Resolution:
  One database decoder now compares the exact audited credit with its recorded cent and remainder effects.
  Receipt reads, identical replay, and later credit authorization use this decoder.
  Twelve new HTTP scenarios verify rejection, restoration, replay, and recovery across restart without repeated financial effects.
  Focused checks passed in 6.273 seconds. Financial regression passed in 205.918 seconds.
  Race checks passed in 103.461 seconds. Go lint and formatting passed.
  No public schema, dependency, or event contract changed. B266 and complete F070 acceptance remain open.
  Final evidence uses `/tmp/llm-proxy-b283-` as its prefix. The validated changes remain local and uncommitted.

- [x] [B282] (P1) Reject refund projection amounts that disagree with retained evidence.
  Evidence:
  Stored reversal and pending amounts could disagree with the retained exact evidence without rejection.
  A changed reversal amount permitted an incorrect Ledger debit during refund approval.
  The controlled USD 2 refund left 301 cents instead of 300 cents from the original 500-cent balance.
  Receipt reads returned HTTP 200 for inconsistent amounts or hold identities.
  Hold refresh permitted funded work with inconsistent amounts or invalid exact values.
  Requirements:
  - Validate retained projection amounts against exact refund evidence at the shared database boundary.
  - Use one cumulative rounding calculation for processor evidence and retained evidence.
  - Validate the held amount and its order-bound revision identity before financial use.
  - Preserve funds after rejection and permit one refund after restoration and restart.
  Validation:
  - Reproduce rejection failures through signed payment events and financial HTTP resources.
  - Verify refund rounding, restoration, replay, and financial conservation.
  - Run payment regression, race, lint, and formatting checks.
  Resolution:
  The shared database reader now checks reversal and pending amounts against exact retained evidence.
  Incoming and retained evidence use one cumulative rounding calculation. Hold amounts and identities must match the current projection contract.
  Thirty-three new scenarios verify rejection, restoration, replay, and recovery without repeated financial effects.
  Focused checks passed in 17.815 seconds. Payment and funds regression passed in 254.333 seconds.
  Race checks passed in 180.596 seconds. Go lint and formatting passed.
  No public schema or event contract changed. B266 and complete F070 acceptance remain open.

- [x] [B281] (P1) Reject changed retained refund evidence before financial use.
  Evidence:
  Controlled database changes replaced retained refund evidence or its digest after a pending refund.
  Reconciliation accepted these records. Identical event replay also bypassed malformed JSON.
  Hold refresh returned HTTP 200 and executed funded work instead of rejecting the changed evidence.
  Receipt reads returned HTTP 200 for changed totals or a changed digest instead of HTTP 503.
  Requirements:
  - Verify retained adjustment evidence at one shared database boundary.
  - Reject changed evidence before reconciliation, hold refresh, receipt publication, and identical event replay.
  - Preserve funds and immutable revisions after failure. Permit recovery after the original evidence is restored.
  Validation:
  - Use signed payment events, financial HTTP resources, and controlled provider protocols.
  - Verify restoration and replay across a database restart without repeated financial effects.
  - Run payment regression, race, lint, and formatting checks.
  Resolution:
  Reconciliation, hold refresh, and receipt reads now share retained adjustment evidence validation.
  The reader verifies the saved digest and required totals before use, including identical event replay.
  Fifteen new scenarios verify rejection, restoration, and recovery without repeated financial effects.
  Focused checks passed in 6.544 seconds. Payment and funds regression passed in 243.435 seconds.
  Race checks passed in 97.840 seconds. Go lint and formatting passed.
  No public schema or event contract changed. B266 and complete F070 acceptance remain open.

- [x] [B280] (P1) Renew cancellation intent after an unconfirmed provider cancellation.
  Evidence:
  Three funded HTTP scenarios returned unsupported cancellation after an authority read failure, absent authority, or provider outage.
  After restoration, explicit cancellation retries could not reach the provider because authorization required requested state.
  Requirements:
  - Record requested state for a new cancellation request after an unsupported outcome on running work.
  - Preserve existing adapter outcomes and cancellation authorization.
  - Keep funds unchanged after failure and prevent repeated provider work after confirmed cancellation.
  Validation:
  - Verify failure, restoration, confirmation, replay, and financial recovery through public HTTP and the shared Dictator SDK.
  - Run media regression, race, lint, and formatting checks.
  Resolution:
  A new cancellation request now renews requested state after an unsupported outcome on running work.
  Four funded scenarios verify failed authority reads, absent authority, provider outages, and failed observation writes.
  Restoration permits confirmed cancellation. Replay and financial recovery preserve funds without repeated provider work.
  Existing Dictator characterization passed before fixture extraction in 8.590 seconds. Targeted checks passed in 11.566 seconds.
  Broad media regression passed in 165.289 seconds. Related boundary checks passed in 2.117 seconds.
  Race checks passed in 35.442 seconds. Go lint and formatting passed.
  No public schema or event contract changed. B266 and complete F070 acceptance remain open.


- [x] [B279] (P1) Reject incomplete stored platform credentials before provider calls.
  Evidence:
  Funded media requests with empty or null stored credential documents reached the provider and returned succeeded operations.
  The public test expected failed operations and zero provider calls.
  Requirements:
  - Validate stored credential fields at the shared database read boundary.
  - Reject incomplete field sets and unreadable credentials before provider calls.
  - Preserve accepted identity and financial resources after rejection.
  - Preserve replay and restart without repeated provider work.
  - Keep B266 coverage and complete F070 acceptance open.
  Validation:
  - Run public credential failure scenarios and relevant hosted execution regression.
  - Run race, lint, and formatting checks.
  Resolution:
  The shared credential loader now rejects incomplete field sets before returning provider settings.
  Eight media scenarios and two text scenarios verify rejection, funds conservation, and restart without repeated provider work.
  Catalog fixtures now validate complete fields before encryption and supply the required DashScope workspace URL.
  Targeted checks passed in 7.611 seconds. Catalog checks passed in 36.865 seconds.
  Broad hosted regression passed in 187.425 seconds. Race checks passed in 109.660 seconds. Go lint and formatting passed.
  No public schema or event contract changed. B266 and complete F070 acceptance remain open.


- [x] [B278] (P1) Reject corrupt account remainders before paid admission.
  Evidence:
  Five HTTP scenarios returned `status=200 want=503 body=funded result` after storage supplied an invalid retained account remainder.
  Admission accepted zero denominators, negative amounts, malformed numbers, and remainders at or above one cent.
  Balance reads and settlement already reject these values through the shared remainder validator.
  Requirements:
  - Validate the retained account remainder at the financial admission boundary before holds or provider dispatch.
  - Reuse the current remainder validator and shared Ledger model.
  - Return the existing financial admission error without private storage details.
  - Preserve request, price, reservation, balance, and Ledger records after rejection.
  - Verify restored admission, exact settlement, and restart replay through HTTP.
  - Run financial regression, race, lint, and formatting checks.
  - Keep B266 coverage and final F070 acceptance open.
  Resolution:
  Financial admission now validates the account remainder before payment holds or provider dispatch.
  The five corruption scenarios reject with HTTP 503, make zero provider calls, and preserve all financial resources.
  Restored storage admits the original request once. Replay and restart preserve exact settlement without another provider call.
  Targeted checks passed in 2.739 seconds. Financial regression passed in 144.422 seconds.
  Race checks passed in 35.706 seconds. Go lint and formatting passed.
  No public schema or event contract changed. B266 and final F070 acceptance remain open.

- [x] [B277] (P1) Reject unreadable grant scope before a transition commits.
  Evidence:
  A grant PATCH returned HTTP 500 for unreadable stored offerings but committed the requested suspension and a new audit revision.
  The public regression failed with `failed transition on unreadable scope changed accepted authority or audit history`.
  Requirements:
  - Decode stored grant scope at the database boundary before a transition commits.
  - Preserve grant state and audit history after a failed read or decode.
  - Return typed scope to response code without another decode after the transaction.
  - Reuse validated request scope for creation responses without an encode and decode cycle.
  - Verify rejection, restoration, stale revision retries, and restart through authenticated HTTP.
  - Run grant and authority regression, race, lint, and formatting checks.
  - Keep B266 coverage and final F070 acceptance open.
  Resolution:
  The database boundary now returns grants with decoded scope. A transition decodes its result before transaction commit.
  Failed reads and corrupt scope preserve state, audit history, assignments, and funds.
  Creation responses reuse validated request scope without decoding newly encoded data.
  Public HTTP checks reproduce the original defect and verify restoration and stale revision retries across restart.
  Targeted checks passed in 2.865 seconds. Grant, authority, and assignment regression passed in 10.690 seconds.
  Race checks passed in 38.900 seconds. Go lint and formatting passed.
  No public schema or event contract changed. B266 and final F070 acceptance remain open.

- [x] [B276] (P1) Preserve pending response state after a journal completion failure.
  Evidence:
  Controlled HTTP checks failed with `status=409 want=200` after storage recovered for an accepted request with zero provider calls.
  A failed attempt write and a failed terminal journal write left the journal accepted but the response file failed.
  The response file then rejected the current worker after the journal authorized recovery.
  Requirements:
  - Publish a terminal failure only after the journal records a terminal state.
  - Preserve accepted or executing response state when the terminal journal write fails.
  - Permit one dispatch after recovery of accepted work that has no prior provider call.
  - Preserve uncertainty, financial resources, and evidence for work that already reached the provider.
  - Verify storage failure and recovery through HTTP, then run focused regression, race, lint, and formatting checks.
  - Keep B266 coverage and the final F070 CI checkpoint open.
  Resolution:
  Response publication now preserves pending state when the terminal journal write fails.
  Eight HTTP scenarios verify failed recovery, retained financial and journal resources, restored admission, and restart replay.
  The new checks passed in 4.968 seconds. Broad regression passed in 108.118 seconds.
  The new scenarios passed with race detection in 72.123 seconds. Go lint and formatting passed.
  No public API or event contract changed. B266 and final stack CI remain open.


- [x] [B275] (P1) Restore aggregate Go validation after the billing acceptance expansion.
  Evidence:
  The B274 `make go-test` run exhausted the Go package timeout after 601.301 seconds.
  It reported `panic: test timed out after 10m0s` with `TestMCPDictatorWorkflow (2s)` as the active test.
  The log contains no preceding assertion failure. The coverage script removed its temporary profile after the aborted run.
  The stack dump also retains media maintenance workers from earlier tests after their database cleanup.
  Requirements:
  - Diagnose aggregate test duration and retained workers through the canonical validation target.
  - Correct the owning test or runtime lifecycle without weakening assertions or the coverage threshold.
  - Complete the Go test and executable coverage phases with a current aggregate profile.
  Validation:
  - Use `/tmp/llm-proxy-b274-go-test.log` as the initial failure evidence.
  - Preserve B266 coverage requirements and the final F070 CI checkpoint.
  Progress:
  HTTP shutdown acceptance reproduced six later maintenance reads and an active provider request after the listener stopped.
  The application now starts media workers after initial financial reconciliation and waits for them during shutdown.
  Embedded callers receive a closable router. Shared fixtures stop its workers before database cleanup.
  Interrupted execution retains uncertainty and held funds with the public `worker_shutdown` code.
  Failed financial startup leaves accepted media queued. Restart executes once after the failure is removed.
  A delayed transport proved that adapter cleanup could outlive service shutdown. Shutdown now also waits for adapter goroutines.
  Final lifecycle and recovery checks passed in 12.590 seconds. Their race checks passed in 96.067 seconds.
  Go lint, format, OpenAPI contract, and generated artifact checks passed.
  The corrected worker lifecycle reduced the timeout dump from 663 maintenance loops and 1952 worker loops to one current service.
  The aggregate invocation still exhausted ten minutes without an assertion failure. Its active test reported zero elapsed seconds.
  Canonical coverage now runs hosted tests and all remaining tests in separate passes across every package.
  Both profiles and executable probes contribute to the unchanged strict coverage gate. Each pass retains the existing timeout.
  The runner regression verifies both test groups, shared coverage counts, and the explicit client probe input.
  That regression passed in 2.215 seconds.
  Resolution:
  Both complete Go test passes and all executable probes finished. The proxy passes took 452.809 and 274.878 seconds.
  The current aggregate profile has 438 uncovered statements across 21172 statements.
  The command then failed the unchanged gate with `coverage total 97.9%, want 100.0%`.
  B266 retains that coverage work. Final stack CI and hosted CI remain open.
  Evidence: `/tmp/llm-proxy-b275-go-test.log` and `/tmp/llm-proxy-b275-coverage.out`.

- [x] [B274] (P1) Attach hosted financial admission before media worker startup.
  Evidence:
  A normal-runtime restart rejects funded queued media while its accepted offering scope remains enabled.
  A controlled storage delay exposes `state=failed`, `media_operation_unavailable`, and zero provider calls.
  The media constructor starts workers before the router assigns hosted admission.
  Requirements:
  - Attach validated financial admission before workers resume accepted operations.
  - Preserve rejection when hosted configuration or the accepted scope is removed.
  - Preserve exact settlement, operation identity, and replay without duplicate provider work.
  Validation:
  - Run public HTTP restart acceptance, related media and runtime checks, race checks, lint, and formatting.
  - Keep B266 and final stack CI requirements open.
  Resolution:
  The media constructor now attaches validated financial admission before worker startup and queued recovery.
  The router no longer assigns this dependency after workers start.
  Retained and removed-scope restart checks passed in 2.825 seconds. Their race run passed in 39.399 seconds.
  Media and runtime regression passed in 71.957 seconds. Go lint and format checks passed.
  B275 records the subsequent aggregate package timeout. B266 and final stack CI remain open.

- [x] [B273] (P1) Reject explicit empty payment configuration.
  Evidence:
  The root command accepts `payments: {}` and reaches service startup without an error.
  Viper drops the empty object during typed decoding and disables payment processing.
  The new root-command scenario reports `started=true error=<nil>`.
  Goal:
  Preserve explicit payment configuration for validation before service startup or database access.
  Requirements:
  - Reject incomplete explicit payment configuration through the existing payment validator.
  - Preserve omitted payment configuration as the disabled state.
  - Preserve valid payment configuration and existing environment validation.
  Validation:
  - Pass root-command checks for omitted, empty, incomplete, and valid payment configuration.
  - Pass CLI regression, race, lint, and format checks.
  Resolution:
  The configuration decoder preserves explicit payment presence for the existing payment validator.
  Empty and incomplete objects are rejected before startup. Omitted configuration keeps payments disabled.
  CLI regression passed in 8.578 seconds. All 87 selected CLI race scenarios passed in 95.615 seconds.
  Go lint and format checks passed. B266 retains the aggregate coverage and final CI requirements.

- [x] [B272] (P1) Reject explicit hosted configuration without offering scopes.
  Evidence:
  The root command accepts `hosted: {}` and reaches service startup without an error.
  The configuration decoder drops the empty object and treats hosted configuration as omitted.
  The committed `missing-list` scenario reports `started=true error=<nil>`.
  Goal:
  Reject incomplete explicit hosted configuration before service startup or database creation.
  Requirements:
  - Validate explicit hosted scope presence at the configuration file boundary.
  - Preserve omitted hosted configuration as the disabled state.
  - Preserve valid scopes and existing condition validation.
  Validation:
  - Pass root-command rejection and omitted-configuration checks.
  - Pass runtime regression, CLI checks, Go lint, and format checks.
  Resolution:
  Explicit hosted configuration now requires an offering list before typed decoding.
  Omitted hosted configuration still reaches service startup with hosted execution disabled.
  Runtime HTTP checks passed in 36.644 seconds. Final CLI configuration checks passed in 7.389 seconds.
  Before the final lookup refactor, all 82 selected CLI race scenarios passed in 81.180 seconds.
  Go lint and format checks passed after the final change. B266 retains the aggregate coverage and final CI requirements.

- [x] [B271] (P1) Reject incomplete retained completion results.
  Evidence:
  An identical funded POST returns HTTP 200 with empty text when its retained result contains JSON `null`.
  Recovery also records a publication receipt for that invalid result.
  The status GET returns HTTP 200 with JSON `null` or null text from the same file.
  Goal:
  Reject invalid completion data before result replay, status reads, or publication recovery.
  Requirements:
  - Require a JSON object with a non-null text string at the stored-result boundary.
  - Preserve valid empty text and optional tool calls and usage.
  - Return the existing service error for invalid stored results.
  - Preserve funds and pending evidence without another provider call.
  Validation:
  - Exercise result corruption through HTTP before and after publication.
  - Restore the original result and verify replay and one financial settlement after repeated restart.
  - Run focused result, text, funds, management, race, lint, and format checks.
  Resolution:
  The shared decoder requires a text string before recovery, replay, and status publication.
  Invalid files return the existing errors without a successful result or a new publication receipt.
  Seventeen HTTP scenarios verify storage failures, corrupt results, financial preservation, and repeated restart.
  Valid tool-only results retain empty text, tool calls, usage, and one provider call.
  Text, funds, rating, and financial regression checks passed in 176.130 seconds.
  All 17 focused race scenarios passed in 157.728 seconds. Management tests passed in 17.515 seconds.
  Go lint and format checks passed. B266 retains the open aggregate coverage and final CI requirements.

- [x] [B270] (P1) Reject corrupt retained financial credit receipts.
  Evidence:
  Authenticated credit reads return HTTP 200 with invalid, negative, or zero credit amounts and invalid denominators.
  The same reads expose invalid reason codes and missing receipt timestamps.
  Goal:
  Validate retained credit receipts before publication through the financial API.
  Requirements:
  - Validate the stored amount, reason, and timestamp at the database boundary.
  - Return the existing service error without partial financial data or private details.
  - Preserve balances, Ledger history, tenant usage, and the original financial decision.
  Validation:
  - Verify corrupt receipts through owner and operator HTTP sessions.
  - Restore the original record and verify identical reads and idempotent command replay.
  - Run credit, management, race, lint, and format checks.
  Resolution:
  Retained credit receipts now validate the amount, reason code, and timestamp before publication.
  Invalid records return HTTP 500 with `billing_account_store_failed` and no partial receipt.
  All 18 scenarios passed, including storage failures and corrupt usage credits. Restoration preserves the original receipt and financial effects.
  Funds, rating, and financial-read tests passed in 145.282 seconds. Management tests passed in 18.359 seconds.
  The new credit-read race suite passed in 34.426 seconds. Go lint and format checks pass.


- [x] [B267] (P1) Reject trailing JSON before management writes.
  Evidence:
  The funds-resolution HTTP test sent a valid decision followed by a second JSON object.
  The endpoint returned `200` and settled one cent instead of rejecting the malformed request.
  The shared management decoder read only the first JSON value.
  Requirements:
  - Require one complete JSON value at the shared management boundary.
  - Reject additional values and trailing non-whitespace bytes before any state change.
  - Continue to accept trailing whitespace.
  Validation:
  - Verify unchanged funds, holds, Ledger history, and audit records after rejection.
  - Run the management and funds regression tests.
  Resolution:
  The shared decoder now requires the end of the request after one JSON value.
  HTTP tests reject another object, trailing text, and trailing null before financial changes.
  Valid decisions with trailing whitespace still succeed. Restart replay preserves one settlement and its Ledger effects.
  Management tests passed in 16.798 seconds. Funds tests passed in 67.332 seconds.
  Funds-resolution race tests passed in 247.812 seconds. Go lint and format checks pass.

- [x] [B268] (P1) Classify corrupt retained prices as service failures.
  Evidence:
  A valid price-snapshot GET returns HTTP 400 with `usage_journal_invalid` when the stored usage bound is not numeric.
  The integration test reports `status=400 expected=500`.
  Goal:
  Keep stored price corruption separate from malformed customer requests.
  Requirements:
  - Use the existing internal-service error response for retained price validation failures.
  - Preserve the original error cause without exposing private details.
  - Preserve pending usage delivery and customer funds until the original price is restored.
  Validation:
  - Verify the public price resource and startup settlement with corrupt retained prices.
  - Verify recovery settles once with the original accepted prices.
  Resolution:
  Retained price validation failures now return HTTP 500 with `usage_journal_unavailable`.
  The wrapped error preserves its cause. The public response excludes private validation details.
  The 32 scenarios verify price reads, unchanged funds after failure, and one settlement after restoration.
  Rating tests passed in 25.214 seconds. Management tests passed in 17.905 seconds.
  Price integrity race tests passed in 199.411 seconds. Go lint and format checks pass.

- [x] [B269] (P1) Reject invalid stored fractions from balance reads.
  Evidence:
  A valid balance GET returns HTTP 200 when the stored remainder has a zero denominator, invalid text, or a negative numerator.
  It also returns a remainder of USD 1 although the account fraction must stay below one cent.
  Goal:
  Apply the same remainder contract to public balances and financial transactions.
  Requirements:
  - Validate the stored remainder at the database boundary.
  - Use the existing service error response without private data.
  - Share remainder validation with settlement and credit calculations.
  - Preserve pending delivery and customer funds until the original data is restored.
  Validation:
  - Reject each corrupt balance through the authenticated HTTP resource.
  - Verify one settlement after restoration and restart.
  Resolution:
  Balance reads now reject invalid stored fractions with HTTP 500 and `billing_account_store_failed`.
  The public response excludes private data. Settlement, credits, and balance reads share one remainder validator.
  All 20 recovery scenarios passed. Funds and money tests passed in 103.746 seconds.
  Management tests passed in 18.131 seconds. The new race suite passed in 128.605 seconds.
  Go lint and format checks pass. The public error schema is unchanged.

- [x] [B266] (P1) Restore the required coverage gate for the hosted billing stack.
  Resolution:
  All 14 final CI gates passed in 1354 seconds. Go coverage is 100.0%, with zero uncovered statements across 21267 statements.
  All 154 frontend tests and 11 authenticated browser tests passed. Complete billing acceptance also passed, including its four browser scenarios.
  The unchanged coverage gate now passes after public boundary tests and removal of paths that the current contract cannot reach.
  Public API and event contracts did not change in this correction.
  Logs: `/tmp/llm-proxy-f070-takeover-final-ci.log` and `/tmp/llm-proxy-f070-takeover-final-billing.log`.
  Profile: `/tmp/llm-proxy-b266-takeover-final-complete.coverprofile`.
  F070 continues with the newly selected advertised Responses image pricing.
  Latest validation:
  The complete Go coverage gate passes at 100.0%, with zero uncovered statements across 21267 statements.
  Go integration, upstream race checks, Python client checks, frontend tests, and authenticated browser gates passed.
  Profile: `/tmp/llm-proxy-b266-takeover-final-complete.coverprofile`.
  Log: `/tmp/llm-proxy-f070-takeover-final-ci.log`.
  Current session recovery:
  The previous complete billing run passed, including all four browser scenarios in 39.4 seconds.
  New acceptance tests cover interrupted text recovery, invalid payment timestamps, unusable charges, and failed tenant and media admission writes.
  HTTP tests reject credits on unresolved charges and media prices without current, bounded costs.
  The tests check unchanged funds and recovery without duplicate provider work or Ledger effects.
  Closed JSON values now serialize without impossible error branches. Payment runtime construction uses validated configuration objects.
  Worker completion uses one cancellation decision. Platform verification uses validated transport references and still rejects disabled models.
  Database and I/O errors still propagate. The current production changes affect twenty-seven files.
  Characterization passed in 59.696 seconds. Regression passed in 61.754 seconds. Go format and static checks passed.
  Payment reconciliation race checks passed in 207.785 seconds. Customer credit race checks passed in 183.178 seconds.
  The complete Go run passed all tests and probes. Its gate failed with `coverage total 99.6%, want 100.0%`.
  The report has 81 uncovered statements across 21298 statements, in 81 blocks.
  Log: `/tmp/llm-proxy-f070-takeover-current-go-test.log`. Profile: `/tmp/llm-proxy-f070-takeover-current.coverprofile`.
  The current component diagnostic has zero uncovered statements across 21267 statements.
  Profile: `/tmp/llm-proxy-b266-takeover-zero-diagnostic.coverprofile`. This diagnostic does not replace the complete gate.
  The last financial and public registry race checks passed in 62.522 seconds. Static checks passed.
  Final stack CI passed. Log: `/tmp/llm-proxy-f070-takeover-final-ci.log`.
  Complete billing acceptance passed after the B266 changes. All four browser scenarios passed in 39.6 seconds.
  Both clients, package installation, and backup restoration passed. Log: `/tmp/llm-proxy-f070-takeover-final-billing.log`.
  Public registration now verifies both accepted routes through HTTP.
  Raw invalid credits leave financial resources unchanged. A corrected credit settles once through database reopen and replay.
  Missing stored search bounds prevent initial dispatch and continuation. Recovery preserves the prior financial evidence.
  Changed stored prices cannot produce a negative resolution limit. Restored prices preserve the original response.
  The first fixture failed because GORM changed its saved record. The corrected fixture passed all race checks.
  Price admission and completion replay use values already validated at their entry points.
  Stored catalog revision, account identity, and request identity checks remain covered through HTTP recovery.
  Built-in route registration uses the trusted core. Public registry validation remains atomic.
  Journal read errors retain their applicable boundary mappings. No public API or event contract changed.
  New public tests cover ignored admission writes, absent financial resources, incomplete provider evidence, preview authorization, database shutdown, and retained ceilings.
  Replay also rejects a missing accepted media record without duplicate financial or provider effects.
  New HTTP tests cover absent identities, submission methods, overlapping result recovery, terminal file conflicts, and provider redirects.
  Dictator transport failures preserve execution authority and one exact settlement.
  Replacement workers reject another upload. Dictation cancellation before admission permits a fresh request with the same key.
  Validated reversal inputs and disjoint reservation bounds no longer repeat constructor checks.
  Catalog price references now use validated routes without repeated missing-route checks. Media and service race checks pass.
  Native evidence construction no longer repeats provider-boundary validation of fixed outcomes and source fields.
  Journal, image, and audio race groups passed in 62.694, 139.275, and 196.477 seconds.
  Adapter authority checks passed in 8.477 seconds. Unresolved grants, another model, and dictation cannot use accepted text authority.
  Funded media authority checks passed in 13.846 seconds. Another provider or credential cannot use accepted authority.
  Empty tenant-owner reads prevent admission. Race checks passed in 9.285 seconds.
  Completion meters use validated protocol choices. Text and dictation race checks passed in 90.910 seconds.
  New checks reject unsupported dictation conditions and managed stores without shared financial transactions.
  The explicit Meta test catalog preserves unknown usage and rejects funded admission. Production activation remains unchanged.
  Dictation regression passed in 22.165 seconds. Refund-hold account checks passed in 7.427 seconds. Static checks passed.
  Journal intent construction no longer repeats validation of catalog models, fixed kinds, or serialized JSON.
  Characterization and regression passed in 14.369 and 14.714 seconds. Race checks passed in 200.802 seconds. Static checks passed.
  New acceptance checks cover empty stored accounts, invalid reservation and journal reads, search-body failures, and reservation overflow.
  They also cover retained dispatch, an unset clock, an empty runtime catalog, and financial signal path resolution.
  Focused acceptance, race checks, Go format, and static checks pass. All validation handles are terminal.
  The complete billing run passed before the latest database, rating-rule, Ledger amount, media reference, native evidence, journal intent, and meter profile refactors. All four browser scenarios passed in 41.8 seconds.
  Log: `/tmp/llm-proxy-f070-takeover-current-billing.log`.
  The previous complete billing run passed. Funds, payments, and broader hosted groups passed in 178.883, 143.164, and 470.105 seconds.
  Both clients, package installation, backup restoration, and four browser scenarios passed. The browsers passed in 38.6 seconds.
  Log: `/tmp/llm-proxy-f070-takeover-billing.log`.
  Logs for the component checks use `/tmp/llm-proxy-b266-takeover-` as their prefix.
  The coverage gate and final stack CI remain open. No public API or event contract changed.
  Current payment identity increment:
  Four cases verify checkout identifier failure, a concurrent customer binding conflict, and two retained receipt conflicts.
  Checkout failures prevent processor dispatch. Receipt conflicts preserve the refund hold without partial observations or financial effects.
  Restored dependencies permit recovery through reopened databases. Replay cannot repeat checkout creation, funding, or refunds.
  Focused checks passed in 2.090 seconds. Payment regression passed in 36.655 seconds. Race checks passed in 28.263 seconds.
  Go format and static checks passed. Production code remains unchanged.
  The first receipt test expected `financial_state_conflict` for a changed digest. The earlier boundary returned `transaction_evidence_changed`.
  The corrected assertion uses the existing reason. The initial log is `/tmp/llm-proxy-b266-payment-identity-focused.log`.
  The diagnostic has 153 uncovered statements across 21310 statements, in 152 blocks.
  Profile: `/tmp/llm-proxy-b266-payment-identity-diagnostic.coverprofile`. Complete validation remains open.
  Logs use `/tmp/llm-proxy-b266-payment-identity-` as their prefix.
  Current refund increment:
  Two cases fail Ledger account reads after hold release and after the refund debit.
  The tests observe Ledger writes before the failure. Rollback preserves public financial resources and the pending event.
  Recovery through a reopened database applies one refund. Event replay cannot repeat its financial effects.
  Focused checks passed in 1.339 seconds. Payment adjustment regression passed in 40.007 seconds. Race checks passed in 14.773 seconds.
  Go format and static checks passed. Production code remains unchanged.
  The diagnostic has 156 uncovered statements across 21310 statements, in 155 blocks.
  Profile: `/tmp/llm-proxy-b266-refund-late-reads-diagnostic.coverprofile`. Complete validation remains open.
  Logs use `/tmp/llm-proxy-b266-refund-late-reads-` as their prefix.
  Current identifier increment:
  Two cases fail random reads before dispatch and before terminal evidence creation through the real media worker.
  The first failure prevents provider work. Recovery releases its unused hold.
  The second failure rolls back the terminal transaction. Recovery retains the uncertain hold without another provider call.
  Both cases passed in 2.323 seconds. Media recovery regression passed in 28.227 seconds. Race checks passed in 26.869 seconds.
  Go format and static checks passed. Production code remains unchanged.
  The initial test expected zero media usage deliveries after a completed dispatch failure and reported `records=1`.
  The corrected assertion requires the legitimate failure record without financial observations or settlements.
  The diagnostic has 157 uncovered statements across 21310 statements, in 156 blocks.
  Profile: `/tmp/llm-proxy-b266-media-entropy-diagnostic.coverprofile`. Complete validation remains open.
  Logs use `/tmp/llm-proxy-b266-media-entropy-` as their prefix.
  Current dispatch increment:
  Three cases verify the journal read inside the provider dispatch guard through a funded HTTP operation and real worker.
  A failed read, absent record, or different owner prevents provider calls and preserves reserved funds without outputs or debits.
  Recovery through reopened databases and HTTP replay cannot repeat the operation or its financial effects.
  Focused checks passed in 2.879 seconds. Media authority regression passed in 12.731 seconds. Race checks passed in 36.816 seconds.
  Go format and static checks passed. Production code remains unchanged.
  The diagnostic has 159 uncovered statements across 21310 statements, in 158 blocks.
  Profile: `/tmp/llm-proxy-b266-media-dispatch-authority-diagnostic.coverprofile`. Complete validation remains open.
  Logs use `/tmp/llm-proxy-b266-media-dispatch-authority-` as their prefix.
  Current amount refactor:
  Credit commands now retain their validated exact amount through authorization and cent calculation.
  Database reads still validate stored charges, credits, and account remainders. Public amounts and Ledger effects remain unchanged.
  Credit characterization passed before the refactor in 37.775 seconds. Public calculation characterization passed in 0.554 seconds.
  Credit regression passed in 41.614 seconds. Recovery checks passed in 9.378 seconds. Catalog calculations passed in 1.575 seconds.
  Race checks passed in 302.775 seconds. Go format and static checks passed.
  Four production files have new coordinates: `catalog_money.go`, `hosted_funds_adjustments.go`, `hosted_funds_corrections.go`, and `hosted_rating_adjustments.go`.
  The diagnostic replaces their old coordinates. It has 161 uncovered statements across 21310 statements, in 160 blocks.
  Profile: `/tmp/llm-proxy-b266-credit-amount-diagnostic.coverprofile`. Complete validation remains open.
  Logs use `/tmp/llm-proxy-b266-credit-amount-` as their prefix.
  Current recovery increment:
  Eleven cases verify failed startup with retained charges and credits before settlement.
  Corrupt records and failed credit or Ledger account reads preserve holds, Ledger entries, and exact remainders.
  Restored records permit one settlement with the existing credit across repeated application starts.
  Focused checks passed in 5.178 seconds. Startup and financial read regression passed in 34.727 seconds.
  Race checks passed in 73.574 seconds. Go format and static checks passed. This increment changes tests only.
  The diagnostic has 161 uncovered statements across 21313 statements, in 160 blocks.
  Profile: `/tmp/llm-proxy-b266-retained-settlement-diagnostic.coverprofile`. Complete validation remains open.
  Logs use `/tmp/llm-proxy-b266-retained-settlement-` as their prefix.
  Latest correction:
  B295 rejected corrupt retained usage credits before a public funds correction.
  Six HTTP cases, broader credit regression, race checks, and static checks passed.
  Both credit implementation files have new coverage coordinates. Earlier coordinates for these files are obsolete.
  The updated diagnostic has 166 uncovered statements across 21313 statements, in 165 blocks.
  Profile: `/tmp/llm-proxy-b295-diagnostic.coverprofile`. Focused profiles do not establish complete coverage.
  Current complete result:
  All four Go groups and executable probes passed after B294. The gate failed with `coverage total 99.2%, want 100.0%`.
  The report has 175 uncovered statements across 21306 statements, in 174 blocks.
  Profile: `/tmp/llm-proxy-f070-post-b294.coverprofile`. Log: `/tmp/llm-proxy-f070-post-b294-go-test.log`.
  Complete controlled billing also passed, including both clients, backup restoration, and all four browser scenarios.
  Latest increment:
  Fourteen cases fail customer-credit reads and writes through the database boundary. The internal command uses the real Ledger transaction.
  Public HTTP reads verify unchanged charges, Ledger entries, and exact account remainders without partial credit receipts.
  Restored storage permits one credit across reopened databases and repeated commands. Original provider costs remain unchanged.
  Focused checks passed in 8.484 seconds. Broader credit regression passed in 36.630 seconds. Race checks passed in 108.532s.
  Go format and static checks passed. Production code remains unchanged.
  The diagnostic has 163 uncovered statements across 21306 statements, in 162 blocks. Complete validation remains open.
  Logs use `/tmp/llm-proxy-b266-credit-storage-` as their prefix.
  Previous increment:
  Five HTTP cases verify initial response-store failures before provider dispatch and stable replay after restart.
  They preserve saved results and failed identities without charges. Recovery releases unused funds and permits a new request.
  Focused checks passed in 4.696 seconds. Broader regression passed in 60.133 seconds. Race checks passed in 63.758 seconds.
  Go format and static checks passed. Production code remains unchanged.
  The diagnostic has 172 uncovered statements across 21306 statements, in 171 blocks. It does not replace complete validation.
  Logs use `/tmp/llm-proxy-b266-result-admission-` as their prefix.
  Evidence:
  The corrected stack CI run passed all Go tests but reported `coverage total 95.3%, want 100.0%`.
  The function report identifies incomplete coverage in 288 functions across 79 files.
  Progress:
  - Two journal helpers with test callers only now reside in test source. Production transactions and financial recovery remain unchanged.
  - Regression passed in 80.068 seconds. Race checks passed in 222.872 seconds. Go format and static checks passed.
  - Additional recovery and rating checks passed in 37.248 and 24.315 seconds. Old coordinates for both changed journal files were discarded.
  - Public startup now has tests for three ignored checkout writes. Failed startup preserves funds and does not publish a checkout.
  - Recovery creates one transaction. Replayed completion events credit the account only once.
  - Focused checks passed in 1.965 seconds. Race checks passed in 23.686 seconds. Go format and static checks passed.
  - The current diagnostic has 199 uncovered statements across 21317 statements, in 198 blocks. Complete aggregate validation remains open.
  - Voice discovery rejects missing, failed, and malformed grant reads before provider requests. Changed grant revisions invalidate in-flight provider results.
  - Restored authority permits discovery without paid work or billing evidence. Voice regression passed in 1.545 seconds.
  - Race checks passed in 12.294 seconds. Go format and static checks passed. Production code remains unchanged in this test increment.
  - The diagnostic now has 195 uncovered statements across 21317 statements, in 194 blocks. Complete aggregate validation remains open.
  - Four alignment tests fail storage operations during shutdown after the provider receipt exists.
  - Each failed transaction preserves the saved operation, both worker claims, and reserved funds.
  - Recovery uses one provider submission and produces one exact settlement. Two later restarts preserve charges and provider call counts.
  - Complete alignment and shared-account regression passed in 42.577 seconds. Race checks passed in 56.316 seconds.
  - Go format and static checks passed. Production code remains unchanged in this test increment.
  - The diagnostic now has 191 uncovered statements across 21317 statements, in 190 blocks. Complete aggregate validation remains open.
  - Three alignment receipt cases cover a failed claim lock, a failed attempt read, and an ignored receipt write.
  - Failed receipt transactions preserve reserved funds without partial provider identity, output, or charges.
  - Two restarts preserve the uncertain result without usage queries or another provider submission.
  - Complete alignment regression passed in 37.148 seconds. Race checks passed in 19.217 seconds. Go format and static checks passed.
  - Production code remains unchanged. The diagnostic now has 184 uncovered statements across 21317 statements, in 188 blocks.
  - Provider reconciliation now adds the decoded rational provider cost without parsing its public strings again.
  - Five corruption cases preserve rejected ratings and prevent partial imports. Restored ratings permit exact reconciliation and stable replay.
  - Characterization passed in 8.461 seconds before the refactor. Regression passed in 9.011 seconds, and race checks in 118.794 seconds.
  - Financial signal checks and backup restoration passed. Go format and static checks passed.
  - The diagnostic replaces old provider comparison coordinates. It has 187 uncovered statements across 21314 statements, in 186 blocks.
  - Creation intent encoding now accepts only the platform connection and grant request types. Canonical bytes and receipt identity remain unchanged.
  - Characterization passed before the refactor. Regression passed in 6.762 seconds. Race checks passed in 83.724 seconds.
  - Go format and static checks passed. The diagnostic replaces old coordinates for both changed files.
  - The diagnostic has 186 uncovered statements across 21312 statements, in 185 blocks. Complete aggregate validation remains open.
  - Four payment cases now ignore account locks and order updates during cancellation and verified completion.
  - Failed transitions preserve funds without partial observations, receipts, or Ledger entries. Order conflicts retain the event for reconciliation.
  - Recovery applies cancellation without a credit, or completion with one 500-cent credit. Restart and event replay preserve the financial effects.
  - Focused checks passed in 2.594 seconds. Broader regression passed in 27.850 seconds, and race checks in 32.307 seconds.
  - Go format and static checks passed. Production code remains unchanged in this test increment.
  - The diagnostic has 182 uncovered statements across 21312 statements, in 181 blocks. Complete aggregate validation remains open.
  - Seven Dictator stream cases fail upload grant reads and download claim locks through the database boundary.
  - Upload failures prevent provider job submission. Download failures preserve the exact provider cost already recorded.
  - Both failures retain reserved funds without public output or a customer debit. Reconciliation and HTTP replay cannot repeat provider submission.
  - Focused checks passed in 4.737 seconds. Broader regression passed in 72.019 seconds, and race checks in 58.640 seconds.
  - Go format and static checks passed. Production code remains unchanged in this test increment.
  - The diagnostic has 179 uncovered statements across 21312 statements, in 178 blocks. Complete aggregate validation remains open.
  - Five financial boundary cases reject unusable Ledger identifiers and unencodable retained timestamps.
  - Failed balance reads preserve funds. Failed provider imports preserve charges without partial source records or reports.
  - Restored values permit stable reads and exact comparison. Restart and replay preserve the financial resources.
  - Focused checks passed in 2.187 seconds. Broader regression passed in 18.373 seconds, and race checks in 16.072 seconds.
  - Go format and static checks passed. Production code remains unchanged in this test increment.
  - The diagnostic has 177 uncovered statements across 21312 statements, in 176 blocks. Complete aggregate validation remains open.
  - Catalog dictation tests reject empty uploads without accepted requests, financial changes, or provider calls. Valid uploads can reuse rejected keys.
  - B294 corrects invalid native responses. Twelve HTTP cases preserve failed requests, held funds, and stable replay after two restarts.
  - Focused checks passed in 11.559 seconds. Regression passed in 26.631 seconds, and race checks in 160.220 seconds.
  - Go format and static checks passed. The diagnostic replaces old transcription parser coordinates with fresh results.
  - The diagnostic has 175 uncovered statements across 21306 statements, in 174 blocks. Complete aggregate validation remains open.
  - Both public reconciliation commands reject failed native connection access without reports, partial records, processor calls, or financial changes.
  - Restored adapters permit successful reconciliation and stable replay. Broader invalid-input checks passed in 6.140 seconds.
  - Race checks passed in 9.437 seconds. Go format and static checks passed.
  - The combined diagnostic has 205 uncovered statements across 21327 statements, in 204 blocks.
  - Fifteen provider import cases reject invalid route labels, invalid UTC timestamps, and changed sources under one completed run ID.
  - They preserve charges, retained evidence, and original replay. Focused checks passed in 2.779 seconds, and broader race checks in 112.686 seconds.
  - Payment completion and refund tests reject invalid UTC evidence without financial effects, then recover exactly once after valid evidence arrives.
  - Focused payment checks passed in 1.066 seconds. Broader regression passed in 15.544 seconds, and race checks in 15.038 seconds.
  - Provider import UTC race checks passed in 7.270 seconds. Go format and static checks passed.
  - Production code remains unchanged. The combined diagnostic has 207 uncovered statements across 21327 statements, in 206 blocks.
  - The latest complete billing target passed all hosted groups, both clients, and backup restoration.
  - All four browser scenarios passed in 40.4 seconds. The log is `/tmp/llm-proxy-f070-final-controlled-billing.log`.
  - Public `Serve` now has funded HTTP acceptance for two startup and SIGTERM shutdown cycles.
  - Each cycle closes its listener and preserves funds, receipts, and payment creation count.
  - Focused checks passed in 0.994 seconds. Five race runs passed in 39.359 seconds. Go format and static checks passed.
  - Financial signal checks reject unusable paths without partial reports or financial writes. Absolute database paths remain readable.
  - Signal regression passed in 4.355 seconds. Race checks passed in 47.885 seconds. Go format and static checks passed.
  - The real startup entry point rejects failed assignment constraint reads without changes to funded accounts, receipts, or schema.
  - Two failed starts and two successful recovery starts preserve the financial resources.
  - Startup regression passed in 3.198 seconds. The new case passed race checks in 10.070 seconds. Go format and static checks passed.
  - Five observation transaction cases now cover failed or ignored locks, a failed claim read, and a failed unknown-usage case write.
  - Funded HTTP requests retain their reservations without partial charges. Recovery does not repeat provider work.
  - An ignored delivery lock preserves pending accounting through two failed starts and permits exactly one settlement after recovery.
  - Focused checks passed in 6.344 seconds. Race checks passed in 86.353 seconds. Go format and static checks passed.
  - The focused profile covers seven previously uncovered error returns. Production code remains unchanged.
  - The latest complete Go run passed all four test groups and executable probes.
  - Its gate failed with `coverage total 99.0%, want 100.0%`. The report has 222 uncovered statements across 21327 statements.
  - The current report is `coverage.out`. Its log is `/tmp/llm-proxy-f070-acceptance-go-test.log`.
  - Public rating tests now reject incompatible compound bounds, unavailable lower price tiers, and unconstructed snapshots without monetary effects.
  - Focused checks passed in 0.845 seconds. Complete catalog rating race checks passed in 20.320 seconds.
  - Go format and static checks passed. These tests cover exported boundaries without changes to production code.
  - Three public reconciliation cases now cover failed reads after the account lock and an ignored lock update.
  - Each case keeps financial resources and its incomplete checkpoint unchanged, then resumes the same run with stable replay.
  - Focused checks passed in 1.594 seconds, broader regression in 15.101 seconds, and race checks in 17.203 seconds.
  - Go format and static checks passed. Production code remains unchanged in this increment.
  - Normal HTTP tests now cover two tenants with one billing account, concurrent reservations, tenant-scoped retries, and exact settlement.
  - Both cases passed in 6.497 seconds. Race checks passed in 20.194 seconds. Go format and static checks passed.
  - Three charges keep the exact shared remainder after two restarts without more provider work.
  - The first fixture lacked capacity for its new provider URL. Its current origin declarations correct that fixture error.
  - Ledger credits now accept typed metadata. One encoder accepts only closed string fields and supplies valid JSON.
  - Characterization passed in 91.463 seconds, regression in 93.817 seconds, and race checks in 76.542 seconds.
  - Go format and static checks passed. Shared Ledger transactions, encoded metadata, and public contracts remain unchanged.
  - The resumed Go run passed all four proxy groups but failed in the operational harness termination test before coverage aggregation.
  - Its failure was `timed out waiting for operational file: .../preflight-blocked`. That run did not produce current coverage.
  - The same target passed separately, then passed five more times. The original failure cause remains unknown.
  - The termination test now captures child output, reports early exit, and stops its owned process group on failure.
  - Its timeout remains unchanged. Cleanup checks passed in 3.534 seconds, and race checks passed in 4.137 seconds.
  - Go format and static checks passed. The next complete Go run passed all test groups and executable probes.
  - Its coverage gate failed at 98.9%, with 232 uncovered statements across 21334 statements, in 231 blocks.
  - That prior report is saved at `/tmp/llm-proxy-b266-before-metadata.coverprofile`. Its log is `/tmp/llm-proxy-f070-resumed-go-test-diagnostic.log`.
  - Complete controlled billing passed all Go groups, clients, and backup restoration. Four browser tests passed in 39.2 seconds.
  - Alignment HTTP tests now cover failed observation writes, failed credential reads, oversized usage responses, and two authenticated customers.
  - Failures keep funds unchanged. Recovery and two restarts do not cause more provider work or financial effects.
  - Alignment and service regression passed in 40.833 seconds. Race checks passed in 235.744 seconds.
  - Two closed JSON encoders no longer have unreachable serialization failures. External read and journal-write errors remain unchanged.
  - Characterization passed before the refactor. Regression passed in 12.483 seconds, and race checks passed in 161.573 seconds.
  - Go format and static checks passed after the refactor. No public schema or event contract changed.
  - The previous complete Go target passed all groups and probes, then failed with `coverage total 98.9%, want 100.0%`.
  - Its report had 237 uncovered statements across 21333 statements, in 236 blocks. The temporary report is no longer available.
  - Six runtime cases verify occupied ports, listener failures, and cancellation during funds, checkout, and payment-event reads.
  - Each case preserves funded accounts and receipts, closes owned resources, and verifies recovery through two fresh service starts.
  - The occupied-port fixture now uses the same wildcard address as `Serve`. The initial different address family permitted startup.
  - Focused checks passed in 6.463 seconds. Race checks passed in 50.299 seconds, and related regression passed in 39.241 seconds.
  - Go format and static checks passed. No production code or public contract changed in this increment.
  - The complete Go target stopped at B292 before coverage aggregation. B293 also corrected fixture writes into its requested report.
  - A new complete target must establish current coverage. The earlier requested report contains fixture data and is invalid.
  - Twelve funded HTTP cases reject mismatched saved result identities without changes to files, journal records, funds, or charges.
  - Result-read, status-read, and expiry-delete failures keep financial evidence unchanged. Restored dependencies permit recovery or expiry after restart.
  - Public `Serve` rejects two failed recovery reads through fresh database connections without another provider call.
  - Result and startup regression passed in 45.133 seconds. The public startup case passed in 1.529 seconds and race checks in 15.343 seconds.
  - All seventeen result-read cases passed race checks in 206.671 seconds. Go format and static checks passed.
  - The current diagnostic has 255 uncovered statements across 21190 statements. Production code remains unchanged in this step.
  - Configuration now retains a private text-price scope with the resolved offering and validated conditions.
  - Price admission no longer repeats offering lookup, condition validation, or the HTTP output-limit check.
  - Four HTTP protocols reject negative, zero, and excessive output limits without financial effects or provider calls.
  - Focused regression passed in 12.656 seconds. Broader regression passed in 86.536 seconds. Race checks passed in 98.168 seconds.
  - Runtime and CLI checks passed in 58.066 and 3.142 seconds. Go format and static checks passed.
  - Three production files have new coverage coordinates. The current diagnostic lacks CLI and several recovery counts for those files.
  - Final stack CI must establish complete current coverage. The 100.0% requirement remains unchanged.
  - Nine funded HTTP cases reject incomplete text prices and bounds without provider calls or partial financial records.
  - Catalog correction permits one settlement and stable replay after restart. Production code remains unchanged.
  - Regression passed in 5.308 seconds. Race checks passed in 75.717 seconds. Go format and static checks passed.
  - The current diagnostic has 247 uncovered statements across 21195 statements. Complete coverage and final stack CI remain open.
  - Two funded entropy failure cases verify retained evidence, safe recovery, and replay before and after provider dispatch.
  - Polling checks reproduced B289. Its correction stops retries after local financial boundary failures while retaining provider transport recovery.
  - Five routing startup cases reject database read failures without changes to funded accounts or payment receipts.
  - Failed expiry updates keep undispatched holds and journal records unchanged. Recovery releases the hold and rejects the paused worker before dispatch.
  - Expiry regression passed in 1.096 seconds. Race checks passed in 9.804 seconds. Go format and static checks passed.
  - A malformed retained grant scope also rejects startup. Each case verifies repeated rejection and two successful starts after recovery.
  - Authenticated HTTP rejects an absent hosted profile without partial data or private errors and keeps all financial resources unchanged.
  - Startup regression passed in 3.358 seconds. Profile regression passed in 1.367 seconds.
  - All seven cases passed race checks in 53.002 seconds. Go format and static checks passed. Production code remains unchanged.
  - The resolution read test now injects failures at all 19 reads observed through the successful public operation.
  - Repeated failures preserve funds, receipts, and remainders. Recovery and restart permit exactly one settlement.
  - Regression passed in 9.242 seconds. The matrix passed race checks in 133.563 seconds before the next amount refactor.
  - The validated resolution command now carries its parsed numeric amount into the transaction without repeated validation.
  - Resolution regression passed in 27.879 seconds. Selected post-refactor race checks passed in 16.953 seconds.
  - Go format and static checks passed.
  - Four malformed CLI scope cases reject startup before database creation. Runtime and CLI checks passed.
  - Public catalog checks reject excessive sibling cache quantities and preserve exact reservation bounds. Rating regression passed.
  - Full CI passed all Go groups and executable probes, then failed with `coverage total 98.8%, want 100.0%`.
  - The complete profile has 257 uncovered statements across 21192 statements: `/tmp/llm-proxy-b266-typed-stack-ci.coverprofile`.
  - Static, protocol, upstream race, and Python checks passed. The later browser stages did not run.
  - The diagnostic adds the routing and expiry tests over unchanged production code and has 251 uncovered statements.
  - No validation process remains active. Complete coverage and final stack CI remain open.
  - Funded HTTP tests cover assignment read and removal failures, invalid financial queries, and processor portal failures.
  - Eight startup cases reject corrupt usage before settlement and preserve funds through repeated failures and recovery.
  - Price restoration now carries its validated numeric maximum into exposure. The transaction no longer reads the same price twice.
  - Financial characterization passed before and after the refactor. Financial and price-integrity race checks passed.
  - B288 records the separate inconsistent resolution receipt defect.
  - The first new CI run failed on an obsolete second price-read test. Corrected settlement regression passed in 11.368 seconds.
  - Corrected CI passed all Go groups and executable probes, then failed with `coverage total 98.7%, want 100.0%`.
  - Its complete profile has 284 uncovered statements across 21231 statements: `/tmp/llm-proxy-b288-ci-corrected.coverprofile`.
  - The next refactor removes impossible encoding error branches from closed JSON types. It preserves serialization and real boundary errors.
  - Its first build found an unused `fmt` import. That import was removed, and the corrected regression passed in 120.192 seconds.
  - Go format and static checks passed. The refactor changes coverage coordinates in twelve production files.
  - Three resolution HTTP cases verify missing reservation reads, corrupt retained prices, and later credit-list read failures.
  - They preserve funds through repeated rejection, recovery, restart, and replay. All three passed in 1.998 seconds.
  - The selected race check passed in 21.631 seconds. Final stack validation and complete coverage remain open.
  - Seven production files have new coverage coordinates. The earlier complete profile cannot establish their current coverage.
  - Five invariant-read cases show repeated startup rejection with the invariant name and database failure in the error.
  - Three additional schema cases keep funded accounts and receipts unchanged after rejected startup.
  - Seven schema-creation cases show rollback, database closure, and healthy startup after the failure is removed.
  - Startup regression passed in 24.679 seconds. Selected startup race checks passed in 101.900 seconds.
  - Journal HTTP tests now cover storage failures, account isolation, and pagination under the OpenAPI contract.
  - The shared fixture uses one canonical grant identifier. Financial read regression passed in 3.389 seconds and race checks in 38.046 seconds.
  - The resumed diagnostic has 298 uncovered statements across 21225 statements. Production code is unchanged in this step.
  - Final stack CI failed with `coverage total 98.6%, want 100.0%` after all four Go groups and executable probes passed.
  - Static checks, protocol acceptance, upstream race checks, and Python checks passed. The later browser stages did not run.
  - The full profile confirms 298 uncovered statements in 290 blocks across 21225 statements: `/tmp/llm-proxy-b266-resume-ci.coverprofile`.
  - This profile replaces the earlier diagnostics. The log is `/tmp/llm-proxy-b266-resume-ci.log`.
  - Four additional HTTP search cases verify mixed output, missing tool types, missing actions, and absent tool identities.
  - They preserve exact counts or explicit unknown quantities, exclude private content, and prevent repeated provider work after replay.
  - Search regression passed in 4.818 seconds. The new cases passed with race detection in 11.090 seconds.
  - Go lint and formatting passed. No production code or public contract changed in this increment.
  - Four startup cases verify rejection for missing primary keys, nullable required columns, and absent check or foreign-key constraints.
  - Rejected startup preserves funded accounts, receipts, and schema. Restored metadata permits restart with unchanged financial resources.
  - Regression passed in 6.221 seconds. The four new cases passed with race detection in 27.508 seconds.
  - Six Dictator financial cases reject unknown native job states without charges, artifact transfer, or repeated provider work.
  - Those cases passed with race detection in 39.305 seconds. Final Go lint and formatting passed.
  - The current diagnostic has 323 uncovered statements across 21225 statements. Both changed production files use current coordinates.
  - The subsequent stack CI run passed all four Go groups, executable probes, upstream race checks, and Python checks.
  - Its remaining failure is `coverage total 98.5%, want 100.0%`.
  - The complete native profile has 321 uncovered statements across 21225 statements: `/tmp/llm-proxy-f070-dictator-stack-ci.coverprofile`.
  - This complete profile supersedes the combined diagnostic. The log is `/tmp/llm-proxy-f070-dictator-stack-ci.log`.
  - Payment checks cover rejected evidence, refund history, tax-inclusive rounding, financial rollback, and unchanged receipts and balances after failure.
  - Authority checks cover atomic writes, failed reads, random-source failures, provider qualification, pagination, and concurrent creation and rotation.
  - Payment reconciliation checks cover exact differences, checkpoint recovery, concurrency, and immutable reports without new Ledger entries.
  - Provider reconciliation checks cover invalid imports, failed reads and writes, retained evidence, and unchanged customer charges.
  - Funds-resolution checks cover financial rollback, completed receipt reads, restart replay, and one monetary effect.
  - B267 fixes the shared decoder defect found by these checks. Trailing JSON cannot trigger management writes.
  - Startup checks preserve pending delivery and financial resources after failure. Restart does not repeat provider work.
  - Admission checks reject before dispatch and preserve funds without partial request, price, or reservation records.
  - Added 20 adjustment scenarios for refund-hold refresh, failed reads, corrupt records, processor outages, and retry checkpoint failures.
  - Refund-hold refresh reserves the pending refund before later usage. Failed refresh leaves no admitted request or provider call.
  - Unapplied adjustments preserve balances, holds, receipts, and Ledger history. Restart and repeated evidence have one refund effect.
  - Added 17 checkout scenarios for failed reads and writes, processor outages, and customer creation recovery.
  - Checkout restart creates one transaction. Repeated payment events credit USD 5 once without additional Ledger entries.
  - Added 22 text execution scenarios for failed reads and writes, truncated responses, and uncertainty recovery.
  - Restart releases undispatched holds and preserves holds for unresolved usage. Replays do not repeat provider work.
  - Added 25 funded media scenarios for failed claims, dispatch, evidence reads, and completion checkpoints.
  - Failed media completion leaves outputs unpublished. Recovery preserves operation identity and prevents repeated provider work.
  - Added 28 credit scenarios for failed reads and writes, corrupt retained amounts, and invalid commands.
  - Failed credits preserve balances, remainders, tenant usage, and settlement records. Recovery applies one credit through the same HTTP resource.
  - Added 32 retained-price scenarios for corrupt data, invalid bounds, and prices that do not match the accepted request.
  - Invalid prices preserve pending delivery and customer funds. Restoration settles once without another provider call.
  - B268 fixes the stored-price error response found by these checks.
  - Added 20 settlement scenarios for later read failures, corrupt amounts, and reservation conflicts after Ledger effects.
  - Failed settlement preserves pending delivery, holds, and funds. Restoration settles once without another provider call.
  - B269 fixes the invalid balance response found by these checks and shares the remainder validator across financial boundaries.
  - Added 17 held-reservation scenarios for failed reads and writes before and after provider dispatch.
  - Failed recovery preserves financial resources, attempts, and reconciliation cases. Restart releases only undispatched holds.
  - Dispatched work keeps its hold for reconciliation. Repeated restart has no new Ledger effect or provider call.
  - Added seven delayed-accounting scenarios after a waiver or partial operator charge.
  - Later evidence updates provider costs and exposure without changing the decision, balance, remainder, or tenant usage.
  - Failed delivery preserves the earlier exposure record and pending evidence. Restart retains one exposure record and one case.
  - Added 76 financial-read scenarios for storage failures, corrupt charges and prices, invalid queries, missing resources, and account isolation.
  - Failed reads return no partial financial data. Restored storage returns the original resources without new provider work.
  - A new billing account reads zero funds without creating Ledger or financial account records.
  - Added 18 credit-read scenarios for corrupt receipts, corrupt usage credits, storage failures, and restoration.
  - B270 fixes corrupt credit receipt publication. Restored records preserve financial resources and idempotent command replay.
  - Added nine account-creation scenarios for storage failures, entropy failures, cancellation, and competing service instances.
  - Failed creation retains no account or financial effects. Restart recovers one account for the accepted intent.
  - Competing instances share one account for the same intent and reject a different intent.
  - Added 29 financial-signal scenarios for unavailable storage, corrupt amounts, unreadable queue timestamps, and inconsistent comparison evidence.
  - Failed CLI reads publish no partial report and preserve durable database bytes. Restoration returns the original signals.
  - Funded checks preserve balances, charges, pending delivery, and provider call counts.
  - Balance reads now retain numeric cents and validated fractions until output. Financial signals no longer parse validated API strings again.
  - Database validation and public response fields remain unchanged. The refactor removes two unreachable parsing errors.
  - Characterization verifies two maximum int64 account balances and their exact aggregate through HTTP and public signal reads.
  - Added 17 result-publication scenarios for storage failures, corrupt completion data, and valid tool-only results.
  - B271 rejects incomplete saved completions before recovery, replay, and status output.
  - Failed recovery preserves held funds and pending evidence. Restoration permits one settlement without another provider call.
  - Added 20 inbox scenarios for malformed HTTP inputs, incomplete bodies, replay read failures, and exact large-number identity.
  - Rejected inputs preserve the original event, receipt, balance, and Ledger history. Restart does not repeat an applied credit.
  - Signed event replay preserves exact JSON numbers and rejects a one-unit difference above the exact integer range of float64.
  - Added 16 startup scenarios for failed environment reads and writes, mixed environments, incomplete schemas, and invalid processor URLs.
  - The public service rejects invalid startup before HTTP admission. Restoration permits two normal starts with unchanged financial resources.
  - Added 12 funding-credit scenarios for account locks, Ledger writes, receipt reads, refund records, and balance reads.
  - Failed credit stops HTTP startup and preserves the pending event without partial financial records.
  - Restoration and completion replay retain one USD 5 credit, one receipt, and unchanged Ledger history.
  - Payment worker assembly now consumes the validated database, catalog, and shared client without duplicate dependency checks.
  - The refactor removes two duplicate checks and their unreachable caller error paths. External configuration and database errors remain unchanged.
  - Added 10 funding-order scenarios for failed admission, replay reads, authorization, invalid queries, and restart recovery.
  - Failed admission preserves existing orders, delivery records, receipts, and funds. Recovery retains one order and delivery for the request.
  - Added 10 payment-state scenarios for failed storage, malformed events, processor outages, incomplete evidence, and cancellation after verified funding.
  - Failed startup closes the listener and preserves the pending event. Recovery applies cancellation once without partial financial records.
  - Cancellation cannot reverse verified funding. Conflicting evidence remains in reconciliation until matching completed-payment evidence resolves it.
  - Hosted scopes now retain validated conditions, attempt limits, and transport from the immutable catalog.
  - Media admission no longer repeats service or model resolution. Startup validation and request-specific pricing remain unchanged.
  - Eight root-command scenarios reject empty, duplicate, unknown-service, and invalid-condition scopes before startup or database creation.
  - B272 fixes the empty hosted-object defect found by these checks. Omitted hosted configuration remains disabled.
  - B273 preserves explicit payment configuration for validation. Empty objects no longer silently disable payments.
  - Payment presence and CLI regression passed in 8.578 seconds. All 87 selected CLI race scenarios passed in 95.615 seconds.
  - Runtime HTTP checks passed in 36.644 seconds. Final CLI configuration checks passed in 7.389 seconds.
  - All 82 selected CLI race scenarios passed before the final lookup refactor. Final CLI, lint, and format checks passed afterward.
  - Earlier increments retain their focused regression and race results in PR 344 and its commits.
  - Public catalog checks reject fractional tokens, excessive quantities, incompatible units, incomplete selections, and invalid imported conditions.
  - Missing supplier prices and tier gaps remain unavailable. Rejected inputs and caller mutations cannot change accepted prices.
  - Catalog regression passed in 1.624 seconds. All 43 selected catalog race scenarios passed in 17.570 seconds.
  - Go lint and format checks passed after the final test change. No production code changed in this increment.
  - Ten public startup scenarios reject incomplete funds storage, incorrect Ledger indexes, and unavailable metadata.
  - Rejected startup preserves the schema and financial resources. Restored storage permits two normal starts without repeated financial effects.
  - All ten startup scenarios passed in 4.752 seconds. Their race run passed in 68.107 seconds. Lint and format checks passed.
  - Five funded media scenarios cover failed claim renewal and failed authorization after dispatch intent.
  - Rejected provider calls and interrupted work retain funds without partial output. Restart cannot repeat the provider submission.
  - Media recovery and the new scenarios passed in 22.151 seconds. No production code changed.
  - All five new race scenarios passed in 57.154 seconds. Go lint and format checks passed.
  - Reservation calculation now retains the exact numeric charge instead of parsing its generated output representation.
  - External monetary inputs still pass boundary validation. Integer-cent overflow and rounding remain unchanged.
  - Three characterization cases verify minimum charges, fractional cents, overflow, repeated calculations, and immutable snapshots.
  - Rating and funds regression passed in 21.556 seconds. Hosted rating regression passed in 25.954 seconds.
  - All 48 selected race scenarios passed in 28.643 seconds. Go lint and format checks passed.
  - Two normal-runtime restart scenarios reject queued media after hosted configuration or the accepted offering scope is removed.
  - Rejected work causes no provider call or output. Reconciliation releases unused funds, and restored authorization cannot repeat the operation.
  - Both scenarios passed in 2.850 seconds. Their race run passed in 31.603 seconds. Go lint and format checks passed.
  - B274 fixes hosted admission assignment after media worker startup. Retained-scope recovery and removed-scope rejection pass through normal HTTP.
  - The B274 component run exhausted the package timeout. B275 records the aggregate validation failure.
  - B275 restored complete Go execution with owned media shutdown and two disjoint test passes.
  - Both test passes and executable probes finished. The current aggregate profile has 438 uncovered statements across 21172 statements.
  - The command failed the unchanged gate with `coverage total 97.9%, want 100.0%`.
  - Use `/tmp/llm-proxy-b275-coverage.out` for current coverage. Earlier focused diagnostics are superseded.
  - Added 14 funded media cancellation scenarios for failed storage before and after provider dispatch.
  - Failed queued cancellation preserves the operation and funds. Recovery releases unused funds once without provider calls.
  - Failed or unsupported cancellation after dispatch preserves the reservation. Uncertain provider results cannot trigger another submission after restart.
  - The new checks passed in 11.929 seconds. Their race run passed in 166.327 seconds. Go lint and formatting passed.
  - The combined diagnostic has 434 uncovered statements across 21172 statements. No production code changed in this increment.
  - Use `/tmp/llm-proxy-b266-media-cancellation-diagnostic.coverprofile` for the updated diagnostic. It does not replace aggregate CI.
  - Extended the normal catalog runtime fixture with ordered image, audio, and mixed input acceptance.
  - Image checks cover 37 offerings across seven providers. Audio and mixed checks each cover eight offerings across two providers.
  - The text regression retains all 67 offerings across 13 providers and four HTTP interfaces.
  - Each media case verifies exact charges, settlement, replay, and rejection of changed media without another provider call.
  - The complete matrix passed in 28.715 seconds. Media input race checks passed in 61.995 seconds. Go lint and formatting passed.
  - The combined diagnostic now has 433 uncovered statements across 21172 statements. Production code is unchanged.
  - Use `/tmp/llm-proxy-b266-multimodal-diagnostic.coverprofile` for the latest diagnostic. Earlier totals are superseded.
  - Added 12 journal admission scenarios for failed tenant locks, request writes, authority reads, and identifier generation.
  - Malformed grant scope and absent or future credential qualification reject admission before reservation.
  - Rejected requests preserve funds without journal, price, reservation, or provider effects. Restored dependencies admit once and preserve restart replay.
  - The new checks passed in 6.143 seconds. Their race run passed in 77.700 seconds. Go lint and formatting passed.
  - The latest combined diagnostic has 422 uncovered statements across 21172 statements. Production code is unchanged.
  - Use `/tmp/llm-proxy-b266-journal-admission-diagnostic.coverprofile` for the latest diagnostic. It does not replace aggregate CI.
  - Added 14 result replay scenarios for saved identity conflicts and incomplete publication before claim expiry.
  - Conflicts preserve financial resources. Missing results remain pending before expiry and become uncertain after recovery without another provider call.
  - Replay and status reuse all six identity checks at the filesystem boundary. Duplicate checks after that boundary are removed.
  - Characterization passed before the refactor in 9.677 seconds. Broad regression passed in 101.679 seconds.
  - Failed-completion replay passed in 1.033 seconds. The new scenarios passed with race detection in 151.960 seconds.
  - Go lint and formatting passed. No public API or event contract changed.
  - The current diagnostic has 414 uncovered statements across 21170 statements. Changed production files use only current coverage counts.
  - Use `/tmp/llm-proxy-b266-result-replay-diagnostic.coverprofile` for the latest diagnostic. It does not replace aggregate CI.
  - Added eight interrupted journal scenarios for failed recovery of accepted, dispatched, and observed work.
  - Failed reads and writes preserve funds, attempts, observations, and reconciliation cases through public HTTP resources.
  - B276 corrects premature terminal response publication found by these checks. Restored accepted work dispatches once.
  - Previously dispatched work remains uncertain and retains held funds without another provider call.
  - Focused checks passed in 4.968 seconds, broad regression in 108.118 seconds, and race checks in 72.123 seconds.
  - Go lint and formatting passed. The current diagnostic has 406 uncovered statements across 21172 statements.
  - Use `/tmp/llm-proxy-b276-diagnostic.coverprofile`. The changed production file uses only current coverage counts.
  - Added 12 normal application startup scenarios for interrupted dispatch, unpublished result, and funds recovery failures.
  - Failed construction preserves financial and journal resources. Restored storage permits HTTP replay without another provider call.
  - A later funds failure retains the recovered result receipt. Subsequent startup settles once.
  - All 12 scenarios passed in 7.069 seconds. Race checks passed in separate groups of 11 and one scenario.
  - The race groups passed in 88.835 and 13.080 seconds. Go lint and formatting passed after formatting the new test file.
  - The diagnostic has 396 uncovered statements across 21172 statements. No production code changed.
  - Use `/tmp/llm-proxy-b266-completion-startup-diagnostic.coverprofile`. Complete aggregate CI remains open.
  - Added eight payment scenarios for malformed events, unknown checkouts, supplier changes, missing adjustment evidence, and refund timing.
  - Unverified events retain reconciliation reasons without credits. Valid completion and restart retain one funding credit and one refund effect.
  - A pending refund cannot hold more than the remaining payment principal. Rejection releases that hold without reversing an approved refund.
  - Focused checks passed in 3.509 seconds and race checks in 46.507 seconds. Go lint and formatting passed.
  - No production code changed. The current diagnostic has 384 uncovered statements across 21172 statements.
  - Use `/tmp/llm-proxy-b266-deferred-payments-diagnostic.coverprofile`. This diagnostic does not replace aggregate CI.
  - Added five tenant budget scenarios for failed account locks, failed limit writes, corrupt admission usage, and inconsistent credit usage.
  - Failed writes preserve limits, revisions, and funds. Invalid usage rejects admission before dispatch and rejects credits before negative totals.
  - Restored storage permits one admission or credit. HTTP replay and restart preserve exact usage and financial effects.
  - Tenant regression passed in 5.521 seconds. New scenario race checks passed in 39.614 seconds. Go lint and formatting passed.
  - No production code changed. The current diagnostic has 385 uncovered statements across 21172 statements.
  - Use `/tmp/llm-proxy-b266-tenant-recovery-diagnostic.coverprofile`. Complete aggregate CI remains open.
  - The Governor check and a direct retry returned HTTP 404 from `https://issues-api.mprlab.com/api/contracts/issue-format`.
  - Changed prose and `git diff --check` passed. Preserve the local issue format until its authoritative source is available.
  - The required coverage gate, complete F070 acceptance, and final stack CI remain open.
  - Added four search limit scenarios for failed and corrupt price reads before initial dispatch and continuation.
  - Initial rejection causes zero provider calls. Continuation rejection preserves the prior call and its exact costs.
  - Restart releases undispatched holds and retains reconciliation holds after prior dispatch. Repeated replay cannot repeat financial effects.
  - Search regression passed in 7.743 seconds and race checks in 35.912 seconds. Go lint and formatting passed.
  - No production code changed. No public API or event contract changed.
  - The diagnostic has 382 uncovered statements across 21172 statements. Use `/tmp/llm-proxy-b266-tool-limit-diagnostic.coverprofile`.
  - Added six assignment mutation scenarios and two collection read scenarios through authenticated HTTP.
  - Failed storage operations preserve tenant profiles, selected grants, and balances. Restoration applies one assignment across restart and replay.
  - A separate scenario verifies ordered hosted and customer-owned assignments across providers. A conflicting grant cannot change the original selection.
  - Assignment regression passed in 4.031 seconds and race checks in 41.997 seconds. Go lint and formatting passed.
  - No production code or public contract changed.
  - The diagnostic has 373 uncovered statements across 21172 statements. Use `/tmp/llm-proxy-b266-assignment-diagnostic.coverprofile`.
  - Added four signed webhook scenarios for older and conflicting transaction and adjustment revisions.
  - Conflicts preserve the refund hold and retained evidence. Valid evidence after restart applies one refund without repeated financial effects.
  - Transaction revision checks remain at the processor observation boundary. The duplicate timestamp check in adjustment comparison is removed.
  - Separate adjustment identity and revision checks remain. Hold refresh reuses its saved evidence without a processor read.
  - Characterization passed before the refactor in 2.294 seconds. Full payment regression passed in 121.207 seconds.
  - Race checks passed in 29.844 seconds. Admission and balance checks passed in 5.056 and 0.961 seconds.
  - Go lint and formatting passed. No public API or event contract changed.
  - The diagnostic has 372 uncovered statements across 21170 statements. The changed production file uses only current coverage counts.
  - Use `/tmp/llm-proxy-b266-payment-revisions-diagnostic.coverprofile`. Complete aggregate CI and F070 acceptance remain open.
  - Net charge calculation now returns its exact rational after validation of retained charges and credits.
  - Settlement consumes that rational directly. Charge responses encode numerator and denominator strings at the HTTP boundary.
  - Stored amount validation and rounding are unchanged. No public API or event contract changed.
  - Existing characterization passed before the refactor in 3.181 seconds. Financial regression passed in 149.702 seconds.
  - Race checks passed in 36.926 seconds. Go lint and formatting passed.
  - The diagnostic has 371 uncovered statements across 21168 statements. Changed production files use only current financial regression counts.
  - Use `/tmp/llm-proxy-b266-net-charge-diagnostic.coverprofile`. Complete aggregate CI and F070 acceptance remain open.
  - Added three grant transition scenarios for a failed read after grant and audit writes inside the transaction.
  - Suspension, reactivation, and revocation failures preserve grant history, assignments, and funds through authenticated HTTP.
  - Restoration applies one transition after restart. Stale revision retries cannot repeat the transition or change prior audit records.
  - Grant and authority regression passed in 4.519 seconds. Race checks passed in 18.680 seconds. Go lint and formatting passed.
  - Initial test errors concerned typed grant states and owner sessions. The corrected fixture uses the existing authorization contract.
  - No production code or public contract changed. The diagnostic has 370 uncovered statements across 21168 statements.
  - Use `/tmp/llm-proxy-b266-grant-transition-diagnostic.coverprofile`. Complete aggregate CI and F070 acceptance remain open.
  - B277 fixes a failed grant transition that committed state and audit history before scope decoding returned an error.
  - Stored grants now return typed scope from the database boundary. Transition result decoding occurs before commit.
  - Creation responses reuse validated request scope. Response code does not decode stored bytes again.
  - Four new corruption scenarios verify rejection before and after transaction writes, restoration, and restart without repeated audit effects.
  - Targeted checks passed in 2.865 seconds. Grant, authority, and assignment regression passed in 10.690 seconds.
  - Race checks passed in 38.900 seconds. Go lint and formatting passed. No public schema or event contract changed.
  - The diagnostic has 366 uncovered statements across 21165 statements. Use `/tmp/llm-proxy-b277-diagnostic.coverprofile`.
  - Old grant coverage coordinates were discarded. The store interface change preserves executable source and coverage coordinates.
  - Complete aggregate CI and F070 acceptance remain open.
  - B278 rejects invalid retained account remainders before payment holds or provider dispatch.
  - Five corruption scenarios previously returned HTTP 200. They now return HTTP 503 with zero provider calls and no partial financial effects.
  - The admission boundary reuses the existing remainder validator. Restoration, replay, and restart preserve one exact settlement.
  - Targeted checks passed in 2.739 seconds. Financial regression passed in 144.422 seconds, and race checks passed in 35.706 seconds.
  - Go lint and formatting passed. No public schema or event contract changed.
  - The diagnostic has 366 uncovered statements across 21167 statements. Use `/tmp/llm-proxy-b278-diagnostic.coverprofile`.
  - Old coverage coordinates for `hosted_funds.go` were discarded. Complete aggregate CI and F070 acceptance remain open.
  - Added seven admission scenarios for corrupt retained prices, an ignored account lock, and conflicting prices or reservations before dispatch.
  - Failed initial admission preserves all financial resources. Conflicting attempts retain the original hold and create no provider work or observations.
  - Replay leaves funds unchanged. Restart releases holds for undispatched work once and preserves the failed result.
  - Focused checks passed in 4.052 seconds. Admission and text regression passed in 25.819 seconds.
  - Race checks passed in 55.554 seconds. Go lint and formatting passed. No production code or public contract changed.
  - The diagnostic has 362 uncovered statements across 21167 statements. Use `/tmp/llm-proxy-b266-reservation-integrity-diagnostic.coverprofile`.
  - Production source coordinates are unchanged. Complete aggregate CI and F070 acceptance remain open.
  - Settlement now consumes its calculated rational directly and preserves the original total for persistence and tenant usage.
  - Credit calculation retains its parsed amount with the cent effect and next remainder. Tenant accounting no longer parses it after posting.
  - Public amount validation, stored remainder validation, rounding, overflow checks, and representations are unchanged.
  - Existing characterization passed before the refactor in 4.950 seconds and after the final change in 5.101 seconds.
  - Catalog and financial regression passed in 161.064 seconds. Race checks passed in 68.909 seconds. Go lint and formatting passed.
  - No new tests, shared package changes, public schema changes, or event changes were required.
  - The diagnostic has 361 uncovered statements across 21167 statements. Use `/tmp/llm-proxy-b266-exact-settlement-diagnostic.coverprofile`.
  - Old coordinates for all three changed production files were discarded. Complete aggregate CI and F070 acceptance remain open.
  - Added four media scenarios for failed uncertainty writes and an ignored journal claim.
  - Failed writes preserve funds and running work without partial observations or cases. Restart records uncertainty without repeated provider work.
  - Ignored claims preserve queued work without provider calls. Restoration executes once and preserves exact settlement across restart.
  - Focused checks passed in 3.949 seconds. Hosted media regression passed in 58.936 seconds, and race checks passed in 60.825 seconds.
  - Go lint and formatting passed. No production code or public contract changed.
  - Initial test errors concerned the worker log event and the HTTP response validator. Both fixture errors are corrected.
  - The diagnostic has 359 uncovered statements across 21167 statements. Use `/tmp/llm-proxy-b266-media-uncertainty-diagnostic.coverprofile`.
  - Production source coordinates are unchanged. Complete aggregate CI and F070 acceptance remain open.
  - B279 fixes incomplete credential documents that permitted funded media provider calls.
  - The shared read boundary now requires the complete catalog field set before returning provider settings.
  - Eight media scenarios and two text scenarios verify corrupt records, foreign credential bindings, unchanged funds, and restart replay.
  - Existing catalog fixtures now validate complete fields before encryption and explicitly supply the DashScope workspace URL.
  - Targeted checks passed in 7.611 seconds. Catalog checks passed in 36.865 seconds, and broad hosted regression passed in 187.425 seconds.
  - Race checks passed in 109.660 seconds. Go lint and formatting passed. No public schema or event contract changed.
  - The diagnostic has 355 uncovered statements across 21169 statements. Use `/tmp/llm-proxy-b279-diagnostic.coverprofile`.
  - Old credential loader coordinates were discarded. Complete aggregate CI and F070 acceptance remain open.
  - B280 restores explicit cancellation retries after an unsupported provider outcome on running work.
  - Four funded scenarios cover failed authority reads, absent authority, provider errors, and failed observation writes.
  - Failed cancellation preserves funds. Restoration confirms cancellation without repeated synthesis or financial effects.
  - Targeted checks passed in 11.566 seconds. Broad media regression passed in 165.289 seconds, and boundary checks passed in 2.117 seconds.
  - Race checks passed in 35.442 seconds. Go lint and formatting passed. No public schema or event contract changed.
  - The diagnostic has 350 uncovered statements across 21169 statements. Use `/tmp/llm-proxy-b280-diagnostic.coverprofile`.
  - Old media service coordinates were discarded. Only current regression and boundary counts contribute coverage for that file.
  - B281 rejects changed retained refund evidence before reconciliation, hold refresh, receipt reads, and identical event replay.
  - Fifteen new scenarios verify rejection, restoration, financial conservation, and recovery without repeated effects.
  - Focused checks passed in 6.544 seconds. Payment and funds regression passed in 243.435 seconds.
  - Race checks passed in 97.840 seconds. Go lint and formatting passed. No public schema or event contract changed.
  - The diagnostic has 349 uncovered statements across 21173 statements. Use `/tmp/llm-proxy-b281-diagnostic.coverprofile`.
  - Old coordinates for both changed production files were discarded.
  - B282 rejects refund projection amounts and hold identities that disagree with the retained evidence.
  - Thirty-three new scenarios verify financial rejection, restoration, replay, and recovery with the existing Ledger journal.
  - Focused checks passed in 17.815 seconds. Payment and funds regression passed in 254.333 seconds.
  - Race checks passed in 180.596 seconds. Go lint and formatting passed. No public schema or event contract changed.
  - The diagnostic has 350 uncovered statements across 21180 statements. Use `/tmp/llm-proxy-b282-diagnostic.coverprofile`.
  - Old adjustment source coordinates were discarded. Earlier validation now intercepts corrupt holds before a Ledger constructor error path.
  - Admission, settlement, credits, and refund holds now share typed Ledger input construction.
  - The shared constructors preserve all errors. Metadata, idempotency keys, service calls, transaction ownership, and Ledger v1.1.0 remain unchanged.
  - Existing public characterization passed before the refactor in 27.396 seconds and after the final change in 28.453 seconds.
  - Payment and funds regression passed in 258.262 seconds. Race checks passed in 118.602 seconds. Go lint and formatting passed.
  - No new tests, shared dependency changes, public schemas, or event contracts were required.
  - The diagnostic has 339 uncovered statements across 21159 statements. Use `/tmp/llm-proxy-b266-ledger-inputs-diagnostic.coverprofile`.
  - Old coordinates for all four changed production files were discarded. The new input constructors have complete statement coverage.
  - Complete aggregate CI and F070 acceptance remain open.
  - Added seven CLI rejection scenarios for missing configuration, missing files, invalid run identifiers, and changed provider source bytes.
  - Failed commands emit no reconciliation report, preserve database bytes, and leave completed report replay unchanged.
  - Payment regression passed in 146.234 seconds. CLI regression passed in 2.958 seconds. Go lint and formatting passed.
  - Initial test assertions rejected normal Cobra usage output and compared a stale WAL snapshot across successful replays.
  - The corrected tests permit usage text and capture database bytes immediately before each failed command. No production code changed.
  - The complete Go component timed out after 601.139 seconds without a new merged profile. B284 records retained shutdown resources.
  - Charge decoding now keeps validated numeric amounts through summaries, settlement, and financial exposure calculations.
  - Public amounts, unresolved states, customer credits, and authorization limits are unchanged. Database validation remains at the boundary.
  - HTTP characterization passed before the refactor in 20.635 seconds and after the refactor in 20.547 seconds.
  - Financial regression passed in 177.904 seconds. Race checks passed in 292.895 seconds. Go lint and formatting passed.
  - The diagnostic has 329 uncovered statements across 21215 statements. Use `/tmp/llm-proxy-b266-numeric-diagnostic.coverprofile`.
  - Old coordinates for all seven changed production files were discarded. Complete aggregate CI and F070 acceptance remain open.
  Requirements:
  - Cover missing public behaviors and financial failure boundaries with the real service components.
  - Preserve the required coverage threshold and the current provider scope.
  - Remove unreachable or obsolete paths only when the current contract does not require them.
  Validation:
  - Run focused component checks during correction.
  - Pass the existing Go coverage gate and final stack CI.

- [x] [B265] (P1) Reject incomplete cost bounds for Responses image requests.
  Evidence:
  The funded image fixture accepts a Responses request with only an Images price snapshot and reservation.
  The response model can incur additional costs outside that bound.
  Requirements:
  - Reject hosted requests before dispatch when the selected snapshot cannot bound all paid components.
  - Keep customer funds unchanged after rejection.
  - Keep complete Responses billing in F070 scope.
  Validation:
  - Verify rejection through HTTP for image generation and editing, with no provider calls or financial effects.
  - Run image financial and normal runtime regression checks.
  Resolution:
  The integration test first returned `202` instead of `503` for generation and editing.
  Media financial admission now rejects the incomplete Responses cost bound before dispatch.
  The HTTP checks verify unchanged funds, zero charges, and zero provider calls after repeated rejection.
  Related image, rating, admission, worker, and normal runtime checks passed in 10.932 seconds. Go lint passed.
  Complete Responses billing remains open under F070. B266 owns the separate coverage failure.

- [x] [B264] (P1) Correct OpenAPI payment route and authentication fixtures.
  Evidence:
  Stack CI compares the complete route contract with a fixture that disables payments.
  The authentication test expects `TAuthSession` for the Paddle webhook, which requires `PaddleSignature`.
  Requirements:
  - Configure controlled payments in the complete route inventory fixture.
  - Verify the Paddle signature header scheme and webhook authentication requirement.
  - Preserve disabled payment behavior.
  Validation:
  - Run focused OpenAPI and payment checks, then the final stack CI checkpoint under F070.
  Status:
  The complete route fixture now configures controlled payments. Authentication expectations now include the Paddle signature scheme.
  `make test-openapi-contract` passed in 5.467 seconds. Format checks passed.
  The subsequent stack run passed all Go tests, including both OpenAPI checks. B266 owns its separate coverage failure.

- [x] [B263] (P1) Correct the CLI catalog rejection fixture.
  Evidence:
  Stack CI rejects catalog schema version 7, but the test expects an error for version 6.
  The production loader reports the submitted invalid value correctly.
  The fixture now derives its values from the canonical version. Focused catalog checks and format checks pass.
  The subsequent stack run passed all Go tests, including CLI catalog rejection. B266 owns its separate coverage failure.
  Requirements:
  - Derive the invalid schema value and expected error from the canonical version.
  - Include CLI catalog rejection tests in the existing provider catalog target.
  Validation:
  - Run the focused provider catalog checks and the final stack CI checkpoint.

- [x] [B262] (P1) Admit and settle priced dictionary services without a model.
  Goal:
  Use the shared financial contract for the existing dictionary creation service.
  Evidence:
  Normal HTTP admission returns `financial_admission_unavailable` with HTTP 503 instead of HTTP 402 for an unfunded, explicitly priced service.
  Financial admission resolves only model offerings. Dictionary execution does not retain a measured call quantity.
  Requirements:
  - Resolve declared services without an invented model.
  - Bound each dictionary attempt to its single native creation call.
  - Retain a successful call from a validated provider receipt, including receipt recovery.
  - Require an explicit catalog rate per call before financial admission.
  - Preserve unknown financial outcomes when no valid receipt exists.
  Validation:
  - Verify exact provider costs, customer charges, funds release, and replay through normal HTTP execution.
  - Reject unfunded requests without provider work.
  - Keep controlled fixture rates separate from supplier rate qualification.
  Resolution:
  Service admission now resolves the declared service and uses the adapter's single-call bound.
  Dictionary receipts supply exact call evidence through the existing usage journal, including receipt recovery.
  Normal HTTP acceptance passed exact markup, automatic settlement, replay, zero balance, and rejection without provider work.
  Recovery checks passed after failed usage and terminal writes. Invalid receipts remain uncertain without measured usage.
  Related service, media rating, and normal runtime checks passed. Go lint passed.

- [x] [B261] (P1) Include provider service prices in the shared pricing index.
  Goal:
  Use declared service prices through the same exact pricing API as model offerings.
  Evidence:
  Public catalog tests returned `price_not_cataloged` for declared alignment and dictionary service rates.
  The same lookup also lost the reason and source for unavailable service prices.
  Requirements:
  - Index validated service prices by provider and operation with an empty model.
  - Keep the service declaration as the only price source.
  - Preserve exact markup, charge bounds, snapshot immutability, and unavailable price evidence.
  - Reject invented model identifiers and retain unknown usage without a charge.
  Validation:
  - Verify both existing provider services through the public catalog API.
  - Run catalog and hosted rating regression checks.
  - Keep actual provider rate and metering qualification separate from controlled calculation tests.
  Resolution:
  The shared price index now includes validated service declarations without an invented model.
  Public API tests passed exact markup, charge bounds, immutable snapshots, unknown usage, and unavailable price evidence for both services.
  Catalog, provider service, hosted rating, and runtime regression checks passed. Go lint also passed.

- [x] [B260] (P1) Accept explicit routing defaults within assigned hosted grants.
  Goal:
  Let a customer select a model from an assigned hosted grant without customer-owned provider credentials.
  Evidence:
  The funded browser test assigned an active OpenAI grant and selected `gpt-4.1`.
  The defaults resource returned HTTP 400 with `managed_routing_defaults_invalid: reason=provider_key_ineligible`.
  Requirements:
  - Validate hosted defaults against the assigned grant model and operation scope.
  - Preserve explicit model selection through reload and restart.
  - Keep provider credentials private and enforce execution authority at admission.
  - Reject defaults outside the grant scope without a default route substitution.
  Validation:
  - Save and read an allowed default through authenticated HTTP and the browser.
  - Reject another model, another operation, and another account.
  - Verify suspended grants retain the saved selection but cannot execute.
  Resolution:
  The server validates hosted defaults against the assigned grant scope at request time and startup.
  Browser profiles identify assigned hosted providers without exposing credentials.
  Authenticated HTTP checks passed for allowed defaults, rejected scope, account isolation, restart, and connection conflicts.
  The funded browser test passed saved selection, suspension, and zero dispatch after suspension.
  Routing, startup, account connection, hosted browser, Go lint, and frontend lint checks passed.

- [x] [B259] (P1) Reject recurring Paddle prices before prepaid checkout.
  Goal:
  Enforce the F069 one-time funding contract before the service creates or exposes a checkout.
  Evidence:
  A controlled recurring price returns a checkout through the authenticated funding resource.
  The public HTTP test reports `status=200 want=404` and retains a processor transaction.
  The shared transaction representation does not retain the price billing cycle.
  Resolution:
  The worker now reads the price through the existing shared client before transaction creation or uncertain recovery.
  It rejects recurring prices and incompatible amounts without a checkout. Unavailable reads remain retryable without dispatch intent.
  Payment, checkout, browser, Go lint, frontend lint, and formatting checks passed.
  The checkout suite passed in 6.271 seconds. Both payment browser scenarios passed in 22.6 seconds.
  Requirements:
  - Read the selected price through the existing shared Paddle commerce client.
  - Require the retained price identity, funding amount, and a nonrecurring billing cycle before transaction creation.
  - Keep unavailable price reads retryable without a transaction dispatch intent.
  - Preserve uncertain checkout recovery without another transaction creation request.
  Validation:
  - Reject the recurring price through the real authenticated checkout resource with zero processor transaction creations.
  - Verify normal checkout, payment transitions, lost responses, and browser funding through controlled protocols.

- [ ] [B258] (P1) Reject unsupported Dictator alignment languages and preserve typed failure evidence.
  Goal:
  Make language discovery, request validation, and provider failures obey the actual alignment contract.
  Evidence (2026-09-23):
  - Creative Director B073 requested Bulgarian source alignment after successful original-audio review for Kamu F001.
  - Gateway operation `mop_d70826f8327790380bcbbf2dab6d31f2` used `audio.align`, `dictator`, `whisper-medium`, language `bg`, and `remove_punctuation=true`.
  - Input asset: `ast_c6b8bc61647a663a30a5a8b1f5b24b3d`.
  - The gateway accepted the operation at `2026-09-23T19:22:39.805937619Z` and reported terminal `provider_error` without outputs.
  - Retained gateway logs identify native job `4e4cd4a7b0b448fd898d04d2a4bc2d17` and native input `24aabf6a77994eb2ab0f6ceb52ecbf85`.
  - The native job records `dictator.alignment.input.invalid_language` with `unsupported language: 'bg'`.
  - The native job failed approximately 16 milliseconds after execution started, before model loading or alignment.
  - Deployed Dictator alignment languages exclude `bg`. Both installed WhisperX default model maps also exclude `bg`.
  - Successful diarization `mop_51b12ff8a363772f37d8ee988391adfb` does not establish forced-alignment language support.
  Failing boundary:
  - `dictator_adapter.go` accepts any nonempty alignment language.
  - `dictator_grpc_protocol.go` forwards the language to `SubmitAlignTranscriptJob`.
  - `dictatorExecutionResult` reduces the native terminal failure to `provider_error` without the specific validation reason.
  Requirements:
  - Declare supported alignment languages through the current provider capability contract.
  - Validate the selected language before operation acceptance, provider upload, and native job submission.
  - Reject unsupported languages with a stable, actionable public error and zero provider dispatch.
  - Preserve safe typed provider failure evidence when a native job still rejects an accepted request.
  - Keep native handles, credentials, private endpoints, and raw provider details outside public responses.
  - Keep transcription, diarization, and forced-alignment language sets distinct.
  - Preserve this terminal operation, input asset, original audio, checked transcript, and prior accepted recognition.
  Deliverables:
  - Capability metadata, edge validation, safe error mapping, official client documentation, and public HTTP regression coverage.
  Validation:
  - Prove `bg` rejection against the currently unsupported route before any native upload or submission.
  - Prove a declared supported language still reaches alignment.
  - Prove a native invalid-language failure produces retained typed evidence without another submission.
  - Prove terminal reads preserve the original operation and asset references.
  Provider follow-up:
  - Dictator F003 owns new Bulgarian forced-alignment support and exact model qualification.
  - B258 can close after correct rejection and typed error tests pass. F003 adds Bulgarian support to the Dictator route.
  - Creative Director I016 uses ElevenLabs through MediaOps I105 and the F079 service.
  Diagnosis scope:
  - Inspection used retained logs, the native job file, and installed source. It submitted no new operation.
  - No release, deployment, artifact replacement, or accepted-content change occurred.


- [x] [B257] (P1) Document retained native completion failures.
  Resolution: The shared native HTTP 502 schema now includes the current durable failure envelope.
  Text, dictation, and client protocol replay tests pass without repeated provider work.
  Generated API pages, artifact validation, shared regression, race checks, lint, and formatting pass.
  Evidence: A hosted continuation failure replays as HTTP 502 with `structured_request_failed`.
  The shared native response schema rejects this current durable failure representation.
  Requirements:
  - Include retained completion failures in the shared HTTP 502 response contract.
  - Preserve the existing failure identifier, safe cause, and replay behavior.
  - Verify native text, dictation, and client protocol failures through HTTP.
  - Regenerate the API pages and run the artifact check.

- [x] [B256] (P1) Report media maintenance persistence failures.
  Resolution: All six maintenance phases report database failures through the configured logger.
  HTTP tests verify rollback, retry, duplicate suppression, and retained financial evidence after operational deletion.
  Media regression, focused race checks, Go lint, and formatting pass.
  Evidence: Controlled database failures leave no operator report in six maintenance paths after HTTP operation admission.
  Requirements:
  - Report failures during queue selection, recovery scans, usage delivery, and terminal retention.
  - Include the maintenance phase and operation identifier when available.
  - Preserve transaction rollback and retry through the next maintenance pass.
  - Keep financial journal records independent of operational retention.
  Validation:
  - Exercise admitted HTTP operations with controlled database read and transaction failures.
  - Verify safe reports, unchanged public state after failure, successful recovery, and duplicate suppression.
  - Run media regression and applicable checks.

- [x] [B255] (P1) Stop hosted file staging after authority loss.
  Evidence: A hosted dictation request completes its file upload after grant revocation during upload initialization.
  Evidence: The generation guard rejects the later model call, but the upload bypasses the authority check.
  Requirements:
  - Assign a staging role to provider file uploads.
  - Require the current worker claim and active grant before each staging request.
  - Preserve read and cleanup operations for accepted work after grant revocation.
  - Reject provider transfers from an obsolete worker.
  - Preserve safe authority error codes through the existing adapter.
  Validation:
  - Exercise upload initialization, finalization, generation, cleanup, and duplicate requests through hosted HTTP dictation.
  - Verify grant revocation and claim expiry before file transmission.
  - Run shared completion regression and applicable checks.
  Resolution: Shared completion authority now guards each provider upload, file read, cleanup, and completion poll.
  Resolution: Staging requires an active grant. Cleanup remains available to the current worker after grant revocation.
  Validation: Hosted upload and process-interruption tests, shared adapter regression, race checks, Go lint, and formatting pass.
  Validation: Final stack CI remains the F070 completion checkpoint.

- [x] [B254] (P1) Expose reconciliation cases for missing hosted results.
  Evidence: A real process restart creates `execution_result_unknown`, but the customer journal returns HTTP 500 for that case.
  Evidence: The browser rejects the same case reason and removes the request evidence view.
  Requirements:
  - Keep all canonical reconciliation reasons in the journal contract.
  - Accept result-recovery cases in the API, OpenAPI schema, and browser client.
  - Preserve private resolution data and rejection of unrecognized reasons.
  Validation:
  - Read the case created after process interruption and result recovery through HTTP.
  - Verify the complete case contract and browser rendering at desktop and phone widths.
  - Run focused regression and applicable checks before final stack CI.
  Resolution: The journal, API schema, and browser accept `execution_result_unknown` and preserve private evidence.
  Validation: Process recovery, journal HTTP tests, browser acceptance, lint, formatting, and generated API checks pass.
  Validation: Final stack CI remains the F070 completion checkpoint.

- [x] [B253] (P1) Enforce hosted worker authority at the gRPC transport boundary.
  Evidence: Controlled gRPC tests submit speech after grant revocation and worker claim expiry.
  Requirements:
  - Use the shared media dispatch guard for HTTP and gRPC provider calls.
  - Reject new work after authority loss and during recovery.
  - Preserve authorized status reads, artifact transfers, and cancellation.
  Validation:
  - Exercise the generated Dictator SDK through hosted HTTP operations.
  - Verify rejection before provider submission and retention of accepted request identity.
  - Run focused regression and race checks before final stack CI.
  Resolution: HTTP and generated Dictator SDK calls use the same media dispatch guard.
  Resolution: The SDK wrapper uses explicit method roles and checks authority for artifact streams.
  Validation: Hosted HTTP and gRPC tests reject revoked or expired authority before submission and prevent submission during recovery.
  Validation: Recovery and cancellation after revocation retain one provider submission and the accepted request identity.
  Validation: Broad regression tests, focused race checks, Go lint, and formatting pass. Final stack CI remains the F070 completion checkpoint.

- [x] [B252] (P1) Use hosted authority during speech admission validation.
  Evidence: A hosted Dictator speech request returns HTTP 400 because validation reads an absent customer connection.
  Requirements:
  - Supply the selected hosted authority to the existing adapter validator.
  - Keep voice ownership and credential checks in their current adapters.
  - Recheck grant and credential authority in the admission transaction.
  Validation:
  - Exercise hosted speech through HTTP and the current Dictator gRPC adapter.
  - Verify accepted credential versions, voice isolation, replay, rotation, and revocation.
  - Run focused regression and race checks before final stack CI.
  Resolution: The shared admission boundary supplies hosted authority to the existing adapter validator.
  Validation: HTTP and gRPC tests verify voice isolation, accepted credential versions, replay, and rejection after admission authority changes.
  Validation: Broad regression tests, focused race checks, Go lint, and formatting pass. Final stack CI remains the F070 completion checkpoint.

- [x] [B251] (P1) Keep provider recovery content outside the usage journal.
  Evidence: Hosted dictionary HTTP tests retain the dictionary name and description in the journal provider identifier.
  Requirements:
  - Give each adapter separate recovery data and provider request identifier fields.
  - Keep the recovery data in the media operation.
  - Commit the recovery data and explicit provider identifier in one transaction.
  - Preserve an absent provider identifier without a substitute value.
  Validation:
  - Verify journal contents after real hosted service requests with present and absent provider identifiers.
  - Verify recovery, worker fencing, and transaction rollback through existing integration tests.
  - Run focused regression and race checks before the final stack CI checkpoint.
  Resolution: Adapters supply a typed receipt with separate recovery data and provider request identifiers.
  Resolution: The worker stores recovery data with the operation and explicit identifiers with the journal in one transaction.
  Validation: HTTP tests verify present and absent identifiers, private dictionary content, and rollback after an identifier write failure.
  Validation: Broad adapter regression, focused race checks, Go lint, and formatting pass. Final stack CI remains the F070 completion checkpoint.

- [x] [B250] (P1) Report media worker persistence failures.
  Evidence: HTTP tests in F066 reproduced missing operator reports after claim, dispatch, and final result write failures.
  Requirements:
  - Return transaction errors to the worker boundary.
  - Preserve the original database cause with the operation and worker identifiers.
  - Report failures from usage, provider handle, preview, output, voice, dictionary, and claim renewal writes.
  - Preserve retained request identity and prevent duplicate provider work after uncertain outcomes.
  Validation:
  - Inject database failures through real HTTP operation flows and the configured logger.
  - Verify operator reports and caller-visible states through the official client.
  - Run focused regression and race checks before the final stack CI checkpoint.
  Resolution: The worker returns transaction failures and records their cause through the configured logger.
  Resolution: Adapter persistence failures include the operation identifier and execution phase.
  Validation: HTTP reporting tests and broad hosted and media regression tests pass. Focused race checks, Go lint, and formatting pass.
  Validation: Final stack CI remains the F070 completion checkpoint.

- [x] [B249] (P1) Keep browser screenshot output outside tracked files.
  Evidence: Release CI changes five tracked PNG files in `artifacts/` and fails with `app_release.source_drift`.
  Requirements: Save generated screenshots in ignored Playwright output and attach them to their test results.
  Requirements: Preserve the failed release screenshots before restoration of the tracked copies.
  Validation: Confirm the initial output failure through browser tests. Verify that final CI leaves tracked file contents unchanged.
  Evidence: `/tmp/browser-output-b249-initial.log` records two missing screenshot failures in the test output directory.
  Resolution: The five screenshot writes use Playwright output paths and test attachments. Both browser stages have separate ignored directories.
  Evidence: Focused frontend and authentication checks pass. All five tracked screenshots retain their original contents.
  Evidence: Final `make ci` passes all 14 gates, including 154 frontend tests and 7 authentication tests. Go statement coverage is 100.0%.
  Evidence: `/tmp/browser-output-b249-integrity.log` confirms that CI changed none of the 621 tracked files. All five screenshot attachments remain available.

- [x] [B247] (P2) Show the necessary text input for Vision and Listen.
  Evidence: Task details mark text as optional, but `/v2` rejects blank message content with attachments.
  Requirements: Show text and the attachment type as required inputs for Vision and Listen.
  Validation: Confirm the browser failure before the metadata correction. Run focused browser checks and final CI.
  Evidence: `/tmp/task-inputs-b247-initial.log` records both incorrect Optional input labels.
  Resolution: Task details now show text and the respective attachment type as necessary inputs for Vision and Listen.
  Validation: Final CI passes all 14 gates, including 154 frontend tests, seven integration browser tests, and 100.0 percent Go coverage.
  Evidence: `/tmp/task-inputs-ci.log`. Event contracts are unchanged.


- [x] [B248] (P2) Include the required transcript in voice extraction task inputs.
  Evidence: Dictator rejects voice extraction without a transcript, but task details list only audio.
  Evidence: The Text input filter incorrectly excludes voice extraction offerings.
  Requirements: Include text in the supported and required inputs for voice extraction.
  Validation: Check task details and Text input selection through the browser. Run final CI with B247.
  Evidence: `/tmp/task-inputs-b248-initial.log` records the missing required Text input.
  Resolution: Voice extraction declares text and audio as supported and required inputs.
  Evidence: `/tmp/task-inputs-focused.log` records three successful browser checks, including Text input selection.
  Validation: Final CI passes all 14 gates, including 154 frontend tests, seven integration browser tests, and 100.0 percent Go coverage.
  Evidence: `/tmp/task-inputs-ci.log`. Event contracts are unchanged.


- [x] [B246] (P2) Keep model capability icons independent of task filters.
  Evidence: Task filters remove supported capability icons from model cards.
  Requirements: Show all supported tasks on dashboard cards and public explorer cards, independent of search filters.
  Validation: Check model icons before and after filter changes through the browser. Run final CI.
  Evidence: `/tmp/model-cards-b246-initial.log` records the missing Generate text icon after Vision selection.
  Evidence: Dashboard and explorer checks pass in `/tmp/model-cards-b246-focused.log`.
  Resolution: Dashboard and explorer cards show all supported task icons, independent of search filters.
  Validation: Final CI passes all 14 gates, including 151 frontend tests, seven integration browser tests, and 100.0 percent Go coverage.
  Evidence: `/tmp/model-filters-ci-final.log`. Event contracts are unchanged.


- [x] [B245] (P2) Keep model drafts when the final task filter stays pressed.
  Evidence: Activating the final pressed task clears the selected model and removes the unsaved system prompt.
  Requirements: Keep the selected model, form values, and focus when the task selection does not change.
  Validation: Use browser coverage for mouse, Enter, and Space activation. Run final CI.
  Evidence: `/tmp/b245-initial.log` records the expected browser failure because the prompt field disappears.
  Resolution: The dashboard keeps model details and form values when the task selection stays unchanged.
  Validation: Mouse, Enter, and Space browser checks pass. Final CI passes all 14 gates, including 151 browser tests and 100.0 percent Go coverage.
  Evidence: `/tmp/b245-focused.log` and `/tmp/b245-ci.log`.
  Event contracts: No event contract changed.

- [x] [B244] (P2) Correct the asset metadata response header declaration.
  Evidence: The public metadata endpoint returns no request-timeout header. Its OpenAPI response requires the upload timeout header.
  Requirements: Declare the metadata response separately from the upload response. Preserve the upload timeout requirement.
  Validation: Validate real upload and metadata responses against OpenAPI. Complete final CI with B243.
  Evidence: `/tmp/llm-proxy-b243-assets-initial.log` records the missing-header schema error for every asset type.

  Resolution: The public asset contract tests and final CI pass. All 14 gates pass with 100.0 percent Go coverage.
  Evidence: `/tmp/llm-proxy-b243-b244-ci.log`. No event contract changed.

- [x] [B243] (P2) Preserve supported asset types in the Python client and API schema.
  Evidence: The gateway and Go client accept FLAC, Ogg, video, JSON, and subtitle assets.
  Evidence: Python `upload_asset` rejects these types because it uses the narrower message attachment list.
  Evidence: OpenAPI omits JSON and subtitle assets from upload, download, and metadata declarations.
  Requirements: Keep asset support consistent across the gateway, official clients, and API schema.
  Requirements: Preserve the separate message attachment constraints.
  Validation: Upload every supported asset type through public clients and HTTP. Verify exact bytes and schema conformance.
  Validation: Preserve the initial failure and complete final CI after the correction.
  Evidence: `/tmp/llm-proxy-b243-python-initial.log` records 12 rejected upload cases across six supported types.
  Evidence: `/tmp/llm-proxy-b243-assets-initial.log` records the JSON and subtitle schema failures.

  Resolution: The public asset contract tests and final CI pass. All 14 gates pass with 100.0 percent Go coverage.
  Evidence: `/tmp/llm-proxy-b243-b244-ci.log`. No event contract changed.

- [x] [B242] (P2) Open the Vertex API Keys page from connection setup.
  Evidence: The catalog link opens the general Vertex page instead of the API Keys page.
  Requirements: Use the direct Google API Keys URL without a fixed account or project.
  Requirements: Document project selection and the Google controls for key creation and retrieval.
  Validation: Chrome shows **Create API Key** and **Show key** at the new destination.
  Validation: The browser test fails with the old URL and passes with the new URL.
  Progress: Updated the catalog URL and the Vertex setup procedure. No event contract changed.
  Validation: All 147 frontend browser tests pass. Frontend static analysis and `git diff --check` pass.
  Resolution: The operation-count assertion is corrected. Final CI passes all 14 gates with 100.0 percent Go coverage.
  Evidence: `/tmp/llm-proxy-f026-dictionaries-final-ci.log` records the successful gate.
  Validation: `make ci` stops at `TestPublicCapabilityCatalogProjectsValidatedRuntimeRegistry` in `tests/capabilities_test.go:137`.
  Evidence: The unchanged test expects 11 operations. The catalog contains 12 operations. This URL change preserves operation counts.
  Evidence: `vertex-ci.log` in the task work directory records the failure.
  Validation: The changed prose passes the mechanical language check. Existing tracker text has 72 findings.
  Validation: Governor reports existing template differences in `AGENTS.DOCKER.md`, `PLANNING.md`, and `POLICY.md`.

- [x] [B241] (P2) Reserve executable capacity for voice preview downloads.
  Evidence: The new preview origin has one active slot and an interactive reserve of one slot.
  Evidence: The public preview test returns `502` when it uses this production allocation.
  Requirements: Allocate an active transfer slot without exceeding the global admission budget.
  Validation: Use the production allocation in the public preview test. Preserve the initial failure and final CI result.
  Evidence: `/tmp/llm-proxy-f026-voices-capacity-initial.log` records the initial failure.
  Progress: The corrected allocation passes the public preview test. Total origin admission is 508 of 512 slots.
  Resolution: Allocated two active preview slots within the unchanged global budget.
  Validation: Final CI passes all 14 gates with 100.0 percent Go coverage.
  Evidence: `/tmp/llm-proxy-f026-voices-verified-ci.log` records the final 347-second run.
  Files: `configs/config.yml` and `internal/proxy/elevenlabs_voices_test.go`.
  Contracts: No new event contract.

- [x] [B240] (P2) Reject explicit empty and null media models at the CLI boundary.
  Evidence: CLI JSON decoding converts an empty or null model to the same Go value as an omitted model.
  Evidence: The client then omits that field and can submit a model-free service request.
  Requirements: Preserve model presence during CLI decoding. Reject null, empty, whitespace-only, and non-string values before HTTP submission.
  Requirements: Preserve valid exact model values and omitted service models.
  Validation: Use the real CLI entry point with a local HTTP server. Verify invalid input sends no request.
  Validation: The initial public CLI test reported `invalid model sent: exit=0 calls=1` for null and empty models.
  Resolution: The CLI preserves model presence and rejects invalid values before HTTP submission.
  Files: `llm-proxy-client/media.go`, `llm-proxy-client/media_test.go`, and `docs/provider-services.md`.
  Contract: The CLI enforces the existing media model contract. No new event contract is required.
  Validation: Focused CLI tests and all 14 CI gates pass with 100.0 percent Go coverage.
  Evidence: `/tmp/llm-proxy-b240-ci.log` records the final result.

- [x] [B239] (P2) Preserve the global capacity budget in the local provider preflight.
  Evidence: The preflight adds an origin allocation to the unchanged production allocation list.
  Evidence: With the ElevenLabs origin, startup fails with `invalid_upstream_capacity: field=global.admitted reason=origin_allocations_exceed_global`.
  Requirements: Divide the existing OpenAI allocation between its native origin and the local preflight origin.
  Requirements: Keep the total origin allocation and production configuration unchanged.
  Validation: `make test-live-provider-harness` and `make test-operational-live-contracts` pass.
  Files: `scripts/test_live_providers.sh` and `README.md`.
  Resolution: The preflight preserves the capacity budget and verifies saved credentials through the local provider.
  Final CI: All 14 gates pass with 100.0 percent Go coverage. The log is `/tmp/llm-proxy-b239-f026-ci-final.log`.


- [x] [B238] (P1) Reject fractional bounds on integer catalog controls.
  Evidence: Public catalog tests accepted integer controls with minimum `0.7` and maximum `1.2`.
  Cause: YAML decoding converted fractional values into integer fields before validation.
  Requirements: Preserve numeric bounds at the YAML boundary. Reject fractional, negative, or non-finite integer bounds.
  Validation: Verify the public catalog parser rejects these declarations and preserves valid integer ranges.
  Resolution: Numeric fields preserve YAML decimals. Integer validation rejects fractional and non-finite bounds before registry construction.
  Validation: Public rejection tests and final CI passed with F078.

- [x] [B237] (P1) Wait for document startup before shared UI readiness.
  Evidence: Two full CI runs reported an authenticated header with `data-auth-state="error"` on the application.
  Evidence: The trace contains no account request. The failure occurs before authenticated data loading.
  Cause: Document state `interactive` can precede `DOMContentLoaded`, which starts shared UI orchestration.
  Requirements: Wait for the document startup event before reading the shared UI readiness promise.
  Requirements: Keep the shared UI loader as the authentication owner. Do not add retries or increase timeouts.
  Validation: Run management browser tests, the local TAuth black-box suite, and final `make ci`.
  Progress: A delayed-document browser test reproduced the failure before the code change and passed after the change.
  Resolution: The application captures document readiness before asynchronous configuration reads. It then awaits shared UI orchestration.
  Validation: Final `make ci` passed all 14 gates in 342 seconds with 100.0 percent Go statement coverage.
  Files: `site/assets/llm-proxy/js/core/mprShell.js` and `tests/e2e/management-ui.spec.js`.
  Event contracts: No changes.

- [x] [B236] (P1) Transfer retained capability defaults before startup validation.
  Evidence: Local Compose exits with `missing_default_column=default_transcription_provider` when the database has the previous dictation columns.
  Goal: Start the current application with retained tenant data after the capability schema change.
  Requirements: Use a bounded GORM transfer in the startup transaction before current schema validation.
  Requirements: Keep saved transcription routes, text defaults, credentials, assignments, access keys, timestamps, and usage records.
  Requirements: Initialize speech defaults as empty and remove the previous dictation columns.
  Requirements: Reject incomplete or mixed schemas without data changes. Keep the current schema versionless.
  Validation: Run public startup, HTTP defaults, restart, and transaction rollback tests for retained databases.
  Validation: Verify a disposable copy of the local database and run `make ci`.
  Scope: Production deployment and production data changes require separate authorization.
  Progress: The initial integration tests reproduced `missing_default_column=default_transcription_provider` and `obsolete_default_column=default_dictation_provider`.
  Progress: Focused capability tests pass after the bounded transfer. Invalid data and injected failures leave the original schema and records unchanged.
  Progress: A Linux binary passed HTTP health on first startup and restart with a disposable copy of the local Compose database.
  Progress: Initial CI passed its assertions but found one uncovered obsolete-column rejection after the new preflight made that check redundant.
  Progress: The duplicate check was removed. Public rejection tests still pass.
  Files: `internal/proxy/management_capability_migration.go`, `internal/proxy/management_store.go`, `internal/proxy/account_connections_store.go`, `internal/proxy/management_capability_migration_test.go`, `docs/tenant-connections.md`, `docs/managed-schema-transition.md`.
  Event contracts: No changes.
  Resolution: Startup transfers the exact previous capability columns once through GORM, then validates the current schema before commit.
  Validation: Final `make ci` passed all 14 gates in 352 seconds with 100.0 percent Go statement coverage.
  Validation: Both starts of the final Linux binary passed HTTP health with the local database copy. The original database remained unchanged.
  Validation: Changed prose has no mechanical findings. Governor reports existing drift in three unchanged policy files.

- [x] [B234] (P2) Reject media-only models at dictation endpoints.
  Evidence: A saved `dictator/whisper-base` default causes HTTP 502 from `/dictate` without a gRPC submission.
  Requirements: Reject offerings without the `dictation` operation before provider execution.
  Requirements: Keep Dictator transcription discovery and defaults available for the media API.
  Validation: Exercise both dictation endpoints through HTTP with a local Dictator server.
  Progress: The initial tests produced HTTP 502 for all three requests.
  Progress: The capability-default tests and `make test-dictator` pass after the operation check.
  Files: `internal/proxy/provider_types.go`, `internal/proxy/provider_registry.go`, `internal/proxy/management_capability_defaults_test.go`, `docs/speech-workflows.md`.
  Event contracts: No changes.
  Resolution: Both dictation endpoints reject media-only models with HTTP 400 before provider execution. Dictator remains available through the media API.
  Final `make ci` passes all 14 gates with 100.0 percent Go coverage.

- [x] [B235] (P2) Distinguish image admission rejection from an unknown provider outcome.
  Evidence: Local capacity rejection produces `uncertain` with zero provider calls.
  Requirements: Set a definite failure when local admission rejects an image submission.
  Requirements: Keep unknown provider outcomes separate from requests without provider execution.
  Validation: Exercise both image surfaces, idempotency, and input asset release through the public API.
  Progress: The initial tests produced `uncertain` for all four rejected requests without another provider call.
  Progress: `make test-image-generation` and `make test-upstream-admission` pass after the error classification change.
  Files: `internal/proxy/upstream_admission_http.go`, `internal/proxy/image_generation.go`, `internal/proxy/image_responses.go`, `internal/proxy/image_admission_e2e_test.go`, `README.md`.
  Event contracts: No changes.
  Resolution: Local image admission rejection produces `failed` with `media_operation_unavailable` and releases input assets. Repeated idempotency keys identify the same failed operation.
  Resolution: Requests with an unknown provider outcome remain `uncertain` after dispatch.
  Final `make ci` passes all 14 gates with 100.0 percent Go coverage.

- [x] [B229] (P1) Send the selected Whisper size to Dictator.
  Evidence: Transcription and subtitle requests omit the model size.
  Requirements: Send the selected size for each Whisper model.
  Validation: Run the public HTTP and gRPC integration tests for all five sizes.
  Progress: All ten model and operation combinations pass through a real gateway and a local gRPC server.
  Files: `internal/proxy/dictator_grpc_protocol.go`, `internal/proxy/dictator_grpc_e2e_test.go`, `docs/speech-workflows.md`.
  Resolution: All five Whisper sizes reach the upstream transcription and subtitle requests. Final CI passes.

- [x] [B230] (P1) Reject speech voices with an incompatible synthesis engine.
  Evidence: A Qwen3 request accepts a Silero voice at admission.
  Requirements: Reject the incompatible voice before upstream submission.
  Validation: Run the public speech admission tests.
  Progress: Admission rejects Silero presets for Qwen3 and extracted Qwen3 voices for Silero.
  Files: `internal/proxy/dictator_grpc_protocol.go`, `internal/proxy/dictator_grpc_e2e_test.go`, `internal/proxy/dictator_grpc_internal_test.go`.
  Resolution: Both incompatible voice types fail before submission. Valid preset and extracted voices pass. Final CI passes.

- [x] [B231] (P1) Restrict speech defaults to synthesis models.
  Evidence: The speech model list includes voice extraction models without synthesis support.
  Requirements: Keep extraction models in discovery and exclude them from synthesis defaults.
  Validation: Run the management API tests with an assigned Dictator connection.
  Progress: The API exposes only Qwen3 and Silero synthesis defaults and rejects Whisper as a speech default.
  Files: `internal/proxy/provider_registry.go`, `internal/proxy/management_capability_defaults_test.go`, `docs/openapi.yaml`, `site/docs/index.html`.
  Resolution: Synthesis defaults exclude Whisper and persist after restart. The schema describes the current list. Final CI passes.

- [x] [B232] (P2) Include image inputs in public capability domains.
  Evidence: GPT-4.1 has image inputs but only the text domain.
  Requirements: Include the image domain for models and offerings with image inputs.
  Validation: Run the public catalog tests.
  Progress: Public models and offerings include image inputs in their domain lists.
  Files: `internal/proxy/public_capabilities.go`, `internal/proxy/public_capability_domains_test.go`.
  Resolution: The public catalog tests prove the image domain for models and offerings. Final CI passes.

- [x] [B233] (P1) Use capability domains in the connection dashboard.
  Evidence: The dashboard has obsolete Dictation and Media tabs and no speech default form.
  Requirements: Use the five public domains and preserve defaults across domain changes.
  Validation: Run desktop and mobile browser tests through the management application.
  Progress: All 133 frontend tests pass. The real-server flow passes at 320, 390, and 1440 pixels.
  Files: `connectionDashboard.js`, `backendClient.js`, `types.d.js`, `styles.css`, `tests/e2e/management-ui.spec.js`, `tests/blackbox/connection-dashboard.spec.js`, `docs/tenant-connections.md`.
  Event contracts: The connection context event keeps its current name and payload fields.
  Resolution: All five domains work on desktop and mobile. Explicit saves preserve other defaults.
  Final `make ci` passes all 14 gates with 100.0 percent Go coverage.
  The result includes 133 frontend tests and seven real-server browser tests. The log is `/tmp/x9c2-ci-complete.log`.

- [x] [B228] (P1) Repair capability-domain routing defaults across the current application.
  Goal:
  Restore the current backend build and preserve the separate text, transcription, and speech defaults introduced by F073.
  Evidence:
  - The current branch fails compilation at commit `6aee2ae366d6b46c06924164a23bd8f3b46980e0`.
  - `TenantDefaults` defines transcription and speech fields, but the store and callers still use removed dictation fields.
  - `make test-upstream-admission` cannot execute the I046 regression because these fields do not compile.
  Requirements:
  - Use the current domain fields throughout request handling, persistence, and test fixtures.
  - Preserve all selected capability defaults through reads, writes, and connection removal.
  - Reject obsolete public fields. Do not restore aliases for removed fields.
  - Keep the OpenAPI schema consistent with the current capability domains.
  Validation:
  - Prove domain-default persistence through the public management API.
  - Run the applicable backend tests before the I046 regression.
  - Run final repository validation at the stack completion checkpoint.
  Progress:
  - The backend now uses separate transcription and speech defaults in the current database schema.
  - Public management tests prove persistence after restart and selective removal of connection defaults.
  - Startup rejects missing current columns and obsolete dictation columns.
  - Management, account-connection, Dictator, and client-contract tests pass with local HTTP, gRPC, and SQLite fixtures.
  - The OpenAPI schema now accepts the capability domains that the server publishes.
  - Final CI found an obsolete `dictator-speech` family in the icon manifest. The current catalog requires `whisper`, `qwen3`, and `silero`.
  - The icon manifest and site renderer now accept the current catalog. Invalid domain lists cause a build error.
  - The management browser uses current transcription fields and preserves separate speech defaults through text and transcription changes.
  - The current catalog counts and browser fixtures pass their focused checks.
  Resolution:
  - Current defaults persist through the API, database, and management browser.
  - Final `make ci` passes all 14 gates with 100.0 percent Go coverage.
  - Validation uses local HTTP, gRPC, SQLite, and Chromium. The full result is in `/tmp/i046-ci-fifth.log`.

- [!] [B210] (P1) Restore local startup with the current TAuth image contract.
  Goal: Start local TAuth with the current OAuth configuration.
  Observed: `ghcr.io/tyemirov/tauth:latest` rejected both OAuth blocks with `field oauth not found` and exited with status 1.
  The browser tests use TAuth `v1.2.7` from `go.mod`. The registry supplies `ghcr.io/tyemirov/tauth:1.2.7` for ARM64 and AMD64.
  Requirements: Use `ghcr.io/tyemirov/tauth:latest` in local Compose.
  Keep the current OAuth configuration.
  Validation: Run `make up`. Check TAuth session and OAuth discovery responses through the frontend. Run `make ci`.
  Investigation: The temporary `1.2.7` image passed local startup, session, OAuth discovery, and all 13 CI gates.
  The user rejected the version pin. Compose again uses `latest`, and the README pin instruction was removed.
  A fresh registry pull returned digest `sha256:bfe6b0ec4e7f3bb5e3934756d456266f603ae4871969e0091025725f527dcc85`.
  The image creation date is July 29, 2026. TAuth added OAuth support in commit `40806aa` on August 8, 2026.
  The current TAuth source and README still require the two OAuth blocks. The package manager resolves `@latest` to `v1.2.7`.
  Removal of these blocks would remove the authorization server required by MCP.
  Validation after pin removal: A fresh `latest` image still rejected both OAuth blocks with status 1.
  `make ci` passed all 13 gates in 320 seconds with 100.0 percent Go statement coverage.
  CI does not establish startup acceptance for the published `latest` image.
  The changed prose has no mechanical findings. Existing guide differences and 71 findings in unchanged tracker text remain.
  Blocked: TAuth publication must supply an image with the current OAuth contract through the `latest` tag.

- [!] [B207] (P1) {I260} Restore production login with matching shared UI assets.
  Goal: Restore Google login on the production website.
  Observed: On September 10, 2026, the live API supplies `auth.providers.google.clientId` with a nonempty Google client ID.
  The published `mpr-ui@latest/mpr-ui-config.js` response identifies version `3.11.11` and requires `auth.googleClientId`.
  Its public `MPRUI.loadYamlConfig` entry point rejects the live YAML with `config-ui.yaml missing auth.googleClientId`.
  The website release marker identifies `v1.9.1` at `60068442d823af78d07bb0de5405485da263c99c`.
  Requirements:
  - Complete the shared publication and cache procedure in mpr-ui I009.
  - Verify that the published loader accepts the live provider map.
  - Verify Google login, session restoration, protected requests, and logout in the production browser.
  Validation:
  - The published loader reproduced the reported config error through its public entry point with the live API response.
  - `make test-shared-ui-config` passed for the current repository config producers.
  - The CDN response declares `max-age=604800, s-maxage=43200`.
  Blocked: The operator must publish the qualified shared UI assets and complete cache convergence under mpr-ui I009.

## Improvements

- [x] [I395] (P2) Run local and browser TAuth from the current tenant contract.
  Current TAuth servers reject tenant YAML. They create tenants through the management API. `configs/tauth.local.yml` still declares a tenant.
  Evidence (2027-01-01): TAuth commit `e470d0a` stops with `service configuration accepts no tenant YAML` when it reads the file that the browser tests make from this template. `docker-compose.local.yml` gives the template to `ghcr.io/tyemirov/tauth:latest`. That start was not tested.
  B449 pins the server of the browser tests to `v1.2.7`, which is the version that they used before.
  Requirements:
  - Create the local tenant through the current TAuth contract, in Compose and in the browser tests.
  - Remove the `v1.2.7` server pin in `tests/blackbox/localManagementStack.mjs`.
  Validation:
  - The management and MCP OAuth browser tests pass with a current TAuth server.
  - `make up` starts the local stack and its checks pass.
  Resolution (2027-01-01): Compose and the browser tests create the tenant through the management API. The server pin is removed, and the browser tests use the TAuth version in `go.mod`.
  TAuth `v2.2.52` accepts only HTTPS OAuth resources in a contribution. The local stack therefore uses HTTPS, as production does. `make up` creates the certificate, and a Caddy edge terminates HTTPS for the frontend, TAuth, and the API. A proposed wider `localhost` exception in TAuth (TAuth B174) was rejected.
  Validation: All 15 browser tests pass with TAuth `v2.2.52`, including MCP OAuth. `make up`, its readiness checks, and `make down` pass with the published TAuth image in a disposable copy with other ports and another Compose project, because another program uses port 8080. A restart on the retained database also passes. `make lint` and `go test ./tests` pass.

- [x] [I394] (P2) Pass the upstream HTTP client to each router explicitly.
  Goal:
  Tests control upstream HTTP for one router without shared package state.
  Evidence (2026-12-31): The admission clock was a `Configuration` field, but the upstream client was the mutable package variable `proxy.HTTPClient`. Tests in 34 files and the managed router fixture replaced this variable. Thus, tests that replaced it could not run in parallel.
  Requirements:
  - Add `Configuration.UpstreamHTTPClient` with the `HTTPDoer` interface. Set the production client when the configuration is prepared.
  - Keep the refusal of redirects in the production client.
  - Delete the package variable without an alias.
  - Supply the client for each router in the tests and fixtures.
  - Keep product behavior unchanged.
  Deliverables:
  - Configuration field, production constructor, fixture, and test updates.
  Validation:
  - Verify through a router with the default client that a redirect does not reach the second origin.
  - Verify that two routers in one process use their own clients.
  - Run the affected Go test passes and `make lint`.
  Resolution (2026-12-31): `Configuration.UpstreamHTTPClient` supplies the client that upstream admission uses. `ApplyTunables` sets the production client from `NewUpstreamHTTPClient` when the field is empty. Each test and the managed router fixture supply the client for their own router. A test fails when the production client follows a redirect.

- [ ] [I393] (P2) {I392,I013@Dictator} Use the Dictator Speech v1 schema without Silero.
  Goal:
  The gateway bindings contain only the speech engines and text formats that Dictator accepts.
  Dictator I013 is the coordinating issue for this work.
  Requirements:
  - Pin the Speech v1 schemas at the `SCHEMA_COMMIT` revision that Dictator I013 records. Generate the Go bindings again.
  - Remove each test and fixture that uses `SYNTHESIS_ENGINE_SILERO_RU` or `SYNTHESIS_TEXT_FORMAT_SSML`.
  Deliverables:
  - Schema copy, Go bindings, and test updates.
  Validation:
  - Run `make test-dictator`.
  - Search the schema copy and the bindings for the two removed values. Confirm that only the reserved names stay.

- [x] [I392] (P2) Remove the Dictator model `silero-ru`.
  Goal:
  The gateway does not offer Silero, so that Dictator I013 can remove the engine.
  Dictator I013 is the coordinating issue and depends on this issue.
  Context:
  - On 2026-12-25, the owner decided to remove Silero from Dictator and to keep Pocket TTS.
  - `silero-ru` is the default Dictator model for `speech_generation`. Only this model accepts the text format `ssml`.
  - TellTale selects `pocket-tts` by name. Thus, this change does not affect it.
  Decision (2026-12-25):
  - The owner selected `pocket-tts` as the new default and as the target for saved defaults.
  - `higgs-tts-3` needs an extracted voice, and its license does not permit service operation for other persons.
  Requirements:
  - Remove `silero-ru` and the family `silero` from the catalog, code, tests, icon mappings, and documents.
  - Set `pocket-tts` as the default for `speech_generation` under provider `dictator`.
  - Append one `model_replacements` record from `silero-ru` to `pocket-tts`. Keep all previous records.
  - Remove the value `ssml` from the Dictator `text_format` control, the OpenAPI schema, and the SDK profiles. Continue to reject SSML in plain text.
  - Remove the Silero presets from voice discovery. Reject speech with a retained Silero voice ID before provider dispatch.
  - Remove Silero from the requirements of F072.
  - Keep the current Speech v1 schema pin. The gateway must operate with the Dictator release before I013 and with the release after it. I393 changes the pin.
  - Finish or cancel each accepted `silero-ru` operation before the deployment.
  Deliverables:
  - Catalog, adapter, replacement record, tests, OpenAPI, SDK, and document updates.
  Validation:
  - Run `make test-provider-catalog`, `make test-dictator`, and the affected voice, management, and browser tests.
  - Verify the replacement with a database from the current release that contains a saved `silero-ru` default.
  - Verify that a request for `silero-ru` or for the text format `ssml` fails before provider dispatch.
  - Verify that voice discovery operates when Dictator still returns Silero voices.
  - Verify that the Pocket TTS and Higgs tests pass. Change only the expected results that depend on a Silero voice.
  Resolution (2026-12-25): The gateway does not offer `silero-ru` or `ssml`. `pocket-tts` is the default Dictator speech model and the target of saved `silero-ru` defaults. A database from the current release started with the change: its saved default moved to `pocket-tts`, and its retained Silero voice returned `404` on a read and `400` on speech. Startup stops while a `silero-ru` operation is queued or running. Discovery operates with and without the Silero voices of Dictator. Because `pocket-tts` is now the default, the catalog does not load when that offering is disabled. The [procedure](../docs/speech-workflows.md#removal-of-silero) gives the deployment order.

- [x] [I391] (P1) {I011@Dictator} Replace the Dictator model `qwen3-tts` with Higgs TTS 3.
  Goal:
  The owner can use Higgs for voice cloning through the gateway after Dictator removes Qwen3.
  Dictator F007 is the umbrella for this work. Dictator I012 releases and deploys the two services.
  Context:
  - Dictator F006 adds `SYNTHESIS_ENGINE_HIGGS_TTS3 = 3`. Dictator I011 removes `SYNTHESIS_ENGINE_QWEN3 = 1`.
  - Each extracted voice has a private reference that contains the Qwen3 engine value.
  - The Higgs license does not permit service operation for other persons. The owner confirmed that only the owner uses voice cloning.
  Requirements:
  - Pin the Speech v1 schemas at the `SCHEMA_COMMIT` revision that Dictator I011 records. Generate the Go bindings again.
  - Add the model `higgs-tts-3` under provider `dictator` for `speech_generation`. Remove `qwen3-tts` from the catalog, code, tests, and documents.
  - Keep `silero-ru` as the default speech model.
  - Keep the offering out of `hosted.offerings`. Add a test that fails if a hosted scope contains it. Apply this limit to F132 also.
  - Migrate the engine value in each stored extracted voice. Keep each public `voi_` ID, reference artifact, and transcript.
  - Migrate each saved tenant default from `qwen3-tts` to `higgs-tts-3`.
  - Return `["higgs-tts-3"]` in `compatible_models` for extracted voices.
  - Accept only the languages and text format that Dictator F006 accepts.
  - Confirm that the operation deadline permits a Higgs start of 95 seconds and the time in the Dictator queue.
  - Finish or cancel each accepted Qwen3 operation before the deployment. Do not send it to Higgs.
  - Add the credit text from the Dictator file `.mprlab/HIGGS_TTS3_ADOPTION.md` to the speech guide.
  Deliverables:
  - Catalog, adapter, bindings, migration, tests, OpenAPI, and document updates.
  Validation:
  - Run `make test-dictator` and the hosted voice tests.
  - Verify the migration with a database that contains extracted voices and saved defaults from the current release.
  - Verify that a request for `qwen3-tts` fails before provider dispatch.
  - Verify that the Pocket TTS and Silero tests pass without changes to their expected results.
  Resolution (2026-12-25):
  - The catalog, adapter, bindings, OpenAPI, SDK profiles, and documents use `higgs-tts-3`. The `model_replacements` record moves saved defaults and stops the start while a `qwen3-tts` operation is queued or running.
  - The same startup transaction changes the engine of each extracted voice. A database that release `v1.12.46` created kept its voice ID, reference recording, and transcript. Only the engine, the saved default, and the replacement record changed.
  - The gateway limits `duration_seconds` to 28 and rejects a sample longer than 30 seconds, because Higgs does not accept a longer reference.
  - The operation lifetime of 900 seconds permits a start of 95 seconds. It includes the queue time, and the shipped configuration runs one Dictator operation at a time.
  - An earlier release cannot use the changed database. Dictator I012 makes a backup before the deployment.
  Validation: `make test-dictator`, the hosted voice, speech, and usage tests, the catalog, management, OpenAPI, and client contract tests, and the affected browser tests pass. The live service was not part of these tests.

- [x] [I390] (P1) {F137} Enable the Pocket TTS offering in the shipped provider catalog.
  Evidence (2026-12-23): Gateway `v1.12.44` and a Dictator release with Pocket TTS run in production. `make test-dictator-pocket-live` passed in the four languages against the production Dictator service.
  Requirements:
  - Set `enabled: true` on `dictator/pocket-tts`. Keep `silero-ru` as the default speech model.
  - Keep the offering out of the hosted scope. A tenant uses its own Dictator connection.
  Resolution (2026-12-23): The shipped catalog enables the offering. The gateway tests use the shipped catalog without a change and keep one catalog with the offering disabled.
  Validation: The Dictator, voice, catalog, capability, and management tests pass. The Dictator tests fail when the offering is disabled.

- [x] [I389] (P2) Use a controlled clock in the media deadline tests.
  Evidence (2026-12-23): `TestMediaOperationDeadlineBeforeDispatchFailsAsNotStarted` stopped a CI job after 10 minutes. The operation had a deadline of 50 milliseconds. On a slow runner, the deadline passed during a database read. The service then failed the operation correctly and did not call the adapter, but the test waited for that call without a limit.
  `TestHostedMediaUndispatchedOutcomesKeepFundsConsistent` had the same limit and failed after five seconds.
  Requirements:
  - Start the deadline interval of the first test only after the adapter waits.
  - Accept a deadline before or after the adapter call in the hosted test, because the outcome is the same.
  - Keep production code unchanged.
  Resolution (2026-12-23): The first test uses the controlled clock of `testing/synctest`. The hosted test waits for the adapter only in the cancellation and shutdown scenarios.
  Validation: With an expired deadline, both previous tests fail. The new hosted test passes with it. Both tests pass in 90 repeated runs under load with the race detector.

- [ ] [I381] (P1) Alert the operator about uncredited payments and held customer funds.
  A payment that LLM Proxy cannot credit stays in `reconciliation_required` and retries every 30 seconds without a log entry. The financial signals do not count these events or undelivered checkouts. No repository workflow or deployment resource runs `hosted-financial-signals`, `reconcile-payments`, or `reconcile-provider-costs` on a schedule. The operator learns about a paid order without credit only from the customer.
  A credit also requires the `transaction.completed` event. Paddle stops its delivery retries after about two days.
  Requirements:
  - Count uncredited payment events, undelivered checkouts, and held reservations by age in the financial signals.
  - Run the signals and the payment reconciliation on a schedule, and send an alert to the operator.
  - Document the operator steps for a paid order without credit and for a held reservation.
  Validation:
  - Signal tests cover each state. A production drill shows that one alert reaches the operator.

- [ ] [I382] (P1) Schedule and verify backups of customer balances.
  The balances, payments, and charges are in one SQLite file on one host volume. `make` has a consistent snapshot command, but no repository workflow or deployment resource schedules it. The audit did not examine the production host. Balances use TAuth user IDs, so loss of the TAuth database also disconnects customers from their balances.
  Requirements:
  - Schedule consistent snapshots of the LLM Proxy and TAuth databases to a different host, with a retention period and a failure alert.
  - Define the maximum acceptable data loss.
  Validation:
  - Restore one production snapshot in an isolated environment, and compare the balances and payment receipts.

- [ ] [I383] (P2) Verify provider account settings that change the billed price.
  The configured rates agree with the official prices of 2026-12-22, but account settings can select other rates.
  Requirements:
  - Verify the default service tier of the OpenAI project, the default inference region of the Anthropic workspace, the deployment scope of the Alibaba workspace, and the Cerebras account tier.
  - Verify that automatic currency conversion stays off for the Paddle funding price.
  - Send an explicit tier or region where the provider API supports it.
  Validation:
  - Record each setting and its date without credentials.

- [ ] [I384] (P2) Verify the model that the provider reports.
  LLM Proxy sends the selected model identifier, but it does not read the model in the provider response. An alias change or a provider substitution would not be visible in usage records.
  Requirements:
  - Retain the reported model with the usage evidence when the protocol supplies it.
  - Define the permitted snapshot names, and report any other name.
  Validation:
  - Protocol tests cover an equal name, a dated snapshot name, a different name, and an absent name.

- [ ] [I385] (P2) Limit the number of projects for each account.
  One user created 120 projects in the 2026-12-22 audit. Each project adds another share of every tenant limit.
  Requirements:
  - Set a project limit for each account, and apply capacity limits to the account also.
  Validation:
  - HTTP tests cover the limit and deletion.

- [ ] [I386] (P2) Bound the reasoning output of `qwen3.7-max`.
  Alibaba documents that `max_output_tokens` limits only the answer of Qwen3.7, not its reasoning. The billed output can exceed the reserved maximum. The charge then becomes `limit_unresolved`, and the funds stay held. No test or live request reproduces this path yet.
  Requirements:
  - Verify the live behavior. Include the reasoning limit in the reservation, or limit the reasoning.
  Validation:
  - A rating test covers the documented maximum of answer and reasoning tokens.

- [ ] [I387] (P2) State the storage period of model results in the privacy policy.
  LLM Proxy stores the result of each completed prepaid text request for replay. `asset_retention_seconds` sets 48 hours. The privacy policy states that request content is processed in transit, and it does not mention stored results or assets.
  Requirements:
  - State what LLM Proxy stores, for how long, and why.
  Validation:
  - Compare the policy with the configured retention and the stored record contents.

- [ ] [I388] (P2) Review provider prices on a schedule and record each change.
  LLM Proxy calculates each customer charge from the rates in the provider catalog. An operator maintains these rates by hand. If a provider changes a price without a catalog update, customer charges and provider cost estimates stay wrong until someone notices.
  Evidence (2026-12-22 web search, not tested against live accounts):
  - xAI documents [model prices](https://docs.x.ai/developers/rest-api-reference/inference/models) and the [cost of each response](https://docs.x.ai/developers/cost-tracking) in its API. The xAI Responses meter already retains that cost.
  - Google documents a [price list API](https://docs.cloud.google.com/billing/v1/how-tos/catalog-api) for public Google Cloud SKUs. Its coverage of the Gemini offerings is not verified.
  - OpenAI documents [costs by line item](https://developers.openai.com/api/reference/resources/organization/subresources/audit_logs/methods/get_costs), and Anthropic documents [cost reports](https://platform.claude.com/docs/en/api/usage-cost-api). The search found no price API for either provider.
  - The search found no price or cost API for Moonshot, Z.AI, Alibaba, or Cerebras. It did not cover Meta.
  Most providers therefore need an agent to read the official price page.
  Requirements:
  - Review the rates of all enabled offerings each week. An agent reads the official price page of each provider, compares it with the provider catalog, and gives the operator only the differences and the pages that it could not read.
  - Keep a price change table in the repository. Each row records the provider, model, price component, old rate, new rate, effective time, official source, review date, and reviewer.
  - Record each completed review of a provider, including a review that finds no change.
  - Keep the provider catalog as the only source of rates for charges. The table records history and does not set a charge.
  - Update the catalog and the table in the same change. An operator approves each change before it takes effect.
  - Report a provider without a completed review in the last seven days, and report a rate that ends without a successor at least 30 days before its end time.
  - Use provider APIs as an aid where they exist: xAI for prices, and OpenAI, Anthropic, and xAI for reported costs. Use `reconcile-provider-costs` for the cost comparison.
  - Coordinate with F036, which specifies the price review command and the verification dates.
  Open decisions:
  - Where the weekly agent runs, and how it notifies the operator.
  - Whether to store the organization-level credentials that the OpenAI and Anthropic cost APIs require.
  Validation:
  - A repository check fails when a catalog rate changes without a matching table row.
  - Tests cover an overdue review and a rate without a successor.
  - One complete review of all enabled offerings is recorded in the table.

- [x] [I380] (P1) Run only the Go unit suite in GitHub Actions, in parallel jobs.
  The workflow ran all of `make test` in one job: Go coverage, client protocol, Python, browser, and management authentication checks in sequence. Recent runs took 24 to 31 minutes.
  GitHub Actions now runs only the Go unit suite and requires 100% coverage. Each of the nine passes has its own job. The `100% unit coverage` job combines their profiles and fails if a profile is missing, so each run has one final result.
  The other checks stay in `make test` and in `make ci`, which `make deploy` runs. A pull request therefore does not show a browser or Python failure.
  `scripts/check_coverage.sh` owns the pass definitions for `make go-test` and the workflow. The Go suite uses Node.js but no browser, so it no longer installs Chromium.
  The contract tests failed before the change. They compare the workflow passes with the script, compare separate passes with a complete run, and reject a missing profile. One real pass and the real coverage gate ran locally. The complete suite and full CI did not run, and the hosted duration is not yet confirmed.
  Changes cover the workflow, `scripts/check_coverage.sh`, the `Makefile`, their contract tests, the repository CI policy, the README, and the development guide.

- [x] [I379] (P1) Let one tenant run 24 OpenAI requests at the same time.
  Foreground structured requests hold an active slot until the model answers. Eight slots made a large group of accepted requests wait, together with the status polls of background requests.
  The OpenAI origin, the tenant limit, and the account limit now have 24 active slots. The origin keeps 24 queued slots, so the tenant and account admitted limits are 48. The global limits rise by the same 16 slots to 48 active and 755 admitted. Other origins keep their allocations.
  The shared media limit also rises by 16 slots to 40 active. OpenAI media requests can use at most 23 of them, so 17 remain for other origins, as before.
  `upstream_capacity.tenant.admitted` also limits the accepted media operations of one tenant, so that limit is now 48.
  The canonical capacity integration test holds 24 active and 24 queued requests and rejects the 49th. The origin allocation test checks the new totals. Both failed with the previous expectations.
  Changes cover `configs/config.yml`, its tests, and the local setup guide.

- [x] [I378] (P1) Highlight each saved default from its connection and name its capability.
  The dashboard drew a teal model wire only after a click, so a connection's saved defaults had gray wires on load. Text, transcription, and speech defaults shared the label `★ Tenant default`, which made separate routes look like duplicates.
  Solid teal wires now link the selected connection to each visible saved default. This replaces the single saved route in I332. Labels read `★ Text default`, `★ Transcription default`, and `★ Speech default`.
  The model list starts with the tenant defaults because a long list hid them and their wires below its visible rows. A clicked default has a thicker teal border. A preview keeps its dashed amber card, and its wire is painted over the default wires. The route footer names the capability of an open default. Opening a model keeps keyboard focus on its card.
  The new Chromium tests failed before the change. They cover 1440, 468, and 320 px, a shared model, a preview, and a save from a scrolled list.
  All 243 management UI browser tests, 64 frontend unit tests, 14 authenticated browser tests, frontend lint, and the Go static-page test passed. Full CI was not run.
  Changes cover `connectionDashboard.js`, `assignmentDefaults.js`, `automaticUpdates.js`, `constants.js`, `styles.css`, the browser and unit tests, the tenant connections guide, and the dashboard asset revision `20261216i378`. Dashboard events keep their existing contracts.

- [x] [I377] (P1) Select development tests by the affected behavior.
  Development now uses only the checks relevant to the change. Full CI
  runs through `make deploy` or on explicit user request. Governor reproduced
  the same CI rule from the local policy source. The deployment and GitHub
  Actions commands remain unchanged.

- [x] [I376] (P1) Run OpenAI generation in the foreground for asynchronous structured requests.
  Preserve asynchronous admission, request keys, stored results and the connection's storage choice. Use one foreground OpenAI Responses call for accepted customer-owned structured jobs, including images. Keep other operations on their existing routes.
  The adapter now sets `background: false` for this route. A lost reply or unexpected pending status retains an uncertain outcome. Ordinary requests retain background execution.
  Independent review and focused race tests passed. Two jobs shared one upstream slot without duplicate submissions. A local provider stub received ordered synthetic pages unchanged in a three-page request (6,521,160 pixels) and a one-page request (2,176,200 pixels). Both retained the strict schema and completed under the original key.
  On December 15, 2026, `make ci` passed all 16 gates with 100.0% Go statement coverage.

- [x] [I375] (P1) Support successive model replacements without model-specific Go edits.
  The catalog declares replacements, but `managedTextCutovers` registers versions 18 and 19 in Go. Startup rejects an affected selection under an already applied version. Catalog validation permits only text and dictation migrations. The capability test also hardcodes offering counts and model-specific verification dates.
  Allow successive catalog changes to migrate stored selections for supported operations once, independently of database schema releases. Coordinate with I372. Preserve prior migration history and validate replacement capability and inherited controls before writing. Keep explicit requests for removed models invalid.
  Verify two successive refreshes on an existing database, a fresh database, repeated startup, incompatible settings, rollback, and unchanged usage and accepted work. Use the ORM. Test discovery and limits against independent contract fixtures without hardcoding the size of the live inventory.
  Prove an addition and a retirement on an existing adapter with configuration changes alone. Keep new provider behavior outside this scope.
  Implemented 2026-12-14. The catalog owns successive replacements. Startup uses the ORM to check saved settings and active jobs, transfer selections and record each direct decision once. Existing history and accepted identities stay intact. The shipped catalog drives discovery, controls, dispatch, prepaid admission and price boundary tests. Protocol examples are independent. Dictator clients take model IDs from discovery. Speech models can omit unsupported controls.
  Focused tests passed for additions and removals by configuration alone, successive and skipped versions, restart, rollback, requalified selectors and historical usage. The five SDKs passed conformance, including the iOS simulator and Android emulator. Independent review passed. Initial CI caught HTTP 400 from a simulated preflight that sent `gpt-4.1`. The fixture now reads the verification and default routes independently. Both preflight paths and the operational tests passed. The next run found `unsupported_dictator_engine` in the browser fixture. It now changes only the public model ID and retains the native engine. All 14 authenticated management tests passed. All 16 CI gates passed with 100.0% Go statement coverage.

- [x] [I374] (P1) Forward caller media declarations across the five SDKs.
  Preserve uploaded bytes, media type case, and parameters. Keep required
  fields and safe HTTP headers. Let the gateway validate MIME syntax and
  support. Read new media values in assets, previews, and the catalog.
  Verify rejection details and document the client and API responsibilities.
  The SDKs now forward media declarations and preserve API rejections.
  Go and Python expose the asset rejection and MIME mismatch codes.
  The API normalizes bare ASCII types. The client guide explains how to
  send new formats. All five package conformance checks passed, including
  the iOS simulator and Android emulator. All 16 CI gates passed with
  100% Go statement coverage.

- [x] [I373] (P1) Let the API decide which media types it accepts.
  Go and Python forward media uploads and attachments without format lists.
  All five SDKs can upload raw bytes under a new media type. Generated
  convenience types still describe the published API.
  Focused tests verified byte preservation, new formats in asset metadata
  and the capability catalog, and HTTP 400 before provider dispatch for
  unsupported uploads and both inline and stored audio attachments.
  All 16 CI checks passed with 100% Go statement coverage. The Swift and
  Android package tests also passed with the new format.

- [ ] [I372] (P1) Adopt versioned schema migrations for the llm-proxy databases.
  Goal: llm-proxy changes each persistent schema only through gormigrate schema migrations. New and existing databases get the same sequence of schema migrations.
  Smith I016 makes versioned schema migrations mandatory for each Go application with a persistent database. The Governor normalizer warns that `go.mod` requires `gorm.io/gorm` without a direct `github.com/go-gormigrate/gormigrate/v2` requirement.
  The Pingwin v1.2.0 deployment failed because GORM `AutoMigrate` ran only on an empty database.
  The next Governor update adds these rules to `.mprlab/POLICY.md` and to the Persistence and Testing sections of `.mprlab/AGENTS.GO.md`.
  Smith I017 note: Smith I017 adds a shared schema migration runner and schema check to `tyemirov/utils`, and changes `utils/billing` to export a frozen migration list. llm-proxy uses only the Paddle client and webhook verifier of `utils/billing`. These own no table, so llm-proxy registers no `utils/billing` migration list. Use the shared package from Smith I017 when it is released.
  Database inventory:
  - Management database: `management.database_path` (`LLM_PROXY_MANAGEMENT_DATABASE_PATH`), deployed at `/data/llm-proxy-management.sqlite` in volume `mprlab-nginx-gateway_llm-proxy-data`.
  - Qualification receipt databases: `receipt_database_path` in `server.qualification_budget` (`LLM_PROXY_QUALIFICATION_BUDGET`). Each initialized budget makes one file next to the management database. At most one is active. The deployed value is a private input.
  - The management database holds library-owned tables: `ledger_accounts`, `ledger_entries`, and `reservations` use the `github.com/MarkoPoloResearchLab/ledger/pkg/gormstore` models. Ledger I031 exports a frozen migration list for them.
  Current schema code:
  - `initializeManagedTenantSchema` in `internal/proxy/management_store.go` runs in one transaction. It runs `AutoMigrate` on an empty database, or the predecessor path with the hand-rolled `managed_schema_migration_records` versions 1 to 19.
  - It also runs `migrateManagedCapabilityDefaults`, the text model cutovers, `migrateAccountConnections`, `migrateLegacyManagedTenantSchema`, the `managed_usage_event_records` rebuild, and `AddColumn` calls on each start.
  - The hosted table groups in `hosted_schema.go`, `hosted_journal.go`, `hosted_rating.go`, `hosted_funds.go`, `hosted_payments_orders.go`, `hosted_payments_inbox.go`, and `hosted_prepaid_access.go` run `AutoMigrate` when the group has no tables. Then `validateHostedTable` checks each table.
  - `managed_store_constraints.go` makes four triggers and the journal request `CHECK` constraint with raw statements.
  - `migratePrepaidAccessGrants` is a one-off bridge (I361).
  - `media_operations.go` and `qualification_budget_store.go` run `AutoMigrate` outside the startup transaction. The receipt database runs `AutoMigrate` only when it is new.
  - With the `pilot_presubmission_recovery` build tag, `managed_store_recovery.go` makes `media_presubmission_recovery_records` with a raw statement (I314).
  - `pkg/llmproxyapp/store.go` runs `AutoMigrate` for `request_bindings` and `resource_bindings` in the database of a consumer application.
  - The last recorded production shape (2026-09-13) had versions 8 to 16 and no account connection tables.
  - I271 requires each database to reach the latest schema. The schema migrations are the way to reach it. The schema check after them replaces the I271 table validation.
  Requirements:
  - Keep the I271 inventory of the predecessor transfer.
  - Record the database inventory in a source-controlled document.
  - Before adoption, make the schemas of all live databases with the same role equal. Complete the predecessor transfer on each live management database first.
  - For each database role, set the baseline schema to that live schema. Include each orphaned column, which is a column that the live database has and the current models do not declare.
  - In the first schema migration, use frozen model copies of the baseline schema. On a database without application tables, make the baseline schema. On a database with the baseline tables, run the schema check against the baseline schema.
  - Register the frozen `pkg/gormstore` migration list from ledger I031 in the management database sequence.
  - Replace the `managed_schema_migration_records` versions with the gormigrate migration history in the first schema migration.
  - Remove the orphaned columns in a later schema migration.
  - Remove each `AutoMigrate` call, the predecessor path, and each one-off bridge after you confirm that each live database contains its result. Do not call ORM schema synchronization outside a schema migration.
  - Change `pkg/llmproxyapp` to export a frozen migration list. Do not call `AutoMigrate` in that package.
  - Include the triggers and the `CHECK` constraint in the schema check.
  - Apply the pending schema migrations and the schema check in one transaction. If the schema check finds a difference, roll back the transaction.
  - The `llm-proxy` service (the root command) is the one process that applies the schema migrations to the management database and to each receipt database.
  - The `reconcile-payments`, `reconcile-provider-costs`, `hosted-financial-signals`, and `qualification-budget` commands compare the migration history with their migration list and run the schema check. They do not apply schema migrations.
  - Start and serve requests when a database is unavailable or fails the schema check. Until the schema check succeeds, each operation on that database fails with an error that names the database and the cause.
  - If a database is unavailable or a schema migration fails, try the schema migrations again at the next connection attempt.
  - Do not add down migrations.
  Validation:
  - In unit tests, make a new database only through the schema migrations. Then run the schema check. The test must fail when a model changes without a schema migration.
  - Apply the schema migrations to a copy of each baseline schema with its orphaned columns and rows. Verify that the rows stay.
  - Apply the other schema migration tests in the Testing section of `.mprlab/AGENTS.GO.md`.
  - Verify that the Governor normalizer gives no schema migration warning for `go.mod`.
  - Run `make ci`.

- [x] [I371] (P1) Keep every button on a row with the content it acts on.
  Evidence: On 2026-12-10 `Add funds` sat alone on its own row in the Prepaid balance card. A check of the end state of each browser test found single buttons on their own rows in about 20 places: form submits below their fields in every dialog, `Use as default` and `Save provider prompt` below their editors, `Load more` buttons below their lists, record actions that wrapped below their records at narrow widths, header actions that wrapped below their titles at 320px and 390px, the startup failure reload, and the paired calls to action on the public home page at phone widths.
  Resolved: a button now shares its row with the heading, text, field, or other button that it acts on. `Add funds` and its retained-order replacements sit beside the Prepaid balance title, and the amounts have an Amount label. Dialog submits share a row with their last field or message. `Use as default` sits in the model header, and the provider prompt save shares a row with the prompt's scope. Each `Load more` row shows the loaded count. Record actions stay beside their records, header actions stay beside their titles, and action groups keep one row with wrapped labels. The public calls to action keep their pair on one row. Selectable cards, pressed-state options, and text-styled actions are exempt.
  Validation: an `afterEach` hook in `tests/e2e/management-ui.spec.js` fails a test when its final state has a visible button that no other content overlaps on the same row. A focused test walks the funding amounts, a retained order, and paged Billing history at 320px, 390px, and 1280px.

- [x] [I368] Reduce Maven Central rate limiting in the Android SDK check.
  Two GitHub Actions jobs stopped before compilation when Maven Central returned HTTP 429. The Android job now caches Gradle dependencies and waits 15 seconds before its first repository retry. A local Gradle 9.9.2 build downloaded the dependency on its second request after an HTTP 429.

- [x] [I369] Cover removal of a tenant connection between media claim and dispatch.
  The test removes the claimed operation's tenant connection, checks that dispatch returns the unavailable error, and reads the persisted operation to verify that dispatch rolled back. Ten focused runs exercised the previously uncovered error path ten times.

- [x] [I370] (P1) Redesign the billing panels so customers can read their balance and act on it.
  Evidence: On 2026-12-10 the dashboard showed prepaid access, prepaid balance, spending limit, and add funds as full-width text bands. Five equal uppercase totals had no primary amount, the account state and actions sat at the far right edge, and the Paddle links used default link styling. The status line about prepaid providers had its own band. A first card redesign kept Add funds as a separate card beside the balance, which left an empty area below it.
  Resolved: the billing area groups its panels as cards. Prepaid balance leads with the available amount, shows the account state as a status pill, and keeps reserved, spent, and posted totals as secondary figures next to it. It shows pending reconciliation only when it is not zero. Add funds is one button beside the Prepaid balance title. It shows an Amount row with the funding amounts, the funding minimum, and the Paddle terms, and checkout progress stays in the same card. The spending limit keeps its input and actions together. Funding history and the usage journal use status-marked rows with readable UTC times, and the receipt shows its amounts as a grid. The `management-ui.spec.js` browser suite passes with assertions that Add funds shares the title row inside the balance card, that the amounts sit between the available amount and the spending limit at 320px, 467px, and 1280px, and that the terms appear only with the amounts.

- [ ] [I364] (P2) Charge System One and dictation bodies to the request memory budget.
  The request memory budget charges only `/v2`, `/mcp`, the Anthropic Messages route, and financial quotes. System One (`internal/proxy/system_one.go`) expands gzip or zstd bodies to 32 MiB and then decodes them with `json.Unmarshal` into `any`. Dictation buffers multipart forms through `ParseMultipartForm` up to about 25 MiB. Compatibility `POST /` buffers up to 4 MiB. None of these routes is charged.
  Requirements:
  - Charge each of these routes to the request memory budget before it reads or expands its body.
  - Measure each route's peak heap per body byte, including decompression expansion, and use the measured weight.
  Validation:
  - A focused test for each route shows rejection with the route's 503 representation when the budget is exhausted, and release after the request ends.

- [ ] [I365] (P2) Validate the request memory budget against GOMEMLIMIT at startup.
  `server.request_memory_budget_bytes` defaults to 1 GiB, and the production manifest sets `GOMEMLIMIT=1536MiB`. Startup does not check that the budget leaves headroom below the runtime memory limit.
  Requirements:
  - At startup, read the effective runtime memory limit and reject a budget that exceeds it less a documented headroom.
  Validation:
  - Unit tests cover an accepted budget, a rejected budget, and the absence of a runtime memory limit.

- [ ] [I366] (P2) Stop small requests from waiting behind large ones in the request memory budget.
  The budget uses a FIFO weighted semaphore. A large waiter blocks smaller requests that would fit. A measurement found that a 5-unit request waited 451 ms behind a 50-unit waiter while 10 units were free.
  Requirements:
  - Admit a request that fits the free budget without starving large waiters indefinitely.
  Validation:
  - A deterministic test shows a small request admitted while a larger request waits, and the larger request admitted within a bounded number of releases.

- [!] [I367] (P2) Add a container memory limit and an ingress request-body limit for LLM Proxy.
  Blocked: Gateway dependency. The Gateway manifest schema has no memory field for a `docker_compose` service and rejects unknown fields. The Gateway Caddy ingress has no request-body limit setting.
  The production manifest sets only `GOMEMLIMIT=1536MiB`, which is a soft runtime limit. The container has no hard memory limit, and the ingress accepts request bodies of any size.
  Requirements:
  - After Gateway supports them, declare a container memory limit consistent with the request memory budget and `GOMEMLIMIT`, and an ingress request-body limit at or above the 32 MiB service limit.
  Validation:
  - The Gateway manifest schema accepts the declarations, and a focused ingress check rejects a body above the ingress limit.

- [ ] [I363] (P2) {B399} Take the SQLite writer first in media maintenance transactions.
  B399 found that a read-first transaction fails with `database is locked (517)` when a worker commits between its read and its write. Review of B399 found the same pattern in two maintenance paths in `internal/proxy/media_operations.go`:
  - `expireTerminalData` starts each transaction with `readManagedMediaOperationForUpdate`. SQLite ignores `FOR UPDATE`, so the read does not take the writer.
  - `deliverMediaOperationUsage` counts delivery records before it inserts the usage event when its caller has not taken the writer.
  The next maintenance tick retries a failed transaction, and each failure is logged.
  Requirements:
  - Reproduce the failure for each path with a competing writer between the read and the write.
  - Take the writer before the first read in each affected transaction.
  Validation:
  - Unit tests with a competing writer that uses no busy wait pass for each path.

- [x] [I355] (P1) Settle failed provider work without a customer charge.
  Failed provider work with a known provider cost produces a `policy_unresolved` charge. The customer's reservation stays held until an operator records an audited financial resolution.
  On 2026-12-07, the operator decided that the platform absorbs the provider cost of failed provider work, and that a customer cancellation is charged for measured usage. Absorbed cost has no per-account limit.
  Audit evidence (2026-12-22): The hold also applies when the provider reports no usage. Controlled `gpt-6.2-sol` requests with provider status 400, 401, 429, and 500, an empty completed output, an output-limit stop, a dropped connection, and a client disconnect all kept the maximum charge in `reconciliation_required`. One short request without an output limit holds USD 1.68 of a USD 5 balance, so two failures leave too little for a third request.
  Requirements:
  - Release the reservation when the provider definitively rejects a request without reported usage.
  - Define an automatic outcome and a time limit for a dropped connection and a client disconnect.
  - Settle failed provider work with a zero customer charge. Release its reservation and retain the provider cost as platform exposure.
  - Charge the measured usage of a customer-cancelled request under its accepted price snapshot.
  - Report absorbed cost through the operational financial signals.
  Validation:
  - HTTP tests cover a provider failure with a known cost, a customer cancellation with measured usage, and balance conservation.
  Resolution (2026-12-22): Failed work settles at zero and returns the complete reservation. This includes interrupted text and dictation work and quoted work. A customer cancellation with complete measured usage pays that usage. The known provider cost becomes platform exposure, and the signals report `absorbed_requests`. An uncertain media result, a cancelled media operation with partial outputs and unknown usage, and completed work with unknown usage still need an operator decision. `docs/hosted-billing.md` defines each outcome.
  Validation: Independent review found four settlement gaps, which are fixed with tests. HTTP tests cover provider status 400, 401, 429, and 500, empty output, a dropped connection, a disconnect, a server stop, a known provider cost, late usage, and a cancellation with measured usage. Each test checks the balance, the charges, the summary, and the signals.

- [x] [I356] (P1) Size text funds reservations from each request.
  Text admission reserves the cost of the full catalog input ceiling and the model output limit for each attempt.
  On 2026-12-07, 13 of the 26 enabled text offerings reserve more than the USD 5 funding amount for one attempt. Examples: USD 7.54 for `openai` `gpt-6.2-sol`, USD 12.85 for `anthropic` `claude-sonnet-5-5`, and USD 63.90 for `anthropic` `claude-fable-5-1`.
  A customer with one USD 5 purchase receives `insufficient_funds` for these offerings.
  Requirements:
  - Bound each text reservation by the request input and the requested output limit, within the catalog ceilings.
  - Never reserve less than the maximum chargeable usage of the request.
  Validation:
  - Rating tests cover the request input bound, a requested output limit, the catalog ceilings, and a scope with several attempts.
  - HTTP acceptance covers a USD 5 balance that completes an ordinary `gpt-6.2-sol` request.
  Resolution (2026-12-07): A single-attempt text scope bounds input by the canonical intent length in bytes plus 4,096 tokens, within the catalog input ceiling. Requests with an attachment or provider web search keep the ceiling. A requested output limit bounds output for `openai_responses` and `anthropic_messages`; other protocols keep the model output limit. Scopes with several attempts keep the catalog ceilings, and I358 owns continuation bounds. Quote creation and request execution build the same limits from the request. At 2026-12-07 catalog prices, an ordinary `gpt-6.2-sol` request reserves USD 1.69 instead of USD 7.54; a request with a 2,000-byte canonical intent and no output limit reserves more than USD 5 only for `claude-fable-5-1`, `claude-fable-5-2`, and `gpt-6.2-astra`. `docs/hosted-billing.md` documents the bounds and their residual exposure; the pricing page states that the reservation depends on the request. A quote accepted with ceiling-sized bounds conflicts at execution after this change and keeps its hold until release or expiry. On 2026-12-07, production had no hosted configuration, so a deployment of F131 with this change creates no such quote. I359 owns Anthropic tier selection and I360 owns provider token-count evidence.
  Validation: The new rating, request-limit, and HTTP acceptance tests failed before the implementation; the HTTP test returned `402 insufficient_funds`. They pass after it, with output-limit and over-bound HTTP cases. `TestHostedTextProviderBodiesDoNotRepeatCanonicalPayload` shows that no packaged protocol sends a caller payload more often than the canonical intent contains it. The pricing browser test, `make test-hosted-billing`, and the `internal/proxy` and `cmd/cli` packages pass. Independent review found no path that charges a single-attempt request above its reservation without `limit_unresolved`; its documentation and coverage findings are fixed. Final `make ci` passed.

- [ ] [I358] (P2) {I356} Permit continuation attempts for prepaid text requests.
  Each packaged scope permits one attempt. An empty-response retry, an OpenAI synthesis continuation, or an output-limit continuation therefore fails, and I355 owns the held reservation.
  Requirements:
  - Select an attempt limit for each scope.
  - Bound each continuation attempt, including the prior attempt output that it sends as input.
  Validation:
  - HTTP tests cover a continuation within the reservation and a continuation beyond the attempt limit.

- [ ] [I359] (P2) Select Anthropic input-token price tiers from the total prompt input.
  Settlement selects an input-token tier from the metered `input_tokens` quantity. Anthropic Messages reports cache reads and cache writes apart from `input_tokens`, so a request with mostly cached input can select the short-context tier.
  On 2026-12-07, `anthropic` `claude-haiku-5-5` has an input-token tier boundary at 100,001 tokens. The I356 architect review found this path; no test reproduces it yet.
  Audit answer (2026-12-22): The [Anthropic pricing page](https://platform.claude.com/docs/en/about-claude/pricing) counts all input tokens, including cache reads and cache writes. The adapter sends no `cache_control`, so current requests cannot reach this path.
  Requirements:
  - Confirm from the provider pricing source which input quantity selects the tier.
  - Select the tier from that quantity at admission and at settlement.
  Validation:
  - Rating tests cover an Anthropic request whose cached input crosses the tier boundary.

- [ ] [I360] (P2) {I356} Verify the prepaid text input bound with provider token counts.
  I356 bounds the input of a single-attempt text request by the canonical intent length in bytes plus 4,096 tokens. The bound assumes that each provider counts at most one token for each UTF-8 byte and adds at most 4,096 tokens. Providers enforce only the catalog input ceiling, so a tokenizer that expands normalized text can exceed the bound after the platform pays the provider.
  Requirements:
  - Measure the input token counts of each packaged provider with its token-counting interface or a qualified request.
  - Cover text that Unicode normalization expands, many short messages, and many tool declarations.
  - Increase the overhead or add a byte multiplier for a provider whose count exceeds the bound.
  Validation:
  - Recorded provider evidence for each packaged provider, and rating tests for any changed bound.

- [ ] [I361] (P2) {F132} Remove the released grant migration after production runs it.
  F132 adds a one-off startup step, `migratePrepaidAccessGrants`, that replaces operator grants with system-issued prepaid grants.
  Requirements:
  - After the production database has run the step, delete `migratePrepaidAccessGrants`, `clearProviderDefaults`, and their tests.
  Validation:
  - Schema tests pass without the step.

- [-] [I362] (P1) Let provider limits control media operation concurrency.
  Evidence: The production configuration sets `media_operation_workers: 2` and `tenant_media_operation_capacity: 4`. F022 added these defaults without a recorded basis. Each worker holds one operation for its full duration, so the service runs at most two cloud media operations at once for all tenants. The tenant capacity counts queued and running operations of all media kinds. On 2026-12-08 four concurrent TellTale Story narrations, three chunks each, completed in 57 to 124 seconds. Some submissions waited up to 93 seconds for capacity and received HTTP 429.
  Upstream admission already applies the real provider limits to every worker request: origin limits such as `api.elevenlabs.io` at 5 active requests, tenant and account limits within each origin, round-robin tenant order, and the media, status, and transfer work class limits. The fixed worker pool is a smaller second limit with no external basis.
  TellTale F034 sends one whole-Story Eleven v4 Turbo operation for each chosen Story, at most three at once. The same tenant also submits image operations.
  Requirements:
  - Obtain independent architect review of the plan before implementation.
  - Remove `media_operation_workers`. Start each accepted cloud operation when it is claimed. Its provider requests wait for upstream admission.
  - Remove `tenant_media_operation_capacity` and `media_operation_capacity`. Upstream admission controls tenant fairness and provider concurrency.
  - An accepted operation waits for upstream capacity until its deadline. A full origin queue does not fail the operation.
  - Set the `api.elevenlabs.io` origin limit from the account's concurrency limit.
  - Startup rejects the removed fields.
  - Update `docs/request-execution.md`, `docs/local-setup.md`, and `docs/openapi.yaml`.
  - `dictator_media_operation_workers` is out of scope.
  Decision on 2026-12-09: keep the accepted-operation caps without new settings. `upstream_capacity.tenant.admitted` bounds the queued and running operations of one tenant. `upstream_capacity.media.admitted` bounds them for the service. A submission beyond either cap receives `429 media_operation_capacity_exceeded`.
  Architect review on 2026-12-09 approved the direction with required changes:
  - A waiting operation that never dispatched must return to `queued` on shutdown and end `failed` with a dedicated code at its deadline. It must not end `uncertain`.
  - Waiting durable requests need a per-origin, per-tenant wait list in the admission scheduler with round-robin service.
  - An interactive-only origin rejection needs its own permanent error.
  - The plan must define the Dictator start condition, queue size, and admission behavior.
  - The plan must bound in-memory asset reads, claim renewal writes, and goroutines for outstanding operations.
  The review recommends keeping a per-tenant cap on queued and running operations, derived from `upstream_capacity.tenant.admitted`, with the existing `429 media_operation_capacity_exceeded` response.
  Implementation: each claimed cloud operation runs in its own goroutine. A provider request of an accepted operation that meets a full admission limit waits in a per-origin list, and waiting tenants receive released capacity in turn. Dispatch intent and the hosted funds reservation are recorded right before the first provider request, so the service can prove that a waiting operation never reached the provider. Such an operation returns to `queued` on shutdown, ends `failed` with the new `operation_not_started` code at its deadline, and ends `cancelled` on cancellation without a provider request. Accepted operations hold at most `active` minus `interactive_reserve` requests on an origin and never take origin queue slots, so interactive requests keep the reserved slots and the whole origin queue. An origin, tenant, or account whose `active` limit equals `interactive_reserve` rejects accepted operations with a permanent configuration error. Dispatch rechecks cancellation, the execution binding, and the tenant connection version that the operation accepted. A requeued hosted operation keeps its funds hold until its deadline. Adapters that send provider requests without the scoped HTTP clients call `MediaOperationExecutionRequest.Dispatch` first. Dictator keeps its fixed workers and dispatches before its first gRPC request. A second architect review found that a waiting operation could take interactive queue slots and that an interrupted authority read failed a never-dispatched operation. Both are fixed. The ElevenLabs origin limit stays at 5 active requests: reading the account plan was not permitted in this session. The live boundary check remains pending until deployment.
  Validation:
  - Unit tests cover operations that start without a worker limit, wait for origin capacity, alternate between tenants, and expire at their deadline while waiting.
  - Run three concurrent whole-Story speech operations and one image operation for one tenant. Verify that no submission receives HTTP 429 and that the speech operations run at the same time.

- [ ] [I357] (P2) Bound the prices of the remaining available text offerings.
  M031R found 21 priced text offerings without bounded reservations on December 14, 2026. F131 excludes them from prepaid access.
  - No fixed catalog input or output ceiling: `baidu` `ernie-5.0`, `deepseek-v4-pro`, `deepseek-v4-flash`, and `deepseek-v3.2`, Meta `muse-spark-1.3` and `muse-wonder-1.0`, Moonshot `kimi-k3`, xAI `grok-4.6` and `grok-4.7`, and Z.AI `glm-5.1`. Verify the native output allowance on omitted GLM requests before changing it.
  - Incomplete token tier schedule: `dashscope` `qwen3.6-flash` and `qwen3.7-plus`.
  - A cache write price without a native billing quantity: `minimax` `minimax-m2`, `minimax-m2.1`, `minimax-m2.1-highspeed`, `minimax-m2.5`, `minimax-m2.5-highspeed`, `minimax-m2.7`, and `minimax-m2.7-highspeed`; `openai` `gpt-6-astra` and `gpt-6-luna`.
  Requirements:
  - Before January 12, 2027 UTC, meter [automatic cache writes](https://aistudio.google.com/docs/caching#gemini-4-caching-pricing-changes) and add successor rates for Developer API Carbon, Neon and Hydrogen and [Vertex Project Neon and Hydrogen](https://cloud.google.com/model-garden/pricing). Their current prepaid scopes expire at that boundary. Check the write charge, cache hits, replay and earlier snapshots.
  - Add the missing catalog ceilings and tier schedules from provider sources, or meter the cache write quantities.
  - Add each corrected offering to `hosted.offerings`. The F131 packaged scope test requires this.
  Validation:
  - Rating tests cover each corrected offering.
  - The F131 packaged scope test passes.

- [ ] [I352] (P2) Stop retrying payment events that belong to other applications.
  The production Paddle destination receives every transaction and adjustment event of the shared seller account, including events for PoodleScanner and Hecate transactions. The processor retains each such event as `reconciliation_required` with `checkout_unresolved` and retries it every 30 seconds without a limit or a log entry.
  Evidence (2026-12-07 audit):
  - The live destination delivered three events for other applications' transactions on November 22 and December 4.
  - A local run against the Paddle sandbox reproduced the retry loop for a transaction without LLM Proxy metadata.
  - Each one-second pass reads at most 100 due events. With more than about 3,000 retained foreign events, new funding credits wait behind them.
  Requirements:
  - Identify LLM Proxy transactions from the retained server metadata (`supplier_id`, `processor_account_id`, `funding_order_id`) or the configured funding prices.
  - Retain events for other transactions in a terminal state with no funding effect.
  - Keep retries for LLM Proxy events that arrive before their checkout record commits.
  Validation:
  - HTTP tests cover a foreign transaction event, a foreign adjustment event, and an LLM Proxy event that precedes its checkout record.

- [ ] [I353] (P2) Record processor rejections during checkout delivery.
  A local run used a checkout URL on a domain that the Paddle sandbox account had not approved. Paddle returned HTTP 400 `transaction_checkout_url_domain_is_not_approved`. The worker retained `creation_outcome_unknown`, then `transaction_unresolved`, and retried every 30 seconds. The funding order stayed in `created` state without a checkout. The server wrote no warning or error log entry, and the browser shows a preparing order until its status checks stop.
  Requirements:
  - Log and retain the processor error code and request ID for each failed checkout delivery request.
  - Distinguish a definitive processor rejection from an uncertain transaction creation outcome.
  - Show the operator and the customer that delivery failed after a definitive rejection.
  Open decision: whether a definitive rejection closes the funding order or keeps it available for a later retry.
  Validation:
  - HTTP tests with the controlled Paddle protocol cover a 4xx rejection, a lost response, and a later successful delivery.

- [ ] [I354] (P2) Update the hosted billing payment documentation for live checkout.
  `docs/hosted-billing.md` states "Production payments remain disabled" in two sections and names utils v0.19.0 for the event receiver. The production configuration enables checkout, and the application uses utils v0.20.0.
  Since utils v0.20.0, checkout delivery sends a per-transaction `checkout.url`. Paddle requires an approved domain for that URL in each environment. The sandbox account rejects `llm-proxy.mprlab.com` and the November 19 tunnel domain, so sandbox qualification now needs a sandbox-approved checkout domain.
  Requirements:
  - Correct the stale production and dependency statements.
  - Add checkout domain approval for each environment to the sandbox qualification inputs and the operator launch checklist.
  Validation:
  - Review the changed prose against the current configuration, `go.mod`, and the Paddle checkout-domain evidence.

- [ ] [I351] (P2) Lead the Developers guide with one tabbed quickstart.
  The Developers guide opens with two summary cards and then gives a separate section to each client. A reader compares five SDKs and two compatible client APIs before the first request.
  Requirements:
  - Start the page with one quickstart that has a tab for curl, the OpenAI SDK, the Anthropic SDK, and the Go, Python, and Node.js SDKs.
  - In each tab, show the API origin, `LLM_PROXY_API_KEY`, text model selection through `GET /v1/models?operation=text`, and one request.
  - Keep the detailed client sections and the recovery section after the quickstart.
  - Keep the page readable without JavaScript. Show every tab's content in sequence when scripts do not run.
  Validation:
  - Update the Developers guide browser tests for tab selection, keyboard access, and the no-JavaScript sequence.

- [ ] [I350] (P1) Point the public site header and landing page to the first request.
  The public header links Capabilities, Models, API, and Resources. It has no Developers or Pricing link, and the Google sign-in button is the only sign-up control. The landing page also contains the complete capability table for 99 exact models.
  Requirements:
  - Show Developers, API, and Pricing links and an explicit `Get started` action that leads to sign-in in the public header.
  - Move the Resources link to the footer.
  - Show a short OpenAI SDK example in the landing hero. The example changes only the base URL, the API key, and the model.
  - Move the capability table to a dedicated `/models/` page and add the page to the sitemap. Keep the route explorer on the landing page and link it to `/models/`.
  - Keep the capability table complete without JavaScript.
  Validation:
  - Update the public site browser tests for the header, the hero example, the `/models/` page, and narrow widths.

- [ ] [I349] (P2) Explain the MCP URL and move it to API access.
  `Copy MCP URL` appears beside the workspace search without an explanation. The `mcpSetupHint` copy in `constants.js` explains the OAuth connection, but the app does not show it. Move the action to API access, show the hint beside it, and link to the MCP setup documentation.

- [ ] [I348] (P2) Add model search and a model details panel to the Models column.
  The workspace search filters tenants, connections, and models together. The Models column scrolls inside a fixed-height list, and model details share the selection panel with connection settings.
  Requirements:
  - Add a search field that filters only the Models column.
  - Show the exact model, its provider offering, supported tasks, limits, controls, and catalog prices in one model details panel.
  - Keep `Use as default` in the model details panel.
  Validation:
  - Add browser tests for model search, keyboard selection, and the details panel at desktop and mobile widths.

- [ ] [I347] (P1) Split the signed-in app into task views.
  Goal: Let users reach configuration, API access, usage, and billing without scrolling through one page.
  One page shows the connection map, the selection details, prepaid provider access, the balance, funding, payment history, the usage journal, and usage analytics. The usage charts appear after the billing panels.
  Requirements:
  - Provide Overview, Models, API access, Usage, and Billing views for the selected tenant. Keep tenant selection visible in every view.
  - Give each view its own URL so that links and browser history select it.
  - Show setup state, API key state, the text default, and recent request counts in Overview.
  - Show Billing only to accounts that have prepaid provider access, a balance, or payment records.
  - Keep the automatic update and persistence contract in every view.
  - Keep the admin view in the account menu.
  Validation:
  - Cover view selection and Billing visibility in unit tests.
  - Update browser tests for navigation, direct links, tenant switching, and responsive layouts.

- [ ] [I346] (P2) {F122} Persist the tenant system prompt and reasoning effort automatically.
  The model details form saves the tenant system prompt and reasoning effort only with `Use as default`. The product policy requires automatic persistence of valid edits. Save these edits automatically for the current text default and keep `Use as default` for model selection only.

- [x] [I345] (P2) Label the dashboard model task filters.
  The task filter buttons in the Models column show icons only. Show each task label as visible text.
  Resolved: each task filter shows its label as visible text.

- [x] [I344] (P1) Hide billing panels that do not apply to the account.
  The prepaid provider access panel appears when it reports that no access is available. Payment history and the usage journal appear before they have records. Show the prepaid setup offer only to accounts without a billing account. Show the grant panel only when the tenant has grants or an access failure. For a funded account without grants, keep one status line that explains that prepaid routes are enabled separately. Hide payment history and the usage journal until they have records or a failure, and keep their automatic updates running.
  Resolved: the prepaid panel shows the setup offer, the grants, or one status line. Payment history and the usage journal stay hidden until a record or a failure arrives and keep their automatic updates.

- [x] [I343] (P1) Use one name for the API key and one environment variable.
  The tenant credential is called API key, secret, client key, and tenant key. Documentation uses `LLM_PROXY_DEFAULT_TENANT_KEY`, `LLM_PROXY_CLIENT_KEY`, and `LLM_PROXY_TENANT_KEY`. Use "API key" in user-facing prose and `LLM_PROXY_API_KEY` in the CLI, scripts, examples, and documentation. Rename the CLI `--secret` flag to `--api-key`. Keep dated audits and historical records unchanged. P023 owns SDK parameter names.
  Resolved: the CLI, scripts, examples, documentation, dashboard, and error messages use "API key" and `LLM_PROXY_API_KEY`. The CLI flag is `--api-key`, client-protocol `401` messages name the API key, and the native `403` body is `unknown API key`.

- [x] [I342] (P1) Link the app to the Developers guide and API reference.
  The signed-in app has no link to `/developers/` or `/docs/`. Add both links to the app header and link the quickstarts from the API key dialog.
  Resolved: the app header links to `/developers/` and `/docs/`, and the API key dialog links to both.

- [x] [I341] {I340} Group the public API reference by client protocol.
  The API reference groups OpenAI, Anthropic, and LLM Proxy operations. It includes expandable details, request examples, search, and the exact OpenAPI YAML download.
  The public capability catalog is the live browser example. Text generation examples use sample responses. The browser checks preserve direct operation links, keyboard navigation, and the non-JavaScript reference.
  The initial browser checks found absent navigation and search and visible raw YAML. The same-fragment regression reproduced a hidden protocol after pressing Enter. The corrected reference passed the focused browser, frontend lint, Pages artifact, and OpenAPI contract checks. A loopback browser preview retrieved 103 public offerings from the live catalog without credentials.
  Independent review passed. Final `make ci` passed all 16 gates, including 205 frontend browser tests and 100% Go statement coverage.

- [x] [I340] {F075,I339} Make OpenAI, Anthropic, and SDK recovery discoverable.
  The homepage, developer hub, API reference, resource index, and README link to the OpenAI and Anthropic setup guides and document opt-in SDK retries and recovery. The existing protocol resources explain distinct setups and link to the official API references.
  Updated search titles, descriptions, social preview metadata, structured data, and sitemap dates. The independent SEO review passed, and all 55 public canonical URLs matched the sitemap.
  Initial Chromium checks reported absent quickstart links and the old homepage sitemap date. A later run caught the outdated homepage copy assertion and a mismatched recovery label. The corrected frontend suite passed all 202 Chromium checks and 17 Node tests. Frontend lint, the Pages artifact check, and the client protocol suite passed. Both documented JavaScript examples passed a loopback HTTP check with the official SDKs.

- [x] [I339] Improve discovery of the public client quickstarts.
  Add SDK-specific metadata and connect the developer hub with the API reference, resource index, repository README, and language guides.
  Keep the established Go, Python, and Node.js URLs and link to their install steps and first requests. Add distinct Swift and Kotlin source-preview guides for Xcode and Gradle setup through the authenticated app backend.
  The Pages artifact, frontend lint, and 12 focused Chromium checks passed. A 320 px Chromium run verified the final guide links and install targets with JavaScript disabled. All 55 sitemap URLs matched their canonical and Open Graph URLs. The independent content review's tagged-source and attribution corrections are in the generated guides.
  Use the [SEO report](../docs/marketing/seo-resource-cluster-report.md#developer-promotion-and-search-verification) for search verification after deployment.

- [x] [I338] {I294} Generate SDK bindings during the build and consolidate recovery helpers.
  Derive the conformance profile from OpenAPI on demand. Generate Android, Python, and Node.js bindings during package preparation. Preserve Go and Swift source installation and the Python Git installation path.
  Share retry timing and status classification within Go and Python. Use the packaged profile to validate typed Kotlin results.
  Build all five packages and run every shared operation fixture and recovery scenario from clean consumers. Run one combined final CI with F116 and I294.
  Generation moved 24,624 lines across 16 files out of the source diff. All five rebuilt packages passed 106 operation fixtures and 15 recovery scenarios each. The Python wheel, source distribution, and Git-tagged installation paths passed. The [qualification record](../docs/implementation/sdk-parity-plan.md#qualification-record) records the artifacts and runtime checks.
  The combined repository CI passed all 16 gates with 100.0% Go statement coverage in its CI scope, 200 frontend tests, and 24 TAuth browser tests.

- [x] [I337] Make developer onboarding actionable from the public guide.
  Give developers a choice between LLM Proxy clients and existing OpenAI SDKs. Provide direct navigation to tenant setup, language quickstarts, mobile backend integration, and request recovery.
  Verify the guide and examples from the rendered site, including keyboard access and narrow browsers without JavaScript or a session.
  Reviewed the redesigned guide in Chromium and verified navigation, keyboard disclosures, and code scrolling at widths from 320 to 1280 px. Frontend lint, four focused browser checks, the Pages artifact check, and link validation passed.
  The guide's model discovery and first requests passed against a local fixture using the tagged Go and Python sources, packed Node.js client, Swift package, Android AAR, and both OpenAI SDKs. The Android quickstart compiled in the Gradle consumer and ran on the JVM.
  The initial browser build reported `structured_request_handler.go:133:22: undefined: json`. The browser checks passed after the checkout compiled. An offline Gradle build reported `com/android/zipflinger/Archive`. Retrying the consumer's Kotlin compile with dependency resolution enabled passed.

- [x] [I336] Generate the application SDK inventory and conformance fixtures from OpenAPI.
  Classify every public operation and derive shared bindings and the required test inventory. Identify the 32 operation baseline and validate the current schema variants against the router.
  Implement the first fixtures for native messages, binary assets, a typed media request, and request recovery. Verify the harness detects a missing operation in a package. See the [SDK parity plan](../docs/implementation/sdk-parity-plan.md).
  Classified all 100 OpenAPI operations and generated five bindings for the 32 application operations and 17 media variants. The canonical schema check and fixture tests pass all 105 exchanges. Shared coverage tests reject omitted operations, media variants, failure cases, and runner observations.
  All five packaged SDKs passed the shared suite, including the iOS 27 simulator and Android 36 emulator. Final `CI=1 make ci PLAYWRIGHT_INSTALL_FLAGS=` passed all 16 gates with 100.0% Go statement coverage.

- [x] [I335] Put reporting controls above the usage metrics.
  Use the connection graph to select a named tenant. Provide an All tenants toggle and the reporting date range immediately above the usage cards.
  Verify that the toggle switches the usage scope, preserves the graph and active date range, and returns to the current graph tenant. Check control placement and keyboard access at narrow and desktop widths.
  The initial Chromium check found no All tenants button. It now verifies keyboard operation and control placement at 320, 468, and 1280 px. A separate check verifies account and tenant API requests at the selected date range.
  The first lint run reported `TS7031` on the tenant lookup callback. Typing the tenant summary resolved it. Frontend lint, 19 focused Chromium tests, and both authenticated browser checks passed.
  The first shared CI run failed in `TestManagementStaticPagesAndUnauthenticatedAPI` because it expected revision `20261202defaults`. The Go asset assertions now match `20261202reflow`. The focused Go route and Chromium module-graph checks passed.
  The retry passed Go coverage and found a stale 8 px Kimi icon assertion in browser CI. The updated check uses the responsive 0.9 rem size. All 196 frontend tests passed.
  Authenticated browser checks found that the usage cards and prepaid controls wrapped at narrow widths. The checks now assert the responsive metric grid and preserve control order when a row wraps at 320 px. The hosted service check passed after these updates, and the Pages artifact check passed.
  Final `CI=1 make ci` passed all 15 gates on the combined checkout. It verified 196 frontend tests, 24 authenticated browser tests, and 100.0% Go statement coverage. The source manifest matched before and after CI.
  Chromium reproduced a tenant assignment read failure during review. The regression verifies that the graph keeps the previous tenant, turning off All tenants returns to that tenant's usage, and a successful retry updates both views.
  The first review follow-up CI run found that the ElevenLabs card lost its Connected label while the initial profile response was held. The focused authenticated check passed after the dashboard restored assignment status during initial loading. A separate startup check verifies that a profile error keeps the initial tenant selected in the graph and usage report.
  Changes cover `site/app/index.html`, `styles.css`, `connectionDashboard.js`, `usageDashboard.js`, `constants.js`, the browser checks, and the tenant connections guide.

- [x] [I334] Give the compact dashboard room to reflow.
  Implement the direction chosen in P021. The dashboard uses the available width up to 80 rem and keeps compact spacing with browser-relative type. Stack tenants, connections, models, and usage panels as space decreases. Keep route selection, rails, dashboard editing, and list scrolling available.
  Verify the signed-in fixture at 320, 390, 640, 803, and 1440 px and use Chromium browser zoom at 200 and 400 percent.
  The dashboard regression measured 560 px at a 1440 px viewport before the fix. The responsive dashboard passes width, stacking, rail geometry, scroll, and editing checks. A 1280 px Chromium window shows a 1200 px dashboard at normal zoom. At 200 and 400 percent, the stages and chart panels stack and the rails move to the outer edges.
  The first full CI run failed `TestManagementStaticPagesAndUnauthenticatedAPI` because it expected `startupGuard.js?v=20261202defaults`. The focused Go test passed after the static-page assertions were aligned with the coordinated asset revision.
  The second full CI run passed Go integration and found a browser test that still expected an 8 px model icon. The icon renders at 13.5 px with default Chromium text settings. The revised relative-size check passes for both management and public theme palettes.
  The hosted-service test verifies the responsive metric grid, prepaid controls that wrap at 320 px, and keyboard order. Final `make ci` passed all 15 gates, including 196 frontend cases, 24 authenticated browser cases, and 100.0 percent Go statement coverage.
  Changed `styles.css`, `connectionDashboard.js`, `management-ui.spec.js`, `hosted-service.spec.js`, `tenant-connections.md`, and the coordinated dashboard asset revision. Dashboard events retain their existing contracts.

- [x] [I333] Show provider model defaults in the connection dashboard.
  The Models column currently marks saved tenant routes. A connected xAI provider can use its effective default text model even when the column has no default label.
  Label the provider's text, transcription, and speech defaults from the selected tenant's provider profile. Show the tenant default star separately.
  Verify the labels in narrow Chromium with a provider text override and a separate tenant default.
  The 468 px regression first found no provider text label. It now verifies the effective text and transcription defaults at 468 px and both labels on a shared default at 320 px. The model preview test verifies the speech label.
  The authenticated attach test initially found one substring match where zero star labels were expected. The exact star assertion passed and verified the provider label before the tenant default was saved. Frontend lint, asset revision consistency, and focused native routing tests passed.
  Final `CI=1 make ci` passed all 15 gates, including 195 frontend browser tests, 24 authenticated browser tests, and 100.0% Go statement coverage.
  Chromium reproduced a stale provider text default after automatic profile refresh during review. The regression verifies that the label moves to the new default while the model row retains focus and the transcription label stays visible.
  Changes cover the dashboard component and styles, coordinated application revision references, browser tests, and the tenant connection and provider catalog guides.

- [x] [I332] (P2) Draw shared right-angle rails in the tenant dashboard.
  Use gray branches for visible tenant assignments and available models. Use solid teal for the selected saved route and dashed amber for a model preview.
  Verify the rails at narrow widths and while scrolling independently or filtering the columns.
  The rails follow the visible portions of cards. Selecting a model keeps its list position.
  The focused Chromium regression expected one active path and found zero before the change. After the change, four dashboard tests passed, including the busy fixture with 11 assignments, the preview lower in the list, and a 320 px viewport. Frontend lint and the authenticated dashboard black-box test passed.
  The first full run stopped at Go integration when `internal/proxy` exited 1. The focused coverage group passed on rerun. The final `CI=1 make ci` on the same checkout passed all 15 gates, including 191 frontend and 24 authenticated browser tests.
  Review follow-up brings a newly selected tenant into view in the map. The Chromium test reproduced a viewport ratio of zero for the selected row and now verifies selection above and below the viewport, the assignment rail, and scroll preservation during a connection change.
  Final review follow-up CI passed along with I331.
  Changed `site/assets/llm-proxy/js/ui/connectionDashboard.js`, `site/assets/llm-proxy/styles.css`, `tests/e2e/management-ui.spec.js`, and `docs/tenant-connections.md`.

- [x] [I331] (P1) Align authenticated dashboard controls in compact rows.
  Goal:
  Keep related controls and actions on the same line when space permits. At the reported 467 px width, place the spending limit input and its actions together, and align the Add funds and Usage journal actions on the right.

  Requirements:
  Review the dashboard row by row. Preserve the three-column selection map, current editing and payment flows, disclosures, feedback, and keyboard operation. Keep record details readable at narrow widths.

  Validation:
  Verify geometry, horizontal overflow, and populated and empty states in the authenticated browser. Run the applicable frontend checks and final CI.

  Resolution:
  Aligned the spending-limit field and actions, moved checkout and journal actions into their headers, and grouped balance totals, provider controls, history and receipt details, journal evidence, and usage metrics.
  The original 467 px row failed the 1 px alignment assertion with a 16.71875 px offset. With a saved limit, the 320 px fixture exposed a 19.71875 px offset until the amount field could shrink without wrapping the action group.
  Focused Chromium checks verified 320, 467, and 1280 px, tab order, funding, refund and receipt behavior, and settled usage. Checkout regressions passed after moving the minimum-funding assertion to Prepaid balance and waiting for account creation before reading it. Frontend lint, the module revision graph, and the token coverage checks passed.
  Final `CI=1 make ci` passed all 15 gates with 100% Go statement coverage, 191 frontend browser tests, and 24 management browser tests.
  Review follow-up places each pagination button after its record list. The authenticated browser tests first reported inactive request and payment pagination buttons after Tab. The corrected tests advance from the last row to each button, load the next page with Enter, and check pagination after lists in financial history and request evidence.
  Review follow-up `CI=1 make ci` passed all 15 gates, including 192 frontend browser tests and 24 authenticated browser tests.
  Changed `site/app/index.html`, `site/assets/llm-proxy/styles.css`, the connection, funds, payment history, journal, and usage presentation modules, the coordinated asset revision references, browser regressions, and `docs/tenant-connections.md`.

- [x] [I330] (P1) Isolate MCP connection traffic from model submission limits.
  On November 29, 2026, production v1.12.21 admitted 90 requests from one public IP in 1.37 seconds. They were 48 `GET /mcp` requests with HTTP 405 and 42 MCP OAuth metadata reads with HTTP 200. Caddy recorded 96 default-handler throttles for that IP in the same minute and 2,353 during the observed runtime window. The logs identify the source IP and request pattern. Client identity is unresolved.
  The B366 manifest gives health and dashboard routes independent limits. MCP connection traffic still shares the default ingress quota with model submissions.
  Give MCP discovery reads a separate bounded ingress quota. Preserve the MCP OAuth metadata and method responses. Include `Retry-After` on throttled reads. Verify that bursts of `GET /mcp` and OAuth metadata reads from one IP leave native, OpenAI-compatible, and authenticated MCP model submissions available.
  Public MCP paths now reach a private same-host listener with two independent 90-request rolling limits. It validates the gateway peer and forwarded client IP, bounds retained client windows, and preserves the existing OAuth flow. Rejections record `mcp ingress rate limit exceeded` with the quota class, client IP, and retry delay.
  The B366-only manifest returned 429 on native, OpenAI-compatible, and authenticated MCP generation after 90 mixed discovery reads. The corrected manifest returned 429 with `Retry-After` only for exhausted discovery reads while all three generation paths returned 200 with the controlled provider's result from the same IP. Local Caddy used the installed Gateway template and deployed image. The MCP POST limit exhausted independently. OAuth errors, `/mcp/` redirects, allowed-origin CORS, and forwarding spoof checks passed. After 142 denied discovery probes, the next read reached the MCP handler 60.011 seconds after the original admission.
  The Pages artifact first failed because the public-only configuration decoded `mcp_ingress` as a string. The renderer now disables that runtime setting in its fixture. The artifact build, installed Gateway plan, Go race checks, and schema checks pass. Independent review cleared the implementation and Pages correction.
  Final `CI=1 make ci` passed all 15 gates with 100% Go statement coverage, including the MCP OAuth browser test.
  Files include the deployment manifest, CLI configuration, proxy lifecycle and MCP admission, MCP and deployment guides, OpenAPI and generated Pages documentation, and the lifecycle and MCP regressions.
  Follow-up review replaced the fixed Docker subnet with startup binding to the manifest's same-host alias, split authorized and unauthorized MCP POST limits, bounded the read on an early throttle, and rejected an explicitly empty ingress mapping.
  The new checks first failed on the literal old subnet, `MCP ingress configuration=<nil>`, `authenticated POST status=429 after the unauthorized pool filled`, and an unfinished upload `i/o timeout`. Focused Go tests, race checks, installed Gateway qualification, and API and Pages contract checks passed after the corrections.
  The installed Gateway template and deployed Caddy image passed local readiness on two distinct Docker bridges. On one source IP, 90 mixed discovery reads and 90 unauthorized POSTs independently exhausted their limits. The official MCP client with a validated OAuth token returned the controlled provider response during eight denied discovery retries. An incomplete throttled upload returned `429` in 1 ms at the private listener and 5 ms through Caddy over HTTP/2. The Caddy HTTP/1.1 test received `429` after completing its upload.
  Follow-up `CI=1 make ci` passed all 15 gates with 100% Go statement coverage.
  PR 376's Ubuntu backend job rejected the IPv4-mapped resolver result `::ffff:127.0.0.1`. The binding now normalizes the result before matching the local interface. The focused regression reproduced the rejection and passes with the expected IPv4 listener and trust prefix.

- [x] [I329] (P1) Verify all six ElevenLabs speech models in the authenticated dashboard.
  The dashboard test expected four models after Eleven v4 and v4 Turbo were enabled. The speech-generation assertion now checks all six exact selectors on the real management stack.

- [x] [I328] (P1) Align management and media tests with expanded route inventories.
  Meta model discovery now checks the enabled Muse Ember and Wonder selectors alongside Muse Spark. The media lifecycle test checks exact image and video routes in the expanded inventory while retaining the durable operation and replay checks.

- [x] [I327] (P1) Target capability migration fault injection after both model preflights.
  The capability rollback fixture injected its inspection error during version 19 preflight. The fixture now reaches capability inspection and verifies the intended error context and rollback.

- [x] [I326] (P1) Use the active Gemini Developer route in hosted rating tests.
  The first full CI run returned HTTP 400 `unknown model: gemini-3.5-flash` in all three hosted thought-token rating cases. The fixture now uses `gemini-3.6-flash`. The focused test verifies the exact charge and both unresolved usage cases.

- [x] [I325] (P1) Align catalog tests with current Claude and Baidu offerings.
  Chromium checks that the Opus search returns exact `claude-opus-5` and `claude-opus-5-5` IDs. The Baidu fixture lists `deepseek-v4-flash`, and the Go discovery test checks that Baidu serves that exact model while both providers serve V4 Pro.

- [x] [I324] (P1) Exercise live candidate selection with current activation states.
  The focused Go contract expects rejection for enabled Argon. A disposable catalog verifies that activating a disabled Gemini offering changes only the copied flag for the selected provider.

- [x] [I323] (P2) Remove obsolete output allowance defaults after router sizing.
  Resolution: Removed the unreachable continuation default and replaced private wire-cap injection with explicit boundary validation. Missing or malformed serialized allowances reject before reservation or dispatch. Unknown ceilings and valid explicit limits retain their public behavior; architect review and conservation checks pass.
  Evidence: F087 final CI passes all nine Go groups but rejects three unexecuted blocks. Router sizing already selects known catalog ceilings; continuation and private qualification still contain a second default selection.
  Goal: Keep one canonical output selection and explicit wire admission before a qualification reservation.
  Requirements: Obtain architect review before changing financial admission, preserve explicit allowances and unknown-ceiling behavior, and reject malformed wire requests before dispatch. Preserve current API and event schemas.
  Validation: Qualification/routing/sizing race suite passes in 148.369 seconds, and public unknown-ceiling continuation passes in 2.389 seconds.
  Final validation: Final local `make ci` passed all 15 gates in 799 seconds, with exact 100.0% Go statement coverage, 188 frontend browser cases, and all 13 authenticated browser cases.

- [-] [I322] (P1) {B323,B324,B325,F098,F099} Activate the TellTale tenant candidates and complete the quality-first benchmark.
  Goal: Repair the live dashboard, configure the existing TellTale tenant, and select among quality-qualified candidate configurations using quality 50%, cost 35%, and generation time 15%.
  Requirements: All provider operations pass through LLM Proxy. Clients receive only its origin and tenant key. Preserve the cumulative $5 spending cap and $0.644939 starting ledger; include failures, evaluations, continuations, and repairs. Keep full CI at the explicitly agreed final checkpoint.
  Execution: The user explicitly selected Proxy prerequisites, Proxy full CI and deployment, then the live benchmark and final TellTale CI. Finish Proxy prerequisites and review before its CI. Retain the existing tenant, all-attempt spending guard requirements, and selected lifecycle.
  Budget scope: The user clarified that the $5 cap covers the Story benchmark. The installed application pipeline selects release versions deterministically and makes no LLM request. Deployment uses only its declared private inputs.

- [x] [I321] (P1) {F074} Add Jev to the production live test suite.
  Goal:
  Include repeatable TypeSafe System One checks in the existing `make live-test` command.
  Requirements:
  - Use the production proxy and the verified Default tenant identity.
  - Use only the existing tenant client key. Keep provider credentials in the saved connection.
  - Use the official TypeScript SDK with automatic retries disabled.
  - Exercise Choice, Score, Noul, image assets, and Box answers through `/v1/systemone`.
  - Preserve the existing text cases and report each Jev case independently.
  - Validate prerequisites before paid requests. Keep credentials and response bodies outside diagnostics.
  Deliverables:
  - Add a reusable SDK consumer, a valid image fixture, and live-suite integration.
  - Add public-entry-point regression tests and command guidance.
  Validation:
  - Run the focused suite before and after the change.
  - Run final `make ci` after the last stack change.
  - Record actual provider execution separately from controlled regression evidence.
  Resolution:
  - Added two Jev SDK cases to `make live-test`. The command now runs eleven cases.
  - Added a valid synthetic PNG, prerequisite checks, and public-entry-point regression tests.
  - Confirmed the initial failure: the command reported nine cases instead of eleven.
  - Passed `make test-production-live-contract` and final `make ci` with all 15 gates and 100.0 percent Go statement coverage.
  - Independent review found no blocking issue.
  - Governor structure checks passed. Eight existing managed-document differences remain.
  - Live proxy qualification remains in the separate operational acceptance record.

- [x] [I320] (P1) Audit the complete manifest against the installed Gateway contract.
  Goal: Resolve declaration mismatches together before another deployment attempt.
  Scope: Installed Gateway v9.2.1, the selected manifest, referenced application files, and current deployed state.
  Findings:
  - Two TAuth provisioning inputs have no current consumer and impose unnecessary capture requirements.
  - Deployment guidance retains retired TAuth ownership and a manual lifecycle sequence.
  - The v1.12.10 failure is a local GitHub identity HTTP 401 before Compose activation.
  - Current Terminal and delegated Ansible identity requests authenticate successfully as `tyemirov`.
  Changes: Remove the unused declarations, retain the private file, update regression assertions, and correct deployment guidance.
  Evidence: [Complete manifest audit](../docs/gateway-manifest-audit.md).
  Validation: Independent source review passed. Read-only delegated identity diagnostics authenticated with zero changed tasks.
  The credential failure from the earlier invocation is not reproduced by current evidence.
  The manifest contract test and installed Gateway integration tests passed.
  Full application CI passed all 15 gates in 737 seconds with 100.0% Go statement coverage.
  Governor found eight existing managed-guide differences. Application structure passed.
  Publication and production activation have separate results.

- [x] [I319] (P1) Rewrite the README and organize the detailed guides.
  Goal:
  Give readers a concise project introduction and preserve the current operational detail in linked guides.
  Requirements:
  - Correct stale license, authentication, capability, client, and readiness claims.
  - Move setup, deployment, development, and client procedures to their topic guides.
  - Preserve material contracts and record the destination of each source section.
  Validation:
  - Examine document links, language, source preservation, and repository whitespace.
  - Complete an independent semantic review before acceptance.
  Resolution:
  The README now has 1,209 words instead of 20,197 words.
  Five topic guides retain setup, deployment, development, client, and execution detail.
  Existing owner guides retain management, provider, and predecessor-transfer contracts.
  Corrected license, authentication, defaults, client protocols, catalog scope, retention, and hosted development status.

  All 170 local links passed. New prose has zero mechanical language findings.
  The README shell example passed syntax analysis without execution.
  Independent review covered all 45 sections and 412 source units. The preservation gate passed.
  Repository whitespace checks passed. Public API and event contracts are unchanged.

  Governor reported eight existing managed-guide differences outside this change.
  Concurrent I320 manifest changes and their separate acceptance state remain intact.


- [x] [I318] (P1) Keep database-specific transaction mechanisms in the persistence layer.
  Goal: Let application workflows request transaction coordination without database-specific operations.
  Requirements:
  - Move lock expressions, locking clauses, connection settings, and SQLite constraints into persistence files.
  - Keep transaction ownership, statement order, selectors, and error behavior unchanged.
  - Preserve the SQLite runtime contract from B071 and the test dialector boundary.
  - Keep financial effects, worker claims, recovery, and response publication on their current transactions.
  Validation: Run focused integration tests before the refactor. Add a check for the persistence boundary.
  Complete repository CI and independent review after the final code change.
  Resolution: Named persistence operations now own lock expressions, locking clauses, connection settings, constraints, and raw SQL.
  Application workflows retain their transaction ownership, selectors, affected-row checks, and error behavior.
  The temporary recovery implementation retains its build tag. The runtime retains its SQLite contract.
  The boundary checks failed before extraction and passed after extraction.

  Both initial race suites passed before the refactor. The combined race suite passed after the refactor.
  All eight tagged recovery tests passed. The final recovery and payment reconciliation race suite passed in 55.485 seconds.
  Final `make ci` passed all 15 gates in 888 seconds with 100% Go statement coverage.
  All 174 frontend tests and 13 authenticated browser tests passed. Independent review found no unresolved findings.
  Files:
  - `internal/proxy/managed_store_connections.go`, `internal/proxy/managed_store_constraints.go`, `internal/proxy/managed_store_recovery.go`, `internal/proxy/managed_store_transactions.go`.
  - `internal/proxy/management_store.go`, `internal/proxy/hosted_schema.go`, `internal/proxy/hosted_assignments.go`, `internal/proxy/hosted_signals.go`.
  - `internal/proxy/hosted_funds.go`, `internal/proxy/hosted_funds_corrections.go`, `internal/proxy/hosted_funds_limits.go`, `internal/proxy/hosted_funds_recovery.go`, `internal/proxy/hosted_funds_resolution.go`, `internal/proxy/hosted_funds_settlement.go`, `internal/proxy/hosted_funds_account_identity_internal_test.go`.
  - `internal/proxy/hosted_journal_dispatch.go`, `internal/proxy/hosted_journal_observations.go`, `internal/proxy/hosted_media_worker.go`, `internal/proxy/hosted_text_results.go`, `internal/proxy/structured_requests.go`.
  - `internal/proxy/hosted_payments_orders.go`, `internal/proxy/hosted_payments_processing.go`, `internal/proxy/hosted_payments_reconciliation.go`, `internal/proxy/hosted_payments_states.go`, `internal/proxy/hosted_provider_reconciliation.go`, `internal/proxy/hosted_rating_adjustments.go`.
  - `internal/proxy/media_operations.go`, `internal/proxy/media_presubmission_recovery.go`.
  - `tests/persistence_boundary_test.go`, `Makefile`, `README.md`, `docs/persistence-boundary.md`, `.mprlab/TERMINOLOGY.md`, and the I318 record.
  Event contracts: Application events and API contracts are unchanged.

- [x] [I317] (P1) Serialize the account identity test fixture before metadata reads.
  Goal: Make the account identity test independent of concurrent usage writes.
  Evidence: PR 360 failed in `TestHostedFundsStartupRejectsEmptyStoredSettlementAccount` with `SQLITE_BUSY`.
  Requirements: Take the SQLite writer lock before metadata reads in the fixture transaction.
  Keep deferred foreign keys, identity changes, and financial assertions. Keep application code unchanged.
  Validation: Reproduce a competing write through another SQLite connection. Run focused tests, required CI, and independent review.

  Result: The fixture takes the writer lock before metadata reads and preserves the original identity changes.
  The regression reproduced SQLite error 517 before the repair.
  All four focused tests passed 10 race-detector repetitions each. Independent review is clear.
  Final `make ci` passed all 15 gates in 755 seconds with 100% Go statement coverage.
  Files: `internal/proxy/hosted_funds_account_identity_internal_test.go` and the I317 record.
  Event contracts: No application event or API contract changed.

- [x] [I316] (P1) Use a controlled clock in the rate-limit telemetry test.
  Goal: Make the telemetry test independent of CI scheduling delays.
  Evidence: PR 360 failed with `rate-limit delay logs=0 want=1` in the rate-limit scenario.
  Requirements: Keep the real HTTP handler, admission scheduler, and telemetry assertions.
  Use the Go test clock for the rate-limit scenario. Keep application code unchanged.
  Validation: Run the scenario repeatedly with the race detector. Complete required repository checks and independent review.

  Result: The rate-limit scenario uses `testing/synctest` with its existing handler and telemetry assertions.
  All 30 race-detector repetitions passed. Independent review is clear.
  Final `make ci` passed all 15 gates in 889 seconds with 100% Go statement coverage.
  Files: `tests/integration/request_telemetry_test.go` and the I316 record.
  Event contracts: No application event or API contract changed.

- [x] [I315] (P2) Reduce the signed-in dashboard size.
  Goal: Apply the approved compact design to the authenticated dashboard.
  Requirements: Use 7 px node labels and 6 px metadata. Retain connectors, controls, forms, and current functions.
  Keep all three columns visible at narrow widths. Let long names and controls wrap.
  Validation: Verify rendered dimensions, connector endpoints, model changes, default saves, prompts, and narrow layouts through browser tests.
  Complete repository CI and independent review.

  Result: The dashboard uses compact nodes and keeps its actions and connectors.
  Keyboard focus updates connector positions after task captions expand.
  Repeated chart headings and the repeated token total were removed.
  Validation: `make ci` passed all 15 gates in 900 seconds with 100% Go statement coverage.
  All 174 frontend tests and 13 authenticated browser tests passed. Independent review is clear.
  Event contracts: No event or API contract changed.
  Files: `site/assets/llm-proxy/styles.css`, `site/assets/llm-proxy/js/ui/connectionDashboard.js`, `site/assets/llm-proxy/js/constants.js`, `site/app/index.html`, `tests/e2e/management-ui.spec.js`, `docs/tenant-connections.md`, and `docs/provider-model-icons.md`.

- [-] [I314] (P1) Recover the verified avatar operation before native submission.

  Goal: Continue the exact retained pilot operation after the WAV receipt correction.
  Scope: Limit the temporary command to the specified tenant, operation, and usage event 11237.
  Compile the command and its tests only with `pilot_presubmission_recovery`.
  Requirements: Prepare and preview through an existing database without writes or provider calls.
  Bind the original input, avatar, credential reference, accepted intent, current route, and unique usage delivery.
  Apply one transaction with an immutable audit and a complete snapshot check.
  Preserve the operation identity, accepted time, original catalog revision, and usage delivery marker.
  Renew the deadline for at most 900 seconds. Permit one ordinary worker execution.
  Finalize only a concrete terminal outcome. Correct only the bound existing usage event in the audit transaction.
  Repeated apply and finalize calls return the recorded receipt without another state change.
  Validation: Use actual CLI processes, SQLite, concurrent calls, failed audit writes, and local native HTTP.
  Verify the WAV receipt, waiting state, retained avatar, single submission, and single usage event.
  The primary agent owns complete CI, production approval, application, and final verification.
  Remove the temporary source bridge after verified finalization. Retain the audit and operator evidence.
  Local result: Tagged CLI, SQLite, native HTTP, and race checks passed. Production application remains pending.


- [x] [I313] (P1) Classify structured output failures in private operator logs

  Goal: Distinguish invalid JSON, multiple JSON values, and schema violations without private content.
  Requirements: Use fixed reason codes and bounded standard schema keywords in the existing log metadata.
  Exclude output, schemas, property names, locations, prompts, media, and values.
  Keep public errors, failed records, strict validation, and explicit retry behavior unchanged.
  Validation: Use local providers through the public V2 interface. Verify all three failures, privacy, and retained observations.
  Complete focused race checks and independent review. The primary agent owns complete CI and deployment.

  Result: Public HTTP, privacy, retained observation, and bounded traversal tests passed with race checks.
  All changed diagnostic functions have 100% statement coverage.

  Final `CI=1 make ci` passed all 15 gates with 100% Go statement coverage.
  The run completed in 1,393 seconds. Production activation remains separate.

- [x] [I312] (P1) Align OpenAI admission with the 32-request tenant allocation
  Goal: Admit 32 concurrent interactive requests for one OpenAI tenant and account.
  Evidence: The local NameSignal cohort returned 28 successes and four admission failures with four active and 24 queued origin slots.
  Requirements: Set eight active OpenAI slots and retain 24 queued slots. Increase global admitted capacity from 592 to 596.
  Keep all other limits, response-body ownership, retries, durable state, and credit settlement unchanged.
  Validation: Load canonical config through public tests. Verify 32 create and poll flows, bounded active requests, complete drain, and excess rejection.
  Complete independent review and final repository CI. Keep production activation separate.
  Result: Independent review is clear. Final `make ci` passed all 15 gates with 100% Go statement coverage.
  The local live cohort completed all 32 requests in 19.604 seconds. Complete-search latency remains separate.

- [x] [I311] (P1) Permit independent structured request persistence
  Goal: Remove shared journal delays between distinct request identities.
  Evidence: A 32-request NameSignal cohort took 58.139 seconds with unchanged provider progress near 11.7 seconds.
  The shared store mutex holds all 96 durable publications across these requests.
  Requirements: Preserve atomic publication, synchronization, duplicate protection, restart behavior, tenant isolation, and hosted credit settlement.
  Validation: Block one identity at each publication state through the public HTTP flow. Verify another identity completes before release.
  Verify duplicate dispatch, reconciliation, restart, and hosted settlement with the race detector. Complete required repository CI.
  Result: Independent review is clear. Final `make ci` passed all 15 gates with 100% Go statement coverage.
  Production acceptance and provider activation remain separate.


- [x] [I310] (P1) {B307} Use the `theme-control` contract
  Goal: Use the `mpr-ui` contract on each page.
  Requirements: Keep each mode, position, label, and initial selection.
  Validation: Final `make ci` passed all 14 gates with `mpr-ui` v4.3.5.
  Result: The source generator and all 52 HTML pages use the explicit quadrant.
  Central browser acceptance verified pointer selection, keyboard selection, and reload for every mode.
  Repository CI verified the real page with the pinned `v4.3.5` assets.

- [x] [I309] (P1) Decrease repeated reference construction in integration tests.
  Evidence:
  The retained Linux backend gate took 30 minutes 38 seconds. Its nine separate proxy test groups took 29 minutes 44 seconds.
  A local hosted funds run passed 121 tests in 217.694 seconds, with 521 results that include subtests.
  Its CPU profile attributed 17.37 percent to provider catalog construction and 7.90 percent to OpenAPI document loads.
  These values describe one test group, not the complete suite.
  Without coverage instrumentation, `TestHostedFundsResolutionReadFailuresPreserveCompleteFinancialState` passed in 11.88 seconds.
  Its memory profile estimated 12.46 GiB of total allocations. This quantity is not the peak memory use.
  Provider catalog construction accounted for 70.69 percent of allocations, including 64.61 percent from YAML copies.
  OpenAPI document loads accounted for another 24.60 percent.
  Requirements:
  - Keep all assertions, test scenarios, coverage requirements, and database isolation.
  - Remove repeated parsing of unchanged reference documents from test fixtures.
  - Replace YAML copies with detached copies that preserve nested maps, slices, and pointers.
  - Keep independent copies for tests that change catalog data.
  - Keep parser acceptance tests and startup acceptance tests on their real public entry points.
  - Keep test deadlines and the issue runner contract unchanged.
  Validation:
  Compare elapsed time and memory allocations before and after the change through the same public Make targets.
  Run the complete coverage gate after the final change.
  Evidence files: `/tmp/llm-proxy-test-duration-ybfbgawf/timing-summary.json`, `/tmp/llm-proxy-test-duration-ybfbgawf/cpu-all.txt`,
  `/tmp/llm-proxy-test-duration-ybfbgawf/memory-top.txt`, and `/tmp/llm-proxy-pr347-success-backend.log`.
  Implementation:
  Typed catalog copies replace YAML copies. Test fixtures reuse parsed reference documents.
  Internal catalog fixtures return separate copies of all three catalog projections.
  The dictation financial test waits for usage records to commit before it adds funds.
  All existing assertions and test deadlines remain unchanged.
  Validation results:
  Public catalog snapshot tests passed before the refactor. The catalog acceptance target passed after the refactor.
  The same profiled funds target passed 121 tests in 45.268 seconds, with all 521 test and subtest results.
  The prior time was 217.694 seconds. The decrease is 79.2 percent.
  The same test without coverage passed in 2.03 seconds. Its estimated total allocations were 590.45 MiB.
  The prior values were 11.88 seconds and 12757.93 MiB. These allocation values are not peak memory use.
  The dictation financial scenarios passed three consecutive runs after synchronization on usage record commits.
  Complete CI passed with all 14 gates and 100.0 percent Go coverage in 1013 seconds.
  The Go integration gate took 716 seconds. These values describe the local macOS run.
  Evidence files: `/tmp/llm-proxy-test-duration-ybfbgawf/funds-final.jsonl`, `/tmp/llm-proxy-test-duration-ybfbgawf/focused-final.jsonl`,
  `/tmp/llm-proxy-test-duration-ybfbgawf/memory-final-top.txt`, and `/tmp/llm-proxy-I309-ci-final.log`.
  Environment: Local macOS arm64. The earlier complete backend gate used GitHub Linux.
  Files: `internal/proxy/provider_catalog_schema.go`, `internal/proxy/model_catalog_internal_test.go`,
  `internal/testfixtures/provider_models.go`, `internal/proxy/openapi_contract_internal_test.go`,
  `internal/proxy/provider_catalog_end_to_end_test.go`, `internal/proxy/hosted_account_creation_recovery_internal_test.go`,
  `internal/proxy/hosted_alignment_isolation_internal_test.go`, `internal/proxy/hosted_financial_reads_internal_test.go`,
  `internal/proxy/hosted_funds_hold_recovery_internal_test.go`, `internal/proxy/hosted_funds_resolution_internal_test.go`,
  `internal/proxy/hosted_payments_inbox_internal_test.go`, `internal/proxy/hosted_payments_orders_internal_test.go`,
  `internal/proxy/hosted_rating_acceptance_internal_test.go`, and `internal/proxy/hosted_text_identity_internal_test.go`.
  New event contracts: None.

- [x] [I308] (P2) Complete account creation before the payment history test reads the account.
  Evidence: PR 347 payment history qualification reads an empty account collection after the setup button click.
  The test then reports `Cannot read properties of undefined (reading 'id')`.
  Requirements:
  - Reproduce delayed account creation through the public HTTP boundary.
  - Wait for rendered funding history before the direct account read.
  - Preserve the payment, receipt, refund hold, and pagination assertions.
  - Keep production code and test deadlines unchanged.
  Validation: Run repeated payment scenarios and the complete browser acceptance target.
  GitHub log: https://github.com/tyemirov/llm-proxy/actions/runs/36835857992/job/110282979355
  Files: `tests/blackbox/hosted-payments.spec.js`.
  New event contracts: None.
  Resolution: The existing funding history check now precedes the direct account read.
  Validation: A controlled 100-millisecond creation delay reproduced the initial failure.
  Five delayed payment scenarios and all eleven browser acceptance scenarios passed after the correction.
  Logs: `/tmp/llm-proxy-pr347-payment-before.log`, `/tmp/llm-proxy-pr347-payment-after.log`, and `/tmp/llm-proxy-pr347-blackbox-final.log`.

- [x] [I307] (P2) Allocate the hosted coverage job budget for all six native groups.
  Evidence: PR 347 completes financial coverage in 439.839 seconds and payment coverage in 330.712 seconds.
  The fifteen-minute job limit cancels the third group before complete coverage can merge.
  Requirements:
  - Set the coverage job limit to 45 minutes.
  - Preserve the native Go test deadline and all six coverage groups.
  - Preserve the 100 percent coverage requirement and executable probes.
  - Keep the other qualification job limits unchanged.
  Validation: Run the hosted workflow contract through its public Make target.
  GitHub log: https://github.com/tyemirov/llm-proxy/actions/runs/36833995280/job/110276884313
  Files: `.github/workflows/test.yml`, `tests/hosted_ci_contract_test.go`, and `README.md`.
  New event contracts: None.
  Resolution: The coverage job has a 45-minute limit. Each native test pass retains its ten-minute limit.
  Validation: The old workflow failed the updated contract. The corrected workflow passed it.
  Logs: `/tmp/llm-proxy-pr347-budget-before.log` and `/tmp/llm-proxy-pr347-budget-after.log`.

- [x] [I306] (P2) Reuse the unchanged OpenAPI document in financial HTTP tests.
  Evidence: PR 347 backend coverage reaches the native ten-minute deadline during active financial tests.
  Its stack shows repeated OpenAPI parsing in `ratingHTTPExchange`.
  The local startup scenario spends 13 percent of sampled CPU time in `openapitest.Load`.
  Requirements:
  - Load the canonical document once per financial test process.
  - Preserve response validation for every HTTP exchange.
  - Keep production code and test deadlines unchanged.
  Validation: Run the startup scenario, race checks, and the complete financial coverage group.
  GitHub log: https://github.com/tyemirov/llm-proxy/actions/runs/36831563341/job/110269126937
  Files: `internal/proxy/hosted_rating_acceptance_internal_test.go`.
  New event contracts: None.
  Resolution: `sync.OnceValues` loads the unchanged document once for the financial HTTP helper.
  Validation: The startup scenario passed in 3.611 seconds, compared with 6.263 seconds before the change.
  Three race scenarios passed. The complete financial coverage group passed in 185.156 seconds.
  Logs: `/tmp/llm-proxy-pr347-funds-after.log`, `/tmp/llm-proxy-pr347-funds-race.log`, and `/tmp/llm-proxy-pr347-funds-group.log`.

- [x] [I305] (P2) Wait for the financial history update before the focus test.
  Evidence: PR 347 frontend qualification reports no new balance read after the focus event.
  The test observes request arrival before the previous automatic update completes its history reads.
  Requirements:
  - Wait for changed financial history to appear before the focus event.
  - Preserve the request count, draft, pagination, and financial value checks.
  - Keep production code and test deadlines unchanged.
  Validation: Repeat the hosted access scenario through the real browser and local services.
  GitHub log: https://github.com/tyemirov/llm-proxy/actions/runs/36831563341/job/110269127306
  Files: `tests/blackbox/hosted-access.spec.js`.
  New event contracts: None.
  Resolution: The test waits for the changed ledger amount before it sends the focus event.
  Validation: Five repeated hosted access browser scenarios passed through the real local services.
  Log: `/tmp/llm-proxy-pr347-hosted-access.log`.

- [x] [I304] (P2) Cancel the rate-limit test after the request starts its rate wait.
  Evidence: PR 347 fails `backend-checks` because cancellation expires during tenant authentication.
  The test then reports `expected one delayed rate-limit log`.
  Requirements:
  - Reproduce request preparation that exceeds the cancellation interval.
  - Observe the current `rate_wait` admission event before the cancellation timer starts.
  - Preserve the 40-millisecond interval, HTTP 499, one upstream call, and both rate-limit logs.
  - Keep production code unchanged.
  Validation: Run repeated real HTTP scenarios under the race detector and the failing race target.
  GitHub log: https://github.com/tyemirov/llm-proxy/actions/runs/36829903605/job/110263886229
  Files: `tests/integration/upstream_rate_limit_test.go`.
  New event contracts: None.
  Resolution: The 40-millisecond timer starts after the real request enters its rate wait.
  Validation: Ten focused scenarios and the full admission race target passed.
  Logs: `/tmp/llm-proxy-pr347-before.log`, `/tmp/llm-proxy-pr347-focused.log`, and `/tmp/llm-proxy-pr347-race-suite.log`.

- [x] [I303] (P2) Align the reversal test clock with its accepted price interval.
  Evidence: Refund and chargeback scenarios return `financial_admission_unavailable` after the UTC month changes.
  The test admits requests at the current time but retains September prices.
  Requirements:
  - Capture one acceptance time for each reversal scenario.
  - Construct prices for that time and use the same request clock.
  - Retain real HTTP execution, background reconciliation, and payment reversals.
  Validation: Run repeated reversal scenarios and final CI.
  Initial logs: `/tmp/llm-proxy-annotations-ci-verified.log` and `/tmp/llm-proxy-funds-reversal-investigation.log`.
  Initial error: HTTP 503 instead of HTTP 200 for both payment reversals.
  Progress: Refund and chargeback scenarios pass ten consecutive runs with one acceptance clock per scenario.
  Focused log: `/tmp/llm-proxy-i303-after.log`.
  Files: `internal/proxy/hosted_funds_reversal_internal_test.go`.
  New event contracts: None.
  Resolution: Each reversal scenario uses one acceptance time for its request and price interval.
  Final validation: `make ci` passed all 14 gates with 100.0 percent Go statement coverage.
  Final log: `/tmp/llm-proxy-annotations-ci-accepted.log`.


- [x] [I302] (P2) Verify telemetry phases against observed admission waits.
  Evidence: Race validation measured 88 milliseconds of rate wait after 51 milliseconds of authentication.
  The test incorrectly required at least 100 milliseconds of rate wait in a 140-millisecond window.
  Requirements:
  - Reproduce provider latency that consumes part of the rate window.
  - Compare the summary with the limiter's measured wait for the same request.
  - Keep queue and rate wait in separate telemetry phases.
  - Start the queue hold after the queued admission event.
  - Keep the current intervals and test timeouts.
  Validation: Run repeated HTTP scenarios under the race detector and final CI.
  Initial log: `/tmp/llm-proxy-new-annotations-ci-final.log`.
  Initial controlled scenario: The old assertion rejected 43 milliseconds of remaining-window wait.
  Progress: Both telemetry scenarios pass ten consecutive runs under the race detector.
  Logs: `/tmp/llm-proxy-i302-before.log` and `/tmp/llm-proxy-i302-after.log`.
  Files: `tests/integration/request_telemetry_test.go`.
  New event contracts: None.
  Resolution: Telemetry assertions use observed waits and deterministic queue admission.
  Final validation: `make ci` passed all 14 gates with 100.0 percent Go statement coverage.
  Final log: `/tmp/llm-proxy-annotations-ci-accepted.log`.


- [x] [I301] (P2) Verify stale checkout candidates with a controlled worker interleaving.
  Evidence: CI reported an uncovered block at `hosted_payments_checkout.go:85.4,85.12` after all test groups passed.
  Requirements:
  - Make one worker read a candidate before another worker completes its checkout.
  - Verify that the stale worker does not create another processor transaction.
  - Verify checkout retrieval, funds, and payment replay through HTTP.
  - Cover the lost-claim branch without a scheduling race.
  Validation: Use the focused payment scenario with coverage and final CI.
  Initial log: `/tmp/llm-proxy-new-annotations-ci-final.log`.
  Progress: A controlled interleaving passes checkout and payment replay through HTTP.
  The lost-claim coverage block executes once.
  Logs: `/tmp/llm-proxy-i301-after.log` and `/tmp/llm-proxy-i301-coverage.out`.
  Files: `internal/proxy/hosted_payments_checkout_recovery_internal_test.go`.
  New event contracts: None.
  Resolution: The test controls worker ordering and verifies one processor transaction and payment replay.
  Final validation: `make ci` passed all 14 gates with 100.0 percent Go statement coverage.
  Final log: `/tmp/llm-proxy-annotations-ci-accepted.log`.


- [x] [I300] (P2) Split the combined hosted coverage group into bounded workloads.
  Evidence: Annotation CI stopped with `panic: test timed out after 10m0s` in the combined hosted group.
  The active `TestHostedRuntimeTextCatalogFinancialAcceptance` scenario ran for 23 seconds before the group limit expired.
  Requirements:
  - Run media and runtime coverage in separate groups.
  - Keep the current test timeout.
  - Execute every test and merge every coverage profile.
  - Preserve the 100 percent statement coverage gate.
  Validation: Use the coverage script acceptance scenario and final CI.
  Initial log: `/tmp/llm-proxy-new-annotations-ci.log`.
  Initial acceptance error: `coverage test group missing`, exit status 27.
  Progress: The script acceptance scenario passes with separate media and runtime groups and six merged test profiles.
  Logs: `/tmp/llm-proxy-i300-before.log` and `/tmp/llm-proxy-i300-after.log`.
  Environment failure: A later CI run stopped with `no space left on device` during coverage and SQLite writes.
  Log: `/tmp/llm-proxy-new-annotations-ci-complete.log`.
  Recovery: Go build-cache and download-archive cleanup restored about 10 GiB of free space.
  Final CI uses `GOFLAGS=-p=1` and `GOMEMLIMIT=1GiB` to limit peak resource use.
  Files: `scripts/check_coverage.sh`, `tests/operational_contract_test.go`, and `README.md`.
  New event contracts: None.
  Resolution: Six bounded coverage groups execute every test and merge every profile with the existing coverage gate.
  Final validation: `make ci` passed all 14 gates with 100.0 percent Go statement coverage.
  Final log: `/tmp/llm-proxy-annotations-ci-accepted.log`.


- [x] [I299] (P2) Keep tenant access in the connection action header.
  Evidence: Browser comment 1 identifies a separate footer action below the connection details.
  Requirements:
  - Put tenant details and API access beside Edit connection and Detach.
  - Remove the separate tenant action footer.
  - Preserve keyboard actions and narrow layouts.
  Validation: Use the real management browser scenario.
  Progress: The header action and tenant API flow pass the real management browser scenario from 320 to 1440 pixels.
  Logs: `/tmp/llm-proxy-i299-before.log` and `/tmp/llm-proxy-new-annotations-blackbox.log`.
  Files: `connectionDashboard.js`, `styles.css`, `connection-dashboard.spec.js`, and `docs/tenant-connections.md`.
  New event contracts: None.
  Resolution: Tenant details and API access now share the connection action header.
  Final validation: `make ci` passed all 14 gates with 100.0 percent Go statement coverage.
  Final log: `/tmp/llm-proxy-annotations-ci-accepted.log`.
  Browser evidence: Chromium at viewport widths from 320 to 1440 pixels. All 165 frontend and 11 real management scenarios passed.


- [x] [I298] (P2) Parse database snapshot receipts from standard output.
  Evidence: The snapshot restoration test parsed combined CLI output as JSON during annotation validation.
  A `uv` diagnostic caused `invalid character 'W' looking for beginning of value` in `make ci`.
  Requirements:
  - Parse the JSON receipt from standard output.
  - Keep standard error available in test failure output.
  - Verify financial evidence after restoration through the existing acceptance scenario.
  Validation: Run the focused snapshot restoration test and final CI.
  Initial log: `/tmp/llm-proxy-annotations-ci.log`.
  Progress: The focused restoration scenario passed with separate output streams.
  Logs: `/tmp/llm-proxy-annotations-snapshot-after.log` and `/tmp/llm-proxy-annotations-ci-final.log`.
  Resolution: The test separates receipt data and diagnostics. Final CI passed all 14 gates with 100.0 percent Go statement coverage.
  Deliverable: `internal/proxy/hosted_funds_backup_internal_test.go`. Product contracts remain unchanged.

- [x] [I297] (P2) Apply the recovered interface annotations.
  Goal: Make route filters and tenant controls compact and clear.
  Requirements:
  - Align route filter groups and input/output selectors. Annotation 1 specifies the affected surface.
  - Keep connection detail actions together. Annotation 3 identifies excessive spacing.
  - Remove the duplicate Resources card from the app. Retain the footer links for annotation 4.
  - Align Hosted access text and actions in a compact panel for annotation 5.
  - Put search between the tenant workspace title and the MCP copy action for annotations 6 and 8.
  - Put a search icon at the right of the search field.
  - Remove redundant dashboard headings for annotations 7 and 8.
  Validation: Verify filter behavior, search, copy, action alignment, footer links, and narrow layouts through the browser.
  Progress: The initial browser checks reproduced the filter height, duplicate title, and account action placement defects.
  The corrected public filters passed at 1440, 899, 390, and 320 pixels.
  Real management browser checks passed for grouped actions, search, clipboard copy, footer links, and hosted onboarding.
  Frontend lint passed. Screenshots are in `/tmp/llm-proxy-annotations/`.
  Resolution: All seven layout changes are completed. B298 resolves the prompt annotation.
  Final `make ci` passed all 14 gates with 100.0 percent Go statement coverage.
  All 165 frontend browser tests and 11 real management browser tests passed.
  The initial CI found the snapshot test defect in I298 and a timing threshold failure.
  I298 corrects the snapshot test. The timing scenario and full race suite passed in the final CI.
  The Governor check retained the existing manifest finding recorded in I295.
  Logs: `/tmp/llm-proxy-i297-app-before.log`, `/tmp/llm-proxy-i297-filters-before.log`, `/tmp/llm-proxy-i297-app-after.log`, and `/tmp/llm-proxy-i297-filters-after.log`.
  Stack log: `/tmp/llm-proxy-annotations-ci-final.log`.
  Deliverables: `render_public_site.mjs`, `site/app/index.html`, `constants.js`, `adminDashboard.js`, `connectionDashboard.js`, `landing.css`, and `styles.css`.
  Browser files: `connection-dashboard.spec.js`, `hosted-access.spec.js`, `management-auth.spec.js`, and `management-ui.spec.js`.
  The current interface contract is in `docs/tenant-connections.md`. API and event contracts remain unchanged.

- [!] [I295] (P0) Record external integrations and their promotional evidence.
  Goal: Give integrations one evidence register and a procedure for consumer updates.
  Requirements:
  - Record Goose, PAL, OpenCode, official clients, and the MCP evidence map.
  - Separate configuration evidence, execution results, upstream acceptance, and publication.
  - Add Goose configuration instructions and promotional copy with the current qualification state.
  - Define review triggers for SDK releases, protocol changes, and consumer updates.
  Validation: Review source facts, document links, issue identifiers, and changed prose.
  Progress: The integration register, Goose guide, promotional materials, and recurring update procedure are written.
  Blocked: Governor returned `deployable browser frontend requires at least one github_pages resource` for the unchanged deployment manifest.
  Validation notes: New document links, 553 unique issue IDs, changed prose, and whitespace checks pass.
  Governor also reports seven existing managed-file differences. The full prose check retains 260 findings outside this change.

- [ ] [I296] (P0) Qualify the Goose custom-provider integration.
  Goal: Establish executable evidence for Goose through the current LLM Proxy HTTP contract.
  Requirements:
  - Use the configuration path confirmed in https://github.com/aaif-goose/goose/issues/12482#issuecomment-5902687237.
  - Run a real Goose build against LLM Proxy with controlled provider responses.
  - Verify text, buffered events, a local file-read tool, and the following model turn.
  - Verify authorization failures, unsupported fields, timeouts, and provider errors.
  - Record exact builds, proxy revision, commands, results, and safe evidence in the integration register.
  - File each reproduced contract defect as a separate BugFix issue.
  Deliverables: Executable qualification, integration evidence, and promotional claim updates.
  Validation: Run the affected public-entrypoint tests and the real Goose scenarios.

- [x] [I288] (P0) Simplify installation of the official Python client.
  Goal: Make the official client easy to install in external applications.
  Requirements:
  - Use the PAL integration evidence in https://github.com/BeehiveInnovations/pal-mcp-server/pull/483.
  - Replace the required Git checkout and GitHub release lookup with a standard Python package installation.
  - Supply wheel and source packages through the repository release process.
  - State the supported Python versions and the current release selection policy.
  - Keep the client optional when a host supports older Python versions or other providers.
  - Coordinate client installation examples with I292 and the Node.js package scope in F016.
  Deliverables:
  - Package metadata, release automation, installation instructions, and package tests.
  - A separate operational record for package publication and package registry access.
  Validation:
  - Install the built package in a clean environment without Git or GitHub CLI.
  - Send a request through the installed official client to a local protocol server.
  - Verify host startup without the optional client.
  - Run the applicable repository checks and record package publication separately.
  The wheel and source distribution built from the selected source and installed offline without Git or GitHub CLI. Both artifacts pass clean Python 3.11 and 3.12 package tests. The SDK-free reference host starts on Python 3.10, 3.11, and 3.12.

- [x] [I289] (P0) Preserve completion metadata through official client results.
  Goal: Let integrations report the actual route, usage, and completion status.
  Requirements:
  - Use the PAL integration evidence in https://github.com/BeehiveInnovations/pal-mcp-server/pull/483.
  - Replace text-only information loss with one typed result contract for the official clients.
  - Include output text, request identifier, actual provider and model, completion status, and available token usage.
  - Represent unavailable usage explicitly. Keep measured usage separate from estimates and calculated cost.
  - Reuse the canonical result from F038 and attribution semantics from F083.
  - Keep durable connection history in F083 and charge calculation in F067.
  - Keep provider credentials and native response bodies outside public results.
  - Update the server, OpenAPI, applicable clients, and examples as one current contract.
  Deliverables:
  - Typed completion results and a reference adapter that uses their metadata.
  Validation:
  - Verify explicit routes, tenant-selected routes, available usage, absent usage, and provider termination through public interfaces.
  - Verify that the reference adapter reports actual results without invented token counts.
  - Run the applicable repository checks.
  Native results carry the actual provider, model, proxy request identity, and completion state. Package checks preserve measured zero and unavailable usage. The real-router test covers explicit and default route selection and reports the original identity on recovery.

- [x] [I290] (P0) Make executable text capabilities usable through official clients.
  Goal: Remove duplicate model catalogs from external integrations.
  Requirements:
  - Use the PAL integration evidence in https://github.com/BeehiveInnovations/pal-mcp-server/pull/483.
  - Inspect existing discovery from F038 and the authoritative provider catalog before changing public interfaces.
  - Expose tenant-authorized executable text offerings through the official clients.
  - Include exact model identity, route eligibility, context limits, output limits, supported controls, and allowed reasoning values.
  - Keep account-visible provider observations distinct from executable tenant offerings.
  - Keep host aliases and subjective model scores in the host application.
  - Preserve one catalog authority and one documented public discovery contract.
  Deliverables:
  - SDK discovery methods, capability types, current API documentation, and a reference adapter example.
  Validation:
  - Enumerate tenant offerings through a real public interface with controlled provider connections.
  - Verify tenant isolation and exclusion of unavailable offerings.
  - Configure valid requests from discovered capabilities without a copied provider catalog.
  - Run the applicable repository checks.
  The typed `/v1/models` result includes `llm_proxy_text_offering` from the canonical catalog. Two-tenant HTTP tests cover eligible, foreign, and missing connections. Hosted discovery tests cover assigned model and operation scope and inactive grants.

- [x] [I291] (P0) Unify tenant authentication across official client operations.
  Goal: Use one header-based credential contract for text and media requests.
  Requirements:
  - Use the PAL integration evidence in https://github.com/BeehiveInnovations/pal-mcp-server/pull/483.
  - Replace text query credentials with the canonical bearer key contract already used by media and F038 interfaces.
  - Update the server, OpenAPI, official clients, CLI, examples, and affected consumers together.
  - Remove obsolete query credential handling from the changed interfaces.
  - Preserve tenant authorization and the server-owned provider credential boundary.
  - Keep tenant key creation and retrieval in F081.
  - Remove raw credentials from generated URLs, errors, traces, and access logs.
  Deliverables:
  - One current authentication contract, consumer update instructions, and public boundary tests.
  Validation:
  - Verify text and media authorization with valid, invalid, missing, and cross-tenant credentials.
  - Verify rejection of obsolete credential inputs on the changed interfaces.
  - Inspect captured request URLs and diagnostic output for test credential values.
  - Run the applicable repository checks.
  The gateway, five SDKs, CLI, examples, and generated bindings use the tenant bearer header. Native routes reject obsolete query credentials. Boundary tests cover valid, invalid, missing, and foreign tenants, duplicate headers, and URLs without tenant secrets.

- [x] [I292] (P0) Make integration guidance fit each language and host.
  Goal: Let external applications use the official clients within their existing architecture.
  Requirements:
  - Use the PAL integration evidence in https://github.com/BeehiveInnovations/pal-mcp-server/pull/483.
  - Separate shared security and validation requirements from language-specific configuration instructions.
  - Supply Go application and Python plugin examples with each host's canonical configuration surface.
  - Preserve PAL environment settings and JSON model metadata without a second YAML hierarchy.
  - Distinguish configured defaults from model and reasoning choices owned by an operation.
  - Define package installation and release selection for each supported language.
  - Align the mpr-integration skill, client guides, and repository examples with the same contract.
  - Coordinate installation instructions with I288 and Node.js documentation with F016.
  - Keep website presentation work in I218.
  Deliverables:
  - Revised integration contracts, skill instructions, and executable examples.
  Validation:
  - Run Go and Python examples through official clients against local protocol servers.
  - Verify startup validation, secret ownership, explicit routing, tenant defaults, and request budgets.
  - Verify that examples use only the host's existing configuration hierarchy.
  - Run the applicable repository and documentation checks.
  The Go example injects the official client from the application's configuration. The Python example uses the PAL provider environment and model JSON shape. Clean installed consumers verify startup, explicit and default selections, and the work-budget header. The mpr-integration skill now selects package, configuration, credential, and validation guidance by host runtime.

- [x] [I293] (P0) Clarify request recovery and retry ownership for integrations.
  Goal: Let callers recover accepted work without duplicate provider execution.
  Requirements:
  - Use the PAL integration evidence in https://github.com/BeehiveInnovations/pal-mcp-server/pull/483.
  - Inspect I229 recovery and current hosted request behavior before extending ordinary text recovery.
  - Define server work budgets, client deadlines, cancellation, request identity, and result retrieval in one contract.
  - Supply typed errors for validation, authentication, throttling, transport failure, and uncertain execution.
  - State when a caller can safely repeat a request and when it must retrieve existing work.
  - Preserve uncertainty when provider execution cannot be established.
  - Reuse F082 configuration error codes rather than creating competing error meanings.
  - Apply the same recovery semantics to all applicable official clients.
  Deliverables:
  - Current recovery documentation, typed client results and errors, and deterministic protocol fixtures.
  Validation:
  - Verify failures before dispatch and lost responses after dispatch through public interfaces.
  - Verify server restart, result retrieval, repeated request identity, and conflicting request content.
  - Prove one provider execution for recoverable repeated requests.
  - Verify the distinction between the server work budget and client transport deadline.
  - Run the applicable repository checks.
  Fifteen shared recovery scenarios verify original identities, exact HTTP exchange counts, bounded waits, confirmed retries, and cancellation. The real router reconciles a lost accepted response after one provider dispatch. Python tests verify a fixed caller deadline during an active HTTP response.

- [x] [I294] (P0) {I288,I289,I290,I291,I292,I293,F118,F119,F120} Qualify official clients through external reference integrations.
  Goal: Detect client integration failures before consumers adopt a release.
  Requirements:
  - Use the PAL integration evidence in https://github.com/BeehiveInnovations/pal-mcp-server/pull/483.
  - Maintain a small reference adapter and shared conformance fixtures for each official client.
  - Extend the I029 conformance checks instead of creating another API authority.
  - Verify installation from built packages and declared dependency ranges in clean supported environments.
  - Cover optional client absence, authentication, route selection, capabilities, result metadata, limits, and recovery.
  - Do a test of the actual client transport against local protocol servers.
  - Keep external model quality checks and production acceptance separate from deterministic integration checks.
  - Record PAL's MCP and Black dependency failures as examples of clean-install qualification requirements.
  Deliverables:
  - Reference integrations, reusable protocol fixtures, runtime matrices, and release qualification checks.
  Validation:
  - Run all applicable client examples from packaged artifacts in clean environments.
  - Verify enabled and disabled optional integrations.
  - Prove that incompatible dependencies or contract changes fail with actionable diagnostics.
  - Require the full shared fixture inventory from each of the five packaged SDKs and the separate application-boundary checks. Use the environments and coverage gate in the [SDK parity plan](../docs/implementation/sdk-parity-plan.md).
  - Run the applicable repository checks and record each tested client version.
  All five packages rebuilt under I338 passed the same 106 typed operation fixtures and 15 recovery scenarios. The [qualification record](../docs/implementation/sdk-parity-plan.md#qualification-record) lists the artifacts, runtimes, contract digest, and local reference and gateway tests.
  Combined CI with F116 and I338 passed all 16 gates with 100.0% Go statement coverage in the CI scope. All 200 frontend and 24 TAuth browser tests passed.

- [ ] [I287] (P2) {F028,F029,F030} Umbrella: deliver additional media providers after the retained-provider migration.
  Goal:
  Keep approved provider extensions separate from migration of existing capabilities.
  Execution:
  - Complete F028, F029, and F030 after their retained-provider prerequisites.
  - Hand F028 to MediaOps F022, F029 to MediaOps F023, and F030 to MediaOps F024.
  - Deliver each provider contract and official client before its product integration.
  Validation:
  - Verify each exact provider offering through the public gateway and then its MediaOps consumer.
  - Record provider acceptance and product acceptance separately.
  Scope:
  - This umbrella does not block I274 or MediaOps I092.

- [ ] [I286] (P1) Establish provider ownership for the MediaOps and TelePrompter split.
  Goal:
  Make the gateway boundary executable before provider cutovers.
  Requirements:
  - Own every media-provider API call, credential, native request, upload, resource, history, and recovery path in LLM Proxy.
  - Keep one provider catalog and reuse account connections across text and media offerings.
  - Keep product workflows, projects, assets, authorization, and media processing in the single MediaOps backend.
  - Keep the TelePrompter timeline and prompt website connected to MediaOps.
  - Keep Frame Picker, thumbnails, hover zoom, and other retained MediaOps interfaces outside LLM Proxy.
  - Keep Dictator as a private provider runtime. Keep provider metrics in LLM Proxy.
  - Map each source API method to an executable capability issue and its official client contract.
  Deliverables:
  - Current ownership documents, provider-call inventory, and capability handoff criteria for I274.
  Validation:
  - Compare the inventory with current MediaOps source and public interfaces.
  - Prove that each provider call has one destination owner and one consumer cutover issue.
  Classification:
  - Reclassified from F071. The earlier all-applications-in-MediaOps scope is historical.
  - The proposed gateway Frame Picker was removed before publication. This work preserves that boundary.

- [x] [I285] (P2) Retain browser screenshots only for failed tests.
  Goal: Remove routine screenshot storage after visual review.
  Requirements: Remove manual screenshot captures and the five obsolete tracked PNG files.
  Requirements: Configure both browser suites to retain screenshots only for failed tests in ignored output directories.
  Validation: Verify screenshot output with passing and failing browser tests. Run final CI and check tracked file contents.
  Resolution: Removed manual captures and five tracked PNG files. Both suites use `screenshot: "only-on-failure"` in separate ignored directories.
  Evidence: Temporary browser checks retained one screenshot for each deliberate failure and none for successful tests in both suites.
  Evidence: Final `make ci` passed all 14 gates, including 154 frontend tests and 7 authentication tests. Go statement coverage is 100.0%.
  Evidence: `/tmp/screenshot-i285-integrity.json` records zero screenshots after successful CI and no changes to 621 tracked paths.

- [x] [I284] (P2) Use icons for model task filters.
  Requirements: Replace task labels with icons in one row. Keep accessible names, hover descriptions, and keyboard controls.
  Validation: Check desktop and narrow browser layouts. Run final CI.
  Evidence: `/tmp/model-filters-i284-initial.log` records visible Text content where the test expects an icon.
  Resolution: Icon buttons retain accessible names and hover descriptions. The row scrolls when space is limited.
  Evidence: A focused check found a three-pixel header offset. The corrected checks pass in `/tmp/model-filters-i284-focused.log`.
  Resolution: Shared task filters use one row of icons with accessible names and keyboard controls.
  Validation: Final CI passes all 14 gates, including 151 frontend tests, seven integration browser tests, and 100.0 percent Go coverage.
  Evidence: `/tmp/model-filters-ci-final.log`. Event contracts are unchanged.


- [x] [I283] (P2) Show task icons on model cards.
  Requirements: Use the agreed task icons and descriptions on dashboard and explorer model cards.
  Requirements: Keep compact selector labels unchanged. Show descriptions on hover and keyboard focus.
  Requirements: Keep input and output directions in model details.
  Validation: Check browser rendering, accessible names, and filter behavior. Run final CI.
  Resolution: Dashboard and explorer cards use task icons with hover text and accessible descriptions. Model details retain input/output directions.
  Evidence: `/tmp/i283-initial.log` records the initial missing-icon failures. Focused browser tests pass in `/tmp/i283-focused.log`.
  Validation: The first CI run failed during temporary-directory cleanup in `TestGeminiCurrentModelsVertexAPIKeyConnection`. The isolated test passed without changes.
  Validation: Final CI passes all 14 gates, including 151 browser tests and 100.0 percent Go coverage.
  Evidence: `/tmp/i283-go-recheck.log` and `/tmp/i283-ci-final.log`. Event contracts are unchanged.

- [x] [I282] (P2) Place task selectors beside the Models title.
  Requirements: Put compact task buttons in the Models header. Align the group right and keep the title on its first row.
  Requirements: Wrap buttons within the available header space. Keep labels, hover descriptions, and filter behavior.
  Validation: Check header geometry and desktop and mobile browser renders. Run final CI.
  Resolution: Task selectors sit beside the Models title and wrap within the right side of its header.
  Validation: Header geometry, desktop, mobile, and filter browser checks pass. Final CI passes all 14 gates with 151 browser tests.
  Evidence: `/tmp/i282-initial.log` records the initial alignment failure. `/tmp/i282-ci.log` records final CI and 100.0 percent Go coverage.
  Event contracts: No event contract changed.

- [x] [I281] (P2) Make task filter buttons compact and rectangular.
  Requirements: Use short labels without visible explanations. Keep descriptions in hover text and accessible names.
  Requirements: Use small rectangular buttons with clear pressed states and wrapping at narrow widths.
  Validation: Check desktop and mobile browser renders. Keep combined selection behavior and run final CI.
  Evidence: The initial browser test found visible explanations. The first CI run found an obsolete visible-description assertion.
  Evidence: Updated label and hover-description checks pass in `/tmp/i281-corrected.log`.
  Resolution: Shared task controls use rectangular buttons with short labels, hover descriptions, and accessible names.
  Validation: Desktop and mobile browser checks pass. The refreshed local application shows the compact controls.
  Validation: Final CI passes all 14 gates, including 151 browser tests and 100.0 percent Go coverage.
  Evidence: `/tmp/i281-ci-final.log`. Event contracts are unchanged.

- [ ] [I280] Buy `untzr.ai` and migrate llm-proxy to the new domain.
  Goal: Complete the domain purchase and production migration, with `untzr.ai` as the website and `api.untzr.ai` as the API hostname.
  Requirements:
  - Confirm domain availability, purchase cost, renewal cost, and registrar account with the owner before purchase.
  - Purchase `untzr.ai` through the approved account and record domain ownership and renewal settings.
  - Configure DNS and HTTPS for `untzr.ai` and `api.untzr.ai`.
  - Publish the website at `https://untzr.ai` through GitHub Pages.
  - Route `https://api.untzr.ai` to the production llm-proxy API through the deployment gateway.
  - Update deployment resources, website API configuration, authentication origins, callback URLs, cookies, and CORS settings as applicable.
  - Update supported clients, examples, documentation, and runbooks to use the new canonical URLs.
  - Preserve tenant data, credentials, and access controls through the migration.
  - Remove obsolete domain configuration after the migration.
  - Obtain owner approval for the purchase and production activation.
  Deliverables:
  - Record the purchase, DNS configuration, deployment changes, and production acceptance evidence.
  Validation:
  - Run the applicable repository checks and browser integration tests for the domain changes.
  - Verify public DNS resolution and valid HTTPS certificates for both hostnames.
  - Verify the website, sign-in flow, and authenticated API requests through the new public URLs.
  - Verify website publication through `/.mprlab-release.json`.
  - Record repository validation and production acceptance separately.

- [x] [I279] (P2) Clarify model tasks with compact labels and input/output icons.
  Goal: Distinguish model tasks, accepted inputs, and produced outputs through a compact visual language.
  The current Image tab includes models that accept images and produce text.
  This issue refines the existing model discovery UI and the capability separation from F073.
  Its task selector replaces the tab navigation specified in F073.
  Requirements:
  - Replace the dashboard capability tabs with one compact Task selector.
  - Keep a text label in the selector and show a full task description in its menu.
  - Use these compact labels and descriptions:
    - `Text`: Generate text.
    - `Vision`: Understand images.
    - `Images`: Generate images.
    - `Editing`: Edit images.
    - `Transcribe`: Transcribe audio.
    - `Speech`: Generate speech.
    - `Video analysis`: Understand video.
    - `Video`: Generate video.
  - Determine task eligibility from the exact provider offering and supported operation.
  - Let a model appear under each task that its provider offering supports.
  - Define supported inputs and outputs for each task explicitly.
  - Keep image editing and other tasks distinct even when their input and output types match.
  - Limit available tasks to operations supported through LLM Proxy.
  - Show an input-to-output icon strip below the model name in the same position on each card.
  - Use consistent text-line, picture, waveform, and filmstrip icons for text, image, audio, and video.
  - Use an arrow to show the input-to-output direction.
  - Show only the inputs and outputs relevant to the selected task on each card.
  - Show every supported task and its respective inputs and outputs in model details.
  - Explain required and optional inputs in model details.
  - Use neutral modality icons and reserve teal for selection and connection state.
  - Give each icon an accessible name, such as `Image input` or `Text output`.
  - Show icon explanations on hover and keyboard focus, and make details available by touch.
  - Keep task meaning available through text and accessible names independently of icon shape or color.
  - Preserve the existing tenant, connection, and model default actions under the new task selector.
  - Use the same task vocabulary and icon meanings in the public model explorer.
  - Provide separate Input and Output filters in the public model explorer.
  Deliverables:
  - Produce reviewable views of the current dashboard, expanded task menu, and model details before implementation.
  - Update the shared task definitions, dashboard, model explorer, and affected capability contracts.
  - Update browser tests and the current model discovery documentation.
  Validation:
  - Verify that Kimi vision offerings appear under `Vision` with text and image inputs producing text.
  - Verify that image generation results include only offerings with an image output operation.
  - Verify generation, editing, transcription, speech, and video task mappings against supported provider offerings.
  - Verify that a multimodal card shows the selected task without implying unsupported input/output combinations.
  - Verify that model details show all supported tasks and identify required and optional inputs.
  - Verify combined Input and Output filters in the public model explorer.
  - Verify keyboard navigation, focus explanations, accessible names, touch access, and readable desktop and mobile layouts.
  - Verify tenant selection, connection assignment, and applicable model default actions through real browser flows.
  - Run the applicable repository validation after the final implementation change.
  Resolution: 2026-09-21.
  - Added shared task definitions, directional modality icons, and required/optional input details in `modelTasks.js`.
  - Replaced dashboard tabs with a compact task selector and preserved explicit model default saves.
  - Added task, Input, and Output filters to the public explorer with exact offering matching.
  - Updated dashboard and explorer browser coverage, documentation, styles, and rendered acceptance images.
  - `make ci` passed all 14 gates, including 149 frontend browser tests and 100.0% Go statement coverage.
  - All seven TAuth management browser tests passed with local services and controlled provider responses.
  - Changed prose and `git diff --check` passed.
  - Existing Governor differences remain in `AGENTS.DOCKER.md`, `PLANNING.md`, and `POLICY.md`.
  - Event contracts: The existing connection context event and public API contracts remain unchanged.


- [ ] [I278] (P1) {I277,F081,F082,F083} Verify the complete tenant API access flow.
  Goal: Provide durable tenant API access with clear configuration errors and historical connection attribution.
  Requirements:
  - Execute the work in this order: I277, F081, F082, F083, then I278 acceptance.
  - Use I277 for the tenant name and optional existing connection selector.
  - Use F081 for automatic key creation, encrypted storage, later retrieval, and key replacement.
  - Use F082 for distinct authentication and configuration errors.
  - Use F083 for saved request attribution and connection reporting.
  - Keep implementation requirements in their respective issues.
  - Close this umbrella only after its dependencies and combined acceptance pass.
  Deliverables:
  - Record the completed sequence and combined acceptance evidence in this issue.
  Validation:
  - Create a tenant with an existing connection and copy its automatically created key.
  - Close the dialog, reload, and copy the same key through the tenant API access action.
  - Repeat retrieval in a new authenticated browser session.
  - Create a tenant without a connection and verify its key is available immediately.
  - Send a generation request and verify the configuration error from F082.
  - Assign a connection and save the required model default, then repeat the request successfully.
  - Verify the actual connection in request details and usage reporting.
  - Change the tenant assignment and verify that previous request attribution remains intact.
  - Use automated browsers and real public API entry points for combined acceptance.

- [ ] [I277] (P2) Simplify the tenant creation dialog and connection selection.
  Goal: Create a tenant with an existing connection by default, with an explicit option to leave the connection blank.
  The supplied screenshot shows a `Next step` selector instead of a selector for a specific connection.
  The current form also offers `Create a new connection` and opens a separate connection form after tenant creation.
  Requirements:
  - Show the tenant name and an optional connection selector in the tenant creation dialog.
  - List the account's existing connections by name and provider.
  - Show the default connection as the initial selection when it is available.
  - Let the user select another existing connection or explicitly select no connection.
  - Assign the selected connection when the user creates the tenant.
  - If the selection is blank, create the tenant without a connection assignment.
  - If the account has no connections, permit tenant creation with a blank selection.
  - Remove the new connection option and its automatic form transition from tenant creation.
  - Keep connection creation in the separate connection management action.
  - Show the saved tenant and its actual connection assignment after creation.
  Open Decisions:
  - Define which existing connection is the default when the account has multiple connections.
  - Define the initial selection when connections exist but no default connection is available.
  Deliverables:
  - Update the tenant dialog, browser tests, and `docs/tenant-connections.md`.
  Validation:
  - Use automated browser tests with the real management API.
  - Verify the default selection, another existing connection, an explicit blank selection, and an account without connections.
  - Reload the page and verify the saved tenant assignment for each case.
  - Verify that tenant creation neither creates a connection nor opens a connection creation form.
  - Verify keyboard operation and the rendered dialog at desktop and mobile viewport sizes.

- [x] [I276] (P1) Separate hosted backend gates to complete within the job limit.
  Evidence: PR #335 run `35567984432` cancels the backend job at its ten-minute limit.
  Evidence: Admission race tests pass. The full Go suite starts after five minutes and cannot finish before cancellation.
  Goal: Start coverage independently from the other backend gates.
  Requirements: Put the other backend gates in a separate job. Preserve each local CI gate exactly once across hosted jobs.
  Requirements: Give coverage fifteen minutes for setup, compilation, and the existing ten-minute Go test limit. Keep other qualification jobs at ten minutes.
  Requirements: Require all qualification jobs to succeed before the required test check passes.
  Evidence: Run `35570475157` passes frontend and backend supporting checks. Coverage still exceeds the ten-minute job limit.
  Resolution: Go coverage starts in its own job with a fifteen-minute budget. A separate job runs the other backend gates.
  Validation: The public Make test passes. All 125 aggregate result combinations pass. Each local gate occurs exactly once across hosted jobs.
  Validation: Final local CI passes all 14 gates in 386 seconds with 100.0 percent Go coverage.
  Evidence: `/tmp/llm-proxy-i276-budget-initial.log`, `/tmp/llm-proxy-i276-budget-focused.log`, and `/tmp/llm-proxy-i276-final-ci.log` record local validation.
  Delivery: GitHub checks on PR #335 record hosted validation after the push.
  Files: `.github/workflows/test.yml`, `Makefile`, `README.md`, and the hosted CI contract tests. Public API and event contracts remain unchanged.

- [x] [I275] (P1) Make queue saturation acceptance independent of request timing.
  Evidence: PR #335 run `35556331424` fails in `TestIntegrationHighLoadQueue` under the race detector.
  Evidence: `high_load_queue_test.go:116` reports `queue-full response was not observed`. The frontend job passes.
  Cause: A 25 ms request deadline can expire before admission. Concurrent request launch does not prove queue occupancy.
  Evidence: The queued request returns HTTP 499 after 25 ms. The active request then reaches its one-second timeout.
  Requirements: Wait for active and queued admission before the excess request. Preserve real HTTP requests and the production scheduler.
  Requirements: Remove saturation-specific request deadlines. Keep bounded assertion waits and release blocked requests during failure cleanup.
  Validation: Verify one HTTP 503, two successful admitted requests, and repeated race execution with different processor counts.
  Validation: Run final local CI. Report GitHub validation separately for the updated PR commit.
  Resolution: The test waits for active and queued admission, verifies one HTTP 503, and releases both successful requests.
  Resolution: Failure cleanup releases blocked requests. The race target accepts optional stress-test arguments.
  Validation: All 60 race runs pass with one, two, and four processors. Final local CI passes all 14 gates.
  Validation: Go coverage remains 100.0 percent. All 148 frontend tests and seven service-backed browser tests pass.
  Evidence: `/tmp/llm-proxy-pr335-queue-stress.log` and `/tmp/llm-proxy-pr335-i275-ci.log` record the local checks.
  Delivery: Commit `47d24baa` is on PR #335. Its hosted race tests pass in run `35567984432`. I276 addresses the later job cancellation.
  Files: `tests/integration/high_load_queue_test.go`, `Makefile`. Public API and event contracts remain unchanged.

- [x] [I273] (P1) Show all catalog families before route filters are selected.
  Goal: Let visitors discover text and media models from the same initial view.
  Evidence: The route explorer selects Text and Proprietary at first load. Media families remain hidden.
  Requirements: Select all capabilities and both weight access types at first load.
  Requirements: Derive every family, exact model, and provider offering from the validated catalog.
  Requirements: Keep explicit capability filters and show distinct image generation and image input labels.
  Validation: Verify initial visibility, filter changes, media route selection, and the page without JavaScript through browser tests.
  Resolution: The initial view selects all capabilities and both weight access types. Explicit filters remain available.
  Validation: Final `make ci` passed all 14 gates, including 135 frontend tests and seven local TAuth browser tests.
  Files: `scripts/render_public_site.mjs`, `site/assets/llm-proxy/js/constants.js`, `site/assets/llm-proxy/js/ui/routingTree.js`, browser tests, and `README.md`.
  Event contracts: No changes.

- [ ] [I274] (P1) {I286,F072,F042,F043,F040,F025,F026,F027,I244} Umbrella: migrate all retained media-provider APIs.
  Goal:
  Deliver every retained media-provider capability through the gateway and official clients.
  Source:
  - docs/media-provider-completeness.md records the nine-provider inventory.
  - docs/mediaops-model-access-boundary.md records ownership and cross-repository execution order.
  Execution:
  - Complete I286 before provider cutovers.
  - Reuse completed F022, I046, I216, F024, F039, and F041 foundations. Verify their current contract before reuse.
  - Complete F072 and F042 for Dictator, then F043 and F040 for staging and Vertex images.
  - Complete F025, F026, and F027 sequentially for video, ElevenLabs, and avatar or account operations.
  - Hand each accepted capability to its named MediaOps cutover issue without waiting for this umbrella to close.
  - After MediaOps I088 supplies its final receipt, complete I244.
  Requirements:
  - Include OpenAI, Vertex, FAL, Runway, xAI, ElevenLabs, HeyGen, Kling, and Dictator.
  - Include every retained model, public provider method, supported control, and recovery path.
  - Include discovery, voices, account resources, histories, dictionaries, uploads, quotas, and mutations.
  - Keep configs/providers.yml as the single provider and model inventory.
  - Reuse one provider identity and account connection across its capability branches.
  - Deliver public API, official clients, provider protocol tests, and documentation in each capability issue.
  - Preserve MediaOps application data and processing. Keep TelePrompter connected to the MediaOps API.
  Validation:
  - Prove public provider contracts, tenant isolation, capacity, recovery, cancellation, and artifact integrity.
  - Record each source capability as accepted or still open. Close only after every retained capability has evidence.
  - Use the MediaOps I088 receipt for source retirement and I244 for import-tool removal.
  Delivery:
  - Record source validation, client publication, runtime activation, and paid acceptance separately.
  - Additional providers under I287 and local inference planning under P008 do not block this migration.

- [x] [I272] (P1) Run Python and Go CI checks at the same time.
  Goal:
  Complete the full current validation suite within the 350-second command limit.
  Resolution (2026-09-19):
  - Python client, Go integration, and admission race checks now run at the same time.
  - Runner integration tests verify child failures, temporary file retention, and completion evidence.
  - Final `make ci` passed all 14 gates in 334 seconds, with 100.0% Go statement coverage.
  Evidence:
  - F039 validation reached the authentication browser suite before the command terminated at 350 seconds.
  - Go coverage, 60 Python checks, and 129 browser tests passed before termination.
  Requirements:
  - Run Python client checks at the same time as Go integration and admission race checks.
  - Preserve all gates, failure statuses, output, temporary file removal, and completion receipts.
  - Wait for each child before removal of temporary files or completion.
  Validation:
  - Add a failing runner test for checks that start at the same time.
  - Verify that child failures prevent a success receipt.
  - Run `make test-ci-runner` and final `make ci`.

- [x] [I270] (P2) Auto-refresh dashboard summaries and show the tenant label.
  Goal: Keep dashboard summaries current without a manual refresh control.
  Requirements:
  - Show `Tenant` beside the usage scope selector on desktop and mobile.
  - Refresh the active usage or administrator summary every 30 seconds while authenticated.
  - Remove the manual `Refresh` control.
  - Preserve the selected tenant and interval during automatic refresh.
  Deliverables: Shared management markup, styling, refresh lifecycle, and browser coverage.
  Validation: Run the focused management browser tests, frontend lint, and final `make ci`.
  Progress: B228 repairs the compiler failure. The refresh test now resets its response fixture for each viewport.
  The header test checks geometry with a visible error notice. Both focused browser tests and final CI now pass.
  Resolution: Desktop and mobile browser tests verify the tenant label and automatic refresh. Final CI passes all 14 gates.

- [x] [I269] (P2) Isolate temporary Python repositories from retained uv Git caches.
  Observed: Three selected-version installation tests returned `0.0.post1.dev2` versions during I268 validation.
  The cached `v1.5.0` tag pointed to commit `be24384`. The temporary source repository had that tag on commit `ef298f1`.
  Git could not describe the installed commit from the cached tags. All five package tests passed on an unchanged rerun.
  Goal: Give each temporary source repository an independent cache identity.
  Deliverables: `tests/python_package_contract_test.py`.
  Validation: Reproduce installation with retained Git cache data. Run `make python-package-install-test` and final `make ci`.
  Evidence: `/tmp/llm-proxy-i268-ci.log` and `/tmp/llm-proxy-i268-package-recheck.log`.
  Progress: The media migration CI run reproduced all three selected-release failures in `/tmp/i046-ci-second.log`.
  Each temporary source repository now has a unique Git URL. The retained uv cache remains available.
  Resolution: All five package installation tests pass with the retained cache. Final `make ci` passes all 14 gates.

- [!] [I271] (P0) Remove completed migration paths and initialize only the current schema.
  Goal:
  Remove obsolete database migrations, predecessor records, and migration-only provider rules after their data transfer is completed.
  Keep one current schema for normal application startup and all new databases.
  The user requested P0 removal on 2026-09-13 after the F064 investigation found a Singapore-only migration rule.
  Evidence:
  - `internal/proxy/management_store.go` contains `managedProviderBaseURL` and `dashScopeWorkspaceHostSuffix` with a Singapore-only URL rule.
  - `managedProviderSettingsFromRecordsForSchema` calls this validator for predecessor provider-key records.
  - Current account connections use catalog field validation in `internal/proxy/account_connections_store.go`.
  - The current `managedAccountConnectionsSchemaVersion` is 17.
  - `initializeManagedTenantSchema` calls `initializeManagedTenantSchemaRecords` and `migrateAccountConnections` for versions below 17.
  - A fresh database enters that branch, creates intermediate tables, records version 16, and then enters the account-connection migration.
  - The predecessor initializer also retains a version switch and provider retirement migrations for older databases.
  - These paths remain reachable in source. Their presence alone does not prove that retained production databases still require them.
  - F063 records development completion. It does not establish migration completion for every retained database.
  Requirements:
  - Trace production callers for each predecessor initializer, migration, record type, validator, constant, and catalog migration entry.
  - Separate fresh-database dependencies from data transfers that remain necessary for a retained database.
  - Record each retained database's actual shape and remaining predecessor records before removal of its required transfer path.
  - Treat historical version records as inventory evidence only for the predecessor transfer.
  - Use a versionless current schema. Extend its declared shape when the product adds fields or tables.
  - Validate current tables and records instead of a schema number.
  - Use authorized read-only evidence or an existing operator receipt for that inventory.
  - If a transfer remains necessary, specify its exact input, owner, completion receipt, and bounded execution procedure.
  - Complete each necessary one-off transfer before removal of its bridge.
  - Create fresh databases directly in the current schema without intermediate tables or historical migration execution.
  - Make current-schema restart validate and use the existing records without replay of completed transfers.
  - Reject obsolete persisted shapes at the database boundary after removal of their transfer paths.
  - Remove completed migration functions and their exclusive callers, record types, constants, fixtures, and configuration.
  - Remove the Singapore-only migration validator when its last required caller is removed.
  - Keep current provider URL validation in the canonical provider catalog.
  - Preserve current account connections, tenant assignments, encrypted credentials, access keys, defaults, prompts, timestamps, and usage history.
  - Preserve historical usage identities that the current product still requires.
  - Remove historical model-migration declarations only after analysis of their remaining runtime consumers.
  - Replace migration-only test expectations with public acceptance of fresh startup, current restart, and obsolete-schema rejection.
  - Update the current schema and operator documentation in `README.md` and `docs/tenant-connections.md`.
  - Keep I244 responsible for the separate MediaOps import bridge.
  Deliverables:
  - Record the removed migration paths and the evidence that permits each removal.
  - Record each temporarily required transfer with its exact remaining prerequisite and removal condition.
  - Implement direct current-schema initialization and remove completed predecessor code.
  - Update the affected tests, catalog declarations, and current documentation.
  Validation:
  - Add public integration scenarios for fresh database creation and restart with current account and tenant data.
  - Confirm fresh startup creates only current tables without a migration-version table.
  - Confirm restart preserves credentials, ownership, assignments, defaults, and usage through public APIs.
  - Confirm obsolete or unsupported schemas fail with a contextual error before data changes.
  - Confirm transactional failure preserves the original database during any remaining authorized one-off transfer.
  - Search production code and tests for removed symbols and obsolete record shapes.
  - Run `make test-account-connections` and the applicable `make test-management-contracts` scenarios.
  - Run `make ci` after the last application change under the repository validation policy.
  - Report code removal, repository validation, data-transfer completion, and production acceptance as separate results.
  Progress 2026-09-13:
  - The user selected a versionless schema during implementation.
  - Empty databases now enter direct current-schema creation.
  - Current account-connection databases enter record validation without a version query or historical transfer.
  - Current-schema acceptance rejects predecessor credential and temporary transfer tables without removal of their data.
  - Public regression coverage checks startup, restart, schema creation failure, and retained data after rejection.
  - The production inventory found one account, three tenants, ten credential-field records, ten profiles, and 4,684 usage records.
  - The production database still uses predecessor tenant connections. Its last historical version record is 16.
  - The ignored local database has one unclaimed static owner, two provider-key records, and one usage record.
  - The local Compose volume already has current account connections for two tenants.
  - Removed the historical fresh-initialization branch and its create-and-drop expectation.
  - Remaining transfer tests now create explicit predecessor fixtures.
  - Read-only inventory and the remaining transfer procedure are in [the schema transition record](../docs/managed-schema-transition.md).
  Validation 2026-09-13:
  - The initial fresh-start regression returned `schema versions=[16 17], want only [17]` before the versionless decision.
  - The versionless regression then rejected the unwanted migration-version table.
  - The initial unrecognized-database regression returned `startup error=<nil>`.
  - Initial CI found three obsolete fixture expectations for version creation, predecessor-table deletion, and numeric current-schema rejection.
  - The corrected Go suite passed its assertions but reported two uncovered predecessor failure paths.
  - Public startup tests now verify rollback after predecessor-query and post-transfer validation failures.
  - Final `make ci` passed all 13 gates in 302 seconds with 100.0 percent Go statement coverage.
  - Evidence: `/tmp/llm-proxy-i261-ci-final.log`.
  - Scoped prose checks, issue-ID checks, and `git diff --check` passed.
  - Governor reported existing managed-content differences in `.mprlab/POLICY.md` and `.mprlab/AGENTS.DOCKER.md`.
  - No production transfer, deployment, or retained-data deletion occurred. Public HTTP and event contracts remain unchanged.
  Changed files:
  - `internal/proxy/management_store.go` and `internal/proxy/account_connections_store.go`.
  - `internal/proxy/account_connections_schema_test.go` and `internal/proxy/account_connections_test.go`.
  - `internal/proxy/account_connections_migration_internal_test.go` and `internal/proxy/account_connections_migration_failures_internal_test.go`.
  - `internal/proxy/management_gorm_internal_test.go`, `internal/proxy/management_provider_connections_migration_internal_test.go`, and `internal/proxy/management_tenants_internal_test.go`.
  - `README.md`, `docs/tenant-connections.md`, `docs/managed-schema-transition.md`, and `.mprlab/TERMINOLOGY.md`.
  Blocked: Complete the production connection transfer and decide ownership or disposal of the local predecessor database before bridge removal.

- [!] [I260] (P1) Prepare the current shared UI migration.
  Goal:
  Use the current shared authentication config, footer menu, and protected request transport throughout the browser frontend.
  Requirements:
  - Convert the API producer and static config to `auth.providers` with explicit session paths.
  - Preserve environment-owned Google identifiers and supported origins.
  - Keep every shared asset URL on literal `@latest`.
  - Convert the shared footer generator and its generated pages together.
  - Use shared session recovery for protected management requests.
  - Preserve authorization before domain mutations.
  - Qualify the same final shared candidate as the other mpr-ui I009 consumers.
  Deliverables:
  - Update producers, consumers, tests, generated pages, and current API documentation together.
  - Record candidate digests, CI results, public observations, and publication dependencies.
  Validation:
  - Verify actual YAML through HTTP and the static config entry point.
  - Verify login, restoration, read recovery, mutation recovery, logout, and footer use through the real application.
  - Use controlled external provider responses for local qualification.
  - Preserve repository coverage requirements.
  - Keep user-owned publication and real Google acceptance as separate gates.

  Progress:
  - Both real HTTP cases failed against the flat producers before the source changes.
  - The API and static config now pass the nested provider-map regression.
  - The logs are `/tmp/llm-proxy-i260-config-red.log` and `/tmp/llm-proxy-i260-config-green.log`.
  - Both producers, protected transport, and all 52 generated footers now use the current shared contract.
  - The browser checks use verified candidate `768f25936497c5aabd426197d21c2100b6e5d9a1`.
  - Final native CI passed all 12 gates with 100 percent Go coverage, 114 browser tests, and six TAuth/MCP scenarios.
  - The final log is `/tmp/llm-proxy-i260-ci-final3.log`.
  - The migration record contains asset digests, public observations, and activation instructions.
  Blocked: Complete central mpr-ui I009 final-candidate qualification, coordinated publication, cache convergence, and real Google acceptance.

- [x] [I259] (P2) Use one Responses codec with explicit protocol variations.
  Goal:
  Reduce repeated request construction and result parsing across OpenAI, xAI, and DashScope Responses routes.
  This refactor follows the catalog and transport improvements. It is not a prerequisite for F022.
  Requirements:
  - Compare the current Responses implementations against provider documentation and I256 characterization evidence.
  - Extract equal request, output, tool, error, and usage behavior into a shared Responses codec.
  - Represent each required difference as a closed protocol variation with one documented meaning.
  - Keep OpenAI background execution and its resource lifecycle.
  - Keep synchronous xAI and DashScope requests with explicit `store:false` and omission of `background`.
  - Keep image detail fields, caller tools, structured output support, reasoning controls, and native usage interpretation by route.
  - Keep xAI output-limit reason checks and DashScope terminal incomplete behavior.
  - Keep unsupported output rejection and provider-private reasoning protection explicit.
  - Remove replaced implementations, duplicate schema facts, and obsolete registrations after equivalent behavior passes.
  - Keep current provider identifiers and tenant records unchanged.
  - Update I038 and I041 implementation descriptions to reference the shared codec and their required protocol variations.
  - Keep their separate live acceptance requirements and recorded evidence.
  Deliverables:
  - A shared Responses implementation, typed variations, catalog registrations, and current provider documentation.
  Validation:
  - Run I256 and existing provider HTTP tests before refactoring.
  - Compare requests, results, errors, continuation, polling, and usage for every affected active offering.
  - Exercise each supported variation through the same shared public test suite.
  - Prove that another provider with an existing variation needs only catalog data and connection values.
  - Run focused Responses tests and applicable repository checks. Record live-provider acceptance separately.

  Resolution:
  - Added one shared Responses codec with closed OpenAI, xAI, and DashScope protocol variations.
  - Removed the duplicate synchronous clients and router adapters.
  - Kept OpenAI polling, response synthesis, text extraction, and pending function arguments.
  - Kept provider-specific fields, error rules, output-limit decisions, and native usage totals.
  - Extended shared catalog fixtures with storage, private reasoning, usage, and continuation assertions.
  - Proved xAI rejection and DashScope continuation through second-provider definitions.
  - Updated the catalog reference, provider guides, terminology, I038, and I041.
  - Baseline and final protocol, xAI, and DashScope targets passed.
  - Final `make ci` passed all 15 gates with 100.0 percent Go statement coverage.
  - All 172 frontend tests and 13 authentication browser tests passed in local Chromium.
  - B310 corrected a separate browser fixture race found during CI.
  - Initial CI reported a removed indexed source path and missing shared-cache import artifacts.
  - Indexed the replacement paths and used an isolated Go cache for final validation.
  - Independent architecture review approved the source, tests, and documentation.
  - Public API and event contracts did not change. Live-provider qualification remains separate.

- [ ] [I255] (P1) Distinguish Gemini model-operation failures from rejected credentials.
  Goal:
  Improve the existing connection verification error classification.
  Requirements:
  - Preserve bounded upstream error details at the Gemini verification boundary.
  - Distinguish explicit credential rejection from an unsupported model operation.
  - Keep provider secrets and raw provider responses out of public errors and logs.
  - Preserve the current atomic connection-save contract after failed verification.
  - Use explicit error classification without another provider or operation attempt.
  Evidence:
  P012 captured HTTP 400 when Flash 3.8 rejected a background interaction with the required API revision.
  The verification code currently discards error bodies and maps all upstream HTTP 400 responses to `provider_key_rejected`.
  The original uninstrumented HTTP 422 has no captured upstream response. Its exact cause remains unproven.
  Deliverables:
  Bounded error classification, public integration tests, and current error documentation.
  Validation:
  Prove the different outcomes for invalid credentials and unsupported operations through public management HTTP requests.
  Prove that both failures preserve the previous connection and its settings.

- [ ] [I244] (P1) {F025,F026,F027,F040,F042,F043,I088@MediaOps} Remove the completed MediaOps operation-import bridge.
  Current execution contract:
  - Require the final MediaOps I088 receipt, including accepted zero-count provider families.
  - Keep I274 and MediaOps I092 after this cleanup. They must not be prerequisites for the receipt.
  - Preserve application project and asset records in MediaOps.
  Goal:
  Leave only the canonical model-operation contract after migration of every
  selected MediaOps provider record.
  Cross-repository prerequisite:
  - MediaOps I088 must produce the operator-held final per-tenant migration
    receipt and prove that every eligible legacy record is migrated or
    explicitly terminal and locally complete.
  Requirements:
  - Reconcile the MediaOps receipt with gateway operation IDs, source-record
    digests, provider families, terminal classifications, and rejection counts.
  - Remove the operator-only import command, manifest schemas, provider-family
    import registrations, migration-only configuration, and bridge docs.
  - Keep imported rows only in the current canonical operation schema; remove
    legacy discriminators and source-record shapes after receipt verification.
  - Prove the public service exposes no import endpoint and every new operation
    enters through idempotent operation creation.
  Validation:
  - Run static contract checks and public black-box tests proving no migration
    entrypoint or legacy record shape remains and migrated operations retain
    status, tenant isolation, recovery, and artifact behavior.
  - Start with the required failing integration test. Complete validation under the current repository policy.
  Classification: Reclassified from M021. Implementation remains open.
  Inventory rule:
  - Accept an explicit zero-count receipt for a family with no recoverable source records.
  - Remove only import tooling actually introduced by the selected capability migrations.

- [ ] [I241] (P1) Show provider requests over time on each provider card.
  Goal:
  Each provider card shows request activity across the selected Usage time
  span. The current `Request volume` meter compares one provider total with
  the largest provider total. It does not show when the requests occurred.
  The replacement is a miniature `Requests over time` chart.
  Requirements:
  - Use the current Usage tenant scope and interval for each provider chart.
  - Update each chart from the accepted Usage summary response.
  - Do not make a separate browser request for a provider chart.
  - Keep account-wide aggregation in one database operation.
  - Use the same captured server time for summary and provider buckets.
  - Extend authenticated Usage provider entries with required
    `request_buckets` data.
  - Define each request bucket with one RFC 3339 `start` and one nonnegative
    integer `requests` value.
  - Align each provider request bucket with the corresponding top-level Usage
    bucket.
  - Include one provider request bucket for each top-level bucket.
  - Preserve each zero-valued provider request bucket.
  - Keep provider aggregate totals in the existing `data` object.
  - Define a separate OpenAPI provider-series schema for authenticated Usage
    summaries.
  - Keep the aggregate administrator Usage response unchanged.
  - Validate the new response data once in the browser backend adapter.
  - Reject missing, repeated, unordered, or misaligned provider bucket data.
  - Reject a provider request sum that differs from its aggregate request
    total.
  - Build provider bucket data during the existing usage-record aggregation
    pass.
  - Do not add a presentation-specific endpoint or persisted chart data.
  - Remove the comparison with the provider that has the largest total.
  - Remove the old percentage, track, fill, copy, markup, and CSS contract.
  - Label the replacement chart `Requests over time`.
  - Show the active interval label in the chart header.
  - Use the accepted summary bucket order without interpolation or smoothing.
  - Use a compact semantic SVG line chart with a restrained area fill.
  - Keep the SVG plot within the current `2.25rem` graph height.
  - Use current chart, surface, and border tokens in each theme.
  - Do not use color as the only activity indicator.
  - Use a provider-local Y scale that starts at zero.
  - Keep a zero series on the baseline without a false nonzero range.
  - Build a zero series from the top-level buckets for a catalog provider with
    no provider aggregate.
  - Show the existing unavailable state when the Usage summary is unavailable.
  - Show an empty time-span state when an all-time summary has no buckets.
  - Do not show visible axes or tick labels in the miniature chart.
  - Keep the exact request total in the existing provider activity row.
  - Give each chart an accessible provider, scope, interval, and metric name.
  - Make each exact UTC bucket start and request count available to assistive
    technology.
  - Do not require pointer hover to get an exact bucket value.
  - Reuse the canonical UTC bucket-label function.
  - Keep all chart copy in the centralized frontend copy contract.
  - Replace a chart only after the selected scope and interval response wins
    the current request identity check.
  - Preserve the selected Usage tenant during an interval change.
  - Preserve the selected interval during a Usage tenant change.
  - Keep each provider card size and the responsive provider grid unchanged.
  - Keep the miniature chart inside the card at every supported viewport.
  - Preserve the provider settings, card flip, and catalog membership
    contracts.
  - Update the OpenAPI contract and the managed usage implementation document.
  - Update generated public usage content through its owning generator when
    that content describes provider cards.
  - Do not add a compatibility response, optional legacy shape, or UI fallback.
  Deliverables:
  - Add typed provider request buckets to authenticated Usage summaries.
  - Add one shared miniature time-series presentation transform.
  - Replace the provider request meter with the compact semantic SVG chart.
  - Remove all obsolete request-meter code and styles.
  - Add public API, real-store, and browser regression coverage.
  - Update current contract documents and applicable generated resources.
  Validation:
  - Prove that `1d` uses the same 24 starts in top-level and provider series.
  - Prove that other intervals align top-level and provider daily starts.
  - Prove that account and tenant scopes return their exact provider values.
  - Prove that each provider series sum equals its aggregate request total.
  - Prove that zero, flat, and single-spike series produce valid SVG geometry.
  - Prove that a provider without usage shows an exact zero series.
  - Prove that an empty all-time result does not show false activity.
  - Prove that a scope change updates every provider chart without page reload.
  - Prove that an interval change updates every provider chart without an
    additional HTTP request.
  - Prove that a stale response cannot replace the current provider charts.
  - Prove that the UI contains `Requests over time` and no `Request volume`.
  - Prove that assistive technology can read each exact bucket value.
  - Prove that provider cards do not overflow desktop or narrow viewports.
  - Prove that the administrator Usage response retains its current schema.
  - Validate the updated OpenAPI document against real HTTP responses.
  - Run `make ci` after the last application change.
- [x] [I234] (P1) Restore Gemini 3.1 Pro Preview after live acceptance.
  Goal:
  Restore the exact upstream route only after its current Google contract
  passes.
  Evidence:
  - Google publishes `gemini-3.1-pro-preview` as the only Gemini 3.1 Pro API
    model. Google does not publish a stable `gemini-3.1-pro` model ID.
  - I232 removed the preview route after two provider verification requests
    returned HTTP 429.
  Requirements:
  - Do a test of the omitted, `low`, `medium`, and `high` thinking levels.
  - Prove background completion, active retrieval, cancellation, and deletion.
  - Restore only the exact `gemini-3.1-pro-preview` model ID after all live
    checks pass.
  - Do not add a `gemini-3.1-pro` alias or change the Gemini default model.
  - Keep the completed schema-version-11 migration unchanged.
  - Restore the exact catalog offering, public capabilities and current documentation. I375 derives tests and selectors from configuration.
  Validation:
  - Run the exact paid candidate acceptance before source changes.
  - Run `make ci` after the last application change.
  Earlier result. The omitted-thinking acceptance request returned HTTP 429. The test
  stopped before the other thinking levels and background lifecycle. The
  provider catalog remains unchanged.
  Progress (2026-09-05):
  The standard candidate harness now accepts `gemini-3.1-pro-preview` as an explicit model selection.
  A new CLI case first failed with `unsupported Gemini candidate model: gemini-3.1-pro-preview`.
  The corrected harness passed the local omitted, `low`, `medium`, `high`, completion, active retrieval, cancellation, and deletion matrix.
  The paid check used `configs/.env` through the standard credential loader.
  The first omitted-effort request again returned HTTP 429. The remaining live checks did not run.
  The route remains absent, and the default and schema-version-11 migration remain unchanged.
  Evidence: `/tmp/llm-proxy-i234-candidate-green.log` and `/tmp/llm-proxy-i234-live-current.log`.
  Final CI passed all 12 gates, 97 browser tests, and 100.0% Go statement coverage in 235 seconds.
  Evidence: `/tmp/llm-proxy-i234-ci.log`. The harness and documentation changes introduce no event contract.
  Root cause diagnosis (2026-09-06, I251):
  The provider reports zero free-tier input-token quota and zero free-tier request quota for the `gemini-3.1-pro` quota group.
  The requested exact API model remains `gemini-3.1-pro-preview`.
  The process has no Gemini key. The repository's two populated environment inputs contain one distinct key.
  The original project required nonzero quota. Evidence is in `/tmp/llm-proxy-i234-diagnosis.log`.
  M031R verified the exact Developer API ID on December 14, 2026. All four effort cases, active retrieval, completion, cancellation, deletion, ordered images, schema output and structured audio passed. The catalog restores this offering and its two price tiers. Version 11, earlier saved transfers and the default stay unchanged. [Acceptance](../docs/gemini-current-models.md#gemini-31-pro-preview) and restart tests passed. All 16 CI gates passed with 100.0% Go statement coverage.

- [!] [I228] (P1) Add current MiniMax text model offerings.
  Goal:
  Give managed tenants access to the current MiniMax M2 text models through
  the existing direct MiniMax provider connection.
  Evidence:
  - The current catalog contains only exact model `minimax-m2.7`.
  - MiniMax documents these OpenAI-compatible model identifiers:
    `MiniMax-M2.7`, `MiniMax-M2.7-highspeed`, `MiniMax-M2.5`,
    `MiniMax-M2.5-highspeed`, `MiniMax-M2.1`, `MiniMax-M2.1-highspeed`, and
    `MiniMax-M2`:
    https://platform.minimax.io/docs/api-reference/text-openai-api
  - MiniMax documents `https://api.minimax.io/v1/chat/completions` as the
    OpenAI-compatible text endpoint:
    https://platform.minimax.io/docs/api-reference/text-chat-openai
  - The current Chat Completions reference gives M2 models a 204,800-token
    completion maximum. The PAYG page publishes standard rates for all seven:
    https://platform.minimax.io/docs/guides/pricing-paygo
  Requirements:
  - Keep `minimax-m2.7` as the MiniMax default text model.
  - Add canonical exact models for the six other documented identifiers.
  - Keep each canonical identifier lowercase and provider independent.
  - Store each exact MiniMax identifier in its provider offering.
  - Use `openai_chat_completions` and `synchronous_completion` for each route.
  - Map the public `max_tokens` value to `max_completion_tokens`.
  - Apply the documented 204,800-token limit to each compatible route.
  - Record one current price for each new text offering.
  - Record the official price source and verification date.
  - Preserve existing tenant defaults and saved `minimax-m2.7` selections.
  - Expose each new model through management profiles and routing selectors.
  - Expose each new model through public capabilities and the route explorer.
  - Derive live-test discovery from the provider catalog.
  - Update constants, configuration, examples, documentation, and fixtures.
  Deliverables:
  - Add six exact MiniMax models and six direct provider offerings.
  - Add complete capability, limit, and price records for each offering.
  - Add management, public catalog, browser, and live-test coverage.
  Validation:
  - Prove each exact model selects the documented upstream identifier.
  - Prove each route sends `max_completion_tokens` when the caller supplies a limit.
  - Prove each route rejects a value above 204,800 before provider dispatch.
  - Prove existing `minimax-m2.7` defaults remain unchanged.
  - Prove each model appears once in every generated model surface.
  - Run one paid key verification and text request with a selected new model.
  - Keep credentials, prompts, and response bodies out of test output.
  - Run `make ci` after the last application change.
  Blocked: A MiniMax credential and paid-call authorization are not available
  in this workspace. The operator must supply `MINIMAX_API_KEY` and authorize
  the 14 paid live calls for seven key checks and seven text requests.
- [!] [I227] (P1) Add Kimi reasoning and image route capabilities.
  Goal:
  Expose verified Kimi reasoning and image capabilities through the current
  Moonshot provider and canonical message contract.
  Evidence:
  - The current Kimi offerings declare text generation only.
  - Kimi documents image input for Kimi K3, K2.7 Code, and K2.6:
    https://platform.kimi.ai/docs/overview
  - Kimi K3 accepts exact `reasoning_effort` values `low`, `high`, and `max`.
  - Kimi K2.6 uses a separate binary `thinking` object:
    https://platform.kimi.ai/docs/api/models-overview
  Requirements:
  - Add a Moonshot K3 reasoning adapter for the public `reasoning_effort` field.
  - Accept only `low`, `high`, and `max` on the K3 route.
  - Send each explicit value unchanged in the top-level provider field.
  - Omit the provider field when the public value is absent.
  - Keep K2.6 binary thinking under its documented provider default.
  - Add image input to K3, K2.7 Code, K2.7 Code Highspeed, and K2.6.
  - Serialize ordered canonical images as documented Chat Completions content blocks.
  - Preserve image bytes, MIME type, and order.
  - Record each verified image limit with its source and verification date.
  - Use `unknown` for an official limit that the provider does not publish.
  - Return only visible answer text through the canonical response.
  - Keep provider reasoning content out of responses, logs, and usage records.
  - Publish route-specific reasoning and image capabilities through public data.
  - Render the capabilities in management and public browser surfaces.
  - Extend the paid provider image matrix with Moonshot.
  - Keep video input in a separate typed attachment issue.
  - Update OpenAPI, official clients, configuration, documentation, and fixtures.
  Deliverables:
  - Add one exact K3 reasoning adapter and four Kimi image routes.
  - Add provider serialization, route validation, limits, and safe output handling.
  - Add management, public catalog, client, browser, and paid-harness coverage.
  Validation:
  - Prove each K3 reasoning value reaches the exact provider field.
  - Prove an omitted value leaves the provider field absent.
  - Prove unsupported values fail before provider dispatch.
  - Prove each image route preserves exact ordered image data.
  - Prove unsupported MIME types and provider limits fail before dispatch.
  - Prove public capability data matches the implemented routes.
  - Run one paid image request through each enabled Moonshot image model.
  - Keep credentials, image data, and response bodies out of test output.
  - Run `make ci` after the last application change.
  Blocked: A Moonshot credential and paid-call authorization are not available
  in this workspace. The operator must supply `MOONSHOT_API_KEY` and authorize
  the eight paid live calls for four key checks and four image requests.
- [!] [I226] (P1) {I038} Add current Qwen text models to DashScope.
  Goal:
  Let managed tenants select current Qwen flagship and cost-efficient models
  through their existing Alibaba Model Studio workspace connection.
  Evidence:
  - The original DashScope catalog contained only exact model `qwen-plus`.
  - Alibaba lists `qwen3.7-max`, `qwen3.7-plus`, and `qwen3.6-flash` as current
    recommended text models:
    https://www.alibabacloud.com/help/en/model-studio/text-generation-model
  - Alibaba lists the three models for the Singapore deployment scope:
    https://www.alibabacloud.com/help/en/model-studio/models
  - Alibaba documents workspace-specific Singapore endpoints for production:
    https://www.alibabacloud.com/help/en/model-studio/base-url
  Requirements:
  - Add exact models `qwen3.7-max`, `qwen3.7-plus`, and `qwen3.6-flash`.
  - Keep `qwen-plus` as the DashScope default text model.
  - Preserve existing saved `qwen-plus` settings and tenant defaults.
  - Use each tenant's saved Singapore workspace URL and matching API key.
  - Verify each exact model in the Singapore deployment scope before registration.
  - Select each route protocol from Alibaba's current documented contract.
  - Use I038's synchronous Responses adapter when a model requires Responses.
  - Keep each route on `synchronous_completion` unless Alibaba documents another lifecycle.
  - Record each verified context limit, output limit, and request control.
  - Record one current price for each new text offering.
  - Record each official source and verification date.
  - Keep this issue on text input and text output.
  - Expose each model through key verification and provider settings.
  - Expose each model through public capabilities and the route explorer.
  - Derive live-test discovery from the provider catalog.
  - Update constants, configuration, documentation, examples, and fixtures.
  Deliverables:
  - Add three exact Qwen models and three direct DashScope offerings.
  - Add protocol, lifecycle, control, limit, and price records.
  - Add management, public catalog, browser, and live-test coverage.
  Validation:
  - Prove each model uses the tenant's exact workspace URL.
  - Prove each route sends the documented request and parses the documented response.
  - Prove each configured limit fails at the public boundary.
  - Prove existing `qwen-plus` selections remain valid and unchanged.
  - Prove each new model appears once in every generated model surface.
  - Run one paid verification and text request for each new model.
  - Keep credentials, prompts, and response bodies out of test output.
  - Run `make ci` after the last application change.
  Review on 2026-11-13:
  - All four text offerings now exist in the catalog and use the synchronous Responses transport.
  - `make test-dashscope-responses` passes through the public proxy interfaces.
  - The live harness rejects absent `DASHSCOPE_API_KEY` and `DASHSCOPE_BASE_URL` before dispatch.
  - The local source check covered the process, `configs/.env`, and `configs/.env.local`.
  - F093 adds the separate lower-cost Flash candidate. F064 adds regional inventory and access.
  Access update on 2026-11-13:
  - The user approved a scoped Singapore key and saved workspace URL in the private `configs/.env` file.
  - The key permits `qwen-plus`, `qwen3.7-flash`, and `qwen3.8-flash`.
  - Account connection verification and the Qwen 3.8 Flash text smoke returned HTTP 200 through the disposable proxy.
  Blocked: The complete I226 matrix needs grants for `qwen3.7-max`, `qwen3.7-plus`, and `qwen3.6-flash`, plus their live acceptance.
- [!] [I225] (P1) Move GLM routes to the international Z.AI API.
  Goal:
  Use one canonical `zai` provider for international Z.AI text and dictation
  routes. Accept API keys from the international Z.AI platform.
  Evidence:
  - The current `zhipu` text route uses
    `https://open.bigmodel.cn/api/paas/v4`.
  - The current dictation route uses
    `https://api.z.ai/api/paas/v4/audio/transcriptions`.
  - Z.AI documents `https://api.z.ai/api/paas/v4` as its general API endpoint:
    https://docs.z.ai/api-reference/introduction
  - Z.AI documents GLM Chat Completions with bearer API-key authentication.
  Requirements:
  - Replace provider identifier `zhipu` and alias `glm` with canonical `zai`.
  - Use label `Z.AI` and declare no provider aliases.
  - Use `https://api.z.ai/api/paas/v4` for text requests.
  - Use `https://api.z.ai/api/paas/v4/audio/transcriptions` for dictation.
  - Keep GLM-5.1, GLM-5.2, and GLM-ASR-2512 as exact models.
  - Keep Chat Completions and multipart transcription as the protocol adapters.
  - Keep each current route on `synchronous_completion`.
  - Rename runtime configuration to `providers.zai`.
  - Rename the live credential binding to `ZAI_API_KEY`.
  - Remove current `zhipu` and `glm` request, profile, and configuration values.
  - Preflight each stored `zhipu` provider key before database mutation.
  - Decrypt each valid key with its existing tenant and provider identity.
  - Re-encrypt each key with the same tenant and canonical `zai` identity.
  - Update provider settings and routing defaults in the same transaction.
  - Reject conflicting, corrupt, or noncanonical migration input.
  - Preserve tenant timestamps and historical usage records.
  - Reject retired provider values after the migration.
  - Use the general API endpoint for application traffic.
  - Keep the Coding Plan endpoint in tool-specific integrations.
  - Update the catalog, constants, management API, UI, OpenAPI, and clients.
  - Update environment examples, provider documentation, and live-test discovery.
  Deliverables:
  - Add one canonical international `zai` provider definition.
  - Add one bounded provider-identity and encrypted-key migration.
  - Remove all current `zhipu` and `glm` integration surfaces.
  - Add complete static, managed, public, browser, and live-test coverage.
  Validation:
  - Prove text requests use the documented Z.AI general endpoint.
  - Prove dictation requests use the documented Z.AI transcription endpoint.
  - Prove managed key verification succeeds only through Z.AI.
  - Prove migration re-encrypts keys and updates each current routing field.
  - Prove migration preserves timestamps and historical usage values.
  - Prove current-schema startup rejects each retired provider shape.
  - Prove profiles, public data, examples, and clients expose only `zai`.
  - Run one paid Z.AI key verification and one small text request.
  - Keep the API key, prompt, and response body out of test output.
  - Run `make ci` after the last application change.
  Blocked: A Z.AI credential is not available in this workspace. The operator
  must supply `ZAI_API_KEY` and authorize the two paid live calls.
- [!] [I041] (P1) Migrate xAI text routes to Responses without OpenAI background assumptions.
  Goal:
  Move Grok models off xAI's deprecated Chat Completions surface while
  preserving xAI's actual synchronous Responses behavior.
  Evidence:
  - xAI calls Responses its preferred API and Chat Completions deprecated:
    https://docs.x.ai/developers/model-capabilities/text/comparison
  - xAI Responses supports typed output and optional stored conversation state,
    but its `background` field is currently compatibility-only and unused:
    https://docs.x.ai/developers/rest-api-reference/inference/chat
  - xAI separately exposes Deferred Chat Completions with `202` polling and a
    final result retrievable exactly once, but that operation belongs to the
    deprecated Chat family:
    https://docs.x.ai/developers/advanced-api-usage/deferred-chat-completions
  Requirements:
  - Verify Responses support for every configured Grok model and migrate each
    eligible model to the shared Responses codec with the xAI protocol variation.
    Keep the xAI request fields, terminal-state rules, and synchronous lifecycle explicit.
  - Omit `background` and register the lifecycle as synchronous. Parse xAI
    output, reasoning, usage, errors, storage controls, and output limits from
    xAI's schema.
  - Keep proxy requests stateless by default and document any approved use of
    xAI's 30-day stored response state. Do not retrieve a completed stored
    response as if it were an in-progress job.
  - Do not adopt Deferred Chat merely to manufacture polling. If xAI later
    offers deferred execution on its current Responses contract, audit that
    lifecycle in a separate issue.
  Validation:
  - Public fixtures prove xAI Responses request/response mapping, synchronous
    continuation, storage policy, usage, safe errors, and absence of
    `background` polling. Existing xAI speech routing remains independent.
  Progress:
  - I259 uses the shared Responses codec for the catalog-selected `xai_responses` variation.
  - Requests use `store:false`, ordered messages, and the native output limit field.
    They omit background execution and stored response identifiers.
  - The codec preserves visible output, image inputs, and usage across synchronous continuation requests.
    B191 rejects invalid success responses and provider-private content.
  - Key verification, Go client validation, public discovery, and browser fixtures use the current protocol.
  - `docs/xai-responses.md` records provider sources and the exact live acceptance command.
  - On 2026-09-05, `make ci` passed all 12 gates in 203 seconds.
    Go statement coverage was 100%. All 95 frontend browser tests passed.
  Blocked: `XAI_API_KEY` is absent from the process environment and all six repository private environment files.
  Live key verification and text requests remain required for all ten routes before production activation.
- [ ] [I218] (P1) Expand the product node into integration routes.
  Goal:
  Make the product-to-proxy side of the public routing tree as actionable as
  its model-to-provider-offering side. Expand `Your product` into exact
  supported integration routes and route-specific instructions.
  Requirements:
  - Make the complete `Your product` box toggle the integration fan through
    pointer activation. The plus/minus is a visual element inside that box, not
    a separate control.
  - Expand HTTP, Go, Python, and CLI nodes to the left of `Your product`, draw
    measured Bezier connectors into the product node, and expose one selected
    integration at a time.
  - Show exactly one instruction panel for the selected integration and keep
    integration labels, links, commands, and instruction copy in one
    frontend-owned definition consumed by the graph and existing integration
    surface.
  - Extend the single routing graph positioned by F031 without duplicating the
    graph or restoring a second landing-page copy.
  - Preserve model publisher, exact model, and provider offering selection,
    semantic no-JavaScript access, reduced-motion behavior, and responsive
    containment without horizontal page overflow.
  Deliverables:
  - Add the product disclosure, four integration nodes, selected-route state,
    instruction panel, connector drawing, and current module revision.
  - Document the integration-fan interaction and accessibility contract.
  Validation:
  - Prove exactly four generated integration routes, whole-box pointer
    disclosure including the visual plus/minus, one selected instruction panel,
    and selected connector endpoints through the public entry point.
  - Prove model and provider offering interactions remain unchanged. Inspect
    connector geometry and containment at 1280-, 900-, and 390-pixel widths.
  - Run the required baseline and final
    `timeout -k 350s -s SIGKILL 350s make ci` pair.
- [!] [I210] (P1) Add Meta Muse Spark 1.2 as a selectable Standard-tier model.
  Goal:
  Add Meta's current Muse Spark 1.2 checkpoint to the existing `meta` text
  offering through the repository's exact model-owned routing contract.
  Evidence:
  - Meta announced Muse Spark 1.2 on 2026-08-05 and states that it is available
    in Meta Model API with expanded global access:
    https://research.meta.ai/blog/introducing-muse-code-and-muse-spark-1-2
  - Meta's current model catalog publishes exact Standard-tier model id
    `muse-spark-1.2` alongside `muse-spark-1.1`, with text, image, video, audio,
    and PDF input, text output, and a 1,048,576-token context window:
    https://dev.meta.ai/docs/models
  - Meta's Chat Completions guide uses `muse-spark-1.2` directly through the
    OpenAI-compatible `https://api.meta.ai/v1` API. It documents
    `max_completion_tokens` as the current output-budget field and synchronous
    non-streaming completion responses:
    https://dev.meta.ai/docs/protocols/chat-completions
  - Standard-tier Muse Spark 1.1 and 1.2 share the same pricing, data-use, and
    team rate-limit contract. The separate `muse-spark-1.2-contributor` tier
    permits Meta to use prompts and completions for training and has distinct
    pricing and rate limits:
    https://developer.meta.com/ai/models/muse-spark/
    https://dev.meta.ai/docs/pricing-rate-limits
  Requirements:
  - Register exact model id `muse-spark-1.2` under provider `meta` with
    `openai_chat_completions` and `synchronous_completion`, reusing
    `https://api.meta.ai/v1`, the existing Meta credential, and the shared
    Chat Completions adapter.
  - Keep `muse-spark-1.1` as the configured Meta default and current selectable
    Standard-tier model. This issue adds 1.2 selection without rewriting saved
    tenant routing or provider settings.
  - Scope the addition to Standard-tier `muse-spark-1.2`. Treat Contributor as
    a separate explicit opt-in data-use, billing, and rate-limit contract.
  - Preserve the current Meta text surface and upstream-default reasoning:
    send the selected model, ordered text messages, and optional
    `max_completion_tokens`; keep Meta media, tools, search grounding,
    streaming, configurable reasoning effort, and Responses API work in their
    own route-capability issues.
  - Expose 1.2 through the management profile, provider-model selectors,
    provider-key verification, public capability catalog, and explicit public
    request routing. Update the canonical constant, checked-in configuration,
    README model tables/examples, provider-routing documentation, generated
    public artifacts, and affected black-box fixtures together.
  Validation:
  - Startup and public-boundary scenarios prove the 1.2 catalog entry, exact
    upstream model id, `max_completion_tokens` mapping, synchronous completion
    and output-length continuation through `GET /`, compatibility `POST /`,
    and canonical `POST /v2`.
  - Management and browser scenarios prove 1.2 appears under Meta, can be
    verified and saved with an existing Meta key, can become a tenant routing
    default, and leaves existing 1.1 selections valid.
  - Public-site rendering proves the generated capability matrix publishes
    both exact Standard-tier Meta model ids without Contributor or unsupported
    proxy capabilities.
  - Authenticated branch acceptance confirms `GET /v1/models` contains
    `muse-spark-1.2`, then runs one small paid Meta verification and text
    request with `LLM_PROXY_LIVE_META_MODEL=muse-spark-1.2`. Run the required
    baseline and final `timeout -k 350s -s SIGKILL 350s make ci` pair; deployment
    and production acceptance remain operator-owned.
  Blocked: Repository work is complete. Both required `make ci` runs pass.
  The existing key is available as `MUSE_API_KEY` in `configs/.env`.
  Complete exact Muse Spark 1.2 discovery, key verification, and live text acceptance with that file.
- [x] [I046] (P1) Make upstream admission fair across provider origins.
  Goal:
  Keep upstream work globally bounded while preventing one slow or throttled
  origin from consuming the active and queued capacity needed by unrelated
  origins.
  Evidence:
  - `limitedHTTPDoer` owns one global active channel sized by `server.workers`
    and one global admission channel sized by
    `server.workers + server.queue_size`. With the checked-in `4` and `32`
    values, the fifth simultaneous upstream operation waits even when it targets
    an unrelated origin, and the thirty-seventh is rejected.
  - A call waiting for its origin's rolling rate-limit window correctly
    releases its active worker, but retains its global admission token. A
    throttled origin can therefore fill all 36 admissions and make another
    origin receive `request queue full` while active workers are idle.
  - I042 and I043 removed managed-database authentication and usage-write
    serialization. They do not alter this shared upstream active/admission
    contract.
  Requirements:
  - Replace the global-only worker and admission channels with one canonical
    origin-aware capacity contract. Key ownership by the exact normalized
    upstream origin used by the existing rate limiter, so provider transports
    that intentionally share an origin also share its capacity.
  - Keep explicit positive global ceilings for active and admitted work and
    explicit positive per-origin active and queued limits. Validate the complete
    contract at startup, reject duplicate, missing, unknown, or contradictory
    origin rules, and remove the obsolete global-only configuration in the same
    forward-only change rather than retaining aliases or dual scheduling paths.
  - Schedule ready work fairly across origins. Continuous traffic from one
    origin must not starve a queued operation from another origin when capacity
    becomes available, and one origin may not consume another origin's bounded
    queue allocation.
  - A call delayed by an origin rate limit may retain only that origin's bounded
    admission. It must not occupy active global capacity or unrelated-origin
    admission while sleeping. Cancellation or deadline expiry must remove the
    waiter and release every owned capacity token exactly once.
  - Preserve the current response-body ownership rule: an active operation
    retains its worker until the upstream body is closed. Keep all queues and
    schedulers bounded, use no per-waiter background goroutine, and preserve the
    public overload and request-timeout mappings.
  - Correlate admission decisions, waits, and rejections through I045's safe
    request telemetry. Update runtime configuration, README, provider-routing
    guidance, tracked deployment inputs, and configuration examples as one
    current contract.
  Deliverables:
  - One bounded origin-aware scheduler with explicit global and per-origin
    capacity ownership, fair ready-origin selection, cancellation-safe token
    release, and no legacy global-only path.
  - Strict configuration parsing and documentation for every configured
    upstream origin.
  - Deterministic public-boundary concurrency coverage and a Makefile-owned
    race-detector gate for the concurrency path.
  Validation:
  - Use controlled upstream servers on at least two origins. Saturate one
    origin with active, queued, and rate-limited calls and prove an admissible
    request to the other origin begins while its own and global capacity are
    available.
  - Under continuous contention, prove both origins make bounded progress,
    per-origin and global maxima are never exceeded, queue-full rejection is
    isolated to the exhausted capacity, and response-body close releases the
    exact active slot.
  - Cover cancellation and request-budget expiry before admission, during
    ordinary worker wait, during rate-limit wait, and after upstream response
    acquisition without leaked slots, duplicate release, blocked shutdown, or
    goroutine growth.
  - Add a repository Makefile target that runs the public concurrency coverage
    with Go's race detector and include it in `make ci`.
  - Run the final `make ci` target under the current repository validation policy.
  Media expansion:
  - Prove bounded interactive text progress while image or video traffic saturates the same upstream origin.
  - Define separate capacity ownership for accepted jobs, active HTTP requests, status reads, and artifact transfers.
  - Release active HTTP capacity between remote-job polls.
  - Include tenant fairness and shared provider-account limits in the chosen capacity contract.
  - Make this acceptance part of F024 before general media availability.
  Progress:
  - The public HTTP regression reproduces HTTP 503 for an independent origin during saturation.
  - The new scheduler core passes local HTTP and race tests for capacity ownership, cancellation, and fair selection.
  - The router now uses explicit origin capacity. The obsolete worker settings and limiter are removed.
  - Public HTTP tests prove text progress during media submission, status, and transfer saturation on the same origin and account.
  - The expanded race tests pass. Public HTTP tests prove tenant turns and shared-account limits.
  - The obsolete fixtures and CI receipt expectations are corrected. Their focused tests and Go static analysis pass.
  - Saved connections now require declared origins at startup. Public tests verify this rejection and request-correlated admission events.
  - Management verification shares the saved connection's account capacity and request correlation. Its public HTTP regression passes.
  - All tests pass in the final full Go run with 100.0 percent statement coverage.
  - Additional contract tests pass for invalid speech defaults, cancellation before dispatch, and invalid startup inputs.
  - B228 repairs the obsolete family icon manifest and current browser contracts.
  - The CI runner executes the admission race tests and full Go tests concurrently. Both results are required.
  - The local provider preflight declares its temporary origin in the capacity configuration.
  Resolution:
  - Explicit capacity now bounds each origin, tenant, account, and work class. The obsolete worker settings are removed.
  - The `upstream HTTP admission` event records safe request or operation correlation and bounded capacity counts.
  - Final `make ci` passes all 14 gates in 340 seconds, including 100.0 percent Go coverage and race checks.
  - All 127 browser tests and seven TAuth browser tests pass. The full result is in `/tmp/i046-ci-fifth.log`.
- [!] [I038] (P2) Adopt DashScope's synchronous Responses API without background mode.
  Goal:
  Move eligible DashScope Qwen models from Chat Completions to Alibaba's newer
  Responses wire format while retaining its explicitly synchronous lifecycle.
  Evidence:
  - Alibaba documents an OpenAI-compatible Responses endpoint with typed output,
    tools, `previous_response_id`, and storage controls:
    https://www.alibabacloud.com/help/en/model-studio/qwen-api-via-openai-responses
  - The same reference states that `background` is unsupported and that only
    synchronous calls are processed. Unlisted OpenAI fields may be ignored.
  Requirements:
  - Verify the Responses support matrix for every configured DashScope model.
    Migrate supported models to the shared Responses codec with the DashScope protocol variation.
    Leave any unsupported model on one explicitly registered current contract
    rather than trying Responses and falling back at runtime.
  - Send only Alibaba-documented fields and omit `background`. Parse typed
    output items, incomplete status, Qwen reasoning usage, and provider errors
    from the Alibaba schema rather than the OpenAI schema by assumption.
  - Keep public proxy calls stateless unless a separately approved retention
    contract requires stored provider state. Do not adopt
    `previous_response_id`, conversations, built-in tools, or default storage
    merely because the fields exist.
  - Use output-limit continuation only after a terminal incomplete result.
    Never issue `GET /responses/{id}` as a progress poll.
  Validation:
  - Public black-box tests prove the eligible-model request shape, typed text
    extraction, synchronous incomplete continuation, usage, safe errors, and
    rejection of accidental `background` or unsupported OpenAI-only fields.
  Development:
  - I259 uses the shared Responses codec for the catalog-selected `dashscope_responses` variation.
    Requests use the saved Singapore workspace URL and explicit `store: false`.
  - Public output limits below 16 are rejected before provider work. Typed
    visible text and native usage feed the existing stateless continuation.
  - Workspace verification, image serialization, discovery, and catalog search
    use the new protocol. Model identities and the default remain unchanged.
  - Focused public HTTP tests pass. Final CI passed all 12 gates in 181 seconds,
    with 100% Go statement coverage and 95 browser tests. Evidence:
    `/tmp/llm-proxy-i038-ci.log`.
  - Current contract and live command: `docs/dashscope-responses.md`.
  Blocked:
  - On 2026-11-13, a scoped Singapore connection passed live account verification and a Qwen 3.8 Flash text smoke.
  - The key permits `qwen-plus`, `qwen3.7-flash`, and `qwen3.8-flash`.
  - Full route acceptance needs the remaining I226 model grants and checks.
- [ ] [I035] (P2) Persist each user's selected Usage interval across sessions.
  Goal:
  Make the Usage Overview reopen with the last interval the authenticated user
  successfully selected. A user who selects `7 days` must start the next login
  at `7 days`; after changing to `1 day`, subsequent logins must start at
  `1 day`.
  Evidence:
  - The frontend initializes `selectedUsageInterval` from the hard-coded
    `30d` default. Selecting another interval changes only the mounted Alpine
    component and requests that interval's usage summary.
  - Authentication reset explicitly restores `30d`, and a full page reload
    constructs the same default before the authenticated workspace loads.
  - The managed user record and `GET /api/management/account` response contain
    no dashboard preference, so the current selection cannot survive logout,
    reload, session restoration, or another browser/device.
  Requirements:
  - Persist exactly one canonical account-owned `usage_interval` preference for
    each authenticated managed user. Accepted values are `all`, `30d`, `7d`,
    and `1d`; a newly created user defaults to `30d`.
  - Keep this preference independent of the `Usage tenant` filter and Settings
    tenant. The same saved interval initializes both account-wide and explicitly
    tenant-filtered Usage Overview queries. Do not persist the Usage tenant,
    dashboard view, admin view, failure-dialog state, or any other local UI
    state as part of this issue.
  - Extend the canonical `GET /api/management/account` response with a required
    `preferences` object containing the exact saved `usage_interval`. Add one
    owner-only `PUT /api/management/account/preferences` operation whose strict
    request and response contain that same complete preference object. Reject
    a missing, blank, unknown, or additional field with `400`; never normalize,
    infer, or silently replace an invalid value.
  - Store the preference on the managed user through the existing GORM database
    boundary. Add one bounded, all-or-nothing schema migration that initializes
    every existing user to `30d`, verifies the migrated rows, and records the
    new current schema version. After migration, keep only the current schema
    and reject invalid persisted values at startup without a read-time fallback,
    nullable legacy shape, dual read/write, or compatibility response.
  - Apply the account response's saved interval before issuing the initial
    Usage Overview request so login, session restoration, and full reload make
    exactly the saved-interval request without first rendering or requesting
    `30d`.
  - On interval selection, persist the exact new value before treating it as
    the confirmed selection and loading its usage summary. Keep interval
    controls blocked through the preference mutation and selected-interval load.
    A failed preference mutation must retain the prior confirmed interval and
    snapshot, show the existing explicit request-failure treatment, and never
    imply that an unsaved choice will survive the next login.
  - Preserve request identity and authentication isolation. A late preference
    or usage response cannot overwrite a newer interval, authentication reset,
    another user, Usage tenant change, or dashboard-view change.
  - Keep the preference server-side. Do not add localStorage, sessionStorage,
    cookies, URL/history state, a tenant field, a client-library preference
    file, or a browser-only fallback. The fixed administrator dashboard remains
    a separate 30-day contract and does not read or mutate this preference.
  - Update the canonical OpenAPI source, generated API reference, frontend
    types, README, CHANGELOG.md, and
    `docs/implementation/provider-routing-plan.md` in the same implementation.
  Deliverables:
  - One typed Usage-interval preference contract, forward-only managed-user
    schema migration, owner-isolated read/update store path, canonical account
    response and preference update operation, and race-safe frontend hydration
    and mutation flow.
  - Updated canonical and generated documentation describing the account-owned
    persistence boundary and the unchanged local-only state outside this
    preference.
  Validation:
  - Exercise the real management router and a disposable SQLite database to
    prove a new user starts at `30d`, can save each supported interval, retains
    the latest value after database restart and a new authenticated session,
    and cannot read or change another user's preference.
  - Prove the bounded migration initializes existing users once, preserves all
    account/tenant/provider/usage data, and rejects an invalid current-schema
    preference at startup without mutation or fallback.
  - Add OpenAPI conformance coverage for the required account preference and
    strict authenticated update operation, including invalid bodies,
    authorization, owner isolation, and stable error responses.
  - Add Playwright coverage showing `7 days` selected after a full reload and
    later login, then `1 day` after the next successful change and login.
    Prove the first usage request uses only the saved interval, failed saves
    retain the prior confirmed view, rapid/stale responses cannot regress it,
    and no preference is written to browser storage.
  - Run the required baseline and final
    `timeout -k 350s -s SIGKILL 350s make ci` pair for the implementation, with
    the final run after the last code edit.

## Maintenance

- [ ] [M031R] (P1) Refresh the provider model catalog.
  On each run, plan and apply the supported changes across all providers. Keep this issue open. Track individual models in the run plan.
  1. Compare `configs/providers.yml`, public discovery and the applicable tenant inventories with official API releases, prices, lifecycle notices and available account model lists. Distinguish shutdowns, redirects, aliases, regional restrictions and missing grants. A missing list entry alone does not establish retirement.
  2. Before edits, write `.mprlab/M031R-PLAN.md`. For each affected provider, model and operation, record the evidence and date, action, deadline, replacement, affected defaults, verification model, saved selections, prepaid access and checks.
  3. Qualify additions and replacements through the existing adapter. Update the catalog, capabilities, limits, prices and defaults. Synchronize `hosted.offerings` in `configs/config.yml` when eligibility changes. Keep a supported predecessor until a retirement or migration decision applies.
  4. For retirements, check explicit callers, migrate affected settings once and verify replacement dispatch. Preserve historical usage, accepted requests, jobs and price snapshots. Reject removed IDs on new requests.
  5. Verify discovery, controls, price boundaries and admission with focused tests. Record the date, changes, validation and pending items here before removing the plan. Report production activation separately.
  Complete independent updates when one route is blocked. Carry the missing evidence or input forward here. Open a separate issue only for a reproducible defect or missing functionality, such as an unsupported protocol or migration. I375 covers reusable catalog updates.
  Last run on December 14, 2026
  - Compared all 20 providers and 11 authenticated account inventories. Production listed 103 pairs and 99 exact models. The local catalog has 111 pairs and 102 exact models. Production activation remains separate.
  - Added or restored [GPT-6.3 Astra](../docs/astra.md), [Cerebras GPT OSS 120B](../docs/cerebras.md), [Muse Ember 1.1](../docs/meta-current-model.md), [Grok 4.6](../docs/grok-current-model.md), [Gemini Developer Carbon, Neon, Hydrogen and 3.1 Pro Preview](../docs/gemini-current-models.md), [Developer Transcribe 1](../docs/gemini-transcription.md), [projectless Vertex 3.5 Transcribe](../docs/vertex-gemini.md) and [Voice Changer v2](../docs/provider-speech.md). GPT-6.2 Astra remains available. No change to the OpenAI default.
  - Removed Kimi K2.6, K2.7 Code and Code Highspeed before [Moonshot’s planned December retirement](https://platform.kimi.ai/docs/pricing/chat). Saved selectors move to K3.1 Pro or its Highspeed variant. Verification and the text default use K3. The disposable tenant listed the three K3 offerings and rejected each K2 ID with HTTP 400. The searched consumer repositories had no active K2 selectors.
  - Changed DashScope verification and text default to Qwen 3.8 Flash, Vertex dictation default to GA 3.5 and ElevenLabs conversion default to Voice Changer v2. [Flash rates](../docs/gemini-qualified-models.md#prices) now change on January 1. The shipped scope test verifies 34 bounded prepaid text routes, including GLM 5.2. I357 tracks unbounded offers and the January 12 cache deadline.
  - All eleven additions passed the applicable live checks. Proxy and provider checks covered reasoning, images, schemas, tools, audio and replay where supported. GPT-5.6, Haiku 4.5, Grok 4.3 Latest and xAI STT worked despite metadata omissions. Disposable tenant and public discovery, migrations, browser, CLI, price and admission checks passed. Final CI passed all 16 gates in 906 seconds with 100.0% Go statement coverage, 280 browser tests and 14 authenticated management tests. No event contract changed.
  Carry forward
  - Move remaining [GPT Image 2](../docs/request-execution.md) callers and both defaults before February 10, 2027. The 2.6 routes cover the Images surface. Check Creative Director and MediaOps requests that use Responses. Transfer [Qwen Plus](../docs/qwen-current-models.md) selections before March 1, 2027 (UTC+8). New sales end December 30, 2026. Check MediaOps voice settings and controls before removing Turbo v2.5 and the two older conversion models.
  - [Baidu](../docs/baidu-qianfan.md) returned HTTP 403 `account_overdue`. Restore billing and recheck ERNIE 5.0, DeepSeek V3.2 and the disabled ERNIE 5.5 Flash Preview. Singapore denied Qwen4 35B access with HTTP 403. Projectless Vertex returned HTTP 404 for Transcribe 1. Keep those candidates out of discovery.
  - Verify the MiniMax M2 inventory and M4 variants, GLM 5.4 and SiliconFlow with authorized provider keys. F054 retains the Meta file retention and size questions. F025 covers xAI video execution. Recheck Cerebras Inkling 2 Small if its preview terms change. DeepSeek, Anthropic, Dictator, FAL, HeyGen and TypeSafe required no catalog changes this run.

- [-] [M024] (P0) Migrate Claude Sonnet 4.5 before the November 30 shutdown.
  Production advertises both `claude-sonnet-4-5` and `claude-sonnet-4-5-20250929`. Anthropic retires both on November 30, 2026 and recommends Sonnet 5.5, which F106 tracks. `claude-sonnet-5` is already enabled and is a candidate for the immediate cutover. [Anthropic retirement notice](https://platform.claude.com/docs/en/about-claude/model-deprecations)
  Confirm the replacement contract for affected tenants and explicit callers. Use a bounded migration for saved routes, verify both old selectors are absent from discovery, and preserve historical usage and accepted request identities.
  Progress (2026-11-28): Verified Sonnet 5 through the Anthropic Models API and disposable proxy with text, all five explicit efforts, omitted effort, and mixed image input. Version 19 migrates both source selections to Sonnet 5. Focused migration, hosted authorization, rollback, retained request and catalog checks pass. Final full CI is pending at the catalog refresh checkpoint.
  Implementation files include `configs/providers.yml`, `internal/proxy/managed_text_model_cutover.go`, `internal/proxy/management_store.go`, `internal/proxy/provider_types.go`, the retirement tests, `tests/capabilities_test.go`, and the Claude model and retirement runbooks. Public event schemas remain unchanged.

- [ ] [M023R] (P0) Keep external integrations current with LLM Proxy releases.
  Goal: Keep consumer configuration and promotional claims consistent with the current contract.
  Requirements:
  - Use the update procedure in `docs/integrations.md`.
  - Review each SDK release, proxy release, relevant protocol change, and consumer update.
  - Review upstream releases monthly when no release triggers a check.
  - Update affected Goose configuration and adapters before claiming current integration support.
  - Record a reason when an SDK-only change requires no Goose source update.
  Deliverables: Current integration records, consumer update links, and promotional evidence.
  Validation: Record exact revisions, applicable tests, failures, and follow-up issue IDs for each affected integration.
  Last run: September 29, 2026. Initial source review only. Goose execution qualification remains under I296.

- [ ] [M004R] (P1) Dependency and security audit.
  Goal:
  Keep third-party dependencies, runtime versions, and security-sensitive configuration within the current supported contract.
  Requirements:
  - Cadence: run weekly for active apps and before each release cut.
  - Inspect package managers, lockfiles, language toolchains, container bases, and generated clients for known vulnerabilities or stale direct dependencies.
  - Review auth, secret, CORS, CSP, SQL, network, and permission-sensitive configuration for drift from the current contract.
  - Prefer current supported dependencies; do not add compatibility shims for obsolete dependency behavior.
  - File separate Maintenance or BugFix issues for each actionable vulnerability, unsupported runtime, or security-contract gap.
  Deliverables:
  - Documented audit commands or data sources used for the pass.
  - Updated issues for each actionable dependency or security finding.
  - A short `Last run:` note with clean result or follow-up issue IDs.
  Validation:
  - Rerun the repository-native audit, lint, or dependency checks used for the pass.
  - Confirm every finding is either filed, fixed under a separate issue, or explicitly marked not applicable with evidence.
  - Confirm no secrets or private payloads were written into the tracker.
  Last run: 2026-07-20. Ran `go mod verify`, `go run golang.org/x/vuln/cmd/govulncheck@latest -show verbose ./...`, `npm audit --json`, and a locked Python `pip-audit` export; npm and Python audits were clean, while Go findings are filed in M014 through M018. Reviewed tracked configuration, ignored runtime-input boundaries, container-base refresh behavior, management auth/CORS/encryption/GORM paths, and request logging; the logging privacy gap is filed in B039. M019 records non-security direct dependency freshness. No secrets or private payloads were added to this tracker.
- [ ] [M005R] (P1) CI, release, and artifact health.
  Goal:
  Keep the repository's validation, release, publication, and generated artifact surfaces trustworthy.
  Requirements:
  - Cadence: run before every release, publish, or deploy, and weekly for critical services.
  - Verify repository-native CI, lint, format, coverage, release, publish, Docker image, Pages, and artifact workflows still match the documented contract.
  - Check generated artifacts, release tags, published images, and Pages outputs for source-to-public drift.
  - File concrete follow-up issues for failing gates, stale artifacts, missing release prerequisites, or undocumented workflow changes.
  - Do not perform production deployment from this runbook unless the operator explicitly requests that deployment.
  Deliverables:
  - Recorded gate status and artifact surfaces inspected.
  - Follow-up issues for each reproducible CI, release, publish, or artifact drift problem.
  - A short `Last run:` note with commands run and any skipped surfaces.
  Validation:
  - Use repository-native `make` targets or documented release helpers for checks.
  - Confirm release and deployment ownership boundaries remain separate.
  - Confirm public or published artifacts match the intended source revision when that surface is inspected.
  Last run: 2026-09-01 after release `v1.3.0`. The release and publication
  receipts select application commit `7a61fc55f36786086cb887a6f9b91f4450119e8d`.
  GitHub, Go Proxy, GHCR, Pages, and the installed Python client use `v1.3.0`.
  The Pages build and public marker select the exact published commit.
- [ ] [M006R] (P1) Code contract and static hygiene.
  Goal:
  Keep source contracts explicit, current, and statically guarded against policy drift.
  Requirements:
  - Cadence: run monthly and before large refactors.
  - Scan for dead code, unused exports, duplicated literals, silent fallbacks, legacy aliases, compatibility reads, and zero-but-invalid domain states.
  - Check static analysis, coverage, schema, and contract guards that are supposed to prevent drift.
  - File focused Maintenance issues for each concrete violation instead of broad cleanup placeholders.
  - Keep the current canonical contract only; do not preserve obsolete behavior unless a product requirement explicitly says so.
  Deliverables:
  - Issue entries for each actionable static hygiene or contract violation.
  - Notes on static tools, searches, and contract guards used during the pass.
  - A short `Last run:` note with clean result or follow-up issue IDs.
  Validation:
  - Rerun the relevant static checks, contract tests, or repository searches used to identify drift.
  - Confirm every finding has a narrow follow-up issue and does not duplicate existing backlog work.
  - Confirm no implementation changes were mixed into the audit unless separately requested.
- [ ] [M007R] (P1) Production drift and health.
  Goal:
  Detect when production, public, or scheduled runtime state has drifted from the intended repository contract.
  Requirements:
  - Cadence: run weekly for deployed services and after each publish or deploy.
  - Compare current source, runtime configuration, published images, public routes, scheduled jobs, and health checks for drift.
  - Inspect real operator-facing surfaces rather than assuming merged source is deployed.
  - File follow-up issues for stale images, stale Pages output, missing routes, failed monitors, invalid production config, or undocumented runtime differences.
  - Stop before production deploy or destructive operator actions unless the operator explicitly requests them.
  Deliverables:
  - Recorded source revision, public artifact, route, image, or health surfaces inspected.
  - Follow-up issues for each source-to-runtime drift finding.
  - A short `Last run:` note with evidence links or commands used.
  Validation:
  - Verify inspected production or public surfaces directly where access is available.
  - Confirm any deploy-required finding is filed with the exact publish/deploy boundary and owner.
  - Confirm no production state was changed by the audit unless explicitly requested.
  Last run: 2026-09-01 after deployment `v1.3.0`. State revision 180 selects
  LLM Proxy generation 14 and application commit
  `7a61fc55f36786086cb887a6f9b91f4450119e8d`. All eight resources, Caddy, and
  TAuth have current verified observations. The runtime uses the published
  image digest. The API returned the required `403` and `200` responses. The
  Pages marker reports `v1.3.0` and the exact application commit. The canonical
  Default tenant key passed identity verification and all nine production
  provider cases. B128 and B160 are resolved.
- [ ] [M001R] (P2) Backlog hygiene and archive.
  Goal:
  Keep the issue tracker reliable, readable, and focused on active work while preserving resolved history in the appropriate archive.
  Requirements:
  - Cadence: run weekly during active development and before each release cut.
  - Validate section names, identifier prefixes, recurrence suffixes, priority markers, dependencies, and duplicate IDs against the current `issues-md-format.md`.
  - Reconcile stale statuses, duplicate issues, broken references, obsolete instructions, and entries filed under the wrong section.
  - Move completed non-recurring history to the repository issue archive or durable documentation when the active tracker becomes noisy.
  - Keep active, blocked, planning, and recurring entries visible in `ISSUES.md`.
  Deliverables:
  - Normalized `ISSUES.md` structure and statuses.
  - Updated issue archive or docs when completed entries are removed from the active tracker.
  - A short `Last run:` note summarizing the cleanup and any follow-up issues filed.
  Validation:
  - Re-read `ISSUES.md` after edits and confirm every issue is under the right section with a unique section-aware ID.
  - Confirm recurring entries remain open and keep the `R` suffix.
  - Confirm no active, blocked, recurring, or planning work was archived.
  Last run: 2026-09-18. Audited the active tracker and archive after the
  durable-documentation review. Moved 41 resolved non-recurring entries to the
  archive: 22 BugFixes, 12 Improvements, two Features, and five Planning
  entries. Renamed the blocked schema issue to I271 and archived the identifier
  repair as I263. Kept active, blocked, planning, and recurring entries in the
  active tracker. No duplicate issue identifiers remain.
- [ ] [M002R] (P2) Polish open issues.
  Goal:
  Keep unresolved work executable by making each open issue concrete, ordered, and testable.
  Requirements:
  - Cadence: run weekly during active development and before handing a repo to automated execution.
  - Review every unresolved non-recurring issue for missing context, dependencies, repro steps, acceptance criteria, and validation expectations.
  - Make priorities concrete. Make sure each open issue has actionable deliverables.
  - Merge duplicate open issues or add explicit dependency links when separate entries must remain.
  - Do not close or implement issues as part of this polish pass unless that work is separately requested.
  Deliverables:
  - Open issues with enough detail for a person or agent to execute without rediscovery.
  - New or updated dependency markers where ordering matters.
  - A short `Last run:` note listing the number of issues polished and any blockers found.
  Validation:
  - Sample the open entries after the pass and confirm each has clear next actions and validation expectations.
  - Confirm no recurring runbook was marked complete.
  - Confirm duplicates were merged or explicitly cross-referenced.
  Last run: 2026-08-10. Audited all 46 unresolved entries from the archive
  pass. Archived B099 because its merged contract is enforced. Archived B077
  because its historical release contract is verified. Archived F018 because
  I027 supersedes it. Archived I205 because it belongs to the ISSUES.md editor
  repository. Added B126 for current release activation and P007 for the
  Alibaba provider decision.
  Added 11 dependency tokens, removed stale prerequisite prose, and demoted six
  downstream or planning items to P2. The tracker now has 44 current entries:
  42 open and two blocked. B126 and F021 each name one exact external action or
  issue in their `Blocked:` line.
- [ ] [M003R] (P2) Architecture and policy review.
  Goal:
  Catch architecture, policy, and workflow drift before it becomes hidden maintenance debt.
  Requirements:
  - Cadence: run monthly, before large refactors, and after major framework or runtime changes.
  - Review the codebase, docs, and workflow against `AGENTS.md`, `POLICY.md`, stack guides, and the current architecture notes.
  - Look for drift from forward-only contracts, edge-validation boundaries, smart-constructor usage, testing policy, and module ownership.
  - Record findings as new Maintenance issues with concrete scope, priority, and validation.
  - Close the pass with a no-action note only when the review finds no actionable drift.
  Deliverables:
  - New Maintenance issues for each actionable architecture or policy drift finding.
  - Updated notes on areas reviewed and areas intentionally left unchanged.
  - A short `Last run:` note with the review scope and outcome.
  Validation:
  - Confirm every finding is represented as an issue with owner-readable context and validation criteria.
  - Confirm no implementation changes were mixed into the review runbook unless separately requested.
  - Confirm all recurring runbooks remain open.
- [ ] [M008R] (P2) Documentation and runbook hygiene.
  Goal:
  Keep durable documentation and runbooks aligned with the current behavior users and operators actually rely on.
  Requirements:
  - Cadence: run before release cuts and after merge bursts that change user-facing or operator-facing behavior.
  - Review README, ARCHITECTURE, PRD, CHANGELOG, docs, runbooks, setup guides, and local workflow notes for stale behavior or missing new contracts.
  - Update docs when closed issues changed durable behavior, public APIs, operator workflows, release semantics, or deployment expectations.
  - Remove or rewrite stale instructions instead of preserving obsolete alternatives.
  - File separate issues for documentation gaps that require product or implementation decisions.
  Deliverables:
  - Updated documentation or filed follow-up issues for each gap.
  - A short `Last run:` note listing docs inspected and changes made.
  - Cross-references from archived issue history to durable docs when useful.
  Validation:
  - Examine links, command names, paths, and public contract descriptions touched by the pass.
  - Confirm docs describe the current canonical path only.
  - Confirm issue archive and active tracker references remain consistent.
  Last run: 2026-09-18. Reviewed README, docs/openapi.yaml,
  docs/client-protocols.md, docs/mcp.md, docs/media-gateway-consolidation.md,
  docs/tenant-connections.md, docs/provider-catalog.md,
  docs/provider-model-icons.md, docs/managed-schema-transition.md,
  docs/dictator-live-acceptance.md, and docs/dictator-migration-audit.md.
  Updated schema-transition references from I261 to I271. The current
  documents match the 41 archived contracts. No further documentation update
  was required.

## Features

- [!] [F139] (P1) Report confirmed image refusals separately from invalid input and unknown outcomes.
  OpenAI and Gemini image failures now retain confirmed input, output or unspecified moderation and invalid requests through error.code. Private logs correlate recognized diagnostic fields with the operation. Unverified causes retain the generic error. Timeouts and server failures retain uncertain outcomes.
  Local HTTP tests reproduced provider_error on a confirmed block and now verify diagnosis, redaction, stream failures and replay without a second submission. Focused race tests, operation and OpenAPI checks, SDK synchronization, generated documentation checks and Go vet passed. Updated the Swift enum and client rollout guidance.
  Blocked: Independent review of the four shared error codes and closed-enum client compatibility remains pending. This side conversation disallows independent agents.

- [x] [F137] {F005@Dictator} Expose Pocket TTS voice discovery and speech generation through Dictator in four languages.
  Goal:
  A tenant can discover the same female narrator in English, French, Spanish, and Russian, select a voice by language, and retrieve the recording through the LLM Proxy API.
  Dictator F005 supplies the models, narrator data, text preparation, and pacing. LLM Proxy owns access, voice IDs, durable operations, and tenant assets.

  Requirements:
  - Offer one explicit model, `pocket-tts`, under provider `dictator` for `audio.speech.generate`. Use `controls.language` to select the F005 variant.
  - Map `en`, `fr`, and `es` to the English, French, and Spanish variants of `kyutai/pocket-tts-without-voice-cloning` in Dictator. Use `ArtShtorm/Shtorm-PocketTTS-RU` v2 slow for `ru`.
  - Keep the model files, pronunciation rules, seeds, and audio generation in Dictator. Clients need only a tenant API key and a discovered voice ID.
  - Preserve the `silero-ru` default, `qwen3-tts` reference voices, and existing voice IDs. Report a Pocket TTS failure for the selected language without switching engines.
  - Keep TellTale integration, MediaOps changes, and production activation separate from this issue.

  Deliverables:
  1. Align the Speech v1 contract with Dictator F005.
     - Pin the seven schemas at the same revision as `SCHEMA_COMMIT` in Dictator's `scripts/generate_grpc_stubs.py`. Record the source and revision.
     - Dictator retired Go SDK publication at `v1.12.0`. Generate one local set of Go protobuf and gRPC bindings with pinned tools. Add a reproducible check for differences.
     - Replace the retired module in `go.mod`, the Dictator and hosted adapters, and `tests/testdata/dictator-grpc/main.go`. Use the generated `SYNTHESIS_ENGINE_POCKET_TTS = 4` constant.
     - Extend the authenticated test server fixture for the F005 voice list, synthesis job, status, cancellation, and artifact requests. Verify the schema revision against the F005 build.

  2. Register the offering and enforce access.
     - Add the model and offering to `configs/providers.yml` with transport `speech`, protocol `dictator_speech_v1`, operation `speech_generation`, and `default_operations: []`.
     - Extend `internal/proxy/provider_types.go`, `dictator_adapter.go`, and `dictator_grpc_protocol.go` to map that model to the Pocket TTS engine only.
     - Expose the authorized offering in `GET /model/v1/capabilities`. Apply tenant connection, hosted grant, and credential checks separately for voice reads and paid execution.
     - Keep the catalog price unavailable with the Dictator reason until a verified rate exists. Preserve usage accounting and the current hosted billing requirements.

  3. Make each narrator discoverable and stable.
     - Update `DiscoverVoices` to return the Pocket TTS presets of a mixed `ListSynthesisVoices` response. After B447, it leaves out the voices of engines without an offering.
     - Validate one default Pocket TTS preset per supported language with native ID `narrator`, `requires_reference_audio = false`, and a native default rate of 24000 Hz.
     - Include the base language in the private Pocket TTS voice reference alongside connection binding, engine, and preset. All four presets share the same native ID.
     - In `media_voices.go` and `media_voice_pages.go`, return a distinct, stable tenant `voi_` ID for each language. Keep other engines' reference keys unchanged.
     - Add `compatible_models` to Dictator voice list and detail responses. Derive it from the voice engine and eligible public offerings, independent of the default discovery route.
     - For `GET /model/v1/voices?provider=dictator` and `GET /model/v1/voices/{voice_id}`, return `["pocket-tts"]` for these voices along with language, name, preset mode, default flag, and sample rates.
     - Filter by current authority and enabled offering before counting or paging. Use a stable order for matching names. Preserve the tenant's extracted voices and exclude stale presets from stored results.
     - Reject malformed or duplicate engine, language, and preset combinations before persistence. Keep native voice IDs, connection details, and credentials private.

  4. Submit and recover speech operations.
     - Accept `POST /model/v1/operations` with `Idempotency-Key`, the explicit provider and model, `input.text`, the discovered `input.voice_id`, and matching `controls.language`.
     - Require `text_format = plain`. Use 24000 Hz for native mono PCM16 WAV. Verify 48000 Hz against the F005 output contract before advertising it. Honor `max_duration_seconds` and `include_timeline`.
     - Check tenant, authority, model, preset, and language before admission and again before submission. Reject unsupported languages, mismatched voices, raw preset IDs, SSML, reference audio, and speaker transcripts before upstream work.
     - Call `SubmitSynthesizeSpeechJob` with the Pocket TTS enum, `language_code`, and `preset_speaker = "narrator"`. Preserve paragraphs, `…`, `...`, `ё`, and combining stress marks in the original text.
     - Persist the accepted route, voice, language, and provider job binding for polling, cancellation, and restart recovery. Reuse the accepted operation on identical replay and reject a changed payload under the same key.
     - Publish the WAV and requested segment timeline as tenant assets. Clean up incomplete outputs after cancellation or failure. Keep source text, native job handles, and audio out of logs.

  5. Publish the client contract and document the rollout order.
     - Update `docs/openapi.yaml`, the shared voice types, Go and Python clients, CLI, and affected MCP schemas. Regenerate the API documentation with `make generate-api-docs`.
     - In `docs/provider-voices.md` and `docs/speech-workflows.md`, show how to page through voices, select by `compatible_models` and language, submit, poll, and download audio for each language.
     - Update `docs/provider-catalog.md`, `docs/media-provider-completeness.md`, and `docs/dictator-live-acceptance.md`. Record the gateway and Dictator revisions used for the four-language contract test.
     - Document the sequence for a separate activation. First update every gateway instance to read mixed voice lists with Pocket TTS disabled. Then enable the F005 service, verify all four presets and jobs through a test tenant, and open the offering to authorized tenants.
     - If a preset or job fails verification, keep general access disabled. Keep status, cancellation, and asset access available for accepted operations.

  Validation:
  - Run the binding check and `make test-dictator test-provider-catalog test-provider-voices test-media-operations`. Run `make test-client-contracts test-media-cli test-mcp` and the affected Python client tests.
  - Exercise discovery with and without F005 presets and with the offering disabled. Verify that Silero and extracted Qwen3 voices remain available and that metadata reads create no jobs or charges.
  - With identical display names and a page size of one, collect four distinct Pocket TTS IDs. Repeat after refresh and restart. Compare list and detail metadata, counts, final cursor, and the two Russian engines.
  - Test duplicate and invalid records, stale cursors, changed credentials, revoked grants, cross-tenant reads, and invalid synthesis inputs. Verify sanitized errors, atomic voice updates, and zero unauthorized submissions.
  - Against a matching F005 test build, discover each voice and submit its version of `The Blue Door` through the public API. Poll `GET /model/v1/operations/{operation_id}` and download each result through `GET /model/v1/assets/{asset_id}/content`.
  - Verify the native engine, language, preset, preserved text, WAV header, duration, and optional timeline boundaries. Compare each recording with the corresponding F005 sample for narrator identity and pace.
  - Exercise concurrent languages, replay, restart, cancellation, and a missing language model. Verify one job per accepted request, isolated audio, correct usage, and continued service for unaffected languages.
  Resolution (2026-12-23): The provider catalog contains the offering `dictator/pocket-tts` with `enabled: false`, because activation is a separate operation. The gateway uses Go bindings from the pinned Speech v1 schemas. Each language has its own stable voice ID, and Dictator voices report `compatible_models`. Requests that Dictator does not support stop before a job starts.
  A complete voice list withdraws presets that Dictator no longer returns. Detail reads and speech then reject these presets. Hosted capabilities list only the models of the grant.
  `compatible_models` is present only for Dictator voices, because released Go and Python clients reject unknown voice fields. Clients that read Dictator voices need an update before the gateway deployment.
  Validation: Tests of discovery, speech, concurrent languages, replay, restart, cancellation, a missing model, and hosted grants pass, and every changed Go statement is covered. The gateway created `The Blue Door` in the four languages with a local Dictator service at revision `b9844e6`. The recordings have the duration of the approved F005 recordings and a correlation of at least 0.998. The production service was not part of this test.
  An independent review found withdrawn presets that stayed usable, a cursor that skipped a voice, SSML after Unicode white space, and tests that ran one job at a time. The fixes have regression tests.
  Limitation: The gateway does not start when a saved speech default, or a queued or running operation, has no enabled offering. Change these defaults and finish accepted operations before you disable the offering.

- [x] [F136] Add Nano Banana 3 generation and editing.
  Implemented 2026-12-20. Tenant image generation and editing now support `gemini/gemini-nano-banana-3`. Keep the existing `openai/gpt-image-2.6-sunburst` and existing defaults. See [image controls](../docs/request-execution.md).
  Verified the Gemini and existing Sunburst 2.6 routes through the Go client and local HTTP providers. The new cases covered output dimensions, ordered references, mask polarity, tenant isolation, alternate authentication and replay after a timeout. The new adapter reached full statement coverage. Live provider qualification remains separate.

- [x] [F138] (P1) Support large ordered reference sets for Gemini image editing.
  Preserve tenant assets, original pixels and order through the Gemini Files API when the reference set exceeds the inline limit. Keep the hard mask contract and a single generation dispatch per accepted operation.
  Unmasked edits accept up to 67,108,864 bytes. Above 14,000,000 bytes the gateway verifies each temporary file before submitting the original references in order. The [image request guide](../docs/request-execution.md) describes the masked limit and cleanup.
  Focused local tests passed for the public route, tenant and hosted authority, revocation while queued, interrupted uploads, cleanup across the generation deadline, and replay. The four original PNGs passed through a local provider unchanged in order and content, with one generation request. Race checks passed and the focused profile covered every changed statement. Live qualification is separate.

- [x] [F135] (P1) Let clients select upstream execution mode on individual structured OpenAI requests.
  Keep background polling as the default. Support explicit foreground and background execution with synchronous or asynchronous admission. Reject invalid modes and incompatible routes before dispatch. Preserve the original key on replay and reject changes to the effective mode.
  This supersedes the automatic selection in I376. The native POST /v2 header `X-LLM-Proxy-Execution-Mode` accepts `foreground` and `background` for structured OpenAI Responses requests with customer-owned credentials. The Go and Python clients and generated SDKs expose the option. Focused HTTP, replay, storage, capacity and race tests passed.
  All 16 local CI gates passed on December 15, 2026, with 100.0% Go statement coverage.

- [x] [F134] (P1) Move billing records from the dashboard to Billing history in the account menu.
  Evidence: On 2026-12-10 the dashboard showed Funding history, the Usage journal, and a View financial history action below the working controls. The customer asked for these records in an account-level place instead of the main dashboard.
  Resolved: the account menu has `Billing history`. It opens a separate view with Funding history, Balance activity (reservations and Ledger entries), and the Usage journal, and `Connections and usage` returns to the dashboard. Each panel states when it has no records, so the hidden-until-records rule is removed. `Continue payment` in funding history returns to the dashboard and continues that order in Add funds through a one-time handoff that the checkout takes when it mounts, then scrolls the checkout into view after the dashboard finishes its layout. Opening Billing history drops a handoff that no checkout took. Billing history reads the account again on each automatic update until it can show its panels. Usage refresh pauses while Billing history is open. `docs/tenant-connections.md` and `docs/hosted-billing.md` describe the new view.
  Validation: `management-ui.spec.js` (228 tests) passes, including empty states, continuation from Billing history at 390px, recovery after a failed Billing history read, and record layout at each width. The hosted-access, hosted-payments, and hosted-service black-box specs (5 tests) pass against the local management stack with the real account menu. The frontend type check and unit tests pass, including new tests for the funding resume handoff.

- [ ] [F133] (P2) Report the cost of each speech operation.
  Evidence: The TellTale integration needs the cost of each Eleven v4 and v4 Turbo speech operation. Every media operation response returns `cost: {available: false, reason: "exact_price_unavailable"}`. The response builder sets this value for all operations, and the `cost` object has no quantity or amount field. The media usage event records unknown measurement evidence. F112 records the provider prices and the measured native `character-cost` units in the [speech guide](../docs/provider-speech.md#eleven-v4-qualification), and leaves managed pricing unavailable for both v4 offerings.
  Requirements:
  - Persist the measured provider quantity for each speech operation that reaches the provider. For ElevenLabs, use the `character-cost` response header.
  - Report the quantity and the monetary amount in the operation `cost` object when the catalog has a rate for the offering. Keep the explicit unavailable reason when it has no rate.
  - Add the catalog rate and ceiling in the ElevenLabs native unit for `eleven_v4` and `eleven_v4_turbo`.
  - Record the same quantity in the media usage event.
  - Update `docs/openapi.yaml` and the bundled clients for the changed `cost` object.
  Open decision: whether a BYOK tenant receives the provider cost from the catalog rate or only the measured quantity.
  Validation:
  - Unit tests cover a priced speech operation, an offering without a rate, and a failed operation.
  - Verify that one v4 and one v4 Turbo operation report their quantity and cost through the public API.

- [ ] [F132] (P0) {F131} Give every signed-in account prepaid provider access to the enabled offerings.
  An operator must create a hosted access grant for each tenant and provider before the tenant can spend its balance.
  On 2026-12-07, the operator decided that every signed-in account receives prepaid provider access to the offerings that `hosted.offerings` enables.
  Decisions (2026-12-08):
  - The tenant selects prepaid access for each provider. A provider without a selection never uses the prepaid balance.
  - A tenant can mix own-key and prepaid connections across providers. The tenant chooses the default text model for each connection, as the current logic does.
  Requirements:
  - A tenant of any signed-in account can send requests for an enabled offering through the operator's platform connection. No operator action for that account is necessary.
  - Keep funds admission, tenant spending limits, and account isolation in force for each request.
  - Keep the operator's ability to suspend prepaid provider access for one account.
  - Keep customer-owned provider connections separate from prepaid provider access.
  - Keep access in force across catalog revisions. Each hosted access grant now authorizes requests only under the catalog revision that created it.
  - Let the tenant choose the default text model of a prepaid connection from the enabled offerings. Do not preselect a catalog default that is not an enabled offering; the `anthropic`, `dashscope`, `moonshot`, and `meta` catalog defaults are not enabled offerings.
  - Keep `dictator/higgs-tts-3` out of the enabled offerings (I391). Its license does not permit service operation for other persons.
  - Update the pricing page, the Terms of Service, and `docs/hosted-billing.md`.
  Review: This change moves an authorization boundary. Obtain an independent architect review of the design before implementation.
  Validation:
  - HTTP tests cover a new account that funds its balance and completes a request without an operator action. They also cover suspension and account isolation.
  - A browser test covers the funded request flow for a new account.
  - Final `make ci` passes.

- [x] [F131] (P0) Enable prepaid provider access in the production configuration.
  Production sells a USD 5 prepaid balance, but customers cannot spend it on any provider offering.
  Evidence (2026-12-07 audit):
  - Release `v1.12.30` deploys the tracked `configs/config.yml`. It enables `payments` with `checkout_enabled: true` and has no `hosted` block.
  - Without `hosted`, the router omits the hosted completion runtime and hosted media admission. Each request through a hosted access grant returns `hosted_authority_denied`. `TestHostedRuntimeCLIOmittedScopesKeepHostedDisabled` covers this contract.
  - Only operators can create hosted access grants. The pricing page tells customers to contact support, but a grant cannot authorize execution until the configuration includes the offering scope.
  - The live Paddle account has no completed LLM Proxy funding transaction. Its only transaction for the funding price is the canceled November 22 verification draft.
  Decisions (2026-12-07):
  - Enable every catalog text offering whose price bounds a funds reservation. On this date, 26 of the 44 available priced text offerings qualify. I357 owns the other 18.
  - Every signed-in account receives prepaid provider access to the enabled offerings (F132).
  - The platform absorbs the provider cost of failed provider work. A customer cancellation is charged for measured usage (I355).
  - Absorbed cost has no per-account limit. The operational financial signals alert the operator.
  - Retain platform financial records for seven years.
  - Checkout adds tax to the funding amount. The live Paddle price uses tax mode `external`.
  - Paddle fees reduce platform proceeds. The customer receives the full funding amount as credit.
  Requirements:
  - Add the qualifying `hosted.offerings` scopes to `configs/config.yml`. Keep checkout enabled.
  - Add a test that the packaged scopes equal the catalog text offerings whose price bounds a funds reservation.
  - Record the decisions in `docs/hosted-billing.md`, and update its runtime configuration and activation statements.
  - Document the platform connection and hosted access grant procedure.
  - Update the pricing disclosures to match the enabled offerings.
  Commercial authorization and paid capacity for each provider remain operator launch checks.
  Validation:
  - The packaged scope test fails before the configuration change and passes after it.
  - Configuration tests accept the production offering scopes against the tracked provider catalog.
  - `make test-hosted-billing` passes for the selected source.
  - Final `make ci` passes.
  Resolution (2026-12-07): `configs/config.yml` enables 26 text offering scopes with one attempt and the catalog service conditions. Checkout stays enabled. `TestPackagedHostedScopesCoverEveryBoundedTextOffering` keeps the scopes equal to the catalog text offerings whose price bounds a funds reservation. `docs/hosted-billing.md` records the launch decisions, the runtime and activation statements, and the prepaid provider access procedure. The pricing page discloses text-only coverage, maximum-charge reservations, and the failed-request hold. F132, I355, I356, I357, and M028 own the follow-up work.
  Validation: The packaged scope test failed before the configuration change and passes after it. The paid pilot browser test failed before the pricing change and passes after it. The CLI packaged configuration and hosted runtime tests pass. `make test-hosted-billing` passed, including 15 hosted browser tests. Independent review found no execution path without funds admission, a grant, and a qualified platform credential; its accuracy findings are fixed. Final `make ci` passed all 16 gates with 100.0% Go statement coverage.
  Deployment and platform connections in production are separate operator steps.

- [ ] [F130] (P2) Record setup milestones for each tenant.
  Goal: Measure how long new accounts take to make a first successful request.
  Requirements:
  - Record the durable time of the first sign-in, the first provider connection or hosted access grant, the first API key, and the first successful request for each tenant.
  - Record each milestone once. Later events do not change it.
  - Show the median time to the first successful request and the count of tenants at each milestone in the admin view.
  - Exclude prompts, generated content, and credentials from milestone records.
  Validation:
  - Cover one-time recording, tenant isolation, and admin aggregation in unit tests.
  - Add a browser test for the admin milestone summary.

- [ ] [F129] (P1) Show available prepaid routes before funding.
  The pricing page tells users to contact support to confirm available routes before they add funds, because hosted routes are enabled separately for each account.
  Requirements:
  - Before checkout, show the exact models and provider offerings that the account can use through prepaid provider access, with their prices.
  - When the account has no enabled routes, state that before checkout and show the support contact.
  - Direct signed-in users from the pricing page to this list.
  Open decision: whether checkout stays available to an account that has no enabled routes.
  Decision (2026-12-07): Every signed-in account receives prepaid provider access to the enabled offerings (F132), so checkout stays available to every signed-in account.
  Validation:
  - Cover the route list and the no-route state in unit tests.
  - Add a browser test for the pre-checkout route list.

- [ ] [F128] (P2) Filter and export tenant usage.
  The usage view selects only the interval and the tenant scope.
  Requirements:
  - Filter usage by provider, model, and endpoint. Apply the filters to the metrics, the charts, the breakdowns, and the request details.
  - Download the filtered summary as CSV with one row for each time bucket, provider, and model.
  - Use UTC times and include token coverage in the export, because operational usage does not establish complete financial history.
  - Exclude prompts, generated content, and credentials.
  Validation:
  - Cover filter combinations, tenant isolation, and CSV content in unit tests.
  - Add a browser test for filtering and download.

- [ ] [F127] (P2) Show API key status in the tenant view.
  The API access dialog states only whether the tenant has an API key.
  Requirements:
  - Show when the API key was created and when it was last used.
  - Record the last-use time with a bounded write frequency for each key.
  - Return both times from the management API. Never return the API key or its digest.
  Validation:
  - Cover last-use recording, the write bound, and the management response in unit tests.
  - Add a browser test for the status display.

- [ ] [F126] (P1) Show client code examples in API access at any time.
  The app shows one curl example, and only in the dialog that creates or replaces the API key. The example disappears when that dialog closes. A tenant without a text default gets no example.
  Requirements:
  - Show examples for curl, the OpenAI SDK, the Anthropic SDK, and the Go, Python, and Node.js SDKs in API access.
  - Fill in the API origin and the saved text default. Read the API key from `LLM_PROXY_API_KEY`.
  - Keep the examples available after the key dialog closes.
  - Add `Idempotency-Key` to examples for prepaid provider access.
  - When the tenant has no text default, state that the request must select a model and show that form.
  - Generate the app examples and the Developers guide examples from one source.
  - Give each example a copy action.
  Validation:
  - Cover example generation for each client and access kind in unit tests.
  - Add a browser test for example selection and copying.

- [ ] [F125] (P1) Send a test request from the app.
  Goal: Let a tenant owner confirm the saved text default before writing code.
  Requirements:
  - Add `Send test request` to the setup panel and to API access.
  - Execute one short text request through the tenant's saved text default through an authenticated management endpoint. Do not require or expose the API key in the browser.
  - State that the request can incur provider charges before the first request is sent.
  - Show the answer, the exact model, the provider, and the latency, or the error code and message.
  - Record the request in tenant usage like other requests.
  - Define the endpoint in `docs/openapi.yaml`.
  F086 can reuse this execution path for model comparison.
  Validation:
  - Cover authorization, tenant isolation, and error mapping in unit tests.
  - Add a browser test with a controlled provider response.

- [ ] [F124] (P1) {F126} Guide a new tenant to its first successful request.
  Goal: A new user completes setup in one guided sequence after sign-in.
  A tenant without connections shows empty columns and `Create a connection to add provider credentials.` The app does not state that a request needs a provider connection, a text default, and an API key.
  Requirements:
  - Show a setup panel while the selected tenant has no successful request. List three steps: connect a provider, confirm the text default, and create an API key.
  - Offer prepaid provider access in the first step when the account has an active hosted access grant.
  - Mark each step complete from the current tenant state and update the steps automatically.
  - Show the F126 code examples in the last step.
  - Hide the panel after the tenant records a successful request.
  Validation:
  - Cover step state for each combination of connection, default, key, and request in unit tests.
  - Add browser tests for the complete sequence with a provider connection and with prepaid provider access.

- [x] [F123] (P1) Filter client model discovery by operation.
  Add `operation` to `GET /v1/models` with the values `text`, `dictation`, and `typed_decision`. Reject unknown, empty, and repeated parameters. Update the OpenAPI contract, generated SDK bindings, and quickstarts so they tell readers to call `GET /v1/models?operation=text` and use any returned `id`.
  Resolved: `GET /v1/models?operation=` filters by tenant-authorized operation and rejects absent, empty, repeated, and unknown values. OpenAPI, generated SDK bindings, conformance fixtures, and quickstarts are updated. `OpenAIError.param` is now a string or `null`.

- [x] [F122] (P1) Use a newly connected provider's default models as tenant defaults.
  When a ready provider connection or an active prepaid grant is assigned to a tenant, set each unset tenant default for text, transcription, and speech to that provider's default model when the assignment makes the model available. Do not replace existing defaults. Rename `Save text default` to `Use as default`.
  The server applies the defaults in the same write as the assignment, so API clients get the same behavior. This decision supersedes the P001 rule that assignment never selects a default model. Text uses the tenant's provider profile model. Prepaid grants must include the model with the matching operation. The reasoning effort stays empty and the system prompt stays unchanged. I346 owns automatic persistence of the prompt and reasoning effort.
  Resolved: assignment sets unset defaults in the same transaction and validates them as authentication does. The dashboard reports the defaults that were set and labels the control `Use as default`. Detaching that provider afterwards needs `clear_defaults=true`.

- [x] [F121] Add a public Developers guide.
  Link `/developers/` from the homepage. Document tenant client key setup, the five LLM Proxy clients, their package availability, and the supported OpenAI client configuration.
  Verify the guide from the rendered Pages artifact with no session, including the homepage link and narrow browser layout.
  The first browser check received HTTP 404. The homepage now links to the guide, and the generated sitemap includes its canonical URL. Four focused Chromium checks, frontend lint, the Pages artifact check, and sitemap regeneration passed. The guide is readable with JavaScript disabled at 320, 390, and 1280 px.

- [x] [F120] {F016,F116} Expose the full application SDK contract from Node.js.
  Extend the ESM package and TypeScript declarations to cover the application operation profile. Reuse the generated bindings and shared recovery semantics.
  Install the tarball in clean JavaScript and TypeScript consumers. Run every required fixture through the installed public API and compile typed examples. See the [SDK parity plan](../docs/implementation/sdk-parity-plan.md).
  The packed Node 22 and Node 24 consumers pass 106 typed operations and 15 recovery scenarios. The TypeScript example compiles, including the typed media request and exact result values.

- [x] [F119] {F117} Add a Kotlin SDK for Android.
  Deliver a Gradle AAR with typed suspending operations and cancellation through the authenticated application backend.
  Run the full shared fixture suite on an Android emulator from a consumer that installs the AAR from a local Maven repository. See the [SDK parity plan](../docs/implementation/sdk-parity-plan.md).
  A clean consumer installed the AAR from local Maven and passed 106 typed operation cases and 15 recovery scenarios on an Android 36 arm64 emulator. The typed recovery handle retains identity and the last complete response on coroutine cancellation.

- [x] [F118] {F117} Add a Swift SDK for iOS.
  Deliver a Swift package with typed async operations and cancellation through the authenticated application backend.
  Run the full shared fixture suite in an iOS simulator from an independent Xcode consumer. See the [SDK parity plan](../docs/implementation/sdk-parity-plan.md).
  A clean Xcode consumer passed 106 typed operation cases and 15 recovery scenarios on an iOS 27 simulator. The package exposes typed input, result, transport failure, and recovery representations.

- [x] [F117] {F116} Add the authenticated application backend adapter for native SDKs.
  Use a derived application HTTP binding, per-operation authorization, and durable principal-bound request and resource identities. Delegate gateway operations to the official Go SDK.
  Verify both HTTP boundaries, nested resource ownership, same-tenant user isolation, and restart recovery with a controlled proxy and application sessions. See the [SDK parity plan](../docs/implementation/sdk-parity-plan.md).
  The Go application adapter uses an ORM-backed binding store, an operation allowlist, and injected app authentication and authorization. Focused tests verify isolated resource references, canonical idempotency patterns, binary transfers, and scoped preview links.

- [x] [F116] {I289,I290,I293,I336} Complete application operation coverage in the Go and Python SDKs.
  Add the missing typed operations and schema variants. Align completion, error, media wait, and recovery semantics. Migrate affected examples and in-repository callers.
  Run the shared application fixture suite through both installed packages and verify the exact routing, payload, and lifecycle behavior. See the [SDK parity plan](../docs/implementation/sdk-parity-plan.md).
  The installed Go module, Python wheel, and Python source distribution pass 106 typed operation fixtures and 15 recovery scenarios. Generated models expose every operation and media variant, including typed result representations, native completion metadata, and bounded reconciliation. The reference examples use the official clients through local HTTP.

- [x] [F115] (P1) Recover synchronous structured requests in the Python client.
  The caller selects bounded retries at client construction. After a lost response, the client reads the original key and returns its saved output when available. A confirmed transient failure permits another submission. All 241 Python tests passed. A Bulgarian consumer recovered both narration chunks from a controlled gateway after HTTP 504 and preserved their order and text.

- [x] [F114] (P1) Add opt-in retries for Go structured status reads.
  Set the retry policy when constructing the client. The SDK defaults to one
  attempt and offers the same retry policy to durable job schedulers. SDK race
  tests, the truncated HTTP response check, and all 15 CI gates passed.

- [-] [F113] (P2) Qualify Meta Muse Ember and Muse Wonder Standard offerings.
  Meta documents `muse-ember-1.0` and the preview `muse-wonder-1.0` through its pay-as-you-go Model API. Production offers the Muse Spark versions through the Meta connection. [Meta model selection](https://dev.meta.ai/docs/choose-a-model), [Muse Wonder availability](https://dev.meta.ai/docs/muse-wonder)
  Evaluate each exact Standard offering through the supported provider transport. Verify availability, reasoning controls, price tiers, and supported text behavior before activation. Record the preview lifecycle for Muse Wonder.
  The current Wonder model page records Model API availability. Exact Ember and Wonder both passed omitted and all six explicit live reasoning efforts with measured text usage. The source enables only their Standard text offerings. Focused HTTP tests cover exact dispatch, usage, private reasoning, and the Ember price boundary. The Meta model guide records receipts and rates. Final CI remains pending.

- [-] [F112] (P2) Qualify Eleven v4 and v4 Turbo for speech generation.
  The provider offers `eleven_v4` and `eleven_v4_turbo`. Production currently advertises v3 and v2-family speech models. [ElevenLabs launch](https://elevenlabs.io/docs/changelog/2026/9/28), [ElevenLabs model reference](https://elevenlabs.io/docs/overview/models)
  Verify the documented speech and dialogue endpoints for each exact model. Qualify the applicable voice settings, dictionary and continuity controls, timestamps, output formats, limits, and rates before exposing each offering.
  The authorized MediaOps key and a premade voice passed live verification. Official Text to Speech accepted both exact model IDs, and provider history confirmed the requested models. Each source offering passed a disposable proxy test for MP3, timestamped WAV, an owned alias dictionary, continuity, measured native character cost, and idempotent asset recovery. The temporary dictionary was archived. Both models reject language-specific normalization. The catalog and admission checks now declare that control per offering.
  Native HTTP dialogue with and without timestamps passed for Eleven v4. The Turbo dialogue WebSocket returned audio and a final frame. The source enables the qualified single-voice path. The [speech guide](../docs/provider-speech.md#eleven-v4-qualification) records exact receipts, current API price references, and the managed rating limit. B361 tracks a separate voice-preview origin mismatch. Final CI remains pending.

- [!] [F111] (P2) Qualify MiniMax M3.1 Flash through the existing connection.
  MiniMax documents `MiniMax-M3.1-Flash` and `MiniMax-M3` for its OpenAI-compatible API. The proxy has a disabled M3 candidate under F045 and no M3.1 Flash offering. [MiniMax Chat Completions guide](https://platform.minimax.io/docs/api-reference/text-openai-api)
  Verify the exact model, supported effort, media inputs, accounting, and context and output limits. Verify the existing M2 routes against account-visible availability before selecting a later default change.
  The source stages disabled `minimax/minimax-m3.1-flash` with exact upstream `MiniMax-M3.1-Flash`, the existing Chat Completions thinking profile, text and inline image input, and the provider's current list rates.
  Blocked: Neither documented local provider input contains a MiniMax key. The MiniMax Open Platform API Keys console prompted for sign-in in both checked profiles. Use the existing pay-as-you-go account, then qualify exact text, images, usage, and M2 entitlements. [MiniMax API Keys](https://platform.minimax.io/console/keys)

- [-] [F110] (P2) Qualify Gemini 4 Argon on project-scoped Vertex.
  Production exposes Gemini 4 Carbon, Neon, and Hydrogen through Vertex Project. Google Cloud documents `gemini-4-argon` and the Gemini Developer API documents its own Argon offering. [Google Cloud Argon reference](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/gemini/4-argon), [Gemini API Argon reference](https://aistudio.google.com/docs/models/gemini-4-argon)
  Verify exact dispatch through the project-scoped `generateContent` transport and test the synchronous token budget, reasoning, media inputs, structured output, and applicable prices. Qualify any Developer API offering separately.
  The previous billed Vertex project accepted the saved LLM Proxy Vertex key. All seven exact Argon cases passed through a disposable tenant, covering omitted, low, medium, and high effort, schema, PNG, and WAV. The project-scoped offering is enabled with a 32,768-token synchronous output limit and the dated Global Standard prices. The [Vertex guide](../docs/vertex-gemini.md) records the receipts. Final CI remains pending.

- [-] [F109] (P1) Qualify current Kimi K3.1 Pro routes.
  Kimi lists `kimi-k3.1-pro` and `kimi-k3.1-pro-highspeed`. The proxy currently offers `kimi-k3` and three K2 routes. [Kimi model list](https://platform.kimi.ai/docs/models)
  Verify the standard and Highspeed account grants, exact thinking and media contract, supported limits, and each price schedule. Qualify each offering before public discovery.
  The existing Moonshot account listed both exact models. Each passed connection verification, omitted, low, high, and max effort, and inline PNG through a disposable tenant with measured usage. Both source offerings are enabled through the existing Chat Completions transport. The [provider catalog guide](../docs/provider-catalog.md) records exact selectors and qualification. Final CI remains pending. [K3.1 guide](https://platform.kimi.ai/docs/guide/kimi-k3-1-pro-quickstart)

- [-] [F108] (P1) Add GPT Image 2.6 Sunburst and Flare.
  OpenAI recommends `gpt-image-2.6-sunburst` and `gpt-image-2.6-flare` for image generation and edits. Production currently exposes GPT Image 2 for those operations. [OpenAI image generation guide](https://developers.openai.com/api/docs/guides/image-generation)
  Qualify both exact models through the implemented image operations. Verify supported quality controls, image formats, usage, price evidence, and durable result recovery. M031R owns the GPT Image 2 cutover.
  Both exact models passed live Images generation and editing, image download and decoding, and idempotent result recovery. The requests exercised `xhigh` and `max`, PNG, JPEG, and WebP. Exact model request counts and measured token metering are covered by the focused local usage fixtures. The source enables both image offerings. The request execution guide records receipts, pricing, and the failed live usage-summary filter. Final CI remains pending.

- [-] [F107] (P1) Qualify Grok 4.7 through xAI Responses.
  xAI offers `grok-4.7` for text and image input, reasoning, functions, and structured output. The proxy lacks an exact 4.7 offering. M031R subsequently qualified the earlier 4.6 candidate under F048. [xAI model reference](https://docs.x.ai/developers/models/grok-4.7), [xAI release notes](https://docs.x.ai/developers/release-notes)
  Verify exact synchronous Responses dispatch, reasoning controls and private output, including the encrypted reasoning item, and the current price tiers. Prove caller tools, structured output, image handling, and text continuation before activation.
  Exact Grok 4.7 passed key verification, omitted and all four explicit efforts, measured usage, ordered images, schema output, caller-function round trip, and bounded stateless text continuation. Local tests cover encrypted reasoning exclusion and the exact 200,000-token price boundary. The route is enabled in source. The Grok guide records receipts and the semantic text fixture used after the fixed-phrase probe. Final CI remains pending.

- [-] [F106] (P1) Qualify Claude Sonnet 5.5, Opus 5.5, and Fable 5.2.
  Anthropic lists `claude-sonnet-5-5`, `claude-opus-5-5`, and `claude-fable-5-2` as current Claude API models. Production already advertises Haiku 5.5 and earlier Fable, Opus, and Sonnet offerings. [Anthropic models overview](https://platform.claude.com/docs/en/models/overview)
  Verify each exact Messages model, API version, reasoning and supported controls, structured output, image inputs, usage, and standard prices. Qualify Sonnet 5.5 first as the recommended Sonnet 4.5 successor. M024 owns the dated Sonnet 4.5 cutover.
  All three exact workspace models passed Messages key verification, omitted and all five explicit efforts, ordered image inputs, measured usage, and schema output. Focused HTTP and catalog tests pass exact dispatch, control and price metadata, and discovery. The three models are enabled in source. The Claude guide records request receipts and pricing. Final CI remains pending.

- [ ] [F105] Add opt-in PII filtering for tenant text requests.
  Goal:
  Let tenants configure how the proxy handles personally identifiable information (PII) in text requests and let callers add protection for a single request.

  Requirements:
  - Let LLM Proxy own the list of supported identifier types and their detection rules. Let authorized users choose one mode and the types it applies to in tenant settings. An enabled mode requires at least one supported type.
  - Offer an editable preset containing the initial supported types. Show its contents before activation and save the explicit selections. Make newly supported types available for tenants to opt into.
  - Default to Off. Warn reports matches for the selected types and sends the original text. Mask replaces those matches with typed placeholders such as `[EMAIL_1]` and reuses the same placeholder for a repeated value within a request. Redact removes those matches entirely.
  - Accept an optional request policy with one active mode and one or more supported types, such as Mask for email addresses. Apply the saved tenant policy when the option is omitted and for types outside the request selection. When both policies select a type, apply the stronger mode in descending order of Redact, Mask, and Warn. Scope the request option to the current request.
  - Report the applied mode and match count for each selected type in HTTP response headers and MCP result metadata. Keep match values and placeholder mappings in request memory. Limit filter diagnostics and retained detection records to modes and counts by type, request identifiers, and fixed error codes.
  - Inspect normalized provider-bound text, including conversation history and effective system instructions, before dispatch. When the effective policy enables filtering, return a typed error before dispatch or billable work if inspection fails or the request includes an unsupported input. Publish supported routes and coverage for structured-output schemas, caller tools, provider web search, and attachments. Define the first release around request text and document the separate media and response boundaries.
  - Use the accepted effective policy for provider attempts and continuations and report it for retained results. Include the request policy in idempotent request identity and preserve distinct original inputs that mask to the same text.

  Proposed first release:
  - Carry the optional request policy in a shared HTTP request header and a typed MCP text tool input.
  - Use one in-process Go detector for native text, OpenAI-compatible Chat Completions and Responses, and MCP text generation. Start with email addresses, documented phone formats, checksum-validated payment card numbers, and formatted U.S. Social Security numbers. Document the supported formats and explain that detection can miss PII. [Go regexp](https://pkg.go.dev/regexp)
  - Evaluate self-hosted contextual detection for personal names and street addresses as a separate qualification. Measure precision and recall by identifier type and added p95 latency on synthetic prompts. [Presidio Analyzer](https://presidio.dataprivacystack.org/analyzer/)

  Validation:
  - Set the tenant to Mask with only email addresses selected. Verify that the provider receives an email placeholder and the original phone number from the same request. Verify that the summary covers the selected type. Check invalid selections and verify that a saved preset retains its selected types when the supported list grows.
  - Set the tenant to Off and request Mask for email addresses on one call. Verify the email placeholder and the saved Off behavior on the next call without the option. Cover mixed policies, including a request to mask emails alongside tenant rules for phone numbers and a stronger tenant rule for emails. Verify that invalid request options fail before dispatch and that changing the option under the same idempotency key returns a conflict.
  - Use synthetic inputs through the public interfaces and capture exact outbound requests at a local provider fixture. Cover all four modes, no matches, repeated values, system instructions, tenant isolation, HTTP and event-stream metadata, MCP metadata, and rejected inputs with zero provider calls or billable attempts.
  - Verify retry, continuation, and replay behavior. Assert that filter diagnostics and retained detection records contain only the documented metadata. Complete independent design and implementation reviews and the applicable final CI gate.

- [x] [F104] {F100} Qualify Gemini 4 Carbon through project-scoped Vertex.
  Goal: Make `gemini-4-carbon` selectable through a customer's Vertex AI Project connection.
  Requirements: Use the exact Google global `generateContent` route, the 32,768-token synchronous output limit, the combined 1,048,576-token budget, and the documented `low`, `medium`, and `high` efforts. Publish the global Standard PayGo schedule with its December 1, 2026 price change.
  Progress: The local HTTP regression returned `unknown model: gemini-4-carbon` before the catalog change. The catalog now exposes the exact project offering. The disposable proxy passed seven live cases, including structured output, PNG and WAV input, and measured token usage. Local checks verify exact dispatch, rejection of unsupported effort and output size, the price boundary, and public discovery. Qualification evidence is in `docs/vertex-gemini.md`.
  Resolution: The focused protocol, browser, and installed Gateway checks passed. Pull request CI run 44990491143 passed all four jobs for the implementation in `79c3a486`.
  Implementation files: `configs/providers.yml`, `docs/vertex-gemini.md`, `internal/proxy/vertex_live_test.go`, `internal/proxy/vertex_test.go`, and `tests/capabilities_test.go`.

- [x] [F103] (P1) Add current OpenAI routes and retire general-purpose models before GPT-5.6.
  Goal: Make GPT-6 through GPT-6.2 explicitly selectable, including GPT-6.2 Sol for the authorized iRoom comparison, and apply the approved GPT-5.6 cutoff.
  Requirements: Add gpt-6-sol, gpt-6.1-sol, gpt-6.1-terra, gpt-6.2-astra and gpt-6.2-sol; audit gpt-6-astra and gpt-6-luna. Keep GPT-5.6 and GPT-6 routes. Remove gpt-4o-mini, gpt-4o, gpt-4.1, gpt-5-mini, gpt-5, gpt-5.5 and gpt-5.5-pro. Map mini selections to gpt-6-luna, standard selections to gpt-6.2-sol and pro selections to gpt-6.2-astra in a bounded version-18 ORM startup transaction. Preserve supported explicit efforts and omission; reject incompatible inherited efforts before any write. Update global/provider/new-tenant/verification defaults and the image Responses parent to gpt-6.2-sol. Preserve historical usage, accepted-request identities, credentials, prompts, timestamps and unrelated catalog entries. Declare exact documented efforts, limits and Standard price tiers; retain unknown cache-retention prices on new routes.
  Deliverables: Catalog declarations, bounded model-only cutover, table-driven public HTTP/discovery/rejection/price-boundary tests, ORM startup and rollback tests, accepted-request reconciliation evidence, and the current-route guide.
  Validation: Focused checks passed for exact route selection, documented efforts, images with strict schema, usage headers, price boundaries, startup migration and rollback, and original-request readback. Browser checks passed for current model selection, discovery, and hosted requests. Final `make ci` passed all 15 gates with 100.0% Go statement coverage and 188 frontend browser tests.

- [x] [F102] Add owned-order continuation for Paddle checkout links.
  Goal: Open the existing customer transaction through an application-specific checkout page.
  Requirements: Require an HTTPS `payments.checkout_url`; send native `checkout.url` with the server funding order; capture and remove query candidates before external scripts; preserve the candidate through sign-in; verify order ownership, exact retained transaction, and eligible state through existing APIs; preserve single-attempt creation and server-only funds verification.
  Validation: Reproduce the missing behavior through HTTP and browser entry points. Run focused payment, configuration, browser, and lint checks. Keep independent review and final CI under primary ownership. SDK publication and consumer dependency adoption remain separate delivery gates.
  Progress: Added the required server checkout URL and native per-order dispatch. Early browser capture removes both query parameters before external scripts. Continuation checks ownership and exact retained transaction without another order. Signed-out and signed-in resume, completed status, malformed and duplicate queries, mismatches, foreign ownership, callback-only funding rejection, and financial flow passed through the normal runtime. Payment Go checks, Go lint, frontend lint, four payment/service browser scenarios, two cache/module browser checks, formatting, and diff checks passed. Initial tests used an ignored workspace for the reviewed SDK source; that workspace was removed after published dependency adoption. Architecture review identified three continuation defects. Browser regressions reproduced each defect. Corrections reject unsanitized SDK query initialization, preserve unrelated intents and original retry keys, retain temporary failures with a retry control, and keep unrelated active checkout open for terminal status. The complete payment/service browser suite passed eight cases. A later review found a created-order snapshot race; its browser regression failed before the correction. Preparation now retains the link for retry. Five focused review browser cases, frontend lint, and diff checks passed after the last correction. Independent architect rereview found no remaining actionable findings. The reviewed SDK is published and adopted as utils v0.20.0. Final CI exposed stale static-module assertions and production payment inheritance in the ordinary browser fixture. Updated the assertions and explicitly disabled payments in ordinary management scenarios; payment scenarios retain their local processor configuration. Focused Go, four shared-UI browser cases, and OpenAPI Pages checks passed; independent review found no actionable issue. Final CI then exposed a history-pagination assumption after more than 50 shared orders. Deterministic real-API pagination reproduced the failure while direct paid status and the original uncertain key remained correct. Test synchronization now uses terminal continuation status, historical actions follow UI pagination, and no-extra-order checks compare complete paginated ID sets. A gated initial response covers helper startup timing. All nine payment/service cases pass after the last correction (48.7s), frontend lint and diff checks pass, and independent rereview is clear. Final application CI passed.
  Final validation: Local `make ci` passed all 15 gates in 958 seconds with exact 100.0% Go statement coverage, 190 frontend browser tests, and all 19 authenticated browser cases. Source content was unchanged throughout the gate.


- [!] [F101] (P1) Configure and qualify live Paddle checkout for a paid pilot.
  Goal: Make the real LLM Proxy funding checkout ready through the approved production Paddle account.
  Requirements: Verify current account/domain approval and supplier identity; configure a dedicated live product, one-time USD 5 funding price, client token, server credential, notification destination and secret; preserve other applications; wire production inputs through the selected manifest; use durable checkout and webhook hosts; validate signed fulfillment and exact financial conservation.
  Progress: Authenticated live UI/API confirm MPR Lab seller 287367, account `slr_01kgtaq3a0qyht2skncvt4hkem`, with all onboarding steps completed. Created product `pro_01m7tvgx960ptsks35fjqcws1e` and one-time USD 5 external-tax price `pri_01m7tvjahkr1qcax59g9cn2e7j`. After action-time approval, created the dedicated API key (expires 2027-02-17), public client token and 12-event webhook `ntfset_01m7tw0kqx1ehna0eg98b6fj7q`. The three payment inputs are stored in the manifest-selected private environment file. At setup, the live destination was paused and the checkout domain awaited approval. F102 owns authenticated continuation; utils F105 is published as v0.20.0 and adopted through normal dependency resolution. Production config, manifest wiring, and public purchase disclosures are prepared. The operator selected unrestricted authenticated funding. Independent review has no remaining actionable findings; focused payment, browser, lint, lifecycle and Governor checks pass. Final application CI passed all 15 gates in 958 seconds with 100.0% Go coverage, 190 frontend and 19 authenticated browser cases; code content was unchanged during the run. F102, B342 and B343 are complete. That preparation checkpoint preceded production deployment and live purchase validation.
  Validation: Start with relevant public-entrypoint checks, complete independent review before financial-boundary changes, validate actual live checkout/fulfillment/replay/reconciliation/isolation/backup, and run required final CI at the selected checkpoint. Preserve source publication and production rollout gates.
  Review follow-up: B344 through B351 passed final application CI. Release v1.12.17 reached production with checkout closed. Paddle approved `llm-proxy.mprlab.com`. The dedicated live destination is active, and LLM Proxy verified and durably accepted a signed `transaction.created` event for a customerless draft. Paddle confirmed the draft was canceled with zero payments. The production configuration now enables checkout for the approved authenticated funding pilot.
  Audit update (2026-12-07): Live Paddle reads show `llm-proxy.mprlab.com` approved on November 21 and the dedicated destination active. The destination delivered all six of its events on the first attempt. The only transaction for the funding price is the canceled November 22 verification draft, so no live purchase has occurred. The production webhook route is registered. Unauthenticated probes cannot show whether the running API has checkout enabled. A local run of the current source against the Paddle sandbox created the server transaction, completed a test-card checkout, and credited 500 cents once from the actual completion evidence (USD 5.44 gross, USD 0.44 tax). Replay and out-of-order state events produced no other funding effect.
  Blocked: The operator must deploy the checkout configuration. The payer must then complete a real purchase for signed fulfillment, exact credit and receipt, replay, isolation, reconciliation, and backup validation.


- [x] [F100] Qualify Gemini 4 Neon and Hydrogen through project-scoped Vertex.
  Goal:
  Offer Gemini 4 Neon and Hydrogen through customer-owned Google Cloud projects.
  Requirements:
  - Require a customer API key and an explicit Google global project URL.
  - Use the native Vertex codec and synchronous route limits.
  - Qualify each exact offering through an isolated proxy and tenant before source activation.
  Deliverables:
  The `vertex-project` provider, both exact offerings, public HTTP and browser coverage, and the qualification record in `docs/vertex-gemini.md`.
  Validation:
  Both models returned HTTP 404 through the projectless Express endpoint. The project-scoped run used the existing billed project and a disposable tenant. Connection verification and assignment passed. Both models passed all eight live cases, including reasoning, structured output, media, and measured usage. Both offerings are enabled in source. Focused catalog, protocol, browser, and tenant and runtime credential isolation checks passed. The first final CI run passed Go coverage at 100.0 percent and rejected a browser fixture that expected 19 providers. The corrected 20-provider assertion passed its focused browser check.
  Resolution: The released `github.com/tyemirov/utils` v0.20.0 pin in `go.mod` and `go.sum` provides `billing.PaddleTransactionInput.CheckoutURL` and resolves the F102 build error. The full local CI receipt for the F100 and F102 implementation at `d512687d` checked all 15 gates in 958 seconds with 100.0% Go statement coverage. The recorded CI inputs match that revision except for the issue tracker and Paddle evidence prose. On November 21, the focused Paddle HTTP, project-scoped Gemini, provider catalog and installed Gateway tests passed. The newer combined GitHub run 44885580628 failed in `TestRootCommandRunsConfiguredProxyFromConfigFile` on the previous GPT-4.1 catalog-position assertion. The current F103 fixture uses GPT-6.2 Sol and passed the focused rerun. The combined source remains subject to F103 validation. The production public catalog still omits both Vertex Project routes.
  Implementation files: `configs/providers.yml`, `internal/proxy/provider_types.go`, `internal/proxy/vertex_test.go`, `internal/proxy/vertex_live_test.go`, `cmd/cli/root_test.go`, `tests/capabilities_test.go`, `tests/e2e/management-ui.spec.js`, `tests/e2e/brand-icons.spec.js`, `site/assets/llm-proxy/js/brandIconManifest.js`, `docs/provider-model-icons.md`, and `docs/vertex-gemini.md`.

- [-] [F099] (P1) Enforce operator-controlled qualification attempt budgets.
  Goal: Bound catalog-priced qualification work for one existing tenant and retain every paid attempt without creating customer billing resources.
  Requirements: Use an explicit operator policy and separate durable receipts. Reserve before each generation dispatch, including retries and continuations; settle complete usage and retain uncertain reservations. Isolate other tenants, explicitly attribute paid connection verification, freeze prices and policy identity, preserve state across restart or policy changes, and fail closed on missing initialized storage. Provide sanitized operator inspection and close only fully reconciled budgets. Keep credentials and content outside receipts.
  Validation: Independent architecture reviews resolved actionable findings. Focused HTTP/CLI, concurrency, uncertainty, restart, pricing, attribution, race, and static checks pass; all new guard functions reach 100% statement coverage in the focused profile. Introduced executable wiring has no uncovered blocks. The exact five-route policy passes startup validation with explicit Singapore prices. Full CI remains pending.

- [-] [F098] (P1) Declare current economical OpenAI and Anthropic candidates and activate qualified Cerebras support.
  Goal: Prepare truthful catalog routes for the TellTale provider-selection experiment.
  Requirements: Declare exact GPT-6 Luna and Haiku 5.5 for explicitly authorized qualification with context-dependent prices and current controls. Activate archived-qualified Cerebras Qwen 3.8 27B while explicitly keeping the Alibaba offering for that model disabled. Activate Gemini Developer Flash-Lite for its distinct existing-tenant qualification; retain separate live-unqualified status until acceptance passes. Preserve provider-owned credentials and generic codecs.
  Validation: Focused catalog, price-boundary, protocol, activation, and public-projection checks pass. Updated stale discovery expectations to distinguish synchronous Developer Flash-Lite from pollable Gemini routes and include the newly enabled media declarations. Final CI remains pending.
  CI corrections: The first PR qualification found the canonical origin sum above global admitted capacity and a raw public-config placeholder mismatch. Capacity now reserves the exact 736-origin sum with global active unchanged at 32. Public rendering derives literal inactive budget configuration through one shared helper. The canonical HTTP capacity check, clean browser checks, Pages artifact, and real Docker Pages build pass; independent review is clear.

- [x] [F097] (P1) Add Cerebras Qwen 3.8 27B through the shared text boundary.
  Goal: Support a matched TellTale Plot-to-Story benchmark through the official LLM Proxy client.
  Requirements:
  - Declare the exact Cerebras offering, current controls, limits, prices, and private connection inputs in the canonical catalog.
  - Preserve supported strict JSON Schema output through Chat Completions and reject unsupported schemas before dispatch.
  - Retain provider-reported input, output, and reasoning usage for successful and failed attempts; preserve unknown usage.
  - Verify connections with the authenticated read-only model endpoint.
  - Keep production activation and paid benchmark execution separate from implementation acceptance.
  Validation: Real HTTP service and official-client qualification with local provider fixtures, negative controls, independent review, and final `make ci`.
  Resolution: Added the data-defined offering and generic schema admission and Chat Completions encoding; local official-client and protocol checks pass. Independent reviews resolved actionable findings.
  Validation passed: Final `CI=1 make ci` completed all 15 gates with 100.0% Go statement coverage after all benchmark analysis, documentation, review, and cleanup were complete. Two live Cerebras runs reached drafting but supplied no accepted Story; source activation remains disabled and separate from implementation acceptance.

- [x] [F096] (P0) Add strict Qwen 3.8 Flash structured generation.
  Goal: Support TellTale planning and Story contracts through the existing DashScope Responses route.
  Requirements:
  - Enable native strict JSON Schema for the exact `qwen3.8-flash` offering.
  - Reject schema requests with media before dispatch because Alibaba downgrades multimodal schema enforcement.
  - Preserve server schema validation, structured request identity, terminal incomplete failures, and measured usage.
  - Keep other Qwen offerings and normal text continuation unchanged.
  Validation: Public HTTP tests with a local provider protocol server, focused Make checks, and final CI.
  Production qualification and consumer default activation are separate operations.
  Resolution: Added exact-offering schema admission, text-only validation, SDK discovery, and public capability rendering.
  Validation passed: both Flash targets, protocol acceptance, hosted clients, frontend lint, browser regression, and final hosted CI 43562093954.
  Independent design and final source reviews found no remaining actionable findings.


- [!] [F095] (P0) Activate qualified Qwen 3.8 offerings in production.
  Goal:
  Complete production activation and exact-tenant acceptance independently from F050's repository implementation.
  Requirements:
  - Prioritize Qwen 3.8 Flash on Alibaba through the verified Singapore workspace.
  - Use the existing TellTale tenant `managed-13f5fc612c3fac74f219d0bd483286be` under the verified signed-in owner.
  - Publish committed, validated source through the canonical repository lifecycle; keep unrelated pending edits under their owners' control.
  - Deploy the exact workspace admission allocation before saving a production connection to that origin.
  - Create or reuse the account-owned Alibaba connection and explicitly assign it to TellTale.
  - Preserve the existing TellTale client key. Use an authorized private input for native production acceptance.
  - Verify exact Flash dispatch, text, declared images, usage, request IDs, discovery, and the selected tenant routing after deployment.
  - Record a tenant default change explicitly; source catalog activation alone preserves existing defaults.
  - Verify the exact model grant and complete text, reasoning, and declared media qualification before enabling each remaining disabled offering. Verify retained qualification evidence for the already advertised offerings.
  - Run the applicable repository validation after each later source activation change.
  Deliverables:
  - Exact release and deployment identities, account connection and tenant assignment, and safe production acceptance evidence.
  - Per-model activation state in `docs/qwen-flash-production.md` or a linked operational record.
  Qualification snapshot before Git finalization (2026-11-13):
  - Flash passed five live reasoning cases and ordered PNG/JPEG input with measured usage and is enabled in source.
  - The other four candidates are implemented and disabled; their model grants and live qualification remain pending.
  - Chrome confirmed TellTale exists with two connections and an existing client key; the account has no Alibaba connection.
  - At qualification completion, the selected source changes were uncommitted. Separate TypeSafe and governance work remains outside this release scope.
  - The user subsequently approved manual Qwen/Alibaba source finalization, release preparation, and publication. Production rollout remains the operator's next phase.
  - The private existing TellTale client key has not been selected for native API acceptance.
  Validation:
  - Retain deployed API and website release markers, exact tenant identity, and authenticated Flash request IDs and measured usage.
  - Keep local protocol coverage, live provider qualification, and deployed tenant acceptance as distinct evidence.
  Audit update (2026-11-28): Public production discovery matches the source catalog and advertises `dashscope/qwen3.8-flash` and `dashscope/qwen3.8-27b`. The other three DashScope Qwen 3.8 candidates remain disabled. Cerebras advertises a separate 27B offering. This confirms public route activation. TellTale connection assignment, exact model access, and paid request evidence still require authenticated tenant acceptance. [Production capabilities](https://llm-proxy-api.mprlab.com/api/public/capabilities)
  Runbook: `docs/qwen-flash-production.md`.
  Implementation history: F050. This activation issue does not reopen completed development work.
  Blocked: Native TellTale acceptance awaits selection of its existing private tenant client-key input and verification of the Alibaba connection and its tenant assignment.

- [-] [F094] (P0) Add supported Qwen 4 application access.
  Goal:
  Add an exact Qwen 4 model through a provider contract that supports application backends.
  Requirements:
  - Establish the exact model identifier, lifecycle, service eligibility, region, endpoint, credential scope, quotas, and prices before implementation.
  - Confirm an access period suitable for the intended production lifetime.
  - Keep preview evaluation separate from production model selection.
  - Implement the selected protocol, reasoning controls, output budget, usage, and declared media contract from current primary sources.
  - Keep the candidate disabled until the required qualification passes.
  - Record activation, release, publication, deployment, and production acceptance in the operational runbook.
  Deliverables:
  - A supported provider and model contract with dated primary sources.
  - Exact catalog metadata, protocol implementation, public integration coverage, and qualification instructions.
  Validation:
  - Cover the selected request and response contract through public entry points before implementation.
  - Run focused integration checks and the applicable final CI gate after application changes.
  - Qualify provider connectivity separately from local protocol coverage.
  Evidence (2026-11-13):
  - Alibaba documents only `qwen4-max-preview` for Qwen 4; Token Plan access requires separate credentials and an endpoint.
  - Pay-as-you-go access is unsupported. The preview ends at 24:00 on 2026-11-25 (UTC+8), followed by model retirement.
  - The configured pay-as-you-go inventory and public production catalog contain no Qwen 4 offering.
  - The inspected Together, Fireworks, Novita, SiliconFlow, and DeepInfra listings did not establish a durable Qwen 4 production route.
  - Source: https://www.alibabacloud.com/help/en/model-studio/qwen4-max-preview.
  - Source: https://www.alibabacloud.com/help/en/model-studio/token-plan-overview.
  Audit update (2026-11-28): Alibaba now documents `qwen4-max` on pay-as-you-go Model Studio in Singapore with International deployment scope and OpenAI-compatible Responses. Alibaba retired `qwen4-max-preview` and routes its calls to the standard offering. The supported application contract permits catalog and protocol work. Verify the selected workspace's exact model access before live qualification. [Qwen4-Max model reference](https://www.alibabacloud.com/help/en/model-studio/qwen4-max), [Model Studio Responses API](https://www.alibabacloud.com/help/en/model-studio/compatibility-with-openai-responses-api)
  The configured Singapore workspace authorized invocation. The qualification key's custom scope initially omitted `qwen4-max` and both API routes returned HTTP 403 with `Access denied by API-Key restrictions.` On November 28, the user approved adding `qwen4-max` to the key's Access Model Scope. The console confirmed the five selected models after saving. [Alibaba API key error reference](https://www.alibabacloud.com/help/en/model-studio/error-code-start)
  The disposable proxy passed exact `dashscope/qwen4-max` text with omitted, `low`, `high`, and `xhigh` reasoning, ordered PNG/JPEG input, and strict text-only JSON Schema with a conflicting prompt. All six requests returned HTTP 200 and consistent measured usage. `configs/providers.yml` enables the exact offering with supported reasoning, images, schema, limits, and Singapore International prices. Focused catalog, dispatch, management profile, media-limit, and schema tests pass. The [current Qwen guide](../docs/qwen-current-models.md#qwen4-max) records the receipts and operator activation. Final CI and production acceptance remain pending.

- [ ] [F093] (P2) Add the cost-efficient Qwen 3.7 Flash candidate.
  Priority update:
  The user selected Qwen 3.8 and Qwen 4 on 2026-11-13. This cost alternative follows F050 and F094.
  Goal:
  Make `qwen3.7-flash` available through the existing Singapore DashScope connection after qualification.
  Requirements:
  - Use the existing synchronous `dashscope_responses` transport and the exact upstream identifier.
  - Add a disabled candidate until text, reasoning, and declared image qualification pass.
  - Confirm the current protocol, context limits, output limits, and distinct reasoning controls from official sources.
  - Record every Singapore input tier and its output price with the source date.
  - Keep the selected tenant defaults unchanged until an explicit model selection.
  - Restrict advertised capabilities to those implemented by the selected codec.
  - Keep provider tools, video input, caching, and structured output outside this candidate unless separately implemented and qualified.
  Initial contract:
  - Use a 1,000,000-token context window and a 131,072-token visible output maximum.
  - Accept `max_tokens` from 16 through 131,072 through the existing Responses mapping.
  - Leave reasoning controls undeclared until the provider-specific Qwen 3.7 effort mapping passes qualification.
  - Start text qualification with omitted reasoning effort.
  - Distinguish visible output limits from billed reasoning tokens in usage acceptance.
  - Verify the effective Responses input bound and truncation behavior before accepting maximum-context requests.
  - Qualify ordered image inputs before the image capability enters active discovery.
  Deliverables:
  - Add the exact model, offering, controls, limits, and conditional USD prices.
  - Add public HTTP tests for exact dispatch, reasoning, usage, continuation, images, and input rejection.
  - Add catalog tests that exclude the candidate from active discovery before qualification.
  - Update the current Qwen documentation and live qualification instructions.
  Validation:
  - Run the new public integration tests before production edits and retain their expected failure.
  - Run focused catalog, DashScope, and image-limit targets after implementation.
  - Run `make ci` after the last application change.
  - Run the candidate text and image targets with the matching Singapore workspace inputs.
  Evidence:
  - On 2026-11-13, official Singapore prices were $0.030 input and $0.130 output per million tokens through 32K input.
  - The next tiers were $0.10/$0.40 through 256K and $0.20/$0.80 through 1M input tokens.
  - A 10,000-input and 1,000-output request costs $0.00043 before discounts or free quota.
  - Sources: https://www.alibabacloud.com/help/en/model-studio/qwen3-7-flash and https://www.alibabacloud.com/help/en/model-studio/model-pricing.
  - The authenticated 2026-11-13 inventory confirms the exact selector and its context and output limits.
  - The Responses effort table lists distinct Qwen 3.8 levels but does not establish the Qwen 3.7 mapping.

- [x] [F091] (P1) Expose tenant-owned hosted financial receipts.
  Goal: Let applications read existing hosted reservations and immutable settlement evidence with their own tenant key.
  Requirements:
  - Resolve requests by idempotency key or retained request ID.
  - Preserve exact charges, posted cents, retained price identity, and explicit financial states.
  - Keep financial reads separate from provider execution and reconciliation.
  - Preserve tenant isolation after execution payload deletion.
  Deliverables: Public API, official SDK reads, OpenAPI schema, documentation, and protocol tests.
  Validation: Exercise real hosted admission, settlement, interrupted recovery, tenant isolation, and payload deletion through HTTP.
  Validation: The public HTTP and SDK tests passed under the race detector. All 30 Python protocol checks and mypy passed.
  Validation: OpenAPI contracts, hosted funds regression, go vet, and diff checks passed. Each new Go API and SDK function has full statement coverage.
  Resolution: Added tenant-only financial reads, exact original receipts, SDK types and methods, schemas, and documentation.
  Independent review found an SDK response identity gap. Both SDKs now reject a different addressed receipt; actual HTTP regressions passed.
  Independent final review accepted F091 with no remaining material findings.
  Evidence: `proxy-financial-stage-a-*` logs in the iRoom signal profile implementation output. Final shared stack CI remains at F092 completion.

- [x] [F092] (P1) {F091} Bind hosted execution to application quotes.
  Goal: Reserve an enforceable quoted maximum before structured and image processing.
  Requirements:
  - Bind quotes to the exact tenant, request, processing digest, retained prices, currency, maximum, and expiration.
  - Consume reservations atomically before dispatch without a second hold.
  - Retain financial receipts independently of execution payloads.
  - Settle known processing failures separately from application assessments.
  Deliverables: Quote resources, bound dispatch, SDK methods, durable recovery, and protocol tests.
  Validation: Verify zero provider calls during quote and read operations, exact binding, retries, expiry, failures, and reconciliation.
  Resolution: Added immutable quote resources, atomic native and image consumption, retained financial proof, and Go and Python clients.
  Validation result: Public protocol, migration, recovery, SDK, browser, and independent reviews passed.
  Full `make ci` passed all fifteen gates with 100.0% Go statement coverage and no uncovered blocks.
  Live provider processing and production activation remain separate.

- [ ] [F090] (P1) Add Amazon Bedrock Mantle BYOK access with cross-account IAM roles.
  Goal:
  Let tenants use Amazon Bedrock Mantle through a provider connection that charges their own AWS account.
  Requirements:
  - Add a Bedrock Mantle provider definition and exact model offerings to the provider catalog.
  - Include Gemma 4 models that AWS documents as available in the selected region.
  - Give each provider connection a unique external ID for its IAM role.
  - Show a one-click AWS CloudFormation template that creates the customer IAM role.
  - Restrict the role trust to the MPR Lab AWS principal and the connection external ID.
  - Restrict inference access to the customer project, selected models, and region.
  - Request only the customer role ARN and AWS region during connection setup.
  - Use AWS STS AssumeRole to get temporary credentials for each provider connection.
  - Sign requests with AWS Signature Version 4 and use the Bedrock Mantle OpenAI-compatible endpoint.
  - Keep long-lived customer AWS keys out of the connection setup.
  - Keep customer AWS charges separate from LLM Proxy prepaid provider access and platform charges.
  - Show connection status and clear errors for invalid role trust, permissions, region, and model access.
  - Let tenants remove their connection. Explain how to revoke access in AWS.
  - Confirm that the provider and model terms permit the proposed BYOK service before public activation.
  Deliverables:
  - Add the provider catalog entries, AWS authentication, transport, and connection setup.
  - Add the CloudFormation template and tenant setup instructions.
  - Document AWS billing ownership, permission scope, and role revocation.
  Validation:
  - Exercise role assumption, signed requests, model selection, and response handling through the public API.
  - Verify external ID isolation, access denial, expired credentials, tenant separation, and role revocation.
  - Verify provider failures and streaming responses with a controlled upstream service.
  - Complete separate live AWS acceptance with customer authorization.
  - Run the applicable repository tests and document checks.
  Open Decisions:
  - Confirm the first model list and AWS regions from official AWS sources.
  - Decide whether connection tests can send a billable inference request.

- [x] [F088] (P2) Update prepaid provider access and financial data automatically.
  Goal: Give customers current access and financial data without manual Refresh actions.
  Requirements:
  - Replace Hosted access labels with clear prepaid provider access labels.
  - Keep account creation beside its billing context.
  - Remove all customer Refresh actions from access, balance, payments, usage, and charges.
  - Update visible data every 30 seconds and when the application returns to the foreground.
  - Preserve tenant selection, drafts, selected records, and visible collection pages.
  - Stop updates when the component disconnects or the session ends.
  - Show read failures and recover on the next automatic update.
  Validation: Use browser timers and real management HTTP endpoints. Verify errors, drafts, and lifecycle cleanup.
  Progress: Controlled browser timers verify updates, failure recovery, draft preservation, loaded pages, foreground focus, and component removal.
  Logs: `/tmp/llm-proxy-f088-before.log`, `/tmp/llm-proxy-f088-after.log`, and `/tmp/llm-proxy-new-annotations-blackbox.log`.
  Files: `automaticUpdates.js`, `connectionDashboard.js`, `prepaidBalance.js`, `paymentHistory.js`, and `usageJournal.js`.
  Browser scenarios: `hosted-access.spec.js`, `hosted-payments.spec.js`, and `hosted-service.spec.js`.
  Documents: `docs/tenant-connections.md`, `docs/hosted-billing.md`, and `.mprlab/TERMINOLOGY.md`.
  New event contracts: None. The application uses the existing management REST resources and funding event.
  Resolution: Prepaid provider access and financial data update automatically every 30 seconds and on foreground focus. Drafts and visible pages remain available.
  Final validation: `make ci` passed all 14 gates with 100.0 percent Go statement coverage.
  Final log: `/tmp/llm-proxy-annotations-ci-accepted.log`.
  Browser evidence: Chromium at viewport widths from 320 to 1440 pixels. All 165 frontend and 11 real management scenarios passed.


- [x] [F089] (P2) Filter public routes with labeled capabilities and modalities.
  Goal: Replace the task icon strip with one clear capability control group.
  Requirements:
  - Keep Proprietary and Open weights controls.
  - Put All capabilities, Tools, Web search, Reasoning, and available media capabilities in the same control row.
  - Keep Input and Output selectors.
  - Remove the independent task filter state and icon strip from the public route header.
  - Filter exact provider offerings through the selected capability and modalities.
  - Preserve route details, keyboard actions, and narrow layouts.
  Validation: Use browser checks for text, media, empty results, and viewport widths from 320 to 1440 pixels.
  Progress: Labeled feature and media controls pass exact-offering, modality, keyboard, and static-renderer checks.
  A screenshot review found clipped labels at 320 pixels. The layout check now measures each control.
  Initial layout error: A control ended at 413.73 pixels in a 390-pixel viewport.
  Logs: `/tmp/llm-proxy-f089-before.log`, `/tmp/llm-proxy-f089-after.log`, and `/tmp/llm-proxy-new-annotations-focused.log`.
  Initial renderer error: The HTML test expected the former `Additional capabilities` group and button attributes.
  Corrected renderer checks pass in `/tmp/llm-proxy-f089-renderer-after.log`.
  Files: `constants.js`, `routingTree.js`, `landing.css`, `scripts/render_public_site.mjs`, `management-ui.spec.js`, `public-site-renderer.spec.js`, and `README.md`.
  New event contracts: None.
  Resolution: Labeled weight, feature, and media filters share the public route controls with Input and Output.
  Final validation: `make ci` passed all 14 gates with 100.0 percent Go statement coverage.
  Final log: `/tmp/llm-proxy-annotations-ci-accepted.log`.
  Browser evidence: Chromium at viewport widths from 320 to 1440 pixels. All 165 frontend and 11 real management scenarios passed.


- [x] [F087] (P1) Configure and qualify the LLM Proxy Paddle sandbox.
  Resolution:
  - Authenticated API and dashboard checks confirmed the Marco Polo Research Lab sandbox account, supplier details, active client token, and dedicated product, USD 5 price, and notification destination.
  - Saved and reloaded the LLM Proxy HTTPS default checkout link. A new unpaid application order opened actual Paddle Checkout for the correct USD 5 item and granted no funds.
  - Actual funding, delayed confirmation, signature rejection, signed delivery, replay, partial and full refunds, isolation, two-order reconciliation, and restored financial backup passed. One 500-cent grant and two reversals leave zero funds and no unresolved payment events.
  - B334 through B341 and I323 corrections passed focused checks, applicable independent review, and final full CI. Detailed evidence is in `docs/evidence/paddle-sandbox-2026-11-19.md`.
  - Temporary runtimes and browser tabs are closed. The owned sandbox destination is paused; a continuing paid pilot requires durable hosting and the live launch checklist.
  Status:
  - On 2026-09-23, the operator moved sandbox setup and actual qualification to this separate follow-up issue.
  - This issue does not block F069 or F070 development completion.
  Evidence:
  - Read-only Paddle sandbox requests succeeded with the API key from `/Users/tyemirov/Development/PoodleScanner/configs/.env.ps`.
  - The file also contains sandbox client-token and webhook-secret inputs. Their values were not copied or disclosed.
  - The September 23 inspection found active PoodleScanner, Hecate, and Crossword products, with no active LLM Proxy product or USD 5 funding price.
  - At that inspection, no listed notification destination targeted LLM Proxy; the destinations belonged to other application flows.
  - Hecate uses RevenueCat for browser Paddle commerce. F069 uses the existing direct Paddle approach from PoodleScanner.
  - The API checks did not establish the platform supplier or the canonical Paddle account identity.
  Goal:
  Configure separate LLM Proxy sandbox resources and retain evidence from actual processor scenarios.
  Requirements:
  - Confirm the platform supplier and Paddle account identity before configuration.
  - Reuse the existing authorized sandbox account and shared Paddle client.
  - Create a distinct LLM Proxy product and an active one-time USD 5 funding price.
  - Keep the USD 5 funding minimum and permit spending down to USD 0 without a subscription.
  - Configure the LLM Proxy checkout origin and a notification destination for `/api/payments/paddle/events`.
  - Use the secret for that notification destination. Do not reuse another application's webhook secret or product identifiers.
  - Select a sandbox client token from the same account and an isolated managed database.
  - Record the private configuration path and non-secret account, product, price, and notification identifiers.
  - Keep sandbox records separate from production. Keep production payments disabled.
  - Use the actual sandbox procedure in `docs/hosted-billing.md`.
  Validation:
  - Complete checkout, signed notification, delayed confirmation, replay, refund, reversal, and reconciliation scenarios.
  - Retain the source revision, scenario results, processor references, and expected financial totals without credentials.
  - Run `make qualify-paddle-sandbox` and distinguish actual results from controlled protocol evidence.
  - Preserve the existing F069 and F070 controlled acceptance and CI requirements.
  Final validation: Final local `make ci` passed all 15 gates in 799 seconds, with exact 100.0% Go statement coverage, 188 frontend browser cases, and all 13 authenticated browser cases.

- [ ] [F086] (P1) Compare models on tenant tasks before a model change.
  Goal:
  Help tenants evaluate a candidate model with their own requests before they change the selected model.
  Requirements:
  - Place a `Compare models` action beside the model selection controls in the tenant dashboard.
  - Start with the current model and one candidate model.
  - Identify each exact model and provider offering separately.
  - Let the tenant supply sample requests and define the expected results.
  - Execute the same requests through both selected routes with explicit, supported settings.
  - Show the two answers beside each other for each request.
  - Show task results, response time, request errors, and available cost evidence.
  - Distinguish tenant judgments from automatic checks and provider execution failures.
  - Show cases where the candidate fails a check that the current model passes.
  - Record request settings, route identities, execution dates, sample counts, and individual results.
  - Label estimated cost separately from measured usage and confirmed charges.
  - Show unavailable cost evidence explicitly.
  - Use the canonical catalog and applicable price conditions for cost estimates.
  - Keep the public price display owned by F036 separate from this tenant workflow.
  - Save each result under the tenant in a dedicated `Comparisons` page.
  - Let the tenant reopen results and run a new evaluation after a model update.
  - Retain the original dated results when the tenant runs a new evaluation.
  - Require an explicit tenant action before the selected model changes.
  - Start with a results table and individual answers.
  - Show summary charts only for comparable measurements with visible sample counts, settings, units, and scoring rules.
  - Add a small public demonstration that links to the working tenant workflow after implementation.
  Deliverables:
  - Implement the dashboard action, execution workflow, result view, and saved results page.
  - Define task scoring, request limits, repeat counts, and result retention before implementation.
  - Protect tenant requests and results with the existing tenant access controls.
  - Document the workflow and the limits of each metric.
  Validation:
  - Do a test of both routes with identical sample inputs through the public application interfaces.
  - Do a test of supported settings, invalid inputs, provider errors, unavailable costs, and failed task checks.
  - Verify saved results survive reload and remain inaccessible to other tenants.
  - Verify the selected model changes only after the tenant chooses that action.
  - Verify keyboard use, readable results, and no horizontal page overflow at desktop and mobile widths.
  - Verify charts and tables agree with their individual results and sample counts.
  - Run the applicable integration tests and `make ci` after application changes.
  Context:
  The user requested P1 on September 22, 2026.
  A Reddit response requested task checks when providers change. This is one feedback signal, not measured demand.
  Source: https://www.reddit.com/user/MarcoPoloResearchLab/comments/1wmhonq/comment/pbchgot/
  Presentation reference: https://artificialanalysis.ai/


- [x] [F085] (P2) Show all connection models without a task selection.
  Requirements: Start the dashboard with no task filter selected. Show all models that the selected connection supports.
  Requirements: Show only filters for tasks in the complete connection inventory. Permit removal of the final selection.
  Requirements: Preserve available selections on connection changes. Show all models when no selection remains.
  Requirements: Keep AND matching for selected tasks. Derive default actions from the selected model capabilities.
  Validation: Check selection, search, connection changes, and default actions through the browser. Run final CI.
  Evidence: `/tmp/model-filters-f085-initial.log` records one initial task selection where the test expects zero.
  Evidence: `/tmp/model-filters-f085-focused.log` records five successful browser checks.
  Validation: Initial CI passed 151 browser tests but found an obsolete automatic-selection assertion in the dashboard integration test.
  Evidence: `/tmp/model-filters-ci.log` records expected `true` and actual `false` for the Transcribe button.
  Validation: The corrected test passes in `/tmp/model-filters-blackbox.log`.
  Resolution: The dashboard shows all connection models without a task selection. Filters use the complete connection inventory.
  Validation: Final CI passes all 14 gates, including 151 frontend tests, seven integration browser tests, and 100.0 percent Go coverage.
  Evidence: `/tmp/model-filters-ci-final.log`. Event contracts are unchanged.


- [x] [F084] (P2) {I279} Filter model tasks with independently selectable buttons.
  Goal: Select one or more tasks through compact buttons and show models that support every selected task.
  This change replaces the single-task dropdown introduced by I279.
  Requirements:
  - Replace the task dropdown with a visible group of compact toggle buttons in the dashboard and public explorer.
  - Reuse the task vocabulary and modality icons from I279.
  - Keep Text generation, Image generation, and Image understanding distinct in labels and accessible descriptions.
  - Show a task button only when the selected connection has at least one model that supports that task.
  - Determine button visibility from the connection's complete model inventory before applying task intersections or search filters.
  - Start with Text as the only pressed task button when Text is available.
  - If Text is unavailable, select the first available task in the canonical task order.
  - Keep at least one task button pressed whenever task buttons are available.
  - If the connection has no model tasks, show an empty state without task buttons.
  - Let each button toggle independently while preserving at least one selection.
  - If the user activates the final pressed button, keep that button pressed.
  - Update the model list immediately after each selection change, without an Apply action or page reload.
  - Use AND matching across selected tasks.
  - With Text and Images pressed, show only offerings that support both text generation and image generation.
  - Match all selected tasks on the same exact model and provider offering.
  - Combine task selections with the existing search, provider, input, output, and other applicable filters.
  - Keep input and output matching within one task on the same offering, as defined by I279.
  - Preserve selected task filters when their combination has no results.
  - When the connection changes, remove unavailable task selections and preserve the remaining selections.
  - If no selection remains, select Text when available, otherwise select the first available task.
  - Update the visible buttons, pressed states, and model list together after a connection change.
  - Show an explicit empty result and retain controls that let the user revise the selection.
  - Keep filter changes separate from tenant assignments and saved model defaults.
  - Show each selected task's input/output direction separately on matching cards or their details.
  - Preserve task-specific default controls when multiple tasks are selected.
  - Use `aria-pressed`, keyboard activation, visible focus, and accessible descriptions for each toggle button.
  - Make the button group wrap cleanly at desktop and mobile viewport widths.
  Deliverables:
  - Update shared filter state, dashboard controls, public explorer controls, and current discovery documentation.
  - Add browser coverage for individual toggles, combined selections, the final pressed button, and empty results.
  Validation:
  - Verify initial Text selection, Images alone, and Text plus Images.
  - Select Images with Text pressed and verify the model list immediately shows their intersection.
  - Release Text with Images pressed and verify the model list immediately shows image generation offerings.
  - Activate Images as the final pressed button and verify that its pressed state and results remain unchanged.
  - Verify the same selection rules with mouse, keyboard, and touch input.
  - Exclude a model with text generation on one provider and image generation only on another provider.
  - Exclude vision-only offerings from a Text plus Images selection.
  - Verify combined task and input/output filters without combining incompatible task directions.
  - Verify that an empty intersection retains the selected buttons until the user changes them.
  - Verify that unsupported task buttons are absent rather than disabled.
  - Switch between text-only, image-only, multimodal, and resource-only connections and verify the available buttons.
  - Verify that connection changes preserve available selections and remove unavailable selections.
  - Verify Text selection when available and first-task selection when Text is unavailable.
  - Verify that search results and empty task intersections do not remove otherwise supported buttons.
  - Verify that a connection without model tasks shows an empty state without task buttons.
  - Verify keyboard and touch operation, pressed-state announcements, and readable layouts at narrow widths.
  - Verify that filtering causes no assignment or model default mutation.
  - Run the applicable repository validation after the final implementation change.
  Resolution: 2026-09-22.
  - Replaced the single-task dropdown with toggle buttons in `modelTasks.js`, the dashboard, and the public explorer.
  - Selections use AND matching on the same offering with Text pressed first and one pressed button kept.
  - Connection changes preserve available selections and remove unavailable selections.
  - Updated dashboard and explorer browser coverage, documentation, and styles.
  - `make ci` passed all 14 gates, including 150 frontend browser tests and 100.0% Go statement coverage.
  - Changed prose and `git diff --check` passed.
  - Event contracts: The existing connection context event and public API contracts remain unchanged.

- [ ] [F081] (P1) {I277} Create and retain tenant API keys for later retrieval.
  Goal: Make API access available when a tenant is created and through a permanent tenant action.
  Requirements:
  - Create the tenant and its initial API key in one durable operation.
  - Make creation retries return the same tenant and key without duplicate resources.
  - Store the recoverable key encrypted on the server with the current credential encryption facilities.
  - Authorize key retrieval through the authenticated tenant owner's management session.
  - Show a tenant creation result with `Copy API key`, connection status, and an example request.
  - Keep API access available when the tenant has no connection or model default.
  - Provide permanent `Reveal`, `Copy`, and `Replace key` actions in tenant API access.
  - Retrieve the same key after dialog closure, page reload, and a new authenticated browser session.
  - Keep the key masked until an explicit reveal or copy action.
  - Clear revealed keys from browser memory when the access view closes or the session ends.
  - Exclude raw keys from browser persistent storage, logs, traces, and usage records.
  - Make key replacement explicit and revoke the replaced key when the replacement succeeds.
  - Report creation, retrieval, and replacement failures with actionable messages.
  Open Decisions:
  - Define the bounded transition for existing digest-only keys, whose original values cannot be recovered.
  - Preserve existing access until the owner explicitly replaces an existing key.
  Deliverables:
  - Update tenant creation, key storage, management endpoints, browser controls, and public contract tests.
  - Update the OpenAPI contract, applicable clients, and tenant API access documentation.
  Validation:
  - Verify atomic creation and retry behavior through the management API.
  - Verify retrieval after server restart and through a new authenticated browser session.
  - Verify owner access and rejection of another account or an expired session.
  - Verify key replacement, old-key rejection, and continued access with the replacement key.
  - Verify the flow with and without a connection or model default.
  - Verify that persisted ciphertext and captured logs contain no raw key.
  - Run the applicable repository validation after the final change.

- [ ] [F082] (P1) {F081} Return distinct tenant configuration errors for generation requests.
  Goal: Distinguish valid tenant access from missing generation configuration.
  Requirements:
  - Accept a valid tenant key independently of connection and model readiness.
  - Return `tenant_connection_required` when a generation request has no required tenant connection.
  - Give the error an actionable message that directs the owner to assign a connection.
  - Define distinct errors for a missing model default and rejected provider credentials.
  - Keep invalid tenant authentication distinct from tenant configuration errors.
  - Define HTTP statuses, error precedence, and response fields in the canonical API contract.
  - Apply the configuration errors consistently across applicable generation entry points and official clients.
  - Reject missing configuration before provider dispatch.
  - Preserve successful explicit provider and model requests when no model default is needed.
  Deliverables:
  - Update request validation, error responses, OpenAPI, applicable clients, and tenant configuration documentation.
  Validation:
  - Verify invalid keys, no connections, an unassigned requested provider, and missing required defaults.
  - Verify rejected provider credentials through a controlled upstream response.
  - Verify that missing configuration causes zero provider requests.
  - Assign a connection and the required default, then verify success with the same tenant key.
  - Verify successful explicit routes without a saved default.
  - Run the applicable repository validation after the final change.

- [ ] [F083] (P1) {F082} Retain actual connection attribution for request details and reporting.
  Goal: Show which connection each request actually used, including after tenant assignments change.
  Requirements:
  - Record the request ID, tenant ID, connection ID, connection version, provider, model, outcome, and usage.
  - Capture the resolved connection when execution selects its route.
  - Retain the connection identity for each provider attempt when one request has multiple attempts.
  - Keep historical attribution unchanged after connection rename, replacement, reassignment, or deletion.
  - Record rejected requests with their request ID, tenant identity when known, and error code.
  - Leave connection attribution empty when rejection occurs before connection selection.
  - Exclude tenant keys and provider credentials from attribution records.
  - Show the actual connection in request details and support connection-based usage reporting.
  - Restrict request details and reports to the authorized account and tenant scope.
  Deliverables:
  - Update request tracing, durable usage records, reporting contracts, and application request details.
  - Document connection identity, version semantics, and historical reporting behavior.
  Validation:
  - Send requests through two connections and verify their separate attribution and usage totals.
  - Change the tenant assignment and verify that earlier requests retain their original connection identity.
  - Rename or replace a connection and verify historical attribution remains intact after server restart.
  - Verify concurrent requests, failed attempts, and configuration rejections.
  - Verify account isolation and the absence of raw credentials in traces and reports.
  - Verify rendered request details and connection reporting through automated browser tests.
  - Run the applicable repository validation after the final change.

- [ ] [F080] (P1) Add Kimi web search through the current Moonshot search APIs.
  Goal: Let callers use `web_search=true` with supported Moonshot model offerings.
  Evidence (2026-09-20): `README.md` defines search as an optional Boolean request field. Only selected OpenAI offerings support it.
  Evidence: `configs/providers.yml` declares four Kimi offerings without `web_search: true`.
  Evidence: `internal/proxy/provider_registry.go` rejects search requests when the selected offering has no search capability.
  Evidence: `internal/proxy/openai_compatible_chat.go` returns caller function calls. It has no search execution path.
  Evidence: This investigation checked source code and official documentation. It made no live Moonshot API calls.
  Evidence: The current Kimi guide describes separate REST endpoints for Web Search Basic, Web Search Pro, and URL Fetch.
  Evidence: The built-in search guide gives October 20, 2026 as the retirement date for `$web_search`.
  Sources:
  - https://platform.kimi.ai/docs/guide/best-practices-for-web-search
  - https://platform.kimi.ai/docs/guide/use-web-search
  - https://platform.kimi.ai/docs/pricing/websearch
  Requirements:
  - Keep `web_search` as the canonical Boolean request field. Keep omission and `false` disabled.
  - Use the current standalone REST APIs under the existing Moonshot provider connection.
  - Select one search execution contract before implementation. Use `/v1/tools/search_pro` as the proposed default for answers with sources.
  - Define how the proxy produces search queries and supplies results to the selected Kimi model.
  - Declare transports, credentials, limits, and supported offerings in the provider catalog.
  - Reuse the model-free service contract from F079 when the search endpoints need service declarations.
  - Keep provider search execution separate from caller tools. Retain caller ownership of caller function execution.
  - Define request controls for result count, timeout, sites, and date range where the selected endpoint supports them.
  - Define total call and context limits. Keep source titles and URLs in the model input and final answer.
  - Define empty-result, malformed-response, authentication, rate-limit, timeout, and cancellation behavior.
  - Record search charges separately from model token usage across all calls for one request.
  - Use current REST contracts only. Exclude the retiring built-in tool and alternative compatibility paths.
  - Update capability discovery, request documentation, and client examples together.
  - Define supported combinations with caller tools, structured output, and image input before capability activation.
  Open Decisions:
  - Confirm the search endpoint, query policy, public controls, and supported Kimi offerings during implementation design.
  - Decide whether URL Fetch is necessary for the initial answer workflow.
  Cost evidence: Basic costs USD 0.002 per successful call with results. Pro costs USD 0.003 under the same condition.
  Cost evidence: Fetch costs USD 0.002 per successful call with nonempty content. Failed or empty responses have no search charge.
  Cost evidence: Model token charges remain separate. Examine current provider prices before implementation.
  Deliverables: Catalog declarations, search execution, usage records, public documentation, and integration tests.
  Validation:
  - Start with failing HTTP integration tests through `POST /v2` and a local Moonshot protocol server.
  - Examine enabled search, disabled search, unsupported offerings, source links, error responses, cancellation, and usage totals.
  - Make sure that disabled search causes no search API calls.
  - Make sure that search execution obeys call limits and preserves caller tools and reasoning messages.
  - Run `make ci` after the final application change.
  - Record live provider qualification separately when paid calls are authorized. Keep source acceptance separate from deployment.

- [x] [F079] (P1) Declare model-free provider services in the shared catalog.
  Goal: Execute provider services that do not select a model through the current durable operation API.
  Evidence: MediaOps alignment, dictionary creation, composition upload, stem separation, and account mutations include requests without a model.
  Evidence: The current operation API requires a model and resolves only model offerings.
  Requirements: Add typed service bindings within the existing provider definition in `configs/providers.yml`.
  Requirements: Reuse provider fields, connection authority, transports, controls, limits, admission, artifacts, and recovery.
  Requirements: Select a declared service only when the request omits a model. Reject undeclared routes and invalid model combinations.
  Requirements: Do not add fake model identifiers or a second provider definition.
  Requirements: Define exact operation, input, output, and price contracts before each native adapter.
  Requirements: Include available service bindings in public, tenant, and management discovery without adding model families.
  Requirements: Update both official clients, OpenAPI, and the browser resource presentation.
  Deliverables: Implement ElevenLabs forced alignment as the first native service through the existing provider connection.
  Resolution: Added model-free service bindings under the existing provider hierarchy and native ElevenLabs forced alignment.
  Resolution: Public, tenant, and management discovery, both clients, MCP, and browser views use this catalog contract.
  Resolution: Alignment preserves timing and loss artifacts, shared account authority, provider usage, cancellation state, and recovery without resubmission.
  Validation: Initial tests rejected omitted models and missing service discovery. HTTP, MCP, client, and browser corrections pass.
  Validation: CI exposed adapter-map mutation during router construction and one uncovered decoder rejection. Both corrections pass.
  Validation: Final CI passes all 14 gates in 345 seconds with 100.0 percent Go coverage, 146 frontend tests, and seven real-server browser tests.
  Evidence: `/tmp/llm-proxy-f079-ci-complete.log` records final source validation.
  Files: `configs/providers.yml`, provider service and alignment modules, durable operation and usage modules, both clients, OpenAPI, browser views, and public tests.
  Contract: An omitted operation model selects only a declared service. Discovery includes `services`. Model routes retain exact model selection.
  Contract: This source result does not establish deployment, client publication, native provider qualification, or MediaOps consumer acceptance.
  Runtime evidence (2026-12-09): The deployed public catalog returned HTTP 200 and listed ElevenLabs `audio_alignment`. With the gateway origin and API key configured in the running MediaOps release `26.1204.110104`, `GET /model/v1/capabilities` returned HTTP 200 without the ElevenLabs `audio.align` service. ElevenLabs diagnostics returned `404 provider_diagnostics_not_found`. The MediaOps and Creative Director development keys produced the same result.
  Consumer handoff: MediaOps I105 switches its alignment workflow to this service. Verify the ElevenLabs connection assignment for the tenant that MediaOps uses. Creative Director I016 verifies the caller path through MediaOps.
  Validation: Start with failing public HTTP and browser tests.
  Validation: Prove one connection across model offerings and services, a second catalog identity, exact dispatch, and no retry of uncertain mutations.
  Validation: Complete local CI and preserve separate native provider and consumer acceptance records.


- [x] [F078] (P1) Add decimal controls to the provider catalog.
  Goal: Describe bounded voice settings in the same YAML contract as integer, Boolean, and enum controls.
  Requirements: Add the `number` control kind with finite minimum and maximum values.
  Requirements: Preserve integer constraints for integer controls. Reject invalid ranges before runtime construction.
  Requirements: Project exact decimal bounds through public discovery, tenant discovery, and the website build.
  Validation: Start with failing public catalog and website tests. Verify the generated OpenAPI contract and final CI.
  Deliverables: Typed control bounds, catalog validation, public contract, renderer, and tests.
  Initial results: The catalog and website rejected the new number kind. Integer controls silently truncated decimal bounds under B238.
  Progress: Focused HTTP, tenant-client, immutable-snapshot, and browser tests now pass.
  Initial results: CI required Go formatting in two files. Formatting is corrected.
  Resolution: One control schema now supports decimal ranges through YAML, HTTP discovery, the tenant client, and the website build.
  Validation: Final `make ci` passed all 14 gates in 354 seconds with 100.0 percent Go statement coverage.
  Validation: All 145 frontend tests and seven local browser tests passed. No new event contract was added.

- [x] [F077] (P1) Add catalog bindings for provider resources.
  Goal: Expose provider resources through the same provider definition and account connection as model operations.
  Requirements: Add typed resource bindings for voices, history, dictionaries, metadata, quotas, and reusable elements.
  Requirements: Reference provider transports and shared fields. Reject dangling references and unsupported compositions at YAML load time.
  Requirements: Keep model offerings separate from provider resources. Do not invent model identifiers for account operations.
  Requirements: Define each public resource schema before its adapter implementation under F026 or F027.
  Validation: Verify discovery, tenant isolation, credential replacement, and a second provider identity through public entry points.
  Deliverables: Typed YAML bindings, registry projection, public resource contracts, and integration tests.
  Progress: Typed resource bindings now share provider transports and connection fields. Resource-only providers need no model offering.
  Progress: Voice discovery uses the explicit binding. Public and tenant catalogs expose declared resource kinds.
  Progress: Public tests prove connection replacement, detachment, tenant isolation, and a second provider identity.
  Progress: OpenAPI and both official clients use the current discovery shape. Resource, catalog, Dictator, media, and client-contract tests pass.
  Initial results: Two CLI fixtures omitted the new resource array. Corrected fixtures pass the CLI component.
  Initial results: The website parser rejected the resource array. Updated parsing passes 140 frontend tests.
  Initial results: A resource-only browser fixture exposed a model-family requirement in connection setup.
  Progress: The corrected form saves a resource-only connection, shows Voices, and preserves it after reload without fake models.
  Resolution: Resource bindings use shared provider transports and connections. Discovery and connection setup support resources without model offerings.
  Validation: Final `make ci` passed all 14 gates in 347 seconds with 100.0 percent Go statement coverage.
  Validation: All 140 frontend tests and seven local browser tests passed. No new event contract was added.

- [x] [F076] (P1) Add catalog verification for media-only providers.
  Goal: Support media-only account connections without duplicate providers or fake text models.
  Evidence: The account verifier selects a text route or the separate Dictator protocol case.
  Requirements: Add one typed verification binding inside each existing provider definition.
  Requirements: Reference declared transports and shared connection fields. Reject dangling references and unsupported compositions at YAML load time.
  Requirements: Use read-only upstream verification where available. Keep paid generation outside routine connection verification.
  Requirements: Keep provider identity independent of capability type. Do not create separate media provider aliases.
  Requirements: Keep model offerings separate from provider resources. Do not invent model identifiers for account operations.
  Validation: Exercise account creation, credential replacement, revocation, tenant isolation, and browser discovery through public entry points.
  Validation: Prove a second provider identity through catalog data and connection values without production code changes.
  Deliverables: Typed YAML schema, shared registry projection, connection verification, and public integration tests.
  Progress: Schema version 5 requires an explicit verification binding for every provider. Version 4 is rejected.
  Progress: The `json_resource` codec uses authenticated GET with bounded response size and request duration.
  Progress: Public HTTP tests prove two media-only provider identities, credential rotation, rejection, and owner isolation.
  Progress: A real browser creates and reloads a media-only connection through the catalog-defined field and verification route.
  Initial results: CI exposed stale protocol, Gemini, and image fixture bindings. The corrected fixtures pass their component targets.
  Initial results: A later CI run lost a Go standard-library cache file. The MCP component and final CI passed on repeat.
  Resolution: Explicit verification now shares each provider definition, credential fields, and connection lifecycle.
  Validation: Final `make ci` passed all gates with 100.0 percent Go statement coverage, 135 frontend tests, and seven local browser tests.
  Files: Provider catalog schema, registry, protocol definitions, account verifier, shared fixtures, HTTP tests, browser tests, and catalog documentation.
  Event contracts: No changes.

- [x] [F075] (P1) Expose provider routes through the Anthropic Messages client protocol.
  Goal:
  Let a customer use an Anthropic-compatible client with any catalog provider route.
  Make the public Anthropic interface a protocol adapter over the existing provider-neutral completion coordinator.
  Keep this issue independent from F074. This issue does not add Jev or change the Jev typed-decision contract.
  Research:
  - The current public client registry exposes OpenAI Chat Completions, OpenAI Responses, model listing, and transcription routes.
  - The current public registry does not expose `POST /v1/messages`.
  - The current `anthropic_messages` implementation is an upstream provider codec.
  - An upstream codec does not provide an Anthropic-shaped public client interface.
  - The public adapter must translate one Anthropic request into the canonical completion request.
  - The public adapter must translate one canonical result into an Anthropic Message response.
  - The Anthropic Messages API uses `model`, `max_tokens`, and `messages` as core request fields.
  - The Anthropic Messages API returns `id`, `type`, `role`, `content`, `model`, `stop_reason`, and `usage` fields.
  - The Messages API is stateless. The caller sends the conversation history with each request.
  - The official Messages documentation defines content blocks, tools, streaming events, and error behavior.
  - Source reference: `https://platform.claude.com/docs/en/build-with-claude/working-with-messages`.
  Requirements:
  - Add a public `POST /v1/messages` route.
  - Register the route through the existing `ClientProtocolAdapter` registry.
  - Add a dedicated Anthropic client protocol adapter near the current public client adapters.
  - Keep public protocol translation separate from upstream provider transport selection.
  - Reuse the existing tenant authentication, request identifiers, limits, timeout, usage, and accounting flow.
  - Accept the authentication headers required by the selected Anthropic client contract.
  - Map public Anthropic authentication to the existing tenant authentication policy.
  - Never use a customer authentication value as an upstream provider credential.
  - Parse the request into a typed Anthropic request model.
  - Require `model`, `max_tokens`, and a non-empty `messages` list.
  - Use the current provider and model selection contract without adding provider-specific selection branches.
  - Support user and assistant messages with string or typed content blocks.
  - Support text blocks in the first release.
  - Support image, tool-use, and tool-result blocks only when the canonical route declares each capability.
  - Support the top-level `system` field only when the selected route accepts system instructions.
  - Map `temperature`, `top_p`, `top_k`, and `stop_sequences` through explicit canonical fields.
  - Reject an unsupported request field before provider dispatch.
  - Do not silently drop an Anthropic request field.
  - Map `tools` and `tool_choice` to the canonical tool contract.
  - Return tool calls as Anthropic `tool_use` content blocks.
  - Accept caller tool results as Anthropic `tool_result` content blocks.
  - Keep tool execution in the caller. The proxy only transports and normalizes tool calls.
  - Map structured output controls only when the canonical route declares structured output support.
  - Map reasoning controls only when the canonical route declares reasoning support.
  - Reject media, tools, structured output, reasoning, and other controls that the route does not declare.
  - Use provider catalog capabilities as the single feature support matrix.
  - Dispatch the canonical request through the existing completion coordinator.
  - Keep the existing upstream `anthropic_messages` codec separate from the public adapter.
  - Return the canonical Anthropic Message shape for `stream: false`.
  - Include a proxy-owned message identifier and the selected model identifier.
  - Preserve content block order and stable tool-use identifiers.
  - Normalize available input and output token usage into the Anthropic usage shape.
  - Define one result for routes that cannot report a required usage field.
  - Return the proxy request identifier in the response headers.
  - Encode failures as the canonical Anthropic error envelope.
  - Map validation, authentication, authorization, model, rate-limit, provider, and timeout failures to Anthropic error types.
  - Keep provider credentials, raw provider payloads, and internal routing data out of customer responses.
  - Keep provider credentials, raw provider payloads, and internal routing data out of request logs.
  - Support `stream: true` with the documented Anthropic server-sent event shape.
  - Emit the documented `message_start`, content-block, `message_delta`, and `message_stop` events in order.
  - Encode text deltas and tool-input JSON deltas with the documented event fields.
  - Emit an Anthropic error event when a stream fails after headers are sent.
  - Use the existing buffered-SSE behavior for routes without native upstream streaming.
  - Document buffered streaming so clients do not expect token-level latency from every route.
  - Return an `Allow` header and the canonical Anthropic error for unsupported methods.
  - Keep the existing OpenAI client routes unchanged.
  - Do not add a legacy `/v1/complete` route, compatibility alias, or provider fallback.
  - Keep model discovery on the existing model-list route unless a separate Anthropic model-list contract is approved.
  Deliverables:
  - A typed Anthropic client request, content block, tool, response, stream event, and error model.
  - A public Anthropic protocol adapter that uses the canonical completion coordinator.
  - A registered `POST /v1/messages` route with method and error handling.
  - OpenAPI schemas for the request, response, stream events, and error envelope.
  - Documentation for Anthropic SDK configuration, authentication, model selection, supported fields, and buffered streaming.
  - A capability table that maps Anthropic request controls to catalog capabilities.
  - Integration fixtures for each active upstream provider protocol family.
  - Integration tests that send the same Anthropic request through multiple provider routes.
  - Integration tests for text, tools, media, structured output, reasoning, streaming, and error paths.
  - Tests that prove unsupported capabilities fail before an upstream request is sent.
  - Tests that prove the existing OpenAI client routes remain operational.
  - A provider qualification procedure for every enabled route that uses this client protocol.
  Validation:
  - Run the repository test target with the public HTTP server and real route registry.
  - Run the repository lint target.
  - Run the repository CI target.
  - Send a non-streaming Anthropic request through each active provider protocol family.
  - Verify the response has the Anthropic Message type, role, content, stop reason, and usage fields.
  - Send a streaming Anthropic request through each route that declares streaming support.
  - Verify the event order and final usage in the Anthropic stream.
  - Send a tool request and verify the returned `tool_use` block.
  - Send the matching tool result and verify the next completion includes the caller result.
  - Send an unsupported capability and verify no upstream request occurs.
  - Send invalid, unauthenticated, unauthorized, unknown-model, rate-limited, and provider-failure requests.
  - Verify each failure has the Anthropic status and error shape.
  - Verify customer credentials and raw provider payloads do not appear in logs or responses.
  - Verify OpenAI Chat Completions and OpenAI Responses acceptance tests still pass.
  - Run provider qualification against the live provider routes required by the deployment policy.
  Decisions:
  - Accept version `2023-06-01` and one tenant key in either `x-api-key` or `Authorization: Bearer`. Reject beta headers.
  - Accept text, inline base64 user images, caller tool-use blocks, and text tool results. Use `output_config.format` for JSON Schema and `output_config.effort` for named reasoning on eligible offerings.
  - Render unavailable or partial token counts as zero on the Messages wire. Emit token headers for complete measurements and retain the underlying evidence in accounting.
  - Buffer SSE until the coordinator finishes. The protocol covers Messages creation. Files, Batches, token counting, prompt caching, citations, and computer-use endpoints remain outside this contract.
  Resolution:
  The registered Messages adapter shares the canonical coordinator and tenant authorization. The OpenAPI request schema enforces the supported fields before dispatch. Independent review approved the runtime and hosted replay behavior. Local qualification passed for 10 protocol compositions in JSON and SSE, 76 enabled text offerings across 15 providers in SSE, and Anthropic TypeScript SDK 1.17.0 with both tool continuation and stream assembly. The catalog startup test verifies that an offering cannot declare a stop control its codec cannot serialize. [Client protocol guide](../docs/client-protocols.md#connect-an-anthropic-client)

- [x] [F074] (P1) Expose the TypeSafe System One API for Jev with TypeScript SDK acceptance.
  Goal:
  Expose the TypeSafe API one-to-one at `POST /v1/systemone`.
  Use TypeSafe as the first upstream provider.
  Permit other upstream providers through the same public API in future work.
  Decisions:
  - The user confirmed that exact TypeSafe API behavior controls differences in SDK validation.
  - Use the TypeSafe System One API as the public contract.
  - Use the official `@typesafe-ai/sdk` TypeScript SDK for consumer acceptance.
  - Keep the existing TypeSafe request syntax and response syntax.
  - Keep TypeSafe as the only required upstream provider for the first implementation.
  - Add other providers later through internal protocol adapters.
  - Close F074 when the implementation and deterministic validation pass.
  Research:
  - TypeSafe uses synchronous `POST https://api.typesafe.ai/v1/systemone` with bearer authentication.
  - The TypeScript SDK provides `TypeSafeClient.systemOne()` and typed question helpers.
  - The TypeSafe API defines model selection, state, questions, assets, answers, usage, errors, and experimental headers.
  - The TypeSafe console provides API key management at `https://console.typesafe.ai/keys`.
  - Vercel and OpenRouter are possible future upstream providers. Each provider needs separate protocol qualification.
  - The TypeSafe System One Adapter executes evaluations through OpenAI or Anthropic. It is a separate model-backed evaluator.
  - Sources: `https://docs.typesafe.ai/api/system-one`, `https://api.typesafe.ai/openapi.json`, and `https://docs.typesafe.ai/sdk/javascript`.
  - Additional sources: `https://docs.typesafe.ai/introduction/quickstart`, `https://vercel.com/ai-gateway/models/jev`, and `https://openrouter.ai/typesafe`.
  - Adapter source: `https://github.com/typesafe-ai/system-one-adapter-python`.
  Requirements:
  - Expose `POST /v1/systemone` as a separate public endpoint.
  - Match the TypeSafe HTTP method, path, request fields, response fields, status codes, and error schemas.
  - Match the TypeSafe content types and documented headers, including experimental feature headers.
  - Match the TypeSafe rules for required fields, optional fields, omitted values, null values, and unknown fields.
  - Accept `model`, `state`, `questions`, and `assets` as the TypeSafe API defines them.
  - Match the TypeSafe schemas for Choice, Score, Noul, and Box questions and their answers.
  - Keep the TypeSafe rules for structured instructions, criteria, image assets, and experimental opt-in.
  - Keep answer identifiers, typed values, probabilities, confidence, model identity, and usage in the TypeSafe response shape.
  - Keep public usage fields unchanged. Record normalized usage separately for internal accounting.
  - Accept the proxy tenant bearer key with the TypeSafe `Authorization: Bearer` syntax.
  - Authorize the tenant request before an upstream call.
  - Select the upstream provider from the tenant configuration and requested model.
  - Keep provider selection outside the public request body.
  - Use the selected provider connection credentials for the upstream request.
  - Use the TypeSafe wire API for production requests. Verify consumer acceptance with the official TypeScript SDK.
  - Pin the SDK version during implementation and verify its serialization, response parsing, retries, and cancellation behavior.
  - Keep credentials, model selection, and request context separate for each tenant request.
  - Keep SDK execution on the server. Keep provider credentials outside browser code and the provider catalog.
  - Keep the internal adapter interface narrow and independent of the selected upstream provider.
  - Let future adapters translate provider protocols while the public TypeSafe contract stays unchanged.
  - Require verified request and response fixtures before a future provider route becomes available.
  - Keep each provider's credentials, endpoint, terms, prices, usage mapping, and catalog identity separate.
  - Select adapter code through the declared transport and protocol components.
  - Register the TypeSafe publisher, Jev family, model records, offerings, defaults, limits, and prices in `configs/providers.yml`.
  - Obey TypeSafe model-name rules without a new public provider/model syntax.
  - Keep internal provider identities and broker details outside public payloads unless the TypeSafe schema defines those fields.
  - Return documented TypeSafe result fields without a proxy response wrapper.
  - Use TypeSafe error schemas for local validation and authentication failures.
  - Keep upstream error status codes and documented error fields. Remove credential values from error content.
  - Keep provider secrets, request content, and raw response bodies outside logs and usage views.
  - Add provider connection fields and API key setup links without catalog credential values.
  - Keep this endpoint separate from text completion paths and `textRouteAdapter`.
  - Use the upstream synchronous lifecycle without a new public decision resource or retrieval endpoint.
  - Add no mandatory idempotency key or result retention contract beyond the TypeSafe API.
  - Add no automatic provider fallback or free-text reconstruction of typed Jev answers.
  - Keep the System One Adapter separate from Jev offerings. Treat SDKs as client libraries, not provider identities.
  - Use a separate feature issue for any future System One Adapter implementation.
  Deliverables:
  - Add the TypeSafe-compatible endpoint and its TypeScript SDK acceptance test.
  - Add internal provider selection that permits future upstream adapters without public API changes.
  - Add the required catalog, protocol composition, connection management, and capability discovery support.
  - Document the exact TypeSafe wire contract in `docs/openapi.yaml`.
  - Add Go and Python client methods for this endpoint with the same wire contract.
  - Add a Jev/System One integration guide with SDK setup and TypeSafe-compatible client examples.
  - Document account setup, credentials, endpoint ownership, model names, usage, errors, and qualification evidence.
  - Document the distinction between direct Jev, future broker routes, and the separate System One Adapter.
  Validation:
  - Add public-entrypoint integration tests before production changes.
  - Use local upstream HTTP fixtures for deterministic TypeSafe protocol tests.
  - Compare requests, responses, headers, and errors with the official TypeSafe API schema.
  - Verify Choice, Score, Noul, Box, assets, and experimental opt-in through supported TypeSafe fixtures.
  - Verify required fields, optional fields, omitted values, null values, and unknown fields against TypeSafe rules.
  - Verify malformed requests and unsupported models fail according to the TypeSafe contract.
  - Verify the TypeScript SDK calls the real endpoint with the selected tenant connection and model.
  - Verify SDK serialization, response parsing, retries, deadlines, cancellation, and safe error handling.
  - Verify malformed-answer handling and request identifiers against the TypeSafe contract.
  - Verify public usage stays unchanged while internal accounting retains its measurement evidence.
  - Verify tenant credential isolation, connection creation, connection updates, key verification, and model discovery.
  - Verify route discovery and public capability output for the TypeSafe provider.
  - Verify provider selection leaves the public request and response unchanged.
  - Verify one provider failure does not call another provider or the System One Adapter.
  - Verify TypeSafe-compatible clients work through the proxy with their base URL and bearer key changed.
  - Verify Go and Python client behavior through a real HTTP listener.
  - Verify OpenAPI artifacts against the same listener.
  - Run `make test-provider-catalog` and `make test-protocol-acceptance` after catalog and adapter changes.
  - Record live qualification separately in `docs/typesafe-live-acceptance.md` as operational acceptance.
  - Run final `make ci` after the last implementation change.
  Implementation state:
  - Implemented the endpoint, catalog, connection verification, discovery, clients, and browser support on November 11, 2026.
  - Preserved TypeSafe JSON, multipart, compression, model names, typed answers, usage, request identifiers, and error representations.
  - Verified seven requests through the official TypeScript SDK, including retries, errors, cancellation, and timeout behavior.
  - Final `make ci` passed all 15 gates with 100.0 percent Go statement coverage and zero uncovered blocks.
  - Validation included 176 frontend browser tests, 13 management browser tests, 192 Python tests, and five package tests.
  - Independent architecture review found no remaining code defects after the corrections.
  - Resolution: Closed on November 11, 2026, after completed implementation and successful deterministic CI.
  - Operational acceptance: `docs/typesafe-live-acceptance.md` tracks live qualification and its pending evidence.
  - Integration guide: `docs/typesafe-system-one.md`. Public path: `POST /v1/systemone`. Event contracts: No changes.
  Future providers:
  - Qualify Vercel, OpenRouter, or another upstream provider separately before its adapter becomes available.
  - Verify authentication, model names, request and response schemas, usage, errors, terms, and prices for each provider.
  - Require each future provider to satisfy the same public TypeSafe contract.
  - Keep future provider implementation outside the first TypeSafe implementation.

- [ ] [F072] (P1) Expose granular Dictator models for Whisper transcription and speech synthesis.
  Current handoff:
  - Supply exact model and capability evidence to F042 and MediaOps I087.
  - Keep engine routing in the gateway. MediaOps and TelePrompter use the declared public capability contract.
  - Verify existing source before implementing missing work.
  Goal:
  Replace the monolithic `dictator-speech-v1` catalog entry with distinct, purpose-built models for Dictator's underlying Whisper transcription and speech synthesis engines.
  Requirements:
  - Remove the umbrella `dictator-speech-v1` model definition from `configs/providers.yml` under forward-only contract discipline.
  - Register distinct Whisper transcription models by size: `whisper-tiny`, `whisper-base`, `whisper-small`, `whisper-medium`, and `whisper-large-v3` under publisher `openai` and family `whisper`.
  - Bind each Whisper model offering to Dictator's speech transport supporting operations `audio_transcription`, `audio_diarization`, `audio_alignment`, `subtitle_creation`, and `voice_extraction`.
  - Register distinct speech synthesis models: `higgs-tts-3` (family `higgs`) and `pocket-tts` (family `pocket-tts`) under Dictator's speech transport supporting `speech_generation`.
  - Update `internal/proxy/dictator_grpc_protocol.go` and `dictator_adapter.go` to derive `model_size` directly from the selected Whisper model identifier without requiring out-of-band control parameters.
  - Update synthesis requests in the Dictator gRPC protocol to automatically set the engine of the selected speech model.
  - Update official Go and Python client tests and contract fixtures to exercise the granular models.
  - Coordinate downstream caller migration in `CreativeDirector` to pass the canonical granular model (e.g. `whisper-large-v3` or `whisper-base`) instead of `dictator-speech-v1`.
  Deliverables:
  - Updated `configs/providers.yml` catalog models and provider offerings.
  - Updated Dictator protocol adapter in `internal/proxy/dictator_grpc_protocol.go` and `dictator_adapter.go`.
  - Updated test fixtures, OpenAPI schemas, and documentation in `docs/speech-workflows.md` and `docs/tenant-connections.md`.
  Validation:
  - `make test-dictator` passes for all granular Whisper and synthesis routes.
  - Public HTTP integration tests verify job submission, cancellation, and artifact delivery for each granular model.
  - Live acceptance tests pass through `make test-dictator-live`.
  - Final local `make ci` passes with 100% statement coverage.

- [ ] [F073] (P1) {F072} Deconstruct umbrella Media capability into specific Transcription and Speech taxonomy.
  Current ownership:
  - This issue changes the LLM Proxy management interface and capability discovery.
  - MediaOps projects those capabilities through its API. TelePrompter owns the creative product controls.
  - Reconcile the existing task filters before further interface changes.
  - This management UI refinement is outside the retained-provider migration gate.
  Goal:
  Replace the catch-all "Media" capability in the management dashboard and public capabilities catalog with first-class domain capabilities for Transcription, Speech synthesis, and visual media.
  Requirements:
  - Split the umbrella `media` capability group into explicit, domain-specific capability buckets: `text`, `transcription` (unifying `dictation`, `audio_transcription`, `audio_diarization`, `audio_alignment`, and `subtitle_creation`), `speech` (unifying `speech_generation` and `voice_extraction`), `image`, and `video`.
  - Unify transcription models across all providers (`whisper-*`, `gpt-transcribe`, `gemini-3.5-transcribe`, `xai-stt`, `sensevoice-small`) under the `Transcription` capability tab in `connectionDashboard.js`.
  - Surface speech synthesis models (`higgs-tts-3`, `pocket-tts`) under a dedicated `Speech` (TTS) capability tab.
  - Implement dynamic capability tab fallback: when a tenant or connection is selected, if the currently active tab has no models for that connection, automatically select the first capability tab that contains available models.
  - Document and enforce canonical model card visual states:
    - Default state: `.cw-node.selected` with solid teal border, teal background (`#18302d`), `★ Default model` badge (`.cw-connected`), and solid teal SVG Bezier wire from the active connection card.
    - Preview state: `.cw-node.preview` with dashed amber border (`#e8b75e`), dashed amber SVG Bezier wire (`stroke-dasharray: 5 4`), and footer route text reflecting `Preview: <model-id>`.
    - Unselected state: `.cw-node` with brand icon (`brand-icon`) and monospace code identifier (`<code>`).
    - Disabled state: Model buttons disabled when `this.busy` is true or when the active connection is not ready.
  - Document and enforce model card click and preview interaction lifecycle:
    - Clicking an unselected model card puts it into preview mode and renders the capability-specific configuration form (`[data-default-form]`) in the details panel (`[data-details]`).
    - Model selection remains in preview until confirmed via explicit save button (`Save text default`, `Save transcription default`, `Save speech default`).
    - Switching tenants or connections immediately clears unsaved model card previews and form drafts without mutating tenant defaults.
    - Preserving other capability defaults: saving a default in one capability domain (e.g. Transcription) must preserve the existing saved defaults of other domains (e.g. Text or Speech).
  - Implement domain-specific configuration forms (`[data-default-form]`) upon model card selection:
    - Text: system prompt textarea, reasoning effort selector (when supported by model), and `Save text default` button.
    - Transcription: language selection and timestamp controls (when supported), and `Save transcription default` button persisting `defaults.transcription_provider` and `defaults.transcription_model`.
    - Speech (TTS): voice preset selection (Pocket TTS narrators vs Higgs TTS 3 reference voices), sample rate / format controls, and `Save speech default` button persisting `defaults.speech_provider` and `defaults.speech_model`.
    - Visual media (Image / Video): model offering details and capability badges.
  - Enforce model column empty states:
    - `"Connect to choose models. Use a Connect button in the middle column."` when connection is unattached.
    - `"Add credentials to choose models. Edit this connection to complete its setup."` when connection credentials are missing.
    - `"No models for this capability."` when the connection has no offerings for the active capability tab.
  - Update `site/assets/llm-proxy/js/constants.js` and `types.d.js` to define the canonical capability domain constants and labels.
  - Update public capability catalog projection in `internal/proxy/public_capabilities.go` to publish normalized capability domain classifications.
  Deliverables:
  - Updated capability catalog projection in `internal/proxy/public_capabilities.go`.
  - Updated dashboard component in `site/assets/llm-proxy/js/ui/connectionDashboard.js` and capability constants in `constants.js`.
  - Playwright integration tests covering capability tab rendering, automatic tab fallback, and model card lifecycle (preview, save default, wire rendering, domain forms) across providers.
  Validation:
  - `npx playwright test tests/e2e/management-ui.spec.js -g "dashboard|connection"` passes.
  - `npm run frontend:lint` passes without type or syntax errors.
  - Final local `make ci` passes all quality and coverage gates.

- [x] [F065] (P1) Add platform connections and explicit hosted access grants.
  Resolution:
  Development implementation and acceptance passed after the advertised Responses image changes.
  All 14 CI gates passed with 100.0% Go coverage. Complete controlled billing acceptance also passed.
  Evidence: `docs/hosted-billing.md`, `/tmp/llm-proxy-f070-advertised-final-ci.log`, and `/tmp/llm-proxy-f070-advertised-final-billing.log`.
  Production activation and actual processor qualification remain separate. F087 owns the processor qualification.
  Earlier implementation evidence and requirements:
  Goal:
  Let customers use approved provider offerings through platform credentials after account creation.
  Give each customer separate tenant access, usage attribution, and billing ownership.
  Billing account, platform connection, and grant resources are implemented in the development branch.
  Grant tests cover account isolation, concurrent revisions, audit rollback, and recovery after restart or catalog changes.
  Explicit assignments, database exclusion constraints, and browser hosted setup are implemented.
  HTTP tests reject unavailable hosted execution across native, client, MCP, dictation, and media interfaces without upstream calls.
  Browser tests verify hosted setup and grant suspension at desktop, 390px, and 320px widths.
  The resource foundation is in [PR 339](https://github.com/tyemirov/llm-proxy/pull/339).
  Hosted CI run 35804548155 passed frontend and backend-checks jobs.
  The backend coverage gate reported `coverage total 99.0%, want 100.0%`.
  Financial admission and accepted-work recovery are implemented in the stack.
  Final CI and complete F070 acceptance remain open.
  Requirements:
  - Use F070 as the shared hosted service contract.
  - Extend the ownership rules in `docs/tenant-connections.md` and the account connection store.
  - Create one billing account for each management account through an explicit mutation.
  - Keep account identity, tenant identity, platform connection identity, and provider credential version separate.
  - Define platform connections as operator resources with encrypted credentials and explicit provider settings.
  - Add hosted access grants with account, tenant, offering, platform connection, state, and revision fields.
  - Define grant states as `active`, `suspended`, and `revoked`.
  - Select either an account connection or a hosted access grant for each tenant provider assignment.
  - Represent this selection with a closed resource type and an explicit identifier.
  - Preserve customer-owned connections as an explicit product choice with separate usage attribution.
  - Require an explicit assignment change between customer credentials and platform credentials.
  - Keep platform credentials and private provider handles outside customer responses, exports, and logs.
  - Add account reads and grant resources under `/api/management/billing-accounts` and `/api/management/hosted-access-grants`.
  - Restrict platform connection mutations to the existing authenticated operator boundary or a documented operator CLI.
  - Require idempotency keys for resource creation and revision preconditions for grant changes.
  - Resolve the exact grant, tenant, connection version, offering, and catalog revision before admission.
  - Recheck grant authority before each new upstream attempt or continuation.
  - Preserve accepted credential references for recovery after credential rotation.
  - Define revocation behavior separately for queued, dispatched, and recoverable work.
  - Keep result recovery possible without authorizing new provider work after revocation.
  - Make hosted eligibility depend on credential qualification, pricing, metering, and an active grant.
  - Keep public catalog availability separate from paid customer eligibility.
  - Apply the same authority contract to native HTTP, client protocols, MCP, dictation, and media operations.
  - Require the completed F068 admission check before production requests use platform credentials.
  - Keep hosted execution disabled until F070 development acceptance passes.
  Deliverables:
  - Billing account, platform connection, grant, and assignment schemas with database constraints.
  - Operator provisioning interface, customer entitlement views, and audited grant transitions.
  - Onboarding flow that creates tenant access without requesting provider credentials.
  - OpenAPI, applicable clients, README, and tenant connection documentation updates.
  Validation:
  - Exercise account creation, grant creation, and provider dispatch through real authenticated HTTP entry points.
  - Prove one customer's key cannot use another customer's grant, resources, or results.
  - Prove customers cannot read or change platform credentials.
  - Prove duplicate creation, revision conflicts, rotation, revocation, and restart behavior.
  - Prove an unavailable grant causes zero upstream dispatches across every supported entry point.
  - Prove existing customer-owned assignments remain explicit and independently attributed.
  - Verify onboarding through the real browser and controlled provider endpoints.
  - Run `make ci` after the last application change.

- [x] [F066] (P1) {F065} Add a durable usage journal for customer billing.
  Resolution:
  Development implementation and acceptance passed after the advertised Responses image changes.
  All 14 CI gates passed with 100.0% Go coverage. Complete controlled billing acceptance also passed.
  Evidence: `docs/hosted-billing.md`, `/tmp/llm-proxy-f070-advertised-final-ci.log`, and `/tmp/llm-proxy-f070-advertised-final-billing.log`.
  Production activation and actual processor qualification remain separate. F087 owns the processor qualification.
  Earlier implementation evidence and requirements:
  Goal:
  Record every hosted request and upstream attempt with enough evidence to explain its financial outcome after a restart.
  Account-owned journal reads and browser client methods are implemented in the development branch.
  Database tests cover concurrent admission, reservation rollback, worker claims, dispatch recovery, exact quantities, and accounting delivery.
  Controlled HTTP tests cover text continuations, synthesis, polling, lost responses, invalid JSON, and grant denial.
  Hosted text identity tests cover concurrent database instances, result replay, response expiry, and native and client protocols.
  Text recovery tests interrupt the service before dispatch, during provider work, after observation, and before and after result publication.
  HTTP tests verify worker replacement, retained usage, publication recovery, and rejection of obsolete worker writes.
  Authenticated MCP tests verify shared native identity, concurrent replay, changed intent, account isolation, result expiry, and uncertain outcomes.
  Go, Python, and CLI acceptance verifies shared hosted keys, pending states, and result expiry through the service.
  Controlled media HTTP tests verify atomic admission, shared operation identity, concurrent replay, authority changes, and rollback.
  Text startup recovery leaves media records for the media worker.
  Hosted image worker tests cover accepted credential versions, dispatch authority, obsolete workers, provider recovery, and cancellation.
  Media outcomes and journal outcomes use one transaction. Observations and delivery records also commit together.
  Missing media meters retain unknown usage.
  The Images API adapter records exact token evidence before image validation and asset publication.
  HTTP tests cover completed streams, contradictory totals, missing quantities, evidence write failures, and delayed obsolete responses.
  B291 removes inapplicable cache quantities from direct Images usage. Complete native counts now establish complete usage for that surface.
  The Responses image adapter retains exact terminal response usage from JSON, polling, and streams before result publication.
  Separate response quantities preserve cache and reasoning inclusion.
  A second authorized probe established exact image-tool quantities in the top-level `tool_usage.image_gen` object.
  The meter now retains these counts and source paths through revision `openai_responses:image:2`.
  Responses cache measurements remain unknown because the provider does not expose them in output.
  The initial HTTP tests discarded native image-tool counts as `unsupported_meter`.
  Corrected image and worker regression passed in 11.658 seconds. Expanded Responses and worker race checks passed in 155.616 seconds.
  Controlled HTTP tests verify failed outcomes, missing usage, replay, and evidence write failures across all three response paths.
  B250 resolved missing operator reports for media worker persistence failures.
  B251 prevents adapter recovery content from becoming journal provider identifiers.
  B252 supplies hosted authority during existing speech validation and preserves the final admission check.
  B253 applies shared dispatch authority to HTTP and gRPC, including recovery and cancellation.
  Hosted voice discovery and previews now use current speech grants and qualified platform credentials through existing adapters.
  HTTP and gRPC tests verify private voice isolation, retained tenant voices, obsolete cursors, revocation, and separate metadata permission.
  Hosted grants and journal records now support explicit provider services without model identifiers.
  HTTP tests verify dictionary creation, audio alignment, retained identity, exact service authority, and revocation through existing adapters.
  Alignment saves its validated output, provider trace, and request interval before result publication.
  A replacement worker restores the output from the private receipt without another provider request.
  HTTP tests cover failed receipt writes, failed publication, malformed stored receipts, restoration, and replay.
  The runtime test closes the original router and verifies the downloaded output after restart.
  Hosted alignment now reads native usage through its retained trace and request interval.
  Empty rows remain pending. Exact native minutes become input seconds, with the native cost and request count retained as source fields.
  Failed reads or invalid measurements leave the outcome uncertain without a charge.
  A valid receipt permits recovery after shutdown without another paid alignment request. B290 preserves the associated journal state.
  Funded HTTP tests verify delayed usage, exact settlement, measured zero, invalid evidence, replay, and pending usage recovery.
  The browser displays and assigns service grants at desktop and phone widths.
  Customer journal views now expose bounded attempts, exact usage observations, and safe reconciliation cases through the existing dashboard.
  HTTP tests verify account isolation, pagination, private-field omission, and unchanged journal records.
  Browser tests verify exact values, unknown quantities, additional pages, failed reads, and desktop and phone layouts.
  Hosted dictation now uses shared completion admission, pinned credentials, replay, and recovery.
  HTTP tests verify cross-interface identity, concurrent requests, revocation, expiry, exact measurements, and uncertain outcomes after failures.
  Catalog-driven HTTP tests verify each current dictation offering through its existing adapter and both transcription interfaces.
  Dictation recovery tests verify all five process-interruption boundaries with retained usage and execution identity.
  Hosted file tests verify staging authority, cleanup after revocation, claim expiry, and replay without repeated generation.
  B256 verifies maintenance failure reports, transaction rollback, repeated recovery, and financial evidence after operational retention.
  The existing ElevenLabs generation and conversion adapters retain exact provider cost units before audio publication.
  HTTP tests cover every current offering for both protocols, unknown usage, failures, multipart conversion, and replay.
  Anthropic cache evidence now retains exact five-minute and one-hour subdivisions with explicit inclusion rules.
  Shared token validation preserves contradictory numeric source evidence while marking the corresponding quantities as unknown.
  Hosted web search retains per-attempt search action counts without queries, URLs, or tool identifiers.
  HTTP tests verify unknown tool usage, polling, continuations, transaction rollback, and failure replay without repeated work.
  Google text and dictation meters now retain exact modality arrays with explicit inclusion rules.
  HTTP tests verify unknown subdivisions, invalid counts, cache boundaries, and replay through both Google protocols.
  xAI Responses evidence now retains exact provider cost in USD ticks separately from token measurements.
  FAL queue results now retain exact billed units through the shared decimal header reader.
  HTTP tests verify failed results, artifact failures, transaction rollback, and recovery without another submission.
  The hosted Dictator gRPC boundary now retains terminal synthesis duration before artifact transfer.
  HTTP and gRPC tests verify native precision, unknown duration, terminal states, failed writes, and artifact loss.
  The same gRPC boundary now records unknown input duration for all five Dictator audio input operations.
  Voice extraction retains reported sample duration separately from unknown input duration.
  HTTP acceptance covers each current audio input offering and rejects duplicate work on replay.
  A full operational telemetry queue does not remove hosted usage or its delivery record.
  HTTP acceptance verifies this separation and one provider call across replay.
  Controlled HTTP acceptance covers all 67 active text offerings, both image editing surfaces, and both Dictator synthesis offerings.
  Timeout and client disconnect acceptance preserve uncertain dispatches and prevent repeated provider work.
  The journal implementation passes component acceptance. F067 and F068 connect rating and funds settlement to its delivery transaction.
  Final stack CI remains the F070 completion checkpoint.
  Requirements:
  - Use F070 as the shared hosted service contract.
  - Replace the billing dependency on `management_usage_writer.go` with a durable journal in the managed database.
  - Retain operational telemetry as a separate, explicitly nonfinancial projection.
  - Create request, attempt, usage observation, and reconciliation records with stable opaque identifiers.
  - Bind each request to its billing account, tenant, grant, offering, connection version, and catalog revision.
  - Bind the selected price snapshot and funds reservation when F067 and F068 provide them.
  - Require one tenant-scoped idempotency key for every hosted generation request.
  - Reuse current structured request and media operation identities instead of creating competing execution records.
  - Define native, client protocol, and MCP representations for the same hosted idempotency contract.
  - Return the retained result or operation for identical intent and reject changed intent with `409`.
  - Record admission and dispatch intent before each upstream attempt starts.
  - Assign separate attempt identifiers to continuations and explicit retries.
  - Use database uniqueness constraints for request identities, attempt numbers, observations, and final accounting effects.
  - Define request states as `accepted`, `executing`, `completed`, `failed`, and `uncertain`.
  - Define attempt states as `prepared`, `dispatched`, `observed`, and `uncertain`.
  - Keep execution outcomes separate from usage completeness and customer charge eligibility.
  - Record provider request identifiers privately when the provider supplies them.
  - Record input, output, cache-read, cache-write, and other independently billed token quantities when applicable.
  - Record audio duration, generated media quantities, tool calls, and provider-specific billing units when applicable.
  - Preserve the provider's inclusion rules to prevent duplicate counting of reasoning or cached tokens.
  - Represent missing quantities as unknown with a reason, never as measured zero.
  - Retain normalized evidence, source fields, adapter revision, timestamps, and evidence digests without prompt or credential content.
  - Commit observations and accounting delivery records together before financial settlement.
  - Recover pending deliveries after restart and deduplicate their effects at the destination.
  - Reconcile uncertain dispatches through provider evidence before any new paid attempt.
  - Retain an unresolved state when the provider cannot establish the outcome.
  - Preserve financial evidence independently of tenant deletion, response expiry, and asset retention.
  - Define authorized deletion and retention procedures before production acceptance.
  - Expose account-scoped, cursor-paginated journal reads with safe request and reconciliation identifiers.
  Deliverables:
  - Durable journal tables, transaction boundaries, restart recovery, and accounting delivery integration.
  - Usage extraction in every supported provider adapter and operation.
  - Safe journal API, applicable client updates, and retention documentation.
  Validation:
  - Interrupt the real service before dispatch, after dispatch, after observation, and before settlement.
  - Prove each restart preserves known usage and exposes unresolved provider outcomes.
  - Prove concurrent duplicate requests cause one logical execution and one final accounting effect.
  - Exercise provider failure, timeout, client disconnect, continuation, and missing usage through controlled upstream protocols.
  - Prove unknown usage cannot become a zero-cost settled request.
  - Prove telemetry queue saturation cannot lose financial evidence.
  - Prove journal attribution and access remain isolated across accounts and tenants.
  - Run `make ci` after the last application change.

- [x] [F067] (P1) {F066} Calculate exact provider costs and customer charges.
  Resolution:
  Development implementation and acceptance passed after the advertised Responses image changes.
  All 14 CI gates passed with 100.0% Go coverage. Complete controlled billing acceptance also passed.
  Evidence: `docs/hosted-billing.md`, `/tmp/llm-proxy-f070-advertised-final-ci.log`, and `/tmp/llm-proxy-f070-advertised-final-billing.log`.
  Production activation and actual processor qualification remain separate. F087 owns the processor qualification.
  Earlier implementation evidence and requirements:
  Goal:
  Convert measured usage into reproducible provider costs and customer charges with the price selected at request acceptance.
  Evidence:
  The catalog now uses exact decimal strings for rates and minimum charges.
  Public HTTP tests retain large values and small fractions without floating-point conversion.
  The calculation service copies selected rates and applies the approved multiplier `13/10`.
  Public package tests cover cache inclusion, reasoning inclusion, minimum charges, unknown quantities, fractional remainders, and authorization bounds.
  Admission retains prices and bounds in the journal transaction. The attempt limit rejects excess work before dispatch.
  Journal delivery records charges in the settlement transaction. Unresolved charges do not call settlement.
  Account-owned HTTP resources expose charges and accepted prices under OpenAPI.
  HTTP tests cover restart recovery, immutable prices, duplicate delivery, rollback, ownership, pagination, and corrupt records.
  The catalog now has typed token ranges, cache classes, service tiers, regions, and effective intervals.
  The loader rejects overlapping known conditions. Admission rejects expired prices and unresolved token boundaries.
  Price snapshots retain all active input-token tiers. HTTP tests prove correct tier selection after restart and price expiry.
  Native text bindings cover Responses, Chat Completions, DashScope, xAI, and Anthropic cache lifetimes.
  Text admission constructs bounds from catalog token limits for each authorized attempt.
  HTTP tests prove that an exhausted attempt limit prevents dispatch and returns a request conflict.
  Compound quantity rules retain separate thinking tokens under the output rate without changing journal measurements.
  Gemini HTTP tests prove cache-storage exclusion and unresolved settlement for missing thoughts or unexpected tool input.
  HTTP tests verify dictation time rates, explicit speech provider-unit rates, and separate image modality charges.
  Image retries produce one charge. Missing measurements and usage above accepted bounds do not settle.
  Media admission constructs native quantity bounds from fixed catalog limits.
  HTTP tests reject missing, account-dependent, and incompatible bounds before provider dispatch.
  Catalog validation retains billing limits separately from capability control limits.
  Text admission uses the smallest fixed input or context limit for its input bound.
  The catalog ends the published Gemini Flash discounts at the local January 2027 eligibility boundary.
  Search admission includes call prices and input passes in its reservation.
  The transport sends the accepted tool limit on each generation, including continuations.
  HTTP tests verify search charges, missing evidence, exceeded bounds, and disabled-search exclusion.
  Separate customer-credit records preserve the original provider cost and exact charge.
  HTTP tests verify partial and full credits, duplicate events, restart recovery, account isolation, settlement rollback, and concurrent credit limits.
  The adjustment and Ledger callback share one transaction. Shared Ledger integration remains under F068.
  Request summaries add exact amounts across all attempts and customer credits without rounding.
  One database snapshot prevents mixed totals when another instance commits a credit during the read.
  HTTP tests cover multiple pages, pending delivery, unpublished results, unknown usage, failed work, and account ownership.
  Unresolved customer totals remain null. Known provider costs remain separate from customer credits.
  The browser reads itemized charges and request totals through the existing account-owned APIs.
  Browser checks passed for customer credits, exact fractions, large amounts, pending totals, pagination, failed reads, and phone widths.
  Complete provider price and limit qualification remains incomplete.
  Shared Ledger admission and settlement remain under F068.
  Component validation passes for hosted execution, exact rating, provider catalogs, Go lint, client contracts, and 39 browser tests.
  Final stack CI remains the F070 completion checkpoint. Production qualification and activation remain separate.
  Requirements:
  - Use F070 as the shared hosted service contract.
  - Extend `catalog_service.go` and the canonical provider catalog instead of copying provider rates into billing code.
  - Use one shared price condition model for F036 comparison and hosted rating.
  - Coordinate typed condition changes with F036 and preserve its separate public comparison scope.
  - Define exact component units, currencies, token ranges, cache classes, service tiers, regions, and effective intervals.
  - Reject overlapping conditions, missing components, incompatible units, and expired rate intervals during paid eligibility validation.
  - Preserve unavailable prices as unavailable and exclude their routes from hosted admission.
  - Import rate evidence from official provider sources with verification dates and explicit effective times.
  - Store immutable price snapshots for accepted requests independently of later catalog changes.
  - Keep historical snapshots as financial evidence under the current schema, without obsolete catalog readers or compatibility paths.
  - Record provider rates and customer rates separately under one accepted snapshot identifier.
  - Apply the F070 customer price schedule: provider price multiplied by `1.30`.
  - Require explicit approval of customer rates and fees before production activation.
  - Use exact decimal or rational arithmetic for rates and integer monetary units for ledger amounts.
  - Specify monetary precision, overflow bounds, rounding direction, and the single rounding boundary.
  - Preserve fractional remainders when aggregation requires finer precision than the ledger unit.
  - Define component inclusion rules for cache, reasoning, audio, images, tools, and minimum charges.
  - Calculate each billable attempt separately and aggregate attempts under the customer request.
  - Define customer treatment of continuations, failed work, cancellations, and provider charges without a successful result.
  - Preserve incurred provider cost when a customer adjustment removes the customer charge.
  - Return a typed unresolved result when quantities or required rate conditions remain unknown.
  - Produce a maximum authorized cost estimate before dispatch for F068 reservations.
  - Include output limits, continuation limits, and optional tool costs in that estimate.
  - Reject hosted work when its cost cannot be bounded under the selected policy.
  - Require a new authorized reservation before work exceeds the accepted maximum.
  - Expose account-scoped charge resources with quantities, rates, units, totals, and price snapshot identifiers.
  - Keep tax amounts, processor fees, provider costs, and customer charges separately attributable.
  Deliverables:
  - Exact rating service, immutable price snapshots, and maximum-cost calculation.
  - Charge records and itemized customer representations with safe evidence references.
  - Canonical catalog, OpenAPI, client, pricing, and operator documentation updates.
  Validation:
  - Verify calculations against hand-calculated fixtures for every supported provider billing component.
  - Prove cached and reasoning quantities follow provider inclusion rules without duplicate counting.
  - Prove repeated rating of one immutable observation produces the same charge.
  - Prove historical charges remain unchanged after catalog, margin, or currency configuration changes.
  - Exercise tier boundaries, minimum charges, fractional amounts, large values, and rounding through public APIs.
  - Prove unknown quantities and unmatched conditions prevent final settlement.
  - Prove every permitted execution path stays within its declared reservation bound.
  - Run `make ci` after the last application change.

- [x] [F068] (P1) {F067} Enforce prepaid balances with atomic funds reservations.
  Resolution:
  Development implementation and acceptance passed after the advertised Responses image changes.
  All 14 CI gates passed with 100.0% Go coverage. Complete controlled billing acceptance also passed.
  Evidence: `docs/hosted-billing.md`, `/tmp/llm-proxy-f070-advertised-final-ci.log`, and `/tmp/llm-proxy-f070-advertised-final-billing.log`.
  Production activation and actual processor qualification remain separate. F087 owns the processor qualification.
  Earlier implementation evidence and requirements:
  Goal:
  Bound hosted provider spending by each customer's available funds across concurrent requests and process restarts.
  Evidence:
  The operator selected the existing Ledger model and balance conservation for acceptance on 2026-09-23.
  The funds suite passes in 20.456 seconds after the decision update.
  Ledger PR 102 is merged. Release CI and publication passed for Ledger v1.1.0 on 2026-09-23.
  LLM Proxy uses the published public GORM adapter without a local module replacement.
  Journal admission, accepted prices, Ledger reservations, and settlement effects share the application transaction.
  Exact account remainders preserve fractional usage and credits. Uncertain work retains its funds reservation.
  Native HTTP, Go and Python clients, MCP, dictation, and media tests cover financial admission.
  Real service processes verify competing reservations and interruption before dispatch, after dispatch, and during settlement.
  The service reconciles funded usage and retained holds at startup and during operation.
  Account resources expose balances, reservations, Ledger entries, tenant limits, and audited financial decisions.
  The browser shows exact amounts, financial history, and tenant limits at desktop and narrow widths.
  Operator decisions preserve provider evidence and cannot exceed authorization, known pricing, or the remaining charge.
  Audited request credits and usage credits share one settlement limit, account lock, and Ledger credit implementation.
  Duplicate credits have one effect. A failed audit write rolls back the Ledger effect and exact remainder.
  Usage delivery retains known platform exposure and reconciliation cases. Incomplete provider costs remain explicit.
  Snapshot and restore tests preserve journal records, prices, charges, Ledger entries, holds, credits, decisions, and exposure.
  The funds suite passes in 22.330 seconds. Credit race checks pass in 36.013 seconds. Go lint and formatting pass.
  With the published dependency, hosted regression passes in 121.302 seconds and browser acceptance passes in 11.6 seconds.
  Go lint and formatting pass. Final stack CI remains the F070 completion gate.
  F069 verifies payment credits, reversals, and payment records in the restore fixture.
  F070 connects service admission and settlement and verifies browser funding errors.
  Final CI, commercial decisions, and complete F070 acceptance remain open.
  Requirements:
  - Use F070 as the shared hosted service contract.
  - Reuse the Ledger integration and domain code used by PoodleScanner and Hecate.
  - Resolve the transaction boundary, monetary precision, and uncertain holds before financial persistence implementation.
  - Keep one balance authority and extend the owning shared component for missing capabilities.
  - Use the existing Ledger account model and append-only credit ledger.
  - Verify balance conservation for each account and currency, including exact remainders and holds.
  - Use one billing account balance across all customer tenants, with optional lower tenant spending limits.
  - Define available funds as posted credits minus settled charges, active reservations, and payment reversal holds.
  - Store ledger amounts in the precision defined by F067.
  - Create reservation records with request, account, currency, maximum amount, state, and revision.
  - Define reservation states as `held`, `settled`, `released`, and `reconciliation_required`.
  - Commit request admission, funds reservation, and ledger effects in one database transaction.
  - Enforce sufficient funds with database constraints or conditional updates across all service instances.
  - Reserve the F067 maximum before each initial dispatch or authorized extension.
  - Return `402` with `insufficient_funds` before dispatch when available funds cannot cover the reservation.
  - Return `403` for suspended hosted authority and `503` when financial admission is unavailable.
  - Settle known charges and release unused funds in one transaction with a unique request settlement identifier.
  - Release reservations for requests proven never dispatched.
  - Keep reservations for uncertain dispatched work until reconciliation establishes the required financial disposition.
  - Use expiry to trigger recovery review, not automatic release of potentially incurred costs.
  - Require an explicit audited adjustment when policy resolves an outcome without complete provider evidence.
  - Stop further paid attempts when the reservation cannot cover additional work.
  - Record any provider cost above the authorized bound as platform exposure with a reconciliation case.
  - Apply admission through native HTTP, client protocols, MCP, dictation, and media execution.
  - Reuse the same accounting identity for retries, result reads, and media polling.
  - Keep status reads and existing result downloads outside generation reservations.
  - Accept payment credits and reversals only through verified, idempotent F069 ledger commands.
  - Preserve original entries and use compensating entries for refunds, disputes, and corrections.
  - Retain financial records when account access ends, under the approved retention policy.
  - Add balance, reservation, and ledger reads under the account management API.
  - Show available, reserved, spent, and pending amounts separately in the dashboard.
  Deliverables:
  - Credit ledger, funds reservations, atomic admission, settlement, and reconciliation procedures.
  - Stable funding errors and account balance views across supported client surfaces.
  - Financial backup, restore, and recovery verification through documented operator commands.
  Validation:
  - Submit concurrent requests whose combined maximum exceeds the funded balance through multiple real service processes.
  - Prove admitted reservations never exceed available funds and rejected requests cause zero provider work.
  - Prove balance conservation after settlement, refund, reversal, and recovery through the existing Ledger model.
  - Prove duplicate settlements, credits, and releases change balances once.
  - Interrupt execution across each transaction boundary and verify recovery against the real database.
  - Prove uncertain work retains its hold and known undispatched work releases its hold.
  - Prove database failure prevents new hosted dispatch.
  - Verify browser balances, tenant limits, and insufficient-funds messages through real public entry points.
  - Run `make ci` after the last application change.

- [x] [F069] (P1) {F068} Add prepaid payments, receipts, and financial reconciliation.
  Resolution:
  Development implementation and acceptance passed after the advertised Responses image changes.
  All 14 CI gates passed with 100.0% Go coverage. Complete controlled billing acceptance also passed.
  Evidence: `docs/hosted-billing.md`, `/tmp/llm-proxy-f070-advertised-final-ci.log`, and `/tmp/llm-proxy-f070-advertised-final-billing.log`.
  Production activation and actual processor qualification remain separate. F087 owns the processor qualification.
  Earlier implementation evidence and requirements:
  Status:
  - On 2026-09-22, the operator selected Paddle. The service must obey the applicable Paddle financial policies.
  - F070 requires a USD 5 funding minimum. Customers can spend their balance down to USD 0.
  - The current payment and refund contract is in `docs/hosted-billing.md`.
  Evidence:
  The HTTP inbox uses the published shared Paddle verifier from `utils/billing` v0.18.0, resolved through `@latest`.
  It verifies raw bytes before JSON parsing and acknowledges only a committed inbox record.
  Processor account, environment, and event identity control deduplication across service instances and restarts.
  Conflicting content is rejected. Signed events do not grant funds before financial verification.
  SQL diagnostics retain database failures without the private payment body.
  Inbox and restore acceptance passes in 3.657 seconds. Race checks pass in 15.969 seconds.
  Go lint, format checks, frontend lint, and generated API checks pass.
  Authenticated funding orders retain a server offer of at least 500 cents and its supplier, processor, and environment identities.
  Orders and checkout delivery intents commit together. Concurrent retries retain one order and preserve its original price.
  HTTP tests verify ownership, invalid financial inputs, pagination, disabled funding, rollback, and processor isolation.
  Payment and restore checks pass in 5.118 seconds. Payment race checks pass in 40.265 seconds.
  The funds regression passes in 21.591 seconds.
  The snapshot fixture preserves order and delivery records and verifies replay after restoration.
  Go lint, formatting, frontend lint, and generated API checks pass.
  Checkout delivery binds one processor transaction to the retained order through the released shared commerce client.
  A lost response or local write failure requires processor reconciliation without another transaction creation request.
  Completed events and current processor evidence must match before the service grants funds.
  The receipt, Ledger credit, order state, and event state commit together.
  Different events for one transaction and concurrent workers produce one credit.
  Receipt, order, and event write failures roll back the complete financial change.
  Payment and funds checks pass in 7.308 and 20.928 seconds against the released dependency.
  The complete backup fixture retains payment receipts and verifies replay without another credit after restoration.
  Receipt restoration passes in 5.012 seconds. Payment race checks pass in 103.389 seconds.
  Go and frontend lint pass.
  Utils PR 47 is merged and published as v0.19.0 with matching remote artifact hashes.
  The application uses the released shared adjustment client without a local dependency replacement.
  Current processor evidence controls pending holds, cumulative reversals, and restored funds.
  Adjustment revisions and Ledger effects commit together, including adjustments before initial funding.
  Derived payment restrictions reject new work after a deficit without changing an operator suspension.
  Controlled tests cover approval, rejection, chargeback replay, concurrent workers, restart, and failed financial writes.
  Payment and funds checks pass in 8.213 and 23.260 seconds against released utils v0.19.0.
  The complete backup test restores adjustment evidence and Ledger effects without another deduction after replay.
  The payment race check, Go lint, and format checks pass.
  Owned receipt resources expose original and adjusted customer amounts without private processor evidence.
  Temporary Paddle portal sessions use the owned processor customer and remain uncached.
  The normal CLI configures payment processing through its existing environment interpolation.
  The normal service runs checkout delivery and payment processing with HTTP admission.
  Financial write failure stops admission. Restart recovery applies the retained payment once.
  The database binds to one payment environment and preserves that binding through backup restoration.
  Payment, CLI, funds, restore, race, lint, and generated API checks pass against released utils v0.19.0.
  The browser shows funding history, verified receipts, and temporary Paddle invoice links.
  Signed payment and adjustment events drive the normal runtime, database, and rendered financial records in browser tests.
  The checks cover delayed funding, pending holds, partial refunds, pagination, invalid responses, and failed portal requests.
  Payment and onboarding browser checks pass in 16.5 seconds at desktop and narrow widths.
  Browser checkout uses the server transaction and an environment-specific public Paddle token.
  Lost responses retain one creation key through reload. Checkout can resume from browser state or retained funding history.
  Browser completion events cannot grant funds. Verified server state refreshes the balance and payment history.
  Payment, CLI, format, Go lint, frontend lint, and generated API checks pass.
  All three payment and onboarding browser checks pass in 23.5 seconds with controlled Paddle protocols.
  Verified cancellation changes an unpaid order to failed without a credit. Declined payment attempts remain retryable.
  Processor observations commit with order and event changes. Funding and adjustments use the same timestamp check.
  Older snapshots and conflicting evidence remain unresolved without a financial change.
  HTTP tests verify rollback, concurrency, restart, and restoration of retained observations.
  Payment, CLI, backup, race, browser, lint, format, and generated API checks pass.
  The operator command retains payment reconciliation runs, fixed order sets, processor evidence, and atomic checkpoints.
  Reports compare processor state, receipts, refund projections, and Ledger entries without monetary effects.
  Completed runs return their retained report. Unfinished runs resume the same order set.
  Public tests detect currency, discount, fee, receipt, Ledger, duplicate-credit, and pending-refund differences.
  Payment, CLI, backup, race, funds, browser, lint, and format checks pass.
  Provider cost imports bind original source bytes and normalized amounts to a credential version and UTC period.
  The comparison uses immutable ratings and separates incomplete usage, currencies, discounts, fees, and duplicate provider identifiers.
  Imported evidence and reports commit together without customer charge changes.
  Public tests verify exact cost comparison, source identity, scope filters, concurrent imports, rollback, replay, and unchanged customer charges.
  The normal CLI reads normalized evidence and the original source file. Backup restoration preserves both evidence and reports.
  Payment, CLI, backup, provider scope, race, lint, and format checks pass.
  Approved corrections reuse the F068 administrator-only financial resolution and request credit resources.
  Integrated HTTP acceptance combines Paddle funding, metered usage, a provider report, an approved customer credit, and a later refund.
  Customer approval fails. The operator identity and report reference remain in the audit record.
  Replay preserves one credit, original costs remain unchanged, and the final payment report confirms the expected Ledger effects.
  The combined hosted billing target passed hosted HTTP, exact rating, payments, official clients, and database restoration.
  All three authenticated browser scenarios passed in 32.3 seconds. The approved correction race and Go lint checks passed.
  The separate Paddle sandbox procedure specifies isolated configuration, required scenarios, and retained evidence.
  The separate native sandbox target verifies expected order and receipt amounts against the existing Paddle and Ledger reconciliation.
  It rejects production settings, protocol overrides, empty expectations, missing orders, and reused qualification reports.
  Controlled input checks and payment tests pass.
  B259 rejects recurring prices before checkout and preserves retries after temporary price failures through the existing shared client.
  Payment, checkout, browser, formatting, and lint checks pass after B259.
  The corrected stack CI run passed all Go tests, Python checks, and upstream race checks.
  Its coverage gate failed with `coverage total 95.3%, want 100.0%`. B266 owns that failure.
  B265 now rejects Responses image requests whose accepted snapshot cannot bound both paid components.
  The related HTTP regression and Go lint passed. F087 owns actual sandbox evidence. Complete F070 development acceptance remains open.
  `make test-hosted-billing` passed after B265, including clients, backup restoration, and four browser scenarios in 37.1 seconds.
  Goal:
  Convert verified customer payments into account funds and explain differences between local records and external financial evidence.
  Requirements:
  - Use F070 as the shared hosted service contract.
  - Use Paddle Checkout with one-time purchases for prepaid funding.
  - Reuse `github.com/tyemirov/utils/billing` and the direct Paddle integration in PoodleScanner.
  - Reuse Hecate event persistence and idempotent grant patterns without its native-store or RevenueCat purchase flow.
  - Permit prepaid funding without an active subscription.
  - Use Paddle as merchant of record and retain the platform supplier, Paddle account, and environment identities.
  - Require a minimum funding amount of USD 5 without an unspent balance floor.
  - Obey the Paddle Buyer Terms and Refund Policy applicable to each purchase.
  - Keep the credit ledger authoritative for immediate admission and customer usage deductions.
  - Use payment processing for account funding, receipts, refunds, and payment reversals.
  - Keep metered invoices outside the initial prepaid contract to prevent duplicate collection for consumed credits.
  - Map one processor customer to each billing account within the selected processor environment.
  - Add account-owned funding orders and checkout sessions through authenticated resource creation.
  - Require idempotency keys and derive amounts, currency, account identity, and return URLs on the server.
  - Define funding states as `created`, `pending`, `paid`, `failed`, `partially_refunded`, `refunded`, and `disputed`.
  - Keep payment receipts separate from credit ledger entries and link both through a unique funding order.
  - Verify webhook signatures against raw request bytes and validate the processor environment.
  - Verify the `Paddle-Signature` header before JSON parsing.
  - Persist verified events in a payment inbox before acknowledging durable acceptance.
  - Deduplicate processor event identifiers and financial effects by payment object and effect type.
  - Handle duplicate and out-of-order events with verified payment state and explicit transition rules.
  - Credit funds only after verified payment success with matching account, amount, and currency.
  - Use verified `transaction.completed` evidence for the funding credit.
  - Keep browser return pages informational until the server confirms the payment state.
  - Use a delivery outbox for retryable external requests with stable idempotency identifiers.
  - Retry transient transport failures while retaining uncertain outcomes for provider reconciliation.
  - Apply partial refunds, disputes, and chargebacks through compensating ledger entries and explicit account holds.
  - Process Paddle adjustments with separate pending approval, approved, rejected, and reversed states.
  - Deduplicate chargeback warnings, chargebacks, and reversals without duplicate deductions.
  - Prevent new spending from funds allocated to a pending refund or reversal.
  - Define account suspension and deficit treatment when a reversal exceeds remaining funds.
  - Keep gross payment, tax, processor fee, net settlement, customer credit, and refund amounts separate.
  - Add itemized funding history, usage charges, receipt links, and pending payment states to the dashboard.
  - Add an idempotent reconciliation command with a durable run identifier, checkpoint, and result report.
  - Compare payment receipts with processor records and customer credits with ledger entries.
  - Compare provider costs with provider usage exports or invoices where those sources are available.
  - Separate timing, currency, discount, fee, missing usage, and duplicate-effect differences in reconciliation cases.
  - Require explicit approval and an audit record for corrective monetary entries.
  - Align tax, receipt, retention, refund, and dispute behavior with the verified Paddle contract.
  - Record platform retention periods and dispute holds before production activation.
  - Keep sandbox and production identifiers, secrets, and records isolated.
  Deliverables:
  - Checkout integration, verified webhook endpoint, payment inbox, delivery outbox, and receipt resources.
  - Funding and refund state machines, account holds, and browser payment history.
  - Reconciliation command, scheduled execution contract, difference reports, and operator recovery procedures.
  - OpenAPI, applicable client, payment setup, and operational documentation updates.
  Validation:
  - Exercise the real service with controlled processor protocols for each financial transition and failure.
  - Track actual checkout, webhook, delayed payment, and refund qualification in F087 without blocking development completion.
  - Prove duplicate events and different events for one payment create one customer credit.
  - Prove invalid signatures, mismatched amounts, and another account's payment cannot create funds.
  - Prove a browser success URL cannot create funds without verified payment evidence.
  - Exercise crashes before and after inbox persistence, ledger posting, and external response receipt.
  - Prove partial refunds, disputes, delayed success, and event reordering preserve ledger invariants.
  - Prove reconciliation reruns preserve existing effects and expose seeded discrepancies.
  - Verify the complete funding and receipt flow through the real browser.
  - Run `make ci` after the last application change and record sandbox acceptance separately.

- [x] [F070] (P1) {F065,F066,F067,F068,F069} Deliver the unified prepaid hosted service.
  Resolution:
  Development implementation and acceptance passed after the advertised Responses image changes.
  All 14 CI gates passed with 100.0% Go coverage. Complete controlled billing acceptance also passed.
  Evidence: `docs/hosted-billing.md`, `/tmp/llm-proxy-f070-advertised-final-ci.log`, and `/tmp/llm-proxy-f070-advertised-final-billing.log`.
  Production activation and actual processor qualification remain separate. F087 owns the processor qualification.
  Earlier implementation evidence and requirements:
  Status:
  - The latest operator instruction selects advertised pricing for Responses images, with the approved 30% markup.
  - B266 is resolved. All 14 CI gates passed in 1354 seconds, with 100.0% Go coverage.
  - All 154 frontend tests and 11 authenticated browser tests passed before the advertised Responses image implementation.
  - Complete billing acceptance passed after B266. All four browser scenarios passed in 39.6 seconds.
  - Log: `/tmp/llm-proxy-f070-takeover-final-billing.log`. Advertised Responses image implementation follows this result.
  - This instruction replaces the earlier actual-discounted-cost decision for this route.
  - Preserve unknown native cache counts. Keep the published-rate calculation distinct from actual invoice costs.
  - Implement one snapshot and reservation for both response-model and image-tool charges. Require complete bounds before dispatch.
  - The new session recovered the previous complete billing result. All groups, both clients, backup restoration, and four browser scenarios passed.
  - Log: `/tmp/llm-proxy-f070-payment-identity-billing.log`. The browser scenarios passed in 39.4 seconds.
  - B266 now has more public acceptance tests and refactors for serialization, payment construction, worker completion, and credential verification.
  - The current component diagnostic has zero uncovered statements. Complete validation remains open.
  - The previous complete billing run passed, including all four browser scenarios in 38.6 seconds.
  - The last complete run passed before the database and rating-rule refactors. Log: `/tmp/llm-proxy-f070-takeover-current-billing.log`.
  - The new complete Go run passed all tests and probes. Its coverage gate failed at 99.6%, with 81 uncovered statements.
  - Log: `/tmp/llm-proxy-f070-takeover-current-go-test.log`. The required 100.0% gate is unchanged.
  - Exact discounted Responses image costs, the combined reservation bound, and final stack CI remain open.
  - Complete controlled billing passed after B294 and the earlier refactors. All four browser scenarios passed in 41.4 seconds.
  - Funds, payments, and broader hosted checks passed in 165.318, 142.251, and 448.375 seconds.
  - Both clients, package installation, and backup restoration passed. Log: `/tmp/llm-proxy-f070-post-b294-billing.log`.
  - The complete Go run after B294 passed all tests and probes. Its gate failed with `coverage total 99.2%, want 100.0%`.
  - The current complete profile has 175 uncovered statements across 21306 statements, in 174 blocks.
  - Log: `/tmp/llm-proxy-f070-post-b294-go-test.log`. B266 and exact Responses image billing remain open.
  - Complete controlled billing passed after the Ledger metadata refactor and the new financial boundary tests.
  - All hosted groups, both clients, and backup restoration passed. All four browser scenarios passed in 40.4 seconds.
  - The latest complete Go report remains 99.0%. Its coordinates precede the journal helper move. Final aggregate validation remains open.
  - The required coverage gate, final stack CI, and exact Responses image billing remain open.
  - The billing runbook now has the required operator launch checklist. Activation still requires the stated evidence and operator authorization.
  - Normal service tests now cover concurrent tenants on one billing account, bounded holds, exact settlement, and two restarts.
  - Component regression, race checks, and static checks passed. The latest complete Go run passed all tests and executable probes.
  - Coverage is 99.0%, with 222 uncovered statements. B266 and the unchanged 100.0% gate remain open.
  - Complete controlled billing passed after alignment isolation and the two JSON refactors. All four browser tests passed in 39.2 seconds.
  - The target also passed all Go groups, both clients, and backup restoration. Final stack CI and exact Responses billing remain open.
  - On 2026-09-26, the operator confirmed actual discounted provider costs as the Responses image markup basis.
  - Missing cache measurements must remain unknown. Published standard rates cannot replace the actual discounted cost.
  - On 2026-09-25, the operator authorized limited paid provider qualification with existing credentials.
  - The first OpenAI Responses image report did not retain separate image-tool quantities.
  - Its report omitted top-level `tool_usage` values. A second authorized probe established separate native image-tool quantities there.
  - The second probe reported 18 text-input tokens and 196 image-output tokens. The stored response was deleted afterward.
  - The Responses meter now retains these quantities. The official guide confirms that Responses cached-input counts remain absent.
  - Two ElevenLabs alignment probes qualified native duration retrieval through the usage API's `trace_id` filter.
  - An unrelated trace returned no rows. Distinct request traces selected distinct durations and costs at USD 0.22/hour.
  - The immediate query returned no rows for the second probe. A later query supplied its native measurement.
  - Both alignment responses supplied the same rounded credit header. That header cannot establish exact per-request dollar costs.
  - Durable alignment output receipt recovery is implemented and passes HTTP regression.
  - Delayed alignment usage retrieval now supplies exact input duration through the saved provider trace.
  - The catalog declares USD 0.22/hour and the native ten-hour maximum. Ledger reserves USD 2.86 for one attempt.
  - Funded HTTP tests verify delayed measurements, exact settlement, measured zero, invalid evidence, replay, and shutdown recovery.
  - B290 keeps dispatched media recovery under the worker while Ledger preserves its reservation.
  - All 27 alignment financial cases passed in 30.381 seconds. Complete funds regression passed in 166.568 seconds.
  - Expanded financial and catalog race checks passed in 159.478 seconds. Go format and static checks passed.
  - OpenAI Responses image measurements and the shared final stack gate remain open.
  - On 2026-09-22, the operator confirmed a 30% markup: `customer_price = provider_price * 1.30`.
  - The operator selected all providers and their supported operations under one shared billing contract.
  - The minimum funding amount is USD 5. Customers can spend their balance down to USD 0.
  - Paddle supplies payments and merchant-of-record services. The service must obey the applicable Paddle financial policies.
  - Reuse PoodleScanner and Hecate integrations and shared components. LLM Proxy has no native mobile application.
  - Shared decisions and current integration boundaries are in `docs/hosted-billing.md`.
  - Normal server construction now connects hosted completion and media admission to the existing price, journal, and Ledger components.
  - `make test-hosted-runtime` passed CLI configuration checks and funded text and image execution through the normal HTTP listener.
  - These tests verify automatic settlement, exact remainders, idempotent replay, and zero provider calls after financial rejection.
  - After runtime integration, `make test-hosted-billing` passed the billing, client, backup, and three browser tests. Go lint also passed.
  - The usage journal now shows request totals, itemized charges, and customer credits through the existing APIs.
  - Frontend lint and browser checks passed for exact amounts, pending and unresolved states, pagination, invalid responses, and narrow layouts.
  - The funded browser flow passed model selection, USD 5 funding, exact charges, replay, receipts, isolation, and grant suspension.
  - Four hosted browser tests passed at desktop and narrow widths with controlled Paddle and provider responses.
  - The operational command reads queue ages, comparison differences, and exact financial totals without financial writes or external calls.
  - `make test-hosted-signals` passed CLI and financial snapshot checks. Go lint passed.
  - B262 added normal HTTP acceptance for dictionary service charges, exact balance exhaustion, replay, and receipt recovery.
  - The text acceptance matrix passed every enabled catalog offering through all four public HTTP interfaces.
  - It verified platform authority, native model selection, exact costs and charges, automatic settlement, and replay across interfaces.
  - The same runtime fixture now verifies current image and audio inputs through `/v2`, including exact charges and media identity.
  - Image acceptance passed for 37 offerings across seven providers. Audio and mixed inputs each passed for eight offerings across two providers.
  - Changed bytes, removed media, and reversed attachments return HTTP 409 without additional provider work. Media input race checks passed.
  - `make test-hosted-runtime` and Go lint passed after the matrix change.
  - Speech financial tests passed each current ElevenLabs generation and conversion offering, including timestamped speech.
  - The tests check exact charges, account remainders, reservations, replay, and zero provider calls after unfunded rejection.
  - Missing usage, provider errors, and uncertain results keep funds for reconciliation without an automatic debit.
  - Related usage, rating, settlement, and exposure checks passed. Go lint passed after the test changes.
  - Dictation financial acceptance passed every enabled offering through both public HTTP interfaces.
  - It checks native model selection, duration and token rates, exact settlement, account remainders, and replay across interfaces.
  - Missing usage keeps the funds reservation and has no customer charge. Related dictation tests and Go lint passed.
  - Image financial checks passed generation, editing, JSON, stream events, exact charges, and account remainders.
  - FAL queue checks passed settlement, unresolved outcomes, excess cost, and recovery without duplicate provider work.
  - Funded queue recovery preserves one settlement after worker replacement and grant revocation.
  - Responses images keep funds for reconciliation because the image-tool meter remains unqualified.
  - Dictator synthesis tests passed real funds admission, exact duration charges, and Ledger settlement for both current synthesis models.
  - Cancellation, invalid durations, artifact loss, and usage write errors keep funds for reconciliation.
  - Related Dictator and speech regression checks passed. Go lint passed.
  - Actual Paddle sandbox inputs are absent from the process environment and all six repository private environment files.
  - Read-only sandbox requests succeeded with the existing PoodleScanner local API key. No active LLM Proxy product or price exists there.
  - F087 owns sandbox product, price, webhook, account identity, and actual qualification work without blocking development completion.
  - Complete provider-operation qualification and final CI remain open. F069 has ready PR 344.
  - A 2026-09-24 source review confirmed missing image-tool usage, alignment billed duration, and Dictator processed input duration.
  - The current dependency evidence is in the hosted billing runbook. These provider measurements remain in F070 scope.
  - The remaining commercial decisions and F065 through F069 implementation remain open.
  - The corrected stack CI run passed all Go tests, Python checks, and upstream race checks.
  - B266 records the remaining gate failure: `coverage total 95.3%, want 100.0%`.
  - B265 rejects an incomplete Responses image cost bound before dispatch. Complete Responses billing remains required.
  - `make test-hosted-billing` passed after B265, including clients, backup restoration, and four browser scenarios in 37.1 seconds.
  - Gateway PRs 423 through 426 are merged. Gateway v4.6.3 is published and installed.
  - The approved Dictator publication completed for SDK v1.12.0 and GPU image `ghcr.io/tyemirov/dictator:2.0.4`.
  - A fresh Go module cache verified the released SDK and all nine native input-usage responses.
  - The proxy now retains exact sample counts, sample rates, and input duration through adapter revision `dictator_speech_v1:2`.
  - Financial acceptance passed all five Dictator input operations and both subtitle modes in 46.488 seconds.
  - Tests verify exact costs, 30% markup, fractional remainders, replay, worker restart, and rejection before unfunded dispatch.
  - Missing or invalid measurements retain funds for reconciliation. Measured zero releases funds without a debit.
  - Go lint and formatting passed. B287 corrected the complete billing target after its package timeout.
  - The corrected billing target passed all Go groups, clients, database restoration, and four browser scenarios in 40.4 seconds.
  - Separate Dictator financial, input-usage, and artifact-transfer race checks passed in 449.297, 310.707, and 63.876 seconds.
  - Unknown native job states preserve held funds without charges or repeated dispatch. Six new cases passed race checks in 39.305 seconds.
  - Final Go lint and formatting passed. Stack CI passed all Go groups, executable probes, upstream race checks, and Python checks.
  - Its remaining failure is `coverage total 98.5%, want 100.0%`. B266 remains open.
  - OpenAI Responses image measurements, B266, and final stack CI remain open.
  Goal:
  Give a customer one account, one funded balance, and immediate access to approved services without provider account setup.
  Govern implementation and development acceptance across the five connected billing capabilities.
  Requirements:
  - Implement F065, F066, F067, F068, and F069 sequentially in dependency order.
  - Use this umbrella for shared decisions, interface ownership, and complete service acceptance.
  - Keep implementation details and component acceptance in the owning child issue.
  - Use a prepaid USD account balance with a USD 5 funding minimum and no unspent balance floor.
  - Cover all providers and their supported operations through one shared financial contract.
  - Calculate customer rates from provider rates with a 30% markup.
  - Record scope decisions before implementation depends on them.
  - Record every provider, supported operation, customer rate, fee, funding minimum, and maximum account exposure.
  - Use Paddle for payments and obey its applicable financial and refund policies.
  - Record the platform supplier, Paddle account, failure-charge policy, and financial retention policy.
  - Confirm provider commercial authorization and paid capacity before hosted activation for each offering.
  - Keep unresolved commercial choices visible without inventing rates, tax rules, or provider rights.
  - Use F065 for billing identity, platform credentials, grants, and customer onboarding.
  - Use F066 for request identities, billable attempts, usage evidence, and restart recovery.
  - Use F067 for immutable price snapshots, provider costs, customer charges, and maximum authorized costs.
  - Use F068 for funds reservations, ledger entries, admission, settlement, and financial account holds.
  - Use F069 for payment receipts, processor events, funding credits, reversals, and external reconciliation.
  - Reuse the current managed database, authentication boundary, provider catalog, and execution coordinators.
  - Reuse existing Paddle and Ledger code and approaches from PoodleScanner and Hecate.
  - Use shared component contracts for payment transport, signature verification, and financial operations.
  - Resolve shared component gaps in the owning package instead of creating another billing implementation.
  - Deliver browser flows without native mobile applications or native-store purchase integrations.
  - Add current schema resources through explicit migrations only when an actual stored-data inventory requires a transfer.
  - Keep billing schema extensions separate from historical telemetry conversion.
  - Start customer financial history from verified funding and journal records, not reconstructed telemetry totals.
  - Keep current customer-owned provider access as an explicit service option.
  - Keep each hosted provider assignment explicit and prevent automatic credential substitution.
  - Make sure every public route that can incur provider costs uses the same financial admission contract.
  - Include continuations, tool execution, disconnected clients, and durable media workers in the cost boundary.
  - Activate each hosted offering only after metering, bounded pricing, funding enforcement, and provider qualification pass.
  - Preserve uncertain financial outcomes until an audited reconciliation decision resolves them.
  - Give customers readable amounts, itemized charges, funding history, and actionable funding errors.
  - Coordinate catalog condition ownership with F036 and service commitment decisions with P006.
  - Keep new provider implementations with their existing capability issues.
  - Document the hosted architecture, state transitions, failure recovery, and component ownership in one current source document.
  - Add repository-native targets for component integration, complete billing acceptance, and processor sandbox qualification.
  - Require database backup and restore evidence for journal, ledger, reservations, and payment records together.
  - Add operational signals for unresolved attempts, settlement delay, reconciliation differences, and funded exposure.
  - Keep development completion separate from deployment, real payments, and provider invoice acceptance.
  - Obtain explicit operator authorization for production activation and any live financial qualification.
  - File reproducible defects discovered during acceptance as separate BugFix issues.
  Deliverables:
  - Completed F065 through F069 with linked validation evidence and resolved shared product decisions.
  - Hosted service architecture document, OpenAPI resources, customer onboarding, and billing dashboard.
  - Controlled end-to-end acceptance suite and a separate F087 record for actual processor sandbox qualification.
  - Operator launch checklist with provider qualification, rate evidence, recovery evidence, and remaining activation decisions.
  Validation:
  - Create a fresh account, complete funding with controlled processor responses, and use platform credentials through the customer interface.
  - Verify the exact customer charge, provider cost, funds release, and remaining balance for every supported provider operation.
  - Exhaust the available balance and prove subsequent rejected requests cause zero upstream work.
  - Exercise concurrent requests across tenants, idempotent retries, failed providers, client disconnects, and restarts.
  - Exercise payment duplication, delayed confirmation, refund, reversal, and uncertain provider outcomes.
  - Restore a consistent backup and prove retained financial records explain all accepted requests and payments.
  - Verify one customer's resources and financial evidence remain inaccessible to another customer.
  - Verify the rendered login, onboarding, model selection, funding, usage, and receipt flows on desktop and mobile widths.
  - Compare controlled payment receipts, usage journal entries, charge calculations, and ledger totals with expected fixtures.
  - Run `make ci` after the last application change and record the complete acceptance target result.
  - Mark this issue complete only after its development deliverables and acceptance requirements pass.

- [ ] [F064] (P0) Add Alibaba Model Studio US East access and its complete model inventory.
  Goal:
  Let users connect an Alibaba Cloud Model Studio workspace in US (Virginia), `us-east-1`.
  Make all models available through that workspace part of the integration scope, including third-party models.
  Keep access region and service deployment scope distinct.
  The 2026-09-13 investigation changed documentation only.
  The 2026-11-13 execution starts with a validated inventory export.
  Current execution order and account preparation are in `docs/backend-execution-plan.md`.
  Current source corrections:
  - The 2026-11-12 regional guide assigns US deployment scopes through workspaces.
  - Determine current exact selectors from the selected workspace inventory before catalog registration.
  - Treat the historical `-us` examples below as dated evidence, not a current selector requirement.
  - The Models API page still shows a shared US host. Live qualification must confirm the selected workspace inventory host.
  Inventory milestone on 2026-11-13:
  - Added `inventory-dashscope` with separate complete inference and deployment queries.
  - Added public CLI tests before production code. The initial test failed because the command was absent.
  - Independent review found that the initial URL rule accepted the reserved trial host.
  - Public regression tests reproduced dispatch to both trial hosts before the correction.
  - The corrected command rejects both trial hosts before HTTP dispatch.
  - Focused tests pass with all 55 new production statement blocks covered.
  - Independent completion review has no remaining actionable findings.
  - The inventory implementation passed all 15 CI gates with 100.0 percent Go statement coverage.
  - The first full CI result stopped during Go tests with `no space left on device`.
  - Removal of the rebuildable Go compiler cache restored 18 GiB of available space before validation resumed.
  - Changed files: `cmd/cli/dashscope_inventory.go`, `cmd/cli/dashscope_inventory_test.go`, `Makefile`, `configs/config.yml`, `docs/dashscope-responses.md`, and `docs/local-setup.md`.
  - The operator export adds source, region, unknown scope, collection, page, and exact model metadata fields.
  - Public HTTP event contracts are unchanged.
  - The initial live harness stopped before dispatch because the two DashScope inputs were absent.
  - The user approved a scoped key and private configuration for the verified Singapore workspace.
  - The authenticated export contains 186 inference models across 10 pages and 33 deployment models across two pages.
  - Raw metadata is in the ignored `_scratch/F064-dashscope-inventory-20261113.json` file.
  - A proxy smoke then rejected the missing workspace admission allocation before dispatch.
  - Independent review approved the exact workspace origin with four active slots and 24 queued slots.
  - Global admitted capacity is 708. The global active limit remains 32.
  - After that configuration change, connection verification and the Qwen 3.8 Flash text smoke returned HTTP 200.
  - The following CI run exposed the HeyGen allocation test's obsolete 680 total.
  - Both expected totals now use 708. Its HeyGen-specific allocation checks are retained, and the focused test passes.
  - Additional changed files: `internal/proxy/heygen_canonical_origins_test.go` and `docs/heygen-v3.md`.
  - Final CI after the configuration and test corrections passed all 15 gates, with 100.0 percent Go statement coverage.
  - Execution evidence is in `.mprlab/evidence/F064-inventory-20261113.json`.
  - F050 subsequently qualified Flash's five reasoning cases and ordered PNG/JPEG input with measured usage on 2026-11-13.
  - Flash is now enabled in source. Its publication and production activation are tracked in `docs/qwen-flash-production.md`.
  - The remaining catalog proposals, regional restrictions, and other-model qualification remain unresolved.
  Requirements:
  - Extend the current `dashscope` provider with US East workspace support.
  - Use the Alibaba Cloud labels and English credential setup link defined by I262.
  - Keep `configs/providers.yml` as the only runtime provider catalog.
  - Keep the account-owned provider connection and explicit tenant assignment from F063.
  - Use a pay-as-you-go API key from the same region and workspace as the API host.
  - Use `https://{WorkspaceId}.us-east-1.maas.aliyuncs.com/compatible-mode/v1` as the US East base URL.
  - Keep Singapore and US East available as explicit current regions.
  - Keep each current upstream model selector exact as established by the selected workspace inventory and API reference.
  - Show whether each US East offering uses Global or US service deployment scope.
  - Treat US East access as distinct from a guarantee of inference in Virginia.
  - Preserve model publishers such as Alibaba, DeepSeek, Moonshot, and Z.ai when Alibaba supplies the provider offering.
  - Keep each unqualified offering disabled until its required live checks pass.
  - Account for every inventory model with a supported route or an explicit implementation gap.
  - File separate Feature issues for public operations or protocol adapters that the current product does not support.
  Evidence checked on 2026-09-13:
  - Alibaba documents US East workspace endpoints for both Responses and Chat Completions.
  - The regions page distinguishes US East access from Global and US service deployment scopes.
  - The documented `qwen-plus-us` selector restricts inference to the US.
  - The Base URL page still lists `dashscope-us.aliyuncs.com`, but the newer regions page marks shared US access unsupported.
  - Both pages document the workspace endpoint selected above.
  - The US pricing tables include `qwen-plus-us`, `qwen3.6-flash-us`, `qwen-flash-us`, `deepseek-v4-pro-us`, and `deepseek-v4-flash-us`.
  - The same tables include Global offerings such as `qwen3.7-plus`, `deepseek-v4-pro`, `deepseek-v4-flash`, and `kimi-k3`.
  - These examples establish regional model availability in official documentation. They are not the complete workspace inventory.
  - No authenticated inventory request or live generation request ran during this investigation.
  Inventory procedure:
  - Call `GET https://{WorkspaceId}.us-east-1.maas.aliyuncs.com/api/v1/models` with `Authorization: Bearer {API_KEY}`.
  - Start with `page_no=1` and `page_size=20`.
  - Retrieve all pages through `output.total` without publisher, name, capability, or deployment-scope filters.
  - Read `output.models` and examine `success`, page counts, duplicate identifiers, and incomplete results.
  - Run separate queries with `service_site=global` and `service_site=united-states` to establish scope membership.
  - Record `provider`, `inference_provider`, modalities, features, token limits, prices, and `equivalent_snapshot` when present.
  - Separate models available for inference from models that require a separate deployment or external provider connection.
  - Preserve the response date, request ID, source host, and total count as inventory evidence.
  - Keep credentials out of inventory files and logs.
  - Compare the inventory with the US East console model list and each selected model's API reference.
  Implementation state recorded on 2026-09-13:
  - `configs/providers.yml` has one `dashscope` provider, four active Qwen offerings, and five disabled Qwen 3.8 candidates.
  - Its `base_url` pattern permits only `ap-southeast-1` workspace hosts.
  - `internal/proxy/account_connections_store.go` validates current connection fields through `validatedProviderFieldValue` and the catalog pattern.
  - Its current connection path does not require a new provider-specific authentication implementation.
  - `internal/proxy/management_store.go` also contains `managedProviderBaseURL` and `dashScopeWorkspaceHostSuffix` with a Singapore-only rule.
  - That rule applies to older persisted records. Examine its migration callers before deciding whether US East needs a code change there.
  - `internal/proxy/dashscope_responses.go` receives the resolved endpoint and upstream selector without a region check.
  - The existing text transport appends `/responses`, uses bearer authentication, and selects `dashscope_responses` with `synchronous_completion`.
  - Alibaba documents this protocol in US East. Basic text connectivity can reuse the existing adapter, subject to live qualification.
  - The codec supports text, image input, token limits, reasoning effort, usage, and terminal output handling.
  - Its output parser rejects unsupported output items. An OpenAI-compatible label does not establish support for every model capability.
  - The catalog schema and route selection have no access-region or service-deployment-scope restriction for an offering.
  - A wider URL pattern alone would expose one combined offering list to both regions.
  - `internal/proxy/provider_catalog_schema.go`, `internal/proxy/model_catalog.go`, and `internal/proxy/catalog_service.go` need a regional contract review.
  - No Alibaba model inventory importer or `/api/v1/models` upstream request exists in the inspected application and scripts.
  - Current discovery reads the validated YAML snapshot. It does not retrieve new models when a connection is saved.
  - Image generation, video, speech, embeddings, rerank, and realtime models require a per-operation adapter and public-contract assessment.
  - F022 supplies the durable media foundation. F024, F025, F026, and I046 contain related capability work.
  Deliverables:
  - Add a dated complete US East model inventory with exact selectors and scope membership.
  - Add a repeatable model inventory importer through a documented Makefile target.
  - Make the importer produce a proposed catalog change for review before runtime activation.
  - Add typed regional restrictions to catalog validation, connection selection, route admission, and applicable discovery responses.
  - Use the selected connection's region to prevent a route that is unavailable in that region.
  - Import supported offerings, limits, controls, prices, currencies, and price conditions from the regional sources.
  - Record unknown metadata explicitly where the current schema permits it.
  - Give every remaining model an exact missing adapter, public operation, qualification gate, or external prerequisite.
  - Add each required dependency issue before the affected model enters implementation.
  - Update `docs/provider-catalog.md`, `docs/dashscope-responses.md`, and the relevant README connection and live-test instructions.
  - Record the US East extension of P007's Singapore-only endpoint decision in current product documentation.
  - Keep I038, I226, and F050 qualification evidence separate from US East acceptance.
  Open Decisions:
  - The requested scope includes models available through US East, with both Global and US inference identified.
  - A US-only default for tenant selection requires a product decision. Do not infer it from the access-region name.
  - Automatic runtime inventory refresh is not specified. The initial proposal uses an operator importer and reviewed YAML changes.
  Validation:
  - First add public integration scenarios that fail for US East connection creation and unavailable regional model selection.
  - Examine connection creation, credential verification, tenant assignment, saved defaults, reload, and browser model selection.
  - Examine Singapore and US East connections together with distinct credentials and exact model selectors.
  - Examine malformed hosts, region mismatches, missing models, incomplete inventory pages, and safe provider errors.
  - Examine inventory completeness against the recorded upstream total and explicit disposition of every unique model.
  - Examine text, image input, usage, output limits, and reasoning controls for each advertised combination.
  - Run `make test-account-connections`, `make test-provider-catalog`, and `make test-dashscope-responses` for their affected contracts.
  - Run `make test-dashscope-media-limits` when image offerings change.
  - Add a focused Makefile target for inventory and regional route scenarios.
  - Run `make ci` after the last application change, as required by the repository policy.
  - Run the exact US East model matrix with the regional key and base URL through the live-provider harness.
  - Extend the live harness when its current inputs cannot select the complete regional matrix.
  - Record each model, scope, operation, response status, request ID, and result without credentials or private content.
  - Report repository validation, live-provider qualification, release, and production acceptance as separate gates.
  Sources:
  - [Regions and endpoints](https://www.alibabacloud.com/help/en/model-studio/regions).
  - [Base URL overview](https://www.alibabacloud.com/help/en/model-studio/base-url).
  - [List models API](https://www.alibabacloud.com/help/en/model-studio/list-models).
  - [Responses API](https://www.alibabacloud.com/help/en/model-studio/qwen-api-via-openai-responses).
  - [DeepSeek API and US East Chat Completions](https://help.aliyun.com/en/model-studio/deepseek-api).
  - [Regional model pricing](https://help.aliyun.com/en/model-studio/model-pricing).

- [!] [F061] (P1) Add GPT-6 Astra through the existing OpenAI provider.
  Goal:
  Add the requested exact `gpt-6-astra` model to current public text interfaces.
  Requirements:
  - Use the existing Responses transport and retain the current provider default.
  - Support the five documented reasoning levels from `low` through `max`.
  - Preserve image input, structured output, caller tools, web search, and current usage accounting.
  - Record verified context, input, output, media limits, and standard prices for both context tiers.
  - Reject unsupported effort and excessive requested output before provider dispatch.
  - Qualify the candidate with the existing authorized OpenAI key before activation.
  - Update management, discovery, clients, documentation, and browser acceptance together.
  Validation:
  - Start with failing public HTTP tests and cover the current Responses lifecycle.
  - Run live text, reasoning, image, structured-output, and caller-tool checks.
  - Run final CI after the last application change.
  Evidence:
  On 2026-09-07, the existing key returned HTTP 200 for exact model discovery, with `created=1787853604`.
  The catalog now enables Astra with five reasoning levels, image input, tools, web search, limits, and both standard price tiers.
  Public HTTP tests and both focused browser tests pass.
  Live checks passed for omitted effort, all five explicit efforts, image input, structured output, caller functions, and web search.
  Blocked:
  Final CI stopped at `Go files require formatting` for files in the active F060 Vertex change.
  Complete F060 formatting and rerun `make ci` before resolving F061.
  Production deployment belongs to the operator.
  Sources:
  - https://developers.openai.com/api/docs/models/gpt-6-astra
  - https://developers.openai.com/api/docs/pricing
- [!] [F060] (P1) {P012} Connect Gemini completion routes through Vertex API keys.
  Goal:
  Provide Vertex Gemini completion through the existing tenant API-key connection contract.
  Requirements:
  - Use the tested global `v1 generateContent` endpoint and exact qualified model IDs.
  - Accept one secret `api_key` field and send it through `x-goog-api-key`.
  - Use the key-only model path without a project or location segment.
  - Store each customer key in its encrypted tenant connection record.
  - Reject obsolete credential-profile fields and configuration declarations.
  - Keep inline requests independent of the separate F043 media staging work.
  - Map text, structured output, reasoning, media, finish reasons, and usage through the native Vertex contract.
  - Preserve public deadlines, output-limit errors, media order, and tenant isolation.
  - Qualify each affected offering, including both public dictation protocols where applicable.
  - Complete customer setup and public proxy acceptance before customer activation.
  Deliverables:
  API-key transport, catalog mappings, explicit operator-profile transition, public integration tests, and customer documentation.
  Validation:
  - Start with failing public HTTP tests for API-key connections and the new endpoint.
  - Verify key replacement, disconnect, tenant isolation, provider errors, cancellation, structured output, media, and exact usage.
  - Run Flash 3.8 proxy acceptance at concurrency 10 and complete final CI.
  - Record production acceptance after the separately approved cutover.
  Approval (2026-09-08):
  The user approved replacement of the operator credential-profile input with the customer API-key contract.
  This approval supersedes the initial OAuth requirements. Production deployment remains a separate action.
  Source:
  `docs/vertex-gemini-qualification.md` records 22 successful direct Vertex requests on September 7, 2026.
  Implementation (2026-09-07):
  - Added the native Vertex transport and tenant-bound Google OAuth profiles.
  - Added an explicit provider and offering activation contract.
  - Enabled four qualified Vertex text models and `gemini-3.5-transcribe-preview` for dictation.
  - Kept the unqualified Developer API offerings for Flash 3.8 and Flash-Lite disabled.
  - Created the dedicated service account in `llm-proxy-499919` and granted `roles/aiplatform.user`.
  - All 28 live proxy requests passed with that service account.
  - Public HTTP tests verify token refresh, cancellation, management verification, tenant isolation, media, structured output, usage, and provider failures.
  - Browser rendering accepts the Google credential profile contract.
  - Added `docs/vertex-gemini.md` with the explicit tenant cutover procedure.
  - Evidence: `docs/evidence/vertex-proxy-2026-09-07.json`.
  Validation:
  The first CI run stopped because the generated OpenAPI page was stale.
  The page was regenerated. The next CI run passed Go coverage at 100% and found five stale browser assertions.
  The corrected browser cases and candidate-harness test pass.
  Final `make ci` passed all 12 gates in 252 seconds with 100.0% Go statement coverage and 99 frontend browser tests.
  Evidence: `/tmp/llm-proxy-f060-ci-complete.log`.
  Blocked:
  P012 requires independent customer setup through the accepted API-key flow.
  The implemented operator credential profiles do not satisfy that requirement.
  The API-key revision has explicit user approval. Complete its proxy acceptance and the remaining P012 customer gates.
  The earlier operator procedure remains historical evidence.
  Exact Vertex prices remain unavailable until their import.
  API-key implementation (2026-09-08):
  - Replaced the operator profile with the tenant `api_key` field and `VERTEX_API_KEY` local binding.
  - Reused catalog authentication to send `x-goog-api-key` to the key-only model endpoint.
  - Removed the Google profile loader, OAuth dependency, and public profile credential kind.
  - Public HTTP tests cover valid replacement, rejected replacement, tenant isolation, disconnect, and obsolete-field rejection.
  - The initial API-key test failed with HTTP 400 before an upstream request. The corrected focused tests passed.
  - Flash 3.8 passed 70/70 public requests at concurrency 10 and all 15 connection and tenant checks.
  - Public p95 latency was 5.451 seconds. The maximum was 6.486 seconds with a 45-second deadline.
  - All 28 additional live offering checks passed, including both dictation endpoints.
  - The first live trial failed ten structured requests locally. The corrected trial used its own temporary asset store.
  - `docs/evidence/vertex-api-key-acceptance-2026-09-08-summary.json` retains the acceptance results and remaining gates.
  - Local `configs/.env` contains the approved Vertex key. Production configuration and catalog activation remain unchanged.
  - The OpenAPI artifact, browser validator, catalog guide, and Vertex runbook describe the current API-key contract.
  - Final `make ci` passed all 12 gates in 284 seconds with 100.0 percent Go statement coverage.
  - Governor and changed-prose checks passed. The tracker retains 79 language findings outside this change.
  - Changed contracts: Vertex uses `api_key`, `VERTEX_API_KEY`, and header authentication. The public profile credential kind was removed.
  - Changed files: the Vertex transport and tests, catalog and configuration validators, OpenAPI artifact, browser validator, dependencies, and runbooks.
  - Independent customer setup, live provider-key replacement, Google revocation, and production acceptance remain open.
  Reconciliation (2026-09-07):
  `docs/gemini-customer-connections.md` records the proposed F060 revision and customer acceptance gates.
  Retain the 28 successful requests as transport evidence only.
  Initial changed contracts (2026-09-07):
  The public credential kind adds `google_credential_profile`.
  The provider catalog adds `vertex_generate_content`, `google_credentials`, and provider/offerings `enabled` flags.
  Existing public request paths and event schemas are unchanged.
  Initial changed files (2026-09-07):
  - `configs/providers.yml`, `cmd/cli/config_file.go`, `go.mod`, and `go.sum`.
  - The Vertex codec, Google profiles, routing, catalog, management verification, media, and schema files in `internal/proxy/`.
  - `pkg/llmproxyclient/capabilities.go`, `scripts/render_public_site.mjs`, and `scripts/test_live_providers.sh`.
  - The related Go fixtures, public HTTP tests, CLI tests, operational tests, and browser tests.
  - `docs/vertex-gemini.md`, Vertex evidence, the provider guide, Gemini guides, OpenAPI, generated API page, README, and terminology.
- [!] [F054] (P1) Add Meta file dictation through the current public endpoints.
  Goal:
  Implement the file dictation part of P009, approved on 2026-09-06.
  Requirements:
  - Add `muse-voice-transcribe-1.0` with a native Meta ASR codec and synchronous dictation transport.
  - Send JSON settings in the multipart `request` part and WAV bytes in the `audio` part.
  - Use `PUSH_TO_TALK`, bearer authentication, and buffered JSON output.
  - Validate RIFF/WAVE structure, mono 16-bit PCM, 16 kHz or 24 kHz, and the ten-minute duration bound.
  - Bound the complete multipart request and preserve the smaller configured public upload limit.
  - Return the complete transcript through both current dictation endpoints.
  - Keep provider identifiers and error bodies private.
  - Preserve tenant defaults, management selection, client discovery, and usage classification.
  - Register a disabled candidate until provider access, retention evidence, and paid acceptance pass.
  - Record the published audio price and the exact request-bound evidence.
  Deliverables:
  Native codec, candidate catalog, public integration tests, and operator documentation.
  Validation:
  - Start with failing HTTP tests for both public dictation endpoints.
  - Prove valid audio, malformed audio, duration bounds, provider errors, cancellation, and tenant selection.
  - Run final CI and paid acceptance at both sample rates.
  - Resolve the file content-retention policy and exact 32 MB interpretation before activation.
  Source:
  `docs/meta-media-assessment.md`.
  Development (2026-09-06):
  The native `meta_transcription` codec and disabled candidate are implemented.
  Both public endpoints pass at 16 kHz and 24 kHz with complete transcript output.
  Public tests cover WAV validation, duration, request bounds, provider errors, cancellation, tenant defaults, usage, and client discovery.
  `make test-meta-transcription` and `make test-provider-catalog` pass.
  Final CI passed all 12 gates in 249 seconds with 100% Go coverage.
  Blocked:
  The existing key is available as `MUSE_API_KEY` in `configs/.env`.
  File retention evidence, the exact provider request bound, and paid acceptance at both sample rates remain required before activation.
- [ ] [F055] (P1) {F054} Add Meta file transcription controls and speaker results.
  Goal:
  Complete the structured file transcription scope approved under P009 on 2026-09-06.
  Requirements:
  - Expose `PUSH_TO_TALK`, `ENDPOINTING`, and `DIARIZATION` through typed media operation inputs.
  - Support keyword and language bias with provider-verified limits.
  - Preserve complete transcripts, turn identifiers, timestamps, and session-local speaker labels in typed results.
  - Keep text-only dictation as the existing F054 projection.
  - Support the documented file event stream through canonical operation events and final results.
  - Define partial replacement, delta assembly, terminal failure, and disconnect behavior explicitly.
  - Reuse tenant assets, retained results, capacity, cancellation observations, and usage from F022 and I046.
  - Update OpenAPI and the official client with the server contract.
  Validation:
  - Prove every mode and control through public HTTP and official client integration tests.
  - Prove ordered turns, overlap, speaker changes, partial revisions, tenant isolation, and restart behavior.
  - Qualify real speech for all declared modes before activation.
  Source:
  `docs/meta-media-assessment.md`.
- [ ] [F056] (P1) {I046} Add tenant-owned Meta realtime transcription sessions.
  Goal:
  Implement the full realtime transcription scope approved under P009 on 2026-09-06.
  Requirements:
  - Define authenticated session resources and a typed audio and event transport under the current gateway namespace.
  - Keep the provider key in the backend handshake and the native session identifier private.
  - Support the three transcription modes, keyword bias, language bias, partial modes, and audio progress.
  - Validate mono 16-bit PCM at 16 kHz or 24 kHz and enforce documented pacing and session limits.
  - Map final transcripts, turn boundaries, speaker labels, errors, and close codes to one canonical event schema.
  - Define explicit end-of-input, cancellation, disconnect, and session-expiry behavior.
  - Keep new connections distinct because Meta provides no resume token.
  - Enforce tenant fairness and shared provider-account concurrency and session-start limits.
  - Define content retention, metadata-only provider logging, and processed-audio usage before activation.
  - Update the server, OpenAPI, official client, and session example together.
  Validation:
  - Start with public session tests against a controlled WebSocket provider.
  - Prove handshake timeout, pacing errors, partial revisions, overlapping turns, cancellation, and resource cleanup.
  - Qualify both sample rates, all modes, terminal events, and provider usage with real audio.
  Source:
  `docs/meta-media-assessment.md`.
- [ ] [F057] (P1) {I046} Add Meta image generation and edit operations.
  Goal:
  Implement the full image endpoint scope approved under P009 on 2026-09-06.
  Requirements:
  - Add `muse-image-1.0` generation and edits through durable tenant-owned media operations.
  - Preserve ordered input assets and implement native JSON and required multipart request forms.
  - Expose verified output count, aspect ratio, file format, reasoning, moderation, and internal tool controls.
  - Support completed image events with truthful completion and cancellation observations.
  - Transfer provider output into authenticated tenant assets before operation success.
  - Keep provider URLs and file identifiers private and implement required staging cleanup.
  - Reconcile uncertain submissions through F022 evidence without automatic duplicate generation.
  - Verify endpoint-specific input bounds, output URL lifetime, retention, and safety error behavior.
  - Record per-image cost and shared account limits separately from informational token counts.
  - Update the server, OpenAPI, official client, discovery, and examples together.
  Validation:
  - Prove generation, edits, controls, ordered inputs, output integrity, isolation, and uncertain dispatch through public integration tests.
  - Qualify each declared operation and format, required cleanup, and usage with the Meta account before activation.
  Source:
  `docs/meta-media-assessment.md`, with P011 as the current shared operation contract.
- [ ] [F058] (P1) {F057} Add Meta conversational image operations.
  Goal:
  Complete the Responses image conversation scope approved under P009 on 2026-09-06.
  Requirements:
  - Model image conversation state as tenant-owned resources linked to durable operations and assets.
  - Support successive generation and edit turns with ordered references and all verified image controls.
  - Keep signed image identifiers, provider response identifiers, and native replay items private.
  - Define one canonical retention and replay policy from verified Meta contracts.
  - Validate input ownership, replay order, expiry, deletion, and provider history failures at their boundaries.
  - Preserve immutable accepted intent, idempotency, dispatch evidence, and usage for each turn.
  - Update OpenAPI, official client methods, and a complete conversation example.
  Validation:
  - Prove successive edits, cross-tenant rejection, expired references, interrupted turns, cleanup, and duplicate convergence.
  - Verify real provider replay and deletion behavior before activation.
  Source:
  `docs/meta-media-assessment.md`.
- [ ] [F059] (P1) Add all six approved SiliconFlow provider offerings.
  Goal:
  Implement the full P010 expansion approved on 2026-09-06.
  Requirements:
  - Add GLM-5.3, dated DeepSeek V4 Pro and Flash, Kimi K3, Hy3, and LongCat 2.0.
  - Use the exact upstream selectors recorded in `docs/siliconflow-expansion.md`.
  - Verify each provider-specific reasoning control, context, output limit, media capability, and price.
  - Resolve the conflicting Kimi K3 and LongCat output limits before canonical registration.
  - Include Kimi image input after its provider-specific formats and limits are verified.
  - Keep existing provider defaults and tenant selections unchanged.
  - Add missing model publishers and families with verified weight-access metadata.
  - Qualify complete candidate catalogs independently of shared exact-model activation.
  - Keep unqualified offerings outside the canonical catalog when their shared model is already enabled.
  - Update management, public discovery, clients, examples, and generated artifacts with qualified offerings.
  Validation:
  - Add failing public integration tests before each implementation change.
  - Prove exact dispatch, reasoning, usage, continuation, invalid inputs, media, and saved defaults.
  - Verify authenticated model discovery and each declared capability through the disposable proxy.
  - Run final CI and preserve provider acceptance separately from production activation.
  Source:
  `docs/siliconflow-expansion.md`.
- [!] [F051] (P1) Add GLM 5.3 and GLM 5.3 Flash text routes.
  Goal:
  Add both current Z.AI models through the international general API.
  Requirements:
  - Register exact models `glm-5.3` and `glm-5.3-flash` as disabled text candidates.
  - Use synchronous Chat Completions with `max_tokens` and enabled thinking.
  - Accept only `low`, `high`, and `max` reasoning effort.
  - Preserve provider-default effort when the caller omits the field.
  - Record the 1M-token context, 131,072-token output maximum, and current prices.
  - Identify the Flash promotion expiration separately from its list prices.
  - Use the existing `glm-5` family with verified open weights.
  - Keep the current Z.AI default and existing model identities.
  - Keep both candidates disabled until live provider qualification passes.
  Validation:
  - Start with failing public HTTP tests for both models.
  - Verify all public text endpoints, each effort, continuation, private reasoning, and usage.
  - Verify rejection of unsupported effort, media, structured output, and excessive output budgets.
  - Verify catalog metadata and candidate exclusion from public discovery.
  - Run final CI and both disposable live candidate commands.
  Sources:
  - https://docs.z.ai/guides/llm/glm-5.3
  - https://docs.z.ai/guides/vlm/glm-5.3-flash
  - https://docs.z.ai/api-reference/llm/chat-completion
  - https://docs.z.ai/guides/overview/pricing
  - https://huggingface.co/zai-org/GLM-5.3
  - https://huggingface.co/zai-org/GLM-5.3-Flash
  Implementation (2026-09-05):
  The private catalog contains both disabled text candidates with exact upstream identifiers, reasoning levels, output limits, and prices.
  The existing thinking adapter sends `thinking.type: enabled` and each explicit effort.
  The Flash record separates list prices from its promotion, which ends at 2026-09-09 16:00 UTC.
  The initial HTTP tests failed with `unknown model` for both identifiers.
  The focused target now passes 24 text requests and 24 continuations across both models.
  It verifies visible output, private reasoning, usage totals, unsupported inputs, and output budget rejection.
  Public catalog and browser tests verify candidate exclusion from discovery.
  Final CI passes all 12 gates and 95 browser tests with 100.0% Go statement coverage in 222 seconds.
  Evidence: `/tmp/llm-proxy-f051-red.log`, `/tmp/llm-proxy-f051-focused.log`, and `/tmp/llm-proxy-f051-ci.log`.
  Changed files:
  `configs/providers.yml`, `internal/proxy/zai_current_models_test.go`, `tests/e2e/management-ui.spec.js`, `Makefile`,
  `README.md`, `docs/provider-catalog.md`, and `docs/zai-current-models.md`.
  Public event schemas did not change.
  Blocked:
  `ZAI_API_KEY` is absent from the process and all six private repository environment files.
  Both disposable live commands stopped before dispatch with `required catalog environment is not set: ZAI_API_KEY`.
  No live GLM 5.3 or Flash request ran.
  The operator must configure the key and complete both candidate qualifications before activation.
  Evidence: `/tmp/llm-proxy-f051-glm-5.3-live.log` and `/tmp/llm-proxy-f051-glm-5.3-flash-live.log`.
- [!] [F052] (P2) Add image input for GLM 5.3 Flash.
  Goal:
  Expose the current Flash image contract after F051 text registration.
  Requirements:
  - Verify the exact image byte unit, strict size boundary, dimensions, and image count limit.
  - Add JPEG and PNG input through `image_url` content blocks on the existing Chat Completions route.
  - Enforce the documented image dimensions through an explicit media admission contract.
  - Expose current limits and their sources in the public catalog.
  - Keep the candidate disabled until live image qualification passes.
  Validation:
  - Start with failing public HTTP tests for ordered images and every published admission limit.
  - Verify private reasoning and text continuation with image input.
  - Run final CI and the disposable live candidate media command.
  Evidence (2026-09-05):
  The Flash model guide documents image URLs and Base64 Data URLs.
  The current OpenAPI image schema specifies JPEG and PNG, images under 5M, and dimensions at most 6000 by 6000.
  Its 150-image limit names older models and does not explicitly name GLM 5.3 Flash.
  Before F052, the proxy media schema supported byte and count limits but had no image dimension limit.
  Sources:
  - https://docs.z.ai/guides/vlm/glm-5.3-flash
  - https://docs.z.ai/openapi.json
  Implementation (2026-09-05):
  The disabled Flash candidate accepts ordered JPEG and PNG attachments through the existing Chat Completions adapter.
  The catalog and public offering expose explicit `image_mime_types`.
  Image dimensions use `image_width_pixels` and `image_height_pixels`, with 6000-pixel bounds for each attachment.
  Header checks apply to inline images and tenant assets before dispatch.
  Oversized dimensions return HTTP 413. Malformed images, MIME mismatches, and unsupported formats return HTTP 400.
  Tests verify image order, private reasoning, continuation, usage, asset reader integrity, catalog validation, and Go client discovery.
  The renderer accepts valid format and dimension metadata and rejects invalid combinations.
  The initial HTTP test failed with HTTP 400 `unsupported provider capability` for Flash image input.
  Focused image and text tests pass.
  Final CI passes all 12 gates and 96 browser tests with 100.0% Go statement coverage in 225 seconds.
  Evidence: `/tmp/llm-proxy-f052-red.log`, `/tmp/llm-proxy-f052-focused.log`, and `/tmp/llm-proxy-f052-ci.log`.
  Changed files:
  `configs/providers.yml`, `internal/proxy/provider_catalog_schema.go`, `internal/proxy/model_catalog.go`,
  `internal/proxy/provider_types.go`, `internal/proxy/provider_registry.go`, `internal/proxy/catalog_service.go`,
  `internal/proxy/public_capabilities.go`, `internal/proxy/message_media.go`, `internal/proxy/media_limits.go`,
  `internal/proxy/image_dimensions.go`, `internal/proxy/image_dimensions_internal_test.go`,
  `internal/proxy/zai_image_test.go`, `internal/proxy/zai_current_models_test.go`, `pkg/llmproxyclient/capabilities.go`,
  `scripts/render_public_site.mjs`, `tests/e2e/public-site-renderer.spec.js`, `Makefile`, `docs/openapi.yaml`,
  `site/docs/index.html`, `README.md`, `docs/provider-catalog.md`, and `docs/zai-current-models.md`.
  Public catalog changes: optional offering field `image_mime_types` and media-limit unit `pixels`.
  Public event schemas did not change.
  Blocked:
  The provider's image-size rule says under 5M but does not define the byte unit.
  Its image-count rule names older models and does not explicitly include Flash.
  The catalog records the exact image-byte, image-count, and total request bounds as unknown.
  Provider clarification or equivalent authoritative evidence must establish these bounds before activation.
  `ZAI_API_KEY` is absent from the process and all six private repository environment files.
  The disposable media command stopped before dispatch with `required catalog environment is not set: ZAI_API_KEY`.
  No live Flash image request ran. Live image qualification requires the key.
  Evidence: `/tmp/llm-proxy-f052-live.log`.
- [x] [F050] (P0) Add current hosted Qwen 3.8 models.
  Goal:
  Add the current Qwen 3.8 models through the Singapore DashScope workspace connection.
  Requirements:
  - Register `qwen3.8-max`, `qwen3.8-max-0902`, `qwen3.8-flash`, `qwen3.8-2.4t-a95b`, and `qwen3.8-27b`.
  - Verify each model's hosted limits and image contract before registration.
  - Use synchronous Responses requests with `store: false`.
  - Expose the distinct `none`, `low`, `medium`, and `xhigh` reasoning levels.
  - Send explicit effort in `reasoning.effort` and preserve omission.
  - Record current Singapore prices and exact verified limits.
  - Keep candidates disabled until live text, reasoning, and declared media checks pass.
  - Preserve the current default and existing model identities.
  Validation:
  - Start with failing public HTTP integration tests.
  - Verify exact dispatch, effort, continuation, visible output, usage, and declared image input.
  - Verify catalog metadata and candidate exclusion from public discovery.
  - Run final repository CI. F095 owns remaining live candidate qualification and production activation.
  Sources:
  - https://www.alibabacloud.com/help/en/model-studio/qwen-api-via-openai-responses
  - https://www.alibabacloud.com/help/en/model-studio/text-generation-model
  - https://www.alibabacloud.com/help/en/model-studio/vision-model
  - https://www.alibabacloud.com/help/en/model-studio/model-pricing
  Evidence (2026-09-05):
  The Responses reference lists all five identifiers.
  The pricing reference lists all five for Singapore.
  `DASHSCOPE_API_KEY` and `DASHSCOPE_BASE_URL` are absent from the process and six private repository environment files.
  The hosted model pages confirm a 1,000,000-token context and 131,072-token output maximum for all five identifiers.
  The hosted `qwen3.8-2.4t-a95b` route accepts text only. The other four accept image input.
  Additional sources:
  - https://help.aliyun.com/en/model-studio/qwen3-8-max
  - https://help.aliyun.com/en/model-studio/qwen3-8-flash
  - https://help.aliyun.com/en/model-studio/qwen3-8-2-4t-a95b
  - https://help.aliyun.com/en/model-studio/qwen3-8-27b
  Implementation (2026-09-05):
  The private catalog contains all five disabled candidates with current Singapore prices and verified limits.
  Four candidates accept image input. The hosted 2.4T offering accepts text only.
  The two open models use the `qwen3-8` family with `open_weights` metadata.
  The DashScope codec sends each explicit effort in `reasoning.effort` and preserves omission.
  Public tests cover all five models, 25 text requests, 25 continuations, usage, output limits, and declared image behavior.
  Public metadata and browser tests verify candidate exclusion from discovery.
  Final CI passes all 12 gates and 95 browser tests with 100.0% Go statement coverage in 211 seconds.
  Evidence: `/tmp/llm-proxy-f050-focused.log` and `/tmp/llm-proxy-f050-ci.log`.
  Changed files:
  `configs/providers.yml`, `internal/proxy/provider_types.go`, `internal/proxy/model_catalog.go`,
  `internal/proxy/provider_router.go`, `internal/proxy/dashscope_responses.go`, `internal/proxy/provider_media_edges_internal_test.go`,
  `internal/proxy/qwen_current_models_test.go`, `tests/e2e/management-ui.spec.js`, `Makefile`, `README.md`,
  `docs/provider-catalog.md`, `docs/dashscope-responses.md`, and `docs/qwen-current-models.md`.
  Public event schemas did not change.
  Flash continuation (2026-11-13):
  The user approved a scoped key and the private Singapore workspace configuration.
  Connection verification and the `qwen3.8-flash` text smoke returned HTTP 200 through the disposable proxy.
  The Flash-only continuation passed all five live reasoning cases and ordered PNG/JPEG input with positive, consistent token usage.
  Flash is enabled in the source catalog. Public and tenant discovery, explicit dispatch, retained provider defaults, image boundaries, and browser selection after reload pass focused checks.
  The qualification harness now has an explicit measured-usage mode with safe timing evidence and a 4,096-token per-response limit.
  Alibaba's Responses input truncation and per-response budget semantics are documented in the current model guide and production runbook.
  The other four candidates still need model grants and their complete live qualification; those candidates remain disabled.
  Final `make ci` passed all 15 gates with 100.0% Go statement coverage in 839 seconds.
  All 177 frontend browser tests and 13 authentication browser tests passed. Independent final review found no remaining actionable findings.
  Resolution: All five candidates are implemented and repository-validated. Flash is qualified and enabled in source; the other four remain disabled.
  F095 owns remaining model grants, live qualification, source activation, release, deployment, and TellTale production acceptance.
  Current evidence: `.mprlab/evidence/F050-flash-20261113.json` and `docs/qwen-flash-production.md`.
  Flash continuation changed files:
  `configs/providers.yml`, `scripts/test_live_providers.sh`, `internal/proxy/qwen_current_models_test.go`,
  `internal/proxy/dashscope_media_limits_test.go`, `internal/proxy/management_test.go`, `tests/capabilities_test.go`,
  `tests/live_provider_qualification_test.go`, `tests/e2e/management-ui.spec.js`,
  `docs/qwen-current-models.md`, `docs/dashscope-responses.md`, `docs/provider-catalog.md`,
  `docs/backend-execution-plan.md`, `docs/qwen-flash-production.md`, and the Flash execution record.
  Public event schemas did not change. The public catalog adds the qualified Flash offering.
  Evidence: `/tmp/llm-proxy-f050-qwen3.8-*-live.log`.
- [!] [F049] (P1) Add Muse Spark 1.3.
  Goal:
  Add the current Standard-tier Meta text model with explicit reasoning controls.
  Requirements:
  - Register exact model `muse-spark-1.3` as disabled until live qualification passes.
  - Use the existing synchronous Chat Completions transport and `max_completion_tokens`.
  - Support `minimal`, `low`, `medium`, `high`, `xhigh`, and `max` reasoning effort.
  - Preserve provider-default reasoning when the caller omits the effort.
  - Record the 1,048,576-token context window and current Standard prices.
  - Preserve the current Meta default and existing offerings.
  Validation:
  - Start with failing public HTTP integration tests.
  - Verify exact dispatch, reasoning, visible continuation, usage, and rejection of unsupported structured output.
  - Verify catalog metadata and candidate exclusion from public discovery.
  - Run final CI and the disposable live candidate command.
  Sources:
  - https://research.meta.ai/blog/introducing-muse-spark-1-3
  - https://dev.meta.ai/docs/models
  - https://dev.meta.ai/docs/reasoning
  - https://dev.meta.ai/docs/protocols/chat-completions
  - https://dev.meta.ai/docs/pricing-rate-limits
  Scope:
  This addition uses Standard-tier text through the current Meta adapter.
  Media, structured output, caller tools, and a Meta Responses transport require separate contracts.
  The current model and reasoning guides confirm `max` for Standard-tier Muse Spark 1.3.
  The protocol parameter table has not added `max` to its general list.
  Live qualification must verify each explicit effort before activation.
  Implementation (2026-09-05):
  The private catalog contains the disabled Standard-tier model, context window, and three price components.
  The shared Chat Completions effort vocabulary now includes the six declared Meta values.
  Each offering still restricts its own accepted effort values.
  Tests verify all three public text endpoints, omission, six efforts, continuation, usage, and catalog metadata.
  Tests also verify rejection of unsupported structured output and candidate exclusion from public discovery.
  Final CI passes all 12 gates with 100.0% Go statement coverage in 197 seconds.
  Evidence: `/tmp/llm-proxy-f049-ci.log` and `/tmp/llm-proxy-f049-focused-final.log`.
  Changed files:
  `configs/providers.yml`, `internal/proxy/provider_types.go`, `internal/proxy/meta_current_models_test.go`,
  `Makefile`, `tests/e2e/management-ui.spec.js`, `README.md`, `docs/provider-catalog.md`,
  `docs/implementation/provider-routing-plan.md`, and `docs/meta-current-model.md`.
  Public event schemas did not change.
  Blocked:
  Final CI stopped with `Go files require formatting: ./internal/proxy/vertex_test.go` during the active F060 change.
  Browser setup stopped with `public_capabilities_invalid: catalog.providers[10].credential_kinds`.
  Complete the shared validation after F060 resolves these failures.
  Acceptance (2026-09-07):
  The existing Meta key passed verification, omitted effort, and all six explicit efforts with HTTP 200.
  All live Meta tests use `MUSE_API_KEY`, as required by the user.
  After the final name change, live key verification and a Muse Spark 1.3 text request passed with HTTP 200.
  The catalog environment binding and the entry in `configs/.env` use that exact name.
  The key value is unchanged.
  A CLI regression assertion requires this exact binding in live discovery.
  Live verification and all seven reasoning cases passed again through this binding.
  Evidence: `/tmp/llm-proxy-muse11-live.log`.
  The catalog now enables Muse Spark 1.3.
  Focused public HTTP tests pass, and discovery and browser expectations include the enabled model.
  Production deployment belongs to the operator.
  Evidence: `/tmp/llm-proxy-f049-qualified-live.log`, `/tmp/llm-proxy-f049-activation-green.log`, `/tmp/llm-proxy-f049-browser.log`, and `/tmp/llm-proxy-f049-activation-ci.log`.
- [x] [F048] (P1) Add Grok 4.6.
  Goal:
  Expose the exact current xAI model after live qualification.
  Requirements:
  - Add `grok-4.6` as a disabled candidate in the existing Grok family.
  - Declare its 500,000-token context, JPEG/PNG inputs, structured output, and function calls.
  - Support `low`, `medium`, `high`, and `xhigh` through `reasoning.effort`.
  - Preserve the provider default when effort is omitted.
  - Record standard prices below 200,000 input tokens and at or above that threshold.
  - Preserve synchronous Responses requests with `store:false` and private reasoning output.
  - Keep `grok-4.3` as the provider default.
  - Qualify the exact model through the provider account before activation.
  Validation:
  - Start with failing public HTTP tests.
  - Verify all efforts, images, structured output, function calls, and disabled discovery.
  - Run final CI after the last implementation change.
  Sources:
  - https://docs.x.ai/developers/models/grok-4.6
  - https://docs.x.ai/developers/model-capabilities/text/reasoning
  - https://docs.x.ai/developers/model-capabilities/images/understanding
  - https://docs.x.ai/developers/pricing
  Implementation:
  The disabled offering includes the current context, image limits, reasoning controls, caller functions, and both standard price tiers.
  The `xai_responses` reasoning adapter sends `reasoning.effort` and preserves omission.
  Public HTTP tests verify every effort, private reasoning, usage, image bytes, structured output, and a complete function-call round trip.
  Browser discovery excludes the candidate. The xAI default remains `grok-4.3`.
  Validation:
  Focused HTTP tests pass. Final CI passes all 12 gates and 95 browser tests with 100.0% Go statement coverage in 185 seconds.
  The Governor check passes. Changed technical prose has no STE findings.
  The original attempt stopped before dispatch because the key was missing.
  M031R verified the current key on December 14, 2026. [Grok 4.6](../docs/grok-current-model.md#qualification) passed omitted and all four explicit efforts with measured usage, image input, strict schema and a two-turn caller function. Public and tenant discovery now include the exact ID. The default stays on Grok 4.3. All 16 CI gates passed with 100.0% Go statement coverage.

- [!] [F047] (P1) Add Gemini 3.8 Flash and 3.5 Flash-Lite.
  Goal:
  Expose both current Gemini models through the existing text and media contract after live qualification.
  November 28 update: Developer 3.8 Flash completed its exact live qualification under B359 and is enabled in source. TellTale-tenant Flash-Lite acceptance remains pending. See the current Gemini qualification guide for receipts.
  Requirements:
  - Add exact IDs `gemini-3.8-flash` and `gemini-3.5-flash-lite` as disabled candidates.
  - Declare their 1,048,576-token input context and 65,536-token output limit.
  - Support text, image, audio, and the existing structured output contract.
  - Declare `low`, `medium`, and `high` for Gemini 3.8 Flash.
  - Also declare `minimal` for Gemini 3.5 Flash-Lite.
  - Preserve provider defaults when the caller omits effort.
  - Record current standard prices and Gemini 3.8 Flash's introductory price period.
  - Reuse the current Gemini Interactions transport and provider default.
  - Qualify reasoning, media, and each model's declared completion lifecycle before activation.
  - For Gemini 3.8 Flash, also qualify active retrieval, cancellation, and deletion.
  - For Flash-Lite, qualify synchronous key verification and completion without storage.
  - Keep candidates disabled when any required provider check fails.
  Validation:
  - Start with failing public HTTP and candidate CLI tests.
  - Verify exact metadata, request payloads, errors, and public discovery.
  - Run each exact model through the disposable provider harness.
  - Run final CI after the last implementation change.
  Implementation:
  - Both exact offerings are disabled. They declare current efforts, context, output, standard prices, and the common 20 MB inline media bound.
  - Public HTTP tests cover reasoning, structured output, media order, Files API routing, cleanup, and catalog metadata.
  - The candidate CLI selects each exact model and rejects unknown selections before dispatch.
  - Browser discovery excludes both candidates. The default remains `gemini-3.5-flash`.
  Blocked:
  - Both Models API requests passed and confirmed the declared token limits.
  - Gemini 3.8 Flash returned HTTP 429 with a free-tier request limit of 5.
  - A later lifecycle probe timed out before its first response. Its stored lifecycle remains unqualified.
  - After B197, Flash-Lite passed the direct reasoning matrix, proxy key verification, omitted-effort text, and image input.
  - Flash-Lite's full proxy reasoning matrix timed out on its next request.
  - Live audio remains unqualified for both models. Both candidates remain disabled until all applicable checks pass.
  Local validation:
  - Focused HTTP, candidate CLI, and browser checks pass.
  - Initial CI rejected a migration-test target that selected a disabled candidate: `reason=dangling_reference`.
  - The fixture now selects from enabled offerings. The Go suite passes with 100.0% statement coverage.
  - Final CI passes all 12 gates, including 95 browser tests, in 185 seconds.
  Sources:
  - https://ai.google.dev/gemini-api/docs/models/gemini-3.8-flash
  - https://ai.google.dev/gemini-api/docs/models/gemini-3.5-flash-lite
  - https://ai.google.dev/gemini-api/docs/thinking
  - https://ai.google.dev/gemini-api/docs/pricing
  Acceptance refresh (2026-09-05):
  Independent runs with the repository credential reproduced both provider blockers.
  Gemini 3.8 Flash timed out after 45,005 milliseconds with no response bytes at the first omitted-effort request.
  Flash-Lite passed omitted effort and all four explicit efforts. Its background completion creation returned HTTP 400.
  Neither run reached the required full stored lifecycle. Both candidates remain disabled.
  Evidence: `/tmp/llm-proxy-f047-gemini38-recheck.log` and `/tmp/llm-proxy-f047-lite-recheck.log`.
  The unchanged candidate harness passed all 12 CI gates for I234 before these paid runs.
  Latest acceptance refresh (2026-09-05):
  Gemini 3.8 Flash passed omitted, `low`, and `medium` effort with HTTP 200.
  Its `high` effort request returned HTTP 429. The run stopped before the stored lifecycle checks.
  The candidate remains disabled until all required acceptance checks pass.
  Evidence: `/tmp/llm-proxy-f047-gemini38-goal-refresh.log`.
  Root cause diagnosis (2026-09-06, I251 and B197):
  Gemini 3.8 Flash's HTTP 429 reports `generate_content_free_tier_requests, limit: 5` and a retry delay of approximately 41 seconds.
  Flash-Lite's HTTP 400 states: `Model 'gemini-3.5-flash-lite' does not support background interactions.`
  B197 corrects its catalog lifecycle and candidate checks to synchronous completion.
  The direct candidate matrix then passed omitted, minimal, low, medium, and high effort with HTTP 200.
  Flash-Lite also had a transient HTTP 500 high-demand response during diagnosis.
  Evidence: `/tmp/llm-proxy-f047-gemini38-diagnosis.log`, `/tmp/llm-proxy-f047-lite-background-diagnosis.log`, and `/tmp/llm-proxy-b197-lite-live.log`.
  Flash-Lite's corrected proxy route passed key verification, omitted-effort text, and the image smoke test with HTTP 200.
  Its full proxy reasoning matrix stopped on the next request after a 45,003-millisecond timeout.
  A separate Gemini 3.8 Flash lifecycle probe also timed out before its first response.
  Both candidates remain disabled. Full proxy reasoning, applicable stored lifecycle checks, and live audio still require acceptance.
  Evidence: `/tmp/llm-proxy-b197-lite-proxy-live.log`, `/tmp/llm-proxy-b197-lite-media-declared-env.log`, and `/tmp/llm-proxy-f047-flash-lifecycle-diagnosis.log`.
  Vertex alternative (2026-09-07):
  F060 qualified both exact models through the public Vertex proxy with the dedicated service account.
  These Vertex offerings are enabled. The Developer API offerings remain disabled.
  See `docs/vertex-gemini.md` for the tenant cutover.
- [!] [F045] (P1) Add MiniMax M3 to the current text and image routes.
  Goal:
  Add the current M3 model through the existing MiniMax tenant connection.
  Requirements:
  - Add exact model `minimax-m3` and upstream selector `MiniMax-M3`.
  - Declare a separate open-weight MiniMax M3 family.
  - Use the existing Chat Completions transport and MiniMax request profile.
  - Record a 1,000,000-token context and 524,288-token output maximum.
  - Preserve the `minimax-m2.7` default and existing tenant selections.
  - Support the current canonical JPEG, PNG, and WebP image inputs.
  - Record documented image and request limits with current sources.
  - Record standard input, output, and cache-read prices for both context tiers.
  - Keep M3 disabled until live text and image qualification passes.
  - Add an explicit candidate mode to the disposable live harness.
  - Enable the selected candidate only in the copied catalog for that run.
  - Preserve standard discovery and reject invalid candidate selections.
  Sources:
  - https://platform.minimax.io/docs/api-reference/text-openai-api
  - https://platform.minimax.io/docs/api-reference/text-chat-openai
  - https://platform.minimax.io/docs/guides/pricing-paygo
  - https://huggingface.co/MiniMaxAI/MiniMax-M3
  Validation:
  - Prove exact routing, usage, reasoning separation, and output-limit rejection.
  - Prove image serialization and media rejection through public HTTP requests.
  - Prove disabled discovery and candidate-only activation in a copied catalog.
  - Prove candidate prices and capabilities through HTTP.
  - Prove the browser omits the disabled candidate.
  - Run focused tests, final CI, and live text and image qualification.
  Progress (2026-09-05):
  - Added the disabled M3 model, its provider offering, limits, and both standard price tiers.
  - Public HTTP tests prove routing, image input, output limits, usage, prices, and key verification.
  - The initial route test returned HTTP `400` because M3 was absent.
  - Added `--candidate-model` to enable one disabled model only in the disposable catalog.
  - CLI tests prove exact copied activation and rejection of invalid candidate selectors.
  - The initial candidate test failed with an unknown argument error.
  - `make test-minimax-m3` and `make test-live-candidate-contract` passed.
  - The first CI run found duplicate activation fields in the catalog test fixture.
  - Corrected the fixture to accept both activation states. `make test-provider-catalog` passed after the correction.
  - Browser validation exposed B193 when the disabled candidate left an empty public model family.
  - B193 now excludes unused runtime families. I247 completes the retirement test before database cleanup.
  - Final CI passed all 12 gates in 181 seconds with 100% Go statement coverage and 95 browser tests.
  - Evidence: `/tmp/llm-proxy-f045-b193-i247-ci.log`. Public event schemas did not change.
  - Added the M3 runbook and updated current catalog and route documents.
  Blocked:
  `MINIMAX_API_KEY` is absent from the process and all six authorized private environment files.
  `make test-live-minimax-m3 LIVE_ENV_FILE=configs/.env` stopped before a provider call with this error:
  `error: minimax requested but required catalog environment is not set: MINIMAX_API_KEY`.
  Live text and image acceptance remains open. M3 remains disabled until both checks pass.
- [x] [F039] (P1) {F024,I272} Complete OpenAI image editing and progressive output.
  Goal:
  Preserve the current MediaOps OpenAI image contract before its complete provider cutover.
  Progress:
  - Added Images editing through ordered tenant assets, PNG masks, catalog transport references, and the official Go client.
  - Public HTTP tests verify two provider definitions, output bytes, duplicate convergence, changed-intent rejection, and invalid or foreign input rejection.
  - Added durable progressive assets for Images generation and editing. Public tests verify partial order, duplicate events, result integrity, tenant isolation, restart, worker replacement, and retention.
  - The browser shows editing through the existing connection. The Go and Python clients expose typed progressive assets.
  - Added Responses generation, editing, private chain handles, route and connection binding, background retrieval, cancellation, and verified previews.
  - Public tests cover two providers, foreign or invalid parents, restart recovery, stream interruption, parent retention, and corrupt provider output.
  - The bounded source audit found zero native handles in 561 image records and 713 provider snapshots. It retained all ten uncertain source records without a provider call.
  Resolution (2026-09-19):
  - Completed source implementation, official clients, OpenAPI, examples, and source recovery evidence.
  - Final `make ci` passed all 14 gates in 334 seconds, with 100.0% Go statement coverage.
  - Validation included 60 Python checks, 129 frontend browser tests, and seven authentication browser tests.
  - Protocol fixtures verified storage failures, stream limits, authority changes, and private response chains without another provider submission.
  - Changed prose has no new mechanical findings in the reviewed scope.
  - Client publication, service activation, and MediaOps I084 consumer acceptance remain separate pending work.
  Requirements:
  - Apply the provider catalog and protocol adapter contract in P011 before each capability release.
  - Add image editing, ordered multi-image inputs, masks, and the current Images and Responses controls.
  - Preserve output counts, formats, quality, transparency, compression, and supported progressive-image behavior.
  - Represent response chains through tenant-owned gateway resources. Keep native response identifiers private.
  - Reuse F022 operation, cancellation, asset, artifact, and retry contracts.
  - Audit recoverable records before adding an importer. Record a zero-count receipt when none require migration.
  - Coordinate the released contract with MediaOps I084.
  Deliverables:
  - Typed controls, provider translation, official-client methods, capability data, and recovery evidence.
  Validation:
  - Complete the P011 second-provider acceptance procedure for each protocol adapter added or changed in this slice.
  - Prove current OpenAI generate/edit parity through real handlers and controlled provider fixtures.
  - Prove tenant-isolated response chains, partial output order, cancellation, and final artifact integrity.
  - Run current repository validation and separately record explicitly authorized live acceptance.
- [ ] [F040] (P1) {F043} Add Vertex image operations through tenant provider connections.
  Current ownership and handoff:
  - Close this capability issue after destination source validation.
  - Record consumer cutover under its MediaOps issue and final retirement under I244.
  - LLM Proxy owns native provider calls, credentials, resource APIs, uploads, and provider recovery for this capability.
  - Deliver the public contract and official client methods before MediaOps I085 switches its service integration.
  - Keep product jobs, application assets, and local media processing in one MediaOps backend.
  - Keep TelePrompter browser controls connected to MediaOps.
  - Preserve detailed requirements and dated implementation evidence below.
  - Record source qualification separately from consumer activation and paid acceptance.
  Goal:
  Move the current Vertex image provider contract behind the shared gateway.
  Requirements:
  - Apply the provider catalog and protocol adapter contract in P011 before each capability release.
  - Add the current Vertex generation and editing routes with their exact supported controls.
  - Use the F043 Google credential and staging contract where the selected route requires it.
  - Keep project, location, credential references, and provider-native identifiers inside validated server configuration.
  - Reuse the common catalog, operations, assets, artifacts, and official-client types.
  - Inventory recoverable records before implementing route-specific migration.
  - Coordinate the released contract with MediaOps I085.
  Deliverables:
  - Vertex image adapters, catalog entries, client types, and bounded recovery or migration support.
  Validation:
  - Complete the P011 second-provider acceptance procedure for each protocol adapter added or changed in this slice.
  - Prove exact route controls, tenant isolation, staging ownership, duplicate prevention, and artifact integrity.
  - Run current repository validation and separately record explicitly authorized live acceptance.

- [x] [F041] (P1) Add FAL image operations and queue recovery.
  Progress: One FAL provider now declares shared credentials, read-only verification, and the Reve image transport.
  Progress: Public tests cover a second provider identity, ordered artifacts, uncertain outcomes, queue recovery, and cancellation acknowledgements.
  Initial results: Catalog tests assumed 14 providers and a final Dictator entry. Updated fixtures select the intended identity.
  Initial results: The Go discovery client rejected the queue codec. Its current contract now includes that codec.
  Progress: A browser saves and reloads the FAL connection and shows Reve.
  Initial results: Corrected a fixture compile error and added queue authority rejection tests for complete statement coverage.
  Initial results: CI passed Go and Python checks, then found stale browser catalog totals. Updated assertions include Reve and FAL.
  Inventory: A bounded audit found no FAL generation record or native handle in 1,233 operation records and 667 sidecar files.
  Inventory: One FAL catalog result requires no import. The private receipt is `.git/f041-fal-source-inventory.json`.
  Resolution: Development completion includes the queue adapter, recovery, catalog, official clients, API contract, browser discovery, and bounded source inventory.
  Validation: Final `make ci` passed all 14 gates in 341 seconds with 100.0 percent Go statement coverage.
  Validation: All 140 frontend tests and seven local browser tests passed. No new event contract was added.
  Remaining: Client publication, service activation, and MediaOps I086 consumer acceptance remain separate.
  Goal:
  Move current FAL image generation and recoverable queue state behind the shared gateway.
  Requirements:
  - Apply the provider catalog and protocol adapter contract in P011 before each capability release.
  - Add current FAL image routes with tenant provider connections and provider-readable staging where required.
  - Require F043 only when the selected route needs staged inputs. Current prompt-only generation has no staging dependency.
  - Persist queue handles privately and recover the original operation without provider resubmission.
  - Reuse common operation, catalog, asset, artifact, and official-client contracts.
  - Inventory retained FAL records before adding exact tenant-bound import validators.
  - Verify destination provider-account ownership before a migration uses a native recovery handle.
  - Coordinate the released contract with MediaOps I086.
  Deliverables:
  - FAL image adapter, queue recovery, catalog entries, client types, and evidence-based migration tools.
  Validation:
  - Complete the P011 second-provider acceptance procedure for each protocol adapter added or changed in this slice.
  - Prove queue recovery after restart, uncertain transport behavior, exact controls, and ordered verified artifacts.
  - Prove staging fetch and cleanup through real files and an HTTP serving boundary.
  - Run current repository validation and separately record explicitly authorized live acceptance.
- [ ] [F042] (P1) {F072,B258} Expose Dictator media capabilities through the tenant gateway.
  Current acceptance boundary:
  - Require F072 model selection evidence and verify all six retained speech capabilities through the public gateway.
  - Preserve voice discovery, extraction duration, aligned SRT, and private native identifiers.
  - MediaOps I087 owns its service cutover. Creative Director owns its own product state and semantic output acceptance.
  - A consumer transcript-quality defect does not prove a gateway transport defect.
  - Recheck dated inventory and publication claims below before a new cutover.
  Current ownership and handoff:
  - Close this capability issue after destination source validation.
  - Record consumer cutover under its MediaOps issue and final retirement under I244.
  - LLM Proxy owns native provider calls, credentials, resource APIs, uploads, and provider recovery for this capability.
  - Deliver the public contract and official client methods before MediaOps I087 switches its service integration.
  - Keep product jobs, application assets, and local media processing in one MediaOps backend.
  - Keep TelePrompter browser controls connected to MediaOps.
  - Preserve detailed requirements and dated implementation evidence below.
  - Record source qualification separately from consumer activation and paid acceptance.
  Current execution: Positive extraction duration, media CLI commands, and durable MCP tools are implemented.
  Validation: Public CLI and MCP tests passed. All six live capabilities passed in 5.21 seconds. Final `make ci` passed 13 gates in 324 seconds.
  Initial result: CI reported four uncovered blocks. Public rejection and store-failure tests cleared all four blocks.
  Source files: `internal/proxy/dictator_adapter.go`, `dictator_grpc_protocol.go`, `mcp.go`, `mcp_media.go`, `router.go`, and `llm-proxy-client/media.go`.
  Contracts: `duration_seconds`, three media MCP tools, and eight media CLI commands. Existing event contracts did not change.
  Test and operator files: Public speech and MCP tests, CLI tests, `Makefile`, OpenAPI, generated API pages, and `docs/speech-workflows.md`.
  Production inventory: Both deployed MediaOps volumes are empty. The account owns the dedicated MediaOps tenant and its assigned Dictator connection.
  Remaining: Verify the current provider contract and hand its acceptance evidence to MediaOps I087.
  Reconciliation (2026-09-16):
  - The MediaOps tenant has Dictator connection `connection-ef115fb73594e0158a626d610393aec1` and a client key.
  - The deployed capability API returned all six speech routes for that key.
  - Five uncertain records have established failure dispositions. The user directed deletion of the dispatch without terminal evidence.
  - The private receipt maps 23 Dictator records and 13 workspace roots to the selected account, tenant, and connection.
  - Deleted `mediaops-20260821T030050-000001` as directed. The other 22 source digests still match. No replacement work was submitted.
  - Creative Director I013 owns the consumer change. Its live adapter test passed in 12.67 seconds.
  - Final consumer CI passed with 100.0 percent statement coverage. The qualified CLI is installed and its public startup checks pass.
  - The 2026-09-16 Creative Director I014 checkpoint reported 184 retained-state validation errors.
  - MediaOps I088 owns the final source-retirement receipt. Verify current consumer evidence before reporting an external blocker.
  Goal:
  Make Dictator a private media provider behind LLM Proxy's public API.
  SDK evidence (2026-09-14):
  - SDK `v1.11.0` is published at `sdk/go/dictatorspeechv1/v1.11.0` on commit `2f0c83c67dbd6f8093bb6f56359fdb818255fcbd`.
  - Dictator application release `v2.0.3` contains the SDK publication receipt.
  - `make verify-released-sdk` passed with `preset_speaker` and `text_format` through a separate consumer and fresh module cache.
  Current boundary:
  - MediaOps CLI, MCP, browser jobs, and diagnostics call Dictator through its internal adapter.
  - WriterBlock is paused and is not an active project. Its caller replacement is outside F042.
  - After consolidation, LLM Proxy owns that adapter and the public tenant authorization boundary.
  Requirements:
  - Apply the provider catalog and protocol adapter contract in P011 before each capability release.
  - Inventory retained capabilities against the current Dictator gRPC contract and MediaOps capability matrix.
  - Cover transcription, diarization, subtitles, alignment, synthesis, voice extraction, and discovery where currently supported.
  - Define tenant-owned voices, assets, artifacts, and operation resources for retained capabilities.
  - Keep native voice, job, and artifact identifiers inside private provider records.
  - Map progress, cancellation, failures, and restart recovery through the common operation contract.
  - Use an account-owned Dictator connection for each assigned tenant.
  - Keep speech engines and native workers in Dictator.
  - Use the existing qualified runtime when it satisfies the retained capability.
  - Treat P008 hardware or controller changes as dependencies only when measured requirements make them necessary.
  - Extend official Go and Python clients and current public caller interfaces in the selected capability release.
  - Inventory retained voices and jobs before activation. Require explicit tenant and provider-account ownership mapping.
  - Coordinate MediaOps I087 source migration and each actual consumer in one bounded cutover.
  - Keep MediaOps processing and application data in its backend. Extract the TelePrompter website under MediaOps I094.
  - Do not require a replacement MediaOps metrics client. Keep tenant metrics in LLM Proxy.
  - Remove obsolete public runtime routing and direct caller credentials after the cutover acceptance.
  Deliverables:
  - Private Dictator adapter, tenant media resources, official clients, caller migration inventory, and activation plan.
  Retained contract (2026-09-10):
  - Use `dictator` as the canonical provider identity.
  - Expose `audio.transcribe`, `audio.diarize`, `audio.align`, `subtitles.create`, `audio.speech.generate`, and `audio.voice.extract` through durable media operations.
  - Publish transcript, diarization, alignment, subtitle, audio, and timeline results only as tenant assets.
  - Expose synthesis voice discovery through tenant-owned gateway voice resources. Retain preset voices and extracted voices under opaque gateway identifiers.
  - Do not add a Dictator history resource. MediaOps has no retained Dictator history capability. F026 owns ElevenLabs history.
  - Keep Dictator jobs, artifacts, preset identifiers, extracted-speaker artifacts, engine selection, and connection values in private gateway records.
  - Use the current async Dictator routes for transcription, diarization, subtitles, alignment, synthesis, and extraction. Do not retain the synchronous legacy RPCs as a second execution contract.
  - The operator selected account-owned Dictator servers on 2026-09-14. This requirement replaces deployment-owned Dictator access.
  - Include Dictator in the provider selector. Store the server address, bearer token, and TLS setting in the account connection.
  - Encrypt the token through the current account credential store. Keep each tenant assignment explicit.
  - Bind execution, voice discovery, recovery, and cancellation to the assigned connection. Reject obsolete connection authority.
  - Show speech capabilities in the dashboard without text-model defaults or provider prompts.
  - The released Dictator Go SDK must include the retained preset-voice and text-format fields before the production adapter dependency is added. Do not copy protobuf definitions or use an unreleased pseudo-version as a bridge.
  - Production resource counts are not verified. Inventory extracted voices and active jobs at activation. Produce a zero-count receipt only when verified.
  Validation:
  - Complete the P011 second-provider acceptance procedure for each protocol adapter added or changed in this slice.
  - Start with real public API and persistence tests against a controlled Dictator protocol boundary.
  - Prove tenant isolation for voices, operations, and artifacts.
  - Prove exact speech behavior, native identifier privacy, restart recovery, and truthful cancellation.
  - Prove Dictator unavailability does not prevent admitted cloud operations.
  - Run repository validation and record real-runtime and consumer acceptance separately.
  Implementation evidence (2026-09-14):
  - The production adapter uses released SDK `v1.11.0` and the assigned account connection.
  - The browser supports the server address, token, TLS selection, tenant assignment, and the Media tab.
  - Public HTTP tests use real gRPC servers for all six capabilities, extracted voices, and separate account servers.
  - The tests cover native cancellation and startup recovery without another submission.
  - Cross-account voice, operation, and asset reads return HTTP 404.
  - Credential rejection, rate limits, timeouts, and server failure do not save connections.
  - SDK boundary tests reject damaged artifacts and foreign job or voice references.
  - Diarization uses a closed result schema. The public HTTP regression rejects native resource fields without publishing an asset.
  - Initial failures identified rejected connection creation and text-model validation for saved speech connections. Both paths now pass.
  - Published LLM Proxy module `v1.9.1` does not contain the media-operation or voice client methods. I087 requires a new client release.
  - Before the alignment SRT change, `make ci` passed all 13 gates in 337 seconds, with 100 percent Go statement coverage.
  - MediaOps browser alignment requires SRT. The public HTTP test first failed with one output, then passed with two outputs.
  - `make test-dictator` passed after the adapter published exact aligned SRT bytes as the second tenant asset.
  - Final `make ci` passed all 13 gates in 331 seconds after the SRT change. Go coverage is 100 percent.
  - Validation includes 59 Python checks, 117 frontend browser tests, and the real TAuth management browser suite.
  - The caller inventory is in `docs/media-gateway-consolidation.md`. Active scope includes the MediaOps provider cutover and all affected product flows.
  - The operator replaced server metrics with tenant metrics. MediaOps must not collect or expose server totals.
  - `GET /model/v1/provider-diagnostics/dictator` returns retained tenant operation counts without a provider call.
  - Counts exclude other tenants and providers. Terminal detail expiry removes its count.
  - The server, official Go client, Python client, and OpenAPI schema use one closed tenant response.
  - Public HTTP tests prove tenant and provider isolation, retained state counts, detachment, and zero native metrics calls.
  - The first revision CI mixed source snapshots during coverage collection and reported 99.8 percent. Its result was discarded.
  - Final `make ci` passed all 13 gates in 330 seconds against the fixed source. Go coverage is 100 percent.
  - MediaOps removed native metrics collection and public metric fields. Its focused tests and final CI passed.
  - The operator removed the proposed MediaOps tenant count integration from scope. It is not a publication or completion blocker.
  - MCP resources belong to caller-selected workspaces. The backend YAML does not establish the complete retained-resource inventory.
  - Remaining gates: destination migration, required consumer integration, client publication for those consumers, retained-resource inventory, and separate live acceptance.
  Audit evidence (2026-09-15):
  - `docs/dictator-migration-audit.md` records the implementation, caller inventory, resource locations, and next source changes.
  - Published Go module `v1.10.0` contains the required client methods. Its client and contract files match commit `d7c7dab0b530d2294f3b347595c45e52a445b2a0`.
  - The Go-client publication blocker is cleared. Publication does not prove deployed service or consumer acceptance.
  - `make test-dictator` and `make test-client-contracts` passed against the current source.
  - MediaOps retains direct shared execution. The paused WriterBlock caller is excluded from active migration requirements.
  - B222 corrected catalog-selected registration and connection fields. The second provider passes the shared public acceptance flow and browser checks.
  - The inspected MediaOps MCP store has 164 records and no Dictator provider records. Other workspaces and deployed stores remain unverified.
  - Live gateway acceptance passed all six capabilities. Production owner mappings, retained-resource transfer, deployment, and consumer acceptance remain open.
  Protocol and live acceptance (2026-09-15):
  - The second provider uses distinct model identity, connection fields, endpoint values, and credentials through the existing protocol components.
  - Public tests cover duplicate requests, restart recovery, cancellation, tenant isolation, and one usage event per completed operation.
  - The browser test creates both account connections and displays the selected model capabilities.
  - `make test-dictator-live` passed transcription, diarization, alignment, subtitles, extraction, and synthesis in 22.94 seconds.
  - `docs/dictator-live-acceptance.md` records required inputs, fixture duration, and the live result.
  - Final `make ci` passed 13 gates in 333 seconds, with 100.0 percent Go coverage. B222 and I264 are resolved.
  - MediaOps provider-call replacement and production resource ownership remain open. WriterBlock remains excluded.
  - MediaOps extraction exposes a duration control. Keep this control when its provider call moves.
  Shared workflows and ownership (2026-09-15):
  - Destination CLI and MCP tools now use the durable media operation lifecycle. Extraction preserves the positive duration control and default.
  - Public tests and live acceptance passed all six speech capabilities. Final `make ci` passed 13 gates with 100.0 percent Go coverage.
  - The operator requested a MediaOps tenant. The management API created `managed-39cb2d58f065d06646f487cc82b98d4f` and verified its account ownership.
  - The tenant has no provider connection or client key. Connection assignment and deployed consumer acceptance remain open.
  - Both deployed MediaOps volumes contain zero files. Creative Director uses an additional MediaOps store in `/Users/tyemirov/Development/Kamu/.mediaops`.
  - That store contains 1,065 operation records, including 23 Dictator records. Six diarization records remain unresolved: five `uncertain` and one `dispatched`.
  - Records reference 13 absent historical workspace roots. Corresponding directories exist under the current Kamu root and require explicit migration mapping.
  - Reconcile retained evidence and migrate Creative Director's shared speech calls before source retirement. Do not infer a complete zero-record inventory.
  - No record transfer, provider work, publication, or deployment occurred during tenant creation and the external workspace inventory.
  Scope correction (2026-09-15):
  - The operator confirmed that WriterBlock is paused and is not an active project.
  - Its public homepage already displays the pause notice. Its README and product document record the same status.
  - Exclude WriterBlock code, credentials, resource transfer, and consumer acceptance from this migration.
  - WriterBlock does not gate F042 acceptance, publication, or deployment.

- [ ] [F043] (P1) Add provider-readable media staging and Google credential profiles.
  Current ownership and handoff:
  - Close this capability issue after destination source validation.
  - Record consumer cutover under its MediaOps issue and final retirement under I244.
  - LLM Proxy owns native provider calls, credentials, resource APIs, uploads, and provider recovery for this capability.
  - Deliver the public contract and official client methods before MediaOps I089 switches its service integration.
  - Keep product jobs, application assets, and local media processing in one MediaOps backend.
  - Keep TelePrompter browser controls connected to MediaOps.
  - Preserve detailed requirements and dated implementation evidence below.
  - Record source qualification separately from consumer activation and paid acceptance.
  Goal:
  Let gateway providers read tenant media through the exact storage and credential contracts they require.
  Requirements:
  - Apply the provider catalog and protocol adapter contract in P011 before each capability release.
  - Extend the existing tenant asset store rather than create another public upload identity.
  - Add explicit GCS staging where Vertex routes require it.
  - Support bounded provider-readable HTTP staging for routes that accept that transport.
  - Reuse the verified MediaOps static HTTP and GCS behavior as source evidence.
  - Add typed Google workload-identity or service-account references with exact project and location metadata where required.
  - Keep provider staging references private and bound to one tenant asset and operation.
  - Retain staged inputs while accepted work references them. Clean up after the declared retention boundary.
  - Keep arbitrary caller paths and provider credentials outside public payloads.
  - Keep this work independent of F024's first OpenAI generation release.
  Deliverables:
  - Store adapters, typed credential profiles, staging lifecycle, and provider integration fixtures.
  Open decisions:
  - Select deployment values, provider-readable URL lifetime, and Google credential mode for each consuming route.
  P012 reconciliation (2026-09-07):
  Keep media staging separate from independent customer completion connections.
  Operator credential profiles do not satisfy P012's customer setup requirement.
  Prepare the separate storage ownership contract as the first F043 deliverable.
  Obtain its approval before implementing storage credentials.
  Bind private storage credentials to the authorized gateway account and its assigned tenant routes.
  Keep customer completion authentication under P012, independent of provider staging.
  Reuse existing credential storage and declare exact route requirements before adapter implementation.
  `docs/gemini-customer-connections.md` records the proposed boundary.
  F060 API-key revision (2026-09-08):
  F060 removed the completion route's operator profile loader after explicit user approval.
  Future storage credentials require the separate F043 ownership contract.
  Validation:
  - Complete the P011 second-provider acceptance procedure for each protocol adapter added or changed in this slice.
  - Use real files and HTTP serving to prove exact fetched bytes, digest, expiry, and cleanup.
  - Prove tenant isolation, active reference retention, failed staging, and secret-free public output.
  - Run repository validation and record storage acceptance separately from paid generation acceptance.

- [ ] [F036] (P1) Add public provider-offering price comparison.
  Goal:
  Let landing-page visitors compare published prices and workload estimates for
  compatible provider offerings. Use the authoritative provider catalog for
  each rate, condition, source, and verification date.
  Evidence:
  - The public capability resource already contains one price descriptor for
    each provider-offering operation.
  - The public site renderer validates the complete price representation but
    does not render it.
  - Catalog revision `2026-08-13.i228.1` has 67 price records. Eleven records
    contain available exact rates.
  - Ten available records cover text. One available record covers video
    generation.
  - The other 56 records identify unavailable prices and provide official
    source URLs.
  - The landing page contains a route explorer and model matrix but no price
    comparison.
  Requirements:
  - Read prices from the same immutable catalog snapshot that owns routing and
    public capabilities.
  - Do not add page-owned rates, copied price files, runtime scraping, or
    browser requests to provider price pages.
  - Compare provider offerings. Do not merge different provider routes under
    one exact model result.
  - Show the catalog revision, official source, verification date, rate units,
    conditions, and formula for each result.
  - Keep currency, billing region, billing mode, and price units explicit.
  - Replace combined free-text condition values with typed catalog fields
    before a calculation uses them.
  - Define typed token ranges, resolution, duration, quality, quantity, cache
    state, and media state when they apply.
  - Reject overlapping condition ranges and ambiguous price selections during
    catalog validation.
  - Treat `available: false` as unavailable. Never treat an unavailable price
    as zero.
  - Keep unavailable offerings visible in a separate evidence list with their
    exact unavailable reason.
  - Start in a published-rate view. Do not use a hidden default workload.
  - Let a visitor enter workload values only for components used by the
    selected operation.
  - For text, accept input, output, cache-read, and cache-write token amounts
    when applicable.
  - For dictation, accept audio duration only when the selected rates use a
    compatible duration unit.
  - For video, accept output duration, resolution, input-image quantity, and
    output quantity when applicable.
  - Let the visitor select a per-request, per-thousand-request, or monthly
    volume multiplier.
  - Calculate each component separately. Show the exact sum and formula.
  - Rank offerings only when all required components, units, and conditions
    have exact matches.
  - Do not rank prices with different units or incompatible conditions.
  - Show a ranked chart only when two or more offerings are comparable.
  - Show one eligible offering as rate evidence without a cheapest-price
    claim.
  - Filter by operation, provider, model family, weight access, and declared
    capability.
  - Preserve the current selected route when it remains eligible.
  - Highlight a route-explorer selection in the price comparison when that
    offering has price evidence.
  - Keep comparison filters independent after the initial route highlight.
  - Place a `Pricing` navigation link and a `#pricing` section before the model
    matrix.
  - Use a compact ranked horizontal bar chart on wide screens.
  - Use stacked bar segments for separate price components.
  - Put an exact currency value beside each bar. Do not require visual length
    to communicate the value.
  - Use a compact ranked list on narrow screens without horizontal page
    overflow.
  - Use the existing MPR color, border, type, spacing, and motion tokens.
  - Use accent colors only to identify components, selection, freshness, and
    unavailable state.
  - Render a semantic price table and complete evidence without JavaScript.
  - Use JavaScript only for filtering, calculations, chart updates, and route
    selection synchronization.
  - Keep keyboard operation, visible focus, live result announcements, and
    reduced-motion behavior.
  - Mark a price as `Review due` when `last_verified` is more than 30 days old.
  - Exclude a review-due price from rankings. Keep its source and rates visible
    as stale evidence.
  - Add a repository command that reports current, due-soon, review-due, and
    unavailable price records.
  - Add a weekly repository workflow that runs the price review command.
  - Report provider, model, operation, source, verification date, and remaining
    freshness days for each record.
  - Require reviewed official-source evidence before a rate or verification
    date changes.
  - Keep one current price contract. Use Git history for previous price
    versions.
  - Use this implementation sequence:
    1. Normalize price conditions and import each available official rate.
    2. Extend the static renderer with the semantic price section and evidence.
    3. Add one checked custom element for comparison controls and calculations.
    4. Add responsive chart presentation and route-selection synchronization.
    5. Add public-contract, no-JavaScript, browser, and calculation coverage.
    6. Add the price review command, weekly workflow, and operator guidance.
  Deliverables:
  - Add typed, machine-comparable price conditions to the provider catalog.
  - Add each available official rate that the current provider contract can
    represent exactly.
  - Add generated semantic price markup to the public site renderer.
  - Add the checked price comparison custom element and current module
    revision.
  - Add compact responsive styles to the landing-page stylesheet.
  - Add the `Pricing` navigation link and route-selection integration.
  - Add the price review command and weekly repository workflow.
  - Update OpenAPI, README, provider catalog documentation, and generated site
    documentation when their contracts change.
  Validation:
  - Prove every displayed rate matches the public catalog snapshot exactly.
  - Prove each result shows its source, verification date, conditions, units,
    catalog revision, and formula.
  - Prove text calculations for available Dashscope and MiniMax offerings.
  - Prove video calculations for the available xAI offering without a
    cheapest-price claim.
  - Prove unavailable, condition-mismatch, incompatible-unit, and review-due
    records never enter a ranking.
  - Prove the chart appears only for two or more comparable offerings.
  - Prove operation, provider, family, weight-access, and capability filters.
  - Prove route selection highlights the matching price evidence.
  - Prove complete price content and source links without JavaScript.
  - Prove keyboard operation, accessible names, live results, and visible
    focus through the public browser entry point.
  - Inspect the section at 1280, 900, and 390 pixels.
  - Prove the page has no horizontal overflow at each inspected width.
  - Prove reduced motion removes nonessential chart movement.
  - Prove the price review command classifies each freshness state.
  - Run `make ci` after the last application change.
- [x] [F024] (P1) Deliver the first OpenAI image-generation capability.
  Resolution:
  - Added terminal `image.generate` through the catalog-selected `openai_images` codec and the existing OpenAI connection.
  - Preserved explicit generation controls and verified ordered PNG, JPEG, and WebP artifacts through private integrity metadata.
  - Added `CreateImageGeneration`, its official Go example, API schemas, and browser discovery.
  - Proved the same codec with a second catalog provider, distinct authentication fields, and explicit zero compression.
  - Verified duplicate convergence, tenant isolation, restart uncertainty, cancellation, rejected controls, and text progress during image saturation.
  - Source validation: Final `make ci` passed all 14 gates in 342 seconds with 100.0 percent Go coverage.
  - Browser validation: 129 frontend tests and seven TAuth tests passed in local Chromium.
  - Python validation: 54 client tests and five package installation tests passed.
  - Initial validation found obsolete catalog counts, a duplicate initializer, and asynchronous test cleanup. All corrections passed final CI.
  - Client publication: The new typed method awaits its release. Independent consumer integration still requires that release.
  - Service activation: Not performed for this slice.
  - Live acceptance: Not performed. Controlled local providers supplied the protocol evidence.
  - Source files: `internal/proxy/image_generation*.go`, `media_operations.go`, catalog and protocol definitions, and `configs/providers.yml`.
  - Client and interface files: `pkg/llmproxyclient/image_generation.go`, `pkg/llmproxycontract/contract.go`, `examples/image-generation/main.go`, and `docs/openapi.yaml`.
  - Discovery and documentation: Public catalog projection, site renderer, browser capability metadata, browser tests, README, and consolidation contract.
  - Event contracts: Reused the existing durable operation and tenant asset contracts. No new event type was added.
  Goal:
  Let a backend tenant generate an image and retrieve verified bytes through the official LLM Proxy client.
  FamilyHome is the first independent consumer. It uses its existing tenant credential.
  Requirements:
  - Apply the provider catalog and protocol adapter contract in P011 before each capability release.
  - Add terminal `image.generate` requests through the existing OpenAI tenant provider connection.
  - Preserve explicit model, prompt, quality, size, background, format, compression, and output-count controls for qualified routes.
  - Qualify `gpt-image-2` with `quality=low` for the FamilyHome acceptance case.
  - Keep FamilyHome dimensions, format, prompts, and product budgets in FamilyHome configuration.
  - Execute through the F022 operation lifecycle and existing authoritative catalog.
  - Materialize ordered outputs as tenant-owned artifacts with opaque identifiers, MIME types, byte counts, and lifecycle metadata.
  - Verify stored bytes through private integrity metadata. Preserve the hashless public media contract established by B163.
  - Keep unresolved provider outcomes explicit when the provider cannot recover a lost response.
  - Keep OpenAI editing, response-chain controls, and progressive image output in F039.
  - Keep Vertex and FAL image adapters in F040 and F041.
  - Release the official Go client before the independent consumer integration.
  - F039 preserves the complete OpenAI image contract. MediaOps I084 supplies the provider cutover and acceptance through affected MediaOps callers.
  Deliverables:
  - OpenAI image adapter, catalog route, operation schema, artifact results, and official-client example.
  - A backend-to-gateway acceptance fixture with the same tenant model as text calls.
  Validation:
  - Complete the first image proof through the P011 second-provider acceptance harness.
  - Start with a failing real-service integration test and controlled OpenAI protocol fixture.
  - Prove exact selected controls, duplicate convergence, lost-response recovery, output order, and artifact integrity.
  - Prove cross-tenant reads fail and invalid credentials cause zero provider dispatch.
  - Prove interactive text retains bounded capacity during image saturation, including the same provider origin.
  - Run the current repository checks after implementation.
  - Record published-client, deployed-service, and explicitly authorized live-provider acceptance separately.
- [ ] [F025] (P1) {F043} Add durable video generation to model operations.
  Current ownership and handoff:
  - Close this capability issue after destination source validation.
  - Record consumer cutover under its MediaOps issue and final retirement under I244.
  - LLM Proxy owns native provider calls, credentials, resource APIs, uploads, and provider recovery for this capability.
  - Deliver the public contract and official client methods before MediaOps I010 switches its service integration.
  - Keep product jobs, application assets, and local media processing in one MediaOps backend.
  - Keep TelePrompter browser controls connected to MediaOps.
  - Preserve detailed requirements and dated implementation evidence below.
  - Record source qualification separately from consumer activation and paid acceptance.
  Goal:
  Make LLM Proxy the sole provider boundary for Vertex Veo, Vertex Gemini Omni,
  Runway, FAL, Kling, and xAI video generation.
  Cross-repository sequence:
  - MediaOps I010 owns the provider cutover and acceptance through affected MediaOps callers for this video slice.
  Requirements:
  - Apply the provider catalog and protocol adapter contract in P011 before each capability release.
  - Add a typed `video.generate` contract for prompt, start/end frame, source
    video, ordered image/video/audio references, reusable provider assets,
    duration, aspect, resolution, audio, extension, seed, moderation, and
    provider-supported controls.
  - Use gateway asset identifiers for every local input and typed external
    references only where the selected provider accepts them directly.
  - Implement Vertex Veo and Gemini Omni operations, Runway tasks, FAL queues,
    Kling tasks, and xAI generation/private-file lifecycles as durable provider
    operations with exact provider-handle recovery.
  - Preserve GCS/object-store staging, xAI retained-file authentication and
    cleanup evidence, observed usage, and every current recoverable artifact.
  - Make `xai` the only xAI selector supplied by the canonical catalog after
    the schema-v6 xAI persisted-route migration.
  - Register exact import validators for selected recoverable Vertex, Gemini
    Omni, Runway, FAL, Kling, and xAI video records. Imported records must enter
    the canonical operation schema without submitting new provider work.
  Deliverables:
  - Add all video adapters, operation schemas, capability/price entries,
    recovery paths, official-client types, fixture servers, and docs.
  Validation:
  - Complete the P011 second-provider acceptance procedure for each protocol adapter added or changed in this slice.
  - Prove every text, keyframe, reference, extension, and source-video mode,
    long polling across restart, uncertain transport recovery, output hash and
    MIME validation, and provider resource cleanup.
  - Run the existing minimal opt-in live canaries through LLM Proxy after the
    fake provider suite and repository CI pass.
  - Start with the required failing integration test. Complete validation under the current repository policy.
  Delivery boundary:
  - Execute provider slices in this order: Runway, Vertex, FAL, Kling, then xAI.
  - F043 gates only routes that require staging. Accept independent routes before the complete F025 scope closes.
  - Implement and release provider slices with explicit acceptance and removal receipts.
  - Keep each current capability available under its single owner until its verified cutover.
  - Add import validators only for records identified by the migration inventory.
  - Use the current repository validation policy instead of older baseline CI instructions.

- [ ] [F026] (P1) Complete ElevenLabs speech, music, and account operations.
  Current ownership and handoff:
  - Close this capability issue after destination source validation.
  - Record consumer cutover under its MediaOps issue and final retirement under I244.
  - LLM Proxy owns native provider calls, credentials, resource APIs, uploads, and provider recovery for this capability.
  - Deliver the public contract and official client methods before MediaOps I011 switches its service integration.
  - Keep product jobs, application assets, and local media processing in one MediaOps backend.
  - Keep TelePrompter browser controls connected to MediaOps.
  - Preserve detailed requirements and dated implementation evidence below.
  - Record source qualification separately from consumer activation and paid acceptance.
  Progress (2026-09-20): One YAML provider now defines shared credentials, account verification, model metadata, and subscription quotas.
  Progress: The gateway and both official clients expose typed account resources through the assigned connection.
  Validation: Public HTTP tests cover a second provider identity, account capacity, credential replacement, tenant separation, and malformed native responses.
  Validation: The initial test reported `catalog must contain one ElevenLabs provider, found 0`.
  Validation: The client test rejected the initial decoder because incomplete model metadata was accepted. The corrected resource tests pass.
  Validation: CI exposed stale authentication and documentation assertions, plus the capacity defect in B239. All corrections pass.
  Validation: Final CI passes all 14 gates with 100.0 percent Go coverage, 145 frontend tests, and seven real-server browser tests.
  Evidence: `/tmp/llm-proxy-b239-f026-ci-final.log` records the account resource checkpoint. It does not close the remaining F026 scope.
  Progress: F079 completes the native forced-alignment service through the same provider and account connection.
  Handoff: MediaOps I105 can use F079 independently. F026 and MediaOps I011 track the remaining ElevenLabs provider operations and their cutover.
  Progress: Voice discovery now preserves native pages, filters, metadata, and private account-bound preview access.
  Validation: Voice discovery initially returned `400 media_voice_invalid`. The new public page and preview tests pass.
  Progress: The common page contract preserves Dictator discovery and retained extracted voices.
  Validation: The voice checkpoint passes all 14 CI gates with 100.0 percent Go coverage, 146 frontend tests, and seven service-backed browser tests.
  Evidence: `/tmp/llm-proxy-f026-voices-verified-ci.log` records the final voice checkpoint.
  Contracts: Voice collections use typed queries and page results. Owned voice previews use the common voice resource.
  Progress: Dictionary creation now uses the shared service branch with alias and phoneme rules, private references, and saved native recovery evidence.
  Validation: Public dictionary tests cover both provider identities, storage failures, cancellation, restart, and operation expiry.
  Validation: The dictionary checkpoint passes all 14 CI gates, 147 frontend tests, and seven service-backed browser tests.
  Evidence: `/tmp/llm-proxy-f026-dictionaries-final-ci.log` records 100.0 percent Go coverage.
  Evidence: `/tmp/llm-proxy-f026-dictionaries-initial.log` records the initial `400 media_operation_invalid` result.
  Progress: Both source conversion models now use the existing provider, connection, and operation gateway.
  Progress: The YAML declares all 28 source formats and eight conversion controls. Raw audio includes a separate interpretation artifact.
  Validation: Public tests verify both models, a renamed provider, exact multipart requests, account authority, cancellation, and restart behavior.
  Evidence: `/tmp/llm-proxy-f026-conversion-initial.log` records the initial `400 media_operation_invalid` result.
  Validation: Initial CI rejected the new discovery codec and a fixture that removed existing model offerings. Both focused corrections pass.
  Progress: All four source speech models now use the same provider and typed native-speed or text-pacing transports.
  Progress: Speech requests preserve owned dictionary and continuity references, seed, normalization, voice settings, formats, and timestamps.
  Validation: Native limits reject a Multilingual v2 language override and Eleven v3 similarity or speaker boost. The catalog corrects those source flags.
  Validation: Public tests cover both provider identities, all source pacing intervals, invalid context, malformed timestamps, cancellation, and uncertain recovery.
  Evidence: `/tmp/llm-proxy-f026-generation-initial.log` records the initial `422 media_operation_unavailable` result.
  Evidence: `/tmp/llm-proxy-f026-generation-openapi-initial.log` records the missing public request schema.
  Validation: The conversion Go checkpoint reached 100.0 percent coverage. Corrected browser checks now select all six source models.
  Validation: Final combined speech and conversion CI passes all 14 gates with 100.0 percent Go coverage.
  Validation: All 148 frontend tests and seven service-backed browser tests pass. Python passes 116 client and five packaging tests.
  Validation: The account browser test expected zero ElevenLabs models. The corrected test checks all six models and a saved speech default.
  Evidence: `/tmp/llm-proxy-f026-speech-verified-ci.log` records the final combined checkpoint.
  Contracts: Both speech capabilities use the existing media operation API. Native audio, format descriptions, and optional timestamps use owned artifacts.
  Remaining: Voice-library operations, history, all seven music methods, and imports remain open in F026. MediaOps I011 owns their consumer integration.
  Files: `configs/providers.yml`, `internal/proxy/provider_metadata.go`, `pkg/llmproxycontract/provider_metadata.go`, both official clients, OpenAPI, and public integration tests.
  Contract: `GET /model/v1/provider-resources/{provider}/{kind}` adds typed `metadata` and `quotas` resources.
  Scope clarification (2026-09-20): Include every source method listed in `docs/media-provider-completeness.md`.
  Requirements: Include pronunciation dictionary creation, model and subscription metadata, voice-library search, and voice-library import.
  Requirements: Include all four speech models, both conversion models, and all seven `music_v1` operations.
  Requirements: Use canonical provider connections and the shared YAML catalog for all supported routes and resources.
  Goal:
  Move ElevenLabs provider access into LLM Proxy. Keep narration plans and local audio assembly in MediaOps.
  Cross-repository sequence:
  - MediaOps I011 owns the provider cutover and acceptance through affected MediaOps callers for this audio slice.
  Requirements:
  - Apply the provider catalog and protocol adapter contract in P011 before each capability release.
  - Add typed operations for speech generation, speech conversion, voice
    discovery, history listing/download, prompt music, composition plans,
    detailed and streamed composition, composition upload, video-to-music,
    and stem separation.
  - Preserve exact voice/model settings, pronunciation dictionaries,
    continuity context, timestamps, seed, normalization, pacing/speed
    translation, formats, provider concurrency, and history identifiers.
  - Keep render plans, narrative cadence, chunk reuse, stitching, and final composite validation in MediaOps.
  - I286 defines the model access boundary. Keep workflow execution in MediaOps and timeline controls in TelePrompter.
  - Represent each provider request as one durable gateway operation.
  - Materialize provider audio and JSON outputs as typed artifacts and retain
    history or song identifiers as internal recovery evidence.
  - F042 owns Dictator as a private gateway provider. This issue owns ElevenLabs capabilities.
  - Register exact import validators for selected ElevenLabs history and
    provider-operation records and return canonical operation mappings without
    replaying generation or mutation.
  Deliverables:
  - Add the ElevenLabs credential profile, adapters, catalogs, prices,
    official-client types, recovery handlers, fake upstream fixtures, and docs.
  Validation:
  - Complete the P011 second-provider acceptance procedure for each protocol adapter added or changed in this slice.
  - Prove all read-only, paid, upload, streaming, and recovery paths; bounded
    concurrency; cancellation; exact output order; and artifact integrity.
  - Start with the required failing integration test. Complete validation under the current repository policy.
  Operational follow-up:
  - Record separately authorized live provider checks with the consumer's effective tenant.
  Delivery boundary:
  - Separate generation, retained-resource operations, and music into bounded implementation slices when their contracts permit it.
  - Keep each migrated capability on one execution path and preserve current consumer behavior.
  - Add import validators only for actual recoverable records.
  - Use the current repository validation policy instead of older baseline CI instructions.

- [ ] [F027] (P1) Add provider account mutations, avatars, translation, and lip-sync.
  HeyGen source validation (2026-10-06):
  - Final `make ci` passed all 14 gates with 100.0% Go statement coverage and no uncovered blocks.
  - All 166 frontend browser tests and 11 authentication browser tests passed.
  - Public protocol tests cover uploads, account reads, four services, tenant ownership, and restart recovery.
  - Tests verify partial translation outputs, retained avatars, and uncertain paid submissions.
  - Independent review found no remaining source issues.
  - Public contracts add four services, retained avatar results, and account observations. Event contracts have no changes.
  - Client publication, gateway activation, and the MediaOps I012 cutover remain open.
  HeyGen v3 execution (2026-10-06):
  - Use API v3 before the October 31, 2026 retirement of API v1 and v2.
  - Add gateway services for translation, lip sync, photo avatars, and avatar videos.
  - Keep native credentials, uploads, account observations, and recovery in the gateway.
  - Keep avatar references after operation expiry.
  - Use motion controls during avatar video generation. Do not retain the obsolete add-motion route.
  - Record source validation separately from client release, gateway activation, and MediaOps I012 acceptance.
  - Keep F027 open for the remaining Kling and account resource requirements.
  - See `docs/heygen-v3.md` for the current source contract and limits.
  Current ownership and handoff:
  - Close this capability issue after destination source validation.
  - Record consumer cutover under its MediaOps issue and final retirement under I244.
  - LLM Proxy owns native provider calls, credentials, resource APIs, uploads, and provider recovery for this capability.
  - Deliver the public contract and official client methods before MediaOps I012 switches its service integration.
  - Keep product jobs, application assets, and local media processing in one MediaOps backend.
  - Keep TelePrompter browser controls connected to MediaOps.
  - Preserve detailed requirements and dated implementation evidence below.
  - Record source qualification separately from consumer activation and paid acceptance.
  Scope clarification (2026-09-20): Include every HeyGen and Kling source capability listed in `docs/media-provider-completeness.md`.
  Goal:
  Complete gateway ownership of external media-provider credentials and
  provider-native task recovery for HeyGen and Kling account operations.
  Cross-repository sequence:
  - MediaOps I012 owns the provider cutover and acceptance through affected MediaOps callers for this account-operation slice.
  Requirements:
  - Apply the provider catalog and protocol adapter contract in P011 before each capability release.
  - Add typed operations for HeyGen translation, existing-video lip-sync,
    photo-avatar creation, motion enhancement, avatar-video generation, quota
    reads, and Kling/HeyGen lip-sync where currently supported.
  - Add typed Kling reusable-asset create/list/get/delete operations with exact
    mutation and destructive classifications.
  - Require immutable accepted requests and idempotency for paid and mutating work. Preserve
    provider task ids internally and expose only gateway operation or asset ids.
  - Use gateway assets for all uploaded image, audio, video, and character
    inputs and materialize terminal video outputs through the artifact contract.
  - Preserve provider quota and observed-usage evidence separately from the
    published price catalog.
  - Register exact import validators for selected HeyGen and Kling task and
    reusable-asset records. Import must preserve ownership and terminal state
    without replaying paid, mutating, or destructive work.
  Deliverables:
  - Add HeyGen and Kling operation adapters, catalogs, prices, recovery,
    official-client types, provider fixtures, and docs.
  Validation:
  - Complete the P011 second-provider acceptance procedure for each protocol adapter added or changed in this slice.
  - Prove read-only versus paid versus mutating versus destructive behavior,
    duplicate idempotency, restart recovery, asset ownership, quota reporting,
    and sanitized errors through public black-box tests.
  - Run explicitly enabled minimal live acceptance only after the fake provider
    suite and repository CI pass.
  - Start with the required failing integration test. Complete validation under the current repository policy.
  Delivery boundary:
  - Release provider and resource slices with exact mutation authority and consumer cutover evidence.
  - Use F043 staging only for provider routes that require it.
  - Add import validators only for actual recoverable records.
  - Use the current repository validation policy instead of older baseline CI instructions.

- [ ] [F017] (P1) Add shared MPR UI inactivity warning and automatic logout.
  Goal:
  Make an authenticated browser session warn and sign out explicitly after
  bounded user inactivity, before its TAuth session can expire behind a stale
  application snapshot. Implement the behavior once in MPR UI and consume that
  same current contract from llm-proxy and LoopAware.
  Evidence:
  - An unattended llm-proxy Usage view can retain MPR UI's last authenticated
    state and the last accepted workspace data after the server session has
    expired. As a result, returning to the tab presents stale data. A full
    reload then restores the authoritative signed-out first screen.
  - llm-proxy currently refreshes Usage only during authenticated-workspace
    startup, scope/interval changes, or explicit Refresh. It receives MPR UI
    authentication events but has no independent authority to inspect,
    refresh, or terminate the TAuth session.
  - LoopAware already proves the desired user flow: its dashboard warns after
    60 seconds of inactivity, signs out after 120 seconds, responds to activity,
    renders theme-aware controls, and has browser coverage for warning,
    dismissal, forced logout, persistence, layout, and logout failure.
  - The LoopAware implementation is application-owned inline JavaScript and
    Bootstrap markup. It directly calls TAuth logout/refresh endpoints, stores
    per-user timeout preferences, uses high-frequency interval and pointer
    activity, and has no cross-tab coordinator. Copying it into llm-proxy would
    create a second browser authentication owner and violate the shared
    MPR UI/TAuth integration contract.
  - I033 proposed 60-second foreground Usage polling for the stale-snapshot
    symptom. Product direction now selects explicit inactivity warning/logout.
    Active users retain the existing manual Refresh path.
  Requirements:
  - Implement the inactivity state machine, warning surface, and logout
    transaction in MPR UI first. Publish it through the canonical literal
    `mpr-ui@latest` asset and adopt that same implementation in llm-proxy and
    LoopAware. Neither application may copy the manager, call TAuth
    login/session/refresh/logout endpoints, or infer authentication from
    management API failures.
  - Extend the strict browser configuration contract with optional
    `auth.autoLogout`. Presence enables the feature and requires exactly two
    positive integer fields: `promptAfterSeconds` and `logoutAfterSeconds`,
    with logout strictly later than the prompt. Reject missing, unknown,
    non-integer, non-positive, or misordered values; do not default, clamp,
    alias, or infer them.
  - Configure both applications with the current LoopAware policy: warn at 60
    seconds and attempt logout at 120 seconds. Keep that logout deadline below
    every environment's TAuth session TTL. Any later policy change must update
    the explicit runtime configuration rather than browser storage.
  - Run the manager only while MPR UI is authoritatively authenticated. Start
    one lifecycle after authentication, and remove every listener, scheduled
    deadline, warning surface, coordinator, and pending callback on logout,
    authentication reset, controller teardown, or configuration failure.
  - Calculate prompt and logout behavior from one last-activity timestamp and
    scheduled deadlines rather than a polling interval. Count only trusted,
    intentional user input; throttle noisy input. Synthetic events,
    timer ticks, network responses, focus, and visibility changes are not
    activity. A return to visibility must immediately reconcile the existing
    deadline so browser timer suspension cannot extend the policy.
  - Coordinate activity, warning dismissal, and logout across same-origin tabs
    for the configured TAuth tenant. Store or broadcast only the minimum
    non-secret timing/coordination state; never include identity, tokens,
    cookies, session material, profile data, or application payloads. One user
    action in any participating tab renews the shared deadline, and a deadline
    produces one deduplicated logout transaction and one terminal transition
    across tabs.
  - Render one MPR UI-owned, theme-aware, responsive, keyboard-operable warning
    with a semantic countdown and the actions `Stay signed in` and `Sign out
    now`. Move focus intentionally, restore it when the user stays signed in,
    announce state changes without repeated timer spam, and honor reduced
    motion. Applications may not supply Bootstrap-specific warning markup,
    CSS, copy, or overlay behavior.
  - Route manual and inactivity logout through one MPR UI operation. Deduplicate
    concurrent requests. On successful TAuth logout, clear the restore hint and
    profile, emit the canonical status and unauthenticated events with stable
    reason `inactivity` for this path, remove protected UI, and redirect once
    through the configured login path.
  - If the logout request reports that the TAuth session is already absent,
    reconcile through MPR UI's canonical session operation and complete the
    unauthenticated transition only when that operation confirms it. For a
    transport/server failure while the session remains authenticated or cannot
    be authoritatively classified, keep the authenticated state, show a
    persistent retry/error action, and do not redirect or emit a false
    unauthenticated event.
  - Project the exact configuration through llm-proxy's generated
    `/config-ui.yaml`. Continue using the existing MPR UI unauthenticated event
    path to cancel/invalidate pending workspace requests and clear tenants,
    providers, generated credentials, usage state, notices, and protected DOM
    content. Do not add a Usage polling scheduler, last-updated contract, or
    application-owned session timer.
  - Replace LoopAware's implementation forward-only: delete its inline session
    timeout manager, warning/banner/overlay ownership, direct browser auth
    requests, settings toggle and duration fields, per-email localStorage
    preference and migration, test globals, and feature-specific CSS after the
    shared MPR UI behavior is adopted. Do not retain a compatibility read or
    dual path.
  - Retire I033 before implementation and preserve explicit Refresh as the
    active-session Usage freshness action. If foreground freshness remains a
    demonstrated need after F017 is deployed, record it as a new problem with
    fresh evidence rather than reviving the superseded polling specification.
  - Update MPR UI integration/configuration documentation plus llm-proxy and
    LoopAware authentication/user documentation. State the exact policy,
    activity semantics, cross-tab behavior, failure behavior, and distinction
    between inactivity logout and the authoritative TAuth session TTL.
  Deliverables:
  - One MPR UI inactivity controller and accessible warning surface, one strict
    `auth.autoLogout` configuration contract, one cross-tab coordination
    contract, and one shared manual/automatic logout transaction.
  - Exact llm-proxy runtime configuration and complete protected-state cleanup
    on the canonical unauthenticated event.
  - Exact LoopAware runtime configuration with the obsolete app-owned
    inactivity/authentication implementation and persisted preferences removed.
  - Updated OpenAPI/browser-config, MPR UI event, and repository documentation;
    no compatibility shim, application-specific auth helper, or production
    deployment.
  Validation:
  - In MPR UI, use controlled time and visibility to cover authentication
    start/reset, activity before/after warning, countdown, stay-signed-in,
    sign-out-now, automatic deadline, background timer suspension, teardown,
    reduced motion, focus restoration, keyboard/screen-reader semantics, and
    strict configuration rejection.
  - Cover multiple tabs proving shared activity and dismissal, one logout
    transaction, one redirect/unauthenticated transition, tenant/origin
    isolation, stale coordinator recovery, and absence of identity/session
    material from coordination state.
  - Cover logout success, already-expired reconciliation, unauthorized session,
    transport/server failure, retry, and concurrent manual/automatic logout
    without false success, duplicate request, redirect, or event emission.
  - In both applications, run browser black-box scenarios with real MPR UI and
    TAuth boundaries. Prove warning and logout at 60/120 seconds, protected
    state removal, no post-logout stale response mutation, successful
    reauthentication, and absence of app-owned auth requests, timers,
    preferences, and obsolete warning DOM.
  - For each code-changing repository, run its required baseline `make ci`
    immediately before the first edit and final `make ci` after the last edit.
    Do not contact or deploy production as part of implementation acceptance.
- [x] [F016] (P1) {I336} Add an installable Node.js client for canonical v2 messages.
  Goal:
  Let server-side Node.js applications install `llm-proxy-client`, create one
  validated client from an application-supplied LLM Proxy base URL and tenant
  secret, and await canonical `/v2` message requests without duplicating
  authentication, URL, model-profile, timeout, or error-handling logic.
  Use the shared SDK inventory and fixtures from I336. F120 extends this package to the full application contract.
  Evidence:
  - `pkg/llmproxyclient` is the reusable Go client, `python/llm_proxy_client` is
    the installable Python package, and `llm-proxy-client` is the standalone Go
    CLI. Their public tests exercise the same v2-only messages transport.
  - The root npm project is private frontend/test tooling. The repository has
    no installable Node.js package, Node import surface, package declaration,
    or packed-consumer validation.
  - `docs/openapi.yaml` is the sole public HTTP contract, and repository CI
    already uses Node.js 22. The Node package can therefore use the built-in
    Fetch API without adding a runtime dependency or another wire schema.
  Requirements:
  - Add exactly one package project under `node/`, named
    `llm-proxy-client`, initially versioned `0.1.0`, with
    `"type": "module"`, a strict public `exports` map, and
    `"engines": {"node": ">=22"}`. Keep the root frontend package private and
    separate; do not add alternate package names, scopes, entrypoints, or
    registry fallbacks.
  - Author the runtime directly as vanilla ESM JavaScript with `// @ts-check`,
    complete JSDoc, descriptive identifiers, immutable validated values, and
    no runtime dependencies. Generate one TypeScript declaration surface from
    that source for consumers. Do not add a CommonJS build, dual-package
    condition, transpiled runtime copy, browser bundle, provider SDK, or legacy
    prompt/GET client.
  - Export the native messages surface alongside the generated operations from F120. Include `Client`, `ClientConfig`,
    `ClientMessage`, `ClientMessagesRequest`, `LLMProxyClientError`,
    `LLMProxyModelProfileError`, `LLMProxyHTTPError`, and
    `LLMProxyTransportError`. `Client.postMessages(request, {signal})` returns
    `Promise<string>`; the constructor accepts an explicitly injected Fetch
    implementation or uses Node's built-in `globalThis.fetch`.
  - Validate configuration and request input exactly once at their constructors.
    Require an absolute HTTP(S) base URL and nonblank tenant secret; accept an
    optional provider. Require at least one message and one `user` message,
    allow only `system`, `user`, and `assistant` roles with nonempty content,
    and require optional `order` values to be all-or-none, unique,
    non-negative integers. Accept only optional `model`, `webSearch`,
    `maxTokens`, `reasoningEffort`, and `requestTimeoutSeconds` values matching
    the canonical v2 contract; a request timeout is a positive whole number.
  - Build the request with the standard `URL` API. Append `/v2` exactly once,
    send the tenant bearer header from I291 and strip `key` from the URL,
    select `format`, preserve unrelated query values, preserve a
    base-URL provider unless the validated config explicitly overrides it, and
    remove body-owned query fields. Send `format=text/plain`,
    `Accept: text/plain`, `Content-Type: application/json; charset=utf-8`, and
    the exact canonical JSON body. Omit `model`, `max_tokens`, and
    `reasoning_effort` when not selected; serialize `web_search` as a boolean.
  - Serialize `requestTimeoutSeconds` only as
    `X-LLM-Proxy-Request-Timeout-Seconds`. Add no client-owned total-response
    deadline, retry, polling, streaming, or fallback transport. A supplied
    `AbortSignal` is the caller's independent cancellation authority.
  - Match the current application-user model-profile contract. A configured
    `modelProfilePath` requires one application-injected asynchronous text
    reader; reread and strictly decode its complete JSON document before every
    request. Accept exactly one nonblank `provider` and `model` string, reject
    unknown or duplicate fields, and reject profile mode combined with a
    configured/base-URL provider, base-URL model, or request model. A read,
    decode, validation, or conflict failure must stop before Fetch and must
    never reuse a prior profile, tenant default, or alternate source.
  - Return successful response text unchanged. Map every non-2xx response to
    `LLMProxyHTTPError` with status, response body, status text, and bounded
    provider/model/request-timeout context. Map network failures and caller
    cancellation to `LLMProxyTransportError` while retaining the original
    error as `cause`. No error name, message, field, cause wrapper, log, or
    package example may expose the tenant secret, authenticated URL, request
    messages, or response text from another request.
  - Keep the package server-side only. Do not read environment variables,
    dotenv files, service `config.yml`, browser storage, TAuth state, or
    upstream provider keys. Applications supply configuration and secrets
    explicitly; the package never sends a provider API key.
  - Add repository-owned package lint, declaration, black-box test, pack, and
    temporary-consumer install targets to the root Makefile and `make ci`.
    Extend CI path filters for `node/**`. Package only the ESM runtime,
    declarations, package README, and the repository license through an explicit `files`
    allowlist; exclude tests, coverage, repository tooling, and local files.
  - Produce one deterministic `npm pack` tarball and an explicit
    operator-owned npm publication command. Validate package name, version,
    contents, registry target, and an unpublished version before mutation.
    CI and implementation work use `npm publish --dry-run` only; no PR,
    `make ci`, deploy, or implicit release step may publish externally, and
    there is no alternate registry/package-name fallback.
  - Add Node.js installation and ESM/TypeScript usage to the package README and
    root README. Update `CHANGELOG.md`,
    `docs/implementation/provider-routing-plan.md`, the client-authentication
    documentation, and the generated Clients resource family with one
    Node.js-client page and examples. Do not change the public HTTP contract to
    accommodate the client; prove the package conforms to the existing
    `docs/openapi.yaml`.
  Deliverables:
  - One installable zero-runtime-dependency Node.js ESM package with generated
    declarations, validated public request/config types, injectable Fetch
    transport, model-profile support, and stable typed errors.
  - Root Makefile/CI integration, packed-consumer validation, deterministic
    package artifact, and explicit operator-owned publication path.
  - Updated product, client-authentication, provider-routing, package, and
    generated public documentation for the Node.js integration.
  Validation:
  - Pack the package, install only that tarball into disposable JavaScript and
    TypeScript consumer projects, import only its public export, compile the
    typed example, and make real requests through a loopback HTTP server.
    Never validate by importing unpublished source paths.
  - Through the installed public client, prove exact method, `/v2` path,
    authentication/format/provider query behavior, unrelated-query
    preservation, body-field stripping, headers, Unicode messages, explicit
    ordering, optional-field omission, response text, and conformance with the
    canonical OpenAPI request and documented response statuses.
  - Cover every configuration/message/request invariant; provider
    preserve/override behavior; profile reload after atomic replacement;
    malformed, duplicate, incomplete, unreadable, and conflicting profiles;
    timeout-header omission/presence; caller abort; transport failure; every
    documented non-2xx status; and proof that one call occurs with no hidden
    retry or client deadline.
  - Assert HTTP and transport errors preserve their typed fields and cause
    while their string/object representations exclude the tenant secret,
    authenticated URL, request content, and unrelated response state.
  - Verify `npm pack --dry-run` and `npm publish --dry-run` contain only the
    allowlisted files, use exact `llm-proxy-client@0.1.0` metadata, require
    Node.js 22 or newer, expose only ESM plus declarations, and leave no packed,
    installed, credential, or coverage artifacts in the worktree.
  - Run final repository CI after focused validation.
  The packed ESM and TypeScript consumers passed on Node.js 22 and 24. Package and publication dry runs verified the npm artifact locally. The Node.js resource and package instructions document the selected artifact and publication command.

- [ ] [F021] (P1) Add OAuth-authenticated MCP access with tenant discovery.
  Goal:
  An authenticated user can connect one remote MCP client to all owned tenants.
  The client obtains the tenant list and selects one tenant for each operation.
  The server uses the selected tenant's saved provider credentials, routing defaults,
  and standard text-generation lifecycle for each MCP request.
  Current contract:
  - Public proxy requests use a generated tenant secret in `key=...`.
  - TAuth browser sessions authorize management operations.
  - `GET /api/management/account` provides the user and summaries of all owned tenants.
  - Each summary contains `id`, `name`, `has_secret`, `created_at`, and `updated_at`.
  - The account handler can create a user and a default tenant during account setup.
  - Provider credentials remain on the server and belong to one tenant.
  - TAuth provides the OAuth authorization-server contract that a remote MCP
    client requires.
  - The gateway generates the root OAuth block and the tenant OAuth policy.
  - The deployment manifest declares the protected API origin and the
    `llm-proxy:use` scope.
  Requirements:
  - Serve MCP revisions `2026-07-28`, `2025-11-25`, `2025-06-18`, and `2025-03-26` at the exact resource URL `https://llm-proxy-api.mprlab.com/mcp`.
  - Accept the Codex `2025-06-18` initialization flow and use SDK protocol negotiation.
  - Maintain a dated agent protocol map with client versions, evidence types, and source links.
  - Use the official Go MCP SDK in stateless Streamable HTTP mode. Return JSON responses.
  - Reject unsupported explicit protocol headers. Negotiate unsupported handshake offers with a supported revision.
  - Keep the endpoint stateless across both protocol families. Use Streamable HTTP without a standalone SSE endpoint.
  - Use `https://llm-proxy-api.mprlab.com` as the OAuth protected-resource
    identifier and access-token audience.
  - Publish path-specific OAuth Protected Resource Metadata at
    `/.well-known/oauth-protected-resource/mcp`.
  - Return an RFC-compliant Bearer challenge for an unauthenticated MCP
    request. Include the protected-resource metadata URL in the challenge.
  - Validate each JWT access token signature, issuer, subject, exact audience,
    expiry, and required `llm-proxy:use` scope at the HTTP edge.
  - Use the TAuth subject as the account identity for tenant discovery and ownership checks.
  - Permit the OAuth grant to access all tenants that the account currently owns.
  - Confirm current ownership before each operation that selects a tenant.
  - Give the same sanitized error for a missing tenant and a foreign tenant.
    For tool calls, use `isError: true` with the canonical not-found classification.
    For resource reads, use the same MCP resource-not-found error for both cases.
  - Require an explicit `tenant_id` for generation and route discovery.
  - Keep tenant selection in each request. Do not store an active tenant in an MCP connection.
  - Keep provider credentials on the server. Never return provider credentials,
    tenant secrets, access tokens, refresh tokens, or session data through MCP.
  - Add `llm_proxy.list_tenants` with an empty input object and a structured `tenants` array.
  - Include all owned tenants, including tenants without provider configuration.
  - Use the same summary fields and ownership query as `GET /api/management/account`.
  - Extract a shared read operation for tenant summaries. Keep account setup outside MCP discovery.
  - If the account has no tenants, provide an empty array without account or tenant creation.
  - Mark tenant discovery as read-only, not destructive, idempotent, and closed-world.
  - Keep the existing REST account endpoint under TAuth session authentication.
  - Require only the OAuth bearer token and `llm-proxy:use` scope for MCP discovery.
  - Add `llm_proxy.generate_text`. Require `tenant_id` and `messages`.
    Accept optional `provider`, `model`, `web_search`, `max_tokens`,
    `reasoning_effort`, and `request_timeout_seconds` inputs.
  - Use the canonical `/v2` message and attachment contract for the tool.
    Preserve ordered image and audio attachments on user messages.
  - Return generated text and structured `request_id`, `provider`, `model`,
    `usage`, and `request_timeout_seconds` fields from a successful tool call.
  - Mark the generation tool as not read-only, not destructive, not idempotent, and
    open-world because one call can create provider charges.
  - Return a sanitized MCP tool error with `isError: true` for an accepted tool
    call that fails. Preserve the canonical proxy error classification without
    exposing an upstream body, provider message, prompt, response, or secret.
  - Add the resource template `llm-proxy://tenants/{tenant_id}/routes` for route discovery.
  - Include only the selected tenant's configured text routes, defaults, and declared capabilities.
  - Keep tenant mutations, credential management, and dictation outside this first MCP contract.
  - Extract one transport-neutral text-generation service from the current
    HTTP handlers. Make `/v2` and MCP use the same routing, admission, queue,
    rate-limit, timeout, cancellation, continuation, error, and usage logic.
  - Record MCP usage with endpoint value `mcp`. Record the logical proxy result
    status when an MCP tool error uses a successful HTTP transport response.
  - Add one `Copy MCP URL` action for the authenticated account.
  - Permit discovery before provider setup. Explain that generation requires a configured text route in the selected tenant.
  - Use only `/mcp`. Do not implement `/mcp/{tenant_id}` or the previous `llm-proxy://routes` resource.
  - Document the MCP URL, OAuth flow, tool schema, resource schema, client
    configuration, security boundary, and provider-key requirement.
  - Add the MCP route and OAuth metadata to OpenAPI, runtime configuration, and
    the repository deployment capability contract.
  - Keep local acceptance separate from live deployment acceptance. Do not
    contact or change production during implementation.
  Deliverables:
  - Add the stateless MCP transport and the path-specific protected-resource
    metadata endpoint.
  - Add strict OAuth bearer-token validation and tenant ownership checks.
  - Add the shared tenant query and `llm_proxy.list_tenants` tool.
  - Add the shared text-generation service and `llm_proxy.generate_text` tool with explicit tenant selection.
  - Add the resource template `llm-proxy://tenants/{tenant_id}/routes`.
  - Add account UI copy, configuration, OpenAPI, deployment, and user-guide
    updates for the MCP connection contract.
  - Add black-box integration and browser coverage through public entry points.
  Validation:
  - Run an official MCP client against the real local HTTP route, real local
    TAuth OAuth flow, and a fake upstream provider.
  - Verify successful authorization-code and PKCE login, token refresh, token
    revocation, and consent behavior.
  - Verify missing, malformed, expired, wrong-issuer, wrong-audience, and
    wrong-scope tokens. Verify missing and foreign tenant identifiers.
  - Compare MCP tenant summaries with the REST account response for the same existing account.
  - Verify discovery with two owned tenants and another account's tenant.
  - Verify that discovery includes tenants without configured routes and excludes every foreign tenant.
  - Verify that an empty result creates no account, tenant, secret, provider request, or generation usage event.
  - Use one connection and OAuth grant to generate text through each owned tenant.
  - Verify each tenant's credentials, defaults, route resource, and usage attribution.
  - Verify that concurrent calls to different tenants cannot change another call's tenant selection.
  - Verify missing `tenant_id`, tenant deletion after discovery, and direct access to a foreign tenant.
  - Verify that repeated discovery reflects tenant creation, renaming, and deletion through the management API.
  - Verify MCP discovery without a browser cookie or tenant secret.
  - Verify the account copy action before provider setup and after tenant creation.
  - Verify exact tool discovery, input-schema validation, route selection,
    defaults, media inputs, structured success output, and route-resource data.
  - Verify queue rejection, provider rate limits, request timeouts, caller
    cancellation, sanitized tool errors, and managed usage records.
  - Verify that logs and errors contain no provider credential, tenant secret, token, prompt, or generated response.
  - Verify that MCP results contain no credentials or tokens. Permit generated text only in successful generation results.
  - Verify that OAuth tokens appear only in the authorized token response and client storage.
  - Run `/v2` regression scenarios to prove one shared execution lifecycle and
    unchanged tenant-secret authentication for the REST contract.
  - Use MCP Inspector and one supported remote MCP client for manual local
    acceptance. Record live-host acceptance as a separate deployment result.
  - Obey `.mprlab/POLICY.md` for focused validation and the final `make ci` checkpoint.
  Scope update: 2026-09-07 — Tenant discovery uses one account connection and explicit tenant selection for each operation.
  Scope update: 2026-09-08 — The operator authorized multiple MCP revisions, including Codex support for `2025-06-18`.
  This requirement replaces the previous single-version restriction for this endpoint.
  A live retry after TAuth B077 completed Google login and OAuth authorization.
  Codex 0.153.4 then received HTTP `400` on its `initialize` request.
  A local capture confirmed its `2025-06-18` offer without a protocol header.
  The new handshake tests first failed with `initialize version="": HTTP 400 want 200` for all three supported handshake revisions.
  The SDK then replaced `no-store` with `no-cache`, which failed the response-policy assertion.
  The response writer now preserves `no-store` across both protocol families.
  An initial Codex harness assertion expected `ready`. The actual successful client state is `connected`.
  The corrected harness passed tenant discovery, route reads, and generation with a local TAuth-issued token.
  OpenCode 1.18.28 now passes local connection and tool discovery.
  The agent protocol map distinguishes measured offers, installed SDK declarations, and vendor documentation.
  Documentation update: 2026-09-08 — Expanded the client map with Antigravity, Grok, Z.AI, and other researched clients.
  Added the server support table, source links, result limits, and required capture procedure.
  Current March 2025 client demand remains unverified. The documented server implementation still includes that revision.
  Documentation validation: Governor checks, local Markdown links, and whitespace checks passed.
  Reviewed the changed prose. The two MCP documents have no mechanical language findings.
  The 79 findings in unchanged tracker text remain outside this documentation update.
  The first full CI run reported one uncovered block at `mcp.go:155` in an unused response-writer method.
  Removed that method. Protocol and cache behavior remain covered through HTTP requests.
  Final validation for expanded support: `make ci` passed all 12 gates in 339 seconds with 100% Go coverage.
  The browser suite passed 114 tests. Both local TAuth black-box tests passed.
  The separate `make test-mcp-codex` run passed after the final source change.
  Governor normalization passed. Changed prose has no mechanical findings. The 318 findings in unchanged text remain outside this change.
  CI correction: 2026-09-08 — GitHub run 34286668186 rejected four uncovered completion-client error paths.
  Added public-client cases for structured requests, missing model profiles, missing resolved models, and duplicate token headers.
  The focused completion tests passed. Final `make ci` passed all 12 gates in 309 seconds with no uncovered blocks.
  The browser suite passed 114 tests. Both TAuth black-box tests passed.
  Production deployment and live acceptance of this expanded protocol support remain pending.
  Implementation: 2026-09-08 — Added the account MCP endpoint, tenant discovery,
  generation tool, route resource, OAuth validation, and shared text service.
  Added the account copy action, local TAuth configuration, and API documentation.
  MCP usage preserves its tenant, logical status, and route after database reopen.
  Local checks passed with the official Go SDK v1.7.0 and MCP Inspector 2.5.0.
  The real TAuth flow passed PKCE login, consent denial and approval, refresh, and revocation checks.
  Public tests passed tenant isolation, concurrent selection, media, queue rejection,
  provider rate limits, timeout, cancellation, body limits, and sanitized failures.
  Go coverage reached 100% with no uncovered blocks.
  Earlier validation before the protocol scope update: `make ci` passed all 12 gates in 282 seconds.
  The browser suite passed 114 tests. Local OAuth and Inspector checks passed.
  Earlier acceptance before the scope update: OpenCode 1.18.28 reported `SSE error: Non-200 status code (405)`.
  The expanded protocol support passed local OpenCode and Codex acceptance.
  F021 remains open for deployment and live acceptance of the expanded support.
  I254 resolved the issue-format drift. The changed prose has no mechanical findings.
  Dependency handoff: 2026-08-15 — gateway F001 and both application manifests
  passed local contract validation. Production activation remains separate.
- [ ] [F028] (P2) {F027} Add HeyGen Avatar V as a gateway-owned avatar engine.
  Current ownership:
  - Implement the provider API and exact native specification in LLM Proxy.
  - MediaOps F022 owns backend consumption and TelePrompter product controls.
  - Keep this additional capability under I287, outside I274 and the retained-provider migration gate.
  Goal:
  Add the current Avatar V engine to the gateway HeyGen avatar contract for actual gateway consumers, including required TelePrompter flows.
  Cross-repository sequence:
  - MediaOps F022 qualifies required TelePrompter exposure after its I012 base HeyGen/Kling cutover.
  Requirements:
  - Add exact engine values `avatar_iv` and `avatar_v` to the HeyGen avatar-video
    operation and capability catalog.
  - Resolve the selected look through `GET /v3/avatars/looks/{look_id}` and
    require `supported_api_engines` to contain `avatar_v` before submitting an
    Avatar V operation.
  - Reject Avatar IV-only `motion_prompt` and `expressiveness` controls for an
    Avatar V plan and preserve the selected engine in the immutable intent.
  - Use the existing tenant-owned HeyGen credential profile, durable operation
    state, gateway assets, price evidence, and artifact recovery.
  Deliverables:
  - Add the provider adapter fields, catalog metadata, official-client types,
    HeyGen fixtures, docs, and an explicitly enabled paid live target.
  Validation:
  - Prove eligible success, ineligible pre-dispatch rejection, engine-specific
    control rejection, terminal artifact download, and restart recovery.
  - Start with the required failing integration test. Complete validation under the current repository policy.

- [ ] [F029] (P2) {F025} Add MiniMax H3 V2 video generation to model operations.
  Current ownership:
  - Implement the provider API and exact native specification in LLM Proxy.
  - MediaOps F023 owns backend consumption and TelePrompter product controls.
  - Keep this additional capability under I287, outside I274 and the retained-provider migration gate.
  Goal:
  Add the provider-qualified MiniMax H3 V2 route to the gateway for actual gateway consumers, including required TelePrompter flows.
  Cross-repository sequence:
  - MediaOps F023 qualifies required TelePrompter exposure after its I010 base video cutover.
  Requirements:
  - Add canonical provider `minimax`, exact model `MiniMax-H3`, and only the
    documented V2 create/query and `video_generation_input` upload contracts.
  - Support text, first/last frame, and reference image/video/audio roles with
    the documented mutual exclusions, media limits, 768P/2K resolutions,
    4..15-second duration, and exact aspect behavior.
  - Store provider task and upload ids in the durable operation, poll only the
    V2 task resource, materialize the terminal MP4 as a gateway artifact, and
    recover through the gateway operation id.
  - Publish the H3 price as unavailable until MiniMax publishes an exact rate.
    Preserve returned duration and media counts as observed usage.
  - Use one tenant-owned MiniMax credential profile and catalog-owned account
    concurrency.
  Deliverables:
  - Add the MiniMax adapter, catalog, official-client types, provider fixtures,
    recovery, docs, and an explicitly enabled minimal live target.
  Validation:
  - Prove exact payload roles, upload URI mapping, polling states, restart and
    uncertain recovery, input limits, artifact integrity, and absence of Hailuo
    V1 behavior through public black-box tests.
  - Start with the required failing integration test. Complete validation under the current repository policy.

- [ ] [F030] (P2) {F026} Add Speechify text-to-speech and voice discovery to model operations.
  Current ownership:
  - Implement the provider API and exact native specification in LLM Proxy.
  - MediaOps F024 owns backend consumption and TelePrompter product controls.
  - Keep this additional capability under I287, outside I274 and the retained-provider migration gate.
  Goal:
  Add the current Speechify complete-response speech and voice-discovery
  contracts to the gateway for actual consumers, including required TelePrompter narration flows.
  Cross-repository sequence:
  - MediaOps F024 qualifies required TelePrompter exposure after its I011 base audio cutover.
  Requirements:
  - Add canonical provider `speechify`, live `GET /v1/audio/models` and
    `GET /v1/voices` discovery, and complete-response `POST /v1/audio/speech`.
  - Admit only non-deprecated models that declare the speech endpoint and
    preserve exact model, language, voice, output format, billable character,
    request-id, and speech-mark metadata.
  - Apply the documented input and pagination limits, account concurrency,
    `Retry-After`, and provider error classification before returning a typed
    result.
  - Decode and validate returned audio into a gateway artifact and expose
    provider-tagged speech marks as a JSON artifact. Mark provider recovery
    unavailable when no durable retrieval handle exists.
  - Use one tenant-owned Speechify credential profile. Publish price
    unavailable until an exact official rate is cataloged.
  Deliverables:
  - Add Speechify adapters, live discovery projection, catalog entries,
    official-client types, fixtures, docs, and an explicitly enabled live
    discovery/minimal speech target.
  Validation:
  - Prove discovery, voice pagination, exact speech payload, audio decoding,
    speech marks, rate/concurrency handling, transport uncertainty, secret
    safety, and artifact integrity through public black-box tests.
  - Start with the required failing integration test. Complete validation under the current repository policy.

- [ ] [F020] (P2) {F016} Add route-validated sampling controls to the canonical v3 messages contract.
  Goal:
  Let a caller set low-level sampling controls only when the selected provider
  offering declares exact support for them.
  Requirements:
  - Use the authoritative catalog as the source for each provider offering's supported
    controls, numeric bounds, defaults, and incompatible control combinations.
  - Add one optional `sampling` object with exact fields `temperature`,
    `top_p`, `presence_penalty`, and `frequency_penalty`. Reject unknown
    fields, non-finite numbers, and values outside the selected route's bounds.
  - Make `POST /v3` the canonical messages operation. Update every first-party
    client, example, generated contract, and caller in the same forward-only
    change, then remove the obsolete `/v2` route and schema.
  - Resolve the provider and model route before validation. Reject a supplied
    control that the resolved offering does not support before an upstream
    request. Omit only controls that the caller did not supply.
  - Define the exact interaction between `sampling` and `reasoning_effort`
    for each offering in the capability catalog. Reject unsupported
    combinations without translation, clamping, or silent removal.
  - Map each accepted field through the provider-owned adapter and documented
    provider-native field. Keep provider-specific names and defaults at that
    adapter boundary.
  - Update the Go, Python, Node.js, and CLI clients to expose the same typed
    sampling object and canonical `/v3` request.
  Deliverables:
  - Add the strict `/v3` request schema, route-capability validation, provider
    mappings, official-client types, CLI flags, OpenAPI contract, and current
    documentation.
  - Remove the obsolete `/v2` route, schemas, examples, and first-party client
    calls after the forward migration.
  Validation:
  - Exercise the real public router against fake upstream providers. Prove each
    accepted control maps to the exact provider request and every invalid or
    unsupported control fails before upstream dispatch.
  - Prove absent controls remain absent, accepted zero values remain explicit,
    and supported sampling plus reasoning combinations preserve exact values.
  - Exercise all official clients and the CLI through `/v3`. Prove they expose
    the same typed failures and do not retain a `/v2` request path.
  - Run the required baseline and final
    `timeout -k 350s -s SIGKILL 350s make ci` pair.
- [ ] [F140] {F001@Dictator} Support explicit Higgs TTS 3 speech controls through LLM Proxy.
  Goal:
  Creative Director can send approved Higgs controls through `audio.speech.generate` with a compatible voice.

  Requirements:
  - Use the Dictator F001 text format and P003 grammar for `dictator/higgs-tts-3` only.
  - Declare the format and limits in the provider catalog, public API and official client.
  - Validate the format at admission and send it through the pinned Dictator gRPC contract.
  - Reject raw controls in plain text, markup in reference transcripts and controls for other models.
  - Require an authorized tenant voice for the exact model. Reject a Pocket TTS preset as a Higgs voice.
  - Include format, controls, text, language and voice identity in the saved request intent.
  - Preserve the hosted access limits from I391 and the error codes from Dictator.
  - Keep story interpretation and emotion selection in Creative Director.

  Deliverables:
  - Update the catalog, schemas, generated bindings, client examples and speech workflow documentation.

  Validation:
  - Send valid P003 fixtures through the official client and inspect the request at a controlled Dictator server.
  - Test invalid placement, unknown values, changed controls under one idempotency key and access across tenants.
  - Resume an accepted request after interruption and verify one synthesis operation.
  - Verify plain Higgs and Pocket TTS behavior and the exclusion of Higgs from hosted offerings.


## Planning
*do not implement yet*

- [ ] [P025] Decide how to publish the SDKs to public package registries.
  Go installs with `go get`. Python installs from a Git tag, Node.js from a locally built tarball, and Swift and Kotlin from source. The Node.js package has a prepared publication command for `llm-proxy-client`.
  Decide the registries, package names, publishing accounts, SemVer policy, and how registry metadata states the PolyForm Noncommercial license. The decision enables `pip install`, `npm install`, Swift Package Manager versions, and Maven Central coordinates. Publication remains an operator operation under `.mprlab/AGENTS.DEPLOYMENT.md`.

- [ ] [P024] Decide whether the user interface calls a tenant a project.
  The dashboard shows "tenant" as its first column heading and does not define it. A tenant groups one API key, its model defaults, its provider assignments, and its usage.
  Decide whether user-facing text uses "project". The decision affects the app, the public site, the documentation, management API field names, and `.mprlab/TERMINOLOGY.md`. The alternative keeps "tenant" and defines it at first use.

- [ ] [P023] Decide whether SDK constructors should name the tenant credential `api_key`.
  I343 uses "API key" in prose and `LLM_PROXY_API_KEY` in examples. The Go, Python, Node.js, Swift, and Kotlin constructors still name the parameter `Secret` or `secret`. Decide whether to rename the parameter across all five SDKs in one breaking release.

- [x] [P022] Define a shared capability contract for LLM Proxy SDKs.
  The [v1.12.27 release](https://github.com/tyemirov/llm-proxy/releases/tag/v1.12.27) ships Go and Python. Both use the native messages and media APIs. Go adds public capability discovery and methods to read asset metadata, download assets, and delete assets. Its selected OpenAI Responses mode also returns typed completion measurements. F016 tracks a server-side Node.js package for native text. This release has no native iOS or Android SDK.

  - Map Go, Python, Node.js, Swift, and Kotlin to the same application operations and request and response schemas in `docs/openapi.yaml`. Cover text, structured output, caller tools, discovery, transcription, media operations, asset lifecycle, and eligible hosted execution. Define coverage for the TypeSafe and OpenAI-compatible operations explicitly.
  - Keep tenant keys on the application backend for browser and mobile apps. Specify the authenticated application boundary and the operations those apps can use. Use language-specific types with the same field meaning, omission rules, and error codes.
  - Extend the I294 conformance work with shared fixtures for success, rejection, cancellation, idempotency, accepted-request recovery, and asset transfer. Run the fixtures through the packaged SDKs against a controlled service. Use iOS simulators and Android emulators for native acceptance.
  - Coordinate Node.js scope with F016 and the proposed native messages cutover with F020. Record operation coverage and unresolved decisions before opening implementation issues.

  The [reviewed implementation plan](../docs/implementation/sdk-parity-plan.md) identifies the 32 application operations, Go and Python gaps, the authenticated mobile boundary, and the five-package conformance gate. I336 and F116 through F120 track the new work. F016 owns the Node.js foundation and I294 owns the combined qualification.

- [x] [P021] Choose a readable density for the signed-in dashboard.
  I315 specified 7 px labels, 6 px metadata, and three columns at narrow widths. Chromium measured the same 560 px dashboard at desktop widths from 900 to 1600 px. At 200 percent zoom the text enlarged, and the connection map and usage cards still used their desktop column counts.
  Define a readable text scale and a wider, fluid workspace that retains compact spacing. Decide when the tenant, provider connection, and model stages and usage cards should stack while preserving selection and navigation.
  Use normal browser zoom and a 320 CSS px viewport to evaluate the proposed layout with the authenticated dashboard fixture.
  The user selected compact spacing, a wider layout on desktop, and stacked columns as the viewport narrows or zoom increases. I334 implements this decision.

- [x] [P020] Audit supported model lifecycle and newer offerings against production.
  On November 28, 2026, public production discovery matched SHA-256 `160fcfa9fd5d0397ac81a46623b5cbb4d9a6fdd7a13db70a8e7bdeaeab227bf4` for `configs/providers.yml` and all 97 enabled provider/model pairs. Production lists 92 exact models across 20 provider definitions. The source declares 100 models and nine disabled provider offerings. HeyGen exposes model-free services. [Production capabilities](https://llm-proxy-api.mprlab.com/api/public/capabilities)

  B357 through B360 record the Grok Build shutdown and Code Fast alias checks, the direct DeepSeek Flash identity, the two redirected Gemini Developer API IDs, and the Moonshot verification default. M024 through M027 record planned model cutovers. F106 through F113 record supported API models for qualification. F094 and F095 carry current Alibaba public evidence.

  Additional provider findings

  - OpenAI already advertises GPT-6.2 Astra, GPT-6.2 Sol, GPT-6 Luna, and `gpt-transcribe`. Anthropic already advertises Haiku 5.5. Vertex Project already advertises Gemini 4 Carbon, Neon, and Hydrogen. The Developer API advertises 3.5 Flash-Lite. Vertex also advertises 3.8 Flash and 3.5 Flash-Lite. F047 holds the remaining Developer API 3.8 Flash qualification. [OpenAI models](https://developers.openai.com/api/docs/models), [Anthropic models](https://platform.claude.com/docs/en/models/overview), [Google Gemini models](https://aistudio.google.com/docs/models)
  - Vertex still uses `gemini-3.5-transcribe-preview` for dictation. Google Cloud now documents the GA `gemini-3.5-transcribe` selector. Qualify it on the exact configured Vertex endpoint before changing that route. xAI batch `xai-stt` uses the upstream default, now `grok-voice-transcribe-2.0`. [Google Cloud transcription](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/gemini/3-5-transcribe), [xAI transcription](https://docs.x.ai/developers/model-capabilities/audio/speech-to-text)
  - Z.AI documents GLM 5.3 FlashX. The 5.3 and 5.3 Flash candidates remain disabled under F051. F052 tracks Flash image input. Meta's Muse Voice Transcribe also remains disabled in source. [Z.AI model pricing](https://docs.z.ai/guides/overview/pricing), [Meta file transcription](https://dev.meta.ai/docs/speech-to-text)
  - Qianfan lists `ernie-5.5-flash-preview` and two newer dated DeepSeek releases. Baidu still advertises ERNIE 5.0 on its pricing page. Confirm the account-visible ERNIE 5.0 default and verification route during the next Qianfan check. The SiliconFlow expansion remains under F059. Its exact available model inventory requires an account-scoped read. [Baidu model list](https://intl.cloud.baidu.com/en/doc/qianfan/s/7m95lyy43-intl-en), [Baidu pricing](https://intl.cloud.baidu.com/en/product/qianfan_campaign.html), [SiliconFlow model discovery](https://docs.siliconflow.com/en/api-reference/models/get-model-list)
  - Cerebras still lists the configured Qwen 3.8 27B route and offers `gpt-oss-120b` as an additional option. fal still documents the configured Reve 2.1 generation endpoint. HeyGen engine upgrades belong to its model-free services, including F028. Dictator uses the seven application-defined routes. TypeSafe account-scoped discovery remains the authority for the installed Jev offering. [Cerebras model list](https://inference-docs.cerebras.ai/models/overview), [fal Reve 2.1](https://fal.ai/reve-2.1), [HeyGen video API](https://developers.heygen.com/docs/reference/create-video), [TypeSafe System One](https://docs.typesafe.ai/api/system-one)
  - ElevenLabs documents `scribe_v3` for recorded audio and January 31, 2027 retirement for `music_v1`, which is still in the F026 backlog. Evaluate the current Music v2.5 contract before adding new music routes. [ElevenLabs model lifecycle](https://elevenlabs.io/docs/overview/models)

  The audit compared local selectors, defaults, verification bindings, public production discovery, and provider documentation. Tenant grants, the current `grok-latest` and older Code Fast alias targets, and upstream inference remain unverified.

- [x] [P019] (P0) Review back-end plan readiness and prioritize low-cost Alibaba access.
  Goal:
  Establish the current execution order for Alibaba Model Studio access and the remaining back-end work.
  Deliverables:
  - Review every unresolved or taken entry and identify its back-end scope.
  - Separate executable plans, external prerequisites, and unresolved decisions.
  - Compare current Qwen list prices under explicit regional and workload conditions.
  - Record detailed decision procedures where implementation is not ready.
  - Record the authorized F064 implementation milestone and the separate F093 model task.
  Validation:
  - Match all 99 initial unresolved or taken issue identifiers to the review tables.
  - Confirm no duplicate identifiers across the active tracker and archive.
  - Complete document checks and independent plan review.
  Progress:
  - The review and cost order are in `docs/backend-execution-plan.md`.
  - Current official rates favor the Singapore `qwen3.7-flash` candidate for the stated short-input example.
  - F064 implementation starts with the credential-independent inventory export.
  Resolution:
  - All 99 initial unresolved or taken entries appear in the dated readiness tables.
  - Current price evidence, execution order, and missing decision procedures are documented.
  - Independent review corrected the I241 scope and F081 key-transition prerequisites.
  - Document checks found no mechanical findings in the new plan or changed tracker prose.
  - The active tracker and archive have no duplicate issue identifiers.

- [ ] [P014] (P2) Assess the native provider contract for Seedance and HeyGen avatar use.
  Goal:
  Determine whether the proposed workflow has a supported provider API.
  Requirements:
  - Verify the exact model name and provider route from current official sources.
  - Verify whether HeyGen permits the proposed external video engine or requires a separate composition workflow.
  - Record supported controls, account access, resource ownership, and concrete limitations.
  - Supply the feasibility result to MediaOps P007.
  Deliverables:
  - A supported gateway contract proposal or a documented rejection of the unsupported integration.
  Validation:
  - Link current official evidence for each proposed native operation.
  Scope:
  - This Planning issue does not authorize implementation or block I274.

  *do not implement yet*
- [!] [P012] (P1) Plan reliable Gemini access through independent customer connections.
  Goal:
  Eliminate impractical connection scenarios and select the best supported Gemini access for customers who connect and manage their providers independently.
  The result can support the same exact model through both AI Studio and Vertex AI as separate provider offerings.
  Requirements:
  - Assess the Gemini Developer API through AI Studio and Vertex AI against the same customer acceptance criteria.
  - Permit both providers when each offers reliable access through a practical customer connection flow.
  - Represent the same exact model through separate provider offerings, with explicit provider selection and independent qualification.
  - Use the existing API-key connection flow as the initial customer contract.
  - Specify how customers obtain a suitable key, connect a provider, validate access, select a model, and disconnect.
  - Require each customer to complete setup without credential-file installation or identity configuration by the proxy operator.
  - Exclude custom connection flows that require Application Default Credentials (ADC) JSON files, service-account JSON files, or credential-file uploads.
  - Exclude custom operator provisioning, server configuration edits, and operator-managed credential profiles from customer connection requirements.
  - Verify the complete Google key-acquisition process, including billing and access requirements, before accepting an API-key flow as practical.
  - Keep provider OAuth outside implementation scope unless research demonstrates a supported customer connection flow.
  - For any OAuth proposal, verify Google consent, required scopes, application verification, token renewal, reconnection, revocation, and tenant isolation.
  - Demonstrate the complete OAuth flow with a separate customer account before requesting implementation approval.
  - Treat operator-managed credential profiles as insufficient evidence of a customer OAuth flow.
  - Compare exact model IDs with equivalent inputs, reasoning levels, deadlines, and output limits.
  - Verify text, structured output, required media inputs, and the lifecycle of each required operation.
  - Separate quota, billing, credential restrictions, model availability, unsupported operations, and transient provider failures.
  - Define repeated acceptance runs and report success rates, latency, capacity limits, cost, and customer setup requirements.
  - Use current official sources and live evidence to recommend the supported provider offerings for the required Gemini capabilities.
  - Explain the customer benefit and connection requirements of each recommended offering.
  - Record excluded scenarios and the customer requirement that each scenario fails.
  - Specify the bounded schema and adapter changes that the recommended offerings require.
  - Reconcile F060 and the relevant F043 credential requirements with this decision before further authentication or migration implementation.
  - Keep P001 responsible for the shared provider connection interface.
  Evidence (2026-09-07):
  - The local and deployment dotenv files contained the same Gemini key.
  - That key returned HTTP 429 with zero free-tier quota for Gemini 3.1 Pro Preview.
  - The existing billed project had a different key, restricted to the Gemini Developer API.
  - That project key passed six direct high-reasoning requests across generateContent and Interactions.
  - The models were `gemini-3.1-pro-preview`, `gemini-3.8-flash`, and `gemini-3.5-flash-lite`.
  - Flash-Lite returned HTTP 400 for a background interaction because the model does not support that operation.
  - Vertex Express returned HTTP 401 for the local key and HTTP 403, `API_KEY_SERVICE_BLOCKED`, for the project key.
  - A suitable Vertex authorization key was absent during the initial probes. The later comparison below used an approved replacement key.
  - I252 passed direct Vertex requests with local user OAuth. Those results do not qualify the customer API-key flow.
  - These small direct probes do not establish sustained reliability, public proxy acceptance, or production acceptance.
  Deliverables:
  - A provider support decision that permits AI Studio, Vertex AI, or both according to customer acceptance evidence.
  - The customer flow, exact models, capability limits, and acceptance evidence for each recommended offering.
  - An explicit list of excluded connection scenarios and their failed customer requirements.
  - A repeatable qualification plan with explicit success criteria and unresolved external dependencies.
  - A proposed revision of F060 and any separate implementation issues justified by the decision.
  Validation:
  - Specify independent customer setup and public proxy acceptance for every recommended provider offering.
  - Require evidence from a separate customer account without proxy-server access or operator credential provisioning.
  - Record any missing credential or provider approval as an explicit unresolved comparison result.
  - Keep implementation approval separate from this planning issue.
  Assessment (2026-09-07):
  - `docs/gemini-customer-connections.md` compares customer setup, exact routes, excluded scenarios, and retained evidence.
  - Qualify the billed AI Studio key flow first. Assess Vertex Express independently.
  - Current Google documentation specifies authorization keys and distinct service restrictions.
  - The Express model table does not establish access to every required exact model.
  - F060 passed 28 proxy requests with an operator service account. This result does not satisfy independent customer setup.
  - The proposed F060 revision uses the accepted API-key contract and retains P001 as the shared interface owner.
  - The plan defines repeated functional, lifecycle, capacity, latency, cost, and tenant-isolation acceptance.
  - The initial assessment changed planning documents only. Later acceptance runs are recorded separately below.
  - The Governor check passed without drift. Changed prose passed the language review and mechanical checks.
  - `git diff --check` passed, and the issue ID review found no duplicates.
  Existing account verification (2026-09-07):
  - The user selected the primary Google account and its existing billed project for continued acceptance.
  - AI Studio showed Tier 1 Prepay and a positive credit balance.
  - The existing authorization key passed all three direct model suites, including the supported background lifecycle checks.
  - Flash 3.8 and Flash-Lite 3.5 passed proxy reasoning and image acceptance.
  - The original dotenv key passed verification, but proxy completion failed with `curl` error 28 after 45 seconds.
  - `docs/evidence/gemini-customer-existing-account-2026-09-07.json` records the sanitized results.
  - The Vertex API-key form uses the existing Vertex service account and restricts access to Agent Platform API.
  API-key comparison (2026-09-07):
  - The user approved Vertex key creation in the existing project with the existing Vertex service account.
  - The Google CLI created the key after the browser connection failed.
  - The initial key was revoked because the CLI included its value in diagnostic output.
  - Replacement creation captured all raw output. The replacement restricts access to `aiplatform.googleapis.com`.
  - Both API-key routes passed 22 direct cases across Pro 3.1 Preview, Flash 3.8, and Flash-Lite 3.5.
  - Cases covered declared reasoning levels, structured output, one image, and one audio clip.
  - The initial comparison passed 41 of 44 requests. Three Gemini schema requests used an incorrect array format.
  - All three corrected Gemini requests passed. These diagnostic corrections do not indicate a provider capacity failure.
  - `docs/evidence/gemini-vertex-api-key-comparison-2026-09-07.json` retains all 47 request results and token estimates.
  - Both providers list the same Standard token rates for these models and inputs.
  - Direct key access passed. Independent first-use setup and Vertex key acceptance through the proxy remain unverified.
  - Runtime authentication and production configuration did not change during this comparison.
  - The Governor check and changed-prose checks passed. `git diff --check` passed.
  Saved key and capacity session (2026-09-07):
  - The user supplied the existing billed key as `AI_STUDIO_API_KEY` in `configs/.env`.
  - The local `GEMINI_API_KEY` assignment now selects the same verified value.
  - Gemini 3.5 Flash passed default proxy text and image acceptance.
  - Flash 3.8 and Flash-Lite passed proxy reasoning and image checks. All three direct model suites passed.
  - Flash 3.8 initially returned HTTP 422 during proxy key verification. The repeat and ten concurrent direct verification requests passed.
  - The initial verification rejection has no established upstream cause and remains in the evidence.
  - Pro 3.1 has no Gemini provider offering in the current catalog. Its proxy candidate command stopped before a provider request.
  - The user selected 10 concurrent requests. The steady request rate remains unspecified.
  - Vertex passed the complete 220-request capacity matrix and 20 additional initial requests.
  - Gemini Flash passed 70/70. Gemini Pro passed 21/30 and hit its paid-project quota of 25 requests per minute.
  - Gemini Flash-Lite passed 29/30 before HTTP 200 with `MALFORMED_RESPONSE` stopped that offering.
  - The evidence retains all 370 attempts and ten failures. Estimated token charges total USD 0.28469825.
  - `docs/evidence/gemini-saved-key-acceptance-2026-09-07.json` records local configuration and functional results.
  - `docs/evidence/gemini-vertex-capacity-2026-09-07-session-1.json` records the first capacity session.
  - Two automated follow-up sessions run at 12-hour intervals. Gemini Pro remains excluded pending quota or request-rate resolution.
  - The current evidence favors Vertex for repeated bursts. The support decision remains provisional.
  Capacity session 2 (2026-09-08 UTC):
  - The scheduled run began more than 12 hours after session 1, with 10 concurrent requests.
  - Vertex Pro and Flash each passed 70/70. Gemini Flash passed 70/70 and Flash-Lite passed 80/80.
  - Vertex Flash-Lite passed 29/30 before one HTTP 200 response lacked a finish reason and failed answer acceptance.
  - The runner stopped the remaining 50 Vertex Flash-Lite cases. The failure cause remains unknown.
  - The session retained 320 attempts, 319 accepted results, and one failure. No request was retried or replaced.
  - Estimated token charges total USD 0.227892 with the retained September 7 rates. Actual charges remain unverified.
  - Each Flash-Lite offering now has one failure among 110 attempts across both sessions.
  - `docs/evidence/gemini-vertex-capacity-2026-09-08-session-2.json` retains the separate results and cumulative counts.
  - Session 3 remains scheduled. The initial quota and output failures remain in the support decision.
  Capacity session 3 and aggregate (2026-09-08 UTC):
  - Session 3 started 24.388 hours after session 1 at concurrency 10.
  - It retained 250 attempts, 238 accepted results, and 12 failures. No request was retried or replaced.
  - Ten Vertex Pro audio requests reached the client read deadline. Their upstream outcomes remain unknown.
  - Vertex Flash-Lite had one timeout. Gemini Flash-Lite returned another malformed response at low reasoning.
  - Both Flash 3.8 offerings passed 210/210 across three complete direct matrices.
  - Vertex Pro passed 220/230. Gemini Pro retains 21/30 and its original quota blocker.
  - Gemini Flash-Lite passed 138/140. Vertex Flash-Lite passed 118/120. Both remain below 99 percent observed success.
  - The aggregate retains 940 attempts, 917 accepted results, and 23 failures across three finite burst sessions.
  - Returned token usage gives an estimated USD 0.69257860. Eleven timeout requests have unknown usage and charges.
  - `docs/evidence/gemini-vertex-capacity-2026-09-08-session-3.json` records the separate final session.
  - `docs/evidence/gemini-vertex-capacity-2026-09-08-summary.json` records aggregate results and the remaining gates.
  - The automation is paused after the two authorized follow-up sessions. Runtime and production configuration remain unchanged.
  Public proxy diagnostics (2026-09-08):
  - The first Flash 3.8 connection returned HTTP 422. Its upstream cause remains unproven.
  - A corrected recorder retained the required API revision and captured an intermittent background-operation rejection from Google.
  - Flash 3.8 text generation passed 9/10 at concurrency 10. Google returned HTTP 400 for the other creation.
  - All 15 connection and tenant checks passed. Ten separate concurrent connection saves also passed.
  - The capacity runner stopped before the remaining reasoning, schema, image, and audio cases.
  - The initial recorder omitted the API revision. Its results remain excluded from acceptance.
  - The separate model diagnostic passed 43/44. Gemini Flash-Lite returned another malformed response at low reasoning.
  - Vertex Pro audio passed 11/11. Vertex Flash-Lite passed 22/22. The earlier failures remain in the qualification evidence.
  - `docs/evidence/gemini-customer-proxy-diagnostics-2026-09-08-summary.json` records the results and instrumentation limits.
  - I255 records the verification error-classification work. The user approved the bounded F060 API-key change.
  Blocked:
  Resolve the Gemini Interactions background rejection or qualify the approved Vertex API-key route.
  Complete key acquisition and public proxy acceptance through a separate customer account without proxy-server access.
  Diagnose Vertex Pro audio timeouts and both Flash-Lite failure sets. Resolve the Gemini Pro request-rate decision and record actual costs.
  Complete the approved F060 API-key revision and its public proxy acceptance.
  Keep the support decision provisional until this evidence is available.
  Sources:
  - https://docs.cloud.google.com/vertex-ai/generative-ai/docs/start/api-keys
  - https://docs.cloud.google.com/docs/authentication/api-keys
  - https://docs.cloud.google.com/vertex-ai/generative-ai/docs/start/express-mode/vertex-ai-express-mode-api-reference
- [ ] [P008] (P1) Plan unified local inference and `computercat` GPU control.
  Goal:
  Make LLM Proxy the sole public inference API for cloud and local operations.
  Plan a forward-only migration that makes Qwen3.8-27B Q4_K_M, SAM 3.1
  still-image segmentation, and all current Dictator operations available
  through LLM Proxy. Keep model execution on `computercat`, load only the
  required GPU runtime, and stop an idle runtime. This planning issue does not
  authorize implementation.
  Requirements:
  - Use these confirmed architecture constraints:
    - Keep the public LLM Proxy service on the gateway host. A failure or
      restart on `computercat` must not stop cloud provider routes.
    - Make LLM Proxy own public authentication, tenant authorization, the
      provider catalog, request validation, asset ownership, public operation
      state, usage records, rate limits, and normalized errors.
    - Keep Dictator as a private speech runtime. Move its public capabilities
      behind LLM Proxy. Do not move its speech engines and artifact workers
      into the public LLM Proxy process.
    - Run one private node controller on `computercat`. Make it own GPU request
      admission, runtime selection, container lifecycle, readiness checks,
      draining, idle timers, and crash reconciliation.
    - Use Docker Compose and one small controller. Do not introduce Kubernetes
      for this single-node runtime.
    - Treat `computercat` as deployment placement, not as a public provider or
      model identity.
    - Use one exclusive GPU group. Do not promise simultaneous residency or
      low cold-start latency for different runtimes on one GPU. Record a
      second GPU as a capacity requirement if the service needs that promise.
    - Return an explicit local-offering unavailable error when the private
      node is unavailable. Do not send the request to a cloud model or another
      local model.
    - Replace the former Gemma proposal with Qwen3.8. Do not add Gemma to this
      plan.
    - Limit the first SAM 3.1 scope to still images. Do not add video tracking
      or segmentation sessions.
    - Complete one bounded Dictator cutover. Remove the direct public Dictator
      route and direct first-party callers after the cutover. Do not keep a
      compatibility route, dual writes, or an indefinite dual-read period.
  - Define a private control contract between LLM Proxy and the node controller:
    - Accept only declared runtime profile identifiers. Never accept an
      arbitrary image, command, path, port, mount, or environment value from a
      public request.
    - Authenticate and authorize the gateway-to-node connection. Keep the
      controller and all model endpoints off the public network.
    - Do not give the public LLM Proxy container direct access to the Docker
      socket. If the controller runs in a container, use a restricted socket
      boundary that exposes only the required lifecycle operations.
    - Return typed states for queued, starting, ready, busy, draining,
      stopped, failed, and unavailable work. Include a bounded wait estimate
      or retry time where the controller can calculate it.
    - Issue a GPU lease only after the selected runtime is ready. Release the
      lease after a synchronous request ends or an asynchronous operation
      reaches a terminal state.
    - Close admission before a runtime enters the draining state. Wait for its
      active leases and background operations to end. Do not stop a container
      that owns active work.
    - Stop the complete runtime container to unload a model. Verify that CUDA
      memory is released before another runtime starts. Do not use an in-process
      cache-clear call as the unload contract.
    - Start the idle timer only when the runtime has no active lease, queued
      request, or background operation. Permit an exact idle limit for each
      runtime profile.
    - Use a bounded queue and a documented fairness rule. Continuous Qwen
      traffic must not prevent admitted segmentation or speech work from
      running.
    - Reconcile a controller or container restart from declared state. Fail or
      resume public operations only according to the selected operation-state
      contract. Never infer success from an incomplete record.
  - Define immutable runtime profiles and artifact storage:
    - Pin each container image, model revision, quantization, tokenizer,
      processor, and checksum. Reject a profile whose required artifact is not
      present or does not match its checksum.
    - Download gated and large model artifacts during an explicit preparation
      step. Do not download model files on the first public request.
    - Keep model files and caches outside disposable containers. Mount them
      read-only where the runtime does not need to write.
    - Give each profile exact GPU, host-memory, temporary-storage, concurrency,
      startup, request, drain, and idle limits.
    - Record cold-start time, warm latency, peak GPU memory, peak host memory,
      and shutdown time for every qualified profile.
  - Qualify the Qwen text profile before it enters the public catalog:
    - Use canonical model ID `qwen3.8-27b-q4-k-m` for the exact Qwen3.8-27B
      Q4_K_M artifact. Pin its source revision and checksum.
    - Evaluate `llama.cpp` `llama-server` as the first GGUF runtime. Record a
      different runtime only if measured results or a required request feature
      rejects this choice.
    - Start with one inference slot, full supported CUDA offload, a 16K context
      limit, and text-only messages. Test 32K context before it is advertised.
    - Map the canonical messages contract, usage values, finish reasons,
      cancellation, timeouts, structured output, tools, and reasoning effort
      only after each item passes an exact runtime test. Reject a capability
      that the profile does not declare.
    - Keep private reasoning text out of public responses, usage records, and
      logs.
  - Qualify the SAM image profile before it enters the public catalog:
    - Select the official SAM 3.1 still-image processor and checkpoint after
      license, access, revision, and checksum review.
    - Accept the input image through the tenant-owned LLM Proxy asset system.
      Define exact text, box, positive-point, and negative-point prompt shapes.
      Define one coordinate system and reject mixed or out-of-range values.
    - Return ordered instances with an exact score, bounding box, and
      tenant-owned mask artifact. Decide whether the canonical mask format is
      PNG, run-length encoding, or one exact combination before implementation.
    - Use a public operation resource when queue and cold-start time can exceed
      the synchronous request budget. Define cancellation, expiry, retention,
      and asset-deletion behavior.
  - Qualify Dictator runtime profiles against the F042 public capability contract:
    - Reuse the F042 capability inventory, public resources, private adapter, and caller migration ownership.
    - Verify asset transfer, progress, cancellation, failures, and restart reconciliation through the selected runtime profile.
    - Keep a Dictator runtime resident while one of its accepted background
      jobs is active. Add an exact drain and activity signal before the node
      controller can stop it.
    - Decide whether one Dictator container profile can satisfy measured GPU
      limits. Split transcription, analysis, and synthesis into separate
      profiles when one process keeps incompatible models resident.
    - Use the transcription route decision owned by F042.
  - Coordinate each selected local capability through its existing public contract:
    - Add local operations and offerings to the normalized provider catalog.
      Keep runtime placement and private endpoint data out of its public
      projection.
    - Route Qwen through the canonical messages version selected by F020. Do
      not add a new local text endpoint or preserve `/v2` after `/v3` becomes
      current.
    - Define typed segmentation and retained speech resources, operation
      states, error codes, cancellation, limits, prices or internal-cost
      records, usage units, and retention rules.
    - Update the server, OpenAPI document, Go client, Python client, Node.js
      client, CLI, examples, and black-box fixtures in the same contract
      change. First-party applications must use an official LLM Proxy client.
    - Keep provider credentials, gated-model tokens, node credentials, and
      private runtime addresses on the server. Redact prompts, media content,
      reasoning text, tokens, and private runtime errors from logs.
    - F042 owns the Dictator API and caller migration. F026 owns the separate ElevenLabs provider migration.
  - Resolve these open decisions before implementation issues are approved:
    - Select the canonical provider identity for MPR Lab local offerings and
      the exact model and operation IDs. Do not use a deployment host name as
      the provider ID.
    - Select private HTTP or gRPC for the node control contract. Specify mutual
      authentication, authorization, timeouts, retry rules, and request IDs.
    - Select a host service or a restricted container for the node controller.
      Record its deployment owner and the owner of the `computercat` Compose
      project.
    - Set per-profile idle limits, queue limits, admission priorities, fairness
      rules, maximum cold-start waits, and maintenance behavior from measured
      data.
    - Reuse F022 operation storage and restart behavior. Specify the controller-owned runtime and lease state transitions.
    - Select the exact SAM prompt set, coordinate system, mask format, maximum
      image size, maximum instance count, and retention limits.
    - Select the Dictator runtime profile split and verify the F042 artifact transfer contract under GPU scheduling.
    - Decide whether local usage has a billable price, an internal cost only,
      or no price. Keep the decision explicit in catalog and usage contracts.
  - Use this implementation sequence after the architecture is approved:
    1. Qualify the hardware and each pinned runtime on `computercat`. Measure
       Qwen at 16K and 32K, SAM prompt and output cases, each Dictator profile,
       repeated runtime switches, and complete GPU-memory release.
    2. Approve public API ownership, catalog identities, asset ownership,
       operation state, private control, deployment, and security contracts.
       Update the planning records for F020, F022, and F042 where required.
    3. Build the node controller against fake runtime containers. Prove its
       state machine, GPU leases, bounded queue, fairness, draining, idle stop,
       failed startup, cancellation, and restart reconciliation.
    4. Prepare private Dictator profiles. Add exact readiness, activity, drain,
       and cancellation signals. Prove that an accepted background job prevents
       unload until it reaches a terminal state.
    5. Add the local provider adapter and Qwen offering to LLM Proxy. Exercise
       the public router and each official client against a fake node before a
       live `computercat` acceptance run.
    6. Add the SAM segmentation resource, image-asset validation, private
       adapter, mask artifacts, and asynchronous operation behavior.
    7. Verify F042 resources through the selected Dictator runtime profile. Reuse its public ownership contract.
    8. Deploy the private controller and runtime profiles on `computercat`.
       Remove public runtime ports and routes. Install only the credentials and
       model artifacts that each component requires.
    9. Verify the F042 caller migration receipt before activating a replacement Dictator runtime profile.
       Remove only obsolete runtime configuration introduced or replaced by this controller migration.
    10. Run production acceptance through Qwen, SAM, Dictator, and Qwen again.
        Confirm queue behavior, no active-work preemption, no GPU-memory growth,
        cancellation, restart recovery, idle unload, logs, metrics, and cloud
        route availability while `computercat` is unavailable.
  Deliverables:
  - Add an approved architecture decision that assigns public API, node
    control, GPU lifecycle, asset, operation, catalog, security, deployment,
    and observability ownership.
  - Add a measured runtime qualification report for every pinned profile and
    the repeated Qwen-to-SAM-to-Dictator-to-Qwen switch sequence.
  - Add exact public and private API schemas, state diagrams, timeout budgets,
    queue rules, idle policies, deployment topology, and threat boundaries.
  - Add a cross-repository migration table for LLM Proxy, Dictator, deployment
    configuration, official clients, and each first-party caller. Give each
    forward migration and deletion an ordered implementation issue.
  - Add an acceptance matrix for fake-runtime tests, live-node tests, failure
    injection, resource limits, security, observability, and production
    receipts.
  Validation:
  - Confirm each open decision has one approved answer and one owner. Confirm
    each implementation step has an ordered issue and explicit dependency.
  - Review the plan against the current LLM Proxy API, official clients,
    Dictator gRPC contract, Dictator callers, and deployment resources. Resolve
    all contract conflicts before the first implementation issue starts.
  - Confirm the acceptance matrix proves exact routing, tenant isolation,
    server-side secrets, bounded admission, fair scheduling, safe draining,
    complete unload, crash reconciliation, public error normalization, and no
    cloud fallback for unavailable local work.
  - Reference the F042 caller migration receipt. Record separate deletion evidence for runtime profiles replaced by the controller migration.
  Scope after gateway consolidation:
  - Keep this issue as planning for additional local models, GPU control, and runtime qualification.
  - F042 independently owns the public Dictator capability migration through the existing qualified runtime.
  - Qwen, SAM, and GPU residency work are not blanket prerequisites for F042 or cloud media operations.
  - Reuse F022 operation storage and F042 speech resource contracts instead of defining competing public lifecycles.
  - Require measured evidence before making a controller change a prerequisite for a retained Dictator capability.
- [ ] [P006] (P2) Define provider lifecycle, model onboarding, and hosted service SLA terms.
  Goal:
  Turn the proposed long-term provider support, model-addition timing, and
  hosted availability promises into measurable service commitments before they
  appear in public marketing copy.
  Requirements:
  - Define separate provider lifecycle, model-onboarding SLO, and hosted uptime
    SLA scopes, including eligibility, measurement windows, exclusions,
    deprecation notice, incident communication, and remedies where applicable.
  - Decide which commitments apply to the open-source integration contract,
    managed provider onboarding, and a hosted service. Do not collapse them into
    one ambiguous guarantee.
  - Identify the operational evidence, ownership, monitoring, support channel,
    and approval needed to publish each commitment.
  Deliverables:
  - An approved support-policy and SLA contract suitable for public-site copy,
    with implementation issues for any missing operational controls.
  Validation:
  - Legal, product, and service owners approve each published metric and the
    production evidence path can calculate it without manual interpretation.
- [ ] [P003] (P2) {I218} Re-audit and expand the SEO/use-case resource system from verified product contracts.
  Goal:
  Refresh LLM Proxy's search and resource strategy from the current repository
  contract so prospective users can discover concrete, supported ways to use
  the service without creating duplicate doorway pages or claiming roadmap work
  as shipped functionality.
  Requirements:
  - Produce a new repo-grounded SEO report before changing public copy. It must
    inventory current capabilities, limits, public routes, existing resource
    pages, claim evidence, unsupported claims, the final landing/`/app/`
    separation, and every current provider/model capability from the normalized
    generated catalog.
  - Audit and cover distinct user jobs including: self-service bring-your-own
    provider-key onboarding; multi-provider and model routing; provider/default
    model selection; `/v2` messages and direct REST integration; Go, Python,
    and CLI clients; text response formats and usage headers; dictation;
    supported OpenAI web search; generated-secret lifecycle; tenant/admin usage
    visibility without prompt or key exposure; native/compatible provider
    adapters; runtime configuration; and queue, rate-limit, timeout, and error
    handling. Merge or reject a page unless it has at least three independent
    distinctions such as audience, job, workflow, feature set, example,
    objection, FAQ, CTA, or internal-link path.
  - For every approved page, record audience, problem, search intent, primary
    and secondary keyword candidates, product evidence, allowed and forbidden
    claims, differentiating examples, internal-link path, and doorway-page
    risk. Do not claim search volume, rankings, pricing, benchmarks,
    testimonials, compliance, provider performance, or roadmap behavior before
    it is implemented.
  - Replace the generator's arbitrary page-count quota and fixed modified-date
    snapshot with an evidence-backed content manifest. Compute `lastmod` only
    from maintainable source/build data or omit it; never publish stale dates.
    Keep every model/provider assertion tied to the generated public catalog.
  - Enforce the complete indexing contract: canonical, sitemap, Open Graph,
    JSON-LD, and crawlable internal links use one final trailing-slash URL;
    root and the resource hub link to all public content; `/app/`, private
    API pages, token pages, redirects, and noindex pages stay out of the
    sitemap. Schema must match visible content, and article-like pages need
    visible maintainer attribution and a verifiable publication/modification
    policy.
  - Preserve or improve useful existing resources rather than regenerating
    generic copy. Each indexable page must have a concrete repository-derived
    command/configuration example, problem-specific FAQ, limitation section,
    meaningful CTA, and accessible/lazy-loaded presentation where applicable.
  Deliverables:
  - Update `docs/marketing/seo-resource-cluster-report.md` with the fresh repo
    analysis, use-case opportunity list, recommended generation order,
    rejected/merged ideas, claim audit, indexing audit, and explicit evaluation
    scores.
  - Replace the static SEO source/generator with a deterministic evidence-backed
    manifest, refreshed resource hub/pages, contextual related links, sitemap,
    robots, and landing-page discovery paths.
  - Add a release-verification checklist covering final URL responses,
    canonical/sitemap alignment, JSON-LD validity, internal-link crawlability,
    Google Search Console URL Inspection, and Rich Results Test where the
    visible schema qualifies.
  - Do not manufacture pages merely to reach a count, rely on sitemap-only
    discoverability, repeat a generic FAQ across a cluster, or retain stale
    provider/model and roadmap claims as marketing copy.
  Validation:
  - Make generation fail on missing evidence, duplicate or orphaned pages,
    unsupported claims, stale date metadata, incompatible canonical URLs,
    sitemap entries that are not public `200` pages, invalid JSON-LD, or a page
    that does not meet the documented specificity/doorway thresholds.
  - Add black-box static-site/browser coverage for the public root, hub,
    representative pages from every use-case family, `/app/` exclusion, and
    crawlable navigation from landing page to hub to resource page.
  - Require an evaluation result of at least 4/5 for repo grounding, use-case
    specificity, doorway safety, metadata, conversion clarity, duplicate-risk,
    site integration, and indexing readiness, and exactly 5/5 for factual
    integrity before publication.
  - Run the required baseline and final `timeout -k 350s -s SIGKILL 350s make ci`
    pair for the implementation, with the final run after the last code edit.

- [ ] [P015] (P1) Select the workflow and criteria for the six-week evaluation.
  Goal:
  Decide whether a second-provider text offer merits further work.
  Requirements:
  - Select one existing non-streaming text workflow and its owner.
  - Record required fields, exact routes, output criteria, and accepted telemetry limitations.
  - Approve comparison thresholds before measurement. Record time and budget decisions separately.
  - Keep implementation outside this Planning issue.
  Deliverables:
  - Use `.mprlab/commercialization-evaluation.md` as the evaluation charter.
  - Use `.mprlab/commercialization-baseline-2026-10-06.md` as the initial execution record.
  Validation:
  - Confirm workflow compatibility against the actual request contract.
  - Preserve unknown demand, price, and willingness to pay as open decisions.
  Progress: Charter, local baseline, and source evidence are recorded. The user selected synthetic structured extraction for week one.
  Customer workflow ownership and commercial thresholds remain open. No commercial gate passed.

- [ ] [P016] (P1) {P015} Compare direct integration, LLM Proxy, and LiteLLM.
  Goal:
  Measure the candidate offer against both alternatives before product changes.
  Requirements:
  - Execute specification LP-C01 after P015 decisions. Pin sources, fixtures, configurations, and the comparator artifact.
  - Compare setup effort, second-provider effort, local overhead, failure diagnosis, and usage coverage.
  - Preserve actual workflow fields. Report unsupported behavior and unknown measurements.
  - Use local fixtures, dummy keys, and isolated data. Keep paid provider calls outside this scope.
  Deliverables:
  - Add a comparison record with raw results, source hashes, safe output, and first failed assertions.
  Validation:
  - Apply the charter thresholds to all three alternatives.
  - Reject evidence if relevant source files change during execution.
  - Keep this issue limited to analysis and acceptance evidence.
  Progress: LP-C01-S1 recorded 24 observations across direct and proxy alternatives on two routes. Extraction assertions passed.
  Use `.mprlab/commercialization-benchmark-LP-C01-S1.md` for results and the retained harness.
  Missing usage and measured zero share retained token values. This limitation does not block the selected extraction workflow.
  LiteLLM has a documented comparison only. Setup effort, latency, live quality, and the full comparison remain open.

- [ ] [P017] (P1) {P016} Decide whether to continue the text offer.
  Goal:
  Record a stop, limited-continuation, or separately authorized pilot decision at week six.
  Requirements:
  - Apply the charter gates. Record commercial unknowns and support ownership.
  - Select at most one demonstrated engineering gap for a separate approval decision.
  - Assess token-measurement presence before proposing an MCP usage interface.
  - Reuse F021, P006, P012, and hosted issues for their existing scopes.
  Deliverables:
  - Add the decision, evidence, remaining blockers, and any proposed pilot scope to the execution record.
  Validation:
  - Confirm material advantage over both alternatives before recommending product investment.
  - Obtain explicit pilot time, budget, and external-operation authority before execution.
  - Keep implementation outside this Planning issue.

- [x] [P018] (P1) Decide the Gateway repair for missing active release authority.
  Goal:
  Establish the safe recovery scope before the combined LLM Proxy rollout.
  Initial evidence (2026-10-06):
  Combined source `5976c92e` passed acceptance CI and native release CI with 100.0 percent Go coverage.
  Native release preparation failed with `publication authority exists without a selected active release`.
  Gateway v5.0.10 had publication state without current, selected, seal, or active staging release authority.
  Its installed commands had no supported recovery path for this state.
  Requirements:
  - Preserve the existing lifecycle records and immutable release inputs.
  - Obtain separate authorization for the Gateway implementation repair.
  - Qualify the authoritative state conversion before application release retries.
  - Keep publication, deployment, and live acceptance separate from source acceptance.
  Decision:
  The user authorized the Gateway repair and the application rollout.
  Gateway v5.1.0 corrected the release authority state through the supported lifecycle.
  B306 changed the application validator to accept only `mprlab.version-decision/v3`.
  Gateway B643 and B644 corrected Pages health checks and the redirect policy.
  Resolution (2026-10-08):
  Gateway v5.1.1 is published and installed.
  `make release && make publish && make deploy` completed with status 0 under that runtime.
  The lifecycle used the sealed and published `v1.12.2` release again.
  Native CI passed all 14 gates with 100.0 percent Go statement coverage.
  The native command confirmed `v1.12.2` after verification.
  The website marker and running backend both identify `v1.12.2`.
  The public API and website health checks passed.
  All eight selected resource observations have generation 29 and status `verified`.
  The database copy and live database passed integrity and foreign-key checks.
  The execution record is `.mprlab/combined-release-2026-10-06.md`.
