package proxy_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/internal/testhttp"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

const structuredDecisionSchema = `{"type":"object","additionalProperties":false,"required":["decision"],"properties":{"decision":{"type":"string","enum":["pass","return"]}}}`

func TestStructuredRequestSingleGeneration(t *testing.T) {
	for _, tc := range []struct {
		name, provider, model string
		firstResponse         func(http.ResponseWriter)
		wantStatus            int
		wantState, wantRetry  string
	}{
		{"lost submission response", proxy.ProviderNameAnthropic, "claude-sonnet-5", func(w http.ResponseWriter) {
			panic(http.ErrAbortHandler)
		}, 409, "uncertain", ""},
		{"truncated success", proxy.ProviderNameOpenAI, "gpt-6-sol", func(w http.ResponseWriter) {
			w.Header().Set("Content-Length", "128")
			_, _ = io.WriteString(w, `{"id":"accepted"`)
		}, 409, "uncertain", ""},
		{"internal failure", proxy.ProviderNameOpenAI, "gpt-6-sol", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusInternalServerError)
		}, 409, "uncertain", ""},
		{"bad gateway", proxy.ProviderNameAnthropic, "claude-sonnet-5", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusBadGateway)
		}, 409, "uncertain", ""},
		{"gateway timeout", proxy.ProviderNameAnthropic, "claude-sonnet-5", func(w http.ResponseWriter) {
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusGatewayTimeout)
		}, 409, "uncertain", ""},
		{"direct rejection", proxy.ProviderNameOpenAI, "gpt-6-sol", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}, 503, "failed", llmproxycontract.RetrySameIntent},
		{"missing final output", proxy.ProviderNameOpenAI, "gpt-6-sol", func(w http.ResponseWriter) {
			_, _ = io.WriteString(w, `{"id":"completed","status":"completed","output":[]}`)
		}, 502, "failed", ""},
		{"reasoning only", proxy.ProviderNameOpenAI, "gpt-6-luna", func(w http.ResponseWriter) {
			_, _ = io.WriteString(w, `{"id":"completed","status":"completed","output":[{"type":"reasoning"}]}`)
		}, 502, "failed", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if _, err := io.Copy(io.Discard, r.Body); err != nil || r.Method != http.MethodPost {
					t.Errorf("provider request method=%s error=%v", r.Method, err)
				}
				switch calls.Add(1) {
				case 1:
					tc.firstResponse(w)
				case 2:
					w.WriteHeader(http.StatusServiceUnavailable)
				default:
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			t.Cleanup(upstream.Close)
			endpoints := proxy.NewEndpoints()
			endpoints.SetResponsesURL(upstream.URL)
			endpoints.SetProviderBaseURL(proxy.ProviderNameAnthropic, upstream.URL)
			tenant := proxy.StandardManagedTenantTestConfiguration(TestSecret)
			tenant.Defaults.Provider, tenant.Defaults.Model = tc.provider, tc.model
			cfg := proxy.Configuration{Endpoints: endpoints, AssetStorePath: t.TempDir(), AssetRetentionSeconds: 3600, RequestTimeoutSeconds: TestTimeout}
			router, err := buildRouterWithManagedTenant(t, cfg, coverageLogger(), tenant)
			if err != nil {
				t.Fatal(err)
			}
			const key = "review:single-generation"
			body := structuredV2Body("review", false, tc.model)
			first := performStructuredRequest(t, router, body, key)
			if first.Code != http.StatusBadGateway {
				t.Fatalf("submission status=%d body=%s", first.Code, first.Body.String())
			}
			// A new router must reach the same decision from durable evidence.
			router, err = buildRouterWithManagedTenant(t, cfg, coverageLogger(), tenant)
			if err != nil {
				t.Fatal(err)
			}
			statusRequest := testhttp.BearerRequest(http.MethodGet, "/v2/requests", nil, TestSecret)
			statusRequest.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
			status := httptest.NewRecorder()
			router.ServeHTTP(status, statusRequest)
			if status.Code != tc.wantStatus || status.Header().Get(llmproxycontract.HeaderStructuredRequestState) != tc.wantState ||
				status.Header().Get(llmproxycontract.HeaderRetryAllowed) != tc.wantRetry || calls.Load() != 1 {
				t.Fatalf("reconciliation status=%d retry=%q calls=%d body=%s", status.Code, status.Header().Get(llmproxycontract.HeaderRetryAllowed), calls.Load(), status.Body.String())
			}
			if tc.wantState == "uncertain" {
				replay := performStructuredRequest(t, router, body, key)
				if replay.Code != http.StatusConflict || !strings.Contains(replay.Body.String(), llmproxycontract.ErrorCodeStructuredRequestOutcomeUnknown) || calls.Load() != 1 {
					t.Fatalf("replay status=%d calls=%d body=%s", replay.Code, calls.Load(), replay.Body.String())
				}
			}
		})
	}
}

