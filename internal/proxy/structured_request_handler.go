package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/internal/clientretry"
	"github.com/tyemirov/llm-proxy/internal/constants"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

const (
	structuredJSONContentType  = "application/json; charset=utf-8"
	structuredPublicationRetry = time.Second
)

type structuredRequestStatusEnvelope struct {
	State          string `json:"state"`
	ProxyRequestID string `json:"proxy_request_id"`
	StartedAt      string `json:"started_at"`
	UpdatedAt      string `json:"updated_at"`
	ElapsedSeconds int64  `json:"elapsed_seconds"`
}

type structuredRequestErrorEnvelope struct {
	Error structuredRequestError `json:"error"`
}

type structuredRequestError struct {
	Code           string `json:"code"`
	State          string `json:"state,omitempty"`
	Cause          string `json:"cause,omitempty"`
	ProxyRequestID string `json:"proxy_request_id,omitempty"`
}

func structuredRequestStatusHandler(store *structuredRequestStore) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		ginContext.Header(headerCacheControl, cacheControlNoStore)
		idempotencyKey, keyError := reconciliationIdempotencyKey(ginContext)
		if keyError != nil {
			writeStructuredRequestError(ginContext, http.StatusBadRequest, llmproxycontract.ErrorCodeInvalidIdempotencyKey, "", "", "")
			return
		}
		if store.hosted != nil && store.hosted.writeStatus(ginContext, authenticatedTenantFromContext(ginContext), idempotencyKey) {
			return
		}
		record, lookupError := store.lookup(authenticatedTenantFromContext(ginContext), idempotencyKey)
		if errors.Is(lookupError, errStructuredRequestNotFound) {
			writeStructuredRequestError(ginContext, http.StatusNotFound, llmproxycontract.ErrorCodeStructuredRequestNotFound, "", "", "")
			return
		}
		if lookupError != nil {
			writeStructuredRequestError(ginContext, http.StatusInternalServerError, llmproxycontract.ErrorCodeStructuredRequestStore, "", "", "")
			return
		}
		if record.SubmissionRejected {
			ginContext.Header(llmproxycontract.HeaderRetryAllowed, llmproxycontract.RetrySameIntent)
		}
		writeStructuredRequestRecord(ginContext, record, store.now().UTC())
	}
}

func reconciliationIdempotencyKey(ginContext *gin.Context) (string, error) {
	values := ginContext.Request.Header.Values(llmproxycontract.HeaderIdempotencyKey)
	if len(values) != 1 || !validIdempotencyKey(values[0]) {
		return "", errStructuredOutputInvalid
	}
	return values[0], nil
}

func writeStructuredRequestRecord(ginContext *gin.Context, record structuredRequestRecord, now time.Time) {
	ginContext.Header(llmproxycontract.HeaderStructuredRequestState, record.State)
	switch record.State {
	case structuredRequestStateSucceeded:
		writeNativeCompletionHeaders(ginContext.Writer.Header(), record.Provider, record.Model, record.ProxyRequestID)
		ginContext.Data(http.StatusOK, structuredJSONContentType, append([]byte(nil), record.Result...))
	case structuredRequestStateNotDispatched, structuredRequestStateDispatched:
		startedAt, _ := time.Parse(time.RFC3339Nano, record.StartedAt)
		elapsed := now.Sub(startedAt)
		if elapsed < 0 {
			elapsed = 0
		}
		ginContext.JSON(http.StatusAccepted, structuredRequestStatusEnvelope{
			State: record.State, ProxyRequestID: record.ProxyRequestID,
			StartedAt: record.StartedAt, UpdatedAt: record.UpdatedAt,
			ElapsedSeconds: int64(elapsed / time.Second),
		})
	case structuredRequestStateFailed:
		if remaining := record.RetryAt.Sub(now); remaining > 0 {
			// Round up without overflowing a saturated duration.
			seconds := (remaining-1)/time.Second + 1
			ginContext.Header(headerRetryAfter, strconv.FormatInt(int64(seconds), 10))
		}
		statusCode := record.StatusCode
		if statusCode < 400 || statusCode >= 600 {
			statusCode = http.StatusBadGateway
		}
		writeStructuredRequestError(ginContext, statusCode, llmproxycontract.ErrorCodeStructuredRequestFailed, record.State, record.FailureCode, record.ProxyRequestID)
	case structuredRequestStateUncertain:
		writeStructuredRequestError(ginContext, http.StatusConflict, llmproxycontract.ErrorCodeStructuredRequestOutcomeUnknown, record.State, record.FailureCode, record.ProxyRequestID)
	default:
		writeStructuredRequestError(ginContext, http.StatusInternalServerError, llmproxycontract.ErrorCodeStructuredRequestStore, "", "", "")
	}
}

