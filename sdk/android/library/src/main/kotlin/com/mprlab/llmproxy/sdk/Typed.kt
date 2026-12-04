package com.mprlab.llmproxy.sdk

import java.math.BigDecimal

/** Presence is independent from a nullable schema value. */
sealed interface Field<out T> {
    data object Missing : Field<Nothing>
    data class Present<T>(val value: T) : Field<T>
}
fun <T> Field<T>.write(fields: MutableMap<String, JSONValue>, name: String, encode: (T) -> JSONValue) {
    if (this is Field.Present) fields[name] = encode(value)
}
interface JSONModel { fun toJson(): JSONValue }

/** JSON numbers retain every digit; this value is used only for open schema regions. */
sealed interface JSONValue {
    data class ObjectValue(val fields: Map<String, JSONValue>) : JSONValue
    data class ArrayValue(val items: List<JSONValue>) : JSONValue
    data class Text(val value: String) : JSONValue
    data class Number(val value: BigDecimal) : JSONValue
    data class Bool(val value: Boolean) : JSONValue
    data object Null : JSONValue
    fun obj(): Map<String, JSONValue> = (this as? ObjectValue)?.fields ?: invalid("object")
    fun array(): List<JSONValue> = (this as? ArrayValue)?.items ?: invalid("array")
    fun string(): String = (this as? Text)?.value ?: invalid("string")
    fun number(): BigDecimal = (this as? Number)?.value ?: invalid("number")
    fun long(): Long = try { number().longValueExact() } catch (_: ArithmeticException) { invalid("int64") }
    fun boolean(): Boolean = (this as? Bool)?.value ?: invalid("boolean")
    fun nullValue(): Nothing? { if (this !== Null) invalid("null"); return null }
    fun <T> nullable(decode: (JSONValue) -> T): T? = if (this === Null) null else decode(this)
    fun parameter(): String = when (this) { is Text -> value; is Number -> value.toPlainString(); is Bool -> value.toString(); else -> invalid("parameter") }
    fun encode(): String = when (this) {
        is ObjectValue -> fields.entries.joinToString(",", "{", "}") { (key, value) -> org.json.JSONObject.quote(key) + ":" + value.encode() }
        is ArrayValue -> items.joinToString(",", "[", "]") { it.encode() }
        is Text -> org.json.JSONObject.quote(value)
        is Number -> value.toPlainString()
        is Bool -> value.toString()
        Null -> "null"
    }
    companion object {
        fun parse(text: String): JSONValue = JSONParser(text).parse()
        private fun invalid(expected: String): Nothing = throw SDKInputException("sdk_json_type_invalid: $expected")
    }
}
fun Map<String, JSONValue>.required(name: String): JSONValue = this[name] ?: throw SDKInputException("sdk_field_missing: $name")
fun <T> Map<String, JSONValue>.optional(name: String, decode: (JSONValue) -> T): Field<T> =
    if (containsKey(name)) Field.Present(decode(getValue(name))) else Field.Missing

private class JSONParser(private val text: String) {
    private var offset = 0
    fun parse(): JSONValue { val value = value(); whitespace(); if (offset != text.length) invalid(); return value }
    private fun whitespace() { while (offset < text.length && text[offset] in " \n\r\t") offset++ }
    private fun take(char: Char): Boolean { whitespace(); if (offset < text.length && text[offset] == char) { offset++; return true }; return false }
    private fun requireChar(char: Char) { if (!take(char)) invalid() }
    private fun value(): JSONValue {
        whitespace()
        if (offset >= text.length) invalid()
        return when (text[offset]) {
            '{' -> { offset++; val fields = linkedMapOf<String, JSONValue>(); if (!take('}')) { do { whitespace(); val key = string(); requireChar(':'); if (fields.containsKey(key)) invalid(); fields[key] = value() } while(take(',')); requireChar('}') }; JSONValue.ObjectValue(fields) }
            '[' -> { offset++; val items = mutableListOf<JSONValue>(); if (!take(']')) { do { items.add(value()) } while(take(',')); requireChar(']') }; JSONValue.ArrayValue(items) }
            '"' -> JSONValue.Text(string())
            't' -> { literal("true"); JSONValue.Bool(true) }
            'f' -> { literal("false"); JSONValue.Bool(false) }
            'n' -> { literal("null"); JSONValue.Null }
            else -> { val match = Regex("-?(?:0|[1-9][0-9]*)(?:\\.[0-9]+)?(?:[eE][+-]?[0-9]+)?").find(text, offset); if (match == null || match.range.first != offset) invalid(); offset = match.range.last + 1; JSONValue.Number(match.value.toBigDecimal()) }
        }
    }
    private fun literal(value: String) { if (!text.startsWith(value, offset)) invalid(); offset += value.length }
    private fun string(): String {
        if (offset >= text.length || text[offset++] != '"') invalid()
        val result = StringBuilder()
        while (offset < text.length) {
            val char = text[offset++]
            if (char == '"') return result.toString()
            if (char < ' ') invalid()
            if (char != '\\') { result.append(char); continue }
            if (offset >= text.length) invalid()
            when (val escaped = text[offset++]) {
                '"', '\\', '/' -> result.append(escaped)
                'b' -> result.append('\b')
                'f' -> result.append('\u000C')
                'n' -> result.append('\n')
                'r' -> result.append('\r')
                't' -> result.append('\t')
                'u' -> { if (offset + 4 > text.length) invalid(); val code = text.substring(offset, offset+4).toIntOrNull(16) ?: invalid(); result.append(code.toChar()); offset += 4 }
                else -> invalid()
            }
        }
        invalid()
    }
    private fun invalid(): Nothing = throw SDKInputException("sdk_json_invalid: offset=$offset")
}

