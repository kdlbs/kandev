package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.15
func TestWorktreePreparationRoot(t *testing.T) {
	exerciseWorktreePreparationRoot(t, newRepoForEntityTests(t))
}

func TestPostgresWorktreePreparationRoot(t *testing.T) {
	exerciseWorktreePreparationRoot(t, openPostgresRepo(t))
}

func exerciseWorktreePreparationRoot(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	const taskID, ownerID = "preparation-task", "preparation-owner"
	seedMaterializationClaimTask(t, repo, taskID)
	seedActiveReplacementReservation(t, repo, taskID, "preparation-env", ownerID, models.TaskSessionStateStarting, 0, false, false)
	env, err := repo.GetTaskEnvironment(ctx, "preparation-env")
	require.NoError(t, err)
	root := filepath.Join(t.TempDir(), env.TaskDirName)
	stale := *env
	stale.OwnershipGeneration++
	require.ErrorIs(t, repo.ReserveWorktreePreparationRoot(ctx, &stale, ownerID, env.TaskDirName, root), models.ErrWorkspaceReuseUnsafe)
	require.NoError(t, repo.ReserveWorktreePreparationRoot(ctx, env, ownerID, env.TaskDirName, root))
	require.NoError(t, repo.ReserveWorktreePreparationRoot(ctx, env, ownerID, env.TaskDirName, root))
	require.ErrorIs(t, repo.ClearWorktreePreparationRoot(ctx, &stale, root), models.ErrWorkspaceReuseUnsafe)
	got, err := repo.GetTaskEnvironment(ctx, env.ID)
	require.NoError(t, err)
	require.Equal(t, root, got.WorktreePreparationRoot)
	require.Empty(t, got.WorkspacePath)
	require.Empty(t, got.Repos)

	require.NoError(t, repo.UpdateTaskSessionState(ctx, ownerID, models.TaskSessionStateFailed, ""))
	released, err := repo.FailTaskEnvironmentMaterialization(ctx, ownerID)
	require.NoError(t, err)
	require.True(t, released)
	reelected, err := repo.ReelectFailedTaskEnvironmentMaterialization(ctx, env.ID, ownerID)
	require.NoError(t, err)
	require.False(t, reelected, "a recorded root is physical evidence")
	session, err := repo.GetTaskSession(ctx, ownerID)
	require.NoError(t, err)
	replacement, err := repo.ReserveTaskEnvironmentReplacement(ctx, env, session, &models.TaskEnvironment{
		TaskID: taskID, ExecutorType: env.ExecutorType, TaskDirName: env.TaskDirName,
	})
	require.NoError(t, err)
	require.NotEqual(t, env.ID, replacement.ID)
	require.NotEqual(t, env.TaskDirName, replacement.TaskDirName)
	require.Error(t, repo.ClearWorktreePreparationRoot(ctx, env, root))

	replacementRoot := filepath.Join(filepath.Dir(root), replacement.TaskDirName)
	require.NoError(t, repo.ReserveWorktreePreparationRoot(ctx, replacement, ownerID, replacement.TaskDirName, replacementRoot))
	replacement.WorkspacePath = root
	require.ErrorIs(t, repo.FinalizeTaskEnvironmentMaterialization(ctx, replacement, nil, ownerID), models.ErrWorkspaceReuseUnsafe)
	replacement.WorkspacePath = replacementRoot
	require.NoError(t, repo.FinalizeTaskEnvironmentMaterialization(ctx, replacement, nil, ownerID))
	var paths []string
	require.NoError(t, repo.ro.SelectContext(ctx, &paths, "SELECT worktree_preparation_root FROM task_environments WHERE worktree_preparation_root IS NOT NULL"))
	require.Equal(t, []string{root}, paths)
}

func TestWorktreePreparationRootRefusedReplacementKeepsFailedClaim(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := t.Context()
	const taskID, ownerID = "preparation-with-consumer", "interrupted-owner"
	seedMaterializationClaimTask(t, repo, taskID)
	env := seedActiveReplacementReservation(t, repo, taskID, "interrupted-env", ownerID, models.TaskSessionStateStarting, 0, false, false)
	require.NoError(t, repo.ReserveWorktreePreparationRoot(ctx, env, ownerID, env.TaskDirName, filepath.Join(t.TempDir(), env.TaskDirName)))
	require.NoError(t, repo.UpdateTaskSessionState(ctx, ownerID, models.TaskSessionStateFailed, "interrupted"))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "live-consumer", TaskID: taskID, TaskEnvironmentID: env.ID, State: models.TaskSessionStateRunning,
	}))
	retry := &models.TaskSession{ID: "refused-retry", TaskID: taskID, State: models.TaskSessionStateCreated}
	candidate := &models.TaskEnvironment{TaskID: taskID, ExecutorType: env.ExecutorType}
	require.ErrorIs(t, repo.CreateTaskSessionWithWorkspaceBinding(ctx, retry, candidate), models.ErrTaskEnvironmentResetRequired)
	failed, err := repo.GetTaskEnvironment(ctx, env.ID)
	require.NoError(t, err)
	require.Equal(t, models.TaskEnvironmentStatusFailed, failed.Status)
	require.Empty(t, failed.MaterializationSessionID)
	require.NotEmpty(t, failed.WorktreePreparationRoot)
	require.False(t, failed.IsRetired())
}
