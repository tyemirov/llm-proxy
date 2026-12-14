// Package llmproxyapp mounts the LLM Proxy SDK contract behind application authentication.
package llmproxyapp

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/tyemirov/llm-proxy/internal/clientretry"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
)

const idempotencyHeader = llmproxycontract.HeaderIdempotencyKey

// Caller is implemented by a backend llmproxyclient.Client.
type Caller interface {
	Call(context.Context, llmproxysdk.Operation, llmproxysdk.Request) (llmproxysdk.Response, error)
}

// Scope contains the server-resolved application identity and gateway client.
type Scope struct {
	Application string
	Principal   string
	Tenant      string
	Client      Caller
}

// Reference identifies a resource addressed by an application SDK operation.
type Reference struct{ Kind, ID string }

// Config binds the SDK operations to the application's authentication and authorization.
type Config struct {
	Store          *Store
	Operations     []llmproxysdk.Operation
	MaxBodyBytes   int64
	Authenticate   func(context.Context, string) (Scope, error)
	Authorize      func(context.Context, Scope, llmproxysdk.Operation, llmproxysdk.Request) error
	SharedResource func(context.Context, Scope, Reference) bool
}

// NewAdapter mounts only the selected operations at the generated application prefix.
func NewAdapter(config Config) (http.Handler, error) {
	if config.Store == nil || config.MaxBodyBytes <= 0 || config.Authenticate == nil || config.Authorize == nil || len(config.Operations) == 0 {
		return nil, errors.New("SDK application adapter requires store, operation allowlist, body limit, authentication and authorization")
	}
	prefix, err := llmproxysdk.ApplicationPrefix()
	if err != nil {
		return nil, err
	}
	bindings, err := llmproxysdk.Operations()
	if err != nil {
		return nil, err
	}
	router := http.NewServeMux()
	registered := make(map[llmproxysdk.Operation]struct{}, len(config.Operations))
	for _, operation := range config.Operations {
		binding, found := bindings[operation]
		_, duplicate := registered[operation]
		if !found || duplicate {
			return nil, fmt.Errorf("invalid SDK application operation %q", operation)
		}
		registered[operation] = struct{}{}
		router.HandleFunc(binding.Method+" "+prefix+binding.Path, func(w http.ResponseWriter, r *http.Request) {
			serveOperation(config, prefix, operation, binding, w, r)
		})
	}
	return router, nil
}

