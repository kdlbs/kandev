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

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.11
func TestWireCompactionMaintenanceClassificationScopedToCycle(t *testing.T) {
	otherWork := []struct {
		name      string
		update    map[string]any
		eventType string
	}{
		{
			name: "completed tool",
			update: map[string]any{
				"sessionUpdate": "tool_call_update", "toolCallId": "late-tool",
				"title": "Run", "kind": "execute", "status": "completed",
			},
			eventType: streams.EventTypeToolCall,
		},
		{
			name: "root plan items",
			update: map[string]any{
				"sessionUpdate": "plan_update",
				"plan": map[string]any{
					"type": "items", "planId": "late-plan",
					"entries": []any{map[string]any{
						"content": "Review", "priority": "high", "status": "completed",
					}},
				},
			},
			eventType: streams.EventTypePlan,
		},
	}
	runCompactionCycle := func(t *testing.T, fixture *wireFixture) {
		t.Helper()
		fixture.state("running", "")
		compactionUpdate(fixture, "cycle-compaction", "in_progress")
		fixture.event(streams.EventTypeToolCall)
		compactionUpdate(fixture, "cycle-compaction", "completed")
		fixture.event(streams.EventTypeToolUpdate)
		fixture.state("idle", "end_turn")
	}
	for _, tt := range otherWork {
		t.Run("idle boundary clears "+tt.name, func(t *testing.T) {
			fixture := compactionActivityFixture(t)
			fixture.update(fixtureSession, tt.update)
			fixture.event(tt.eventType)
			fixture.state("idle", "end_turn")
			requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

			runCompactionCycle(t, fixture)
			expectMaintenanceOnlyComplete(t, fixture, true)
		})
		t.Run("update while idle does not leak "+tt.name, func(t *testing.T) {
			fixture := compactionActivityFixture(t)
			fixture.state("idle", "end_turn")
			requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
			fixture.update(fixtureSession, tt.update)
			fixture.event(tt.eventType)

			runCompactionCycle(t, fixture)
			expectMaintenanceOnlyComplete(t, fixture, true)
		})
		t.Run("repeated running preserves "+tt.name, func(t *testing.T) {
			fixture := compactionActivityFixture(t)
			fixture.update(fixtureSession, tt.update)
			fixture.event(tt.eventType)
			fixture.state("running", "")

			runCompactionCycle(t, fixture)
			expectMaintenanceOnlyComplete(t, fixture, false)
		})
	}
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.11
func TestWireUnsolicitedActivityOrderingPreservesSettlement(t *testing.T) {
	setup := func(t *testing.T) *wireFixture {
		t.Helper()
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		return fixture
	}

	t.Run("message chunk before running settles", func(t *testing.T) {
		fixture := setup(t)
		fixture.chunk(fixtureSession, "chunk-before-running", "real work")
		fixture.event(streams.EventTypeMessageChunk)
		fixture.state("running", "")
		fixture.state("idle", "end_turn")
		expectMaintenanceOnlyComplete(t, fixture, false)
	})

	t.Run("compaction in progress before running settles", func(t *testing.T) {
		fixture := setup(t)
		compactionUpdate(fixture, "ordered-compaction", "in_progress")
		fixture.event(streams.EventTypeToolCall)
		fixture.state("running", "")
		compactionUpdate(fixture, "ordered-compaction", "completed")
		fixture.event(streams.EventTypeToolUpdate)
		fixture.state("idle", "end_turn")
		expectMaintenanceOnlyComplete(t, fixture, true)
	})

	t.Run("idle without stop reason then running settles", func(t *testing.T) {
		fixture := setup(t)
		fixture.state("running", "")
		fixture.chunk(fixtureSession, "live-chunk", "real work")
		fixture.event(streams.EventTypeMessageChunk)
		fixture.state("idle", "")
		fixture.state("running", "")
		fixture.state("idle", "end_turn")
		expectMaintenanceOnlyComplete(t, fixture, false)
	})
}
