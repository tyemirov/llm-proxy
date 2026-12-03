package llmproxyapp_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyapp"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestApplicationAdapterUsesOfficialGatewayClientAcrossHTTP(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Path != "/v2/identity" ||
			request.URL.Query().Has("key") || request.Header.Get("Authorization") != "Bearer gateway-test-key" {
			t.Error("gateway request did not use canonical tenant authentication")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Private-Header", "private-test-data")
		_, _ = io.WriteString(w, `{"tenant_id":"tenant-gateway"}`)
	}))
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
		Store: store, MaxBodyBytes: 100, Operations: []llmproxysdk.Operation{llmproxysdk.GetTenantIdentity},
		Authenticate: func(_ context.Context, token string) (llmproxyapp.Scope, error) {
			if token != "application-test-token" {
				t.Error("incorrect application credential")
			}
			return llmproxyapp.Scope{Application: "test", Principal: "alice", Tenant: "tenant-gateway", Client: client}, nil
		},
		Authorize: func(context.Context, llmproxyapp.Scope, llmproxysdk.Operation, llmproxysdk.Request) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	application := httptest.NewServer(adapter)
	t.Cleanup(application.Close)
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
}

const testAsset = "ast_1234567890abcdef1234567890abcdef"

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
			Authorize: func(context.Context, llmproxyapp.Scope, llmproxysdk.Operation, llmproxysdk.Request) error { return nil },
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
	}
	attached := `{"messages":[{"role":"user","content":"Read","attachments":[{"kind":"image","asset_id":"` + testAsset + `"}]}]}`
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
	if response := perform(adapter, "POST", "/api/llm/v2", "alice", `{"messages":[]}`, "application/json", "request-one"); response.Code != 409 {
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
			return llmproxysdk.Response{}, errors.New("synthetic lost response")
		case llmproxysdk.GetV2StructuredRequest:
			reads++
			return llmproxysdk.Response{Status: 202, Headers: http.Header{"Retry-After": {"3"}}, Body: []byte(`{"state":"in_progress"}`)}, nil
		default:
			t.Fatalf("unexpected operation %s", operation)
			return llmproxysdk.Response{}, nil
		}
	})
	perform := func() *httptest.ResponseRecorder {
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
		request := httptest.NewRequest(http.MethodPost, "/api/llm/v2", bytes.NewBufferString(`{"messages":[{"role":"user","content":"test"}]}`))
		request.Header.Set("Authorization", "Bearer app-token")
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", "original-intent")
		response := httptest.NewRecorder()
		adapter.ServeHTTP(response, request)
		return response
	}
	if response := perform(); response.Code != 502 {
		t.Fatalf("ambiguous result status=%d body=%s", response.Code, response.Body)
	}
	if response := perform(); response.Code != 202 || response.Header().Get("Retry-After") != "3" || submits != 1 || reads != 1 {
		t.Fatalf("recovery status=%d submit=%d reads=%d headers=%v", response.Code, submits, reads, response.Header())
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
