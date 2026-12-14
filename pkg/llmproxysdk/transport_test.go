package llmproxysdk_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
)

func TestNativeSDKRequestAndPendingResult(t *testing.T) {
	const secret = "sdk-test-secret"
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		data, err := io.ReadAll(r.Body)
		if err != nil || r.Method != "POST" || r.URL.Path != "/proxy/v2" ||
			r.URL.Query().Has("key") || r.URL.Query().Get("provider") != "gemini" ||
			r.Header.Get("Authorization") != "Bearer "+secret || r.Header.Get("Idempotency-Key") != "fixture1" ||
			r.Header.Get("Content-Type") != "application/json" ||
			string(data) != `{"messages":[{"role":"user","content":"Hi"}],"web_search":false}` {
			t.Errorf("unexpected native request: method=%s path=%s body=%q error=%v", r.Method, r.URL.Path, data, err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "3")
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"state":"in_progress"}`)
	}))
	t.Cleanup(server.Close)
	base, _ := url.Parse(server.URL + "/proxy")
	response, err := llmproxysdk.Exchange(context.Background(), server.Client(), *base, secret, "gemini", llmproxysdk.PostV2Messages, llmproxysdk.Request{
		Headers:     http.Header{"Idempotency-Key": {"fixture1"}},
		ContentType: "application/json",
		Body:        []byte(`{"messages":[{"role":"user","content":"Hi"}],"web_search":false}`),
	})
	if err != nil || response.Status != http.StatusAccepted || response.Headers.Get("Retry-After") != "3" || !response.Pending() || requests.Load() != 1 {
		t.Fatalf("pending result=%+v err=%v requests=%d", response, err, requests.Load())
	}
}

func TestSDKUploadForwardsNewMediaType(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != "sample" || r.Header.Get("Content-Type") != "audio/x-future" {
			t.Errorf("body=%q type=%q err=%v", body, r.Header.Get("Content-Type"), err)
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"code":"asset_invalid"}}`)
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	_, err := llmproxysdk.Exchange(t.Context(), server.Client(), *base, "secret", "", llmproxysdk.UploadTenantAsset, llmproxysdk.Request{
		Body: []byte("sample"), ContentType: "audio/x-future",
	})
	var failure *llmproxysdk.HTTPError
	if !errors.As(err, &failure) || failure.Status != http.StatusBadRequest || failure.Code != "asset_invalid" {
		t.Fatalf("expected API rejection, got %v", err)
	}
}

func TestSDKMediaForwardingKeepsTransportRequirements(t *testing.T) {
	for _, request := range []llmproxysdk.Request{
		{ContentType: "audio/x-future"},
		{Body: []byte("sample")},
		{ContentType: "audio/wav\r\nX-Extra: value", Body: []byte("sample")},
	} {
		_, err := llmproxysdk.Exchange(t.Context(), nil, url.URL{}, "secret", "", llmproxysdk.UploadTenantAsset, request)
		if !errors.Is(err, llmproxysdk.ErrInvalidRequest) {
			t.Fatalf("expected invalid upload request, got %v", err)
		}
	}
	_, err := llmproxysdk.Exchange(t.Context(), nil, url.URL{}, "secret", "", llmproxysdk.PostV2Messages, llmproxysdk.Request{
		ContentType: "audio/x-future", Body: []byte("sample"),
	})
	if !errors.Is(err, llmproxysdk.ErrInvalidRequest) {
		t.Fatalf("expected a JSON body requirement, got %v", err)
	}
}

func TestSDKResponseIntegrityAndRedirect(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/model/v1/assets/asset-a/content" ||
			r.Header.Get("Authorization") != "Bearer sdk-test-secret" || r.URL.RawQuery != "" {
			t.Errorf("unexpected asset exchange at %s", r.URL.Path)
		}
		w.Header().Set("Location", "/untrusted")
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(server.Close)
	base, _ := url.Parse(server.URL)
	response, err := llmproxysdk.Exchange(context.Background(), server.Client(), *base, "sdk-test-secret", "", llmproxysdk.DownloadTenantAsset, llmproxysdk.Request{
		Path: map[string]string{"asset_id": "asset-a"},
	})
	var failure *llmproxysdk.HTTPError
	if !errors.As(err, &failure) || response.Status != http.StatusFound || failure.Status != response.Status ||
		strings.Contains(err.Error(), "sdk-test-secret") || requests.Load() != 1 {
		t.Fatalf("redirect result=%+v err=%v requests=%d", response, err, requests.Load())
	}
}

func TestSDKRejectsTransportFieldsBeforeHTTP(t *testing.T) {
	base, _ := url.Parse("http://example.test")
	for _, request := range []llmproxysdk.Request{
		{},
		{Path: map[string]string{"asset_id": "../escape"}},
		{Path: map[string]string{"asset_id": "asset-a"}, Query: url.Values{"key": {"override"}}},
		{Path: map[string]string{"asset_id": "asset-a"}, Headers: http.Header{"Authorization": {"override"}}},
		{Path: map[string]string{"asset_id": "asset-a"}, ContentType: "application/json", Body: []byte("{}")},
	} {
		_, err := llmproxysdk.Exchange(context.Background(), nil, *base, "sdk-test-secret", "", llmproxysdk.DownloadTenantAsset, request)
		if !errors.Is(err, llmproxysdk.ErrInvalidRequest) {
			t.Errorf("request=%+v accepted or failed late: %v", request, err)
		}
	}
}
