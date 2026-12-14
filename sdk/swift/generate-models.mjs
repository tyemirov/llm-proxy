// @ts-check

import { isBinarySchema, NONBLANK_PATTERN } from "../../scripts/generate_sdk_contract.mjs";

/** @typedef {{ $ref?: string, type?: string | string[], format?: string, contentEncoding?: string, pattern?: string, const?: unknown, enum?: unknown[], allOf?: Schema[], oneOf?: Schema[], anyOf?: Schema[], properties?: Record<string, Schema>, required?: string[], additionalProperties?: boolean | Schema, items?: Schema, if?: Schema, not?: Schema, title?: string }} Schema */
/** @typedef {{name: string, required: boolean, schema: Schema}} Parameter */
/** @typedef {{method: string, pathParameters: Parameter[], queryParameters: Parameter[], requestHeaders: Parameter[], request?: {content: Record<string, Schema>} | null, responses: Record<string, {content: Record<string, Schema>}>}} OperationBinding */
/** @typedef {{application: {error: {$ref: string}, headErrorHeaders: {code: string, message: string, request_id: string}}, schemas: Record<string, Schema>, operations: Record<string, OperationBinding>}} ModelProfile */
/** @param {string} reference */
const referenceName = reference => reference.slice(reference.lastIndexOf("/") + 1);

/** @param {string} text */
const pascal = text => text.replace(/(^|[^a-zA-Z0-9]+)([a-zA-Z0-9])/g, (_, _a, b) => b.toUpperCase());
/** @param {string} text */
const camel = text => { const s = pascal(text); return s[0].toLowerCase() + s.slice(1); };
/** @param {string} text */
const ident = text => `\`${camel(text)}\``;
/** @param {unknown} value */
const literal = value => JSON.stringify(value);

/** Generate schema-backed Swift records, unions and operation bindings.
 * @param {ModelProfile} profile
 * @returns {Map<string,string>}
 */
