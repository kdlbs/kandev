package sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestSessionLaunchEnvironmentKeptRevisionFollowsTheRecord(t *testing.T) {
	ctx := context.Background()
	repo := newRepoForSessionTests(t)
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-kept", Title: "Kept"}))
	session := &models.TaskSession{ID: "session-kept", TaskID: "task-kept", State: models.TaskSessionStateWaitingForInput}
	require.NoError(t, repo.CreateTaskSession(ctx, session))
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: session.ID, SessionID: session.ID, TaskID: session.TaskID,
		AgentExecutionID: "execution-kept", Status: models.ExecutorRunningStatusRunning,
	}))

	stored, err := repo.SetSessionLaunchEnvironmentKept(ctx, session.ID, "revision-1")
	require.NoError(t, err)
	require.False(t, stored, "a session without a launch record has nothing to keep")

	_, err = repo.PutSessionLaunchEnvironment(ctx, session.ID, "execution-kept", []byte(`{"version":4}`))
	require.NoError(t, err)
	kept, err := repo.GetSessionLaunchEnvironmentKept(ctx, session.ID)
	require.NoError(t, err)
	require.Empty(t, kept)

	stored, err = repo.SetSessionLaunchEnvironmentKept(ctx, session.ID, "revision-1")
	require.NoError(t, err)
	require.True(t, stored)
	kept, err = repo.GetSessionLaunchEnvironmentKept(ctx, session.ID)
	require.NoError(t, err)
	require.Equal(t, "revision-1", kept)

	_, err = repo.SetSessionLaunchEnvironmentKept(ctx, session.ID, "")
	require.NoError(t, err)
	kept, err = repo.GetSessionLaunchEnvironmentKept(ctx, session.ID)
	require.NoError(t, err)
	require.Empty(t, kept, "an empty revision clears the choice")

	_, err = repo.SetSessionLaunchEnvironmentKept(ctx, session.ID, "revision-2")
	require.NoError(t, err)
	_, err = repo.PutSessionLaunchEnvironment(ctx, session.ID, "execution-kept", []byte(`{"version":4,"keys":{}}`))
	require.NoError(t, err)
	kept, err = repo.GetSessionLaunchEnvironmentKept(ctx, session.ID)
	require.NoError(t, err)
	require.Equal(t, "revision-2", kept,
		"a record write keeps the choice; a newly captured record has a new salt, so its revision differs")
}
