package proxy_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"go.uber.org/zap"
)

// largePNG returns a valid PNG header image followed by random bytes of the requested total size.
func largePNG(t *testing.T, totalBytes int) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	padding := make([]byte, totalBytes-buffer.Len())
	if _, err := rand.Read(padding); err != nil {
		t.Fatal(err)
	}
	return append(buffer.Bytes(), padding...)
}

func TestV2ForwardsAnImageRequestJustBelowThirtyTwoMiBToOpenAIUnchanged(t *testing.T) {
	const thirtyTwoMiB = 32 * 1024 * 1024
	imageBytes := largePNG(t, 25_000_000)
	expectedURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(imageBytes)
	forwarded := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var payload struct {
			Input []struct {
				Content []map[string]any `json:"content"`
			} `json:"input"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil || len(payload.Input) != 1 {
			t.Errorf("upstream payload error=%v", err)
		} else {
			for _, content := range payload.Input[0].Content {
				if content["type"] == "input_image" {
					forwarded <- content["image_url"].(string)
				}
			}
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{"id":"resp_1","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"inspected"}]}],"usage":{"input_tokens":120,"output_tokens":30,"total_tokens":150}}`)
	}))
	t.Cleanup(upstream.Close)
	router, err := buildRouterWithCatalogs(t, proxy.Configuration{
		ProviderCatalog: testfixtures.ProviderCatalog(t), Endpoints: providerEndpointOverrides(map[string]string{"openai": upstream.URL}, nil),
		AssetStorePath: t.TempDir(), UpstreamCapacity: testfixtures.UpstreamCapacity(4, 8), RequestTimeoutSeconds: 120,
	}, zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"model": "gpt-6.2-sol", "messages": []any{map[string]any{
		"role": "user", "content": "inspect",
		"attachments": []any{map[string]string{"type": "image", "mime_type": "image/png", "data": base64.StdEncoding.EncodeToString(imageBytes)}},
	}}})
	if len(body) <= thirtyTwoMiB-512*1024 || len(body) > thirtyTwoMiB {
		t.Fatalf("request body=%d is not just below 32 MiB", len(body))
	}
	request := testhttp.BearerRequest(http.MethodPost, "/v2?provider=openai", bytes.NewReader(body), TestSecret)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%.300s", response.Code, response.Body.String())
	}
	select {
	case imageURL := <-forwarded:
		if imageURL != expectedURL {
			t.Fatalf("forwarded image length=%d expected=%d or bytes differ", len(imageURL), len(expectedURL))
		}
	default:
		t.Fatal("upstream received no image")
	}
}
