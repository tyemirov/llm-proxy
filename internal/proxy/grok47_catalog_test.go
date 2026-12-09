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

const grok47Model = "grok-4.7"

func grok47Catalog(t *testing.T, enabled bool) *proxy.ProviderCatalog {
	t.Helper()
	schema := testfixtures.ProviderCatalog(t).Schema()
	state := proxy.ModelDisabled
	if enabled {
		state = proxy.ModelEnabled
	}
	index := slices.IndexFunc(schema.Models, func(model proxy.ProviderCatalogModel) bool { return model.ID == grok47Model })
	if index < 0 {
		t.Fatal("exact Grok 4.7 model declaration is required")
	}
	schema.Models[index].Enabled = state
	foundOffering := false
	for providerIndex := range schema.Providers {
		provider := &schema.Providers[providerIndex]
		if provider.ID != proxy.ProviderNameXAI {
			continue
		}
		for offeringIndex := range provider.Offerings {
			if provider.Offerings[offeringIndex].Model == grok47Model {
				provider.Offerings[offeringIndex].Enabled = state
				foundOffering = true
			}
		}
	}
	if !foundOffering {
		t.Fatal("exact xAI Grok 4.7 offering is required")
	}
	catalog, err := proxy.NewProviderCatalog(schema)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func grok47Router(t *testing.T, endpoint string, enabled bool) http.Handler {
	t.Helper()
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{
		ProviderCatalog: grok47Catalog(t, enabled),
		Endpoints:       providerEndpointOverrides(map[string]string{proxy.ProviderNameXAI: endpoint}, nil),
		AssetStorePath:  t.TempDir(), AssetRetentionSeconds: 3600,
	}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func grok47Reply(writer http.ResponseWriter, status, answer string) {
	writer.Header().Set("Content-Type", "application/json")
	response := map[string]any{
		"status": status,
		"output": []any{
			map[string]any{"type": "reasoning", "encrypted_content": "private-ciphertext", "summary": []any{map[string]string{"type": "summary_text", "text": "private-summary"}}},
			map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]string{"type": "output_text", "text": answer}}},
		},
		"usage": map[string]any{"input_tokens": 3, "output_tokens": 7, "total_tokens": 10, "output_tokens_details": map[string]int{"reasoning_tokens": 5}},
	}
	if status == "incomplete" {
		response["incomplete_details"] = map[string]string{"reason": "max_output_tokens"}
	}
	_ = json.NewEncoder(writer).Encode(response)
}

func TestGrok47CatalogAndTierBoundaries(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		catalog, err := proxy.NewPublicCapabilityCatalog(proxy.Configuration{ProviderCatalog: grok47Catalog(t, enabled)})
		if err != nil {
			t.Fatal(err)
		}
		index := slices.IndexFunc(catalog.Offerings, func(offering proxy.PublicProviderOffering) bool {
			return offering.Provider == proxy.ProviderNameXAI && offering.Model == grok47Model
		})
		if (index >= 0) != enabled {
			t.Fatalf("enabled=%t exact offering discovery=%t", enabled, index >= 0)
		}
		if !enabled {
			continue
		}
		offering := catalog.Offerings[index]
		if offering.WireContract != "xai_responses" || offering.ExecutionLifecycle != "synchronous_completion" || offering.OutputTokenLimit != 0 || !reflect.DeepEqual(offering.ReasoningEfforts, []string{"low", "medium", "high", "xhigh"}) || len(offering.Limits) != 1 || offering.Limits[0].Value == nil || *offering.Limits[0].Value != 500000 {
			t.Fatalf("Grok 4.7 offering=%+v", offering)
		}
		for _, capability := range []string{"image_input", "structured_output", "caller_tools"} {
			if !slices.Contains(offering.Capabilities, capability) {
				t.Fatalf("Grok 4.7 missing %s", capability)
			}
		}
		priceIndex := slices.IndexFunc(catalog.Prices, func(price proxy.CatalogPriceDescriptor) bool {
			return price.Provider == proxy.ProviderNameXAI && price.Model == grok47Model && price.Operation == proxy.ModelOperationText
		})
		if priceIndex < 0 {
			t.Fatal("Grok 4.7 exact price is absent")
		}
		price := catalog.Prices[priceIndex]
		if !price.Available || len(price.Rates) != 6 || price.Source == "" || price.LastVerified != "2026-11-28" {
			t.Fatalf("Grok 4.7 prices=%+v", price)
		}
		for tier, tokenRange := range []proxy.CatalogTokenRange{{MaximumExclusive: 200000}, {Minimum: 200000}} {
			want := []map[string]proxy.CatalogDecimal{{"input_tokens": "2", "output_tokens": "6", "cache_read": "0.5"}, {"input_tokens": "4", "output_tokens": "12", "cache_read": "1"}}[tier]
			observed := map[string]proxy.CatalogDecimal{}
			for _, rate := range price.Rates {
				if rate.Currency != "USD" || rate.Unit != "USD/1M_tokens" || rate.Conditions.BillingMode != "standard" {
					t.Fatalf("nonstandard price=%+v", rate)
				}
				if rate.Conditions.InputTokens == tokenRange {
					observed[rate.Component] = rate.Rate
				}
			}
			if !reflect.DeepEqual(observed, want) {
				t.Fatalf("exact 200,000-token tier=%+v rates=%v want=%v", tokenRange, observed, want)
			}
		}
	}
}