class MultipartFile(data: ByteArray, val filename: String?, val contentType: String?) : JSONModel {
    private val bytes = data.copyOf()
    val data: ByteArray get() = bytes.copyOf()
    fun part(name: String) = MultipartPart(name, bytes, filename, contentType)
    override fun toJson(): JSONValue = JSONValue.ObjectValue(mapOf("data" to JSONValue.Text(java.util.Base64.getEncoder().encodeToString(bytes)), "filename" to (filename?.let { JSONValue.Text(it) } ?: JSONValue.Null), "contentType" to (contentType?.let { JSONValue.Text(it) } ?: JSONValue.Null)))
    companion object { fun fromJson(value: JSONValue): MultipartFile { val fields=value.obj(); return MultipartFile(java.util.Base64.getDecoder().decode(fields.required("data").string()), fields.required("filename").nullable { it.string() }, fields.required("contentType").nullable { it.string() }) } }
}
class SystemOneMultipart(val request: TypeSafeSystemOneRequest, val images: List<MultipartPart>) {
    fun toMultipartParts(): List<MultipartPart> = listOf(MultipartPart("request", request.toJson().encode().toByteArray(Charsets.UTF_8), contentType="application/json")) + images
    companion object { fun fromParts(parts: List<MultipartPart>): SystemOneMultipart { val first = parts.firstOrNull() ?: throw SDKInputException("sdk_multipart_request_missing"); if(first.name != "request") throw SDKInputException("sdk_multipart_request_first"); return SystemOneMultipart(TypeSafeSystemOneRequest.fromJson(JSONValue.parse(first.data.toString(Charsets.UTF_8))), parts.drop(1)) } }
}

/** Buffered SSE retains framing and typed event payloads, including the terminal marker. */
data class ServerEvent<T>(val event: String?, val id: String?, val data: String, val value: T?, val terminal: Boolean)
data class EventStream<T>(val text: String, val events: List<ServerEvent<T>>) {
    companion object { fun <T> decode(text: String, decode: (JSONValue) -> T): EventStream<T> {
        val events = text.replace("\r\n", "\n").split("\n\n").filter { it.isNotBlank() }.mapNotNull { block ->
            var event: String? = null; var id: String? = null; val data = mutableListOf<String>()
            block.lines().forEach { line -> val key=line.substringBefore(':'); val value=line.substringAfter(':', "").removePrefix(" "); when(key) { "event" -> event=value; "id" -> id=value; "data" -> data.add(value) } }
            if(data.isEmpty()) null else { val payload=data.joinToString("\n"); val terminal=payload=="[DONE]"; ServerEvent(event,id,payload,if(terminal) null else decode(JSONValue.parse(payload)),terminal) }
        }
        return EventStream(text, events)
    } }
}
interface OperationResult {
    val raw: SDKResponse
    val jsonBody: JSONValue?
    val statusCode: Int get() = raw.statusCode
    val pending: Boolean get() = raw.pending
    val retryAfter: String? get() = raw.retryAfter
}
internal suspend fun Client.exchange(operation: Operation, request: SDKRequest): SDKResponse = try { call(operation,request) } catch (failure: SDKHTTPException) { failure.response }
fun parameterValue(operation: Operation, location: String, key: String, value: String): JSONValue {
    val section = mapOf("path" to "pathParameters", "query" to "queryParameters", "headers" to "requestHeaders").getValue(location)
    val parameters=SDKContract.json().getJSONObject("operations").getJSONObject(operation.id).getJSONArray(section)
    val schema=(0 until parameters.length()).map { parameters.getJSONObject(it) }.single { it.getString("name")==key }.getJSONObject("schema")
    return when(schema.optString("type", "string")) { "integer" -> JSONValue.Number(value.toBigDecimal()); "boolean" -> when(value) { "true" -> JSONValue.Bool(true); "false" -> JSONValue.Bool(false); else -> throw SDKInputException("sdk_parameter_invalid: $key") }; else -> JSONValue.Text(value) }
}

