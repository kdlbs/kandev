package acpv2

import (
	"slices"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// openToolCall identifies a call that a prompt opened and has not finished.
type openToolCall struct {
	session wire.SessionID
	id      wire.ToolCallID
}

func (t *promptTurn) trackToolCall(call openToolCall, known bool, status string) {
	if isFinalToolStatus(status) {
		t.openCalls = slices.DeleteFunc(t.openCalls, func(open openToolCall) bool { return open == call })
	} else if !known {
		t.openCalls = append(t.openCalls, call)
	}
}

func isFinalToolStatus(status string) bool {
	return status == toolStatusCompleted || statusFailedV2(status)
}

// cancelOpenToolCalls closes calls that cannot outlive an unsuccessful turn.
func (a *Adapter) cancelOpenToolCalls(turn *promptTurn, batch *eventBatch) {
	for _, call := range slices.Clone(turn.openCalls) {
		if a.state.toolCallOutlivesTurn(turn.session, call) {
			continue
		}
		event := streams.AgentEvent{
			SessionID: string(turn.session), ParentToolCallID: a.state.children[call.session].toolCallID,
			PromptGeneration: turn.generation, DeliverySubmissionID: turn.submissionID,
		}
		patch := wire.ToolCallUpdate{ToolCallID: call.id, Status: acp.OptionalValue(toolStatusCancelled)}
		if a.projectTool(&a.state, call.session, patch, nil, &event, true) {
			batch.add(event)
		}
	}
	turn.openCalls = nil
}

func (p *projection) toolCallOutlivesTurn(root wire.SessionID, call openToolCall) bool {
	if call.session != root && p.childOutlivesTurn(call.session) {
		return true
	}
	id := entityID(call.session, call.id)
	for session, child := range p.children {
		if child.toolCallID == id && p.childOutlivesTurn(session) {
			return true
		}
	}
	if !p.providerBackground {
		return false
	}
	for _, terminal := range p.terminals {
		if terminal.sourceCallID == id && !terminal.exit.IsSet() {
			return true
		}
	}
	return false
}

func (p *projection) childOutlivesTurn(session wire.SessionID) bool {
	state, ok := p.subagents[session].update.State.Get()
	return p.providerBackground || !ok || state.State != wire.StateIdle
}
