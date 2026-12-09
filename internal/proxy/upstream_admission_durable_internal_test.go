package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
)

// durableAdmissionTestScheduler gives origin A three active and one queued
// permit. Durable work may hold two admitted permits there: the active
// capacity that remains after the interactive reserve.
func durableAdmissionTestScheduler(t *testing.T, change func(*UpstreamCapacityConfiguration)) *upstreamAdmissionScheduler {
	t.Helper()
	raw := admissionTestConfiguration()
	raw.Tenant = UpstreamCapacityLimit{Active: 3, Admitted: 16}
	raw.Account = UpstreamCapacityLimit{Active: 3, Admitted: 16}
	raw.Media = UpstreamCapacityLimit{Active: 4, Admitted: 16}
	raw.Origins[0] = UpstreamOriginCapacity{Origin: admissionOriginA, Active: 3, Queued: 1}
	if change != nil {
		change(&raw)
	}
	return admissionTestScheduler(t, raw, upstreamRateLimits{})
}

func admitDurableTestRequest(t *testing.T, scheduler *upstreamAdmissionScheduler, ctx context.Context, tenant, operationID string) *upstreamAdmission {
	t.Helper()
	admission, err := scheduler.admit(ctx, admissionOriginA, upstreamRequestScope{tenant: tenant, account: tenant, operationID: operationID, class: upstreamMedia}, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	return admission
}

func admitInteractiveTestRequest(t *testing.T, scheduler *upstreamAdmissionScheduler, tenant string) *upstreamAdmission {
	t.Helper()
	admission, err := scheduler.admit(context.Background(), admissionOriginA, upstreamRequestScope{tenant: tenant, account: tenant, class: upstreamInteractive}, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	return admission
}

func TestUpstreamAdmissionSchedulerDefersDurableWorkAndKeepsQueueForInteractive(t *testing.T) {
	scheduler := durableAdmissionTestScheduler(t, nil)
	now := time.Unix(100, 0)
	first := admitDurableTestRequest(t, scheduler, context.Background(), "tenant", "mop_first")
	second := admitDurableTestRequest(t, scheduler, context.Background(), "tenant", "mop_second")
	waiting := admitDurableTestRequest(t, scheduler, context.Background(), "tenant", "mop_waiting")
	if first.state != upstreamAdmissionActive || second.state != upstreamAdmissionActive {
		t.Fatal("durable work did not take the bulk active permits")
	}
	if waiting.state != upstreamAdmissionWaiting || !waiting.deferred || scheduler.usage.admitted != 2 || scheduler.origins[admissionOriginA].usage.admitted != 2 {
		t.Fatalf("deferred work consumed capacity: state=%v usage=%+v", waiting.state, scheduler.usage)
	}
	interactive := admitInteractiveTestRequest(t, scheduler, "other")
	queuedInteractive := admitInteractiveTestRequest(t, scheduler, "other")
	if interactive.state != upstreamAdmissionActive || queuedInteractive.state != upstreamAdmissionQueued {
		t.Fatalf("waiting durable work took interactive capacity: active=%v queued=%v", interactive.state, queuedInteractive.state)
	}
	if _, err := scheduler.admit(context.Background(), admissionOriginA, upstreamRequestScope{tenant: "tenant", account: "tenant", class: upstreamMedia}, now); !errors.Is(err, errQueueFull) {
		t.Fatalf("request without an operation error=%v", err)
	}
	releaseTestAdmission(scheduler, first, now)
	if queuedInteractive.state != upstreamAdmissionActive || waiting.state != upstreamAdmissionQueued {
		t.Fatalf("released capacity did not start queued work and promote deferred work: interactive=%v waiting=%v", queuedInteractive.state, waiting.state)
	}
	releaseTestAdmission(scheduler, interactive, now)
	if waiting.state != upstreamAdmissionActive {
		t.Fatalf("promoted durable work did not start: %v", waiting.state)
	}
	for _, admission := range []*upstreamAdmission{second, queuedInteractive, waiting} {
		releaseTestAdmission(scheduler, admission, now)
	}
	if scheduler.usage != (upstreamCapacityUsage{}) || len(scheduler.origins[admissionOriginA].tenantOrder) != 0 {
		t.Fatal("finished durable work retained capacity or tenant state")
	}
}

func TestUpstreamAdmissionSchedulerPromotesWaitingTenantsRoundRobin(t *testing.T) {
	scheduler := durableAdmissionTestScheduler(t, nil)
	now := time.Unix(100, 0)
	holders := []*upstreamAdmission{
		admitDurableTestRequest(t, scheduler, context.Background(), "holder", "mop_holder_one"),
		admitDurableTestRequest(t, scheduler, context.Background(), "holder", "mop_holder_two"),
	}
	waiters := map[string]*upstreamAdmission{}
	for _, name := range []string{"a1", "a2", "a3", "b1", "b2"} {
		waiters[name] = admitDurableTestRequest(t, scheduler, context.Background(), "tenant-"+name[:1], "mop_"+name)
		if waiters[name].state != upstreamAdmissionWaiting {
			t.Fatalf("%s was not deferred", name)
		}
	}
	promoted := []string{}
	release := func(admission *upstreamAdmission) {
		releaseTestAdmission(scheduler, admission, now)
		for _, name := range []string{"a1", "a2", "a3", "b1", "b2"} {
			if waiters[name].state != upstreamAdmissionWaiting && !slices.Contains(promoted, name) {
				promoted = append(promoted, name)
			}
		}
	}
	for _, holder := range holders {
		release(holder)
	}
	for len(promoted) < len(waiters) {
		progressed := false
		for _, name := range promoted {
			if waiters[name].state == upstreamAdmissionActive {
				release(waiters[name])
				progressed = true
				break
			}
		}
		if !progressed {
			t.Fatalf("deferred work stalled after %v", promoted)
		}
	}
	if !slices.Equal(promoted, []string{"a1", "b1", "a2", "b2", "a3"}) {
		t.Fatalf("waiting tenants were not served round-robin: %v", promoted)
	}
	for _, name := range promoted {
		if waiters[name].state != upstreamAdmissionReleased {
			releaseTestAdmission(scheduler, waiters[name], now)
		}
	}
	if scheduler.usage != (upstreamCapacityUsage{}) || len(scheduler.origins[admissionOriginA].tenantOrder) != 0 {
		t.Fatal("round-robin promotion retained capacity or tenant state")
	}
}

func TestUpstreamAdmissionSchedulerStartsDeferredWorkPastBlockedQueue(t *testing.T) {
	scheduler := durableAdmissionTestScheduler(t, func(raw *UpstreamCapacityConfiguration) {
		raw.Tenant = UpstreamCapacityLimit{Active: 2, Admitted: 16}
		raw.Origins[0] = UpstreamOriginCapacity{Origin: admissionOriginA, Active: 4, Queued: 1}
	})
	now := time.Unix(100, 0)
	activeA := admitDurableTestRequest(t, scheduler, context.Background(), "tenant-a", "mop_active_a")
	blockedA := admitDurableTestRequest(t, scheduler, context.Background(), "tenant-a", "mop_blocked_a")
	activeB := admitDurableTestRequest(t, scheduler, context.Background(), "tenant-b", "mop_active_b")
	waitingB := admitDurableTestRequest(t, scheduler, context.Background(), "tenant-b", "mop_waiting_b")
	if activeA.state != upstreamAdmissionActive || blockedA.state != upstreamAdmissionQueued || activeB.state != upstreamAdmissionActive || waitingB.state != upstreamAdmissionWaiting {
		t.Fatal("fixture did not block the queue behind a tenant limit")
	}
	releaseTestAdmission(scheduler, activeB, now)
	if waitingB.state != upstreamAdmissionActive || blockedA.state != upstreamAdmissionQueued {
		t.Fatalf("deferred work did not take the free active permit: waiting=%v blocked=%v", waitingB.state, blockedA.state)
	}
	for _, admission := range []*upstreamAdmission{activeA, blockedA, waitingB} {
		releaseTestAdmission(scheduler, admission, now)
	}
	if scheduler.usage != (upstreamCapacityUsage{}) {
		t.Fatal("blocked queue retained capacity")
	}
}

func TestUpstreamAdmissionSchedulerReleasesCancelledDeferredWork(t *testing.T) {
	scheduler := durableAdmissionTestScheduler(t, nil)
	now := time.Unix(100, 0)
	holders := []*upstreamAdmission{
		admitDurableTestRequest(t, scheduler, context.Background(), "holder", "mop_holder_one"),
		admitDurableTestRequest(t, scheduler, context.Background(), "holder", "mop_holder_two"),
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancelled := admitDurableTestRequest(t, scheduler, ctx, "tenant-a", "mop_cancelled")
	next := admitDurableTestRequest(t, scheduler, context.Background(), "tenant-b", "mop_next")
	cancel()
	releaseTestAdmission(scheduler, holders[0], now)
	if cancelled.state != upstreamAdmissionWaiting || next.state != upstreamAdmissionActive {
		t.Fatalf("cancelled deferred work took capacity: cancelled=%v next=%v", cancelled.state, next.state)
	}
	releaseTestAdmission(scheduler, cancelled, now)
	if cancelled.state != upstreamAdmissionReleased || scheduler.origins[admissionOriginA].tenants["tenant-a"] != nil {
		t.Fatal("cancelled deferred work retained tenant state")
	}
	for _, admission := range []*upstreamAdmission{holders[1], next} {
		releaseTestAdmission(scheduler, admission, now)
	}
	if scheduler.usage != (upstreamCapacityUsage{}) || len(scheduler.origins[admissionOriginA].tenantOrder) != 0 {
		t.Fatal("cancelled deferred work retained capacity")
	}
}

func TestUpstreamAdmissionHTTPDurableRequestWaitsAndOpensDispatchAtTransport(t *testing.T) {
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseHeld := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseHeld()
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		if request.URL.Path == "/hold" {
			<-release
		}
		_, _ = io.WriteString(writer, "done")
	}))
	defer upstream.Close()
	raw := admissionTestConfiguration()
	raw.Origins = []UpstreamOriginCapacity{{Origin: upstream.URL, Active: 3, Queued: 1}, {Origin: admissionOriginB, Active: 2, Queued: 1}}
	capacity, err := newUpstreamCapacity(raw, upstreamRateLimits{})
	if err != nil {
		t.Fatal(err)
	}
	var transitions atomic.Int64
	gate := &upstreamDispatchGate{transition: func() error {
		transitions.Add(1)
		return nil
	}}
	doer := newAdmissionHTTPDoer(dispatchGateHTTPDoer{next: http.DefaultClient}, capacity, upstreamRateLimits{}, zap.NewNop().Sugar(), systemUpstreamAdmissionClock{}).(*admissionHTTPDoer)
	send := func(path, operationID string, gate *upstreamDispatchGate) (*http.Response, error) {
		ctx := requestContextWithUpstreamScope(context.Background(), upstreamRequestScope{tenant: "tenant", account: "account", operationID: operationID, class: upstreamMedia, dispatch: gate})
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, upstream.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		return doer.Do(request)
	}
	heldDone := make(chan error, 2)
	for _, operationID := range []string{"mop_held_one", "mop_held_two"} {
		go func() {
			response, err := send("/hold", operationID, nil)
			if err == nil {
				err = response.Body.Close()
			}
			heldDone <- err
		}()
	}
	deadline := time.Now().Add(5 * time.Second)
	for calls.Load() < 2 {
		if time.Now().After(deadline) {
			t.Fatal("held requests did not fill the origin")
		}
		time.Sleep(time.Millisecond)
	}
	waitingDone := make(chan error, 1)
	go func() {
		response, err := send("/durable", "mop_durable", gate)
		if err == nil {
			err = response.Body.Close()
		}
		waitingDone <- err
	}()
	time.Sleep(50 * time.Millisecond)
	if transitions.Load() != 0 {
		t.Fatal("dispatch opened before the durable request reached the transport")
	}
	if waiting := deferredAdmissions(doer); waiting != 1 {
		t.Fatalf("deferred admissions=%d want=1", waiting)
	}
	releaseHeld()
	for range 2 {
		if err := <-heldDone; err != nil {
			t.Fatal(err)
		}
	}
	if err := <-waitingDone; err != nil {
		t.Fatalf("durable request failed instead of waiting: %v", err)
	}
	if transitions.Load() != 1 || calls.Load() != 3 {
		t.Fatalf("dispatch transitions=%d calls=%d", transitions.Load(), calls.Load())
	}
	if undispatched, _ := gate.seal(); undispatched {
		t.Fatal("dispatched gate sealed as undispatched")
	}
	assertAdmissionHTTPIdle(t, doer)
}

