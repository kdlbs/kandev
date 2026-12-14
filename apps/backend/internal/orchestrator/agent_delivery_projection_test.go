package orchestrator

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/watcher"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

// TestReplayedTerminalIntentAdvancesOnce covers
// AC-PLATFORM-DURABLE-AGENT-DELIVERY-005.2: replaying one terminal turn
// intent must not evaluate the destination step as a second turn.
func TestReplayedTerminalIntentAdvancesOnce(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-delivery-replay", "session-delivery-replay", "step1")
	stepGetter := newMockStepGetter()
	stepGetter.steps["step1"] = &wfmodels.WorkflowStep{
		ID: "step1", WorkflowID: "wf1", Name: "Step 1", Position: 0,
		Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{
			{Type: wfmodels.OnTurnCompleteMoveToStep, Config: map[string]interface{}{"step_id": "step2"}},
		}},
	}
	stepGetter.steps["step2"] = &wfmodels.WorkflowStep{
		ID: "step2", WorkflowID: "wf1", Name: "Step 2", Position: 1,
		Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{
			{Type: wfmodels.OnTurnCompleteMoveToStep, Config: map[string]interface{}{"step_id": "step3"}},
		}},
	}
	stepGetter.steps["step3"] = &wfmodels.WorkflowStep{
		ID: "step3", WorkflowID: "wf1", Name: "Step 3", Position: 2,
	}
	svc := createTestService(repo, stepGetter, newMockTaskRepo())
	effect := workflowEffectForEvent(watcher.AgentEventData{
		TaskID: "task-delivery-replay", SessionID: "session-delivery-replay", TurnID: "turn-delivery-replay",
	})
	effectCtx := withWorkflowEffect(ctx, effect)

	session, err := repo.GetTaskSession(ctx, "session-delivery-replay")
	if err != nil {
		t.Fatalf("GetTaskSession before first intent: %v", err)
	}
	if !svc.processOnTurnCompleteViaEngine(effectCtx, "task-delivery-replay", session) {
		t.Fatal("first terminal intent did not advance the workflow")
	}

	session, err = repo.GetTaskSession(ctx, "session-delivery-replay")
	if err != nil {
		t.Fatalf("GetTaskSession before replay: %v", err)
	}
	if svc.processOnTurnCompleteViaEngine(effectCtx, "task-delivery-replay", session) {
		t.Fatal("replayed terminal intent advanced the workflow a second time")
	}

	task, err := repo.GetTask(ctx, "task-delivery-replay")
	if err != nil {
		t.Fatalf("GetTask after replay: %v", err)
	}
	if task.WorkflowStepID != "step2" {
		t.Fatalf("workflow step after replay = %q, want step2", task.WorkflowStepID)
	}
	stored, err := repo.GetAgentDeliveryEffect(ctx, effect.EffectKey)
	if err != nil {
		t.Fatalf("GetAgentDeliveryEffect: %v", err)
	}
	if stored.State != models.DeliveryEffectCompleted {
		t.Fatalf("effect state = %q, want %q", stored.State, models.DeliveryEffectCompleted)
	}
}

func TestPartialDeliveryWorkflowIdentityRemainsBlocked(t *testing.T) {
	for _, tc := range []struct {
		name string
		data watcher.AgentEventData
	}{
		{name: "stream", data: watcher.AgentEventData{DeliveryStreamID: "partial-stream"}},
		{name: "incarnation", data: watcher.AgentEventData{DeliveryIncarnationID: "partial-incarnation"}},
		{name: "generation", data: watcher.AgentEventData{DeliveryHarnessGeneration: 1}},
		{name: "sequence", data: watcher.AgentEventData{DeliverySequence: 1}},
		{name: "submission", data: watcher.AgentEventData{DeliverySubmissionID: "partial-submission"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			repo := setupTestRepo(t)
			seedSession(t, repo, "partial-task", "partial-session", "step1")
			steps := newMockStepGetter()
			steps.steps["step1"] = &wfmodels.WorkflowStep{
				ID: "step1", WorkflowID: "wf1", Position: 0,
				Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{{
					Type: wfmodels.OnTurnCompleteMoveToStep, Config: map[string]interface{}{"step_id": "step2"},
				}}},
			}
			steps.steps["step2"] = &wfmodels.WorkflowStep{ID: "step2", WorkflowID: "wf1", Position: 1}
			svc := createTestService(repo, steps, newMockTaskRepo())
			session, err := repo.GetTaskSession(ctx, "partial-session")
			require.NoError(t, err)
			tc.data.TaskID, tc.data.SessionID, tc.data.TurnID = session.TaskID, session.ID, "partial-turn"
			effect := workflowEffectForEvent(tc.data)
			require.False(t, svc.processOnTurnCompleteViaEngine(withWorkflowEffect(ctx, effect), session.TaskID, session))
			task, err := repo.GetTask(ctx, session.TaskID)
			require.NoError(t, err)
			require.Equal(t, "step1", task.WorkflowStepID)
			_, err = repo.GetAgentDeliveryEffect(ctx, effect.EffectKey)
			require.ErrorIs(t, err, repoerrors.ErrAgentDeliveryEffectNotFound)
		})
	}
}

func TestReplayedCompletedEffectSettlesSessionWithoutActiveSuccessor(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-delivery-replay-settle", "session-delivery-replay-settle", "step1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.turnService = &repoTurnService{repo: repo}
	effect := workflowEffectForTurn("turn-delivery-replay-settle")
	if _, err := repo.PutAgentDeliveryEffect(ctx, effect); err != nil {
		t.Fatalf("PutAgentDeliveryEffect: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, "session-delivery-replay-settle")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if svc.processOnTurnCompleteViaEngine(withWorkflowEffect(ctx, effect), session.TaskID, session) {
		t.Fatal("replayed terminal effect unexpectedly transitioned the workflow")
	}
	updated, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession after replay: %v", err)
	}
	if updated.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("session state after replay = %q, want %q", updated.State, models.TaskSessionStateWaitingForInput)
	}
}

func TestReplayedCompletedEffectPreservesActiveSuccessor(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-delivery-replay-successor", "session-delivery-replay-successor", "step1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.turnService = &repoTurnService{repo: repo}
	effect := workflowEffectForTurn("turn-delivery-replay-successor")
	if _, err := repo.PutAgentDeliveryEffect(ctx, effect); err != nil {
		t.Fatalf("PutAgentDeliveryEffect: %v", err)
	}
	if _, err := svc.turnService.StartTurn(ctx, "session-delivery-replay-successor"); err != nil {
		t.Fatalf("StartTurn successor: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, "session-delivery-replay-successor")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if svc.processOnTurnCompleteViaEngine(withWorkflowEffect(ctx, effect), session.TaskID, session) {
		t.Fatal("replayed terminal effect unexpectedly transitioned the workflow")
	}
	updated, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession after replay: %v", err)
	}
	if updated.State != models.TaskSessionStateRunning {
		t.Fatalf("session state after replay = %q, want %q with an active successor", updated.State, models.TaskSessionStateRunning)
	}
}
