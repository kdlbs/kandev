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

// projectSubagentUpdate also closes the launch call that an idle child completes.
func (a *Adapter) projectSubagentUpdate(
	state *projection, parent wire.SessionID, update *wire.SubagentUpdate, event *streams.AgentEvent, live bool,
) bool {
	projected := state.projectSubagent(parent, update, event, live)
	if projected {
		a.labelSubagentType(state, update.SessionID, event)
	}
	if projected && a.turn != nil && isFinalToolStatus(event.ToolStatus) {
		a.turn.openCalls = slices.DeleteFunc(a.turn.openCalls, func(open openToolCall) bool {
			return entityID(open.session, open.id) == event.ToolCallID
		})
	}
	return projected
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
	for _, listed := range p.providerTerminals {
		terminal := p.terminals[entityID(call.session, "terminal:"+string(listed))]
		if terminal.sourceCallID == id && !terminal.exit.IsSet() {
			return true
		}
	}
	return false
}

func (p *projection) childOutlivesTurn(session wire.SessionID) bool {
	state, ok := p.subagents[session].update.State.Get()
	if p.providerBackground || !ok || state.State != wire.StateIdle {
		return true
	}
	background, listed := state.Background.Get()
	return listed && len(background) != 0
}
