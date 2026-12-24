package orchestrator

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type lowDiskResumeAgentManager struct {
	*mockAgentManager
	mu                sync.RWMutex
	observation       agentruntime.RuntimeStorageObservation
	observed          bool
	retainedPromptAck func(string, uint64) bool
	recoverPrompt     func(context.Context, string) error
}

type failingLowDiskTurnClose struct {
	TurnService
	err error
}

func (s failingLowDiskTurnClose) CompleteTurn(context.Context, string) error {
	return s.err
}

type blockingLowDiskTurnMetadata struct {
	TurnService
	entered chan struct{}
	release <-chan struct{}
}

func (s blockingLowDiskTurnMetadata) PatchTurnMetadata(
	ctx context.Context,
	sessionID, turnID string,
	updates map[string]interface{},
) error {
	close(s.entered)
	<-s.release
	return s.TurnService.PatchTurnMetadata(ctx, sessionID, turnID, updates)
}

func (m *lowDiskResumeAgentManager) AcknowledgeRetainedPromptFailure(executionID string, generation uint64) bool {
	if m.retainedPromptAck == nil {
		return false
	}
	return m.retainedPromptAck(executionID, generation)
}

func (m *lowDiskResumeAgentManager) RecoverAgentPromptStream(ctx context.Context, sessionID string) error {
	if m.recoverPrompt == nil {
		return nil
	}
	return m.recoverPrompt(ctx, sessionID)
}

func (m *lowDiskResumeAgentManager) RuntimeStorageObservation(sessionID string) (agentruntime.RuntimeStorageObservation, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if sessionID != m.observation.SessionID || !m.observed {
		return agentruntime.RuntimeStorageObservation{}, false
	}
	return m.observation, true
}

func (m *lowDiskResumeAgentManager) setObservation(observation agentruntime.RuntimeStorageObservation) {
	m.mu.Lock()
	m.observation = observation
	m.observed = true
	m.mu.Unlock()
}

func newLowDiskResumeFixture(t *testing.T) (*Service, *lowDiskResumeAgentManager) {
	t.Helper()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-low-disk", "session-low-disk", "step-current", "incarnation-low-disk")
	ctx := context.Background()
	session, err := repo.GetTaskSession(ctx, "session-low-disk")
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentExecutionID = "execution-low-disk"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))

	base := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-low-disk", nil
		},
		isAgentReadyFn: func(context.Context, string) bool { return true },
	}
	manager := &lowDiskResumeAgentManager{mockAgentManager: base}
	receivedAt := time.Now().UTC()
	manager.setObservation(agentruntime.RuntimeStorageObservation{
		ExecutionID: "execution-low-disk", TaskID: "task-low-disk", SessionID: "session-low-disk",
		State: "normal", ReceivedAt: receivedAt, PressureReceivedAt: receivedAt, AgeSeconds: 0,
	})
	service := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	t.Cleanup(service.stopLowDiskResumeWorkers)
	return service, manager
}

func setLowDiskResumeRecord(t *testing.T, service *Service, record models.LowDiskResumeRecord) {
	t.Helper()
	require.NoError(t, service.repo.SetSessionMetadataKey(
		context.Background(), "session-low-disk", models.SessionMetaKeyLowDiskResume, record,
	))
}

func loadLowDiskResumeRecord(t *testing.T, service *Service) *models.LowDiskResumeRecord {
	t.Helper()
	session, err := service.repo.GetTaskSession(context.Background(), "session-low-disk")
	require.NoError(t, err)
	record, ok := models.LoadLowDiskResumeRecord(session.Metadata)
	if !ok {
		return nil
	}
	return record
}

func waitingLowDiskResumeRecord() models.LowDiskResumeRecord {
	return models.LowDiskResumeRecord{
		SubmissionID: "submission-low-disk", ExecutionID: "execution-low-disk",
		WorkflowStepID: "step-current", StorageReason: models.AgentStorageReasonDiskSpaceLow,
		DispatchState: models.LowDiskResumeWaiting,
	}
}

