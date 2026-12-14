import Foundation
import LLMProxyClient

enum FixtureRunner {
    private struct Body: Codable, Sendable {
        let json: JSONValue?
        let text: String?
        let base64: String?
        let multipart: [Part]?
    }
    private struct Part: Decodable, Encodable, Sendable {
        let name: String
        let filename: String?
        let contentType: String?
        let text: String?
        let base64: String?
    }
    private struct Fixture: Decodable {
        struct Request: Decodable, Sendable {
            let path: [String: String]?
            let query: [String: String]?
            let headers: [String: String]?
            let contentType: String?
            let body: Body?
        }
        struct Response: Decodable { let body: Body? }
        let id: String
        let operationId: LLMProxyClient.Operation
        let request: Request
        let response: Response
    }
    private struct Manifest: Decodable {
        let mode: String
        let credential: String
        let sha256: String
        let cases: [Fixture]
        let recovery: [RecoveryCase]
    }
    private struct RecoveryCase: Decodable, Sendable {
        struct Policy: Decodable, Sendable { let maxReads: Int; let timeoutMs: Int }
        struct Submission: Decodable, Sendable { let operationId: LLMProxyClient.Operation; let request: Fixture.Request }
        let id: String
        let operationId: LLMProxyClient.Operation
        let request: Fixture.Request
        let identity: String
        let policy: Policy
        let submission: Submission?
        let allowConfirmedRetry: Bool?
        let cancelAfterMs: Int?
    }
    private struct RecoveryObservation: Encodable {
        let id: String
        let identity: String
        let outcome: String
        let status: Int?
        let observedOperation: LLMProxyClient.Operation?
    }
    private struct Result: Encodable {
        let id: String
        let operationId: LLMProxyClient.Operation
        let status: Int
        let headers: [String: String]
        let body: Body?
    }

    static func run(origin: String) async throws -> Int {
        let typedRequest = V2Request(messages: [.v2UserChatMessage(.init(role: .user, content: "Typed consumer"))], webSearch: .value(false), maxTokens: .value(0))
        let encodedRequest = try JSONEncoder().encode(typedRequest)
        let restoredRequest = try JSONDecoder().decode(V2Request.self, from: encodedRequest)
        guard restoredRequest.model == .omitted, restoredRequest.maxTokens == .value(0), restoredRequest.webSearch == .value(false) else { throw SDKError.invalidResponse("typed consumer presence mismatch") }
        let control = origin + "/__sdk_conformance__"
        let manifestData = try await exchange(control + "/manifest")
        let manifest = try JSONDecoder().decode(Manifest.self, from: manifestData)
        guard manifest.mode == "application", let url = URL(string: origin) else {
            throw SDKError.invalidRequest("Swift conformance requires application transport")
        }
        guard case .object(let contract) = try SDKContract.json(),
              contract["sha256"] == .string(manifest.sha256),
              case .object(let schemas)? = contract["schemas"], schemas["MediaOperationRequest"] != nil else {
            throw SDKError.invalidResponse("Swift package profile mismatch")
        }
        let credential = manifest.credential
        let client = try Client(applicationURL: url, accessToken: { credential })
        for fixture in manifest.cases {
            _ = try await exchange(control + "/case", body: JSONEncoder().encode(["id": fixture.id]))
            let response: SDKResponse
            let observed: ObservedBody
            do {
                let result = try await invoke(client, fixture.operationId, fixture.request)
                observed = try result.observedBody()
                response = result.response
            } catch let failure as any TypedHTTPFailure {
                observed = try failure.observedBody()
                response = failure.response
            }
            let result = Result(
                id: fixture.id, operationId: fixture.operationId,
                status: response.status, headers: response.headers,
                body: try responseBody(observed, encoding: fixture.response.body)
            )
            _ = try await exchange(control + "/result", body: JSONEncoder().encode(result))
        }
        for scenario in manifest.recovery {
            _ = try await exchange(control + "/recovery", body: JSONEncoder().encode(["id": scenario.id]))
            let task = Task { try await runRecovery(client, scenario) }
            let cancellation = Task {
                if let delay = scenario.cancelAfterMs {
                    try await Task.sleep(for: .milliseconds(delay)); task.cancel()
                }
            }
            let observation: RecoveryObservation
            do {
                let result = try await task.value
                observation = RecoveryObservation(id: scenario.id, identity: result.identity, outcome: "completed", status: result.response.status, observedOperation: result.observedOperation)
            } catch let failure as RecoveryFailure {
                observation = RecoveryObservation(id: scenario.id, identity: failure.identity, outcome: failure.outcome.rawValue, status: failure.response?.status, observedOperation: failure.observedOperation)
            }
            cancellation.cancel()
            _ = try await exchange(control + "/recovery-result", body: JSONEncoder().encode(observation))
        }
        _ = try await exchange(control + "/report")
        return manifest.cases.count
    }

