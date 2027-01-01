package orchestrator

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

type idleCancelPromptAcknowledger struct {
	*mockAgentManager
	acknowledgedExecution  string
	acknowledgedGeneration uint64
}

func (m *idleCancelPromptAcknowledger) AcknowledgeRetainedPromptFailure(executionID string, generation uint64) bool {
	if executionID != m.currentPromptExecutionID || generation != m.currentPromptGeneration.Load() {
		return false
	}
	m.acknowledgedExecution = executionID
	m.acknowledgedGeneration = generation
	return true
}

func TestIdleExplicitCancellationAcknowledgesRetainedPromptFailure(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-idle-retained", "session-idle-retained", models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, "session-idle-retained", "task-idle-retained", "execution-idle-retained")
	base := &mockAgentManager{repoForExecutionLookup: repo, currentPromptExecutionID: "execution-idle-retained"}
	base.currentPromptGeneration.Store(9)
	manager := &idleCancelPromptAcknowledger{mockAgentManager: base}
	service := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	service.turnService = &inactiveTurnService{}

	require.NoError(t, service.CancelAgent(ctx, "session-idle-retained"))
	require.Equal(t, "execution-idle-retained", manager.acknowledgedExecution)
	require.Equal(t, uint64(9), manager.acknowledgedGeneration)
}

func TestLowDiskRetainedPersistenceFailureNoticeAllowsPrompt(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	messageCreator := &mockMessageCreator{}
	service.messageCreator = messageCreator
	data := watcher.AgentEventData{
		TaskID: "task-low-disk", SessionID: "session-low-disk",
		DeliverySubmissionID:     "submission-retained-low-disk",
		PromptFailureDisposition: streams.PromptFailureDispositionRetainRuntime,
		Storage:                  &models.AgentErrorStorage{Reason: models.AgentStorageReasonFilesystemFull},
	}

	service.recordLowDiskResumeManualRecoveryNotice(
		context.Background(), data, "turn-retained-low-disk", false, false,
	)

	require.Len(t, messageCreator.sessionMessages, 1)
	require.Equal(t, lowDiskResumeUnavailableNotice, messageCreator.sessionMessages[0].content)
	require.Equal(t, "low_disk_resume_unavailable", messageCreator.sessionMessages[0].metadata["kind"])
}

func TestLowDiskCandidateStillSettlesWhenFailureHandlerDeclines(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	repo := service.repo.(*sqliterepo.Repository)
	ctx := context.Background()
	const (
		sessionID    = "session-low-disk"
		taskID       = "task-low-disk"
		executionID  = "execution-low-disk"
		submissionID = "prompt:low-disk-declined-handler"
		streamID     = "stream-low-disk-declined-handler"
	)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	task.WorkflowStepID = ""
	require.NoError(t, repo.UpdateTask(ctx, task))
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	_, err = repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: submissionID, SessionID: sessionID, IncarnationID: incarnationID,
		HarnessGeneration: 1, OwnerGeneration: 1, DispatchAttemptID: "attempt-low-disk-declined",
		PayloadHash: "hash-low-disk-declined", Payload: []byte("failed prompt"),
		State: models.DeliverySubmissionDispatching,
	})
	require.NoError(t, err)
	projectOrchestratorDeliveryEvent(t, repo, ctx,
		persistedTerminalEvent(sessionID, incarnationID, 1, submissionID, streamID, "error"))
	turnID := "turn-" + submissionID
	data := watcher.AgentEventData{
		TaskID: taskID, SessionID: sessionID, AgentExecutionID: executionID, TurnID: turnID,
		DeliveryStreamID: streamID, DeliveryIncarnationID: incarnationID,
		DeliveryHarnessGeneration: 1, DeliverySequence: 1, DeliverySubmissionID: submissionID,
		DeliveryOutcome: string(models.DeliverySubmissionFailed),
		Storage:         &models.AgentErrorStorage{Reason: models.AgentStorageReasonFilesystemFull},
	}
	require.True(t, service.claimExecutionTeardown(sessionID, executionID, executionTeardownIntentForce))

	require.False(t, service.handleAgentFailed(ctx, data), "the claimed teardown owns the failure event")

	submission, err := repo.GetAgentDeliverySubmission(ctx, submissionID)
	require.NoError(t, err)
	require.NotNil(t, submission.FullySettledAt,
		"the workflow outcome must still settle when the low-disk candidate is dropped")
	require.Nil(t, loadLowDiskResumeRecord(t, service), "a declined terminal must not create a continuation")
}