func TestLowDiskResumeSendsOneMessage(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())

	service.dispatchLowDiskResume(context.Background(), "session-low-disk", "submission-low-disk")
	service.dispatchLowDiskResume(context.Background(), "session-low-disk", "submission-low-disk")

	record := loadLowDiskResumeRecord(t, service)
	require.NotNil(t, record)
	require.Equal(t, models.LowDiskResumeSending, record.DispatchState)
	require.Equal(t, 1, record.ResumeCount)
	identity, err := service.messageQueue.ResolveSessionIdentity(context.Background(), "task-low-disk", "session-low-disk")
	require.NoError(t, err)
	status, err := service.messageQueue.Snapshot(context.Background(), identity)
	require.NoError(t, err)
	require.Len(t, status.Entries, 1)
	require.Equal(t, lowDiskResumePrompt, status.Entries[0].Content)
	require.Equal(t, messagequeue.QueuedByServer, status.Entries[0].QueuedBy)
}

func TestLowDiskResumeWaitsForHealthyWindow(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())
	started := make(chan time.Duration, 1)
	releaseWindow := make(chan struct{})
	service.lowDiskResumeWait = func(ctx context.Context, delay time.Duration) error {
		started <- delay
		select {
		case <-releaseWindow:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	service.mu.Lock()
	service.recoveryLifecycleCtx = context.Background()
	service.mu.Unlock()

	service.observeLowDiskResumeStorageChanged(context.Background(), "session-low-disk")
	select {
	case delay := <-started:
		require.Equal(t, lowDiskResumeHealthyWindow, delay)
	case <-time.After(time.Second):
		t.Fatal("healthy storage did not schedule its continuation window")
	}
	require.Equal(t, models.LowDiskResumeWaiting, loadLowDiskResumeRecord(t, service).DispatchState)
	identity, err := service.messageQueue.ResolveSessionIdentity(context.Background(), "task-low-disk", "session-low-disk")
	require.NoError(t, err)
	status, err := service.messageQueue.Snapshot(context.Background(), identity)
	require.NoError(t, err)
	require.Empty(t, status.Entries, "the continuation stays queued until the healthy window completes")

	close(releaseWindow)
	service.lowDiskResumeWorkers.Wait()
	record := loadLowDiskResumeRecord(t, service)
	require.NotNil(t, record)
	require.Equal(t, models.LowDiskResumeSending, record.DispatchState)
	require.Equal(t, 1, record.ResumeCount)
}

func TestLowDiskResumeSkipsWorkflowCompletion(t *testing.T) {
	for _, terminal := range []string{"agent.ready", "agent.completed"} {
		t.Run(terminal, func(t *testing.T) {
			service, _ := newLowDiskResumeFixture(t)
			session, err := service.repo.GetTaskSession(context.Background(), "session-low-disk")
			require.NoError(t, err)
			session.State = models.TaskSessionStateRunning
			require.NoError(t, service.repo.UpdateTaskSession(context.Background(), session))
			data := watcher.AgentEventData{
				TaskID: "task-low-disk", SessionID: "session-low-disk", AgentExecutionID: "execution-low-disk",
				DeliveryIncarnationID: "incarnation-low-disk", DeliveryHarnessGeneration: 1,
				DeliveryStreamID: "stream-low-disk", DeliverySequence: 1,
				DeliverySubmissionID: "submission-low-disk", DeliveryOutcome: string(models.DeliverySubmissionCancelled),
				Storage: &models.AgentErrorStorage{Reason: models.AgentStorageReasonFilesystemFull},
			}
			if terminal == "agent.ready" {
				service.handleAgentReady(context.Background(), data)
			} else {
				service.handleAgentCompleted(context.Background(), data)
			}
			task, err := service.repo.GetTask(context.Background(), "task-low-disk")
			require.NoError(t, err)
			require.Equal(t, "step-current", task.WorkflowStepID)
		})
	}
}

func TestLowDiskStorageStopSettlesAndPersistsAcrossTerminalHandlers(t *testing.T) {
	for _, terminal := range []struct {
		name    string
		handler string
		atLimit bool
	}{
		{name: "agent.ready", handler: "agent.ready"},
		{name: "agent.ready-at-limit", handler: "agent.ready", atLimit: true},
		{name: "agent.completed", handler: "agent.completed"},
		{name: "agent.completed-at-limit", handler: "agent.completed", atLimit: true},
		{name: "agent.failed", handler: "agent.failed"},
		{name: "agent.failed-at-limit", handler: "agent.failed", atLimit: true},
		{name: "agent.turn_failed", handler: "agent.turn_failed"},
		{name: "agent.turn_failed-at-limit", handler: "agent.turn_failed", atLimit: true},
	} {
		t.Run(terminal.name, func(t *testing.T) {
			service, _ := newLowDiskResumeFixture(t)
			repo := service.repo.(*sqliterepo.Repository)
			deliveries := service.repo.(repository.AgentDeliveryRepository)
			service.messageCreator = &mockMessageCreator{}
			failureEvents := &mockEventBus{}
			service.eventBus = failureEvents
			ctx := context.Background()
			const (
				sessionID    = "session-low-disk"
				taskID       = "task-low-disk"
				submissionID = "prompt:low-disk-settlement"
				streamID     = "stream-low-disk-settlement"
				turnID       = "turn-prompt:low-disk-settlement"
			)
			session, err := repo.GetTaskSession(ctx, sessionID)
			require.NoError(t, err)
			session.State = models.TaskSessionStateRunning
			require.NoError(t, repo.UpdateTaskSession(ctx, session))
			if terminal.atLimit {
				previous := waitingLowDiskResumeRecord()
				previous.SubmissionID = "previous-low-disk-submission"
				previous.ResumeCount = lowDiskResumeMaxCount
				setLowDiskResumeRecord(t, service, previous)
			}
			service.turnService = &repoTurnService{repo: repo}
			require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
				ID: turnID, TaskID: taskID, TaskSessionID: sessionID,
				StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
			}))
			incarnationID := session.QueueIncarnationID
			if incarnationID == "" {
				incarnationID = session.ID
			}
			stepUpdatedAt := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
			_, err = repo.DB().ExecContext(ctx, `
				INSERT INTO workflow_steps (id, workflow_id, name, position, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)`, "step-current", "wf1", "Current step", 0,
				stepUpdatedAt, stepUpdatedAt)
			require.NoError(t, err)
			stepGetter := newMockStepGetter()
			stepGetter.steps["step-current"] = &wfmodels.WorkflowStep{
				ID: "step-current", WorkflowID: "wf1", Name: "Current step", UpdatedAt: stepUpdatedAt,
			}
			service.workflowStepGetter = stepGetter
			_, err = deliveries.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
				ID: submissionID, SessionID: sessionID, IncarnationID: incarnationID,
				HarnessGeneration: 1, OwnerGeneration: 1, DispatchAttemptID: "attempt-low-disk-settlement",
				PayloadHash: "hash-low-disk-settlement", Payload: []byte("interrupted prompt"),
				State: models.DeliverySubmissionDispatching,
			})
			require.NoError(t, err)
			event := persistedTerminalEvent(sessionID, incarnationID, 1, submissionID, streamID, "error")
			projectOrchestratorDeliveryEvent(t, repo, ctx, event)

			stop := watcher.AgentEventData{
				TaskID: taskID, SessionID: sessionID, AgentExecutionID: "execution-low-disk",
				TurnID: turnID, DeliveryStreamID: streamID, DeliveryIncarnationID: incarnationID,
				DeliveryHarnessGeneration: 1, DeliverySequence: 1, DeliverySubmissionID: submissionID,
				DeliveryOutcome: string(models.DeliverySubmissionFailed),
				Storage:         &models.AgentErrorStorage{Reason: models.AgentStorageReasonFilesystemFull},
			}
			switch terminal.handler {
			case "agent.ready":
				service.handleAgentReady(ctx, stop)
			case "agent.completed":
				service.handleAgentCompleted(ctx, stop)
			case "agent.failed":
				require.True(t, service.handleAgentFailed(ctx, stop))
			case "agent.turn_failed":
				retained := retainedTurnFailureData()
				retained.TaskID = taskID
				retained.SessionID = sessionID
				retained.AgentExecutionID = stop.AgentExecutionID
				retained.TurnID = turnID
				retained.DeliveryStreamID = streamID
				retained.DeliveryIncarnationID = incarnationID
				retained.DeliveryHarnessGeneration = 1
				retained.DeliverySequence = 1
				retained.DeliverySubmissionID = submissionID
				retained.DeliveryOutcome = string(models.DeliverySubmissionFailed)
				retained.Storage = stop.Storage
				service.beginPromptAttempt(sessionID, retained.AgentExecutionID, retained.PromptGeneration, false)
				service.handleAgentTurnFailed(ctx, retained)
			}

			record := loadLowDiskResumeRecord(t, service)
			require.NotNil(t, record, "the first low-disk stop must persist its pending record")
			require.Equal(t, submissionID, record.SubmissionID)
			submission, err := deliveries.GetAgentDeliverySubmission(ctx, submissionID)
			require.NoError(t, err)
			require.NotNil(t, submission.FullySettledAt, "low-disk stop must record its not-required workflow outcome")
			outcome, err := repo.GetAgentDeliveryEffect(ctx, "workflow.on_turn_complete:"+turnID)
			require.NoError(t, err)
			require.Equal(t, "not_required", outcome.Outcome)
			if terminal.atLimit {
				messages := service.messageCreator.(*mockMessageCreator).sessionMessages
				require.Len(t, messages, 1)
				require.Equal(t, lowDiskResumeLimitNotice, messages[0].content)
				require.Equal(t, "low_disk_resume_limit_reached", messages[0].metadata["kind"])
				require.Equal(t, []any{map[string]any{
					"task_id": taskID, "session_id": sessionID, "turn_id": turnID,
				}}, publishedTurnFailures(failureEvents), "manual recovery must publish one turn failure alert")
			} else {
				require.Empty(t, publishedTurnFailures(failureEvents),
					"a pending automatic continuation must stay silent")
			}
		})
	}
}

