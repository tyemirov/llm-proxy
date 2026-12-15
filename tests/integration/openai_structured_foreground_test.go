package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// A foreground Responses call holds the only upstream slot while the proxy
// accepts another structured job and serves reads for both original keys.
func TestIntegrationOpenAIUpstreamCapacityStructuredForeground(t *testing.T) {
	started, queued, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var calls, active atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		call := calls.Add(1)
		if active.Add(1) > 1 {
			t.Error("foreground calls exceeded the single upstream slot")
		}
		defer active.Add(-1)
		var payload map[string]any
		if request.Method != http.MethodPost || request.URL.Path != integrationResponsesPath ||
			json.NewDecoder(request.Body).Decode(&payload) != nil || payload["background"] != false {
			t.Errorf("unexpected OpenAI request %s %s background=%v", request.Method, request.URL.Path, payload["background"])
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		if call == 1 {
			close(started)
			select {
			case <-release:
			case <-request.Context().Done():
				return
			}
		}
		writer.Header().Set("Content-Type", contentTypeJSON)
		_, _ = fmt.Fprintf(writer, `{"id":"resp_%d","status":"completed","output_text":"{\"job\":%d}"}`, call, call)
	}))
	defer upstream.Close()

	core, logs := observer.New(zap.InfoLevel)
	markQueued := sync.OnceFunc(func() { close(queued) })
	logger := zap.New(core, zap.Hooks(func(entry zapcore.Entry) error {
		if entry.Message == "upstream HTTP admission" && logs.FilterField(zap.String("decision", "capacity_wait")).Len() > 0 {
			markQueued()
		}
		return nil
	}))
	endpoints := proxy.NewEndpoints()
	endpoints.SetResponsesURL(upstream.URL + integrationResponsesPath)
	router, err := buildIntegrationRouter(t, proxy.Configuration{
		Endpoints: endpoints, UpstreamCapacity: testfixtures.UpstreamCapacity(1, 1),
		AssetStorePath: t.TempDir(), AssetRetentionSeconds: 3600, RequestTimeoutSeconds: 15,
	}, logger.Sugar())
	if err != nil {
		t.Fatal(err)
	}
	application := httptest.NewServer(router)
	defer application.Close()
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	send := func(method, key string) (int, []byte) {
		t.Helper()
		path := "/v2/requests"
		var body io.Reader
		if method == http.MethodPost {
			path = "/v2"
			body = strings.NewReader(`{"model":"gpt-6.2-sol","messages":[{"role":"user","content":"capacity"}],
				"structured_output":{"schema":{"type":"object","additionalProperties":false,"required":["job"],"properties":{"job":{"type":"integer"}}}}}`)
		}
		request, err := testhttp.NewBearerRequest(method, application.URL+path, body, serviceSecretValue)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
		if method == http.MethodPost {
			request.Header.Set("Content-Type", contentTypeJSON)
			request.Header.Set(llmproxycontract.HeaderPrefer, llmproxycontract.PreferenceRespondAsync)
			request.Header.Set(llmproxycontract.HeaderExecutionMode, "foreground")
		}
		response, err := application.Client().Do(request.WithContext(ctx))
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		result, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		if method == http.MethodPost && response.Header.Get(llmproxycontract.HeaderPreferenceApplied) != llmproxycontract.PreferenceRespondAsync {
			t.Fatalf("async preference missing for %s: status=%d body=%s", key, response.StatusCode, result)
		}
		return response.StatusCode, result
	}

	keys := []string{"capacity:active", "capacity:queued"}
	for index, signal := range []<-chan struct{}{started, queued} {
		if status, body := send(http.MethodPost, keys[index]); status != http.StatusAccepted {
			t.Fatalf("submit %s: status=%d body=%s", keys[index], status, body)
		}
		select {
		case <-signal:
		case <-ctx.Done():
			t.Fatalf("waiting for %s, provider calls=%d", keys[index], calls.Load())
		}
	}
	for _, key := range keys {
		if status, body := send(http.MethodGet, key); status != http.StatusAccepted {
			t.Fatalf("pending %s: status=%d body=%s", key, status, body)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("provider calls before release=%d, want 1", calls.Load())
	}
	unblock()
	polls := time.NewTicker(10 * time.Millisecond)
	defer polls.Stop()
	for index, key := range keys {
		status, body := send(http.MethodGet, key)
		for status == http.StatusAccepted {
			<-polls.C
			status, body = send(http.MethodGet, key)
		}
		var result struct{ Job int }
		if status != http.StatusOK || json.Unmarshal(body, &result) != nil || result.Job != index+1 {
			t.Fatalf("result %s: status=%d body=%s", key, status, body)
		}
	}
	if calls.Load() != int32(len(keys)) {
		t.Fatalf("OpenAI requests=%d, want one POST per key", calls.Load())
	}
}
