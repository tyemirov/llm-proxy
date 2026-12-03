package proxy_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"go.uber.org/zap"
)

func TestMoonshotVerificationCutoverConnectionAndDefault(t *testing.T) {
	type upstreamCall struct {
		authorization string
		model         string
	}
	var mutex sync.Mutex
	var calls []upstreamCall
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var payload struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		mutex.Lock()
		calls = append(calls, upstreamCall{request.Header.Get("Authorization"), payload.Model})
		mutex.Unlock()
		writer.Header().Set("Content-Type", "application/json")
		if payload.Model != proxy.ModelNameMoonshotKimiK3 {
			writer.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(writer, `{"error":{"type":"permission_denied","message":"This account has no K2 model access."}}`)
			return
		}
		_, _ = io.WriteString(writer, `{"id":"kimi-k3-response","choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"OK","reasoning_content":"private reasoning"}}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`)
	}))
	t.Cleanup(upstream.Close)
	configuration := managementConfigurationWithDatabasePath(proxy.Configuration{Endpoints: providerEndpoints(upstream.URL, proxy.ProviderNameMoonshot)}, filepath.Join(t.TempDir(), "moonshot.db"))
	router, err := buildRouterWithCatalogs(t, configuration, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	owner := managementSessionCookie(t, "moonshot-k3-owner")
	tenantID := requestManagementAccount(t, router, owner).Tenants[0].ID
	connection := accountConnectionExchange(t, router, owner, http.MethodPost, "/connections", map[string]any{
		"name": "K3 account", "provider": proxy.ProviderNameMoonshot, "fields": map[string]string{"api_key": "original-k3-key"},
	}, http.StatusCreated)
	connectionPath := "/connections/" + connection["id"].(string)
	accountConnectionExchange(t, router, owner, http.MethodPut, "/tenants/"+tenantID+"/connections/moonshot", map[string]string{"kind": "account_connection", "resource_id": connection["id"].(string)}, http.StatusOK)
	secret := generateManagementTenantSecret(t, router, owner, tenantID)
	generate := func(model string, expectedStatus int) {
		t.Helper()
		query := url.Values{"provider": {proxy.ProviderNameMoonshot}, "prompt": {"Reply OK"}}
		if model != "" {
			query.Set("model", model)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, "/?"+query.Encode(), nil, secret))
		if response.Code != expectedStatus || (expectedStatus == http.StatusOK && response.Body.String() != "OK") || strings.Contains(response.Body.String(), "private reasoning") {
			t.Fatalf("model=%q status=%d body=%s", model, response.Code, response.Body.String())
		}
	}
	generate("", http.StatusOK)
	connection = accountConnectionExchange(t, router, owner, http.MethodGet, connectionPath, nil, http.StatusOK)
	rotated := accountConnectionExchange(t, router, owner, http.MethodPut, connectionPath, map[string]any{
		"name": "K3 account", "provider": proxy.ProviderNameMoonshot, "version": connection["version"], "fields": map[string]string{"api_key": "rotated-k3-key"},
	}, http.StatusOK)
	if rotated["version"].(float64) <= connection["version"].(float64) {
		t.Fatal("credential rotation did not advance the connection version")
	}
	generate("", http.StatusOK)
	// Existing K2 routes remain explicit selections until their separate retirement.
	generate(proxy.ModelNameMoonshotKimiK26, http.StatusBadGateway)
	mutex.Lock()
	observed := append([]upstreamCall(nil), calls...)
	mutex.Unlock()
	want := []upstreamCall{
		{"Bearer original-k3-key", proxy.ModelNameMoonshotKimiK3},
		{"Bearer original-k3-key", proxy.ModelNameMoonshotKimiK3},
		{"Bearer rotated-k3-key", proxy.ModelNameMoonshotKimiK3},
		{"Bearer rotated-k3-key", proxy.ModelNameMoonshotKimiK3},
		{"Bearer rotated-k3-key", proxy.ModelNameMoonshotKimiK26},
	}
	if !reflect.DeepEqual(observed, want) {
		t.Fatalf("verification and dispatch calls=%+v want=%+v", observed, want)
	}
}
