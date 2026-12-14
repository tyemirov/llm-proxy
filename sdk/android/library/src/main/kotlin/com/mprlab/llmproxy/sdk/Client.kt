package com.mprlab.llmproxy.sdk

import java.io.IOException
import java.net.HttpURLConnection
import java.net.URI
import java.net.URLEncoder
import java.net.URL
import java.util.Locale
import java.util.UUID
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicReference
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.suspendCancellableCoroutine
import org.json.JSONArray
import org.json.JSONObject

class SDKInputException(message: String) : IllegalArgumentException(message)
class SDKTransportException(message: String) : IOException(message)

class SDKHTTPException(val operation: Operation, val response: SDKResponse) :
    IOException("sdk_http_failure: operation=${operation.id} status=${response.statusCode}")

/** The application origin and an application-session token supplier. */
class ClientConfig(val origin: String, val accessToken: suspend () -> String) {
    init {
        val uri = try { URI(origin) } catch (_: Exception) { throw SDKInputException("sdk_origin_invalid") }
        if (uri.scheme !in setOf("http", "https") || uri.host.isNullOrBlank() ||
            uri.rawUserInfo != null || uri.rawQuery != null || uri.rawFragment != null ||
            uri.path !in listOf("", "/")
        ) throw SDKInputException("sdk_origin_invalid")
    }
}

/** An ordered multipart part with byte-preserving file content. */
class MultipartPart(
    val name: String,
    data: ByteArray,
    val filename: String? = null,
    val contentType: String? = null,
) {
    private val bytes = data.copyOf()
    val data: ByteArray get() = bytes.copyOf()

    init {
        if (name.isBlank() || listOfNotNull(name, filename, contentType).any { value ->
                value.any { character -> character == '\r' || character == '\n' || character == '"' }
            }
        ) throw SDKInputException("sdk_multipart_part_invalid")
    }
}

/** Immutable input fields with an optional exact wire body. */
class SDKRequest(
    path: Map<String, String> = emptyMap(),
    query: Map<String, String> = emptyMap(),
    headers: Map<String, String> = emptyMap(),
    body: ByteArray? = null,
    val contentType: String = "",
    val timeoutMillis: Int? = null,
) {
    val path = path.toMap()
    val query = query.toMap()
    val headers = headers.toMap()
    private val bytes = body?.copyOf()
    val body: ByteArray? get() = bytes?.copyOf()

    init {
        if (timeoutMillis != null && timeoutMillis <= 0) throw SDKInputException("sdk_timeout_invalid")
        if (contentType.any { (it < ' ' && it != '\t') || it == '\u007f' })
            throw SDKInputException("sdk_content_type_invalid")
    }

    companion object {
        fun json(
            value: JSONObject,
            path: Map<String, String> = emptyMap(),
            query: Map<String, String> = emptyMap(),
            headers: Map<String, String> = emptyMap(),
        ) = SDKRequest(path, query, headers, value.toString().toByteArray(Charsets.UTF_8), "application/json")

        fun multipart(
            parts: List<MultipartPart>,
            path: Map<String, String> = emptyMap(),
            query: Map<String, String> = emptyMap(),
            headers: Map<String, String> = emptyMap(),
        ): SDKRequest {
            if (parts.isEmpty()) throw SDKInputException("sdk_multipart_parts_invalid")
            val boundary = "llmproxy-" + UUID.randomUUID().toString().replace("-", "")
            val output = java.io.ByteArrayOutputStream()
            for (part in parts) {
                output.write("--${boundary}\r\n".toByteArray())
                var disposition = "Content-Disposition: form-data; name=\"${part.name}\""
                if (part.filename != null) disposition += "; filename=\"${part.filename}\""
                output.write("${disposition}\r\n".toByteArray(Charsets.UTF_8))
                if (part.contentType != null) output.write("Content-Type: ${part.contentType}\r\n".toByteArray(Charsets.UTF_8))
                output.write("\r\n".toByteArray())
                output.write(part.data)
                output.write("\r\n".toByteArray())
            }
            output.write("--${boundary}--\r\n".toByteArray())
            return SDKRequest(path, query, headers, output.toByteArray(), "multipart/form-data; boundary=${boundary}")
        }
    }
}

/** An HTTP result with exact bytes, status, and normalized metadata. */
object SDKContract {
    internal val document: String by lazy {
        val stream = SDKContract::class.java.getResourceAsStream("/llm-proxy-sdk-profile.json")
            ?: throw IllegalStateException("sdk_profile_missing")
        stream.use { it.readBytes().toString(Charsets.UTF_8) }
    }

