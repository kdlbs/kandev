package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestBootstrapFailureReplayCannotSettleSuccessorTurn(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateStarting)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	creator := newServiceBackedMessageCreator(repo)
	svc.messageCreator = creator
	svc.turnService = creator.svc

	failedTurnID := svc.startTurnForSession(ctx, "session1")
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "failed-prompt", TaskSessionID: "session1", TaskID: "task1", TurnID: failedTurnID,
		AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage, Content: "Inspect the task",
	}))
	failure := failedBootstrapReplayError()
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "session1", models.SessionMetaKeyLastAgentError, failure))
	ctx = withBootstrapFailureTurnID(ctx, failedTurnID)
	svc.handleLaunchFailed(ctx, "task1", "session1", "execution1", errors.New("mock ACP initialization failed"))

	successorID := svc.startTurnForSession(ctx, "session1")
	require.NotEqual(t, failedTurnID, successorID)
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "successor-prompt", TaskSessionID: "session1", TaskID: "task1", TurnID: successorID,
		AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage, Content: "Review the next change",
	}))
	require.NoError(t, svc.persistBootstrapFailureMessage(ctx, "task1", "session1", "execution1", failure))

	assertSuccessorTurnStillActive(t, svc, repo, "session1", successorID)
	failedTurn, err := repo.GetTurn(ctx, failedTurnID)
	require.NoError(t, err)
	require.NotNil(t, failedTurn.CompletedAt)
	require.Equal(t, true, failedTurn.Metadata[models.TurnMetaKeyErrorTerminated])
}

func TestLegacyLaunchFailureReplayCannotAdoptSuccessorTurn(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateFailed)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	creator := newServiceBackedMessageCreator(repo)
	svc.messageCreator = creator
	svc.turnService = creator.svc
	failure := failedBootstrapReplayError()
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "session1", models.SessionMetaKeyLastAgentError, failure))

	failedTurnID := svc.startTurnForSession(ctx, "session1")
	messageID := recoveryStatusMessageID("session1", failure.Stamp())
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: messageID, TaskSessionID: "session1", TaskID: "task1", TurnID: failedTurnID,
		AuthorType: models.MessageAuthorAgent, AuthorID: "execution1", Type: models.MessageTypeStatus,
		Content:  "Agent startup failed: The agent could not start.",
		Metadata: map[string]interface{}{"error_stamp": failure.Stamp()},
	}))
	svc.completeFailedLaunchTurnIfCurrent(ctx, "session1", failedTurnID)

	successorID := svc.startTurnForSession(ctx, "session1")
	require.NotEqual(t, failedTurnID, successorID)
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "successor-prompt", TaskSessionID: "session1", TaskID: "task1", TurnID: successorID,
		AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage, Content: "Review the next change",
	}))

	svc.handleLaunchFailed(ctx, "task1", "session1", "execution1", errors.New("mock ACP initialization failed"))

	assertSuccessorTurnStillActive(t, svc, repo, "session1", successorID)
	storedSession, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	storedFailure, ok := models.LoadLastAgentError(storedSession.Metadata)
	require.True(t, ok)
	require.Empty(t, storedFailure.TurnID, "legacy replay must not claim ownership of the successor turn")
}

func TestDelayedBootstrapFailureRepairCannotSettleSuccessorTurn(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	session, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	session.State = models.TaskSessionStateStarting
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	seedExecutorRunning(t, repo, "session1", "task1", "execution1")

	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	creator := &failOnceBootstrapMessageCreator{
		serviceBackedMessageCreator: newServiceBackedMessageCreator(repo),
		err:                         errors.New("transcript temporarily unavailable"),
	}
	svc.messageCreator = creator
	svc.turnService = creator.svc
	failedTurnID := svc.startTurnForSession(ctx, "session1")
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "failed-prompt", TaskSessionID: "session1", TaskID: "task1", TurnID: failedTurnID,
		AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage, Content: "Inspect the task",
	}))
	failure := failedBootstrapReplayError()

	changed, state, transitionErr := svc.transitionBootstrapFailure(
		ctx, "task1", "session1", "execution1", models.TaskSessionStateStarting, "", "", failure,
	)
	require.Error(t, transitionErr)
	require.True(t, changed)
	require.Equal(t, models.TaskSessionStateFailed, state)
	storedSession, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	storedFailure, ok := models.LoadLastAgentError(storedSession.Metadata)
	require.True(t, ok)
	require.Equal(t, failedTurnID, storedFailure.TurnID, "accepted failure must retain the turn owner before history repair")

	svc.completeFailedLaunchTurnIfCurrent(ctx, "session1", failedTurnID)
	successorID := svc.startTurnForSession(ctx, "session1")
	require.NotEqual(t, failedTurnID, successorID)
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "successor-prompt", TaskSessionID: "session1", TaskID: "task1", TurnID: successorID,
		AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage, Content: "Review the next change",
	}))
	require.NoError(t, svc.persistBootstrapFailureMessage(ctx, "task1", "session1", "execution1", failure))

	assertSuccessorTurnStillActive(t, svc, repo, "session1", successorID)
	messages, err := repo.ListMessages(ctx, "session1")
	require.NoError(t, err)
	var recoveredStatus *models.Message
	for _, message := range messages {
		if message.Type == models.MessageTypeStatus {
			recoveredStatus = message
		}
	}
	require.NotNil(t, recoveredStatus)
	require.Equal(t, failedTurnID, recoveredStatus.TurnID, "repair must attach status to the failed attempt's turn")
}

