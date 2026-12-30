package acpv2

import (
	"strings"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// projectSubagentMessage records the prompt a parent sends to its subagent and
// the report the subagent sends back, then republishes the launch call.
func (a *Adapter) projectSubagentMessage(
	state *projection, envelope wire.SessionID, message *wire.SessionMessage, event *streams.AgentEvent, live bool,
) bool {
	sender, _ := message.SenderSessionID.Get()
	recipient, _ := message.RecipientSessionID.Get()
	content, _ := message.Content.Get()
	text := sessionMessageText(content)
	if text == "" {
		return false
	}
	var child wire.SessionID
	switch {
	case sender == envelope && state.isDirectSubagent(envelope, recipient):
		child = recipient
	case recipient == envelope && state.isDirectSubagent(envelope, sender):
		child = sender
	default:
		return false
	}
	stored := state.subagents[child]
	if child == recipient {
		stored.prompt = text
	} else {
		stored.result = text
	}
	state.subagents[child] = stored
	return a.projectSubagentUpdate(state, envelope, &wire.SubagentUpdate{SessionID: child}, event, live)
}

func (p *projection) isDirectSubagent(parent, session wire.SessionID) bool {
	_, known := p.subagents[session]
	return known && p.children[session].toolCallID == entityID(parent, "subagent:"+string(session))
}

func sessionMessageText(content []wire.ContentBlock) string {
	var parts []string
	for _, block := range content {
		if block.Type == contentTypeText {
			parts = append(parts, valueOrZero(block.Text))
		}
	}
	return strings.Join(parts, "\n")
}

// labelSubagentType moves the description into the type field once the real
// prompt is known, because Claude reports the agent type as the description.
func (a *Adapter) labelSubagentType(state *projection, child wire.SessionID, event *streams.AgentEvent) {
	stored := state.subagents[child]
	if a.cfg.AgentID != claudeShellAgentID || stored.prompt == "" || event.NormalizedPayload == nil {
		return
	}
	event.NormalizedPayload.SubagentTask().SubagentType, _ = stored.update.Description.Get()
}
