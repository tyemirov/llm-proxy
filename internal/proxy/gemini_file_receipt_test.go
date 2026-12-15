package proxy_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestGeminiFileReceiptFailureIsPrivate(t *testing.T) {
	recording := audioMP4Fixture(t, "voice.m4a")
	schema := testfixtures.ProviderCatalog(t).Schema()
	for _, provider := range schema.Providers {
		for _, offering := range provider.Offerings {
			if provider.ID == proxy.ProviderNameGemini && offering.Model == proxy.ModelNameGemini38Flash {
				for _, limit := range offering.MediaLimits {
					if limit.ID == proxy.CatalogMediaLimitIDInlineRequestBytes {
						*limit.Value = 256
					}
				}
			}
		}
	}
	catalog, err := proxy.NewProviderCatalog(schema)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, code       string
		async            bool
		uploads, deletes int32
	}{
		{"wrong digest", "digest_mismatch", false, 1, 0},
		{"malformed", "response", true, 1, 0},
		{"failed", "state", false, 1, 1},
		{"second rejected", "digest_mismatch", true, 2, 1},
		{"resource swap", "identity", true, 1, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			const key = "file:private-receipt"
			var uploads, deletes, interactions atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				file := func(id, state, digest string) string {
					return fmt.Sprintf(`{"name":"files/%s","mimeType":"audio/m4a","sizeBytes":"%d","sha256Hash":"%s","uri":"http://%s/files/%s","state":"%s"}`, id, len(recording), digest, r.Host, id, state)
				}
				switch r.Method + " " + r.URL.Path {
				case "POST /upload/v1beta/files":
					w.Header().Set("X-Goog-Upload-URL", "http://"+r.Host+"/upload-session")
				case "POST /upload-session":
					number := uploads.Add(1)
					state, digest := "ACTIVE", mediaSHA256Base64(recording)
					switch {
					case test.name == "malformed":
						_, _ = w.Write([]byte("{private-malformed"))
						return
					case test.name == "failed":
						state = "FAILED"
					case test.name == "resource swap":
						state = "PROCESSING"
					case test.name == "wrong digest" || number == 2:
						digest = mediaSHA256Base64([]byte("different"))
					}
					_, _ = fmt.Fprintf(w, `{"file":%s}`, file(fmt.Sprintf("private-upload-%d", number), state, digest))
				case "GET /files/private-upload-1":
					_, _ = w.Write([]byte(file("private-swap", "ACTIVE", mediaSHA256Base64(recording))))
				case "DELETE /files/private-upload-1":
					deletes.Add(1)
					w.WriteHeader(http.StatusNoContent)
				case "POST /interactions":
					interactions.Add(1)
					writeGeminiCompletedResponse(w)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer upstream.Close()

			core, logs := observer.New(zap.DebugLevel)
			tenant := proxy.StandardManagedTenantTestConfiguration(TestSecret)
			tenant.Defaults.Provider, tenant.Defaults.Model = proxy.ProviderNameGemini, proxy.ModelNameGemini38Flash
			router, err := buildRouterWithManagedTenant(t, proxy.Configuration{
				UpstreamCapacity: testfixtures.UpstreamCapacity(1, 2), RequestTimeoutSeconds: TestTimeout,
				Endpoints: providerEndpoints(upstream.URL, proxy.ProviderNameGemini), ProviderCatalog: catalog,
				AssetStorePath: t.TempDir(), AssetRetentionSeconds: 3600,
			}, zap.New(core).Sugar(), tenant)
			if err != nil {
				t.Fatal(err)
			}
			var attachments []map[string]any
			for range test.uploads {
				attachments = append(attachments, messageMediaPayload("audio", "audio/mp4", recording))
			}
			body, _ := json.Marshal(map[string]any{
				"messages": []any{map[string]any{"role": "user", "content": "private-prompt", "attachments": attachments}},
				"model":    proxy.ModelNameGemini38Flash, "structured_output": map[string]any{"schema": json.RawMessage(structuredDecisionSchema)},
			})
			request := testhttp.BearerRequest(http.MethodPost, "/v2", bytes.NewReader(body), TestSecret)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
			if test.async {
				request.Header.Set(llmproxycontract.HeaderPrefer, llmproxycontract.PreferenceRespondAsync)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			requestID := response.Header().Get(llmproxycontract.HeaderRequestID)
			if test.async {
				if response.Code != http.StatusAccepted {
					t.Fatalf("admission status=%d body=%s", response.Code, response.Body)
				}
				deadline := time.Now().Add(3 * time.Second)
				for response.Code == http.StatusAccepted && time.Now().Before(deadline) {
					time.Sleep(10 * time.Millisecond)
					read := testhttp.BearerRequest(http.MethodGet, "/v2/requests", nil, TestSecret)
					read.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
					response = httptest.NewRecorder()
					router.ServeHTTP(response, read)
				}
				if response.Header().Get(llmproxycontract.HeaderStructuredRequestState) != "failed" {
					t.Fatalf("expected failed request: %s", response.Body)
				}
			}
			if response.Code != http.StatusBadGateway || !strings.Contains(response.Body.String(), llmproxycontract.ErrorCodeProviderError) || strings.Contains(response.Body.String(), "gemini_file.") || response.Header().Get(llmproxycontract.HeaderRetryAllowed) != "" {
				t.Fatalf("status=%d body=%s", response.Code, response.Body)
			}
			if uploads.Load() != test.uploads || deletes.Load() != test.deletes || interactions.Load() != 0 {
				t.Fatalf("uploads=%d deletes=%d interactions=%d", uploads.Load(), deletes.Load(), interactions.Load())
			}
			entries := logs.FilterMessage("provider failure").All()
			if len(entries) != 1 {
				t.Fatalf("failure entries=%d", len(entries))
			}
			fields := entries[0].ContextMap()
			codes, _ := json.Marshal(fields["provider_error_codes"])
			if requestID == "" || fields["request_id"] != requestID || fields["retryable"] != false || string(codes) != `["gemini_file.`+test.code+`"]` {
				t.Fatalf("incorrect private receipt classification: %s", codes)
			}
			for _, entry := range logs.All() {
				encoded, _ := json.Marshal(entry.ContextMap())
				for _, marker := range []string{"private-upload", "private-swap", "private-prompt", "private-malformed", mediaSHA256Base64(recording), mediaSHA256Base64([]byte("different"))} {
					if strings.Contains(entry.Message+string(encoded)+response.Body.String(), marker) {
						t.Fatal("private file metadata or prompt escaped")
					}
				}
			}
		})
	}
}
