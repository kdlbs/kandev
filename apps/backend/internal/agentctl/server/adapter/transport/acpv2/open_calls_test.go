package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func startOpenCallTurn(t *testing.T) (*wireFixture, <-chan error) {
	t.Helper()
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)
	done, request := fixture.prompt()
	fixture.reply(request, map[string]any{"messageId": "accepted"})
	fixture.state("running", "")
	return fixture, done
}

func (f *wireFixture) toolCall(session, id, status string, content ...any) {
	f.t.Helper()
	update := map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": id, "title": id, "kind": "read", "status": status,
	}
	if len(content) != 0 {
		update["content"] = content
	}
	f.update(session, update)
}

// finalToolStatuses reads to the terminal event of the turn.
func (f *wireFixture) finalToolStatuses() map[string]string {
	f.t.Helper()
	statuses := make(map[string]string)
	for {
		event := f.nextEvent()
		switch {
		case event.Type == streams.EventTypeComplete || event.Type == streams.EventTypeError:
			return statuses
		case event.ToolCallID != "" && !event.ToolStatusMissing:
			statuses[event.ToolCallID] = event.ToolStatus
		}
	}
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1
func TestUnsuccessfulTurnCancelsOpenCalls(t *testing.T) {
	const disconnect = "disconnect"
	open, finished := entityID(fixtureSession, "open"), entityID(fixtureSession, "finished")
	for reason, want := range map[string]string{
		"cancelled": toolStatusCancelled, "error": toolStatusCancelled, "refusal": toolStatusCancelled,
		"": toolStatusCancelled, disconnect: toolStatusCancelled, "end_turn": toolStatusRunning,
	} {
		t.Run("reason "+reason, func(t *testing.T) {
			fixture, _ := startOpenCallTurn(t)
			fixture.toolCall(fixtureSession, "open", "in_progress")
			fixture.toolCall(fixtureSession, "finished", "in_progress")
			fixture.toolCall(fixtureSession, "finished", "completed")
			if reason == disconnect {
				require.NoError(t, fixture.peer.Close())
			} else {
				fixture.state("idle", reason)
			}
			statuses := fixture.finalToolStatuses()
			require.Equal(t, want, statuses[open])
			require.Equal(t, toolStatusCompleted, statuses[finished])
		})
	}
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1
func TestCancelledTurnKeepsBackgroundCalls(t *testing.T) {
	terminal := map[string]any{"type": "terminal", "terminalId": "terminal-1"}
	for name, tc := range map[string]struct {
		background []any
		shell      string
	}{
		"foreground terminal": {shell: toolStatusCancelled},
		"background terminal": {background: []any{terminal}, shell: toolStatusRunning},
		"other background terminal": {
			background: []any{map[string]any{"type": "terminal", "terminalId": "terminal-2"}},
			shell:      toolStatusCancelled,
		},
	} {
		t.Run(name, func(t *testing.T) {
			fixture, _ := startOpenCallTurn(t)
			fixture.toolCall(fixtureSession, "shell", "in_progress", terminal)
			fixture.toolCall(fixtureSession, "plain", "in_progress")
			fixture.toolCall(fixtureSession, "task", "in_progress", map[string]any{"type": "session", "sessionId": "child"})
			fixture.toolCall("child", "nested", "in_progress")
			update := map[string]any{"sessionUpdate": "state_update", "state": "idle", "stopReason": "cancelled"}
			if tc.background != nil {
				update["background"] = tc.background
			}
			fixture.update(fixtureSession, update)

			statuses := fixture.finalToolStatuses()
			require.Equal(t, tc.shell, statuses[entityID(fixtureSession, "shell")])
			require.Equal(t, toolStatusCancelled, statuses[entityID(fixtureSession, "plain")])
			require.Equal(t, toolStatusRunning, statuses[entityID(fixtureSession, "task")])
			require.Equal(t, toolStatusRunning, statuses[entityID("child", "nested")])
		})
	}
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1
func TestCancelledTurnKeepsFinishedChildCall(t *testing.T) {
	fixture, _ := startOpenCallTurn(t)
	fixture.toolCall(fixtureSession, "task", "in_progress", map[string]any{"type": "session", "sessionId": "child"})
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "subagent_update", "sessionId": "child", "state": map[string]any{"state": "idle"},
	})
	fixture.state("idle", "cancelled")

	require.Equal(t, toolStatusCompleted, fixture.finalToolStatuses()[entityID(fixtureSession, "task")])
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1
func TestCancelledTurnKeepsCallsOfChildWithBackgroundWork(t *testing.T) {
	fixture, _ := startOpenCallTurn(t)
	fixture.toolCall(fixtureSession, "task", "in_progress", map[string]any{"type": "session", "sessionId": "child"})
	fixture.toolCall("child", "nested", "in_progress")
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "subagent_update", "sessionId": "child",
		"state": map[string]any{
			"state": "idle", "background": []any{map[string]any{"type": "terminal", "terminalId": "terminal-1"}},
		},
	})
	fixture.state("idle", "cancelled")

	require.NotEqual(t, toolStatusCancelled, fixture.finalToolStatuses()[entityID("child", "nested")])
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.2
func TestLateResultAfterCancelledTurn(t *testing.T) {
	fixture, done := startOpenCallTurn(t)
	fixture.toolCall(fixtureSession, "late", "in_progress")
	fixture.toolCall(fixtureSession, "reported", "in_progress")
	fixture.toolCall(fixtureSession, "reported", "cancelled")
	fixture.state("idle", "cancelled")
	statuses := fixture.finalToolStatuses()
	require.Equal(t, toolStatusCancelled, statuses[entityID(fixtureSession, "late")])
	require.Equal(t, toolStatusCancelled, statuses[entityID(fixtureSession, "reported")])
	require.NoError(t, fixture.wait(done))

	fixture.toolCall(fixtureSession, "late", "failed", map[string]any{
		"type": "content", "content": map[string]any{"type": "text", "text": "late error"},
	})
	result := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, toolStatusError, result.ToolStatus)
	require.NotNil(t, result.NormalizedPayload)
	require.Equal(t, "late error", result.ToolCallContents[0].Content.Text)

	// An idle frame settles only an agent-started turn, so a turn started by
	// the late result would put a complete event before this message.
	fixture.state("idle", "end_turn")
	fixture.chunk(fixtureSession, "next", "next message")
	require.Equal(t, "next message", fixture.event(streams.EventTypeMessageChunk).Text)
}
