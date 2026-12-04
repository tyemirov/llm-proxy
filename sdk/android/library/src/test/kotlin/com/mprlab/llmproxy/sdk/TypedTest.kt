package com.mprlab.llmproxy.sdk

import java.io.File
import java.util.Base64
import java.math.BigDecimal
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Test

class TypedTest {
    @Test fun exactNumbersPresenceAndNativeConstructor() {
        val exact=JSONValue.parse("[9223372036854775807,0.12345678901234567890123456789,null,false]")
        assertEquals("[9223372036854775807,0.12345678901234567890123456789,null,false]",exact.encode())
        val message=V2ChatMessage.AsV2UserChatMessage(V2UserChatMessage(content="typed request"))
        val body=V2Request(messages=listOf(message),webSearch=Field.Present(false))
        val json=body.toJson().obj()
        assertFalse(json.containsKey("max_tokens")); assertEquals(JSONValue.Bool(false),json["web_search"])
        val usage=TypeSafeUsage(inputTokens=null,outputTokens=0L)
        assertEquals("{\"input_tokens\":null,\"output_tokens\":0}",usage.toJson().encode())
    }
    @Test fun completionMetadataPreservesMissingAndMeasuredZero() {
        assertNull(SDKResponse(200,byteArrayOf(),emptyMap()).completionMetadata)
        val metadata=SDKResponse(200,byteArrayOf(),mapOf("X-LLM-Proxy-Completion-State" to "completed","X-LLM-Proxy-Resolved-Model" to "exact-model","X-LLM-Proxy-Request-Tokens" to "0","X-LLM-Proxy-Total-Tokens" to Long.MAX_VALUE.toString())).completionMetadata!!
        assertEquals(CompletionState.COMPLETED,metadata.state);assertEquals("exact-model",metadata.resolvedModel)
        assertEquals(0L,metadata.usage.inputTokens);assertNull(metadata.usage.outputTokens);assertEquals(Long.MAX_VALUE,metadata.usage.totalTokens)
    }
    @Test fun compressedSystemOnePreservesExactEntityAndDeclaredHeaders() = runBlocking {
        val bytes=byteArrayOf(31,-117,8,0,0,0,0,0)
        val client=Client(ClientConfig("https://app.example") { "token" },Transport { wire ->
            assertArrayEquals(bytes,wire.body)
            assertEquals("gzip",wire.headers["content-encoding"])
            assertEquals("application/json",wire.headers["Content-Type"])
            SDKResponse(400,"{\"detail\":\"test rejection\"}".toByteArray(),mapOf("Content-Type" to "application/json"))
        })
        val result=client.postSystemOne(PostSystemOneRequest(body=PostSystemOneBody.PreEncoded(PreEncodedSystemOneBody(bytes,"application/json")),headers=PostSystemOneHeaders(contentEncoding=Field.Present(PostSystemOneHeadersContentEncoding.VALUE_GZIP_0))))
        assertTrue(result is PostSystemOneResult.Status400ApplicationJson)
    }
    @Test fun voicePreviewReturnsExactAudioBytes() = runBlocking {
        val request = GetTenantMediaVoicePreviewRequest(
            GetTenantMediaVoicePreviewPath(preview = 0, voiceId = "voi_00000000000000000000000000000001")
        )
        val previews = mapOf(
            "audio/mpeg" to byteArrayOf(0x49, 0x44, 0x33, 0, -1, -2),
            "audio/wav" to byteArrayOf(0x52, 0x49, 0x46, 0x46, 0, -128, -1),
        )
        for ((mediaType, expected) in previews) {
            val client = Client(ClientConfig("https://app.example") { "token" }, Transport {
                SDKResponse(200, expected, mapOf("Content-Type" to mediaType))
            })
            val result = client.getTenantMediaVoicePreview(request)
            when (mediaType) {
                "audio/mpeg" -> assertArrayEquals(expected, (result as GetTenantMediaVoicePreviewResult.Status200AudioMpeg).body)
                "audio/wav" -> assertArrayEquals(expected, (result as GetTenantMediaVoicePreviewResult.Status200AudioWav).body)
            }
        }
    }
    @Test fun applicationFailureKeepsItsTypedEnvelopeAndRawResponse() = runBlocking {
        val request = GetTenantAssetRequest(GetTenantAssetPath("ast_00000000000000000000000000000001"))
        val headers = mapOf("content-type" to "Application/JSON; charset=UTF-8", "retry-after" to "2", "x-llm-proxy-request-id" to "app-fixture")
        val body = """{"error":{"source":"application","code":"application_resource_not_found","message":"Not Found","request_id":"app-fixture"}}"""
        val app = Client(ClientConfig("https://app.example") { "token" }, Transport {
            SDKResponse(404, body.toByteArray(), headers)
        })
        val failure = app.getTenantAsset(request) as GetTenantAssetResult.ApplicationFailure
        assertEquals(404, failure.statusCode)
        assertEquals(headers, failure.raw.headers)
        assertArrayEquals(body.toByteArray(), failure.raw.body)
        assertEquals(JSONValue.parse(body), failure.jsonBody)
        assertEquals("Not Found", failure.body.error.message)
        assertEquals("app-fixture", failure.body.error.requestId)

        val gatewayBody = """{"error":{"code":"asset_not_found"}}"""
        val gateway = Client(ClientConfig("https://app.example") { "token" }, Transport {
            SDKResponse(404, gatewayBody.toByteArray(), headers)
        })
        val assetFailure = gateway.getTenantAsset(request)
        assertTrue(assetFailure is GetTenantAssetResult.Status404ApplicationJson)
        assertArrayEquals(gatewayBody.toByteArray(), assetFailure.raw.body)
    }
    @Test fun typedHeadFailurePreservesApplicationCodeWithoutABody() = runBlocking {
        val headers = mapOf(
            "content-type" to "application/json",
            "x-llm-proxy-application-error-code" to "application_operation_denied",
            "x-llm-proxy-application-error-message" to "Forbidden",
            "x-llm-proxy-request-id" to "app-head-fixture",
        )
        val client = Client(ClientConfig("https://app.example") { "token" }, Transport { wire ->
            assertEquals("HEAD", wire.method)
            SDKResponse(403, byteArrayOf(), headers)
        })
        val result = client.getProviderDiagnosticsHeaders(
            GetProviderDiagnosticsHeadersRequest(GetProviderDiagnosticsHeadersPath("openai"))
        ) as GetProviderDiagnosticsHeadersResult.ApplicationFailure
        assertEquals(403, result.statusCode)
        assertEquals(headers, result.raw.headers)
        assertEquals("Forbidden", result.body.error.message)
        assertEquals("app-head-fixture", result.body.error.requestId)
        assertNull(result.jsonBody)
        assertArrayEquals(byteArrayOf(), result.raw.body)

        val gateway = SDKResponse(403, byteArrayOf(), mapOf("content-type" to "application/json"))
        assertTrue(GetProviderDiagnosticsHeadersResult.decode(gateway) is GetProviderDiagnosticsHeadersResult.StatusdefaultEmpty)
    }
    @Test fun everyFixtureRunsThroughOperationSpecificTypedRequestsAndResults() = runBlocking {
        val fixtures=JSONValue.parse(File("../../../tests/sdk-conformance/fixtures.json").readText()).obj().getValue("cases").array()
        for(fixtureValue in fixtures) {
            val fixture=fixtureValue.obj(); val id=fixture.getValue("id").string()
            try {
                val request=fixture.getValue("request").obj()
                val operation=Operation.entries.single { it.id==fixture.getValue("operationId").string() }
                val expected=fixture.getValue("response").obj()
                val expectedBody=expected["body"]?.obj()
                val bytes=when { expectedBody==null -> byteArrayOf(); "json" in expectedBody -> expectedBody.getValue("json").encode().toByteArray(); "text" in expectedBody -> expectedBody.getValue("text").string().toByteArray(); else -> Base64.getDecoder().decode(expectedBody.getValue("base64").string()) }
                val response=SDKResponse(expected.getValue("status").long().toInt(),bytes,fields(expected["headers"]))
                val parts=parts(request)
                val wire=request(request,parts)
                val client=Client(ClientConfig("https://app.example") { "token" },Transport { observed ->
                    if(request["body"]?.obj()?.containsKey("json")==true) assertEquals("$id request JSON",request.getValue("body").obj().getValue("json"),JSONValue.parse(requireNotNull(observed.body).toString(Charsets.UTF_8)))
                    response
                })
                val typed=typedDispatch(client,operation,wire,parts)
                if(expectedBody?.containsKey("json")==true) assertEquals("$id response JSON",expectedBody.getValue("json"),typed.jsonBody)
                assertEquals(response.statusCode,typed.statusCode)
            } catch(failure: Throwable) { throw AssertionError("typed fixture: $id",failure) }
        }
    }
    private fun fields(value: JSONValue?): Map<String,String> = value?.obj()?.mapValues { it.value.string() } ?: emptyMap()
    private fun parts(request: Map<String,JSONValue>): List<MultipartPart> = request["body"]?.obj()?.get("multipart")?.array()?.map { value -> val part=value.obj(); MultipartPart(part.getValue("name").string(),if("base64" in part)Base64.getDecoder().decode(part.getValue("base64").string()) else part.getValue("text").string().toByteArray(),part["filename"]?.string(),part["contentType"]?.string()) } ?: emptyList()
    private fun request(request: Map<String,JSONValue>,parts: List<MultipartPart>): SDKRequest {
        val path=fields(request["path"]);val query=fields(request["query"]);val headers=fields(request["headers"])
        val body=request["body"]?.obj() ?: return SDKRequest(path,query,headers)
        if("multipart" in body)return SDKRequest.multipart(parts,path,query,headers)
        val bytes=when { "json" in body -> body.getValue("json").encode().toByteArray(); "text" in body -> body.getValue("text").string().toByteArray(); else -> Base64.getDecoder().decode(body.getValue("base64").string()) }
        return SDKRequest(path,query,headers,bytes,request["contentType"]?.string()?:"application/json")
    }
}
