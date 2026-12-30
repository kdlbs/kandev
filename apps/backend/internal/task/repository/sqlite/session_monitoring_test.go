package sqlite

import (
	"context"
	"database/sql"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func exerciseSessionWatchProjection(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "watch-task", Title: "watch-task"}))
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "watch-env", TaskID: "watch-task", ExecutorType: "worktree", WorkspacePath: t.TempDir(), Status: models.TaskEnvironmentStatusReady,
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "watch-session", TaskID: "watch-task", State: models.TaskSessionStateRunning, TaskEnvironmentID: "watch-env",
	}))
	for _, row := range []*models.TaskEnvironmentRepo{
		{ID: "later", TaskEnvironmentID: "watch-env", RepositoryID: "repo", WorktreeID: "wt-later", BranchSlug: "later", WorktreeBranch: "second", Position: 1},
		{ID: "first", TaskEnvironmentID: "watch-env", RepositoryID: "repo", WorktreeID: "wt-first", BranchSlug: "first", WorktreeBranch: "first", Position: 0},
		{ID: "inactive", TaskEnvironmentID: "watch-env", RepositoryID: "repo", WorktreeID: "wt-inactive", BranchSlug: "inactive", Position: 2},
	} {
		require.NoError(t, repo.CreateTaskEnvironmentRepo(ctx, row))
	}
	_, err := repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE task_environment_repos SET status = 'deleted' WHERE id = ?`), "inactive")
	require.NoError(t, err)
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE task_environment_repos SET worktree_branch = NULL WHERE id = ?`), "later")
	require.NoError(t, err)
	full, err := repo.ListTaskSessionWorktrees(ctx, "watch-session")
	require.NoError(t, err)
	got, err := repo.ListSessionWatchWorktrees(ctx, "watch-session")
	require.NoError(t, err)
	require.Len(t, full, 2)
	require.Equal(t, []models.SessionWatchWorktree{
		{RepositoryID: full[0].RepositoryID, WorktreeBranch: full[0].WorktreeBranch},
		{RepositoryID: full[1].RepositoryID, WorktreeBranch: full[1].WorktreeBranch},
	}, got)
	require.Equal(t, "first", got[0].WorktreeBranch)
	require.Empty(t, got[1].WorktreeBranch)
	empty, err := repo.ListSessionWatchWorktrees(ctx, "missing-session")
	require.NoError(t, err)
	require.Empty(t, empty)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "watch-idle", TaskID: "watch-task", State: models.TaskSessionStateWaitingForInput,
		Metadata: map[string]interface{}{"marker": "retained"},
	}))
	fullSessions, err := repo.ListActiveTaskSessionsByTaskID(ctx, "watch-task")
	require.NoError(t, err)
	monitoring, err := repo.ListActiveSessionMonitoring(ctx, "watch-task")
	require.NoError(t, err)
	require.Len(t, monitoring, len(fullSessions))
	for i, session := range fullSessions {
		require.Equal(t, session.ID, monitoring[i].ID)
		require.Equal(t, session.TaskID, monitoring[i].TaskID)
		require.Equal(t, session.State, monitoring[i].State)
		require.True(t, session.UpdatedAt.Equal(monitoring[i].UpdatedAt))
		require.Equal(t, session.Metadata, monitoring[i].Metadata)
	}
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "watch-turn", TaskID: "watch-task", TaskSessionID: "watch-session",
	}))
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "watch-idle-lifecycle", TaskID: "watch-task", TaskSessionID: "watch-idle",
		Metadata: map[string]interface{}{models.TurnMetaKeyLifecycleOnly: true},
	}))
	ids, err := repo.ActiveTurnSessionIDs(ctx, []string{"watch-session", "watch-idle", "missing-session"})
	require.NoError(t, err)
	for _, sessionID := range []string{"watch-session", "watch-idle", "missing-session"} {
		turn, err := repo.GetActiveTurnBySessionID(ctx, sessionID)
		if err != nil {
			require.ErrorIs(t, err, sql.ErrNoRows)
		}
		require.Equal(t, turn != nil, ids[sessionID])
	}
	require.True(t, ids["watch-session"])
	require.False(t, ids["watch-idle"])
	large := make([]string, sqliteMaxHostParams+1)
	for i := range large {
		large[i] = "missing-session"
	}
	large[len(large)-1] = "watch-session"
	ids, err = repo.ActiveTurnSessionIDs(ctx, large)
	require.NoError(t, err)
	require.True(t, ids["watch-session"])
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE task_sessions SET metadata = ? WHERE id = ?`), "[]", "watch-idle")
	require.NoError(t, err)
	_, err = repo.ListActiveSessionMonitoring(ctx, "watch-task")
	require.Error(t, err)
	_, err = repo.ListActiveTaskSessionsByTaskID(ctx, "watch-task")
	require.Error(t, err)
}

func TestMonitoringProjectionWorktrees(t *testing.T) {
	exerciseSessionWatchProjection(t, newRepoForSessionTests(t))
}
