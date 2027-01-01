package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func TestAutoStartDeniedPromptIsNotSentOrClaimed(t *testing.T) {
	const taskID, sessionID = "task-denied", "session-denied"
	denied := errors.New("prompt permission denied")
	setup := func(t *testing.T, passthrough bool) (*Service, *mockAgentManager, *models.TaskSession) {
		t.Helper()
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
		seedExecutorRunning(t, repo, sessionID, taskID, "execution-denied")
		manager := &mockAgentManager{isAgentRunning: true, isPassthrough: passthrough, repoForExecutionLookup: repo}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
		svc.turnService = &repoTurnService{repo: repo}
		svc.SetTaskPromptChecker(func(_ context.Context, gotTask, gotSession string) error {
			require.Equal(t, taskID, gotTask)
			require.Equal(t, sessionID, gotSession)
			return denied
		})
		session, err := repo.GetTaskSession(t.Context(), sessionID)
		require.NoError(t, err)
		return svc, manager, session
	}

	t.Run("agent prompt keeps the queued handoff", func(t *testing.T) {
		svc, manager, session := setup(t, false)
		messages := &mockMessageCreator{}
		svc.messageCreator = messages
		_, err := svc.messageQueue.QueueMessage(
			t.Context(), sessionID, taskID, "handoff", "", messagequeue.QueuedByUser, false, nil,
		)
		require.NoError(t, err)

		step := &wfmodels.WorkflowStep{ID: "step-review", WorkflowID: "wf1", Name: "Review"}
		err = svc.autoStartStepPrompt(t.Context(), taskID, session, step, "Review it", false, true, nil)

		require.ErrorIs(t, err, denied)
		require.Empty(t, manager.capturedPrompts)
		require.Empty(t, messages.userMessages)
		require.Equal(t, 1, svc.messageQueue.GetStatus(t.Context(), sessionID).Count)
	})

	t.Run("passthrough prompt starts no turn", func(t *testing.T) {
		svc, manager, session := setup(t, true)

		err := svc.autoStartPassthroughPrompt(t.Context(), taskID, session, "Review", "Review it")

		require.ErrorIs(t, err, denied)
		require.Empty(t, manager.passthroughStdinCalls)
		turn, err := svc.turnService.GetActiveTurn(t.Context(), sessionID)
		require.NoError(t, err)
		require.Nil(t, turn)
	})
}