func writeStructuredRequestError(ginContext *gin.Context, statusCode int, code string, state string, cause string, proxyRequestID string) {
	if _, clientProtocol := ginContext.Get(contextKeyClientErrorEncoder); clientProtocol {
		writeClientError(ginContext, statusCode, code, "The durable request could not complete. Reconcile the same idempotency key.")
		return
	}
	ginContext.JSON(statusCode, structuredRequestErrorEnvelope{Error: structuredRequestError{
		Code: code, State: state, Cause: cause, ProxyRequestID: proxyRequestID,
	}})
}

func writeAsyncStructuredRequestRecord(ctx *gin.Context, record structuredRequestRecord, now time.Time) {
	ctx.Header(llmproxycontract.HeaderPreferenceApplied, llmproxycontract.PreferenceRespondAsync)
	ctx.Header(headerCacheControl, cacheControlNoStore)
	writeStructuredRequestRecord(ctx, record, now)
}

func submitStructuredChatRequest(
	ginContext *gin.Context,
	upstreamProviders *providerRouter,
	chatRequest chatRequestParameters,
	requestTenant tenant,
	bodyBytes []byte,
	store *structuredRequestStore,
	managedTenants *managedTenantStore,
	structuredLogger *zap.SugaredLogger,
	requestStart time.Time,
) bool {
	canonicalBody, canonicalError := canonicalJSON(bodyBytes)
	if canonicalError != nil {
		writeStructuredRequestError(ginContext, http.StatusBadRequest, llmproxycontract.ErrorCodeStructuredRequestInvalid, "", "", "")
		recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, requestStart)
		return false
	}
	// Omission and explicit background share the original request identity.
	if chatRequest.storeResponses != nil || chatRequest.openAIForeground {
		canonicalBody, _ = json.Marshal(struct {
			Request    json.RawMessage `json:"request"`
			Store      *bool           `json:"store,omitempty"`
			Foreground bool            `json:"foreground,omitempty"`
		}{Request: canonicalBody, Store: chatRequest.storeResponses, Foreground: chatRequest.openAIForeground})
	}
	intentSHA256 := structuredRequestIntent(chatRequest.provider.identifier.string(), chatRequest.model.string(), canonicalBody)
	record, _, beginError := store.beginWithMode(
		requestTenant, chatRequest.idempotencyKey, intentSHA256,
		chatRequest.provider.identifier.string(), chatRequest.model.string(), requestIDFromContext(ginContext), chatRequest.structuredAsync,
	)
	if errors.Is(beginError, errStructuredRequestConflict) {
		writeStructuredRequestError(ginContext, http.StatusConflict, llmproxycontract.ErrorCodeStructuredRequestIntentConflict, "", "", "")
		recordManagedUsageValidationFailure(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, requestStart)
		return false
	}
	if beginError != nil {
		writeStructuredRequestError(ginContext, http.StatusInternalServerError, llmproxycontract.ErrorCodeStructuredRequestStore, "", "", "")
		markRequestOutcome(ginContext, requestOutcomeProxyFailure, managedUsageOutcomeProxyError)
		recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, http.StatusInternalServerError, nil, requestStart)
		return false
	}
	if chatRequest.structuredAsync && record.State != structuredRequestStateNotDispatched {
		writeAsyncStructuredRequestRecord(ginContext, record, store.now().UTC())
		return false
	}
	claimed, claimError := store.claimDispatch(ginContext.Request.Context(), requestTenant, chatRequest.idempotencyKey, intentSHA256)
	if claimError != nil {
		if chatRequest.structuredAsync && requestContextEnded(ginContext) {
			recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, ginContext.Writer.Status(), nil, requestStart)
			return false
		}
		writeStructuredRequestError(ginContext, http.StatusInternalServerError, llmproxycontract.ErrorCodeStructuredRequestStore, "", "", "")
		markRequestOutcome(ginContext, requestOutcomeProxyFailure, managedUsageOutcomeProxyError)
		recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, http.StatusInternalServerError, nil, requestStart)
		return false
	}
	if !claimed {
		latest, lookupError := store.lookup(requestTenant, chatRequest.idempotencyKey)
		if lookupError != nil {
			writeStructuredRequestError(ginContext, http.StatusInternalServerError, llmproxycontract.ErrorCodeStructuredRequestStore, "", "", "")
			markRequestOutcome(ginContext, requestOutcomeProxyFailure, managedUsageOutcomeProxyError)
			recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, http.StatusInternalServerError, nil, requestStart)
			return false
		}
		if chatRequest.structuredAsync {
			writeAsyncStructuredRequestRecord(ginContext, latest, store.now().UTC())
		} else {
			writeStructuredRequestRecord(ginContext, latest, store.now().UTC())
		}
		return false
	}
	requestID := record.ProxyRequestID
	endExecution := func() { store.endExecution(requestTenant, chatRequest.idempotencyKey, requestID) }
	if chatRequest.structuredAsync {
		endpoint := requestLogPath(ginContext.Request.URL)
		lease, leaseError := takeRequestMemoryLease(ginContext)
		if leaseError != nil {
			structuredLogger.Errorw("start structured request worker", logFieldRequestID, record.ProxyRequestID, constants.LogFieldError, leaseError)
		}
		transferred := leaseError == nil && store.workers.start(lease, func(ctx context.Context) {
			defer endExecution()
			defer chatRequest.messages.closeMedia()
			ctx = requestContextWithIdentifier(ctx, requestID)
			ctx = requestContextWithTelemetry(ctx, newRequestTelemetry(requestID, endpoint))
			bindTextTelemetryRoute(ctx, chatRequest.provider, chatRequest.model.identifier, requestTimeoutBudget{})
			completeAsyncStructuredRequest(ctx, upstreamProviders, chatRequest, requestTenant, intentSHA256, store, managedTenants, structuredLogger, requestStart)
		})
		if !transferred {
			defer endExecution()
			if err := store.fail(requestTenant, chatRequest.idempotencyKey, intentSHA256, structuredFailure{status: http.StatusServiceUnavailable}); err != nil {
				structuredLogger.Errorw("save rejected structured request", logFieldRequestID, record.ProxyRequestID)
			}
			writeStructuredRequestError(ginContext, http.StatusServiceUnavailable, llmproxycontract.ErrorCodeStructuredRequestFailed, structuredRequestStateFailed, llmproxycontract.ErrorCodeServiceUnavailable, record.ProxyRequestID)
			markRequestOutcome(ginContext, requestOutcomeProxyOverload, managedUsageOutcomeServiceUnavailable)
			return false
		}
		record.State = structuredRequestStateDispatched
		now := store.now().UTC()
		record.UpdatedAt = now.Format(time.RFC3339Nano)
		markRequestOutcome(ginContext, requestOutcomeSuccess, managedUsageOutcomeSuccess)
		writeAsyncStructuredRequestRecord(ginContext, record, now)
		return true
	}

	defer endExecution()
	generation, requestError := upstreamProviders.generateText(ginContext.Request.Context(), chatRequest, structuredLogger)
	if requestError != nil {
		if requestContextEnded(ginContext) {
			_ = store.uncertain(requestTenant, chatRequest.idempotencyKey, intentSHA256)
			recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, ginContext.Writer.Status(), generation.usage, requestStart)
			return false
		}
		markRequestOutcome(ginContext, requestFailureOutcome(requestError), managedRequestFailureOutcome(requestError))
		statusCode := statusCodeForError(requestError)
		var failError error
		if errors.Is(requestError, errTextSubmissionUncertain) {
			failError = store.uncertain(requestTenant, chatRequest.idempotencyKey, intentSHA256)
		} else {
			failError = store.fail(requestTenant, chatRequest.idempotencyKey, intentSHA256, structuredRecoveryFailure(statusCode, requestError, store.now().UTC()))
		}
		if failError != nil {
			writeStructuredRequestError(ginContext, http.StatusInternalServerError, llmproxycontract.ErrorCodeStructuredRequestStore, "", "", "")
			markRequestOutcome(ginContext, requestOutcomeProxyFailure, managedUsageOutcomeProxyError)
			recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, http.StatusInternalServerError, generation.usage, requestStart)
			return false
		}
		writeProviderRequestErrorResponse(ginContext, chatRequest.provider.identifier.string(), requestError, structuredLogger)
		recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, statusCode, generation.usage, requestStart)
		return false
	}
	if persistError := store.succeed(requestTenant, chatRequest.idempotencyKey, intentSHA256, generation.content.text()); persistError != nil {
		writeStructuredRequestError(ginContext, http.StatusInternalServerError, llmproxycontract.ErrorCodeStructuredRequestStore, "", "", "")
		markRequestOutcome(ginContext, requestOutcomeProxyFailure, managedUsageOutcomeProxyError)
		recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, http.StatusInternalServerError, generation.usage, requestStart)
		return false
	}
	if requestContextEnded(ginContext) {
		recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, ginContext.Writer.Status(), generation.usage, requestStart)
		return false
	}
	markRequestOutcome(ginContext, requestOutcomeSuccess, managedUsageOutcomeSuccess)
	writeTokenUsageHeaders(ginContext.Writer.Header(), generation.usage)
	writeNativeCompletionHeaders(ginContext.Writer.Header(), chatRequest.provider.identifier.string(), chatRequest.model.string(), record.ProxyRequestID)
	ginContext.Header(llmproxycontract.HeaderStructuredRequestState, structuredRequestStateSucceeded)
	ginContext.Data(http.StatusOK, structuredJSONContentType, []byte(generation.content.text()))
	recordManagedUsage(managedTenants, structuredLogger, ginContext, requestTenant, usageEndpointV2, http.StatusOK, generation.usage, requestStart)
	return false
}

