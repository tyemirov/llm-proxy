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
        val type = "Audio/X-Future; profile=MixedCase"
        for (declaration in listOf(type, "application/json")) {
            client.call(Operation.UPLOAD_TENANT_ASSET, SDKRequest(contentType = declaration, body = data))
            assertEquals(declaration, calls.last().headers["Content-Type"])
            assertArrayEquals(data, calls.last().body)
        }
        val message = """{"messages":[{"role":"user","content":"Review","attachments":[{"type":"audio","mime_type":"$type","data":"AP8D"}]}]}"""
        client.call(Operation.POST_V2_MESSAGES, SDKRequest(contentType = "application/json", body = message.toByteArray()))
        assertArrayEquals(message.toByteArray(), calls.last().body)
    }

    @Test
    fun typedJsonAssetUploadPreservesBytes() {
        val bytes = byteArrayOf(0, -1, 3)
        val request = UploadTenantAssetRequest(body = UploadTenantAssetBody.ApplicationJson(bytes))
        val wire = request.wire()
        assertEquals("application/json", wire.contentType)
        assertArrayEquals(bytes, wire.body)
        val decoded = UploadTenantAssetRequest.fromWire(wire).body as UploadTenantAssetBody.ApplicationJson
        assertArrayEquals(bytes, decoded.value)
    }

    @Test
    fun typedJsonAssetDownloadPreservesBytesAndDecodesErrors() {
        val headers = mapOf("Content-Type" to "application/json")
        val bytes = byteArrayOf(0, -1, 3)
        val result = DownloadTenantAssetResult.decode(SDKResponse(200, bytes, headers))
        assertArrayEquals(bytes, (result as DownloadTenantAssetResult.Status200ApplicationJson).body)
        assertNull(result.jsonBody)
        val error = """{"error":{"code":"asset_not_found"}}"""
        val failure = DownloadTenantAssetResult.decode(SDKResponse(404, error.toByteArray(), headers))
        assertTrue(failure is DownloadTenantAssetResult.Status404ApplicationJson)
        assertEquals(JSONValue.parse(error), failure.jsonBody)
    }

    @Test
    fun typedAssetMetadataRequiresNonblankMediaType() {
        val id = "ast_0123456789abcdef0123456789abcdef"
        for (type in listOf("", "   ", "\u00a0")) {
            val metadata = """{"asset_id":"$id","mime_type":"$type","size_bytes":3,"state":"available","created_at":"2026-01-01T00:00:00Z","expires_at":"2026-01-02T00:00:00Z"}"""
            assertThrows(SDKTransportException::class.java) {
                GetTenantAssetResult.decode(SDKResponse(200, metadata.toByteArray(), mapOf("Content-Type" to "application/json")))
            }
        }
    }

    @Test
    fun typedMessageReusesNewMediaTypeFromAssetMetadata() = runBlocking {
        val id = "ast_0123456789abcdef0123456789abcdef"
        val type = "Audio/X-Future; profile=MixedCase"
        val metadata = """{"asset_id":"$id","mime_type":"$type","size_bytes":3,"state":"available","created_at":"2026-01-01T00:00:00Z","expires_at":"2026-01-02T00:00:00Z"}"""
        val client = Client(ClientConfig("https://app.example") { "token" }, Transport { request ->
            if (request.method == "GET") {
                SDKResponse(200, metadata.toByteArray(), mapOf("Content-Type" to "application/json"))
            } else {
                val message = """{"messages":[{"role":"user","content":"Review","attachments":[{"type":"audio","mime_type":"$type","asset_id":"$id"}]}]}"""
                assertEquals(JSONValue.parse(message), JSONValue.parse(requireNotNull(request.body).decodeToString()))
                SDKResponse(200, byteArrayOf(), emptyMap())
            }
        })
        val result = client.getTenantAsset(GetTenantAssetRequest(GetTenantAssetPath(id)))
        val asset = (result as GetTenantAssetResult.Status200ApplicationJson).body
        val attachment = MessageAttachment.AsAudioAssetMessageAttachment(AudioAssetMessageAttachment(asset.mimeType, asset.assetId))
        val message = V2UserChatMessage(content = "Review", attachments = Field.Present(listOf(attachment)))
        val body = V2Request(messages = listOf(V2ChatMessage.AsV2UserChatMessage(message)))
        assertEquals(200, client.postV2Messages(PostV2MessagesRequest(body = body)).statusCode)
    }

    @Test
    fun uploadPreservesGatewayRejectionsForMalformedDeclarations() = runBlocking {
        val data = byteArrayOf(0, -1, 3)
        val rejection = """{"error":{"code":"asset_invalid"}}""".toByteArray()
        for (declaration in listOf("invalid", "audio/wav, audio/mpeg", "; profile=MixedCase")) {
            val client = Client(ClientConfig("https://app.example") { "token" }, Transport { request ->
                assertEquals(declaration, request.headers["Content-Type"])
                assertArrayEquals(data, request.body)
                SDKResponse(400, rejection, mapOf("Content-Type" to "application/json"))
            })
            try {
                client.call(Operation.UPLOAD_TENANT_ASSET, SDKRequest(contentType = declaration, body = data))
                fail("expected gateway rejection for $declaration")
            } catch (failure: SDKHTTPException) {
                assertEquals(Operation.UPLOAD_TENANT_ASSET, failure.operation)
                assertEquals(400, failure.response.statusCode)
                assertArrayEquals(rejection, failure.response.body)
            }
        }
    }

    @Test
    fun unsafeOrMissingUploadHeadersAndUndeclaredMessageTypesFailLocally() {
        val client = Client(ClientConfig("https://app.example") { "token" }, Transport { error("unexpected transport") })
        for (declaration in listOf("", " \t", "audio/wav\r", "audio/wav\n", "audio/\u0000wav", "audio/\u001fwav", "audio/wav\u007f")) {
            assertThrows(SDKInputException::class.java) {
                runBlocking {
                    client.call(Operation.UPLOAD_TENANT_ASSET, SDKRequest(contentType = declaration, body = byteArrayOf(1)))
                }
            }
        }
        assertThrows(SDKInputException::class.java) {
            runBlocking { client.call(Operation.UPLOAD_TENANT_ASSET, SDKRequest(contentType = "audio/x-future")) }
        }
        assertThrows(SDKInputException::class.java) {
            runBlocking {
                client.call(Operation.POST_V2_MESSAGES, SDKRequest(contentType = "audio/x-future", body = byteArrayOf(1)))
            }
        }
    }

    @Test
    fun emptyTypedMessagesFailBeforeTransport() {
        val client = Client(ClientConfig("https://app.example") { "token" }, Transport { error("unexpected transport") })
        assertThrows(SDKInputException::class.java) {
            runBlocking { client.postV2Messages(PostV2MessagesRequest(body = V2Request(messages = emptyList()))) }
        }
    }

    @Test
    fun invalidMessageAndAttachmentShapesFailBeforeTransport() {
        val client = Client(ClientConfig("https://app.example") { "token" }, Transport { error("unexpected transport") })
        val invalidMessages = listOf(
            """{"role":"unknown","content":"Review"}""",
            """{"role":"user","attachments":[]}""",
            """{"role":"user","content":"Review","attachments":[{"type":"audio","data":"AP8D"}]}""",
            """{"role":"user","content":"Review","attachments":[{"type":"audio","mime_type":"","data":"AP8D"}]}""",
            """{"role":"user","content":"Review","attachments":[{"type":"audio","mime_type":"   ","data":"AP8D"}]}""",
            """{"role":"user","content":"Review","attachments":[{"type":"audio","mime_type":"\u00a0","data":"AP8D"}]}""",
            """{"role":"user","content":"Review","attachments":[{"type":"audio","mime_type":"audio/x-future","asset_id":"bad"}]}""",
            """{"role":"user","content":"Review","attachments":[{"type":"audio","mime_type":"audio/x-future","data":"AP8D","asset_id":"ast_0123456789abcdef0123456789abcdef"}]}""",
        )
        for (message in invalidMessages) {
            val request = SDKRequest(contentType = "application/json", body = """{"messages":[$message]}""".toByteArray())
            assertThrows(message, SDKInputException::class.java) {
                runBlocking { client.call(Operation.POST_V2_MESSAGES, request) }
            }
        }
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
