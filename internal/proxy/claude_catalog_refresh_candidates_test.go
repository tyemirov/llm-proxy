package proxy_test

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/testhttp"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"go.uber.org/zap"
)

var claudeCatalogRefreshModels = []string{"claude-sonnet-5-5", "claude-opus-5-5", "claude-fable-5-2"}

func claudeCatalogRefreshCatalog(t *testing.T, enabled bool) *proxy.ProviderCatalog {
	t.Helper()
	schema := testfixtures.ProviderCatalog(t).Schema()
	state := proxy.ModelDisabled
	if enabled {
		state = proxy.ModelEnabled
	}
	for _, model := range claudeCatalogRefreshModels {
		modelIndex := slices.IndexFunc(schema.Models, func(candidate proxy.ProviderCatalogModel) bool { return candidate.ID == model })
		if modelIndex < 0 {
			t.Fatalf("exact Claude catalog refresh model declaration is required: %s", model)
		}
		schema.Models[modelIndex].Enabled = state
		foundOffering := false
		for providerIndex := range schema.Providers {
			provider := &schema.Providers[providerIndex]
			if provider.ID != proxy.ProviderNameAnthropic {
				continue
			}
			for offeringIndex := range provider.Offerings {
				if provider.Offerings[offeringIndex].Model == model {
					provider.Offerings[offeringIndex].Enabled = state
					foundOffering = true
				}
			}
		}
		if !foundOffering {
			t.Fatalf("exact Anthropic catalog refresh offering is required: %s", model)
		}
	}
	catalog, err := proxy.NewProviderCatalog(schema)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestClaudeCatalogRefreshCandidateDiscoveryAndPrices(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		catalog := claudeCatalogRefreshCatalog(t, enabled)
		router, err := buildRouterWithCatalogs(t, proxy.Configuration{ProviderCatalog: catalog}, zap.NewNop().Sugar())
		if err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, proxy.PublicCapabilitiesPath, nil))
		var public proxy.PublicCapabilityCatalog
		if response.Code != http.StatusOK {
			t.Fatalf("capability discovery status=%d", response.Code)
		}
		if err := json.Unmarshal(response.Body.Bytes(), &public); err != nil {
			t.Fatal(err)
		}
		modelsResponse := httptest.NewRecorder()
		modelsRequest := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
		modelsRequest.Header.Set("Authorization", "Bearer "+TestSecret)
		router.ServeHTTP(modelsResponse, modelsRequest)
		var models struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if modelsResponse.Code != http.StatusOK {
			t.Fatalf("model discovery status=%d", modelsResponse.Code)
		}
		if err := json.Unmarshal(modelsResponse.Body.Bytes(), &models); err != nil {
			t.Fatal(err)
		}
		for modelIndex, model := range claudeCatalogRefreshModels {
			index := slices.IndexFunc(public.Offerings, func(offering proxy.PublicProviderOffering) bool {
				return offering.Provider == proxy.ProviderNameAnthropic && offering.Model == model
			})
			foundModel := false
			for _, discovered := range models.Data {
				foundModel = foundModel || discovered.ID == proxy.ProviderNameAnthropic+"/"+model
			}
			if (index >= 0) != enabled || foundModel != enabled {
				t.Fatalf("model=%s enabled=%t capability=%t discovery=%t", model, enabled, index >= 0, foundModel)
			}
			priceIndex := slices.IndexFunc(public.Prices, func(price proxy.CatalogPriceDescriptor) bool {
				return price.Provider == proxy.ProviderNameAnthropic && price.Model == model && price.Operation == proxy.ModelOperationText
			})
			if (priceIndex >= 0) != enabled {
				t.Fatalf("model=%s enabled=%t price discovery=%t", model, enabled, priceIndex >= 0)
			}
			if !enabled {
				continue
			}
			offering := public.Offerings[index]
			if offering.OutputTokenLimit != 128000 || !reflect.DeepEqual(offering.ReasoningEfforts, currentClaudeEfforts) || !slices.Contains(offering.Capabilities, "image_input") || !slices.Contains(offering.Capabilities, "structured_output") || len(offering.Limits) != 1 || offering.Limits[0].Value == nil || *offering.Limits[0].Value != 1000000 {
				t.Fatalf("model=%s offering=%+v", model, offering)
			}
			price := public.Prices[priceIndex]
			if !price.Available || price.Source == "" || price.LastVerified != "2026-11-28" || len(price.Rates) != 5 {
				t.Fatalf("model=%s standard price=%+v", model, price)
			}
			amounts := [][]proxy.CatalogDecimal{{"2", "10", "0.1", "2.5", "4"}, {"4", "20", "0.2", "5", "8"}, {"8", "40", "0.2", "10", "16"}}[modelIndex]
			want := map[string]proxy.CatalogDecimal{"input_tokens": amounts[0], "output_tokens": amounts[1], "prompt_cache_read_tokens": amounts[2], "prompt_cache_write_tokens:write_5m": amounts[3], "prompt_cache_write_tokens:write_1h": amounts[4]}
			observed := map[string]proxy.CatalogDecimal{}
			for _, rate := range price.Rates {
				if rate.Currency != "USD" || rate.Unit != "USD/1M_tokens" || rate.Conditions.BillingMode != "standard" || rate.Conditions.ServiceTier != "standard" {
					t.Fatalf("model=%s nonstandard price identity=%+v", model, rate)
				}
				component := rate.Component
				if component == "prompt_cache_write_tokens" {
					component += ":" + rate.Conditions.CacheClass
				}
				observed[component] = rate.Rate
			}
			if !reflect.DeepEqual(observed, want) {
				t.Fatalf("model=%s rates=%v want=%v", model, observed, want)
			}
		}
	}
}

