package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

func TestStructuredAsyncWorkersStopAcceptedWork(t *testing.T) {
	workers := newStructuredRequestWorkers()
	started, stopped := make(chan struct{}), make(chan struct{})
	if !workers.start(func(ctx context.Context) {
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
	workers.stop()
	<-stopped
	if workers.start(func(context.Context) { t.Error("stopped application dispatched work") }) {
		t.Fatal("stopped application accepted work")
	}
	workers.stop()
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
				claimed, err := store.claimDispatch(tenant, "same-attempt", intent)
				if err != nil || !claimed {
					t.Fatalf("claim=%t error=%v", claimed, err)
				}
			}
			switch terminal {
			case structuredRequestStateSucceeded:
				err = store.succeed(tenant, "same-attempt", intent, `{"decision":"pass"}`)
			case structuredRequestStateFailed:
				err = store.fail(tenant, "same-attempt", intent, http.StatusBadGateway, "provider_error")
			case structuredRequestStateUncertain:
				err = store.uncertain(tenant, "same-attempt", intent)
			}
			if err != nil {
				t.Fatal(err)
			}
			now = now.Add(365 * 24 * time.Hour)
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
						return store.fail(tenant, "same-attempt", intent, http.StatusServiceUnavailable, "changed_failure")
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
			if err := store.recoverInterrupted(); err != nil {
				t.Fatal(err)
			}
			if terminal == structuredRequestStateDispatched {
				wantState = structuredRequestStateUncertain
			}
			record, err = store.lookup(tenant, "same-attempt")
			if err != nil || record.State != wantState || record.ProxyRequestID != "original" {
				t.Fatalf("restart record=%+v error=%v", record, err)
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
		visibleFailure      bool
		wantStatus          int
	}{
		{name: "success", output: `{"decision":"pass"}`, state: structuredRequestStateSucceeded, wantStatus: http.StatusAccepted},
		{name: "invalid schema output", output: `{"other":"value"}`, state: structuredRequestStateFailed, wantStatus: http.StatusAccepted},
		{name: "provider failure", providerError: ErrProviderAPI, state: structuredRequestStateFailed, wantStatus: http.StatusAccepted},
		{name: "worker shutdown", cancelDuring: true, state: structuredRequestStateUncertain, wantStatus: http.StatusAccepted},
		{name: "closed admission", stopBefore: true, state: structuredRequestStateFailed, wantStatus: http.StatusServiceUnavailable},
		{name: "closed admission publication failure", stopBefore: true, failPublication: true, state: structuredRequestStateDispatched, wantStatus: http.StatusServiceUnavailable},
		{name: "completion publication recovery", output: `{"decision":"pass"}`, failPublication: true, state: structuredRequestStateSucceeded, wantStatus: http.StatusAccepted},
		{name: "completion synchronization recovery", output: `{"decision":"pass"}`, failPublication: true, visibleFailure: true, state: structuredRequestStateSucceeded, wantStatus: http.StatusAccepted},
		{name: "publication shutdown", output: `{"decision":"pass"}`, failPublication: true, permanentFailure: true, state: structuredRequestStateDispatched, wantStatus: http.StatusAccepted},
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
			var firstPublishedAt string
			publicationFailed := make(chan struct{})
			if scenario.failPublication {
				publish := store.publish
				store.publish = func(path string, record structuredRequestRecord) error {
					if record.State == structuredRequestStateSucceeded || record.State == structuredRequestStateFailed || record.State == structuredRequestStateUncertain {
						attempt := publicationAttempts.Add(1)
						if attempt == 1 {
							close(publicationFailed)
							if scenario.visibleFailure {
								if err := publish(path, record); err != nil {
									return err
								}
								firstPublishedAt = record.UpdatedAt
							}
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
			transferred := submitStructuredChatRequest(ctx, providers, request, tenant, body, store, managed, zap.NewNop().Sugar(), time.Now())
			if response.Code != scenario.wantStatus || transferred != !scenario.stopBefore {
				t.Fatalf("admission status=%d transferred=%t body=%s", response.Code, transferred, response.Body.String())
			}
			if transferred {
				<-entered
				if response.Header().Get(headerPreferenceApplied) != preferRespondAsync {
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
			record, err := store.lookup(tenant, request.idempotencyKey)
			if err != nil || record.State != scenario.state {
				t.Fatalf("completion record=%+v error=%v", record, err)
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
				wantPublications := int64(2)
				if scenario.visibleFailure {
					wantPublications = 1
					if record.UpdatedAt != firstPublishedAt {
						t.Fatalf("publication recovery changed the original result time: %s want=%s", record.UpdatedAt, firstPublishedAt)
					}
				}
				if publicationAttempts.Load() != wantPublications {
					t.Fatalf("terminal publication attempts=%d want=%d", publicationAttempts.Load(), wantPublications)
				}
			}
			if record.State != structuredRequestStateDispatched {
				ctx, replay := structuredSubmitContext(t, context.Background())
				if submitStructuredChatRequest(ctx, providers, request, tenant, body, store, managed, zap.NewNop().Sugar(), time.Now()) {
					t.Fatal("terminal replay transferred work to another provider call")
				}
				if replay.Code != record.StatusCode || replay.Header().Get(headerPreferenceApplied) != preferRespondAsync || calls.Load() != wantCalls {
					t.Fatalf("terminal replay status=%d want=%d calls=%d", replay.Code, record.StatusCode, calls.Load())
				}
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
	if claimed, err := store.claimDispatch(tenant, request.idempotencyKey, intent); err != nil || !claimed {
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
			if response.Code != wantStatus || response.Header().Get(headerPreferenceApplied) != preferRespondAsync {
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
			request := httptest.NewRequest(http.MethodPost, "/v2?key="+secret, strings.NewReader(scenario.body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set(headerPrefer, preferRespondAsync)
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
