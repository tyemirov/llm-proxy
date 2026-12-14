package com.mprlab.llmproxy.consumer

import android.app.Instrumentation
import android.os.Bundle
import android.util.Base64
import com.mprlab.llmproxy.sdk.*
import java.net.HttpURLConnection
import java.net.URL
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.coroutines.CancellationException
import org.json.JSONObject

/** An independent application that imports only the Maven-published AAR. */
class Conformance : Instrumentation() {
    private lateinit var origin: String

    override fun onCreate(arguments: Bundle?) {
        super.onCreate(arguments)
        origin = requireNotNull(arguments?.getString("origin"))
        start()
    }

    override fun onStart() {
        super.onStart()
        try {
            val report = runBlocking { qualify() }
            finish(-1, Bundle().apply { putString("sdk_report", report.toString()) })
        } catch (failure: Throwable) {
            finish(1, Bundle().apply { putString("sdk_failure", failure.stackTraceToString()) })
        }
    }

    private suspend fun qualify(): JSONObject {
        val manifest = control("manifest")
        check(manifest.getString("mode") == "application")
        val profile = SDKContract.json()
        check(profile.getString("sha256") == manifest.getString("sha256") &&
            profile.getJSONObject("schemas").has("MediaOperationRequest"))
        val client = Client(ClientConfig(origin) { manifest.getString("credential") })
        val fixtures = manifest.getJSONArray("cases")
        for (index in 0 until fixtures.length()) {
            val fixture = fixtures.getJSONObject(index)
            control("case", JSONObject().put("id", fixture.getString("id")))
            val operation = Operation.entries.single { it.id == fixture.getString("operationId") }
            val typed = typedDispatch(client, operation, input(fixture.getJSONObject("request")), parts(fixture.getJSONObject("request")))
            val response = typed.raw
            if (typed is GetTenantIdentityResult.Status200ApplicationJson) check(typed.body.tenantId == fixture.getJSONObject("response").getJSONObject("body").getJSONObject("json").getString("tenant_id"))
            if (typed is DownloadTenantAssetResult.Status200ApplicationJson) {
                check(typed.jsonBody == null && typed.body.contentEquals(response.body))
            }
            val result = JSONObject()
                .put("id", fixture.getString("id"))
                .put("operationId", operation.id)
                .put("status", response.statusCode)
                .put("headers", JSONObject(response.headers))
            val expectedBody = fixture.getJSONObject("response").optJSONObject("body")
            if (expectedBody != null) {
                val body = JSONObject()
                when {
                    expectedBody.has("json") -> body.put("json", org.json.JSONTokener(requireNotNull(typed.jsonBody).encode()).nextValue())
                    expectedBody.has("text") -> body.put("text", response.text())
                    else -> body.put("base64", Base64.encodeToString(response.body, Base64.NO_WRAP))
                }
                result.put("body", body)
            } else check(response.body.isEmpty())
            control("result", result)
        }
        val recovery = manifest.optJSONArray("recovery")
        if (recovery != null) for (index in 0 until recovery.length()) {
            val fixture = recovery.getJSONObject(index)
            control("recovery", JSONObject().put("id",fixture.getString("id")))
            val result=JSONObject().put("id",fixture.getString("id")).put("identity",fixture.getString("identity"))
            val handle=RecoveryHandle(fixture.getString("identity"))
            try {
                suspend fun recover(): RecoveredResult {
                    val policy=fixture.getJSONObject("policy")
                    val settings=RecoveryPolicy(policy.getInt("maxReads"),policy.getLong("timeoutMs"))
                    val submission=fixture.optJSONObject("submission")
                    return if(submission!=null) client.submitAndRecoverNative(PostV2MessagesRequest.fromWire(input(submission.getJSONObject("request"))),settings,fixture.optBoolean("allowConfirmedRetry"),handle)
                    else client.recoverStatus(Operation.entries.single { it.id==fixture.getString("operationId") },input(fixture.getJSONObject("request")),fixture.getString("identity"),settings,handle)
                }
                val recovered=if(fixture.has("cancelAfterMs")) withTimeout(fixture.getLong("cancelAfterMs")) { recover() } else recover()
                result.put("outcome","completed").put("status",recovered.response.statusCode).put("observedOperation",recovered.observedOperation.id)
            } catch(failure: RecoveryException) {
                result.put("outcome",failure.outcome.value)
                failure.lastResponse?.let { result.put("status",it.statusCode) }
                failure.observedOperation?.let { result.put("observedOperation",it.id) }
            } catch(cancelled: CancellationException) {
                val failure=handle.observation
                check(failure.state==RecoveryState.CANCELLED)
                result.put("outcome","cancelled")
                failure.lastResponse?.let { result.put("status",it.statusCode) }
                failure.observedOperation?.let { result.put("observedOperation",it.id) }
            }
            control("recovery-result",result)
        }
        return control("report")
    }

    private fun input(value: JSONObject): SDKRequest {
        val path = fields(value.optJSONObject("path"))
        val query = fields(value.optJSONObject("query"))
        val headers = fields(value.optJSONObject("headers"))
        val body = value.optJSONObject("body") ?: return SDKRequest(path, query, headers)
        if (body.has("json")) {
            return SDKRequest(path, query, headers, body.get("json").toString().toByteArray(Charsets.UTF_8), "application/json")
        }
        if (body.has("multipart")) {
            val parts = parts(value)
            return SDKRequest.multipart(parts, path, query, headers)
        }
        val bytes = if (body.has("base64")) Base64.decode(body.getString("base64"), Base64.DEFAULT)
            else body.getString("text").toByteArray(Charsets.UTF_8)
        return SDKRequest(path, query, headers, bytes, value.optString("contentType"))
    }

    private fun parts(value: JSONObject): List<MultipartPart> {
        val values=value.optJSONObject("body")?.optJSONArray("multipart") ?: return emptyList()
        return (0 until values.length()).map { index ->
            val part=values.getJSONObject(index)
            MultipartPart(part.getString("name"),if(part.has("base64"))Base64.decode(part.getString("base64"),Base64.DEFAULT) else part.getString("text").toByteArray(Charsets.UTF_8),if(part.has("filename"))part.getString("filename")else null,if(part.has("contentType"))part.getString("contentType")else null)
        }
    }

    private fun fields(value: JSONObject?): Map<String, String> =
        value?.keys()?.asSequence()?.associateWith { value.getString(it) } ?: emptyMap()

    private fun control(path: String, body: JSONObject? = null): JSONObject {
        val connection = URL("${origin}/__sdk_conformance__/${path}").openConnection() as HttpURLConnection
        try {
            connection.requestMethod = if (body == null) "GET" else "POST"
            connection.connectTimeout = 15_000
            connection.readTimeout = 15_000
            if (body != null) {
                connection.doOutput = true
                connection.setRequestProperty("Content-Type", "application/json")
                connection.outputStream.use { it.write(body.toString().toByteArray(Charsets.UTF_8)) }
            }
            check(connection.responseCode in 200..299) {
                "Conformance control ${path}: ${connection.responseCode} ${connection.errorStream?.bufferedReader()?.readText()}"
            }
            val text = connection.inputStream.bufferedReader().use { it.readText() }
            return if (text.isEmpty()) JSONObject() else JSONObject(text)
        } finally {
            connection.disconnect()
        }
    }
}
