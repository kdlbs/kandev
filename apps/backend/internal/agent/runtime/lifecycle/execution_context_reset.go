package lifecycle

import (
	"context"
	"errors"
	"slices"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// ErrContextResetFenced means a reset attempt may still have provider-side
// effects, so prompt and session-configuration admission is closed until an
// explicit process restart succeeds.
var ErrContextResetFenced = errors.New("agent context reset requires explicit recovery")

var errContextResetInProgress = errors.New("agent context reset is in progress")

const maxContextResetSetupEvents = 64

const contextResetLeasePoll = 10 * time.Millisecond

func waitForContextResetLease(ctx context.Context, try func() bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if try() {
			return nil
		}
		timer := time.NewTimer(contextResetLeasePoll)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (e *AgentExecution) acquireContextResetOperation(ctx context.Context) (func(), error) {
	if err := waitForContextResetLease(ctx, e.contextResetAdmissionMu.TryRLock); err != nil {
		return nil, err
	}
	if e.providerMCPEffectsClosed() {
		e.contextResetAdmissionMu.RUnlock()
		return nil, ErrProviderMCPApplicationPending
	}
	if e.idleSuspensionInProgress.Load() {
		e.contextResetAdmissionMu.RUnlock()
		return nil, ErrIdleSuspensionInProgress
	}
	if err := e.contextResetAdmissionError(); err != nil {
		e.contextResetAdmissionMu.RUnlock()
		return nil, err
	}
	return e.contextResetAdmissionMu.RUnlock, nil
}

func (e *AgentExecution) acquireContextResetExclusive(ctx context.Context) (func(), error) {
	if err := waitForContextResetLease(ctx, e.contextResetAdmissionMu.TryLock); err != nil {
		return nil, err
	}
	return e.contextResetAdmissionMu.Unlock, nil
}

func (e *AgentExecution) beginContextReset() error {
	e.contextResetMu.Lock()
	defer e.contextResetMu.Unlock()
	if e.contextResetFenced {
		return ErrContextResetFenced
	}
	if e.contextResetInFlight {
		return errContextResetInProgress
	}
	e.contextResetInFlight = true
	e.contextResetEvents = nil
	e.contextResetSetupEventCount = 0
	return nil
}

// drainContextResetEvents returns buffered events accepted for the session that
// the caller just committed. Events from the old session can arrive while
// session/new is waiting and must not replay into the replacement conversation.
func (e *AgentExecution) drainContextResetEvents(newSessionID string) []agentctl.AgentEvent {
	e.contextResetMu.Lock()
	defer e.contextResetMu.Unlock()
	buffered := e.contextResetEvents
	e.contextResetEvents = nil
	e.contextResetSetupEventCount = 0
	if len(buffered) == 0 {
		return nil
	}
	return acceptedContextResetEvents(buffered, newSessionID)
}

// finishContextReset returns accepted events that arrived after the last
// explicit drain, and whether it closed the reset boundary. The transition and
// snapshot are one critical section: an event handler that observed the
// in-flight boundary is either included in a returned batch or, after the
// transition, proceeds through ordinary lifecycle handling.
//
// The boundary stays in flight while a batch contains work reports. The caller
// publishes them and calls again, so a newer live report cannot overtake them.
func (e *AgentExecution) finishContextReset(newSessionID string) ([]agentctl.AgentEvent, bool) {
	e.contextResetMu.Lock()
	defer e.contextResetMu.Unlock()
	accepted := acceptedContextResetEvents(e.contextResetEvents, newSessionID)
	e.contextResetEvents = nil
	e.contextResetSetupEventCount = 0
	if slices.ContainsFunc(accepted, isWorkProjection) {
		return accepted, false
	}
	e.contextResetInFlight = false
	return accepted, true
}

func (m *Manager) finishContextReset(execution *AgentExecution, newSessionID string) {
	m.publishUntilContextResetCloses(execution, func() ([]agentctl.AgentEvent, bool) {
		return execution.finishContextReset(newSessionID)
	})
}

// publishUntilContextResetCloses publishes each batch before it asks for the
// next one, until the boundary is closed.
func (m *Manager) publishUntilContextResetCloses(
	execution *AgentExecution, next func() ([]agentctl.AgentEvent, bool),
) {
	for closed := false; !closed; {
		var batch []agentctl.AgentEvent
		batch, closed = next()
		for _, event := range batch {
			m.handleAgentEventAfterContextReset(execution, event)
		}
	}
}

// acceptedContextResetEvents keeps the replacement session's events and the
// final state of the replaced session's work, which its provider may not report
// again.
func acceptedContextResetEvents(buffered []agentctl.AgentEvent, newSessionID string) []agentctl.AgentEvent {
	accepted := make([]agentctl.AgentEvent, 0, len(buffered))
	for _, event := range buffered {
		if event.SessionID == "" || event.SessionID == newSessionID || isFinalWorkProjection(event) {
			accepted = append(accepted, event)
		}
	}
	return accepted
}

// failContextReset drops buffered setup events. It returns the buffered work
// reports, which stay true whatever becomes of the reset, or closes the boundary
// when there are none.
func (e *AgentExecution) failContextReset(fence bool, reason string) ([]agentctl.AgentEvent, bool) {
	e.contextResetMu.Lock()
	defer e.contextResetMu.Unlock()
	reports := slices.DeleteFunc(e.contextResetEvents, func(event agentctl.AgentEvent) bool {
		return !isWorkProjection(event)
	})
	e.contextResetEvents = nil
	e.contextResetSetupEventCount = 0
	if len(reports) > 0 {
		return reports, false
	}
	e.contextResetInFlight = false
	e.contextResetRecoveryInFlight = false
	if fence {
		e.contextResetFenced = true
		e.contextResetFenceReason = reason
	}
	return nil, true
}

func (m *Manager) failContextReset(execution *AgentExecution, fence bool, reason string) {
	m.publishUntilContextResetCloses(execution, func() ([]agentctl.AgentEvent, bool) {
		return execution.failContextReset(fence, reason)
	})
}

func (e *AgentExecution) beginContextResetRecovery() {
	e.contextResetMu.Lock()
	e.contextResetRecoveryInFlight = true
	e.contextResetMu.Unlock()
}

func (e *AgentExecution) finishContextResetRecovery(success bool, reason string) {
	e.contextResetMu.Lock()
	defer e.contextResetMu.Unlock()
	e.contextResetRecoveryInFlight = false
	if success {
		e.contextResetFenced = false
		e.contextResetFenceReason = ""
		return
	}
	if e.contextResetFenced {
		e.contextResetFenceReason = reason
	}
}

func (e *AgentExecution) contextResetAdmissionError() error {
	e.contextResetMu.Lock()
	defer e.contextResetMu.Unlock()
	if e.contextResetFenced {
		return ErrContextResetFenced
	}
	if e.contextResetInFlight {
		return errContextResetInProgress
	}
	return nil
}

func (e *AgentExecution) contextResetFencedState() bool {
	e.contextResetMu.Lock()
	defer e.contextResetMu.Unlock()
	return e.contextResetFenced
}

// bufferOrDropContextResetEvent returns true when the event was consumed by
// the reset boundary and must not enter ordinary lifecycle handling.
func (e *AgentExecution) bufferOrDropContextResetEvent(event agentctl.AgentEvent) bool {
	e.contextResetMu.Lock()
	defer e.contextResetMu.Unlock()
	if e.contextResetFenced {
		if e.contextResetRecoveryInFlight && isContextResetSetupEvent(event) {
			return false
		}
		return true
	}
	if !e.contextResetInFlight {
		return false
	}
	switch {
	case isFinalWorkProjection(event):
		e.bufferFinalWorkLocked(event)
	case isContextResetRetiredWorkProjection(event):
		e.contextResetEvents = append(e.contextResetEvents, event)
	case isContextResetSetupEvent(event) && e.contextResetSetupEventCount < maxContextResetSetupEvents:
		e.contextResetEvents = append(e.contextResetEvents, event)
		e.contextResetSetupEventCount++
	}
	return true
}

// bufferFinalWorkLocked keeps one final state per job, so repeats cannot grow
// the buffer. The newest report takes the place of the earlier one: moved behind
// a later run of the same work, it could make the older run current again.
func (e *AgentExecution) bufferFinalWorkLocked(event agentctl.AgentEvent) {
	for i, buffered := range e.contextResetEvents {
		if isFinalWorkProjection(buffered) && buffered.SessionID == event.SessionID &&
			buffered.BackgroundWork.WorkID == event.BackgroundWork.WorkID &&
			buffered.BackgroundWork.RunID == event.BackgroundWork.RunID {
			e.contextResetEvents[i] = event
			return
		}
	}
	e.contextResetEvents = append(e.contextResetEvents, event)
}

func isContextResetRetiredWorkProjection(event agentctl.AgentEvent) bool {
	work := event.BackgroundWork
	if event.Type != streams.EventTypeBackgroundWorkUpdated || event.SessionID == "" || work == nil {
		return false
	}
	switch work.Kind {
	case streams.WorkloadKindMonitor, streams.WorkloadKindSubagent, streams.WorkloadKindShell:
	default:
		return false
	}
	return work.State == streams.RunStateUnknown &&
		work.WorkID != "" && work.RunID != "" && work.SourceCallID != ""
}

func isWorkProjection(event agentctl.AgentEvent) bool {
	return event.Type == streams.EventTypeBackgroundWorkUpdated && event.BackgroundWork != nil
}

func isFinalWorkProjection(event agentctl.AgentEvent) bool {
	return isWorkProjection(event) && event.BackgroundWork.WorkID != "" && event.BackgroundWork.State.IsTerminal()
}

func isContextResetSetupEvent(event agentctl.AgentEvent) bool {
	switch event.Type {
	case streams.EventTypeSessionStatus,
		streams.EventTypeSessionMode,
		streams.EventTypeSessionModels,
		streams.EventTypeAgentCapabilities,
		streams.EventTypeAvailableCommands,
		streams.EventTypeContextWindow:
		return true
	default:
		return false
	}
}
