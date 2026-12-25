SHELL := /bin/bash

GO ?= go
GOFMT ?= gofmt
NPM ?= npm
UV ?= uv
PLAYWRIGHT_INSTALL_FLAGS ?= --with-deps
BIN_DIR ?= bin
BINARY_NAME ?= llm-proxy
PYTHON_PROJECT_DIR ?= python
PLAYWRIGHT_BROWSERS_PATH := $(CURDIR)/node_modules/.cache/ms-playwright
NODE_DEPENDENCY_STAMP := $(CURDIR)/node_modules/.llm-proxy-node-dependencies
FRONTEND_DEPENDENCY_STAMP := $(PLAYWRIGHT_BROWSERS_PATH)/.llm-proxy-frontend-dependencies

export PLAYWRIGHT_BROWSERS_PATH

GO_SOURCES := $(shell find . -name '*.go' -not -path './vendor/*' -not -path './_scratch/*')

.PHONY: fmt check-format lint go-lint python-lint frontend-dependencies frontend-lint test go-test python-test python-package-install-test frontend-test test-frontend-dependency-contract test-openapi-pages-artifact test-management-auth-blackbox test-live-provider-harness test-live-providers test-live-provider-media test-live-gemini test-live-local-providers test-live-local-gemini live-test build clean ci up down

fmt:
	$(GOFMT) -w $(GO_SOURCES)

.PHONY: go-dependencies
go-dependencies:
	$(GO) mod tidy

check-format:
	@formatted="$$($(GOFMT) -l $(GO_SOURCES))"; \
	if [ -n "$$formatted" ]; then \
		echo "Go files require formatting:"; \
		echo "$$formatted"; \
		exit 1; \
	fi

lint: go-lint python-lint frontend-lint

go-lint: check-dictator-bindings
	$(GO) vet ./...
	$(GO) run honnef.co/go/tools/cmd/staticcheck@latest ./...
	$(GO) run github.com/gordonklaus/ineffassign@latest ./...

python-lint: prepare-sdk-python
	cd $(PYTHON_PROJECT_DIR) && $(UV) run --group dev mypy --strict llm_proxy_client ../scripts/snapshot_managed_database.py ../scripts/render_nonpayment_config.py

.PHONY: node-dependencies
node-dependencies: $(NODE_DEPENDENCY_STAMP)

$(NODE_DEPENDENCY_STAMP): package.json package-lock.json
	$(NPM) ci
	@touch "$@"

frontend-dependencies: $(FRONTEND_DEPENDENCY_STAMP)

$(FRONTEND_DEPENDENCY_STAMP): $(NODE_DEPENDENCY_STAMP)
	./node_modules/.bin/playwright install $(PLAYWRIGHT_INSTALL_FLAGS) chromium
	@touch "$@"

frontend-lint: frontend-dependencies check-brand-icons
	$(NPM) run frontend:lint

.PHONY: check-brand-icons test-brand-icons
check-brand-icons: frontend-dependencies
	node scripts/validate_brand_icons.mjs

test-brand-icons: frontend-dependencies
	$(MAKE) frontend-test FRONTEND_TEST_ARGS='--grep "brand icons"'

test: go-test test-client-protocols python-test frontend-test test-openapi-pages-artifact test-management-auth-blackbox test-live-provider-harness

go-test: node-dependencies
	@GO="$(GO)" ./scripts/check_coverage.sh

# GitHub Actions runs each pass in its own job and then checks the merged coverage.
GO_COVERAGE_PROFILES ?= $(CURDIR)/coverage-profiles
.PHONY: go-test-pass go-test-coverage
go-test-pass: node-dependencies
	@GO="$(GO)" ./scripts/check_coverage.sh pass "$(GO_TEST_PASS)" "$(GO_COVERAGE_PROFILES)"

go-test-coverage:
	@GO="$(GO)" ./scripts/check_coverage.sh verify "$(GO_COVERAGE_PROFILES)"

# Run one public-contract test group without the full coverage qualification lane.
TEST_PATTERN ?= ^Test
TEST_SKIP ?= ^$$
.PHONY: test-go-focused
test-go-focused: frontend-dependencies
	$(GO) test ./... -run '$(TEST_PATTERN)' -skip '$(TEST_SKIP)' -count=1 $(GO_TEST_ARGS)

.PHONY: test-structured-poll-wire
test-structured-poll-wire:
	$(GO) test -tags=structured_poll_wire ./pkg/llmproxyclient -run '^TestStructuredRequestRetryAfterTruncatedHTTPBody$$' -count=1

.PHONY: test-hosted-admission-errors
test-hosted-admission-errors:
	$(GO) test ./internal/proxy -run='^TestHostedJournalAdmissionEntropyFailuresPreserveUnreservedFunds$$' -count=100 -race

