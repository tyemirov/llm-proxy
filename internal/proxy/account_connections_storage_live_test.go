package proxy_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"go.uber.org/zap"
)

// TestAccountConnectionResponseStorageLive consumes OpenAI credits for key
// verification and three small background Responses using a disposable tenant.
func TestAccountConnectionResponseStorageLive(t *testing.T) {
	if os.Getenv("LLM_PROXY_LIVE_OPENAI_RESPONSE_STORAGE") != "true" {
		t.Skip("explicit paid OpenAI storage qualification required")
	}
	key := os.Getenv("OPENAI_API_KEY")
	if key == "" {
		t.Fatal("OPENAI_API_KEY is required")
	}
	type receipt struct {
		Status string `json:"status"`
		Store  *bool  `json:"store"`
		Usage  struct {
			TotalTokens int `json:"total_tokens"`
		} `json:"usage"`
		polled bool
	}
	var mutex sync.Mutex
	var receipts []receipt
	client := &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	original := proxy.HTTPClient
	t.Cleanup(func() { proxy.HTTPClient = original })
	proxy.HTTPClient = coverageHTTPDoer(func(request *http.Request) (*http.Response, error) {
		if request.URL.Scheme != "https" || request.URL.Host != "api.openai.com" || !strings.HasPrefix(request.URL.Path, "/v1/responses") {
			return nil, errors.New("unexpected OpenAI qualification destination")
		}
		response, err := client.Do(request)
		if err != nil || response.StatusCode != http.StatusOK {
			return response, err
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			return nil, err
		}
		response.Body = io.NopCloser(bytes.NewReader(body))
		value := receipt{polled: request.Method == http.MethodGet}
		if json.Unmarshal(body, &value) == nil && value.Status == "completed" {
			mutex.Lock()
			receipts = append(receipts, value)
			mutex.Unlock()
		}
		return response, nil
	})
	catalog := testfixtures.ShippedProviderCatalog(t)
	offering := proxy.OpenAIResponseQualificationOffering(t, catalog, "none")
	configuration := managementConfigurationWithDatabasePath(proxy.Configuration{ProviderCatalog: catalog}, filepath.Join(t.TempDir(), "qualification.db"))
	configuration.RequestTimeoutSeconds = 120
	configuration.MaxRequestTimeoutSeconds = 120
	router, err := buildRouterWithCatalogs(t, configuration, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal("build OpenAI qualification proxy failed")
	}
	connection := createStorageTestConnection(t, router, key, offering.Model)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	mutex.Lock()
	receipts = nil
	mutex.Unlock()
	prompt := `{"messages":[{"role":"user","content":"Reply with exactly ORCHID and no punctuation."}],"model":"` + offering.Model + `","reasoning_effort":"none","max_tokens":128}`
	for _, scenario := range []struct {
		name   string
		query  string
		store  bool
		optOut bool
	}{
		{name: "inherited provider default", store: true},
		{name: "explicit request opt-out", query: "&store=false"},
		{name: "inherited connection opt-out", optOut: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			if scenario.optOut {
				connection.patch(t, router, false)
			}
			_, output := connection.request(t, server, "/v2?format=text/plain"+scenario.query, prompt, "", http.StatusOK)
			if strings.TrimSpace(output) != "ORCHID" {
				t.Fatal("OpenAI did not return the synthetic sentinel")
			}
			mutex.Lock()
			defer mutex.Unlock()
			if len(receipts) != 1 || receipts[0].Store == nil || *receipts[0].Store != scenario.store || receipts[0].Usage.TotalTokens <= 0 || !receipts[0].polled {
				t.Fatal("expected one paid OpenAI completion with confirmed polling and storage")
			}
			t.Logf("OpenAI completed after polling: model=%s store=%t total_tokens=%d", offering.Model, scenario.store, receipts[0].Usage.TotalTokens)
			receipts = nil
		})
		if t.Failed() {
			return
		}
	}
}
