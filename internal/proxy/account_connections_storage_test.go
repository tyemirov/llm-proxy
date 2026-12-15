package proxy_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

const storageTestModel = "gpt-6-luna"

type storageTestConnection struct {
	owner  *http.Cookie
	path   string
	secret string
}

func createStorageTestConnection(t *testing.T, router http.Handler, providerKey, model string) storageTestConnection {
	t.Helper()
	owner := managementSessionCookie(t, "response-storage-owner")
	tenantID := requestManagementAccount(t, router, owner).Tenants[0].ID
	created := accountConnectionExchange(t, router, owner, http.MethodPost, "/connections", map[string]any{
		"name": "Storage qualification", "provider": "openai", "fields": map[string]string{"api_key": providerKey},
	}, http.StatusCreated)
	assertConnectionStorage(t, created, nil)
	id := created["id"].(string)
	accountConnectionExchange(t, router, owner, http.MethodPut, "/tenants/"+tenantID+"/connections/openai", map[string]string{
		"kind": "account_connection", "resource_id": id,
	}, http.StatusOK)
	accountConnectionExchange(t, router, owner, http.MethodPut, "/tenants/"+tenantID+"/defaults", map[string]string{
		"provider": proxy.ProviderNameOpenAI, "model": model, "reasoning_effort": "",
	}, http.StatusOK)
	return storageTestConnection{owner: owner, path: "/connections/" + id, secret: generateManagementTenantSecret(t, router, owner, tenantID)}
}

func assertConnectionStorage(t *testing.T, connection map[string]any, override any) {
	t.Helper()
	want := map[string]any{"default": true, "override": override}
	if !reflect.DeepEqual(connection["response_storage"], want) {
		t.Fatalf("response_storage = %v, want %v", connection["response_storage"], want)
	}
}

func (connection storageTestConnection) read(t *testing.T, router http.Handler) map[string]any {
	t.Helper()
	return accountConnectionExchange(t, router, connection.owner, http.MethodGet, connection.path, nil, http.StatusOK)
}

func (connection storageTestConnection) patch(t *testing.T, router http.Handler, override any) {
	t.Helper()
	before := connection.read(t, router)
	updated := accountConnectionExchange(t, router, connection.owner, http.MethodPatch, connection.path, map[string]any{
		"version": before["version"], "store_responses": override,
	}, http.StatusOK)
	assertConnectionStorage(t, updated, override)
	if updated["version"] != before["version"].(float64)+1 || !reflect.DeepEqual(updated["fields"], before["fields"]) || !reflect.DeepEqual(updated["tenant_ids"], before["tenant_ids"]) {
		t.Fatal("updating storage changed connection fields or assignments")
	}
}

func (connection storageTestConnection) request(t *testing.T, server *httptest.Server, path, body, key string, status int) (http.Header, string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal("build qualification request failed")
	}
	request.Header.Set("Authorization", "Bearer "+connection.secret)
	request.Header.Set("Content-Type", "application/json")
	if key != "" {
		request.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
	}
	request.Header.Set(llmproxycontract.HeaderRequestTimeoutSeconds, "120")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal("send qualification request failed")
	}
	defer response.Body.Close()
	contents, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != status {
		t.Fatalf("storage request status=%d want=%d error=%v body=%s", response.StatusCode, status, err, contents)
	}
	return response.Header, string(contents)
}