python-test: prepare-sdk-python node-dependencies
	cd $(PYTHON_PROJECT_DIR) && $(UV) run --group dev pytest
	$(MAKE) python-package-install-test

python-package-install-test:
	UV="$(UV)" $(UV) run --no-project --with 'pytest>=8.4.0' python -m pytest tests/python_package_contract_test.py

PYTHON_SDK_ARTIFACT_DIR ?= $(CURDIR)/python/dist
.PHONY: python-sdk-artifacts
python-sdk-artifacts:
	$(UV) build --project $(PYTHON_PROJECT_DIR) --out-dir "$(PYTHON_SDK_ARTIFACT_DIR)"

frontend-test: frontend-dependencies
	$(NPM) run frontend:test $(if $(FRONTEND_TEST_ARGS),-- $(FRONTEND_TEST_ARGS))

test-frontend-dependency-contract:
	$(GO) test ./tests -run '^TestOperationalFrontendValidationPreparesPinnedDependencies$$' -count=1

.PHONY: test-lifecycle-contract
test-lifecycle-contract:
	$(GO) test ./tests -run '^TestOperationalRepositoryOwnsVersionlessLifecycle$$' -count=1

test-openapi-pages-artifact:
	@./scripts/test-openapi-pages-artifact.sh

.PHONY: test-openapi-contract
test-openapi-contract:
	$(GO) test ./internal/proxy -run '^Test(OpenAPIContract|HostedPaymentsRuntime|HostedPaymentsInbox)' -count=1

.PHONY: generate-sdk-contract check-sdk-contract test-sdk-contract-generator test-sdk-fixtures
generate-sdk-contract: node-dependencies
	node scripts/sync_sdk_bindings.mjs

check-sdk-contract: node-dependencies
	node scripts/sync_sdk_bindings.mjs --check

test-sdk-contract-generator: node-dependencies prepare-sdk-python
	node --test scripts/generate_sdk_contract.test.mjs scripts/generate_typed_sdk.test.mjs

test-sdk-fixtures: node-dependencies
	node --test tests/sdk-conformance/harness.test.mjs
	$(GO) test ./tests/sdk-conformance -count=1

.PHONY: prepare-sdk-python prepare-sdk-node node-sdk-artifacts test-node-sdk node-sdk-lint test-node-sdk-package
prepare-sdk-python:
	$(UV) run --no-project --python '>=3.11' python $(PYTHON_PROJECT_DIR)/sdk_build.py

prepare-sdk-node: node-dependencies
	$(NPM) --prefix node run --silent build

NODE_SDK_ARTIFACT_DIR ?= $(CURDIR)/node/dist
node-sdk-artifacts: node-dependencies
	mkdir -p "$(NODE_SDK_ARTIFACT_DIR)"
	$(NPM) pack ./node --pack-destination "$(NODE_SDK_ARTIFACT_DIR)"

test-node-sdk: prepare-sdk-node
	node --test node/client.test.mjs

node-sdk-lint: prepare-sdk-node
	node node/generate-declarations.mjs --check
	./node_modules/.bin/tsc --allowJs --checkJs --strict --noEmit --module NodeNext --moduleResolution NodeNext --target ES2023 --skipLibCheck --types node node/index.js

test-node-sdk-package: prepare-sdk-node
	node node/test-package.mjs

.PHONY: test-go-sdk-package test-python-sdk-package test-sdk-conformance-server test-sdk-conformance test-sdk-conformance-ios test-sdk-conformance-android
test-go-sdk-package: node-dependencies
	node tests/sdk-conformance/test-go-package.mjs

test-python-sdk-package: prepare-sdk-python node-dependencies
	cd $(PYTHON_PROJECT_DIR) && $(UV) run --group dev pytest -q tests/test_application_sdk.py tests/test_sdk_recovery_inflight.py -k 'built_package_runs_shared_conformance or optional_plugin or recovery_interrupts_inflight'

test-sdk-conformance-server:
	$(MAKE) frontend-dependencies check-sdk-contract test-sdk-contract-generator test-sdk-fixtures test-go-sdk-package test-node-sdk node-sdk-lint test-node-sdk-package
	$(GO) test ./pkg/llmproxysdk ./pkg/llmproxyapp -count=1

test-sdk-conformance: test-sdk-conformance-server test-python-sdk-package

test-sdk-conformance-ios: node-dependencies
	node sdk/swift/test-conformance.mjs --ios

test-sdk-conformance-android: node-dependencies
	python3 sdk/android/run_conformance.py

test-management-auth-blackbox: frontend-dependencies prepare-shared-ui
	$(NPM) run frontend:test:blackbox $(if $(BLACKBOX_TEST_ARGS),-- $(BLACKBOX_TEST_ARGS))

.PHONY: test-management-persistence
test-management-persistence: frontend-dependencies
	$(GO) test ./internal/proxy -run '^TestManagement(ConnectionPersistsUpdatedCredential|DatabasePersistenceAndOpenFailures|StartupRejectsInvalidPersistedRoutingDefaults)$$' -count=1

