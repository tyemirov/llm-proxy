package llmproxysdk

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/tyemirov/llm-proxy/internal/clientretry"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

const recoveryPollInterval = 25 * time.Millisecond

// RecoveryPolicy bounds status reads and total elapsed time, including the initial submission.
type RecoveryPolicy struct {
	MaxReads int
	Timeout  time.Duration
}

// RecoveryTarget identifies an existing status operation by its original key or resource ID.
type RecoveryTarget struct {
	Operation Operation
	Identity  string
}

// RecoveryObservation retains the last complete HTTP exchange and the original identity.
type RecoveryObservation struct {
	Identity  string
	Operation Operation
	Response  Response
}

// RecoveryOutcome represents the reason a recovery attempt could not return a final result.
type RecoveryOutcome string

const (
	RecoveryExhausted   RecoveryOutcome = "exhausted"
	RecoveryUncertain   RecoveryOutcome = "uncertain"
	RecoveryDeadline    RecoveryOutcome = "deadline"
	RecoveryCancelled   RecoveryOutcome = "cancelled"
	RecoveryHTTPFailure RecoveryOutcome = "http_failure"
)

// RecoveryError retains the last observation even when the caller's deadline or context ends.
type RecoveryError struct {
	Outcome     RecoveryOutcome
	Observation RecoveryObservation
	Cause       error
}

func (failure *RecoveryError) Error() string {
	return "SDK request recovery: " + string(failure.Outcome)
}
func (failure *RecoveryError) Unwrap() error { return failure.Cause }

var recoveryPaths = map[Operation]string{
	GetV2StructuredRequest:                      "",
	GetFinancialQuoteByKey:                      "",
	GetApplicationFinancialRequestByIdempotency: "",
	GetTenantMediaOperation:                     "operation_id",
	GetQuotedExecution:                          "quote_id",
}

type recoverySession struct {
	ctx       context.Context
	client    Caller
	result    RecoveryObservation
	remaining int
}

func newRecoverySession(ctx context.Context, client Caller, target RecoveryTarget, policy RecoveryPolicy) (*recoverySession, context.CancelFunc, error) {
	_, supported := recoveryPaths[target.Operation]
	if !supported || target.Identity == "" || policy.MaxReads < 1 || policy.MaxReads > 64 || policy.Timeout <= 0 {
		return nil, nil, fmt.Errorf("%w: invalid recovery target or policy", ErrInvalidRequest)
	}
	bounded, cancel := context.WithTimeout(ctx, policy.Timeout)
	return &recoverySession{ctx: bounded, client: client, result: RecoveryObservation{Identity: target.Identity}, remaining: policy.MaxReads}, cancel, nil
}

// RecoverStatus reads only the supplied identity. Local cancellation never requests server cancellation.
func RecoverStatus(ctx context.Context, client Caller, target RecoveryTarget, policy RecoveryPolicy) (RecoveryObservation, error) {
	session, cancel, err := newRecoverySession(ctx, client, target, policy)
	if err != nil {
		return RecoveryObservation{}, err
	}
	defer cancel()
	return session.reconcile(target)
}

// SubmitAndRecoverNative submits one native request and reconciles its original idempotency key.
// An explicit opt-in allows one additional submission when the recorded synchronous failure authorizes it.
func SubmitAndRecoverNative(ctx context.Context, client Caller, request Request, policy RecoveryPolicy, allowConfirmedRetry bool) (RecoveryObservation, error) {
	keys := request.Headers.Values(llmproxycontract.HeaderIdempotencyKey)
	if len(keys) != 1 || keys[0] == "" {
		return RecoveryObservation{}, fmt.Errorf("%w: recovery requires one idempotency key", ErrInvalidRequest)
	}
	target := RecoveryTarget{Operation: GetV2StructuredRequest, Identity: keys[0]}
	session, cancel, err := newRecoverySession(ctx, client, target, policy)
	if err != nil {
		return RecoveryObservation{}, err
	}
	defer cancel()
	if request.Headers.Get(llmproxycontract.HeaderPrefer) == llmproxycontract.PreferenceRespondAsync {
		allowConfirmedRetry = false
	}
	for {
		if session.ctx.Err() != nil {
			return session.interrupted()
		}
		response, submitErr := session.exchange(PostV2Messages, request)
		if session.ctx.Err() != nil {
			return session.interrupted()
		}
		if submitErr == nil && response.Status != http.StatusAccepted {
			return session.result, nil
		}
		if submitErr != nil && !unconfirmedRead(PostV2Messages, response, submitErr) {
			return session.fail(httpRecoveryOutcome(submitErr), submitErr)
		}
		observed, reconcileErr := session.reconcile(target)
		if !allowConfirmedRetry || !confirmedRetry(observed, reconcileErr) {
			return observed, reconcileErr
		}
		allowConfirmedRetry = false
		if err := session.wait(recoveryDelay(observed.Response)); err != nil {
			return session.interrupted()
		}
	}
}