    /** Return the generated OpenAPI operation and schema profile. */
    fun json(): JSONObject = JSONObject(document)
}

class SDKResponse(val statusCode: Int, body: ByteArray, headers: Map<String, String>) {
    private val bytes = body.copyOf()
    val body: ByteArray get() = bytes.copyOf()
    val headers = headers.mapKeys { it.key.lowercase(Locale.ROOT) }.toMap()
    val completionMetadata: CompletionMetadata? by lazy { completionMetadata(this.headers) }
    val pending: Boolean get() = statusCode == 202
    val retryAfter: String? get() = headers["retry-after"]
    fun text(): String = try {
        Charsets.UTF_8.newDecoder().decode(java.nio.ByteBuffer.wrap(bytes)).toString()
    } catch (_: java.nio.charset.CharacterCodingException) {
        throw SDKTransportException("sdk_response_text_invalid")
    }
    fun json(): Any? = try {
        val parser = org.json.JSONTokener(text())
        val value = parser.nextValue()
        if (parser.nextClean() != '\u0000') throw SDKTransportException("sdk_response_json_invalid")
        if (value === JSONObject.NULL) null else value
    } catch (_: org.json.JSONException) {
        throw SDKTransportException("sdk_response_json_invalid")
    }
}

class WireRequest(
    val method: String,
    val url: String,
    val headers: Map<String, String>,
    val body: ByteArray?,
    val timeoutMillis: Int?,
)

fun interface Transport {
    suspend fun execute(request: WireRequest): SDKResponse
}

/** One blocking HTTP exchange on a worker, with cancellation closing the connection. */
class HTTPTransport : Transport {
    override suspend fun execute(request: WireRequest): SDKResponse = suspendCancellableCoroutine { continuation ->
        val active = AtomicReference<HttpURLConnection?>()
        continuation.invokeOnCancellation { active.get()?.disconnect() }
        workers.execute {
            if (!continuation.isActive) return@execute
            var connection: HttpURLConnection? = null
            try {
                connection = URL(request.url).openConnection() as HttpURLConnection
                active.set(connection)
                if (!continuation.isActive) return@execute
                connection.instanceFollowRedirects = false
                connection.requestMethod = request.method
                connection.connectTimeout = request.timeoutMillis ?: 0
                connection.readTimeout = request.timeoutMillis ?: 0
                request.headers.forEach { (name, value) -> connection.setRequestProperty(name, value) }
                if (request.body != null) {
                    connection.doOutput = true
                    connection.setFixedLengthStreamingMode(request.body.size)
                    connection.outputStream.use { it.write(request.body) }
                }
                val status = connection.responseCode
                val headers = connection.headerFields.entries
                    .filter { it.key != null }
                    .associate { it.key to it.value.joinToString(", ") }
                val stream = if (status >= 400) connection.errorStream else connection.inputStream
                val bytes = stream?.use { it.readBytes() } ?: byteArrayOf()
                if (continuation.isActive) continuation.resume(SDKResponse(status, bytes, headers))
            } catch (_: Exception) {
                if (continuation.isActive) continuation.resumeWithException(SDKTransportException("sdk_transport_failure"))
            } finally {
                connection?.disconnect()
            }
        }
    }

    companion object {
        private val workers = Executors.newCachedThreadPool { runnable ->
            Thread(runnable, "llm-proxy-http").apply { isDaemon = true }
        }
    }
}

