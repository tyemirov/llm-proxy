package llmproxysdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Field preserves an omitted member, an explicit JSON null, or a typed value.
type Field[T any] struct {
	value   T
	present bool
	null    bool
}

// Value selects a present field value, including false, zero, or an empty string.
func Value[T any](value T) Field[T] { return Field[T]{value: value, present: true} }

// Null selects an explicit JSON null for a schema that allows null.
func Null[T any]() Field[T] { return Field[T]{present: true, null: true} }

// IsZero reports an omitted field for encoding/json's omitzero option.
func (field Field[T]) IsZero() bool { return !field.present }

// IsNull reports an explicit JSON null.
func (field Field[T]) IsNull() bool { return field.null }

// Get returns the value and whether the field holds a non-null value.
func (field Field[T]) Get() (T, bool) { return field.value, field.present && !field.null }

func (field Field[T]) MarshalJSON() ([]byte, error) {
	if !field.present || field.null {
		return []byte("null"), nil
	}
	return json.Marshal(field.value)
}

func (field *Field[T]) UnmarshalJSON(input []byte) error {
	if bytes.Equal(input, []byte("null")) {
		*field = Null[T]()
		return nil
	}
	var value T
	if err := json.Unmarshal(input, &value); err != nil {
		return err
	}
	*field = Value(value)
	return nil
}

// JSONUnion preserves a schema union without converting numbers or erasing members.
// Use the operation-specific constructors and accessors generated for a named union.
type JSONUnion struct{ data json.RawMessage }

func makeJSONUnion(value any) (JSONUnion, error) {
	data, err := json.Marshal(value)
	return JSONUnion{data}, err
}

func decodeJSONUnion[T any](value JSONUnion, schemaName string) (T, error) {
	var result T
	if err := validateNamedSchema(schemaName, value.data); err != nil {
		return result, fmt.Errorf("value does not match %s: %w", schemaName, err)
	}
	err := json.Unmarshal(value.data, &result)
	return result, err
}

var contractSchemas = sync.OnceValues(func() (map[string]any, error) {
	var value struct{ Schemas map[string]any }
	decoder := json.NewDecoder(bytes.NewReader(profileJSON))
	decoder.UseNumber()
	err := decoder.Decode(&value)
	return value.Schemas, err
})

var compiledSchemas sync.Map

func validateNamedSchema(name string, data []byte) error {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	return validateNamedSchemaValue(name, value)
}

func validateNamedSchemaValue(name string, value any) error {
	compile, _ := compiledSchemas.LoadOrStore(name, sync.OnceValues(func() (*jsonschema.Schema, error) {
		schemas, err := contractSchemas()
		if err != nil {
			return nil, err
		}
		compiler := jsonschema.NewCompiler()
		const location = "urn:llm-proxy:application-sdk"
		if err := compiler.AddResource(location, map[string]any{"components": map[string]any{"schemas": schemas}}); err != nil {
			return nil, err
		}
		return compiler.Compile(location + "#/components/schemas/" + name)
	}))
	schema, err := compile.(func() (*jsonschema.Schema, error))()
	if err != nil {
		return err
	}
	return schema.Validate(value)
}

func (value JSONUnion) MarshalJSON() ([]byte, error) {
	return value.data.MarshalJSON()
}

func (value *JSONUnion) UnmarshalJSON(data []byte) error {
	return value.data.UnmarshalJSON(data)
}

// NoFields represents an operation with no fields at a particular transport location.
type NoFields struct{}

// NoBody represents an HTTP request or result with no entity body.
type NoBody struct{}

// BinaryBody carries the exact bytes and media type for an asset upload.
type BinaryBody struct {
	MediaType string
	Data      []byte
}

// MultipartPart carries an ordered form field or exact file bytes.
type MultipartPart struct {
	Name      string
	Filename  string
	MediaType string
	Data      []byte
}

// MultipartBody carries ordered form fields, including repeated names.
type MultipartBody struct{ Parts []MultipartPart }

