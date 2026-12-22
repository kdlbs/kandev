package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type failedBootstrapTurnRepository interface {
	ListTurnsBySession(context.Context, string) ([]*models.Turn, error)
	ListMessages(context.Context, string) ([]*models.Message, error)
}

func assertFailedBootstrapTurnSettled(t *testing.T, repo failedBootstrapTurnRepository, sessionID, turnID string) {
	t.Helper()
	turns, err := repo.ListTurnsBySession(context.Background(), sessionID)
	require.NoError(t, err)
	require.Len(t, turns, 1)
	require.Equal(t, turnID, turns[0].ID)
	require.NotNil(t, turns[0].CompletedAt, "bootstrap failure must settle the user turn")
	require.Equal(t, true, turns[0].Metadata[models.TurnMetaKeyErrorTerminated])
	require.Equal(t, "none", turns[0].Metadata[models.TurnMetaKeyReplyOutcome])

	messages, err := repo.ListMessages(context.Background(), sessionID)
	require.NoError(t, err)
	require.Len(t, messages, 2, "bootstrap status and user prompt share the failed turn")
	var statusCount, userPromptCount int
	for _, message := range messages {
		require.Equal(t, turnID, message.TurnID)
		if message.Type == models.MessageTypeStatus {
			statusCount++
			require.Contains(t, message.Content, "Agent startup failed:")
		}
		if message.AuthorType == models.MessageAuthorUser && message.Type == models.MessageTypeMessage {
			userPromptCount++
		}
	}
	require.Equal(t, 1, statusCount)
	require.Equal(t, 1, userPromptCount)
}

func TestHandleLaunchFailedCompletesActiveBootstrapTurnWithoutEmptyReply(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateStarting)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	messageCreator := newServiceBackedMessageCreator(repo)
	svc.messageCreator = messageCreator
	svc.turnService = messageCreator.svc

	turnID := svc.startTurnForSession(ctx, "session1")
	require.NotEmpty(t, turnID)
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID:            "failed-initial-prompt",
		TaskSessionID: "session1",
		TaskID:        "task1",
		TurnID:        turnID,
		AuthorType:    models.MessageAuthorUser,
		Type:          models.MessageTypeMessage,
		Content:       "/slow 8s",
	}))
	lastError := models.LastAgentError{
		Message:    "The agent could not start.",
		Scope:      models.ErrorScopeSession,
		Phase:      models.LaunchErrorPhaseBootstrap,
		Code:       models.LaunchErrorCategoryGenericLaunchFailure,
		StampValue: "failed-start-1",
	}
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "session1", models.SessionMetaKeyLastAgentError, lastError))

	ctx = withBootstrapFailureTurnID(ctx, turnID)
	svc.handleLaunchFailed(ctx, "task1", "session1", "execution1", errors.New("mock ACP initialization failed"))
	assertFailedBootstrapTurnSettled(t, repo, "session1", turnID)
}

func TestStartCreatedSessionLaunchFailureCompletesBootstrapTurnWithoutEmptyReply(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateCreated)
	launchErr := errors.New("environment preparation failed before agent attachment")
	agentMgr := &mockAgentManager{
		launchAgentFunc: func(launchCtx context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			require.NotEmpty(t, req.TurnID, "failed initial prompt must own a turn before launch")
			require.NoError(t, repo.CreateMessage(launchCtx, &models.Message{
				ID:            "failed-initial-prompt",
				TaskSessionID: req.SessionID,
				TaskID:        req.TaskID,
				TurnID:        req.TurnID,
				AuthorType:    models.MessageAuthorUser,
				Type:          models.MessageTypeMessage,
				Content:       "Start the agent and inspect the task.",
			}))
			return nil, launchErr
		},
	}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{
		ID:          "task1",
		Title:       "Test Task",
		Description: "start the task",
		State:       v1.TaskStateInProgress,
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)
	messageCreator := newServiceBackedMessageCreator(repo)
	svc.messageCreator = messageCreator
	svc.turnService = messageCreator.svc
	svc.executor.SetOnSessionStateTransition(svc.transitionTaskSessionState)
	svc.executor.SetOnLaunchFailed(svc.handleLaunchFailed)

	_, err := svc.StartCreatedSession(ctx, "task1", "session1", "profile1", "Start the agent and inspect the task.", true, false, true, nil, nil)
	require.ErrorIs(t, err, launchErr)

	turns, err := repo.ListTurnsBySession(ctx, "session1")
	require.NoError(t, err)
	require.Len(t, turns, 1)
	assertFailedBootstrapTurnSettled(t, repo, "session1", turns[0].ID)
}
