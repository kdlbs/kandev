package lifecycle

import (
	"context"
	"errors"
	"os"
	"sync"
)

var errE2EStreamHoldUnavailable = errors.New("E2E stream hold requires KANDEV_E2E_MOCK=true")

type e2eStreamHold struct {
	release     chan struct{}
	once        sync.Once
	mu          sync.Mutex
	waiting     int
	waitChanged chan struct{}
}

func (h *e2eStreamHold) close() {
	if h == nil {
		return
	}
	h.once.Do(func() { close(h.release) })
}

func (h *e2eStreamHold) beginCatchUpWait() func() {
	if h == nil {
		return func() {}
	}
	h.mu.Lock()
	h.waiting++
	h.notifyWaitLocked()
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		h.waiting--
		h.mu.Unlock()
	}
}

func (h *e2eStreamHold) notifyWaitLocked() {
	if h.waitChanged != nil {
		close(h.waitChanged)
		h.waitChanged = nil
	}
}

func (h *e2eStreamHold) waitForCatchUpWaiter(ctx context.Context) error {
	for {
		h.mu.Lock()
		if h.waiting > 0 {
			h.mu.Unlock()
			return nil
		}
		if h.waitChanged == nil {
			h.waitChanged = make(chan struct{})
		}
		changed := h.waitChanged
		h.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (sm *StreamManager) beginE2ECatchUpWait(sessionID string) func() {
	if sm == nil || sessionID == "" {
		return func() {}
	}
	sm.e2eStreamHoldMu.Lock()
	hold := sm.e2eStreamHolds[sessionID]
	sm.e2eStreamHoldMu.Unlock()
	return hold.beginCatchUpWait()
}

// WaitForE2ECatchUpWaiter waits until a held session has entered catch-up wait.
// The release route uses it so the E2E message is provably admitted during the hold.
func (m *Manager) WaitForE2ECatchUpWaiter(ctx context.Context, sessionID string) error {
	if os.Getenv(E2EMockEnvVar) != E2EMockEnabledValue {
		return errE2EStreamHoldUnavailable
	}
	if m == nil || m.streamManager == nil {
		return errors.New("stream manager is unavailable")
	}
	m.streamManager.e2eStreamHoldMu.Lock()
	hold := m.streamManager.e2eStreamHolds[sessionID]
	m.streamManager.e2eStreamHoldMu.Unlock()
	if hold == nil {
		return errors.New("session stream is not held")
	}
	return hold.waitForCatchUpWaiter(ctx)
}

// SetE2EStreamHold blocks updates-stream dials for one session until the hold
// is released. It exists only for E2E mock runs; production processes reject
// the call even if a caller reaches it.
func (m *Manager) SetE2EStreamHold(sessionID string, held bool) error {
	if os.Getenv(E2EMockEnvVar) != E2EMockEnabledValue {
		return errE2EStreamHoldUnavailable
	}
	if m == nil || m.streamManager == nil {
		return errors.New("stream manager is unavailable")
	}
	if sessionID == "" {
		return errors.New("session_id is required")
	}
	m.streamManager.setE2EStreamHold(sessionID, held)
	return nil
}

func (sm *StreamManager) setE2EStreamHold(sessionID string, held bool) {
	if sm == nil {
		return
	}
	sm.e2eStreamHoldMu.Lock()
	defer sm.e2eStreamHoldMu.Unlock()
	if held {
		if sm.e2eStreamHolds == nil {
			sm.e2eStreamHolds = make(map[string]*e2eStreamHold)
		}
		if sm.e2eStreamHolds[sessionID] == nil {
			sm.e2eStreamHolds[sessionID] = &e2eStreamHold{release: make(chan struct{})}
		}
		return
	}
	hold := sm.e2eStreamHolds[sessionID]
	delete(sm.e2eStreamHolds, sessionID)
	hold.close()
}

func (sm *StreamManager) waitForE2EStreamHold(ctx context.Context, execution *AgentExecution) error {
	if sm == nil || execution == nil {
		return nil
	}
	sm.e2eStreamHoldMu.Lock()
	hold := sm.e2eStreamHolds[execution.SessionID]
	sm.e2eStreamHoldMu.Unlock()
	if hold == nil {
		return nil
	}
	select {
	case <-hold.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
