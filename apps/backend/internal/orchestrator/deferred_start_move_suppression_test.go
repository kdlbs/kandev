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
	taskservice "github.com/kandev/kandev/internal/task/service"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// requireNoDeferredMoveLaunch asserts that the call consumed the move, kept
// or cancelled the deferred start as wanted, and that no launch arrives.
func requireNoDeferredMoveLaunch(
	t *testing.T, svc *Service, repo *sqliterepo.Repository, launches chan deferredMoveLaunch, wantDeferredStart bool,
) {
	t.Helper()
	require.False(t, hasWorkflowMoveMarker(t, repo), "the idle move was not consumed")
	require.Equal(t, wantDeferredStart, hasDeferredStart(t, svc), "deferred start kept")
	select {
	case launch := <-launches:
		t.Fatalf("an idle move launched the deferred start: %+v", launch)
	case <-time.After(300 * time.Millisecond):
	}
}

// pendingSweepReader lists the task as a pending dependency launch while it
// still carries a start-when-unblocked request, as the startup sweep does.
type pendingSweepReader struct {
	resolvedDependencyReader
	repo *sqliterepo.Repository
}

func (r *pendingSweepReader) ListPendingDependencyLaunches(ctx context.Context) ([]taskservice.PendingDependencyLaunch, error) {
	task, err := r.repo.GetTask(ctx, deferredChainTaskID)
	if err != nil || !models.HasStartWhenUnblockedIntent(task) {
		return nil, err
	}
	return []taskservice.PendingDependencyLaunch{{TaskID: task.ID, WorkflowStepID: task.WorkflowStepID}}, nil
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3, 004.6: a move that asked for no
// agent start while the task was blocked cancels the deferred start when the
// dependency resolves, so a restart's sweep cannot launch it either.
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
			requireNoDeferredMoveLaunch(t, svc, repo, launches, false)

			svc.SetTaskDependencyReader(&pendingSweepReader{
				resolvedDependencyReader: resolvedDependencyReader{dependents: []string{deferredChainTaskID}}, repo: repo,
			})
			svc.reconcileDependencyLaunchesOnStartup(ctx)
			requireNoDeferredMoveLaunch(t, svc, repo, launches, false)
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

	requireNoDeferredMoveLaunch(t, svc, repo, launches, true)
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

// requireDeferredStartUntouched asserts that a launch for a stale snapshot
// left the current entry's marker and the deferred start in place.
func requireDeferredStartUntouched(
	t *testing.T, svc *Service, repo *sqliterepo.Repository, launches chan deferredMoveLaunch, wantMoveID string,
) {
	t.Helper()
	select {
	case launch := <-launches:
		t.Fatalf("a stale snapshot launched the deferred start: %+v", launch)
	case <-time.After(300 * time.Millisecond):
	}
	require.True(t, hasDeferredStart(t, svc), "the stale launch consumed the deferred start")
	task, err := repo.GetTask(context.Background(), deferredChainTaskID)
	require.NoError(t, err)
	require.Equal(t, wantMoveID, workflowMoveIDFromTask(task), "the stale launch changed the current move")
	require.Equal(t, deferredStartAgentStep, task.WorkflowStepID)
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: a deferred start launches only
// for the entry its snapshot saw. A later move replaces the marker, and the
// stale launch leaves the newer move and the deferred start to that move.
func TestDeferredStart_StaleSnapshotDoesNotLaunch(t *testing.T) {
	ctx := context.Background()
	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{AgentProfileID: "profile-a"}, nil)
	snapshot, err := repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)

	newer := encodeMoveMarker(t, deferredStartAgentStep, "move-newer", &workflowmove.EntryOptions{AutoStart: boolPtrForTest(false)})
	require.NoError(t, repo.SetTaskMetadataKey(ctx, deferredChainTaskID, models.MetaKeyWorkflowMovePending, newer))

	require.True(t, svc.launchDeferredTask(ctx, snapshot, events.TaskDependenciesResolved, false))
	requireDeferredStartUntouched(t, svc, repo, launches, "move-newer")
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: a snapshot without a move does
// not launch once a move has arrived, so the move's options are never skipped.
func TestDeferredStart_SnapshotWithoutMoveDoesNotSkipALaterMove(t *testing.T) {
	ctx := context.Background()
	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{AgentProfileID: "profile-a"}, nil)
	snapshot, err := repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)
	delete(snapshot.Metadata, models.MetaKeyWorkflowMovePending)

	require.True(t, svc.launchDeferredTask(ctx, snapshot, events.TaskDependenciesResolved, false))
	requireDeferredStartUntouched(t, svc, repo, launches, "move-deferred")
}

type failDeferredEntryRepo struct {
	*sqliterepo.Repository
}

func (r *failDeferredEntryRepo) TakeTaskDeferredEntry(context.Context, string, string, string) (*models.DeferredEntryClaim, bool, error) {
	return nil, false, errors.New("storage unavailable")
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: a storage error while claiming
// the deferred start aborts it instead of launching without the move's
// options; the start and the options remain for a retry.
func TestDeferredStart_ClaimErrorAbortsTheLaunch(t *testing.T) {
	ctx := context.Background()
	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{AgentProfileID: "profile-override"}, nil)
	svc.repo = &failDeferredEntryRepo{Repository: repo}

	svc.autoStartTaskForStep(ctx, deferredChainTaskID, deferredStartAgentStep, events.TaskDependenciesResolved, 0, false)

	requireDeferredStartUntouched(t, svc, repo, launches, "move-deferred")
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3, 004.6: a storage error while
// cancelling an idle move's deferred start keeps the move marker with the
// start, so a later sweep still honors the idle choice.
func TestDeferredStart_IdleMoveClaimErrorKeepsTheMarker(t *testing.T) {
	ctx := context.Background()
	svc, repo, launches := newDeferredMoveOptionsFixture(t, &workflowmove.EntryOptions{AutoStart: boolPtrForTest(false)}, nil)
	svc.repo = &failDeferredEntryRepo{Repository: repo}

	svc.autoStartTaskForStep(ctx, deferredChainTaskID, deferredStartAgentStep, events.TaskDependenciesResolved, 0, false)

	requireDeferredStartUntouched(t, svc, repo, launches, "move-deferred")
}
