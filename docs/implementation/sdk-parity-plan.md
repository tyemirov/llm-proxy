# LLM Proxy SDK parity implementation plan

P022 defines one application SDK contract for Go, Python, server-side JavaScript with TypeScript declarations, Swift for iOS, and Kotlin for Android. Each package exposes the same operations, request fields, results, and recovery behavior for callers with equivalent access. Each language uses its native types, cancellation primitives, and package tooling.

## Shared request language

Use [OpenAPI](../openapi.yaml) as the single source for operations and schemas. Classify every operation by its audience in OpenAPI. The application SDK profile starts with the 32 operations below. Generate the operation inventory, method and path metadata, shared wire types, and coverage table from the annotated document. Extend the existing [OpenAPI inventory and exchange checks](../../internal/proxy/openapi_contract_test.go) to fail on unclassified router operations or undocumented changes to the application profile. The [provider catalog](../../configs/providers.yml) supplies route eligibility and controls at runtime.

- Bind each language's public API to stable OpenAPI operation IDs. The same message payload can be used to construct a request in every SDK. Keep canonical JSON names, field presence, ordering, defaults, discriminator values, and zero and null semantics wherever the schema distinguishes them.
- Generate wire models where the generator preserves the schema. Prove support for the media request unions, optional fields, binary bodies, and headers in the first implementation slice. Where a selected generator cannot express a construct, test a small typed codec against the original schema. Keep client orchestration and language-specific conveniences in the SDK.
- Use a typed result for each operation. Carry the server's resolved model, token counts, request identifiers, and state when present. Represent unknown measurements explicitly. Preserve exact financial values and binary payloads through each transport.
- Expose typed HTTP failures, pending results, transport failures, and cancellation. Carry the documented status, code when present, request or operation identity, and retry timing. Preserve the original response format for the supported wire operations.

For example, the same `postV2Messages` request body selects the tenant's default route in each SDK.

```json
{
  "messages": [{"role": "user", "content": "Summarize the report."}],
  "max_tokens": 256,
  "web_search": false
}
```

### Required operations

The v1.12.27 baseline contains these 32 application-facing operation IDs. Coverage includes the variants and result representations defined for each operation. The generated inventory takes precedence as the schema evolves.

| Capability | OpenAPI operation IDs |
| --- | --- |
| Native messages, tenant identity, and request reconciliation | `postV2Messages`, `getTenantIdentity`, `getV2StructuredRequest` |
| OpenAI-compatible operations | `createChatCompletion`, `createResponse`, `listClientModels`, `createTranscription` |
| Native dictation and TypeSafe System One | `postDictation`, `postSystemOne` |
| Capability discovery and provider observations | `getPublicCapabilities`, `getTenantMediaCapabilities`, `getTenantProviderResource`, `getProviderDiagnostics`, `getProviderDiagnosticsHeaders` |
| Media submission, status, and cancellation | `createTenantMediaOperation`, `getTenantMediaOperation`, `cancelTenantMediaOperation` |
| Voice discovery and previews | `listTenantMediaVoices`, `getTenantMediaVoice`, `getTenantMediaVoicePreview` |
| Asset lifecycle | `uploadTenantAsset`, `getTenantAsset`, `downloadTenantAsset`, `deleteTenantAsset` |
| Hosted financial reads, quotes, and execution | `getApplicationFinancialRequestByIdempotency`, `getApplicationFinancialRequest`, `createFinancialQuote`, `getFinancialQuoteByKey`, `getFinancialQuote`, `releaseFinancialQuote`, `createQuotedExecution`, `getQuotedExecution` |

Exercise every current media request schema variant, including the model-optional provider services. Give TypeSafe requests and answers typed equivalents of their published wire forms. Expose the documented OpenAI-compatible operations explicitly. Preserve the documented text, event-stream, and error semantics for each protocol. [Client protocols](../client-protocols.md), [TypeSafe System One](../typesafe-system-one.md).

## Go and Python work

At source revision `c124d835`, Go reaches 25 of the 32 operations and Python reaches 20. Those counts include partial implementations. Use the public package interfaces for the baseline and record coverage per operation and variant before changing them.

