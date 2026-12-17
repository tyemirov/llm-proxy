package proxy

import (
	"context"
	"errors"
	"time"
)

const pollableResourcePollInterval = 500 * time.Millisecond

type pollableResourceRetryDecision uint8

const (
	pollableResourceDoNotRetry pollableResourceRetryDecision = iota
	pollableResourceRetryVisibility
)

type pollableResourceLifecycle[snapshot any] struct {
	observe           func(context.Context) (snapshot, error)
	isPending         func(snapshot) bool
	recordObservation func(snapshot, error, pollableResourceRetryDecision)
	visibilityPolicy  pollableResourceVisibilityPolicy
}

type pollableResourceVisibilityPolicy struct {
	retryInterval time.Duration
	retryLimit    int
	statusCodes   []int
}

func pollableResourceVisibilityPolicyFromCatalog(configuration ProviderCatalogResourceVisibility) pollableResourceVisibilityPolicy {
	return pollableResourceVisibilityPolicy{
		retryInterval: time.Duration(configuration.RetryIntervalMilliseconds) * time.Millisecond,
		retryLimit:    configuration.RetryLimit,
		statusCodes:   append([]int(nil), configuration.RetryStatusCodes...),
	}
}

// performFollowUp sends a status or cleanup request for a resource that the
// provider already accepted. It sends the request again while a full upstream
// queue refuses it. The refusal precedes dispatch, so it shows nothing about
// the resource. The context bounds the wait.
func performFollowUp[result any](requestContext context.Context, send func(context.Context) (result, error)) (result, error) {
	for {
		value, requestError := send(requestContext)
		if !errors.Is(requestError, errQueueFull) {
			return value, requestError
		}
		if waitError := waitForRequestTelemetryPhase(requestContext, pollableResourcePollInterval, requestTelemetryPhaseUpstreamAdmission); waitError != nil {
			return value, waitError
		}
	}
}

func (lifecycle pollableResourceLifecycle[snapshot]) observeCreated(parentContext context.Context) (snapshot, error) {
	if contextError := parentContext.Err(); contextError != nil {
		var emptySnapshot snapshot
		return emptySnapshot, contextError
	}
	visibilityRetryCount := 0
	for {
		observedSnapshot, observationError := performFollowUp(parentContext, lifecycle.observe)
		retryDecision := lifecycle.visibilityPolicy.retryDecision(observationError, visibilityRetryCount)
		lifecycle.recordObservation(observedSnapshot, observationError, retryDecision)
		if retryDecision == pollableResourceDoNotRetry {
			return observedSnapshot, observationError
		}
		if waitError := waitForRequestTelemetryPhase(parentContext, lifecycle.visibilityPolicy.retryInterval, requestTelemetryPhaseProviderPollWait); waitError != nil {
			return observedSnapshot, waitError
		}
		visibilityRetryCount++
	}
}

func (lifecycle pollableResourceLifecycle[snapshot]) observeUntilTerminal(parentContext context.Context) (snapshot, error) {
	observedSnapshot, observationError := lifecycle.observeCreated(parentContext)
	for observationError == nil && lifecycle.isPending(observedSnapshot) {
		if waitError := waitForRequestTelemetryPhase(parentContext, pollableResourcePollInterval, requestTelemetryPhaseProviderPollWait); waitError != nil {
			return observedSnapshot, waitError
		}
		observedSnapshot, observationError = performFollowUp(parentContext, lifecycle.observe)
		lifecycle.recordObservation(observedSnapshot, observationError, pollableResourceDoNotRetry)
	}
	return observedSnapshot, observationError
}

func (policy pollableResourceVisibilityPolicy) retryDecision(observationError error, retryCount int) pollableResourceRetryDecision {
	if retryCount >= policy.retryLimit {
		return pollableResourceDoNotRetry
	}
	statusCode, _, _, hasProviderStatus := providerHTTPMetadata(observationError)
	if !hasProviderStatus {
		return pollableResourceDoNotRetry
	}
	for _, retryStatusCode := range policy.statusCodes {
		if statusCode == retryStatusCode {
			return pollableResourceRetryVisibility
		}
	}
	return pollableResourceDoNotRetry
}
