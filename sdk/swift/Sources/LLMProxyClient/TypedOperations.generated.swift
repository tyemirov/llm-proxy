// Generated from OpenAPI by sdk/swift/generate-models.mjs. Do not edit.
import Foundation

func decodeApplicationHeadFailure(_ response: SDKResponse) -> ApplicationErrorEnvelope? {
    guard response.status >= 400, response.bytes.isEmpty,
          let codeHeader = response.headers["x-llm-proxy-application-error-code"],
          let code = ApplicationErrorCode(rawValue: codeHeader),
          let message = response.headers["x-llm-proxy-application-error-message"], !message.isEmpty,
          let requestID = response.headers["x-llm-proxy-request-id"], !requestID.isEmpty else { return nil }
    return ApplicationErrorEnvelope(error: .init(source: .application, code: code, message: message, requestId: requestID))
}

public struct CancelTenantMediaOperationRequest: Sendable {
    public var `operationId`: String
    public init(`operationId`: String) {
        self.`operationId` = `operationId`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["operation_id"] = try wireParameter(`operationId`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum CancelTenantMediaOperationRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(MediaOperation)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status404ApplicationJson(MediaOperationErrorEnvelope)
    case status422ApplicationJson(MediaOperationErrorEnvelope)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status422ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct CancelTenantMediaOperationResult: TypedOperationResult {
    public let representation: CancelTenantMediaOperationRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(MediaOperation.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(MediaOperationErrorEnvelope.self, from: response.bytes))
        case (422, "application/json"): representation = .status422ApplicationJson(try JSONDecoder().decode(MediaOperationErrorEnvelope.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("cancelTenantMediaOperation: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func cancelTenantMediaOperation(_ input: CancelTenantMediaOperationRequest) async throws -> CancelTenantMediaOperationResult {
        let response: SDKResponse
        do { response = try await call(.cancelTenantMediaOperation, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .cancelTenantMediaOperation, identity: input.operationId, code: code) }
        let result = try CancelTenantMediaOperationResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .cancelTenantMediaOperation, result: result, response: response) }
        return result
    }
}

public enum CreateChatCompletionBody: Sendable {
    case `applicationJson`(OpenAIChatRequest)
    func wire() throws -> (String, SDKBody) {
        switch self {
        case .`applicationJson`(let value): return ("application/json", .json(try wireJSON(value)))
        }
    }
}

public struct CreateChatCompletionRequest: Sendable {
    public var `idempotencyKey`: String?
    public var `xLLMProxyRequestTimeoutSeconds`: Int64?
    public var body: CreateChatCompletionBody
    public init(`idempotencyKey`: String? = nil, `xLLMProxyRequestTimeoutSeconds`: Int64? = nil, body: CreateChatCompletionBody) {
        self.`idempotencyKey` = `idempotencyKey`
        self.`xLLMProxyRequestTimeoutSeconds` = `xLLMProxyRequestTimeoutSeconds`
        self.body = body
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        if let value = `idempotencyKey` { headers["Idempotency-Key"] = try wireParameter(value) }
        if let value = `xLLMProxyRequestTimeoutSeconds` { headers["X-LLM-Proxy-Request-Timeout-Seconds"] = try wireParameter(value) }
        let (contentType, payload) = try body.wire()
        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)
    }
}

public enum CreateChatCompletionRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(OpenAIChatCompletion)
    case status200TextEventStream(EventStream<OpenAIChatChunk>)
    case status202ApplicationJson(StructuredRequestStatus)
    case status400ApplicationJson(OpenAIError)
    case status401ApplicationJson(OpenAIError)
    case status402ApplicationJson(OpenAIError)
    case status403ApplicationJson(OpenAIError)
    case status405ApplicationJson(OpenAIError)
    case status409ApplicationJson(OpenAIError)
    case status410ApplicationJson(OpenAIError)
    case status413ApplicationJson(OpenAIError)
    case status415ApplicationJson(OpenAIError)
    case status429ApplicationJson(OpenAIError)
    case status499ApplicationJson(OpenAIError)
    case status502ApplicationJson(OpenAIError)
    case status503ApplicationJson(OpenAIError)
    case status504ApplicationJson(OpenAIError)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status200TextEventStream(let value): return .text(value.original)
        case .status202ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status401ApplicationJson(let value): return .json(try wireJSON(value))
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status405ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status413ApplicationJson(let value): return .json(try wireJSON(value))
        case .status415ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status499ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        case .status504ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct CreateChatCompletionResult: TypedOperationResult {
    public let representation: CreateChatCompletionRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(OpenAIChatCompletion.self, from: response.bytes))
        case (200, "text/event-stream"): representation = .status200TextEventStream(try EventStream<OpenAIChatChunk>(response.text()))
        case (202, "application/json"): representation = .status202ApplicationJson(try JSONDecoder().decode(StructuredRequestStatus.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (401, "application/json"): representation = .status401ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (405, "application/json"): representation = .status405ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (413, "application/json"): representation = .status413ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (415, "application/json"): representation = .status415ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (499, "application/json"): representation = .status499ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (504, "application/json"): representation = .status504ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("createChatCompletion: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func createChatCompletion(_ input: CreateChatCompletionRequest) async throws -> CreateChatCompletionResult {
        let response: SDKResponse
        do { response = try await call(.createChatCompletion, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .createChatCompletion, identity: input.idempotencyKey, code: code) }
        let result = try CreateChatCompletionResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .createChatCompletion, result: result, response: response) }
        return result
    }
}

public enum CreateFinancialQuoteBody: Sendable {
    case `applicationJson`(FinancialQuoteInput)
    func wire() throws -> (String, SDKBody) {
        switch self {
        case .`applicationJson`(let value): return ("application/json", .json(try wireJSON(value)))
        }
    }
}

public struct CreateFinancialQuoteRequest: Sendable {
    public var `idempotencyKey`: String
    public var body: CreateFinancialQuoteBody
    public init(`idempotencyKey`: String, body: CreateFinancialQuoteBody) {
        self.`idempotencyKey` = `idempotencyKey`
        self.body = body
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        headers["Idempotency-Key"] = try wireParameter(`idempotencyKey`)
        let (contentType, payload) = try body.wire()
        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)
    }
}

public enum CreateFinancialQuoteRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(FinancialQuote)
    case status201ApplicationJson(FinancialQuote)
    case status400ApplicationJson(FinancialQuoteError)
    case status402ApplicationJson(FinancialQuoteError)
    case status403ApplicationJson([String: JSONValue])
    case status403TextPlain(String)
    case status404ApplicationJson(FinancialQuoteError)
    case status409ApplicationJson(FinancialQuoteError)
    case status410ApplicationJson(FinancialQuoteError)
    case status429ApplicationJson(FinancialQuoteError)
    case status502ApplicationJson(FinancialQuoteError)
    case status503ApplicationJson(FinancialQuoteError)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status201ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct CreateFinancialQuoteResult: TypedOperationResult {
    public let representation: CreateFinancialQuoteRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(FinancialQuote.self, from: response.bytes))
        case (201, "application/json"): representation = .status201ApplicationJson(try JSONDecoder().decode(FinancialQuote.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode([String: JSONValue].self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("createFinancialQuote: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func createFinancialQuote(_ input: CreateFinancialQuoteRequest) async throws -> CreateFinancialQuoteResult {
        let response: SDKResponse
        do { response = try await call(.createFinancialQuote, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .createFinancialQuote, identity: input.idempotencyKey, code: code) }
        let result = try CreateFinancialQuoteResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .createFinancialQuote, result: result, response: response) }
        return result
    }
}

public enum CreateQuotedExecutionBody: Sendable {
    case `applicationJson`(FinancialQuoteInput)
    func wire() throws -> (String, SDKBody) {
        switch self {
        case .`applicationJson`(let value): return ("application/json", .json(try wireJSON(value)))
        }
    }
}

public struct CreateQuotedExecutionRequest: Sendable {
    public var `quoteId`: String
    public var body: CreateQuotedExecutionBody
    public init(`quoteId`: String, body: CreateQuotedExecutionBody) {
        self.`quoteId` = `quoteId`
        self.body = body
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["quote_id"] = try wireParameter(`quoteId`)
        let (contentType, payload) = try body.wire()
        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)
    }
}

public enum CreateQuotedExecutionRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(JSONValue)
    case status202ApplicationJson(CreateQuotedExecutionStatus202JSON)
    case status400ApplicationJson(FinancialQuoteError)
    case status402ApplicationJson(FinancialQuoteError)
    case status403ApplicationJson([String: JSONValue])
    case status403TextPlain(String)
    case status404ApplicationJson(FinancialQuoteError)
    case status409ApplicationJson(FinancialQuoteError)
    case status410ApplicationJson(FinancialQuoteError)
    case status429ApplicationJson(FinancialQuoteError)
    case status502ApplicationJson(FinancialQuoteError)
    case status503ApplicationJson(FinancialQuoteError)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status202ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct CreateQuotedExecutionResult: TypedOperationResult {
    public let representation: CreateQuotedExecutionRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(JSONValue.self, from: response.bytes))
        case (202, "application/json"): representation = .status202ApplicationJson(try JSONDecoder().decode(CreateQuotedExecutionStatus202JSON.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode([String: JSONValue].self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("createQuotedExecution: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func createQuotedExecution(_ input: CreateQuotedExecutionRequest) async throws -> CreateQuotedExecutionResult {
        let response: SDKResponse
        do { response = try await call(.createQuotedExecution, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .createQuotedExecution, identity: input.quoteId, code: code) }
        let result = try CreateQuotedExecutionResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .createQuotedExecution, result: result, response: response) }
        return result
    }
}

