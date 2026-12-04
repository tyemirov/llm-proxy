package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const anthropicClientPath = "/v1/messages"

func TestClientProtocolsAnthropicMessages(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+TestAPIKey || r.Header.Get("X-Api-Key") != "" {
			t.Error("client credential reached the provider")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"private-id","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hello client"}]}],"usage":{"input_tokens":10,"output_tokens":3,"total_tokens":13}}`)
	}))
	defer upstream.Close()
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{Endpoints: providerEndpointOverrides(map[string]string{proxy.ProviderNameOpenAI: upstream.URL}, nil)}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()

	response, body := sendAnthropicClientRequest(t, server, http.MethodPost, `{"model":"openai/gpt-6.2-sol","max_tokens":128,"messages":[{"role":"user","content":"hello"}]}`, nil)
	if response.StatusCode != http.StatusOK || response.Header.Get("request-id") == "" {
		t.Fatalf("status=%d request-id=%q body=%s", response.StatusCode, response.Header.Get("request-id"), body)
	}
	var message struct {
		ID         string `json:"id"`
		Type       string `json:"type"`
		Role       string `json:"role"`
		Model      string `json:"model"`
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &message); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(message.ID, "msg_") || strings.Contains(string(body), "private-id") || message.Type != "message" || message.Role != "assistant" || message.Model != "openai/gpt-6.2-sol" || message.StopReason != "end_turn" {
		t.Fatalf("unexpected Messages response: %s", body)
	}
	if len(message.Content) != 1 || message.Content[0].Type != "text" || message.Content[0].Text != "hello client" || message.Usage.InputTokens != 10 || message.Usage.OutputTokens != 3 {
		t.Fatalf("unexpected content or usage: %s", body)
	}
}

func sendAnthropicClientRequest(t *testing.T, server *httptest.Server, method, body string, headers func(http.Header)) (*http.Response, []byte) {
	t.Helper()
	request := newAnthropicClientRequest(t, server, method, body)
	if headers != nil {
		headers(request.Header)
	}
	return executeAnthropicClientRequest(t, server, request)
}

func newAnthropicClientRequest(t *testing.T, server *httptest.Server, method, body string) *http.Request {
	t.Helper()
	request, err := http.NewRequest(method, server.URL+anthropicClientPath, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Api-Key", TestSecret)
	request.Header.Set("Anthropic-Version", "2023-06-01")
	return request
}

func executeAnthropicClientRequest(t *testing.T, server *httptest.Server, request *http.Request) (*http.Response, []byte) {
	t.Helper()
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, data
}

func TestClientProtocolsAnthropicErrors(t *testing.T) {
	const body = `{"model":"openai/gpt-6.2-sol","max_tokens":128,"messages":[{"role":"user","content":"private-caller-text"}]}`
	const upstreamSecret = "private-upstream-body"
	var calls, upstreamStatus atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		expectedKey := TestAPIKey
		if strings.HasSuffix(r.URL.Path, "/chat/completions") {
			expectedKey = "sk-deepseek"
		}
		if r.Header.Get("Authorization") != "Bearer "+expectedKey || r.Header.Get("X-Api-Key") != "" {
			t.Error("unexpected credential crossed the provider boundary")
		}
		status := int(upstreamStatus.Load())
		if status == http.StatusGatewayTimeout {
			_, _ = io.Copy(io.Discard, r.Body)
			<-r.Context().Done()
			return
		}
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "2")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"error":{"message":%q}}`, upstreamSecret)
	}))
	defer upstream.Close()
	core, logs := observer.New(zap.InfoLevel)
	tenant := proxy.StandardManagedTenantTestConfiguration(TestSecret)
	delete(tenant.ProviderKeys, proxy.ProviderNameAnthropic)
	baseURLs := map[string]string{proxy.ProviderNameOpenAI: upstream.URL, proxy.ProviderNameDeepSeek: upstream.URL}
	router, err := buildRouterWithManagedTenant(t, proxy.Configuration{Endpoints: providerEndpointOverrides(baseURLs, nil), LogLevel: proxy.LogLevelInfo}, zap.New(core).Sugar(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()

	for _, scenario := range []struct {
		name, method, payload string
		change                func(*http.Request)
		status                int
		kind                  string
	}{
		{"missing key", "POST", body, func(r *http.Request) { r.Header.Del("X-Api-Key") }, 401, "authentication_error"},
		{"incorrect key", "POST", body, func(r *http.Request) { r.Header.Set("X-Api-Key", "private-incorrect-key") }, 401, "authentication_error"},
		{"repeated key", "POST", body, func(r *http.Request) { r.Header.Add("X-Api-Key", TestSecret) }, 401, "authentication_error"},
		{"combined key", "POST", body, func(r *http.Request) { r.Header.Set("X-Api-Key", "one,two") }, 401, "authentication_error"},
		{"ambiguous auth", "POST", body, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+TestSecret) }, 401, "authentication_error"},
		{"missing version", "POST", body, func(r *http.Request) { r.Header.Del("Anthropic-Version") }, 400, "invalid_request_error"},
		{"wrong version", "POST", body, func(r *http.Request) { r.Header.Set("Anthropic-Version", "2026-10-21") }, 400, "invalid_request_error"},
		{"repeated version", "POST", body, func(r *http.Request) { r.Header.Add("Anthropic-Version", "2023-06-01") }, 400, "invalid_request_error"},
		{"beta header", "POST", body, func(r *http.Request) { r.Header.Set("Anthropic-Beta", "") }, 400, "invalid_request_error"},
		{"query", "POST", body, func(r *http.Request) { r.URL.RawQuery = "key=private-incorrect-key" }, 400, "invalid_request_error"},
		{"method", "GET", "", nil, 405, "invalid_request_error"},
		{"mime", "POST", body, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, 415, "invalid_request_error"},
		{"timeout header", "POST", body, func(r *http.Request) { r.Header.Set(llmproxycontract.HeaderRequestTimeoutSeconds, "0") }, 400, "invalid_request_error"},
		{"malformed JSON", "POST", `{`, nil, 400, "invalid_request_error"},
		{"extra JSON value", "POST", body + ` {}`, nil, 400, "invalid_request_error"},
		{"unknown field", "POST", `{"stream":false,"thinking":{"type":"adaptive"},` + body[1:], nil, 400, "invalid_request_error"},
		{"capitalized model field", "POST", strings.Replace(body, `"model"`, `"MODEL"`, 1), nil, 400, "invalid_request_error"},
		{"capitalized optional field", "POST", `{"STREAM":true,` + body[1:], nil, 400, "invalid_request_error"},
		{"null stream", "POST", `{"stream":null,` + body[1:], nil, 400, "invalid_request_error"},
		{"null undeclared sampler", "POST", `{"temperature":null,` + body[1:], nil, 400, "invalid_request_error"},
		{"null tools", "POST", `{"tools":null,` + body[1:], nil, 400, "invalid_request_error"},
		{"null effort", "POST", `{"output_config":{"effort":null},` + body[1:], nil, 400, "invalid_request_error"},
		{"capitalized nested content field", "POST", strings.Replace(body, `"content"`, `"Content"`, 1), nil, 400, "invalid_request_error"},
		{"output budget outside signed integer range", "POST", strings.Replace(body, `:128`, `:1000000000000000000000`, 1), nil, 400, "invalid_request_error"},
		{"unknown provider", "POST", strings.Replace(body, "openai/", "unknown/", 1), nil, 404, "not_found_error"},
		{"unknown model", "POST", strings.Replace(body, "gpt-6.2-sol", "unknown", 1), nil, 404, "not_found_error"},
		{"unqualified model name", "POST", strings.Replace(body, "openai/gpt-6.2-sol", "gpt-6.2-sol", 1), nil, 400, "invalid_request_error"},
		{"model alias", "POST", strings.Replace(body, "openai/", "OPENAI/", 1), nil, 400, "invalid_request_error"},
		{"missing connection", "POST", strings.Replace(body, "openai/gpt-6.2-sol", "anthropic/claude-sonnet-4-6", 1), nil, 403, "permission_error"},
		{"unqualified sampler", "POST", `{"temperature":0,` + body[1:], nil, 400, "invalid_request_error"},
		{"budget over route max", "POST", strings.Replace(body, `:128`, `:100000000`, 1), nil, 400, "invalid_request_error"},
		{"missing output budget", "POST", strings.Replace(body, `"max_tokens":128,`, "", 1), nil, 400, "invalid_request_error"},
		{"empty content blocks", "POST", strings.Replace(body, `"private-caller-text"`, `[]`, 1), nil, 400, "invalid_request_error"},
		{"role outside Messages", "POST", strings.Replace(body, `"user"`, `"system"`, 1), nil, 400, "invalid_request_error"},
		{"unrecognized block fields", "POST", strings.Replace(body, `"private-caller-text"`, `[{"type":"text","text":"yes","source":{}}]`, 1), nil, 400, "invalid_request_error"},
		{"unknown block", "POST", strings.Replace(body, `"private-caller-text"`, `[{"type":"document"}]`, 1), nil, 400, "invalid_request_error"},
		{"empty image data", "POST", strings.Replace(body, `"private-caller-text"`, `[{"type":"image","source":{"type":"base64","media_type":"image/png","data":""}}]`, 1), nil, 400, "invalid_request_error"},
		{"URL image", "POST", strings.Replace(body, `"private-caller-text"`, `[{"type":"image","source":{"type":"url","url":"https://example.invalid/image"}}]`, 1), nil, 400, "invalid_request_error"},
		{"key on customer credential", "POST", body, func(r *http.Request) { r.Header.Set(llmproxycontract.HeaderIdempotencyKey, "retry") }, 400, "invalid_request_error"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			request := newAnthropicClientRequest(t, server, scenario.method, scenario.payload)
			if scenario.change != nil {
				scenario.change(request)
			}
			response, result := executeAnthropicClientRequest(t, server, request)
			assertAnthropicClientError(t, response, result, scenario.status, scenario.kind)
			if scenario.status == http.StatusMethodNotAllowed {
				if response.Header.Get("Allow") != http.MethodPost {
					t.Fatalf("Allow=%q", response.Header.Get("Allow"))
				}
				requestID := response.Header.Get("Request-Id")
				if response.Header.Get("X-Request-ID") != requestID || response.Header.Get(llmproxycontract.HeaderRequestID) != requestID {
					t.Fatalf("inconsistent method error request IDs: %v", response.Header)
				}
			}
		})
	}
	if count := calls.Load(); count != 0 {
		t.Fatalf("validation sent %d provider requests", count)
	}

	for _, scenario := range []struct {
		upstream, status int
		kind             string
	}{
		{400, 502, "api_error"},
		{504, 504, "timeout_error"},
		{429, 429, "rate_limit_error"},
	} {
		upstreamStatus.Store(int32(scenario.upstream))
		stream := `{"stream":true,` + body[1:]
		if scenario.upstream == http.StatusTooManyRequests {
			stream = strings.Replace(stream, "openai/gpt-6.2-sol", "deepseek/deepseek-flash", 1)
		}
		response, result := sendAnthropicClientRequest(t, server, http.MethodPost, stream, func(h http.Header) {
			h.Set(llmproxycontract.HeaderRequestTimeoutSeconds, "1")
		})
		assertAnthropicClientError(t, response, result, scenario.status, scenario.kind)
		if scenario.upstream == 429 && response.Header.Get("Retry-After") != "2" {
			t.Fatalf("Retry-After=%q", response.Header.Get("Retry-After"))
		}
		if strings.Contains(string(result), upstreamSecret) {
			t.Fatal("raw provider error reached client")
		}
	}
	if logs.Len() == 0 {
		t.Fatal("no request logs to inspect")
	}
	for _, entry := range logs.All() {
		values := fmt.Sprint(entry.ContextMap())
		for _, private := range []string{upstreamSecret, "private-incorrect-key", "private-caller-text", TestAPIKey} {
			if strings.Contains(values, private) || strings.Contains(entry.Message, private) {
				t.Fatal("request log contains private input or provider data")
			}
		}
	}
}

