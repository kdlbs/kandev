package lifecycle

import (
	"context"
	"errors"
	"sync"
	"time"
)

type handoverOwner uint8

const (
	handoverUndecided handoverOwner = iota
	handoverDispatching
	handoverStopped
)

// handoverRun is one interval between registration and the agentctl dispatch
// acknowledgment. The owning promptHandover's mutex guards its fields.
type handoverRun struct {
	done   chan struct{}
	cancel context.CancelFunc
	// reopened is closed and replaced each time the sender reopens its decision,
	// so a Stop that lost the claim can claim again.
	reopened   chan struct{}
	owner      handoverOwner
	generation uint64
	// scheduledTurn is set while agentctl refuses the prompt because a
	// provider-scheduled turn is running.
	scheduledTurn bool
}

// promptMu serializes senders but can span a full turn. Shutdown and Stop only
// need the current handoverRun. Dispatch and Stop each claim it, and the first
// claim decides whether the prompt is written. mu is held only to read or set
// this state, never across a wait.
type promptHandover struct {
	mu        sync.Mutex
	active    *handoverRun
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
	run := &handoverRun{done: make(chan struct{}), reopened: make(chan struct{}), cancel: cancel}
	h.active = run
	return sync.OnceFunc(func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.active == run {
			h.active = nil
		}
		close(run.done)
	}), nil
}

// The methods below that take no run act for the sender, which holds promptMu
// and therefore owns the active run.

func (h *promptHandover) admit(generation uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active != nil {
		h.active.generation = generation
	}
}

func (h *promptHandover) stopped() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.active != nil && h.active.owner == handoverStopped
}

// claimDispatch reports whether the sender may write the prompt.
func (h *promptHandover) claimDispatch() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active == nil {
		return true
	}
	if h.active.owner == handoverStopped {
		return false
	}
	h.active.owner = handoverDispatching
	h.active.scheduledTurn = false
	return true
}

// reopenDispatch reopens the decision after agentctl refused the prompt without
// sending it, so Stop can win while the sender waits to retry. scheduledTurn
// records that the refusal came from a provider-scheduled turn.
func (h *promptHandover) reopenDispatch(scheduledTurn bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active != nil && h.active.owner == handoverDispatching {
		h.active.owner = handoverUndecided
		h.active.scheduledTurn = scheduledTurn
		close(h.active.reopened)
		h.active.reopened = make(chan struct{})
	}
}

// claimCancel stops the prompt in handover unless the sender already owns the
// write. It returns a nil run when there is nothing to stop. A nonzero
// generation restricts the claim to that admitted prompt. When the sender owns
// the write, reopened closes once the sender reopens its decision.
func (h *promptHandover) claimCancel(generation uint64) (run *handoverRun, won bool, reopened <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	run = h.active
	if run == nil || (generation != 0 && generation != run.generation) {
		return nil, false, nil
	}
	if run.owner == handoverDispatching {
		return run, false, run.reopened
	}
	run.owner = handoverStopped
	run.cancel()
	return run, true, nil
}

func (h *promptHandover) runState(run *handoverRun) (generation uint64, scheduledTurn bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return run.generation, run.scheduledTurn
}

// Keep registration closed until every concurrent stop has abandoned the
// execution or one has committed to detaching it.
func (h *promptHandover) startDetach() (<-chan struct{}, context.CancelFunc, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.detaching++
	release := func() {
		h.mu.Lock()
		h.detaching--
		h.mu.Unlock()
	}
	if h.active == nil {
		return nil, nil, release
	}
	return h.active.done, h.active.cancel, release
}

func (h *promptHandover) seal() {
	h.mu.Lock()
	h.detached = true
	h.mu.Unlock()
}

// promptHandoverWait bounds how long Stop waits for the sender's decision.
const promptHandoverWait = 5 * time.Second

func waitForPromptHandover(ctx context.Context, done <-chan struct{}) error {
	if done == nil {
		return nil
	}
	waitCtx, cancel := context.WithTimeout(ctx, promptHandoverWait)
	defer cancel()
	select {
	case <-done:
		return nil
	case <-waitCtx.Done():
		return waitCtx.Err()
	}
}