func TestStructuredRequestAsyncOutlivesAdmission(t *testing.T) {
	var providerCalls atomic.Int64
	finish := make(chan struct{})
	var finishOnce sync.Once
	finishProvider := func() { finishOnce.Do(func() { close(finish) }) }
	defer finishProvider()
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		providerCalls.Add(1)
		select {
		case <-finish:
			_, _ = writer.Write([]byte(`{"id":"structured","status":"completed","output_text":"{\"decision\":\"pass\"}"}`))
		case <-request.Context().Done():
		}
	}))
	t.Cleanup(upstream.Close)
	endpoints := proxy.NewEndpoints()
	endpoints.SetResponsesURL(upstream.URL)
	tenant := proxy.StandardManagedTenantTestConfiguration(TestSecret)
	tenant.Defaults.Model = "gpt-6-sol"
	router, err := buildRouterWithManagedTenant(t, proxy.Configuration{
		UpstreamCapacity: testfixtures.UpstreamCapacity(1, 2), RequestTimeoutSeconds: 1,
		Endpoints: endpoints, AssetStorePath: t.TempDir(), AssetRetentionSeconds: 3600,
	}, coverageLogger(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	const key = "review:await-original"
	submit := func() *httptest.ResponseRecorder {
		request := testhttp.BearerRequest(http.MethodPost, "/v2", strings.NewReader(structuredV2Body("review", false, "gpt-6-sol")), TestSecret)
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set(llmproxycontract.HeaderPrefer, llmproxycontract.PreferenceRespondAsync)
		request.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	read := func() *httptest.ResponseRecorder {
		request := testhttp.BearerRequest(http.MethodGet, "/v2/requests", nil, TestSecret)
		request.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	response := submit()
	if response.Code != http.StatusAccepted || response.Header().Get(llmproxycontract.HeaderPreferenceApplied) != llmproxycontract.PreferenceRespondAsync {
		t.Fatalf("asynchronous admission status=%d body=%s", response.Code, response.Body.String())
	}
	time.Sleep(1100 * time.Millisecond)
	if pending := read(); pending.Code != http.StatusAccepted {
		t.Fatalf("request did not remain active past the admission deadline: status=%d body=%s", pending.Code, pending.Body.String())
	}
	if replay := submit(); replay.Code != http.StatusAccepted {
		t.Fatalf("active replay status=%d body=%s", replay.Code, replay.Body.String())
	}
	finishProvider()
	deadline := time.Now().Add(2 * time.Second)
	for response = read(); response.Code == http.StatusAccepted && time.Now().Before(deadline); response = read() {
		time.Sleep(10 * time.Millisecond)
	}
	if response.Code != http.StatusOK || !jsonBodiesEqual(response.Body.Bytes(), []byte(`{"decision":"pass"}`)) || providerCalls.Load() != 1 {
		t.Fatalf("completion status=%d body=%s provider calls=%d", response.Code, response.Body.String(), providerCalls.Load())
	}
}

func TestStructuredRequestConvergesAcrossSubmitReplayAndReconciliation(testingInstance *testing.T) {
	var providerCalls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, httpRequest *http.Request) {
		providerCalls.Add(1)
		body, readError := io.ReadAll(httpRequest.Body)
		if readError != nil {
			testingInstance.Fatal(readError)
		}
		var payload map[string]any
		if decodeError := json.Unmarshal(body, &payload); decodeError != nil {
			testingInstance.Fatalf("provider payload=%s error=%v", body, decodeError)
		}
		text, textOK := payload["text"].(map[string]any)
		format, formatOK := text["format"].(map[string]any)
		if !textOK || !formatOK || format["type"] != "json_schema" || format["strict"] != true || format["schema"] == nil {
			testingInstance.Fatalf("provider payload lacks enforced schema: %s", body)
		}
		responseWriter.Header().Set("Content-Type", "application/json")
		_, _ = responseWriter.Write([]byte(`{"id":"structured","status":"completed","output_text":"{\"decision\":\"pass\"}"}`))
	}))
	testingInstance.Cleanup(upstream.Close)
	endpoints := proxy.NewEndpoints()
	endpoints.SetResponsesURL(upstream.URL)
	endpoints.SetProviderBaseURL(proxy.ProviderNameDeepSeek, upstream.URL)
	tenantConfiguration := proxy.StandardManagedTenantTestConfiguration(TestSecret)
	tenantConfiguration.ID = "structured"
	tenantConfiguration.Defaults.Model = "gpt-6-sol"
	router, buildError := buildRouterWithManagedTenant(testingInstance, proxy.Configuration{
		UpstreamCapacity: testfixtures.UpstreamCapacity(1, 2), RequestTimeoutSeconds: TestTimeout,
		Endpoints: endpoints, AssetStorePath: testingInstance.TempDir(), AssetRetentionSeconds: 3600,
	}, coverageLogger(), tenantConfiguration)
	if buildError != nil {
		testingInstance.Fatalf(messageBuildRouterError, buildError)
	}
	body := structuredV2Body("review", false, "gpt-6-sol")

	first := performStructuredRequest(testingInstance, router, body, "review:one")
	if first.Code != http.StatusOK || first.Body.String() != `{"decision":"pass"}` || first.Header().Get(llmproxycontract.HeaderStructuredRequestState) != "succeeded" {
		testingInstance.Fatalf("first status=%d body=%s headers=%v", first.Code, first.Body.String(), first.Header())
	}
	second := performStructuredRequest(testingInstance, router, body, "review:one")
	if second.Code != http.StatusOK || !jsonBodiesEqual(second.Body.Bytes(), []byte(`{"decision":"pass"}`)) || providerCalls.Load() != 1 {
		testingInstance.Fatalf("replay status=%d body=%s provider_calls=%d", second.Code, second.Body.String(), providerCalls.Load())
	}

	statusRequest := testhttp.BearerRequest(http.MethodGet, "/v2/requests", nil, TestSecret)
	statusRequest.Header.Set(llmproxycontract.HeaderIdempotencyKey, "review:one")
	status := httptest.NewRecorder()
	router.ServeHTTP(status, statusRequest)
	if status.Code != http.StatusOK || !jsonBodiesEqual(status.Body.Bytes(), []byte(`{"decision":"pass"}`)) || providerCalls.Load() != 1 {
		testingInstance.Fatalf("status=%d body=%s provider_calls=%d", status.Code, status.Body.String(), providerCalls.Load())
	}

	conflict := performStructuredRequest(testingInstance, router, structuredV2Body("different", false, "gpt-6-sol"), "review:one")
	if conflict.Code != http.StatusConflict || !strings.Contains(conflict.Body.String(), "structured_request_intent_conflict") || providerCalls.Load() != 1 {
		testingInstance.Fatalf("conflict status=%d body=%s provider_calls=%d", conflict.Code, conflict.Body.String(), providerCalls.Load())
	}
}

