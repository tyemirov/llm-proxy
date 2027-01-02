# Development and validation

Run commands from the repository root. Live-provider checks can incur provider charges.

## Local Automation

During development, run only the tests and checks that cover the change.
For example, use `make test-lifecycle-contract` and `make test-installed-fwd` for deployment manifest changes.
Use the [repository CI requirements](../.mprlab/POLICY.md#repository-ci-requirements) for all tasks, including issue closure and pull request preparation.

For an authorized deployment, `make deploy` lets `fwd` run `make ci` when it prepares a release.
Run `make ci` separately only when the user explicitly requests full CI.

For every pull request and every push to `master`, GitHub Actions runs only the Go unit suite and requires 100% coverage.
The [unit test workflow](../.github/workflows/unit-tests.yml) runs each pass of `make go-test` in its own job. The `100% unit coverage` job then combines the profiles and gives the result.
The browser, Python, client protocol, Pages artifact, management authentication, and provider harness checks run in `make ci`.
The unit suite runs without an installed `fwd` runtime or operator credentials.
Go coverage uses nine passes across every package: funds, payments, media, runtime, two other hosted groups, and three remaining groups.
Each pass retains the existing ten-minute Go test limit. The coverage gate combines all profiles and the executable probes.
The protocol acceptance gate exercises the pinned OpenCode executable against a local gateway for Chat Completions and Responses. The test uses an offline npm cache and captures startup logs on failure.
Run the iOS and Android SDK conformance targets locally. GitHub Actions does not run them.
The first stage of `make ci` runs `make test-installed-fwd`. It checks the Make targets and runs
`fwd app-plan-release` with the tracked manifest, synthetic inputs, and local Git transport.
If the selected `fwd` executable is missing, CI stops before the next stage.
Playwright global setup builds the capability binary before browser test workers start.
The build does not use the 30-second test hook limit.
Global teardown removes the temporary binary after the browser tests.
Browser tests capture screenshots only when a test fails.
Successful tests must not save screenshots. Do not commit generated browser screenshots.
Frontend tests use `test-results/frontend/`. Authentication tests use `test-results/blackbox/`.
These ignored directories preserve failure screenshots and traces from both CI stages.
Playwright clears each output directory before the next run of that suite.

| Command | Purpose |
|---------|---------|
| `make frontend-dependencies` | Install the pinned npm graph and Chromium into ignored project-local state. Focused frontend validation, `make lint`, `make test`, and `make ci` invoke this target automatically. |
| `make check-brand-icons` | Validate local SVG assets and all provider and family mappings. See [Provider and model icons](provider-model-icons.md). |
| `make test-brand-icons` | Run browser and build checks for management and public catalog icons. |
| `make test-installed-fwd` | Check command delegation and validate the manifest with the installed `fwd` planner. |
| `make test-coverage-contract` | Verify all Go test groups, merged coverage counts, and executable probe inputs. |
| `make test-client-protocols` | Run the OpenAI SDK and OpenCode protocol acceptance tests against local gateway fixtures. |
| `make test-sdk-conformance` | Run the installed Go, Python, and Node.js clients against the shared fixture suite. |
| `make test-sdk-conformance-ios` | Run the installed Swift package in an iOS simulator. |
| `make test-sdk-conformance-android` | Run the installed Kotlin AAR in an Android emulator. |
| `make generate-sdk-contract` | Refresh the generated Go and Swift source bundles and the Python package's contract profile. |
| `make python-sdk-artifacts` | Generate Python bindings and build the SDK wheel and source distribution. |
| `make node-sdk-artifacts` | Generate Node.js bindings and declarations and build the SDK tarball. |
| `make test-structured-poll-wire` | Verify that the Go client retains `Retry-After` when a local HTTP server sends a truncated status response. |
| `make up` | Require the ignored private `configs/.env.local`, then build and run the complete local browser orchestration: ghttp static UI and same-origin TAuth routes on `https://localhost:4179`, plus the API on `https://localhost:8080`. It waits for Compose startup before verifying the static/config/auth/API boundaries and reporting ready. |
| `make down` | Stop the exact local Compose project started by `make up`, including orphaned services and its project network, while retaining the named local TAuth and management data volumes. |
| `make test` | Run Go coverage, client protocol, Python, frontend, Pages artifact, management authentication, and provider harness checks. |
| `make go-test` | Run every Go unit pass and require 100% statement coverage. GitHub Actions runs the same passes in parallel. |
| `make go-test-pass` | Run one Go unit pass and save its coverage profile in `coverage-profiles/`. Set `GO_TEST_PASS`. Run `./scripts/check_coverage.sh list` for the names. |
| `make go-test-coverage` | Combine the saved profiles of all passes with the executable probes and require 100% coverage. |
| `make ci` | Run full CI during deployment or on explicit user request. Check the installed `fwd` runtime, run all portable gates, and require 100% Go statement coverage. Report each gate and the final `CI PASSED` receipt. |
| `make test-dictator` | Run speech protocol acceptance with local providers and the official client. |
| `make test-dictator-live` | Run all six speech capabilities against the selected live service. See [Dictator live acceptance](dictator-live-acceptance.md). |
| `make test-dictator-pocket-live` | Create one Pocket TTS recording in each language with the selected live service. |
| `make generate-dictator-bindings` | Generate `internal/dictatorspeech` from the pinned schemas in `proto/`. |
| `make check-dictator-bindings` | Compare `internal/dictatorspeech` with the pinned schemas. `make go-lint` includes this check. |
| `make test-live-provider-harness` | Save a temporary managed OpenAI connection and route one request through a loopback provider. |
| `make test-live-providers` | Start a disposable managed tenant, verify every available provider key through the canonical management operation, and run that provider's live text smoke only after verification succeeds; use `LIVE_ENV_FILE=/path/to/env` to load key values. |
| `make test-live-provider-media` | Verify the selected provider keys, then send paid image requests through configured image input routes. |
| `make test-live-gemini` | Run direct acceptance for the selected Developer API offerings, then run registered Gemini routes through `make test-live-providers`. |
| `make test-live-minimax-m3` | Qualify MiniMax M3 text and image input through a disposable catalog with M3 enabled. Requires `MINIMAX_API_KEY`. |
| `make test-live-provider-candidate` | Qualify one disabled model through a copied catalog. Set `LIVE_CANDIDATE_MODEL=provider/model` and `LIVE_ENV_FILE`. |
| `make test-live-provider-candidate-media` | Qualify image input for one disabled model through a copied catalog. Set `LIVE_CANDIDATE_MODEL=provider/model` and `LIVE_ENV_FILE`. |
| `make test-live-local-providers` | Build an isolated local Compose project, verify selected provider keys, and send paid `POST /v2` requests through its Dockerized API. |
| `make test-live-local-gemini` | Run every registered Gemini model and reasoning level through the isolated local Compose API. |
| `make live-test` | Run eleven paid production cases through the Default tenant. Includes five echo cases, four large completion cases, and two Jev TypeScript SDK cases. |
| `make test-production-live-contract` | Examine the production live command and Jev SDK consumer against controlled local HTTP responses. |
| `make release` | Run `fwd release` to prepare the selected release. |
| `make publish` | Run `fwd publish` to prepare and publish the selected release. |
| `make deploy` | Run `fwd deploy` to complete the [production lifecycle](deployment.md#production-lifecycle) and verify the declared resources. |

Local CI runs Python client checks at the same time as Go integration and admission race checks.
Each check uses separate temporary state.
CI waits for all three checks before browser gates or removal of temporary files.
A failed check prevents a success receipt.

Live provider smoke tests are intentionally not part of `make ci`; they call
paid upstream APIs and depend on local or CI secret availability. The dynamic
target clears catalog provider fields before it loads `LIVE_ENV_FILE`. The
file is the only provider-value source when it is set. The target discovers
these provider keys after loading the file. It verifies
each key against the provider's configured default model, or the exact model
override below, before making that provider's smoke request. By default, the
subsequent smoke omits `model` and proves that the newly saved managed provider
default is operational; an override is included in both verification and smoke.
Set `LLM_PROXY_LIVE_ALL_MODELS=true` to discover every text model for each
selected provider. The harness uses the validated public catalog and runs one
verification and one explicit-model smoke request for each model.

The local Compose live test uses the current `docker-compose.local.yml` file.
It builds the API image from the current checkout. Each project name starts
with `llm-proxy-live-test-` and has a unique random suffix. The suffix prevents
reuse of resources from an earlier run. The test uses allocated loopback ports
and temporary management and TAuth volumes. The command verifies all local
readiness boundaries before it saves a provider
connection. Each text smoke uses canonical `POST /v2` through
the allocated API origin. The harness does not start a host proxy process for
this mode. Cleanup removes the test containers, network, volumes, and temporary
site files after success or failure. The command stops if `make up` is active.

Run selected providers through the isolated local Compose API:

```shell
LLM_PROXY_LIVE_PROVIDERS=openai,gemini \
  make test-live-local-providers LIVE_ENV_FILE=/path/to/provider.env
```

Run every registered Gemini text model and reasoning level through local
Compose:

```shell
make test-live-local-gemini LIVE_ENV_FILE=/path/to/provider.env
```

By default, the Gemini wrapper tests the first two enabled Developer API text offerings in catalog order that support polling and explicit reasoning levels.
It sends one request with the level omitted and one for each declared level.
For background interactions, it checks active retrieval, completion, cancellation and deletion.
See [qualified Gemini models](gemini-qualified-models.md) for prior acceptance evidence.
Set `LLM_PROXY_LIVE_GEMINI_CANDIDATES=false` when a run requires only the registered proxy routes.

Select one exact model for independent acceptance:

```shell
LLM_PROXY_LIVE_GEMINI_MODEL=gemini-3.1-pro-preview \
  make test-live-gemini-candidate LIVE_ENV_FILE=configs/.env
```

Use the exact ID from the `gemini` provider. An explicit selection can test a disabled offering, a synchronous text model or a transcription route. The harness reads the native ID, operation, effort values and output limit from the catalog.
Gemini 3.1 Pro Preview passed all four effort cases and the [background lifecycle checks](gemini-current-models.md#gemini-31-pro-preview) on December 14, 2026.
Google documents the [preview model](https://ai.google.dev/gemini-api/docs/models/gemini-3.1-pro-preview),
[thinking levels](https://ai.google.dev/gemini-api/docs/thinking), and
[background lifecycle](https://ai.google.dev/gemini-api/docs/background-execution).

`make ci` runs all declared gates through one runner.
The admission race tests and full Go tests run concurrently.
The runner requires both results before it continues to the remaining gates.
Each invocation writes a new coverage artifact and verifies it after the final test gate.
An incomplete run returns a nonzero status and identifies the active stage.
An earlier coverage artifact cannot satisfy the completion check.

### Local provider credentials

Use the existing ignored provider inputs for paid qualification. The deployed proxy loads provider keys from each account's saved connections.

| Provider | Saved local input | Use |
| --- | --- | --- |
| Moonshot and Kimi | LLM Proxy `configs/.env`, `MOONSHOT_API_KEY` | Use the Moonshot provider with this canonical name. |
| Gemini Developer API | LLM Proxy `configs/.env`, `GEMINI_API_KEY` | Use for the Gemini Developer API. |
| Vertex and Vertex Project | LLM Proxy `configs/.env`, `VERTEX_API_KEY` | The existing key was verified against the billed project `llm-proxy-499919` at `https://aiplatform.googleapis.com/v1/projects/llm-proxy-499919/locations/global`. |
| ElevenLabs | MediaOps `configs/.env.mediaops`, `ELEVENLABS_API_KEY` | Use the existing key and a premade voice from the account's voice list. See the [ElevenLabs resource guide](elevenlabs-account-resources.md). |
| MiniMax | LLM Proxy `configs/.env`, `MINIMAX_API_KEY` | The local input is missing. Use a pay-as-you-go key from the [MiniMax API Keys console](https://platform.minimax.io/console/keys). |

The November 28 cleanup renamed the old Kimi entry to `MOONSHOT_API_KEY` and removed the identical `AI_STUDIO_API_KEY` alias for `GEMINI_API_KEY`. The MediaOps Vertex key is bound to a separate Cloud project. OpenAI and xAI currently have their own entries in both applications' runtime inputs because both applications consume them.

Run an exact Kimi request from the saved input.

```shell
LLM_PROXY_LIVE_PROVIDERS=moonshot LLM_PROXY_LIVE_MOONSHOT_MODEL=kimi-k3 \
  make test-live-providers LIVE_ENV_FILE=configs/.env
```

Run Argon against the existing billed project. Pass the saved Vertex key to the test process as `VERTEX_PROJECT_API_KEY` and provide the [acceptance WAV](vertex-gemini.md#repeat-acceptance).

```shell
LLM_PROXY_LIVE_VERTEX_PROJECT=true \
LLM_PROXY_LIVE_VERTEX_PROJECT_MODEL=gemini-4-argon \
LLM_PROXY_LIVE_VERTEX_AUDIO=/absolute/path/acceptance.wav \
VERTEX_PROJECT_BASE_URL=https://aiplatform.googleapis.com/v1/projects/llm-proxy-499919/locations/global \
  uv run --env-file configs/.env -- sh -c \
  'VERTEX_PROJECT_API_KEY="$VERTEX_API_KEY" GOFLAGS=-v make test-gemini-current'
```

| Provider | Key variable | Model override |
|----------|--------------|----------------|
| OpenAI | `OPENAI_API_KEY` | `LLM_PROXY_LIVE_OPENAI_MODEL` |
| Baidu Qianfan | `BAIDU_API_KEY` | `LLM_PROXY_LIVE_BAIDU_MODEL` |
| Meta Muse Spark | `MUSE_API_KEY` | `LLM_PROXY_LIVE_META_MODEL` |
| DeepSeek | `DEEPSEEK_API_KEY` | `LLM_PROXY_LIVE_DEEPSEEK_MODEL` |
| Alibaba Cloud/Qwen | `DASHSCOPE_API_KEY` | `LLM_PROXY_LIVE_DASHSCOPE_MODEL` |
| Moonshot/Kimi | `MOONSHOT_API_KEY` | `LLM_PROXY_LIVE_MOONSHOT_MODEL` |
| MiniMax | `MINIMAX_API_KEY` | `LLM_PROXY_LIVE_MINIMAX_MODEL` |
| SiliconFlow | `SILICONFLOW_API_KEY` | `LLM_PROXY_LIVE_SILICONFLOW_MODEL` |
| Z.AI | `ZAI_API_KEY` | `LLM_PROXY_LIVE_ZAI_MODEL` |
| Gemini | `GEMINI_API_KEY` | `LLM_PROXY_LIVE_GEMINI_MODEL` |
| Anthropic/Claude | `ANTHROPIC_API_KEY` | `LLM_PROXY_LIVE_ANTHROPIC_MODEL` |
| xAI/Grok | `XAI_API_KEY` | `LLM_PROXY_LIVE_XAI_MODEL` |

Run every provider with an available key:

```shell
make test-live-providers LIVE_ENV_FILE=configs/.env
```

Run only selected providers. When `LLM_PROXY_LIVE_PROVIDERS` is set, every
listed provider must have its key:

```shell
LLM_PROXY_LIVE_PROVIDERS=openai,gemini \
  make test-live-providers LIVE_ENV_FILE=configs/.env
```

Run the paid OpenAI response storage checks with the test credential. The
checks use a disposable tenant and synthetic text to verify inherited storage,
request and connection overrides, background polling, and synthesis.

```shell
LLM_PROXY_LIVE_OPENAI_MODEL=gpt-6-luna \
  uv run --no-project --env-file configs/.env -- make test-live-openai-response-storage
```

Set `LLM_PROXY_LIVE_OPENAI_MODEL` to an enabled Responses model that accepts `none` for the storage checks. The [Astra checks](astra.md) require a model that accepts `low`, structured output, caller tools and web search.

Run the complete current Qwen model matrix through the saved Singapore
workspace URL:

```shell
LLM_PROXY_LIVE_PROVIDERS=dashscope \
  LLM_PROXY_LIVE_ALL_MODELS=true \
  make test-live-providers LIVE_ENV_FILE=configs/.env
```

Run the complete MiniMax M2 model matrix:

```shell
LLM_PROXY_LIVE_PROVIDERS=minimax \
  LLM_PROXY_LIVE_ALL_MODELS=true \
  make test-live-providers LIVE_ENV_FILE=configs/.env
```

The live harness parses `LIVE_ENV_FILE` as dotenv data without executing it as
shell code. A paid run creates a disposable management database, encryption
key, signed local session, tenant, and API key under its private temporary
directory. It submits each candidate once to
`PUT /api/management/tenants/:tenant_id/provider-connections/:provider`, requires the
safe `200` tenant-profile result, and only then sends that provider's smoke
request. Candidate payloads, session material, provider responses, and proxy
responses are never printed, and the temporary state is removed at exit.

The paid image matrix uses OpenAI, Anthropic, Gemini, Moonshot, and xAI by
default. It requires all five provider keys. Set `LLM_PROXY_LIVE_PROVIDERS` to
run a selected subset. The harness selects each image model from the validated
public provider catalog. It uses the catalog default when that model supports
image input. Otherwise, it requires one exact image model for that provider.
The key verification uses the selected image model.

Set `LLM_PROXY_LIVE_ALL_MODELS=true` with media mode to verify and call every
image route for each selected provider. This command runs the complete current
Moonshot image matrix:

```shell
LLM_PROXY_LIVE_PROVIDERS=moonshot \
  LLM_PROXY_LIVE_ALL_MODELS=true \
  make test-live-provider-media LIVE_ENV_FILE=configs/.env
```

Each image case creates the same deterministic 256 by 256 red PNG. The request
sends canonical padded base64 data through `POST /v2`.
The case requires HTTP `200`, an exact `RED` response, and a valid proxy request
identifier. The harness does not print the image, response body, or credentials.

Run the complete paid image matrix:

```shell
make test-live-provider-media LIVE_ENV_FILE=configs/.env
```

Run a selected paid image subset:

```shell
LLM_PROXY_LIVE_PROVIDERS=openai,gemini \
  make test-live-provider-media LIVE_ENV_FILE=configs/.env
```

The non-paid `--preflight` mode creates an isolated managed user, tenant, and
API key. It saves a generated OpenAI key through the management API. It then
reloads the encrypted provider connection and routes one prompt through a loopback
Responses server. The server checks the native verification model and the native inference model separately. The `--write-config` mode writes the managed-only service
configuration without building or starting the proxy. Inspect that config with
`./scripts/test_live_providers.sh --write-config
/tmp/llm-proxy-live.yml`. Unless `LLM_PROXY_LIVE_PORT` explicitly selects a
port, each harness run allocates a fresh loopback port. Cleanup removes only the
temporary proxy and provider children that it starts.
The preflight divides the OpenAI capacity allocation between its native origin and the loopback origin.
This division preserves the total origin allocation and the global capacity budget.
The production configuration does not change.

### Production Default-tenant live test

`make live-test` is a separate paid production check. It calls only
`https://llm-proxy-api.mprlab.com` and requires exactly one local credential:
`LLM_PROXY_API_KEY`, the Default tenant's API key. It neither
loads a dotenv file nor reads, accepts, or sends a local upstream-provider key.
The saved provider credentials and per-provider default models remain entirely
on the production tenant.

Before any paid provider call, the command checks Node.js, the installed
TypeScript SDK, the synthetic image fixture, and the request budget. It then
verifies the Default tenant through authenticated `GET /v2/identity`.
A missing prerequisite, rejected API key, unreachable service, or tenant
mismatch stops the command before the provider matrix starts.

The command then sends canonical `POST /v2` requests with an explicit provider.
Its echo cases omit `model`, so they exercise each saved Default-tenant provider
model. It runs echo markers for OpenAI, Anthropic, Meta, Gemini, and Moonshot.
It sends the same deterministic request larger than 16 KiB through OpenAI,
Anthropic, Meta, and Gemini. Before the paid cases, the command uses authenticated
`GET /v1/models?operation=text` to select the newest tenant-visible Gemini
Interactions route with polling and enough output capacity for the long case.

The long request requires normalized output for every portfolio record before its
final marker and uses a 900-second request budget. OpenAI and Gemini keep
the blocking caller request open while their resource adapters own background
polling. Anthropic and Meta use their canonical
synchronous completion paths, including shared output-continuation work when
needed. The test client never polls a provider or llm-proxy itself.

Each case verifies HTTP `200`, the echoed request budget, a validated proxy
request ID, and a completion marker. Its result line prints that request ID for
log correlation without printing the response body or API key. A
transport failure with no response prints no request ID.

Each Jev case uses authenticated `GET /v1/models?operation=typed_decision` to select the most recently created TypeSafe model. The higher bare ID breaks a tie.
It then calls `POST /v1/systemone` once through the official TypeScript SDK
`0.7.0` with automatic retries disabled.
The text case checks typed Choice, Score, and Noul answers.
The image case sends a synthetic 512 × 512 PNG and checks the Box coordinates
within a tolerance of 0.1 on the normalized axes.
Each case checks model identity, usage, the proxy request ID, and the TypeSafe
request ID. Unknown token counts remain `null`.
Diagnostics exclude credentials and response bodies.

The Default tenant must have a saved TypeSafe connection.
The command attempts all eleven cases and returns nonzero if any case fails.

Set `LLM_PROXY_API_KEY` to the Default tenant's API key and set its exact tenant
identifier before you invoke the target. `make live-test` reads no other
tenant-credential variable:

```shell
export LLM_PROXY_API_KEY='...'
export LLM_PROXY_EXPECTED_TENANT_ID='managed-...'
make live-test
```

The target first calls authenticated `GET /v2/identity`. The server returns
the tenant identifier that it resolved from the API key. The target
compares that value to `LLM_PROXY_EXPECTED_TENANT_ID`. It stops before any paid
provider request if authentication fails or the tenant does not match. It does
not store the API key in a temporary file.

This target is intentionally outside `make ci`: it has a real production cost
and is expected to fail honestly for a disabled, rate-limited, or failing
provider.


## Implementation Plans

Current scoped implementation plans are tracked under `docs/implementation/`.

## MPR Integration Verification

For Marco Polo Research Lab integration workflows, use the Codex
`mpr-integration` skill when a change needs contract/profile/task-based
black-box verification against an MPR app or fixture. Keep app-specific
hostnames, cookie names, ports, OAuth callbacks, and environment literals in
the selected integration profile or deployment docs, not in this guide.
