//go:build opencode_acceptance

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
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"go.uber.org/zap"
)

func TestClientProtocolsOpenCode(t *testing.T) {
	for _, protocol := range []struct{ label, path string }{{"chat", "/v1/chat/completions"}, {"responses", "/v1/responses"}} {
		t.Run(protocol.label, func(t *testing.T) {
			directory, directoryError := filepath.EvalSymlinks(t.TempDir())
			if directoryError != nil {
				t.Fatal(directoryError)
			}
			fixture := filepath.Join(directory, "fixture.txt")
			if err := os.WriteFile(fixture, []byte("fixture read complete"), 0o644); err != nil {
				t.Fatal(err)
			}
			var observedResult atomic.Bool
			var observedProtocol atomic.Bool
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer "+TestAPIKey {
					t.Error("provider authentication")
				}
				var payload struct {
					Input json.RawMessage `json:"input"`
					Tools []struct {
						Name string `json:"name"`
					} `json:"tools"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Error(err)
				}
				w.Header().Set("Content-Type", "application/json")
				if bytes.Contains(payload.Input, []byte("function_call_output")) && bytes.Contains(payload.Input, []byte("fixture read complete")) {
					observedResult.Store(true)
				}
				hasRead := false
				for _, tool := range payload.Tools {
					if tool.Name == "read" {
						hasRead = true
					}
				}
				if hasRead && !observedResult.Load() {
					args, _ := json.Marshal(map[string]string{"filePath": fixture})
					body, _ := json.Marshal(map[string]any{"id": "private-id", "status": "completed", "output": []any{map[string]any{"type": "function_call", "call_id": "call_read", "name": "read", "arguments": string(args)}}, "usage": map[string]int{"input_tokens": 10, "output_tokens": 3, "total_tokens": 13}})
					w.Write(body)
					return
				}
				io.WriteString(w, `{"id":"private-id","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Fixture verified."}]}],"usage":{"input_tokens":10,"output_tokens":3,"total_tokens":13}}`)
			}))
			defer upstream.Close()
			router, err := buildRouterWithCatalogs(t, proxy.Configuration{Endpoints: providerEndpointOverrides(map[string]string{proxy.ProviderNameOpenAI: upstream.URL}, nil)}, zap.NewNop().Sugar())
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == protocol.path && r.Header.Get("Authorization") == "Bearer "+TestSecret {
					observedProtocol.Store(true)
				}
				router.ServeHTTP(w, r)
			}))
			defer server.Close()

			exampleName := "chat-completions.json"
			if protocol.label == "responses" {
				exampleName = "responses.json"
			}
			example, err := os.ReadFile("../../examples/opencode/" + exampleName)
			if err != nil {
				t.Fatal(err)
			}
			var config map[string]any
			if err := json.Unmarshal(example, &config); err != nil {
				t.Fatal(err)
			}
			config["small_model"] = config["model"]
			config["enabled_providers"] = []string{"llmproxy"}
			config["share"] = "disabled"
			config["autoupdate"] = false
			config["permission"] = map[string]any{"*": "deny", "read": "allow", "external_directory": map[string]string{directory + "/*": "allow"}}
			config["provider"].(map[string]any)["llmproxy"].(map[string]any)["options"].(map[string]any)["baseURL"] = server.URL + "/v1"

			encoded, _ := json.Marshal(config)
			configPath := filepath.Join(directory, "opencode.json")
			if err := os.WriteFile(configPath, encoded, 0o644); err != nil {
				t.Fatal(err)
			}
			platform := runtime.GOOS
			architecture := runtime.GOARCH
			if architecture == "amd64" {
				architecture = "x64"
			}
			binary, err := filepath.Abs("../../node_modules/opencode-" + platform + "-" + architecture + "/bin/opencode")
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, binary, "--print-logs", "run", "--dir", directory, "--pure", "--format", "json", "--title", "Protocol fixture", "Read fixture.txt using the read tool and report its contents.")
			command.Dir = directory
			command.Env = append(os.Environ(),
				"PWD="+directory,
				"LLM_PROXY_CLIENT_KEY="+TestSecret,
				"OPENCODE_CONFIG="+configPath,
				"XDG_CONFIG_HOME="+filepath.Join(directory, "config"),
				"XDG_DATA_HOME="+filepath.Join(directory, "data"),
				"XDG_CACHE_HOME="+filepath.Join(directory, "cache"),
				"XDG_STATE_HOME="+filepath.Join(directory, "state"),
				"OPENCODE_DISABLE_AUTOUPDATE=true",
				"OPENCODE_DISABLE_MODELS_FETCH=true",
				"OPENCODE_DISABLE_DEFAULT_PLUGINS=true",
				"npm_config_offline=true",
				"npm_config_cache="+filepath.Join(directory, "npm-cache"),
			)
			output, err := command.CombinedOutput()
			if err != nil || !observedResult.Load() || !observedProtocol.Load() {
				t.Fatalf("OpenCode process=%v context=%v protocol=%v result=%v\n%s",
					err, ctx.Err(), observedProtocol.Load(), observedResult.Load(),
					strings.ReplaceAll(string(output), TestSecret, "[REDACTED]"))
			}
		})
	}
}