func writeNativeCompletionHeaders(headers http.Header, provider, model, identity string) {
	headers.Set(llmproxycontract.HeaderResolvedProvider, provider)
	headers.Set(llmproxycontract.HeaderResolvedModel, model)
	headers.Set(llmproxycontract.HeaderRequestID, identity)
	headers.Set(llmproxycontract.HeaderCompletionState, llmproxycontract.CompletionCompleted)
}

func completeAsyncStructuredRequest(ctx context.Context, upstreamProviders *providerRouter, request chatRequestParameters, requestTenant tenant, intentSHA256 string, store *structuredRequestStore, managedTenants *managedTenantStore, logger *zap.SugaredLogger, startedAt time.Time) {
	generation, executionError := upstreamProviders.generateText(ctx, request, logger)
	status, outcome := http.StatusOK, managedUsageOutcomeSuccess
	var publish func() error
	switch {
	case executionError == nil:
		publish = func() error {
			return store.succeed(requestTenant, request.idempotencyKey, intentSHA256, generation.content.text())
		}
	case ctx.Err() != nil:
		status, outcome = statusClientClosedRequest, managedUsageOutcomeRequestTimeout
		publish = func() error { return store.uncertain(requestTenant, request.idempotencyKey, intentSHA256) }
	case errors.Is(executionError, errTextSubmissionUncertain):
		status, outcome = statusCodeForError(executionError), managedRequestFailureOutcome(executionError)
		publish = func() error { return store.uncertain(requestTenant, request.idempotencyKey, intentSHA256) }
	default:
		if requestFailureOutcome(executionError) == requestOutcomeProviderFailure {
			recordProviderFailure(logger, request.provider.identifier.string(), requestTelemetryFromContext(ctx).requestID, executionError)
		}
		status, outcome = statusCodeForError(executionError), managedRequestFailureOutcome(executionError)
		publish = func() error {
			return store.fail(requestTenant, request.idempotencyKey, intentSHA256, structuredFailure{status: status})
		}
	}
	if !publishAsyncStructuredResult(ctx, publish, logger) {
		status, outcome = http.StatusInternalServerError, managedUsageOutcomeProxyError
	}
	enqueueManagedUsage(managedTenants, logger, ctx, requestTenant, usageEndpointV2, status, outcome, generation.usage, startedAt)
}

