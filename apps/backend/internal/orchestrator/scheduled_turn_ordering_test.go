package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
)

func TestScheduledTurnReadyBeforeStartSettlesAndLateStartIsIgnored(t *testing.T) {
	f := newScheduledLifecycleFixture(t, "ready-before-start")
	ctx := context.Background()
	require.NoError(t, f.repo.UpdateTaskSessionState(
		ctx, f.sessionID, models.TaskSessionStateWaitingForInput, "",
	))
	f.svc.handleAgentReady(ctx, watcher.AgentEventData{
		TaskID: f.taskID, SessionID: f.sessionID, AgentExecutionID: f.execution.ID,
		ScheduledTurnCompletion: true, ScheduledTurnID: "opencode-scheduled:aut_1:1",
		ScheduledTurnUncertain: true,
	})
	require.Eventually(t, func() bool {
		for _, message := range f.sessionMessages() {
			if message.metadata["scheduled_turn_uncertain"] == true {
				return true
			}
		}
		return false
	}, 2e9, 1e7)

	f.svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: f.taskID, SessionID: f.sessionID, ExecutionID: f.execution.ID,
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeTurnStarted, OperationID: "opencode-scheduled:aut_1:1",
			Data: scheduledEventData(),
		},
	})
	session, err := f.repo.GetTaskSession(ctx, f.sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
}

func TestScheduledTurnReadyCompletesOwnedAutomaticTurn(t *testing.T) {
	f := newScheduledLifecycleFixture(t, "owned-automatic-turn")
	ctx := context.Background()
	turnService := &repoTurnService{repo: f.repo}
	f.svc.turnService = turnService
	turn, err := turnService.StartTurn(ctx, f.sessionID)
	require.NoError(t, err)
	f.svc.recordScheduledTurnTurnID(ctx, f.sessionID, "opencode-scheduled:aut_1:1", turn.ID, true)
	f.svc.handleAgentReady(ctx, watcher.AgentEventData{
		TaskID: f.taskID, SessionID: f.sessionID, AgentExecutionID: f.execution.ID,
		ScheduledTurnCompletion: true, ScheduledTurnID: "opencode-scheduled:aut_1:1",
	})
	active, err := turnService.GetActiveTurn(ctx, f.sessionID)
	require.NoError(t, err)
	require.Nil(t, active)
	session, err := f.repo.GetTaskSession(ctx, f.sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
}

func TestScheduledTurnReadyPreservesReservedForegroundTurn(t *testing.T) {
	f := newScheduledLifecycleFixture(t, "reserved-foreground")
	ctx := context.Background()
	turnService := &repoTurnService{repo: f.repo}
	f.svc.turnService = turnService
	turn, err := turnService.ReserveTurn(ctx, f.sessionID, nil)
	require.NoError(t, err)
	f.svc.reservedPromptTurns.Store(f.sessionID, newReservedPromptTurn(turn.ID))

	done := make(chan struct{})
	go func() {
		f.svc.handleAgentReady(ctx, watcher.AgentEventData{
			TaskID: f.taskID, SessionID: f.sessionID, AgentExecutionID: f.execution.ID,
			ScheduledTurnCompletion: true, ScheduledTurnID: "opencode-scheduled:aut_1:1",
			ScheduledTurnUncertain: true,
		})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled completion blocked on foreground prompt reservation")
	}
	require.Equal(t, turn.ID, f.svc.reservedPromptTurnID(f.sessionID))
	active, err := turnService.GetActiveTurn(ctx, f.sessionID)
	require.NoError(t, err)
	require.NotNil(t, active)
	require.Equal(t, turn.ID, active.ID)
	require.Eventually(t, func() bool {
		for _, message := range f.sessionMessages() {
			if message.metadata["scheduled_turn_uncertain"] == true {
				return true
			}
		}
		return false
	}, 2*time.Second, 10*time.Millisecond)
}

func TestScheduledTurnReadyDoesNotCompleteForegroundTurn(t *testing.T) {
	f := newScheduledLifecycleFixture(t, "foreground-preserved")
	ctx := context.Background()
	turnService := &repoTurnService{repo: f.repo}
	f.svc.turnService = turnService
	turn, err := turnService.StartTurn(ctx, f.sessionID)
	require.NoError(t, err)
	f.svc.handleAgentReady(ctx, watcher.AgentEventData{
		TaskID: f.taskID, SessionID: f.sessionID, AgentExecutionID: f.execution.ID,
		ScheduledTurnCompletion: true, ScheduledTurnID: "opencode-scheduled:aut_1:1",
		ScheduledTurnUncertain: true,
	})
	active, err := turnService.GetActiveTurn(ctx, f.sessionID)
	require.NoError(t, err)
	require.NotNil(t, active)
	require.Equal(t, turn.ID, active.ID, "scheduled completion must preserve foreground turn ownership")
	session, err := f.repo.GetTaskSession(ctx, f.sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateRunning, session.State)
}
