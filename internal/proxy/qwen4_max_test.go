package proxy_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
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

const qwen4MaxModel = "qwen4-max"

func qwen4MaxCatalog(t *testing.T, enabled bool) *proxy.ProviderCatalog {
	t.Helper()
	schema := testfixtures.ProviderCatalog(t).Schema()
	state := proxy.ModelDisabled
	if enabled {
		state = proxy.ModelEnabled
	}
	foundModel, foundOffering := false, false
	for index := range schema.Models {
		if schema.Models[index].ID == qwen4MaxModel {
			schema.Models[index].Enabled = state
			foundModel = true
		}
	}
	for providerIndex := range schema.Providers {
		provider := &schema.Providers[providerIndex]
		if provider.ID != proxy.ProviderNameDashScope {
			continue
		}
		for offeringIndex := range provider.Offerings {
			if provider.Offerings[offeringIndex].Model == qwen4MaxModel {
				provider.Offerings[offeringIndex].Enabled = state
				foundOffering = true
			}
		}
	}
	if !foundModel || !foundOffering {
		t.Fatal("exact DashScope qwen4-max model and offering are required")
	}
	catalog, err := proxy.NewProviderCatalog(schema)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestQwen4MaxDisclosureFollowsActivation(t *testing.T) {
	for _, scenario := range []struct {
		catalog *proxy.ProviderCatalog
		enabled bool
	}{
		{testfixtures.ProviderCatalog(t), true},
		{qwen4MaxCatalog(t, false), false},
	} {
		catalog, err := proxy.NewPublicCapabilityCatalog(proxy.Configuration{ProviderCatalog: scenario.catalog})
		if err != nil {
			t.Fatal(err)
		}
		index := slices.IndexFunc(catalog.Offerings, func(offering proxy.PublicProviderOffering) bool {
			return offering.Provider == proxy.ProviderNameDashScope && offering.Model == qwen4MaxModel
		})
		if (index >= 0) != scenario.enabled {
			t.Fatalf("enabled=%t exact offering discovery=%t", scenario.enabled, index >= 0)
		}
		if scenario.enabled && !reflect.DeepEqual(catalog.Offerings[index].ReasoningEfforts, []string{"low", "high", "xhigh"}) {
			t.Fatalf("Qwen4 efforts=%v", catalog.Offerings[index].ReasoningEfforts)
		}
		if scenario.enabled {
			for _, capability := range []string{"text", "image_input", "structured_output"} {
				if !slices.Contains(catalog.Offerings[index].Capabilities, capability) {
					t.Fatalf("missing Qwen4 capability=%s", capability)
				}
			}
		}
	}
}

func qwen4MaxRouter(t *testing.T, endpoint string, enabled bool) http.Handler {
	t.Helper()
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{
		ProviderCatalog: qwen4MaxCatalog(t, enabled),
		Endpoints:       providerEndpointOverrides(map[string]string{proxy.ProviderNameDashScope: endpoint}, nil),
		AssetStorePath:  t.TempDir(), AssetRetentionSeconds: 3600,
	}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func TestQwen4MaxExactHTTPAndScopedEfforts(t *testing.T) {
	var calls atomic.Int64
	observedEfforts := make(chan string, 4)
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		if request.Method != http.MethodPost || request.URL.Path != "/responses" || payload["model"] != qwen4MaxModel || payload["store"] != false || payload["max_output_tokens"] != float64(4096) {
			t.Errorf("unexpected exact Qwen4 request: %s %s %v", request.Method, request.URL.Path, payload)
		}
		for _, field := range []string{"background", "thinking", "enable_thinking", "reasoning_effort", "temperature", "tools", "include"} {
			if payload[field] != nil {
				t.Errorf("unexpected Qwen4 field=%s", field)
			}
		}
		observedEffort := ""
		if payload["reasoning"] != nil {
			reasoning, _ := payload["reasoning"].(map[string]any)
			observedEffort, _ = reasoning["effort"].(string)
			if observedEffort == "" {
				t.Errorf("invalid reasoning payload=%v", payload["reasoning"])
			}
		}
		observedEfforts <- observedEffort
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{"status":"completed","output":[{"type":"reasoning","encrypted_content":"private state","summary":[{"type":"summary_text","text":"private thinking"}]},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"OK"}]}],"usage":{"input_tokens":3,"output_tokens":7,"total_tokens":10,"output_tokens_details":{"reasoning_tokens":5}}}`)
	}))
	t.Cleanup(upstream.Close)
	router := qwen4MaxRouter(t, upstream.URL, true)
	requestText := func(handler http.Handler, model, effort string, status int) {
		t.Helper()
		target := "/?" + "provider=dashscope&model=" + model + "&prompt=test&max_tokens=4096"
		if effort != "" {
			target += "&reasoning_effort=" + effort
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, testhttp.BearerRequest(http.MethodGet, target, nil, TestSecret))
		if response.Code != status || (status == http.StatusOK && (response.Body.String() != "OK" || response.Header().Get("X-LLM-Proxy-Total-Tokens") != "10")) {
			t.Fatalf("model=%s effort=%s status=%d body=%s", model, effort, response.Code, response.Body.String())
		}
	}
	for _, effort := range []string{"", "low", "high", "xhigh"} {
		requestText(router, qwen4MaxModel, effort, http.StatusOK)
		if observed := <-observedEfforts; observed != effort {
			t.Fatalf("effort=%q serialized=%q", effort, observed)
		}
	}
	for _, effort := range []string{"none", "minimal", "medium", "max"} {
		requestText(router, qwen4MaxModel, effort, http.StatusBadRequest)
	}
	requestText(router, "qwen3.8-flash", "high", http.StatusBadRequest)
	requestText(router, "qwen4-max-preview", "high", http.StatusBadRequest)
	requestText(qwen4MaxRouter(t, upstream.URL, false), qwen4MaxModel, "", http.StatusBadRequest)
	if calls.Load() != 4 {
		t.Fatalf("invalid or disabled selectors dispatched: calls=%d", calls.Load())
	}
}

func TestQwen4MaxImagesAndTextOnlySchema(t *testing.T) {
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Error(err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		reasoning, _ := payload["reasoning"].(map[string]any)
		if payload["model"] != qwen4MaxModel || reasoning["effort"] != "high" || payload["store"] != false || payload["max_output_tokens"] != float64(4096) {
			t.Errorf("unexpected Qwen4 media/schema request=%v", payload)
		}
		answer := "images accepted"
		if text, structured := payload["text"].(map[string]any); structured {
			format, _ := text["format"].(map[string]any)
			schema, _ := json.Marshal(format["schema"])
			if format["type"] != "json_schema" || format["strict"] != true || !jsonBodiesEqual(schema, []byte(structuredDecisionSchema)) {
				t.Errorf("strict schema changed=%v", format)
			}
			answer = `{"decision":"pass"}`
		} else {
			input := payload["input"].([]any)
			content := input[0].(map[string]any)["content"].([]any)
			if len(content) != 3 {
				t.Errorf("ordered image and text parts=%v", content)
			} else {
				for index, mime := range []string{"image/png", "image/jpeg"} {
					part := content[index].(map[string]any)
					if part["type"] != "input_image" || part["image_url"] != "data:"+mime+";base64,"+base64.StdEncoding.EncodeToString([]byte(mime)) || part["detail"] != nil {
						t.Errorf("ordered image=%v", part)
					}
				}
			}
		}
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]string{"type": "output_text", "text": answer}}}}, "usage": map[string]int{"input_tokens": 3, "output_tokens": 2, "total_tokens": 5}})
	}))
	t.Cleanup(upstream.Close)
	router := qwen4MaxRouter(t, upstream.URL, true)
	attachments := []map[string]any{messageMediaPayload("image", "image/png", []byte("image/png")), messageMediaPayload("image", "image/jpeg", []byte("image/jpeg"))}
	imageBody := strings.TrimSuffix(mediaV2RequestBody(t, qwen4MaxModel, "inspect", attachments), "}") + `,"reasoning_effort":"high","max_tokens":4096}`
	imageRequest := testhttp.BearerRequest(http.MethodPost, "/v2?provider=dashscope", strings.NewReader(imageBody), TestSecret)
	imageRequest.Header.Set("Content-Type", "application/json")
	imageResponse := httptest.NewRecorder()
	router.ServeHTTP(imageResponse, imageRequest)
	if imageResponse.Code != http.StatusOK || imageResponse.Body.String() != "images accepted" || calls.Load() != 1 {
		t.Fatalf("image status=%d body=%s calls=%d", imageResponse.Code, imageResponse.Body.String(), calls.Load())
	}
	for index, media := range [][]map[string]any{nil, attachments} {
		body := strings.Replace(dashScopeStructuredBody(t, qwen4MaxModel, media), `"reasoning_effort":"none"`, `"reasoning_effort":"high"`, 1)
		response := performStructuredRequestForProvider(t, router, body, fmt.Sprintf("qwen4:schema:%d", index), proxy.ProviderNameDashScope)
		if media == nil {
			if response.Code != http.StatusOK || !jsonBodiesEqual(response.Body.Bytes(), []byte(`{"decision":"pass"}`)) || calls.Load() != 2 {
				t.Fatalf("schema status=%d body=%s calls=%d", response.Code, response.Body.String(), calls.Load())
			}
		} else if response.Code != http.StatusBadRequest || calls.Load() != 2 {
			t.Fatalf("schema image rejection status=%d body=%s calls=%d", response.Code, response.Body.String(), calls.Load())
		}
	}
	excessive := make([]map[string]any, 251)
	for index := range excessive {
		excessive[index] = attachments[0]
	}
	request := testhttp.BearerRequest(http.MethodPost, "/v2?provider=dashscope", strings.NewReader(mediaV2RequestBody(t, qwen4MaxModel, "inspect", excessive)), TestSecret)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusRequestEntityTooLarge || calls.Load() != 2 {
		t.Fatalf("image count status=%d body=%s calls=%d", response.Code, response.Body.String(), calls.Load())
	}
}
