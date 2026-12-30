package orchestrator

import (
	"context"
	"sync"
)

// titleBranchWorkers owns the branch renames started by native task titles, so
// that stopping the service cancels and drains them.
type titleBranchWorkers struct {
	mu      sync.Mutex
	running sync.WaitGroup
	stop    chan struct{}
}

// launch runs work off the event stream, detached from the event context but
// bounded by nativeTitleBranchTimeout and service shutdown.
func (w *titleBranchWorkers) launch(ctx context.Context, work func(context.Context)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stop == nil {
		w.stop = make(chan struct{})
	}
	stop := w.stop
	workCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), nativeTitleBranchTimeout)
	w.running.Add(1)
	go func() {
		defer w.running.Done()
		defer cancel()
		finished := make(chan struct{})
		defer close(finished)
		go func() {
			select {
			case <-stop:
				cancel()
			case <-finished:
			}
		}()
		work(workCtx)
	}()
}

// shutdown cancels and waits for the renames. A later launch starts afresh.
func (w *titleBranchWorkers) shutdown() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stop != nil {
		close(w.stop)
		w.stop = nil
	}
	w.running.Wait()
}