/** The generated application operation inventory with a pluggable HTTP transport. */
class Client(private val config: ClientConfig, private val transport: Transport = HTTPTransport()) {
    suspend fun call(operation: Operation, request: SDKRequest = SDKRequest()): SDKResponse {
        val metadata = profile.getJSONObject("operations").getJSONObject(operation.id)
        checkParameters(request.path, metadata.getJSONArray("pathParameters"), "path")
        checkParameters(request.query, metadata.getJSONArray("queryParameters"), "query")
        val declaredHeaders = metadata.getJSONArray("requestHeaders")
        val allowedHeaders = (0 until declaredHeaders.length()).map {
            declaredHeaders.getJSONObject(it).getString("name").lowercase(Locale.ROOT)
        }.toSet()
        val headers = linkedMapOf<String, String>()
        for ((name, value) in request.headers) {
            val lower = name.lowercase(Locale.ROOT)
            if (lower in reservedHeaders || lower !in allowedHeaders || lower in headers ||
                !headerName.matches(name) || value.any { it == '\r' || it == '\n' }
            ) throw SDKInputException("sdk_header_invalid")
            val declared = (0 until declaredHeaders.length()).map { declaredHeaders.getJSONObject(it) }.single { it.getString("name").equals(name, true) }
            validateJSONSchema(JSONValue.parse(declared.getJSONObject("schema").toString()), parameterJSON(declared.getJSONObject("schema"), value))
            headers[lower] = value
        }
        for (index in 0 until declaredHeaders.length()) {
            val parameter = declaredHeaders.getJSONObject(index)
            if (parameter.getBoolean("required") && parameter.getString("name").lowercase(Locale.ROOT) !in headers)
                throw SDKInputException("sdk_header_missing")
        }
        val bodyMetadata = metadata.optJSONObject("request")
        val body = request.body
        if (bodyMetadata == null && (body != null || request.contentType.isNotEmpty()))
            throw SDKInputException("sdk_body_forbidden")
        if (bodyMetadata != null) {
            if (bodyMetadata.getBoolean("required") && body == null) throw SDKInputException("sdk_body_required")
            if (body != null) {
                if (request.contentType.isBlank()) throw SDKInputException("sdk_content_type_unsupported")
                // An asset's Content-Type describes opaque bytes, even for application/json.
                if (operation != Operation.UPLOAD_TENANT_ASSET) {
                    val media = request.contentType.substringBefore(';').trim().lowercase(Locale.ROOT)
                    if (media !in strings(bodyMetadata.getJSONArray("contentTypes")))
                        throw SDKInputException("sdk_content_type_unsupported")
                    if (media == "application/json" && headers["content-encoding"].let { it == null || it == "identity" }) {
                        val schema = bodyMetadata.getJSONObject("content").getJSONObject(media)
                        validateJSONSchema(JSONValue.parse(schema.toString()), JSONValue.parse(body.toString(Charsets.UTF_8)))
                    }
                }
                headers["Content-Type"] = request.contentType
            }
        }
        val token = config.accessToken()
        if (token.isBlank() || token.any { it == '\r' || it == '\n' }) throw SDKInputException("sdk_token_invalid")
        headers["Authorization"] = "Bearer ${token}"
        var path = metadata.getString("path")
        request.path.forEach { (name, value) -> path = path.replace("{${name}}", encode(value)) }
        val query = request.query.entries.joinToString("&") { (name, value) -> "${encode(name)}=${encode(value)}" }
        val address = config.origin.trimEnd('/') + profile.getJSONObject("application").getString("prefix") + path +
            if (query.isEmpty()) "" else "?${query}"
        val response = transport.execute(WireRequest(metadata.getString("method"), address, headers, body, request.timeoutMillis))
        if (response.statusCode !in 200..299) throw SDKHTTPException(operation, response)
        return response
    }

    private fun checkParameters(values: Map<String, String>, declared: JSONArray, location: String) {
        val allowed = (0 until declared.length()).map { declared.getJSONObject(it).getString("name") }.toSet()
        if (values.keys.any { it !in allowed }) throw SDKInputException("sdk_${location}_invalid")
        for (index in 0 until declared.length()) {
            val parameter = declared.getJSONObject(index)
            if (parameter.getBoolean("required") && parameter.getString("name") !in values)
                throw SDKInputException("sdk_${location}_missing")
            values[parameter.getString("name")]?.let { value -> validateJSONSchema(JSONValue.parse(parameter.getJSONObject("schema").toString()), parameterJSON(parameter.getJSONObject("schema"), value)) }
        }
    }

    companion object {
        private val profile: JSONObject by lazy { SDKContract.json() }
        private val reservedHeaders = setOf("authorization", "proxy-authorization", "cookie", "host", "content-length", "transfer-encoding")
        private val headerName = Regex("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")
        private fun encode(value: String) = URLEncoder.encode(value, "UTF-8").replace("+", "%20")
        private fun strings(array: JSONArray) = (0 until array.length()).map { array.getString(it) }
    }
}

private fun parameterJSON(schema: JSONObject, value: String): JSONValue = when(schema.optString("type", "string")) {
    "integer" -> value.toBigDecimalOrNull()?.let { JSONValue.Number(it) } ?: throw SDKInputException("sdk_parameter_integer_invalid")
    "boolean" -> when(value) { "true" -> JSONValue.Bool(true); "false" -> JSONValue.Bool(false); else -> throw SDKInputException("sdk_parameter_boolean_invalid") }
    else -> JSONValue.Text(value)
}
