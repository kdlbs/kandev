package lifecycle

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// @covers AC-AGENTS-BACKGROUND-WORK-010.1
func TestRestartAgentProcessPublishesProcessReplacedOnlyAfterStop(t *testing.T) {
	for _, test := range []struct {
		name       string
		failStop   bool
		failNew    bool
		wantEvents int
	}{
		{name: "restarted", wantEvents: 1},
		{name: "replacement session fails", failNew: true, wantEvents: 1},
		{name: "stop fails", failStop: true, wantEvents: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			mgr := newTestManager(t)
			mock := newRestartMockAgentctlServer(t, test.failStop, test.failNew)
			mock.newModelState = restartDefaultModelState()
			var stoppedAt atomic.Int64
			mock.onStop = func(context.Context) { stoppedAt.Store(time.Now().UnixNano()) }
			client := createTestClient(t, mock.server.URL)
			t.Cleanup(client.Close)
			execution := &AgentExecution{
				ID:             "exec-replaced",
				TaskID:         "task-1",
				SessionID:      "session-1",
				AgentProfileID: "profile-1",
				AgentCommand:   "auggie --acp",
				Status:         v1.AgentStatusRunning,
				WorkspacePath:  t.TempDir(),
				agentctl:       client,
				promptDoneCh:   make(chan PromptCompletionSignal, 1),
			}
			execution.setACPSessionID("old-session")
			require.NoError(t, mgr.executionStore.Add(execution))
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			before := time.Now()
			_ = mgr.RestartAgentProcess(ctx, execution.ID)

			bus, ok := mgr.eventBus.(*MockEventBus)
			require.True(t, ok)
			var types []string
			for _, event := range bus.PublishedEvents {
				types = append(types, event.Type)
				if event.Type != events.AgentProcessReplaced {
					continue
				}
				payload, ok := event.Data.(AgentEventPayload)
				require.True(t, ok)
				require.Equal(t, "session-1", payload.SessionID)
				require.False(t, payload.EventTime.Before(before))
				stopped := stoppedAt.Load()
				require.NotZero(t, stopped, "the event must follow a recorded stop")
				require.False(t, payload.EventTime.Before(time.Unix(0, stopped)),
					"EventTime must not precede the stop it reports")
			}
			count := 0
			for _, eventType := range types {
				if eventType == events.AgentProcessReplaced {
					count++
				}
			}
			require.Equal(t, test.wantEvents, count, "published: %v", types)
			if context := slices.Index(types, events.AgentContextReset); context >= 0 && count > 0 {
				require.Less(t, slices.Index(types, events.AgentProcessReplaced), context)
			}
		})
	}
}
