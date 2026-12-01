package proxy

import (
	"context"
	"sync"
)

// The worker context belongs to the proxy application. HTTP request deadlines
// apply to admission and status reads, not to admitted model execution.
type structuredRequestWorkers struct {
	context context.Context
	cancel  context.CancelFunc
	mutex   sync.Mutex
	active  sync.WaitGroup
}

func newStructuredRequestWorkers() *structuredRequestWorkers {
	ctx, cancel := context.WithCancel(context.Background())
	return &structuredRequestWorkers{context: ctx, cancel: cancel}
}

func (workers *structuredRequestWorkers) start(work func(context.Context)) bool {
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
	workers.cancel()
	workers.mutex.Unlock()
	workers.active.Wait()
}