// JSONOrMultipart selects typed JSON, multipart, or an explicitly encoded form.
type JSONOrMultipart[T any] struct {
	JSON      *T
	Multipart *MultipartBody
	Encoded   *BinaryBody
}

func (representation JSONOrMultipart[T]) encodeBody() ([]byte, string, error) {
	if representation.Encoded != nil && representation.JSON == nil && representation.Multipart == nil {
		return representation.Encoded.Data, representation.Encoded.MediaType, nil
	}
	if representation.Encoded != nil || (representation.JSON == nil) == (representation.Multipart == nil) {
		return nil, "", fmt.Errorf("%w: select exactly one request representation", ErrInvalidRequest)
	}
	if representation.Multipart != nil {
		return representation.Multipart.encodeBody()
	}
	encoded, err := json.Marshal(representation.JSON)
	return encoded, "application/json", err
}

func (body JSONOrMultipart[T]) preEncoded() bool { return body.Encoded != nil }

func (body *JSONOrMultipart[T]) setEncoded(mediaType string, data []byte) {
	body.Encoded = &BinaryBody{MediaType: mediaType, Data: data}
}

func compressedContentEncoding(value string) bool {
	switch value {
	case "gzip", "x-gzip", "zstd":
		return true
	default:
		return false
	}
}

func (body *JSONOrMultipart[T]) decodeBody(mediaType string, data []byte) error {
	if mediaType == "application/json" {
		var value T
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		*body = JSONOrMultipart[T]{JSON: &value}
		return nil
	}
	var value MultipartBody
	if err := value.decodeBody(mediaType, data); err != nil {
		return err
	}
	*body = JSONOrMultipart[T]{Multipart: &value}
	return nil
}