.PHONY: test-persistence-boundary
test-persistence-boundary:
	$(GO) test ./tests -run '^TestPersistenceBoundaryOwnsDatabaseMechanisms$$' -count=1

.PHONY: test-account-connections
test-account-connections:
	$(GO) test ./internal/proxy -run '^TestAccountConnection' -count=1

.PHONY: test-hosted-access
test-hosted-access:
	$(GO) test ./internal/proxy -run '$(if $(HOSTED_TEST_PATTERN),$(HOSTED_TEST_PATTERN),^TestHosted)' -count=1 $(HOSTED_TEST_ARGS)

.PHONY: test-hosted-billing
test-hosted-billing:
	$(GO) test ./internal/proxy ./cmd/cli -run '^TestHostedFunds' -count=1
	$(GO) test ./internal/proxy ./cmd/cli -run '^TestHostedPayments' -count=1
	$(GO) test ./internal/proxy ./cmd/cli -run '^Test(Hosted|CatalogRating|CatalogService|CatalogPrice|ProviderCatalogExactAmounts|ProviderCatalogRejectsInvalidMonetaryAmounts|RootCommandRunsConfiguredProxyFromConfigFile)' -skip '^TestHosted(Funds|Payments)' -count=1
	$(MAKE) test-hosted-clients
	$(MAKE) test-managed-database-snapshot
	$(MAKE) test-management-auth-blackbox BLACKBOX_TEST_ARGS='tests/blackbox/hosted-access.spec.js tests/blackbox/hosted-payments.spec.js tests/blackbox/hosted-service.spec.js'

.PHONY: test-hosted-rating
.PHONY: test-hosted-runtime
test-hosted-runtime:
	$(GO) test ./internal/proxy ./cmd/cli -run '^TestHostedRuntime' -count=1

.PHONY: test-hosted-signals
test-hosted-signals:
	$(GO) test ./internal/proxy ./cmd/cli -run '^TestHostedSignals' -count=1

HOSTED_SIGNALS_CONFIG ?= config.yml
export HOSTED_SIGNALS_CONFIG
.PHONY: hosted-financial-signals
hosted-financial-signals:
	$(GO) run ./cmd/cli hosted-financial-signals --config "$$HOSTED_SIGNALS_CONFIG"

test-hosted-rating:
	$(GO) test ./internal/proxy -run '^Test(HostedRating|CatalogRating|CatalogService|CatalogPrice|ProviderCatalogExactAmounts|ProviderCatalogRejectsInvalidMonetaryAmounts)' -count=1

.PHONY: test-hosted-funds
test-hosted-funds:
	$(GO) test ./internal/proxy -run '^TestHostedFunds' -count=1

.PHONY: test-hosted-quotes-frontend
test-hosted-quotes-frontend: prepare-shared-ui
	$(NPM) run frontend:test:blackbox -- tests/blackbox/hosted-access.spec.js

.PHONY: test-hosted-quotes
test-hosted-quotes:
	$(GO) test -race ./internal/proxy -run '^TestHostedQuote' -count=1

.PHONY: test-quoted-clients
test-quoted-clients:
	$(GO) test ./pkg/llmproxyclient -run '^TestQuoted' -count=1
	cd $(PYTHON_PROJECT_DIR) && $(UV) run --group dev pytest tests/test_quoted_client.py

.PHONY: test-hosted-financial-requests
test-hosted-financial-requests:
	$(GO) test -race ./internal/proxy ./pkg/llmproxyclient -run '^Test(HostedFundsApplicationFinancial|FinancialRequestSDK)' -count=1
	cd $(PYTHON_PROJECT_DIR) && $(UV) run --group dev pytest tests/test_financial_client.py
	cd $(PYTHON_PROJECT_DIR) && $(UV) run --group dev mypy llm_proxy_client

.PHONY: test-hosted-payments
test-hosted-payments:
	$(GO) test ./internal/proxy ./cmd/cli -run '^Test(HostedPayments|RootCommandRunsConfiguredProxyFromConfigFile)' -count=1

export PADDLE_SANDBOX_CONFIG PADDLE_SANDBOX_RUN_ID PADDLE_SANDBOX_EXPECTATIONS
.PHONY: qualify-paddle-sandbox
qualify-paddle-sandbox:
	@test -n "$$PADDLE_SANDBOX_CONFIG" -a -n "$$PADDLE_SANDBOX_RUN_ID" -a -n "$$PADDLE_SANDBOX_EXPECTATIONS" || { echo 'Set PADDLE_SANDBOX_CONFIG, PADDLE_SANDBOX_RUN_ID, and PADDLE_SANDBOX_EXPECTATIONS.' >&2; exit 1; }
	$(GO) test ./cmd/cli -run '^TestPaddleSandboxQualification$$' -count=1 -v

