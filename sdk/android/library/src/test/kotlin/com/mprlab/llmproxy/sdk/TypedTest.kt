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
