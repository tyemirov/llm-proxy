package proxy

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// mediaOperationContextAdapter executes with the request context, so a test
// can wait where upstream admission waits for capacity.
type mediaOperationContextAdapter struct {
	*mediaOperationInternalAdapter
	execute func(context.Context, MediaOperationExecutionRequest) MediaOperationExecutionResult
}

func (adapter mediaOperationContextAdapter) Execute(ctx context.Context, request MediaOperationExecutionRequest) MediaOperationExecutionResult {
	return adapter.execute(ctx, request)
}

func (fixture mediaOperationInternalFixture) useContextAdapter(execute func(context.Context, MediaOperationExecutionRequest) MediaOperationExecutionResult) {
	fixture.service.adapters[mediaOperationAdapterKey(llmproxycontract.MediaCapabilityVideoGenerate, ProviderNameXAI, "grok-imagine-video-1.5")] = mediaOperationContextAdapter{mediaOperationInternalAdapter: fixture.adapter, execute: execute}
}

func (fixture mediaOperationInternalFixture) queuedRecord(t *testing.T, deadline time.Time) mediaOperationRecord {
	t.Helper()
	record := fixture.record(MediaOperationStateQueued, MediaProviderExecutionNotDispatched)
	record.DeadlineAt = deadline
	if err := fixture.database.Model(&record).Update("deadline_at", deadline).Error; err != nil {
		t.Fatal(err)
	}
	return record
}

func (fixture mediaOperationInternalFixture) storedRecord(t *testing.T, operationID string) mediaOperationRecord {
	t.Helper()
	var record mediaOperationRecord
	if err := fixture.database.First(&record, "operation_id = ?", operationID).Error; err != nil {
		t.Fatal(err)
	}
	return record
}

func (fixture mediaOperationInternalFixture) storedClaim(t *testing.T, operationID string) mediaOperationClaimRecord {
	t.Helper()
	var claim mediaOperationClaimRecord
	if err := fixture.database.First(&claim, "operation_id = ?", operationID).Error; err != nil {
		t.Fatal(err)
	}
	return claim
}

func waitForAdapterEntry(t *testing.T, entered <-chan struct{}) {
	t.Helper()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("media operation did not reach the adapter")
	}
}

// The controlled clock advances only when the adapter waits, so slow database
// reads cannot use the time before the deadline.
func TestMediaOperationDeadlineBeforeDispatchFailsAsNotStarted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newMediaOperationInternalFixture(t)
		pool, err := fixture.database.DB()
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		record := fixture.queuedRecord(t, time.Now().UTC().Add(50*time.Millisecond))
		gates := make(chan *upstreamDispatchGate, 1)
		fixture.useContextAdapter(func(ctx context.Context, request MediaOperationExecutionRequest) MediaOperationExecutionResult {
			gates <- request.dispatch
			<-ctx.Done()
			return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ErrorCode: errMediaOperationUnavailable.Error()}
		})
		fixture.service.runOperation("deadline-worker", record.OperationID)
		gate := <-gates
		response, err := fixture.service.store.publicResponse(context.Background(), fixture.tenant.identifier.string(), record.OperationID)
		if err != nil || response.State != MediaOperationStateFailed || response.Error == nil || response.Error.Code != llmproxycontract.ErrorCodeMediaOperationNotStarted {
			t.Fatalf("response=%+v error=%v", response, err)
		}
		if err := gate.open(context.Background()); !errors.Is(err, errUpstreamDispatchSealed) {
			t.Fatalf("expired operation dispatch error=%v", err)
		}
	})
}