PAYMENT_RECONCILIATION_CONFIG ?= config.yml
export PAYMENT_RECONCILIATION_CONFIG PAYMENT_RECONCILIATION_RUN_ID
.PHONY: reconcile-payments
reconcile-payments:
	$(GO) run ./cmd/cli reconcile-payments --config "$$PAYMENT_RECONCILIATION_CONFIG" --run-id "$$PAYMENT_RECONCILIATION_RUN_ID"

PROVIDER_RECONCILIATION_CONFIG ?= config.yml
export PROVIDER_RECONCILIATION_CONFIG PROVIDER_RECONCILIATION_RUN_ID PROVIDER_RECONCILIATION_EVIDENCE PROVIDER_RECONCILIATION_SOURCE
.PHONY: reconcile-provider-costs
reconcile-provider-costs:
	$(GO) run ./cmd/cli reconcile-provider-costs --config "$$PROVIDER_RECONCILIATION_CONFIG" --run-id "$$PROVIDER_RECONCILIATION_RUN_ID" --evidence "$$PROVIDER_RECONCILIATION_EVIDENCE" --source "$$PROVIDER_RECONCILIATION_SOURCE"

export SNAPSHOT_SOURCE SNAPSHOT_DESTINATION
.PHONY: snapshot-managed-database test-managed-database-snapshot
snapshot-managed-database:
	$(UV) run --no-project python scripts/snapshot_managed_database.py --source "$$SNAPSHOT_SOURCE" --destination "$$SNAPSHOT_DESTINATION"

test-managed-database-snapshot:
	cd $(PYTHON_PROJECT_DIR) && $(UV) run --group dev pytest tests/test_database_snapshot.py
	$(GO) test ./internal/proxy -run '^TestHostedFundsBackup' -count=1

.PHONY: test-hosted-clients
test-hosted-clients:
	$(GO) test ./internal/proxy -run '^TestHostedClientIdentity' -count=1
	$(GO) test ./pkg/llmproxyclient ./llm-proxy-client -count=1
	$(MAKE) python-test

.PHONY: test-management-contracts
test-management-contracts:
	$(GO) test ./internal/proxy -run '$(if $(MANAGEMENT_TEST_PATTERN),$(MANAGEMENT_TEST_PATTERN),^TestManagement)' -timeout=2m -count=1

.PHONY: test-upstream-admission test-upstream-admission-race test-upstream-admission-accounts
test-upstream-admission-accounts:
	$(GO) test -race ./internal/proxy -run '^TestUpstreamAdmissionSharesAccountCapacityAcrossTenants$$' -count=3

test-upstream-admission:
	$(GO) test ./tests/integration ./internal/proxy ./cmd/cli -run '$(if $(ADMISSION_TEST_PATTERN),$(ADMISSION_TEST_PATTERN),Test.*(UpstreamAdmission|UpstreamCapacity|UpstreamRateLimit|RateLimit|HighLoadQueue|BackgroundPollSleep|LimitedHTTP))' -count=1

test-upstream-admission-race:
	$(GO) test -race ./tests/integration ./internal/proxy -run '$(if $(ADMISSION_TEST_PATTERN),$(ADMISSION_TEST_PATTERN),Test.*(UpstreamAdmission|UpstreamCapacity|UpstreamRateLimit|RateLimit|HighLoadQueue|BackgroundPollSleep|LimitedHTTP))' -count=1 $(ADMISSION_TEST_ARGS)

.PHONY: test-operational-live-contracts
test-operational-live-contracts:
	$(GO) test ./tests -run '^TestOperational.*Live' -count=1

.PHONY: test-ci-runner
test-ci-runner:
	$(GO) test ./tests -run '^TestOperationalCIRunnerRequiresCurrentCompletionEvidence$$' -count=1

.PHONY: test-coverage-contract
test-coverage-contract:
	$(GO) test ./tests -run '^TestOperationalCoverage' -count=1

test-live-provider-harness: node-dependencies
	@GO="$(GO)" ./scripts/test_live_providers.sh --preflight

test-live-providers:
	@GO="$(GO)" ./scripts/test_live_providers.sh

test-live-provider-media:
	@GO="$(GO)" ./scripts/test_live_providers.sh --media

.PHONY: test-live-provider-candidate test-live-provider-candidate-media
test-live-provider-candidate: node-dependencies
	@GO="$(GO)" ./scripts/test_live_providers.sh --candidate-model "$(LIVE_CANDIDATE_MODEL)"

test-live-provider-candidate-media: node-dependencies
	@GO="$(GO)" ./scripts/test_live_providers.sh --candidate-model "$(LIVE_CANDIDATE_MODEL)" --media

test-live-gemini: node-dependencies
	@GO="$(GO)" ./scripts/test_live_gemini.sh