| Gap | Implementation |
| --- | --- |
| Go has public capability discovery, asset metadata, download and deletion, and the provider account response variant. | Add the corresponding typed Python methods. Verify authenticated binary download and byte counts, deletion rules, and all three provider resource variants. [Go discovery](../../pkg/llmproxyclient/capabilities.go), [Go asset lifecycle](../../pkg/llmproxyclient/media_operations.go), [Python client](../../python/llm_proxy_client/client.py). |
| Go's selected Responses mode supports synchronous ordinary text and typed model and usage data. Python uses the native messages protocol. | Expose the documented Responses surface in both SDKs and preserve access to its typed result. Add the shared native completion result under I289, including explicit absence for data the proxy cannot establish. [Go completion](../../pkg/llmproxyclient/completion.go), [Protocol selection](../client-protocols.md#go-client-protocol-selection). |
| Both packages lack direct methods for Chat Completions, OpenAI multipart transcription, model listing, tenant identity, provider diagnostic HEAD, voice preview, and native dictation. | Add typed methods around the current endpoints. Keep native dictation, OpenAI multipart transcription, and durable media transcription as distinct operations with their existing response and lifecycle semantics. |
| Both packages submit media through a generic operation. Go also provides typed helpers for a subset of image and video operations. | Expose a typed request for every supported media variant in both packages. Route convenience helpers through the same operation and schema-backed encoder. |
| Native calls return text, TypeSafe uses transport-level inputs, and structured recovery and media waits differ. | Align result typing and operation identity. Apply the shared retry and wait rules below. Test TypeSafe image inputs and compression, caller tools, and full hosted quote and receipt state through the public methods. [Go structured retry](../../pkg/llmproxyclient/structured_retry.go), [Python quote client](../../python/llm_proxy_client/quoted.py). |

Use the existing one-attempt default and an explicit bounded recovery policy. Status reads honor the documented `Retry-After`, deadline, and cancellation. After an ambiguous submission, reconcile the original identity first. Allow resubmission only for a confirmed terminal disposition that the server documents as safe to retry, preserving the validated intent and required identity. Preserve the last known operation or request ID on timeout or cancellation. Keep stopping a local wait and requesting server-side cancellation as separate actions. I293 owns these shared semantics.

## Mobile application authentication

Go, Python, and Node.js use the tenant credential from backend configuration. Swift and Kotlin call an authenticated application backend. The app backend uses the official Go client and owns the LLM Proxy origin, tenant key, default route, and work-budget policy. Native clients receive their application origin and a callback that supplies the application access token.

- Derive the application HTTP binding from the OpenAPI profile. Mount the explicitly enabled operations at `/api/llm` plus their canonical resource paths, such as `POST /api/llm/v2`. Authenticate with `Authorization: Bearer <application-access-token>` at the app boundary. Derive gateway credentials from backend configuration. Keep the prefix and auth substitution in the generated binding shared by Swift, Kotlin, and the Go reference adapter.
- Preserve declared methods, bodies, status codes, content types, and operation-specific metadata. Forward documented headers from an allowlist, including `Retry-After` and quote binding headers. Resolve asset and preview links to authorized app-scoped resource routes. Verify both HTTP exchanges independently for multipart inputs, binary outputs, pending results, retry timing, and quoted execution.
- Resolve the gateway tenant and allowed provider and model selections on the server. Validate caller-selected values against the authenticated application's policy and return a typed rejection when a selection is outside that policy. Keep provider credentials and routing configuration in the backend.
- Authorize primary and nested resource references before forwarding. Check assets, voices, avatars, predecessor operations, and quote intents in native messages, TypeSafe, and media inputs. Apply the app's permissions to financial reads and quote actions. Bind returned operation IDs and output or partial-output assets to their owner in the app store before exposing them.
- Inject an ORM-backed store for ownership and request bindings. Atomically reserve a principal-bound record and stable gateway key for eligible mutations before dispatch. Bind the validated intent to that key and reject conflicting reuse. Use the original mapping to reconcile a lost response or a retry after restart. Recover accepted results by their gateway identity and commit the ownership bindings before returning them. Test concurrency and interruption before dispatch, after acceptance, and before returning the response.
- For actions without a recoverable gateway identity, such as asset upload, record the attempt before dispatch and commit ownership before exposing a returned identifier. Report an ambiguous response as uncertain and leave retry authority with the caller. Require an established ownership binding before an asset can be read, linked, or deleted through the app.
- Verify parity with a reference app that grants the same operations and routes as the direct test tenant. Use two principals on one gateway tenant to prove that foreign resource reads and embedded references fail before forwarding. Include generation from another user's asset and continuation from another user's media operation.

## Implementation sequence

