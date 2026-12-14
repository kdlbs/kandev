package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// @covers AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.7
func TestRecoverSession_RetryableRecoveryGuardPreservesState(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const taskID, sessionID = "task-guard-resume", "session-guard-resume"
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)

	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.AgentProfileID = "profile1"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))

	const turnID, messageID = "turn-before-recovery", "message-before-recovery"
	startedAt := time.Now().UTC()
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: turnID, TaskSessionID: sessionID, TaskID: taskID, StartedAt: startedAt,
	}))
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: messageID, TaskSessionID: sessionID, TaskID: taskID, TurnID: turnID,
		AuthorType: models.MessageAuthorUser, Content: "work accepted before recovery",
		CreatedAt: startedAt,
	}))
	seedExecutorRunning(t, repo, sessionID, taskID, "exec-retained")

	guardErr := &agentruntime.SessionRecoveryGuardError{
		Cause: errors.New("remote owner is still being reconciled"), SessionID: sessionID, Retryable: true,
	}
	agentMgr := &mockAgentManager{
		repoForExecutionLookup:   repo,
		isAgentRunningFn:         func(context.Context, string) bool { return false },
		isAgentReadyFn:           func(context.Context, string) bool { return false },
		currentPromptExecutionID: "exec-retained",
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			return nil, guardErr
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestExecutorActor(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.turnService = &repoTurnService{repo: repo}

	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, taskID, sessionID)
	require.NoError(t, err)
	pending, err := svc.messageQueue.QueueMessageWithMetadataForSession(
		ctx, identity, "pending queue work", "", messagequeue.QueuedByAgent, false, nil,
		map[string]interface{}{"sender_task_id": "sender-task"},
	)
	require.NoError(t, err)
	beforeTask, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)

	response, err := svc.RecoverSession(ctx, taskID, sessionID, "resume")
	require.Error(t, err)
	require.Nil(t, response)
	require.True(t, agentruntime.IsRetryableSessionRecoveryGuardError(err))

	afterSession, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, afterSession.State)
	require.Empty(t, afterSession.ErrorMessage)
	afterTask, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, beforeTask.State, afterTask.State)
	require.NotEqual(t, v1.TaskStateFailed, afterTask.State)

	turns, err := repo.ListTurnsBySession(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, turns, 1)
	require.Equal(t, turnID, turns[0].ID)
	require.Nil(t, turns[0].CompletedAt)

	messages, err := repo.ListMessages(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.Equal(t, messageID, messages[0].ID)
	require.Equal(t, turnID, messages[0].TurnID)

	entries, _, err := svc.messageQueue.SnapshotSession(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, pending.ID, entries[0].ID)
	require.Equal(t, "pending queue work", entries[0].Content)
}
