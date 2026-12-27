package lifecycle

import (
	"context"
	"errors"
	"sync"
	"time"
)

// promptMu serializes senders but can span a full turn. Shutdown only needs
// the interval between admission and the agentctl dispatch acknowledgment.
type promptHandover struct {
	mu        sync.Mutex
	active    chan struct{}
	cancel    context.CancelFunc
	detaching int
	detached  bool
}

// begin runs under promptMu. Finishing early on acceptance and again on
// return is safe, including when a later sender already owns the gate.
func (h *promptHandover) begin(cancel context.CancelFunc) (func(), error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.detaching != 0 || h.detached {
		return nil, errors.New("agent execution is detaching")
	}
	done := make(chan struct{})
	h.active = done
	h.cancel = cancel
	return sync.OnceFunc(func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.active = nil
		h.cancel = nil
		close(done)
	}), nil
}

// Keep registration closed until every concurrent stop has abandoned the
// execution or one has committed to detaching it.
func (h *promptHandover) startDetach() (<-chan struct{}, context.CancelFunc, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.detaching++
	return h.active, h.cancel, func() {
		h.mu.Lock()
		h.detaching--
		h.mu.Unlock()
	}
}

func (h *promptHandover) seal() {
	h.mu.Lock()
	h.detached = true
	h.mu.Unlock()
}

func waitForPromptHandover(ctx context.Context, done <-chan struct{}) error {
	if done == nil {
		return nil
	}
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	select {
	case <-done:
		return nil
	case <-waitCtx.Done():
		return waitCtx.Err()
	}
}