func TestLowDiskRetainedTurnFailureDirectPromptWinsBeforeQueueDrain(t *testing.T) {
	service, manager := newLowDiskResumeFixture(t)
	repo := service.repo.(*sqliterepo.Repository)
	ctx := context.Background()
	const (
		sessionID    = "session-low-disk"
		taskID       = "task-low-disk"
		submissionID = "prompt:low-disk-retained-drain"
		streamID     = "stream-low-disk-retained-drain"
		turnID       = "turn-prompt:low-disk-retained-drain"
	)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	service.turnService = &repoTurnService{repo: repo}
	service.messageCreator = &mockMessageCreator{}
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: turnID, TaskID: taskID, TaskSessionID: sessionID,
		StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}))
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	stepUpdatedAt := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	_, err = repo.DB().ExecContext(ctx, `
		INSERT INTO workflow_steps (id, workflow_id, name, position, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, "step-current", "wf1", "Current step", 0, stepUpdatedAt, stepUpdatedAt)
	require.NoError(t, err)
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-current"] = &wfmodels.WorkflowStep{
		ID: "step-current", WorkflowID: "wf1", Name: "Current step", UpdatedAt: stepUpdatedAt,
	}
	service.workflowStepGetter = stepGetter
	deliveries := service.repo.(repository.AgentDeliveryRepository)
	_, err = deliveries.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: submissionID, SessionID: sessionID, IncarnationID: incarnationID,
		HarnessGeneration: 1, OwnerGeneration: 1, DispatchAttemptID: "attempt-low-disk-retained-drain",
		PayloadHash: "hash-low-disk-retained-drain", Payload: []byte("interrupted prompt"),
		State: models.DeliverySubmissionDispatching,
	})
	require.NoError(t, err)
	projectOrchestratorDeliveryEvent(t, repo, ctx,
		persistedTerminalEvent(sessionID, incarnationID, 1, submissionID, streamID, "error"))

	manager.isAgentRunning = true
	seedExecutorRunning(t, repo, sessionID, taskID, "execution-low-disk")
	service.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	_, err = service.messageQueue.QueueMessageWithMetadata(
		ctx, sessionID, taskID, "queued user follow-up", "", "user-42", false, nil, nil,
	)
	require.NoError(t, err)
	require.NoError(t, service.messageQueue.SetAutoRun(ctx, sessionID, true))

	var acknowledged atomic.Bool
	promptCalls := make(chan string, 2)
	directPromptErr := make(chan error, 1)
	manager.retainedPromptAck = func(string, uint64) bool {
		acknowledged.Store(true)
		_, err := service.PromptTask(ctx, taskID, sessionID, "direct user prompt", "", false, nil, false)
		directPromptErr <- err
		return true
	}
	manager.promptAgentFunc = func(_ context.Context, _ string, prompt string, _ []v1.MessageAttachment, _ bool) (*executor.PromptResult, error) {
		promptCalls <- prompt
		if !acknowledged.Load() {
			return nil, lifecycle.ErrPromptSettlementPending
		}
		return &executor.PromptResult{}, nil
	}
	retained := retainedTurnFailureData()
	retained.TaskID = taskID
	retained.SessionID = sessionID
	retained.AgentExecutionID = "execution-low-disk"
	retained.TurnID = turnID
	retained.DeliveryStreamID = streamID
	retained.DeliveryIncarnationID = incarnationID
	retained.DeliveryHarnessGeneration = 1
	retained.DeliverySequence = 1
	retained.DeliverySubmissionID = submissionID
	retained.DeliveryOutcome = string(models.DeliverySubmissionFailed)
	retained.Storage = &models.AgentErrorStorage{Reason: models.AgentStorageReasonFilesystemFull}
	service.beginPromptAttempt(sessionID, retained.AgentExecutionID, retained.PromptGeneration, false)
	handlerDone := make(chan struct{})
	go func() {
		service.handleAgentTurnFailed(ctx, retained)
		close(handlerDone)
	}()
	select {
	case <-handlerDone:
	case <-time.After(time.Second):
		t.Fatal("retained failure handler did not finish")
	}
	select {
	case err := <-directPromptErr:
		require.NoError(t, err, "the direct user prompt should be admitted as acknowledgement releases the turn")
	case <-time.After(time.Second):
		t.Fatal("direct user prompt did not start during acknowledgement")
	}
	require.True(t, acknowledged.Load())
	require.Equal(t, "direct user prompt", <-promptCalls)
	current, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateRunning, current.State,
		"the post-ack drain must preserve the newly running user turn")
	require.Equal(t, 1, service.messageQueue.GetStatus(ctx, sessionID).Count,
		"the queued message must remain pending behind the direct user turn")
	select {
	case prompt := <-promptCalls:
		t.Fatalf("queued message dispatched over direct user turn: %q", prompt)
	default:
	}
}

func TestLowDiskStorageStopDrainsQueuedUserMessage(t *testing.T) {
	service, manager := newLowDiskResumeFixture(t)
	repo := service.repo.(*sqliterepo.Repository)
	manager.promptDone = make(chan struct{})
	manager.isAgentRunning = true
	seedExecutorRunning(t, repo, "session-low-disk", "task-low-disk", "execution-low-disk")
	service.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	service.turnService = &repoTurnService{repo: repo}
	service.messageCreator = &mockMessageCreator{}
	ctx := context.Background()
	session, err := repo.GetTaskSession(ctx, "session-low-disk")
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	_, err = service.messageQueue.QueueMessageWithMetadata(
		ctx, session.ID, session.TaskID, "queued user follow-up", "", "user-42", false, nil, nil,
	)
	require.NoError(t, err)
	require.NoError(t, service.messageQueue.SetAutoRun(ctx, session.ID, true))
	completed := make(chan struct{})
	service.onQueuedMessageExecutionComplete = func() { close(completed) }
	stop := watcher.AgentEventData{
		TaskID: session.TaskID, SessionID: session.ID, AgentExecutionID: "execution-low-disk",
		DeliveryStreamID: "stream-low-disk-drain", DeliveryIncarnationID: "incarnation-low-disk",
		DeliveryHarnessGeneration: 1, DeliverySequence: 1, DeliverySubmissionID: "submission-low-disk-drain",
		DeliveryOutcome: string(models.DeliverySubmissionCancelled),
		Storage:         &models.AgentErrorStorage{Reason: models.AgentStorageReasonDiskSpaceLow},
	}

	handled, settleErr, _ := service.handleLowDiskStorageStop(ctx, stop, session)
	require.True(t, handled)
	require.NoError(t, settleErr)
	service.drainQueuedMessageForPromptableSession(ctx, session.ID)
	select {
	case <-manager.promptDone:
	case <-time.After(time.Second):
		t.Fatal("queued user message was not dispatched after the low-disk stop")
	}
	select {
	case <-completed:
	case <-time.After(time.Second):
		t.Fatal("queued user message worker did not finish")
	}
	identity, err := service.messageQueue.ResolveSessionIdentity(ctx, session.TaskID, session.ID)
	require.NoError(t, err)
	status, err := service.messageQueue.Snapshot(ctx, identity)
	require.NoError(t, err)
	require.Empty(t, status.Entries)
	require.Nil(t, loadLowDiskResumeRecord(t, service))
}

func TestLowDiskStorageStopTurnCloseFailureLeavesManualRecoveryNotice(t *testing.T) {
	for _, tt := range []struct {
		name            string
		retainedFailure bool
		wantNotice      string
		wantKind        string
	}{
		{
			name:       "ordinary failure",
			wantNotice: lowDiskResumeUnavailableNotice,
			wantKind:   "low_disk_resume_unavailable",
		},
		{
			name:            "retained failure",
			retainedFailure: true,
			wantNotice:      lowDiskResumeRetainedNotice,
			wantKind:        "low_disk_resume_retained_settlement_failed",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service, _ := newLowDiskResumeFixture(t)
			repo := service.repo.(*sqliterepo.Repository)
			ctx := context.Background()
			session, err := repo.GetTaskSession(ctx, "session-low-disk")
			require.NoError(t, err)
			session.State = models.TaskSessionStateRunning
			require.NoError(t, repo.UpdateTaskSession(ctx, session))
			turnID := "turn-low-disk-close-failure"
			require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
				ID: turnID, TaskID: session.TaskID, TaskSessionID: session.ID,
				StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
			}))
			service.turnService = failingLowDiskTurnClose{
				TurnService: &repoTurnService{repo: repo},
				err:         errors.New("turn close failed while storage is full"),
			}
			messageCreator := &mockMessageCreator{}
			service.messageCreator = messageCreator
			failureEvents := &mockEventBus{}
			service.eventBus = failureEvents
			incarnationID := session.QueueIncarnationID
			if incarnationID == "" {
				incarnationID = session.ID
			}
			stop := watcher.AgentEventData{
				TaskID: session.TaskID, SessionID: session.ID, AgentExecutionID: "execution-low-disk",
				TurnID: turnID, DeliveryStreamID: "stream-low-disk-close-failure",
				DeliveryIncarnationID: incarnationID, DeliveryHarnessGeneration: 1,
				DeliverySequence: 1, DeliverySubmissionID: "submission-low-disk-close-failure",
				DeliveryOutcome: string(models.DeliverySubmissionFailed),
				Storage:         &models.AgentErrorStorage{Reason: models.AgentStorageReasonFilesystemFull},
			}
			if tt.retainedFailure {
				stop.PromptFailureDisposition = streams.PromptFailureDispositionRetainRuntime
				retained := retainedTurnFailureData()
				retained.TaskID = stop.TaskID
				retained.SessionID = stop.SessionID
				retained.AgentExecutionID = stop.AgentExecutionID
				retained.TurnID = stop.TurnID
				retained.DeliveryStreamID = stop.DeliveryStreamID
				retained.DeliveryIncarnationID = stop.DeliveryIncarnationID
				retained.DeliveryHarnessGeneration = stop.DeliveryHarnessGeneration
				retained.DeliverySequence = stop.DeliverySequence
				retained.DeliverySubmissionID = stop.DeliverySubmissionID
				retained.DeliveryOutcome = stop.DeliveryOutcome
				retained.Storage = stop.Storage
				service.beginPromptAttempt(session.ID, retained.AgentExecutionID, retained.PromptGeneration, false)
				service.handleAgentTurnFailed(ctx, retained)
			} else {
				service.handleAgentReady(ctx, stop)
			}

			require.Equal(t, []any{map[string]any{
				"task_id": session.TaskID, "session_id": session.ID, "turn_id": turnID,
			}}, publishedTurnFailures(failureEvents), "manual settlement recovery must publish one failure alert")
			require.Nil(t, loadLowDiskResumeRecord(t, service))
			current, err := repo.GetTaskSession(ctx, session.ID)
			require.NoError(t, err)
			require.Equal(t, models.TaskSessionStateWaitingForInput, current.State)
			require.Len(t, messageCreator.sessionMessages, 1)
			require.Equal(t, tt.wantNotice, messageCreator.sessionMessages[0].content)
			require.Equal(t, tt.wantKind, messageCreator.sessionMessages[0].metadata["kind"])
			require.Equal(t, session.TaskID, messageCreator.sessionMessages[0].taskID)
			require.Equal(t, turnID, messageCreator.sessionMessages[0].turnID)
		})
	}
}

func TestLowDiskStorageStopSupersededByStopDoesNotRecordFailureNotice(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	repo := service.repo.(*sqliterepo.Repository)
	ctx := context.Background()
	session, err := repo.GetTaskSession(ctx, "session-low-disk")
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	turnID := "turn-low-disk-stop-race"
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: turnID, TaskID: session.TaskID, TaskSessionID: session.ID,
		StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}))
	patchEntered := make(chan struct{})
	allowPatch := make(chan struct{})
	service.turnService = blockingLowDiskTurnMetadata{
		TurnService: &repoTurnService{repo: repo}, entered: patchEntered, release: allowPatch,
	}
	messageCreator := &mockMessageCreator{}
	service.messageCreator = messageCreator
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	const (
		submissionID = "submission-low-disk-stop-race"
		streamID     = "stream-low-disk-stop-race"
	)
	stepUpdatedAt := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	_, err = repo.DB().ExecContext(ctx, `
		INSERT INTO workflow_steps (id, workflow_id, name, position, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, "step-current", "wf1", "Current step", 0, stepUpdatedAt, stepUpdatedAt)
	require.NoError(t, err)
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-current"] = &wfmodels.WorkflowStep{
		ID: "step-current", WorkflowID: "wf1", Name: "Current step", UpdatedAt: stepUpdatedAt,
	}
	service.workflowStepGetter = stepGetter
	deliveries := service.repo.(repository.AgentDeliveryRepository)
	_, err = deliveries.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: submissionID, SessionID: session.ID, IncarnationID: incarnationID,
		HarnessGeneration: 1, OwnerGeneration: 1, DispatchAttemptID: "attempt-low-disk-stop-race",
		PayloadHash: "hash-low-disk-stop-race", Payload: []byte("interrupted prompt"),
		State: models.DeliverySubmissionDispatching,
	})
	require.NoError(t, err)
	projectOrchestratorDeliveryEvent(t, repo, ctx,
		persistedTerminalEvent(session.ID, incarnationID, 1, submissionID, streamID, "error"))
	stop := watcher.AgentEventData{
		TaskID: session.TaskID, SessionID: session.ID, AgentExecutionID: "execution-low-disk",
		TurnID: turnID, DeliveryStreamID: streamID,
		DeliveryIncarnationID: incarnationID, DeliveryHarnessGeneration: 1,
		DeliverySequence: 1, DeliverySubmissionID: submissionID,
		DeliveryOutcome: string(models.DeliverySubmissionFailed),
		Storage:         &models.AgentErrorStorage{Reason: models.AgentStorageReasonFilesystemFull},
	}
	type result struct {
		handled bool
		err     error
	}
	done := make(chan result, 1)
	go func() {
		handled, settleErr, _ := service.handleLowDiskStorageStop(ctx, stop, session)
		done <- result{handled: handled, err: settleErr}
	}()
	select {
	case <-patchEntered:
	case <-time.After(time.Second):
		t.Fatal("low-disk settlement did not reach turn metadata update")
	}
	endCancel := service.beginCancelInFlight(session.ID)
	defer endCancel()
	close(allowPatch)
	select {
	case settled := <-done:
		require.True(t, settled.handled)
		require.ErrorIs(t, settled.err, errLowDiskResumeSuperseded)
	case <-time.After(time.Second):
		t.Fatal("low-disk settlement did not yield to explicit Stop")
	}
	require.Empty(t, messageCreator.sessionMessages,
		"an explicit Stop superseding continuation must not show a failed-scheduling notice")
	require.Nil(t, loadLowDiskResumeRecord(t, service))
}

