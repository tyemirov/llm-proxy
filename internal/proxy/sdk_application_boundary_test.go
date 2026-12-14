package proxy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyapp"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type sdkBoundaryHTTPDoer func(*http.Request) (*http.Response, error)

func (do sdkBoundaryHTTPDoer) Do(request *http.Request) (*http.Response, error) { return do(request) }

func TestSDKApplicationBoundaryRealGatewayParityAndRecovery(t *testing.T) {
	const tenantCredential = "sdk-real-gateway-tenant"
	const aliceCredential = "sdk-real-application-alice"
	const bobCredential = "sdk-real-application-bob"
	const fixtureText = "SDK gateway boundary result"
	var dispatches atomic.Int32
	var rejectNext atomic.Int32
	var cooldown atomic.Bool
	var omitUsage atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dispatches.Add(1)
		anthropic := r.Header.Get("X-Api-Key") == "sk-ant"
		if r.Method != http.MethodPost || (!anthropic && r.Header.Get("Authorization") != "Bearer sk-test") {
			t.Error("provider received an unexpected method or credential")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		for _, privateValue := range []string{tenantCredential, aliceCredential, bobCredential} {
			if bytes.Contains(body, []byte(privateValue)) || strings.Contains(r.URL.String(), privateValue) {
				t.Error("application or tenant credential reached the provider request")
			}
		}
		if status := rejectNext.Swap(0); status != 0 {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "0")
			if cooldown.Load() {
				w.Header().Set("Retry-After", "120")
			}
			w.WriteHeader(int(status))
			_, _ = io.WriteString(w, `{"error":{"message":"controlled upstream failure"}}`)
			return
		}
		result := fixtureText
		if bytes.Contains(body, []byte("json_schema")) {
			result = `{"decision":"pass"}`
		}
		w.Header().Set("Content-Type", "application/json")
		if anthropic {
			if err := json.NewEncoder(w).Encode(map[string]any{
				"id": "sdk-private-provider-result", "stop_reason": "end_turn",
				"content": []map[string]string{{"type": "text", "text": result}},
				"usage":   map[string]int{"input_tokens": 2, "output_tokens": 3},
			}); err != nil {
				t.Error(err)
			}
			return
		}
		payload := map[string]any{
			"id": "sdk-private-provider-result", "status": "completed", "output_text": result,
		}
		if !omitUsage.Load() {
			payload["usage"] = map[string]int{"input_tokens": 2, "output_tokens": 3, "total_tokens": 5}
		}
		if err := json.NewEncoder(w).Encode(payload); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(provider.Close)
	endpoints := proxy.NewEndpoints()
	endpoints.SetResponsesURL(provider.URL)
	endpoints.SetProviderBaseURL(proxy.ProviderNameAnthropic, provider.URL)
	tenant := proxy.StandardManagedTenantTestConfiguration(tenantCredential)
	router, err := buildRouterWithManagedTenant(t, proxy.Configuration{
		Endpoints: endpoints, AssetStorePath: t.TempDir(), AssetRetentionSeconds: 3600,
		RequestTimeoutSeconds: 10,
	}, zap.NewNop().Sugar(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	var gatewayRequests atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gatewayRequests.Add(1)
		switch {
		case strings.HasPrefix(r.URL.Path, "/v2"):
			if r.URL.Query().Has("key") || r.Header.Get("Authorization") != "Bearer "+tenantCredential {
				t.Error("native gateway boundary did not use tenant bearer authentication")
			}
		case strings.HasPrefix(r.URL.Path, "/model/v1/"):
			if r.Header.Get("Authorization") != "Bearer "+tenantCredential || r.URL.Query().Has("key") {
				t.Error("asset gateway boundary did not use tenant bearer authentication")
			}
		}
		if strings.Contains(r.URL.String(), aliceCredential) || strings.Contains(r.URL.String(), bobCredential) {
			t.Error("application credential reached the gateway URL")
		}
		router.ServeHTTP(w, r)
	}))
	t.Cleanup(gateway.Close)
	config, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{BaseURL: gateway.URL, Secret: tenantCredential})
	if err != nil {
		t.Fatal(err)
	}
	client, err := llmproxyclient.NewClient(config, gateway.Client())
	if err != nil {
		t.Fatal(err)
	}
	databasePath := filepath.Join(t.TempDir(), "app-bindings.sqlite")
	openApplication := func() *httptest.Server {
		database, err := gorm.Open(sqlite.Open(databasePath), &gorm.Config{Logger: logger.Discard})
		if err != nil {
			t.Fatal(err)
		}
		handle, err := database.DB()
		if err != nil {
			t.Fatal(err)
		}
		store, err := llmproxyapp.NewStore(database)
		if err != nil {
			t.Fatal(err)
		}
		adapter, err := llmproxyapp.NewAdapter(llmproxyapp.Config{
			Store: store, MaxBodyBytes: 4096,
			Operations: []llmproxysdk.Operation{
				llmproxysdk.PostV2Messages, llmproxysdk.GetV2StructuredRequest,
				llmproxysdk.UploadTenantAsset, llmproxysdk.GetTenantAsset, llmproxysdk.DownloadTenantAsset,
			},
			Authenticate: func(_ context.Context, token string) (llmproxyapp.Scope, error) {
				principal := ""
				switch token {
				case aliceCredential:
					principal = "alice"
				case bobCredential:
					principal = "bob"
				default:
					return llmproxyapp.Scope{}, fmt.Errorf("unknown application session")
				}
				return llmproxyapp.Scope{Application: "sdk-boundary", Principal: principal, Tenant: tenant.ID, Client: client}, nil
			},
			Authorize: func(context.Context, llmproxyapp.Scope, llmproxysdk.Operation, llmproxysdk.Request) error { return nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		application := httptest.NewServer(adapter)
		t.Cleanup(func() {
			application.Close()
			if err := handle.Close(); err != nil {
				t.Error(err)
			}
		})
		return application
	}
	application := openApplication()
	perform := func(base, method, path, credential, contentType, key string, body []byte) (int, http.Header, []byte) {
		request, err := http.NewRequest(method, base+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if credential != "" {
			request.Header.Set("Authorization", "Bearer "+credential)
		}
		if contentType != "" {
			request.Header.Set("Content-Type", contentType)
		}
		if key != "" {
			request.Header.Set("Idempotency-Key", key)
		}
		response, err := application.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, response.Header, data
	}
	normalizedJSON := func(body []byte) []byte {
		var normalized bytes.Buffer
		if err := json.Compact(&normalized, body); err != nil {
			t.Fatalf("invalid structured result: %v", err)
		}
		return normalized.Bytes()
	}

	nativeBody := []byte(`{"model":"gpt-6-sol","messages":[{"role":"user","content":"Review this SDK boundary"}]}`)
	direct, err := client.Call(context.Background(), llmproxysdk.PostV2Messages, llmproxysdk.Request{
		Query: url.Values{"format": {"text/plain"}}, ContentType: "application/json", Body: nativeBody,
	})
	if err != nil {
		t.Fatal(err)
	}
	status, headers, appBody := perform(application.URL, "POST", "/api/llm/v2?format=text/plain", aliceCredential, "application/json", "", nativeBody)
	if status != direct.Status || !bytes.Equal(appBody, direct.Body) || string(appBody) != fixtureText ||
		headers.Get("Content-Type") != direct.Headers.Get("Content-Type") {
		t.Fatalf("native SDK parity failed: app status=%d body=%s direct status=%d body=%s", status, appBody, direct.Status, direct.Body)
	}
	completion := direct.Completion()
	if completion == nil || completion.RequestID == "" || completion.Provider != "openai" || completion.Model != "gpt-6-sol" ||
		completion.TotalTokens == nil || *completion.TotalTokens != 5 || headers.Get(llmproxycontract.HeaderCompletionState) != llmproxycontract.CompletionCompleted {
		t.Fatalf("invalid direct or forwarded completion metadata: %+v", completion)
	}
	omitUsage.Store(true)
	defaultCompletion, err := client.Call(context.Background(), llmproxysdk.PostV2Messages, llmproxysdk.Request{
		Query: url.Values{"format": {"text/plain"}}, ContentType: "application/json",
		Body: []byte(`{"messages":[{"role":"user","content":"Use the tenant route"}]}`),
	})
	omitUsage.Store(false)
	resolved := defaultCompletion.Completion()
	if err != nil || resolved == nil || resolved.Provider == "" || resolved.Model == "" || resolved.InputTokens != nil || resolved.TotalTokens != nil {
		t.Fatalf("default route lost measured/unknown distinction: metadata=%+v error=%v", resolved, err)
	}

	assetBytes := []byte{0, 255, 3, 17, 0}
	status, _, uploaded := perform(application.URL, "POST", "/api/llm/model/v1/assets", aliceCredential, "image/png", "", assetBytes)
	if status != http.StatusCreated {
		t.Fatalf("application asset upload status=%d body=%s", status, uploaded)
	}
	var asset struct {
		ID string `json:"asset_id"`
	}
	if err := json.Unmarshal(uploaded, &asset); err != nil || asset.ID == "" {
		t.Fatalf("invalid uploaded asset identity: %v", err)
	}
	directAsset, err := client.Call(context.Background(), llmproxysdk.DownloadTenantAsset, llmproxysdk.Request{
		Path: map[string]string{"asset_id": asset.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	application.Close()
	application = openApplication()
	assetPath := "/api/llm/model/v1/assets/" + asset.ID + "/content"
	status, _, downloaded := perform(application.URL, "GET", assetPath, aliceCredential, "", "", nil)
	if status != http.StatusOK || !bytes.Equal(downloaded, directAsset.Body) || !bytes.Equal(downloaded, assetBytes) {
		t.Fatalf("reopened application asset parity failed: status=%d body=%v", status, downloaded)
	}
	beforeDenied := gatewayRequests.Load()
	for _, denied := range []struct {
		method, path, credential, contentType string
		body                                  []byte
	}{
		{"GET", assetPath, bobCredential, "", nil},
		{"POST", "/api/llm/v2", bobCredential, "application/json", []byte(`{"model":"gpt-6-sol","messages":[{"role":"user","content":"Foreign input","attachments":[{"type":"image","asset_id":"` + asset.ID + `","mime_type":"image/png"}]}]}`)},
	} {
		status, _, _ := perform(application.URL, denied.method, denied.path, denied.credential, denied.contentType, "", denied.body)
		if status != http.StatusNotFound || gatewayRequests.Load() != beforeDenied {
			t.Fatalf("foreign principal reached gateway: status=%d gateway calls=%d", status, gatewayRequests.Load()-beforeDenied)
		}
	}
	status, _, _ = perform(application.URL, "GET", assetPath+"?key=foreign", aliceCredential, "", "", nil)
	if status != http.StatusBadRequest || gatewayRequests.Load() != beforeDenied {
		t.Fatal("application boundary forwarded a caller-supplied tenant credential")
	}

	structuredBody := []byte(`{"model":"gpt-6-sol","messages":[{"role":"user","content":"review"}],"structured_output":{"schema":{"type":"object","additionalProperties":false,"required":["decision"],"properties":{"decision":{"type":"string","enum":["pass"]}}}}}`)
	var dropReply atomic.Bool
	dropReply.Store(true)
	lossClient, err := llmproxyclient.NewClient(config, sdkBoundaryHTTPDoer(func(request *http.Request) (*http.Response, error) {
		response, err := gateway.Client().Do(request)
		if err != nil || request.Method != http.MethodPost || !dropReply.Swap(false) {
			return response, err
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		return nil, errors.New("controlled loss after proxy response")
	}))
	if err != nil {
		t.Fatal(err)
	}
	beforeLoss := dispatches.Load()
	lost, err := llmproxysdk.SubmitAndRecoverNative(t.Context(), lossClient, llmproxysdk.Request{
		Body: structuredBody, ContentType: "application/json", Headers: http.Header{"Idempotency-Key": {"sdk-lost-after-acceptance"}},
	}, llmproxysdk.RecoveryPolicy{MaxReads: 3, Timeout: 5 * time.Second}, false)
	if err != nil || lost.Operation != llmproxysdk.GetV2StructuredRequest || lost.Response.Status != http.StatusOK ||
		lost.Response.Completion() == nil || dispatches.Load() != beforeLoss+1 {
		t.Fatalf("SDK lost-response recovery=%+v dispatches=%d error=%v", lost, dispatches.Load()-beforeLoss, err)
	}
	beforeStructured := dispatches.Load()
	status, structuredHeaders, structured := perform(application.URL, "POST", "/api/llm/v2?format=application/json", aliceCredential, "application/json", "sdk-recoverable-request", structuredBody)
	if status != http.StatusOK || !bytes.Contains(structured, []byte("pass")) || dispatches.Load() != beforeStructured+1 {
		t.Fatalf("structured SDK request status=%d body=%s calls=%d", status, structured, dispatches.Load()-beforeStructured)
	}
	application.Close()
	application = openApplication()
	status, _, recovered := perform(application.URL, "GET", "/api/llm/v2/requests", aliceCredential, "", "sdk-recoverable-request", nil)
	if status != http.StatusOK || !bytes.Contains(recovered, []byte("pass")) || dispatches.Load() != beforeStructured+1 {
		t.Fatalf("structured recovery changed provider execution: status=%d body=%s calls=%d", status, recovered, dispatches.Load()-beforeStructured)
	}
	status, replayHeaders, replayed := perform(application.URL, "POST", "/api/llm/v2?format=application/json", aliceCredential, "application/json", "sdk-recoverable-request", structuredBody)
	if status != http.StatusOK || !bytes.Equal(normalizedJSON(replayed), normalizedJSON(structured)) ||
		replayHeaders.Get("Content-Type") != structuredHeaders.Get("Content-Type") || dispatches.Load() != beforeStructured+1 {
		t.Fatalf("explicit structured replay changed its result representation or dispatch count: status=%d body=%s headers=%v calls=%d",
			status, replayed, replayHeaders, dispatches.Load()-beforeStructured)
	}
	status, _, _ = perform(application.URL, "GET", "/api/llm/v2/requests", bobCredential, "", "sdk-recoverable-request", nil)
	if status != http.StatusNotFound || dispatches.Load() != beforeStructured+1 {
		t.Fatalf("foreign structured recovery status=%d", status)
	}

	beforeRetry := dispatches.Load()
	rejectNext.Store(http.StatusTooManyRequests)
	transientBody := bytes.Replace(structuredBody, []byte("gpt-6-sol"), []byte("claude-sonnet-5"), 1)
	const transientPath = "/api/llm/v2?provider=anthropic&format=application/json"
	status, _, throttled := perform(application.URL, "POST", transientPath, aliceCredential, "application/json", "sdk-transient-retry", transientBody)
	if status != http.StatusTooManyRequests || dispatches.Load() != beforeRetry+1 {
		t.Fatalf("controlled transient result status=%d body=%s calls=%d", status, throttled, dispatches.Load()-beforeRetry)
	}
	status, retryAllowed, _ := perform(application.URL, "GET", "/api/llm/v2/requests", aliceCredential, "", "sdk-transient-retry", nil)
	if status != http.StatusTooManyRequests || retryAllowed.Get(llmproxycontract.HeaderRetryAllowed) != llmproxycontract.RetrySameIntent || dispatches.Load() != beforeRetry+1 {
		t.Fatalf("transient failure did not retain explicit retry authority: status=%d headers=%v", status, retryAllowed)
	}
	status, retriedHeaders, retried := perform(application.URL, "POST", transientPath, aliceCredential, "application/json", "sdk-transient-retry", transientBody)
	if status != http.StatusOK || !bytes.Equal(normalizedJSON(retried), normalizedJSON(structured)) ||
		retriedHeaders.Get("Content-Type") != structuredHeaders.Get("Content-Type") || dispatches.Load() != beforeRetry+2 {
		t.Fatalf("explicit transient retry did not recover one new provider dispatch: status=%d body=%s headers=%v calls=%d",
			status, retried, retriedHeaders, dispatches.Load()-beforeRetry)
	}
	status, _, repeatedRetry := perform(application.URL, "POST", transientPath, aliceCredential, "application/json", "sdk-transient-retry", transientBody)
	if status != http.StatusOK || !bytes.Equal(normalizedJSON(repeatedRetry), normalizedJSON(structured)) || dispatches.Load() != beforeRetry+2 {
		t.Fatalf("recovered request dispatched again: status=%d body=%s calls=%d", status, repeatedRetry, dispatches.Load()-beforeRetry)
	}

	const gatewayKey = "sdk-bad-gateway"
	beforeRetry = dispatches.Load()
	rejectNext.Store(http.StatusBadGateway)
	status, _, _ = perform(application.URL, "POST", transientPath, aliceCredential, "application/json", gatewayKey, transientBody)
	if status != http.StatusBadGateway {
		t.Fatalf("upstream gateway failure returned %d", status)
	}
	status, retryAllowed, observed := perform(application.URL, "GET", "/api/llm/v2/requests", aliceCredential, "", gatewayKey, nil)
	if status != http.StatusConflict || retryAllowed.Get(llmproxycontract.HeaderRetryAllowed) != "" ||
		!bytes.Contains(observed, []byte(llmproxycontract.ErrorCodeStructuredRequestOutcomeUnknown)) || dispatches.Load() != beforeRetry+1 {
		t.Fatalf("gateway failure status=%d body=%s calls=%d", status, observed, dispatches.Load()-beforeRetry)
	}
	status, _, retried = perform(application.URL, "POST", transientPath, aliceCredential, "application/json", gatewayKey, transientBody)
	if status != http.StatusConflict || !bytes.Equal(normalizedJSON(retried), normalizedJSON(observed)) || dispatches.Load() != beforeRetry+1 {
		t.Fatalf("gateway retry status=%d calls=%d", status, dispatches.Load()-beforeRetry)
	}

	cooldown.Store(true)
	retainsCooldown := func(headers http.Header, started time.Time) bool {
		seconds, err := strconv.Atoi(headers.Get("Retry-After"))
		return err == nil && seconds > 0 && seconds <= 120 && seconds >= 120-int(time.Since(started)/time.Second)
	}
	beforeRetry = dispatches.Load()
	rejectNext.Store(http.StatusServiceUnavailable)
	const cooldownKey = "sdk-provider-cooldown"
	started := time.Now()
	status, initialHeaders, _ := perform(application.URL, "POST", transientPath, aliceCredential, "application/json", cooldownKey, transientBody)
	if status != http.StatusBadGateway || initialHeaders.Get("Retry-After") != "120" {
		t.Fatalf("initial cooldown status=%d headers=%v", status, initialHeaders)
	}
	beforeReplay := gatewayRequests.Load()
	status, earlyHeaders, _ := perform(application.URL, "POST", transientPath, aliceCredential, "application/json", cooldownKey, transientBody)
	if status != http.StatusServiceUnavailable || !retainsCooldown(earlyHeaders, started) || dispatches.Load() != beforeRetry+1 || gatewayRequests.Load() != beforeReplay+1 {
		t.Fatalf("early replay status=%d headers=%v provider calls=%d gateway calls=%d", status, earlyHeaders, dispatches.Load()-beforeRetry, gatewayRequests.Load()-beforeReplay)
	}

	for _, test := range []struct {
		key        string
		upstream   int32
		reconciled int
		outcome    llmproxysdk.RecoveryOutcome
	}{
		{"sdk-wait-for-provider", http.StatusServiceUnavailable, http.StatusServiceUnavailable, llmproxysdk.RecoveryDeadline},
		{"sdk-unknown-completion", http.StatusGatewayTimeout, http.StatusConflict, llmproxysdk.RecoveryUncertain},
	} {
		beforeRetry = dispatches.Load()
		rejectNext.Store(test.upstream)
		started = time.Now()
		recovered, err := llmproxysdk.SubmitAndRecoverNative(t.Context(), client, llmproxysdk.Request{
			Body: transientBody, ContentType: "application/json", Query: url.Values{"provider": {proxy.ProviderNameAnthropic}},
			Headers: http.Header{"Idempotency-Key": {test.key}},
		}, llmproxysdk.RecoveryPolicy{MaxReads: 2, Timeout: time.Second}, true)
		var recovery *llmproxysdk.RecoveryError
		if !errors.As(err, &recovery) || recovery.Outcome != test.outcome || recovered.Operation != llmproxysdk.GetV2StructuredRequest ||
			recovered.Response.Status != test.reconciled || dispatches.Load() != beforeRetry+1 ||
			(test.outcome == llmproxysdk.RecoveryDeadline && !retainsCooldown(recovered.Response.Headers, started)) {
			t.Fatalf("%s recovery=%+v dispatches=%d error=%v", test.key, recovered, dispatches.Load()-beforeRetry, err)
		}
	}
}
