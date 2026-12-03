package proxy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"go.uber.org/zap"
)

func TestClientProtocolsTextAndTools(t *testing.T) {
	contract, err := openapitest.Load("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+TestAPIKey {
			t.Error("upstream credential boundary")
		}
		var payload map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		if len(payload["tools"]) > 0 && !bytes.Contains(payload["input"], []byte("function_call_output")) {
			io.WriteString(w, `{"id":"private-id","status":"completed","output":[{"type":"function_call","call_id":"call_1","name":"read_file","arguments":"{\"path\":\"hello.txt\"}"}],"usage":{"input_tokens":10,"output_tokens":3,"total_tokens":13}}`)
			return
		}
		io.WriteString(w, `{"id":"private-id","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hello client"}]}],"usage":{"input_tokens":10,"output_tokens":3,"total_tokens":13}}`)
	}))
	defer upstream.Close()
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{Endpoints: providerEndpointOverrides(map[string]string{proxy.ProviderNameOpenAI: upstream.URL}, nil)}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()
	for _, test := range []struct{ path, body, want string }{
		{"/v1/models", "", `"openai/`},
		{"/v1/chat/completions", `{"model":"openai/gpt-5.6","messages":[{"role":"user","content":"hello"}]}`, `"chat.completion"`},
		{"/v1/responses", `{"model":"openai/gpt-5.6","input":"hello","store":false}`, `"output_text"`},
		{"/v1/chat/completions", `{"model":"openai/gpt-5.6","messages":[{"role":"user","content":"read"}],"tools":[{"type":"function","function":{"name":"read_file","parameters":{"type":"object","properties":{"path":{"type":"string"}},"required":["path"],"additionalProperties":false}}}]}`, `"tool_calls"`},
		{"/v1/responses", `{"model":"openai/gpt-5.6","input":"read","tools":[{"type":"function","name":"read_file","parameters":{"type":"object","properties":{"path":{"type":"string"}},"required":["path"],"additionalProperties":false}}]}`, `"function_call"`},
		{"/v1/chat/completions", `{"model":"openai/gpt-5.6","messages":[{"role":"user","content":"hello"}],"stream":true}`, "data: [DONE]"},
		{"/v1/responses", `{"model":"openai/gpt-5.6","input":"hello","stream":true}`, "event: response.completed"},
	} {
		t.Run(test.path+test.want, func(t *testing.T) {
			method := http.MethodPost
			if test.body == "" {
				method = http.MethodGet
			}
			req, _ := http.NewRequest(method, server.URL+test.path, strings.NewReader(test.body))
			req.Header.Set("Authorization", "Bearer "+TestSecret)
			req.Header.Set("Content-Type", "application/json")
			response, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			data, _ := io.ReadAll(response.Body)
			response.Body.Close()
			if err := contract.ValidateRequest(test.path, method, req, []byte(test.body)); err != nil {
				t.Fatal(err)
			}
			if err := contract.ValidateResponse(test.path, method, response.StatusCode, response.Header, data); err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusOK || !strings.Contains(string(data), test.want) {
				t.Fatalf("status=%d body=%s", response.StatusCode, data)
			}
			if bytes.Contains(data, []byte("private-id")) {
				t.Fatal("upstream identifier exposed")
			}
		})
	}
}

func TestClientProtocolsOpenAISDK(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+TestAPIKey {
			t.Error("tenant credential reached provider")
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "transcriptions") {
			io.WriteString(w, `{"text":"fixture transcription"}`)
			return
		}
		var payload map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if len(payload["tools"]) > 0 && !bytes.Contains(payload["input"], []byte("function_call_output")) {
			io.WriteString(w, `{"id":"private-id","status":"completed","output":[{"type":"function_call","call_id":"call_1","name":"read_file","arguments":"{\"path\":\"hello.txt\"}"}],"usage":{"input_tokens":10,"output_tokens":3,"total_tokens":13}}`)
			return
		}
		io.WriteString(w, `{"id":"private-id","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hello client"}]}],"usage":{"input_tokens":10,"output_tokens":3,"total_tokens":13}}`)
	}))
	defer upstream.Close()
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{Endpoints: providerEndpointOverrides(map[string]string{proxy.ProviderNameOpenAI: upstream.URL}, map[string]map[string]string{proxy.ProviderNameOpenAI: {"dictation": upstream.URL + "/audio/transcriptions"}})}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()
	script, err := filepath.Abs("../../tests/client-protocols/openai-sdk.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("node", script)
	command.Env = append(os.Environ(), "PROTOCOL_BASE_URL="+server.URL+"/v1", "PROTOCOL_TENANT_KEY="+TestSecret)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("OpenAI SDK: %v\n%s", err, output)
	}
	exerciseNativeClients(t, server)
}

func exerciseNativeClients(t *testing.T, server *httptest.Server) {
	t.Helper()
	config, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{BaseURL: server.URL, Secret: TestSecret, Provider: "openai"})
	if err != nil {
		t.Fatal(err)
	}
	client, err := llmproxyclient.NewClient(config, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := client.GetPublicCapabilities(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	foundTools := false
	for _, offering := range catalog.Offerings {
		if offering.Provider == "openai" && offering.Model == "gpt-5.6" {
			for _, capability := range offering.Capabilities {
				foundTools = foundTools || capability == "caller_tools"
			}
		}
	}
	if !foundTools {
		t.Fatal("native client lost the caller tool capability")
	}
	declarations := []llmproxyclient.FunctionDeclaration{{Name: "read_file", Parameters: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"],"additionalProperties":false}`)}}
	messages := []llmproxyclient.MessageInput{{Role: "user", Content: "Read fixture"}}
	parallel := false
	request, err := llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{Messages: messages, Model: "gpt-5.6", Tools: declarations, ToolChoice: &llmproxyclient.ToolChoice{Mode: "function", Name: "read_file"}, ParallelToolCalls: &parallel})
	if err != nil {
		t.Fatal(err)
	}
	body, err := client.PostMessages(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Type  string                        `json:"type"`
		Calls []llmproxyclient.FunctionCall `json:"tool_calls"`
	}
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatal(err)
	}
	if result.Type != "tool_calls" || len(result.Calls) != 1 {
		t.Fatalf("result=%s", body)
	}
	messages = append(messages, llmproxyclient.MessageInput{Role: "assistant", ToolCalls: result.Calls}, llmproxyclient.MessageInput{Role: "tool", Content: "fixture read complete", ToolCallID: result.Calls[0].ID})
	request, err = llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{Messages: messages, Model: "gpt-5.6", Tools: declarations})
	if err != nil {
		t.Fatal(err)
	}
	body, err = client.PostMessages(context.Background(), request)
	if err != nil || body != "hello client" {
		t.Fatalf("native round trip: %v %s", err, body)
	}
	script, _ := filepath.Abs("../../tests/client-protocols/native-python.py")
	pythonPath, _ := filepath.Abs("../../python")
	command := exec.Command("python3", script)
	command.Env = append(os.Environ(), "PYTHONPATH="+pythonPath, "PROTOCOL_BASE_URL="+server.URL, "PROTOCOL_TENANT_KEY="+TestSecret)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("native Python: %v\n%s", err, output)
	}
}
