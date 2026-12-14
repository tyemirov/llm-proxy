package llmproxyapp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyapp"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testApplicationServer(t *testing.T, gateway http.HandlerFunc, operations ...llmproxysdk.Operation) *httptest.Server {
	t.Helper()
	proxy := httptest.NewServer(gateway)
	t.Cleanup(proxy.Close)
	configuration, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{BaseURL: proxy.URL, Secret: "gateway-test-key"})
	if err != nil {
		t.Fatal(err)
	}
	client, err := llmproxyclient.NewClient(configuration, proxy.Client())
	if err != nil {
		t.Fatal(err)
	}
	database, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "bindings.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	store, err := llmproxyapp.NewStore(database)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := llmproxyapp.NewAdapter(llmproxyapp.Config{
		Store: store, MaxBodyBytes: 1024, Operations: operations,
		Authenticate: func(_ context.Context, token string) (llmproxyapp.Scope, error) {
			if token != "application-test-token" {
				t.Error("incorrect application credential")
			}
			return llmproxyapp.Scope{Application: "test", Principal: "alice", Tenant: "tenant-gateway", Client: client}, nil
		},
		Authorize: func(_ context.Context, _ llmproxyapp.Scope, operation llmproxysdk.Operation, _ llmproxysdk.Request) error {
			if operation == llmproxysdk.GetProviderDiagnosticsHeaders {
				return errors.New("diagnostics disabled by application policy")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	application := httptest.NewServer(adapter)
	t.Cleanup(application.Close)
	return application
}

func TestApplicationAdapterUsesOfficialGatewayClientAcrossHTTP(t *testing.T) {
	application := testApplicationServer(t, func(w http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Path != "/v2/identity" ||
			request.URL.Query().Has("key") || request.Header.Get("Authorization") != "Bearer gateway-test-key" {
			t.Error("gateway request did not use canonical tenant authentication")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Private-Header", "private-test-data")
		_, _ = io.WriteString(w, `{"tenant_id":"tenant-gateway"}`)
	}, llmproxysdk.GetTenantIdentity, llmproxysdk.GetProviderDiagnosticsHeaders)
	request, err := http.NewRequest(http.MethodGet, application.URL+"/api/llm/v2/identity", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer application-test-token")
	response, err := application.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	reply, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || string(reply) != `{"tenant_id":"tenant-gateway"}` ||
		response.Header.Get("X-Private-Header") != "" || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected app response status=%d headers=%v body=%s error=%v", response.StatusCode, response.Header, reply, err)
	}
	head, err := http.NewRequestWithContext(t.Context(), http.MethodHead, application.URL+"/api/llm/model/v1/provider-diagnostics/openai", nil)
	if err != nil {
		t.Fatal(err)
	}
	head.Header.Set("Authorization", "Bearer application-test-token")
	denied, err := application.Client().Do(head)
	if err != nil {
		t.Fatal(err)
	}
	defer denied.Body.Close()
	data, err := io.ReadAll(denied.Body)
	if err != nil || len(data) != 0 || denied.StatusCode != http.StatusForbidden ||
		denied.Header.Get(llmproxycontract.HeaderApplicationErrorCode) != "application_operation_denied" ||
		denied.Header.Get(llmproxycontract.HeaderApplicationErrorMessage) != "Forbidden" ||
		denied.Header.Get(llmproxycontract.HeaderRequestID) == "" {
		t.Fatalf("unexpected application HEAD failure status=%d headers=%v body=%q error=%v", denied.StatusCode, denied.Header, data, err)
	}
}

const testAsset = "ast_1234567890abcdef1234567890abcdef"

func TestApplicationAdapterAssetUploadDisposition(t *testing.T) {
	const rejection = `{"error":{"code":"asset_invalid"}}`
	payload := []byte{0, 255, 3}
	var calls atomic.Int32
	application := testApplicationServer(t, func(w http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		body, err := io.ReadAll(request.Body)
		if err != nil || !bytes.Equal(body, payload) {
			t.Errorf("forwarded asset bytes=%v err=%v", body, err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch request.Header.Get("Content-Type") {
		case "application/json", "Audio/X-Future; profile=MixedCase":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"asset_id":"`+testAsset+`"}`)
		case "audio/wav":
			// Truncate a response after the gateway received the upload.
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, rejection)
		}
	}, llmproxysdk.UploadTenantAsset)
	for _, scenario := range []struct {
		name   string
		query  string
		types  []string
		body   io.Reader
		status int
		code   string
		calls  int32
	}{
		{"empty", "", []string{"audio/wav"}, nil, 400, "invalid_request", 0},
		{"empty chunked", "", []string{"audio/wav"}, io.NopCloser(bytes.NewReader(nil)), 400, "invalid_request", 0},
		{"undeclared query", "?extra=1", []string{"image/png"}, bytes.NewReader(payload), 400, "invalid_request", 0},
		{"no type", "", nil, bytes.NewReader(payload), 400, "invalid_request", 0},
		{"blank type", "", []string{" "}, bytes.NewReader(payload), 400, "invalid_request", 0},
		{"two headers", "", []string{"image/png", "audio/wav"}, bytes.NewReader(payload), 400, "invalid_request", 0},
		{"opaque JSON", "", []string{"application/json"}, bytes.NewReader(payload), 201, "", 1},
		{"unlisted", "", []string{"Audio/X-Future; profile=MixedCase"}, bytes.NewReader(payload), 201, "", 1},
		{"malformed", "", []string{"invalid"}, bytes.NewReader(payload), 400, "asset_invalid", 1},
		{"joined types", "", []string{"audio/wav, audio/mpeg"}, bytes.NewReader(payload), 400, "asset_invalid", 1},
		{"lost response", "", []string{"audio/wav"}, bytes.NewReader(payload), 502, "application_request_uncertain", 1},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			before := calls.Load()
			request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, application.URL+"/api/llm"+llmproxycontract.AssetPath+scenario.query, scenario.body)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", "Bearer application-test-token")
			for _, value := range scenario.types {
				request.Header.Add("Content-Type", value)
			}
			response, err := application.Client().Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			var result llmproxysdk.ApplicationErrorEnvelope
			if err != nil || json.Unmarshal(body, &result) != nil || response.StatusCode != scenario.status ||
				result.Error.Code != scenario.code || calls.Load()-before != scenario.calls {
				t.Fatalf("status=%d body=%s calls=%d err=%v", response.StatusCode, body, calls.Load()-before, err)
			}
			if scenario.code == "asset_invalid" && string(body) != rejection {
				t.Fatalf("gateway error changed: %s", body)
			}
		})
	}
}

type caller func(context.Context, llmproxysdk.Operation, llmproxysdk.Request) (llmproxysdk.Response, error)

func (call caller) Call(ctx context.Context, operation llmproxysdk.Operation, request llmproxysdk.Request) (llmproxysdk.Response, error) {
	return call(ctx, operation, request)
}

func TestApplicationAdapterScopesResourcesAndStableRequestKeys(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "bindings.sqlite")
	openStore := func() *llmproxyapp.Store {
		database, err := gorm.Open(sqlite.Open(databasePath), &gorm.Config{Logger: logger.Discard})
		if err != nil {
			t.Fatal(err)
		}
		store, err := llmproxyapp.NewStore(database)
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	var calls []llmproxysdk.Operation
	var emittedKeys []string
	var authorizations int
	proxy := caller(func(_ context.Context, operation llmproxysdk.Operation, request llmproxysdk.Request) (llmproxysdk.Response, error) {
		calls = append(calls, operation)
		reply := llmproxysdk.Response{Status: http.StatusOK, Headers: http.Header{"Content-Type": {"application/json"}}}
		switch operation {
		case llmproxysdk.UploadTenantAsset:
			reply.Body = []byte(`{"asset_id":"` + testAsset + `"}`)
		case llmproxysdk.DownloadTenantAsset:
			reply.Headers.Set("Content-Type", "image/png")
			reply.Body = []byte{0, 255, 18}
		case llmproxysdk.PostV2Messages, llmproxysdk.GetV2StructuredRequest:
			emittedKeys = append(emittedKeys, request.Headers.Get("Idempotency-Key"))
			reply.Status = http.StatusAccepted
			reply.Headers.Set("Retry-After", "4")
			reply.Body = []byte(`{"state":"in_progress"}`)
		}
		return reply, nil
	})
	newAdapter := func() http.Handler {
		handler, err := llmproxyapp.NewAdapter(llmproxyapp.Config{
			Store: openStore(), MaxBodyBytes: 1024,
			Operations: []llmproxysdk.Operation{
				llmproxysdk.UploadTenantAsset, llmproxysdk.DownloadTenantAsset,
				llmproxysdk.PostV2Messages, llmproxysdk.GetV2StructuredRequest,
			},
			Authenticate: func(_ context.Context, token string) (llmproxyapp.Scope, error) {
				return llmproxyapp.Scope{Application: "test-app", Principal: token, Tenant: "shared-tenant", Client: proxy}, nil
			},
			Authorize: func(context.Context, llmproxyapp.Scope, llmproxysdk.Operation, llmproxysdk.Request) error {
				authorizations++
				return nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return handler
	}
	perform := func(handler http.Handler, method, path, token, input, mediaType, key string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, bytes.NewBufferString(input))
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		if mediaType != "" {
			request.Header.Set("Content-Type", mediaType)
		}
		if key != "" {
			request.Header.Set("Idempotency-Key", key)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	adapter := newAdapter()
	if response := perform(adapter, "GET", "/api/llm/v2/requests", "", "", "", "request-one"); response.Code != 401 {
		t.Fatalf("missing app token status=%d", response.Code)
	}
	for _, body := range []string{
		`{"Messages":[{"role":"user","content":"Read"}]}`,
		`{"messages":[{"Role":"user","content":"Read"}]}`,
		`{"messages":[{"role":"user","content":"Read"}],"model":"first","model":"second"}`,
		`{"messages":[]}`,
		`{"messages":[{"role":"user","content":"Read","attachments":[{"type":"image","data":"AA=="}]}]}`,
		`{"messages":[{"role":"user","content":"Read","attachments":[{"type":"image","mime_type":" \t ","data":"AA=="}]}]}`,
		`{"messages":[{"role":"user","content":"Read","attachments":[{"type":"audio","mime_type":"\u00a0","asset_id":"` + testAsset + `"}]}]}`,
		`{"messages":[{"role":"user","content":"Read","attachments":[{"type":"image","mime_type":"image/x-future","data":"AA==","asset_id":"` + testAsset + `"}]}]}`,
	} {
		if response := perform(adapter, "POST", "/api/llm/v2", "alice", body, "application/json", "invalid-shape"); response.Code != 400 || authorizations != 0 || len(calls) != 0 {
			t.Fatalf("noncanonical request reached authorization or gateway: status=%d authorizations=%d calls=%v", response.Code, authorizations, calls)
		}
	}
	assetPath := "/api/llm/model/v1/assets/" + testAsset + "/content"
	if response := perform(adapter, "POST", "/api/llm/model/v1/assets", "alice", "\x00\xFF", "image/png", ""); response.Code != 200 {
		t.Fatalf("upload status=%d body=%s", response.Code, response.Body)
	}
	adapter = newAdapter()
	if response := perform(adapter, "GET", assetPath, "alice", "", "", ""); response.Code != 200 ||
		!bytes.Equal(response.Body.Bytes(), []byte{0, 255, 18}) {
		t.Fatalf("owned asset status=%d body=%v", response.Code, response.Body.Bytes())
	}
	if response := perform(adapter, "GET", assetPath, "bob", "", "", ""); response.Code != 404 || len(calls) != 2 {
		t.Fatalf("foreign asset access forwarded: status=%d calls=%v", response.Code, calls)
	} else {
		var envelope llmproxysdk.ApplicationErrorEnvelope
		if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		failure := envelope.Error
		if failure.Source != "application" || failure.Code != "application_resource_not_found" || failure.Message == "" ||
			failure.RequestID == "" || response.Header().Get(llmproxycontract.HeaderRequestID) != failure.RequestID {
			t.Fatalf("application failure body=%s headers=%v", response.Body, response.Header())
		}
	}
	attached := `{"messages":[{"role":"user","content":"Read","attachments":[{"type":"image","mime_type":"image/x-future","asset_id":"` + testAsset + `"},{"type":"audio","mime_type":"Audio/X-Future; profile=MixedCase","data":"AP8D"}]}]}`
	if response := perform(adapter, "POST", "/api/llm/v2", "bob", attached, "application/json", "request-one"); response.Code != 404 || len(calls) != 2 {
		t.Fatalf("foreign nested asset forwarded: status=%d calls=%v", response.Code, calls)
	}
	if response := perform(adapter, "POST", "/api/llm/v2", "alice", attached, "application/json", "request-one"); response.Code != 202 ||
		response.Header().Get("Retry-After") != "4" {
		t.Fatalf("accepted response status=%d headers=%v body=%s", response.Code, response.Header(), response.Body)
	}
	adapter = newAdapter()
	if response := perform(adapter, "GET", "/api/llm/v2/requests", "alice", "", "", "request-one"); response.Code != 202 {
		t.Fatalf("recovery status=%d body=%s", response.Code, response.Body)
	}
	if response := perform(adapter, "POST", "/api/llm/v2", "alice", attached, "application/json", "request-one"); response.Code != 202 ||
		calls[len(calls)-1] != llmproxysdk.GetV2StructuredRequest {
		t.Fatalf("repeat went beyond reconciliation: status=%d calls=%v", response.Code, calls)
	}
	if response := perform(adapter, "GET", "/api/llm/v2/requests", "bob", "", "", "request-one"); response.Code != 404 {
		t.Fatalf("cross-principal recovery status=%d", response.Code)
	}
	if response := perform(adapter, "POST", "/api/llm/v2", "alice", `{"messages":[{"role":"user","content":"Different intent"}]}`, "application/json", "request-one"); response.Code != 409 {
		t.Fatalf("conflicting reuse status=%d body=%s", response.Code, response.Body)
	}
	if len(emittedKeys) != 3 || emittedKeys[0] == "request-one" || emittedKeys[0] != emittedKeys[1] || emittedKeys[0] != emittedKeys[2] {
		t.Fatalf("incorrect gateway key mapping: %v", emittedKeys)
	}
}

func TestApplicationSDKReconcilesLostNativeAcceptance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bindings.sqlite")
	var submits, reads int
	proxy := caller(func(_ context.Context, operation llmproxysdk.Operation, input llmproxysdk.Request) (llmproxysdk.Response, error) {
		switch operation {
		case llmproxysdk.PostV2Messages:
			submits++
			if input.Query.Get("format") != "text/plain" || input.Headers.Get("Accept") != "text/plain" ||
				input.Headers.Get(llmproxycontract.HeaderRequestTimeoutSeconds) != "30" {
				t.Fatalf("transport settings were lost on submission: query=%v headers=%v", input.Query, input.Headers)
			}
			return llmproxysdk.Response{}, errors.New("synthetic lost response")
		case llmproxysdk.GetV2StructuredRequest:
			reads++
			return llmproxysdk.Response{Status: 202, Headers: http.Header{"Retry-After": {"3"}}, Body: []byte(`{"state":"in_progress"}`)}, nil
		default:
			t.Fatalf("unexpected operation %s", operation)
			return llmproxysdk.Response{}, nil
		}
	})
	perform := func(query string, headers http.Header) *httptest.ResponseRecorder {
		database, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Discard})
		if err != nil {
			t.Fatal(err)
		}
		store, err := llmproxyapp.NewStore(database)
		if err != nil {
			t.Fatal(err)
		}
		adapter, err := llmproxyapp.NewAdapter(llmproxyapp.Config{
			Store: store, MaxBodyBytes: 1024, Operations: []llmproxysdk.Operation{llmproxysdk.PostV2Messages},
			Authenticate: func(context.Context, string) (llmproxyapp.Scope, error) {
				return llmproxyapp.Scope{Application: "test", Principal: "alice", Tenant: "tenant", Client: proxy}, nil
			},
			Authorize: func(context.Context, llmproxyapp.Scope, llmproxysdk.Operation, llmproxysdk.Request) error { return nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, "/api/llm/v2"+query, bytes.NewBufferString(`{"messages":[{"role":"user","content":"test"}]}`))
		request.Header.Set("Authorization", "Bearer app-token")
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", "original-intent")
		for name, values := range headers {
			for _, value := range values {
				request.Header.Add(name, value)
			}
		}
		response := httptest.NewRecorder()
		adapter.ServeHTTP(response, request)
		return response
	}
	if response := perform("?format=text/plain", http.Header{"Accept": {"text/plain"}, "X-Llm-Proxy-Request-Timeout-Seconds": {"30"}}); response.Code != 502 {
		t.Fatalf("ambiguous result status=%d body=%s", response.Code, response.Body)
	}
	if response := perform("?format=application/json", http.Header{"Accept": {"application/json"}, "X-Llm-Proxy-Request-Timeout-Seconds": {"60"}}); response.Code != 202 || response.Header().Get("Retry-After") != "3" || submits != 1 || reads != 1 {
		t.Fatalf("recovery status=%d submit=%d reads=%d headers=%v", response.Code, submits, reads, response.Header())
	}
	if response := perform("?provider=openai", nil); response.Code != 409 {
		t.Fatalf("changed route accepted: status=%d", response.Code)
	}
	if response := perform("?store=true", nil); response.Code != 409 {
		t.Fatalf("changed provider storage policy accepted: status=%d", response.Code)
	}
	if response := perform("", http.Header{"Prefer": {"respond-async"}}); response.Code != 409 {
		t.Fatalf("changed execution preference accepted: status=%d", response.Code)
	}
}

func TestApplicationAdapterRejectsTenantCredential(t *testing.T) {
	database, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "bindings.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	store, err := llmproxyapp.NewStore(database)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := llmproxyapp.NewAdapter(llmproxyapp.Config{
		Store: store, MaxBodyBytes: 100,
		Operations: []llmproxysdk.Operation{llmproxysdk.GetTenantIdentity},
		Authenticate: func(_ context.Context, token string) (llmproxyapp.Scope, error) {
			return llmproxyapp.Scope{Application: "test-app", Principal: token, Tenant: "tenant1", Client: caller(
				func(context.Context, llmproxysdk.Operation, llmproxysdk.Request) (llmproxysdk.Response, error) {
					t.Error("request with a caller-supplied tenant credential was dispatched")
					return llmproxysdk.Response{}, nil
				},
			)}, nil
		},
		Authorize: func(context.Context, llmproxyapp.Scope, llmproxysdk.Operation, llmproxysdk.Request) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/api/llm/v2/identity?key=foreign", nil)
	request.Header.Set("Authorization", "Bearer alice")
	response := httptest.NewRecorder()
	adapter.ServeHTTP(response, request)
	body, _ := io.ReadAll(response.Result().Body)
	if response.Code != 400 || bytes.Contains(body, []byte("foreign")) {
		t.Fatalf("unsafe query response status=%d body=%s", response.Code, body)
	}
}
