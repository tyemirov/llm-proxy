package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"go.uber.org/zap"
)

const anthropicTestTools = `[{"type":"custom","name":"lookup","input_schema":{"type":"object","properties":{"query":{"type":"string"}},"required":["query"],"additionalProperties":false}}]`

func TestClientProtocolsAnthropicToolRoundTrip(t *testing.T) {
	type textPart struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	assertTextParts := func(content json.RawMessage, texts ...string) {
		t.Helper()
		want := make([]textPart, 0, len(texts))
		for _, text := range texts {
			want = append(want, textPart{Type: "input_text", Text: text})
		}
		var actual []textPart
		if err := json.Unmarshal(content, &actual); err != nil || !reflect.DeepEqual(actual, want) {
			t.Errorf("Responses text parts=%s, want %+v", content, want)
		}
	}
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Input []struct {
				Role    string          `json:"role"`
				Type    string          `json:"type"`
				CallID  string          `json:"call_id"`
				Output  string          `json:"output"`
				Content json.RawMessage `json:"content"`
			} `json:"input"`
			ParallelToolCalls *bool           `json:"parallel_tool_calls"`
			ToolChoice        json.RawMessage `json:"tool_choice"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) <= 2 {
			if len(payload.Input) != 2 || payload.Input[0].Role != "system" || string(payload.Input[0].Content) != `"Look up facts."` || payload.Input[1].Role != "user" || string(payload.ToolChoice) != `"required"` || payload.ParallelToolCalls == nil || *payload.ParallelToolCalls {
				t.Errorf("unexpected tool request: %+v", payload)
			} else {
				assertTextParts(payload.Input[1].Content, "How is ", "the weather?")
			}
			_, _ = io.WriteString(w, `{"id":"upstream-tool-response","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"First. "},{"type":"output_text","text":"Checking."}]},{"type":"function_call","call_id":"call_fixture","name":"lookup","arguments":"{\"query\":\"weather\"}"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Last. "},{"type":"output_text","text":"Ready."}]}],"usage":{"input_tokens":10,"output_tokens":3}}`)
			return
		}
		if len(payload.Input) != 6 || payload.Input[2].Role != "assistant" || payload.Input[3].Type != "function_call" || payload.Input[3].CallID != "call_fixture" || payload.Input[4].Role != "assistant" || payload.Input[5].Type != "function_call_output" || payload.Input[5].CallID != "call_fixture" || payload.Input[5].Output != "Tool says sunny." {
			t.Errorf("tool result or ordered assistant history changed: %+v", payload.Input)
		} else {
			assertTextParts(payload.Input[2].Content, "First. ", "Checking.")
			assertTextParts(payload.Input[4].Content, "Last. ", "Ready.")
		}
		_, _ = io.WriteString(w, `{"status":"completed","output_text":"Sunny.","usage":{"input_tokens":14,"output_tokens":2}}`)
	}))
	defer upstream.Close()
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{Endpoints: providerEndpointOverrides(map[string]string{proxy.ProviderNameOpenAI: upstream.URL}, nil)}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()
	prefix := `{"model":"openai/gpt-6.2-sol","max_tokens":256,"tools":` + anthropicTestTools + `,"system":[{"type":"text","text":"Look up facts."}],`
	initial := prefix + `"tool_choice":{"type":"any","disable_parallel_tool_use":true},"messages":[{"role":"user","content":[{"type":"text","text":"How is "},{"type":"text","text":"the weather?"}]}]}`
	response, result := sendAnthropicClientRequest(t, server, http.MethodPost, initial, nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.StatusCode, result)
	}
	var first struct {
		Content    json.RawMessage `json:"content"`
		StopReason string          `json:"stop_reason"`
	}
	if err := json.Unmarshal(result, &first); err != nil {
		t.Fatal(err)
	}
	const expected = `[{"type":"text","text":"First. "},{"type":"text","text":"Checking."},{"type":"tool_use","id":"call_fixture","name":"lookup","input":{"query":"weather"}},{"type":"text","text":"Last. "},{"type":"text","text":"Ready."}]`
	if first.StopReason != "tool_use" || string(first.Content) != expected || strings.Contains(string(result), "upstream-tool-response") {
		t.Fatalf("unexpected tool result: %s", result)
	}
	response, data := sendAnthropicClientRequest(t, server, http.MethodPost, `{"stream":true,`+initial[1:], nil)
	if response.StatusCode != 200 || !strings.Contains(string(data), `"type":"input_json_delta","partial_json":"{\"query\":\"weather\"}"`) || !strings.Contains(string(data), `"stop_reason":"tool_use"`) {
		t.Fatalf("invalid tool stream: %d %s", response.StatusCode, data)
	}
	followUp := prefix + `"messages":[{"role":"user","content":"How is the weather?"},{"role":"assistant","content":` + string(first.Content) + `},{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_fixture","content":[{"type":"text","text":"Tool says sunny."}]}]}]}`
	response, result = sendAnthropicClientRequest(t, server, http.MethodPost, followUp, nil)
	if response.StatusCode != 200 || !strings.Contains(string(result), `"text":"Sunny."`) || calls.Load() != 3 {
		t.Fatalf("tool round trip: status=%d calls=%d body=%s", response.StatusCode, calls.Load(), result)
	}
}

