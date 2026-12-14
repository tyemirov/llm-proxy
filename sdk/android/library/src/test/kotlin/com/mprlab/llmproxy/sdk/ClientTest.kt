package com.mprlab.llmproxy.sdk

import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import org.junit.Assert.*
import org.junit.Test

class ClientTest {
    @Test
    fun jsonDecoderPreservesScalarNullArraysAndExactInt64() {
        assertEquals(false, SDKResponse(200, "false".toByteArray(), emptyMap()).json())
        assertNull(SDKResponse(200, "null".toByteArray(), emptyMap()).json())
        assertEquals(Long.MAX_VALUE, SDKResponse(200, Long.MAX_VALUE.toString().toByteArray(), emptyMap()).json())
        val array = SDKResponse(200, "[0,false,null]".toByteArray(), emptyMap()).json() as org.json.JSONArray
        assertEquals(0, array.getInt(0))
        assertFalse(array.getBoolean(1))
        assertTrue(array.isNull(2))
    }

    @Test
    fun byteResponseAndPendingMetadataSurvive() = runBlocking {
        val calls = mutableListOf<WireRequest>()
        val client = Client(
            ClientConfig("https://app.example") { "application-token" },
            Transport { request ->
                calls.add(request)
                SDKResponse(202, byteArrayOf(0, -1, -2), mapOf("Retry-After" to "2"))
            },
        )
        val response = client.call(
            Operation.DOWNLOAD_TENANT_ASSET,
            SDKRequest(path = mapOf("asset_id" to "ast_0123456789abcdef0123456789abcdef")),
        )
        assertArrayEquals(byteArrayOf(0, -1, -2), response.body)
        assertTrue(response.pending)
        assertEquals("2", response.retryAfter)
        assertEquals("https://app.example/api/llm/model/v1/assets/ast_0123456789abcdef0123456789abcdef/content", calls.single().url)
        assertEquals("Bearer application-token", calls.single().headers["Authorization"])
    }

    @Test
    fun uploadAndMessageForwardNewMediaTypes() = runBlocking {
        val calls = mutableListOf<WireRequest>()
        val client = Client(ClientConfig("https://app.example") { "token" }, Transport { request ->
            calls.add(request)
            SDKResponse(200, byteArrayOf(), emptyMap())
        })
        val data = byteArrayOf(0, -1, 3)
        client.call(Operation.UPLOAD_TENANT_ASSET, SDKRequest(contentType = "audio/x-future", body = data))
        assertEquals("audio/x-future", calls.single().headers["Content-Type"])
        assertArrayEquals(data, calls.single().body)
        val message = """{"messages":[{"role":"user","content":"Review","attachments":[{"type":"audio","mime_type":"audio/x-future","data":"AP8D"}]}]}"""
        client.call(Operation.POST_V2_MESSAGES, SDKRequest(contentType = "application/json", body = message.toByteArray()))
        assertArrayEquals(message.toByteArray(), calls.last().body)
    }

    @Test
    fun authOverridesFailBeforeTransport() = runBlocking {
        val client = Client(ClientConfig("https://app.example") { "token" }, Transport { error("unexpected transport") })
        try {
            client.call(Operation.LIST_CLIENT_MODELS, SDKRequest(headers = mapOf("Authorization" to "other")))
            fail("expected invalid header")
        } catch (error: SDKInputException) {
            assertTrue(error.message!!.contains("header"))
        }
    }

    @Test
    fun redirectsAreReturnedBeforeApplicationCredentialsLeaveTheirOrigin() = runBlocking {
        var redirected = false
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/llm/v1/models") { exchange ->
            exchange.responseHeaders.add("Location", "/redirected")
            exchange.sendResponseHeaders(302, -1)
            exchange.close()
        }
        server.createContext("/redirected") { exchange ->
            redirected = true
            exchange.sendResponseHeaders(200, -1)
            exchange.close()
        }
        server.start()
        try {
            val client = Client(ClientConfig("http://127.0.0.1:${server.address.port}") { "private-token" })
            try {
                client.call(Operation.LIST_CLIENT_MODELS)
                fail("expected redirect response")
            } catch (failure: SDKHTTPException) {
                assertEquals(302, failure.response.statusCode)
                assertFalse(failure.toString().contains("private-token"))
            }
            assertFalse(redirected)
        } finally {
            server.stop(0)
        }
    }

    @Test
    fun coroutineCancellationStopsAnActiveHttpRequest() = runBlocking {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/llm/v1/models") { exchange ->
            entered.countDown()
            release.await(5, TimeUnit.SECONDS)
            exchange.close()
        }
        server.start()
        try {
            val client = Client(ClientConfig("http://127.0.0.1:${server.address.port}") { "token" })
            val operation = launch { client.call(Operation.LIST_CLIENT_MODELS) }
            assertTrue(withContext(Dispatchers.IO) { entered.await(5, TimeUnit.SECONDS) })
            operation.cancelAndJoin()
            assertTrue(operation.isCancelled)
        } finally {
            release.countDown()
            server.stop(0)
        }
    }
}
