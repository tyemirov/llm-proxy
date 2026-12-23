package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/testhttp"

	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestStructuredAsyncWorkersStopAcceptedWork(t *testing.T) {
	workers := newStructuredRequestWorkers()
	guard := newRequestMemoryGuard(100, time.Millisecond)
	lease, err := guard.acquire(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	started, stopped := make(chan struct{}), make(chan struct{})
	if !workers.start(lease, func(ctx context.Context) {
		if _, bounded := ctx.Deadline(); bounded {
			t.Error("admitted model work has an overall deadline")
		}
		close(started)
		<-ctx.Done()
		close(stopped)
	}) {
		t.Fatal("running application rejected work")
	}
	<-started
	if _, err := guard.acquire(t.Context(), 1); !errors.Is(err, errRequestMemoryCapacityExceeded) {
		t.Fatalf("running worker released its request memory: %v", err)
	}
	workers.stop()
	<-stopped
	assertRequestMemoryAvailable(t, guard, 100)
	rejectedLease, err := guard.acquire(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	if workers.start(rejectedLease, func(context.Context) { t.Error("stopped application dispatched work") }) {
		t.Fatal("stopped application accepted work")
	}
	assertRequestMemoryAvailable(t, guard, 100)
	workers.stop()
}

func TestStructuredAsyncAdmissionExpiresBeforeDispatch(t *testing.T) {
	store, err := newStructuredRequestStore(t.TempDir(), 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	store.workers = newStructuredRequestWorkers()
	managed := newManagedTenantStoreWithDatabase(newFakeManagedTenantDatabase())
	defer managed.close()
	defer store.workers.stop()
	admission, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	publish := store.publish
	store.publish = func(path string, record structuredRequestRecord) error {
		if record.State == structuredRequestStateNotDispatched {
			cancel(errRequestTimeoutBudgetExpired)
		}
		return publish(path, record)
	}
	var calls atomic.Int64
	request, providers := structuredSubmitRequest(nil, "expired-admission", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
		calls.Add(1)
		return textGenerationResult{text: `{"decision":"pass"}`}, nil
	})
	request.structuredAsync = true
	tenant := structuredTestTenant(t, "async-admission-timeout")
	body := []byte(`{"messages":[{"role":"user","content":"review"}]}`)
	ctx, response := structuredSubmitContext(t, admission)
	transferred := submitStructuredChatRequest(ctx, providers, request, tenant, body, store, managed, zap.NewNop().Sugar(), time.Now())
	if transferred || response.Code != http.StatusGatewayTimeout {
		t.Fatalf("expired admission status=%d transferred=%t body=%s", response.Code, transferred, response.Body.String())
	}
	record, err := store.lookup(tenant, request.idempotencyKey)
	if err != nil || record.State != structuredRequestStateNotDispatched || calls.Load() != 0 {
		t.Fatalf("canceled admission state=%q calls=%d error=%v", record.State, calls.Load(), err)
	}
	ctx, response = structuredSubmitContext(t, t.Context())
	if !submitStructuredChatRequest(ctx, providers, request, tenant, body, store, managed, zap.NewNop().Sugar(), time.Now()) || response.Code != http.StatusAccepted {
		t.Fatalf("live replay status=%d body=%s", response.Code, response.Body.String())
	}
	store.workers.active.Wait()
	if calls.Load() != 1 {
		t.Fatalf("live replay made %d provider calls", calls.Load())
	}
}

func TestStructuredAsyncConfirmsTerminalDirectorySync(t *testing.T) {
	root := t.TempDir()
	store, err := newStructuredRequestStore(root, 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	tenant := structuredTestTenant(t, "async-fsync")
	const key, output = "fsync", `{"decision":"pass"}`
	intent := structuredRequestIntent("openai", "gpt", []byte(`{"request":1}`))
	if _, _, err := store.beginWithMode(tenant, key, intent, "openai", "gpt", "proxy-fsync", true); err != nil {
		t.Fatal(err)
	}
	if claimed, err := store.claimDispatch(t.Context(), tenant, key, intent); err != nil || !claimed {
		t.Fatalf("claim=%t error=%v", claimed, err)
	}
	directory := filepath.Join(store.root, sha256Hex(tenant.identifier.string()))
	fileSync := structuredRequestFileSync
	t.Cleanup(func() { structuredRequestFileSync = fileSync })
	syncFailure := errors.New("terminal directory sync failed")
	failDirectorySync := true
	directorySyncs := 0
	structuredRequestFileSync = func(file *os.File) error {
		if file.Name() == directory {
			directorySyncs++
			if failDirectorySync {
				return syncFailure
			}
		}
		return fileSync(file)
	}
	if err := store.succeed(tenant, key, intent, output); !errors.Is(err, syncFailure) {
		t.Fatalf("terminal publication error=%v", err)
	}
	visible, err := store.read(filepath.Join(directory, sha256Hex(key)+".json"))
	if err != nil || visible.State != structuredRequestStateSucceeded {
		t.Fatalf("injection must fail after rename: state=%q error=%v", visible.State, err)
	}
	if _, err := store.lookup(tenant, key); !errors.Is(err, syncFailure) {
		t.Fatalf("status exposed an unconfirmed result: %v", err)
	}
	if _, _, err := store.beginWithMode(tenant, key, intent, "openai", "gpt", "new", true); !errors.Is(err, syncFailure) {
		t.Fatalf("replay exposed an unconfirmed result: %v", err)
	}
	restarted, err := newStructuredRequestStore(root, 3600, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := restarted.lookup(tenant, key); !errors.Is(err, syncFailure) {
		t.Fatalf("restart exposed an unconfirmed result: %v", err)
	}
	failDirectorySync = false
	previousSyncs := directorySyncs
	for range 2 {
		if replayed, err := restarted.lookup(tenant, key); err != nil || replayed.State != structuredRequestStateSucceeded || directorySyncs != previousSyncs+1 {
			t.Fatalf("restart state=%q syncs=%d error=%v", replayed.State, directorySyncs-previousSyncs, err)
		}
	}
	previousSyncs = directorySyncs
	if err := store.succeed(tenant, key, intent, output); err != nil {
		t.Fatal(err)
	}
	confirmed, err := store.lookup(tenant, key)
	if err != nil || confirmed.State != visible.State || confirmed.UpdatedAt != visible.UpdatedAt || directorySyncs != previousSyncs+1 {
		t.Fatalf("confirmation state=%q updated_at=%q syncs=%d error=%v", confirmed.State, confirmed.UpdatedAt, directorySyncs-previousSyncs, err)
	}
}

func TestOpenAPIContractAcceptsAsyncStructuredTerminalReplays(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", openapitest.CanonicalDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{http.StatusRequestEntityTooLarge, http.StatusTooManyRequests, http.StatusServiceUnavailable, http.StatusGatewayTimeout} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			ctx, response := structuredSubmitContext(t, t.Context())
			ctx.Header(llmproxycontract.HeaderRequestTimeoutSeconds, "10")
			ctx.Header(llmproxycontract.HeaderRequestID, "replay-request")
			writeAsyncStructuredRequestRecord(ctx, structuredRequestRecord{
				State: structuredRequestStateFailed, StatusCode: status,
				FailureCode: structuredRequestFailureCause(status), ProxyRequestID: "original-request",
			}, time.Now())
			if err := contract.ValidateResponse(v2Path, http.MethodPost, response.Code, response.Header(), response.Body.Bytes()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStructuredAsyncStoreRetainsAttemptIdentity(t *testing.T) {
	for _, terminal := range []string{structuredRequestStateSucceeded, structuredRequestStateFailed, structuredRequestStateUncertain, structuredRequestStateDispatched, structuredRequestStateNotDispatched} {
		t.Run(terminal, func(t *testing.T) {
			root := t.TempDir()
			store, err := newStructuredRequestStore(root, 1, nil)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Date(2026, 11, 30, 1, 0, 0, 0, time.UTC)
			store.now = func() time.Time { return now }
			tenant := structuredTestTenant(t, "async-identity")
			intent := structuredRequestIntent("openai", "gpt", []byte(`{"request":1}`))
			record, created, err := store.beginWithMode(tenant, "same-attempt", intent, "openai", "gpt", "original", true)
			if err != nil || !created || !record.Asynchronous {
				t.Fatalf("begin record=%+v created=%t error=%v", record, created, err)
			}
			if terminal != structuredRequestStateNotDispatched {
				claimed, err := store.claimDispatch(t.Context(), tenant, "same-attempt", intent)
				if err != nil || !claimed {
					t.Fatalf("claim=%t error=%v", claimed, err)
				}
			}
			switch terminal {
			case structuredRequestStateSucceeded:
				err = store.succeed(tenant, "same-attempt", intent, `{"decision":"pass"}`)
			case structuredRequestStateFailed:
				err = store.fail(tenant, "same-attempt", intent, structuredFailure{status: http.StatusBadGateway})
			case structuredRequestStateUncertain:
				err = store.uncertain(tenant, "same-attempt", intent)
			}
			if err != nil {
				t.Fatal(err)
			}
			now = now.Add(store.retention)
			record, err = store.lookup(tenant, "same-attempt")
			if err != nil {
				t.Fatal(err)
			}
			wantState := terminal
			if terminal == structuredRequestStateSucceeded {
				wantState = structuredRequestStateFailed
				if record.StatusCode != http.StatusGone || record.FailureCode != "structured_request_result_expired" || len(record.Result) != 0 {
					t.Fatalf("expired output retained or identity lost: %+v", record)
				}
			}
			if record.State != wantState {
				t.Fatalf("retained state=%s want=%s", record.State, wantState)
			}
			if terminal != structuredRequestStateDispatched {
				retained, err := json.Marshal(record)
				if err != nil {
					t.Fatal(err)
				}
				for _, write := range []func() error{
					func() error { return store.succeed(tenant, "same-attempt", intent, `{"decision":"return"}`) },
					func() error {
						return store.fail(tenant, "same-attempt", intent, structuredFailure{status: http.StatusServiceUnavailable})
					},
					func() error { return store.uncertain(tenant, "same-attempt", intent) },
				} {
					if err := write(); err != nil {
						t.Fatal(err)
					}
				}
				after, err := store.lookup(tenant, "same-attempt")
				if err != nil {
					t.Fatal(err)
				}
				actual, err := json.Marshal(after)
				if err != nil || string(actual) != string(retained) {
					t.Fatalf("stale terminal writes changed the original attempt: %s want=%s error=%v", actual, retained, err)
				}
			}
			replayed, created, err := store.beginWithMode(tenant, "same-attempt", intent, "openai", "gpt", "replacement", true)
			if err != nil || created || replayed.ProxyRequestID != "original" || replayed.State != wantState {
				t.Fatalf("replay record=%+v created=%t error=%v", replayed, created, err)
			}
			if _, _, err := store.beginWithMode(tenant, "same-attempt", intent, "openai", "gpt", "replacement", false); !errors.Is(err, errStructuredRequestConflict) {
				t.Fatalf("execution preference changed on replay: %v", err)
			}
			if err := store.scan(t.Context()); err != nil {
				t.Fatal(err)
			}
			if record, err = store.lookup(tenant, "same-attempt"); err != nil || record.State != wantState {
				t.Fatalf("scan changed the retained attempt: record=%+v error=%v", record, err)
			}
			restarted, err := newStructuredRequestStore(root, 1, nil)
			if err != nil {
				t.Fatal(err)
			}
			restarted.now = store.now
			if terminal == structuredRequestStateDispatched {
				wantState = structuredRequestStateUncertain
			}
			record, err = restarted.lookup(tenant, "same-attempt")
			if err != nil || record.State != wantState || record.ProxyRequestID != "original" {
				t.Fatalf("restart record=%+v error=%v", record, err)
			}
			now = now.Add(365 * 24 * time.Hour)
			if err := restarted.scan(t.Context()); err != nil {
				t.Fatal(err)
			}
			_, statError := os.Stat(filepath.Join(restarted.root, sha256Hex(tenant.identifier.string()), sha256Hex("same-attempt")+".json"))
			if retained := wantState == structuredRequestStateUncertain; retained != (statError == nil) {
				t.Fatalf("scan retained=%t want=%t error=%v", statError == nil, retained, statError)
			}
		})
	}
}

func TestStructuredAsyncSubmissionAndCompletion(t *testing.T) {
	for _, scenario := range []struct {
		name, output, state string
		providerError       error
		stopBefore          bool
		cancelDuring        bool
		failPublication     bool
		permanentFailure    bool
		wantStatus          int
		wantFailureLogs     int
	}{
		{name: "success", output: `{"decision":"pass"}`, state: structuredRequestStateSucceeded, wantStatus: http.StatusAccepted},
		{name: "invalid schema output", output: `{"other":"value"}`, state: structuredRequestStateFailed, wantStatus: http.StatusAccepted, wantFailureLogs: 1},
		{name: "provider failure", providerError: ErrProviderAPI, state: structuredRequestStateFailed, wantStatus: http.StatusAccepted, wantFailureLogs: 1},
		{name: "queue exhaustion", providerError: textSubmissionError(errors.Join(errUpstreamNotDispatched, errQueueFull)), state: structuredRequestStateFailed, wantStatus: http.StatusAccepted},
		{name: "lost provider response", providerError: textSubmissionError(io.ErrUnexpectedEOF), state: structuredRequestStateUncertain, wantStatus: http.StatusAccepted},
		{name: "provider rate limit", providerError: ErrProviderRateLimited, state: structuredRequestStateFailed, wantStatus: http.StatusAccepted, wantFailureLogs: 1},
		{name: "worker shutdown", cancelDuring: true, state: structuredRequestStateUncertain, wantStatus: http.StatusAccepted},
		{name: "closed admission", stopBefore: true, state: structuredRequestStateFailed, wantStatus: http.StatusServiceUnavailable},
		{name: "closed admission publication failure", stopBefore: true, failPublication: true, state: structuredRequestStateUncertain, wantStatus: http.StatusServiceUnavailable},
		{name: "completion publication recovery", output: `{"decision":"pass"}`, failPublication: true, state: structuredRequestStateSucceeded, wantStatus: http.StatusAccepted},
		{name: "publication shutdown", output: `{"decision":"pass"}`, failPublication: true, permanentFailure: true, state: structuredRequestStateUncertain, wantStatus: http.StatusAccepted},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			store, err := newStructuredRequestStore(t.TempDir(), 3600, nil)
			if err != nil {
				t.Fatal(err)
			}
			workers := newStructuredRequestWorkers()
			store.workers = workers
			defer workers.stop()
			if scenario.stopBefore {
				workers.stop()
			}
			database := newFakeManagedTenantDatabase()
			managed := newManagedTenantStoreWithDatabase(database)
			defer managed.close()
			tenant := structuredTestTenant(t, "async-submit")
			schema, err := newStructuredOutputSchema(json.RawMessage(`{"schema":{"type":"object","required":["decision"],"properties":{"decision":{"type":"string"}}}}`))
			if err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int64
			var publicationAttempts atomic.Int64
			publicationFailed := make(chan struct{})
			publish := store.publish
			if scenario.failPublication {
				store.publish = func(path string, record structuredRequestRecord) error {
					if record.State == structuredRequestStateSucceeded || record.State == structuredRequestStateFailed || record.State == structuredRequestStateUncertain {
						attempt := publicationAttempts.Add(1)
						if attempt == 1 {
							close(publicationFailed)
						}
						if attempt == 1 || scenario.stopBefore || scenario.permanentFailure {
							return errors.New("terminal publication rejected")
						}
					}
					return publish(path, record)
				}
			}
			usage, err := newTokenUsage(7, 3, 10)
			if err != nil {
				t.Fatal(err)
			}
			entered, complete := make(chan struct{}), make(chan struct{})
			request, providers := structuredSubmitRequest(schema, "async-original", func(ctx context.Context, _ *providerRouter, _ chatRequestParameters, _ *zap.SugaredLogger) (textGenerationResult, error) {
				calls.Add(1)
				close(entered)
				if scenario.cancelDuring {
					<-ctx.Done()
					return textGenerationResult{}, ctx.Err()
				}
				<-complete
				return textGenerationResult{text: scenario.output, usage: usage}, scenario.providerError
			})
			request.structuredAsync = true
			ctx, response := structuredSubmitContext(t, context.Background())
			body := []byte(`{"messages":[{"role":"user","content":"review"}]}`)
			core, logs := observer.New(zap.DebugLevel)
			transferred := submitStructuredChatRequest(ctx, providers, request, tenant, body, store, managed, zap.New(core).Sugar(), time.Now())
			if response.Code != scenario.wantStatus || transferred != !scenario.stopBefore {
				t.Fatalf("admission status=%d transferred=%t body=%s", response.Code, transferred, response.Body.String())
			}
			if transferred {
				<-entered
				if response.Header().Get(llmproxycontract.HeaderPreferenceApplied) != llmproxycontract.PreferenceRespondAsync {
					t.Fatal("missing asynchronous admission acknowledgment")
				}
				if !scenario.cancelDuring {
					close(complete)
					if scenario.permanentFailure {
						<-publicationFailed
						workers.stop()
					} else {
						workers.active.Wait()
					}
				} else {
					workers.stop()
				}
			}
			// The execution ended, so a record without a saved result is uncertain.
			store.publish = publish
			record, err := store.lookup(tenant, request.idempotencyKey)
			if err != nil || record.State != scenario.state {
				t.Fatalf("completion record=%+v error=%v", record, err)
			}
			if errors.Is(scenario.providerError, errQueueFull) && (record.StatusCode != http.StatusServiceUnavailable || record.FailureCode != llmproxycontract.ErrorCodeServiceUnavailable) {
				t.Fatalf("queue exhaustion status=%d cause=%q", record.StatusCode, record.FailureCode)
			}
			if got := logs.FilterMessage(logEventProviderFailure).Len(); got != scenario.wantFailureLogs {
				t.Fatalf("provider failure logs=%d want=%d", got, scenario.wantFailureLogs)
			}
			wantCalls := int64(1)
			if scenario.stopBefore {
				wantCalls = 0
			}
			if calls.Load() != wantCalls {
				t.Fatalf("provider calls=%d want=%d", calls.Load(), wantCalls)
			}
			if record.State != structuredRequestStateSucceeded && len(record.Result) != 0 {
				t.Fatal("unassessed operation published a candidate result")
			}
			if scenario.failPublication && !scenario.stopBefore && !scenario.permanentFailure {
				if publicationAttempts.Load() != 2 {
					t.Fatalf("terminal publication attempts=%d want=2", publicationAttempts.Load())
				}
			}
			ctx, replay := structuredSubmitContext(t, context.Background())
			if submitStructuredChatRequest(ctx, providers, request, tenant, body, store, managed, zap.NewNop().Sugar(), time.Now()) {
				t.Fatal("terminal replay transferred work to another provider call")
			}
			if replay.Code != record.StatusCode || replay.Header().Get(llmproxycontract.HeaderPreferenceApplied) != llmproxycontract.PreferenceRespondAsync || calls.Load() != wantCalls {
				t.Fatalf("terminal replay status=%d want=%d calls=%d", replay.Code, record.StatusCode, calls.Load())
			}
			if scenario.name == "success" {
				managed.usageWriter.close()
				if len(database.usageEvents) != 1 {
					t.Fatalf("asynchronous usage event count=%d want=1", len(database.usageEvents))
				}
				event := database.usageEvents[0]
				if event.ProviderID != "openai" || event.ModelID != "gpt" || event.TenantID != tenant.identifier.string() || event.OutcomeCode != managedUsageOutcomeSuccess || event.StatusCode != http.StatusOK || event.RequestTokens != 7 || event.ResponseTokens != 3 || event.TotalTokens != 10 {
					t.Fatalf("asynchronous completion usage=%+v", event)
				}
			}
		})
	}
}

func TestStructuredAsyncTerminalReplayPreservesExpiry(t *testing.T) {
	store, err := newStructuredRequestStore(t.TempDir(), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 30, 1, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	tenant := structuredTestTenant(t, "async-expiry")
	managed := newManagedTenantStoreWithDatabase(newFakeManagedTenantDatabase())
	defer managed.close()
	schema, err := newStructuredOutputSchema(json.RawMessage(`{"schema":{"type":"object","required":["decision"],"properties":{"decision":{"type":"string"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	request, providers := structuredSubmitRequest(schema, "retained-result", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
		t.Error("a terminal result triggered provider execution")
		return textGenerationResult{}, ErrProviderAPI
	})
	request.structuredAsync = true
	body := []byte(`{"messages":[{"role":"user","content":"review"}]}`)
	canonical, err := canonicalJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	intent := structuredRequestIntent("openai", "gpt", canonical)
	if _, _, err := store.beginWithMode(tenant, request.idempotencyKey, intent, "openai", "gpt", "original-result", true); err != nil {
		t.Fatal(err)
	}
	if claimed, err := store.claimDispatch(t.Context(), tenant, request.idempotencyKey, intent); err != nil || !claimed {
		t.Fatalf("claim=%t error=%v", claimed, err)
	}
	if err := store.succeed(tenant, request.idempotencyKey, intent, `{"decision":"pass"}`); err != nil {
		t.Fatal(err)
	}
	completedAt := now.Format(time.RFC3339Nano)
	now = now.Add(500 * time.Millisecond)
	ctx, response := structuredSubmitContext(t, context.Background())
	if submitStructuredChatRequest(ctx, providers, request, tenant, body, store, managed, zap.NewNop().Sugar(), now) || response.Code != http.StatusOK {
		t.Fatalf("terminal replay status=%d body=%s", response.Code, response.Body.String())
	}
	record, err := store.lookup(tenant, request.idempotencyKey)
	if err != nil || record.UpdatedAt != completedAt {
		t.Fatalf("terminal replay changed retention origin: updated=%s completed=%s error=%v", record.UpdatedAt, completedAt, err)
	}
	now = now.Add(501 * time.Millisecond)
	record, err = store.lookup(tenant, request.idempotencyKey)
	if err != nil || record.StatusCode != http.StatusGone || len(record.Result) != 0 || record.ProxyRequestID != "original-result" {
		t.Fatalf("terminal result did not expire from its original completion: %+v error=%v", record, err)
	}
}

func TestStructuredAsyncConcurrentAdmissionObservesExistingOwner(t *testing.T) {
	for _, state := range []string{structuredRequestStateDispatched, structuredRequestStateSucceeded} {
		t.Run(state, func(t *testing.T) {
			store, err := newStructuredRequestStore(t.TempDir(), 3600, nil)
			if err != nil {
				t.Fatal(err)
			}
			tenant := structuredTestTenant(t, "async-raced-claim")
			managed := newManagedTenantStoreWithDatabase(newFakeManagedTenantDatabase())
			defer managed.close()
			schema, err := newStructuredOutputSchema(json.RawMessage(`{"schema":{"type":"object","required":["decision"],"properties":{"decision":{"type":"string"}}}}`))
			if err != nil {
				t.Fatal(err)
			}
			request, providers := structuredSubmitRequest(schema, "raced-owner", func(context.Context, *providerRouter, chatRequestParameters, *zap.SugaredLogger) (textGenerationResult, error) {
				t.Error("losing concurrent admission dispatched provider work")
				return textGenerationResult{}, ErrProviderAPI
			})
			request.structuredAsync = true
			body := []byte(`{"messages":[{"role":"user","content":"review"}]}`)
			canonical, err := canonicalJSON(body)
			if err != nil {
				t.Fatal(err)
			}
			intent := structuredRequestIntent("openai", "gpt", canonical)
			original, _, err := store.beginWithMode(tenant, request.idempotencyKey, intent, "openai", "gpt", "original-owner", true)
			if err != nil {
				t.Fatal(err)
			}
			now, err := time.Parse(time.RFC3339Nano, original.UpdatedAt)
			if err != nil {
				t.Fatal(err)
			}
			store.now = func() time.Time { return now.Add(time.Second) }
			read, publish := store.read, store.publish
			reads := 0
			store.read = func(path string) (structuredRequestRecord, error) {
				record, err := read(path)
				reads++
				if err == nil && reads == 2 {
					// The competing request wins between this caller's admission
					// snapshot and its dispatch claim.
					record.State = state
					if state == structuredRequestStateSucceeded {
						record.StatusCode = http.StatusOK
						record.CompletedAt = original.UpdatedAt
						record.Result = json.RawMessage(`{"decision":"pass"}`)
					}
					err = publish(path, record)
					if state == structuredRequestStateDispatched {
						store.dispatched.Store(path, record.ProxyRequestID)
					}
				}
				return record, err
			}
			ctx, response := structuredSubmitContext(t, context.Background())
			if submitStructuredChatRequest(ctx, providers, request, tenant, body, store, managed, zap.NewNop().Sugar(), now) {
				t.Fatal("concurrent admission transferred work twice")
			}
			wantStatus := http.StatusAccepted
			if state == structuredRequestStateSucceeded {
				wantStatus = http.StatusOK
			}
			if response.Code != wantStatus || response.Header().Get(llmproxycontract.HeaderPreferenceApplied) != llmproxycontract.PreferenceRespondAsync {
				t.Fatalf("concurrent replay status=%d body=%s", response.Code, response.Body.String())
			}
			record, err := store.lookup(tenant, request.idempotencyKey)
			if err != nil || record.UpdatedAt != original.UpdatedAt || record.ProxyRequestID != original.ProxyRequestID {
				t.Fatalf("losing claim changed original work: %+v error=%v", record, err)
			}
		})
	}
}

func TestStructuredAsyncRejectsConflictingOptions(t *testing.T) {
	secret := "async-options-secret"
	tenant := StandardManagedTenantTestConfiguration(secret)
	tenant.Defaults.Model = "gpt-6-sol"
	router, err := BuildRouterWithManagedTenantForTest(t, Configuration{AssetStorePath: t.TempDir(), RequestTimeoutSeconds: 10}, zap.NewNop().Sugar(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		name, body, timeout string
	}{
		{name: "missing schema", body: `{"model":"gpt-6-sol","messages":[{"role":"user","content":"review"}]}`},
		{name: "total deadline", body: identityConcurrencyBody, timeout: "5"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			request := testhttp.BearerRequest(http.MethodPost, "/v2", strings.NewReader(scenario.body), secret)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set(llmproxycontract.HeaderPrefer, llmproxycontract.PreferenceRespondAsync)
			if scenario.name != "missing schema" {
				request.Header.Set(llmproxycontract.HeaderIdempotencyKey, "async-options")
			}
			if scenario.timeout != "" {
				request.Header.Set(llmproxycontract.HeaderRequestTimeoutSeconds, scenario.timeout)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), llmproxycontract.ErrorCodeStructuredRequestInvalid) {
				t.Fatalf("conflicting options status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}
