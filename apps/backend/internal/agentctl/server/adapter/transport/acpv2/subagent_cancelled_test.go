package acpv2

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-007.1, AC-AGENTS-SUBAGENT-LIFECYCLE-007.2
func TestWireCancelledSubagentIsStoppedNotCompleted(t *testing.T) {
	terminal := []any{map[string]any{"type": "terminal", "terminalId": "child-terminal"}}
	for _, test := range []struct {
		name       string
		state      map[string]any
		wantStatus string
		wantRun    streams.RunState
	}{
		{"cancelled", map[string]any{"state": "idle", "stopReason": "cancelled", "background": []any{}}, toolStatusCancelled, streams.RunStateInterrupted},
		{"cancelled without background report", map[string]any{"state": "idle", "stopReason": "cancelled"}, "", streams.RunStateUnknown},
		{"ended", map[string]any{"state": "idle", "stopReason": "end_turn"}, toolStatusCompleted, streams.RunStateUnknown},
		{"cancelled with background", map[string]any{"state": "idle", "stopReason": "cancelled", "background": terminal}, toolStatusRunning, streams.RunStateRunning},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := backgroundFixture(t)
			addBackgroundChild(fixture, "child-a", "launch-a")
			fixture.update(fixtureSession, backgroundState(backgroundEntries("child-a"), true))
			require.Len(t, backgroundEventsBeforeMarker(fixture, "child-running-marker"), 1)

			fixture.update(fixtureSession, map[string]any{
				"sessionUpdate": "subagent_update", "sessionId": "child-a", "state": test.state,
			})

			require.Equal(t, test.wantStatus, fixture.event(streams.EventTypeToolUpdate).ToolStatus)
			if test.wantRun == streams.RunStateRunning {
				return // An unchanged running job publishes no update.
			}
			require.Equal(t, test.wantRun, fixture.event(streams.EventTypeBackgroundWorkUpdated).BackgroundWork.State)
		})
	}
}
