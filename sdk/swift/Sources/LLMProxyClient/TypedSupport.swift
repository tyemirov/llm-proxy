import Foundation

/// Optional wire fields retain all three schema states.
public enum Presence<Value: Codable & Sendable & Equatable>: Sendable, Equatable {
    case omitted
    case null
    case value(Value)
}
public enum Nullable<Value: Codable & Sendable & Equatable>: Codable, Sendable, Equatable {
    case null
    case value(Value)
    public init(from decoder: any Decoder) throws {
        let container = try decoder.singleValueContainer()
        self = container.decodeNil() ? .null : .value(try container.decode(Value.self))
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.singleValueContainer()
        switch self { case .null: try container.encodeNil(); case .value(let value): try container.encode(value) }
    }
}
public struct JSONNull: Codable, Sendable, Equatable {
    public init() {}
    public init(from decoder: any Decoder) throws {
        guard try decoder.singleValueContainer().decodeNil() else { throw SDKError.invalidResponse("expected null") }
    }
    public func encode(to encoder: any Encoder) throws { var c = encoder.singleValueContainer(); try c.encodeNil() }
}
struct WireKey: CodingKey {
    let stringValue: String
    var intValue: Int? { nil }
    init(_ value: String) { stringValue = value }
    init?(stringValue: String) { self.init(stringValue) }
    init?(intValue: Int) { return nil }
}
extension KeyedDecodingContainer where Key == WireKey {
    func presence<T>(_ type: T.Type, _ key: String, nullable: Bool) throws -> Presence<T> {
        let k = WireKey(key)
        guard contains(k) else { return .omitted }
        if try decodeNil(forKey: k) {
            guard nullable else { throw SDKError.invalidResponse("\(key): null is not admitted by the schema") }
            return .null
        }
        return .value(try decode(type, forKey: k))
    }
}
extension KeyedEncodingContainer where Key == WireKey {
    mutating func encodePresence<T>(_ value: Presence<T>, _ key: String, nullable: Bool) throws {
        switch value {
        case .omitted: break
        case .null:
            guard nullable else { throw SDKError.invalidRequest("\(key): null is not admitted by the schema") }
            try encodeNil(forKey: WireKey(key))
        case .value(let value): try encode(value, forKey: WireKey(key))
        }
    }
}
func wireJSON<T: Encodable>(_ value: T) throws -> JSONValue { try JSONDecoder().decode(JSONValue.self, from: JSONEncoder().encode(value)) }
func wireParameter<T: Encodable>(_ value: T) throws -> String {
    let json = try wireJSON(value)
    switch json {
    case .string(let s): return s
    case .bool(let b): return b ? "true" : "false"
    case .number(let n): return NSDecimalNumber(decimal: n).stringValue
    default: throw SDKError.invalidRequest("parameter must be a scalar")
    }
}
public struct EmptyBody: Sendable, Equatable { public init() {} }
public enum ObservedBody: Sendable { case empty, json(JSONValue), text(String), binary(Data) }
public protocol TypedOperationResult: Sendable {
    var response: SDKResponse { get }
    func observedBody() throws -> ObservedBody
}
public protocol TypedHTTPFailure: Error {
    var response: SDKResponse { get }
    func observedBody() throws -> ObservedBody
}
public struct OperationHTTPFailure<Result: TypedOperationResult>: TypedHTTPFailure, Sendable {
    public func observedBody() throws -> ObservedBody { try result.observedBody() }
    public let operation: Operation
    public let result: Result
    public let response: SDKResponse
    public var code: String? { response.errorCode }
    public var requestID: String? { response.requestID }
    public var operationID: String? { response.operationID }
    public var retryAfter: String? { response.retryAfter }
}
public extension SDKResponse {
    var requestID: String? { headers["x-llm-proxy-request-id"] ?? identityField("proxy_request_id") ?? identityField("request_id") }
    var operationID: String? { identityField("operation_id") }
    private func identityField(_ field: String) -> String? {
        guard case .object(let object) = try? json() else { return nil }
        if case .string(let value)? = object[field] { return value }
        if case .object(let error)? = object["error"], case .string(let value)? = error[field] { return value }
        return nil
    }
    var errorCode: String? {
        if bytes.isEmpty { return decodeApplicationHeadFailure(self)?.error.code.rawValue }
        guard case .object(let object) = try? json() else { return nil }
        if case .object(let error)? = object["error"], case .string(let code)? = error["code"] { return code }
        if case .string(let code)? = object["code"] { return code }
        return nil
    }
}
/// The protocol returns buffered SSE after completion. Preserve events and original text separately.
public struct EventStream<Event: Codable & Sendable & Equatable>: Sendable {
    public struct Item: Sendable { public let event: String?; public let data: Event }
    public let original: String
    public let items: [Item]
    public let done: Bool
    public init(_ original: String) throws {
        self.original = original
        var items: [Item] = []; var done = false
        for block in original.replacingOccurrences(of: "\r\n", with: "\n").components(separatedBy: "\n\n") {
            var event: String?; var data: [String] = []
            for line in block.components(separatedBy: "\n") {
                if line.hasPrefix("event:") { event = String(line.dropFirst(6)).trimmingCharacters(in: .whitespaces) }
                if line.hasPrefix("data:") { data.append(String(line.dropFirst(5)).trimmingCharacters(in: .whitespaces)) }
            }
            guard !data.isEmpty else { continue }
            let payload = data.joined(separator: "\n")
            if payload == "[DONE]" { done = true; continue }
            items.append(Item(event: event, data: try JSONDecoder().decode(Event.self, from: Data(payload.utf8))))
        }
        self.items = items; self.done = done
    }
}
public struct MultipartFile: Sendable {
    public let filename: String
    public let contentType: String
    public let bytes: Data
    public init(filename: String, contentType: String, bytes: Data) { self.filename = filename; self.contentType = contentType; self.bytes = bytes }
    func part(_ name: String) -> MultipartPart { MultipartPart(name: name, filename: filename, contentType: contentType, bytes: bytes) }
}
public struct DictationMultipart: Sendable {
    public let audio: MultipartFile
    public init(audio: MultipartFile) { self.audio = audio }
    func parts() throws -> [MultipartPart] { [audio.part("audio")] }
}
public struct TranscriptionMultipart: Sendable {
    public let model: String
    public let file: MultipartFile
    public let responseFormat: String?
    public init(model: String, file: MultipartFile, responseFormat: String? = nil) { self.model = model; self.file = file; self.responseFormat = responseFormat }
    func parts() throws -> [MultipartPart] {
        var p = [MultipartPart(name: "model", bytes: Data(model.utf8)), file.part("file")]
        if let responseFormat { p.append(MultipartPart(name: "response_format", bytes: Data(responseFormat.utf8))) }
        return p
    }
}
public struct SystemOneMultipart: Sendable {
    public let request: TypeSafeSystemOneRequest
    public let images: [MultipartPart]
    public init(request: TypeSafeSystemOneRequest, images: [MultipartPart]) { self.request = request; self.images = images }
    func parts() throws -> [MultipartPart] { [MultipartPart(name: "request", contentType: "application/json", bytes: try JSONEncoder().encode(request))] + images }
}

