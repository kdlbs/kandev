package acp

import (
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// SetWakeupHoldPaused applies the Claude scheduler's native hold. Other
// transports continue to rely on the lifecycle guard.
func (a *Adapter) SetWakeupHoldPaused(paused bool) bool {
	if a.agentID != claudeAgentID {
		return false
	}
	a.mu.Lock()
	a.wakeupHoldPaused = paused
	a.mu.Unlock()
	return true
}

func (a *Adapter) wakeupHoldPausedForSession(sessionID string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.agentID == claudeAgentID && a.wakeupHoldPaused && a.sessionID == sessionID
}

func (a *Adapter) reportNativeWakeupHoldBlocked(sessionID string) {
	a.sendUpdate(AgentEvent{
		Type:      streams.EventTypeWakeupHoldBlocked,
		SessionID: sessionID,
		Data:      map[string]any{"cause": "scheduled_prompt"},
	})
	a.logger.Info("withheld scheduled wakeup while the session was held",
		zap.String("session_id", sessionID))
}
