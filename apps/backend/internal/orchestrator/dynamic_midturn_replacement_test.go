package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const midTurnUserRequest = "Start the long background job"

func (f *midTurnFixture) setPersistedTaskState(state v1.TaskState) {
	f.t.Helper()
	mockRepo, ok := f.svc.taskRepo.(*mockTaskRepo)
	require.True(f.t, ok)
	require.NoError(f.t, mockRepo.UpdateTaskState(f.ctx, f.taskID, state))
	require.NoError(f.t, f.repo.UpdateTaskState(f.ctx, f.taskID, state))
	f.svc.taskRepo = newTaskServiceStateRepository(f.repo, bus.NewMemoryEventBus(testLogger()))
}

// recordSuccessorLaunches runs the real successor launcher against a resumable
// runtime row of the failed candidate and a saved user request.
func (f *midTurnFixture) recordSuccessorLaunches() *[]executor.LaunchAgentRequest {
	f.t.Helper()
	f.launch = true
	launches := &[]executor.LaunchAgentRequest{}
	f.svc.agentManager.(*mockAgentManager).launchAgentFunc = func(
		_ context.Context, request *executor.LaunchAgentRequest,
	) (*executor.LaunchAgentResponse, error) {
		*launches = append(*launches, *request)
		return &executor.LaunchAgentResponse{AgentExecutionID: "execution-successor"}, nil
	}
	f.svc.executor.SetOnExecutionReplacementStopOwnerRegistration(f.svc.RegisterExecutionReplacementStopOwner)
	require.NoError(f.t, f.repo.UpsertExecutorRunning(f.ctx, &models.ExecutorRunning{
		ID: f.session, SessionID: f.session, TaskID: f.taskID, AgentExecutionID: f.execution,
		ExecutionProfileID: "candidate-1", Status: "ready", Resumable: true,
	}))
	now := time.Now().UTC()
	require.NoError(f.t, f.repo.CreateTurn(f.ctx, &models.Turn{
		ID: "turn-" + f.session, TaskSessionID: f.session, TaskID: f.taskID,
		StartedAt: now, CompletedAt: &now, CreatedAt: now, UpdatedAt: now,
	}))
	require.NoError(f.t, f.repo.CreateMessage(f.ctx, &models.Message{
		ID: "message-" + f.session, TaskID: f.taskID, TaskSessionID: f.session, TurnID: "turn-" + f.session,
		AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage,
		Content: midTurnUserRequest, CreatedAt: now,
	}))
	return launches
}

func (f *midTurnFixture) failWithUsageLimit(nativeAsync bool) {
	f.t.Helper()
	const message = "You've hit your 5-hour limit · resets 3:50am (UTC)"
	session, err := f.repo.GetTaskSession(f.ctx, f.session)
	require.NoError(f.t, err)
	data := watcher.AgentEventData{
		TaskID: f.taskID, SessionID: f.session, AgentExecutionID: f.execution, PromptGeneration: 1,
		ExecutionProfileID: session.ExecutionProfileID,
		NativeAsyncFailure: nativeAsync, AgentID: "claude-acp", ErrorMessage: message,
		ProviderError: &streams.ProviderError{
			Source: streams.ProviderErrorSourceACPPrompt, ProviderID: "claude-acp", Message: message,
			RPCCode: -32003, ErrorKind: "rate_limit_error",
		},
	}
	// The provider accepted a launched successor's first prompt before the turn
	// failed, and the failure names that launch attempt.
	registry := f.svc.resumeAttemptStore()
	if attempt, active := registry.current(f.session); active {
		data.AttemptID = attempt.identity()
		require.True(f.t, registry.accept(attempt, f.execution))
		registry.finishAfterInitialPromptAcceptance(attempt)
	}
	f.svc.handleAgentFailed(f.ctx, data)
	f.svc.dynamicSuccessorWorkers.Wait()
}

func requireContinuationLaunch(t *testing.T, launches []executor.LaunchAgentRequest) {
	t.Helper()
	require.Len(t, launches, 1)
	require.Equal(t, "candidate-2", launches[0].AgentProfileID)
	instruction, reference, packaged := strings.Cut(launches[0].TaskDescription, "[Kandev continuation package:")
	require.True(t, packaged)
	require.Contains(t, instruction, midTurnContinuationPrompt)
	require.NotContains(t, instruction, midTurnUserRequest, "the earlier request must not run again")
	require.Contains(t, reference, midTurnUserRequest)
	require.Empty(t, launches[0].Attachments)
}