private val contractProfile by lazy { JSONValue.parse(SDKContract.document).obj() }
private val schemaProfile by lazy { contractProfile.getValue("schemas").obj() }
private val applicationProfile by lazy { contractProfile.getValue("application").obj() }
private val applicationErrorSchema by lazy { applicationProfile.getValue("error") }
private val applicationHeadErrorHeaders by lazy { applicationProfile.getValue("headErrorHeaders").obj() }

internal fun decodeApplicationFailure(raw: SDKResponse, media: String, head: Boolean = false): ApplicationErrorEnvelope? {
    if (raw.statusCode < 400) return null
    return try {
        val value = when {
            head -> applicationHeadError(raw) ?: return null
            media == "application/json" -> JSONValue.parse(raw.text())
            else -> return null
        }
        validateJSONSchema(applicationErrorSchema, value)
        ApplicationErrorEnvelope.fromJson(value)
    } catch (_: SDKInputException) {
        null
    }
}

private fun applicationHeadError(raw: SDKResponse): JSONValue? {
    if (raw.body.isNotEmpty()) return null
    val fields = mutableMapOf<String, JSONValue>("source" to JSONValue.Text("application"))
    for ((field, name) in applicationHeadErrorHeaders) {
        val value = raw.headers[name.string().lowercase()] ?: return null
        fields[field] = JSONValue.Text(value)
    }
    return JSONValue.ObjectValue(mapOf("error" to JSONValue.ObjectValue(fields)))
}

internal fun matchesJSONSchema(schema: JSONValue, value: JSONValue): Boolean = try { validateJSONSchema(schema,value); true } catch (_: SDKInputException) { false }
internal fun validateJSONSchema(schema: JSONValue, value: JSONValue) {
    if(schema is JSONValue.Bool) { if(!schema.value) throw SDKInputException("sdk_schema_rejected"); return }
    val s=schema.obj()
    fun fail(): Nothing = throw SDKInputException("sdk_schema_invalid")
    (s["\$ref"] as? JSONValue.Text)?.let { validateJSONSchema(schemaProfile.getValue(it.value.substringAfterLast('/')), value) }
    s["const"]?.let { if(!jsonEqual(value,it)) fail() }
    s["enum"]?.let { if(it.array().none { candidate -> jsonEqual(value,candidate) }) fail() }
    s["allOf"]?.array()?.forEach { validateJSONSchema(it,value) }
    s["anyOf"]?.let { if(it.array().none { candidate -> matchesJSONSchema(candidate,value) }) fail() }
    s["oneOf"]?.let { if(it.array().count { candidate -> matchesJSONSchema(candidate,value) } != 1) fail() }
    s["not"]?.let { if(matchesJSONSchema(it,value)) fail() }
    s["if"]?.let { condition -> val branch=s[if(matchesJSONSchema(condition,value)) "then" else "else"]; if(branch!=null)validateJSONSchema(branch,value) }
    s["type"]?.let { type ->
        val types=if(type is JSONValue.ArrayValue)type.items.map { it.string() }else listOf(type.string())
        val actual=when(value) { is JSONValue.ObjectValue->"object";is JSONValue.ArrayValue->"array";is JSONValue.Text->"string";is JSONValue.Number->"number";is JSONValue.Bool->"boolean";JSONValue.Null->"null" }
        if(actual !in types && !(value is JSONValue.Number && "integer" in types && value.value.stripTrailingZeros().scale()<=0)) fail()
    }
    when(value) {
        is JSONValue.ObjectValue -> {
            s["required"]?.array()?.forEach { if(it.string() !in value.fields)fail() }
            val properties=s["properties"]?.obj() ?: emptyMap()
            value.fields.forEach { (key,item) -> val rule=properties[key] ?: s["additionalProperties"]; if(rule!=null)validateJSONSchema(rule,item) }
            s["minProperties"]?.let { if(value.fields.size.toLong()<it.long())fail() };s["maxProperties"]?.let { if(value.fields.size.toLong()>it.long())fail() }
        }
        is JSONValue.ArrayValue -> {
            s["contains"]?.let { rule -> if(value.items.none { matchesJSONSchema(rule,it) })fail() }
            s["items"]?.let { rule -> value.items.forEach { validateJSONSchema(rule,it) } }
            s["minItems"]?.let { if(value.items.size.toLong()<it.long())fail() };s["maxItems"]?.let { if(value.items.size.toLong()>it.long())fail() }
            if((s["uniqueItems"] as? JSONValue.Bool)?.value==true && value.items.distinct().size != value.items.size)fail()
        }
        is JSONValue.Text -> {
            s["minLength"]?.let { if(value.value.codePointCount(0,value.value.length).toLong()<it.long())fail() };s["maxLength"]?.let { if(value.value.codePointCount(0,value.value.length).toLong()>it.long())fail() }
            s["pattern"]?.let { if(!Regex(it.string()).containsMatchIn(value.value))fail() }
        }
        is JSONValue.Number -> {
            s["minimum"]?.let { if(value.value<it.number())fail() };s["maximum"]?.let { if(value.value>it.number())fail() }
            s["exclusiveMinimum"]?.let { if(it is JSONValue.Number && value.value<=it.value)fail() };s["exclusiveMaximum"]?.let { if(it is JSONValue.Number && value.value>=it.value)fail() }
        }
        else -> Unit
    }
}
private fun jsonEqual(a: JSONValue,b: JSONValue): Boolean = if(a is JSONValue.Number && b is JSONValue.Number)a.value.compareTo(b.value)==0 else a==b
internal fun decodeResponseJSON(raw: SDKResponse, operation: Operation, declaredStatus: String): JSONValue {
    val binding = contractProfile.getValue("operations").obj().getValue(operation.id).obj()
    val response = binding.getValue("responses").obj().getValue(declaredStatus).obj()
    val schema = response.getValue("content").obj().getValue("application/json")
    return try {
        JSONValue.parse(raw.text()).also { validateJSONSchema(schema, it) }
    } catch (failure: SDKInputException) {
        throw SDKTransportException("sdk_response_schema_invalid: status=${raw.statusCode} ${failure.message}")
    }
}

