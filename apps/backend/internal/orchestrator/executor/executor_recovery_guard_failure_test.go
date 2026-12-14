package executor

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestTransitionLaunchFailureRetryableRecoveryGuardPreservesSessionState(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-1"] = &models.TaskSession{
		ID: "session-1", TaskID: "task-1", State: models.TaskSessionStateWaitingForInput,
	}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	guardErr := &agentruntime.SessionRecoveryGuardError{
		Cause: errors.New("remote owner is still being reconciled"), SessionID: "session-1", Retryable: true,
	}

	changed, stamp, err := exec.transitionLaunchFailure(
		context.Background(), "task-1", "session-1", "repo-1", "task-repo-1", guardErr, nil,
	)
	require.ErrorIs(t, err, guardErr)
	require.False(t, changed)
	require.Empty(t, stamp)
	require.NotNil(t, err)

	session, loadErr := repo.GetTaskSession(context.Background(), "session-1")
	require.NoError(t, loadErr)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	_, found := models.LoadLastAgentError(session.Metadata)
	require.False(t, found, "a retryable guard refusal must not persist terminal launch error metadata")
}