func TestClaudeCatalogRefreshExactMessagesAndEfforts(t *testing.T) {
	for _, model := range claudeCatalogRefreshModels {
		t.Run(model, func(t *testing.T) {
			var calls atomic.Int64
			observedEfforts := make(chan string, 6)
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				calls.Add(1)
				var body map[string]any
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Error(err)
					writer.WriteHeader(http.StatusBadRequest)
					return
				}
				if request.Method != http.MethodPost || request.URL.Path != "/v1/messages" || request.Header.Get("anthropic-version") != "2023-06-01" || body["model"] != model || body["max_tokens"] != float64(128000) {
					t.Errorf("exact Claude request=%s %s body=%v", request.Method, request.URL.Path, body)
				}
				for _, field := range []string{"thinking", "temperature", "top_p", "top_k"} {
					if body[field] != nil {
						t.Errorf("unexpected model control=%s", field)
					}
				}
				effort := ""
				if body["output_config"] != nil {
					output, _ := body["output_config"].(map[string]any)
					effort, _ = output["effort"].(string)
					if effort == "" || len(output) != 1 {
						t.Errorf("unexpected output_config=%v", output)
					}
				}
				observedEfforts <- effort
				writer.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(writer, `{"content":[{"type":"thinking","thinking":"private reasoning","signature":"private signature"},{"type":"text","text":"OK"}],"stop_reason":"end_turn","usage":{"input_tokens":3,"output_tokens":2}}`)
			}))
			t.Cleanup(upstream.Close)
			configuration := proxy.Configuration{ProviderCatalog: claudeCatalogRefreshCatalog(t, true), Endpoints: providerEndpointOverrides(map[string]string{proxy.ProviderNameAnthropic: upstream.URL}, nil)}
			router, err := buildRouterWithCatalogs(t, configuration, zap.NewNop().Sugar())
			if err != nil {
				t.Fatal(err)
			}
			for _, effort := range append([]string{""}, currentClaudeEfforts...) {
				target := "/?" + "provider=anthropic&model=" + model + "&prompt=synthetic"
				if effort != "" {
					target += "&reasoning_effort=" + effort
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, target, nil, TestSecret))
				if response.Code != http.StatusOK || response.Body.String() != "OK" || response.Header().Get("X-LLM-Proxy-Total-Tokens") != "5" {
					t.Fatalf("model=%s effort=%s status=%d body=%s", model, effort, response.Code, response.Body.String())
				}
				if observed := <-observedEfforts; observed != effort {
					t.Fatalf("effort=%q dispatched=%q", effort, observed)
				}
			}
			for _, suffix := range []string{"&reasoning_effort=none", "&max_tokens=128001"} {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, "/?"+"provider=anthropic&model="+model+"&prompt=synthetic"+suffix, nil, TestSecret))
				if response.Code != http.StatusBadRequest || calls.Load() != 6 {
					t.Fatalf("invalid control=%s status=%d calls=%d", suffix, response.Code, calls.Load())
				}
			}
			configuration.ProviderCatalog = claudeCatalogRefreshCatalog(t, false)
			disabled, err := buildRouterWithCatalogs(t, configuration, zap.NewNop().Sugar())
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			disabled.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, "/?"+"provider=anthropic&model="+model+"&prompt=synthetic", nil, TestSecret))
			if response.Code != http.StatusBadRequest || calls.Load() != 6 {
				t.Fatalf("disabled candidate dispatched: status=%d calls=%d", response.Code, calls.Load())
			}
		})
	}
}

