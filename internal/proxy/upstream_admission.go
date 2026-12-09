package proxy

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/cenkalti/backoff/v4"
)

const (
	upstreamManagementTenant        = "management"
	upstreamDeploymentAccountPrefix = "deployment:"
)

type upstreamRequestScope struct {
	tenant      string
	account     string
	operationID string
	class       upstreamWorkClass
	dispatch    *upstreamDispatchGate
}

// durable requests belong to an accepted operation. A full queue defers them
// until capacity is free or the operation context ends.
func (scope upstreamRequestScope) durable() bool {
	return scope.operationID != "" && scope.class != upstreamInteractive
}

type upstreamCapacityUsage struct {
	active       int
	admitted     int
	bulkActive   int
	bulkAdmitted int
}

func (usage upstreamCapacityUsage) canAdmit(limit UpstreamCapacityLimit, class upstreamWorkClass, reserve int) bool {
	return usage.admitted < limit.Admitted && (class == upstreamInteractive || usage.bulkAdmitted < limit.Admitted-reserve)
}

func (usage upstreamCapacityUsage) canActivate(limit UpstreamCapacityLimit, class upstreamWorkClass, reserve int) bool {
	return usage.active < limit.Active && (class == upstreamInteractive || usage.bulkActive < limit.Active-reserve)
}

func (usage *upstreamCapacityUsage) admit(class upstreamWorkClass) {
	usage.admitted++
	if class != upstreamInteractive {
		usage.bulkAdmitted++
	}
}

func (usage *upstreamCapacityUsage) activate(class upstreamWorkClass) {
	usage.active++
	if class != upstreamInteractive {
		usage.bulkActive++
	}
}

func (usage *upstreamCapacityUsage) release(class upstreamWorkClass, active bool) {
	usage.admitted--
	if active {
		usage.active--
	}
	if class != upstreamInteractive {
		usage.bulkAdmitted--
		if active {
			usage.bulkActive--
		}
	}
}

type upstreamAdmissionState uint8

const (
	upstreamAdmissionQueued upstreamAdmissionState = iota
	upstreamAdmissionActive
	upstreamAdmissionReleased
	// A waiting admission holds no capacity until promotion makes it queued.
	upstreamAdmissionWaiting
)

type upstreamAdmission struct {
	ctx    context.Context
	scope  upstreamRequestScope
	origin *upstreamOriginAdmission
	tenant *upstreamTenantAdmission
	state  upstreamAdmissionState
	// deferred is fixed at admission and records entry through the wait list.
	deferred bool
}

type upstreamTenantAdmission struct {
	id      string
	usage   upstreamCapacityUsage
	queue   []*upstreamAdmission
	waiting []*upstreamAdmission
}

type upstreamOriginAdmission struct {
	name         string
	limit        UpstreamCapacityLimit
	usage        upstreamCapacityUsage
	accounts     map[string]upstreamCapacityUsage
	tenants      map[string]*upstreamTenantAdmission
	tenantOrder  []*upstreamTenantAdmission
	tenantCursor int
	waitCursor   int
	rate         upstreamRateLimitRule
	starts       []time.Time
}

// upstreamAdmissionScheduler has no background goroutine. Existing callers wake
// on a capacity change or the next rate-window boundary and select ready work.
// All state below is protected by mutex, including each admission's state.
type upstreamAdmissionScheduler struct {
	mutex   sync.Mutex
	changed chan struct{}
	limits  upstreamCapacity
	usage   upstreamCapacityUsage
	classes [upstreamWorkClassCount]upstreamCapacityUsage
	origins map[string]*upstreamOriginAdmission
	cursor  int
}

func newUpstreamAdmissionScheduler(capacity upstreamCapacity, rates upstreamRateLimits) *upstreamAdmissionScheduler {
	scheduler := &upstreamAdmissionScheduler{
		changed: make(chan struct{}), limits: capacity,
		origins: make(map[string]*upstreamOriginAdmission, len(capacity.origins)),
	}
	for origin, limit := range capacity.origins {
		scheduler.origins[origin] = &upstreamOriginAdmission{
			name: origin, limit: limit, accounts: map[string]upstreamCapacityUsage{},
			tenants: map[string]*upstreamTenantAdmission{}, rate: rates.rules[origin],
		}
	}
	return scheduler
}