func assertAnthropicClientError(t *testing.T, response *http.Response, body []byte, status int, kind string) {
	t.Helper()
	var envelope struct {
		Type      string `json:"type"`
		RequestID string `json:"request_id"`
		Error     struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("status=%d invalid error response: %s", response.StatusCode, body)
	}
	if response.StatusCode != status || envelope.Type != "error" || envelope.Error.Type != kind || envelope.Error.Message == "" || envelope.RequestID == "" || envelope.RequestID != response.Header.Get("request-id") {
		t.Fatalf("status=%d want=%d request-id=%q body=%s", response.StatusCode, status, response.Header.Get("request-id"), body)
	}
}

func TestClientProtocolsAnthropicTenantCredentialIsolation(t *testing.T) {
	const firstTenantKey = "first-client-key"
	const secondTenantKey = "second-client-key"
	const firstProviderKey = "first-provider-key"
	const secondProviderKey = "second-provider-key"
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("X-Api-Key") != "" {
			t.Error("tenant x-api-key reached upstream")
		}
		var result string
		switch r.Header.Get("Authorization") {
		case "Bearer " + firstProviderKey:
			result = "first connection"
		case "Bearer " + secondProviderKey:
			result = "second connection"
		default:
			t.Error("upstream did not receive its configured provider key")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"status":"completed","output_text":%q}`, result)
	}))
	defer upstream.Close()
	config, err := configurationWithCatalogs(t, proxy.Configuration{Endpoints: providerEndpointOverrides(map[string]string{proxy.ProviderNameOpenAI: upstream.URL}, nil)})
	if err != nil {
		t.Fatal(err)
	}
	router, err := proxy.BuildRouterWithManagedTenantsForTest(t, config, zap.NewNop().Sugar(), []proxy.ManagedTenantTestConfiguration{
		{ID: "first-tenant", Secret: firstTenantKey, ProviderKeys: map[string]string{proxy.ProviderNameOpenAI: firstProviderKey}},
		{ID: "second-tenant", Secret: secondTenantKey, ProviderKeys: map[string]string{proxy.ProviderNameOpenAI: secondProviderKey}},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()
	const payload = `{"model":"openai/gpt-6.2-sol","max_tokens":128,"messages":[{"role":"user","content":"hello"}]}`
	for _, scenario := range []struct{ header, key, want string }{
		{"X-Api-Key", firstTenantKey, "first connection"},
		{"Authorization", "Bearer " + secondTenantKey, "second connection"},
	} {
		response, data := sendAnthropicClientRequest(t, server, http.MethodPost, payload, func(h http.Header) {
			h.Del("X-Api-Key")
			h.Set(scenario.header, scenario.key)
		})
		if response.StatusCode != 200 || !strings.Contains(string(data), scenario.want) || response.Header.Get("Vary") != "X-Api-Key, Authorization" {
			t.Fatalf("status=%d body=%s", response.StatusCode, data)
		}
	}
	response, data := sendAnthropicClientRequest(t, server, http.MethodPost, payload, func(h http.Header) {
		h.Set("X-Api-Key", firstTenantKey)
		h.Set("Authorization", "Bearer "+secondTenantKey)
	})
	assertAnthropicClientError(t, response, data, 401, "authentication_error")
	if calls.Load() != 2 {
		t.Fatal("ambiguous tenant credentials reached the upstream")
	}
}