func TestMediaOperationShutdownBeforeDispatchRequeuesAndFencesWorker(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	record := fixture.queuedRecord(t, time.Now().UTC().Add(time.Hour))
	workerContext, stopWorkers := context.WithCancel(context.Background())
	defer stopWorkers()
	fixture.service.workerContext = workerContext
	entered := make(chan struct{})
	fixture.useContextAdapter(func(ctx context.Context, _ MediaOperationExecutionRequest) MediaOperationExecutionResult {
		close(entered)
		<-ctx.Done()
		return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationUnavailable.Error()}
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		fixture.service.runOperation("stopped-worker", record.OperationID)
	}()
	waitForAdapterEntry(t, entered)
	running := fixture.storedClaim(t, record.OperationID)
	stopWorkers()
	<-done
	stored, claim := fixture.storedRecord(t, record.OperationID), fixture.storedClaim(t, record.OperationID)
	if stored.PublicState != MediaOperationStateQueued || stored.ProviderExecutionState != MediaProviderExecutionNotDispatched || stored.TerminalAt != nil {
		t.Fatalf("shutdown result state=%s provider=%s", stored.PublicState, stored.ProviderExecutionState)
	}
	if claim.Generation != running.Generation || !claim.ExpiresAt.Equal(fixture.now) {
		t.Fatalf("shutdown claim=%+v running claim=%+v", claim, running)
	}
	fixture.service.workerContext = t.Context()
	var dispatched atomic.Int64
	fixture.useContextAdapter(func(_ context.Context, request MediaOperationExecutionRequest) MediaOperationExecutionResult {
		if err := request.dispatch.open(context.Background()); err != nil {
			t.Errorf("replacement dispatch: %v", err)
		}
		dispatched.Add(1)
		return fixture.adapter.executeResult
	})
	fixture.service.runOperation("replacement-worker", record.OperationID)
	var claims int64
	if err := fixture.database.Model(&mediaOperationClaimRecord{}).Where("operation_id = ?", record.OperationID).Count(&claims).Error; err != nil {
		t.Fatal(err)
	}
	stored = fixture.storedRecord(t, record.OperationID)
	if stored.PublicState != MediaOperationStateSucceeded || dispatched.Load() != 1 || claims != 0 {
		t.Fatalf("replacement state=%s dispatches=%d claims=%d", stored.PublicState, dispatched.Load(), claims)
	}
}

func TestMediaOperationCancellationBeforeDispatchSkipsProvider(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	record := fixture.queuedRecord(t, time.Now().UTC().Add(time.Hour))
	var providerCancels atomic.Int64
	fixture.adapter.cancelHook = func() { providerCancels.Add(1) }
	entered := make(chan struct{})
	var gate *upstreamDispatchGate
	fixture.useContextAdapter(func(ctx context.Context, request MediaOperationExecutionRequest) MediaOperationExecutionResult {
		gate = request.dispatch
		close(entered)
		<-ctx.Done()
		return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationUnavailable.Error()}
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		fixture.service.runOperation("cancelled-worker", record.OperationID)
	}()
	waitForAdapterEntry(t, entered)
	if _, err := fixture.service.cancel(context.Background(), fixture.tenant, record.OperationID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not interrupt the waiting operation")
	}
	stored := fixture.storedRecord(t, record.OperationID)
	if stored.PublicState != MediaOperationStateCancelled || stored.CancellationState != MediaCancellationConfirmed || providerCancels.Load() != 0 {
		t.Fatalf("cancelled state=%s cancellation=%s provider cancels=%d", stored.PublicState, stored.CancellationState, providerCancels.Load())
	}
	if err := gate.open(context.Background()); !errors.Is(err, errUpstreamDispatchSealed) {
		t.Fatalf("cancelled operation dispatch error=%v", err)
	}
}

func TestMediaOperationDispatchReadsCancellationRequestedDuringExecution(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	record := fixture.queuedRecord(t, time.Now().UTC().Add(time.Hour))
	var dispatchError error
	fixture.useContextAdapter(func(_ context.Context, request MediaOperationExecutionRequest) MediaOperationExecutionResult {
		// The cancellation commits before the interrupt reaches the request.
		if err := fixture.database.Model(&mediaOperationRecord{}).Where("operation_id = ?", record.OperationID).Update("cancellation_state", MediaCancellationRequested).Error; err != nil {
			t.Error(err)
		}
		dispatchError = request.dispatch.open(context.Background())
		return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationUnavailable.Error()}
	})
	fixture.service.runOperation("racing-worker", record.OperationID)
	stored := fixture.storedRecord(t, record.OperationID)
	if !errors.Is(dispatchError, errMediaOperationCancelledBeforeDispatch) || stored.PublicState != MediaOperationStateCancelled {
		t.Fatalf("dispatch error=%v state=%s", dispatchError, stored.PublicState)
	}
}

