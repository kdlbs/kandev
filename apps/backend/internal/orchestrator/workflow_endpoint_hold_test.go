package orchestrator

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type unattachedWorkflowAgentManager struct {
	*mockAgentManager
	reason string
}

func (m *unattachedWorkflowAgentManager) SetPromptTurnID(context.Context, string, string) error {
	return nil
}

func (m *unattachedWorkflowAgentManager) SetWorkflowInvocationID(context.Context, string, string) error {
	return &lifecycle.WorkflowEndpointUnattachedError{Reason: m.reason}
}

func newWorkflowEndpointHoldFixture(t *testing.T) (
	*Service,
	*sqliterepo.Repository,
	*mockAgentManager,
	*models.TaskSession,
	*wfmodels.WorkflowStep,
	*serviceBackedMessageCreator,
) {
	t.Helper()
	return newRoutedStepFixture(t, func(manager *mockAgentManager) executor.AgentManagerClient {
		return &unattachedWorkflowAgentManager{mockAgentManager: manager, reason: "unsupported"}
	})
}

// newRoutedStepFixture builds a task whose step needs a completion signal and
// whose session owns the current visit.
func newRoutedStepFixture(
	t *testing.T, wrap func(*mockAgentManager) executor.AgentManagerClient,
) (
	*Service,
	*sqliterepo.Repository,
	*mockAgentManager,
	*models.TaskSession,
	*wfmodels.WorkflowStep,
	*serviceBackedMessageCreator,
) {
	t.Helper()
	ctx := context.Background()
	const (
		taskID    = "workflow-endpoint-hold-task"
		sessionID = "workflow-endpoint-hold-session"
		stepID    = "workflow-endpoint-hold-step"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	task.WorkflowStepID = stepID
	require.NoError(t, repo.UpdateTask(ctx, task))
	_, _, entryID, err := repo.GetTaskWorkflowStepEntry(ctx, taskID)
	require.NoError(t, err)
	require.NoError(t, repo.SetTaskMetadataKey(ctx, taskID, models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
		OperationID:   "workflow-session:" + taskID + ":" + stepID,
		EntryIdentity: fmt.Sprintf("entry:%020d", entryID), DestinationStepID: stepID,
		TargetKind: "profile", DestinationID: sessionID, OwnerEpoch: 1,
		OwnerEntryID: entryID, OwnerEntryIDSet: true, Phase: "committed",
	}))
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.AgentProfileID = "workflow-endpoint-hold-profile"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	seedExecutorRunning(t, repo, sessionID, taskID, "workflow-endpoint-hold-execution")

	step := &wfmodels.WorkflowStep{
		ID: stepID, WorkflowID: "wf1", Name: "Held step", AutoAdvanceRequiresSignal: true,
		Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{{Type: wfmodels.OnTurnCompleteMoveToNext}}},
	}
	steps := newMockStepGetter()
	steps.steps[stepID] = step
	steps.steps["workflow-endpoint-hold-next"] = &wfmodels.WorkflowStep{
		ID: "workflow-endpoint-hold-next", WorkflowID: "wf1", Position: 1,
	}
	tasks := newMockTaskRepo()
	tasks.tasks[taskID] = &v1.Task{
		ID: taskID, WorkflowID: "wf1", WorkspaceID: "ws1", Title: "Workflow endpoint hold",
		State: v1.TaskStateInProgress,
	}
	manager := &mockAgentManager{repoForExecutionLookup: repo, isAgentRunning: true}
	svc := createTestServiceWithScheduler(repo, steps, tasks, wrap(manager))
	queueRepo := newWorkflowStartPromptSQLiteRepository(t, repo)
	svc.messageQueue = messagequeue.NewService(queueRepo, messagequeue.DefaultMaxPerSession, testLogger())
	creator := newServiceBackedMessageCreator(repo)
	svc.messageCreator = creator
	svc.SetTurnService(creator.svc)
	return svc, repo, manager, session, step, creator
}