func publishAsyncStructuredResult(ctx context.Context, publish func() error, logger *zap.SugaredLogger) bool {
	if err := publish(); err == nil {
		return true
	}
	logger.Errorw("save asynchronous structured request result", logFieldRequestID, requestTelemetryFromContext(ctx).requestID)
	retry := time.NewTicker(structuredPublicationRetry)
	defer retry.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-retry.C:
			if err := publish(); err == nil {
				return true
			}
		}
	}
}

// A synchronous POST reports 502 for both upstream outages and invalid output.
// Only a transient rejection of the generation itself authorizes another attempt.
func structuredRecoveryFailure(status int, requestError error, now time.Time) structuredFailure {
	var submission *transientTextSubmissionError
	if !errors.As(requestError, &submission) {
		return structuredFailure{status: status}
	}
	return structuredFailure{
		status:             submission.recoveryStatus,
		submissionRejected: true,
		retryAt:            clientretry.Parse(submission.retryAfter).At(now),
	}
}

func structuredRequestFailureCause(statusCode int) string {
	switch statusCode {
	case http.StatusTooManyRequests:
		return llmproxycontract.ErrorCodeProviderRateLimited
	case http.StatusServiceUnavailable:
		return llmproxycontract.ErrorCodeServiceUnavailable
	case http.StatusGatewayTimeout:
		return llmproxycontract.ErrorCodeRequestTimeout
	default:
		return llmproxycontract.ErrorCodeProviderError
	}
}