func serveOperation(config Config, prefix string, operation llmproxysdk.Operation, binding llmproxysdk.Binding, w http.ResponseWriter, r *http.Request) {
	if r.Method != binding.Method {
		w.Header().Set("Allow", binding.Method)
		writeFailure(w, r.Method, http.StatusMethodNotAllowed, "application_operation_denied")
		return
	}
	ctx := r.Context()
	credentials := r.Header.Values("Authorization")
	if len(credentials) != 1 {
		writeFailure(w, r.Method, http.StatusUnauthorized, "application_authentication_required")
		return
	}
	scheme, token, valid := strings.Cut(credentials[0], " ")
	if !valid || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsAny(token, " \t") {
		writeFailure(w, r.Method, http.StatusUnauthorized, "application_authentication_required")
		return
	}
	scope, err := config.Authenticate(ctx, token)
	if err != nil || scope.Application == "" || scope.Principal == "" || scope.Tenant == "" || scope.Client == nil {
		writeFailure(w, r.Method, http.StatusUnauthorized, "application_authentication_required")
		return
	}
	scopeID := scopedKey(scope.Application, scope.Tenant, scope.Principal)
	query, queryErr := url.ParseQuery(r.URL.RawQuery)
	if queryErr != nil || query.Has("key") {
		writeFailure(w, r.Method, http.StatusBadRequest, "invalid_request")
		return
	}
	input, err := readRequest(config.MaxBodyBytes, binding, w, r)
	if err != nil {
		var sizeError *http.MaxBytesError
		if errors.As(err, &sizeError) {
			writeFailure(w, r.Method, http.StatusRequestEntityTooLarge, "invalid_request")
			return
		}
		writeFailure(w, r.Method, http.StatusBadRequest, "invalid_request")
		return
	}
	var decodedBody any
	if operation == llmproxysdk.UploadTenantAsset {
		// Assets are opaque bytes even when their declared type is application/json.
		if len(input.Body) == 0 || len(input.Query) != 0 ||
			len(r.Header.Values("Content-Type")) != 1 || !llmproxycontract.ValidMediaTypeHeader(input.ContentType) {
			writeFailure(w, r.Method, http.StatusBadRequest, "invalid_request")
			return
		}
	} else {
		validateResources := hasResourceInput(operation)
		decodedBody, err = jsonInput(input, config.MaxBodyBytes, validateResources)
		if err != nil || (validateResources && binding.Request.ValidateJSON(decodedBody) != nil) {
			writeFailure(w, r.Method, http.StatusBadRequest, "invalid_request")
			return
		}
	}
	references, err := inputReferences(operation, input, decodedBody)
	if err != nil {
		writeFailure(w, r.Method, http.StatusBadRequest, "invalid_request")
		return
	}
	if err := config.Authorize(ctx, scope, operation, input); err != nil {
		writeFailure(w, r.Method, http.StatusForbidden, "application_operation_denied")
		return
	}
	var quoteMode string
	for _, reference := range references {
		owned, permitted, err := authorizedResource(ctx, config, scope, scopeID, reference)
		if err != nil {
			writeFailure(w, r.Method, http.StatusServiceUnavailable, "application_binding_unavailable")
			return
		}
		if !permitted {
			writeFailure(w, r.Method, http.StatusNotFound, "application_resource_not_found")
			return
		}
		if reference.Kind == "quote" {
			quoteMode = owned.Mode
		}
	}
	reservation, status := bindRequest(ctx, config.Store, scopeID, operation, binding, &input, decodedBody)
	if status != 0 {
		writeFailure(w, r.Method, status, requestBindingError(status))
		return
	}
	exchange, forwarded := reconcileRequest(operation, input, reservation)
	response, err := scope.Client.Call(ctx, exchange, forwarded)
	if exchange == llmproxysdk.GetV2StructuredRequest && operation == llmproxysdk.PostV2Messages &&
		shouldRepeatNativeSubmission(response, input, decodedBody) {
		// The same-key replay delegates the requested representation to the canonical POST.
		exchange = operation
		response, err = scope.Client.Call(ctx, operation, input)
	}
	var completedError *llmproxysdk.HTTPError
	// Record the outcome even when the client disconnected after gateway acceptance.
	saveContext, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if err != nil && !errors.As(err, &completedError) {
		if finishError := config.Store.finish(saveContext, scopeID, reservation.binding.ID, "uncertain", nil); finishError != nil {
			writeFailure(w, r.Method, http.StatusServiceUnavailable, "application_binding_unavailable")
			return
		}
		writeFailure(w, r.Method, http.StatusBadGateway, "application_request_uncertain")
		return
	}
	if exchange != operation && response.Status == http.StatusNotFound {
		writeFailure(w, r.Method, http.StatusBadGateway, "application_request_uncertain")
		return
	}
	resources, err := outputResources(saveContext, scope.Client, config.MaxBodyBytes, exchange, quoteMode, response)
	if err != nil {
		writeFailure(w, r.Method, http.StatusBadGateway, "application_request_uncertain")
		return
	}
	if err := config.Store.finish(saveContext, scopeID, reservation.binding.ID, "responded", resources); err != nil {
		writeFailure(w, r.Method, http.StatusServiceUnavailable, "application_binding_unavailable")
		return
	}
	if response.Status == http.StatusOK {
		switch operation {
		case llmproxysdk.ListTenantMediaVoices:
			if err := restrictVoiceList(saveContext, config, prefix, scope, scopeID, &response); err != nil {
				writeFailure(w, r.Method, http.StatusServiceUnavailable, "application_binding_unavailable")
				return
			}
		case llmproxysdk.GetTenantMediaVoice:
			if response.Body, err = scopeVoicePreview(prefix, response.Body); err != nil {
				writeFailure(w, r.Method, http.StatusBadGateway, "invalid_response")
				return
			}
		}
	}
	forwardResponse(w, binding, response)
}

func authorizedResource(ctx context.Context, config Config, scope Scope, scopeID string, reference Reference) (resourceBinding, bool, error) {
	binding, owned, err := config.Store.resource(ctx, scopeID, reference)
	if owned || err != nil {
		return binding, owned, err
	}
	shareable := reference.Kind == "voice" || reference.Kind == "dictionary" || reference.Kind == "version" || reference.Kind == "avatar"
	return binding, shareable && config.SharedResource != nil && config.SharedResource(ctx, scope, reference), nil
}

