package llmproxyclient

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/tyemirov/llm-proxy/internal/clientretry"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// HTTPFailure is a completed non-2xx llm-proxy response. It exposes only the
// safe status, recognized gateway and provider codes and parsed retry metadata.
type HTTPFailure struct {
	statusCode        int
	proxyErrorCode    string
	providerErrorCode string
	retryAfter        clientretry.Advice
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

// ProviderErrorCode returns the public Dictator validation code for a rejected
// media request, or an empty string if the response contains no recognized code.
func (failure *HTTPFailure) ProviderErrorCode() string { return failure.providerErrorCode }

func newHTTPFailure(statusCode int, responseBody []byte, header http.Header) *HTTPFailure {
	proxyCode, providerCode := recognizedErrorCodes(responseBody)
	return &HTTPFailure{
		statusCode:        statusCode,
		proxyErrorCode:    proxyCode,
		providerErrorCode: providerCode,
		retryAfter:        clientretry.Parse(header.Get(clientretry.Header)),
	}
}

func recognizedErrorCodes(responseBody []byte) (string, string) {
	var envelope struct {
		Error struct {
			Code         string `json:"code"`
			ProviderCode string `json:"provider_code"`
		} `json:"error"`
	}
	if decodeError := json.Unmarshal(responseBody, &envelope); decodeError != nil {
		return "", ""
	}
	switch envelope.Error.Code {
	case llmproxycontract.ErrorCodeMediaOperationInvalid:
		return envelope.Error.Code, llmproxycontract.DictatorSpeechCode(envelope.Error.ProviderCode)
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
		llmproxycontract.ErrorCodeMediaOperationUnavailable,
		llmproxycontract.ErrorCodeMediaOperationNotFound,
		llmproxycontract.ErrorCodeMediaOperationIntentConflict,
		llmproxycontract.ErrorCodeMediaOperationCapacity,
		llmproxycontract.ErrorCodeMediaOperationStore,
		llmproxycontract.ErrorCodeMediaOperationExpired,
		llmproxycontract.ErrorCodeAssetInvalid,
		llmproxycontract.ErrorCodeAssetMIMEMismatch,
		llmproxycontract.ErrorCodeAssetInUse:
		return envelope.Error.Code, ""
	default:
		return "", ""
	}
}
