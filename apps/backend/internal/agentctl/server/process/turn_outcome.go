package process

import "github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/adapter"

// TurnOutcomeRecorder retains the last terminal outcome observed for an
// instance so a backend that re-attaches after a restart
// (AC-EXECUTORS-SURVIVAL-004) can learn what happened to a turn it never saw
// complete. Satisfied by instance.Manager.RetainTurnOutcome; defined here
// (rather than imported from the instance package) because process must not
// import instance, which already imports process.
type TurnOutcomeRecorder interface {
	RetainTurnOutcome(instanceID string, event adapter.AgentEvent) (turnID int64, ok bool)
}

// turnOutcomeClearer is an optional extension implemented by the instance
// manager. A new prompt retires the previous terminal outcome before it can
// be mistaken for the prompt that is now in flight after a backend restart.
type turnOutcomeClearer interface {
	ClearTurnOutcome(instanceID string, promptGeneration uint64)
}

// SetTurnOutcomeRecorder wires the instance-level outcome retention sink for
// this process manager. Called once by instance.Manager.CreateInstance right
// after constructing the process manager and before Start can be reached
// through any path, mirroring the StderrProviderSetter optional-interface
// pattern used elsewhere in this package. A Manager with no recorder set
// (most existing tests, and the e2e harness) simply never retains --
// retention is additive, not required for correct event delivery.
func (m *Manager) SetTurnOutcomeRecorder(instanceID string, recorder TurnOutcomeRecorder) {
	m.turnOutcomeMu.Lock()
	defer m.turnOutcomeMu.Unlock()
	m.turnOutcomeInstanceID = instanceID
	m.turnOutcomeRecorder = recorder
}

// ClearTurnOutcome retires the previous terminal outcome before a new prompt
// is dispatched. The generation floor also rejects a late delivery of an
// older terminal event that races this clear operation.
func (m *Manager) ClearTurnOutcome(promptGeneration uint64) {
	m.turnOutcomeMu.RLock()
	recorder := m.turnOutcomeRecorder
	instanceID := m.turnOutcomeInstanceID
	m.turnOutcomeMu.RUnlock()
	clearer, ok := recorder.(turnOutcomeClearer)
	if !ok {
		return
	}
	clearer.ClearTurnOutcome(instanceID, promptGeneration)
}

// recordTerminalOutcome retains event if it is one of the two terminal event
// types AC-EXECUTORS-SURVIVAL-004 cares about (EventTypeComplete,
// EventTypeError) and a recorder has been wired. Every non-terminal event
// (permission request/cancelled, MCP attachment, context window, session
// models, ...) is filtered out here rather than at each producer, since
// EventTypeComplete/EventTypeError is emitted from several independent
// places (this manager's own agent-ERROR and process-exit-error sends, and
// the ACP adapter's session/prompt completion and protocol-error paths) that
// all converge on updatesCh regardless of origin -- this is the single
// filter for all of them, called from every point an event is actually
// delivered onto updatesCh (forwardUpdates, sendUpdateBlocking).
//
// event is a pointer so the assigned turn identifier can be stamped onto
// ControlTurnID before the caller sends this same value onward -- callers
// must call this before the channel send, not after, or the stamp never
// reaches the delivered copy. AC-EXECUTORS-SURVIVAL-004.4 requires that
// identifier to travel on both the retained-read observation (returned via
// TurnOutcome.TurnID) and the live-delivered observation (this stamp); the
// retained copy stored by Retain is deliberately the pre-stamp value, since
// TurnOutcome.TurnID already carries the identifier for that side.
func (m *Manager) recordTerminalOutcome(event *adapter.AgentEvent) {
	if event.Type != adapter.EventTypeComplete && event.Type != adapter.EventTypeError {
		return
	}
	m.turnOutcomeMu.RLock()
	recorder := m.turnOutcomeRecorder
	instanceID := m.turnOutcomeInstanceID
	m.turnOutcomeMu.RUnlock()
	if recorder == nil {
		return
	}
	retained := *event
	if event.CapacityContinuation != nil {
		snapshot := *event.CapacityContinuation
		retained.CapacityContinuation = &snapshot
	}
	turnID, ok := recorder.RetainTurnOutcome(instanceID, retained)
	if ok {
		event.ControlTurnID = turnID
	}
}
