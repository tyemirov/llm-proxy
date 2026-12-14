# LLM Proxy Swift SDK

Add the `LLMProxyClient` Swift package product to an iOS 16 or later application.
The package also supports macOS 13 or later for command-line consumers and tests.

```swift
import Foundation
import LLMProxyClient

let client = try Client(
    applicationURL: URL(string: configuration.applicationOrigin)!,
    accessToken: { try await applicationSession.accessToken() }
)
let result = try await client.postV2Messages(.init(
    body: .applicationJson(V2Request(messages: [
        .v2UserChatMessage(.init(role: .user, content: "Summarize this."))
    ]))
))
if case .status200TextPlain(let text) = result.representation {
    print(text)
}
let completion = result.response.completion
```

The application backend mounts the shared operation binding under `/api/llm`
and validates the application's access token. The SDK obtains that token through
the injected asynchronous callback on each request.

Each operation has its own request and result types. Generated records expose
concrete fields and enums for schema variants. `Presence` distinguishes omitted,
null, and supplied optional fields; `Nullable` represents required nullable fields.
Integers use `Int64`, decimal numbers use `Decimal`, and caller-defined JSON remains
`JSONValue` where the schema admits it.

Results distinguish HTTP status and content type, including typed buffered
`EventStream` values, multipart inputs, and binary outputs. `response` preserves
the original status, headers, and bytes. `response.completion` exposes resolved
route, request identity, completion state, and independently optional token counts.
An `OperationHTTPFailure<Result>` retains its typed result and original response.
`OperationTransportFailure` carries the operation, original key or path identity,
and cancellation state for URLSession failures. Empty or undocumented HTTP failures retain their exact bytes in
`unrepresentedHTTPFailure`.

For an `application/json` asset, pass the original `Data` to
`UploadTenantAssetBody.applicationJson`. A successful download returns
the same bytes in `DownloadTenantAssetRepresentation.status200ApplicationJson`.

Use `recoverStatus` with a typed `RecoveryRequest`, the original identity, and a
bounded `RecoveryPolicy` to read retained status. `submitAndRecoverNative` submits
once and reconciles accepted or ambiguous responses through the original
`Idempotency-Key`. Its `allowConfirmedRetry` option permits at most one additional
submission when the server explicitly confirms `same-intent` retry authority.
`RecoveryFailure` retains the identity, last HTTP response, observed operation,
and stopping reason. Cancelling a Swift task stops its local URLSession request
and wait. Request server cancellation separately with `cancelTenantMediaOperation`.

Run `node sdk/swift/test-conformance.mjs` from the repository for a clean
package-consumer check. Add `--ios` to run that consumer in a newly created iOS
simulator. Each run assembles a package source artifact, resolves it from a
separate consumer project, and runs every fixture from the shared inventory.
The script removes the consumer, its build output, and its simulator.
