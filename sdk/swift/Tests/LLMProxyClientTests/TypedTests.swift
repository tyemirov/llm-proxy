import Foundation
import XCTest
@testable import LLMProxyClient

final class TypedTests: XCTestCase {
    func testJSONAssetBytesAndErrorEnvelopes() throws {
        let headers = ["content-type": "application/json"]
        let missing = SDKResponse(status: 404, headers: headers, bytes: Data(#"{"error":{"code":"asset_not_found"}}"#.utf8))
        let failure = try DownloadTenantAssetResult(response: missing)
        guard case .status404ApplicationJson(let envelope) = failure.representation else {
            return XCTFail("Expected a typed asset error")
        }
        XCTAssertEqual(envelope.error.code, .assetNotFound)

        for bytes in [Data([0, 255, 3]), Data(" { \"x\": 1 }\n".utf8)] {
            let request = try UploadTenantAssetRequest(body: .applicationJson(bytes)).wire()
            XCTAssertEqual(request.contentType, "application/json")
            guard case .bytes(let upload)? = request.body else {
                return XCTFail("Expected an opaque asset upload")
            }
            XCTAssertEqual(upload, bytes)
            let response = SDKResponse(status: 200, headers: headers, bytes: upload)
            let download = try DownloadTenantAssetResult(response: response)
            guard case .binary(let observed) = try download.observedBody() else {
                return XCTFail("Expected original asset bytes")
            }
            XCTAssertEqual(observed, bytes)
        }
    }

    func testMediaCodecsRequireNonblankDeclarations() throws {
        func check<Model: Codable & Equatable>(_ make: (String) -> Model) throws {
            let marker = "X-Future; profile=MixedCase"
            let expected = make(marker)
            let wire = try JSONEncoder().encode(expected)
            XCTAssertEqual(try JSONDecoder().decode(Model.self, from: wire), expected)
            let json = String(decoding: wire, as: UTF8.self)
            for blank in ["", "   ", "\u{a0}"] {
                let invalid = Data(json.replacingOccurrences(of: marker, with: blank).utf8)
                XCTAssertThrowsError(try JSONDecoder().decode(Model.self, from: invalid), "\(Model.self) decoded blank MIME")
                XCTAssertThrowsError(try JSONEncoder().encode(make(blank)), "\(Model.self) encoded blank MIME")
            }
        }
        let id = "ast_0123456789abcdef0123456789abcdef"
        try check { AudioMessageAttachment(type: .audio, mimeType: $0, data: "AP8D") }
        try check { ImageMessageAttachment(type: .image, mimeType: $0, data: "AP8D") }
        try check { AudioAssetMessageAttachment(type: .audio, mimeType: $0, assetId: id) }
        try check { ImageAssetMessageAttachment(type: .image, mimeType: $0, assetId: id) }
        try check { TenantAsset(assetId: id, mimeType: $0, sizeBytes: 3, state: .available,
                                createdAt: "2026-12-03T00:00:00Z", expiresAt: "2026-12-04T00:00:00Z") }
        try check { PublicProviderOffering(identifier: "provider:model", provider: "provider", model: "model",
                                           capabilities: [.imageInput], wireContract: "openai",
                                           executionLifecycle: .synchronousCompletion, outputTokenLimit: 512,
                                           reasoningEfforts: [], controls: [], limits: [], mediaLimits: [],
                                           domains: [.image], imageMimeTypes: .value(["image/png", $0])) }
    }

    func testTypedConsumerPreservesPresenceAndExactMoney() throws {
        let request = V2Request(messages: [.v2UserChatMessage(V2UserChatMessage(role: .user, content: "Hello"))], webSearch: .value(false), maxTokens: .value(256))
        let encoded = try JSONEncoder().encode(request)
        let decoded = try JSONDecoder().decode(V2Request.self, from: encoded)
        XCTAssertEqual(decoded.maxTokens, .value(256))
        XCTAssertEqual(decoded.webSearch, .value(false))
        XCTAssertEqual(decoded.model, .omitted)
        let usage = try JSONDecoder().decode(TypeSafeUsage.self, from: Data(#"{"input_tokens":null,"output_tokens":0}"#.utf8))
        XCTAssertEqual(usage.inputTokens, .null)
        let maximum = try JSONDecoder().decode(Int64.self, from: Data("9223372036854775807".utf8))
        XCTAssertEqual(maximum, Int64.max)
    }

    func testTypedMediaUnionPreservesModelOptionalProviderService() throws {
        let bytes = Data(#"{"capability":"audio.dictionary.create","provider":"elevenlabs","input":{"name":"Names","rules":[{"type":"alias","string_to_replace":"MPR","alias":"Marco Polo Research"}]},"controls":{}}"#.utf8)
        let request = try JSONDecoder().decode(MediaOperationRequest.self, from: bytes)
        guard case .providerDictionaryOperationRequest(let dictionary) = request else { return XCTFail("wrong media variant") }
        XCTAssertEqual(dictionary.provider, "elevenlabs")
        XCTAssertEqual(dictionary.input.name, "Names")
        XCTAssertEqual(try JSONDecoder().decode(JSONValue.self, from: JSONEncoder().encode(request)), try JSONDecoder().decode(JSONValue.self, from: bytes))
    }
    func testTypedAssetPreservesInt64Maximum() throws {
        let bytes = Data(#"{"asset_id":"ast_00000000000000000000000000000001","mime_type":"image/png","size_bytes":9223372036854775807,"state":"available","created_at":"2026-12-03T00:00:00Z","expires_at":"2026-12-04T00:00:00Z"}"#.utf8)
        let asset = try JSONDecoder().decode(TenantAsset.self, from: bytes)
        XCTAssertEqual(asset.sizeBytes, Int64.max)
        XCTAssertEqual(try JSONDecoder().decode(TenantAsset.self, from: JSONEncoder().encode(asset)).sizeBytes, Int64.max)
    }
    func testTypedResultPreservesStatusAndOriginalFailure() throws {
        let original = SDKResponse(status: 429, headers: ["retry-after": "2"], bytes: Data())
        let result = try GetV2StructuredRequestResult(response: original)
        XCTAssertEqual(result.response.bytes, original.bytes)
        XCTAssertEqual(result.response.retryAfter, "2")
        XCTAssertFalse(result.pending)
    }

    func testApplicationFailureKeepsItsTypedEnvelopeAndRawResponse() throws {
        let headers = ["content-type": "Application/JSON; charset=UTF-8", "retry-after": "2", "x-llm-proxy-request-id": "app-fixture"]
        let bytes = Data(#"{"error":{"source":"application","code":"application_resource_not_found","message":"Not Found","request_id":"app-fixture"}}"#.utf8)
        let raw = SDKResponse(status: 404, headers: headers, bytes: bytes)
        let result = try GetTenantAssetResult(response: raw)
        guard case .applicationFailure(let envelope) = result.representation else { return XCTFail("expected an application failure") }
        XCTAssertEqual(envelope.error.source, .application)
        XCTAssertEqual(envelope.error.code, .applicationResourceNotFound)
        XCTAssertEqual(envelope.error.message, "Not Found")
        XCTAssertEqual(envelope.error.requestId, "app-fixture")
        XCTAssertEqual(result.response.status, 404)
        XCTAssertEqual(result.response.bytes, bytes)
        XCTAssertEqual(result.response.headers, headers)
        guard case .json(let observed) = try result.observedBody() else { return XCTFail("expected JSON") }
        XCTAssertEqual(observed, try raw.json())

        let gatewayBytes = Data(#"{"error":{"code":"asset_not_found"}}"#.utf8)
        let gateway = try GetTenantAssetResult(response: SDKResponse(status: 404, headers: headers, bytes: gatewayBytes))
        guard case .status404ApplicationJson = gateway.representation else { return XCTFail("expected a gateway asset failure") }
        XCTAssertEqual(gateway.response.bytes, gatewayBytes)
    }

    func testTypedHeadFailurePreservesApplicationCodeWithoutABody() throws {
        let headers = ["content-type": "application/json", "x-llm-proxy-application-error-code": "application_operation_denied",
                       "x-llm-proxy-application-error-message": "Forbidden", "x-llm-proxy-request-id": "app-head-fixture"]
        let raw = SDKResponse(status: 403, headers: headers, bytes: Data())
        let result = try GetProviderDiagnosticsHeadersResult(response: raw)
        guard case .applicationFailure(let envelope) = result.representation else { return XCTFail("expected an application failure") }
        let failure = OperationHTTPFailure(operation: .getProviderDiagnosticsHeaders, result: result, response: raw)
        XCTAssertEqual(failure.code, "application_operation_denied")
        XCTAssertEqual(failure.requestID, "app-head-fixture")
        XCTAssertEqual(envelope.error.message, "Forbidden")
        XCTAssertEqual(failure.response.headers, headers)
        guard case .empty = try failure.observedBody() else { return XCTFail("HEAD has no body") }
        guard case .empty = try result.representation.observedBody() else { return XCTFail("HEAD representation has no body") }

        let gateway = SDKResponse(status: 403, headers: ["content-type": "application/json"], bytes: Data())
        let gatewayResult = try GetProviderDiagnosticsHeadersResult(response: gateway)
        guard case .statusdefaultEmpty = gatewayResult.representation else { return XCTFail("expected a bodyless gateway failure") }
    }

    func testRecoveryRequiresOriginalIdentityAndValidBounds() async throws {
        XCTAssertThrowsError(try RecoveryPolicy(maxReads: 0, timeoutMs: 50))
        XCTAssertThrowsError(try RecoveryPolicy(maxReads: 65, timeoutMs: 50))
        XCTAssertThrowsError(try RecoveryPolicy(maxReads: 1, timeoutMs: 0))
        let client = try Client(applicationURL: URL(string: "https://example.test")!, accessToken: { "token" })
        do {
            _ = try await client.recoverStatus(.native(.init(idempotencyKey: "original")), identity: "replacement", policy: RecoveryPolicy())
            XCTFail("changed identity accepted")
        } catch SDKError.invalidRequest(let message) { XCTAssertTrue(message.contains("original")) }
    }

    func testCompletionMetadataKeepsAbsentAndZeroMeasurements() throws {
        XCTAssertNil(SDKResponse(status: 200, headers: [:], bytes: Data()).completion)
        let response = SDKResponse(status: 200, headers: ["x-llm-proxy-resolved-model": "exact-model", "x-llm-proxy-request-tokens": "0", "x-llm-proxy-total-tokens": "9223372036854775807"], bytes: Data())
        XCTAssertEqual(response.completion?.resolvedModel, "exact-model")
        XCTAssertEqual(response.completion?.requestTokens, 0)
        XCTAssertEqual(response.completion?.totalTokens, Int64.max)
        XCTAssertNil(response.completion?.responseTokens)
    }

    func testRecoveryTimingHonorsNumericAndHTTPDateRetryAfter() {
        let epoch = Date(timeIntervalSince1970: 0)
        XCTAssertEqual(retryDelay("2", minimum: 25, now: epoch), 2000)
        XCTAssertEqual(retryDelay("Thu, 01 Jan 1970 00:00:02 GMT", minimum: 25, now: epoch), 2000)
        XCTAssertEqual(retryDelay("Thu, 01 Jan 1970 00:00:02 GMT", minimum: 25, now: Date(timeIntervalSince1970: 10)), 25)
        XCTAssertEqual(retryDelay("invalid", minimum: 25, now: epoch), 25)
    }
}
