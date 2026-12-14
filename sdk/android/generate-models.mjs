// @ts-check
import { isBinarySchema } from "../../scripts/generate_sdk_contract.mjs";

/**
 * The profile is validated against the canonical OpenAPI document before generation.
 * @typedef {Record<string, any> & {$ref?: string, type?: string | string[], const?: any, enum?: any[], allOf?: Schema[], oneOf?: Schema[], anyOf?: Schema[], properties?: Record<string, Schema>, required?: string[], items?: Schema, additionalProperties?: boolean | Schema, format?: string}} Schema
 * @typedef {{name: string, required: boolean, schema: Schema}} Parameter
 * @typedef {{content: Record<string, Schema>, eventContracts?: Record<string, string>}} Response
 * @typedef {{method: string, pathParameters: Parameter[], queryParameters: Parameter[], requestHeaders: Parameter[], request: {content: Record<string, Schema>} | null, responses: Record<string, Response>}} Operation
 * @typedef {{application: {error: {$ref: string}}, schemas: Record<string, Schema>, operations: Record<string, Operation>}} Profile
 */
/** Generate Kotlin records and operation bindings from the application profile.
 * @param {Profile} profile
 * @returns {Map<string, string>}
 */
export function androidModelFiles(profile) {
  /** @type {Map<string, string>} */
  const declarations = new Map();
  /** @param {string} s @returns {string} */
  const cap = s => s.replace(/[^a-zA-Z0-9]+(.)?/g, (_, c) => c ? c.toUpperCase() : '').replace(/^./, c => c.toUpperCase());
  /** @param {string} s @returns {string} */
  const field = s => '`' + s.replace(/[-_]([a-zA-Z])/g, (_, c) => c.toUpperCase()).replace(/^./, c => c.toLowerCase()) + '`';
  /** @param {any} s @returns {string} */
  const quote = s => JSON.stringify(s).replace(/\$/g, '\\$');
  /** @param {Schema} s @returns {string | undefined} */
  const refName = s => s.$ref?.split('/').pop();
  /** @param {Schema} a @param {Schema} b @returns {Schema} */
  function merge(a, b) {
    const result = {...a, ...b};
    if (a.properties || b.properties) result.properties = {...a.properties, ...b.properties};
    if (a.required || b.required) result.required = [...new Set([...(a.required ?? []), ...(b.required ?? [])])];
    return result;
  }
  /** @param {Schema} schema @returns {Schema} */
  function flatten(schema) {
    if (schema.$ref) return flatten(profile.schemas[/** @type {string} */ (refName(schema))]);
    if (!schema.allOf) return schema;
    const expanded = schema.allOf.map(flatten);
    const union = expanded.find(s => (s.oneOf || s.anyOf) && !s.properties);
    if (union) return union;
    return expanded.reduce((a, b) => merge(a, b), {...schema, allOf: undefined});
  }
  /** @param {string} mediaType @param {Schema | null} schema */
  function bodyCodec(mediaType, schema) {
    const binary = isBinarySchema(schema && flatten(schema));
    return { binary, json: !binary && mediaType === 'application/json' };
  }
  /** @param {Schema} s @returns {string | string[] | undefined} */
  function kind(s) {
    if (s.const !== undefined) return s.const === null ? 'null' : typeof s.const === 'number' ? 'integer' : typeof s.const;
    if (s.enum && !s.type) { const value=s.enum.find(value=>value!==null); const type=typeof value==='number'?'integer':typeof value; return s.enum.includes(null) ? [type,'null'] : type; }
    return s.type ?? (s.properties ? 'object' : undefined);
  }
  /** @param {Schema} schema @param {string} name @param {boolean} [named] @returns {string} */
  function shape(schema, name, named = false) {
    if (schema.$ref) return /** @type {string} */ (refName(schema));
    const s = flatten(schema), k = kind(s);
    const union = s.oneOf ?? s.anyOf;
    if (Array.isArray(k)) return nullable(shape({...s, type:k.find(x => x !== 'null')}, name));
    if (union && !s.properties) {
      const nonnull = union.filter(x => x.type !== 'null');
      if (nonnull.length === 1 && union.length === 2) return nullable(shape(nonnull[0], name));
      declare(name, s); return name;
    }
    if ((k === 'object' && s.properties) || (s.enum && k === 'string') || named) { declare(name, s); return name; }
    if (k === 'object') return `Map<String, ${s.additionalProperties && typeof s.additionalProperties === 'object' ? shape(s.additionalProperties, name+'Value') : 'JSONValue'}>`;
    if (k === 'array') return `List<${shape(s.items ?? {}, name+'Item')}>`;
    if (s.format === 'binary') return 'MultipartFile';
    return /** @type {Record<string, string>} */ ({string:'String',integer:'Long',number:'java.math.BigDecimal',boolean:'Boolean',null:'Nothing?'})[/** @type {string} */ (k)] ?? 'JSONValue';
  }
  /** @param {string} t @returns {string} */
  const nullable = t => t.endsWith('?') ? t : t + '?';
  /** @param {Schema} s @param {string} name @param {string} value @returns {string} */
  function decode(s, name, value) {
    if (s.$ref) return `${refName(s)}.fromJson(${value})`;
    const k = kind(flatten(s));
    if (Array.isArray(k)) return `${value}.nullable { v -> ${decode({...s,type:k.find(x=>x!=='null')}, name, 'v')} }`;
    const union = s.oneOf ?? s.anyOf;
    if (union && !s.properties && union.length === 2 && union.some(x=>x.type==='null')) return `${value}.nullable { v -> ${decode(/** @type {Schema} */ (union.find(x=>x.type!=='null')),name,'v')} }`;
    const t = shape(s,name);
    if (t === 'JSONValue') return value;
    if (t === 'String') return `${value}.string()`;
    if (t === 'Long') return `${value}.long()`;
    if (t === 'java.math.BigDecimal') return `${value}.number()`;
    if (t === 'Boolean') return `${value}.boolean()`;
    if (t === 'Nothing?') return `${value}.nullValue()`;
    if (t === 'MultipartFile') return `MultipartFile.fromJson(${value})`;
    if (k === 'array') return `${value}.array().map { item -> ${decode(s.items ?? {},name+'Item','item')} }`;
    if (t.startsWith('Map<')) return `${value}.obj().mapValues { (_, item) -> ${decode(typeof s.additionalProperties==='object'?s.additionalProperties:{},name+'Value','item')} }`;
    return `${t}.fromJson(${value})`;
  }
  /** @param {Schema} s @param {string} name @param {string} value @returns {string} */
  function encode(s,name,value) {
    if(s.$ref) return `${value}.toJson()`;
    const k=kind(flatten(s));
    if(Array.isArray(k)) return `${value}?.let { v -> ${encode({...s,type:k.find(x=>x!=='null')},name,'v')} } ?: JSONValue.Null`;
    const u=s.oneOf??s.anyOf;
    if(u&&!s.properties&&u.length===2&&u.some(x=>x.type==='null'))return `${value}?.let { v -> ${encode(/** @type {Schema} */ (u.find(x=>x.type!=='null')),name,'v')} } ?: JSONValue.Null`;
    const t=shape(s,name);
    if(t==='JSONValue')return value;
    if(t==='String')return `JSONValue.Text(${value})`;
    if(t==='Long')return `JSONValue.Number(${value}.toBigDecimal())`;
    if(t==='java.math.BigDecimal')return `JSONValue.Number(${value})`;
    if(t==='Boolean')return `JSONValue.Bool(${value})`;
    if(t==='Nothing?')return 'JSONValue.Null';
    if(k==='array')return `JSONValue.ArrayValue(${value}.map { item -> ${encode(s.items??{},name+'Item','item')} })`;
    if(t.startsWith('Map<'))return `JSONValue.ObjectValue(${value}.mapValues { (_, item) -> ${encode(typeof s.additionalProperties==='object'?s.additionalProperties:{},name+'Value','item')} })`;
    return `${value}.toJson()`;
  }
  /** @param {string} name @param {Schema} schema @returns {void} */
  function declare(name, schema) {
    if(declarations.has(name))return;
    declarations.set(name,'');
    const s=flatten(schema), k=kind(s), u=s.oneOf??s.anyOf;
    if(u&&!s.properties){
      const variants=u.map((v,i)=>({s:v,n:'As'+(refName(v)??'Variant'+(i+1)),t:shape(v,name+'Variant'+(i+1)),codecName:name+'Variant'+(i+1)}));
      declarations.set(name,`sealed interface ${name} : JSONModel {\n${variants.map(v=>`    data class ${v.n}(val value: ${v.t}) : ${name} { override fun toJson(): JSONValue = ${encode(v.s,v.codecName,'value')} }`).join('\n')}\n    companion object { fun fromJson(value: JSONValue): ${name} {\n${variants.map(v=>`        if (matchesJSONSchema(JSONValue.parse(${quote(JSON.stringify(v.s))}), value)) return ${v.n}(${decode(v.s,v.codecName,'value')})`).join('\n')}\n        throw SDKInputException("sdk_union_invalid: ${name}")\n    } }\n}`); return;
    }
    if(s.enum&&k==='string'){
      const entries=s.enum.filter(v=>v!==null).map((v,i)=>({v,n:'VALUE_'+String(v).replace(/[^a-zA-Z0-9]+/g,'_').toUpperCase()+'_'+i}));
      declarations.set(name,`enum class ${name}(val value: String) : JSONModel {\n${entries.map(e=>`    ${e.n}(${quote(e.v)})`).join(',\n')};\n    override fun toJson(): JSONValue = JSONValue.Text(value)\n    companion object { fun fromJson(value: JSONValue): ${name} = entries.firstOrNull { it.value == value.string() } ?: throw SDKInputException("sdk_enum_invalid: ${name}") }\n}`);return;
    }
    if(k==='object'&&s.properties){
      const required=new Set(s.required??[]);
      /** @type {Array<[string, Schema]>} */
      const props=Object.entries(s.properties).map(([n,v]) => [n, v.const !== undefined && !required.has(n) ? {...v, type: typeof v.const === 'number' ? 'integer' : typeof v.const, enum:[v.const], const:undefined} : v]);
      const params=props.filter(([n,v])=>v.const===undefined).map(([n,v])=>`    val ${field(n)}: ${required.has(n)?shape(v,name+cap(n)):`Field<${shape(v,name+cap(n))}> = Field.Missing`}`);
      const extra=s.additionalProperties!==false;
      if(extra)params.push(`    val additionalProperties: Map<String, ${typeof s.additionalProperties==='object'?shape(s.additionalProperties,name+'AdditionalProperty'):'JSONValue'}> = emptyMap()`);
      const encodeProps=props.map(([n,v])=> v.const!==undefined?`        fields[${quote(n)}] = JSONValue.parse(${quote(JSON.stringify(v.const))})`:required.has(n)?`        fields[${quote(n)}] = ${encode(v,name+cap(n),field(n))}`:`        ${field(n)}.write(fields, ${quote(n)}) { item -> ${encode(v,name+cap(n),'item')} }`);
      const decodeProps=props.filter(([n,v])=>v.const===undefined).map(([n,v])=>`${field(n)} = ${required.has(n)?decode(v,name+cap(n),`fields.required(${quote(n)})`):`fields.optional(${quote(n)}) { item -> ${decode(v,name+cap(n),'item')} }`}`);
      if(extra)decodeProps.push(`additionalProperties = fields.filterKeys { it !in setOf<String>(${props.map(([n])=>quote(n)).join(', ')}) }.mapValues { (_, item) -> ${decode(typeof s.additionalProperties==='object'?s.additionalProperties:{},name+'AdditionalProperty','item')} }`);
      const checks=props.filter(([,v])=>v.const!==undefined).map(([n,v])=>`            if (fields.required(${quote(n)}) != JSONValue.parse(${quote(JSON.stringify(v.const))})) throw SDKInputException("sdk_discriminator_invalid: ${name}.${n}")`);
      if(!extra)checks.push(`            if (fields.keys.any { it !in setOf<String>(${props.map(([n])=>quote(n)).join(', ')}) }) throw SDKInputException("sdk_field_unknown: ${name}")`);
      declarations.set(name,`${params.length?'data class':'class'} ${name}(${params.length?'\n'+params.join(',\n')+'\n':''}) : JSONModel {\n${props.filter(([,v])=>v.const!==undefined).map(([n,v])=>`    val ${field(n)} = ${typeof v.const==='string'?quote(v.const):v.const}`).join('\n')}\n    override fun toJson(): JSONValue {\n        val fields = linkedMapOf<String, JSONValue>()\n${extra?`        additionalProperties.forEach { (key, item) -> fields[key] = ${encode(typeof s.additionalProperties==='object'?s.additionalProperties:{},name+'AdditionalProperty','item')} }\n`:''}${encodeProps.join('\n')}\n        return JSONValue.ObjectValue(fields)\n    }\n    companion object { fun fromJson(value: JSONValue): ${name} {\n            val fields = value.obj()\n${checks.join('\n')}\n            return ${name}(${decodeProps.join(', ')})\n    } }\n}`);return;
    }
    const primitive=shape(s,name+'Value');
    declarations.set(name,`data class ${name}(val value: ${primitive}) : JSONModel {\n    override fun toJson(): JSONValue = ${encode(s,name+'Value','value')}\n    companion object { fun fromJson(value: JSONValue): ${name} = ${name}(${decode(s,name+'Value','value')}) }\n}`);
  }
  for(const [n,s] of Object.entries(profile.schemas)) declare(n,s);
  /** @type {string[]} */ const operations=[];
  /** @type {string[]} */ const consumer=[];
  for(const [id,operation] of Object.entries(profile.operations)) {
    const n=cap(id);
    const operationCase = id.replace(/([a-z0-9])([A-Z])/g, '$1_$2').toUpperCase();
    /** @type {string[]} */ const args=[];
    /** @type {string[]} */ const wire=[];
    for(const [location,key] of /** @type {Array<['path' | 'query' | 'headers', 'pathParameters' | 'queryParameters' | 'requestHeaders']>} */ ([['path','pathParameters'],['query','queryParameters'],['headers','requestHeaders']])){
      const values=operation[key]; if(!values.length)continue;
      const schema={type:'object',additionalProperties:false,properties:Object.fromEntries(values.map(v=>[v.name,v.schema])),required:values.filter(v=>v.required).map(v=>v.name)};
      declare(n+cap(location),schema);args.push(`val ${location}: ${n+cap(location)}${schema.required.length?'':` = ${n+cap(location)}()`}`);
      wire.push(`${location} = ${location}.toJson().obj().mapValues { (_, item) -> item.parameter() }`);
    }
    let bodyDecode='', requestBody='';
    const content = Object.entries(operation.request?.content ?? {}).map(([ct, s]) => ({ ct, s, ...bodyCodec(ct, s) }));
    if(content.length){
      if(content.length===1 && content[0].json){
        const s=content[0].s, t=shape(s,n+'Body');args.push(`val body: ${t}`);requestBody=`body = ${encode(s,n+'Body','body')}.encode().toByteArray(Charsets.UTF_8), contentType = "application/json"`;
        bodyDecode=`body = ${decode(s,n+'Body','JSONValue.parse(requireNotNull(wire.body).toString(Charsets.UTF_8))')}`;
      }else{
        const name=n+'Body';
        const variants=content.map(({ct,s,binary,json})=>{const vn=cap(ct); const multipart=ct==='multipart/form-data';
          let t=binary?'ByteArray':shape(s,n+vn); if(multipart&&id==='postSystemOne')t='SystemOneMultipart';
          const encodeWire=multipart?`SDKRequest.multipart(value.toMultipartParts(), path, query, headers)`:`SDKRequest(path, query, headers, ${json?encode(s,n+vn,'value')+'.encode().toByteArray(Charsets.UTF_8)':'value'}, ${quote(ct)})`;
          return {ct,s,vn,t,multipart,json,encodeWire:id==='postSystemOne'?`unencodedSystemOne(${encodeWire})`:encodeWire};});
        declarations.set(name,`sealed interface ${name} { fun wire(path: Map<String,String>, query: Map<String,String>, headers: Map<String,String>): SDKRequest\n${variants.map(v=>`    data class ${v.vn}(val value: ${v.t}) : ${name} { override fun wire(path: Map<String,String>, query: Map<String,String>, headers: Map<String,String>): SDKRequest = ${v.encodeWire} }`).join('\n')}${id==='postSystemOne'?'\n    data class PreEncoded(val value: PreEncodedSystemOneBody) : PostSystemOneBody { override fun wire(path: Map<String,String>, query: Map<String,String>, headers: Map<String,String>): SDKRequest = value.wire(path, query, headers) }':''}\n}`);
        args.push(`val body: ${name}`);
        requestBody='';wire.push('BODY_UNION');
        bodyDecode=`body = ${id === 'postSystemOne' ? 'if (wire.headers.entries.any { it.key.equals("Content-Encoding", true) && it.value != "identity" }) PostSystemOneBody.PreEncoded(PreEncodedSystemOneBody(requireNotNull(wire.body), wire.contentType)) else ' : ''}when (wire.contentType.substringBefore(";")) {\n${variants.map(v=>`            ${quote(v.ct)} -> ${name}.${v.vn}(${v.multipart?(id==='postSystemOne'?'SystemOneMultipart.fromParts(parts)':v.t+'.fromParts(parts)'):v.json?decode(v.s,n+v.vn,'JSONValue.parse(requireNotNull(wire.body).toString(Charsets.UTF_8))'):'requireNotNull(wire.body)'})`).join('\n')}\n            else -> throw SDKInputException("sdk_content_type_unsupported")\n        }`;
        for(const v of variants.filter(v=>v.multipart&&id!=='postSystemOne')){const schema=flatten(v.s);const binary=Object.entries(schema.properties??{}).filter(([,s])=>s.format==='binary').map(([key])=>quote(key)).join(', ');declarations.set(v.t,declarations.get(v.t)+`\nfun ${v.t}.toMultipartParts(): List<MultipartPart> = toJson().obj().map { (name, value) -> if (name in setOf<String>(${binary})) MultipartFile.fromJson(value).part(name) else MultipartPart(name, value.parameter().toByteArray(Charsets.UTF_8)) }\nfun ${v.t}.Companion.fromParts(parts: List<MultipartPart>): ${v.t} {\n    val fields = parts.associate { it.name to if (it.name in setOf<String>(${binary})) MultipartFile(it.data, it.filename, it.contentType).toJson() else JSONValue.Text(it.data.toString(Charsets.UTF_8)) }\n    return fromJson(JSONValue.ObjectValue(fields))\n}`);}
      }
    }
    args.push('val timeoutMillis: Int? = null');
    const hasUnion=wire.includes('BODY_UNION');
    operations.push(`data class ${n}Request(\n    ${args.join(',\n    ')}\n) {\n    internal fun wire(): SDKRequest = ${hasUnion?`body.wire(${['path','query','headers'].map(l=>wire.some(x=>x.startsWith(l+' ='))?`${l}.toJson().obj().mapValues { (_, item) -> item.parameter() }`:'emptyMap()').join(', ')}).let { SDKRequest(it.path, it.query, it.headers, it.body, it.contentType, timeoutMillis) }`:`SDKRequest(${[...wire,requestBody,'timeoutMillis = timeoutMillis'].filter(Boolean).join(', ')})`}\n    companion object { fun fromWire(wire: SDKRequest, parts: List<MultipartPart> = emptyList()): ${n}Request = ${n}Request(${['path','query','headers'].filter(l=>operation[/** @type {Record<string, 'pathParameters' | 'queryParameters' | 'requestHeaders'>} */ ({path:'pathParameters',query:'queryParameters',headers:'requestHeaders'})[l]].length).map(l=>`${l} = ${n+cap(l)}.fromJson(JSONValue.ObjectValue(wire.${l}.mapValues { (key, value) -> parameterValue(Operation.${operationCase}, ${quote(l)}, key, value) }))`).concat(bodyDecode?[bodyDecode]:[]).join(', ')}) }\n}`);
    const variants=[];
    for(const [status,r] of Object.entries(operation.responses)) {
      /** @type {Array<[string, Schema | null]>} */
      const entries=Object.entries(r.content); entries.push(['',null]);
      for (const [ct, s] of entries) {
        const vn = 'Status' + status + (ct ? cap(ct) : 'Empty');
        const { binary, json } = bodyCodec(ct, s);
        let t = binary ? 'ByteArray' : 'String';
        if (json) t = shape(/** @type {Schema} */ (s), n + vn + 'Body');
        else if (ct === 'text/event-stream') t = `EventStream<${r.eventContracts?.[ct] ?? 'JSONValue'}>`;
        else if (ct === '') t = 'Unit';
        const d=json?decode(/** @type {Schema} */ (s),n+vn+'Body',`decodeResponseJSON(raw, Operation.${operationCase}, ${quote(status)})`):ct==='text/event-stream'?`EventStream.decode(raw.text()) { value -> ${r.eventContracts?.[ct]?r.eventContracts[ct]+'.fromJson(value)':'value'} }`:t==='Unit'?'Unit':t==='ByteArray'?'raw.body':'raw.text()';
        variants.push({status,ct,vn,t,d,json});}
    }
    const head = operation.method === 'HEAD';
    const empty = head ? ' && raw.body.isEmpty()' : ' && raw.body.isEmpty() && media.isEmpty()';
    operations.push(`sealed interface ${n}Result : OperationResult {
    data class ApplicationFailure(val body: ${refName(profile.application.error)}, override val raw: SDKResponse) : ${n}Result {
        override val jsonBody: JSONValue? get() = ${head ? 'null' : 'body.toJson()'}
    }
${variants.map(v=>`    data class ${v.vn}(val body: ${v.t}, override val raw: SDKResponse) : ${n}Result { override val jsonBody: JSONValue? get() = ${v.json?encode(operation.responses[v.status].content[v.ct],n+v.vn+'Body','body'):'null'} }`).join('\n')}
    companion object { fun decode(raw: SDKResponse): ${n}Result {
        val media = raw.headers["content-type"]?.substringBefore(";")?.trim()?.lowercase() ?: ""
        decodeApplicationFailure(raw, media${head ? ', head = true' : ''})?.let { return ApplicationFailure(it, raw) }
        return when {
${variants.map(v=>`            ${v.status === 'default' ? 'true' : 'raw.statusCode == '+v.status}${v.ct?` && media == ${quote(v.ct)}`:empty} -> ${v.vn}(${v.d}, raw)`).join('\n')}
            else -> throw SDKTransportException("sdk_response_undocumented: ${id} status=" + raw.statusCode + " media=" + media)
        }
    } }
}
suspend fun Client.${id}(request: ${n}Request${args.every(a=>a.includes(' = '))?` = ${n}Request()`:''}): ${n}Result = ${n}Result.decode(exchange(Operation.${operationCase}, request.wire()))`);
    consumer.push(`        Operation.${operationCase} -> client.${id}(${n}Request.fromWire(wire, parts))`);
  }
  const header='// Generated from docs/openapi.yaml. Do not edit.\npackage com.mprlab.llmproxy.sdk\n\n';
  return new Map([
    ['main/kotlin/com/mprlab/llmproxy/sdk/Models.generated.kt',header+[...declarations.values()].join('\n\n')+'\n'],
    ['main/kotlin/com/mprlab/llmproxy/sdk/Operations.generated.kt',header+operations.join('\n\n')+'\n'],
    ['test/kotlin/com/mprlab/llmproxy/sdk/TypedDispatch.generated.kt',header+'internal suspend fun typedDispatch(client: Client, operation: Operation, wire: SDKRequest, parts: List<MultipartPart>): OperationResult = when (operation) {\n'+consumer.join('\n')+'\n}\n'],
    ['consumer/kotlin/com/mprlab/llmproxy/consumer/TypedDispatch.generated.kt','// Generated from docs/openapi.yaml. Do not edit.\npackage com.mprlab.llmproxy.consumer\n\nimport com.mprlab.llmproxy.sdk.*\n\nsuspend fun typedDispatch(client: Client, operation: Operation, wire: SDKRequest, parts: List<MultipartPart>): OperationResult = when (operation) {\n'+consumer.join('\n')+'\n}\n'],
  ]);
}