// admit is the request boundary. Unknown and interactive-only origins never
// enter a queue. A full queue rejects interactive work and defers durable work
// to the tenant's wait list. A rate-limited request owns only its origin's
// allocated budget.
func (scheduler *upstreamAdmissionScheduler) admit(ctx context.Context, originName string, scope upstreamRequestScope, now time.Time) (*upstreamAdmission, error) {
	scheduler.mutex.Lock()
	defer scheduler.mutex.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	origin, known := scheduler.origins[originName]
	if !known {
		return nil, backoff.Permanent(fmt.Errorf("%w: origin=%s reason=undeclared", ErrInvalidUpstreamCapacity, originName))
	}
	// An origin or principal with all active capacity reserved is interactive-only.
	reserve := scheduler.limits.interactiveReserve
	if scope.class != upstreamInteractive &&
		(origin.limit.Active == reserve || scheduler.limits.tenant.Active == reserve || scheduler.limits.account.Active == reserve) {
		return nil, backoff.Permanent(fmt.Errorf("%w: origin=%s reason=interactive_only", ErrInvalidUpstreamCapacity, originName))
	}
	admission := &upstreamAdmission{ctx: ctx, scope: scope, origin: origin, tenant: scheduler.tenant(origin, scope.tenant)}
	if scheduler.canAdmit(admission) {
		scheduler.enqueue(admission)
		scheduler.dispatch(now)
		if admission.state == upstreamAdmissionActive || origin.usage.admitted-origin.usage.active <= origin.limit.Admitted-origin.limit.Active {
			return admission, nil
		}
		scheduler.release(admission)
	}
	if !scope.durable() {
		scheduler.removeIdleTenant(origin, scheduler.tenant(origin, scope.tenant))
		return nil, backoff.Permanent(errQueueFull)
	}
	admission = &upstreamAdmission{ctx: ctx, scope: scope, origin: origin, tenant: scheduler.tenant(origin, scope.tenant), state: upstreamAdmissionWaiting, deferred: true}
	admission.tenant.waiting = append(admission.tenant.waiting, admission)
	return admission, nil
}

// tenant returns the origin's tenant entry and creates it in round-robin order.
func (scheduler *upstreamAdmissionScheduler) tenant(origin *upstreamOriginAdmission, id string) *upstreamTenantAdmission {
	tenant := origin.tenants[id]
	if tenant == nil {
		tenant = &upstreamTenantAdmission{id: id}
		origin.tenants[id] = tenant
		origin.tenantOrder = append(origin.tenantOrder, tenant)
	}
	return tenant
}

// canAdmit reports whether the admission fits every admitted limit. Durable
// work waits in its tenant's list instead of an origin queue slot: on each
// origin it is admitted only up to the active capacity that bulk work can use,
// so its queue slots remain available to interactive requests.
func (scheduler *upstreamAdmissionScheduler) canAdmit(admission *upstreamAdmission) bool {
	class := admission.scope.class
	reserve := scheduler.limits.interactiveReserve
	if admission.scope.durable() && admission.origin.usage.bulkAdmitted >= admission.origin.limit.Active-reserve {
		return false
	}
	return admission.origin.usage.canAdmit(admission.origin.limit, class, reserve) &&
		admission.tenant.usage.canAdmit(scheduler.limits.tenant, class, reserve) &&
		admission.origin.accounts[admission.scope.account].canAdmit(scheduler.limits.account, class, reserve) &&
		scheduler.usage.canAdmit(scheduler.limits.global, class, reserve) &&
		scheduler.classes[class].canAdmit(scheduler.limits.classes[class], class, 0)
}

// enqueue counts one admission against every limit and queues it for activation.
func (scheduler *upstreamAdmissionScheduler) enqueue(admission *upstreamAdmission) {
	class := admission.scope.class
	admission.state = upstreamAdmissionQueued
	admission.tenant.queue = append(admission.tenant.queue, admission)
	scheduler.usage.admit(class)
	scheduler.classes[class].admit(class)
	admission.origin.usage.admit(class)
	admission.tenant.usage.admit(class)
	account := admission.origin.accounts[admission.scope.account]
	account.admit(class)
	admission.origin.accounts[admission.scope.account] = account
	scheduler.signal()
}