public struct CompletionMetadata: Sendable, Equatable {
    public let requestID: String?
    public let resolvedProvider: String?
    public let resolvedModel: String?
    public let state: String?
    public let requestTokens: Int64?
    public let responseTokens: Int64?
    public let totalTokens: Int64?
}
public extension SDKResponse {
    var completion: CompletionMetadata? {
        let names = ["x-llm-proxy-request-id", "x-llm-proxy-resolved-provider", "x-llm-proxy-resolved-model", "x-llm-proxy-completion-state", "x-llm-proxy-request-tokens", "x-llm-proxy-response-tokens", "x-llm-proxy-total-tokens"]
        guard names.dropFirst().contains(where: { headers[$0] != nil }) else { return nil }
        return CompletionMetadata(requestID: headers[names[0]], resolvedProvider: headers[names[1]], resolvedModel: headers[names[2]], state: headers[names[3]], requestTokens: headers[names[4]].flatMap(Int64.init), responseTokens: headers[names[5]].flatMap(Int64.init), totalTokens: headers[names[6]].flatMap(Int64.init))
    }
}

public struct OperationTransportFailure: Error, Sendable {
    public let operation: Operation
    public let identity: String?
    public let code: Int
    public var cancelled: Bool { code == URLError.cancelled.rawValue }
}
