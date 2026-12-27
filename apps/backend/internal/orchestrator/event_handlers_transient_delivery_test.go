package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestTransientRetryPreservesSavedMessageThroughDynamicFallback(t *testing.T) {
	ctx := context.Background()
	const (
		taskID      = "task-transient-dynamic-delivery"
		sessionID   = "session-transient-dynamic-delivery"
		executionID = "execution-transient-dynamic-delivery"
		messageID   = "saved-transient-fallback-instruction"
	)

	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.AgentProfileID = "dynamic-profile"
	session.ExecutionProfileID = "candidate-a"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))

	manager := &mockAgentManager{
		repoForExecutionLookup:   repo,
		isAgentRunning:           true,
		currentPromptExecutionID: executionID,
		isAgentReadyFn:           func(context.Context, string) bool { return true },
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			return &executor.LaunchAgentResponse{AgentExecutionID: "dynamic-delivery-successor"}, nil
		},
	}
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, manager)
	svc.turnService = &repoTurnService{repo: repo}
	messageCreator := &mockMessageCreator{
		idempotentUserMessages: map[string]struct{}{messageID: {}},
		userMessageStatuses:    map[string]string{messageID: models.MessageDeliveryStatusBlocked},
	}
	svc.messageCreator = messageCreator
	t.Cleanup(svc.cancelAllTransientRetries)
	svc.lastTurnPrompt.Store(sessionID, capturedPrompt{
		text: "Continue with the saved instruction", deliveryMessageID: messageID,
	})
	svc.transientRetries.Store(sessionID, &transientRetryEntry{attempt: 1, cancel: func() {}})

	svc.retryTransientPrompt(ctx, taskID, sessionID, "")

	cachedValue, ok := svc.lastTurnPrompt.Load(sessionID)
	require.True(t, ok, "the accepted retry should remain available for dynamic fallback")
	cachedPrompt := cachedValue.(capturedPrompt)
	require.Equal(t, messageID, cachedPrompt.deliveryMessageID,
		"transient retry must preserve the exact saved message identity in its replay cache")

	activeTurn, err := svc.turnService.GetActiveTurn(ctx, sessionID)
	require.NoError(t, err)
	if activeTurn != nil {
		require.NoError(t, svc.turnService.CompleteTurn(ctx, activeTurn.ID))
	}
	require.NoError(t, repo.DeleteExecutorRunningBySessionID(ctx, sessionID))
	session, err = repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, repo.UpdateTaskSession(ctx, session))

	fallbackPrompt, ok := svc.dynamicRelaunchPrompt(ctx, sessionID)
	require.True(t, ok)
	require.Equal(t, messageID, fallbackPrompt.deliveryMessageID)
	_, err = svc.startDynamicRelaunchCreatedSession(ctx, taskID, session, fallbackPrompt)
	require.NoError(t, err)
	manager.mu.Lock()
	completed := manager.initialPromptCompletedCallback
	manager.mu.Unlock()
	require.NotNil(t, completed)
	completed()

	messageCreator.mu.Lock()
	status := messageCreator.userMessageStatuses[messageID]
	messageCreator.mu.Unlock()
	require.Equal(t, models.MessageDeliveryStatusDelivered, status,
		"the successful fallback must settle the exact message that survived transient retry")
}
