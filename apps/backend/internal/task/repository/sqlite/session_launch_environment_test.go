package sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestSessionLaunchEnvironmentRecordLifecycle(t *testing.T) {
	ctx := context.Background()
	repo := newRepoForSessionTests(t)
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-launch-env", Title: "Launch env"}))
	session := &models.TaskSession{ID: "session-launch-env", TaskID: "task-launch-env", State: models.TaskSessionStateWaitingForInput}
	require.NoError(t, repo.CreateTaskSession(ctx, session))
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: session.ID, SessionID: session.ID, TaskID: session.TaskID,
		AgentExecutionID: "execution-launch-env", Status: models.ExecutorRunningStatusRunning,
	}))

	_, ok, err := repo.GetSessionLaunchEnvironment(ctx, session.ID)
	require.NoError(t, err)
	require.False(t, ok, "a session without a launch has no record")

	applied, err := repo.PutSessionLaunchEnvironment(ctx, session.ID, "execution-launch-env", []byte(`{"version":3}`))
	require.NoError(t, err)
	require.True(t, applied)
	applied, err = repo.PutSessionLaunchEnvironment(ctx, session.ID, "execution-launch-env", []byte(`{"version":3,"keys":{}}`))
	require.NoError(t, err)
	require.True(t, applied)
	record, ok, err := repo.GetSessionLaunchEnvironment(ctx, session.ID)
	require.NoError(t, err)
	require.True(t, ok)
	require.JSONEq(t, `{"version":3,"keys":{}}`, string(record), "a later launch replaces the record")

	require.NoError(t, repo.DeleteTaskSession(ctx, session))
	_, ok, err = repo.GetSessionLaunchEnvironment(ctx, session.ID)
	require.NoError(t, err)
	require.False(t, ok, "deleting the session removes its record")
}

func TestSessionLaunchEnvironmentWriteRequiresCurrentExecution(t *testing.T) {
	ctx := context.Background()
	repo := newRepoForSessionTests(t)
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-launch-owner", Title: "Launch owner"}))
	session := &models.TaskSession{ID: "session-launch-owner", TaskID: "task-launch-owner", State: models.TaskSessionStateWaitingForInput}
	require.NoError(t, repo.CreateTaskSession(ctx, session))
	upsert := func(executionID string) {
		t.Helper()
		require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
			ID: session.ID, SessionID: session.ID, TaskID: session.TaskID,
			AgentExecutionID: executionID, Status: models.ExecutorRunningStatusRunning,
		}))
	}

	upsert("execution-a")
	applied, err := repo.PutSessionLaunchEnvironment(ctx, session.ID, "execution-a", []byte(`{"execution_id":"execution-a"}`))
	require.NoError(t, err)
	require.True(t, applied)

	upsert("execution-b")
	applied, err = repo.PutSessionLaunchEnvironment(ctx, session.ID, "execution-a", []byte(`{"execution_id":"execution-a-stale"}`))
	require.NoError(t, err)
	require.False(t, applied, "a superseded execution cannot replace the latest record")
	record, ok, err := repo.GetSessionLaunchEnvironment(ctx, session.ID)
	require.NoError(t, err)
	require.True(t, ok)
	require.JSONEq(t, `{"execution_id":"execution-a"}`, string(record))

	applied, err = repo.PutSessionLaunchEnvironment(ctx, session.ID, "execution-b", []byte(`{"execution_id":"execution-b"}`))
	require.NoError(t, err)
	require.True(t, applied)
	upsert("execution-c")
	applied, err = repo.PutSessionLaunchEnvironment(ctx, session.ID, "execution-b", []byte(`{"execution_id":"execution-b-stale"}`))
	require.NoError(t, err)
	require.False(t, applied, "a late write from the prior execution cannot replace the winner")
	record, ok, err = repo.GetSessionLaunchEnvironment(ctx, session.ID)
	require.NoError(t, err)
	require.True(t, ok)
	require.JSONEq(t, `{"execution_id":"execution-b"}`, string(record))
}

func TestTaskEnvironmentResetClearsLaunchRecordsOnlyOnRequest(t *testing.T) {
	ctx := context.Background()
	repo := newRepoForSessionTests(t)
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-reset-records", Title: "Reset records"}))
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "environment-reset", TaskID: "task-reset-records", ExecutorType: string(models.ExecutorTypeLocal),
		Status: models.TaskEnvironmentStatusReady,
	}))
	record := func(sessionID, environmentID string) {
		t.Helper()
		require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
			ID: sessionID, TaskID: "task-reset-records", TaskEnvironmentID: environmentID,
			State: models.TaskSessionStateWaitingForInput,
		}))
		require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
			ID: sessionID, SessionID: sessionID, TaskID: "task-reset-records",
			AgentExecutionID: sessionID + "-execution", Status: models.ExecutorRunningStatusRunning,
		}))
		applied, err := repo.PutSessionLaunchEnvironment(ctx, sessionID, sessionID+"-execution", []byte(`{}`))
		require.NoError(t, err)
		require.True(t, applied)
	}
	record("session-reset", "environment-reset")
	record("session-other", "environment-other")

	_, err := repo.ClaimTaskEnvironmentReset(ctx, "task-reset-records", "environment-reset", 1, "reset:records")
	require.NoError(t, err)
	_, ok, err := repo.GetSessionLaunchEnvironment(ctx, "session-reset")
	require.NoError(t, err)
	require.True(t, ok, "claiming a reset that can still fail keeps the launch records")

	require.NoError(t, repo.ClearTaskEnvironmentLaunchRecords(ctx, "environment-reset"))
	_, ok, err = repo.GetSessionLaunchEnvironment(ctx, "session-reset")
	require.NoError(t, err)
	require.False(t, ok, "a reset environment's sessions lose their launch records")
	_, ok, err = repo.GetSessionLaunchEnvironment(ctx, "session-other")
	require.NoError(t, err)
	require.True(t, ok, "sessions of other environments keep their launch records")
}
