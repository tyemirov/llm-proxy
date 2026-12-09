package proxy_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/testhttp"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"go.uber.org/zap"
)

func enableExactPendingOffering(t *testing.T, provider, model string) *proxy.ProviderCatalog {
	t.Helper()
	schema := testfixtures.ProviderCatalog(t).Schema()
	modelIndex := slices.IndexFunc(schema.Models, func(entry proxy.ProviderCatalogModel) bool { return entry.ID == model })
	providerIndex := slices.IndexFunc(schema.Providers, func(entry proxy.ProviderCatalogProvider) bool { return entry.ID == provider })
	if modelIndex < 0 || providerIndex < 0 {
		t.Fatalf("missing exact candidate %s/%s", provider, model)
	}
	offerings := schema.Providers[providerIndex].Offerings
	offeringIndex := slices.IndexFunc(offerings, func(entry proxy.ProviderCatalogOffering) bool { return entry.Model == model })
	if offeringIndex < 0 {
		t.Fatalf("missing exact offering %s/%s", provider, model)
	}
	schema.Models[modelIndex].Enabled = proxy.ModelEnabled
	offerings[offeringIndex].Enabled = proxy.ModelEnabled
	catalog, err := proxy.NewProviderCatalog(schema)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestProviderCatalogRefreshModelActivation(t *testing.T) {
	active, err := proxy.NewPublicCapabilityCatalog(proxy.Configuration{ProviderCatalog: testfixtures.ProviderCatalog(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []struct {
		provider, model, upstream, protocol string
		enabled                             bool
		maxOutput                           int
		efforts, media                      []string
	}{
		{"moonshot", "kimi-k3.1-pro", "kimi-k3.1-pro", "openai_chat_completions", true, 131072, []string{"low", "high", "max"}, []string{"image"}},
		{"moonshot", "kimi-k3.1-pro-highspeed", "kimi-k3.1-pro-highspeed", "openai_chat_completions", true, 131072, []string{"low", "high", "max"}, []string{"image"}},
		{"vertex-project", "gemini-4-argon", "gemini-4-argon", "vertex_generate_content", true, 32768, []string{"low", "medium", "high"}, []string{"image", "audio"}},
		{"minimax", "minimax-m3.1-flash", "MiniMax-M3.1-Flash", "openai_chat_completions", false, 524288, []string{"low", "medium", "high", "xhigh", "max"}, []string{"image"}},
	} {
		t.Run(route.model, func(t *testing.T) {
			if slices.ContainsFunc(active.Offerings, func(offering proxy.PublicProviderOffering) bool {
				return offering.Provider == route.provider && offering.Model == route.model
			}) != route.enabled {
				t.Fatalf("unexpected public activation for %s/%s; enabled=%t", route.provider, route.model, route.enabled)
			}
			catalog := enableExactPendingOffering(t, route.provider, route.model).ModelCatalog()
			index := slices.IndexFunc(catalog.Offerings, func(offering proxy.ProviderOffering) bool {
				return offering.Provider == route.provider && offering.Model == route.model
			})
			if index < 0 {
				t.Fatal("exact candidate cannot be selected in the qualification catalog")
			}
			offering := catalog.Offerings[index]
			if offering.ProviderModel != route.upstream || offering.WireContract != route.protocol || offering.OutputTokenLimit != route.maxOutput || offering.ReasoningEffort == nil || !slices.Equal(offering.ReasoningEffort.Efforts, route.efforts) || !slices.Equal(offering.MediaInputs, route.media) || len(offering.DefaultOperations) != 0 {
				t.Fatalf("candidate contract differs: %+v", offering)
			}
		})
	}
}

func TestProviderCatalogPendingMiniMaxFlashPrivateReasoning(t *testing.T) {
	const model = "minimax-m3.1-flash"
	catalog := enableExactPendingOffering(t, proxy.ProviderNameMiniMax, model)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Model           string `json:"model"`
			ReasoningSplit  bool   `json:"reasoning_split"`
			ReasoningEffort string `json:"reasoning_effort"`
			OutputLimit     int    `json:"max_completion_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if r.URL.Path != "/chat/completions" || payload.Model != "MiniMax-M3.1-Flash" || !payload.ReasoningSplit || payload.ReasoningEffort != "high" || payload.OutputLimit != 64 {
			t.Errorf("unexpected MiniMax request: %s %+v", r.URL.Path, payload)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"content":"visible answer","reasoning_details":[{"text":"private reasoning"}]},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":5,"total_tokens":8}}`)
	}))
	defer upstream.Close()
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{ProviderCatalog: catalog, Endpoints: providerEndpointOverrides(map[string]string{proxy.ProviderNameMiniMax: upstream.URL}, nil)}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	request := testhttp.BearerRequest(http.MethodGet, "/?provider=minimax&"+"model="+model+"&reasoning_effort=high&max_tokens=64&prompt=test", nil, TestSecret)
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() != "visible answer" || response.Header().Get("X-LLM-Proxy-Total-Tokens") != "8" {
		t.Fatalf("MiniMax status=%d body=%q", response.Code, response.Body.String())
	}
}
