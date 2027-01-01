package orchestrator

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type manualRecoveryAction struct {
	name            string
	value           string
	expectedProfile string
}

var manualRecoveryActions = []manualRecoveryAction{
	{name: "retry", value: "retry", expectedProfile: "candidate-2"},
	{name: "try next", value: "try_next", expectedProfile: "candidate-1"},
}

func recordManualRecoveryLaunches(f *midTurnFixture) (*mockAgentManager, *[]executor.LaunchAgentRequest) {
	f.t.Helper()
	launches := f.recordSuccessorLaunches()
	manager := f.svc.agentManager.(*mockAgentManager)
	manager.repoForExecutionLookup = f.repo
	manager.isAgentRunning = true
	manager.isAgentReadyFn = func(context.Context, string) bool { return true }
	return manager, launches
}

func makeManualRecoveryCold(manager *mockAgentManager) {
	var predecessorStopped atomic.Bool
	var postStopChecks atomic.Int32
	manager.isAgentRunningFn = func(context.Context, string) bool {
		if !predecessorStopped.Load() {
			return true
		}
		return postStopChecks.Add(1) > 1
	}
	manager.stopAgentWithReasonFunc = func(context.Context, string, string, bool) error {
		predecessorStopped.Store(true)
		return nil
	}
	manager.promptErr = executor.ErrExecutionNotFound
}

func prepareManualRecoveryAction(t *testing.T, f *midTurnFixture, action string) {
	t.Helper()
	failed, err := f.engine.SelectContextWithReason(
		f.ctx, f.session, midTurnProfile, 1, "candidate-1", "manual recovery test",
	)
	require.NoError(t, err)
	recovery, err := f.engine.MarkActionRequired(f.ctx, f.session, failed.Generation, "manual recovery test")
	require.NoError(t, err)
	session, err := f.repo.GetTaskSession(f.ctx, f.session)
	require.NoError(t, err)
	session.ExecutionProfileID = recovery.ExecutionProfileID
	session.RouteGeneration = recovery.Generation
	session.RouteState = recovery.Status
	session.RouteReason = recovery.Reason
	require.NoError(t, f.repo.UpdateTaskSession(f.ctx, session))

	decision, err := f.svc.profileExecutionResolver.ResolveRouteAction(
		f.ctx, f.session, midTurnProfile.ID, recovery.ExecutionProfileID, recovery.Generation, action,
	)
	require.NoError(t, err)
	session, err = f.repo.GetTaskSession(f.ctx, f.session)
	require.NoError(t, err)
	session.ExecutionProfileID = decision.ExecutionProfileID
	session.RouteGeneration = decision.Generation
	session.RouteState = decision.Decision.Status
	session.RouteReason = decision.Decision.Reason
	require.NoError(t, f.repo.UpdateTaskSession(f.ctx, session))
}

func TestDynamicRouteAction_ManualRecoveryStartsOnCompletedTask(t *testing.T) {
	for _, action := range manualRecoveryActions {
		for _, cold := range []bool{false, true} {
			mode := "resumable"
			if cold {
				mode = "cold"
			}
			t.Run(action.name+"/"+mode, func(t *testing.T) {
				f := newMidTurnFixture(t, "completed-manual-"+strings.ReplaceAll(action.name, " ", "-")+"-"+mode, true)
				manager, launches := recordManualRecoveryLaunches(f)
				if cold {
					makeManualRecoveryCold(manager)
				}
				f.setPersistedTaskState(v1.TaskStateCompleted)
				f.svc.executor.SetOnTaskRuntimeStateReconcile(f.svc.reconcileTaskStateForRuntime)
				f.svc.lastTurnPrompt.Store(f.session, capturedPrompt{text: midTurnUserRequest, planMode: true})
				prepareManualRecoveryAction(t, f, action.value)

				err := f.svc.LaunchDynamicRouteAction(f.ctx, f.session)

				require.NoError(t, err)
				require.Len(t, manager.capturedPromptCalls, 1)
				require.Contains(t, manager.capturedPromptCalls[0].Prompt, midTurnUserRequest)
				if cold {
					require.Len(t, *launches, 1)
				} else {
					require.Empty(t, *launches)
				}
				session, err := f.repo.GetTaskSession(f.ctx, f.session)
				require.NoError(t, err)
				require.Equal(t, action.expectedProfile, session.ExecutionProfileID)
				require.Equal(t, "active", session.RouteState)
				requireCompletedManualTask(t, f, cold)
			})
		}
	}
}