func readRequest(maximum int64, binding llmproxysdk.Binding, w http.ResponseWriter, r *http.Request) (llmproxysdk.Request, error) {
	input := llmproxysdk.Request{Path: map[string]string{}, Query: r.URL.Query(), Headers: make(http.Header), ContentType: r.Header.Get("Content-Type")}
	for _, parameter := range binding.PathParameters {
		input.Path[parameter.Name] = r.PathValue(parameter.Name)
	}
	for _, header := range binding.RequestHeaders {
		if values := r.Header.Values(header.Name); len(values) > 0 {
			input.Headers[http.CanonicalHeaderKey(header.Name)] = values
		}
	}
	if r.Body != http.NoBody {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maximum))
		if err != nil {
			return input, err
		}
		input.Body = data
	}
	return input, nil
}

type reservation struct {
	binding requestBinding
	replay  bool
}

func bindRequest(ctx context.Context, store *Store, scope string, operation llmproxysdk.Operation, binding llmproxysdk.Binding, input *llmproxysdk.Request, decodedBody any) (reservation, int) {
	values := input.Headers.Values(idempotencyHeader)
	switch len(values) {
	case 0:
		for _, parameter := range binding.RequestHeaders {
			if strings.EqualFold(parameter.Name, idempotencyHeader) && parameter.Required {
				return reservation{}, http.StatusBadRequest
			}
		}
		if binding.Method == http.MethodGet || binding.Method == http.MethodHead {
			return reservation{}, 0
		}
		attempt := scopedKey(scope, "attempt", rand.Text())
		record, _, err := store.reserve(ctx, attempt, string(operation), "")
		if err != nil {
			return reservation{}, http.StatusServiceUnavailable
		}
		return reservation{binding: record}, 0
	case 1:
		if !validIdempotencyKey(binding, values[0]) {
			return reservation{}, http.StatusBadRequest
		}
	default:
		return reservation{}, http.StatusBadRequest
	}
	gatewayKey := scopedKey(scope, "idempotency", values[0])
	input.Headers.Set(idempotencyHeader, gatewayKey)
	if binding.Method == http.MethodGet {
		exists, err := store.hasRequest(ctx, gatewayKey)
		if err != nil {
			return reservation{}, http.StatusServiceUnavailable
		}
		if !exists {
			return reservation{}, http.StatusNotFound
		}
		return reservation{}, 0
	}
	canonical := *input
	if operation == llmproxysdk.PostV2Messages {
		canonical.Headers = input.Headers.Clone()
		canonical.Headers.Del("Accept")
		canonical.Headers.Del(llmproxycontract.HeaderRequestTimeoutSeconds)
		canonical.Query = maps.Clone(input.Query)
		canonical.Query.Del("format")
	}
	if decodedBody != nil {
		canonical.Body, _ = json.Marshal(decodedBody)
		canonical.ContentType = "application/json"
	}
	intent, _ := json.Marshal(canonical)
	record, created, err := store.reserve(ctx, gatewayKey, string(operation), scopedKey(scope, "intent", string(intent)))
	if err != nil {
		if errors.Is(err, errIntentConflict) {
			return reservation{}, http.StatusConflict
		}
		return reservation{}, http.StatusServiceUnavailable
	}
	return reservation{binding: record, replay: !created}, 0
}

func reconcileRequest(operation llmproxysdk.Operation, input llmproxysdk.Request, attempt reservation) (llmproxysdk.Operation, llmproxysdk.Request) {
	if !attempt.replay {
		return operation, input
	}
	read := llmproxysdk.Request{Headers: http.Header{idempotencyHeader: {attempt.binding.ID}}}
	switch operation {
	case llmproxysdk.PostV2Messages:
		return llmproxysdk.GetV2StructuredRequest, read
	case llmproxysdk.CreateFinancialQuote:
		return llmproxysdk.GetFinancialQuoteByKey, read
	case llmproxysdk.CreateTenantMediaOperation:
		if attempt.binding.ResourceID != "" {
			return llmproxysdk.GetTenantMediaOperation, llmproxysdk.Request{Path: map[string]string{"operation_id": attempt.binding.ResourceID}}
		}
		// Gateway media submission replays an identical key and returns the retained operation.
	}
	return operation, input
}

func shouldRepeatNativeSubmission(result llmproxysdk.Response, input llmproxysdk.Request, decodedBody any) bool {
	if result.Status == http.StatusOK {
		return true
	}
	message, _ := decodedBody.(map[string]any)
	if message["structured_output"] == nil || !clientretry.Parse(result.Headers.Get(clientretry.Header)).At(time.Now()).IsZero() ||
		input.Headers.Get(llmproxycontract.HeaderPrefer) == llmproxycontract.PreferenceRespondAsync {
		return false
	}
	var failure struct {
		Error struct {
			Code, State, Cause string
			ProxyRequestID     string `json:"proxy_request_id"`
		}
	}
	if err := result.DecodeJSON(&failure); err != nil {
		return false
	}
	reported := failure.Error
	return reported.Code == llmproxycontract.ErrorCodeStructuredRequestFailed &&
		reported.State == "failed" && reported.ProxyRequestID != "" &&
		result.Headers.Get(llmproxycontract.HeaderRetryAllowed) == llmproxycontract.RetrySameIntent &&
		llmproxycontract.RetryableStructuredFailure(result.Status, reported.Cause)
}

