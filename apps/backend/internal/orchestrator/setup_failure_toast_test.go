package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func publishedSessionFailureData(
	t *testing.T,
	origin string,
) map[string]interface{} {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	taskID := "task-setup-toast"
	sessionID := "session-setup-toast"
	seedSession(t, repo, taskID, sessionID, "step")
	if origin != "" {
		task, err := repo.GetTask(ctx, taskID)
		require.NoError(t, err)
		task.Origin = origin
		require.NoError(t, repo.UpdateTask(ctx, task))
	}
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	eb := &recordingEventBus{}
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.eventBus = eb
	svc.publishTaskSessionStateChanged(ctx, session.TaskID, session.ID,
		models.TaskSessionStateRunning, models.TaskSessionStateFailed, "setup failed", nil, session)
	require.Len(t, eb.events, 1)
	data, ok := eb.events[0].event.Data.(map[string]interface{})
	require.True(t, ok)
	return data
}

func TestPublishSessionFailureSuppressesToastForEnvironmentSetupOrigins(t *testing.T) {
	for _, origin := range []string{models.TaskOriginEnvironmentSetup, models.TaskOriginEnvironmentCheck} {
		t.Run(origin, func(t *testing.T) {
			data := publishedSessionFailureData(t, origin)
			require.Equal(t, true, data["suppress_toast"])
		})
	}
}

func TestPublishSessionFailureKeepsToastForOrdinaryTasks(t *testing.T) {
	data := publishedSessionFailureData(t, "")
	require.NotContains(t, data, "suppress_toast")
}
