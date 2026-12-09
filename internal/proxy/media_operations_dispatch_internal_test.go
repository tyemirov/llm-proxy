package proxy

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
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

func TestMediaOperationDeadlineBeforeDispatchFailsAsNotStarted(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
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
