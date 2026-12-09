package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func replayStartCreatedWithPin(
	t *testing.T, sessionState models.TaskSessionState, pin models.TaskSessionState,
) ceilingReplayResult {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "pinned-task", "pinned-session", sessionState)
	tasks := newMockTaskRepo()
	seedMockTaskState(tasks, "pinned-task", v1.TaskStateInProgress)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), tasks, &mockAgentManager{repoForExecutionLookup: repo})

	task, err := repo.GetTask(ctx, "pinned-task")
	require.NoError(t, err)
	payload := map[string]interface{}{
		metaKeySessionID:      "pinned-session",
		metaKeyAgentProfileID: "profile-1",
	}
	if pin != "" {
		payload["required_session_state"] = string(pin)
	}
	return svc.replayCeilingLaunchStartCreated(ctx, task, payload)
}

// A start_created record pinned to CREATED can never be admitted once another
// path has already started the session, because a session never re-enters
// CREATED. Replay must drop it instead of retrying on every sweep.
func TestReplayStartCreated_DropsCreatedPinWhenSessionAlreadyStarted(t *testing.T) {
	result := replayStartCreatedWithPin(t, models.TaskSessionStateWaitingForInput, models.TaskSessionStateCreated)

	require.Equal(t, ceilingReplayPermanentlyFailed, result.outcome)
	require.ErrorIs(t, result.err, executor.ErrSessionStateChangedBeforeStart)
}

// A WAITING_FOR_INPUT pin can be reached again after the current turn, so a
// mismatch against it stays retryable.
func TestReplayStartCreated_KeepsRetryForReachablePin(t *testing.T) {
	result := replayStartCreatedWithPin(t, models.TaskSessionStateCreated, models.TaskSessionStateWaitingForInput)

	require.Equal(t, ceilingReplayFailed, result.outcome)
	require.ErrorIs(t, result.err, executor.ErrSessionStateChangedBeforeStart)
}
