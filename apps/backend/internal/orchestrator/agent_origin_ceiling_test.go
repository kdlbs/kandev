package orchestrator

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

const agentOriginCeilingHolder = "agent-origin-ceiling-holder"

// newFullCeilingService returns a service whose one-slot session ceiling is
// already held by an automatic start, plus a counter of agent launches.
func newFullCeilingService(t *testing.T, seeds map[string]models.TaskSessionState) (*Service, *sqliterepo.Repository, *atomic.Int32) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	taskRepo := newMockTaskRepo()
	seeds[agentOriginCeilingHolder] = models.TaskSessionStateCompleted
	for taskID, state := range seeds {
		seedTaskAndSession(t, repo, taskID, taskID+"-session", state)
		seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	}
	var launches atomic.Int32
	agentMgr := &mockAgentManager{
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launches.Add(1)
			return &executor.LaunchAgentResponse{AgentExecutionID: "agent-origin-execution"}, nil
		},
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.sessionCeiling = newSessionCeilingController(1, nil, nil)
	_, err := svc.StartTask(ctx, agentOriginCeilingHolder, "profile-1", "", "", "", "go", "", false, true, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, launches.Load())
	return svc, repo, &launches
}

// An agent that starts a task through Kandev MCP is not a direct user action,
// so a full ceiling defers its launch instead of admitting it as a manual
// override.
func TestLaunchSession_AgentOriginStartOverCeilingIsDeferred(t *testing.T) {
	ctx := context.Background()
	const taskID = "agent-origin-start"
	svc, _, launches := newFullCeilingService(t, map[string]models.TaskSessionState{
		taskID: models.TaskSessionStateCompleted,
	})

	resp, err := svc.LaunchSession(ctx, &LaunchSessionRequest{
		TaskID: taskID, Intent: IntentStart, AgentProfileID: "profile-1", Prompt: "go", Origin: LaunchOriginAutomatic,
	})

	require.NoError(t, err)
	require.EqualValues(t, 1, launches.Load(), "an agent-origin launch must not ride the manual override")
	require.NotNil(t, resp)
	require.Equal(t, activationDispositionQueued, resp.ActivationDisposition)
	record := deferredLaunchOf(t, svc, taskID)
	require.NotNil(t, record, "the refused launch must be kept for replay")
	require.Equal(t, true, record[models.CeilingDeferredKey])
	payload, ok := record[models.CeilingLaunchPayloadKey].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, string(launchOriginAutomatic), payload["origin"], "the start replay must retain its automatic admission class")
}

// The same holds for an agent-requested start of a prepared session, and the
// recorded payload keeps the automatic class for its replay.
func TestLaunchSession_AgentOriginStartCreatedOverCeilingIsDeferred(t *testing.T) {
	ctx := context.Background()
	const taskID = "agent-origin-start-created"
	svc, _, launches := newFullCeilingService(t, map[string]models.TaskSessionState{
		taskID: models.TaskSessionStateCreated,
	})

	_, err := svc.LaunchSession(ctx, &LaunchSessionRequest{
		TaskID: taskID, Intent: IntentStartCreated, SessionID: taskID + "-session",
		AgentProfileID: "profile-1", Prompt: "go", Origin: LaunchOriginAutomatic,
	})

	require.NoError(t, err)
	require.EqualValues(t, 1, launches.Load(), "an agent-origin launch must not ride the manual override")
	record := deferredLaunchOf(t, svc, taskID)
	require.NotNil(t, record, "the refused launch must be kept for replay")
	payload, _ := record[models.CeilingLaunchPayloadKey].(map[string]interface{})
	require.Equal(t, string(launchOriginAutomatic), payload["origin"])
}