func TestLowDiskResumeYieldsToUser(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())
	_, err := service.messageQueue.QueueMessageWithMetadata(
		context.Background(), "session-low-disk", "task-low-disk", "user follow-up", "",
		"user-42", false, nil, nil,
	)
	require.NoError(t, err)

	service.dispatchLowDiskResume(context.Background(), "session-low-disk", "submission-low-disk")

	require.Nil(t, loadLowDiskResumeRecord(t, service))
	identity, err := service.messageQueue.ResolveSessionIdentity(context.Background(), "task-low-disk", "session-low-disk")
	require.NoError(t, err)
	status, err := service.messageQueue.Snapshot(context.Background(), identity)
	require.NoError(t, err)
	require.Len(t, status.Entries, 1)
	require.Equal(t, "user follow-up", status.Entries[0].Content)
}

func TestLowDiskResumeClearsOnAcceptedUserQueueAdmission(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())
	ctx := context.Background()

	err := service.WithUserQueueAdmission(ctx, "session-low-disk", func() (bool, error) {
		_, queueErr := service.messageQueue.QueueMessageWithMetadata(
			ctx, "session-low-disk", "task-low-disk", "user follow-up", "",
			"user-42", false, nil, nil,
		)
		return queueErr == nil, queueErr
	})

	require.NoError(t, err)
	require.Nil(t, loadLowDiskResumeRecord(t, service))
}