.PHONY: test-live-gemini-candidate
test-live-gemini-candidate: node-dependencies
	@GO="$(GO)" ./scripts/test_live_providers.sh --gemini-candidates

test-live-local-providers:
	@GO="$(GO)" ./scripts/test_live_local.sh

test-live-local-gemini:
	@LLM_PROXY_LIVE_PROVIDERS=gemini \
		LLM_PROXY_LIVE_ALL_MODELS=true \
		LLM_PROXY_LIVE_REASONING_MATRIX=true \
		GO="$(GO)" ./scripts/test_live_local.sh

live-test:
	@./scripts/live_test.sh

.PHONY: test-production-live-contract
test-production-live-contract: frontend-dependencies
	$(GO) test ./tests -run '^Test(OperationalProductionLiveTest|SystemOneLiveAcceptance)' -count=1

build:
	mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 $(GO) build -o $(BIN_DIR)/$(BINARY_NAME) ./cmd/cli

up:
	@./scripts/up.sh

down:
	@./scripts/down.sh

clean:
	rm -rf $(BIN_DIR)

ci:
	@MAKE_BIN="$(MAKE)" GO="$(GO)" GOFMT="$(GOFMT)" NPM="$(NPM)" UV="$(UV)" \
		PYTHON_PROJECT_DIR="$(PYTHON_PROJECT_DIR)" ./scripts/run_ci.sh

FWD_EXECUTABLE ?= fwd

require_fwd = command -v "$(FWD_EXECUTABLE)" >/dev/null 2>&1 || { \
	printf 'fwd executable "%s" is unavailable. Install fwd on PATH or set FWD_EXECUTABLE to its full path.\n' "$(FWD_EXECUTABLE)" >&2; \
	exit 2; \
}

.PHONY: release publish deploy

.PHONY: validate
validate:
	@"$(FWD_EXECUTABLE)" app-validate --app-root "$(CURDIR)" </dev/null

release publish deploy:
	@$(require_fwd)
	@application_root="$$(git rev-parse --show-toplevel)" || exit $$?; \
	exec "$(FWD_EXECUTABLE)" "$@" --app-root "$${application_root}"

.PHONY: test-client-protocols test-protocol-acceptance test-media-operations
.PHONY: test-system-one test-system-one-clients
test-system-one: frontend-dependencies
	$(GO) test ./internal/proxy -run '^TestSystemOne' -count=1 $(SYSTEM_ONE_TEST_ARGS)

test-system-one-clients: frontend-dependencies
	$(GO) test ./pkg/llmproxyclient -run '^TestSystemOne' -count=1
	cd $(PYTHON_PROJECT_DIR) && $(UV) run --group dev pytest tests/test_system_one.py

.PHONY: test-mcp-versions
test-mcp-versions:
	$(GO) test ./internal/proxy -run '^TestMCPHandshakeVersions$$' -count=1

.PHONY: test-mcp
test-mcp:
	$(GO) test ./internal/proxy -run '^TestMCP' -count=1

.PHONY: test-mcp-codex
test-mcp-codex: frontend-dependencies
	@command -v codex >/dev/null
	MCP_CODEX_BINARY="$$(command -v codex)" $(NPM) run frontend:test:blackbox -- --grep 'MCP OAuth'

.PHONY: test-mcp-oauth
test-mcp-oauth: frontend-dependencies
	$(NPM) run frontend:test:blackbox -- --grep 'MCP OAuth'

test-client-protocols: frontend-dependencies
	$(GO) test -tags=opencode_acceptance ./internal/proxy -run '^TestClientProtocols' -count=1

test-protocol-acceptance: frontend-dependencies
	$(GO) test -tags=opencode_acceptance ./internal/proxy -run '^Test(SystemOne.*|ClientProtocols.*|AccountConnection(Lifecycle|SharedRoutingAndTenantUsage)|Management(ConnectionCredentialsRemainMaskedAndOwnerScoped|DatabasePersistenceAndOpenFailures)|V2(RoutesExactOrderedImageAndAudioAttachmentsThroughGemini|RoutesExactOrderedImagesThroughProviderAdapters|RejectsInvalidOrUnsupportedMediaBeforeUpstreamWork))$$' -count=1

test-media-operations: frontend-dependencies
	$(GO) test ./internal/proxy -run '^Test(MediaOperation|TenantAsset|DictatorWorkerIsolation)' -count=1

.PHONY: test-image-generation
test-image-generation: frontend-dependencies
	$(GO) test ./internal/proxy ./pkg/llmproxyclient -run '^TestImageGeneration' -count=1 $(IMAGE_TEST_ARGS)

.PHONY: test-image-discovery
test-image-discovery: frontend-dependencies
	$(NPM) run frontend:test -- tests/e2e/public-site-renderer.spec.js tests/e2e/management-ui.spec.js --grep 'image generation'

.PHONY: test-media-cli
test-media-cli:
	$(GO) test ./llm-proxy-client -run '^TestMedia' -count=1

