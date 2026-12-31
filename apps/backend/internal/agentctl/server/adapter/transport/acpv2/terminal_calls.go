package acpv2

import (
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const toolKindExecute = "execute"

// projectTerminalUpdate publishes a terminal as its own entry unless a shell
// call claims it, in which case the frame updates that call's entry.
func (a *Adapter) projectTerminalUpdate(
	state *projection, session wire.SessionID, update wire.TerminalUpdate, chunk string,
	event *streams.AgentEvent, live bool,
) bool {
	base := *event
	projected := state.projectTerminal(session, update, chunk, event, live)
	id := entityID(session, "terminal:"+string(update.TerminalID))
	terminal := state.terminals[id]
	if terminal.standalone {
		return projected
	}
	if call, claimed := state.claimingShellCall(terminal); claimed {
		if !live {
			return false
		}
		*event = base
		return a.projectTool(state, session, wire.ToolCallUpdate{ToolCallID: call}, nil, event, live)
	}
	// An announcement waits for the call that claims it. Claude names the command
	// before that call, so for Claude a command alone is still an announcement.
	announced := terminal.command == "" || (terminal.sourceCallID == "" && a.cfg.AgentID == claudeShellAgentID)
	if announced && terminal.output == "" && !terminal.exit.IsSet() {
		return false
	}
	terminal.standalone = true
	state.terminals[id] = terminal
	if projected {
		event.Type = toolEventType(false)
	}
	return projected
}

func (p *projection) claimingShellCall(terminal terminalState) (wire.ToolCallID, bool) {
	call, ok := p.tools[terminal.sourceCallID]
	if !ok {
		return "", false
	}
	kind, _ := call.Kind.Get()
	return call.ToolCallID, kind == toolKindExecute
}

// applyClaimedTerminal puts a claimed terminal's command and output on the call.
func (p *projection) applyClaimedTerminal(
	shell *streams.ShellExecPayload, content []wire.ToolCallContent, callID, session string,
) {
	for _, item := range content {
		if item.TerminalID == nil {
			continue
		}
		terminal := p.terminals[entityID(wire.SessionID(session), "terminal:"+string(*item.TerminalID))]
		if terminal.standalone || terminal.sourceCallID != callID {
			continue
		}
		if shell.Command == "" {
			shell.Command, shell.WorkDir = terminal.command, terminal.cwd
		}
		exit, exited := terminal.exit.Get()
		if terminal.output == "" && !exited {
			continue
		}
		shell.Output = &streams.ShellExecOutput{Stdout: terminal.output, Truncated: terminal.truncated}
		if exited && exit.ExitCode != nil {
			code := int(*exit.ExitCode)
			shell.Output.ExitCode = &code
		}
	}
}

func isTerminalFrame(notification wire.UpdateSessionNotification) bool {
	switch notification.Update.Value.(type) {
	case *wire.TerminalUpdate, *wire.TerminalOutputChunk:
		return true
	default:
		return false
	}
}
