package proxy

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// hostedMediaAdmissionWait holds Execute where a provider request waits for
// upstream admission. It never opens the dispatch gate.
type hostedMediaAdmissionWait struct {
	MediaOperationAdapter
	entered chan struct{}
}

func (adapter hostedMediaAdmissionWait) Execute(ctx context.Context, _ MediaOperationExecutionRequest) MediaOperationExecutionResult {
	close(adapter.entered)
	<-ctx.Done()
	return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationUnavailable.Error()}
}

func TestHostedMediaUndispatchedOutcomesKeepFundsConsistent(t *testing.T) {
	for _, scenario := range []struct{ name, state string }{
		{"deadline", MediaOperationStateFailed},
		{"cancel", MediaOperationStateCancelled},
		{"shutdown", MediaOperationStateQueued},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			fixture := newFundedMediaRecoveryFixture(t)
			key := mediaOperationAdapterKey(llmproxycontract.MediaCapabilityImageGenerate, "openai", "gpt-image-2")
			entered := make(chan struct{})
			fixture.worker.adapters[key] = hostedMediaAdmissionWait{MediaOperationAdapter: fixture.worker.adapters[key], entered: entered}
			workerContext, stopWorkers := context.WithCancel(t.Context())
			defer stopWorkers()
			fixture.worker.workerContext = workerContext
			if scenario.name == "deadline" {
				if err := fixture.database.database.Model(&mediaOperationRecord{}).Where("operation_id = ?", fixture.operationID).Update("deadline_at", time.Now().UTC().Add(50*time.Millisecond)).Error; err != nil {
					t.Fatal(err)
				}
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				fixture.worker.runOperation("undispatched-media-worker", fixture.operationID)
			}()
			// The deadline can pass before the adapter call. The outcome is the same.
			if scenario.name != "deadline" {
				waitForAdapterEntry(t, entered)
			}
			switch scenario.name {
			case "cancel":
				request, err := http.NewRequest(http.MethodPut, fixture.server.URL+llmproxycontract.MediaOperationsPath+"/"+fixture.operationID+"/cancellation", nil)
				if err != nil {
					t.Fatal(err)
				}
				response, err := fixture.server.Client().Do(request)
				if err != nil {
					t.Fatal(err)
				}
				_ = response.Body.Close()
				if response.StatusCode != http.StatusOK {
					t.Fatalf("cancellation status=%d", response.StatusCode)
				}
			case "shutdown":
				stopWorkers()
			}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("undispatched operation did not finish")
			}
			// The accepted reservation stays held until reconciliation, and
			// no journal attempt or provider request exists.
			current := hostedMediaWorkerStatus(t, fixture.server, fixture.operationID)
			if current["state"] != scenario.state || fixture.calls.Load() != 0 {
				t.Fatalf("undispatched state=%v calls=%d want=%s", current, fixture.calls.Load(), scenario.state)
			}
			if scenario.name == "deadline" {
				if code := current["error"].(map[string]any)["code"]; code != llmproxycontract.ErrorCodeMediaOperationNotStarted {
					t.Fatalf("deadline error=%v", code)
				}
			}
			assertHostedFundsBalance(t, fixture.database, 500, 461)
			var attempts int64
			if err := fixture.database.database.Model(&managedJournalAttemptRecord{}).Count(&attempts).Error; err != nil || attempts != 0 {
				t.Fatalf("undispatched operation journal attempts=%d error=%v", attempts, err)
			}
			if scenario.name == "shutdown" {
				// The next worker reclaims the operation and dispatches it once.
				fixture.recover(t, MediaOperationStateQueued)
				return
			}
			if err := fixture.database.reconcileHostedFunds(t.Context(), fixture.worker.store.now().Add(2*time.Minute)); err != nil {
				t.Fatal(err)
			}
			assertHostedFundsBalance(t, fixture.database, 500, 500)
		})
	}
}

func TestHostedMediaRequeueRejectsChangedJournalRequest(t *testing.T) {
	for _, scenario := range []struct{ name, statement string }{
		{"journal-write", "CREATE TRIGGER reject_journal_release BEFORE UPDATE OF claim_expires_at ON managed_journal_request_records BEGIN SELECT RAISE(ABORT, 'controlled_journal_release_failure'); END"},
		{"journal-closed", "UPDATE managed_journal_request_records SET state = 'failed'"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			fixture := newFundedMediaRecoveryFixture(t)
			record, generation, _, err := fixture.worker.claim("requeue-worker", fixture.operationID)
			if err != nil {
				t.Fatal(err)
			}
			if err := fixture.database.database.Exec(scenario.statement).Error; err != nil {
				t.Fatal(err)
			}
			err = fixture.worker.requeueUndispatched(record, generation)
			if scenario.name == "journal-closed" && !errors.Is(err, errJournalClaimLost) || scenario.name == "journal-write" && (err == nil || !strings.Contains(err.Error(), "release media claim")) {
				t.Fatalf("requeue error=%v", err)
			}
			if state := hostedMediaWorkerStatus(t, fixture.server, fixture.operationID)["state"]; state != MediaOperationStateRunning {
				t.Fatalf("rejected requeue state=%v", state)
			}
		})
	}
}
