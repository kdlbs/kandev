package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type deferredMoveLaunch struct {
	profileID string
	prompt    string
}

// newDeferredMoveOptionsFixture seeds a task that waits for a
// start-when-unblocked launch and carries a move's entry options.
func newDeferredMoveOptionsFixture(
	t *testing.T, options *workflowmove.EntryOptions, launchErr error,
) (*Service, *sqliterepo.Repository, chan deferredMoveLaunch) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedChainStepTask(t, repo, deferredChainTaskID)
	task, err := repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)
	task.WorkflowStepID = deferredStartAgentStep
	task.Metadata[models.MetaKeyWorkflowMovePending] = encodeMoveMarker(t, deferredStartHoldStep, "move-deferred", options)
	require.NoError(t, repo.UpdateTask(ctx, task))

	launches := make(chan deferredMoveLaunch, 2)
	taskRepo := newMockTaskRepo()
	taskRepo.tasks[deferredChainTaskID] = &v1.Task{
		ID: deferredChainTaskID, WorkflowID: "wf1", Title: "Chain step", Description: "desc", State: v1.TaskStateCreated,
	}
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			session, err := repo.GetTaskSession(ctx, req.SessionID)
			if err != nil {
				return nil, err
			}
			launches <- deferredMoveLaunch{profileID: session.AgentProfileID, prompt: req.TaskDescription}
			if launchErr != nil {
				return nil, launchErr
			}
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-deferred"}, nil
		},
	}
	steps := newMockStepGetter()
	steps.steps[deferredStartAgentStep] = &wfmodels.WorkflowStep{
		ID: deferredStartAgentStep, WorkflowID: "wf1", Name: "Work", Prompt: "do the work",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
	}
	svc := createTestServiceWithScheduler(repo, steps, taskRepo, agentMgr)
	svc.SetTaskDependencyReader(&resolvedDependencyReader{dependents: []string{deferredChainTaskID}})
	return svc, repo, launches
}

func awaitDeferredMoveLaunch(t *testing.T, launches chan deferredMoveLaunch) deferredMoveLaunch {
	t.Helper()
	select {
	case launch := <-launches:
		return launch
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the deferred start")
		return deferredMoveLaunch{}
	}
}

func hasWorkflowMoveMarker(t *testing.T, repo *sqliterepo.Repository) bool {
	t.Helper()
	task, err := repo.GetTask(context.Background(), deferredChainTaskID)
	require.NoError(t, err)
	_, ok := task.Metadata[models.MetaKeyWorkflowMovePending]
	return ok
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6
func TestDeferredStart_AppliesPendingMoveOptionsOnce(t *testing.T) {
	ctx := context.Background()
	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{
		AgentProfileID: "profile-override", Instructions: "mind the cache",
	}, nil)

	svc.autoStartTaskForStep(ctx, deferredChainTaskID, deferredStartAgentStep, events.TaskDependenciesResolved, 0, false)

	launch := awaitDeferredMoveLaunch(t, launches)
	require.Equal(t, "profile-override", launch.profileID, "the move's profile did not replace the stored request's profile")
	require.True(t, strings.Contains(launch.prompt, "mind the cache"), "the move's instructions were not appended: %q", launch.prompt)
	awaitLaunchedSession(t, repo, deferredChainTaskID)
	require.False(t, hasWorkflowMoveMarker(t, repo), "the deferred start did not consume the move options")
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6
func TestDeferredStart_FailedLaunchKeepsMoveOptions(t *testing.T) {
	ctx := context.Background()
	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{
		AgentProfileID: "profile-override",
	}, errors.New("agent unavailable"))

	svc.autoStartTaskForStep(ctx, deferredChainTaskID, deferredStartAgentStep, events.TaskDependenciesResolved, 0, false)

	awaitDeferredMoveLaunch(t, launches)
	require.Eventually(t, func() bool { return hasDeferredStart(t, svc) && hasWorkflowMoveMarker(t, repo) },
		2*time.Second, 20*time.Millisecond, "a failed deferred start lost the move options or the start request")
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: an explicit Start agent choice
// decides whether the move's step entry launches the deferred start.
func TestDeferredStart_MoveAutoStartChoiceDecidesTheEntry(t *testing.T) {
	ctx := context.Background()

	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{AutoStart: boolPtrForTest(false)}, nil)
	task, err := repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)
	agentStep, err := svc.workflowStepGetter.GetStep(ctx, deferredStartAgentStep)
	require.NoError(t, err)
	svc.autoStartTaskForLoadedStep(ctx, task, agentStep, events.TaskMoved, false, 0, false)
	select {
	case launch := <-launches:
		t.Fatalf("Start agent Off launched the deferred start: %+v", launch)
	case <-time.After(300 * time.Millisecond):
	}
	require.True(t, hasDeferredStart(t, svc), "Start agent Off consumed the deferred start")

	svc, repo, launches = newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{
		AutoStart: boolPtrForTest(true), AgentProfileID: "profile-override",
	}, nil)
	task, err = repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)
	holdStep := &wfmodels.WorkflowStep{ID: deferredStartHoldStep, WorkflowID: "wf1", Name: "Hold"}
	svc.autoStartTaskForLoadedStep(ctx, task, holdStep, events.TaskMoved, false, 0, false)
	require.Equal(t, "profile-override", awaitDeferredMoveLaunch(t, launches).profileID)
	awaitLaunchedSession(t, repo, deferredChainTaskID)
}