func TestMediaOperationLaunchRunsEachOperationOnceWithoutWorkerLimit(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	workerContext, stopWorkers := context.WithCancel(context.Background())
	fixture.service.workerContext = workerContext
	fixture.service.queue = make(chan string, 8)
	const operations = 4
	records := make([]mediaOperationRecord, operations)
	for index := range records {
		records[index] = fixture.queuedRecord(t, time.Now().UTC().Add(time.Hour))
	}
	var executions sync.Map
	var running atomic.Int64
	release := make(chan struct{})
	allRunning := make(chan struct{})
	fixture.useContextAdapter(func(_ context.Context, request MediaOperationExecutionRequest) MediaOperationExecutionResult {
		count, _ := executions.LoadOrStore(request.OperationID, new(atomic.Int64))
		count.(*atomic.Int64).Add(1)
		if running.Add(1) == operations {
			close(allRunning)
		}
		<-release
		if err := request.dispatch.open(context.Background()); err != nil {
			t.Errorf("dispatch: %v", err)
		}
		return fixture.adapter.executeResult
	})
	fixture.service.workers.Go(fixture.service.launchOperations)
	for _, record := range records {
		fixture.service.enqueue(record.OperationID)
		fixture.service.enqueue(record.OperationID)
	}
	select {
	case <-allRunning:
	case <-time.After(5 * time.Second):
		t.Fatalf("operations did not run together: running=%d", running.Load())
	}
	for _, record := range records {
		fixture.service.enqueue(record.OperationID)
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		pending := 0
		for _, record := range records {
			if _, queued := fixture.service.queued.Load(record.OperationID); queued {
				pending++
			}
		}
		if pending == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("operations retained queue markers: %d", pending)
		}
		time.Sleep(time.Millisecond)
	}
	stopWorkers()
	fixture.service.workers.Wait()
	for _, record := range records {
		count, _ := executions.Load(record.OperationID)
		stored := fixture.storedRecord(t, record.OperationID)
		if count == nil || count.(*atomic.Int64).Load() != 1 || stored.PublicState != MediaOperationStateSucceeded {
			t.Fatalf("operation %s executions=%v state=%s", record.OperationID, count, stored.PublicState)
		}
	}
	late := fixture.queuedRecord(t, time.Now().UTC().Add(time.Hour))
	fixture.service.enqueue(late.OperationID)
	if _, executed := executions.Load(late.OperationID); executed || fixture.storedRecord(t, late.OperationID).PublicState != MediaOperationStateQueued {
		t.Fatal("stopped service launched an operation")
	}
}