func TestGrok47ExactResponsesAndPrivateReasoning(t *testing.T) {
	var calls atomic.Int64
	observedEfforts := make(chan string, 5)
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		if request.Method != http.MethodPost || request.URL.Path != "/responses" || payload["model"] != grok47Model || payload["store"] != false || payload["max_output_tokens"] != float64(4096) {
			t.Errorf("exact Grok4.7 request=%s %s %v", request.Method, request.URL.Path, payload)
		}
		for _, field := range []string{"background", "previous_response_id", "include", "messages", "max_tokens"} {
			if payload[field] != nil {
				t.Errorf("unexpected Grok4.7 field=%s", field)
			}
		}
		effort := ""
		if payload["reasoning"] != nil {
			reasoning, _ := payload["reasoning"].(map[string]any)
			effort, _ = reasoning["effort"].(string)
			if effort == "" {
				t.Errorf("invalid reasoning payload=%v", payload["reasoning"])
			}
		}
		observedEfforts <- effort
		grok47Reply(writer, "completed", "visible")
	}))
	t.Cleanup(upstream.Close)
	router := grok47Router(t, upstream.URL, true)
	for _, effort := range []string{"", "low", "medium", "high", "xhigh"} {
		target := "/?" + "provider=xai&model=" + grok47Model + "&prompt=synthetic&max_tokens=4096"
		if effort != "" {
			target += "&reasoning_effort=" + effort
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, target, nil, TestSecret))
		if response.Code != http.StatusOK || response.Body.String() != "visible" || response.Header().Get("X-LLM-Proxy-Total-Tokens") != "10" {
			t.Fatalf("effort=%s status=%d body=%s", effort, response.Code, response.Body.String())
		}
		if observed := <-observedEfforts; observed != effort {
			t.Fatalf("effort=%q observed=%q", effort, observed)
		}
	}
	for _, effort := range []string{"none", "minimal", "max"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, "/?"+"provider=xai&model="+grok47Model+"&prompt=synthetic&reasoning_effort="+effort, nil, TestSecret))
		if response.Code != http.StatusBadRequest || calls.Load() != 5 {
			t.Fatalf("invalid effort=%s status=%d calls=%d", effort, response.Code, calls.Load())
		}
	}
	disabled := grok47Router(t, upstream.URL, false)
	response := httptest.NewRecorder()
	disabled.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, "/?"+"provider=xai&model="+grok47Model+"&prompt=synthetic", nil, TestSecret))
	if response.Code != http.StatusBadRequest || calls.Load() != 5 {
		t.Fatalf("disabled route dispatched: status=%d calls=%d", response.Code, calls.Load())
	}
}