    private static func responseBody(_ observed: ObservedBody, encoding: Body?) throws -> Body? {
        guard encoding != nil else { return nil }
        switch observed {
        case .empty: return nil
        case .json(let json): return Body(json: json, text: nil, base64: nil, multipart: nil)
        case .text(let text): return Body(json: nil, text: text, base64: nil, multipart: nil)
        case .binary(let bytes): return Body(json: nil, text: nil, base64: bytes.base64EncodedString(), multipart: nil)
        }
    }

    private static func decode<T: Decodable>(_ json: JSONValue?) throws -> T {
        guard let json else { throw SDKError.invalidRequest("missing fixture JSON") }
        return try JSONDecoder().decode(T.self, from: JSONEncoder().encode(json))
    }
    private static func parameter<T: Decodable>(_ source: String?) throws -> T {
        guard let source else { throw SDKError.invalidRequest("missing fixture parameter") }
        if let value = try? JSONDecoder().decode(T.self, from: JSONEncoder().encode(source)) { return value }
        return try JSONDecoder().decode(T.self, from: Data(source.utf8))
    }
    private static func optionalParameter<T: Decodable>(_ source: String?) throws -> T? {
        guard let source else { return nil }; return try parameter(source)
    }
    private static func file(_ parts: [Part], _ name: String) throws -> MultipartFile {
        guard let part = parts.first(where: { $0.name == name }), let filename = part.filename, let contentType = part.contentType else { throw SDKError.invalidRequest("missing fixture file") }
        let bytes = part.base64.flatMap { Data(base64Encoded: $0) } ?? Data((part.text ?? "").utf8)
        return MultipartFile(filename: filename, contentType: contentType, bytes: bytes)
    }
    private static func binary(_ body: Body?) throws -> Data {
        if let text = body?.text { return Data(text.utf8) }
        if let base64 = body?.base64, let bytes = Data(base64Encoded: base64) { return bytes }
        throw SDKError.invalidRequest("missing fixture binary")
    }
    private static func invoke(_ client: Client, _ operation: LLMProxyClient.Operation, _ request: Fixture.Request) async throws -> any TypedOperationResult {
        switch operation {
        case .cancelTenantMediaOperation: return try await client.cancelTenantMediaOperation(.init(operationId: try parameter(request.path?["operation_id"])))
        case .createChatCompletion: return try await client.createChatCompletion(.init(idempotencyKey: try optionalParameter(request.headers?["Idempotency-Key"]), xLLMProxyRequestTimeoutSeconds: try optionalParameter(request.headers?["X-LLM-Proxy-Request-Timeout-Seconds"]), body: .applicationJson(try decode(request.body?.json))))
        case .createFinancialQuote: return try await client.createFinancialQuote(.init(idempotencyKey: try parameter(request.headers?["Idempotency-Key"]), body: .applicationJson(try decode(request.body?.json))))
        case .createQuotedExecution: return try await client.createQuotedExecution(.init(quoteId: try parameter(request.path?["quote_id"]), body: .applicationJson(try decode(request.body?.json))))
        case .createResponse: return try await client.createResponse(.init(idempotencyKey: try optionalParameter(request.headers?["Idempotency-Key"]), xLLMProxyRequestTimeoutSeconds: try optionalParameter(request.headers?["X-LLM-Proxy-Request-Timeout-Seconds"]), body: .applicationJson(try decode(request.body?.json))))
        case .createTenantMediaOperation: return try await client.createTenantMediaOperation(.init(idempotencyKey: try parameter(request.headers?["Idempotency-Key"]), body: .applicationJson(try decode(request.body?.json))))
        case .createTranscription: return try await client.createTranscription(.init(idempotencyKey: try optionalParameter(request.headers?["Idempotency-Key"]), xLLMProxyRequestTimeoutSeconds: try optionalParameter(request.headers?["X-LLM-Proxy-Request-Timeout-Seconds"]), body: .multipartFormData(TranscriptionMultipart(model: request.body?.multipart?.first(where: { $0.name == "model" })?.text ?? "", file: try file(request.body?.multipart ?? [], "file"), responseFormat: request.body?.multipart?.first(where: { $0.name == "response_format" })?.text))))
        case .deleteTenantAsset: return try await client.deleteTenantAsset(.init(assetId: try parameter(request.path?["asset_id"])))
        case .downloadTenantAsset: return try await client.downloadTenantAsset(.init(assetId: try parameter(request.path?["asset_id"])))
        case .getApplicationFinancialRequest: return try await client.getApplicationFinancialRequest(.init(requestId: try parameter(request.path?["request_id"])))
        case .getApplicationFinancialRequestByIdempotency: return try await client.getApplicationFinancialRequestByIdempotency(.init(idempotencyKey: try parameter(request.headers?["Idempotency-Key"])))
        case .getFinancialQuote: return try await client.getFinancialQuote(.init(quoteId: try parameter(request.path?["quote_id"])))
        case .getFinancialQuoteByKey: return try await client.getFinancialQuoteByKey(.init(idempotencyKey: try parameter(request.headers?["Idempotency-Key"])))
        case .getProviderDiagnostics: return try await client.getProviderDiagnostics(.init(provider: try parameter(request.path?["provider"]), xLLMProxyRequestTimeoutSeconds: try optionalParameter(request.headers?["X-LLM-Proxy-Request-Timeout-Seconds"])))
        case .getProviderDiagnosticsHeaders: return try await client.getProviderDiagnosticsHeaders(.init(provider: try parameter(request.path?["provider"]), xLLMProxyRequestTimeoutSeconds: try optionalParameter(request.headers?["X-LLM-Proxy-Request-Timeout-Seconds"])))
        case .getPublicCapabilities: return try await client.getPublicCapabilities(.init())
        case .getQuotedExecution: return try await client.getQuotedExecution(.init(quoteId: try parameter(request.path?["quote_id"])))
        case .getTenantAsset: return try await client.getTenantAsset(.init(assetId: try parameter(request.path?["asset_id"])))
        case .getTenantIdentity: return try await client.getTenantIdentity(.init())
        case .getTenantMediaCapabilities: return try await client.getTenantMediaCapabilities(.init())
        case .getTenantMediaOperation: return try await client.getTenantMediaOperation(.init(operationId: try parameter(request.path?["operation_id"])))
        case .getTenantMediaVoice: return try await client.getTenantMediaVoice(.init(voiceId: try parameter(request.path?["voice_id"])))
        case .getTenantMediaVoicePreview: return try await client.getTenantMediaVoicePreview(.init(preview: try parameter(request.path?["preview"]), voiceId: try parameter(request.path?["voice_id"])))
        case .getTenantProviderResource: return try await client.getTenantProviderResource(.init(kind: try parameter(request.path?["kind"]), provider: try parameter(request.path?["provider"])))
        case .getV2StructuredRequest: return try await client.getV2StructuredRequest(.init(idempotencyKey: try parameter(request.headers?["Idempotency-Key"])))
        case .listClientModels: return try await client.listClientModels(.init(operation: try optionalParameter(request.query?["operation"])))
        case .listTenantMediaVoices: return try await client.listTenantMediaVoices(.init(provider: try parameter(request.query?["provider"]), category: try optionalParameter(request.query?["category"]), cursor: try optionalParameter(request.query?["cursor"]), includeTotalCount: try optionalParameter(request.query?["include_total_count"]), pageSize: try optionalParameter(request.query?["page_size"]), search: try optionalParameter(request.query?["search"]), sort: try optionalParameter(request.query?["sort"]), sortDirection: try optionalParameter(request.query?["sort_direction"]), voiceType: try optionalParameter(request.query?["voice_type"])))
        case .postDictation: return try await client.postDictation(.init(model: try optionalParameter(request.query?["model"]), provider: try optionalParameter(request.query?["provider"]), idempotencyKey: try optionalParameter(request.headers?["Idempotency-Key"]), xLLMProxyRequestTimeoutSeconds: try optionalParameter(request.headers?["X-LLM-Proxy-Request-Timeout-Seconds"]), body: .multipartFormData(DictationMultipart(audio: try file(request.body?.multipart ?? [], "audio")))))
        case .postSystemOne:
            let body: PostSystemOneBody
            if request.body?.base64 != nil {
                body = .preEncoded(contentType: request.contentType ?? "application/json", bytes: try binary(request.body))
            } else {
                body = .applicationJson(try decode(request.body?.json))
            }
            return try await client.postSystemOne(.init(contentEncoding: try optionalParameter(request.headers?["Content-Encoding"]), typeSafeDangerZoneImages: try optionalParameter(request.headers?["TypeSafe-Danger-Zone-Images"]), typeSafeDangerZoneLongContext: try optionalParameter(request.headers?["TypeSafe-Danger-Zone-Long-Context"]), xLLMProxyRequestTimeoutSeconds: try optionalParameter(request.headers?["X-LLM-Proxy-Request-Timeout-Seconds"]), body: body))
        case .postV2Messages: return try await client.postV2Messages(.init(format: try optionalParameter(request.query?["format"]), provider: try optionalParameter(request.query?["provider"]), store: try optionalParameter(request.query?["store"]), accept: try optionalParameter(request.headers?["Accept"]), idempotencyKey: try optionalParameter(request.headers?["Idempotency-Key"]), prefer: try optionalParameter(request.headers?["Prefer"]), xLLMProxyRequestTimeoutSeconds: try optionalParameter(request.headers?["X-LLM-Proxy-Request-Timeout-Seconds"]), body: .applicationJson(try decode(request.body?.json))))
        case .releaseFinancialQuote: return try await client.releaseFinancialQuote(.init(quoteId: try parameter(request.path?["quote_id"]), body: .applicationJson(try decode(request.body?.json))))
        case .uploadTenantAsset: return try await client.uploadTenantAsset(.init(xLLMProxyRequestTimeoutSeconds: try optionalParameter(request.headers?["X-LLM-Proxy-Request-Timeout-Seconds"]), body: try uploadBody(request)))
        }
    }
    private static func uploadBody(_ request: Fixture.Request) throws -> UploadTenantAssetBody {
        switch request.contentType {
        case "application/json": return .applicationJson(try decode(request.body?.json))
        case "application/octet-stream": return .applicationOctetStream(try binary(request.body))
        case "application/x-subrip": return .applicationXSubrip(try binary(request.body))
        case "audio/flac": return .audioFlac(try binary(request.body))
        case "audio/m4a": return .audioM4a(try binary(request.body))
        case "audio/mp4": return .audioMp4(try binary(request.body))
        case "audio/mpeg": return .audioMpeg(try binary(request.body))
        case "audio/ogg": return .audioOgg(try binary(request.body))
        case "audio/wav": return .audioWav(try binary(request.body))
        case "image/jpeg": return .imageJpeg(try binary(request.body))
        case "image/png": return .imagePng(try binary(request.body))
        case "image/webp": return .imageWebp(try binary(request.body))
        case "video/mp4": return .videoMp4(try binary(request.body))
        case "video/webm": return .videoWebm(try binary(request.body))
        default: throw SDKError.invalidRequest("unknown upload fixture media")
        }
    }

