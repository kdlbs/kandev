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

	_, ok, err := repo.GetSessionLaunchEnvironment(ctx, session.ID)
	require.NoError(t, err)
	require.False(t, ok, "a session without a launch has no record")

	require.NoError(t, repo.PutSessionLaunchEnvironment(ctx, session.ID, []byte(`{"version":1}`)))
	require.NoError(t, repo.PutSessionLaunchEnvironment(ctx, session.ID, []byte(`{"version":1,"keys":{}}`)))
	record, ok, err := repo.GetSessionLaunchEnvironment(ctx, session.ID)
	require.NoError(t, err)
	require.True(t, ok)
	require.JSONEq(t, `{"version":1,"keys":{}}`, string(record), "a later launch replaces the record")

	require.NoError(t, repo.DeleteTaskSession(ctx, session))
	_, ok, err = repo.GetSessionLaunchEnvironment(ctx, session.ID)
	require.NoError(t, err)
	require.False(t, ok, "deleting the session removes its record")
}

func TestDeleteTaskLaunchEnvironmentsClearsOnlyThatTask(t *testing.T) {
	ctx := context.Background()
	repo := newRepoForSessionTests(t)
	for _, id := range []string{"task-reset", "task-other"} {
		require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: id, Title: id}))
		session := &models.TaskSession{ID: "session-" + id, TaskID: id, State: models.TaskSessionStateWaitingForInput}
		require.NoError(t, repo.CreateTaskSession(ctx, session))
		require.NoError(t, repo.PutSessionLaunchEnvironment(ctx, session.ID, []byte(`{"version":1}`)))
	}

	require.NoError(t, repo.DeleteTaskLaunchEnvironments(ctx, "task-reset"))

	_, ok, err := repo.GetSessionLaunchEnvironment(ctx, "session-task-reset")
	require.NoError(t, err)
	require.False(t, ok, "the reset task's session record is removed")
	_, ok, err = repo.GetSessionLaunchEnvironment(ctx, "session-task-other")
	require.NoError(t, err)
	require.True(t, ok, "other tasks keep their records")
}
