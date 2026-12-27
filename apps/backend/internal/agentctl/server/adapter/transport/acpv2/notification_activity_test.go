package acpv2

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestWireUnsolicitedNotificationRequiresActiveToolStatus(t *testing.T) {
	fixture := backgroundFixture(t)
	fixture.state("running", "")
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "foreground",
		"title": "Inspect files", "status": "in_progress",
	})
	fixture.event(streams.EventTypeToolCall)
	fixture.state("idle", "end_turn")
	requireSyntheticNotificationComplete(t, fixture)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "foreground", "status": "completed",
	})
	fixture.event(streams.EventTypeToolUpdate)
	// A late metadata patch for the completed tool carries no status and must
	// not arm another notification turn.
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "foreground",
		"_meta": map[string]any{"late": true},
	})
	fixture.event(streams.EventTypeToolUpdate)
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
}

func TestWireUnsolicitedNotificationIgnoresStatuslessToolContent(t *testing.T) {
	fixture := backgroundFixture(t)
	fixture.state("running", "")
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "statusless",
		"title": "Inspect files",
		"content": []any{map[string]any{
			"type": "content", "content": map[string]any{"type": "text", "text": "partial"},
		}},
	})
	fixture.event(streams.EventTypeToolCall)
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
}

func TestWireUnsolicitedNotificationIgnoresTerminalBoundToolUpdates(t *testing.T) {
	fixture := backgroundFixture(t)
	fixture.state("running", "")
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "shell-tool",
		"title": "Run tests", "status": "in_progress",
		"content": []any{map[string]any{"type": "terminal", "terminalId": "terminal-1"}},
	})
	fixture.event(streams.EventTypeToolCall)

	// Neither a status-only patch nor a text chunk may promote the retained
	// terminal reference into foreground notification activity.
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "shell-tool", "status": "completed",
	})
	fixture.event(streams.EventTypeToolUpdate)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_content_chunk", "toolCallId": "shell-tool",
		"content": map[string]any{
			"type": "content", "content": map[string]any{"type": "text", "text": "late"},
		},
	})
	fixture.event(streams.EventTypeToolUpdate)
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
}