func TestAccountConnectionResponseStorage(t *testing.T) {
	type providerCall struct {
		Store      *bool  `json:"store"`
		Background bool   `json:"background"`
		Previous   string `json:"previous_response_id"`
		Text       struct {
			Format struct {
				Type string `json:"type"`
			} `json:"format"`
		} `json:"text"`
	}
	calls := make(chan providerCall, 20)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{"id":"storage-final","status":"completed","output_text":"{\"decision\":\"pass\"}"}`)
			return
		}
		var call providerCall
		if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		calls <- call
		// Exercise synthesis on ordinary text. A structured generation
		// must supply the final JSON in the original response.
		if call.Store != nil && !*call.Store && call.Previous == "" && call.Text.Format.Type != "json_schema" {
			_, _ = io.WriteString(w, `{"id":"storage-first","status":"completed","output":[{"type":"reasoning"}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":"storage-final","status":"completed","output_text":"{\"decision\":\"pass\"}"}`)
	}))
	t.Cleanup(upstream.Close)
	configuration := proxy.Configuration{Endpoints: providerEndpoints(upstream.URL, "openai"), AssetStorePath: t.TempDir(), AssetRetentionSeconds: 3600}
	databasePath := filepath.Join(t.TempDir(), "connections.db")
	router := newManagementRouterWithDatabasePath(t, configuration, databasePath)
	connection := createStorageTestConnection(t, router, testManagementOpenAIKey, storageTestModel)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	const prompt = `{"messages":[{"role":"user","content":"Synthetic classification"}],"model":"gpt-6-luna"}`
	assertPosts := func(store bool, previousIDs ...string) {
		t.Helper()
		for _, previousID := range previousIDs {
			select {
			case call := <-calls:
				if call.Store == nil || *call.Store != store || !call.Background || call.Previous != previousID {
					t.Fatalf("unexpected provider storage or continuation for previous id %q", previousID)
				}
			default:
				t.Fatal("missing expected OpenAI response creation")
			}
		}
		if len(calls) != 0 {
			t.Fatalf("unexpected provider calls: %d", len(calls))
		}
	}
	connection.request(t, server, "/v2", prompt, "", http.StatusOK)
	assertPosts(true, "")
	before := connection.read(t, router)
	connection.patch(t, router, false)
	accountConnectionExchange(t, router, connection.owner, http.MethodPatch, connection.path, map[string]any{
		"version": before["version"], "store_responses": true,
	}, http.StatusConflict)
	current := connection.read(t, router)
	for _, input := range []any{
		map[string]any{"version": 0, "store_responses": true},
		map[string]any{"version": current["version"]},
		map[string]any{"version": current["version"], "store_responses": "false"},
	} {
		accountConnectionExchange(t, router, connection.owner, http.MethodPatch, connection.path, input, http.StatusBadRequest)
	}
	other := managementSessionCookie(t, "other-storage-owner")
	accountConnectionExchange(t, router, other, http.MethodPatch, connection.path, map[string]any{
		"version": current["version"], "store_responses": true,
	}, http.StatusNotFound)
	unsupported := accountConnectionExchange(t, router, connection.owner, http.MethodPost, "/connections", map[string]any{
		"name": "Other provider", "provider": "anthropic", "fields": map[string]string{"api_key": "test-key"},
	}, http.StatusCreated)
	if _, exposed := unsupported["response_storage"]; exposed {
		t.Fatal("storage control exposed on another provider")
	}
	accountConnectionExchange(t, router, connection.owner, http.MethodPatch, "/connections/"+unsupported["id"].(string), map[string]any{
		"version": unsupported["version"], "store_responses": false,
	}, http.StatusBadRequest)
	assertPosts(false)

	// A new process reads the saved policy on the assigned connection.
	router = newManagementRouterWithDatabasePath(t, configuration, databasePath)
	server = httptest.NewServer(router)
	t.Cleanup(server.Close)
	assertConnectionStorage(t, connection.read(t, router), false)
	connection.request(t, server, "/v2?store=true", prompt, "", http.StatusOK)
	assertPosts(true, "")
	connection.request(t, server, "/v2", prompt, "", http.StatusOK)
	assertPosts(false, "", "storage-first")
	connection.patch(t, router, nil)
	const compatible = `{"model":"openai/gpt-6-luna","input":"Synthetic classification","store":false}`
	connection.request(t, server, "/v1/responses", compatible, "", http.StatusOK)
	assertPosts(false, "", "storage-first")
	for _, query := range []string{"store=", "store=0", "store=false&store=false", "store=TRUE"} {
		connection.request(t, server, "/v2?"+query, prompt, "", http.StatusBadRequest)
	}
	connection.request(t, server, "/v2?store=%GG", prompt, "", http.StatusForbidden)
	connection.request(t, server, "/v2", strings.TrimSuffix(prompt, "}")+`,"store":false}`, "", http.StatusBadRequest)
	assertPosts(false)

	structured := structuredV2Body("Synthetic classification", false, storageTestModel)
	const identity = "test-storage:structured"
	connection.request(t, server, "/v2?store=false", structured, identity, http.StatusOK)
	assertPosts(false, "")
	connection.patch(t, router, true)
	connection.request(t, server, "/v2?store=false", structured, identity, http.StatusOK)
	connection.request(t, server, "/v2?store=true", structured, identity, http.StatusConflict)
	connection.request(t, server, "/v2", structured, identity, http.StatusConflict)
	assertPosts(false)
}
