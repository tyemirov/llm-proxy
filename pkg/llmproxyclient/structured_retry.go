package llmproxyclient

import (
	"context"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// RetryPolicy limits retries after an initial attempt. The zero value disables retries.
type RetryPolicy struct {
	MaxRetries uint64
}

// StructuredReadRetryDecision is the retry state a scheduler can persist.
type StructuredReadRetryDecision struct {
	// ConsecutiveFailures counts eligible failures and resets on other outcomes.
	ConsecutiveFailures uint64
	// NextRetryAt is zero when the read succeeded, is final, or exhausted retries.
	NextRetryAt time.Time
}

// AfterStructuredRead applies the policy to one GetStructuredRequest attempt.
// Pass the previous decision's ConsecutiveFailures, or zero for the first attempt.
// Callers using a durable scheduler use the single-attempt client to perform the read.
func (policy RetryPolicy) AfterStructuredRead(now time.Time, consecutiveFailures uint64, result StructuredRequestResult, err error) StructuredReadRetryDecision {
	if !retryableStructuredRead(err) {
		return StructuredReadRetryDecision{}
	}
	decision := StructuredReadRetryDecision{ConsecutiveFailures: min(consecutiveFailures, math.MaxUint64-1) + 1}
	if consecutiveFailures < policy.MaxRetries {
		decision.NextRetryAt = StructuredRequestPollAt(now, decision.ConsecutiveFailures, result, err)
	}
	return decision
}

func retryableStructuredRead(err error) bool {
	var failure *HTTPFailure
	if !errors.As(err, &failure) {
		return errors.Is(err, ErrClientHTTPFailure)
	}
	switch failure.ProxyErrorCode() {
	case llmproxycontract.ErrorCodeStructuredRequestFailed, llmproxycontract.ErrorCodeStructuredRequestOutcomeUnknown, llmproxycontract.ErrorCodeHostedResultExpired:
		return false
	}
	switch status := failure.StatusCode(); status {
	case http.StatusNotFound:
		return failure.ProxyErrorCode() == llmproxycontract.ErrorCodeStructuredRequestNotFound
	case http.StatusRequestTimeout, http.StatusTooManyRequests:
		return true
	default:
		return status >= http.StatusInternalServerError && status < 600
	}
}

func (client Client) readStructuredRequestWithRetry(ctx context.Context, idempotencyKey string) (StructuredRequestResult, error) {
	var result StructuredRequestResult
	var readErr error
	var consecutiveFailures uint64
	for ctx.Err() == nil {
		result, readErr = client.readStructuredRequest(ctx, idempotencyKey)
		decision := client.config.structuredReadRetry.AfterStructuredRead(time.Now(), consecutiveFailures, result, readErr)
		if decision.NextRetryAt.IsZero() {
			return result, readErr
		}
		consecutiveFailures = decision.ConsecutiveFailures
		timer := time.NewTimer(time.Until(decision.NextRetryAt))
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
	return result, ctx.Err()
}