func TestStructuredRequestRejectsInvalidContractsBeforeProviderDispatch(testingInstance *testing.T) {
	var providerCalls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, _ *http.Request) {
		providerCalls.Add(1)
		responseWriter.WriteHeader(http.StatusInternalServerError)
	}))
	testingInstance.Cleanup(upstream.Close)
	endpoints := proxy.NewEndpoints()
	endpoints.SetResponsesURL(upstream.URL)
	tenantConfiguration := proxy.StandardManagedTenantTestConfiguration(TestSecret)
	tenantConfiguration.ID = "structured-invalid"
	tenantConfiguration.Defaults.Provider = proxy.ProviderNameDeepSeek
	tenantConfiguration.Defaults.Model = proxy.ModelNameDeepSeekFlash
	router, buildError := buildRouterWithManagedTenant(testingInstance, proxy.Configuration{
		UpstreamCapacity: testfixtures.UpstreamCapacity(1, 2), RequestTimeoutSeconds: TestTimeout, Endpoints: endpoints,
		AssetStorePath: testingInstance.TempDir(), AssetRetentionSeconds: 3600,
	}, coverageLogger(), tenantConfiguration)
	if buildError != nil {
		testingInstance.Fatalf(messageBuildRouterError, buildError)
	}

	testCases := []struct {
		name     string
		body     string
		key      string
		want     string
		provider string
	}{
		{name: "invalid schema", body: `{"messages":[{"role":"user","content":"review"}],"structured_output":{"schema":{"type":"missing"}}}`, key: "review:invalid", want: "invalid structured_output"},
		{name: "missing key", body: structuredV2Body("review", false, "deepseek-flash"), want: "invalid Idempotency-Key"},
		{name: "key without schema", body: `{"messages":[{"role":"user","content":"review"}]}`, key: "review:extra", want: "invalid Idempotency-Key"},
		{name: "web search", body: structuredV2Body("review", true, "gpt-6-sol"), key: "review:web", want: "structured_output does not support web_search", provider: proxy.ProviderNameOpenAI},
		{name: "OpenAI open object", body: `{"messages":[{"role":"user","content":"review"}],"model":"gpt-6-sol","structured_output":{"schema":{"type":"object","properties":{"decision":{"type":"string"}},"required":["decision"]}}}`, key: "review:open-object", want: "structured_output is unsupported", provider: proxy.ProviderNameOpenAI},
		{name: "OpenAI optional property", body: `{"messages":[{"role":"user","content":"review"}],"model":"gpt-6-sol","structured_output":{"schema":{"type":"object","additionalProperties":false,"properties":{"decision":{"type":"string"}}}}}`, key: "review:optional", want: "structured_output is unsupported", provider: proxy.ProviderNameOpenAI},
		{name: "unsupported wire", body: structuredV2Body("review", false, "deepseek-flash"), key: "review:chat", want: "structured_output is unsupported"},
	}
	for _, testCase := range testCases {
		testingInstance.Run(testCase.name, func(subtest *testing.T) {
			response := performStructuredRequestForProvider(subtest, router, testCase.body, testCase.key, testCase.provider)
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), testCase.want) {
				subtest.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
	if providerCalls.Load() != 0 {
		testingInstance.Fatalf("provider calls=%d", providerCalls.Load())
	}
}

func TestStructuredRequestPersistsProviderSchemaFailure(testingInstance *testing.T) {
	var providerCalls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, _ *http.Request) {
		providerCalls.Add(1)
		responseWriter.Header().Set("Content-Type", "application/json")
		_, _ = responseWriter.Write([]byte(`{"id":"structured-invalid","status":"completed","output_text":"{\"decision\":\"unknown\"}"}`))
	}))
	testingInstance.Cleanup(upstream.Close)
	endpoints := proxy.NewEndpoints()
	endpoints.SetResponsesURL(upstream.URL)
	tenantConfiguration := proxy.StandardManagedTenantTestConfiguration(TestSecret)
	tenantConfiguration.ID = "structured-failure"
	tenantConfiguration.Defaults.Model = "gpt-6-sol"
	router, buildError := buildRouterWithManagedTenant(testingInstance, proxy.Configuration{
		UpstreamCapacity: testfixtures.UpstreamCapacity(1, 2), RequestTimeoutSeconds: TestTimeout,
		Endpoints: endpoints, AssetStorePath: testingInstance.TempDir(), AssetRetentionSeconds: 3600,
	}, coverageLogger(), tenantConfiguration)
	if buildError != nil {
		testingInstance.Fatalf(messageBuildRouterError, buildError)
	}
	body := structuredV2Body("review", false, "gpt-6-sol")
	first := performStructuredRequest(testingInstance, router, body, "review:failure")
	if first.Code != http.StatusBadGateway || providerCalls.Load() != 1 {
		testingInstance.Fatalf("first status=%d body=%s calls=%d", first.Code, first.Body.String(), providerCalls.Load())
	}
	statusRequest := testhttp.BearerRequest(http.MethodGet, "/v2/requests", nil, TestSecret)
	statusRequest.Header.Set(llmproxycontract.HeaderIdempotencyKey, "review:failure")
	status := httptest.NewRecorder()
	router.ServeHTTP(status, statusRequest)
	if status.Code != http.StatusBadGateway || !strings.Contains(status.Body.String(), "structured_request_failed") || providerCalls.Load() != 1 {
		testingInstance.Fatalf("reconciliation status=%d body=%s calls=%d", status.Code, status.Body.String(), providerCalls.Load())
	}
	second := performStructuredRequest(testingInstance, router, body, "review:failure")
	if second.Code != http.StatusBadGateway || providerCalls.Load() != 2 {
		testingInstance.Fatalf("retry status=%d body=%s calls=%d", second.Code, second.Body.String(), providerCalls.Load())
	}
}