func TestUpstreamDispatchGateSealPreventsLaterDispatch(t *testing.T) {
	failure := errors.New("controlled dispatch failure")
	failed := &upstreamDispatchGate{transition: func() error { return failure }}
	if err := failed.open(context.Background()); !errors.Is(err, failure) {
		t.Fatalf("failed transition error=%v", err)
	}
	if undispatched, err := failed.seal(); !undispatched || !errors.Is(err, failure) {
		t.Fatalf("failed gate seal=%v error=%v", undispatched, err)
	}
	var transitions atomic.Int64
	sealed := &upstreamDispatchGate{transition: func() error {
		transitions.Add(1)
		return nil
	}}
	if undispatched, err := sealed.seal(); !undispatched || err != nil {
		t.Fatalf("idle gate seal=%v error=%v", undispatched, err)
	}
	if err := sealed.open(context.Background()); !errors.Is(err, errUpstreamDispatchSealed) || transitions.Load() != 0 {
		t.Fatalf("sealed gate opened: error=%v transitions=%d", err, transitions.Load())
	}
	ended, endRequest := context.WithCancel(context.Background())
	endRequest()
	var lateTransitions atomic.Int64
	late := &upstreamDispatchGate{transition: func() error {
		lateTransitions.Add(1)
		return nil
	}}
	if err := late.open(ended); !errors.Is(err, context.Canceled) || lateTransitions.Load() != 0 {
		t.Fatalf("ended request opened dispatch: error=%v transitions=%d", err, lateTransitions.Load())
	}
	if undispatched, err := late.seal(); !undispatched || err != nil {
		t.Fatalf("ended request seal=%v error=%v", undispatched, err)
	}
	response, err := dispatchGateHTTPDoer{next: gateTestTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("sealed gate reached the transport")
		return nil, nil
	})}.Do(httptest.NewRequestWithContext(requestContextWithUpstreamScope(context.Background(), upstreamRequestScope{dispatch: sealed}), http.MethodGet, "https://provider.example", nil))
	if response != nil || !errors.Is(err, errUpstreamNotDispatched) || !errors.Is(err, errUpstreamDispatchSealed) {
		t.Fatalf("sealed gate response=%v error=%v", response, err)
	}
}

type gateTestTransport func(*http.Request) (*http.Response, error)

func (transport gateTestTransport) Do(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func deferredAdmissions(doer *admissionHTTPDoer) int {
	doer.scheduler.mutex.Lock()
	defer doer.scheduler.mutex.Unlock()
	waiting := 0
	for _, origin := range doer.scheduler.origins {
		for _, tenant := range origin.tenantOrder {
			waiting += len(tenant.waiting)
		}
	}
	return waiting
}

func TestUpstreamDispatchGateKeepsTransitionFailure(t *testing.T) {
	failure := errors.New("controlled dispatch failure")
	var transitions atomic.Int64
	gate := &upstreamDispatchGate{transition: func() error {
		transitions.Add(1)
		return failure
	}}
	for range 2 {
		if err := gate.open(context.Background()); !errors.Is(err, failure) {
			t.Fatalf("dispatch error=%v", err)
		}
	}
	if transitions.Load() != 1 {
		t.Fatalf("failed dispatch transitions=%d", transitions.Load())
	}
}
