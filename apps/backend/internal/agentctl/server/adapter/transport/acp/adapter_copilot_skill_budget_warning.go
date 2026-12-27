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
	copilotSkillBudgetWarningMaxMessageBytes = streams.SessionNoticeMaxTextBytes
	// copilotSkillBudgetWarningEchoPrefix is the literal provider prefix on the
	// assistant text chunk that accompanies an eligible native Copilot warning.
	copilotSkillBudgetWarningEchoPrefix = "Warning: "
)

// copilotSkillBudgetWarningEcho is the one paired assistant chunk expected
// after an eligible native Copilot warning. The adapter consumes it only when
// it is the next provider notification in the shared FIFO.
type copilotSkillBudgetWarningEcho struct {
	SessionID string
	Text      string
}

type copilotNativeWarningData struct {
	WarningType          string          `json:"warningType"`
	Message              string          `json:"message"`
	OriginatingMessageID json.RawMessage `json:"originatingMessageId"`
	Remediation          json.RawMessage `json:"remediation"`
}

func (a *Adapter) qualifyCopilotNativeWarning(event decodedCopilotNativeEvent) (*AgentEvent, string) {
	if !a.cfg.SessionNotices || event.Type != copilotNativeTypeWarning || event.DataOmitted || event.Malformed || !event.Root {
		return nil, ""
	}
	var data copilotNativeWarningData
	if err := json.Unmarshal(event.Data, &data); err != nil || !data.advisory() {
		return nil, ""
	}
	if data.WarningType == copilotWarningTypeSkillBudget {
		return copilotConditionNotice(event.SessionID, streams.SessionNoticeSkillBudget, data.Message), data.Message
	}
	if data.WarningType == streams.SessionNoticeManagedPlugins {
		return copilotConditionNotice(event.SessionID, streams.SessionNoticeManagedPlugins, ""), ""
	}
	notice := newACPNoticeEvent(event.SessionID, streams.SessionNotice{
		AgentType: copilotAgentID, Severity: streams.SessionNoticeWarning, Title: data.Message,
	})
	if data.WarningType == copilotWarningTypeManagedConnectors {
		return notice, data.Message
	}
	return notice, ""
}

func (data copilotNativeWarningData) advisory() bool {
	category := strings.TrimSpace(data.WarningType)
	return category != "" && len(category) <= 128 && category != "policy_blocked" &&
		!hasCopilotWarningAction(data.OriginatingMessageID) && !hasCopilotWarningAction(data.Remediation) &&
		strings.TrimSpace(data.Message) != "" && len(data.Message) <= copilotSkillBudgetWarningMaxMessageBytes &&
		!strings.ContainsRune(data.Message, '\x00')
}

func hasCopilotWarningAction(value json.RawMessage) bool {
	return len(value) != 0 && !isJSONNull(value)
}

func copilotConditionNotice(sessionID, condition, text string) *AgentEvent {
	return newACPNoticeEvent(sessionID, streams.SessionNotice{
		AgentType: copilotAgentID, Severity: streams.SessionNoticeWarning,
		Condition: condition, Description: text,
	})
}

// armCopilotSkillBudgetWarningEcho records the expected paired text chunk for
// the next provider notification. Callers hold a.mu.
func (a *Adapter) armCopilotSkillBudgetWarningEchoLocked(sessionID, message string) {
	if message == "" {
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
