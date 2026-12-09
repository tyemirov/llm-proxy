package proxy_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/testhttp"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"go.uber.org/zap"
)

func TestClaudeRetirementHTTP(t *testing.T) {
	upstreamCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls++
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"retired-route","type":"message","role":"assistant","content":[{"type":"text","text":"retired response"}],"stop_reason":"end_turn","usage":{"input_tokens":2,"output_tokens":3}}`)
	}))
	defer upstream.Close()
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{Endpoints: providerEndpointOverrides(map[string]string{proxy.ProviderNameAnthropic: upstream.URL}, nil)}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	for _, model := range []string{"claude-opus-4-1", "claude-opus-4-1-20250805"} {
		t.Run(model, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, "/?"+"provider=anthropic&model="+model+"&prompt=test", nil, TestSecret))
			if response.Code != http.StatusBadRequest || upstreamCalls != 0 {
				t.Fatalf("retired route status=%d upstream calls=%d", response.Code, upstreamCalls)
			}
		})
	}
	for _, path := range []string{proxy.PublicCapabilitiesPath, "/v1/models"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Authorization", "Bearer "+TestSecret)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK || strings.Contains(response.Body.String(), "claude-opus-4-1") || !strings.Contains(response.Body.String(), "claude-opus-5") {
			t.Fatalf("discovery path=%s status=%d retired_present=%t replacement_present=%t", path, response.Code, strings.Contains(response.Body.String(), "claude-opus-4-1"), strings.Contains(response.Body.String(), "claude-opus-5"))
		}
	}
}

func TestClaudeRetirementManagedSelection(t *testing.T) {
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer upstream.Close()
	router := newOperationalProviderKeyVerificationRouter(t, providerKeyVerificationConfiguration(upstream.URL), zap.NewNop().Sugar(), t.TempDir()+"/managed.db", TestTimeout)
	cookie := managementSessionCookie(t, "claude-retirement-selection")
	tenant := managementDefaultTenantTestID(t, router, cookie)
	for _, model := range []string{"claude-opus-4-1", "claude-opus-4-1-20250805", "claude-sonnet-4-5", "claude-sonnet-4-5-20250929"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, authenticatedJSONRequest(http.MethodPut, "/api/management/tenants/"+tenant+"/provider-profiles/anthropic", `{"text_model":"`+model+`","system_prompt":""}`, cookie))
		if response.Code != http.StatusBadRequest || calls != 0 {
			t.Fatalf("retired selection model=%s status=%d calls=%d body=%s", model, response.Code, calls, response.Body.String())
		}
	}
}

func TestClaudeRetirementSonnetDiscoveryAndDispatch(t *testing.T) {
	upstreamCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		upstreamCalls++
		writer.Header().Set("Content-Type", "application/json")
		io.WriteString(writer, `{"id":"sonnet-reply","type":"message","role":"assistant","content":[{"type":"text","text":"Sonnet 5 response"}],"stop_reason":"end_turn","usage":{"input_tokens":2,"output_tokens":3}}`)
	}))
	defer upstream.Close()
	endpoints := providerEndpointOverrides(map[string]string{proxy.ProviderNameAnthropic: upstream.URL}, nil)
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{Endpoints: endpoints}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	sourceModels := []string{"claude-sonnet-4-5", "claude-sonnet-4-5-20250929"}
	for _, model := range sourceModels {
		t.Run(model, func(t *testing.T) {
			previousCalls := upstreamCalls
			response := httptest.NewRecorder()
			router.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, "/?"+"provider=anthropic&model="+model+"&prompt=test", nil, TestSecret))
			if response.Code != http.StatusBadRequest || upstreamCalls != previousCalls {
				t.Fatalf("retired Sonnet status=%d upstream calls=%d", response.Code, upstreamCalls-previousCalls)
			}
		})
	}
	for _, path := range []string{proxy.PublicCapabilitiesPath, "/v1/models"} {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.Header.Set("Authorization", "Bearer "+TestSecret)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusOK || strings.Contains(response.Body.String(), "claude-sonnet-4-5") || !strings.Contains(response.Body.String(), "claude-sonnet-5") {
				t.Fatalf("Sonnet discovery status=%d retired=%t replacement=%t", response.Code, strings.Contains(response.Body.String(), "claude-sonnet-4-5"), strings.Contains(response.Body.String(), "claude-sonnet-5"))
			}
		})
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, "/?"+"provider=anthropic&model=claude-sonnet-5&prompt=test", nil, TestSecret))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Sonnet 5 response") {
		t.Fatalf("Sonnet 5 status=%d body=%s", response.Code, response.Body.String())
	}
}
