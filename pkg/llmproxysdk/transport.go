package llmproxysdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

var (
	// ErrInvalidRequest identifies a rejected SDK request before dispatch.
	ErrInvalidRequest = errors.New("invalid SDK request")
	// ErrTransport identifies an SDK exchange without a complete HTTP response.
	ErrTransport = errors.New("SDK HTTP exchange failed")
)

// Request supplies declared transport fields and the exact serialized request body.
type Request struct {
	Path        map[string]string
	Query       url.Values
	Headers     http.Header
	ContentType string
	Body        []byte
}

// Response retains a completed HTTP exchange, including application-level errors.
type Response struct {
	Status  int
	Headers http.Header
	Body    []byte
}

// Pending reports an accepted request whose work may still be in progress.
func (response Response) Pending() bool {
	return response.Status == http.StatusAccepted
}

// DecodeJSON decodes the result into the caller's typed destination.
// Interface-valued numbers retain their exact JSON representation.
func (response Response) DecodeJSON(destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(response.Body))
	decoder.UseNumber()
	return decoder.Decode(destination)
}

// HTTPError retains the operation, HTTP status, and structured error code.
type HTTPError struct {
	Operation Operation
	Status    int
	Code      string
}

func (failure *HTTPError) Error() string {
	return fmt.Sprintf("SDK operation %s: HTTP %d", failure.Operation, failure.Status)
}

// HTTPDoer performs one HTTP exchange.
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

// Exchange calls the operation declared in the generated application profile.
// The caller supplies the Service's base URL and the backend's API key.
func Exchange(ctx context.Context, transport HTTPDoer, baseURL url.URL, apiKey string, defaultProvider string, operation Operation, input Request) (Response, error) {
	contract, err := loadProfile()
	if err != nil {
		return Response{}, fmt.Errorf("load SDK profile: %w", err)
	}
	binding, found := contract.Operations[operation]
	if !found {
		return Response{}, fmt.Errorf("%w: unknown SDK operation %q", ErrInvalidRequest, operation)
	}
	httpRequest, err := buildRequest(ctx, baseURL, apiKey, defaultProvider, operation, binding, input)
	if err != nil {
		return Response{}, fmt.Errorf("SDK operation %s: %w", operation, err)
	}
	if client, ok := transport.(*http.Client); ok {
		copy := *client
		copy.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		transport = &copy
	}
	if transport == nil {
		return Response{}, fmt.Errorf("SDK operation %s: %w: missing HTTP transport", operation, ErrTransport)
	}
	wireResponse, err := transport.Do(httpRequest)
	if err != nil {
		return Response{}, exchangeError(ctx, operation)
	}
	defer wireResponse.Body.Close()
	response := Response{Status: wireResponse.StatusCode, Headers: wireResponse.Header}
	response.Body, err = io.ReadAll(wireResponse.Body)
	if err != nil {
		response.Body = nil
		return response, exchangeError(ctx, operation)
	}
	if response.Status < http.StatusOK || response.Status >= http.StatusMultipleChoices {
		var envelope struct {
			Error struct{ Code string }
		}
		_ = json.Unmarshal(response.Body, &envelope)
		return response, &HTTPError{Operation: operation, Status: response.Status, Code: envelope.Error.Code}
	}
	return response, nil
}

func exchangeError(ctx context.Context, operation Operation) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("SDK operation %s: %w", operation, err)
	}
	return fmt.Errorf("SDK operation %s: %w", operation, ErrTransport)
}