enum class CompletionState { COMPLETED }
data class CompletionUsage(val inputTokens: Long?, val outputTokens: Long?, val totalTokens: Long?)
data class CompletionMetadata(val requestId: String?, val resolvedProvider: String?, val resolvedModel: String?, val state: CompletionState?, val usage: CompletionUsage)
internal fun completionMetadata(headers: Map<String,String>): CompletionMetadata? {
    val keys=listOf("x-llm-proxy-request-id","x-llm-proxy-resolved-provider","x-llm-proxy-resolved-model","x-llm-proxy-completion-state","x-llm-proxy-request-tokens","x-llm-proxy-response-tokens","x-llm-proxy-total-tokens")
    if(keys.none { it in headers })return null
    fun tokens(name: String): Long? { val text=headers[name]?:return null;return text.toLongOrNull()?.takeIf { it>=0 } ?: throw SDKTransportException("sdk_completion_tokens_invalid: $name") }
    val state=headers["x-llm-proxy-completion-state"]?.let { if(it!="completed")throw SDKTransportException("sdk_completion_state_invalid");CompletionState.COMPLETED }
    return CompletionMetadata(headers[keys[0]],headers[keys[1]],headers[keys[2]],state,CompletionUsage(tokens(keys[4]),tokens(keys[5]),tokens(keys[6])))
}

/** An already compressed System One entity; the SDK preserves every supplied byte. */
class PreEncodedSystemOneBody(data: ByteArray, val contentType: String) {
    private val bytes=data.copyOf()
    val data: ByteArray get()=bytes.copyOf()
    init {
        if(contentType.substringBefore(';').trim() !in setOf("application/json","multipart/form-data") || contentType.any { it=='\r'||it=='\n' })throw SDKInputException("sdk_system_one_content_type_invalid")
    }
    internal fun wire(path: Map<String,String>, query: Map<String,String>, headers: Map<String,String>): SDKRequest {
        val encoding=headers.entries.singleOrNull { it.key.equals("Content-Encoding",true) }?.value
        if(encoding !in setOf("gzip","x-gzip","zstd","identity")) throw SDKInputException("sdk_system_one_encoding_required")
        return SDKRequest(path,query,headers,bytes,contentType)
    }
}
internal fun unencodedSystemOne(request: SDKRequest): SDKRequest {
    val encoding=request.headers.entries.singleOrNull { it.key.equals("Content-Encoding",true) }?.value
    if(encoding!=null && encoding!="identity")throw SDKInputException("sdk_system_one_encoded_body_required")
    return request
}
