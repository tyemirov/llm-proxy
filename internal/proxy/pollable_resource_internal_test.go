package proxy

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cenkalti/backoff/v4"
	"go.uber.org/zap"
)

func TestPollableResourceVisibilityExhaustionReturnsLastProviderError(testingInstance *testing.T) {
	providerErrors := []error{
		newProviderHTTPError(http.StatusForbidden, nil),
		newProviderHTTPError(http.StatusBadRequest, nil),
		newProviderHTTPError(http.StatusNotFound, nil),
	}
	observationCount := 0
	retryDecisions := []pollableResourceRetryDecision{}
	lifecycle := pollableResourceLifecycle[int]{
		observe: func(context.Context) (int, error) {
			observationError := providerErrors[observationCount]
			observationCount++
			return observationCount, observationError
		},
		isPending: func(int) bool { return false },
		recordObservation: func(_ int, _ error, retryDecision pollableResourceRetryDecision) {
			retryDecisions = append(retryDecisions, retryDecision)
		},
		visibilityPolicy: pollableResourceVisibilityPolicy{
			retryInterval: time.Nanosecond,
			retryLimit:    2,
			statusCodes:   []int{http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound},
		},
	}

	_, observationError := lifecycle.observeCreated(context.Background())
	statusCode, _, _, hasProviderStatus := providerHTTPMetadata(observationError)
	if !hasProviderStatus || statusCode != http.StatusNotFound || observationCount != 3 {
		testingInstance.Fatalf("status=%d has_status=%t observations=%d", statusCode, hasProviderStatus, observationCount)
	}
	expectedDecisions := []pollableResourceRetryDecision{
		pollableResourceRetryVisibility,
		pollableResourceRetryVisibility,
		pollableResourceDoNotRetry,
	}
	for decisionIndex, expectedDecision := range expectedDecisions {
		if retryDecisions[decisionIndex] != expectedDecision {
			testingInstance.Fatalf("decision[%d]=%d want=%d", decisionIndex, retryDecisions[decisionIndex], expectedDecision)
		}
	}
}

func TestPollableResourceWaitsWhileTheUpstreamQueueIsFull(testingInstance *testing.T) {
	const (
		pending  = "pending"
		finished = "finished"
	)
	type observation struct {
		snapshot string
		err      error
	}
	queueFull := observation{err: errors.Join(errUpstreamNotDispatched, errQueueFull)}
	providerFailure := newProviderHTTPError(http.StatusBadGateway, nil)
	for _, scenario := range []struct {
		name         string
		observations []observation
		deadline     time.Duration
		want         observation
		wantRecorded int
		wantElapsed  time.Duration
	}{
		{
			name:         "first observation is refused",
			observations: []observation{queueFull, queueFull, {snapshot: finished}},
			deadline:     time.Minute, want: observation{snapshot: finished}, wantRecorded: 1, wantElapsed: 2 * pollableResourcePollInterval,
		},
		{
			name:         "later observation is refused",
			observations: []observation{{snapshot: pending}, queueFull, {snapshot: pending}, queueFull, {snapshot: finished}},
			deadline:     time.Minute, want: observation{snapshot: finished}, wantRecorded: 3, wantElapsed: 4 * pollableResourcePollInterval,
		},
		{
			name:         "provider error ends the observation",
			observations: []observation{{snapshot: pending}, queueFull, {err: providerFailure}},
			deadline:     time.Minute, want: observation{err: providerFailure}, wantRecorded: 2, wantElapsed: 2 * pollableResourcePollInterval,
		},
		{
			name:         "deadline passes on the first observation",
			observations: []observation{queueFull, queueFull, queueFull},
			deadline:     pollableResourcePollInterval + time.Millisecond, want: observation{err: context.DeadlineExceeded}, wantRecorded: 1, wantElapsed: pollableResourcePollInterval + time.Millisecond,
		},
		{
			name:         "deadline passes on a later observation",
			observations: []observation{{snapshot: pending}, queueFull, queueFull},
			deadline:     pollableResourcePollInterval + time.Millisecond, want: observation{err: context.DeadlineExceeded}, wantRecorded: 2, wantElapsed: pollableResourcePollInterval + time.Millisecond,
		},
	} {
		testingInstance.Run(scenario.name, func(subtest *testing.T) {
			synctest.Test(subtest, func(subtest *testing.T) {
				observed, recorded := 0, 0
				lifecycle := pollableResourceLifecycle[string]{
					observe: func(context.Context) (string, error) {
						next := scenario.observations[observed]
						observed++
						return next.snapshot, next.err
					},
					isPending: func(snapshot string) bool { return snapshot == pending },
					recordObservation: func(_ string, observationError error, _ pollableResourceRetryDecision) {
						if errors.Is(observationError, errQueueFull) {
							subtest.Errorf("observation %d reported the full queue as a provider result", observed)
						}
						recorded++
					},
				}
				ctx, cancel := context.WithTimeout(context.Background(), scenario.deadline)
				defer cancel()
				started := time.Now()
				snapshot, err := lifecycle.observeUntilTerminal(ctx)
				if snapshot != scenario.want.snapshot || !errors.Is(err, scenario.want.err) {
					subtest.Fatalf("snapshot=%q error=%v want=%+v", snapshot, err, scenario.want)
				}
				if elapsed := time.Since(started); elapsed != scenario.wantElapsed || recorded != scenario.wantRecorded {
					subtest.Fatalf("elapsed=%s want=%s recorded=%d want=%d", elapsed, scenario.wantElapsed, recorded, scenario.wantRecorded)
				}
			})
		})
	}
}

