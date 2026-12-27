package process

import (
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
)

// A settled replacement has no admitted turn. Its process failures belong to
// the replacement receipt and must not terminalize the task's previous turn.
func (m *Manager) suppressProviderReplacementTerminal(event adapter.AgentEvent) bool {
	if event.Type != adapter.EventTypeComplete && event.Type != adapter.EventTypeError {
		return false
	}
	m.providerAdmission.mu.Lock()
	owned := m.providerAdmission.operationID != ""
	m.providerAdmission.mu.Unlock()
	return owned && m.activeDeliverySubmissionID() == ""
}

func (m *Manager) publishProviderExitError(event adapter.AgentEvent) {
	if m.suppressProviderReplacementTerminal(event) {
		return
	}
	m.publishProcessExitError(event)
}
