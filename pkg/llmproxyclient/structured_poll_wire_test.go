//go:build structured_poll_wire

package llmproxyclient_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

func TestStructuredRequestRetryAfterTruncatedHTTPBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Path != llmproxycontract.StructuredRequestPath ||
			request.Header.Get(llmproxycontract.HeaderIdempotencyKey) != pollOriginalKey {
			t.Errorf("unexpected status request: %s %s", request.Method, request.URL.Path)
		}
		writer.Header().Set(pollRetryHeader, pollRetryValue)
		writer.Header().Set("Content-Length", strconv.Itoa(len(pollPendingBody)+1))
		writer.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(writer, pollPendingBody)
	}))
	t.Cleanup(server.Close)
	client := newPollTestClient(t, server.URL, server.Client())

	result, err := client.GetStructuredRequest(context.Background(), pollOriginalKey)
	var failure *llmproxyclient.HTTPFailure
	if !errors.Is(err, llmproxyclient.ErrClientHTTPFailure) || errors.As(err, &failure) || result.State != "" || result.Output != "" {
		t.Fatalf("incomplete HTTP body established an execution state: result=%+v err=%v", result, err)
	}
	now := time.Date(2026, time.November, 22, 0, 0, 0, 0, time.UTC)
	if deadline := result.RetryAfter(now); !deadline.Equal(now.Add(2 * time.Minute)) {
		t.Fatalf("retry deadline from incomplete HTTP response: %v", deadline)
	}
}