func TestGeminiCleanupWaitsWhileTheUpstreamQueueIsFull(testingInstance *testing.T) {
	const providerURL = "https://provider.test"
	for _, cleanup := range []struct {
		name string
		run  func(*geminiInteractionsClient) error
	}{
		{name: "interaction", run: func(client *geminiInteractionsClient) error {
			return client.releaseInteraction(context.Background(), "key", providerURL, "interaction", geminiInteractionDeleteOnly, zap.NewNop().Sugar())
		}},
		{name: "file", run: func(client *geminiInteractionsClient) error {
			return client.releaseGeminiFiles(context.Background(), "key", providerURL, []geminiUploadedFile{{name: "files/media"}})
		}},
	} {
		for _, scenario := range []struct {
			name     string
			refusals int
			want     error
			elapsed  time.Duration
		}{
			{name: "queue becomes free", refusals: 3, elapsed: 3 * pollableResourcePollInterval},
			{name: "queue stays full", refusals: int(geminiInteractionCleanupTimeout/pollableResourcePollInterval) + 1, want: errQueueFull, elapsed: geminiInteractionCleanupTimeout},
		} {
			testingInstance.Run(cleanup.name+" "+scenario.name, func(subtest *testing.T) {
				synctest.Test(subtest, func(subtest *testing.T) {
					refused := 0
					client := newGeminiInteractionsClient(geminiEdgeDoer(func(request *http.Request) (*http.Response, error) {
						if request.Method != http.MethodDelete {
							subtest.Errorf("method=%s", request.Method)
						}
						if refused < scenario.refusals {
							refused++
							return nil, errors.Join(errUpstreamNotDispatched, backoff.Permanent(errQueueFull))
						}
						return geminiEdgeResponse(http.StatusNoContent, strings.NewReader(""), nil), nil
					}))
					started := time.Now()
					if err := cleanup.run(client); !errors.Is(err, scenario.want) {
						subtest.Fatalf("error=%v want=%v", err, scenario.want)
					}
					if elapsed := time.Since(started); elapsed != scenario.elapsed {
						subtest.Fatalf("elapsed=%s want=%s", elapsed, scenario.elapsed)
					}
				})
			})
		}
	}
}

// A cleanup that outlasts a full queue ends with the refusal. The caller's
// request did not time out, and one limit covers every request of the cleanup.
func TestGeminiCleanupReportsTheFullQueueWithinOneLimit(testingInstance *testing.T) {
	const providerURL = "https://provider.test"
	for _, cleanup := range []struct {
		name string
		run  func(*geminiInteractionsClient) error
	}{
		{name: "cancel and delete", run: func(client *geminiInteractionsClient) error {
			return client.releaseInteraction(context.Background(), "key", providerURL, "interaction", geminiInteractionCancelAndDelete, zap.NewNop().Sugar())
		}},
		{name: "several files", run: func(client *geminiInteractionsClient) error {
			return client.releaseGeminiFiles(context.Background(), "key", providerURL, []geminiUploadedFile{{name: "files/first"}, {name: "files/second"}, {name: "files/third"}})
		}},
	} {
		testingInstance.Run(cleanup.name, func(subtest *testing.T) {
			synctest.Test(subtest, func(subtest *testing.T) {
				requested := map[string]struct{}{}
				client := newGeminiInteractionsClient(geminiEdgeDoer(func(request *http.Request) (*http.Response, error) {
					requested[request.Method+" "+request.URL.Path] = struct{}{}
					return nil, errors.Join(errUpstreamNotDispatched, backoff.Permanent(errQueueFull))
				}))
				started := time.Now()
				cleanupError := cleanup.run(client)
				if status := statusCodeForError(cleanupError); !errors.Is(cleanupError, errQueueFull) || status != http.StatusServiceUnavailable {
					subtest.Errorf("status=%d error=%v want the full queue", status, cleanupError)
				}
				if elapsed := time.Since(started); elapsed != geminiInteractionCleanupTimeout {
					subtest.Errorf("elapsed=%s want=%s", elapsed, geminiInteractionCleanupTimeout)
				}
				if len(requested) < 2 {
					subtest.Errorf("the cleanup skipped a resource: %v", requested)
				}
			})
		})
	}
}
