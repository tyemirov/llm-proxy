package llmproxyclient

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/tyemirov/llm-proxy/internal/clientretry"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// HTTPFailure is a completed non-2xx llm-proxy response. It exposes only the
// safe status, recognized stable proxy error code and parsed retry metadata;
// the raw response body is deliberately unavailable.
type HTTPFailure struct {
	statusCode     int
	proxyErrorCode string
	retryAfter     clientretry.Advice
}

// Error reports the sanitized completed-response failure.
func (failure *HTTPFailure) Error() string {
	if failure.proxyErrorCode == "" {
		return fmt.Sprintf("%s: status=%d", ErrClientHTTPFailure, failure.statusCode)
	}
	return fmt.Sprintf(
		"%s: status=%d code=%s",
		ErrClientHTTPFailure,
		failure.statusCode,
		failure.proxyErrorCode,
	)
}

// Unwrap preserves errors.Is(error, ErrClientHTTPFailure).
func (failure *HTTPFailure) Unwrap() error {
	return ErrClientHTTPFailure
}

// StatusCode returns the proxy HTTP response status.
func (failure *HTTPFailure) StatusCode() int {
	return failure.statusCode
}

// ProxyErrorCode returns the recognized stable proxy error code, or an empty
// string when the response has no recognized structured error code.
func (failure *HTTPFailure) ProxyErrorCode() string {
	return failure.proxyErrorCode
}

func newHTTPFailure(statusCode int, responseBody []byte, header http.Header) *HTTPFailure {
	return &HTTPFailure{
		statusCode:     statusCode,
		proxyErrorCode: recognizedProxyErrorCode(responseBody),
		retryAfter:     clientretry.Parse(header.Get(clientretry.Header)),
	}
}

func recognizedProxyErrorCode(responseBody []byte) string {
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if decodeError := json.Unmarshal(responseBody, &envelope); decodeError != nil {
		return ""
	}
	switch envelope.Error.Code {
	case llmproxycontract.ErrorCodeInvalidRequestTimeout,
		llmproxycontract.ErrorCodeInsufficientFunds,
		llmproxycontract.ErrorCodeFinancialAdmissionUnavailable,
		llmproxycontract.ErrorCodeFinancialRequestInvalid,
		llmproxycontract.ErrorCodeFinancialRequestNotFound,
		llmproxycontract.ErrorCodeFinancialStatusUnavailable,
		llmproxycontract.ErrorCodeFinancialQuoteInvalid, llmproxycontract.ErrorCodeFinancialQuoteNotFound, llmproxycontract.ErrorCodeFinancialQuoteConflict, llmproxycontract.ErrorCodeFinancialQuoteExpired, llmproxycontract.ErrorCodeFinancialQuoteUnavailable,
		llmproxycontract.ErrorCodeHostedAuthorityDenied,
		llmproxycontract.ErrorCodeHostedResultExpired,
		llmproxycontract.ErrorCodeUsageJournalConflict,
		llmproxycontract.ErrorCodeUsageJournalClaimLost,
		llmproxycontract.ErrorCodeInvalidIdempotencyKey,
		llmproxycontract.ErrorCodeProviderError,
		llmproxycontract.ErrorCodeProviderMediaLimitExceeded,
		llmproxycontract.ErrorCodeProviderRateLimited,
		llmproxycontract.ErrorCodeRequestTimeout,
		llmproxycontract.ErrorCodeStructuredRequestFailed,
		llmproxycontract.ErrorCodeStructuredRequestIntentConflict,
		llmproxycontract.ErrorCodeStructuredRequestInvalid,
		llmproxycontract.ErrorCodeStructuredRequestNotFound,
		llmproxycontract.ErrorCodeStructuredRequestOutcomeUnknown,
		llmproxycontract.ErrorCodeStructuredRequestStore,
		llmproxycontract.ErrorCodeMediaOperationInvalid,
		llmproxycontract.ErrorCodeMediaOperationUnavailable,
		llmproxycontract.ErrorCodeMediaOperationNotFound,
		llmproxycontract.ErrorCodeMediaOperationIntentConflict,
		llmproxycontract.ErrorCodeMediaOperationCapacity,
		llmproxycontract.ErrorCodeMediaOperationStore,
		llmproxycontract.ErrorCodeMediaOperationExpired,
		llmproxycontract.ErrorCodeAssetInvalid,
		llmproxycontract.ErrorCodeAssetMIMEMismatch,
		llmproxycontract.ErrorCodeAssetInUse:
		return envelope.Error.Code
	default:
		return ""
	}
}