// The failed turn's cleanup owns the old execution's teardown before the
// handoff replaces that execution.
func TestMidTurnFailover_LaunchesSuccessorAfterFailureCleanup(t *testing.T) {
	f := newMidTurnFixture(t, "midturn-cleanup", true)
	launches := f.recordSuccessorLaunches()
	f.observeOutput()
	f.svc.lastTurnPrompt.Store(f.session, capturedPrompt{
		text: midTurnUserRequest, planMode: true, attachments: []v1.MessageAttachment{{Type: "image", Data: "aW1hZ2U="}},
	})

	f.failWithUsageLimit(false)

	require.Equal(t, 1, f.requestCount())
	require.NoError(t, f.launchErr)
	requireContinuationLaunch(t, *launches)
	require.True(t, f.svc.executionTeardownPreservesActiveTurn(f.session, f.execution),
		"a late stop event of the failed execution must not complete the successor's turn")
	stored, ok := f.svc.lastTurnPrompt.Load(f.session)
	require.True(t, ok)
	require.True(t, stored.(capturedPrompt).planMode, "the successor must stay in plan mode")
}

// A handoff that the session ceiling deferred is replayed without the
// automatic route action's context.
func TestMidTurnFailover_DeferredLaunchKeepsContinuationPrompt(t *testing.T) {
	f := newMidTurnFixture(t, "midturn-deferred", true)
	launches := f.recordSuccessorLaunches()
	f.launch = false
	f.fail(rateLimited())
	require.Equal(t, 1, f.requestCount())
	task, err := f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, err)

	result := f.svc.replayCeilingLaunchDynamicRelaunch(f.ctx, task, seam5DynamicRelaunchPayload(
		watcher.AgentEventData{TaskID: f.taskID, SessionID: f.session, AgentExecutionID: f.execution}, "candidate-2",
	))

	require.Equal(t, ceilingReplaySucceededResult(), result)
	requireContinuationLaunch(t, *launches)
}

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8
func TestMidTurnFailover_ContinuesConversationOfCompletedTask(t *testing.T) {
	f := newMidTurnFixture(t, "midturn-completed-task", true)
	launches := f.recordSuccessorLaunches()
	f.setPersistedTaskState(v1.TaskStateCompleted)
	f.svc.executor.SetOnTaskRuntimeStateReconcile(f.svc.reconcileTaskStateForRuntime)
	f.observeOutput()
	f.svc.lastTurnPrompt.Store(f.session, capturedPrompt{text: midTurnUserRequest, planMode: true})

	f.failWithUsageLimit(false)

	require.Equal(t, 1, f.requestCount())
	require.NoError(t, f.launchErr)
	requireContinuationLaunch(t, *launches)
	f.svc.setSessionRunningForExecution(f.ctx, f.taskID, f.session, "execution-successor")
	task, err := f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateCompleted, task.State)

	f.svc.setSessionWaitingForInput(f.ctx, f.taskID, f.session)
	task, err = f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateCompleted, task.State)
}

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8
func TestMidTurnFailover_DeferredLaunchContinuesCompletedTask(t *testing.T) {
	f := newMidTurnFixture(t, "midturn-deferred-completed", true)
	launches := f.recordSuccessorLaunches()
	f.launch = false
	f.fail(rateLimited())
	require.Equal(t, 1, f.requestCount())
	f.setPersistedTaskState(v1.TaskStateCompleted)
	task, err := f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, err)

	result := f.svc.replayCeilingLaunchDynamicRelaunch(f.ctx, task, seam5DynamicRelaunchPayload(
		watcher.AgentEventData{TaskID: f.taskID, SessionID: f.session, AgentExecutionID: f.execution}, "candidate-2",
	))

	require.Equal(t, ceilingReplaySucceededResult(), result)
	requireContinuationLaunch(t, *launches)
	task, err = f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateCompleted, task.State)
}

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8
func TestDynamicRouteAction_FailedRouteRetryRefusesCompletedTask(t *testing.T) {
	f := newMidTurnFixture(t, "midturn-completed-retry", true)
	launches := f.recordSuccessorLaunches()
	f.setPersistedTaskState(v1.TaskStateCompleted)
	f.svc.executor.SetOnTaskRuntimeStateReconcile(f.svc.reconcileTaskStateForRuntime)
	f.svc.lastTurnPrompt.Store(f.session, capturedPrompt{text: midTurnUserRequest, planMode: true})

	decision, err := f.engine.SelectContextWithReason(
		f.ctx, f.session, midTurnProfile, 1, "candidate-1", agentruntime.RouteReasonAutoFailedRouteRetry,
	)
	require.NoError(t, err)
	session, err := f.repo.GetTaskSession(f.ctx, f.session)
	require.NoError(t, err)
	session.ExecutionProfileID = decision.ExecutionProfileID
	session.RouteGeneration = decision.Generation
	session.RouteState = decision.Status
	session.RouteReason = decision.Reason
	require.NoError(t, f.repo.UpdateTaskSession(f.ctx, session))

	err = f.svc.LaunchDynamicRouteAction(withAutomaticRouteAction(f.ctx, 1), f.session)

	require.ErrorContains(t, err, "dynamic route action successor launch failed")
	require.Empty(t, *launches)
	task, err := f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateCompleted, task.State)
	session, err = f.repo.GetTaskSession(f.ctx, f.session)
	require.NoError(t, err)
	require.Equal(t, "action_required", session.RouteState)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
}

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8
func TestDynamicRouteAction_FailedRouteRetryDeferredOnCeilingDropsAfterTwoSweeps(t *testing.T) {
	f := newMidTurnFixture(t, "midturn-completed-retry-ceiling", true)
	launches := f.recordSuccessorLaunches()
	f.svc.sessionCeiling = newSessionCeilingController(1, nil, nil)
	occupant := f.svc.sessionCeiling.admit(f.ctx, admissionRequest{
		taskID: "capacity-occupant", sessionID: "capacity-occupant-session",
		origin: launchOriginAutomatic, seam: "test",
	})
	require.True(t, occupant.admitted)

	decision, err := f.engine.SelectContextWithReason(
		f.ctx, f.session, midTurnProfile, 1, "candidate-1", agentruntime.RouteReasonAutoFailedRouteRetry,
	)
	require.NoError(t, err)
	session, err := f.repo.GetTaskSession(f.ctx, f.session)
	require.NoError(t, err)
	session.ExecutionProfileID = decision.ExecutionProfileID
	session.RouteGeneration = decision.Generation
	session.RouteState = decision.Status
	session.RouteReason = decision.Reason
	require.NoError(t, f.repo.UpdateTaskSession(f.ctx, session))

	err = f.svc.LaunchDynamicRouteAction(withAutomaticRouteAction(f.ctx, 1), f.session)
	require.NoError(t, err)
	require.Empty(t, *launches)
	deferred := deferredLaunchOf(t, f.svc, f.taskID)
	require.NotNil(t, deferred)
	payload, ok := deferred[models.CeilingLaunchPayloadKey].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, string(agentruntime.RouteReasonAutoFailedRouteRetry), payload[ceilingDynamicRouteReasonKey])

	f.setPersistedTaskState(v1.TaskStateCompleted)
	f.svc.sessionCeiling.release(occupant.reservationKey)
	// Model a prior failed sweep that reset the session before the completed
	// task guard could refuse its launch.
	session, err = f.repo.GetTaskSession(f.ctx, f.session)
	require.NoError(t, err)
	session.State = models.TaskSessionStateCreated
	require.NoError(t, f.repo.UpdateTaskSession(f.ctx, session))
	task, err := f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, err)

	f.svc.retryOneDeferredCeilingLaunch(f.ctx, task)
	firstSweepSession, err := f.repo.GetTaskSession(f.ctx, f.session)
	require.NoError(t, err)
	firstSweepLaunchCount := len(*launches)

	f.svc.retryOneDeferredCeilingLaunch(f.ctx, task)

	session, err = f.repo.GetTaskSession(f.ctx, f.session)
	require.NoError(t, err)
	task, err = f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, err)
	require.Empty(t, *launches, "ceiling retries must never launch a completed-task failed-route retry")
	require.Zero(t, firstSweepLaunchCount)
	require.Equal(t, models.TaskSessionStateWaitingForInput, firstSweepSession.State)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	require.Equal(t, "action_required", session.RouteState)
	require.Equal(t, v1.TaskStateCompleted, task.State)
	require.Nil(t, deferredLaunchOf(t, f.svc, f.taskID), "the terminally refused replay must be dropped")
}

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8
func TestMidTurnFailover_DoesNotContinueCancelledTask(t *testing.T) {
	f := newMidTurnFixture(t, "midturn-cancelled-task", true)
	launches := f.recordSuccessorLaunches()
	f.setPersistedTaskState(v1.TaskStateCancelled)
	f.observeOutput()
	f.svc.lastTurnPrompt.Store(f.session, capturedPrompt{text: midTurnUserRequest, planMode: true})

	f.failWithUsageLimit(false)

	require.Equal(t, 1, f.requestCount())
	require.Error(t, f.launchErr)
	require.Empty(t, *launches)
	task, err := f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateCancelled, task.State)
}

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8
func TestScheduleTaskForSessionRefusesCompletedTask(t *testing.T) {
	f := newMidTurnFixture(t, "midturn-refuse-completed-task", true)
	f.setPersistedTaskState(v1.TaskStateCompleted)

	err := f.svc.scheduleTaskForSession(f.ctx, f.taskID, f.session)

	require.ErrorContains(t, err, "cannot schedule session")
	task, loadErr := f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, loadErr)
	require.Equal(t, v1.TaskStateCompleted, task.State)
}
