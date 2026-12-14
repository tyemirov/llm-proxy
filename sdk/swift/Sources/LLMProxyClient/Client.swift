import Foundation

public indirect enum JSONValue: Codable, Sendable, Equatable {
    case null
    case bool(Bool)
    case number(Decimal)
    case string(String)
    case array([JSONValue])
    case object([String: JSONValue])

    public init(from decoder: any Decoder) throws {
        let container = try decoder.singleValueContainer()
        if container.decodeNil() { self = .null }
        else if let value = try? container.decode(Bool.self) { self = .bool(value) }
        else if let value = try? container.decode(Decimal.self) { self = .number(value) }
        else if let value = try? container.decode(String.self) { self = .string(value) }
        else if let value = try? container.decode([JSONValue].self) { self = .array(value) }
        else { self = .object(try container.decode([String: JSONValue].self)) }
    }

    public func encode(to encoder: any Encoder) throws {
        var container = encoder.singleValueContainer()
        switch self {
        case .null: try container.encodeNil()
        case .bool(let value): try container.encode(value)
        case .number(let value): try container.encode(value)
        case .string(let value): try container.encode(value)
        case .array(let value): try container.encode(value)
        case .object(let value): try container.encode(value)
        }
    }
}

public struct MultipartPart: Sendable {
    public let name: String
    public let filename: String?
    public let contentType: String?
    public let bytes: Data

    public init(name: String, filename: String? = nil, contentType: String? = nil, bytes: Data) {
        self.name = name
        self.filename = filename
        self.contentType = contentType
        self.bytes = bytes
    }
}

public enum SDKBody: Sendable {
    case json(JSONValue)
    case bytes(Data)
    case multipart([MultipartPart])
}

public struct SDKRequest: Sendable {
    public let path: [String: String]
    public let query: [String: String]
    public let headers: [String: String]
    public let contentType: String?
    public let body: SDKBody?

    public init(path: [String: String] = [:], query: [String: String] = [:],
                headers: [String: String] = [:], contentType: String? = nil, body: SDKBody? = nil) {
        self.path = path
        self.query = query
        self.headers = headers
        self.contentType = contentType
        self.body = body
    }
}

public struct SDKResponse: Sendable {
    public let status: Int
    public let headers: [String: String]
    public let bytes: Data

    public init(status: Int, headers: [String: String], bytes: Data) {
        self.status = status
        self.headers = headers
        self.bytes = bytes
    }

    public var pending: Bool { status == 202 }
    public var retryAfter: String? { headers["retry-after"] }

    public func text() throws -> String {
        guard let value = String(data: bytes, encoding: .utf8) else {
            throw SDKError.invalidResponse("response is not UTF-8")
        }
        return value
    }

    public func json() throws -> JSONValue {
        try JSONDecoder().decode(JSONValue.self, from: bytes)
    }
}

public enum SDKError: Error, Sendable, CustomStringConvertible {
    case invalidRequest(String)
    case invalidResponse(String)
    case http(SDKResponse)
    case transport(Int)

    public var description: String {
        switch self {
        case .invalidRequest(let subject): return "llm_proxy_sdk_invalid_request: \(subject)"
        case .invalidResponse(let subject): return "llm_proxy_sdk_invalid_response: \(subject)"
        case .http(let response): return "llm_proxy_sdk_http_failure: status=\(response.status)"
        case .transport(let code): return "llm_proxy_sdk_transport_failure: code=\(code)"
        }
    }
}

private struct Parameter: Decodable {
    let name: String
    let required: Bool
}

private struct OperationProfile: Decodable {
    struct Request: Decodable {
        let required: Bool
        let contentTypes: [String]
    }
    let method: String
    let path: String
    let pathParameters: [Parameter]
    let queryParameters: [Parameter]
    let requestHeaders: [Parameter]
    let request: Request?
}

public enum SDKContract {
    /// Return the generated OpenAPI operation and schema profile.
    public static func json() throws -> JSONValue {
        try JSONDecoder().decode(JSONValue.self, from: data())
    }

