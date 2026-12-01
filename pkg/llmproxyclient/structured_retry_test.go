package llmproxyclient_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

const structuredReadTestRetryLimit = 3

func TestStructuredReadRetryOptIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var methods []string
		transport := pollTestDoer(func(request *http.Request) *http.Response {
			methods = append(methods, request.Method)
			return pollTestResponse(http.StatusTooManyRequests, pollRetryValue, "")
		})
		client := newPollTestClient(t, pollTestBaseURL, transport)
		if _, err := client.GetStructuredRequest(t.Context(), pollOriginalKey); !errors.Is(err, llmproxyclient.ErrClientHTTPFailure) {
			t.Fatalf("default read error = %v", err)
		}
		input := llmproxyclient.ConfigInput{
			BaseURL:             pollTestBaseURL,
			StructuredReadRetry: llmproxyclient.RetryPolicy{MaxRetries: 1},
		}
		retrying := newPollTestClientWithConfig(t, input, transport)
		request, err := llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{
			Messages:       []llmproxyclient.MessageInput{{Role: "user", Content: "controlled prompt"}},
			IdempotencyKey: pollOriginalKey,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := retrying.PostMessages(t.Context(), request); !errors.Is(err, llmproxyclient.ErrClientHTTPFailure) {
			t.Fatalf("submission error = %v", err)
		}
		if want := []string{http.MethodGet, http.MethodPost}; !slices.Equal(methods, want) {
			t.Fatalf("requests = %v, want %v", methods, want)
		}
	})
}

func TestStructuredReadRetryLimitAndBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var attempts []time.Duration
		input := llmproxyclient.ConfigInput{
			BaseURL:             pollTestBaseURL,
			StructuredReadRetry: llmproxyclient.RetryPolicy{MaxRetries: structuredReadTestRetryLimit},
		}
		client := newPollTestClientWithConfig(t, input, pollTestDoer(func(request *http.Request) *http.Response {
			if request.Method != http.MethodGet || request.URL.Path != llmproxycontract.StructuredRequestPath ||
				request.Header.Get(llmproxycontract.HeaderIdempotencyKey) != pollOriginalKey {
				t.Fatal("a retry changed the original status read")
			}
			attempts = append(attempts, time.Since(start))
			if len(attempts) == 1 {
				return pollTestResponse(http.StatusTooManyRequests, pollRetryValue, "")
			}
			return pollTestResponse(http.StatusServiceUnavailable, "", "")
		}))
		_, err := client.GetStructuredRequest(t.Context(), pollOriginalKey)
		var failure *llmproxyclient.HTTPFailure
		if !errors.As(err, &failure) || failure.StatusCode() != http.StatusServiceUnavailable {
			t.Fatalf("exhausted read should return the last HTTP failure, got %v", err)
		}
		want := []time.Duration{0, 120 * time.Second, 140 * time.Second, 180 * time.Second}
		if !slices.Equal(attempts, want) {
			t.Fatalf("attempt times = %v, want %v", attempts, want)
		}
	})
}

func TestStructuredReadRetryStopsOnValidPending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		policy := llmproxyclient.RetryPolicy{MaxRetries: structuredReadTestRetryLimit}
		input := llmproxyclient.ConfigInput{BaseURL: pollTestBaseURL, StructuredReadRetry: policy}
		client := newPollTestClientWithConfig(t, input, pollTestDoer(func(_ *http.Request) *http.Response {
			calls++
			if calls == 1 {
				return pollTestResponse(http.StatusNotFound, "", structuredRetryErrorBody(llmproxycontract.ErrorCodeStructuredRequestNotFound))
			}
			return pollTestResponse(http.StatusAccepted, pollRetryValue, pollPendingBody)
		}))
		result, err := client.GetStructuredRequest(t.Context(), pollOriginalKey)
		if err != nil || result.State != "dispatched" || calls != 2 {
			t.Fatalf("pending state = %q, reads = %d, error = %v", result.State, calls, err)
		}
		now := time.Now()
		if decision := policy.AfterStructuredRead(now, 2, result, err); decision.ConsecutiveFailures != 0 ||
			!decision.NextRetryAt.IsZero() || !result.RetryAfter(now).Equal(now.Add(2*time.Minute)) {
			t.Fatalf("pending response did not reset read failures and retain its poll time: %+v", decision)
		}
	})
}

func TestStructuredReadRetryCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		input := llmproxyclient.ConfigInput{
			BaseURL:             pollTestBaseURL,
			StructuredReadRetry: llmproxyclient.RetryPolicy{MaxRetries: structuredReadTestRetryLimit},
		}
		client := newPollTestClientWithConfig(t, input, pollTestDoer(func(_ *http.Request) *http.Response {
			calls++
			return pollTestResponse(http.StatusTooManyRequests, pollRetryValue, "")
		}))

		cancelled, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := client.GetStructuredRequest(cancelled, pollOriginalKey); !errors.Is(err, context.Canceled) || calls != 0 {
			t.Fatalf("canceled context produced %d reads and error %v", calls, err)
		}

		waiting, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := client.GetStructuredRequest(waiting, pollOriginalKey); !errors.Is(err, context.DeadlineExceeded) || calls != 1 {
			t.Fatalf("deadline during backoff produced %d reads and error %v", calls, err)
		}
	})
}

func TestStructuredReadRetryDecision(t *testing.T) {
	now := time.Date(2026, time.November, 30, 0, 0, 0, 0, time.UTC)
	policy := llmproxyclient.RetryPolicy{MaxRetries: structuredReadTestRetryLimit}
	for _, example := range []struct {
		name      string
		status    int
		proxyCode string
		wantRetry bool
	}{
		{name: "transport or response read failure", wantRetry: true},
		{name: "timed out", status: http.StatusRequestTimeout, wantRetry: true},
		{name: "ingress throttle", status: http.StatusTooManyRequests, wantRetry: true},
		{name: "proxy unavailable", status: http.StatusBadGateway, wantRetry: true},
		{name: "receipt not yet visible", status: http.StatusNotFound, proxyCode: llmproxycontract.ErrorCodeStructuredRequestNotFound, wantRetry: true},
		{name: "route missing", status: http.StatusNotFound},
		{name: "bad request", status: http.StatusBadRequest},
		{name: "unauthorized", status: http.StatusUnauthorized},
		{name: "forbidden", status: http.StatusForbidden},
		{name: "provider terminal failure", status: http.StatusTooManyRequests, proxyCode: llmproxycontract.ErrorCodeStructuredRequestFailed},
		{name: "outcome unknown", status: http.StatusConflict, proxyCode: llmproxycontract.ErrorCodeStructuredRequestOutcomeUnknown},
		{name: "result expired", status: http.StatusGone, proxyCode: llmproxycontract.ErrorCodeHostedResultExpired},
	} {
		t.Run(example.name, func(t *testing.T) {
			var snapshot llmproxyclient.StructuredRequestResult
			readErr := fmt.Errorf("read failed: %w", llmproxyclient.ErrClientHTTPFailure)
			if example.status != 0 {
				reader := newPollTestClient(t, pollTestBaseURL, pollTestDoer(func(_ *http.Request) *http.Response {
					return pollTestResponse(example.status, "", structuredRetryErrorBody(example.proxyCode))
				}))
				snapshot, readErr = reader.GetStructuredRequest(t.Context(), pollOriginalKey)
			}
			decision := policy.AfterStructuredRead(now, 1, snapshot, readErr)
			if example.wantRetry {
				if decision.ConsecutiveFailures != 2 || !decision.NextRetryAt.Equal(now.Add(20*time.Second)) {
					t.Fatalf("recovery decision = %+v, error = %v", decision, readErr)
				}
				return
			}
			if decision.ConsecutiveFailures != 0 || !decision.NextRetryAt.IsZero() {
				t.Fatalf("a final error scheduled a retry: %+v", decision)
			}
		})
	}
}

func structuredRetryErrorBody(code string) string {
	return fmt.Sprintf(`{"error":{"code":%q}}`, code)
}
