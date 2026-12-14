package orchestrator

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

const (
	pinnedReplayTaskID    = "pinned-task"
	pinnedReplaySessionID = "pinned-session"
	pinnedReplayBlockerID = "capacity-owner"
	pinnedReplayPrompt    = "Deliver the saved workflow prompt after recovery."
)

// @covers AC-AGENTS-SESSION-CEILING-001.5
func TestCeilingSweepRetainsCreatedPinUntilRecovery(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPinnedReplayFixture(t)
	before := deferredLaunchOf(t, svc, pinnedReplayTaskID)
	require.NoError(t, repo.UpdateTaskSessionState(ctx, pinnedReplaySessionID, models.TaskSessionStateWaitingForInput, ""))

	var dispatchedPrompts []string
	svc.agentManager.(*mockAgentManager).launchAgentFunc = func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		dispatchedPrompts = append(dispatchedPrompts, req.TaskDescription)
		return &executor.LaunchAgentResponse{AgentExecutionID: "replayed-agent"}, nil
	}

	svc.drainDeferredCeilingLaunches(ctx)
	require.Equal(t, before, deferredLaunchOf(t, svc, pinnedReplayTaskID), "a state mismatch must preserve the exact saved launch")
	require.Empty(t, dispatchedPrompts)

	_, err := svc.resetSessionForFreshFallback(ctx, pinnedReplaySessionID)
	require.NoError(t, err)
	svc.sessionCeiling.release(pinnedReplayBlockerID)
	svc.drainDeferredCeilingLaunches(ctx)
	require.Len(t, dispatchedPrompts, 1)
	require.Contains(t, dispatchedPrompts[0], pinnedReplayPrompt)
	require.Empty(t, deferredLaunchOf(t, svc, pinnedReplayTaskID))
}

// @covers AC-AGENTS-SESSION-CEILING-001.12
func TestCeilingSweepClearsCreatedPinWhenRouteChangesDuringReplay(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPinnedReplayFixture(t)
	task, err := repo.GetTask(ctx, pinnedReplayTaskID)
	require.NoError(t, err)
	route, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	require.True(t, ok)
	route.OperationID = "successor-route"

	// Commit the successor after the sweep has validated the old route and
	// before the concrete start reads the session state.
	svc.repo = &pinnedReplaySessionReader{
		Repository: repo,
		beforeStartRead: func(ctx context.Context) {
			require.NoError(t, repo.SetTaskMetadataKey(ctx, pinnedReplayTaskID, models.MetaKeyWorkflowSessionRoute, route))
			require.NoError(t, repo.UpdateTaskSessionState(ctx, pinnedReplaySessionID, models.TaskSessionStateWaitingForInput, ""))
		},
	}
	messages := &mockMessageCreator{}
	svc.messageCreator = messages

	svc.drainDeferredCeilingLaunches(ctx)
	require.Empty(t, deferredLaunchOf(t, svc, pinnedReplayTaskID), "a confirmed replacement must clear the old launch")
	require.Len(t, messages.sessionMessages, 1)
	require.Equal(t, ceilingReasonSuperseded, messages.sessionMessages[0].metadata[ceilingFieldReasonCode])

	_, err = svc.resetSessionForFreshFallback(ctx, pinnedReplaySessionID)
	require.NoError(t, err)
	startCtx := withWorkflowRequiredSessionState(ctx, models.TaskSessionStateCreated)
	const successorPrompt = "Start the successor workflow launch."
	execution, err := svc.StartCreatedSession(startCtx, pinnedReplayTaskID, pinnedReplaySessionID, "profile-1", successorPrompt, false, false, true, nil, nil)
	require.NoError(t, err)
	require.Nil(t, execution)
	successor, err := models.ReadCeilingDeferral(deferredLaunchOf(t, svc, pinnedReplayTaskID))
	require.NoError(t, err)
	require.Equal(t, successorPrompt, successor.Payload[metaKeyPrompt])
}

func newPinnedReplayFixture(t *testing.T) (*Service, *tasksqlite.Repository) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	const stepID = "pinned-step"
	seedTaskAndSessionWithStep(t, repo, pinnedReplayTaskID, pinnedReplaySessionID, stepID)
	steps := newMockStepGetter()
	steps.steps[stepID] = &wfmodels.WorkflowStep{ID: stepID, WorkflowID: "wf1"}
	tasks := newMockTaskRepo()
	seedMockTaskState(tasks, pinnedReplayTaskID, v1.TaskStateInProgress)
	svc := createTestServiceWithScheduler(repo, steps, tasks, &mockAgentManager{repoForExecutionLookup: repo})
	svc.sessionCeiling = newSessionCeilingController(1, nil, nil)
	route := models.WorkflowSessionRoute{
		OperationID:       "pinned-route",
		DestinationStepID: stepID,
		EntryIdentity:     svc.workflowEntryIdentity(ctx, pinnedReplayTaskID),
		DestinationID:     pinnedReplaySessionID,
		TargetKind:        "new_session",
		Phase:             "committed",
	}
	require.NoError(t, repo.SetTaskMetadataKey(ctx, pinnedReplayTaskID, models.MetaKeyWorkflowSessionRoute, route))
	require.True(t, svc.sessionCeiling.admit(ctx, admissionRequest{
		taskID: "capacity-task", sessionID: pinnedReplayBlockerID, origin: launchOriginAutomatic, seam: "test-setup",
	}).admitted)

	startCtx := withWorkflowRequiredSessionState(ctx, models.TaskSessionStateCreated)
	execution, err := svc.StartCreatedSession(startCtx, pinnedReplayTaskID, pinnedReplaySessionID, "profile-1", pinnedReplayPrompt, false, false, true, nil, nil)
	require.NoError(t, err)
	require.Nil(t, execution)
	deferral, err := models.ReadCeilingDeferral(deferredLaunchOf(t, svc, pinnedReplayTaskID))
	require.NoError(t, err)
	require.Equal(t, models.CeilingLaunchStartCreated, deferral.Kind)
	require.Equal(t, string(models.TaskSessionStateCreated), deferral.Payload["required_session_state"])
	return svc, repo
}

type pinnedReplaySessionReader struct {
	*tasksqlite.Repository
	beforeStartRead func(context.Context)
	once            sync.Once
}

func (r *pinnedReplaySessionReader) GetTaskSession(ctx context.Context, sessionID string) (*models.TaskSession, error) {
	if sessionID == pinnedReplaySessionID && ceilingEntryKindFromContext(ctx) == models.CeilingLaunchStartCreated {
		r.once.Do(func() { r.beforeStartRead(ctx) })
	}
	return r.Repository.GetTaskSession(ctx, sessionID)
}
