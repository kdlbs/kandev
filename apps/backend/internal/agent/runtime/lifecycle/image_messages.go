package lifecycle

import (
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"go.uber.org/zap"
)

func (m *Manager) handleImageMessageEvent(execution *AgentExecution, event agentctl.AgentEvent) {
	m.publishStreamEvidence(execution, event)
	m.flushPendingLegacyMessage(execution, event.PromptGeneration, event.AttemptID)
	if event.CanonicalMessageID == "" {
		event.CanonicalMessageID = canonicalAgentMessageID(execution, event)
	}
	if event.TurnID == "" {
		event.TurnID = execution.promptTurnIDForEvent(event)
	}
	event.Type = agentEventMessageStreaming
	if err := m.eventPublisher.publishAgentStreamEventWithAttempt(execution, event, event.AttemptID); err != nil {
		m.logger.Error("failed to publish image message", zap.Error(err))
	}
}
