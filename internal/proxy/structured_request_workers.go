package proxy

import (
	"context"
	"sync"
)

// The worker context belongs to the proxy application. HTTP request deadlines
// apply to admission and status reads, not to admitted model execution.
type structuredRequestWorkers struct {
	context context.Context
	cancel  context.CancelCauseFunc
	mutex   sync.Mutex
	active  sync.WaitGroup
}

func newStructuredRequestWorkers() *structuredRequestWorkers {
	ctx, cancel := context.WithCancelCause(context.Background())
	return &structuredRequestWorkers{context: ctx, cancel: cancel}
}

// start runs work under the request memory lease of its admitted request.
// The worker owns the lease and releases it when the work ends or cannot start,
// so the request memory budget bounds the number and size of running workers.
func (workers *structuredRequestWorkers) start(lease *requestMemoryLease, work func(context.Context)) bool {
	started := workers.run(func(ctx context.Context) {
		defer lease.release()
		work(ctx)
	})
	if !started {
		lease.release()
	}
	return started
}

// run starts work that holds no request memory.
func (workers *structuredRequestWorkers) run(work func(context.Context)) bool {
	workers.mutex.Lock()
	defer workers.mutex.Unlock()
	if workers.context.Err() != nil {
		return false
	}
	workers.active.Add(1)
	go func() {
		defer workers.active.Done()
		work(workers.context)
	}()
	return true
}

func (workers *structuredRequestWorkers) stop() {
	workers.mutex.Lock()
	workers.cancel(errApplicationStopping)
	workers.mutex.Unlock()
	workers.active.Wait()
}
