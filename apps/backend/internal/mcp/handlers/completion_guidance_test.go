package handlers

import (
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	wf "github.com/kandev/kandev/internal/workflow/models"
	workflowsvc "github.com/kandev/kandev/internal/workflow/service"
	"github.com/stretchr/testify/require"
)

func TestCompletionGuidanceRepairOwner(t *testing.T) {
	task := &models.Task{WorkflowStepID: "review", Metadata: map[string]any{}}
	route := models.WorkflowSessionRoute{OperationID: "review-entry", TargetKind: "profile", DestinationStepID: "review", Phase: "committed", DestinationID: "reviewer"}
	task.Metadata[models.MetaKeyWorkflowSessionRoute] = route
	h := &Handlers{}
	require.Equal(t, "Another session owns this step.", h.completionRestriction(t.Context(), task, "implementer", "repair"))
}

func TestCompletionGuidanceStoredRoute(t *testing.T) {
	ctx := t.Context()
	svc, repo := newTestTaskService(t)
	seedStepCompleteTarget(t, repo, "task", "owner", "review", models.TaskSessionStateRunning)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "peer", TaskID: "task", State: models.TaskSessionStateRunning, StartedAt: time.Now(), UpdatedAt: time.Now()}))
	task, err := repo.GetTask(ctx, "task")
	require.NoError(t, err)
	task.WorkflowID = "feature"
	require.NoError(t, repo.UpdateTask(ctx, task))
	_, _, entry, err := repo.GetTaskWorkflowStepEntry(ctx, task.ID)
	require.NoError(t, err)
	key := fmt.Sprintf("entry:%020d", entry)
	require.NoError(t, repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
		OperationID: "workflow-session:task:review:" + key, EntryIdentity: key, DestinationStepID: "review", TargetKind: "profile",
		SourceSessionID: "peer", DestinationID: "owner", OwnerEpoch: 1, OwnerEntryID: entry, OwnerEntryIDSet: true, Phase: "committed",
	}))
	createStepCompleteRecoveryTurn(t, repo, "review-turn", "task", "owner")
	createStepCompleteRecoveryTurn(t, repo, "repair", "task", "peer")
	h := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
	_, steps := newTestWorkflowController(t, "feature")
	h.workflowSvc = workflowsvc.NewService(steps, testLogger(t))
	t.Cleanup(func() { require.NoError(t, h.workflowSvc.Close()) })
	var reviewStep *wf.WorkflowStep
	for i, name := range []string{"analysis", "review", "done"} {
		step := &wf.WorkflowStep{ID: name, Name: name, WorkflowID: "feature", Position: i, AutoAdvanceRequiresSignal: true}
		if name == "review" {
			step.Events.OnTurnComplete = []wf.OnTurnCompleteAction{{Type: wf.OnTurnCompleteMoveToNext}}
			reviewStep = step
		}
		require.NoError(t, steps.CreateStep(ctx, step))
	}
	owner := h.CompletionGuidance(ctx, "task", "owner", "review-turn")
	require.Contains(t, owner, "Explicit agent signal")
	require.NotContains(t, owner, "Do not call")
	peer := h.CompletionGuidance(ctx, "task", "peer", "repair")
	require.Contains(t, peer, "Another session owns this step")
	require.Contains(t, peer, "Do not call step_complete_kandev")
	task.WorkflowStepID = "analysis"
	require.NoError(t, repo.UpdateTask(ctx, task))
	require.Contains(t, h.CompletionGuidance(ctx, "task", "owner", "review-turn"), "Manual progression")
	task.WorkflowStepID = "review"
	require.NoError(t, repo.UpdateTask(ctx, task))
	reviewStep.Events.OnTurnComplete = []wf.OnTurnCompleteAction{{Type: wf.OnTurnCompleteDisablePlanMode}}
	require.NoError(t, steps.UpdateStep(ctx, reviewStep))
	cleanup := h.CompletionGuidance(ctx, "task", "owner", "review-turn")
	require.Contains(t, cleanup, "Explicit agent signal")
	require.Contains(t, cleanup, "no automatic move is configured for it")
	require.NotContains(t, cleanup, "Do not call step_complete_kandev")
}
