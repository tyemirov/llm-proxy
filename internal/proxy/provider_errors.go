package proxy

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
)

var (
	// ErrInvalidAudioInput is returned for an unsupported or empty audio file.
	ErrInvalidAudioInput = errors.New("invalid_audio_input")
	// ErrUnknownProvider is returned when a request names a provider that is not registered.
	ErrUnknownProvider = errors.New(errorUnknownProvider)
	// ErrProviderNotConfigured is returned when a registered provider lacks a required server-side credential.
	ErrProviderNotConfigured = errors.New(errorProviderNotConfigured)
	// ErrUnsupportedCapability is returned when a request asks a provider for an unsupported capability.
	ErrUnsupportedCapability = errors.New(errorUnsupportedCapability)
	// ErrUnsupportedEndpoint is returned when a provider does not support the requested endpoint.
	ErrUnsupportedEndpoint = errors.New(errorUnsupportedEndpoint)
	// ErrConflictingModelParameters is returned when query and JSON body model values disagree.
	ErrConflictingModelParameters = errors.New(errorConflictingModelParameters)
	// ErrProviderRateLimited is returned when an upstream provider reports rate limiting.
	ErrProviderRateLimited = errors.New(errorProviderRateLimited)
	// ErrProviderAPI is returned when an upstream provider returns an unsuccessful response.
	ErrProviderAPI = errors.New(errorProviderAPI)
	// ErrProviderMediaLimit is returned when media exceeds the selected provider offering limit.
	ErrProviderMediaLimit = errors.New("provider media limit exceeded")
	// ErrInvalidChatMessages is returned when a JSON request body contains invalid chat messages.
	ErrInvalidChatMessages = errors.New(errorInvalidChatMessages)
	// ErrInvalidModelCatalog is returned when configured provider model catalogs are incomplete or inconsistent.
	ErrInvalidModelCatalog     = errors.New("invalid_model_catalog")
	errTextSubmissionUncertain = errors.New("provider generation outcome unknown")
)

type providerHTTPError struct {
	error
	statusCode    int
	retryAfter    string
	retryableHint bool
}

// Only a generation submission can authorize another generation. A failed
// poll or cleanup may refer to an already accepted provider request.
type transientTextSubmissionError struct {
	error
	recoveryStatus int
	retryAfter     string
}

func (failure *transientTextSubmissionError) Unwrap() error {
	return failure.error
}

func textSubmissionError(err error) error {
	status, retryAfter, _, known := providerHTTPMetadata(err)
	if !known {
		if !errors.Is(err, errUpstreamNotDispatched) {
			return errors.Join(errTextSubmissionUncertain, err)
		}
		if errors.Is(err, errQueueFull) {
			return &transientTextSubmissionError{error: err, recoveryStatus: http.StatusServiceUnavailable}
		}
		return err
	}
	// A transient condition alone does not prove rejection. An internal
	// error or a failed gateway can obscure a completed generation.
	var recoveryStatus int
	switch status {
	case http.StatusRequestTimeout:
		recoveryStatus = http.StatusGatewayTimeout
	case http.StatusTooManyRequests:
		recoveryStatus = http.StatusTooManyRequests
	case http.StatusTooEarly, http.StatusServiceUnavailable:
		recoveryStatus = http.StatusServiceUnavailable
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusGatewayTimeout:
		return errors.Join(errTextSubmissionUncertain, err)
	default:
		return err
	}
	return &transientTextSubmissionError{error: err, recoveryStatus: recoveryStatus, retryAfter: retryAfter}
}

type providerTerminalFailure interface {
	error
	providerFailureCodes() []string
	providerFailureRetryable() bool
}

func newProviderHTTPError(statusCode int, responseHeader http.Header) error {
	cause := ErrProviderAPI
	if statusCode == http.StatusTooManyRequests {
		cause = ErrProviderRateLimited
	}
	return &providerHTTPError{
		error:         cause,
		statusCode:    statusCode,
		retryAfter:    sanitizedRetryAfter(responseHeader.Get(headerRetryAfter)),
		retryableHint: retryableProviderStatus(statusCode),
	}
}

func newProviderMediaLimitHTTPError(statusCode int, responseHeader http.Header) error {
	return &providerHTTPError{
		error:         ErrProviderMediaLimit,
		statusCode:    statusCode,
		retryAfter:    sanitizedRetryAfter(responseHeader.Get(headerRetryAfter)),
		retryableHint: false,
	}
}

func providerResponseError(statusCode int, responseHeader http.Header, requestError error) error {
	if statusCode == 0 {
		return requestError
	}
	if statusCode < http.StatusOK || statusCode >= http.StatusMultipleChoices {
		return newProviderHTTPError(statusCode, responseHeader)
	}
	return requestError
}

func (providerError *providerHTTPError) Unwrap() error {
	return providerError.error
}

func providerHTTPMetadata(requestError error) (int, string, bool, bool) {
	var providerError *providerHTTPError
	if !errors.As(requestError, &providerError) {
		return 0, "", false, false
	}
	return providerError.statusCode, providerError.retryAfter, providerError.retryableHint, true
}

func providerFailureMetadata(requestError error) (int, string, bool, bool, []string) {
	statusCode, retryAfter, retryable, hasUpstreamStatus := providerHTTPMetadata(requestError)
	var terminalFailure providerTerminalFailure
	if !errors.As(requestError, &terminalFailure) {
		return statusCode, retryAfter, retryable, hasUpstreamStatus, nil
	}
	return statusCode, retryAfter, retryable || terminalFailure.providerFailureRetryable(), hasUpstreamStatus, terminalFailure.providerFailureCodes()
}

func sanitizedRetryAfter(rawValue string) string {
	trimmedValue := strings.TrimSpace(rawValue)
	if retryAfterSeconds, parseError := strconv.ParseUint(trimmedValue, 10, 63); parseError == nil {
		return strconv.FormatUint(retryAfterSeconds, 10)
	}
	retryAfterTime, parseError := http.ParseTime(trimmedValue)
	if parseError != nil {
		return ""
	}
	return retryAfterTime.UTC().Format(http.TimeFormat)
}

// refusedProviderStatus reports a client error that the same request repeats
// until the provider connection or the request changes.
func refusedProviderStatus(statusCode int) bool {
	return statusCode >= http.StatusBadRequest && statusCode < http.StatusInternalServerError && !retryableProviderStatus(statusCode)
}

func retryableProviderStatus(statusCode int) bool {
	switch statusCode {
	case http.StatusRequestTimeout,
		http.StatusTooEarly,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}