public enum CreateResponseBody: Sendable {
    case `applicationJson`(OpenAIResponsesRequest)
    func wire() throws -> (String, SDKBody) {
        switch self {
        case .`applicationJson`(let value): return ("application/json", .json(try wireJSON(value)))
        }
    }
}

public struct CreateResponseRequest: Sendable {
    public var `idempotencyKey`: String?
    public var `xLLMProxyRequestTimeoutSeconds`: Int64?
    public var body: CreateResponseBody
    public init(`idempotencyKey`: String? = nil, `xLLMProxyRequestTimeoutSeconds`: Int64? = nil, body: CreateResponseBody) {
        self.`idempotencyKey` = `idempotencyKey`
        self.`xLLMProxyRequestTimeoutSeconds` = `xLLMProxyRequestTimeoutSeconds`
        self.body = body
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        if let value = `idempotencyKey` { headers["Idempotency-Key"] = try wireParameter(value) }
        if let value = `xLLMProxyRequestTimeoutSeconds` { headers["X-LLM-Proxy-Request-Timeout-Seconds"] = try wireParameter(value) }
        let (contentType, payload) = try body.wire()
        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)
    }
}

public enum CreateResponseRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(OpenAIResponse)
    case status200TextEventStream(EventStream<OpenAIResponseEvent>)
    case status202ApplicationJson(StructuredRequestStatus)
    case status400ApplicationJson(OpenAIError)
    case status401ApplicationJson(OpenAIError)
    case status402ApplicationJson(OpenAIError)
    case status403ApplicationJson(OpenAIError)
    case status405ApplicationJson(OpenAIError)
    case status409ApplicationJson(OpenAIError)
    case status410ApplicationJson(OpenAIError)
    case status413ApplicationJson(OpenAIError)
    case status415ApplicationJson(OpenAIError)
    case status429ApplicationJson(OpenAIError)
    case status499ApplicationJson(OpenAIError)
    case status502ApplicationJson(OpenAIError)
    case status503ApplicationJson(OpenAIError)
    case status504ApplicationJson(OpenAIError)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status200TextEventStream(let value): return .text(value.original)
        case .status202ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status401ApplicationJson(let value): return .json(try wireJSON(value))
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status405ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status413ApplicationJson(let value): return .json(try wireJSON(value))
        case .status415ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status499ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        case .status504ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct CreateResponseResult: TypedOperationResult {
    public let representation: CreateResponseRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(OpenAIResponse.self, from: response.bytes))
        case (200, "text/event-stream"): representation = .status200TextEventStream(try EventStream<OpenAIResponseEvent>(response.text()))
        case (202, "application/json"): representation = .status202ApplicationJson(try JSONDecoder().decode(StructuredRequestStatus.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (401, "application/json"): representation = .status401ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (405, "application/json"): representation = .status405ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (413, "application/json"): representation = .status413ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (415, "application/json"): representation = .status415ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (499, "application/json"): representation = .status499ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (504, "application/json"): representation = .status504ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("createResponse: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func createResponse(_ input: CreateResponseRequest) async throws -> CreateResponseResult {
        let response: SDKResponse
        do { response = try await call(.createResponse, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .createResponse, identity: input.idempotencyKey, code: code) }
        let result = try CreateResponseResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .createResponse, result: result, response: response) }
        return result
    }
}

public enum CreateTenantMediaOperationBody: Sendable {
    case `applicationJson`(MediaOperationRequest)
    func wire() throws -> (String, SDKBody) {
        switch self {
        case .`applicationJson`(let value): return ("application/json", .json(try wireJSON(value)))
        }
    }
}

public struct CreateTenantMediaOperationRequest: Sendable {
    public var `idempotencyKey`: String
    public var body: CreateTenantMediaOperationBody
    public init(`idempotencyKey`: String, body: CreateTenantMediaOperationBody) {
        self.`idempotencyKey` = `idempotencyKey`
        self.body = body
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        headers["Idempotency-Key"] = try wireParameter(`idempotencyKey`)
        let (contentType, payload) = try body.wire()
        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)
    }
}

public enum CreateTenantMediaOperationRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(MediaOperation)
    case status202ApplicationJson(MediaOperation)
    case status400ApplicationJson(MediaOperationErrorEnvelope)
    case status402ApplicationJson(MediaOperationErrorEnvelope)
    case status403ApplicationJson(MediaOperationErrorEnvelope)
    case status403TextPlain(String)
    case status409ApplicationJson(MediaOperationErrorEnvelope)
    case status410ApplicationJson(MediaOperationExpired)
    case status422ApplicationJson(MediaOperationErrorEnvelope)
    case status429ApplicationJson(MediaOperationErrorEnvelope)
    case status500ApplicationJson(MediaOperationErrorEnvelope)
    case status503ApplicationJson(MediaOperationErrorEnvelope)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status202ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status422ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status500ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct CreateTenantMediaOperationResult: TypedOperationResult {
    public let representation: CreateTenantMediaOperationRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(MediaOperation.self, from: response.bytes))
        case (202, "application/json"): representation = .status202ApplicationJson(try JSONDecoder().decode(MediaOperation.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(MediaOperationErrorEnvelope.self, from: response.bytes))
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(MediaOperationErrorEnvelope.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(MediaOperationErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(MediaOperationErrorEnvelope.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(MediaOperationExpired.self, from: response.bytes))
        case (422, "application/json"): representation = .status422ApplicationJson(try JSONDecoder().decode(MediaOperationErrorEnvelope.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(MediaOperationErrorEnvelope.self, from: response.bytes))
        case (500, "application/json"): representation = .status500ApplicationJson(try JSONDecoder().decode(MediaOperationErrorEnvelope.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(MediaOperationErrorEnvelope.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("createTenantMediaOperation: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func createTenantMediaOperation(_ input: CreateTenantMediaOperationRequest) async throws -> CreateTenantMediaOperationResult {
        let response: SDKResponse
        do { response = try await call(.createTenantMediaOperation, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .createTenantMediaOperation, identity: input.idempotencyKey, code: code) }
        let result = try CreateTenantMediaOperationResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .createTenantMediaOperation, result: result, response: response) }
        return result
    }
}

public enum CreateTranscriptionBody: Sendable {
    case `multipartFormData`(TranscriptionMultipart)
    func wire() throws -> (String, SDKBody) {
        switch self {
        case .`multipartFormData`(let value): return ("multipart/form-data", .multipart(try value.parts()))
        }
    }
}

public struct CreateTranscriptionRequest: Sendable {
    public var `idempotencyKey`: String?
    public var `xLLMProxyRequestTimeoutSeconds`: Int64?
    public var body: CreateTranscriptionBody
    public init(`idempotencyKey`: String? = nil, `xLLMProxyRequestTimeoutSeconds`: Int64? = nil, body: CreateTranscriptionBody) {
        self.`idempotencyKey` = `idempotencyKey`
        self.`xLLMProxyRequestTimeoutSeconds` = `xLLMProxyRequestTimeoutSeconds`
        self.body = body
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        if let value = `idempotencyKey` { headers["Idempotency-Key"] = try wireParameter(value) }
        if let value = `xLLMProxyRequestTimeoutSeconds` { headers["X-LLM-Proxy-Request-Timeout-Seconds"] = try wireParameter(value) }
        let (contentType, payload) = try body.wire()
        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)
    }
}

public enum CreateTranscriptionRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(DictationResponse)
    case status202ApplicationJson(StructuredRequestStatus)
    case status400ApplicationJson(OpenAIError)
    case status401ApplicationJson(OpenAIError)
    case status402ApplicationJson(OpenAIError)
    case status403ApplicationJson(OpenAIError)
    case status405ApplicationJson(OpenAIError)
    case status409ApplicationJson(OpenAIError)
    case status410ApplicationJson(OpenAIError)
    case status413ApplicationJson(OpenAIError)
    case status415ApplicationJson(OpenAIError)
    case status429ApplicationJson(OpenAIError)
    case status499ApplicationJson(OpenAIError)
    case status502ApplicationJson(OpenAIError)
    case status503ApplicationJson(OpenAIError)
    case status504ApplicationJson(OpenAIError)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status202ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status401ApplicationJson(let value): return .json(try wireJSON(value))
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status405ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status413ApplicationJson(let value): return .json(try wireJSON(value))
        case .status415ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status499ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        case .status504ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct CreateTranscriptionResult: TypedOperationResult {
    public let representation: CreateTranscriptionRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(DictationResponse.self, from: response.bytes))
        case (202, "application/json"): representation = .status202ApplicationJson(try JSONDecoder().decode(StructuredRequestStatus.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (401, "application/json"): representation = .status401ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (405, "application/json"): representation = .status405ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (413, "application/json"): representation = .status413ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (415, "application/json"): representation = .status415ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (499, "application/json"): representation = .status499ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (504, "application/json"): representation = .status504ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("createTranscription: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func createTranscription(_ input: CreateTranscriptionRequest) async throws -> CreateTranscriptionResult {
        let response: SDKResponse
        do { response = try await call(.createTranscription, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .createTranscription, identity: input.idempotencyKey, code: code) }
        let result = try CreateTranscriptionResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .createTranscription, result: result, response: response) }
        return result
    }
}

public struct DeleteTenantAssetRequest: Sendable {
    public var `assetId`: String
    public init(`assetId`: String) {
        self.`assetId` = `assetId`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["asset_id"] = try wireParameter(`assetId`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum DeleteTenantAssetRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status204Empty(EmptyBody)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status404ApplicationJson(AssetErrorEnvelope)
    case status410ApplicationJson(AssetErrorEnvelope)
    case status500ApplicationJson(AssetErrorEnvelope)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status204Empty: return .empty
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status500ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct DeleteTenantAssetResult: TypedOperationResult {
    public let representation: DeleteTenantAssetRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (204, _): representation = .status204Empty(EmptyBody())
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        case (500, "application/json"): representation = .status500ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("deleteTenantAsset: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func deleteTenantAsset(_ input: DeleteTenantAssetRequest) async throws -> DeleteTenantAssetResult {
        let response: SDKResponse
        do { response = try await call(.deleteTenantAsset, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .deleteTenantAsset, identity: nil, code: code) }
        let result = try DeleteTenantAssetResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .deleteTenantAsset, result: result, response: response) }
        return result
    }
}

public struct DownloadTenantAssetRequest: Sendable {
    public var `assetId`: String
    public init(`assetId`: String) {
        self.`assetId` = `assetId`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["asset_id"] = try wireParameter(`assetId`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum DownloadTenantAssetRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(Data)
    case status200ApplicationOctetStream(Data)
    case status200ApplicationXSubrip(Data)
    case status200AudioFlac(Data)
    case status200AudioM4a(Data)
    case status200AudioMp4(Data)
    case status200AudioMpeg(Data)
    case status200AudioOgg(Data)
    case status200AudioWav(Data)
    case status200ImageJpeg(Data)
    case status200ImagePng(Data)
    case status200ImageWebp(Data)
    case status200VideoMp4(Data)
    case status200VideoWebm(Data)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status404ApplicationJson(AssetErrorEnvelope)
    case status410ApplicationJson(AssetErrorEnvelope)
    case status499Empty(EmptyBody)
    case status500ApplicationJson(AssetErrorEnvelope)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .binary(value)
        case .status200ApplicationOctetStream(let value): return .binary(value)
        case .status200ApplicationXSubrip(let value): return .binary(value)
        case .status200AudioFlac(let value): return .binary(value)
        case .status200AudioM4a(let value): return .binary(value)
        case .status200AudioMp4(let value): return .binary(value)
        case .status200AudioMpeg(let value): return .binary(value)
        case .status200AudioOgg(let value): return .binary(value)
        case .status200AudioWav(let value): return .binary(value)
        case .status200ImageJpeg(let value): return .binary(value)
        case .status200ImagePng(let value): return .binary(value)
        case .status200ImageWebp(let value): return .binary(value)
        case .status200VideoMp4(let value): return .binary(value)
        case .status200VideoWebm(let value): return .binary(value)
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status499Empty: return .empty
        case .status500ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct DownloadTenantAssetResult: TypedOperationResult {
    public let representation: DownloadTenantAssetRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(response.bytes)
        case (200, "application/octet-stream"): representation = .status200ApplicationOctetStream(response.bytes)
        case (200, "application/x-subrip"): representation = .status200ApplicationXSubrip(response.bytes)
        case (200, "audio/flac"): representation = .status200AudioFlac(response.bytes)
        case (200, "audio/m4a"): representation = .status200AudioM4a(response.bytes)
        case (200, "audio/mp4"): representation = .status200AudioMp4(response.bytes)
        case (200, "audio/mpeg"): representation = .status200AudioMpeg(response.bytes)
        case (200, "audio/ogg"): representation = .status200AudioOgg(response.bytes)
        case (200, "audio/wav"): representation = .status200AudioWav(response.bytes)
        case (200, "image/jpeg"): representation = .status200ImageJpeg(response.bytes)
        case (200, "image/png"): representation = .status200ImagePng(response.bytes)
        case (200, "image/webp"): representation = .status200ImageWebp(response.bytes)
        case (200, "video/mp4"): representation = .status200VideoMp4(response.bytes)
        case (200, "video/webm"): representation = .status200VideoWebm(response.bytes)
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        case (499, _): representation = .status499Empty(EmptyBody())
        case (500, "application/json"): representation = .status500ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("downloadTenantAsset: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func downloadTenantAsset(_ input: DownloadTenantAssetRequest) async throws -> DownloadTenantAssetResult {
        let response: SDKResponse
        do { response = try await call(.downloadTenantAsset, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .downloadTenantAsset, identity: nil, code: code) }
        let result = try DownloadTenantAssetResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .downloadTenantAsset, result: result, response: response) }
        return result
    }
}

public struct GetApplicationFinancialRequestRequest: Sendable {
    public var `requestId`: String
    public init(`requestId`: String) {
        self.`requestId` = `requestId`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["request_id"] = try wireParameter(`requestId`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetApplicationFinancialRequestRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(ApplicationFinancialRequest)
    case status400Empty(EmptyBody)
    case status403Empty(EmptyBody)
    case status404Empty(EmptyBody)
    case status405Empty(EmptyBody)
    case status503Empty(EmptyBody)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400Empty: return .empty
        case .status403Empty: return .empty
        case .status404Empty: return .empty
        case .status405Empty: return .empty
        case .status503Empty: return .empty
        }
    }
}

public struct GetApplicationFinancialRequestResult: TypedOperationResult {
    public let representation: GetApplicationFinancialRequestRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(ApplicationFinancialRequest.self, from: response.bytes))
        case (400, _): representation = .status400Empty(EmptyBody())
        case (403, _): representation = .status403Empty(EmptyBody())
        case (404, _): representation = .status404Empty(EmptyBody())
        case (405, _): representation = .status405Empty(EmptyBody())
        case (503, _): representation = .status503Empty(EmptyBody())
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getApplicationFinancialRequest: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getApplicationFinancialRequest(_ input: GetApplicationFinancialRequestRequest) async throws -> GetApplicationFinancialRequestResult {
        let response: SDKResponse
        do { response = try await call(.getApplicationFinancialRequest, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getApplicationFinancialRequest, identity: nil, code: code) }
        let result = try GetApplicationFinancialRequestResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getApplicationFinancialRequest, result: result, response: response) }
        return result
    }
}

public struct GetApplicationFinancialRequestByIdempotencyRequest: Sendable {
    public var `idempotencyKey`: String
    public init(`idempotencyKey`: String) {
        self.`idempotencyKey` = `idempotencyKey`
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        headers["Idempotency-Key"] = try wireParameter(`idempotencyKey`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetApplicationFinancialRequestByIdempotencyRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(ApplicationFinancialRequest)
    case status400Empty(EmptyBody)
    case status403Empty(EmptyBody)
    case status404Empty(EmptyBody)
    case status405Empty(EmptyBody)
    case status503Empty(EmptyBody)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400Empty: return .empty
        case .status403Empty: return .empty
        case .status404Empty: return .empty
        case .status405Empty: return .empty
        case .status503Empty: return .empty
        }
    }
}

public struct GetApplicationFinancialRequestByIdempotencyResult: TypedOperationResult {
    public let representation: GetApplicationFinancialRequestByIdempotencyRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(ApplicationFinancialRequest.self, from: response.bytes))
        case (400, _): representation = .status400Empty(EmptyBody())
        case (403, _): representation = .status403Empty(EmptyBody())
        case (404, _): representation = .status404Empty(EmptyBody())
        case (405, _): representation = .status405Empty(EmptyBody())
        case (503, _): representation = .status503Empty(EmptyBody())
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getApplicationFinancialRequestByIdempotency: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getApplicationFinancialRequestByIdempotency(_ input: GetApplicationFinancialRequestByIdempotencyRequest) async throws -> GetApplicationFinancialRequestByIdempotencyResult {
        let response: SDKResponse
        do { response = try await call(.getApplicationFinancialRequestByIdempotency, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getApplicationFinancialRequestByIdempotency, identity: input.idempotencyKey, code: code) }
        let result = try GetApplicationFinancialRequestByIdempotencyResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getApplicationFinancialRequestByIdempotency, result: result, response: response) }
        return result
    }
}