func TestClientProtocolsAnthropicMediaAndOutputControls(t *testing.T) {
	const smallImage = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII="
	const schema = `{"type":"object","properties":{"answer":{"type":"string"}},"required":["answer"],"additionalProperties":false}`
	const image = `{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + smallImage + `"}}`
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("X-Api-Key") != "sk-ant" || r.Header.Get("Anthropic-Version") != "2023-06-01" {
			t.Error("wrong native Anthropic endpoint or provider authentication")
		}
		var body struct {
			Model         string          `json:"model"`
			MaxTokens     int             `json:"max_tokens"`
			Temperature   *float64        `json:"temperature"`
			TopK          *int            `json:"top_k"`
			StopSequences []string        `json:"stop_sequences"`
			OutputConfig  json.RawMessage `json:"output_config"`
			Messages      []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch calls.Add(1) {
		case 1, 2:
			if body.Temperature == nil || *body.Temperature != 0 || body.TopK == nil || *body.TopK != 0 || !reflect.DeepEqual(body.StopSequences, []string{"END"}) || body.MaxTokens != 128 {
				t.Errorf("sampling and stop controls changed: %+v", body)
			}
			var content []struct{ Type string }
			if len(body.Messages) != 1 || json.Unmarshal(body.Messages[0].Content, &content) != nil {
				t.Errorf("invalid media turn: %+v", body.Messages)
			} else {
				types := make([]string, 0, len(content))
				for _, block := range content {
					types = append(types, block.Type)
				}
				if !reflect.DeepEqual(types, []string{"text", "image", "text"}) && !reflect.DeepEqual(types, []string{"image"}) {
					t.Errorf("unexpected image order %v", types)
				}
			}
			_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"before END"}],"stop_reason":"stop_sequence","stop_sequence":"END","usage":{"input_tokens":11,"output_tokens":0}}`)
		case 3:
			if body.Model != "claude-fable-5-1" || !strings.Contains(string(body.OutputConfig), `"effort":"medium"`) || !strings.Contains(string(body.OutputConfig), `"type":"json_schema"`) {
				t.Errorf("output config lost: %+v", body.OutputConfig)
			}
			_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"{\"answer\":\"yes\"}"}],"stop_reason":"end_turn","usage":{"input_tokens":4,"output_tokens":2}}`)
		case 4:
			_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"private-unmatched-output"}],"stop_reason":"stop_sequence","stop_sequence":"private-unrequested-stop"}`)
		}
	}))
	defer upstream.Close()
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{Endpoints: providerEndpointOverrides(map[string]string{proxy.ProviderNameAnthropic: upstream.URL}, nil)}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()
	for _, content := range []string{`[{"type":"text","text":"first"},` + image + `,{"type":"text","text":"last"}]`, `[` + image + `]`} {
		payload := `{"model":"anthropic/claude-sonnet-4-6","max_tokens":128,"temperature":0,"top_k":0,"stop_sequences":["END"],"messages":[{"role":"user","content":` + content + `}]}`
		response, body := sendAnthropicClientRequest(t, server, http.MethodPost, payload, nil)
		if response.StatusCode != 200 || !strings.Contains(string(body), `"stop_reason":"stop_sequence","stop_sequence":"END"`) || response.Header.Get("X-LLM-Proxy-Response-Tokens") != "0" {
			t.Fatalf("invalid matched stop: %d %s headers=%v", response.StatusCode, body, response.Header)
		}
	}
	payload := `{"model":"anthropic/claude-fable-5-1","max_tokens":128,"output_config":{"effort":"medium","format":{"type":"json_schema","schema":` + schema + `}},"messages":[{"role":"user","content":"Return JSON."}]}`
	response, body := sendAnthropicClientRequest(t, server, http.MethodPost, payload, nil)
	if response.StatusCode != 200 || !strings.Contains(string(body), `"text":"{\"answer\":\"yes\"}"`) {
		t.Fatalf("structured response=%d %s", response.StatusCode, body)
	}
	const withoutStop = `{"model":"anthropic/claude-sonnet-4-6","max_tokens":128,"stream":true,"messages":[{"role":"user","content":"answer"}]}`
	response, body = sendAnthropicClientRequest(t, server, http.MethodPost, withoutStop, nil)
	assertAnthropicClientError(t, response, body, 502, "api_error")
	if strings.Contains(string(body), "private-") {
		t.Fatal("unmatched provider stop data reached the client")
	}
	if calls.Load() != 4 {
		t.Fatal("unexpected number of provider requests")
	}
}

func TestClientProtocolsAnthropicUnsupportedContentAndControls(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer upstream.Close()
	baseURLs := map[string]string{proxy.ProviderNameOpenAI: upstream.URL, proxy.ProviderNameAnthropic: upstream.URL, proxy.ProviderNameDeepSeek: upstream.URL, proxy.ProviderNameGemini: upstream.URL, proxy.ProviderNameDashScope: upstream.URL}
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{Endpoints: providerEndpointOverrides(baseURLs, nil)}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()

	const openAIModel = `"openai/gpt-6.2-sol"`
	const sonnetModel = `"anthropic/claude-sonnet-4-6"`
	const fableModel = `"anthropic/claude-fable-5-1"`
	const userMessage = `{"role":"user","content":"answer"}`
	const assistantTool = `{"role":"assistant","content":[{"type":"tool_use","id":"tool_hit","name":"lookup","input":{"query":"q"}}]}`
	const toolResult = `{"role":"user","content":[{"type":"tool_result","tool_use_id":"tool_hit"}]}`
	const validImageMessage = `{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII="}}]}`
	const schemaConfig = `,"output_config":{"format":{"type":"json_schema","schema":{"type":"object","properties":{"answer":{"type":"string"}},"required":["answer"],"additionalProperties":false}}}`
	for _, scenario := range []struct {
		name, model, extra, messages string
	}{
		{"invalid system content", openAIModel, `,"system":[{"type":"image","text":"a"}]`, userMessage},
		{"blank system text", openAIModel, `,"system":" "`, userMessage},
		{"empty system blocks", openAIModel, `,"system":[]`, userMessage},
		{"empty user text", openAIModel, "", `{"role":"user","content":""}`},
		{"missing user", openAIModel, "", `{"role":"assistant","content":"answer"}`},
		{"unknown discriminator type", openAIModel, "", `{"role":"user","content":[{"type":1}]}`},
		{"non-array content", openAIModel, "", `{"role":"user","content":{}}`},
		{"unsupported output format", openAIModel, `,"output_config":{"format":{"type":"json"}}`, userMessage},
		{"invalid JSON schema", openAIModel, `,"output_config":{"format":{"type":"json_schema","schema":true}}`, userMessage},
		{"invalid JSON schema keyword value", openAIModel, `,"output_config":{"format":{"type":"json_schema","schema":{"type":123}}}`, userMessage},
		{"schema unavailable", `"deepseek/deepseek-flash"`, schemaConfig, userMessage},
		{"image with text-only schema route", `"dashscope/qwen3.8-flash"`, schemaConfig, validImageMessage},
		{"unsupported effort enum", openAIModel, `,"output_config":{"effort":"minimal"}`, userMessage},
		{"reasoning not declared", sonnetModel, `,"output_config":{"effort":"medium"}`, userMessage},
		{"samplers incompatible", sonnetModel, `,"temperature":0,"top_p":1`, userMessage},
		{"sampler outside range", sonnetModel, `,"top_k":-1`, userMessage},
		{"empty stop list", sonnetModel, `,"stop_sequences":[]`, userMessage},
		{"sampling unavailable", fableModel, `,"temperature":0.5`, userMessage},
		{"invalid tool type", openAIModel, `,"tools":[{"type":"web_search_20250305","name":"search"}]`, userMessage},
		{"empty tool type", openAIModel, `,"tools":[{"type":"","name":"search","input_schema":{"type":"object"}}]`, userMessage},
		{"name on automatic tool choice", openAIModel, `,"tools":` + anthropicTestTools + `,"tool_choice":{"type":"auto","name":""}`, userMessage},
		{"invalid tool choice", openAIModel, `,"tools":` + anthropicTestTools + `,"tool_choice":{"type":"force"}`, userMessage},
		{"none with parallel control", openAIModel, `,"tools":` + anthropicTestTools + `,"tool_choice":{"type":"none","disable_parallel_tool_use":true}`, userMessage},
		{"forced tool unavailable", fableModel, `,"tools":` + anthropicTestTools + `,"tool_choice":{"type":"tool","name":"lookup"}`, userMessage},
		{"tools and output schema", openAIModel, `,"tools":` + anthropicTestTools + `,"output_config":{"format":{"type":"json_schema","schema":{"type":"object","properties":{},"additionalProperties":false}}}`, userMessage},
		{"assistant tool result", openAIModel, "", userMessage + `,{"role":"assistant","content":[{"type":"tool_result","tool_use_id":"tool_hit"}]}`},
		{"tool result after user text", openAIModel, "", userMessage + `,` + assistantTool + `,{"role":"user","content":[{"type":"text","text":"before"},{"type":"tool_result","tool_use_id":"tool_hit"}]}`},
		{"unmatched tool result", openAIModel, "", userMessage + `,` + toolResult},
		{"malformed result block", openAIModel, "", userMessage + `,` + assistantTool + `,{"role":"user","content":[{"type":"tool_result","content":"data"}]}`},
		{"malformed result content", openAIModel, "", userMessage + `,` + assistantTool + `,{"role":"user","content":[{"type":"tool_result","tool_use_id":"tool_hit","content":{}}]}`},
		{"tool use as user", openAIModel, "", strings.Replace(assistantTool, "assistant", "user", 1)},
		{"unsupported image route", `"deepseek/deepseek-flash"`, "", `{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"aW1hZ2U="}}]}`},
		{"invalid base64 media data", sonnetModel, "", `{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"@@@"}}]}`},
		{"unsupported history", `"gemini/gemini-3.6-flash"`, "", userMessage + `,{"role":"assistant","content":"answer"}`},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			payload := fmt.Sprintf(`{"model":%s,"max_tokens":128,"messages":[%s]%s}`, scenario.model, scenario.messages, scenario.extra)
			response, body := sendAnthropicClientRequest(t, server, http.MethodPost, payload, nil)
			assertAnthropicClientError(t, response, body, 400, "invalid_request_error")
		})
	}
	if count := calls.Load(); count != 0 {
		t.Fatalf("unqualified payloads dispatched %d times", count)
	}
}
