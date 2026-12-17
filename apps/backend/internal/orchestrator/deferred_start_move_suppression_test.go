package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// requireNoDeferredMoveLaunch asserts that the call left the move consumed and
// the deferred start in place, then that no launch arrives.
func requireNoDeferredMoveLaunch(t *testing.T, svc *Service, repo *sqliterepo.Repository, launches chan deferredMoveLaunch) {
	t.Helper()
	require.False(t, hasWorkflowMoveMarker(t, repo), "the idle move was not consumed")
	require.True(t, hasDeferredStart(t, svc), "an idle move consumed the deferred start")
	select {
	case launch := <-launches:
		t.Fatalf("an idle move launched the deferred start: %+v", launch)
	case <-time.After(300 * time.Millisecond):
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3, 004.6: a move that asked for no
// agent start while the task was blocked must not start it when the
// dependency later resolves; the start waits for a later eligible entry.
func TestDeferredStart_UnblockHonorsIdleMove(t *testing.T) {
	for name, options := range map[string]*workflowmove.EntryOptions{
		"start agent off":            {AutoStart: boolPtrForTest(false)},
		"skip without instructions":  {SkipStepPrompt: true},
		"start agent off with model": {AutoStart: boolPtrForTest(false), Model: "mock-smart"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			svc, repo, launches := newDeferredMoveOptionsFixture(t, options, nil)

			svc.autoStartTaskForStep(ctx, deferredChainTaskID, deferredStartAgentStep, events.TaskDependenciesResolved, 0, false)

			requireNoDeferredMoveLaunch(t, svc, repo, launches)
		})
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3: when the destination step cannot
// be read, an explicit Start agent Off still keeps the entry idle.
func TestDeferredStart_FailedStepReadHonorsStartAgentOff(t *testing.T) {
	ctx := context.Background()
	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{AutoStart: boolPtrForTest(false)}, nil)
	failing := newMockStepGetter()
	failing.getStepFunc = func(context.Context, string) (*wfmodels.WorkflowStep, error) {
		return nil, errors.New("step store unavailable")
	}
	svc.workflowStepGetter = failing

	svc.autoStartTaskForStep(ctx, deferredChainTaskID, deferredStartAgentStep, events.TaskMoved, 0, false)

	requireNoDeferredMoveLaunch(t, svc, repo, launches)
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: a forced start on an agentless
// destination launches there, with the move's profile.
func TestDeferredStart_ForcedStartLaunchesAtTheDestination(t *testing.T) {
	ctx := context.Background()
	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{
		AutoStart: boolPtrForTest(true), AgentProfileID: "profile-override",
	}, nil)
	steps := svc.workflowStepGetter.(*mockStepGetter)
	steps.steps[deferredStartHoldStep] = &wfmodels.WorkflowStep{ID: deferredStartHoldStep, WorkflowID: "wf1", Name: "Hold"}
	task, err := repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)
	task.WorkflowStepID = deferredStartHoldStep
	require.NoError(t, repo.UpdateTask(ctx, task))

	svc.autoStartTaskForStep(ctx, deferredChainTaskID, deferredStartHoldStep, events.TaskMoved, 0, false)

	launch := awaitDeferredMoveLaunch(t, launches)
	require.Equal(t, "profile-override", launch.profileID)
	require.False(t, strings.Contains(launch.prompt, "do the work"),
		"the deferred start used the previous step's prompt: %q", launch.prompt)
	awaitLaunchedSession(t, repo, deferredChainTaskID)
	require.False(t, hasWorkflowMoveMarker(t, repo))
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: a deferred start takes only the
// move it was decided for. A newer move's marker stays for that move.
func TestDeferredStart_TakesOnlyTheMatchingMove(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{AgentProfileID: "profile-a"}, nil)
	snapshot, err := repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)
	pending := svc.pendingMoveFromTask(snapshot)
	require.NotNil(t, pending)

	newer := encodeMoveMarker(t, deferredStartAgentStep, "move-newer", &workflowmove.EntryOptions{AgentProfileID: "profile-b"})
	require.NoError(t, repo.SetTaskMetadataKey(ctx, deferredChainTaskID, models.MetaKeyWorkflowMovePending, newer))

	req := &LaunchSessionRequest{AgentProfileID: "stored"}
	claimed, err := svc.claimDeferredMoveOptions(ctx, deferredChainTaskID, pending, req)
	require.NoError(t, err)
	require.False(t, claimed, "the deferred start took a newer move's options")
	require.Equal(t, "stored", req.AgentProfileID)
	require.True(t, hasWorkflowMoveMarker(t, repo), "the newer move's marker was removed")

	require.NoError(t, repo.SetTaskMetadataKey(ctx, deferredChainTaskID, models.MetaKeyWorkflowMovePending, snapshot.Metadata[models.MetaKeyWorkflowMovePending]))
	claimed, err = svc.claimDeferredMoveOptions(ctx, deferredChainTaskID, pending, req)
	require.NoError(t, err)
	require.True(t, claimed)
	require.Equal(t, "profile-a", req.AgentProfileID)
	require.False(t, hasWorkflowMoveMarker(t, repo))
}