public struct GetFinancialQuoteRequest: Sendable {
    public var `quoteId`: String
    public init(`quoteId`: String) {
        self.`quoteId` = `quoteId`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["quote_id"] = try wireParameter(`quoteId`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetFinancialQuoteRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(FinancialQuote)
    case status400ApplicationJson(FinancialQuoteError)
    case status402ApplicationJson(FinancialQuoteError)
    case status403ApplicationJson([String: JSONValue])
    case status403TextPlain(String)
    case status404ApplicationJson(FinancialQuoteError)
    case status409ApplicationJson(FinancialQuoteError)
    case status410ApplicationJson(FinancialQuoteError)
    case status429ApplicationJson(FinancialQuoteError)
    case status502ApplicationJson(FinancialQuoteError)
    case status503ApplicationJson(FinancialQuoteError)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct GetFinancialQuoteResult: TypedOperationResult {
    public let representation: GetFinancialQuoteRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(FinancialQuote.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode([String: JSONValue].self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getFinancialQuote: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getFinancialQuote(_ input: GetFinancialQuoteRequest) async throws -> GetFinancialQuoteResult {
        let response: SDKResponse
        do { response = try await call(.getFinancialQuote, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getFinancialQuote, identity: input.quoteId, code: code) }
        let result = try GetFinancialQuoteResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getFinancialQuote, result: result, response: response) }
        return result
    }
}

public struct GetFinancialQuoteByKeyRequest: Sendable {
    public var `idempotencyKey`: String
    public init(`idempotencyKey`: String) {
        self.`idempotencyKey` = `idempotencyKey`
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        headers["Idempotency-Key"] = try wireParameter(`idempotencyKey`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetFinancialQuoteByKeyRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(FinancialQuote)
    case status400ApplicationJson(FinancialQuoteError)
    case status402ApplicationJson(FinancialQuoteError)
    case status403ApplicationJson([String: JSONValue])
    case status403TextPlain(String)
    case status404ApplicationJson(FinancialQuoteError)
    case status409ApplicationJson(FinancialQuoteError)
    case status410ApplicationJson(FinancialQuoteError)
    case status429ApplicationJson(FinancialQuoteError)
    case status502ApplicationJson(FinancialQuoteError)
    case status503ApplicationJson(FinancialQuoteError)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct GetFinancialQuoteByKeyResult: TypedOperationResult {
    public let representation: GetFinancialQuoteByKeyRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(FinancialQuote.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode([String: JSONValue].self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getFinancialQuoteByKey: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getFinancialQuoteByKey(_ input: GetFinancialQuoteByKeyRequest) async throws -> GetFinancialQuoteByKeyResult {
        let response: SDKResponse
        do { response = try await call(.getFinancialQuoteByKey, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getFinancialQuoteByKey, identity: input.idempotencyKey, code: code) }
        let result = try GetFinancialQuoteByKeyResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getFinancialQuoteByKey, result: result, response: response) }
        return result
    }
}

public struct GetProviderDiagnosticsRequest: Sendable {
    public var `provider`: String
    public var `xLLMProxyRequestTimeoutSeconds`: Int64?
    public init(`provider`: String, `xLLMProxyRequestTimeoutSeconds`: Int64? = nil) {
        self.`provider` = `provider`
        self.`xLLMProxyRequestTimeoutSeconds` = `xLLMProxyRequestTimeoutSeconds`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        path["provider"] = try wireParameter(`provider`)
        if let value = `xLLMProxyRequestTimeoutSeconds` { headers["X-LLM-Proxy-Request-Timeout-Seconds"] = try wireParameter(value) }
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetProviderDiagnosticsRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(ProviderDiagnostics)
    case status400ApplicationJson(GetProviderDiagnosticsStatus400JSON)
    case status400TextPlain(String)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status404ApplicationJson(GetProviderDiagnosticsStatus404JSON)
    case status405ApplicationJson(GetProviderDiagnosticsStatus405JSON)
    case status500ApplicationJson(GetProviderDiagnosticsStatus500JSON)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400TextPlain(let value): return .text(value)
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status405ApplicationJson(let value): return .json(try wireJSON(value))
        case .status500ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct GetProviderDiagnosticsResult: TypedOperationResult {
    public let representation: GetProviderDiagnosticsRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(ProviderDiagnostics.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(GetProviderDiagnosticsStatus400JSON.self, from: response.bytes))
        case (400, "text/plain"): representation = .status400TextPlain(try response.text())
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(GetProviderDiagnosticsStatus404JSON.self, from: response.bytes))
        case (405, "application/json"): representation = .status405ApplicationJson(try JSONDecoder().decode(GetProviderDiagnosticsStatus405JSON.self, from: response.bytes))
        case (500, "application/json"): representation = .status500ApplicationJson(try JSONDecoder().decode(GetProviderDiagnosticsStatus500JSON.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getProviderDiagnostics: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getProviderDiagnostics(_ input: GetProviderDiagnosticsRequest) async throws -> GetProviderDiagnosticsResult {
        let response: SDKResponse
        do { response = try await call(.getProviderDiagnostics, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getProviderDiagnostics, identity: nil, code: code) }
        let result = try GetProviderDiagnosticsResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getProviderDiagnostics, result: result, response: response) }
        return result
    }
}

public struct GetProviderDiagnosticsHeadersRequest: Sendable {
    public var `provider`: String
    public var `xLLMProxyRequestTimeoutSeconds`: Int64?
    public init(`provider`: String, `xLLMProxyRequestTimeoutSeconds`: Int64? = nil) {
        self.`provider` = `provider`
        self.`xLLMProxyRequestTimeoutSeconds` = `xLLMProxyRequestTimeoutSeconds`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        path["provider"] = try wireParameter(`provider`)
        if let value = `xLLMProxyRequestTimeoutSeconds` { headers["X-LLM-Proxy-Request-Timeout-Seconds"] = try wireParameter(value) }
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetProviderDiagnosticsHeadersRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200Empty(EmptyBody)
    case statusdefaultEmpty(EmptyBody)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure: return .empty
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200Empty: return .empty
        case .statusdefaultEmpty: return .empty
        }
    }
}

public struct GetProviderDiagnosticsHeadersResult: TypedOperationResult {
    public let representation: GetProviderDiagnosticsHeadersRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if let failure = decodeApplicationHeadFailure(response) {
            representation = .applicationFailure(failure)
            return
        }
        guard response.bytes.isEmpty else { throw SDKError.invalidResponse("getProviderDiagnosticsHeaders: HEAD response has a body") }
        switch (response.status, media) {
        case (200, _): representation = .status200Empty(EmptyBody())
        case (_, _): representation = .statusdefaultEmpty(EmptyBody())
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getProviderDiagnosticsHeaders: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getProviderDiagnosticsHeaders(_ input: GetProviderDiagnosticsHeadersRequest) async throws -> GetProviderDiagnosticsHeadersResult {
        let response: SDKResponse
        do { response = try await call(.getProviderDiagnosticsHeaders, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getProviderDiagnosticsHeaders, identity: nil, code: code) }
        let result = try GetProviderDiagnosticsHeadersResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getProviderDiagnosticsHeaders, result: result, response: response) }
        return result
    }
}

public struct GetPublicCapabilitiesRequest: Sendable {

    public init() {

    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]

        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetPublicCapabilitiesRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(PublicCapabilityCatalog)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct GetPublicCapabilitiesResult: TypedOperationResult {
    public let representation: GetPublicCapabilitiesRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(PublicCapabilityCatalog.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getPublicCapabilities: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getPublicCapabilities(_ input: GetPublicCapabilitiesRequest = GetPublicCapabilitiesRequest()) async throws -> GetPublicCapabilitiesResult {
        let response: SDKResponse
        do { response = try await call(.getPublicCapabilities, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getPublicCapabilities, identity: nil, code: code) }
        let result = try GetPublicCapabilitiesResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getPublicCapabilities, result: result, response: response) }
        return result
    }
}

public struct GetQuotedExecutionRequest: Sendable {
    public var `quoteId`: String
    public init(`quoteId`: String) {
        self.`quoteId` = `quoteId`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["quote_id"] = try wireParameter(`quoteId`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetQuotedExecutionRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(JSONValue)
    case status202ApplicationJson(StructuredRequestStatus)
    case status400ApplicationJson(FinancialQuoteError)
    case status402ApplicationJson(FinancialQuoteError)
    case status403ApplicationJson([String: JSONValue])
    case status403TextPlain(String)
    case status404ApplicationJson(FinancialQuoteError)
    case status409ApplicationJson(FinancialQuoteError)
    case status410ApplicationJson(FinancialQuoteError)
    case status429ApplicationJson(FinancialQuoteError)
    case status502ApplicationJson(FinancialQuoteError)
    case status503ApplicationJson(FinancialQuoteError)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status202ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct GetQuotedExecutionResult: TypedOperationResult {
    public let representation: GetQuotedExecutionRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(JSONValue.self, from: response.bytes))
        case (202, "application/json"): representation = .status202ApplicationJson(try JSONDecoder().decode(StructuredRequestStatus.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode([String: JSONValue].self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getQuotedExecution: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getQuotedExecution(_ input: GetQuotedExecutionRequest) async throws -> GetQuotedExecutionResult {
        let response: SDKResponse
        do { response = try await call(.getQuotedExecution, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getQuotedExecution, identity: input.quoteId, code: code) }
        let result = try GetQuotedExecutionResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getQuotedExecution, result: result, response: response) }
        return result
    }
}

public struct GetTenantAssetRequest: Sendable {
    public var `assetId`: String
    public init(`assetId`: String) {
        self.`assetId` = `assetId`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["asset_id"] = try wireParameter(`assetId`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetTenantAssetRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(TenantAsset)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status404ApplicationJson(AssetErrorEnvelope)
    case status410ApplicationJson(AssetErrorEnvelope)
    case status500ApplicationJson(AssetErrorEnvelope)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status500ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct GetTenantAssetResult: TypedOperationResult {
    public let representation: GetTenantAssetRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(TenantAsset.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        case (500, "application/json"): representation = .status500ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getTenantAsset: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getTenantAsset(_ input: GetTenantAssetRequest) async throws -> GetTenantAssetResult {
        let response: SDKResponse
        do { response = try await call(.getTenantAsset, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getTenantAsset, identity: nil, code: code) }
        let result = try GetTenantAssetResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getTenantAsset, result: result, response: response) }
        return result
    }
}

public struct GetTenantIdentityRequest: Sendable {

    public init() {

    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]

        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetTenantIdentityRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(TenantIdentity)
    case status400ApplicationJson(GetTenantIdentityStatus400JSON)
    case status400TextPlain(String)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status499Empty(EmptyBody)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400TextPlain(let value): return .text(value)
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status499Empty: return .empty
        }
    }
}

public struct GetTenantIdentityResult: TypedOperationResult {
    public let representation: GetTenantIdentityRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(TenantIdentity.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(GetTenantIdentityStatus400JSON.self, from: response.bytes))
        case (400, "text/plain"): representation = .status400TextPlain(try response.text())
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (499, _): representation = .status499Empty(EmptyBody())
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getTenantIdentity: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getTenantIdentity(_ input: GetTenantIdentityRequest = GetTenantIdentityRequest()) async throws -> GetTenantIdentityResult {
        let response: SDKResponse
        do { response = try await call(.getTenantIdentity, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getTenantIdentity, identity: nil, code: code) }
        let result = try GetTenantIdentityResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getTenantIdentity, result: result, response: response) }
        return result
    }
}

public struct GetTenantMediaCapabilitiesRequest: Sendable {

    public init() {

    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]

        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetTenantMediaCapabilitiesRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(MediaCapabilities)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        }
    }
}

public struct GetTenantMediaCapabilitiesResult: TypedOperationResult {
    public let representation: GetTenantMediaCapabilitiesRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(MediaCapabilities.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getTenantMediaCapabilities: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getTenantMediaCapabilities(_ input: GetTenantMediaCapabilitiesRequest = GetTenantMediaCapabilitiesRequest()) async throws -> GetTenantMediaCapabilitiesResult {
        let response: SDKResponse
        do { response = try await call(.getTenantMediaCapabilities, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getTenantMediaCapabilities, identity: nil, code: code) }
        let result = try GetTenantMediaCapabilitiesResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getTenantMediaCapabilities, result: result, response: response) }
        return result
    }
}

public struct GetTenantMediaOperationRequest: Sendable {
    public var `operationId`: String
    public init(`operationId`: String) {
        self.`operationId` = `operationId`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["operation_id"] = try wireParameter(`operationId`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetTenantMediaOperationRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(MediaOperation)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status404ApplicationJson(MediaOperationErrorEnvelope)
    case status410ApplicationJson(MediaOperationExpired)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct GetTenantMediaOperationResult: TypedOperationResult {
    public let representation: GetTenantMediaOperationRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(MediaOperation.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(MediaOperationErrorEnvelope.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(MediaOperationExpired.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getTenantMediaOperation: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getTenantMediaOperation(_ input: GetTenantMediaOperationRequest) async throws -> GetTenantMediaOperationResult {
        let response: SDKResponse
        do { response = try await call(.getTenantMediaOperation, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getTenantMediaOperation, identity: input.operationId, code: code) }
        let result = try GetTenantMediaOperationResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getTenantMediaOperation, result: result, response: response) }
        return result
    }
}

public struct GetTenantMediaVoiceRequest: Sendable {
    public var `voiceId`: String
    public init(`voiceId`: String) {
        self.`voiceId` = `voiceId`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["voice_id"] = try wireParameter(`voiceId`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetTenantMediaVoiceRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(MediaVoice)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status404ApplicationJson(MediaVoiceErrorEnvelope)
    case status500ApplicationJson(MediaVoiceErrorEnvelope)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status500ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct GetTenantMediaVoiceResult: TypedOperationResult {
    public let representation: GetTenantMediaVoiceRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(MediaVoice.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(MediaVoiceErrorEnvelope.self, from: response.bytes))
        case (500, "application/json"): representation = .status500ApplicationJson(try JSONDecoder().decode(MediaVoiceErrorEnvelope.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getTenantMediaVoice: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getTenantMediaVoice(_ input: GetTenantMediaVoiceRequest) async throws -> GetTenantMediaVoiceResult {
        let response: SDKResponse
        do { response = try await call(.getTenantMediaVoice, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getTenantMediaVoice, identity: nil, code: code) }
        let result = try GetTenantMediaVoiceResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getTenantMediaVoice, result: result, response: response) }
        return result
    }
}

public struct GetTenantMediaVoicePreviewRequest: Sendable {
    public var `preview`: Int64
    public var `voiceId`: String
    public init(`preview`: Int64, `voiceId`: String) {
        self.`preview` = `preview`
        self.`voiceId` = `voiceId`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["preview"] = try wireParameter(`preview`)
        path["voice_id"] = try wireParameter(`voiceId`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetTenantMediaVoicePreviewRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200AudioMpeg(Data)
    case status200AudioWav(Data)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status404ApplicationJson(MediaVoiceErrorEnvelope)
    case status500ApplicationJson(MediaVoiceErrorEnvelope)
    case status502ApplicationJson(MediaVoiceErrorEnvelope)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200AudioMpeg(let value): return .binary(value)
        case .status200AudioWav(let value): return .binary(value)
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status500ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct GetTenantMediaVoicePreviewResult: TypedOperationResult {
    public let representation: GetTenantMediaVoicePreviewRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "audio/mpeg"): representation = .status200AudioMpeg(response.bytes)
        case (200, "audio/wav"): representation = .status200AudioWav(response.bytes)
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(MediaVoiceErrorEnvelope.self, from: response.bytes))
        case (500, "application/json"): representation = .status500ApplicationJson(try JSONDecoder().decode(MediaVoiceErrorEnvelope.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(MediaVoiceErrorEnvelope.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getTenantMediaVoicePreview: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getTenantMediaVoicePreview(_ input: GetTenantMediaVoicePreviewRequest) async throws -> GetTenantMediaVoicePreviewResult {
        let response: SDKResponse
        do { response = try await call(.getTenantMediaVoicePreview, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getTenantMediaVoicePreview, identity: nil, code: code) }
        let result = try GetTenantMediaVoicePreviewResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getTenantMediaVoicePreview, result: result, response: response) }
        return result
    }
}

public struct GetTenantProviderResourceRequest: Sendable {
    public var `kind`: GetTenantProviderResourceKind
    public var `provider`: String
    public init(`kind`: GetTenantProviderResourceKind, `provider`: String) {
        self.`kind` = `kind`
        self.`provider` = `provider`
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["kind"] = try wireParameter(`kind`)
        path["provider"] = try wireParameter(`provider`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetTenantProviderResourceRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(GetTenantProviderResourceStatus200JSON)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status404ApplicationJson(GetTenantProviderResourceStatus404JSON)
    case status502ApplicationJson(GetTenantProviderResourceStatus502JSON)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct GetTenantProviderResourceResult: TypedOperationResult {
    public let representation: GetTenantProviderResourceRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(GetTenantProviderResourceStatus200JSON.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(GetTenantProviderResourceStatus404JSON.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(GetTenantProviderResourceStatus502JSON.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getTenantProviderResource: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getTenantProviderResource(_ input: GetTenantProviderResourceRequest) async throws -> GetTenantProviderResourceResult {
        let response: SDKResponse
        do { response = try await call(.getTenantProviderResource, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getTenantProviderResource, identity: nil, code: code) }
        let result = try GetTenantProviderResourceResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getTenantProviderResource, result: result, response: response) }
        return result
    }
}

public struct GetV2StructuredRequestRequest: Sendable {
    public var `idempotencyKey`: String
    public init(`idempotencyKey`: String) {
        self.`idempotencyKey` = `idempotencyKey`
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        headers["Idempotency-Key"] = try wireParameter(`idempotencyKey`)
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum GetV2StructuredRequestRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(JSONValue)
    case status202ApplicationJson(StructuredRequestStatus)
    case status400ApplicationJson(StructuredRequestErrorEnvelope)
    case status404ApplicationJson(StructuredRequestErrorEnvelope)
    case status409ApplicationJson(StructuredRequestErrorEnvelope)
    case status410ApplicationJson(StructuredRequestErrorEnvelope)
    case status413ApplicationJson(StructuredRequestErrorEnvelope)
    case status429ApplicationJson(StructuredRequestErrorEnvelope)
    case status500ApplicationJson(StructuredRequestErrorEnvelope)
    case status502ApplicationJson(StructuredRequestErrorEnvelope)
    case status503ApplicationJson(StructuredRequestErrorEnvelope)
    case status504ApplicationJson(StructuredRequestErrorEnvelope)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status202ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status413ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status500ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        case .status504ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct GetV2StructuredRequestResult: TypedOperationResult {
    public let representation: GetV2StructuredRequestRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(JSONValue.self, from: response.bytes))
        case (202, "application/json"): representation = .status202ApplicationJson(try JSONDecoder().decode(StructuredRequestStatus.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(StructuredRequestErrorEnvelope.self, from: response.bytes))
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(StructuredRequestErrorEnvelope.self, from: response.bytes))
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(StructuredRequestErrorEnvelope.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(StructuredRequestErrorEnvelope.self, from: response.bytes))
        case (413, "application/json"): representation = .status413ApplicationJson(try JSONDecoder().decode(StructuredRequestErrorEnvelope.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(StructuredRequestErrorEnvelope.self, from: response.bytes))
        case (500, "application/json"): representation = .status500ApplicationJson(try JSONDecoder().decode(StructuredRequestErrorEnvelope.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(StructuredRequestErrorEnvelope.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(StructuredRequestErrorEnvelope.self, from: response.bytes))
        case (504, "application/json"): representation = .status504ApplicationJson(try JSONDecoder().decode(StructuredRequestErrorEnvelope.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("getV2StructuredRequest: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func getV2StructuredRequest(_ input: GetV2StructuredRequestRequest) async throws -> GetV2StructuredRequestResult {
        let response: SDKResponse
        do { response = try await call(.getV2StructuredRequest, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .getV2StructuredRequest, identity: input.idempotencyKey, code: code) }
        let result = try GetV2StructuredRequestResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .getV2StructuredRequest, result: result, response: response) }
        return result
    }
}

public struct ListClientModelsRequest: Sendable {
    public var `operation`: ListClientModelsOperation?
    public init(`operation`: ListClientModelsOperation? = nil) {
        self.`operation` = `operation`
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        var query: [String: String] = [:]
        let headers: [String: String] = [:]
        if let value = `operation` { query["operation"] = try wireParameter(value) }
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum ListClientModelsRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(OpenAIModels)
    case status400ApplicationJson(OpenAIError)
    case status401ApplicationJson(OpenAIError)
    case status405ApplicationJson(OpenAIError)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status401ApplicationJson(let value): return .json(try wireJSON(value))
        case .status405ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct ListClientModelsResult: TypedOperationResult {
    public let representation: ListClientModelsRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(OpenAIModels.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (401, "application/json"): representation = .status401ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        case (405, "application/json"): representation = .status405ApplicationJson(try JSONDecoder().decode(OpenAIError.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("listClientModels: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func listClientModels(_ input: ListClientModelsRequest = ListClientModelsRequest()) async throws -> ListClientModelsResult {
        let response: SDKResponse
        do { response = try await call(.listClientModels, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .listClientModels, identity: nil, code: code) }
        let result = try ListClientModelsResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .listClientModels, result: result, response: response) }
        return result
    }
}

public struct ListTenantMediaVoicesRequest: Sendable {
    public var `category`: ListTenantMediaVoicesCategory?
    public var `cursor`: String?
    public var `includeTotalCount`: Bool?
    public var `pageSize`: Int64?
    public var `provider`: String
    public var `search`: String?
    public var `sort`: ListTenantMediaVoicesSort?
    public var `sortDirection`: ListTenantMediaVoicesSortDirection?
    public var `voiceType`: ListTenantMediaVoicesVoiceType?
    public init(`provider`: String, `category`: ListTenantMediaVoicesCategory? = nil, `cursor`: String? = nil, `includeTotalCount`: Bool? = nil, `pageSize`: Int64? = nil, `search`: String? = nil, `sort`: ListTenantMediaVoicesSort? = nil, `sortDirection`: ListTenantMediaVoicesSortDirection? = nil, `voiceType`: ListTenantMediaVoicesVoiceType? = nil) {
        self.`category` = `category`
        self.`cursor` = `cursor`
        self.`includeTotalCount` = `includeTotalCount`
        self.`pageSize` = `pageSize`
        self.`provider` = `provider`
        self.`search` = `search`
        self.`sort` = `sort`
        self.`sortDirection` = `sortDirection`
        self.`voiceType` = `voiceType`
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        var query: [String: String] = [:]
        let headers: [String: String] = [:]
        if let value = `category` { query["category"] = try wireParameter(value) }
        if let value = `cursor` { query["cursor"] = try wireParameter(value) }
        if let value = `includeTotalCount` { query["include_total_count"] = try wireParameter(value) }
        if let value = `pageSize` { query["page_size"] = try wireParameter(value) }
        query["provider"] = try wireParameter(`provider`)
        if let value = `search` { query["search"] = try wireParameter(value) }
        if let value = `sort` { query["sort"] = try wireParameter(value) }
        if let value = `sortDirection` { query["sort_direction"] = try wireParameter(value) }
        if let value = `voiceType` { query["voice_type"] = try wireParameter(value) }
        return SDKRequest(path: path, query: query, headers: headers)
    }
}

public enum ListTenantMediaVoicesRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(MediaVoiceCollection)
    case status400ApplicationJson(MediaVoiceErrorEnvelope)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status424ApplicationJson(MediaVoiceErrorEnvelope)
    case status500ApplicationJson(MediaVoiceErrorEnvelope)
    case status502ApplicationJson(MediaVoiceErrorEnvelope)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status424ApplicationJson(let value): return .json(try wireJSON(value))
        case .status500ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct ListTenantMediaVoicesResult: TypedOperationResult {
    public let representation: ListTenantMediaVoicesRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(MediaVoiceCollection.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(MediaVoiceErrorEnvelope.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (424, "application/json"): representation = .status424ApplicationJson(try JSONDecoder().decode(MediaVoiceErrorEnvelope.self, from: response.bytes))
        case (500, "application/json"): representation = .status500ApplicationJson(try JSONDecoder().decode(MediaVoiceErrorEnvelope.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(MediaVoiceErrorEnvelope.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("listTenantMediaVoices: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func listTenantMediaVoices(_ input: ListTenantMediaVoicesRequest) async throws -> ListTenantMediaVoicesResult {
        let response: SDKResponse
        do { response = try await call(.listTenantMediaVoices, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .listTenantMediaVoices, identity: nil, code: code) }
        let result = try ListTenantMediaVoicesResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .listTenantMediaVoices, result: result, response: response) }
        return result
    }
}

public enum PostDictationBody: Sendable {
    case `multipartFormData`(DictationMultipart)
    func wire() throws -> (String, SDKBody) {
        switch self {
        case .`multipartFormData`(let value): return ("multipart/form-data", .multipart(try value.parts()))
        }
    }
}

public struct PostDictationRequest: Sendable {
    public var `model`: String?
    public var `provider`: String?
    public var `idempotencyKey`: String?
    public var `xLLMProxyRequestTimeoutSeconds`: Int64?
    public var body: PostDictationBody
    public init(`model`: String? = nil, `provider`: String? = nil, `idempotencyKey`: String? = nil, `xLLMProxyRequestTimeoutSeconds`: Int64? = nil, body: PostDictationBody) {
        self.`model` = `model`
        self.`provider` = `provider`
        self.`idempotencyKey` = `idempotencyKey`
        self.`xLLMProxyRequestTimeoutSeconds` = `xLLMProxyRequestTimeoutSeconds`
        self.body = body
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        var query: [String: String] = [:]
        var headers: [String: String] = [:]
        if let value = `model` { query["model"] = try wireParameter(value) }
        if let value = `provider` { query["provider"] = try wireParameter(value) }
        if let value = `idempotencyKey` { headers["Idempotency-Key"] = try wireParameter(value) }
        if let value = `xLLMProxyRequestTimeoutSeconds` { headers["X-LLM-Proxy-Request-Timeout-Seconds"] = try wireParameter(value) }
        let (contentType, payload) = try body.wire()
        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)
    }
}

public enum PostDictationRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(DictationResponse)
    case status202ApplicationJson(StructuredRequestStatus)
    case status400ApplicationJson(PostDictationStatus400JSON)
    case status400TextPlain(String)
    case status402ApplicationJson(ProviderErrorEnvelope)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status409ApplicationJson(PostDictationStatus409JSON)
    case status409TextPlain(String)
    case status410ApplicationJson(ProviderErrorEnvelope)
    case status413ApplicationJson(ProviderErrorEnvelope)
    case status413TextPlain(String)
    case status429ApplicationJson(ProviderErrorEnvelope)
    case status499Empty(EmptyBody)
    case status502ApplicationJson(PostDictationStatus502JSON)
    case status503ApplicationJson(ProviderErrorEnvelope)
    case status503TextPlain(String)
    case status504ApplicationJson(ProxyErrorEnvelope)
    case status504TextPlain(String)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status202ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400TextPlain(let value): return .text(value)
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409TextPlain(let value): return .text(value)
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status413ApplicationJson(let value): return .json(try wireJSON(value))
        case .status413TextPlain(let value): return .text(value)
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status499Empty: return .empty
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503TextPlain(let value): return .text(value)
        case .status504ApplicationJson(let value): return .json(try wireJSON(value))
        case .status504TextPlain(let value): return .text(value)
        }
    }
}

public struct PostDictationResult: TypedOperationResult {
    public let representation: PostDictationRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(DictationResponse.self, from: response.bytes))
        case (202, "application/json"): representation = .status202ApplicationJson(try JSONDecoder().decode(StructuredRequestStatus.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(PostDictationStatus400JSON.self, from: response.bytes))
        case (400, "text/plain"): representation = .status400TextPlain(try response.text())
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(PostDictationStatus409JSON.self, from: response.bytes))
        case (409, "text/plain"): representation = .status409TextPlain(try response.text())
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (413, "application/json"): representation = .status413ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (413, "text/plain"): representation = .status413TextPlain(try response.text())
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (499, _): representation = .status499Empty(EmptyBody())
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(PostDictationStatus502JSON.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (503, "text/plain"): representation = .status503TextPlain(try response.text())
        case (504, "application/json"): representation = .status504ApplicationJson(try JSONDecoder().decode(ProxyErrorEnvelope.self, from: response.bytes))
        case (504, "text/plain"): representation = .status504TextPlain(try response.text())
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("postDictation: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func postDictation(_ input: PostDictationRequest) async throws -> PostDictationResult {
        let response: SDKResponse
        do { response = try await call(.postDictation, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .postDictation, identity: input.idempotencyKey, code: code) }
        let result = try PostDictationResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .postDictation, result: result, response: response) }
        return result
    }
}

public enum PostSystemOneBody: Sendable {
    case `applicationJson`(TypeSafeSystemOneRequest)
    case `multipartFormData`(SystemOneMultipart)
    case preEncoded(contentType: String, bytes: Data)
    func wire() throws -> (String, SDKBody) {
        switch self {
        case .`applicationJson`(let value): return ("application/json", .json(try wireJSON(value)))
        case .`multipartFormData`(let value): return ("multipart/form-data", .multipart(try value.parts()))
        case .preEncoded(let contentType, let bytes): return (contentType, .bytes(bytes))
        }
    }
}

public struct PostSystemOneRequest: Sendable {
    public var `contentEncoding`: PostSystemOneContentEncoding?
    public var `typeSafeDangerZoneImages`: PostSystemOneTypeSafeDangerZoneImages?
    public var `typeSafeDangerZoneLongContext`: PostSystemOneTypeSafeDangerZoneLongContext?
    public var `xLLMProxyRequestTimeoutSeconds`: Int64?
    public var body: PostSystemOneBody
    public init(`contentEncoding`: PostSystemOneContentEncoding? = nil, `typeSafeDangerZoneImages`: PostSystemOneTypeSafeDangerZoneImages? = nil, `typeSafeDangerZoneLongContext`: PostSystemOneTypeSafeDangerZoneLongContext? = nil, `xLLMProxyRequestTimeoutSeconds`: Int64? = nil, body: PostSystemOneBody) {
        self.`contentEncoding` = `contentEncoding`
        self.`typeSafeDangerZoneImages` = `typeSafeDangerZoneImages`
        self.`typeSafeDangerZoneLongContext` = `typeSafeDangerZoneLongContext`
        self.`xLLMProxyRequestTimeoutSeconds` = `xLLMProxyRequestTimeoutSeconds`
        self.body = body
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        if let value = `contentEncoding` { headers["Content-Encoding"] = try wireParameter(value) }
        if let value = `typeSafeDangerZoneImages` { headers["TypeSafe-Danger-Zone-Images"] = try wireParameter(value) }
        if let value = `typeSafeDangerZoneLongContext` { headers["TypeSafe-Danger-Zone-Long-Context"] = try wireParameter(value) }
        if let value = `xLLMProxyRequestTimeoutSeconds` { headers["X-LLM-Proxy-Request-Timeout-Seconds"] = try wireParameter(value) }
        let (contentType, payload) = try body.wire()
        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)
    }
}

public enum PostSystemOneRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(TypeSafeSystemOneResponse)
    case status400ApplicationJson(TypeSafeHTTPBadRequestError)
    case status401ApplicationJson(TypeSafeHTTPBadRequestError)
    case status403ApplicationJson(TypeSafeHTTPBadRequestError)
    case status413ApplicationJson(TypeSafeHTTPBadRequestError)
    case status415ApplicationJson(TypeSafeHTTPBadRequestError)
    case status422ApplicationJson(TypeSafeHTTPValidationError)
    case status429ApplicationJson(TypeSafeHTTPBadRequestError)
    case status499ApplicationJson(TypeSafeHTTPBadRequestError)
    case status502ApplicationJson(TypeSafeHTTPBadRequestError)
    case status503ApplicationJson(TypeSafeHTTPBadRequestError)
    case status504ApplicationJson(TypeSafeHTTPBadRequestError)
    case status529ApplicationJson(TypeSafeHTTPBadRequestError)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status401ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status413ApplicationJson(let value): return .json(try wireJSON(value))
        case .status415ApplicationJson(let value): return .json(try wireJSON(value))
        case .status422ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status499ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        case .status504ApplicationJson(let value): return .json(try wireJSON(value))
        case .status529ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct PostSystemOneResult: TypedOperationResult {
    public let representation: PostSystemOneRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(TypeSafeSystemOneResponse.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPBadRequestError.self, from: response.bytes))
        case (401, "application/json"): representation = .status401ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPBadRequestError.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPBadRequestError.self, from: response.bytes))
        case (413, "application/json"): representation = .status413ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPBadRequestError.self, from: response.bytes))
        case (415, "application/json"): representation = .status415ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPBadRequestError.self, from: response.bytes))
        case (422, "application/json"): representation = .status422ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPValidationError.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPBadRequestError.self, from: response.bytes))
        case (499, "application/json"): representation = .status499ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPBadRequestError.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPBadRequestError.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPBadRequestError.self, from: response.bytes))
        case (504, "application/json"): representation = .status504ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPBadRequestError.self, from: response.bytes))
        case (529, "application/json"): representation = .status529ApplicationJson(try JSONDecoder().decode(TypeSafeHTTPBadRequestError.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("postSystemOne: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func postSystemOne(_ input: PostSystemOneRequest) async throws -> PostSystemOneResult {
        let response: SDKResponse
        do { response = try await call(.postSystemOne, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .postSystemOne, identity: nil, code: code) }
        let result = try PostSystemOneResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .postSystemOne, result: result, response: response) }
        return result
    }
}

public enum PostV2MessagesBody: Sendable {
    case `applicationJson`(V2Request)
    func wire() throws -> (String, SDKBody) {
        switch self {
        case .`applicationJson`(let value): return ("application/json", .json(try wireJSON(value)))
        }
    }
}

public struct PostV2MessagesRequest: Sendable {
    public var `format`: PostV2MessagesFormat?
    public var `provider`: String?
    public var `store`: Bool?
    public var `accept`: String?
    public var `idempotencyKey`: String?
    public var `prefer`: PostV2MessagesPrefer?
    public var `xLLMProxyExecutionMode`: PostV2MessagesXLLMProxyExecutionMode?
    public var `xLLMProxyRequestTimeoutSeconds`: Int64?
    public var body: PostV2MessagesBody
    public init(`format`: PostV2MessagesFormat? = nil, `provider`: String? = nil, `store`: Bool? = nil, `accept`: String? = nil, `idempotencyKey`: String? = nil, `prefer`: PostV2MessagesPrefer? = nil, `xLLMProxyExecutionMode`: PostV2MessagesXLLMProxyExecutionMode? = nil, `xLLMProxyRequestTimeoutSeconds`: Int64? = nil, body: PostV2MessagesBody) {
        self.`format` = `format`
        self.`provider` = `provider`
        self.`store` = `store`
        self.`accept` = `accept`
        self.`idempotencyKey` = `idempotencyKey`
        self.`prefer` = `prefer`
        self.`xLLMProxyExecutionMode` = `xLLMProxyExecutionMode`
        self.`xLLMProxyRequestTimeoutSeconds` = `xLLMProxyRequestTimeoutSeconds`
        self.body = body
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        var query: [String: String] = [:]
        var headers: [String: String] = [:]
        if let value = `format` { query["format"] = try wireParameter(value) }
        if let value = `provider` { query["provider"] = try wireParameter(value) }
        if let value = `store` { query["store"] = try wireParameter(value) }
        if let value = `accept` { headers["Accept"] = try wireParameter(value) }
        if let value = `idempotencyKey` { headers["Idempotency-Key"] = try wireParameter(value) }
        if let value = `prefer` { headers["Prefer"] = try wireParameter(value) }
        if let value = `xLLMProxyExecutionMode` { headers["X-LLM-Proxy-Execution-Mode"] = try wireParameter(value) }
        if let value = `xLLMProxyRequestTimeoutSeconds` { headers["X-LLM-Proxy-Request-Timeout-Seconds"] = try wireParameter(value) }
        let (contentType, payload) = try body.wire()
        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)
    }
}

public enum PostV2MessagesRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(PostV2MessagesStatus200JSON)
    case status200ApplicationXml(String)
    case status200TextCsv(String)
    case status200TextPlain(String)
    case status202ApplicationJson(StructuredRequestStatus)
    case status400ApplicationJson(PostV2MessagesStatus400JSON)
    case status400TextPlain(String)
    case status402ApplicationJson(ProviderErrorEnvelope)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status404ApplicationJson(AssetErrorEnvelope)
    case status409ApplicationJson(PostV2MessagesStatus409JSON)
    case status409TextPlain(String)
    case status410ApplicationJson(PostV2MessagesStatus410JSON)
    case status413ApplicationJson(PostV2MessagesStatus413JSON)
    case status413TextPlain(String)
    case status429ApplicationJson(PostV2MessagesStatus429JSON)
    case status499Empty(EmptyBody)
    case status500ApplicationJson(PostV2MessagesStatus500JSON)
    case status502ApplicationJson(PostV2MessagesStatus502JSON)
    case status503ApplicationJson(PostV2MessagesStatus503JSON)
    case status503TextPlain(String)
    case status504ApplicationJson(PostV2MessagesStatus504JSON)
    case status504TextPlain(String)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status200ApplicationXml(let value): return .text(value)
        case .status200TextCsv(let value): return .text(value)
        case .status200TextPlain(let value): return .text(value)
        case .status202ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400TextPlain(let value): return .text(value)
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409TextPlain(let value): return .text(value)
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status413ApplicationJson(let value): return .json(try wireJSON(value))
        case .status413TextPlain(let value): return .text(value)
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status499Empty: return .empty
        case .status500ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503TextPlain(let value): return .text(value)
        case .status504ApplicationJson(let value): return .json(try wireJSON(value))
        case .status504TextPlain(let value): return .text(value)
        }
    }
}

public struct PostV2MessagesResult: TypedOperationResult {
    public let representation: PostV2MessagesRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(PostV2MessagesStatus200JSON.self, from: response.bytes))
        case (200, "application/xml"): representation = .status200ApplicationXml(try response.text())
        case (200, "text/csv"): representation = .status200TextCsv(try response.text())
        case (200, "text/plain"): representation = .status200TextPlain(try response.text())
        case (202, "application/json"): representation = .status202ApplicationJson(try JSONDecoder().decode(StructuredRequestStatus.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(PostV2MessagesStatus400JSON.self, from: response.bytes))
        case (400, "text/plain"): representation = .status400TextPlain(try response.text())
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(PostV2MessagesStatus409JSON.self, from: response.bytes))
        case (409, "text/plain"): representation = .status409TextPlain(try response.text())
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(PostV2MessagesStatus410JSON.self, from: response.bytes))
        case (413, "application/json"): representation = .status413ApplicationJson(try JSONDecoder().decode(PostV2MessagesStatus413JSON.self, from: response.bytes))
        case (413, "text/plain"): representation = .status413TextPlain(try response.text())
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(PostV2MessagesStatus429JSON.self, from: response.bytes))
        case (499, _): representation = .status499Empty(EmptyBody())
        case (500, "application/json"): representation = .status500ApplicationJson(try JSONDecoder().decode(PostV2MessagesStatus500JSON.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(PostV2MessagesStatus502JSON.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(PostV2MessagesStatus503JSON.self, from: response.bytes))
        case (503, "text/plain"): representation = .status503TextPlain(try response.text())
        case (504, "application/json"): representation = .status504ApplicationJson(try JSONDecoder().decode(PostV2MessagesStatus504JSON.self, from: response.bytes))
        case (504, "text/plain"): representation = .status504TextPlain(try response.text())
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("postV2Messages: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func postV2Messages(_ input: PostV2MessagesRequest) async throws -> PostV2MessagesResult {
        let response: SDKResponse
        do { response = try await call(.postV2Messages, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .postV2Messages, identity: input.idempotencyKey, code: code) }
        let result = try PostV2MessagesResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .postV2Messages, result: result, response: response) }
        return result
    }
}