# proto/README.md names the source revision of the Dictator schemas.
BUF ?= $(GO) run github.com/bufbuild/buf/cmd/buf@v1.75.0
DICTATOR_BINDINGS := internal/dictatorspeech
.PHONY: generate-dictator-bindings check-dictator-bindings
generate-dictator-bindings:
	$(BUF) generate

check-dictator-bindings:
	@generated="$$(mktemp -d)" && $(BUF) generate --output "$$generated" && \
	diff -r "$$generated/$(DICTATOR_BINDINGS)" $(DICTATOR_BINDINGS) || \
	{ echo 'The Dictator bindings differ from proto/. Run make generate-dictator-bindings.' >&2; exit 1; }

.PHONY: test-dictator
test-dictator: frontend-dependencies
	$(GO) test ./internal/proxy -run '^TestDictator' -count=1

.PHONY: test-provider-diagnostics
test-provider-diagnostics: frontend-dependencies
	$(GO) test ./internal/proxy ./pkg/llmproxyclient -run '^Test(DictatorDiagnostics|ProviderDiagnostics)' -count=1
	cd $(PYTHON_PROJECT_DIR) && $(UV) run --group dev pytest tests/test_provider_diagnostics.py

.PHONY: test-client-contracts generate-api-docs
test-client-contracts: frontend-dependencies
	$(GO) test ./internal/proxy ./pkg/llmproxyclient -run 'Test(ClientProtocols|ClientRejectsInvalidOrCompetingModelProfilesBeforeHTTP|ClientUploadsAsset|OpenAPI|MessagesRequest|CoverageOpenAILifecycle|ManagementDashScopeWorkspaceChangeVerifiesRetainedKeyAndRoutesWithStoredURL)' -count=1

generate-api-docs:
	$(NPM) exec -- node scripts/generate_system_one_schema.mjs
	$(NPM) exec -- node scripts/generate_anthropic_messages_schema.mjs
	$(NPM) exec -- node scripts/generate_openapi_docs.mjs

.PHONY: test-installed-fwd
test-installed-fwd:
	@$(require_fwd)
	FWD_EXECUTABLE="$(FWD_EXECUTABLE)" $(GO) test -tags=installed_fwd ./tests -run '^TestOperationalInstalledFwd(PlansCurrentTrackedManifest)?$$' -count=1 -v

.PHONY: test-release-policy
test-release-policy:
	$(GO) test ./tests -run '^TestOperationalReleaseDecisionUsesGixVersion$$' -count=1

.PHONY: test-provider-resources
test-provider-resources: frontend-dependencies
	$(GO) test ./internal/proxy ./pkg/llmproxyclient -run '^TestProvider(CatalogResources|Resources)' -count=1
	cd $(PYTHON_PROJECT_DIR) && $(UV) run --group dev pytest tests/test_client.py -k provider_resources

.PHONY: test-provider-catalog
test-provider-catalog: check-brand-icons
	$(GO) test ./internal/proxy ./tests ./cmd/cli -run 'Test(ProviderCatalog|PublicCapabilityCatalog|CatalogDefined|CatalogReplacement|ModelActivation|HostedInventory|PackagedHostedScopes|HostedRuntime(Text|Multimodal)CatalogFinancialAcceptance|HostedRuntimeFundsOrdinaryRequest|HostedTextProviderBodies|RootCommandPrintsCatalogDerivedLiveDiscovery|RootCommandLoadsPackagedConfigWithManagementEnvironment|RootCommandServesSanitizedPublicCapabilityAPI|RootCommandRejectsInvalidProviderCatalog)' -count=1

.PHONY: test-deepseek-retirement
test-deepseek-retirement: frontend-dependencies
	$(GO) test ./internal/proxy -run 'TestDeepSeekRetirement' -count=1

.PHONY: test-claude-retirement
test-claude-retirement: frontend-dependencies
	$(GO) test ./internal/proxy -run 'TestClaudeRetirement' -count=1

.PHONY: test-xai-responses
test-xai-responses: frontend-dependencies
	$(GO) test ./internal/proxy -run 'Test(XAIResponses|ManagementXAIResponses|ClientProtocolsSynchronous|ProviderImageSerialization|SynchronousResponses)' -count=1

.PHONY: test-dashscope-responses
test-dashscope-responses:
	$(GO) test ./internal/proxy -run 'Test(DashScopeResponses|ManagementDashScope|ManagementProviderKeyVerificationUsesEveryCanonical|V2.*Media|ProviderImageSerialization|SynchronousResponses)'  -count=1

.PHONY: test-minimax-reasoning
test-minimax-reasoning:
	$(GO) test ./internal/proxy -run 'Test(MiniMaxReasoning|ManagementProviderKeyVerificationUsesEveryCanonical)' -count=1

