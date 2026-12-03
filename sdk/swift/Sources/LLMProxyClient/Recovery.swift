import Foundation

public struct RecoveryPolicy: Sendable {
    public let maxReads: Int
    public let timeoutMs: Int
    public let pollMs: Int
    public init(maxReads: Int = 1, timeoutMs: Int = 30_000, pollMs: Int = 25) throws {
        guard (1...64).contains(maxReads), timeoutMs > 0, pollMs >= 0 else { throw SDKError.invalidRequest("recovery requires 1...64 reads, a positive timeout and nonnegative poll interval") }
        self.maxReads = maxReads; self.timeoutMs = timeoutMs; self.pollMs = pollMs
    }
}
public enum RecoveryRequest: Sendable {
    case native(GetV2StructuredRequestRequest)
    case media(GetTenantMediaOperationRequest)
    case quoted(GetQuotedExecutionRequest)
    case quote(GetFinancialQuoteByKeyRequest)
    case financial(GetApplicationFinancialRequestByIdempotencyRequest)
    public var operation: Operation {
        switch self {
        case .native: return .getV2StructuredRequest
        case .media: return .getTenantMediaOperation
        case .quoted: return .getQuotedExecution
        case .quote: return .getFinancialQuoteByKey
        case .financial: return .getApplicationFinancialRequestByIdempotency
        }
    }
    var identity: String {
        switch self {
        case .native(let request): return request.idempotencyKey
        case .media(let request): return request.operationId
        case .quoted(let request): return request.quoteId
        case .quote(let request): return request.idempotencyKey
        case .financial(let request): return request.idempotencyKey
        }
    }
}
public enum RecoveryOutcome: String, Sendable { case completed, exhausted, uncertain, deadline, cancelled; case httpFailure = "http_failure" }
public struct RecoveryFailure: Error, Sendable {
    public let identity: String
    public let outcome: RecoveryOutcome
    public let response: SDKResponse?
    public let observedOperation: Operation?
}
public struct RecoveredResult: Sendable {
    public let identity: String
    public let observedOperation: Operation
    public let result: any TypedOperationResult
    public var response: SDKResponse { result.response }
}
private enum RecoveryClockError: Error { case deadline }
private func bounded<Value: Sendable>(_ deadline: ContinuousClock.Instant, _ action: @escaping @Sendable () async throws -> Value) async throws -> Value {
    try Task.checkCancellation()
    guard ContinuousClock.now < deadline else { throw RecoveryClockError.deadline }
    return try await withThrowingTaskGroup(of: Value.self) { group in
        group.addTask { try await action() }
        group.addTask { try await ContinuousClock().sleep(until: deadline); throw RecoveryClockError.deadline }
        defer { group.cancelAll() }
        guard let value = try await group.next() else { throw RecoveryClockError.deadline }
        return value
    }
}
public extension Client {
    func recoverStatus(_ request: RecoveryRequest, identity: String, policy: RecoveryPolicy) async throws -> RecoveredResult {
        guard identity == request.identity, !identity.isEmpty else { throw SDKError.invalidRequest("recovery identity differs from original request") }
        let deadline = ContinuousClock.now.advanced(by: .milliseconds(policy.timeoutMs))
        var remainingReads = policy.maxReads
        return try await recoverStatus(request, identity: identity, policy: policy, deadline: deadline, remainingReads: &remainingReads)
    }

    private func recoverStatus(_ request: RecoveryRequest, identity: String, policy: RecoveryPolicy, deadline: ContinuousClock.Instant, remainingReads: inout Int, previous: SDKResponse? = nil, previousOperation: Operation? = nil) async throws -> RecoveredResult {
        var last = previous
        var observed = previousOperation
        var outcome = RecoveryOutcome.uncertain
        while remainingReads > 0 {
            remainingReads -= 1
            var timing: SDKResponse?
            do {
                try Task.checkCancellation()
                guard ContinuousClock.now < deadline else { throw RecoveryClockError.deadline }
                let result = try await bounded(deadline) { try await self.readRecovery(request) }
                last = result.response
                observed = request.operation
                timing = last
                if !isPending(result.response, operation: request.operation) {
                    return RecoveredResult(identity: identity, observedOperation: request.operation, result: result)
                }
                outcome = .exhausted
            } catch let failure as any TypedHTTPFailure {
                last = failure.response
                observed = request.operation
                timing = last
                if !isRecoverable(failure.response, operation: request.operation) {
                    throw RecoveryFailure(identity: identity, outcome: isUncertain(failure.response) ? .uncertain : .httpFailure, response: last, observedOperation: request.operation)
                }
                outcome = .uncertain
            } catch is CancellationError {
                throw RecoveryFailure(identity: identity, outcome: .cancelled, response: last, observedOperation: observed)
            } catch RecoveryClockError.deadline {
                throw RecoveryFailure(identity: identity, outcome: .deadline, response: last, observedOperation: observed)
            } catch let failure as OperationTransportFailure {
                if Task.isCancelled || failure.cancelled { throw RecoveryFailure(identity: identity, outcome: .cancelled, response: last, observedOperation: observed) }
                outcome = .uncertain
            }
            if remainingReads > 0 {
                do {
                    let delay = retryDelay(timing?.retryAfter, minimum: policy.pollMs)
                    try await bounded(deadline) { try await Task.sleep(for: .milliseconds(delay)); return true }
                } catch is CancellationError {
                    throw RecoveryFailure(identity: identity, outcome: .cancelled, response: last, observedOperation: observed)
                } catch {
                    throw RecoveryFailure(identity: identity, outcome: .deadline, response: last, observedOperation: observed)
                }
            }
        }
        throw RecoveryFailure(identity: identity, outcome: outcome, response: last, observedOperation: observed)
    }

