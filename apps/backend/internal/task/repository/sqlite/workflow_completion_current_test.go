package sqlite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestGetCurrentWorkflowCompletionEvaluation(t *testing.T) {
	ctx := t.Context()
	repo, task := seedTaskTransferFixture(t)

	none, err := repo.GetCurrentWorkflowCompletionEvaluation(ctx, task.ID)
	require.NoError(t, err)
	require.Nil(t, none)

	_, applied, err := repo.SaveWorkflowCompletionEvaluation(ctx, &models.WorkflowCompletionEvaluation{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID,
		StepID: task.WorkflowStepID, State: models.WorkflowCompletionStateBlocked,
		EntryID: workflowOwnerSQLiteEntry(t, repo, task.ID), PolicyUpdatedAt: time.Now().UTC(),
	}, 0)
	require.NoError(t, err)
	require.True(t, applied)
	current, err := repo.GetCurrentWorkflowCompletionEvaluation(ctx, task.ID)
	require.NoError(t, err)
	require.NotNil(t, current)

	sourceStepID := task.WorkflowStepID
	for _, stepID := range []string{"step-source-blocked", sourceStepID} {
		task.WorkflowStepID = stepID
		require.NoError(t, repo.UpdateTask(ctx, task))
		current, err = repo.GetCurrentWorkflowCompletionEvaluation(ctx, task.ID)
		require.NoError(t, err)
		require.Nil(t, current, "a move to %s starts a new visit", stepID)
	}
}