type failMoveClaimRepo struct {
	*sqliterepo.Repository
}

func (r *failMoveClaimRepo) RemoveTaskMetadataKeyIfField(context.Context, string, string, string, string) (bool, error) {
	return false, errors.New("storage unavailable")
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: a storage error while claiming
// the move's options aborts the deferred start instead of launching with the
// stored profile; the start and the options remain for a retry.
func TestDeferredStart_MoveClaimErrorAbortsTheLaunch(t *testing.T) {
	ctx := context.Background()
	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{AgentProfileID: "profile-override"}, nil)
	svc.repo = &failMoveClaimRepo{Repository: repo}

	svc.autoStartTaskForStep(ctx, deferredChainTaskID, deferredStartAgentStep, events.TaskDependenciesResolved, 0, false)

	require.Eventually(t, func() bool { return hasDeferredStart(t, svc) }, 2*time.Second, 20*time.Millisecond)
	select {
	case launch := <-launches:
		t.Fatalf("the deferred start launched without the move's options: %+v", launch)
	case <-time.After(300 * time.Millisecond):
	}
	require.True(t, hasWorkflowMoveMarker(t, repo))
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: restoring options after a failed
// start never replaces a newer move's marker or revives options after the task
// left the step.
func TestDeferredStart_RestoreKeepsNewerState(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{AgentProfileID: "profile-a"}, nil)
	snapshot, err := repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)
	pending := svc.pendingMoveFromTask(snapshot)
	_, err = repo.RemoveTaskMetadataKey(ctx, deferredChainTaskID, models.MetaKeyWorkflowMovePending)
	require.NoError(t, err)

	newer := encodeMoveMarker(t, deferredStartAgentStep, "move-newer", &workflowmove.EntryOptions{AgentProfileID: "profile-b"})
	require.NoError(t, repo.SetTaskMetadataKey(ctx, deferredChainTaskID, models.MetaKeyWorkflowMovePending, newer))
	svc.restoreDeferredMoveOptions(ctx, deferredChainTaskID, pending)
	task, err := repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)
	require.Equal(t, "move-newer", task.Metadata[models.MetaKeyWorkflowMovePending].(map[string]interface{})["move_id"])

	_, err = repo.RemoveTaskMetadataKey(ctx, deferredChainTaskID, models.MetaKeyWorkflowMovePending)
	require.NoError(t, err)
	task.WorkflowStepID = deferredStartHoldStep
	delete(task.Metadata, models.MetaKeyWorkflowMovePending)
	require.NoError(t, repo.UpdateTask(ctx, task))
	svc.restoreDeferredMoveOptions(ctx, deferredChainTaskID, pending)
	require.False(t, hasWorkflowMoveMarker(t, repo), "restored options after the task left the step")

	task.WorkflowStepID = deferredStartAgentStep
	require.NoError(t, repo.UpdateTask(ctx, task))
	svc.restoreDeferredMoveOptions(ctx, deferredChainTaskID, pending)
	require.True(t, hasWorkflowMoveMarker(t, repo), "a failed start lost the move's options")
}
