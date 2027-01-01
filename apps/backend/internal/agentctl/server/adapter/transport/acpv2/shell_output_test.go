package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestWireShellOutputDeltaAccumulatesAndRemainsEligible(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "shell-1",
		"title": "watch", "kind": "execute", "status": "pending",
		"rawInput": map[string]any{"command": "watch"},
	})
	start := fixture.event(streams.EventTypeToolCall)
	require.Equal(t, "watch", start.ToolTitle)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "shell-1", "status": "in_progress",
		"_meta": map[string]any{"terminal_output_delta": map[string]any{"data": "first\n"}},
	})
	first := fixture.event(streams.EventTypeToolUpdate)
	require.True(t, first.ShellOutputEligible)
	require.Equal(t, "first\n", first.NormalizedPayload.ShellExec().Output.Stdout)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "shell-1", "status": "in_progress",
		"_meta": map[string]any{"terminal_output_delta": map[string]any{"data": "\nsecond"}},
	})
	second := fixture.event(streams.EventTypeToolUpdate)
	require.True(t, second.ShellOutputEligible)
	require.Equal(t, "first\n\nsecond", second.NormalizedPayload.ShellExec().Output.Stdout)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "shell-1", "status": "completed",
		"rawOutput": map[string]any{"stdout": "final\n", "stderr": "err\n", "exit_code": 7},
	})
	final := fixture.event(streams.EventTypeToolUpdate)
	require.True(t, final.ShellOutputEligible)
	require.Equal(t, toolStatusError, final.ToolStatus)
	output := final.NormalizedPayload.ShellExec().Output
	require.NotNil(t, output)
	require.Equal(t, "final\n", output.Stdout)
	require.Equal(t, "err\n", output.Stderr)
	require.NotNil(t, output.ExitCode)
	require.Equal(t, 7, *output.ExitCode)
}
