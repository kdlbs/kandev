package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestDynamicRelaunchPromptKeepsExactSavedMessageID(t *testing.T) {
	ctx := context.Background()
	const (
		taskID    = "task-dynamic-message-identity"
		sessionID = "session-dynamic-message-identity"
	)
	repo := setupTestRepo(t)
	seedSession(t, repo, taskID, sessionID, "")
	turnService := &repoTurnService{repo: repo}
	turn, err := turnService.StartTurn(ctx, sessionID)
	require.NoError(t, err)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, &mockAgentManager{})
	svc.messageQueue = newSQLiteQueueForTaskRepo(t, repo)
	base := time.Now().UTC()
	for index, messageID := range []string{"saved-instruction-first", "saved-instruction-second"} {
		require.NoError(t, repo.CreateMessage(ctx, &models.Message{
			ID: messageID, TaskID: taskID, TaskSessionID: sessionID, TurnID: turn.ID,
			AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage,
			Content: "Continue with the request", CreatedAt: base.Add(time.Duration(index) * time.Second),
		}))
	}
	_, err = svc.messageQueue.QueueMessageWithMetadata(
		ctx, sessionID, taskID, "queued request", "", "", false, nil,
		map[string]interface{}{messagequeue.MetadataDurableTranscriptMessageID: "saved-instruction-second"},
	)
	require.NoError(t, err)

	prompt, ok := svc.dynamicRelaunchPrompt(ctx, sessionID)
	require.True(t, ok)
	require.Equal(t, "Continue with the request", prompt.text)
	require.Equal(t, "saved-instruction-first", prompt.deliveryMessageID,
		"cold reconstruction must return the selected transcript row's ID, not infer by text")

	svc.lastTurnPrompt.Store(sessionID, capturedPrompt{
		text: "Continue with the request", deliveryMessageID: "saved-instruction-second",
	})
	prompt, ok = svc.dynamicRelaunchPrompt(ctx, sessionID)
	require.True(t, ok)
	require.Equal(t, "saved-instruction-second", prompt.deliveryMessageID,
		"the accepted prompt cache keeps its exact saved-message identity")
}

func TestAutomaticRelaunchSettlesFailedTurn(t *testing.T) {
	ctx := context.Background()
	const (
		taskID      = "task-dynamic-failed-turn"
		sessionID   = "session-dynamic-failed-turn"
		executionID = "execution-dynamic-failed-turn"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateRunning)
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	manager := &mockAgentManager{}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, manager)
	svc.turnService = &repoTurnService{repo: repo}
	failedTurn, err := svc.turnService.StartTurn(ctx, sessionID)
	require.NoError(t, err)
	svc.lastTurnPrompt.Store(sessionID, capturedPrompt{text: "retry this request"})

	_, _, _, _, ok := svc.prepareDynamicRelaunchAfterFailure(ctx, watcher.AgentEventData{
		TaskID: taskID, SessionID: sessionID, AgentExecutionID: executionID, TurnID: failedTurn.ID,
	}, launchOriginAutomatic)
	require.True(t, ok, "an owned pre-result failure should prepare its fallback")

	stored, err := repo.GetTurn(ctx, failedTurn.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.CompletedAt)
	require.Equal(t, true, stored.Metadata[models.TurnMetaKeyErrorTerminated],
		"the failed predecessor completion must carry the gateway suppression marker")
	active, err := svc.turnService.GetActiveTurn(ctx, sessionID)
	require.NoError(t, err)
	require.Nil(t, active)

	successor, err := svc.turnService.StartTurn(ctx, sessionID)
	require.NoError(t, err)
	storedSuccessor, err := repo.GetTurn(ctx, successor.ID)
	require.NoError(t, err)
	require.NotContains(t, storedSuccessor.Metadata, models.TurnMetaKeyErrorTerminated,
		"the normal successor turn must not inherit the predecessor's error marker")
}

func TestDynamicRelaunchDoesNotSettleAStaleTurn(t *testing.T) {
	ctx := context.Background()
	const (
		taskID      = "task-dynamic-stale-turn"
		sessionID   = "session-dynamic-stale-turn"
		executionID = "execution-dynamic-stale-turn"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateRunning)
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	manager := &mockAgentManager{}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, manager)
	svc.turnService = &repoTurnService{repo: repo}
	activeTurn, err := svc.turnService.StartTurn(ctx, sessionID)
	require.NoError(t, err)
	svc.lastTurnPrompt.Store(sessionID, capturedPrompt{text: "retry this request"})

	_, _, _, _, ok := svc.prepareDynamicRelaunchAfterFailure(ctx, watcher.AgentEventData{
		TaskID: taskID, SessionID: sessionID, AgentExecutionID: executionID, TurnID: "stale-turn-id",
	}, launchOriginAutomatic)
	require.False(t, ok)
	require.Empty(t, manager.stopAgentWithReasonArgs,
		"a stale failure callback must be rejected before predecessor teardown")
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateRunning, session.State)
	stillActive, err := svc.turnService.GetActiveTurn(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, activeTurn.ID, stillActive.ID)
}