func buildRequest(ctx context.Context, target url.URL, apiKey string, defaultProvider string, operation Operation, binding Binding, input Request) (*http.Request, error) {
	path := binding.Path
	if len(input.Path) != len(binding.PathParameters) {
		return nil, fmt.Errorf("%w: SDK path parameter count does not match the operation", ErrInvalidRequest)
	}
	for _, parameter := range binding.PathParameters {
		value := input.Path[parameter.Name]
		if value == "" || value == "." || value == ".." || strings.ContainsAny(value, "/\\") {
			return nil, fmt.Errorf("%w: invalid %s path parameter", ErrInvalidRequest, parameter.Name)
		}
		path = strings.ReplaceAll(path, "{"+parameter.Name+"}", value)
	}
	query := make(url.Values, len(input.Query)+2)
	for name, values := range input.Query {
		query[name] = values
	}
	if defaultProvider != "" && !query.Has("provider") && hasParameter(binding.QueryParameters, "provider") {
		query.Set("provider", defaultProvider)
	}
	if err := validateFields(binding.QueryParameters, query, "query"); err != nil {
		return nil, err
	}
	headers := make(http.Header, len(input.Headers)+2)
	for name, values := range input.Headers {
		canonicalName := http.CanonicalHeaderKey(name)
		if _, duplicate := headers[canonicalName]; duplicate {
			return nil, fmt.Errorf("%w: duplicated %s header", ErrInvalidRequest, canonicalName)
		}
		headers[canonicalName] = values
	}
	if err := validateFields(binding.RequestHeaders, headers, "header"); err != nil {
		return nil, err
	}
	if err := validateBody(operation, binding.Request, input); err != nil {
		return nil, err
	}
	switch binding.Authentication {
	case "bearer":
		headers.Set("Authorization", "Bearer "+apiKey)
	}
	if input.ContentType != "" {
		headers.Set("Content-Type", input.ContentType)
	}
	target.Path = strings.TrimRight(target.Path, "/") + path
	target.RawPath = ""
	target.RawQuery = query.Encode()
	target.User = nil
	target.Fragment = ""
	request, err := http.NewRequestWithContext(ctx, binding.Method, target.String(), bytes.NewReader(input.Body))
	if err != nil {
		return nil, fmt.Errorf("%w: construct HTTP request", ErrInvalidRequest)
	}
	request.Header = headers
	// A lost response must reach the recovery policy before any new submission.
	// net/http treats an Idempotency-Key plus a rewindable body as permission to replay.
	request.GetBody = nil
	return request, nil
}

func hasParameter(parameters []Parameter, name string) bool {
	return slices.ContainsFunc(parameters, func(parameter Parameter) bool { return parameter.Name == name })
}

func validateFields(parameters []Parameter, fields map[string][]string, location string) error {
	if location == "header" {
		parameters = slices.Clone(parameters)
		for index := range parameters {
			parameters[index].Name = http.CanonicalHeaderKey(parameters[index].Name)
		}
	}
	for name := range fields {
		if !hasParameter(parameters, name) {
			return fmt.Errorf("%w: undeclared %s field %s", ErrInvalidRequest, location, name)
		}
	}
	for _, parameter := range parameters {
		if parameter.Required && len(fields[parameter.Name]) == 0 {
			return fmt.Errorf("%w: missing %s field %s", ErrInvalidRequest, location, parameter.Name)
		}
	}
	return nil
}

func validateBody(operation Operation, binding *BodyBinding, input Request) error {
	if binding != nil && binding.Required && input.Body == nil {
		return fmt.Errorf("%w: request body is required", ErrInvalidRequest)
	}
	if input.ContentType == "" && input.Body == nil {
		return nil
	}
	if binding == nil || !llmproxycontract.ValidMediaTypeHeader(input.ContentType) {
		return fmt.Errorf("%w: invalid request body content type", ErrInvalidRequest)
	}
	// The API interprets the caller's declaration for the uploaded bytes.
	if operation == UploadTenantAsset {
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(input.ContentType)
	if err != nil || !strings.Contains(mediaType, "/") {
		return fmt.Errorf("%w: invalid request body content type", ErrInvalidRequest)
	}
	if !slices.Contains(binding.ContentTypes, mediaType) {
		return fmt.Errorf("%w: unsupported request body content type", ErrInvalidRequest)
	}
	return nil
}
