package orchestrator

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-TASKS-STEP-AUTHORITY-001.3
func TestSelfStartedOwnerAdvancesOnce(t *testing.T) {
	for _, kind := range []string{"text", "tool call"} {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			fixture := newNativeAsyncBaseFixture(t, false)
			fixture.svc.messageCreator = &mockMessageCreator{}
			sessionID := fixture.current.ID
			entry := workflowOwnerEntry(t, fixture.repo, "t1")
			require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute,
				workflowOwnerRoute("t1", "step-a", sessionID, entry, 1)))

			turnID := ""
			if kind == "text" {
				turnID, _ = projectNativeAsyncDeliveryTurn(t, fixture)
			} else {
				prompted := &models.Turn{ID: "previous-approved-turn", TaskID: "t1", TaskSessionID: sessionID}
				_, err := fixture.repo.CreateTurnWithStepStamp(ctx, prompted)
				require.NoError(t, err)
				require.NoError(t, fixture.repo.CompleteTurn(ctx, prompted.ID))
				fixture.svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
					TaskID: "t1", SessionID: sessionID, ExecutionID: "execution-a",
					Data: &lifecycle.AgentStreamEventData{
						Type: agentEventToolCall, ToolCallID: "tool-1", ToolName: "lookup", ToolStatus: "in_progress",
						DeliveryStreamID: nativeAsyncStreamID, DeliveryIncarnationID: nativeAsyncIncarnation,
						DeliveryHarnessGeneration: 1, DeliverySequence: 1,
					},
				})
				turnID, err = fixture.svc.peekActiveTurnID(ctx, sessionID)
				require.NoError(t, err)
				require.False(t, isCanonicalDeliveryTurn(turnID))
			}
			turn, err := fixture.repo.GetTurn(ctx, turnID)
			require.NoError(t, err)
			require.Equal(t, "previous-approved-turn", turn.Metadata[models.TurnMetaKeyWorkflowInvocationTurnID])

			signal, claimed, err := fixture.repo.ClaimStepCompletionSignal(ctx, "t1", sessionID, models.PendingStepCompletionSignal{
				SourceTurnID: turnID, WorkflowStepTransitionID: &entry, WorkflowSessionOwnerEpoch: 1, StepID: "step-a",
				Source: models.StepCompletionSourceAgent, Summary: "done", Handoff: "carry on",
				SignaledAt: time.Now().UTC().Add(-stuckSignalWatchdogThreshold - time.Minute),
			})
			require.NoError(t, err)
			require.True(t, claimed)

			signaled := bus.NewEvent("workflow.step_completion_signaled", "test", map[string]interface{}{
				"task_id": "t1", "session_id": sessionID, "step_id": "step-a",
			})
			terminal := nativeAsyncTerminalData(fixture)
			fixture.svc.onStepCompletionSignaled(ctx, signaled)
			fixture.svc.handleAgentReady(ctx, terminal)

			task, err := fixture.repo.GetTask(ctx, "t1")
			require.NoError(t, err)
			if kind == "tool call" {
				// Only canonical output turns advance at the idle terminal. The
				// watchdog applies an ordinary turn's stored signal.
				require.Equal(t, "step-a", task.WorkflowStepID)
				fixture.svc.reclaimStuckSignalSessionsOnce(ctx)
				task, err = fixture.repo.GetTask(ctx, "t1")
				require.NoError(t, err)
			}
			require.Equal(t, "step-b", task.WorkflowStepID)
			receipt, ok, err := fixture.repo.GetStepCompletionReceipt(ctx, sessionID, signal.SignalID)
			require.NoError(t, err)
			require.True(t, ok)
			require.Equal(t, models.StepCompletionOutcomeTransitionApplied, receipt.Outcome)

			fixture.svc.handleAgentReady(ctx, terminal)
			fixture.svc.onStepCompletionSignaled(ctx, signaled)
			fixture.svc.reclaimStuckSignalSessionsOnce(ctx)
			_, step, finalEntry, err := fixture.repo.GetTaskWorkflowStepEntry(ctx, "t1")
			require.NoError(t, err)
			require.Equal(t, "step-b", step)
			require.Equal(t, receipt.Transition.LedgerID, finalEntry, "replay must not add a transition")
		})
	}
}

// @covers AC-TASKS-STEP-AUTHORITY-001.3
func TestSelfStartedOwnerAfterPromptedPlan(t *testing.T) {
	for name, wake := range map[string]lifecycle.AgentStreamEventData{
		"tool call": {Type: agentEventToolCall, ToolCallID: "tool-1", ToolName: "lookup", ToolStatus: "in_progress"},
		"plan":      {Type: streams.EventTypeAgentPlan, PlanContent: "next plan"},
	} {
		t.Run(name, func(t *testing.T) { assertSelfStartedAfterPromptedPlan(t, wake) })
	}
}

func assertSelfStartedAfterPromptedPlan(t *testing.T, wake lifecycle.AgentStreamEventData) {
	t.Helper()
	ctx := t.Context()
	fixture := newNativeAsyncBaseFixture(t, false)
	fixture.svc.messageCreator = &mockMessageCreator{}
	sessionID := fixture.current.ID
	entry := workflowOwnerEntry(t, fixture.repo, "t1")
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute,
		workflowOwnerRoute("t1", "step-a", sessionID, entry, 1)))
	prompted, err := fixture.svc.turnService.StartTurn(ctx, sessionID)
	require.NoError(t, err)

	event := func(data lifecycle.AgentStreamEventData) {
		data.DeliveryStreamID, data.DeliveryIncarnationID = nativeAsyncStreamID, nativeAsyncIncarnation
		data.DeliveryHarnessGeneration = 1
		fixture.svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "t1", SessionID: sessionID, ExecutionID: "execution-a", Data: &data,
		})
	}
	event(lifecycle.AgentStreamEventData{Type: streams.EventTypeAgentPlan, PlanContent: "plan", DeliverySequence: 1})
	require.NoError(t, fixture.svc.turnService.CompleteTurn(ctx, prompted.ID))
	fixture.svc.activeTurns.Delete(sessionID)
	wake.DeliverySequence = 2
	event(wake)

	turnID, err := fixture.svc.peekActiveTurnID(ctx, sessionID)
	require.NoError(t, err)
	require.NotEqual(t, prompted.ID, turnID)
	woken, err := fixture.repo.GetTurn(ctx, turnID)
	require.NoError(t, err)
	require.Equal(t, prompted.ID, woken.Metadata[models.TurnMetaKeyWorkflowInvocationTurnID])
}
