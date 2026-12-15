package proxy

import (
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

type providerErrorEnvelope struct {
	Error providerErrorDetail `json:"error"`
}

type providerErrorDetail struct {
	Code           string  `json:"code"`
	Provider       string  `json:"provider"`
	UpstreamStatus *int    `json:"upstream_status"`
	Retryable      bool    `json:"retryable"`
	RequestID      string  `json:"request_id"`
	RetryAfter     *string `json:"retry_after"`
}

func writeProviderRequestErrorResponse(ginContext *gin.Context, providerIdentifier string, requestError error, structuredLogger *zap.SugaredLogger) {
	if errors.Is(requestError, ErrInvalidAudioInput) {
		writeClientError(ginContext, statusCodeForError(requestError), "invalid_audio_input", requestError.Error())
		return
	}

	if errors.Is(requestError, errQueueFull) {
		writeClientError(ginContext, statusCodeForError(requestError), "capacity_exceeded", requestError.Error())
		return
	}
	writeProviderErrorResponse(ginContext, providerIdentifier, requestError, structuredLogger)
}

func writeProviderErrorResponse(ginContext *gin.Context, providerIdentifier string, requestError error, structuredLogger *zap.SugaredLogger) {
	detail := recordProviderFailure(structuredLogger, providerIdentifier, requestIDFromContext(ginContext), requestError)
	if detail.RetryAfter != nil {
		ginContext.Header(headerRetryAfter, *detail.RetryAfter)
	}
	if _, ok := ginContext.Get(contextKeyClientErrorEncoder); ok {
		writeClientError(ginContext, statusCodeForError(requestError), detail.Code, "The provider request failed.")
		return
	}
	ginContext.JSON(statusCodeForError(requestError), providerErrorEnvelope{Error: detail})
}

func recordProviderFailure(structuredLogger *zap.SugaredLogger, providerIdentifier, requestID string, requestError error) providerErrorDetail {
	errorCode := llmproxycontract.ErrorCodeProviderError
	if errors.Is(requestError, ErrProviderRateLimited) {
		errorCode = llmproxycontract.ErrorCodeProviderRateLimited
	} else if errors.Is(requestError, ErrProviderMediaLimit) {
		errorCode = llmproxycontract.ErrorCodeProviderMediaLimitExceeded
	} else if code, hosted := hostedRequestErrorCode(requestError); hosted {
		errorCode = code
	}

	upstreamStatus, retryAfterValue, retryable, hasUpstreamStatus, providerErrorCodes := providerFailureMetadata(requestError)
	var upstreamStatusValue *int
	if hasUpstreamStatus {
		upstreamStatusValue = &upstreamStatus
	}
	var retryAfter *string
	if retryAfterValue != "" {
		retryAfter = &retryAfterValue
	}

	if structuredLogger != nil {
		logFields := []any{
			logFieldProvider, providerIdentifier,
			logFieldRetryable, retryable,
			logFieldRequestID, requestID,
		}
		if hasUpstreamStatus {
			logFields = append(logFields, logFieldUpstreamCode, upstreamStatus)
		}
		if retryAfter != nil {
			logFields = append(logFields, logFieldRetryAfter, *retryAfter)
		}
		if len(providerErrorCodes) > 0 {
			logFields = append(logFields, logFieldProviderErrorCodes, providerErrorCodes)
		}
		structuredLogger.Warnw(logEventProviderFailure, logFields...)
	}
	return providerErrorDetail{
		Code:           errorCode,
		Provider:       providerIdentifier,
		UpstreamStatus: upstreamStatusValue,
		Retryable:      retryable,
		RequestID:      requestID,
		RetryAfter:     retryAfter,
	}
}
