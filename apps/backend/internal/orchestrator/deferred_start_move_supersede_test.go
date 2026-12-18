package orchestrator

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// moveAfterDeferredClaimRepo commits later moves right after the first
// deferred-entry claim, before the claimed start reaches startTask.
type moveAfterDeferredClaimRepo struct {
	*sqliterepo.Repository
	t     *testing.T
	steps []string
	once  sync.Once
}

func (r *moveAfterDeferredClaimRepo) TakeTaskDeferredEntry(
	ctx context.Context, taskID, stepID, moveID string,
) (*models.DeferredEntryClaim, bool, error) {
	claim, claimed, err := r.Repository.TakeTaskDeferredEntry(ctx, taskID, stepID, moveID)
	if claimed {
		r.once.Do(func() {
			for _, step := range r.steps {
				task, getErr := r.GetTask(ctx, taskID)
				require.NoError(r.t, getErr)
				task.WorkflowStepID = step
				require.NoError(r.t, r.UpdateTask(ctx, task))
			}
		})
	}
	return claim, claimed, err
}

func taskStepOf(t *testing.T, repo *sqliterepo.Repository) string {
	t.Helper()
	task, err := repo.GetTask(context.Background(), deferredChainTaskID)
	require.NoError(t, err)
	return task.WorkflowStepID
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: a move that commits after a
// deferred start claimed its entry wins. The start neither returns the task
// to the claimed step nor creates a session, and the start request stays for
// the task's current entry.
func TestDeferredStart_LaterMoveAfterClaimSupersedesTheStart(t *testing.T) {
	ctx := context.Background()
	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{
		AgentProfileID: "profile-override", Instructions: "mind the cache",
	}, nil)
	steps, ok := svc.workflowStepGetter.(*mockStepGetter)
	require.True(t, ok)
	steps.steps[deferredStartHoldStep] = &wfmodels.WorkflowStep{ID: deferredStartHoldStep, WorkflowID: "wf1", Name: "Hold"}
	svc.repo = &moveAfterDeferredClaimRepo{Repository: repo, t: t, steps: []string{deferredStartHoldStep}}

	svc.autoStartTaskForStep(ctx, deferredChainTaskID, deferredStartAgentStep, events.TaskDependenciesResolved, 0, false)

	require.Eventually(t, func() bool { return hasDeferredStart(t, svc) }, 2*time.Second, 20*time.Millisecond,
		"the superseded start did not return its start request")
	select {
	case launch := <-launches:
		t.Fatalf("a superseded deferred start launched: %+v", launch)
	case <-time.After(300 * time.Millisecond):
	}
	require.Equal(t, deferredStartHoldStep, taskStepOf(t, repo), "the superseded start moved the task back")
	sessions, err := repo.ListTaskSessions(ctx, deferredChainTaskID)
	require.NoError(t, err)
	require.Empty(t, sessions, "the superseded start created a session")
	require.False(t, hasWorkflowMoveMarker(t, repo), "the superseded entry's options came back")
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: after leaving and re-entering
// the claimed step, the stale start hands off to the current entry, which
// launches once without the earlier move's options.
func TestDeferredStart_LeaveAndReturnAfterClaimStartsTheCurrentEntry(t *testing.T) {
	ctx := context.Background()
	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{
		AgentProfileID: "profile-override", Instructions: "mind the cache",
	}, nil)
	steps, ok := svc.workflowStepGetter.(*mockStepGetter)
	require.True(t, ok)
	steps.steps[deferredStartHoldStep] = &wfmodels.WorkflowStep{ID: deferredStartHoldStep, WorkflowID: "wf1", Name: "Hold"}
	svc.repo = &moveAfterDeferredClaimRepo{
		Repository: repo, t: t, steps: []string{deferredStartHoldStep, deferredStartAgentStep},
	}

	svc.autoStartTaskForStep(ctx, deferredChainTaskID, deferredStartAgentStep, events.TaskDependenciesResolved, 0, false)

	launch := awaitDeferredMoveLaunch(t, launches)
	require.NotEqual(t, "profile-override", launch.profileID, "the current entry took the earlier move's profile")
	require.False(t, strings.Contains(launch.prompt, "mind the cache"), "the current entry took the earlier move's instructions")
	awaitLaunchedSession(t, repo, deferredChainTaskID)
	select {
	case extra := <-launches:
		t.Fatalf("the deferred start launched twice: %+v", extra)
	case <-time.After(300 * time.Millisecond):
	}
	sessions, err := repo.ListTaskSessions(ctx, deferredChainTaskID)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
}
