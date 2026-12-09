package acp

import (
	"encoding/json"
	"strings"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	// copilotSkillBudgetWarningMaxMessageBytes bounds the provider detail that
	// becomes session status. The native envelope has its own larger bound.
	copilotSkillBudgetWarningMaxMessageBytes = 4 << 10
	// copilotSkillBudgetWarningEchoPrefix is the literal provider prefix on the
	// assistant text chunk that accompanies a native skill budget warning.
	copilotSkillBudgetWarningEchoPrefix = "Warning: "
)

// copilotSkillBudgetWarningEcho is the one paired assistant chunk expected
// after a native skill budget warning. The adapter consumes it only when it is
// the next provider notification in the shared FIFO.
type copilotSkillBudgetWarningEcho struct {
	SessionID string
	Text      string
}

type copilotNativeWarningData struct {
	WarningType string `json:"warningType"`
	Message     string `json:"message"`
}

// copilotSkillBudgetWarningText extracts the bounded root skill-budget message
// from a decoded vendor event. Child, malformed, omitted, and other warning
// conditions do not qualify.
func copilotSkillBudgetWarningText(event decodedCopilotNativeEvent) (string, bool) {
	if event.Type != copilotNativeTypeWarning || event.DataOmitted || event.Malformed || !event.Root {
		return "", false
	}
	var data copilotNativeWarningData
	if err := json.Unmarshal(event.Data, &data); err != nil {
		return "", false
	}
	if data.WarningType != copilotWarningTypeSkillBudget {
		return "", false
	}
	// Correlate the original provider text. Trimming is only a blank check;
	// otherwise a whitespace-preserving echo would reach chat as assistant text.
	if strings.TrimSpace(data.Message) == "" || len(data.Message) > copilotSkillBudgetWarningMaxMessageBytes {
		return "", false
	}
	return data.Message, true
}

// copilotSkillBudgetWarningEvent builds the typed session status event. The
// provider message travels in event data so it can never be mistaken for
// assistant text.
func copilotSkillBudgetWarningEvent(sessionID, message string) AgentEvent {
	return AgentEvent{
		Type:      streams.EventTypeCopilotSkillBudgetWarning,
		SessionID: sessionID,
		Data: map[string]any{
			streams.AgentEventDataCopilotSkillBudgetWarningText: message,
		},
	}
}

// armCopilotSkillBudgetWarningEcho records the expected paired text chunk for
// the next provider notification. Callers hold a.mu.
func (a *Adapter) armCopilotSkillBudgetWarningEchoLocked(sessionID, message string) {
	if !a.copilotSkillBudgetWarnings {
		return
	}
	a.pendingCopilotWarningEcho = &copilotSkillBudgetWarningEcho{
		SessionID: sessionID,
		Text:      copilotSkillBudgetWarningEchoPrefix + message,
	}
}

// clearCopilotSkillBudgetWarningEchoLocked drops an unconsumed candidate.
// Callers hold a.mu.
func (a *Adapter) clearCopilotSkillBudgetWarningEchoLocked() {
	a.pendingCopilotWarningEcho = nil
}

// consumeCopilotSkillBudgetWarningEcho compares the next ACP notification with
// the pending candidate and always clears it, including on mismatch. The
// matching chunk is the provider's duplicate rendering of the native warning.
func (a *Adapter) consumeCopilotSkillBudgetWarningEcho(
	sessionID string,
	update acp.SessionUpdate,
) bool {
	a.mu.Lock()
	candidate := a.pendingCopilotWarningEcho
	a.clearCopilotSkillBudgetWarningEchoLocked()
	a.mu.Unlock()
	if candidate == nil || candidate.SessionID != sessionID {
		return false
	}
	chunk := update.AgentMessageChunk
	if chunk == nil || chunk.MessageId != nil || chunk.Content.Text == nil {
		return false
	}
	return chunk.Content.Text.Text == candidate.Text
}

// publishCopilotSkillBudgetWarning emits one typed session status. The pair
// buffer drains without rearming because its echo was consumed when staged.
func (a *Adapter) publishCopilotSkillBudgetWarning(event decodedCopilotNativeEvent, armEcho bool) {
	message, ok := copilotSkillBudgetWarningText(event)
	if !ok || !a.copilotSkillBudgetWarnings {
		return
	}
	if armEcho {
		a.mu.Lock()
		a.armCopilotSkillBudgetWarningEchoLocked(event.SessionID, message)
		a.mu.Unlock()
	}
	a.sendUpdate(copilotSkillBudgetWarningEvent(event.SessionID, message))
}
