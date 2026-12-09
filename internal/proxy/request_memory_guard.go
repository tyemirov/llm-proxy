package proxy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"golang.org/x/sync/semaphore"
)

const (
	// DefaultRequestMemoryBudgetBytes bounds the heap reserved for buffered request bodies when server.request_memory_budget_bytes is omitted.
	DefaultRequestMemoryBudgetBytes int64 = 1 << 30
	// requestMemoryBodyMultiplier is the peak heap per buffered body byte, rounded up.
	// One 31.5 MiB image request measured 7.8x as plain text and 9.8x as a structured request.
	requestMemoryBodyMultiplier int64 = 10
	// requestMemoryAdmissionWait bounds the wait for budget before the request is rejected.
	requestMemoryAdmissionWait = 2 * time.Second
	// requestMemoryRetryAfterSeconds is the Retry-After value of a rejected request.
	requestMemoryRetryAfterSeconds = "2"
	requestMemoryRejectionMessage  = "The service is at request memory capacity. Retry later."
	contextKeyRequestMemoryLease   = "llm_proxy_request_memory_lease"
	headerRetryAfter               = "Retry-After"
)

var (
	errRequestMemoryCapacityExceeded = errors.New("request memory capacity exceeded")
	// errRequestMemoryLeaseMissing identifies a background handoff from a route without the request memory guard.
	errRequestMemoryLeaseMissing = errors.New("request memory lease missing")
)

// requestMemoryGuard admits buffered request bodies by their estimated peak heap.
type requestMemoryGuard struct {
	semaphore *semaphore.Weighted
	wait      time.Duration
}

// requestMemoryLease is the budget that one admitted request holds until its work ends.
type requestMemoryLease struct {
	guard       *requestMemoryGuard
	weight      int64
	transferred atomic.Bool
	once        sync.Once
}

func newRequestMemoryGuard(budgetBytes int64, wait time.Duration) *requestMemoryGuard {
	return &requestMemoryGuard{semaphore: semaphore.NewWeighted(budgetBytes), wait: wait}
}

// minimumRequestMemoryBudgetBytes is the weight of one request at the service body limit.
func minimumRequestMemoryBudgetBytes() int64 {
	return requestMemoryWeight(-1, MaxV2RequestBytes)
}

func validateRequestMemoryBudget(budgetBytes int64) error {
	if minimum := minimumRequestMemoryBudgetBytes(); budgetBytes < minimum {
		return fmt.Errorf("invalid request_memory_budget_bytes: value=%d minimum=%d", budgetBytes, minimum)
	}
	return nil
}

// requestMemoryWeight charges a declared length up to the route limit and an unknown length at the route limit.
func requestMemoryWeight(contentLength int64, maximumBodyBytes int64) int64 {
	bodyBytes := maximumBodyBytes
	if contentLength >= 0 && contentLength < maximumBodyBytes {
		bodyBytes = contentLength
	}
	return bodyBytes * requestMemoryBodyMultiplier
}

func (guard *requestMemoryGuard) acquire(ctx context.Context, weight int64) (*requestMemoryLease, error) {
	if weight == 0 {
		return &requestMemoryLease{guard: guard}, nil
	}
	waitContext, cancel := context.WithTimeout(ctx, guard.wait)
	defer cancel()
	if err := guard.semaphore.Acquire(waitContext, weight); err != nil {
		return nil, errRequestMemoryCapacityExceeded
	}
	return &requestMemoryLease{guard: guard, weight: weight}, nil
}

func (lease *requestMemoryLease) release() {
	lease.once.Do(func() { lease.guard.semaphore.Release(lease.weight) })
}

// declaredOversizedBody replaces a body whose declared length exceeds the route limit.
// Its first read reports the route limit, so the route writes its own 413 without reading the body.
type declaredOversizedBody struct{ limit int64 }

func (body declaredOversizedBody) Read([]byte) (int, error) {
	return 0, &http.MaxBytesError{Limit: body.limit}
}

func (declaredOversizedBody) Close() error { return nil }

// guarded admits the request before its body is read and releases the budget when the handler returns.
// A declared Content-Length above the route limit is rejected by the route without a memory charge or wait.
// A handler that hands its work to a background worker takes the lease with takeRequestMemoryLease.
func (guard *requestMemoryGuard) guarded(maximumBodyBytes int64, reject gin.HandlerFunc, next gin.HandlerFunc) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		if ginContext.Request.ContentLength > maximumBodyBytes {
			ginContext.Request.Body = declaredOversizedBody{limit: maximumBodyBytes}
			ginContext.Set(contextKeyRequestMemoryLease, &requestMemoryLease{guard: guard})
			next(ginContext)
			return
		}
		lease, err := guard.acquire(ginContext.Request.Context(), requestMemoryWeight(ginContext.Request.ContentLength, maximumBodyBytes))
		if err != nil {
			reject(ginContext)
			return
		}
		ginContext.Set(contextKeyRequestMemoryLease, lease)
		defer func() {
			if !lease.transferred.Load() {
				lease.release()
			}
		}()
		next(ginContext)
	}
}

// takeRequestMemoryLease transfers the admitted budget to the caller, which must release it.
// A route without the request memory guard has no lease and returns errRequestMemoryLeaseMissing.
func takeRequestMemoryLease(ginContext *gin.Context) (*requestMemoryLease, error) {
	lease, found := ginContext.Get(contextKeyRequestMemoryLease)
	if !found {
		return nil, errRequestMemoryLeaseMissing
	}
	admitted := lease.(*requestMemoryLease)
	admitted.transferred.Store(true)
	return admitted, nil
}

// writeRequestMemoryCapacityExceeded writes the typed 503 rejection of a request that the budget cannot admit.
func writeRequestMemoryCapacityExceeded(ginContext *gin.Context) {
	ginContext.Header(headerRetryAfter, requestMemoryRetryAfterSeconds)
	if _, ok := ginContext.Get(contextKeyClientErrorEncoder); ok {
		writeClientError(ginContext, http.StatusServiceUnavailable, llmproxycontract.ErrorCodeRequestMemoryCapacityExceeded, requestMemoryRejectionMessage)
		return
	}
	ginContext.Data(http.StatusServiceUnavailable, mimeApplicationJSON, []byte(`{"error":{"code":"`+llmproxycontract.ErrorCodeRequestMemoryCapacityExceeded+`"}}`))
}

// managedRequestMemoryRejection records the rejection as managed usage of the endpoint.
func managedRequestMemoryRejection(managedTenants *managedTenantStore, structuredLogger *zap.SugaredLogger, endpoint string) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		requestStart := time.Now()
		markRequestOutcome(ginContext, requestOutcomeProxyOverload, managedUsageOutcomeServiceUnavailable)
		writeRequestMemoryCapacityExceeded(ginContext)
		recordManagedUsage(managedTenants, structuredLogger, ginContext, authenticatedTenantFromContext(ginContext), endpoint, http.StatusServiceUnavailable, nil, requestStart)
	}
}
