import Foundation
import XCTest
@testable import LLMProxyClient

final class TypedTests: XCTestCase {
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