func TestLowDiskCandidateMissingTurnIDSettlesUsingResolvedTurn(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	repo := service.repo.(*sqliterepo.Repository)
	ctx := context.Background()
	const (
		sessionID    = "session-low-disk"
		taskID       = "task-low-disk"
		executionID  = "execution-low-disk"
		submissionID = "prompt:low-disk-missing-turn"
		streamID     = "stream-low-disk-missing-turn"
		turnID       = "turn-prompt:low-disk-missing-turn"
	)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	task.WorkflowStepID = ""
	require.NoError(t, repo.UpdateTask(ctx, task))
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: turnID, TaskID: taskID, TaskSessionID: sessionID,
		StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}))
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	_, err = repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: submissionID, SessionID: sessionID, IncarnationID: incarnationID,
		HarnessGeneration: 1, OwnerGeneration: 1, DispatchAttemptID: "attempt-low-disk-missing-turn",
		PayloadHash: "hash-low-disk-missing-turn", Payload: []byte("interrupted prompt"),
		State: models.DeliverySubmissionDispatching,
	})
	require.NoError(t, err)
	projectOrchestratorDeliveryEvent(t, repo, ctx,
		persistedTerminalEvent(sessionID, incarnationID, 1, submissionID, streamID, "error"))
	data := watcher.AgentEventData{
		TaskID: taskID, SessionID: sessionID, AgentExecutionID: executionID,
		DeliveryStreamID: streamID, DeliveryIncarnationID: incarnationID,
		DeliveryHarnessGeneration: 1, DeliverySequence: 1, DeliverySubmissionID: submissionID,
		DeliveryOutcome: string(models.DeliverySubmissionFailed),
		Storage:         &models.AgentErrorStorage{Reason: models.AgentStorageReasonFilesystemFull},
	}
	service.turnService = &repoTurnService{repo: repo}
	service.messageCreator = &mockMessageCreator{}

	require.True(t, service.handleAgentFailed(ctx, data))

	submission, err := repo.GetAgentDeliverySubmission(ctx, submissionID)
	require.NoError(t, err)
	require.NotNil(t, submission.FullySettledAt)
	outcome, err := repo.GetAgentDeliveryEffect(ctx, "workflow.on_turn_complete:"+turnID)
	require.NoError(t, err)
	require.Equal(t, "not_required", outcome.Outcome)
}

func seedLowDiskStopWithTerminal(
	t *testing.T, repo *sqliterepo.Repository, session *models.TaskSession,
) watcher.AgentEventData {
	t.Helper()
	ctx := context.Background()
	const submissionID = "prompt:low-disk-drain"
	const streamID = "stream-low-disk-drain"
	turnID := "turn-" + submissionID
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: turnID, TaskID: session.TaskID, TaskSessionID: session.ID, StartedAt: time.Now().UTC(),
	}))
	task, err := repo.GetTask(ctx, session.TaskID)
	require.NoError(t, err)
	task.WorkflowStepID = ""
	require.NoError(t, repo.UpdateTask(ctx, task))
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	_, err = repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: submissionID, SessionID: session.ID, IncarnationID: incarnationID,
		HarnessGeneration: 1, OwnerGeneration: 1, DispatchAttemptID: "attempt-low-disk-drain",
		PayloadHash: "hash-low-disk-drain", Payload: []byte("interrupted prompt"),
		State: models.DeliverySubmissionDispatching,
	})
	require.NoError(t, err)
	projectOrchestratorDeliveryEvent(t, repo, ctx,
		persistedTerminalEvent(session.ID, incarnationID, 1, submissionID, streamID, "error"))
	return watcher.AgentEventData{
		TaskID: session.TaskID, SessionID: session.ID, AgentExecutionID: "execution-low-disk",
		TurnID: turnID, DeliveryStreamID: streamID, DeliveryIncarnationID: incarnationID,
		DeliveryHarnessGeneration: 1, DeliverySequence: 1, DeliverySubmissionID: submissionID,
		DeliveryOutcome: string(models.DeliverySubmissionFailed),
		Storage:         &models.AgentErrorStorage{Reason: models.AgentStorageReasonDiskSpaceLow},
	}
}

