package orchestrator

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-RUNTIME-STATE-PUBLICATION-ORDER-001.5
func TestSendNowWorkflowTransitionPreservesRunningState(t *testing.T) {
	for _, delivery := range []string{"send_now", "fifo"} {
		t.Run(delivery, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			steps, ids := buildWorkflowFromJSON(t, developmentWorkflowJSON)
			seedSession(t, repo, "task", "session", ids["Done"])
			seedExecutorRunning(t, repo, "session", "task", "exec")
			setSessionState(t, ctx, repo, "session", models.TaskSessionStateWaitingForInput)
			eventBus := &recordingEventBus{}
			agent := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
			svc := createEngineService(t, repo, steps, agent)
			svc.eventBus = eventBus
			svc.taskRepo = newTaskServiceStateRepository(repo, eventBus)
			svc.turnService = &repoTurnService{repo: repo}
			svc.messageCreator = &mockMessageCreator{}
			observations := make(chan func(*testing.T), 2)
			workerDone := make(chan struct{}, 2)
			svc.onQueuedMessageExecutionComplete = func() {
				select {
				case workerDone <- struct{}{}:
				default:
				}
			}
			// Capture state at provider dispatch, before completion can change it.
			agent.promptAgentFunc = func(ctx context.Context, _ string, prompt string, _ []v1.MessageAttachment, _ bool) (*executor.PromptResult, error) {
				session, sessionErr := repo.GetTaskSession(ctx, "session")
				task, taskErr := repo.GetTask(ctx, "task")
				turn, turnErr := svc.turnService.GetActiveTurn(ctx, "session")
				published := append([]recordedEvent(nil), eventBus.events...)
				select {
				case observations <- func(t *testing.T) {
					t.Helper()
					require.NoError(t, sessionErr)
					require.Equal(t, models.TaskSessionStateRunning, session.State)
					require.NoError(t, taskErr)
					require.Equal(t, ids["In Progress"], task.WorkflowStepID)
					require.Equal(t, v1.TaskStateInProgress, task.State)
					require.NoError(t, turnErr)
					require.NotNil(t, turn)
					require.Equal(t, "continue", prompt)
					assertNoWorkflowQueueSettlement(t, published)
				}:
				default:
				}
				return &executor.PromptResult{StopReason: "dispatched"}, nil
			}
			queued, err := svc.messageQueue.QueueMessage(ctx, "session", "task", "continue", "", messagequeue.QueuedByUser, false, nil)
			require.NoError(t, err)
			if delivery == "send_now" {
				claim, err := svc.messageQueue.ClaimSendNow(ctx, "session", []messagequeue.QueuedMessage{*queued})
				require.NoError(t, err)
				svc.markQueuedDispatchInFlight("session", claim.Dispatch.ID)
				svc.executeSendNowClaim(claim)
			} else {
				var taken bool
				queued, taken = svc.messageQueue.TakeQueued(ctx, "session")
				require.True(t, taken)
				require.NotNil(t, queued)
				svc.executeQueuedMessage("session", queued)
			}
			if delivery == "fifo" {
				// The initial claim and the async redispatch each signal completion.
				waitForWorkflowQueueWorkers(t, workerDone)
			}
			require.Len(t, observations, 1)
			(<-observations)(t)
			creator := svc.messageCreator.(*mockMessageCreator)
			creator.mu.Lock()
			messageCount := len(creator.userMessages)
			creator.mu.Unlock()
			require.Equal(t, 1, messageCount)
		})
	}
}

func waitForWorkflowQueueWorkers(t *testing.T, done <-chan struct{}) {
	t.Helper()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for range 2 {
		select {
		case <-done:
		case <-timeout.C:
			t.Fatal("FIFO redispatch worker did not finish")
		}
	}
}

func assertNoWorkflowQueueSettlement(t *testing.T, events []recordedEvent) {
	t.Helper()
	for _, published := range events {
		data, err := json.Marshal(published.event.Data)
		require.NoError(t, err)
		var state struct {
			NewState string `json:"new_state"`
		}
		require.NoError(t, json.Unmarshal(data, &state))
		require.NotEqual(t, "WAITING_FOR_INPUT", state.NewState)
		require.NotEqual(t, "REVIEW", state.NewState)
	}
}

func TestOnTurnStartBeforeAdmissionKeepsSessionPromptable(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	steps, ids := buildWorkflowFromJSON(t, developmentWorkflowJSON)
	seedSession(t, repo, "task", "session", ids["Done"])
	setSessionState(t, ctx, repo, "session", models.TaskSessionStateWaitingForInput)
	svc := createEngineService(t, repo, steps, &mockAgentManager{repoForExecutionLookup: repo})
	result, err := svc.ProcessOnTurnStart(ctx, "task", "session")
	require.NoError(t, err)
	require.False(t, result.Queued)
	session, err := repo.GetTaskSession(ctx, "session")
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	task, err := repo.GetTask(ctx, "task")
	require.NoError(t, err)
	require.Equal(t, ids["In Progress"], task.WorkflowStepID)
}
