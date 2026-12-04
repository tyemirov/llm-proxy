package com.mprlab.llmproxy.sdk

import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withTimeout
import kotlin.coroutines.coroutineContext

class RecoveryPolicy(val maxReads: Int = 1, val timeoutMs: Long = 30_000, val pollMs: Long = 25) {
    init { if(maxReads !in 1..64 || timeoutMs <= 0 || pollMs < 0) throw SDKInputException("sdk_recovery_policy_invalid") }
}
enum class RecoveryOutcome(val value: String) { EXHAUSTED("exhausted"), UNCERTAIN("uncertain"), DEADLINE("deadline"), HTTP_FAILURE("http_failure") }
class RecoveryException(val outcome: RecoveryOutcome, val identity: String, val lastResponse: SDKResponse?, val observedOperation: Operation?) :
    java.io.IOException("sdk_recovery_${outcome.value}: identity=$identity")
enum class RecoveryState { RUNNING, COMPLETED, EXHAUSTED, UNCERTAIN, DEADLINE, CANCELLED, HTTP_FAILURE }
data class RecoveryObservation(val identity: String, val state: RecoveryState, val observedOperation: Operation?, val lastResponse: SDKResponse?)
/** A single-session observation that survives cancellation of the caller's coroutine. */
class RecoveryHandle(val identity: String) {
    private val claimed=java.util.concurrent.atomic.AtomicBoolean(false)
    private val current=java.util.concurrent.atomic.AtomicReference(RecoveryObservation(identity,RecoveryState.RUNNING,null,null))
    val observation: RecoveryObservation get()=current.get()
    init { if(identity.isBlank())throw SDKInputException("sdk_recovery_identity_missing") }
    internal fun begin(identity: String) { if(this.identity!=identity || !claimed.compareAndSet(false,true))throw SDKInputException("sdk_recovery_handle_reuse") }
    internal fun publish(state: RecoveryState, operation: Operation?, response: SDKResponse?) { current.set(RecoveryObservation(identity,state,operation,response)) }
}
data class RecoveredResult(val identity: String, val result: OperationResult, val observedOperation: Operation) { val response get() = result.raw }

sealed class StatusRecoveryRequest protected constructor(internal val operation: Operation) {
    internal abstract fun wire(): SDKRequest
    class Structured(val request: GetV2StructuredRequestRequest) : StatusRecoveryRequest(Operation.GET_V2_STRUCTURED_REQUEST) { override fun wire() = request.wire() }
    class Media(val request: GetTenantMediaOperationRequest) : StatusRecoveryRequest(Operation.GET_TENANT_MEDIA_OPERATION) { override fun wire() = request.wire() }
    class QuotedExecution(val request: GetQuotedExecutionRequest) : StatusRecoveryRequest(Operation.GET_QUOTED_EXECUTION) { override fun wire() = request.wire() }
    class Quote(val request: GetFinancialQuoteByKeyRequest) : StatusRecoveryRequest(Operation.GET_FINANCIAL_QUOTE_BY_KEY) { override fun wire() = request.wire() }
    class FinancialRequest(val request: GetApplicationFinancialRequestByIdempotencyRequest) : StatusRecoveryRequest(Operation.GET_APPLICATION_FINANCIAL_REQUEST_BY_IDEMPOTENCY) { override fun wire() = request.wire() }
}
private val statusOperations = setOf(Operation.GET_V2_STRUCTURED_REQUEST, Operation.GET_TENANT_MEDIA_OPERATION, Operation.GET_QUOTED_EXECUTION, Operation.GET_FINANCIAL_QUOTE_BY_KEY, Operation.GET_APPLICATION_FINANCIAL_REQUEST_BY_IDEMPOTENCY)
suspend fun Client.recoverStatus(request: StatusRecoveryRequest, identity: String, policy: RecoveryPolicy = RecoveryPolicy(), handle: RecoveryHandle = RecoveryHandle(identity)): RecoveredResult =
    recoverStatus(request.operation, request.wire(), identity, policy, handle)

