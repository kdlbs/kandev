package service

import (
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestDeleteWorkflowStopsOnCoordinatedArchiveFailure(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := t.Context()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "archive-workspace", OwnerID: "owner", Name: "Workspace"}))
	require.NoError(t, repo.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{WorkspaceID: "archive-workspace", UserID: "maintainer", Role: "maintainer"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "archive-workflow", WorkspaceID: "archive-workspace", Name: "Workflow"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "archive-task", WorkspaceID: "archive-workspace", WorkflowID: "archive-workflow", Title: "Task"}))
	svc.SetWorkflowTaskArchiveCoordinator(NewHandoffService(repo, repo, nil, nil, nil, nil))
	_, err := repo.DB().ExecContext(ctx, `CREATE TRIGGER reject_archive BEFORE UPDATE OF archived_at ON tasks WHEN NEW.archived_at IS NOT NULL BEGIN SELECT RAISE(ABORT,'archive rejected'); END`)
	require.NoError(t, err)
	require.ErrorContains(t, svc.DeleteWorkflow(ctxAs("maintainer"), "archive-workflow"), "archive rejected")
	_, err = repo.GetWorkflow(ctx, "archive-workflow")
	require.NoError(t, err)
	task, err := repo.GetTask(ctx, "archive-task")
	require.NoError(t, err)
	require.Nil(t, task.ArchivedAt)
	_, err = repo.DB().ExecContext(ctx, `DROP TRIGGER reject_archive`)
	require.NoError(t, err)
	require.NoError(t, svc.DeleteWorkflow(ctxAs("maintainer"), "archive-workflow"))
	_, err = repo.GetWorkflow(ctx, "archive-workflow")
	require.Error(t, err)
	task, err = repo.GetTask(ctx, "archive-task")
	require.NoError(t, err)
	require.NotNil(t, task.ArchivedAt)
}