public enum ReleaseFinancialQuoteBody: Sendable {
    case `applicationJson`(ReleaseFinancialQuoteJSONBody)
    func wire() throws -> (String, SDKBody) {
        switch self {
        case .`applicationJson`(let value): return ("application/json", .json(try wireJSON(value)))
        }
    }
}

public struct ReleaseFinancialQuoteRequest: Sendable {
    public var `quoteId`: String
    public var body: ReleaseFinancialQuoteBody
    public init(`quoteId`: String, body: ReleaseFinancialQuoteBody) {
        self.`quoteId` = `quoteId`
        self.body = body
    }
    func wire() throws -> SDKRequest {
        var path: [String: String] = [:]
        let query: [String: String] = [:]
        let headers: [String: String] = [:]
        path["quote_id"] = try wireParameter(`quoteId`)
        let (contentType, payload) = try body.wire()
        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)
    }
}

public enum ReleaseFinancialQuoteRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status200ApplicationJson(FinancialQuote)
    case status400ApplicationJson(FinancialQuoteError)
    case status402ApplicationJson(FinancialQuoteError)
    case status403ApplicationJson([String: JSONValue])
    case status403TextPlain(String)
    case status404ApplicationJson(FinancialQuoteError)
    case status409ApplicationJson(FinancialQuoteError)
    case status410ApplicationJson(FinancialQuoteError)
    case status429ApplicationJson(FinancialQuoteError)
    case status502ApplicationJson(FinancialQuoteError)
    case status503ApplicationJson(FinancialQuoteError)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status200ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status402ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status404ApplicationJson(let value): return .json(try wireJSON(value))
        case .status409ApplicationJson(let value): return .json(try wireJSON(value))
        case .status410ApplicationJson(let value): return .json(try wireJSON(value))
        case .status429ApplicationJson(let value): return .json(try wireJSON(value))
        case .status502ApplicationJson(let value): return .json(try wireJSON(value))
        case .status503ApplicationJson(let value): return .json(try wireJSON(value))
        }
    }
}