| Issue | Work | Acceptance |
| --- | --- | --- |
| I336 | Annotate the application operations in `docs/openapi.yaml`. Add deterministic generation, a coverage inventory, and shared fixtures under `tests/sdk-conformance/`. | Every listed operation resolves to the router and schema. A representative messages request, binary asset exchange, media union variant, and pending or failed result prove the generation and fixture approach. A targeted missing-operation check fails against the current packages. |
| F116 | Close the Go and Python gaps in `pkg/llmproxyclient` and `python/llm_proxy_client`. Incorporate I289, I290, and I293. Complete the shared fixtures for every operation and variant. | Both installable packages pass the complete SDK operation and variant suite. Migrate in-repo callers and examples to the current interface. |
| F016, F120 | Build the server-side JavaScript package under `node/` in F016, then extend it to the full application contract in F120. Use ESM JavaScript, Node.js 22 or later, built-in Fetch, and generated TypeScript declarations. | An external JS project and an external TS project install the packed tarball. The JS tests run the full suite and the TS consumer compiles representative requests and results. |
| F117 | Implement the authenticated Go application adapter and a reference backend for the native packages and contract tests. | A real HTTP integration test proves equivalent authorized calls, safe transport of binary bodies and error metadata, and isolation between users sharing a gateway tenant. |
| F118 | Add a Swift library with a root Swift Package manifest, sources under `sdk/swift/`, typed async operations, and URLSession transport. | An independent Xcode consumer resolves the package and runs the full suite in an iOS simulator. [Swift Package documentation](https://developer.apple.com/documentation/xcode/creating-a-standalone-swift-package-with-xcode). |
| F119 | Add a Kotlin Android library under `sdk/android/` with suspending operations, explicit HTTP cancellation, and a Gradle AAR with Maven metadata. | An independent Android project resolves the AAR from a local Maven repository and runs the full suite on an Android emulator. [Android library publishing](https://developer.android.com/build/publish-library), [Android emulator test configuration](https://developer.android.com/studio/test/managed-devices). |
| I294 | Qualify all five built packages against the same contract and publish their verified coverage in the client guide. Complete the installation, auth, and documentation prerequisites already tracked in I288 through I293. | The required CI result covers the server, generated artifacts, and every package. Record each artifact version, common source revision, runtime, and fixture results. |

F118 and F119 share the F117 reference backend. I291 establishes bearer authentication for each authenticated application operation. F020 owns the proposed move to `/v3`. Update the server, generated declarations, affected SDKs, fixtures, and examples together when the native messages operation changes.

## Shared conformance tests

Use the same semantic fixture IDs and expected observations in all five runtimes. Each fixture names an OpenAPI operation and schema variant, typed inputs, controlled service state, expected result or error, and expected observable side effects. Each runner calls the installed package's public API. Capture method, path, applicable query and headers, canonical JSON or multipart parts, and binary content. Compare each normalized result and recorded side effect to the fixture's expected values. Normalize generated identities, timestamps, scoped resource links, and credential placement through fixture bindings. Compare JSON values and field presence, binary bytes, and the proxy's status and error code.

| Test area | Required evidence on all five |
| --- | --- |
| Schema and defaults | Unicode, message and attachment order, omitted versus explicit fields, exact configured routes, invalid route or control, and lossless financial values. Validate exchanges against OpenAPI. |
| Text, tools, and decisions | Native text, caller-schema JSON, tool call and tool result round trip, supported OpenAI text and buffered event streams, TypeSafe request and result variants, and both multipart transcription protocols. |
| Media and assets | Every media request variant, eligible and ineligible routes, status transitions, cancellation and expiry, voice pagination and previews, and upload through byte-exact download and deletion. |
| Recovery and financial effects | Simulate a response lost after acceptance, a restart, throttling, deadlines, and caller cancellation. Reconcile by the original identity. Assert exact provider dispatch and charge counts, key conflicts, quote release, quote consumption, and receipt reads after result expiry. |
| Authorization | Compare capability decisions for equivalent authenticated grants. Cover authorized routes and denied controls, resource isolation, and rejection before provider dispatch. |

Run deterministic SDK unit tests for encoding, decoding, validation, and recovery decisions. Exercise the real proxy against controlled providers for conformance, with an isolated state store per test run. Use boundary-specific fixtures for absent, invalid, and foreign tenant keys and app sessions. Check the documented HTTP status at each boundary and the corresponding typed authentication or authorization error. Test same-tenant user isolation, forbidden nested references, restricted route and budget overrides, and concurrent quote and idempotency collisions in the app suite. Verify rejection before forwarding and inspect captured logs and errors for secret exposure. Use the existing `make test-openapi-contract`, `make test-protocol-acceptance`, and `make python-package-install-test` for focused tests while building the new suite.

Add `make test-sdk-conformance` for the server SDKs and platform-specific `make test-sdk-conformance-ios` and `make test-sdk-conformance-android` targets. Build the expected fixture and variant inventory centrally from the classified schema and validated fixtures. Require a success path and applicable rejection or recovery cases for each operation. Compare each package's executed result set and HTTP observations to that inventory. Make CI fail on unknown, duplicate, skipped, or missing required cases, schema drift, or an absent package job. Verify the gate by removing one operation or fixture from an individual runner and checking that the aggregate fails.

## Packaging and completion

- Retrieve or assemble a Go module artifact for a clean consumer. Build the Python wheel and source distribution, Node tarball, Swift package source, and Android AAR from the same selected source revision. Test imports, installation, and execution outside each package's source tree. Record the source revision and schema digest alongside package versions.
- Select the minimum supported iOS and Android versions with the consuming apps at their implementation milestones. Pin the Xcode, simulator, Gradle, and emulator configuration in CI and exercise the supported minimums. Confirm Android publication coordinates and registry ownership during publication preparation.
- Add the OpenAPI and SDK paths to workflow triggers. Run server and Android emulator checks on Linux and iOS simulator checks on macOS. Include all five results in the required CI status. Run the selected full CI at the final checkpoint after focused validation and review findings are complete.
- Update the [client guide](../client-guide.md), [client protocols](../client-protocols.md), [integration records](../integrations.md), and worked examples with verified installation and operation coverage. Record release preparation, publication, and any later deployment as separate operations.

Development completion requires all five packaged clients to pass identical required fixture IDs for the selected application contract, with the mobile application boundary checks passing alongside them. Keep the source revision, artifact versions, and test environment in the qualification record.

## Build-time SDK generation

I338 moved the expanded conformance profile and the generated Android, Node.js, and Python bindings out of the source diff. The harness derives its profile from OpenAPI at startup. `make check-sdk-contract` verifies the Go and Swift source bundles and the Python package's compact OpenAPI profile against the same schema.

Gradle generates Kotlin bindings and conformance dispatch into its build directory. The Node.js pack step generates bindings and TypeScript declarations before creating the tarball. The Python build backend generates its modules for wheels, source distributions, and editable installs using the packaged profile and the standard library. A clean Git source install uses the same backend. Build each SDK before starting its independent package consumer.

The two Go recovery paths share HTTP retry timing and transient status classification. Python applies the same consolidation within its client. Kotlin validates typed JSON results against the selected operation and status in the packaged profile.

## Qualification record

The installed packages exercise 106 operation fixtures for 32 operation IDs and 17 media request variants. The suite includes exact financial values, binary and multipart transfers, a gzip TypeSafe request, buffered event streams, explicit field presence, and documented errors. It also exercises 15 recovery scenarios with matched HTTP exchanges. [Conformance commands](../../tests/sdk-conformance/README.md)

Qualification used the primary checkout based on Git revision `c124d8350ba765c0aef6937f694522a4aa152318` with the SDK changes applied. Every installed package matched OpenAPI digest `8b2a342db7ce9f4e77f209bdc8af02655af66ed1af07a711c1ea1e006427f1e4` and passed all 106 operation fixtures and 15 recovery scenarios.

| SDK | Qualified artifact | Runtime |
| --- | --- | --- |
| Go | Module archive `v1.0.0-sdk.ef1df10ddc47e11e` | Go 1.26.5 |
| Python | Wheel and source distribution `1.12.27.post1.dev0+gc124d835.d20261203` | CPython 3.11.8 and 3.12.13 |
| Node.js | `llm-proxy-client@0.1.0` tarball and installed TypeScript declarations | Node.js 22.23.2 and 24.22.3 |
| Swift | `LLMProxyClient` package source from the checkout | Xcode 27.2, iOS 27.0 simulator |
| Kotlin | `com.mprlab:llm-proxy-client:1.0.0` AAR from local Maven | JDK 17, Android API 36 arm64 emulator |

The Swift package declares iOS 16 and the Android library declares API 26. The Swift build checked the minimum deployment target, and Android release lint passed with API 26 as the minimum. Local runtime qualification used the simulator and emulator versions listed above.

The npm pack and publication dry runs matched the package file list and the integrity digest for `llm-proxy-client@0.1.0`. [Node.js package preparation](../../node/README.md#package-preparation)

The real-router integration verifies native completion metadata, the tenant default route, user isolation at the authenticated application adapter, and one provider dispatch when the accepted response is lost. Hosted quote and financial integration tests verify intent conflicts, expiry, persisted receipts, and restart recovery. [Application boundary test](../../internal/proxy/sdk_application_boundary_test.go)

Python package verification runs both the wheel and the source distribution in clean environments. The PAL-shaped reference host starts on Python 3.10 without the optional SDK and validates its configured connection before startup when enabled. PAL PR 483 records the upstream MCP and Black major-version constraints. [Reference host](../../examples/sdk-parity/python_plugin.py), [PAL PR 483](https://github.com/BeehiveInnovations/pal-mcp-server/pull/483)

I338 rebuilt and requalified all five packages against the same OpenAPI digest. Each passed 106 operation fixtures and 15 recovery scenarios. The new Go module archive used `v1.0.0-sdk.61c8662b64f251f8`. The Node.js 22 tarball, Python 3.11 and 3.12 wheel and source-distribution consumers, iOS 27.0 simulator, and Android API 36 arm64 emulator used the artifact versions above. The Python installation contract also passed for a Git-tagged source checkout. Build generation moved 24,624 lines across 16 files out of the source diff.
