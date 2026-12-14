import Foundation
import XCTest
@testable import LLMProxyClient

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
        let input = SDKRequest(contentType: "audio/x-future", body: .bytes(data))
        let request = try await client.makeRequest(.uploadTenantAsset, input)
        XCTAssertEqual(request.value(forHTTPHeaderField: "Content-Type"), "audio/x-future")
        XCTAssertEqual(request.httpBody, data)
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