func TestGrok47ImagesAndStructuredOutput(t *testing.T) {
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		text, _ := payload["text"].(map[string]any)
		format, _ := text["format"].(map[string]any)
		schema, _ := json.Marshal(format["schema"])
		reasoning, _ := payload["reasoning"].(map[string]any)
		if payload["model"] != grok47Model || reasoning["effort"] != "xhigh" || format["type"] != "json_schema" || format["strict"] != true || !jsonBodiesEqual(schema, []byte(structuredDecisionSchema)) {
			t.Errorf("Grok4.7 structured image request=%v", payload)
		}
		content := payload["input"].([]any)[0].(map[string]any)["content"].([]any)
		if len(content) != 3 {
			t.Errorf("ordered images and text=%v", content)
		} else {
			for index, mime := range []string{"image/jpeg", "image/png"} {
				part := content[index].(map[string]any)
				if part["type"] != "input_image" || part["detail"] != "high" || part["image_url"] != "data:"+mime+";base64,"+base64.StdEncoding.EncodeToString([]byte(mime)) {
					t.Errorf("ordered image=%v", part)
				}
			}
		}
		grok47Reply(writer, "completed", `{"decision":"pass"}`)
	}))
	t.Cleanup(upstream.Close)
	router := grok47Router(t, upstream.URL, true)
	attachments := []map[string]any{messageMediaPayload("image", "image/jpeg", []byte("image/jpeg")), messageMediaPayload("image", "image/png", []byte("image/png"))}
	body := strings.Replace(dashScopeStructuredBody(t, grok47Model, attachments), `"reasoning_effort":"none"`, `"reasoning_effort":"xhigh"`, 1)
	response := performStructuredRequestForProvider(t, router, body, "grok47:images-schema", proxy.ProviderNameXAI)
	if response.Code != http.StatusOK || !jsonBodiesEqual(response.Body.Bytes(), []byte(`{"decision":"pass"}`)) || response.Header().Get("X-LLM-Proxy-Total-Tokens") != "10" || calls.Load() != 1 {
		t.Fatalf("image/schema status=%d body=%s calls=%d", response.Code, response.Body.String(), calls.Load())
	}
}

func TestGrok47FunctionRoundTrip(t *testing.T) {
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		call := calls.Add(1)
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		reasoning, _ := payload["reasoning"].(map[string]any)
		if payload["model"] != grok47Model || payload["store"] != false || reasoning["effort"] != "high" || payload["tools"].([]any)[0].(map[string]any)["name"] != "read" {
			t.Errorf("Grok4.7 caller function contract=%v", payload)
		}
		if call == 1 {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(writer, `{"status":"completed","output":[{"type":"reasoning","encrypted_content":"private-ciphertext","summary":[]},{"type":"function_call","call_id":"read_1","name":"read","arguments":"{}"}]}`)
			return
		}
		input := payload["input"].([]any)
		last := input[len(input)-1].(map[string]any)
		encodedInput, _ := json.Marshal(input)
		if last["type"] != "function_call_output" || last["call_id"] != "read_1" || last["output"] != "file contents" || strings.Contains(string(encodedInput), "private-ciphertext") {
			t.Errorf("caller function output=%v", input)
		}
		grok47Reply(writer, "completed", "read complete")
	}))
	t.Cleanup(upstream.Close)
	router := grok47Router(t, upstream.URL, true)
	for index, input := range []string{`"read"`, `[{"role":"user","content":"read"},{"type":"function_call","call_id":"read_1","name":"read","arguments":"{}"},{"type":"function_call_output","call_id":"read_1","output":"file contents"}]`} {
		request := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"xai/grok-4.7","reasoning":{"effort":"high"},"input":`+input+`,"tools":[{"type":"function","name":"read","parameters":{"type":"object","additionalProperties":false},"strict":true}]}`))
		request.Header.Set("Authorization", "Bearer "+TestSecret)
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), []string{`"call_id":"read_1"`, "read complete"}[index]) || strings.Contains(response.Body.String(), "private-ciphertext") {
			t.Fatalf("function turn=%d status=%d body=%s", index, response.Code, response.Body.String())
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("function round trip calls=%d", calls.Load())
	}
}

func TestGrok47StatelessContinuation(t *testing.T) {
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		call := calls.Add(1)
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		reasoning, _ := payload["reasoning"].(map[string]any)
		if payload["model"] != grok47Model || payload["store"] != false || payload["background"] != nil || payload["previous_response_id"] != nil || reasoning["effort"] != "xhigh" || payload["max_output_tokens"] != float64(32) {
			t.Errorf("continuation lost exact stateless contract=%v", payload)
		}
		if call == 1 {
			grok47Reply(writer, "incomplete", "first ")
			return
		}
		input := payload["input"].([]any)
		encodedInput, _ := json.Marshal(input)
		if len(input) != 3 || input[1].(map[string]any)["content"] != "first " || strings.Contains(string(encodedInput), "private-") {
			t.Errorf("private reasoning entered continuation=%v", input)
		}
		grok47Reply(writer, "completed", "second")
	}))
	t.Cleanup(upstream.Close)
	router := grok47Router(t, upstream.URL, true)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, "/?"+"provider=xai&model="+grok47Model+"&prompt=synthetic&max_tokens=32&reasoning_effort=xhigh", nil, TestSecret))
	if response.Code != http.StatusOK || response.Body.String() != "first second" || response.Header().Get("X-LLM-Proxy-Total-Tokens") != "20" || calls.Load() != 2 {
		t.Fatalf("continuation status=%d body=%s calls=%d", response.Code, response.Body.String(), calls.Load())
	}
}