func (body MultipartBody) encodeBody() ([]byte, string, error) {
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	for _, part := range body.Parts {
		if strings.ContainsAny(part.Name+part.Filename+part.MediaType, "\r\n") || part.Name == "" {
			return nil, "", fmt.Errorf("%w: invalid multipart field", ErrInvalidRequest)
		}
		disposition := `form-data; name="` + quote.Replace(part.Name) + `"`
		if part.Filename != "" {
			disposition += `; filename="` + quote.Replace(part.Filename) + `"`
		}
		headers := textproto.MIMEHeader{"Content-Disposition": {disposition}}
		if part.MediaType != "" {
			headers.Set("Content-Type", part.MediaType)
		}
		output, err := writer.CreatePart(headers)
		if err != nil {
			return nil, "", err
		}
		if _, err := output.Write(part.Data); err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return buffer.Bytes(), writer.FormDataContentType(), nil
}

func (body *MultipartBody) decodeBody(mediaType string, data []byte) error {
	format, parameters, err := mime.ParseMediaType(mediaType)
	if err != nil || format != "multipart/form-data" || parameters["boundary"] == "" {
		return fmt.Errorf("%w: multipart boundary is required", ErrInvalidRequest)
	}
	reader := multipart.NewReader(bytes.NewReader(data), parameters["boundary"])
	for {
		part, err := reader.NextRawPart()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		contents, err := io.ReadAll(part)
		if err != nil {
			return err
		}
		body.Parts = append(body.Parts, MultipartPart{part.FormName(), part.FileName(), part.Header.Get("Content-Type"), contents})
	}
}

// TypedRequest carries each transport location with its generated operation type.
type TypedRequest[Path, Query, Headers, Body any] struct {
	Path    Path
	Query   Query
	Headers Headers
	Body    Body
}

// ResultRepresentation identifies the representation selected by the server.
type ResultRepresentation string

const (
	ResultEmpty       ResultRepresentation = "empty"
	ResultJSON        ResultRepresentation = "json"
	ResultPending     ResultRepresentation = "pending"
	ResultText        ResultRepresentation = "text"
	ResultBinary      ResultRepresentation = "binary"
	ResultEventStream ResultRepresentation = "event_stream"
)

// BufferedEventStream contains the exact UTF-8 event stream returned by the operation.
type BufferedEventStream struct{ Text string }

// TypedResult contains the declared result and the original HTTP exchange.
type TypedResult[Value, Pending any] struct {
	Response       Response
	Representation ResultRepresentation
	JSON           *Value
	Pending        *Pending
	Text           string
	Binary         []byte
	Events         *BufferedEventStream
}

// Caller is implemented by the official Go client and the application transport.
type Caller interface {
	Call(context.Context, Operation, Request) (Response, error)
}

// TypedHTTPFailure includes the operation's error model when the server returns it as JSON.
type TypedHTTPFailure struct {
	Failure  *HTTPError
	Response Response
	Model    any
}

func (failure *TypedHTTPFailure) Error() string { return failure.Failure.Error() }
func (failure *TypedHTTPFailure) Unwrap() error { return failure.Failure }

func decodeErrorModel[T any](response Response) (any, error) {
	var value T
	if err := response.DecodeJSON(&value); err != nil {
		return nil, err
	}
	return value, nil
}

func typedHTTPFailure(operation Operation, response Response, err error) error {
	var failure *HTTPError
	if !errors.As(err, &failure) {
		return err
	}
	result := &TypedHTTPFailure{Failure: failure, Response: response}
	mediaType, _, _ := mime.ParseMediaType(response.Headers.Get("Content-Type"))
	if decode := typedErrorDecoders[operation][response.Status]; mediaType == "application/json" && decode != nil {
		result.Model, _ = decode(response)
	}
	return result
}

type typedOperation[Path, Query, Headers, Body, Value, Pending any] struct{ id Operation }

// Call encodes an operation's typed input and decodes the declared result.
func (operation typedOperation[Path, Query, Headers, Body, Value, Pending]) Call(ctx context.Context, client Caller, input TypedRequest[Path, Query, Headers, Body]) (TypedResult[Value, Pending], error) {
	request, err := encodeTypedRequest(input)
	if err != nil {
		return TypedResult[Value, Pending]{}, fmt.Errorf("SDK operation %s: %w", operation.id, err)
	}
	response, err := client.Call(ctx, operation.id, request)
	if err != nil {
		return TypedResult[Value, Pending]{Response: response}, typedHTTPFailure(operation.id, response, err)
	}
	return operation.decode(response)
}

func (operation typedOperation[Path, Query, Headers, Body, Value, Pending]) decode(response Response) (TypedResult[Value, Pending], error) {
	result := TypedResult[Value, Pending]{Response: response}
	if response.Status == http.StatusNoContent || len(response.Body) == 0 {
		result.Representation = ResultEmpty
		return result, nil
	}
	mediaType, _, _ := mime.ParseMediaType(response.Headers.Get("Content-Type"))
	switch {
	case response.Status == http.StatusAccepted && mediaType == "application/json":
		result.Representation = ResultPending
		result.Pending = new(Pending)
		return result, response.DecodeJSON(result.Pending)
	case mediaType == "application/json" && operation.id != DownloadTenantAsset:
		result.Representation = ResultJSON
		result.JSON = new(Value)
		return result, response.DecodeJSON(result.JSON)
	case mediaType == "text/event-stream":
		result.Representation = ResultEventStream
		result.Events = &BufferedEventStream{Text: string(response.Body)}
	case strings.HasPrefix(mediaType, "text/") || mediaType == "application/xml":
		result.Representation = ResultText
		result.Text = string(response.Body)
	default:
		result.Representation = ResultBinary
		result.Binary = response.Body
	}
	return result, nil
}

func encodeTypedRequest[P, Q, H, B any](input TypedRequest[P, Q, H, B]) (Request, error) {
	path, err := encodeParameters(input.Path)
	if err != nil {
		return Request{}, err
	}
	query, err := encodeParameters(input.Query)
	if err != nil {
		return Request{}, err
	}
	headers, err := encodeParameters(input.Headers)
	if err != nil {
		return Request{}, err
	}
	request := Request{Path: path, Query: url.Values{}, Headers: http.Header{}}
	for name, value := range query {
		request.Query.Set(name, value)
	}
	for name, value := range headers {
		request.Headers.Set(name, value)
	}
	switch body := any(input.Body).(type) {
	case NoBody:
	case BinaryBody:
		request.ContentType, request.Body = body.MediaType, body.Data
	case interface {
		encodeBody() ([]byte, string, error)
	}:
		if encoded, ok := body.(interface{ preEncoded() bool }); ok && encoded.preEncoded() != compressedContentEncoding(request.Headers.Get("Content-Encoding")) {
			return Request{}, fmt.Errorf("%w: encoded request requires a matching Content-Encoding", ErrInvalidRequest)
		}
		request.Body, request.ContentType, err = body.encodeBody()
	default:
		request.ContentType = "application/json"
		request.Body, err = json.Marshal(input.Body)
	}
	return request, err
}

func encodeParameters[T any](input T) (map[string]string, error) {
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return nil, err
	}
	result := make(map[string]string, len(fields))
	for name, field := range fields {
		value := string(field)
		if len(field) > 0 && field[0] == '"' {
			if err := json.Unmarshal(field, &value); err != nil {
				return nil, err
			}
		} else if bytes.Equal(field, []byte("null")) {
			return nil, fmt.Errorf("%w: null parameter %s", ErrInvalidRequest, name)
		}
		result[name] = value
	}
	return result, nil
}

