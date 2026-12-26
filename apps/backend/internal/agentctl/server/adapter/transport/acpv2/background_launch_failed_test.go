package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.4
func TestWireFailedBackgroundLaunch(t *testing.T) {
	f := newWireFixture(t)
	f.initialize()
	f.newSession(fixtureSession)
	send := func(id, status string) *streams.BackgroundWorkPayload {
		t.Helper()
		patch := map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": id, "status": status}
		if status == "pending" {
			patch["kind"], patch["title"] = "execute", "make test"
			patch["_meta"] = map[string]any{"claudeCode": map[string]any{"toolName": "Bash"}}
			patch["rawInput"] = map[string]any{"command": "make test", "run_in_background": id != "foreground"}
		} else {
			patch["rawOutput"] = "Permission denied"
		}
		f.update(fixtureSession, patch)
		event := f.nextEvent()
		require.Equal(t, entityID(fixtureSession, id), event.ToolCallID)
		if status == "failed" {
			require.Equal(t, toolStatusError, event.ToolStatus)
		}
		return event.NormalizedPayload.BackgroundWork()
	}
	for _, id := range []string{"denied", "accepted"} {
		work := send(id, "pending")
		require.NotNil(t, work)
		require.True(t, work.Detached)
		require.False(t, work.Ended)
	}
	require.Nil(t, send("foreground", "pending"))
	require.Nil(t, send("foreground", "failed"))
	require.False(t, send("accepted", "completed").Ended)
	require.True(t, send("denied", "failed").Ended)
	require.True(t, send("denied", "failed").Ended)
}