    fileprivate static func data() throws -> Data {
        guard let source = Bundle.module.url(forResource: "sdk-profile", withExtension: "json") else {
            throw SDKError.invalidResponse("SDK operation binding is unavailable")
        }
        return try Data(contentsOf: source)
    }
}

private struct Profile: Decodable {
    struct Application: Decodable { let prefix: String }
    let application: Application
    let operations: [String: OperationProfile]

    static func load() throws -> Profile {
        try JSONDecoder().decode(Profile.self, from: SDKContract.data())
    }
}

private final class RedirectGuard: NSObject, URLSessionTaskDelegate, @unchecked Sendable {
    func urlSession(_ session: URLSession, task: URLSessionTask,
                    willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest,
                    completionHandler: @escaping (URLRequest?) -> Void) {
        completionHandler(nil)
    }
}

public actor Client {
    private let applicationURL: URL
    private let accessToken: @Sendable () async throws -> String
    private let profile: Profile
    private let session: URLSession

    public init(applicationURL: URL, accessToken: @escaping @Sendable () async throws -> String) throws {
        try self.init(applicationURL: applicationURL, accessToken: accessToken, configuration: .ephemeral)
    }

    init(applicationURL: URL, accessToken: @escaping @Sendable () async throws -> String,
         configuration: URLSessionConfiguration) throws {
        guard ["https", "http"].contains(applicationURL.scheme),
              applicationURL.host != nil, applicationURL.user == nil, applicationURL.password == nil,
              applicationURL.query == nil, applicationURL.fragment == nil else {
            throw SDKError.invalidRequest("application URL must be an HTTP origin or mount path")
        }
        self.applicationURL = applicationURL
        self.accessToken = accessToken
        self.profile = try Profile.load()
        self.session = URLSession(configuration: configuration, delegate: RedirectGuard(), delegateQueue: nil)
    }

    public static func operationIDs() throws -> Set<String> {
        Set(try Profile.load().operations.keys)
    }

    func makeRequest(_ operation: Operation, _ input: SDKRequest) async throws -> URLRequest {
        guard let binding = profile.operations[operation.rawValue] else {
            throw SDKError.invalidRequest("operation has no SDK binding")
        }
        try validate(binding.pathParameters, input.path, "path")
        try validate(binding.queryParameters, input.query, "query")
        try validate(binding.requestHeaders, input.headers, "header")
        var resourcePath = binding.path
        var pathAllowed = CharacterSet.urlPathAllowed
        pathAllowed.remove(charactersIn: "/?#%")
        for (name, value) in input.path {
            guard !value.isEmpty, value != ".", value != "..",
                  let encoded = value.addingPercentEncoding(withAllowedCharacters: pathAllowed) else {
                throw SDKError.invalidRequest("invalid path value")
            }
            resourcePath = resourcePath.replacingOccurrences(of: "{\(name)}", with: encoded)
        }
        guard var components = URLComponents(url: applicationURL, resolvingAgainstBaseURL: false) else {
            throw SDKError.invalidRequest("invalid application URL")
        }
        let basePath = components.percentEncodedPath.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let mount = basePath.isEmpty ? "" : "/" + basePath
        components.percentEncodedPath = mount + profile.application.prefix + resourcePath
        if !input.query.isEmpty {
            components.queryItems = input.query.sorted(by: { $0.key < $1.key }).map { URLQueryItem(name: $0.key, value: $0.value) }
        }
        guard let url = components.url else { throw SDKError.invalidRequest("invalid resource URL") }
        let token = try await accessToken()
        guard !token.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              !token.contains("\r"), !token.contains("\n") else {
            throw SDKError.invalidRequest("application access token is empty or invalid")
        }
        var request = URLRequest(url: url)
        request.httpMethod = binding.method
        for (name, value) in input.headers { request.setValue(value, forHTTPHeaderField: name) }
        request.setValue("Bearer " + token, forHTTPHeaderField: "Authorization")
        if binding.request?.required == true && input.body == nil {
            throw SDKError.invalidRequest("operation requires a request body")
        }
        if let body = input.body {
            let contentType = input.contentType ?? {
                if case .json = body { return "application/json" }
                return ""
            }()
            guard !contentType.trimmingCharacters(in: .whitespaces).isEmpty,
                  contentType.utf8.allSatisfy({ $0 == 9 || ($0 >= 32 && $0 != 127) }),
                  let declared = binding.request?.contentTypes else {
                throw SDKError.invalidRequest("operation does not accept the request content type")
            }
            if operation != .uploadTenantAsset {
                let mediaType = contentType.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased()
                guard declared.contains(mediaType) else {
                    throw SDKError.invalidRequest("operation does not accept the request content type")
                }
            }
            request.setValue(contentType, forHTTPHeaderField: "Content-Type")
            switch body {
            case .json(let value): request.httpBody = try JSONEncoder().encode(value)
            case .bytes(let data): request.httpBody = data
            case .multipart(let parts):
                let boundary = "LLMProxy-" + UUID().uuidString
                request.setValue("multipart/form-data; boundary=" + boundary, forHTTPHeaderField: "Content-Type")
                request.httpBody = try multipart(parts, boundary)
            }
        }
        return request
    }

    public func call(_ operation: Operation, _ input: SDKRequest = SDKRequest()) async throws -> SDKResponse {
        let request = try await makeRequest(operation, input)
        do {
            let (bytes, rawResponse) = try await session.data(for: request)
            guard let response = rawResponse as? HTTPURLResponse else {
                throw SDKError.invalidResponse("transport did not return HTTP")
            }
            var headers: [String: String] = [:]
            for (name, value) in response.allHeaderFields {
                if let name = name as? String { headers[name.lowercased()] = String(describing: value) }
            }
            let result = SDKResponse(status: response.statusCode, headers: headers, bytes: bytes)
            guard (200..<300).contains(result.status) else { throw SDKError.http(result) }
            return result
        } catch let error as SDKError { throw error }
        catch let error as URLError { throw SDKError.transport(error.errorCode) }
        catch is CancellationError { throw SDKError.transport(URLError.cancelled.rawValue) }
        catch { throw SDKError.transport(URLError.unknown.rawValue) }
    }

    private func validate(_ parameters: [Parameter], _ supplied: [String: String], _ subject: String) throws {
        let allowed = Set(parameters.map { $0.name.lowercased() })
        let present = Set(supplied.keys.map { $0.lowercased() })
        guard present.isSubset(of: allowed) else { throw SDKError.invalidRequest("unknown \(subject) parameter") }
        for parameter in parameters where parameter.required && !present.contains(parameter.name.lowercased()) {
            throw SDKError.invalidRequest("missing \(subject) parameter \(parameter.name)")
        }
        guard supplied.allSatisfy({ !$0.key.contains("\r") && !$0.key.contains("\n") && !$0.value.contains("\r") && !$0.value.contains("\n") }) else {
            throw SDKError.invalidRequest("invalid \(subject) parameter")
        }
    }

    private func multipart(_ parts: [MultipartPart], _ boundary: String) throws -> Data {
        var result = Data()
        for part in parts {
            let fields = [part.name, part.filename ?? "", part.contentType ?? ""]
            guard !part.name.isEmpty, fields.allSatisfy({ !$0.contains("\r") && !$0.contains("\n") && !$0.contains("\"") }) else {
                throw SDKError.invalidRequest("invalid multipart metadata")
            }
            var disposition = "Content-Disposition: form-data; name=\"\(part.name)\""
            if let filename = part.filename { disposition += "; filename=\"\(filename)\"" }
            var header = "--\(boundary)\r\n" + disposition + "\r\n"
            if let contentType = part.contentType { header += "Content-Type: " + contentType + "\r\n" }
            result.append(Data((header + "\r\n").utf8))
            result.append(part.bytes)
            result.append(Data("\r\n".utf8))
        }
        result.append(Data("--\(boundary)--\r\n".utf8))
        return result
    }
}