func TestBuildRouterRejectsUnsafeStructuredRequestStore(testingInstance *testing.T) {
	assetRoot := testingInstance.TempDir()
	if writeError := os.WriteFile(filepath.Join(assetRoot, "structured-requests"), []byte("unsafe"), 0o600); writeError != nil {
		testingInstance.Fatal(writeError)
	}
	tenantConfiguration := proxy.StandardManagedTenantTestConfiguration(TestSecret)
	tenantConfiguration.ID = "unsafe-structured-store"
	_, buildError := buildRouterWithManagedTenant(testingInstance, proxy.Configuration{
		UpstreamCapacity: testfixtures.UpstreamCapacity(1, 1), RequestTimeoutSeconds: TestTimeout, AssetStorePath: assetRoot,
	}, coverageLogger(), tenantConfiguration)
	if buildError == nil {
		testingInstance.Fatal("unsafe structured request store must fail router construction")
	}
}

func structuredV2Body(content string, webSearch bool, model string) string {
	payload := map[string]any{
		"messages": []map[string]string{{"role": "user", "content": content}},
		"model":    model, "web_search": webSearch,
		"structured_output": map[string]any{"schema": json.RawMessage(structuredDecisionSchema)},
	}
	encoded, _ := json.Marshal(payload)
	return string(encoded)
}

func performStructuredRequest(testingInstance testing.TB, router http.Handler, body string, idempotencyKey string) *httptest.ResponseRecorder {
	return performStructuredRequestForProvider(testingInstance, router, body, idempotencyKey, "")
}

func performStructuredRequestForProvider(testingInstance testing.TB, router http.Handler, body string, idempotencyKey string, provider string) *httptest.ResponseRecorder {
	testingInstance.Helper()
	requestPath := "/v2"
	if provider != "" {
		requestPath += "?provider=" + provider
	}
	request := testhttp.BearerRequest(http.MethodPost, requestPath, bytes.NewBufferString(body), TestSecret)
	request.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		request.Header.Set(llmproxycontract.HeaderIdempotencyKey, idempotencyKey)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func jsonBodiesEqual(first []byte, second []byte) bool {
	var firstValue any
	var secondValue any
	return json.Unmarshal(first, &firstValue) == nil && json.Unmarshal(second, &secondValue) == nil && reflect.DeepEqual(firstValue, secondValue)
}
