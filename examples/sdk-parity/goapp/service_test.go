package goapp_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tyemirov/llm-proxy/examples/sdk-parity/goapp"
)

func TestGoSDKReferenceHonorsHostConfiguration(t *testing.T) {
	for _, provider := range []string{"", "openai"} {
		t.Run("provider="+provider, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v2" || r.URL.Query().Has("key") || r.URL.Query().Get("provider") != provider ||
					r.Header.Get("Authorization") != "Bearer local-fixture" || r.Header.Get("X-LLM-Proxy-Request-Timeout-Seconds") != "20" {
					t.Error("the installed SDK did not apply the configured route, credential, and budget")
				}
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || (provider == "openai" && payload["model"] != "exact-model") ||
					(provider == "" && payload["model"] != nil) {
					t.Errorf("unexpected SDK request: %v", err)
				}
				w.Header().Set("X-LLM-Proxy-Request-ID", "resolved-request")
				w.Header().Set("X-LLM-Proxy-Resolved-Provider", "openai")
				w.Header().Set("X-LLM-Proxy-Resolved-Model", "exact-model")
				w.Header().Set("X-LLM-Proxy-Completion-State", "completed")
				_, _ = io.WriteString(w, "fixture result")
			}))
			t.Cleanup(server.Close)
			config := goapp.Configuration{BaseURL: server.URL, Secret: "local-fixture", Provider: provider, RequestTimeoutSeconds: 20}
			if provider != "" {
				config.Model = "exact-model"
			}
			service, err := goapp.New(config, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			result, err := service.Complete(t.Context(), "fixture input")
			metadata := result.Metadata()
			if err != nil || result.Text() != "fixture result" || metadata == nil || metadata.RequestID != "resolved-request" || metadata.InputTokens != nil {
				t.Fatalf("reference completion failed: metadata=%+v error=%v", metadata, err)
			}
		})
	}
	if _, err := goapp.New(goapp.Configuration{BaseURL: "http://localhost", Secret: "local-fixture"}, http.DefaultClient); err == nil {
		t.Fatal("startup accepted a missing request budget")
	}
}
