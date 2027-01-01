package lifecycle

import (
	"context"
	"errors"
	"fmt"

	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

// ErrLockObservationUnsupported is returned by the default ticket observer
// because this build does not own a lock queue.
var ErrLockObservationUnsupported = errors.New("executor lock observation unsupported")

const (
	LockObservationStateQueued      = "queued"
	LockObservationStateGranted     = "granted"
	LockObservationStateExpired     = "expired"
	LockObservationStateLost        = "lost"
	LockObservationStateUnsupported = "unsupported"
)

// LockTicketRef identifies one executor-owned lock ticket without exposing
// arbitrary locators.
type LockTicketRef struct {
	QueueID       string
	TicketID      string
	IncarnationID string
	Cursor        string
}

// LockObservation is the compact result of observing an owned ticket.
type LockObservation struct {
	State     string
	Cursor    string
	ResultRef string
	LogRef    string
}

// LockTicketObserver is an optional executor capability. Implementations must
// verify queue, ticket, incarnation and cursor before reporting ownership.
type LockTicketObserver interface {
	ObserveLockTicket(context.Context, LockTicketRef) (*LockObservation, error)
}

type unsupportedLockTicketObserver struct{}

func (unsupportedLockTicketObserver) ObserveLockTicket(context.Context, LockTicketRef) (*LockObservation, error) {
	return nil, ErrLockObservationUnsupported
}

// SetLockTicketObserver wires an optional executor ticket observer. Passing nil
// restores the explicit unsupported default.
func (m *Manager) SetLockTicketObserver(observer LockTicketObserver) {
	m.lockObserverMu.Lock()
	if observer == nil {
		observer = unsupportedLockTicketObserver{}
	}
	m.lockObserver = observer
	m.lockObserverMu.Unlock()
}

// ObserveLockTicket reports the state of an owned lock ticket or returns
// ErrLockObservationUnsupported when no capable executor is configured.
func (m *Manager) ObserveLockTicket(ctx context.Context, ticket LockTicketRef) (*LockObservation, error) {
	if ticket.QueueID == "" || ticket.TicketID == "" || ticket.IncarnationID == "" {
		return nil, fmt.Errorf("lock ticket identity is incomplete")
	}
	m.lockObserverMu.RLock()
	observer := m.lockObserver
	m.lockObserverMu.RUnlock()
	if observer == nil {
		return nil, ErrLockObservationUnsupported
	}
	observation, err := observer.ObserveLockTicket(ctx, ticket)
	if err != nil {
		return nil, err
	}
	if observation == nil {
		return nil, ErrLockObservationUnsupported
	}
	switch observation.State {
	case LockObservationStateQueued, LockObservationStateGranted,
		LockObservationStateExpired, LockObservationStateLost:
	default:
		return &LockObservation{
			State: LockObservationStateLost, Cursor: observation.Cursor,
			ResultRef: observation.ResultRef, LogRef: observation.LogRef,
		}, nil
	}
	return observation, nil
}

// LockObservationCapability returns the optional executor capability advertised
// by an observer implementation. The default build advertises none.
func LockObservationCapability(observer LockTicketObserver) string {
	if observer == nil {
		return ""
	}
	if _, unsupported := observer.(unsupportedLockTicketObserver); unsupported {
		return ""
	}
	return agentctltypes.ExecutorLockObservationCapability
}