func TestUnattachedEndpointDispatch(t *testing.T) {
	ctx := context.Background()
	svc, repo, manager, session, step, creator := newWorkflowEndpointHoldFixture(t)
	t.Cleanup(svc.stopSendNowWorkers)
	const (
		taskID    = "workflow-endpoint-hold-task"
		sessionID = "workflow-endpoint-hold-session"
	)

	autoStart := &messagequeue.QueuedMessage{
		TaskID: taskID, SessionID: sessionID, QueuedBy: messagequeue.QueuedByWorkflow,
		Metadata: map[string]interface{}{metaKeyWorkflowAutoStart: true},
	}
	require.NotNil(t, svc.workflowEndpointHoldForQueuedPrompt(ctx, autoStart))
	waitWake := &messagequeue.QueuedMessage{
		ID: "wfwait_wake_wait-1", TaskID: taskID, SessionID: sessionID, QueuedBy: messagequeue.QueuedByServer,
		Metadata: map[string]interface{}{"workflow_wait_id": "wait-1"},
	}
	require.NotNil(t, svc.workflowEndpointHoldForQueuedPrompt(ctx, waitWake))
	personMessage := &messagequeue.QueuedMessage{
		TaskID: taskID, SessionID: sessionID, QueuedBy: messagequeue.QueuedByUser,
	}
	require.Nil(t, svc.workflowEndpointHoldForQueuedPrompt(ctx, personMessage))
	step.AutoAdvanceRequiresSignal = false
	require.Nil(t, svc.workflowEndpointHoldForQueuedPrompt(ctx, autoStart))
	step.AutoAdvanceRequiresSignal = true

	autoErr := svc.autoStartStepPromptWithPromptContext(
		ctx, taskID, session, step, "automated step prompt", false, false, nil, "",
	)
	require.NoError(t, autoErr)
	queue := svc.messageQueue.GetStatus(ctx, sessionID)
	require.Len(t, queue.Entries, 1)
	heldPrompt := queue.Entries[0]
	require.Equal(t, "automated step prompt", heldPrompt.Content)
	require.True(t, heldPrompt.IsWorkflowEndpointHeld())
	require.Equal(t, "unsupported", heldPrompt.Metadata[metaKeyWorkflowEndpointUnattachedReason])
	require.Empty(t, manager.capturedPrompts, "an unattached step prompt must not reach the provider")
	freshSession, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, freshSession.State)

	turns, err := repo.ListTurnsBySession(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, turns, 2)
	reasonRecorded := false
	for _, turn := range turns {
		require.NotNil(t, turn.CompletedAt)
		require.Equal(t, true, turn.Metadata[models.TurnMetaKeyLifecycleOnly])
		reasonRecorded = reasonRecorded ||
			turn.Metadata[models.TurnMetaKeyWorkflowEndpointUnattachedReason] == "unsupported"
	}
	require.True(t, reasonRecorded)

	reserved, exists, autoRun := svc.messageQueue.ReserveQueuedWithAutoRun(ctx, sessionID)
	require.Nil(t, reserved)
	require.False(t, exists)
	require.True(t, autoRun)
	require.Equal(t, 1, svc.messageQueue.GetStatus(ctx, sessionID).Count, "the held prompt waits for a person")

	messages, err := creator.svc.ListMessages(ctx, sessionID)
	require.NoError(t, err)
	notices := 0
	for _, message := range messages {
		if message.Metadata["kind"] == workflowEndpointHoldKind {
			notices++
			require.Equal(t, "warning", message.Metadata["variant"])
			require.Equal(t, "unsupported", message.Metadata["reason"])
		}
	}
	require.Equal(t, 1, notices)
	entry, err := queuedWorkflowStartPromptEntry(&heldPrompt)
	require.NoError(t, err)
	require.NotNil(t, entry)
	svc.writeWorkflowEndpointHoldNotice(ctx, taskID, sessionID, *entry, "unsupported")
	messages, err = creator.svc.ListMessages(ctx, sessionID)
	require.NoError(t, err)
	notices = 0
	for _, message := range messages {
		if message.Metadata["kind"] == workflowEndpointHoldKind {
			notices++
		}
	}
	require.Equal(t, 1, notices, "notice identity is stable for the workflow entry")

	sent, err := svc.SendQueuedNow(ctx, sessionID, QueueSendNowScopeEntry, heldPrompt.ID)
	require.NoError(t, err)
	require.Equal(t, 1, sent)
	var capturedPrompts []string
	require.Eventually(t, func() bool {
		manager.mu.Lock()
		defer manager.mu.Unlock()
		capturedPrompts = append([]string(nil), manager.capturedPrompts...)
		return len(capturedPrompts) == 1
	}, 3*time.Second, 10*time.Millisecond)
	require.Equal(t, []string{"automated step prompt"}, capturedPrompts)
	turns, err = repo.ListTurnsBySession(ctx, sessionID)
	require.NoError(t, err)
	latest := turns[len(turns)-1]
	require.Equal(t, "unsupported", latest.Metadata[models.TurnMetaKeyWorkflowEndpointUnattachedReason])
}

func TestHeldPromptPersistence(t *testing.T) {
	t.Run("send now discards a prompt after its workflow entry moves", func(t *testing.T) {
		ctx := context.Background()
		svc, repo, manager, session, step, _ := newWorkflowEndpointHoldFixture(t)
		t.Cleanup(svc.stopSendNowWorkers)
		require.NoError(t, svc.autoStartStepPromptWithPromptContext(
			ctx, session.TaskID, session, step, "stale held prompt", false, false, nil, "",
		))
		status := svc.messageQueue.GetStatus(ctx, session.ID)
		require.Len(t, status.Entries, 1)

		task, err := repo.GetTask(ctx, session.TaskID)
		require.NoError(t, err)
		task.WorkflowStepID = "workflow-endpoint-hold-next-step"
		require.NoError(t, repo.UpdateTask(ctx, task))

		sent, err := svc.SendQueuedNow(ctx, session.ID, QueueSendNowScopeEntry, status.Entries[0].ID)
		require.NoError(t, err)
		require.Equal(t, 1, sent)
		require.Eventually(t, func() bool {
			return svc.messageQueue.GetStatus(ctx, session.ID).Count == 0
		}, 3*time.Second, 10*time.Millisecond)
		manager.mu.Lock()
		defer manager.mu.Unlock()
		require.Empty(t, manager.capturedPrompts, "a prompt from an earlier step visit must never be sent")
	})

	t.Run("a stale session identity cannot persist a held prompt", func(t *testing.T) {
		ctx := context.Background()
		svc, _, manager, session, step, _ := newWorkflowEndpointHoldFixture(t)
		staleSession := *session
		staleSession.QueueIncarnationID = "replaced-session-incarnation"
		err := svc.autoStartStepPromptWithPromptContext(
			ctx, session.TaskID, &staleSession, step, "must not be queued", false, false, nil, "",
		)
		require.Error(t, err)
		require.Empty(t, svc.messageQueue.GetStatus(ctx, session.ID).Entries)
		manager.mu.Lock()
		defer manager.mu.Unlock()
		require.Empty(t, manager.capturedPrompts)
	})
}
