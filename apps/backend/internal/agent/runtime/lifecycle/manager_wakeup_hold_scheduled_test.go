package lifecycle

import (
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestWakeupHold_BlocksScheduledOpenCodeStartWhileHeld(t *testing.T) {
	manager, eventBus, mock, execution := newWakeupHoldRetirementFixture(t)
	hold := &models.WakeupHold{
		Revision: "held-scheduled-start", State: models.WakeupHoldStateHeld,
		TurnStartedAt: time.Now().Add(-time.Minute),
	}
	store := &wakeupHoldStoreStub{session: &models.TaskSession{
		ID: execution.SessionID, TaskID: execution.TaskID,
		State:    models.TaskSessionStateWaitingForInput,
		Metadata: map[string]interface{}{models.SessionMetaKeyWakeupHold: hold},
	}}
	manager.SetWakeupHoldStore(store)
	execution.wakeupHold = cloneWakeupHold(hold)
	execution.wakeupHoldLoaded = true

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type: streams.EventTypeTurnStarted, SessionID: execution.SessionID,
		OperationID: "opencode-scheduled:aut_1:1",
		Data:        map[string]any{streams.AgentEventDataScheduledTurn: true},
	})

	require.Eventually(t, func() bool {
		persisted := store.hold()
		return persisted != nil && persisted.State == models.WakeupHoldStateBlocked
	}, time.Second, time.Millisecond)
	require.Equal(t, v1.AgentStatusReady, execution.Status)
	require.Empty(t, eventBus.getStreamEvents(), "held scheduled starts must not reach the running projection")
	execution.promptLifecycleMu.Lock()
	require.Empty(t, execution.scheduledTurnID, "a held run must not claim scheduled ownership")
	execution.promptLifecycleMu.Unlock()
	require.Contains(t, mockHTTPLog(t, mock), "agent-stop", "the unexpected scheduled start must be retired")
}

func TestWakeupHold_AllowsScheduledOpenCodeStartWithoutHold(t *testing.T) {
	manager, eventBus, _, execution := newWakeupHoldRetirementFixture(t)

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type: streams.EventTypeTurnStarted, SessionID: execution.SessionID,
		OperationID: "opencode-scheduled:aut_1:1",
		Data:        map[string]any{streams.AgentEventDataScheduledTurn: true},
	})

	execution.promptLifecycleMu.Lock()
	scheduledTurnID := execution.scheduledTurnID
	execution.promptLifecycleMu.Unlock()
	require.Equal(t, "opencode-scheduled:aut_1:1", scheduledTurnID)
	require.Len(t, eventBus.getStreamEvents(), 1)
}