// promote must run with mutex held and reports whether it promoted work. Each
// origin serves its tenants' oldest waiting admissions round-robin while a
// queued slot is free or the admission can start at once.
func (scheduler *upstreamAdmissionScheduler) promote(now time.Time) bool {
	changed := false
	for _, originName := range scheduler.limits.order {
		origin := scheduler.origins[originName]
		for promoted := true; promoted; {
			promoted = false
			for offset := 0; offset < len(origin.tenantOrder); offset++ {
				tenantIndex := (origin.waitCursor + offset) % len(origin.tenantOrder)
				tenant := origin.tenantOrder[tenantIndex]
				if len(tenant.waiting) == 0 {
					continue
				}
				admission := tenant.waiting[0]
				queuedSlot := origin.usage.admitted-origin.usage.active < origin.limit.Admitted-origin.limit.Active
				startsNow := scheduler.canActivate(admission) && origin.rateWait(now) == 0
				if admission.ctx.Err() != nil || !scheduler.canAdmit(admission) || (!queuedSlot && !startsNow) {
					continue
				}
				tenant.waiting = slices.Delete(tenant.waiting, 0, 1)
				scheduler.enqueue(admission)
				if !queuedSlot {
					scheduler.activate(admission, tenantIndex, len(tenant.queue)-1, now)
				}
				origin.waitCursor = tenantIndex + 1
				promoted, changed = true, true
				break
			}
		}
	}
	return changed
}

func (scheduler *upstreamAdmissionScheduler) signal() {
	close(scheduler.changed)
	scheduler.changed = make(chan struct{})
}

func (origin *upstreamOriginAdmission) rateWait(now time.Time) time.Duration {
	if origin.rate.maxRequests == 0 {
		return 0
	}
	expired := 0
	for expired < len(origin.starts) && !origin.starts[expired].Add(origin.rate.interval).After(now) {
		expired++
	}
	if expired > 0 {
		origin.starts = slices.Delete(origin.starts, 0, expired)
	}
	if len(origin.starts) == origin.rate.maxRequests {
		return origin.starts[0].Add(origin.rate.interval).Sub(now)
	}
	return 0
}

func (scheduler *upstreamAdmissionScheduler) canActivate(admission *upstreamAdmission) bool {
	class := admission.scope.class
	reserve := scheduler.limits.interactiveReserve
	return scheduler.usage.canActivate(scheduler.limits.global, class, reserve) &&
		scheduler.classes[class].canActivate(scheduler.limits.classes[class], class, 0) &&
		admission.origin.usage.canActivate(admission.origin.limit, class, reserve) &&
		admission.tenant.usage.canActivate(scheduler.limits.tenant, class, reserve) &&
		admission.origin.accounts[admission.scope.account].canActivate(scheduler.limits.account, class, reserve)
}

func (scheduler *upstreamAdmissionScheduler) candidate(origin *upstreamOriginAdmission) (*upstreamAdmission, int, int) {
	for offset := 0; offset < len(origin.tenantOrder); offset++ {
		tenantIndex := (origin.tenantCursor + offset) % len(origin.tenantOrder)
		for requestIndex, admission := range origin.tenantOrder[tenantIndex].queue {
			if admission.ctx.Err() == nil && scheduler.canActivate(admission) {
				return admission, tenantIndex, requestIndex
			}
		}
	}
	return nil, 0, 0
}

// dispatch must run with mutex held. Queued work starts before waiting work is
// promoted, so a promotion never passes older queued work that can start.
// Each selection advances both round-robin cursors. A blocked origin or
// principal cannot consume an active permit.
func (scheduler *upstreamAdmissionScheduler) dispatch(now time.Time) {
	for {
		scheduler.activateReady(now)
		if !scheduler.promote(now) {
			return
		}
	}
}