    func submitAndRecoverNative(_ request: PostV2MessagesRequest, policy: RecoveryPolicy, allowConfirmedRetry: Bool = false) async throws -> RecoveredResult {
        guard let identity = request.idempotencyKey, !identity.isEmpty else { throw SDKError.invalidRequest("native recovery requires the original Idempotency-Key") }
        let deadline = ContinuousClock.now.advanced(by: .milliseconds(policy.timeoutMs))
        var remainingReads = policy.maxReads
        var canRetry = allowConfirmedRetry && request.prefer == nil
        var last: SDKResponse?
        var observed: Operation?
        while true {
            do {
                let result = try await bounded(deadline) { try await self.postV2Messages(request) }
                last = result.response
                observed = .postV2Messages
                if !result.pending { return RecoveredResult(identity: identity, observedOperation: .postV2Messages, result: result) }
            } catch let failure as any TypedHTTPFailure {
                last = failure.response
                observed = .postV2Messages
                if !isRecoverable(failure.response, operation: .postV2Messages) {
                    throw RecoveryFailure(identity: identity, outcome: isUncertain(failure.response) ? .uncertain : .httpFailure, response: last, observedOperation: .postV2Messages)
                }
            } catch is CancellationError {
                throw RecoveryFailure(identity: identity, outcome: .cancelled, response: last, observedOperation: observed)
            } catch RecoveryClockError.deadline {
                throw RecoveryFailure(identity: identity, outcome: .deadline, response: last, observedOperation: observed)
            } catch let failure as OperationTransportFailure {
                if Task.isCancelled || failure.cancelled { throw RecoveryFailure(identity: identity, outcome: .cancelled, response: last, observedOperation: observed) }
            }
            do {
                return try await recoverStatus(.native(.init(idempotencyKey: identity)), identity: identity, policy: policy, deadline: deadline, remainingReads: &remainingReads, previous: last, previousOperation: observed)
            } catch let failure as RecoveryFailure {
                guard canRetry, failure.outcome == .httpFailure, let response = failure.response, permitsConfirmedRetry(response) else { throw failure }
                canRetry = false
                last = response
                observed = failure.observedOperation
                do {
                    let delay = retryDelay(response.retryAfter, minimum: policy.pollMs)
                    try await bounded(deadline) { try await Task.sleep(for: .milliseconds(delay)); return true }
                } catch is CancellationError {
                    throw RecoveryFailure(identity: identity, outcome: .cancelled, response: last, observedOperation: observed)
                } catch {
                    throw RecoveryFailure(identity: identity, outcome: .deadline, response: last, observedOperation: observed)
                }
            }
        }
    }

    private func readRecovery(_ request: RecoveryRequest) async throws -> any TypedOperationResult {
        switch request {
        case .native(let input): return try await getV2StructuredRequest(input)
        case .media(let input): return try await getTenantMediaOperation(input)
        case .quoted(let input): return try await getQuotedExecution(input)
        case .quote(let input): return try await getFinancialQuoteByKey(input)
        case .financial(let input): return try await getApplicationFinancialRequestByIdempotency(input)
        }
    }
}
private func isPending(_ response: SDKResponse, operation: Operation) -> Bool {
    if response.pending { return true }
    guard operation == .getTenantMediaOperation, case .object(let object) = try? response.json(), case .string(let state)? = object["state"] else { return false }
    return ["queued", "running"].contains(state)
}
private func isRecoverable(_ response: SDKResponse, operation: Operation) -> Bool {
    if operation == .getV2StructuredRequest && response.status == 404 && response.errorCode == "structured_request_not_found" { return true }
    if let code = response.errorCode, ["structured_request_failed", "structured_request_outcome_unknown", "hosted_result_expired"].contains(code) { return false }
    return response.status == 429 || response.status == 408 || (500..<600).contains(response.status)
}
private func isUncertain(_ response: SDKResponse) -> Bool {
    response.errorCode == "structured_request_outcome_unknown"
}
private func permitsConfirmedRetry(_ response: SDKResponse) -> Bool {
    response.errorCode == "structured_request_failed" && response.headers["x-llm-proxy-retry-allowed"] == "same-intent"
}
func retryDelay(_ value: String?, minimum: Int, now: Date = Date()) -> Int {
    guard let value else { return minimum }
    if let seconds = Double(value), seconds.isFinite, seconds >= 0 { return max(minimum, Int(min(seconds * 1000, Double(Int.max / 2)))) }
    let format = DateFormatter(); format.locale = Locale(identifier: "en_US_POSIX"); format.timeZone = TimeZone(secondsFromGMT: 0); format.dateFormat = "EEE, dd MMM yyyy HH:mm:ss zzz"
    guard let date = format.date(from: value) else { return minimum }
    return max(minimum, Int(max(0, date.timeIntervalSince(now) * 1000)))
}