func TestUnownedBootstrapFailureRepairCannotAdoptSuccessorTurn(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateFailed)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	creator := newServiceBackedMessageCreator(repo)
	svc.messageCreator = creator
	svc.turnService = creator.svc
	failure := failedBootstrapReplayError()
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "session1", models.SessionMetaKeyLastAgentError, failure))

	successorID := svc.startTurnForSession(ctx, "session1")
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "successor-prompt", TaskSessionID: "session1", TaskID: "task1", TurnID: successorID,
		AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage, Content: "Review the next change",
	}))

	err := svc.persistBootstrapFailureMessage(ctx, "task1", "session1", "execution1", failure)
	require.Error(t, err, "legacy failure metadata cannot prove ownership of the active turn")
	assertSuccessorTurnStillActive(t, svc, repo, "session1", successorID)
	messages, err := repo.ListMessages(ctx, "session1")
	require.NoError(t, err)
	require.Len(t, messages, 1, "an unowned repair must not attach a status to the successor")
	require.Equal(t, "successor-prompt", messages[0].ID)
}

func TestIdentifiedBootstrapFailureRepairPersistsWithoutAdoptingSuccessorTurn(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateFailed)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	creator := newServiceBackedMessageCreator(repo)
	svc.messageCreator = creator
	svc.turnService = creator.svc
	failure := failedBootstrapReplayError()
	failure.AgentExecutionID = "execution1"
	failure.ExecutionID = "execution1"
	failure.AttemptID = "resume-attempt-1"
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "session1", models.SessionMetaKeyLastAgentError, failure))

	successorID := svc.startTurnForSession(ctx, "session1")
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "successor-prompt", TaskSessionID: "session1", TaskID: "task1", TurnID: successorID,
		AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage, Content: "Review the next change",
	}))

	require.NoError(t, svc.persistBootstrapFailureMessage(ctx, "task1", "session1", "execution1", failure))

	assertSuccessorTurnStillActive(t, svc, repo, "session1", successorID)
	messages, err := repo.ListMessages(ctx, "session1")
	require.NoError(t, err)
	require.Len(t, messages, 2, "an identified failure must remain in session history")
	var recoveredStatus *models.Message
	for _, message := range messages {
		if message.Type == models.MessageTypeStatus {
			recoveredStatus = message
		}
	}
	require.NotNil(t, recoveredStatus)
	require.NotEmpty(t, recoveredStatus.TurnID, "session history requires a lifecycle turn")
	require.NotEqual(t, successorID, recoveredStatus.TurnID, "an unowned failure must not claim the successor turn")
	lifecycleTurn, err := repo.GetTurn(ctx, recoveredStatus.TurnID)
	require.NoError(t, err)
	require.NotNil(t, lifecycleTurn.CompletedAt)
	require.Equal(t, true, lifecycleTurn.Metadata[models.TurnMetaKeyLifecycleOnly])
}

func TestBootstrapFailureWithNoActiveTurnRecordsItsLazyTurnOwner(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateStarting)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	creator := newServiceBackedMessageCreator(repo)
	svc.messageCreator = creator
	svc.turnService = creator.svc
	failure := failedBootstrapReplayError()
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "session1", models.SessionMetaKeyLastAgentError, failure))

	svc.handleLaunchFailed(ctx, "task1", "session1", "execution1", errors.New("mock ACP initialization failed"))
	failedSession, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	storedFailure, ok := models.LoadLastAgentError(failedSession.Metadata)
	require.True(t, ok)
	require.NotEmpty(t, storedFailure.TurnID, "lazy status turn must be recorded before history can be repaired")
	turns, err := repo.ListTurnsBySession(ctx, "session1")
	require.NoError(t, err)
	require.Len(t, turns, 1)
	require.Equal(t, storedFailure.TurnID, turns[0].ID)
	require.NotNil(t, turns[0].CompletedAt)
	require.Equal(t, true, turns[0].Metadata[models.TurnMetaKeyErrorTerminated])
	require.Equal(t, "none", turns[0].Metadata[models.TurnMetaKeyReplyOutcome])
	messages, err := repo.ListMessages(ctx, "session1")
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.Equal(t, storedFailure.TurnID, messages[0].TurnID)
	require.Equal(t, models.MessageTypeStatus, messages[0].Type)
	require.Contains(t, messages[0].Content, "Agent startup failed:")

	successorID := svc.startTurnForSession(ctx, "session1")
	require.NotEqual(t, storedFailure.TurnID, successorID)
	require.NoError(t, svc.persistBootstrapFailureMessage(ctx, "task1", "session1", "execution1", failure))
	assertSuccessorTurnStillActive(t, svc, repo, "session1", successorID)
}

func failedBootstrapReplayError() models.LastAgentError {
	return models.LastAgentError{
		Message:    "The agent could not start.",
		Scope:      models.ErrorScopeSession,
		Phase:      models.LaunchErrorPhaseBootstrap,
		Code:       models.LaunchErrorCategoryGenericLaunchFailure,
		StampValue: "failed-start-replay",
	}
}

func assertSuccessorTurnStillActive(
	t *testing.T,
	svc *Service,
	repo failedBootstrapTurnRepository,
	sessionID, successorID string,
) {
	t.Helper()
	activeID, err := svc.peekActiveTurnID(context.Background(), sessionID)
	require.NoError(t, err)
	require.Equal(t, successorID, activeID)
	turns, err := repo.ListTurnsBySession(context.Background(), sessionID)
	require.NoError(t, err)
	for _, turn := range turns {
		if turn.ID == successorID {
			require.Nil(t, turn.CompletedAt)
			require.NotEqual(t, true, turn.Metadata[models.TurnMetaKeyErrorTerminated])
			require.NotEqual(t, "none", turn.Metadata[models.TurnMetaKeyReplyOutcome])
		}
	}
}
