package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestTerminalClaimedByShellCallSharesItsEntry(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)
	const id = "toolu_1"
	terminal := func(fields map[string]any) {
		fields["sessionUpdate"], fields["terminalId"] = "terminal_update", id
		fixture.update(fixtureSession, fields)
	}

	terminal(map[string]any{})
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": id, "name": "Bash", "kind": "execute",
		"title": "Terminal", "status": "pending", "rawInput": map[string]any{},
		"content": []any{map[string]any{"type": "terminal", "terminalId": id}},
	})
	// The announcement published nothing, so the shell call is the first entry.
	started := fixture.event(streams.EventTypeToolCall)
	require.Equal(t, entityID(fixtureSession, id), started.ToolCallID)

	terminal(map[string]any{"command": "go test ./..."})
	named := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, started.ToolCallID, named.ToolCallID)
	require.Equal(t, "go test ./...", named.NormalizedPayload.ShellExec().Command)

	terminal(map[string]any{"output": map[string]any{"data": encodeTerminalOutput("tests failed")}})
	printed := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, started.ToolCallID, printed.ToolCallID)
	require.Equal(t, "tests failed", printed.NormalizedPayload.ShellExec().Output.Stdout)

	terminal(map[string]any{"exitStatus": map[string]any{"exitCode": 1}})
	exited := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, started.ToolCallID, exited.ToolCallID)
	require.Equal(t, 1, *exited.NormalizedPayload.ShellExec().Output.ExitCode)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": id, "status": toolStatusCompleted,
	})
	completed := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, "tests failed", completed.NormalizedPayload.ShellExec().Output.Stdout)
}

func TestClaudeTerminalNamedBeforeItsCallSharesItsEntry(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)
	const id = "toolu_2"

	fixture.update(fixtureSession, map[string]any{"sessionUpdate": "terminal_update", "terminalId": id, "command": "ls"})
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": id, "name": "Bash", "kind": "execute", "title": "ls",
		"content": []any{map[string]any{"type": "terminal", "terminalId": id}},
	})
	started := fixture.event(streams.EventTypeToolCall)
	require.Equal(t, entityID(fixtureSession, id), started.ToolCallID)
	require.Equal(t, "ls", started.NormalizedPayload.ShellExec().Command)
}

func TestUnclaimedTerminalIsCreatedByItsFirstContent(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.adapter.cfg.AgentID = codexACPAgentID
	fixture.initialize()
	fixture.newSession(fixtureSession)
	terminal := func(fields map[string]any) {
		fields["sessionUpdate"], fields["terminalId"] = "terminal_update", "loose"
		fixture.update(fixtureSession, fields)
	}

	terminal(map[string]any{})
	terminal(map[string]any{"command": "make watch"})
	created := fixture.event(streams.EventTypeToolCall)
	require.Equal(t, entityID(fixtureSession, "terminal:loose"), created.ToolCallID)
	terminal(map[string]any{"exitStatus": map[string]any{"exitCode": 0}})
	require.Equal(t, created.ToolCallID, fixture.event(streams.EventTypeToolUpdate).ToolCallID)
}