func requireCompletedManualTask(t *testing.T, f *midTurnFixture, cold bool) {
	t.Helper()
	requireCompletedTaskState(t, f)
	executionID := f.execution
	if cold {
		executionID = "execution-successor"
	}
	f.svc.setSessionRunningForExecution(f.ctx, f.taskID, f.session, executionID)
	requireCompletedTaskState(t, f)
	f.svc.setSessionWaitingForInput(f.ctx, f.taskID, f.session)
	requireCompletedTaskState(t, f)
}

func requireCompletedTaskState(t *testing.T, f *midTurnFixture) {
	t.Helper()
	task, err := f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateCompleted, task.State)
}

func TestDynamicRouteAction_ManualRecoveryOnCancelledTaskIsRefused(t *testing.T) {
	f := newMidTurnFixture(t, "cancelled-manual-recovery", true)
	manager, launches := recordManualRecoveryLaunches(f)
	f.setPersistedTaskState(v1.TaskStateCancelled)
	prepareManualRecoveryAction(t, f, "retry")

	err := f.svc.LaunchDynamicRouteAction(f.ctx, f.session)

	require.Error(t, err)
	require.Empty(t, manager.capturedPromptCalls)
	require.Empty(t, *launches)
	task, err := f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateCancelled, task.State)
}

func TestDynamicRouteAction_ManualRecoveryCeilingReplayStartsOnCompletedTask(t *testing.T) {
	for _, legacyPayload := range []bool{false, true} {
		name := "current payload"
		if legacyPayload {
			name = "legacy payload without route reason"
		}
		t.Run(name, func(t *testing.T) {
			f := newMidTurnFixture(t, "completed-manual-ceiling-"+strings.ReplaceAll(name, " ", "-"), true)
			manager, launches := recordManualRecoveryLaunches(f)
			makeManualRecoveryCold(manager)
			f.svc.lastTurnPrompt.Store(f.session, capturedPrompt{text: midTurnUserRequest, planMode: true})
			prepareManualRecoveryAction(t, f, "retry")
			session, err := f.repo.GetTaskSession(f.ctx, f.session)
			require.NoError(t, err)
			payload := seam5DynamicRelaunchPayload(watcher.AgentEventData{
				TaskID: f.taskID, SessionID: f.session, AgentExecutionID: f.execution,
			}, session.ExecutionProfileID)
			payload[ceilingDynamicRouteReasonKey] = session.RouteReason
			if legacyPayload {
				delete(payload, ceilingDynamicRouteReasonKey)
			}
			deferral := models.CeilingDeferral{
				Kind: models.CeilingLaunchDynamicRelaunch, Payload: payload,
				Origin: string(launchOriginManual), ReasonCode: ceilingReasonRefused,
				QueuedAt: time.Now().UTC(),
			}
			// Manual admissions override the ceiling, so seed the persisted replay
			// record to exercise stored-origin recovery and legacy payload handling.
			require.NoError(t, f.repo.SetTaskMetadataKey(
				f.ctx, f.taskID, models.MetaKeyDeferredLaunch, models.CeilingRecordKeys(deferral),
			))

			f.setPersistedTaskState(v1.TaskStateCompleted)
			f.svc.executor.SetOnTaskRuntimeStateReconcile(f.svc.reconcileTaskStateForRuntime)
			task, err := f.repo.GetTask(f.ctx, f.taskID)
			require.NoError(t, err)

			f.svc.retryOneDeferredCeilingLaunch(f.ctx, task)
			firstSweepLaunches := len(*launches)
			f.svc.retryOneDeferredCeilingLaunch(f.ctx, task)

			require.Equal(t, 1, firstSweepLaunches)
			require.Len(t, *launches, 1)
			require.Len(t, manager.capturedPromptCalls, 1)
			session, err = f.repo.GetTaskSession(f.ctx, f.session)
			require.NoError(t, err)
			require.Equal(t, "active", session.RouteState)
			requireCompletedManualTask(t, f, true)
			require.Nil(t, deferredLaunchOf(t, f.svc, f.taskID))
		})
	}
}
