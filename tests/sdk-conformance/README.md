# SDK conformance fixtures

The harness derives its operation profile directly from the [OpenAPI contract](../../docs/openapi.yaml). The maintained [fixtures](fixtures.json) define requests and expected responses for all application operations and media request variants. The Go contract test validates these exchanges against OpenAPI and checks each tagged request against its named schema variant. Use `node scripts/generate_sdk_contract.mjs` to inspect the current profile.

Run the fixture and protocol checks with `make test-sdk-fixtures`. The package runners install their SDK artifact, call its public interface, and return their observed results to the shared HTTP harness.

Run `make test-go-sdk-package` to install the prepared Go module archive into a clean consumer. The archive contains the client, contract, and shared SDK packages with their module metadata. Its consumer constructs the public client, executes every fixture, and verifies the harness report.

## External runner protocol

Run `make node-dependencies` before starting `serve.mjs` with `--mode tenant` or `--mode application`. The first stdout line is JSON containing the listener origin and manifest URL. The `--host`, `--port`, and `--fixtures` arguments select the listener and fixture document. Complete coverage is the default. Use `--coverage seed` for a selected subset during focused development.

1. Read `GET /__sdk_conformance__/manifest`. It returns `mode`, `credential`, `application`, `sha256`, and `cases`.
2. Select a case with `POST /__sdk_conformance__/case` and JSON `{"id":"case-id"}`.
3. Call the installed SDK using the case's `operationId` and `request`. The harness derives its expected method, path, and authentication from the generated profile and checks the actual HTTP exchange.
4. Send `POST /__sdk_conformance__/result` with `id`, `operationId`, observed `status`, `headers`, and `body`. Include the observed response for HTTP failures as well.
5. Read `GET /__sdk_conformance__/report` after every case completes. A successful report contains the exact case and operation IDs and the schema digest.

Body representations use exactly one of `{"json":...}`, `{"text":"..."}`, `{"base64":"..."}`, or `{"multipart":[...]}`. Each multipart part has `name`, a `text` or `base64` value, and optional `filename` and `contentType`. Multipart responses are outside the current corpus. Omit a result body when the fixture response omits it. An explicit empty string remains `{"text":""}`.

Tenant mode uses the tenant bearer key for authenticated operations. Application mode uses the generated mount prefix and application bearer token. The fixed credentials belong only to this local fixture server.

## Recovery scenarios

The complete manifest includes `recovery`. Select a scenario with `POST /__sdk_conformance__/recovery` and its `id`. Use the installed SDK to submit or read the original identity according to its policy. Send the observed `identity`, `outcome`, and the last complete response's `status` and `observedOperation` to `POST /__sdk_conformance__/recovery-result` with the scenario `id`. The harness checks the entire sequence of requests, recovery result, and any required `Retry-After` delay. It rejects extra submissions and incomplete sequences.

## Coverage evidence

Complete coverage requires an accepted exchange for every application operation, an error exchange wherever OpenAPI declares an error status, and accepted and rejected exchanges for every media variant. The harness rejects missing, duplicate, unexpected, unobserved, or repeated cases. A runner's reported success also requires an independently matched HTTP request.

Each packaged consumer uses the typed operation surface. The fixtures verify exact bytes, field presence, result decoding, preserved headers, and recovery behavior. The service integration tests verify provider dispatch, charging, persistence, and application authorization. Run those tests alongside package conformance.