public struct ReleaseFinancialQuoteResult: TypedOperationResult {
    public let representation: ReleaseFinancialQuoteRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (200, "application/json"): representation = .status200ApplicationJson(try JSONDecoder().decode(FinancialQuote.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (402, "application/json"): representation = .status402ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode([String: JSONValue].self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (404, "application/json"): representation = .status404ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (409, "application/json"): representation = .status409ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (410, "application/json"): representation = .status410ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (429, "application/json"): representation = .status429ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (502, "application/json"): representation = .status502ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        case (503, "application/json"): representation = .status503ApplicationJson(try JSONDecoder().decode(FinancialQuoteError.self, from: response.bytes))
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("releaseFinancialQuote: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func releaseFinancialQuote(_ input: ReleaseFinancialQuoteRequest) async throws -> ReleaseFinancialQuoteResult {
        let response: SDKResponse
        do { response = try await call(.releaseFinancialQuote, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .releaseFinancialQuote, identity: input.quoteId, code: code) }
        let result = try ReleaseFinancialQuoteResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .releaseFinancialQuote, result: result, response: response) }
        return result
    }
}

public enum UploadTenantAssetBody: Sendable {
    case `applicationJson`(Data)
    case `applicationOctetStream`(Data)
    case `applicationXSubrip`(Data)
    case `audioFlac`(Data)
    case `audioM4a`(Data)
    case `audioMp4`(Data)
    case `audioMpeg`(Data)
    case `audioOgg`(Data)
    case `audioWav`(Data)
    case `imageJpeg`(Data)
    case `imagePng`(Data)
    case `imageWebp`(Data)
    case `videoMp4`(Data)
    case `videoWebm`(Data)
    func wire() throws -> (String, SDKBody) {
        switch self {
        case .`applicationJson`(let value): return ("application/json", .bytes(value))
        case .`applicationOctetStream`(let value): return ("application/octet-stream", .bytes(value))
        case .`applicationXSubrip`(let value): return ("application/x-subrip", .bytes(value))
        case .`audioFlac`(let value): return ("audio/flac", .bytes(value))
        case .`audioM4a`(let value): return ("audio/m4a", .bytes(value))
        case .`audioMp4`(let value): return ("audio/mp4", .bytes(value))
        case .`audioMpeg`(let value): return ("audio/mpeg", .bytes(value))
        case .`audioOgg`(let value): return ("audio/ogg", .bytes(value))
        case .`audioWav`(let value): return ("audio/wav", .bytes(value))
        case .`imageJpeg`(let value): return ("image/jpeg", .bytes(value))
        case .`imagePng`(let value): return ("image/png", .bytes(value))
        case .`imageWebp`(let value): return ("image/webp", .bytes(value))
        case .`videoMp4`(let value): return ("video/mp4", .bytes(value))
        case .`videoWebm`(let value): return ("video/webm", .bytes(value))
        }
    }
}

public struct UploadTenantAssetRequest: Sendable {
    public var `xLLMProxyRequestTimeoutSeconds`: Int64?
    public var body: UploadTenantAssetBody
    public init(`xLLMProxyRequestTimeoutSeconds`: Int64? = nil, body: UploadTenantAssetBody) {
        self.`xLLMProxyRequestTimeoutSeconds` = `xLLMProxyRequestTimeoutSeconds`
        self.body = body
    }
    func wire() throws -> SDKRequest {
        let path: [String: String] = [:]
        let query: [String: String] = [:]
        var headers: [String: String] = [:]
        if let value = `xLLMProxyRequestTimeoutSeconds` { headers["X-LLM-Proxy-Request-Timeout-Seconds"] = try wireParameter(value) }
        let (contentType, payload) = try body.wire()
        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)
    }
}