func TestMediaOperationRequeueRejectsLostOrChangedClaims(t *testing.T) {
	for _, scenario := range []struct{ name, statement, message string }{
		{name: "claim-lost"},
		{name: "dispatched", statement: "UPDATE media_operation_records SET provider_execution_state = 'dispatched'"},
		{name: "operation-write", statement: "CREATE TRIGGER reject_requeue BEFORE UPDATE OF public_state ON media_operation_records BEGIN SELECT RAISE(ABORT, 'controlled_requeue_failure'); END", message: "requeue media operation"},
		{name: "claim-write", statement: "CREATE TRIGGER reject_claim_release BEFORE UPDATE OF expires_at ON media_operation_claim_records BEGIN SELECT RAISE(ABORT, 'controlled_claim_failure'); END", message: "release requeued claim"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			fixture := newMediaOperationInternalFixture(t)
			queued := fixture.queuedRecord(t, time.Now().UTC().Add(time.Hour))
			record, generation, _, err := fixture.service.claim("requeue-worker", queued.OperationID)
			if err != nil {
				t.Fatal(err)
			}
			if scenario.name == "claim-lost" {
				generation++
			} else if err := fixture.database.Exec(scenario.statement).Error; err != nil {
				t.Fatal(err)
			}
			err = fixture.service.requeueUndispatched(record, generation)
			switch scenario.name {
			case "claim-lost":
				if !errors.Is(err, errJournalClaimLost) {
					t.Fatalf("requeue error=%v", err)
				}
			case "dispatched":
				if !errors.Is(err, errMediaOperationStore) {
					t.Fatalf("requeue error=%v", err)
				}
			default:
				if err == nil || !strings.Contains(err.Error(), scenario.message) {
					t.Fatalf("requeue error=%v", err)
				}
			}
			// A rejected requeue keeps the running claim.
			if stored := fixture.storedRecord(t, queued.OperationID); stored.PublicState != MediaOperationStateRunning {
				t.Fatalf("rejected requeue state=%s", stored.PublicState)
			}
		})
	}
}

func TestMediaOperationStopBeforeAuthorityReadRequeues(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	record := fixture.queuedRecord(t, time.Now().UTC().Add(time.Hour))
	workerContext, stopWorkers := context.WithCancel(context.Background())
	stopWorkers()
	fixture.service.workerContext = workerContext
	fixture.useContextAdapter(func(context.Context, MediaOperationExecutionRequest) MediaOperationExecutionResult {
		t.Error("stopped worker executed the operation")
		return fixture.adapter.executeResult
	})
	if err := fixture.service.executeOperation("stopped-worker", record.OperationID); err != nil {
		t.Fatal(err)
	}
	stored := fixture.storedRecord(t, record.OperationID)
	if stored.PublicState != MediaOperationStateQueued || stored.ProviderExecutionState != MediaProviderExecutionNotDispatched {
		t.Fatalf("stopped authority read state=%s provider=%s", stored.PublicState, stored.ProviderExecutionState)
	}
}

func TestMediaOperationClaimedCancellationSkipsAdapter(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	record := fixture.queuedRecord(t, time.Now().UTC().Add(time.Hour))
	if err := fixture.database.Model(&record).Update("cancellation_state", MediaCancellationRequested).Error; err != nil {
		t.Fatal(err)
	}
	fixture.useContextAdapter(func(context.Context, MediaOperationExecutionRequest) MediaOperationExecutionResult {
		t.Error("cancelled operation reached the adapter")
		return fixture.adapter.executeResult
	})
	fixture.service.runOperation("cancelled-worker", record.OperationID)
	if stored := fixture.storedRecord(t, record.OperationID); stored.PublicState != MediaOperationStateCancelled {
		t.Fatalf("claimed cancellation state=%s", stored.PublicState)
	}
}

func TestMediaOperationLaunchSkipsQueuedWorkAfterStop(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	workerContext, stopWorkers := context.WithCancel(context.Background())
	stopWorkers()
	fixture.service.workerContext = workerContext
	fixture.service.queue = make(chan string, 1)
	record := fixture.queuedRecord(t, time.Now().UTC().Add(time.Hour))
	fixture.useContextAdapter(func(context.Context, MediaOperationExecutionRequest) MediaOperationExecutionResult {
		t.Error("stopped launcher executed an operation")
		return fixture.adapter.executeResult
	})
	fixture.service.queue <- record.OperationID
	// Both select cases are ready, so repeat until the launcher reads the queue.
	for attempt := 0; len(fixture.service.queue) != 0; attempt++ {
		if attempt == 1000 {
			t.Fatal("stopped launcher never read the queue")
		}
		fixture.service.launchOperations()
	}
	fixture.service.workers.Wait()
	if stored := fixture.storedRecord(t, record.OperationID); stored.PublicState != MediaOperationStateQueued {
		t.Fatalf("stopped launcher state=%s", stored.PublicState)
	}
}