func TestLaunchSession_AgentRequestedStartReplaysWithoutWorkflowAutoStartAction(t *testing.T) {
	ctx := context.Background()
	const taskID = "agent-origin-replay"
	const sessionID = "agent-origin-replay-session"
	const stepID = "agent-origin-step-without-auto-start"
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateCompleted)
	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	task.WorkflowStepID = stepID
	require.NoError(t, repo.UpdateTask(ctx, task))

	steps := newMockStepGetter()
	steps.steps[stepID] = &wfmodels.WorkflowStep{ID: stepID, WorkflowID: "wf1", Position: 1}
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	var launches atomic.Int32
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launches.Add(1)
			return &executor.LaunchAgentResponse{AgentExecutionID: "agent-origin-replay-execution"}, nil
		},
	}
	svc := createTestServiceWithScheduler(repo, steps, taskRepo, agentMgr)
	replayLogger, replayLogs := observedTestLogger(t)
	svc.logger = replayLogger
	svc.sessionCeiling = newSessionCeilingController(1, nil, nil)
	entryIdentity := svc.workflowEntryIdentity(ctx, taskID)
	route := models.WorkflowSessionRoute{
		OperationID: "agent-origin-replay-route", DestinationStepID: stepID,
		EntryIdentity: entryIdentity, TargetKind: "new_session", Phase: workflowSessionRouteCommitted,
	}
	require.NoError(t, repo.SetTaskMetadataKey(ctx, taskID, models.MetaKeyWorkflowSessionRoute, route))
	occupied := svc.sessionCeiling.admit(ctx, admissionRequest{
		taskID: "capacity-holder", sessionID: "capacity-holder-session", origin: launchOriginAutomatic, seam: "test-setup",
	})
	require.True(t, occupied.admitted)

	response, err := svc.LaunchSession(ctx, &LaunchSessionRequest{
		TaskID: taskID, Intent: IntentStart, AgentProfileID: "profile-1", WorkflowStepID: stepID,
		Prompt: "start the task", Origin: LaunchOriginAutomatic, AgentRequested: true,
	})
	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, activationDispositionQueued, response.ActivationDisposition)
	record := deferredLaunchOf(t, svc, taskID)
	require.NotNil(t, record)
	payload, ok := record[models.CeilingLaunchPayloadKey].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, true, payload["agent_requested"])

	svc.sessionCeiling.release("capacity-holder-session")
	svc.drainDeferredCeilingLaunches(ctx)
	afterReplay, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	require.False(t, models.HasCeilingDeferredIntent(afterReplay), "replay logs: %+v", replayLogs.All())
	require.EqualValues(t, 1, launches.Load(), "replay should launch once after capacity is released")
}

// A user's own start without the agent marker keeps the manual override.
func TestLaunchSession_UserStartOverCeilingKeepsManualOverride(t *testing.T) {
	ctx := context.Background()
	const taskID = "agent-origin-user-start"
	svc, _, launches := newFullCeilingService(t, map[string]models.TaskSessionState{
		taskID: models.TaskSessionStateCompleted,
	})

	_, err := svc.LaunchSession(ctx, &LaunchSessionRequest{
		TaskID: taskID, Intent: IntentStart, AgentProfileID: "profile-1", Prompt: "go",
	})

	require.NoError(t, err)
	require.EqualValues(t, 2, launches.Load())
	require.Nil(t, deferredLaunchOf(t, svc, taskID))
}

// Resume and prepare read the activation origin; an agent-origin resume, such
// as an MCP follow-up to a completed session, is automatic.
func TestLaunchOriginForActivation_AgentOriginIsAutomatic(t *testing.T) {
	require.Equal(t, launchOriginAutomatic, launchOriginForActivation(&LaunchSessionRequest{Origin: LaunchOriginAutomatic}))
	require.Equal(t, launchOriginManual, launchOriginForActivation(&LaunchSessionRequest{}))
	require.Equal(t, launchOriginManual, launchOriginForActivation(nil))
}

func TestEvaluateCeilingStartDropReasons_AgentRequestedStartIgnoresWorkflowAutoStartEligibility(t *testing.T) {
	ctx := context.Background()
	svc, repo := newServiceWithRealRepo(t)
	steps := newMockStepGetter()
	steps.steps["step-no-auto-start"] = &wfmodels.WorkflowStep{ID: "step-no-auto-start", WorkflowID: "wf1"}
	svc.workflowStepGetter = steps
	task := &models.Task{
		ID: "agent-requested-replay", WorkflowID: "wf1", WorkflowStepID: "step-no-auto-start",
		State: v1.TaskStateInProgress,
	}
	require.NoError(t, repo.CreateTask(ctx, task))

	reasonCode, detail, drop := svc.evaluateCeilingStartDropReasons(
		ctx, task, map[string]interface{}{"agent_requested": true}, launchOriginAutomatic,
	)
	require.False(t, drop, "an explicit MCP request must not inherit workflow auto-start eligibility")
	require.Empty(t, reasonCode)
	require.Empty(t, detail)

	_, _, drop = svc.evaluateCeilingStartDropReasons(
		ctx, task, map[string]interface{}{}, launchOriginAutomatic,
	)
	require.True(t, drop, "workflow-triggered automatic starts must keep the step eligibility check")
}
