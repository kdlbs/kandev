package acpv2

import (
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type foregroundTurn struct {
	active      bool
	userMessage string
	messageID   string
	terminal    bool
	stopReason  string
}

func (t *foregroundTurn) observeState(state, reason string) {
	if t.terminal {
		return
	}
	switch state {
	case "running", "requires_action":
		t.active = true
	case "idle":
		if t.active || (reason != "" && (t.messageID != "" || t.userMessage != "")) {
			t.terminal = true
			t.stopReason = reason
		}
	}
}

func (t *foregroundTurn) acknowledge(messageID string) { t.messageID = messageID }

func (t *foregroundTurn) settled() bool { return t.terminal && t.messageID != "" }

// replyDispositionForStopReason maps a settled ACP v2 foreground outcome. Only
// a clean end_turn establishes an ordinary successful reply; errors,
// cancellation, refusal and limits are excluded.
func replyDispositionForStopReason(reason string) streams.ReplyDisposition {
	switch wire.StopReason(reason) {
	case wire.StopReasonEndTurn:
		return streams.ReplyDispositionCompleted
	default:
		return streams.ReplyDispositionExcluded
	}
}