public enum UploadTenantAssetRepresentation: Sendable {
    case applicationFailure(ApplicationErrorEnvelope)
    case unrepresentedHTTPFailure(Data)
    case status201ApplicationJson(TenantAsset)
    case status400ApplicationJson(AssetErrorEnvelope)
    case status403ApplicationJson(ProviderErrorEnvelope)
    case status403TextPlain(String)
    case status413ApplicationJson(AssetErrorEnvelope)
    case status499Empty(EmptyBody)
    case status500ApplicationJson(AssetErrorEnvelope)
    case status504ApplicationJson(ProxyErrorEnvelope)
    case status504TextPlain(String)
    public func observedBody() throws -> ObservedBody {
        switch self {
        case .applicationFailure(let value): return .json(try wireJSON(value))
        case .unrepresentedHTTPFailure(let bytes):
            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)
        case .status201ApplicationJson(let value): return .json(try wireJSON(value))
        case .status400ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403ApplicationJson(let value): return .json(try wireJSON(value))
        case .status403TextPlain(let value): return .text(value)
        case .status413ApplicationJson(let value): return .json(try wireJSON(value))
        case .status499Empty: return .empty
        case .status500ApplicationJson(let value): return .json(try wireJSON(value))
        case .status504ApplicationJson(let value): return .json(try wireJSON(value))
        case .status504TextPlain(let value): return .text(value)
        }
    }
}