func TestDynamicRelaunchMarksSavedMessageDeliveredAfterPromptCompletion(t *testing.T) {
	ctx := context.Background()
	const (
		taskID    = "task-dynamic-delivered-message"
		sessionID = "session-dynamic-delivered-message"
		messageID = "saved-fallback-instruction"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateCreated)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.AgentProfileID = "dynamic-profile"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	manager := &mockAgentManager{
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			return &executor.LaunchAgentResponse{AgentExecutionID: "dynamic-delivery-successor"}, nil
		},
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, manager)
	messageCreator := &mockMessageCreator{
		idempotentUserMessages: map[string]struct{}{messageID: struct{}{}},
		userMessageStatuses:    map[string]string{messageID: models.MessageDeliveryStatusBlocked},
	}
	svc.messageCreator = messageCreator

	execution, err := svc.startDynamicRelaunchCreatedSession(ctx, taskID, session,
		capturedPrompt{text: "Continue with the request", deliveryMessageID: messageID})
	require.NoError(t, err)
	require.NotNil(t, execution)
	messageCreator.mu.Lock()
	status := messageCreator.userMessageStatuses[messageID]
	messageCreator.mu.Unlock()
	require.Equal(t, models.MessageDeliveryStatusBlocked, status, "launch alone does not confirm delivery")

	manager.mu.Lock()
	accepted := manager.initialPromptDispatchCallback
	completed := manager.initialPromptCompletedCallback
	manager.mu.Unlock()
	require.NotNil(t, accepted, "initial prompt acceptance callback is required")
	require.NotNil(t, completed, "initial prompt completion callback is required")
	accepted()
	messageCreator.mu.Lock()
	status = messageCreator.userMessageStatuses[messageID]
	messageCreator.mu.Unlock()
	require.Equal(t, models.MessageDeliveryStatusBlocked, status,
		"dispatch acceptance must not clear the warning before the prompt completes")

	completed()
	messageCreator.mu.Lock()
	status = messageCreator.userMessageStatuses[messageID]
	messageCreator.mu.Unlock()
	require.Equal(t, models.MessageDeliveryStatusDelivered, status)

	completed()
	messageCreator.mu.Lock()
	status = messageCreator.userMessageStatuses[messageID]
	messageCreator.mu.Unlock()
	require.Equal(t, models.MessageDeliveryStatusDelivered, status,
		"a duplicate callback must preserve the accepted original message identity")
}

func TestDynamicRelaunchCreatedSessionPreservesDirectPromptInWorkflowStep(t *testing.T) {
	const directPrompt = "Saved instruction: keep the API response backward compatible."
	tests := []struct {
		name         string
		stepPrompt   string
		workflowText string
	}{
		{
			name:         "workflow step includes task prompt placeholder",
			stepPrompt:   "Follow the workflow rules, then handle the request:\n{{task_prompt}}",
			workflowText: "Follow the workflow rules, then handle the request:",
		},
		{
			name:         "workflow step replaces task prompt",
			stepPrompt:   "Follow the workflow rules and finish the current review.",
			workflowText: "Follow the workflow rules and finish the current review.",
		},
	}
	for index, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			taskID := fmt.Sprintf("task-dynamic-direct-prompt-%d", index)
			sessionID := fmt.Sprintf("session-dynamic-direct-prompt-%d", index)
			stepID := fmt.Sprintf("step-dynamic-direct-prompt-%d", index)
			repo := setupTestRepo(t)
			seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateCreated)
			task, err := repo.GetTask(ctx, taskID)
			require.NoError(t, err)
			task.WorkflowStepID = stepID
			task.Description = "This unrelated task description must not replace the saved instruction."
			require.NoError(t, repo.UpdateTask(ctx, task))
			session, err := repo.GetTaskSession(ctx, sessionID)
			require.NoError(t, err)
			session.AgentProfileID = "dynamic-profile"
			require.NoError(t, repo.UpdateTaskSession(ctx, session))

			stepGetter := newMockStepGetter()
			stepGetter.steps[stepID] = &wfmodels.WorkflowStep{
				ID: stepID, WorkflowID: "wf1", Name: "Review", Prompt: tc.stepPrompt,
			}
			taskRepo := newMockTaskRepo()
			seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
			var launchPrompt string
			manager := &mockAgentManager{
				launchAgentFunc: func(_ context.Context, request *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
					launchPrompt = request.TaskDescription
					return &executor.LaunchAgentResponse{AgentExecutionID: "dynamic-direct-prompt-successor"}, nil
				},
			}
			svc := createTestServiceWithScheduler(repo, stepGetter, taskRepo, manager)

			_, err = svc.startDynamicRelaunchCreatedSession(
				ctx, taskID, session, capturedPrompt{text: directPrompt},
			)
			require.NoError(t, err)
			require.Contains(t, launchPrompt, tc.workflowText,
				"the real successor prompt must keep the workflow instruction")
			require.Equal(t, 1, strings.Count(launchPrompt, directPrompt),
				"the real successor prompt must preserve the saved instruction exactly once")
		})
	}
}