func TestLowDiskResumePromptAdmissionClearWaitsForAcceptance(t *testing.T) {
	service, _, repo := capacityTestService(t, 1)
	ctx := context.Background()
	const (
		taskID      = "task-low-disk"
		sessionID   = "session-low-disk"
		executionID = "execution-low-disk"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)
	markTargetPromptReady(t, service, taskID, sessionID, executionID)
	service.sessionCeiling.admit(ctx, admissionRequest{
		taskID: "filler-task", sessionID: "filler-session", origin: launchOriginAutomatic, seam: "filler",
	})
	record := waitingLowDiskResumeRecord()
	record.ResumeCount = 2
	setLowDiskResumeRecord(t, service, record)
	_, err := service.PromptTask(ctx, taskID, sessionID, "refused by capacity", "", false, nil, false)
	require.True(t, IsMessageTurnCapacityRefusal(err), "the real prompt entry point must reach capacity refusal")
	require.NotNil(t, loadLowDiskResumeRecord(t, service), "a prompt rejected before admission must retain its resume record")

	service.releaseCeilingReservation("filler-session")
	_, err = service.PromptTask(ctx, taskID, sessionID, "accepted user input", "", false, nil, false)
	require.NoError(t, err)
	require.Nil(t, loadLowDiskResumeRecord(t, service), "accepted user input resets the consecutive resume count")
	require.False(t, seam3PromptEnsureNonReconstructableOptionsSet(promptTaskOptions{
		userInitiatedPrompt: true,
	}), "user ownership alone must not change prompt ensure refusal handling")
}