public struct UploadTenantAssetResult: TypedOperationResult {
    public let representation: UploadTenantAssetRepresentation
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(ApplicationErrorEnvelope.self, from: response.bytes) {
            representation = .applicationFailure(failure)
            return
        }
        if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }
        switch (response.status, media) {
        case (201, "application/json"): representation = .status201ApplicationJson(try JSONDecoder().decode(TenantAsset.self, from: response.bytes))
        case (400, "application/json"): representation = .status400ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        case (403, "application/json"): representation = .status403ApplicationJson(try JSONDecoder().decode(ProviderErrorEnvelope.self, from: response.bytes))
        case (403, "text/plain"): representation = .status403TextPlain(try response.text())
        case (413, "application/json"): representation = .status413ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        case (499, _): representation = .status499Empty(EmptyBody())
        case (500, "application/json"): representation = .status500ApplicationJson(try JSONDecoder().decode(AssetErrorEnvelope.self, from: response.bytes))
        case (504, "application/json"): representation = .status504ApplicationJson(try JSONDecoder().decode(ProxyErrorEnvelope.self, from: response.bytes))
        case (504, "text/plain"): representation = .status504TextPlain(try response.text())
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("uploadTenantAsset: undocumented status/content type \(response.status)/\(media)")
        }
    }
}

public extension Client {
    func uploadTenantAsset(_ input: UploadTenantAssetRequest) async throws -> UploadTenantAssetResult {
        let response: SDKResponse
        do { response = try await call(.uploadTenantAsset, input.wire()) }
        catch SDKError.http(let failure) { response = failure }
        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .uploadTenantAsset, identity: nil, code: code) }
        let result = try UploadTenantAssetResult(response: response)
        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .uploadTenantAsset, result: result, response: response) }
        return result
    }
}