.PHONY: test-minimax-m3
test-minimax-m3:
	$(GO) test ./internal/proxy -run TestMiniMaxM3 -count=1

.PHONY: test-claude-current
test-claude-current:
	$(GO) test ./internal/proxy -run TestClaudeCurrentModels -count=1
	$(GO) test ./tests -run '^TestPublicCapabilityCatalog' -count=1

.PHONY: test-gemini-current test-gemini-candidate-contract
test-gemini-current:
	$(GO) test ./internal/proxy -run '^TestGemini(CurrentModels|InlineRequestLimit)' -count=1

test-gemini-candidate-contract: node-dependencies
	$(GO) test ./tests -run '^TestOperational(GeminiCandidateHarness|ShellScriptsDoNotUseHeredocs)' -count=1

.PHONY: test-gemini-transcription
test-gemini-transcription:
	$(GO) test ./internal/proxy -run '^TestGeminiTranscription' -count=1

.PHONY: test-live-candidate-contract
test-live-candidate-contract: node-dependencies
	$(GO) test ./tests -run TestOperationalLiveCandidateCatalogIsolation -count=1

.PHONY: test-live-minimax-m3
test-live-minimax-m3: node-dependencies
	LIVE_ENV_FILE="$(LIVE_ENV_FILE)" ./scripts/test_live_providers.sh --candidate-model minimax/minimax-m3
	LIVE_ENV_FILE="$(LIVE_ENV_FILE)" ./scripts/test_live_providers.sh --candidate-model minimax/minimax-m3 --media

.PHONY: test-grok-current
test-grok-current:
	$(GO) test ./internal/proxy -run '^TestGrokCurrent' -count=1

.PHONY: test-meta-current
test-meta-current:
	$(GO) test ./internal/proxy -run '^TestMetaCurrent' -count=1

.PHONY: test-meta-transcription
test-meta-transcription:
	$(GO) test ./internal/proxy -run '^(TestMetaTranscription|TestModelActivation)' -count=1

.PHONY: test-openai-transcription-retirement test-live-openai-transcription
test-openai-transcription-retirement:
	$(GO) test ./internal/proxy -run '^TestOpenAITranscriptionRetirement' -count=1

test-live-openai-transcription:
	LLM_PROXY_LIVE_OPENAI_TRANSCRIPTION=true $(GO) test ./internal/proxy -run '^TestOpenAITranscriptionRetirementLive$$' -count=1 -v

.PHONY: test-live-openai-response-storage
test-live-openai-response-storage:
	LLM_PROXY_LIVE_OPENAI_RESPONSE_STORAGE=true $(GO) test ./internal/proxy -run '^Test(AccountConnectionResponseStorageLive|OpenAITransientContinuationLive)$$' -count=1 -timeout=9m -v

.PHONY: test-dashscope-media-limits
test-dashscope-media-limits:
	$(GO) test ./internal/proxy -run '^TestDashScopeMedia' -count=1

.PHONY: test-qwen-current
test-qwen-current:
	$(GO) test ./internal/proxy -run '^TestQwenCurrent' -count=1

.PHONY: test-zai-current
test-zai-current:
	$(GO) test ./internal/proxy -run '^TestZAICurrent' -count=1

.PHONY: test-zai-images
test-zai-images:
	$(GO) test ./internal/proxy -run '^TestZAIImage' -count=1

.PHONY: test-baidu
test-baidu:
	$(GO) test ./internal/proxy -run '^TestBaidu' -count=1
	$(GO) test ./cmd/cli -run 'TestRootCommand(PrintsCatalogDerivedLiveDiscovery|RejectsObsoleteTenantConfiguration)' -count=1
	$(GO) test ./tests -run '^TestPublicCapabilityCatalog' -count=1

.PHONY: test-live-provider-defaults
test-live-provider-defaults:
	$(GO) test ./tests -run '^TestOperationalLiveHarnessCatalogDefault' -count=1

.PHONY: test-gemini-qualified
test-gemini-qualified:
	$(GO) test ./internal/proxy ./tests -run '^Test(GeminiQualified|GeminiCurrent|PublicCapabilityCatalog|ManagementProfileListsCurrentCatalogModels)' -count=1

.PHONY: test-astra
test-astra:
	$(GO) test ./internal/proxy -run '^TestAstra' -count=1

.PHONY: test-live-astra-capabilities
test-live-astra-capabilities:
	LLM_PROXY_LIVE_ASTRA=true $(GO) test ./internal/proxy -run '^TestAstraLive$$' -count=1 -v

.PHONY: test-completion-measurements
test-completion-measurements:
	$(GO) test ./internal/proxy ./pkg/llmproxyclient -run '^TestClientProtocolsCompletionMeasurements|^TestMessagesRequestCompletion' -count=1

.PHONY: test-live-provider-process-cleanup
test-live-provider-process-cleanup:
	$(GO) test ./tests -run '^TestOperationalLiveHarnessReapsOwnedProxyChildAfterTermination$$' -count=1