func TestLowDiskResumeSurvivesRefusedSessionDelete(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())
	service.setSessionResetInProgress("session-low-disk", true)

	err := service.DeleteSession(context.Background(), "session-low-disk")

	require.ErrorIs(t, err, ErrSessionResetInProgress)
	require.NotNil(t, loadLowDiskResumeRecord(t, service), "a refused delete must retain its pending continuation")
}

func TestLowDiskResumeYieldsToStop(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())
	endCancel := service.beginCancelInFlight("session-low-disk")
	defer endCancel()

	service.dispatchLowDiskResume(context.Background(), "session-low-disk", "submission-low-disk")

	endCancel()
	require.NotNil(t, loadLowDiskResumeRecord(t, service))
	service.clearLowDiskResumeAfterUserAction(context.Background(), "session-low-disk")
	require.Nil(t, loadLowDiskResumeRecord(t, service))
}

func TestLowDiskResumeYieldsToPendingClarification(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	repo := service.repo.(*sqliterepo.Repository)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTurn(context.Background(), &models.Turn{
		ID: "turn-clarification", TaskSessionID: "session-low-disk", TaskID: "task-low-disk", StartedAt: now,
	}))
	require.NoError(t, repo.CreateMessage(context.Background(), &models.Message{
		ID: "clarification-low-disk", TaskSessionID: "session-low-disk", TaskID: "task-low-disk",
		TurnID: "turn-clarification", AuthorType: models.MessageAuthorAgent,
		Type: "clarification_request", Content: "Confirm the interrupted command?", CreatedAt: now,
		Metadata: map[string]interface{}{"pending_id": "pending-low-disk", "status": "pending"},
	}))

	service.dispatchLowDiskResume(context.Background(), "session-low-disk", "submission-low-disk")

	require.Nil(t, loadLowDiskResumeRecord(t, service))
	identity, err := service.messageQueue.ResolveSessionIdentity(context.Background(), "task-low-disk", "session-low-disk")
	require.NoError(t, err)
	status, err := service.messageQueue.Snapshot(context.Background(), identity)
	require.NoError(t, err)
	require.Empty(t, status.Entries)
}

func TestLowDiskResumeClearsWhenWorkflowStepChanges(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())

	service.clearLowDiskResumeForTaskStep(context.Background(), "task-low-disk", "step-current")

	require.Nil(t, loadLowDiskResumeRecord(t, service))
}

func TestLowDiskResumeClearAfterSessionMetadataRewrite(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())
	ctx := context.Background()
	session, err := service.repo.GetTaskSession(ctx, "session-low-disk")
	require.NoError(t, err)
	require.NoError(t, service.repo.UpdateSessionMetadata(ctx, session.ID, session.Metadata))

	service.clearLowDiskResumeAfterUserAction(ctx, session.ID)

	require.Nil(t, loadLowDiskResumeRecord(t, service))
}