func validIdempotencyKey(binding llmproxysdk.Binding, key string) bool {
	for _, parameter := range binding.RequestHeaders {
		if strings.EqualFold(parameter.Name, idempotencyHeader) {
			valid, err := regexp.MatchString(parameter.Schema.Pattern, key)
			return err == nil && key != "" && valid
		}
	}
	return false
}

func requestBindingError(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "invalid_idempotency_key"
	case http.StatusConflict:
		return "application_request_conflict"
	case http.StatusNotFound:
		return "application_request_not_found"
	default:
		return "application_binding_unavailable"
	}
}

func forwardResponse(w http.ResponseWriter, binding llmproxysdk.Binding, response llmproxysdk.Response) {
	if response.Status < http.StatusOK || response.Status > 599 {
		writeFailure(w, binding.Method, http.StatusBadGateway, "application_request_uncertain")
		return
	}
	declared, _ := binding.ResponseFor(response.Status)
	fields := map[string]struct{}{"Content-Type": {}, "Retry-After": {}}
	for _, field := range declared.Headers {
		fields[http.CanonicalHeaderKey(field)] = struct{}{}
	}
	for field := range fields {
		for _, value := range response.Headers.Values(field) {
			w.Header().Add(field, value)
		}
	}
	w.WriteHeader(response.Status)
	_, _ = w.Write(response.Body)
}

func writeFailure(w http.ResponseWriter, method string, status int, code string) {
	requestID := rand.Text()
	message := http.StatusText(status)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set(llmproxycontract.HeaderRequestID, requestID)
	if method == http.MethodHead {
		w.Header().Set(llmproxycontract.HeaderApplicationErrorCode, code)
		w.Header().Set(llmproxycontract.HeaderApplicationErrorMessage, message)
		w.WriteHeader(status)
		return
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(llmproxysdk.ApplicationErrorEnvelope{Error: llmproxysdk.ApplicationError{
		Source: "application", Code: code, Message: message, RequestID: requestID,
	}})
}

func jsonInput(input llmproxysdk.Request, limit int64, uniqueMembers bool) (any, error) {
	mediaType, _, _ := mime.ParseMediaType(input.ContentType)
	if mediaType != "application/json" || len(input.Body) == 0 {
		return nil, nil
	}
	var reader io.Reader = bytes.NewReader(input.Body)
	switch strings.ToLower(strings.TrimSpace(input.Headers.Get("Content-Encoding"))) {
	case "", "identity":
	case "gzip", "x-gzip":
		compressed, err := gzip.NewReader(reader)
		if err != nil {
			return nil, err
		}
		defer compressed.Close()
		reader = compressed
	case "zstd":
		compressed, err := zstd.NewReader(reader, zstd.WithDecoderMaxMemory(uint64(max(limit, 1<<20))))
		if err != nil {
			return nil, err
		}
		defer compressed.Close()
		reader = compressed
	default:
		return nil, errors.New("unsupported JSON body encoding")
	}
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("invalid or oversized JSON body")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var object any
	if uniqueMembers {
		object, err = decodeUniqueJSON(decoder, 0)
	} else {
		err = decoder.Decode(&object)
	}
	if err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing JSON value")
	}
	return object, nil
}

// Decode canonical resource-bearing JSON without discarding duplicate members.
func decodeUniqueJSON(decoder *json.Decoder, depth int) (any, error) {
	const maximumJSONNesting = 10_000
	if depth > maximumJSONNesting {
		return nil, errors.New("JSON body exceeds the nesting limit")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		members := make(map[string]any)
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			name := key.(string)
			if _, found := members[name]; found {
				return nil, errors.New("duplicate JSON member")
			}
			value, err := decodeUniqueJSON(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			members[name] = value
		}
		_, err := decoder.Token()
		return members, err
	case json.Delim('['):
		items := []any{}
		for decoder.More() {
			value, err := decodeUniqueJSON(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			items = append(items, value)
		}
		_, err := decoder.Token()
		return items, err
	default:
		return token, nil
	}
}