    private static func runRecovery(_ client: Client, _ scenario: RecoveryCase) async throws -> RecoveredResult {
        let policy = try RecoveryPolicy(maxReads: scenario.policy.maxReads, timeoutMs: scenario.policy.timeoutMs)
        if let submission = scenario.submission {
            guard submission.operationId == .postV2Messages else { throw SDKError.invalidRequest("unknown recovery submission") }
            let wire = submission.request
            let request = PostV2MessagesRequest(
                format: try optionalParameter(wire.query?["format"]), provider: wire.query?["provider"], store: try optionalParameter(wire.query?["store"]),
                accept: wire.headers?["Accept"], idempotencyKey: wire.headers?["Idempotency-Key"], prefer: try optionalParameter(wire.headers?["Prefer"]),
                xLLMProxyRequestTimeoutSeconds: try optionalParameter(wire.headers?["X-LLM-Proxy-Request-Timeout-Seconds"]),
                body: .applicationJson(try decode(wire.body?.json)))
            return try await client.submitAndRecoverNative(request, policy: policy, allowConfirmedRetry: scenario.allowConfirmedRetry ?? false)
        }
        let request: RecoveryRequest
        switch scenario.operationId {
        case .getV2StructuredRequest: request = .native(.init(idempotencyKey: try parameter(scenario.request.headers?["Idempotency-Key"])))
        case .getTenantMediaOperation: request = .media(.init(operationId: try parameter(scenario.request.path?["operation_id"])))
        case .getQuotedExecution: request = .quoted(.init(quoteId: try parameter(scenario.request.path?["quote_id"])))
        case .getFinancialQuoteByKey: request = .quote(.init(idempotencyKey: try parameter(scenario.request.headers?["Idempotency-Key"])))
        case .getApplicationFinancialRequestByIdempotency: request = .financial(.init(idempotencyKey: try parameter(scenario.request.headers?["Idempotency-Key"])))
        default: throw SDKError.invalidRequest("operation is not a recovery read")
        }
        return try await client.recoverStatus(request, identity: scenario.identity, policy: policy)
    }

    private static func exchange(_ address: String, body: Data? = nil) async throws -> Data {
        guard let url = URL(string: address) else { throw SDKError.invalidRequest("invalid fixture URL") }
        var request = URLRequest(url: url)
        request.httpMethod = body == nil ? "GET" : "POST"
        request.httpBody = body
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        let (bytes, response) = try await URLSession.shared.data(for: request)
        guard let response = response as? HTTPURLResponse, (200..<300).contains(response.statusCode) else {
            throw SDKError.invalidResponse(String(data: bytes, encoding: .utf8) ?? "fixture control failed")
        }
        return bytes
    }
}