func TestClaudeCatalogRefreshOrderedImagesAndSchema(t *testing.T) {
	for _, model := range claudeCatalogRefreshModels {
		t.Run(model, func(t *testing.T) {
			var calls atomic.Int64
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				calls.Add(1)
				var body map[string]any
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Error(err)
					writer.WriteHeader(http.StatusBadRequest)
					return
				}
				output, _ := body["output_config"].(map[string]any)
				format, _ := output["format"].(map[string]any)
				schema, _ := json.Marshal(format["schema"])
				if body["model"] != model || output["effort"] != "high" || format["type"] != "json_schema" || !jsonBodiesEqual(schema, []byte(structuredDecisionSchema)) {
					t.Errorf("schema and effort contract=%v", body)
				}
				content := body["messages"].([]any)[0].(map[string]any)["content"].([]any)
				if len(content) != 4 {
					t.Errorf("ordered images and text=%v", content)
				} else {
					for index, mime := range []string{"image/jpeg", "image/png", "image/webp"} {
						part := content[index].(map[string]any)
						source, _ := part["source"].(map[string]any)
						if part["type"] != "image" || source["type"] != "base64" || source["media_type"] != mime || source["data"] != base64.StdEncoding.EncodeToString([]byte(mime)) {
							t.Errorf("image %d serialization=%v", index, part)
						}
					}
				}
				writer.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(writer, `{"content":[{"type":"thinking","thinking":"private image reasoning"},{"type":"text","text":"{\"decision\":\"pass\"}"}],"stop_reason":"end_turn","usage":{"input_tokens":3,"output_tokens":2}}`)
			}))
			t.Cleanup(upstream.Close)
			router, err := buildRouterWithCatalogs(t, proxy.Configuration{ProviderCatalog: claudeCatalogRefreshCatalog(t, true), Endpoints: providerEndpointOverrides(map[string]string{proxy.ProviderNameAnthropic: upstream.URL}, nil), AssetStorePath: t.TempDir()}, zap.NewNop().Sugar())
			if err != nil {
				t.Fatal(err)
			}
			var attachments []map[string]any
			for _, mime := range []string{"image/jpeg", "image/png", "image/webp"} {
				attachments = append(attachments, messageMediaPayload("image", mime, []byte(mime)))
			}
			body := strings.Replace(dashScopeStructuredBody(t, model, attachments), `"reasoning_effort":"none"`, `"reasoning_effort":"high"`, 1)
			response := performStructuredRequestForProvider(t, router, body, "claude-refresh:"+model, proxy.ProviderNameAnthropic)
			if response.Code != http.StatusOK || !jsonBodiesEqual(response.Body.Bytes(), []byte(`{"decision":"pass"}`)) || response.Header().Get("X-LLM-Proxy-Total-Tokens") != "5" || calls.Load() != 1 {
				t.Fatalf("ordered schema images status=%d body=%s calls=%d", response.Code, response.Body.String(), calls.Load())
			}
		})
	}
}