suspend fun Client.recoverStatus(operation: Operation, request: SDKRequest, identity: String, policy: RecoveryPolicy = RecoveryPolicy(), handle: RecoveryHandle = RecoveryHandle(identity)): RecoveredResult {
    validateRecoveryIdentity(operation, request, identity)
    return RecoverySession(this, identity, policy, handle).run { read(operation, request) }
}
suspend fun Client.submitAndRecoverNative(request: PostV2MessagesRequest, policy: RecoveryPolicy = RecoveryPolicy(), allowConfirmedRetry: Boolean = false, handle: RecoveryHandle? = null): RecoveredResult {
    val wire = request.wire()
    val identity = wire.headers.entries.singleOrNull { it.key.equals("Idempotency-Key", true) }?.value ?: throw SDKInputException("sdk_recovery_identity_missing")
    if(allowConfirmedRetry && wire.headers.entries.any { it.key.equals("Prefer",true) && it.value == "respond-async" }) throw SDKInputException("sdk_recovery_async_retry_forbidden")
    return RecoverySession(this, identity, policy, handle ?: RecoveryHandle(identity)).run {
        var response = exchange(Operation.POST_V2_MESSAGES, wire)
        if(response != null && !shouldRead(Operation.POST_V2_MESSAGES, response)) return@run completedOrThrow(Operation.POST_V2_MESSAGES, response)
        try {
            read(Operation.GET_V2_STRUCTURED_REQUEST, SDKRequest(headers=mapOf("Idempotency-Key" to identity)))
        } catch (failure: RecoveryException) {
            val confirmed = failure.lastResponse
            if(!allowConfirmedRetry || confirmed == null || errorCode(confirmed) != "structured_request_failed" || confirmed.headers["x-llm-proxy-retry-allowed"] != "same-intent") throw failure
            waitBeforeNext(confirmed)
            response = exchange(Operation.POST_V2_MESSAGES, wire)
            if(response != null && !shouldRead(Operation.POST_V2_MESSAGES,response)) completedOrThrow(Operation.POST_V2_MESSAGES,response)
            else read(Operation.GET_V2_STRUCTURED_REQUEST, SDKRequest(headers=mapOf("Idempotency-Key" to identity)))
        }
    }
}
private fun validateRecoveryIdentity(operation: Operation, request: SDKRequest, identity: String) {
    if(operation !in statusOperations || identity.isBlank()) throw SDKInputException("sdk_recovery_operation_invalid")
    val original = when(operation) {
        Operation.GET_TENANT_MEDIA_OPERATION -> request.path["operation_id"]
        Operation.GET_QUOTED_EXECUTION -> request.path["quote_id"]
        else -> request.headers.entries.singleOrNull { it.key.equals("Idempotency-Key",true) }?.value
    }
    if(original != identity) throw SDKInputException("sdk_recovery_identity_mismatch")
}
private class RecoverySession(val client: Client, val identity: String, val policy: RecoveryPolicy, val handle: RecoveryHandle) {
    init { handle.begin(identity) }
    private var lastResponse: SDKResponse? = null
    private var lastOperation: Operation? = null
    private val start = System.nanoTime()
    private var reads = 0
    private fun remaining(): Long = policy.timeoutMs - (System.nanoTime()-start)/1_000_000
    suspend fun run(action: suspend RecoverySession.() -> RecoveredResult): RecoveredResult = try {
        action().also { handle.publish(RecoveryState.COMPLETED,it.observedOperation,it.response) }
    } catch (failure: RecoveryException) {
        handle.publish(RecoveryState.valueOf(failure.outcome.name),lastOperation,lastResponse)
        throw failure
    } catch (cancelled: CancellationException) {
        handle.publish(RecoveryState.CANCELLED,lastOperation,lastResponse)
        throw cancelled
    }
    fun failure(outcome: RecoveryOutcome) = RecoveryException(outcome,identity,lastResponse,lastOperation)
    suspend fun exchange(operation: Operation, request: SDKRequest): SDKResponse? {
        coroutineContext.ensureActive()
        if(remaining()<=0) throw failure(RecoveryOutcome.DEADLINE)
        return try { withTimeout(remaining()) { client.exchange(operation,request) }.also { lastResponse=it;lastOperation=operation;handle.publish(RecoveryState.RUNNING,operation,it) } }
        catch (_: SDKTransportException) { null }
        catch (_: TimeoutCancellationException) { coroutineContext.ensureActive(); throw failure(RecoveryOutcome.DEADLINE) }
    }
    suspend fun read(operation: Operation, request: SDKRequest): RecoveredResult {
        while(reads < policy.maxReads) {
            reads++
            val response=exchange(operation,request)
            if(response != null && !shouldRead(operation,response)) return completedOrThrow(operation,response)
            if(reads>=policy.maxReads) throw failure(if(response == null || response.statusCode in setOf(408,429) || response.statusCode>=500 || (response.statusCode==404 && errorCode(response)=="structured_request_not_found")) RecoveryOutcome.UNCERTAIN else RecoveryOutcome.EXHAUSTED)
            waitBeforeNext(response)
        }
        throw failure(RecoveryOutcome.EXHAUSTED)
    }
    suspend fun waitBeforeNext(response: SDKResponse?) {
        val wait=maxOf(policy.pollMs,retryDelay(response?.retryAfter))
        if(wait>=remaining()) { if(remaining()>0) delay(remaining()); throw failure(RecoveryOutcome.DEADLINE) }
        delay(wait)
    }
    fun completedOrThrow(operation: Operation,response: SDKResponse): RecoveredResult {
        if(response.statusCode !in 200..299 && (errorCode(response)?.contains("uncertain") == true || errorCode(response)?.contains("outcome_unknown") == true)) throw failure(RecoveryOutcome.UNCERTAIN)
        if(response.statusCode !in 200..299) throw failure(RecoveryOutcome.HTTP_FAILURE)
        return RecoveredResult(identity,decodeRecoveryResponse(operation,response),operation)
    }
}
private fun decodeRecoveryResponse(operation: Operation,response: SDKResponse): OperationResult = when(operation) {
    Operation.POST_V2_MESSAGES -> PostV2MessagesResult.decode(response)
    Operation.GET_V2_STRUCTURED_REQUEST -> GetV2StructuredRequestResult.decode(response)
    Operation.GET_TENANT_MEDIA_OPERATION -> GetTenantMediaOperationResult.decode(response)
    Operation.GET_QUOTED_EXECUTION -> GetQuotedExecutionResult.decode(response)
    Operation.GET_FINANCIAL_QUOTE_BY_KEY -> GetFinancialQuoteByKeyResult.decode(response)
    Operation.GET_APPLICATION_FINANCIAL_REQUEST_BY_IDEMPOTENCY -> GetApplicationFinancialRequestByIdempotencyResult.decode(response)
    else -> throw SDKInputException("sdk_recovery_operation_invalid")
}
private fun jsonFields(response: SDKResponse): Map<String,JSONValue>? = if(response.body.isEmpty() || response.headers["content-type"]?.substringBefore(';')?.trim()?.lowercase() != "application/json") null else try { JSONValue.parse(response.text()).obj() } catch (_: SDKInputException) { null }
private fun state(response: SDKResponse): String? = (jsonFields(response)?.get("state") as? JSONValue.Text)?.value
private fun errorCode(response: SDKResponse): String? { val error=jsonFields(response)?.get("error"); return when(error) { is JSONValue.ObjectValue -> (error.fields["code"] as? JSONValue.Text)?.value; is JSONValue.Text -> error.value; else -> null } }
private fun shouldRead(operation: Operation,response: SDKResponse): Boolean {
    val code=errorCode(response)
    if (response.statusCode == 502 && code == "application_request_uncertain") return true
    if(code == "structured_request_failed" || code?.contains("outcome_unknown") == true || code?.contains("expired") == true || code?.contains("uncertain") == true) return false
    if(operation==Operation.GET_TENANT_MEDIA_OPERATION && state(response) in setOf("uncertain","failed","expired","cancelled","succeeded")) return false
    if(response.statusCode==202) return true
    if(operation==Operation.GET_TENANT_MEDIA_OPERATION && state(response) in setOf("queued","running")) return true
    if(operation==Operation.GET_V2_STRUCTURED_REQUEST && response.statusCode==404 && code=="structured_request_not_found") return true
    return response.statusCode in setOf(408,429) || response.statusCode>=500
}
private fun retryDelay(value: String?): Long {
    if(value==null) return 0
    value.toBigDecimalOrNull()?.let { seconds -> val milliseconds=seconds.multiply(1000.toBigDecimal()).setScale(0,java.math.RoundingMode.CEILING); return if(milliseconds>Long.MAX_VALUE.toBigDecimal())Long.MAX_VALUE else milliseconds.toLong().coerceAtLeast(0) }
    return try { (ZonedDateTime.parse(value,DateTimeFormatter.RFC_1123_DATE_TIME).toInstant().toEpochMilli()-System.currentTimeMillis()).coerceAtLeast(0) } catch (_: java.time.format.DateTimeParseException) { 0 }
}