func TestLowDiskFailureFromRotatedExecutionCannotAdoptSuccessorTurn(t *testing.T) {
	service, manager := newLowDiskResumeFixture(t)
	repo := service.repo.(*sqliterepo.Repository)
	ctx := context.Background()
	const (
		sessionID       = "session-low-disk"
		taskID          = "task-low-disk"
		predecessorID   = "execution-predecessor"
		successorID     = "execution-successor"
		submissionID    = "prompt:low-disk-rotated-predecessor"
		streamID        = "stream-low-disk-rotated-predecessor"
		successorTurnID = "turn-successor-active"
	)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	task.WorkflowStepID = ""
	require.NoError(t, repo.UpdateTask(ctx, task))
	manager.getExecutionIDForSessionFunc = func(context.Context, string) (string, error) {
		return successorID, nil
	}
	stopped := make(chan string, 1)
	manager.stopAgentWithReasonFunc = func(_ context.Context, executionID, _ string, _ bool) error {
		stopped <- executionID
		return nil
	}
	service.executor = executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{})
	service.turnService = &repoTurnService{repo: repo}
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: successorTurnID, TaskID: taskID, TaskSessionID: sessionID,
		StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}))
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	_, err = repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: submissionID, SessionID: sessionID, IncarnationID: incarnationID,
		HarnessGeneration: 1, OwnerGeneration: 1, DispatchAttemptID: "attempt-low-disk-rotated",
		PayloadHash: "hash-low-disk-rotated", Payload: []byte("predecessor prompt"),
		State: models.DeliverySubmissionDispatching,
	})
	require.NoError(t, err)
	payload, err := json.Marshal(map[string]string{"type": "error", "turn_id": ""})
	require.NoError(t, err)
	projectOrchestratorDeliveryEvent(t, repo, ctx, models.AgentDeliveryEvent{
		SessionID: sessionID, IncarnationID: incarnationID, HarnessGeneration: 1,
		StreamID: streamID, Sequence: 1, SubmissionID: submissionID,
		EventType: "error", Payload: payload, Terminal: true, ReceivedAt: time.Now().UTC(),
	})
	data := watcher.AgentEventData{
		TaskID: taskID, SessionID: sessionID, AgentExecutionID: predecessorID,
		DeliveryStreamID: streamID, DeliveryIncarnationID: incarnationID,
		DeliveryHarnessGeneration: 1, DeliverySequence: 1, DeliverySubmissionID: submissionID,
		DeliveryOutcome: string(models.DeliverySubmissionFailed),
		Storage:         &models.AgentErrorStorage{Reason: models.AgentStorageReasonFilesystemFull},
	}

	require.False(t, service.handleAgentFailed(ctx, data), "the predecessor failure must be dropped")
	select {
	case executionID := <-stopped:
		require.Equal(t, predecessorID, executionID)
	case <-time.After(3 * time.Second):
		t.Fatal("stale predecessor cleanup did not reach the executor")
	}

	terminal, err := repo.GetAgentDeliveryEffect(ctx, "agent_delivery.terminal:"+streamID+":1")
	require.NoError(t, err)
	require.Empty(t, terminal.TurnID, "the predecessor terminal must keep its original empty turn binding")
	_, err = repo.GetAgentDeliveryEffect(ctx, "workflow.on_turn_complete:"+successorTurnID)
	require.ErrorIs(t, err, repository.ErrAgentDeliveryEffectNotFound,
		"the stale predecessor must not create a workflow receipt for the successor turn")
}