.PHONY: test-shared-ui-config
test-shared-ui-config:
	$(GO) test ./internal/proxy -run '^TestManagementCurrentSharedUIConfigHTTP$$' -count=1

.PHONY: prepare-shared-ui test-shared-ui
prepare-shared-ui: frontend-dependencies
	node --input-type=module -e 'import { prepareSharedUI } from "./tests/blackbox/sharedUIAssets.mjs"; await prepareSharedUI();'

test-shared-ui: prepare-shared-ui
	$(NPM) run frontend:test:blackbox -- tests/blackbox/shared-ui-migration.spec.js $(SHARED_UI_TEST_ARGS)

.PHONY: generate-public-pages
generate-public-pages:
	node scripts/generate_public_site_shell.mjs
	node scripts/generate_legal_pages.mjs
	node scripts/generate_openapi_docs.mjs
	node scripts/generate_seo_resources.mjs

.PHONY: test-dictator-live
# Supply the selected upstream credentials and a spoken 'hello world' WAV fixture.
test-dictator-live: frontend-dependencies
	LLM_PROXY_DICTATOR_LIVE_ENABLED=1 $(GO) test ./internal/proxy -run '^TestDictatorGatewayLiveAcceptance$$' -count=1 -v -timeout=20m

.PHONY: test-dictator-pocket-live
# Supply the selected upstream credentials. Set DICTATOR_LIVE_TEST_ARGS to keep the recordings.
test-dictator-pocket-live: frontend-dependencies
	LLM_PROXY_DICTATOR_LIVE_ENABLED=1 $(GO) test ./internal/proxy -run '^TestDictatorPocketLiveAcceptance$$' -count=1 -v -timeout=20m $(DICTATOR_LIVE_TEST_ARGS)

.PHONY: test-fal-images
test-fal-images: frontend-dependencies
	$(GO) test ./internal/proxy -run "^TestFALImages" -count=1 $(FAL_TEST_ARGS)

.PHONY: test-catalog-controls
test-catalog-controls: frontend-dependencies
	$(GO) test ./internal/proxy -run 'TestProviderCatalogNumberControls' -count=1 $(CATALOG_CONTROL_TEST_ARGS)

.PHONY: test-elevenlabs-resources
test-elevenlabs-resources: frontend-dependencies
	$(GO) test ./internal/proxy ./pkg/llmproxyclient -run '^TestElevenLabsAccountResources' -count=1 $(ELEVENLABS_TEST_ARGS)

.PHONY: test-provider-services
test-provider-services: frontend-dependencies
	$(GO) test ./internal/proxy ./pkg/llmproxyclient -run '^TestProviderServices' -count=1 $(PROVIDER_SERVICE_TEST_ARGS)

.PHONY: test-provider-voices
test-provider-voices: frontend-dependencies
	$(GO) test ./internal/proxy ./pkg/llmproxyclient -run '^Test(ElevenLabsVoices|MediaVoice)' -count=1 $(VOICE_TEST_ARGS)

.PHONY: test-provider-speech
test-provider-speech: frontend-dependencies
	$(GO) test ./internal/proxy ./pkg/llmproxyclient -run '^TestProviderSpeech' -count=1 $(SPEECH_TEST_ARGS)

.PHONY: test-heygen
test-heygen: frontend-dependencies
	$(GO) test ./internal/proxy ./pkg/llmproxyclient -run '^TestHeyGen' -count=1 $(HEYGEN_TEST_ARGS)

.PHONY: test-dashscope-inventory inventory-dashscope
test-dashscope-inventory:
	$(GO) test ./cmd/cli -run '^TestDashScopeInventory' -count=1 $(DASHSCOPE_INVENTORY_TEST_ARGS)

inventory-dashscope:
	@$(GO) run ./cmd/cli inventory-dashscope

.PHONY: test-automatic-output
AUTOMATIC_OUTPUT_TEST_PATTERN ?= ^TestAutomaticOutputSizing
test-automatic-output:
	$(GO) test ./internal/proxy -run '$(AUTOMATIC_OUTPUT_TEST_PATTERN)' -count=1 $(AUTOMATIC_OUTPUT_TEST_ARGS)

.PHONY: test-tenant-auth
test-tenant-auth:
	$(GO) test ./internal/proxy ./pkg/llmproxyclient ./llm-proxy-client ./tests/integration ./tests/llm-proxy -run '$(if $(TENANT_AUTH_TEST_PATTERN),$(TENANT_AUTH_TEST_PATTERN),^Test(TenantBearerAuthentication|MediaOperationAssetsRequireCanonicalBearerAuthentication|OpenAPIContract|ClientProtocols|ClientPostMessages|ConfigMessagesPostURL|Command|ManagementTenantLifecycleAndIsolation|StructuredIdentity))' -count=1