func (scheduler *upstreamAdmissionScheduler) activateReady(now time.Time) {
	for scheduler.usage.active < scheduler.limits.global.Active {
		selected := false
		for offset := 0; offset < len(scheduler.limits.order); offset++ {
			originIndex := (scheduler.cursor + offset) % len(scheduler.limits.order)
			origin := scheduler.origins[scheduler.limits.order[originIndex]]
			if origin.rateWait(now) > 0 {
				continue
			}
			admission, tenantIndex, requestIndex := scheduler.candidate(origin)
			if admission == nil {
				continue
			}
			scheduler.activate(admission, tenantIndex, requestIndex, now)
			scheduler.cursor = (originIndex + 1) % len(scheduler.limits.order)
			selected = true
			break
		}
		if !selected {
			return
		}
	}
}

// activate must run with mutex held and moves one queued admission to active.
func (scheduler *upstreamAdmissionScheduler) activate(admission *upstreamAdmission, tenantIndex, requestIndex int, now time.Time) {
	origin := admission.origin
	admission.tenant.queue = slices.Delete(admission.tenant.queue, requestIndex, requestIndex+1)
	admission.state = upstreamAdmissionActive
	class := admission.scope.class
	scheduler.usage.activate(class)
	scheduler.classes[class].activate(class)
	origin.usage.activate(class)
	admission.tenant.usage.activate(class)
	account := origin.accounts[admission.scope.account]
	account.activate(class)
	origin.accounts[admission.scope.account] = account
	if origin.rate.maxRequests > 0 {
		origin.starts = append(origin.starts, now)
	}
	origin.tenantCursor = tenantIndex + 1
	scheduler.signal()
}

// nextRateWait returns the earliest rate boundary for otherwise ready work.
// A zero result means that capacity changes or caller cancellation must wake it.
func (scheduler *upstreamAdmissionScheduler) nextRateWait(now time.Time) time.Duration {
	var next time.Duration
	for _, origin := range scheduler.origins {
		wait := origin.rateWait(now)
		if wait <= 0 {
			continue
		}
		if candidate, _, _ := scheduler.candidate(origin); candidate != nil && (next == 0 || wait < next) {
			next = wait
		}
	}
	return next
}

// release must run with mutex held and consumes one waiting, queued, or active admission.
func (scheduler *upstreamAdmissionScheduler) release(admission *upstreamAdmission) {
	if admission.state == upstreamAdmissionWaiting {
		index := slices.Index(admission.tenant.waiting, admission)
		admission.tenant.waiting = slices.Delete(admission.tenant.waiting, index, index+1)
	} else {
		active := admission.state == upstreamAdmissionActive
		if !active {
			index := slices.Index(admission.tenant.queue, admission)
			admission.tenant.queue = slices.Delete(admission.tenant.queue, index, index+1)
		}
		class := admission.scope.class
		scheduler.usage.release(class, active)
		scheduler.classes[class].release(class, active)
		admission.origin.usage.release(class, active)
		admission.tenant.usage.release(class, active)
		account := admission.origin.accounts[admission.scope.account]
		account.release(class, active)
		if account.admitted == 0 {
			delete(admission.origin.accounts, admission.scope.account)
		} else {
			admission.origin.accounts[admission.scope.account] = account
		}
	}
	scheduler.removeIdleTenant(admission.origin, admission.tenant)
	admission.state = upstreamAdmissionReleased
	scheduler.signal()
}

// removeIdleTenant must run with mutex held. A tenant without admitted or
// waiting work leaves the origin's round-robin order.
func (scheduler *upstreamAdmissionScheduler) removeIdleTenant(origin *upstreamOriginAdmission, tenant *upstreamTenantAdmission) {
	if tenant.usage.admitted != 0 || len(tenant.waiting) != 0 {
		return
	}
	index := slices.Index(origin.tenantOrder, tenant)
	if index < 0 {
		return
	}
	origin.tenantOrder = slices.Delete(origin.tenantOrder, index, index+1)
	delete(origin.tenants, tenant.id)
	if index < origin.tenantCursor {
		origin.tenantCursor--
	}
	if index < origin.waitCursor {
		origin.waitCursor--
	}
	if len(origin.tenantOrder) == 0 {
		origin.tenantCursor, origin.waitCursor = 0, 0
	}
}
