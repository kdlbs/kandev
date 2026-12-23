package acpv2

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func compactionActivityFixture(t *testing.T) *wireFixture {
	t.Helper()
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)
	fixture.state("running", "")
	return fixture
}

func startCompactionActivity(fixture *wireFixture, status string) {
	fixture.t.Helper()
	compactionUpdate(fixture, "compact-activity", "in_progress")
	fixture.event(streams.EventTypeToolCall)
	compactionUpdate(fixture, "compact-activity", status)
	fixture.event(streams.EventTypeToolUpdate)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.11
func TestWireCompactionMixedForegroundActivity(t *testing.T) {
	for _, tt := range []struct {
		name  string
		apply func(*testing.T, *wireFixture)
	}{
		{
			name: "new completed tool",
			apply: func(t *testing.T, fixture *wireFixture) {
				fixture.update(fixtureSession, map[string]any{
					"sessionUpdate": "tool_call_update", "toolCallId": "tool-1",
					"title": "Run", "kind": "execute", "status": "completed",
				})
				require.Equal(t, streams.EventTypeToolCall, fixture.event(streams.EventTypeToolCall).Type)
			},
		},
		{
			name: "terminal-bound shell tool",
			apply: func(t *testing.T, fixture *wireFixture) {
				fixture.update(fixtureSession, map[string]any{
					"sessionUpdate": "tool_call_update", "toolCallId": "tool-shell",
					"title": "Run", "kind": "execute", "status": "in_progress",
					"content": []any{map[string]any{"type": "terminal", "terminalId": "term-1"}},
				})
				require.Equal(t, streams.EventTypeToolCall, fixture.event(streams.EventTypeToolCall).Type)
			},
		},
		{
			name: "root plan items",
			apply: func(t *testing.T, fixture *wireFixture) {
				fixture.update(fixtureSession, map[string]any{
					"sessionUpdate": "plan_update",
					"plan": map[string]any{
						"type": "items", "planId": "plan-1",
						"entries": []any{map[string]any{
							"content": "Review", "priority": "high", "status": "in_progress",
						}},
					},
				})
				require.Equal(t, streams.EventTypePlan, fixture.event(streams.EventTypePlan).Type)
			},
		},
		{
			name: "root plan markdown",
			apply: func(t *testing.T, fixture *wireFixture) {
				fixture.update(fixtureSession, map[string]any{
					"sessionUpdate": "plan_update",
					"plan":          map[string]any{"type": "markdown", "planId": "plan-2", "content": "# Plan"},
				})
				require.Equal(t, streams.EventTypeAgentPlan, fixture.event(streams.EventTypeAgentPlan).Type)
			},
		},
		{
			name: "statusless shell update",
			apply: func(t *testing.T, fixture *wireFixture) {
				fixture.update(fixtureSession, map[string]any{
					"sessionUpdate": "tool_call_update", "toolCallId": "shell-statusless",
					"title": "Run", "kind": "execute", "rawInput": map[string]any{"command": "echo hi"},
					"_meta": map[string]any{"terminal_output": map[string]any{"data": "live"}},
				})
				event := fixture.event(streams.EventTypeToolCall)
				require.False(t, event.ToolStatusMissing)
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fixture := compactionActivityFixture(t)
			startCompactionActivity(fixture, "completed")
			tt.apply(t, fixture)
			fixture.state("idle", "end_turn")
			expectMaintenanceOnlyComplete(t, fixture, false)
		})
	}

	t.Run("statusless non-shell tool stays maintenance-only", func(t *testing.T) {
		fixture := compactionActivityFixture(t)
		startCompactionActivity(fixture, "completed")
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "statusless",
			"title": "Inspect files",
		})
		event := fixture.event(streams.EventTypeToolCall)
		require.True(t, event.ToolStatusMissing)
		fixture.state("idle", "end_turn")
		expectMaintenanceOnlyComplete(t, fixture, true)
	})

	t.Run("stale terminal tool update does not arm another cycle", func(t *testing.T) {
		fixture := compactionActivityFixture(t)
		startCompactionActivity(fixture, "completed")
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "tool-1", "status": "in_progress",
		})
		fixture.event(streams.EventTypeToolCall)
		fixture.state("idle", "end_turn")
		expectMaintenanceOnlyComplete(t, fixture, false)

		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "tool-1", "status": "completed",
		})
		fixture.event(streams.EventTypeToolUpdate)
		fixture.state("idle", "end_turn")
		requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
	})
}
