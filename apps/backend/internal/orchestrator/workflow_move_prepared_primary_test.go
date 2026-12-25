package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5, 006.6: a workspace-only
// prepared primary waiting for its start-when-unblocked launch is not a
// current session for a move. The entry is the task's first start, so the
// preview reports no source session (the dialog hides Mode) and the task
// service refuses a session mode before the move.
func TestMoveEntryAwaitsFirstStart_PreparedPrimaryIsNotACurrentSession(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s-prepared", "step1")
	session, err := repo.GetTaskSession(ctx, "s-prepared")
	require.NoError(t, err)
	session.State = models.TaskSessionStateCreated
	session.AgentProfileID = "profile-a"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	require.NoError(t, repo.SetSessionPrimary(ctx, session.ID))
	session, err = repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)

	getter := newMockStepGetter()
	getter.steps["step1"] = &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1", Position: 0}
	getter.steps["step2"] = &wfmodels.WorkflowStep{ID: "step2", WorkflowID: "wf1", Position: 1,
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}}}
	svc := createTestServiceWithAgent(repo, getter, newMockTaskRepo(), &mockAgentManager{})
	task, err := repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	require.False(t, svc.MoveEntryAwaitsFirstStart(ctx, task, session), "a prepared primary without a pending start is current")

	require.NoError(t, repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyDeferredLaunch, map[string]interface{}{
		"intent": "start", models.DeferredLaunchStartWhenUnblockedKey: true,
	}))
	task, err = repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	require.True(t, svc.MoveEntryAwaitsFirstStart(ctx, task, session))

	preview, err := svc.PreviewWorkflowMove(ctx, WorkflowMovePreviewRequest{TaskID: "t1", WorkflowID: "wf1", WorkflowStepID: "step2"})
	require.NoError(t, err)
	require.Empty(t, preview.SourceSessionID, "the preview offered the prepared primary as the current session")
}