func (session *recoverySession) exchange(operation Operation, request Request) (Response, error) {
	response, err := session.client.Call(session.ctx, operation, request)
	var failure *HTTPError
	if response.Status != 0 && (err == nil || errors.As(err, &failure)) {
		session.result.Operation = operation
		session.result.Response = response
	}
	return response, err
}

func (session *recoverySession) reconcile(target RecoveryTarget) (RecoveryObservation, error) {
	request := Request{Headers: http.Header{}, Path: map[string]string{}}
	if path := recoveryPaths[target.Operation]; path != "" {
		request.Path[path] = target.Identity
	} else {
		request.Headers.Set(llmproxycontract.HeaderIdempotencyKey, target.Identity)
	}
	outcome := RecoveryUncertain
	var lastErr error
	for session.remaining > 0 {
		if session.ctx.Err() != nil {
			return session.interrupted()
		}
		session.remaining--
		response, err := session.exchange(target.Operation, request)
		lastErr = err
		if session.ctx.Err() != nil {
			return session.interrupted()
		}
		switch {
		case err == nil:
			pending, decodeErr := recoveryPending(target.Operation, response)
			if decodeErr != nil {
				return session.fail(RecoveryUncertain, decodeErr)
			}
			if !pending {
				return session.result, nil
			}
			outcome = RecoveryExhausted
		case unconfirmedRead(target.Operation, response, err):
			outcome = RecoveryUncertain
		default:
			return session.fail(httpRecoveryOutcome(err), err)
		}
		if session.remaining > 0 && session.wait(recoveryDelay(response)) != nil {
			return session.interrupted()
		}
	}
	return session.fail(outcome, lastErr)
}

func recoveryPending(operation Operation, response Response) (bool, error) {
	if operation != GetTenantMediaOperation {
		return response.Pending(), nil
	}
	var value struct {
		State string `json:"state"`
	}
	if err := response.DecodeJSON(&value); err != nil {
		return false, err
	}
	switch value.State {
	case "queued", "running":
		return true, nil
	case "succeeded", "failed", "cancelled", "uncertain":
		return false, nil
	default:
		return false, fmt.Errorf("unexpected media recovery state %q", value.State)
	}
}

func unconfirmedRead(operation Operation, response Response, err error) bool {
	if errors.Is(err, ErrTransport) {
		return true
	}
	var failure *HTTPError
	if !errors.As(err, &failure) {
		return false
	}
	return clientretry.RetryableStatus(response.Status, failure.Code, operation == GetV2StructuredRequest)
}

func httpRecoveryOutcome(err error) RecoveryOutcome {
	var failure *HTTPError
	if errors.As(err, &failure) && failure.Code == llmproxycontract.ErrorCodeStructuredRequestOutcomeUnknown {
		return RecoveryUncertain
	}
	return RecoveryHTTPFailure
}

func confirmedRetry(observation RecoveryObservation, err error) bool {
	var failure *HTTPError
	return errors.As(err, &failure) && failure.Code == llmproxycontract.ErrorCodeStructuredRequestFailed &&
		observation.Response.Headers.Get(llmproxycontract.HeaderRetryAllowed) == llmproxycontract.RetrySameIntent
}

func recoveryDelay(response Response) time.Duration {
	now := time.Now()
	deadline := clientretry.Parse(response.Headers.Get(clientretry.Header)).At(now)
	return max(recoveryPollInterval, deadline.Sub(now))
}

func (session *recoverySession) wait(delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-session.ctx.Done():
		return session.ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (session *recoverySession) interrupted() (RecoveryObservation, error) {
	if errors.Is(session.ctx.Err(), context.DeadlineExceeded) {
		return session.fail(RecoveryDeadline, session.ctx.Err())
	}
	return session.fail(RecoveryCancelled, session.ctx.Err())
}

func (session *recoverySession) fail(outcome RecoveryOutcome, err error) (RecoveryObservation, error) {
	return session.result, &RecoveryError{Outcome: outcome, Observation: session.result, Cause: err}
}
