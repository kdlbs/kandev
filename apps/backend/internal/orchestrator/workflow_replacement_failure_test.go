package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

func TestCreateNewSessionForStepKeepsCurrentSessionWhenWorkspaceAttachFails(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-workflow-attach", "session-workflow-current", "step-one")
	current, err := repo.GetTaskSession(ctx, "session-workflow-current")
	require.NoError(t, err)
	current.State = models.TaskSessionStateRunning
	current.AgentProfileID = "profile-old"
	current.ExecutorID = models.ExecutorIDWorktree
	current.TaskEnvironmentID = "environment-workflow-attach"
	require.NoError(t, repo.UpdateTaskSession(ctx, current))
	require.NoError(t, repo.SetSessionPrimary(ctx, current.ID))
	current.IsPrimary = true
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: current.TaskEnvironmentID, TaskID: current.TaskID,
		ExecutorType: string(models.ExecutorTypeLocal), Status: models.TaskEnvironmentStatusReady,
	}))
	seedExecutorRunning(t, repo, current.ID, current.TaskID, "source-execution")

	unrelatedTaskError := models.TaskLaunchError{
		Message: "Unrelated task launch failure", OccurredAt: time.Now().UTC(), StampValue: "unrelated-task-stamp",
	}
	require.NoError(t, repo.SetTaskMetadataKey(ctx, current.TaskID, models.MetaKeyLastLaunchError, unrelatedTaskError))

	taskRepo := newMockTaskRepo()
	taskRepo.tasks[current.TaskID] = &v1.Task{
		ID: current.TaskID, WorkspaceID: "ws1", Title: "Test Task", State: v1.TaskStateInProgress,
	}
	attachErr := errors.New("retained plugin workspace identity refused")
	var launchRequest *executor.LaunchAgentRequest
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launchRequest = req
			return nil, attachErr
		},
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.messageCreator = newServiceBackedMessageCreator(repo)
	eventBus := bus.NewMemoryEventBus(testLogger())
	t.Cleanup(eventBus.Close)
	svc.eventBus = eventBus
	stateEvents := make(chan map[string]interface{}, 8)
	historyAtPublication := make(chan int, 8)
	if _, err := eventBus.Subscribe(events.TaskSessionStateChanged, func(_ context.Context, event *bus.Event) error {
		data, ok := event.Data.(map[string]interface{})
		if !ok {
			return nil
		}
		if data["new_state"] == string(models.TaskSessionStateFailed) {
			historyAtPublication <- countSessionErrorHistory(ctx, t, repo, models.StringFromAny(data["session_id"]))
		}
		stateEvents <- data
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	turnStarts := make(chan map[string]interface{}, 8)
	if _, err := eventBus.Subscribe(events.TurnStarted, func(_ context.Context, event *bus.Event) error {
		if data, ok := event.Data.(map[string]interface{}); ok {
			turnStarts <- data
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	svc.executor.SetOnSessionStateTransition(svc.transitionTaskSessionState)
	svc.executor.SetOnLaunchFailed(svc.handleLaunchFailed)
	svc.executor.SetOnEarlyLaunchTaskStateReconcile(svc.reconcileTaskStateForEarlyLaunchFailure)

	_, err = svc.createNewSessionForStep(ctx, current.TaskID, current, "profile-new")
	require.ErrorIs(t, err, attachErr)

	require.NotNil(t, launchRequest)
	require.False(t, launchRequest.StartAgent, "workspace-only attach must not start an agent")
	require.NotEqual(t, current.ID, launchRequest.SessionID)
	require.Empty(t, agentMgr.startAgentProcessCalls, "the failed attach must not start a process")
	require.Empty(t, agentMgr.capturedPrompts, "the failed attach must not send a prompt")

	persistedSource, err := repo.GetTaskSession(ctx, current.ID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateRunning, persistedSource.State)
	require.True(t, persistedSource.IsPrimary)
	require.Empty(t, persistedSource.ErrorMessage)

	replacement := workflowReplacementSessions(t, repo, current.TaskID, current.ID)
	require.Equal(t, models.TaskSessionStateFailed, replacement.State)
	require.False(t, replacement.IsPrimary)
	require.NotNil(t, replacement.CompletedAt)
	require.Equal(t, workflowReplacementAttachFailureMessage, replacement.ErrorMessage)
	require.Empty(t, replacement.AgentExecutionID, "the replacement must not adopt the source execution")
	_, runningErr := repo.GetExecutorRunningBySessionID(ctx, replacement.ID)
	require.ErrorIs(t, runningErr, models.ErrExecutorRunningNotFound)

	lastError, ok := models.LoadLastAgentError(replacement.Metadata)
	require.True(t, ok)
	require.NotEmpty(t, lastError.Stamp())
	require.Equal(t, models.ErrorScopeSession, lastError.Scope)
	require.Equal(t, models.LaunchErrorPhaseBootstrap, lastError.Phase)
	require.Equal(t, models.LaunchErrorCategoryGenericLaunchFailure, lastError.Code)
	require.Contains(t, lastError.Details, attachErr.Error())
	require.Equal(t, []string{models.RecoveryActionRetryLaunch}, lastError.RecoveryActions)

	replacementHistory := sessionStatusMessages(t, repo, replacement.ID)
	require.Len(t, replacementHistory, 1)
	require.Equal(t, lastError.Stamp(), replacementHistory[0].Metadata["error_stamp"])
	require.Equal(t, recoveryStatusMessageID(replacement.ID, lastError.Stamp()), replacementHistory[0].ID)
	require.Equal(t, true, replacementHistory[0].Metadata["recovery_actions"])
	require.NotEmpty(t, replacementHistory[0].Metadata["actions"])
	require.Equal(t, models.LaunchErrorPhaseBootstrap, replacementHistory[0].Metadata["phase"])
	require.Equal(t, 1, <-historyAtPublication, "the history marker must be visible when FAILED is published")

	_, err = repo.GetActiveTurnBySessionID(ctx, replacement.ID)
	require.ErrorIs(t, err, sql.ErrNoRows, "the completed recovery entry must not leave an active turn")
	turns, err := repo.ListTurnsBySession(ctx, replacement.ID)
	require.NoError(t, err)
	require.Len(t, turns, 1)
	require.NotNil(t, turns[0].CompletedAt)
	require.Equal(t, true, turns[0].Metadata[models.TurnMetaKeyLifecycleOnly])
	require.Empty(t, drainTurnStartEvents(turnStarts, replacement.ID), "lifecycle history must not publish turn.started")
	require.Empty(t, agentMgr.capturedPrompts)

	sourceNotices := sessionStatusMessages(t, repo, current.ID)
	require.Len(t, sourceNotices, 1)
	notice := sourceNotices[0]
	require.Equal(t, workflowReplacementAttachFailureKind, notice.Metadata["kind"])
	require.Equal(t, "warning", notice.Metadata["variant"])
	require.Equal(t, replacement.ID, notice.Metadata["destination_session_id"])
	_, hasRecoveryActions := notice.Metadata["recovery_actions"]
	require.False(t, hasRecoveryActions)
	_, hasErrorStamp := notice.Metadata["error_stamp"]
	require.False(t, hasErrorStamp)
	require.Equal(t,
		workflowReplacementAttachFailureMessageID(current.TaskID, replacement.ID),
		notice.ID,
	)

	states := drainWorkflowStateEvents(stateEvents, replacement.ID)
	require.Len(t, states, 1)
	require.Equal(t, string(models.TaskSessionStateCreated), states[0]["old_state"])
	require.Equal(t, string(models.TaskSessionStateFailed), states[0]["new_state"])

	task, err := repo.GetTask(ctx, current.TaskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateInProgress, task.State, "a secondary attach refusal must not fail the task")
	retainedTaskError, ok := models.LoadTaskLaunchError(task.Metadata)
	require.True(t, ok)
	require.Equal(t, unrelatedTaskError.Stamp(), retainedTaskError.Stamp(), "an unrelated task error must keep its stamp")

	// A duplicate delivery of the same refusal must not rewrite the accepted
	// failure or add a second source notice.
	require.NoError(t, svc.settleWorkflowReplacementAttachFailure(ctx, current.TaskID, current.ID, replacement, attachErr))
	reloaded, err := repo.GetTaskSession(ctx, replacement.ID)
	require.NoError(t, err)
	retained, ok := models.LoadLastAgentError(reloaded.Metadata)
	require.True(t, ok)
	require.Equal(t, lastError.Stamp(), retained.Stamp())
	require.Len(t, sessionStatusMessages(t, repo, replacement.ID), 1)
	require.Len(t, sessionStatusMessages(t, repo, current.ID), 1)
	require.Empty(t, drainWorkflowStateEvents(stateEvents, replacement.ID))
}

func TestWorkflowReplacementAttachFailureOwnership(t *testing.T) {
	ctx := context.Background()

	t.Run("skips retryable recovery guards", func(t *testing.T) {
		repo, svc, current, destination := workflowReplacementFailureFixture(t)
		guard := &agentruntime.SessionRecoveryGuardError{SessionID: destination.ID, Retryable: true}
		require.NoError(t, svc.settleWorkflowReplacementAttachFailure(ctx, current.TaskID, current.ID, destination, guard))
		persisted, err := repo.GetTaskSession(ctx, destination.ID)
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateCreated, persisted.State)
		require.Empty(t, persisted.ErrorMessage)
		require.Empty(t, sessionStatusMessages(t, repo, current.ID))
	})

	t.Run("skips a switched launch", func(t *testing.T) {
		repo, svc, current, destination := workflowReplacementFailureFixture(t)
		switched := &executor.SessionStateSwitchedError{
			SessionID: destination.ID, State: models.TaskSessionStateRunning,
		}
		require.NoError(t, svc.settleWorkflowReplacementAttachFailure(ctx, current.TaskID, current.ID, destination, switched))
		persisted, err := repo.GetTaskSession(ctx, destination.ID)
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateCreated, persisted.State)
		require.Empty(t, sessionStatusMessages(t, repo, current.ID))
	})

	t.Run("rejects a superseded queue incarnation", func(t *testing.T) {
		repo, svc, current, destination := workflowReplacementFailureFixture(t)
		destination.QueueIncarnationID = "superseded-incarnation"
		require.NoError(t, svc.settleWorkflowReplacementAttachFailure(ctx, current.TaskID, current.ID, destination, errors.New("attach refused")))
		persisted, err := repo.GetTaskSession(ctx, destination.ID)
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateCreated, persisted.State)
		require.Empty(t, persisted.ErrorMessage)
		require.Empty(t, sessionStatusMessages(t, repo, current.ID))
	})
}

type failDestinationHistoryCreator struct {
	*serviceBackedMessageCreator
	failSessionID string
	err           error
}

func (c *failDestinationHistoryCreator) CreateSessionLifecycleMessageIdempotent(
	ctx context.Context,
	messageID, taskID, content, sessionID, messageType string,
	metadata map[string]interface{},
) error {
	if sessionID == c.failSessionID {
		return c.err
	}
	return c.serviceBackedMessageCreator.CreateSessionLifecycleMessageIdempotent(
		ctx, messageID, taskID, content, sessionID, messageType, metadata,
	)
}

func TestWorkflowReplacementAttachFailureHistoryErrorStillPublishes(t *testing.T) {
	ctx := context.Background()
	repo, svc, current, destination := workflowReplacementFailureFixture(t)
	historyErr := errors.New("history store unavailable")
	svc.messageCreator = &failDestinationHistoryCreator{
		serviceBackedMessageCreator: newServiceBackedMessageCreator(repo),
		failSessionID:               destination.ID,
		err:                         historyErr,
	}
	eventBus := bus.NewMemoryEventBus(testLogger())
	t.Cleanup(eventBus.Close)
	svc.eventBus = eventBus
	stateEvents := make(chan map[string]interface{}, 4)
	if _, err := eventBus.Subscribe(events.TaskSessionStateChanged, func(_ context.Context, event *bus.Event) error {
		if data, ok := event.Data.(map[string]interface{}); ok {
			stateEvents <- data
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	err := svc.settleWorkflowReplacementAttachFailure(ctx, current.TaskID, current.ID, destination, errors.New("attach refused"))
	require.ErrorIs(t, err, historyErr)
	persisted, err := repo.GetTaskSession(ctx, destination.ID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateFailed, persisted.State)
	require.Empty(t, sessionStatusMessages(t, repo, destination.ID), "failed history persistence must not create a partial entry")
	require.Len(t, sessionStatusMessages(t, repo, current.ID), 1, "the source notice must still be attempted")
	require.Len(t, drainWorkflowStateEvents(stateEvents, destination.ID), 1, "the accepted transition must still publish")

	// The destination is already FAILED. A later delivery must finish the
	// missing history and source notice without a new terminal event.
	svc.messageCreator = newServiceBackedMessageCreator(repo)
	require.NoError(t, svc.settleWorkflowReplacementAttachFailure(ctx, current.TaskID, current.ID, destination, errors.New("attach refused again")))
	require.Len(t, sessionStatusMessages(t, repo, destination.ID), 1, "retry must complete the missing history")
	require.Len(t, sessionStatusMessages(t, repo, current.ID), 1, "retry must not duplicate the source notice")
	require.Empty(t, drainWorkflowStateEvents(stateEvents, destination.ID), "retry must not publish another terminal event")
}

func newDynamicAttachFailureService(
	t *testing.T,
	launchAgent func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error),
) (*sqliterepo.Repository, *Service, *models.TaskSession) {
	t.Helper()
	taskRepo, current := seedDynamicWorkflowSwitch(t)
	resolver := newWorkflowDynamicProfileResolver(t, "profile-dynamic", "profile-concrete")
	agentManager := &mockAgentManager{repoForExecutionLookup: taskRepo, launchAgentFunc: launchAgent}
	schedulerRepo := newMockTaskRepo()
	schedulerRepo.tasks[current.TaskID] = &v1.Task{ID: current.TaskID, WorkspaceID: "ws1", Title: "Test Task"}
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-work"] = &wfmodels.WorkflowStep{ID: "step-work", WorkflowID: "wf1", Name: "Work"}
	svc := createTestServiceWithScheduler(taskRepo, stepGetter, schedulerRepo, agentManager)
	svc.SetProfileExecutionResolver(resolver)
	svc.messageCreator = newServiceBackedMessageCreator(taskRepo)
	svc.executor.SetOnSessionStateTransition(svc.transitionTaskSessionState)
	svc.executor.SetOnLaunchFailed(svc.handleLaunchFailed)
	svc.executor.SetOnEarlyLaunchTaskStateReconcile(svc.reconcileTaskStateForEarlyLaunchFailure)
	return taskRepo, svc, current
}

func TestWorkflowReplacementAttachFailureSkipsRouteMarkForRetryableGuard(t *testing.T) {
	ctx := context.Background()
	repo, svc, current := newDynamicAttachFailureService(t, func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		return nil, &agentruntime.SessionRecoveryGuardError{Retryable: true}
	})
	_, err := svc.createNewSessionForStep(ctx, current.TaskID, current, "profile-dynamic")
	require.Error(t, err)

	replacement := workflowReplacementSessions(t, repo, current.TaskID, current.ID)
	require.Equal(t, models.TaskSessionStateCreated, replacement.State)
	require.Equal(t, "starting", replacement.RouteState, "a retryable refusal must keep the route retryable")
	require.Empty(t, sessionStatusMessages(t, repo, replacement.ID))
	require.Empty(t, sessionStatusMessages(t, repo, current.ID))
}

func TestWorkflowReplacementAttachFailureAlreadyRunningSkipsRouteMark(t *testing.T) {
	ctx := context.Background()
	repo, svc, current := newDynamicAttachFailureService(t, func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		return nil, executor.ErrExecutionAlreadyRunning
	})
	_, err := svc.createNewSessionForStep(ctx, current.TaskID, current, "profile-dynamic")
	require.Error(t, err)

	replacement := workflowReplacementSessions(t, repo, current.TaskID, current.ID)
	require.Equal(t, models.TaskSessionStateCreated, replacement.State)
	require.Equal(t, "starting", replacement.RouteState, "an already-running launch must keep its route retry claim")
	require.Empty(t, sessionStatusMessages(t, repo, replacement.ID))
	require.Empty(t, sessionStatusMessages(t, repo, current.ID))
}

func TestWorkflowReplacementAttachFailureStaleOwnershipSkipsRouteMark(t *testing.T) {
	ctx := context.Background()
	var repo *sqliterepo.Repository
	repo, svc, current := newDynamicAttachFailureService(t, func(launchCtx context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		session, err := repo.GetTaskSession(launchCtx, req.SessionID)
		if err != nil {
			t.Fatal(err)
		}
		session.State = models.TaskSessionStateRunning
		if err := repo.UpdateTaskSession(launchCtx, session); err != nil {
			t.Fatal(err)
		}
		return nil, errors.New("attach refused after ownership changed")
	})
	_, err := svc.createNewSessionForStep(ctx, current.TaskID, current, "profile-dynamic")
	require.Error(t, err)

	replacement := workflowReplacementSessions(t, repo, current.TaskID, current.ID)
	require.Equal(t, models.TaskSessionStateRunning, replacement.State)
	require.Equal(t, "starting", replacement.RouteState, "a lost ownership check must not mark the live route")
	require.Empty(t, sessionStatusMessages(t, repo, replacement.ID))
	require.Empty(t, sessionStatusMessages(t, repo, current.ID))
}

func TestWorkflowReplacementAttachFailureSettlesWithCanceledCaller(t *testing.T) {
	callerCtx, cancel := context.WithCancel(context.Background())
	attachErr := errors.New("retained workspace attach refused")
	repo, svc, current := newDynamicAttachFailureService(t, func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		cancel()
		return nil, attachErr
	})
	eventBus := bus.NewMemoryEventBus(testLogger())
	t.Cleanup(eventBus.Close)
	svc.eventBus = eventBus
	stateEvents := make(chan map[string]interface{}, 4)
	if _, err := eventBus.Subscribe(events.TaskSessionStateChanged, func(_ context.Context, event *bus.Event) error {
		if data, ok := event.Data.(map[string]interface{}); ok {
			stateEvents <- data
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	_, err := svc.createNewSessionForStep(callerCtx, current.TaskID, current, "profile-dynamic")
	require.ErrorIs(t, err, attachErr)

	replacement := workflowReplacementSessions(t, repo, current.TaskID, current.ID)
	require.Equal(t, models.TaskSessionStateFailed, replacement.State)
	require.Equal(t, "action_required", replacement.RouteState)
	lastError, ok := models.LoadLastAgentError(replacement.Metadata)
	require.True(t, ok)
	require.Len(t, sessionStatusMessages(t, repo, replacement.ID), 1)
	require.Len(t, sessionStatusMessages(t, repo, current.ID), 1)
	states := drainWorkflowStateEvents(stateEvents, replacement.ID)
	failedEvents := 0
	for _, event := range states {
		if event["new_state"] == string(models.TaskSessionStateFailed) {
			failedEvents++
			if event["old_state"] == string(models.TaskSessionStateFailed) {
				t.Fatal("the route mirror must not publish a second FAILED transition")
			}
			require.Equal(t, "action_required", event["route_state"])
			published, parseErr := time.Parse(time.RFC3339Nano, models.StringFromAny(event["updated_at"]))
			require.NoError(t, parseErr)
			require.True(t, published.Equal(replacement.UpdatedAt), "the authoritative event must carry the mirror's updated_at")
		}
	}
	require.Equal(t, 1, failedEvents)
	require.Equal(t, lastError.Stamp(), sessionStatusMessages(t, repo, replacement.ID)[0].Metadata["error_stamp"])
}

func workflowReplacementFailureFixture(t *testing.T) (*sqliterepo.Repository, *Service, *models.TaskSession, *models.TaskSession) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-workflow-attach-ownership", "session-workflow-source", "step-one")
	current, err := repo.GetTaskSession(ctx, "session-workflow-source")
	require.NoError(t, err)
	current.State = models.TaskSessionStateRunning
	require.NoError(t, repo.UpdateTaskSession(ctx, current))
	require.NoError(t, repo.SetSessionPrimary(ctx, current.ID))

	now := time.Now().UTC()
	destination := &models.TaskSession{
		ID: "session-workflow-destination", TaskID: current.TaskID,
		QueueIncarnationID: "destination-incarnation", State: models.TaskSessionStateCreated,
		StartedAt: now, UpdatedAt: now,
	}
	require.NoError(t, repo.CreateTaskSession(ctx, destination))
	destination, err = repo.GetTaskSession(ctx, destination.ID)
	require.NoError(t, err)

	taskRepo := newMockTaskRepo()
	taskRepo.tasks[current.TaskID] = &v1.Task{ID: current.TaskID, WorkspaceID: "ws1", State: v1.TaskStateInProgress}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, &mockAgentManager{repoForExecutionLookup: repo})
	svc.messageCreator = newServiceBackedMessageCreator(repo)
	return repo, svc, current, destination
}

func workflowReplacementSessions(
	t *testing.T, repo *sqliterepo.Repository, taskID, sourceSessionID string,
) *models.TaskSession {
	t.Helper()
	sessions, err := repo.ListTaskSessions(context.Background(), taskID)
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	for _, session := range sessions {
		if session.ID != sourceSessionID {
			return session
		}
	}
	t.Fatal("replacement session was not created")
	return nil
}

func countSessionErrorHistory(
	ctx context.Context, t *testing.T, repo *sqliterepo.Repository, sessionID string,
) int {
	t.Helper()
	messages, err := repo.ListMessages(ctx, sessionID)
	require.NoError(t, err)
	count := 0
	for _, message := range messages {
		if message.Type == models.MessageTypeStatus && models.StringFromAny(message.Metadata["error_stamp"]) != "" {
			count++
		}
	}
	return count
}

func drainTurnStartEvents(events <-chan map[string]interface{}, sessionID string) []map[string]interface{} {
	var result []map[string]interface{}
	for {
		select {
		case event := <-events:
			if event["session_id"] == sessionID {
				result = append(result, event)
			}
		case <-time.After(100 * time.Millisecond):
			return result
		}
	}
}

func sessionStatusMessages(t *testing.T, repo *sqliterepo.Repository, sessionID string) []*models.Message {
	t.Helper()
	messages, err := repo.ListMessages(context.Background(), sessionID)
	require.NoError(t, err)
	status := make([]*models.Message, 0, len(messages))
	for _, message := range messages {
		if message.Type == models.MessageTypeStatus {
			status = append(status, message)
		}
	}
	return status
}

func drainWorkflowStateEvents(events <-chan map[string]interface{}, sessionID string) []map[string]interface{} {
	var result []map[string]interface{}
	for {
		select {
		case event := <-events:
			if event["session_id"] == sessionID {
				result = append(result, event)
			}
		case <-time.After(100 * time.Millisecond):
			return result
		}
	}
}