export function swiftModelFiles(profile) {
  /** @type {Map<string,string>} */ const declarations = new Map();
  /** @type {Set<string>} */ const building = new Set();
  /** @param {Schema} a @param {Schema} b @returns {Schema} */
  function merge(a,b) {
    const result={...a,...b};
    if(a.properties||b.properties) {
      result.properties={...a.properties};
      for(const [k,v] of Object.entries(b.properties??{}))result.properties[k]=merge(result.properties[k]??{},v);
    }
    if(a.required||b.required)result.required=[...new Set([...(a.required??[]),...(b.required??[])])];
    return result;
  }
  /** @param {Schema} schema @returns {Schema} */
  function flatten(schema) {
    let result={...schema};delete result.allOf;
    for(const item of schema.allOf??[]) {
      if(item.if||item.not)continue;
      const resolved=item.$ref?profile.schemas[referenceName(item.$ref)]:item;
      result=merge(flatten(resolved),result);
    }
    return result;
  }
  /** @param {Schema} s @returns {boolean} */
  function nullable(s) {if(s.$ref)return nullable(profile.schemas[referenceName(s.$ref)]);return s.const===null||s.enum?.includes(null)||s.type==='null'||(Array.isArray(s.type)&&s.type.includes('null'))||[...(s.anyOf??[]),...(s.oneOf??[])].some(x=>x.type==='null');}
  /** @param {Schema} source @param {string} name @param {boolean} [allowNullable] @returns {string} */
  function type(source,name,allowNullable=true) {
    let s=flatten(source);
    if(s.type==='null'||s.const===null)return 'JSONNull';
    if(!allowNullable) {
      if(s.enum)s={...s,enum:s.enum.filter(x=>x!==null)};
      if(Array.isArray(s.type))s={...s,type:s.type.filter(x=>x!=='null')[0]};
      for(const k of /** @type {const} */ (['anyOf','oneOf'])) {
        const branches = s[k];
        if(branches)s={...s,[k]:branches.filter(x=>x.type!=='null')};
      }
    }
    if(s.$ref)return referenceName(s.$ref);
    if(allowNullable&&nullable(s)) {
      if(s.enum)s={...s,enum:s.enum.filter(x=>x!==null)};
      if(Array.isArray(s.type))s={...s,type:s.type.filter(x=>x!=='null')[0]};
      for(const k of /** @type {const} */ (['anyOf','oneOf'])) {
        const branches = s[k];
        if(branches)s={...s,[k]:branches.filter(x=>x.type!=='null')};
      }
      return `Nullable<${type(s,name,false)}>`;
    }
    const values=s.enum??(s.const!==undefined?[s.const]:null);
    if(values&&values.every(x=>typeof x==='string')) {
      emit(name,()=>`public enum ${name}: String, Codable, Sendable, Equatable {\n${values.map((v,i)=>`    case ${ident(v||'empty')} = ${literal(v)}`).join('\n')}\n}`);
      return name;
    }
    const branches=s.oneOf??s.anyOf;
    if(branches) {
      if(branches.length===1)return type(branches[0],name,allowNullable);
      emit(name,()=>{
        const types=branches.map((b,i)=>type(b,`${name}Variant${i+1}`));
        const cases=types.map((t,i)=>camel(branches[i].title??(branches[i].$ref?types[i]:`variant${i+1}`)));
        return `public indirect enum ${name}: Codable, Sendable, Equatable {\n${types.map((t,i)=>`    case \`${cases[i]}\`(${t})`).join('\n')}\n    public init(from decoder: any Decoder) throws {\n${types.map((t,i)=>`        if let value = try? ${t}(from: decoder) { self = .\`${cases[i]}\`(value); return }`).join('\n')}\n        throw SDKError.invalidResponse("${name}: no schema variant matches")\n    }\n    public func encode(to encoder: any Encoder) throws {\n        switch self {\n${types.map((_,i)=>`        case .\`${cases[i]}\`(let value): try value.encode(to: encoder)`).join('\n')}\n        }\n    }\n}`;
      });return name;
    }
    if(s.type==='object'||s.properties||s.additionalProperties!==undefined) {
      const properties=s.properties;
      if(!properties||!Object.keys(properties).length) {
        if(s.additionalProperties===false) {emit(name,()=>`public struct ${name}: Codable, Sendable, Equatable {\n    public init() {}\n    public init(from decoder: any Decoder) throws {\n        let container = try decoder.container(keyedBy: WireKey.self)\n        guard container.allKeys.isEmpty else { throw SDKError.invalidResponse("${name}: undeclared property") }\n    }\n    public func encode(to encoder: any Encoder) throws { _ = encoder.container(keyedBy: WireKey.self) }\n}`);return name;}
        return `[String: ${s.additionalProperties&&typeof s.additionalProperties==='object'?type(s.additionalProperties,name+'Value'):'JSONValue'}]`;
      }
      emit(name,()=>{
        const required=new Set(s.required??[]);
        const props=Object.entries(properties).map(([key,value])=>({key,schema:value,name:ident(key),t:type(value,name+pascal(key),false),required:required.has(key),nullable:nullable(value)}));
        const open=s.additionalProperties!==false;
        const extra=open?(s.additionalProperties&&typeof s.additionalProperties==='object'?type(s.additionalProperties,name+'AdditionalValue'):'JSONValue'):null;
        /** @param {(typeof props)[number]} p */
        const propType=p=>p.required?(p.nullable?`Nullable<${p.t}>`:p.t):`Presence<${p.t}>`;
        /** @param {"invalidRequest" | "invalidResponse"} error */
        const nonblankChecks = error => props.map(p => {
          const array = p.schema.items?.pattern === NONBLANK_PATTERN;
          if (!array && p.schema.pattern !== NONBLANK_PATTERN) return "";
          const wrapped = !p.required || p.nullable;
          const value = wrapped ? "value" : `self.${p.name}`;
          const unwrap = wrapped ? `case .value(let value) = self.${p.name}, ` : "";
          const blank = "unicodeScalars.allSatisfy(\\.properties.isWhitespace)";
          const condition = array ? `${value}.contains(where: { $0.${blank} })` : `${value}.${blank}`;
          return `\n        if ${unwrap}${condition} { throw SDKError.${error}("${name}.${p.key} must be nonblank") }`;
        }).join("");
        return `public struct ${name}: Codable, Sendable, Equatable {\n${props.map(p=>`    public var ${p.name}: ${propType(p)}`).join('\n')}${open?`\n    public var additionalProperties: [String: ${extra}]`:''}\n    public init(${[...props.filter(p=>p.required),...props.filter(p=>!p.required)].map(p=>`${p.name}: ${propType(p)}${p.required?'':' = .omitted'}`).concat(open?[`additionalProperties: [String: ${extra}] = [:]`]:[]).join(', ')}) {\n${props.map(p=>`        self.${p.name} = ${p.name}`).join('\n')}${open?'\n        self.additionalProperties = additionalProperties':''}\n    }\n    public init(from decoder: any Decoder) throws {\n        let container = try decoder.container(keyedBy: WireKey.self)\n${props.map(p=>`        self.${p.name} = try ${p.required?`container.decode(${propType(p)}.self, forKey: WireKey(${literal(p.key)}))`:`container.presence(${p.t}.self, ${literal(p.key)}, nullable: ${p.nullable})`}`).join('\n')}\n        let known = Set(${literal(props.map(p=>p.key))})\n${open?`        additionalProperties = [:]\n        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(${extra}.self, forKey: key) }`:`        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("${name}: undeclared property") }`}${nonblankChecks('invalidResponse')}\n    }\n    public func encode(to encoder: any Encoder) throws {${nonblankChecks('invalidRequest')}\n        var container = encoder.container(keyedBy: WireKey.self)\n${props.map(p=>`        try ${p.required?`container.encode(${p.name}, forKey: WireKey(${literal(p.key)}))`:`container.encodePresence(${p.name}, ${literal(p.key)}, nullable: ${p.nullable})`}`).join('\n')}${open?'\n        let known = Set('+literal(props.map(p=>p.key))+')\n        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }\n        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }':''}\n    }\n}`;
      });return name;
    }
    if(s.type==='array')return `[${type(s.items??{},name+'Item')}]`;
    if(s.type==='integer'||typeof s.const==='number')return 'Int64';
    if(s.type==='number')return 'Decimal';
    if(s.type==='boolean'||typeof s.const==='boolean')return 'Bool';
    if(s.type==='string')return 'String';
    // Empty schemas and caller-defined JSON schemas intentionally admit arbitrary JSON.
    return 'JSONValue';
  }
  /** @param {string} name @param {()=>string} build */
  function emit(name,build){if(declarations.has(name)||building.has(name))return;building.add(name);const value=build();declarations.set(name,value);building.delete(name);}
  for(const [name,schema]of Object.entries(profile.schemas)) {
    const t=type(schema,name);if(t!==name&&!declarations.has(name))declarations.set(name,`public typealias ${name} = ${t}`);
  }
  const applicationError = referenceName(profile.application.error.$ref);
  const headErrorHeaders = profile.application.headErrorHeaders;
  const operations = [`func decodeApplicationHeadFailure(_ response: SDKResponse) -> ${applicationError}? {
    guard response.status >= 400, response.bytes.isEmpty,
          let codeHeader = response.headers[${literal(headErrorHeaders.code.toLowerCase())}],
          let code = ApplicationErrorCode(rawValue: codeHeader),
          let message = response.headers[${literal(headErrorHeaders.message.toLowerCase())}], !message.isEmpty,
          let requestID = response.headers[${literal(headErrorHeaders.request_id.toLowerCase())}], !requestID.isEmpty else { return nil }
    return ${applicationError}(error: .init(source: .application, code: code, message: message, requestId: requestID))
}`];
  for(const [id,o]of Object.entries(profile.operations)) {
    const n=pascal(id);
    /** @type {(Parameter & {location: string, t?: string})[]} */
    const params=[...o.pathParameters.map(p=>({...p,location:'path'})),...o.queryParameters.map(p=>({...p,location:'query'})),...o.requestHeaders.map(p=>({...p,location:'headers'}))];
    for(const p of params)p.t=type(p.schema,n+pascal(p.name));
    const bodies=Object.entries(o.request?.content??{}).map(([media,schema])=>{
      const json = media === 'application/json' && !isBinarySchema(schema);
      const t = media==='multipart/form-data'?id==='postSystemOne'?'SystemOneMultipart':id==='postDictation'?'DictationMultipart':'TranscriptionMultipart':json?type(schema,n+'JSONBody'):'Data';
      return {media,t,c:camel(media),json};
    });
    if(bodies.length){
      const encoded=id==='postSystemOne';
      const cases=bodies.map(b=>`    case \`${b.c}\`(${b.t})`);
      const codecs=bodies.map(b=>`        case .\`${b.c}\`(let value): return (${literal(b.media)}, ${b.media==='multipart/form-data'?'.multipart(try value.parts())':b.json?'.json(try wireJSON(value))':'.bytes(value)'})`);
      if(encoded){
        cases.push('    case preEncoded(contentType: String, bytes: Data)');
        codecs.push('        case .preEncoded(let contentType, let bytes): return (contentType, .bytes(bytes))');
      }
      operations.push(`public enum ${n}Body: Sendable {\n${cases.join('\n')}\n    func wire() throws -> (String, SDKBody) {\n        switch self {\n${codecs.join('\n')}\n        }\n    }\n}`);
    }
    operations.push(`public struct ${n}Request: Sendable {\n${params.map(p=>`    public var ${ident(p.name)}: ${p.t}${p.required?'':'?'}`).join('\n')}${bodies.length?`\n    public var body: ${n}Body`:''}\n    public init(${[...params.filter(p=>p.required),...params.filter(p=>!p.required)].map(p=>`${ident(p.name)}: ${p.t}${p.required?'':'? = nil'}`).concat(bodies.length?[`body: ${n}Body`]:[]).join(', ')}) {\n${params.map(p=>`        self.${ident(p.name)} = ${ident(p.name)}`).join('\n')}${bodies.length?'\n        self.body = body':''}\n    }\n    func wire() throws -> SDKRequest {\n        ${params.some(p=>p.location==='path')?'var':'let'} path: [String: String] = [:]\n        ${params.some(p=>p.location==='query')?'var':'let'} query: [String: String] = [:]\n        ${params.some(p=>p.location==='headers')?'var':'let'} headers: [String: String] = [:]\n${params.map(p=>p.required?`        ${p.location}[${literal(p.name)}] = try wireParameter(${ident(p.name)})`:`        if let value = ${ident(p.name)} { ${p.location}[${literal(p.name)}] = try wireParameter(value) }`).join('\n')}\n${bodies.length?'        let (contentType, payload) = try body.wire()\n        return SDKRequest(path: path, query: query, headers: headers, contentType: contentType, body: payload)':'        return SDKRequest(path: path, query: query, headers: headers)'}\n    }\n}`);
    const variants=[];
    for(const [status,response]of Object.entries(o.responses)) {
      const entries=Object.entries(response.content);
      if(!entries.length)variants.push({status,media:'',t:'EmptyBody',c:`status${status}Empty`,success:Number(status)<300});
      for(const [media,s]of entries)variants.push({status,media,t:isBinarySchema(s)?'Data':media==='application/json'?type(s,n+'Status'+status+'JSON'):media==='text/event-stream'?`EventStream<${id==='createChatCompletion'?'OpenAIChatChunk':'OpenAIResponseEvent'}>`:media.startsWith('text/')||media==='application/xml'?'String':'Data',c:`status${status}${pascal(media)}`,success:Number(status)<300});
    }
    const representation=`${n}Representation`;
    const head = o.method === 'HEAD';
    const applicationFailureCondition = head
      ? 'if let failure = decodeApplicationHeadFailure(response) {'
      : `if response.status >= 400, media == "application/json",
           let failure = try? JSONDecoder().decode(${applicationError}.self, from: response.bytes) {`;
    const checkBody = head
      ? `guard response.bytes.isEmpty else { throw SDKError.invalidResponse("${id}: HEAD response has a body") }`
      : 'if response.status >= 400 && response.bytes.isEmpty { representation = .unrepresentedHTTPFailure(response.bytes); return }';
    const applicationFailureBody = head ? 'case .applicationFailure: return .empty' : 'case .applicationFailure(let value): return .json(try wireJSON(value))';
    operations.push(`public enum ${representation}: Sendable {\n    case applicationFailure(${applicationError})\n    case unrepresentedHTTPFailure(Data)\n${variants.map(v=>`    case ${v.c}(${v.t})`).join('\n')}\n    public func observedBody() throws -> ObservedBody {\n        switch self {\n        ${applicationFailureBody}\n        case .unrepresentedHTTPFailure(let bytes):\n            if let text = String(data: bytes, encoding: .utf8) { return .text(text) }; return .binary(bytes)\n${variants.map(v=>`        case .${v.c}${v.t==='EmptyBody'?'':'(let value)'}: return ${v.t==='EmptyBody'?'.empty':v.t==='Data'?'.binary(value)':v.t==='String'?'.text(value)':v.t.startsWith('EventStream')?'.text(value.original)':'.json(try wireJSON(value))'}`).join('\n')}\n        }\n    }\n}`);
    operations.push(`public struct ${n}Result: TypedOperationResult {
    public let representation: ${representation}
    public let response: SDKResponse
    public var pending: Bool { response.pending }
    public func observedBody() throws -> ObservedBody { try representation.observedBody() }
    public init(response: SDKResponse) throws {
        self.response = response
        let media = response.headers["content-type"]?.prefix(while: { $0 != ";" }).trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        ${applicationFailureCondition}
            representation = .applicationFailure(failure)
            return
        }
        ${checkBody}
        switch (response.status, media) {
${variants.map(v=>`        case (${v.status==='default'?'_':v.status}, ${v.media?literal(v.media):'_' }): representation = .${v.c}(${v.t==='EmptyBody'?'EmptyBody()':v.t==='Data'?'response.bytes':v.t==='String'?'try response.text()':v.t.startsWith('EventStream')?`try ${v.t}(response.text())`:`try JSONDecoder().decode(${v.t}.self, from: response.bytes)`})`).join('\n')}
        default:
            if response.status >= 400 { representation = .unrepresentedHTTPFailure(response.bytes); return }
            throw SDKError.invalidResponse("${id}: undocumented status/content type \\(response.status)/\\(media)")
        }
    }
}`);
    operations.push(`public extension Client {\n    func ${id}(_ input: ${n}Request${params.some(p=>p.required)||bodies.length?'':' = '+n+'Request()'}) async throws -> ${n}Result {\n        let response: SDKResponse\n        do { response = try await call(.${id}, input.wire()) }\n        catch SDKError.http(let failure) { response = failure }\n        catch SDKError.transport(let code) { throw OperationTransportFailure(operation: .${id}, identity: ${params.find(p=>p.name==='Idempotency-Key')?'input.idempotencyKey':params.find(p=>p.name==='operation_id')?'input.operationId':params.find(p=>p.name==='quote_id')?'input.quoteId':'nil'}, code: code) }\n        let result = try ${n}Result(response: response)\n        guard (200..<300).contains(response.status) else { throw OperationHTTPFailure(operation: .${id}, result: result, response: response) }\n        return result\n    }\n}`);
  }
  return new Map([
    ['sdk/swift/Sources/LLMProxyClient/Models.generated.swift','// Generated from OpenAPI by sdk/swift/generate-models.mjs. Do not edit.\nimport Foundation\n\n'+[...declarations.values()].join('\n\n')+'\n'],
    ['sdk/swift/Sources/LLMProxyClient/TypedOperations.generated.swift','// Generated from OpenAPI by sdk/swift/generate-models.mjs. Do not edit.\nimport Foundation\n\n'+operations.join('\n\n')+'\n']
  ]);
}
