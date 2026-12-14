import Foundation
import XCTest
@testable import LLMProxyClient

private final class RejectedUpload: URLProtocol {
    static let body = Data(#"{"error":{"code":"asset_invalid"}}"#.utf8)

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        XCTAssertEqual(request.value(forHTTPHeaderField: "Content-Type"), "Audio/X-Future; profile=MixedCase")
        let response = HTTPURLResponse(url: request.url!, statusCode: 400, httpVersion: nil,
                                       headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Self.body)
        client?.urlProtocolDidFinishLoading(self)
    }
}

final class ClientTests: XCTestCase {
    func testConfigurationRejectsNonApplicationOrigins() throws {
        XCTAssertThrowsError(try Client(applicationURL: URL(string: "file:///tmp/sdk")!, accessToken: { "token" }))
        XCTAssertThrowsError(try Client(applicationURL: URL(string: "https://example.test?key=secret")!, accessToken: { "token" }))
    }

    func testProfileContainsAllOperations() throws {
        XCTAssertEqual(Operation.allCases.count, 32)
        XCTAssertEqual(try Client.operationIDs(), Set(Operation.allCases.map(\.rawValue)))
    }

    func testUploadPreservesNewMediaTypeAndBytes() async throws {
        let client = try Client(applicationURL: URL(string: "https://app.example")!, accessToken: { "token" })
        let data = Data([0, 255, 3])
        for declaration in ["Audio/X-Future; profile=MixedCase", "application/json", "invalid", "audio/wav, audio/mpeg", ";profile=MixedCase"] {
            let input = SDKRequest(contentType: declaration, body: .bytes(data))
            let request = try await client.makeRequest(.uploadTenantAsset, input)
            XCTAssertEqual(request.value(forHTTPHeaderField: "Content-Type"), declaration)
            XCTAssertEqual(request.httpBody, data)
        }
    }

    func testUploadReturnsGatewayRejection() async throws {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [RejectedUpload.self]
        let client = try Client(applicationURL: URL(string: "https://app.example")!,
                                accessToken: { "token" }, configuration: configuration)
        let input = SDKRequest(contentType: "Audio/X-Future; profile=MixedCase", body: .bytes(Data([0, 255, 3])))
        do {
            _ = try await client.call(.uploadTenantAsset, input)
            XCTFail("Expected gateway rejection")
        } catch SDKError.http(let response) {
            XCTAssertEqual(response.status, 400)
            XCTAssertEqual(response.bytes, RejectedUpload.body)
        }
    }

    func testContentTypeRequirements() async throws {
        let client = try Client(applicationURL: URL(string: "https://app.example")!, accessToken: { "token" })
        for declaration in ["", " \t ", "audio/wav\r\nX-Extra: value", "audio/wav\u{00}", "audio/wav\u{1f}", "audio/wav\u{7f}"] {
            do {
                _ = try await client.makeRequest(.uploadTenantAsset, SDKRequest(contentType: declaration, body: .bytes(Data([1]))))
                XCTFail("Accepted unsafe upload declaration")
            } catch SDKError.invalidRequest { }
        }
        do {
            _ = try await client.makeRequest(.postV2Messages, SDKRequest(contentType: "audio/x-future", body: .bytes(Data([1]))))
            XCTFail("Accepted a non-JSON message request")
        } catch SDKError.invalidRequest { }
    }

    func testMediaRecordsKeepUnfamiliarDeclarations() throws {
        let type = "Audio/X-Future; profile=MixedCase"
        let inline = AudioMessageAttachment(type: .audio, mimeType: type, data: "AP8D")
        let wire = try JSONEncoder().encode(inline)
        XCTAssertEqual(try JSONDecoder().decode(AudioMessageAttachment.self, from: wire), inline)
        let asset = try JSONDecoder().decode(TenantAsset.self, from: Data("""
            {"asset_id":"ast_0123456789abcdef0123456789abcdef","mime_type":"\(type)","size_bytes":3,
             "state":"available","created_at":"2026-08-11T10:00:00Z","expires_at":"2026-08-13T10:00:00Z"}
            """.utf8))
        XCTAssertEqual(asset.mimeType, type)
        let stored = AudioAssetMessageAttachment(type: .audio, mimeType: asset.mimeType, assetId: asset.assetId)
        XCTAssertEqual(try JSONDecoder().decode(AudioAssetMessageAttachment.self, from: JSONEncoder().encode(stored)), stored)
    }

    func testResponsePreservesExactBytesAndPendingMetadata() throws {
        let response = SDKResponse(status: 202, headers: ["retry-after": "2"], bytes: Data([0, 255, 3]))
        XCTAssertEqual(response.bytes, Data([0, 255, 3]))
        XCTAssertTrue(response.pending)
        XCTAssertEqual(response.retryAfter, "2")
    }

    func testCanonicalInt64BoundsRemainExact() throws {
        let input = Data(#"{"minimum":-9223372036854775808,"maximum":9223372036854775807}"#.utf8)
        let response = SDKResponse(status: 200, headers: [:], bytes: input)
        let value = try response.json()
        XCTAssertEqual(value, .object([
            "minimum": .number(Decimal(string: "-9223372036854775808")!),
            "maximum": .number(Decimal(string: "9223372036854775807")!)
        ]))
        let encoded = try JSONEncoder().encode(value)
        let reparsed = try JSONDecoder().decode(JSONValue.self, from: encoded)
        XCTAssertEqual(reparsed, value)
        let output = String(decoding: encoded, as: UTF8.self)
        XCTAssertTrue(output.contains("-9223372036854775808"))
        XCTAssertTrue(output.contains("9223372036854775807"))
    }
}
