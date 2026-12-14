package sqlite

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

type workspaceSlotInventoryCAS interface {
	SetExecutorRunningWorkspaceSlotKeysIfCurrent(context.Context, string, string, time.Time, []string) (time.Time, error)
}

func TestExecutorRunningWorkspaceSlotKeysCAS(t *testing.T) {
	testExecutorRunningWorkspaceSlotKeysCAS(t, newRepoForSessionTests(t))
}
func TestPostgresExecutorRunningWorkspaceSlotKeysCAS(t *testing.T) {
	testExecutorRunningWorkspaceSlotKeysCAS(t, openPostgresRepo(t))
}
func testExecutorRunningWorkspaceSlotKeysCAS(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := t.Context()
	seedWorkspaceSlotInventoryRow(t, repo, "slot-task", "slot-session")
	row := &models.ExecutorRunning{SessionID: "slot-session", TaskID: "slot-task", AgentExecutionID: "execution", Status: "running", ResumeToken: "retained", Metadata: map[string]interface{}{"unrelated": "preserved"}}
	require.NoError(t, repo.UpsertExecutorRunning(ctx, row))
	saved, err := repo.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	writer, ok := any(repo).(workspaceSlotInventoryCAS)
	require.True(t, ok, "native inventory owner must support exact-row required-key fence")
	updated, err := writer.SetExecutorRunningWorkspaceSlotKeysIfCurrent(ctx, row.SessionID, row.AgentExecutionID, saved.UpdatedAt, []string{"TEAM_TOKEN"})
	require.NoError(t, err)
	require.False(t, updated.IsZero())
	current, err := repo.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	require.Equal(t, "preserved", current.Metadata["unrelated"])
	require.Equal(t, "running", current.Status)
	require.Equal(t, "retained", current.ResumeToken)
	require.Equal(t, `["TEAM_TOKEN"]`, current.Metadata["k8s_required_workspace_profile_env_keys"])
	_, err = writer.SetExecutorRunningWorkspaceSlotKeysIfCurrent(ctx, row.SessionID, row.AgentExecutionID, saved.UpdatedAt, []string{"STALE"})
	require.ErrorIs(t, err, models.ErrExecutionRotated)
	_, err = writer.SetExecutorRunningWorkspaceSlotKeysIfCurrent(ctx, row.SessionID, "successor", current.UpdatedAt, []string{"WRONG"})
	require.ErrorIs(t, err, models.ErrExecutionRotated)
	_, err = writer.SetExecutorRunningWorkspaceSlotKeysIfCurrent(ctx, row.SessionID, row.AgentExecutionID, current.UpdatedAt, []string{"OTHER_TOKEN"})
	require.NoError(t, err)
	union, err := repo.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	require.Equal(t, `["OTHER_TOKEN","TEAM_TOKEN"]`, union.Metadata["k8s_required_workspace_profile_env_keys"])
	require.NoError(t, repo.UpsertExecutorRunning(ctx, row))
	retained, err := repo.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	require.Equal(t, `["OTHER_TOKEN","TEAM_TOKEN"]`, retained.Metadata["k8s_required_workspace_profile_env_keys"], "stale completion must retain provenance")
	row.AgentExecutionID = "successor"
	require.NoError(t, repo.UpsertExecutorRunning(ctx, row))
	successor, err := repo.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	require.NotContains(t, successor.Metadata, "k8s_required_workspace_profile_env_keys", "provenance retention is scoped to the same execution")
}

func TestPostgresExecutorRunningWorkspaceSlotKeysRejectsChangeAfterWait(t *testing.T) {
	primary := openPostgresRepo(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	seedWorkspaceSlotInventoryRow(t, primary, "wait-slot-task", "wait-slot-session")
	require.NoError(t, primary.UpsertExecutorRunning(ctx, &models.ExecutorRunning{SessionID: "wait-slot-session", TaskID: "wait-slot-task", AgentExecutionID: "execution", Status: "running", Metadata: map[string]interface{}{"unrelated": "old"}}))
	row, err := primary.GetExecutorRunningBySessionID(ctx, "wait-slot-session")
	require.NoError(t, err)
	workerDB := openSecondPostgresConnection(t, testutil.PostgresDSNFromEnv(t), primary.db)
	worker := NewWithInitializedDB(workerDB, workerDB, nil)
	observer := openSecondPostgresConnection(t, testutil.PostgresDSNFromEnv(t), primary.db)
	var workerPID int
	require.NoError(t, workerDB.Get(&workerPID, `SELECT pg_backend_pid()`))
	holder, err := primary.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = holder.Rollback() }()
	_, err = holder.ExecContext(ctx, `SELECT id FROM executors_running WHERE session_id='wait-slot-session' FOR UPDATE`)
	require.NoError(t, err)
	done := make(chan struct{})
	var writeErr error
	go func() {
		defer close(done)
		_, writeErr = worker.SetExecutorRunningWorkspaceSlotKeysIfCurrent(ctx, row.SessionID, row.AgentExecutionID, row.UpdatedAt, []string{"TEAM_TOKEN"})
	}()
	t.Cleanup(func() { cancel(); <-done })
	require.NoError(t, waitForPostgresLock(ctx, observer, workerPID, done))
	_, err = holder.ExecContext(ctx, `UPDATE executors_running SET metadata='{"unrelated":"new"}',updated_at=$1 WHERE session_id='wait-slot-session'`, time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, holder.Commit())
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.ErrorIs(t, writeErr, models.ErrExecutionRotated)
	current, err := primary.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	require.Equal(t, "new", current.Metadata["unrelated"])
	require.NotContains(t, current.Metadata, "k8s_required_workspace_profile_env_keys")
	_, err = worker.SetExecutorRunningWorkspaceSlotKeysIfCurrent(ctx, row.SessionID, row.AgentExecutionID, current.UpdatedAt, []string{"TEAM_TOKEN"})
	require.NoError(t, err)
	current, err = primary.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	require.Equal(t, "new", current.Metadata["unrelated"])
	require.Equal(t, `["TEAM_TOKEN"]`, current.Metadata["k8s_required_workspace_profile_env_keys"])
}

func seedWorkspaceSlotInventoryRow(t *testing.T, repo *Repository, taskID, sessionID string) {
	t.Helper()
	ctx := t.Context()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "workspace-" + taskID, Name: "Slot inventory"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: "workspace-" + taskID, Title: "Slot inventory"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID, State: models.TaskSessionStateRunning}))
}