type typedWireCall func(context.Context, Caller, Request) (Response, error)

// CallTypedWire bridges canonical wire input to the generated typed operation.
// It is useful for interpreting a JSON document or running a portable request fixture.
func CallTypedWire(ctx context.Context, client Caller, id Operation, input Request) (Response, error) {
	call, ok := typedWireCalls[id]
	if !ok {
		return Response{}, fmt.Errorf("%w: unknown SDK operation %s", ErrInvalidRequest, id)
	}
	return call(ctx, client, input)
}

func (operation typedOperation[Path, Query, Headers, Body, Value, Pending]) callWire(ctx context.Context, client Caller, wire Request) (Response, error) {
	contract, err := loadProfile()
	if err != nil {
		return Response{}, err
	}
	binding := contract.Operations[operation.id]
	var input TypedRequest[Path, Query, Headers, Body]
	if err := decodeParameters(&input.Path, binding.PathParameters, func(key string) string { return wire.Path[key] }); err != nil {
		return Response{}, err
	}
	if err := decodeParameters(&input.Query, binding.QueryParameters, wire.Query.Get); err != nil {
		return Response{}, err
	}
	if err := decodeParameters(&input.Headers, binding.RequestHeaders, wire.Headers.Get); err != nil {
		return Response{}, err
	}
	switch body := any(&input.Body).(type) {
	case *NoBody:
	case *BinaryBody:
		*body = BinaryBody{MediaType: wire.ContentType, Data: wire.Body}
	case interface{ decodeBody(string, []byte) error }:
		if encoded, ok := body.(interface{ setEncoded(string, []byte) }); ok && compressedContentEncoding(wire.Headers.Get("Content-Encoding")) {
			encoded.setEncoded(wire.ContentType, wire.Body)
		} else {
			err = body.decodeBody(wire.ContentType, wire.Body)
		}
	default:
		err = json.Unmarshal(wire.Body, body)
	}
	if err != nil {
		return Response{}, fmt.Errorf("SDK operation %s: decode request: %w", operation.id, err)
	}
	result, err := operation.Call(ctx, client, input)
	return result.Response, err
}

func decodeParameters(destination any, parameters []Parameter, valueFor func(string) string) error {
	values := make(map[string]any, len(parameters))
	for _, parameter := range parameters {
		value := valueFor(parameter.Name)
		if value == "" && !parameter.Required {
			continue
		}
		switch parameter.Schema.Type {
		case "integer", "number":
			values[parameter.Name] = json.Number(value)
		case "boolean":
			decoded, err := strconv.ParseBool(value)
			if err != nil {
				return err
			}
			values[parameter.Name] = decoded
		default:
			values[parameter.Name] = value
		}
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return err
	}
	return json.Unmarshal(encoded, destination)
}
