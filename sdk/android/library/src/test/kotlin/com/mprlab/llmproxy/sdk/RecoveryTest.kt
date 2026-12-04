package com.mprlab.llmproxy.sdk

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Test

class RecoveryTest {
    private val identity="typed-recovery-key"
    private fun response(status: Int, body: String, headers: Map<String,String> = emptyMap()) = SDKResponse(status,body.toByteArray(),mapOf("Content-Type" to "application/json")+headers)
    private fun native() = PostV2MessagesRequest(body=V2Request(messages=listOf(V2ChatMessage.AsV2UserChatMessage(V2UserChatMessage(content="same intent")))) ,headers=PostV2MessagesHeaders(idempotencyKey=Field.Present(identity)))
    @Test fun lostSubmissionReconcilesOriginalIdentityWithoutAnotherDispatch() = runBlocking {
        val calls=mutableListOf<WireRequest>()
        val client=Client(ClientConfig("https://app.example") { "token" },Transport { wire ->
            calls.add(wire)
            if(calls.size==1)throw SDKTransportException("lost after acceptance")
            response(200,"{\"decision\":true}")
        })
        val result=client.submitAndRecoverNative(native(),RecoveryPolicy(2,5000))
        assertEquals(identity,result.identity);assertEquals(Operation.GET_V2_STRUCTURED_REQUEST,result.observedOperation)
        assertEquals(listOf("POST","GET"),calls.map { it.method }); assertEquals(identity,calls.last().headers["idempotency-key"])
    }
    @Test fun unknownIdentityRemainsUncertainAndNeverResubmits() = runBlocking {
        var calls=0
        val client=Client(ClientConfig("https://app.example") { "token" },Transport { wire -> calls++; if(wire.method=="POST")throw SDKTransportException("lost"); response(404,"{\"error\":{\"code\":\"structured_request_not_found\"}}") })
        try { client.submitAndRecoverNative(native(),RecoveryPolicy(2,5000,pollMs=0),true);fail("expected uncertain") }
        catch(failure: RecoveryException) { assertEquals(RecoveryOutcome.UNCERTAIN,failure.outcome);assertEquals(identity,failure.identity);assertEquals(404,failure.lastResponse!!.statusCode) }
        assertEquals(3,calls)
    }
    @Test fun confirmedSameIntentRetryRequiresOptInAndPreservesExactBytes() = runBlocking {
        val calls=mutableListOf<WireRequest>()
        val client=Client(ClientConfig("https://app.example") { "token" },Transport { wire -> calls.add(wire); when(calls.size) { 1->response(429,"{\"error\":{\"code\":\"provider_rate_limited\"}}") ;2->response(429,"{\"error\":{\"code\":\"structured_request_failed\"}}",mapOf("X-LLM-Proxy-Retry-Allowed" to "same-intent"));else->response(200,"{\"decision\":true}") } })
        val result=client.submitAndRecoverNative(native(),RecoveryPolicy(2,5000),true)
        assertEquals(Operation.POST_V2_MESSAGES,result.observedOperation);assertEquals(3,calls.size)
        assertArrayEquals(calls.first().body,calls.last().body);assertEquals(calls.first().headers,calls.last().headers)
    }
    @Test fun cancellationRetainsIdentityWithoutServerCancellation() = runBlocking {
        val observed=CompletableDeferred<Unit>();val handle=RecoveryHandle(identity);var calls=0
        val client=Client(ClientConfig("https://app.example") { "token" },Transport { calls++;observed.complete(Unit); response(429,"",mapOf("Retry-After" to "5")) })
        val job=launch { try { client.recoverStatus(Operation.GET_V2_STRUCTURED_REQUEST,SDKRequest(headers=mapOf("Idempotency-Key" to identity)),identity,RecoveryPolicy(4,10000),handle) } catch(cancelled: CancellationException) { throw cancelled } }
        observed.await();job.cancelAndJoin()
        assertEquals(identity,handle.observation.identity);assertEquals(RecoveryState.CANCELLED,handle.observation.state);assertEquals(429,handle.observation.lastResponse!!.statusCode);assertEquals(1,calls)
    }
    @Test fun callerDeadlinePreservesCancellationIdentityAndLastResponse() = runBlocking {
        val handle=RecoveryHandle(identity)
        val client=Client(ClientConfig("https://app.example") { "token" },Transport { response(429,"",mapOf("Retry-After" to "5")) })
        try { kotlinx.coroutines.withTimeout(50) { client.recoverStatus(Operation.GET_V2_STRUCTURED_REQUEST,SDKRequest(headers=mapOf("Idempotency-Key" to identity)),identity,RecoveryPolicy(4,10000),handle) };fail("expected cancellation") }
        catch(cancelled: CancellationException) { val observation=handle.observation;assertEquals(RecoveryState.CANCELLED,observation.state);assertEquals(identity,observation.identity);assertEquals(429,observation.lastResponse!!.statusCode) }
    }
    @Test fun codedTransientReadReconcilesAndExhaustionRetainsUncertainty() = runBlocking {
        var reads=0
        val client=Client(ClientConfig("https://app.example") { "token" },Transport { reads++; response(429,"{\"error\":{\"code\":\"provider_rate_limited\"}}") })
        try { client.recoverStatus(Operation.GET_V2_STRUCTURED_REQUEST,SDKRequest(headers=mapOf("Idempotency-Key" to identity)),identity,RecoveryPolicy(2,5000,pollMs=0));fail("expected uncertain") }
        catch(failure: RecoveryException) { assertEquals(RecoveryOutcome.UNCERTAIN,failure.outcome);assertEquals(429,failure.lastResponse!!.statusCode) }
        assertEquals(2,reads)
    }
    @Test fun confirmedRetryHonorsCooldownWithinOneBudget() = runBlocking {
        var calls=0
        val client=Client(ClientConfig("https://app.example") { "token" },Transport { calls++; if(calls==1)response(429,"{\"error\":{\"code\":\"provider_rate_limited\"}}") else response(429,"{\"error\":{\"code\":\"structured_request_failed\"}}",mapOf("X-LLM-Proxy-Retry-Allowed" to "same-intent","Retry-After" to "10")) })
        try { client.submitAndRecoverNative(native(),RecoveryPolicy(2,50),true);fail("expected deadline") }
        catch(failure: RecoveryException) { assertEquals(RecoveryOutcome.DEADLINE,failure.outcome);assertEquals(429,failure.lastResponse!!.statusCode) }
        assertEquals(2,calls)
    }
    @Test fun cancellationBeforeFirstResponseHasIdentityAndNoInventedResponse() = runBlocking {
        val handle=RecoveryHandle(identity);val entered=CompletableDeferred<Unit>();val calls=mutableListOf<String>()
        val client=Client(ClientConfig("https://app.example") { "token" },Transport { wire -> calls.add(wire.method);entered.complete(Unit);kotlinx.coroutines.awaitCancellation() })
        val job=launch { client.recoverStatus(Operation.GET_V2_STRUCTURED_REQUEST,SDKRequest(headers=mapOf("Idempotency-Key" to identity)),identity,RecoveryPolicy(4,10000),handle) }
        entered.await();job.cancelAndJoin()
        assertEquals(RecoveryState.CANCELLED,handle.observation.state);assertEquals(identity,handle.observation.identity);assertNull(handle.observation.lastResponse);assertNull(handle.observation.observedOperation);assertEquals(listOf("GET"),calls)
    }
    @Test fun pendingThenTransportFailureRetainsMatchingCompleteObservation() = runBlocking {
        val handle=RecoveryHandle(identity);var calls=0
        val client=Client(ClientConfig("https://app.example") { "token" },Transport { calls++;if(calls==1)response(202,"{}")else throw SDKTransportException("truncated") })
        try { client.recoverStatus(Operation.GET_V2_STRUCTURED_REQUEST,SDKRequest(headers=mapOf("Idempotency-Key" to identity)),identity,RecoveryPolicy(2,5000,pollMs=0),handle);fail("expected uncertainty") } catch(failure: RecoveryException) { assertEquals(RecoveryOutcome.UNCERTAIN,failure.outcome) }
        assertEquals(RecoveryState.UNCERTAIN,handle.observation.state);assertEquals(202,handle.observation.lastResponse!!.statusCode);assertEquals(Operation.GET_V2_STRUCTURED_REQUEST,handle.observation.observedOperation);assertEquals(2,calls)
        try { client.recoverStatus(Operation.GET_V2_STRUCTURED_REQUEST,SDKRequest(headers=mapOf("Idempotency-Key" to identity)),identity,RecoveryPolicy(),handle);fail("expected reuse rejection") } catch(failure: SDKInputException) { assertTrue(failure.message!!.contains("reuse")) }
    }
    @Test fun mismatchedRecoveryIdentityFailsBeforeTransport() = runBlocking {
        val client=Client(ClientConfig("https://app.example") { "token" },Transport { error("unexpected dispatch") })
        try { client.recoverStatus(Operation.GET_V2_STRUCTURED_REQUEST,SDKRequest(headers=mapOf("Idempotency-Key" to identity)),"different");fail("expected mismatch") } catch(failure: SDKInputException) { assertTrue(failure.message!!.contains("mismatch")) }
    }
}
