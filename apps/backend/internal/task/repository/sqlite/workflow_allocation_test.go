package sqlite

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
)

func allocationRouteFixture(t *testing.T, repo *Repository) models.WorkflowSessionRoute {
	t.Helper()
	require.NoError(t, repo.CreateTask(t.Context(), &models.Task{ID: "allocation-task", Title: "Allocation", WorkflowStepID: "step-a"}))
	entry, err := repo.GetLatestTaskStepTransitionID(t.Context(), "allocation-task")
	require.NoError(t, err)
	return models.WorkflowSessionRoute{OperationID: "accepted-allocation", EntryIdentity: fmt.Sprintf("entry:%020d", entry), DestinationStepID: "step-a", TargetKind: "profile", AgentProfileID: "profile-a", SourceSessionID: "original", Phase: "prepared"}
}

func TestWorkflowAllocationPreservesRecordedDestinationStates(t *testing.T) {
	for _, state := range []models.TaskSessionState{models.TaskSessionStateCreated, models.TaskSessionStateFailed, models.TaskSessionStateCancelled, models.TaskSessionStateCompleted} {
		t.Run(string(state), func(t *testing.T) {
			repo := newRepoForSessionTests(t)
			route := allocationRouteFixture(t, repo)
			ctx := models.WithExecutorActor(t.Context(), "allocation-actor")
			first := &models.TaskSession{ID: "first", TaskID: "allocation-task", AgentProfileID: "profile-a", State: state}
			require.NoError(t, repo.CreateTaskSessionWithWorkflowSessionRoute(ctx, first, &route))
			before, err := repo.GetTask(ctx, first.TaskID)
			require.NoError(t, err)
			err = repo.CreateTaskSessionWithWorkflowSessionRoute(ctx, &models.TaskSession{ID: "duplicate", TaskID: first.TaskID}, &route)
			require.ErrorIs(t, err, repoerrors.ErrWorkflowAllocationRecorded)
			rows, err := repo.ListTaskSessions(ctx, first.TaskID)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			require.Equal(t, state, rows[0].State)
			require.Equal(t, "allocation-actor", rows[0].ExecutorActorUserID)
			after, err := repo.GetTask(ctx, first.TaskID)
			require.NoError(t, err)
			require.Equal(t, before.Metadata, after.Metadata)
		})
	}
}

func TestWorkflowAllocationRejectsStaleEntryAfterRevisit(t *testing.T) {
	repo := newRepoForSessionTests(t)
	route := allocationRouteFixture(t, repo)
	ctx := t.Context()
	task, err := repo.GetTask(ctx, "allocation-task")
	require.NoError(t, err)
	task.WorkflowStepID = "step-b"
	require.NoError(t, repo.UpdateTask(ctx, task))
	task, err = repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	task.WorkflowStepID = "step-a"
	require.NoError(t, repo.UpdateTask(ctx, task))
	err = repo.CreateTaskSessionWithWorkflowSessionRoute(ctx, &models.TaskSession{ID: "stale", TaskID: task.ID}, &route)
	require.ErrorIs(t, err, repoerrors.ErrWorkflowAllocationStaleEntry)
	rows, err := repo.ListTaskSessions(ctx, task.ID)
	require.NoError(t, err)
	require.Empty(t, rows)
}

func TestWorkflowAllocationRejectsStaleDestinationStep(t *testing.T) {
	repo := newRepoForSessionTests(t)
	route := allocationRouteFixture(t, repo)
	task, err := repo.GetTask(t.Context(), "allocation-task")
	require.NoError(t, err)
	task.WorkflowStepID = "step-b"
	require.NoError(t, repo.UpdateTask(t.Context(), task))
	err = repo.CreateTaskSessionWithWorkflowSessionRoute(t.Context(), &models.TaskSession{ID: "stale", TaskID: task.ID}, &route)
	require.ErrorIs(t, err, repoerrors.ErrWorkflowAllocationStaleEntry)
	rows, err := repo.ListTaskSessions(t.Context(), task.ID)
	require.NoError(t, err)
	require.Empty(t, rows)
}

func TestWorkflowAllocationRejectsNonEntryIdentityAfterTransition(t *testing.T) {
	for _, prefix := range []string{"created:", "legacy:"} {
		t.Run(prefix, func(t *testing.T) {
			repo := newRepoForSessionTests(t)
			route := allocationRouteFixture(t, repo)
			task, err := repo.GetTask(t.Context(), "allocation-task")
			require.NoError(t, err)
			stamp := task.CreatedAt
			if prefix == "legacy:" {
				stamp = task.UpdatedAt
			}
			require.False(t, stamp.IsZero())
			route.EntryIdentity = prefix + stamp.UTC().Format(time.RFC3339Nano)
			entryID, err := repo.GetLatestTaskStepTransitionID(t.Context(), "allocation-task")
			require.NoError(t, err)
			require.Positive(t, entryID)
			err = repo.CreateTaskSessionWithWorkflowSessionRoute(t.Context(), &models.TaskSession{ID: "stale", TaskID: "allocation-task"}, &route)
			require.ErrorIs(t, err, repoerrors.ErrWorkflowAllocationStaleEntry)
			rows, err := repo.ListTaskSessions(t.Context(), "allocation-task")
			require.NoError(t, err)
			require.Empty(t, rows)
		})
	}
}

func TestWorkflowAllocationAllowsNonEntryIdentityWithoutTransition(t *testing.T) {
	repo := newRepoForSessionTests(t)
	route := allocationRouteFixture(t, repo)
	task, err := repo.GetTask(t.Context(), "allocation-task")
	require.NoError(t, err)
	require.False(t, task.CreatedAt.IsZero())
	route.EntryIdentity = "created:" + task.CreatedAt.UTC().Format(time.RFC3339Nano)
	_, err = repo.db.ExecContext(t.Context(), repo.db.Rebind(`DELETE FROM task_step_transitions WHERE task_id = ?`), "allocation-task")
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSessionWithWorkflowSessionRoute(t.Context(), &models.TaskSession{ID: "legacy", TaskID: "allocation-task"}, &route))
	rows, err := repo.ListTaskSessions(t.Context(), "allocation-task")
	require.NoError(t, err)
	require.Len(t, rows, 1)
}

func TestWorkflowAllocationRejectsZeroEntryIdentityWithoutTransition(t *testing.T) {
	repo := newRepoForSessionTests(t)
	route := allocationRouteFixture(t, repo)
	route.EntryIdentity = "entry:00000000000000000000"
	_, err := repo.db.ExecContext(t.Context(), repo.db.Rebind(`DELETE FROM task_step_transitions WHERE task_id = ?`), "allocation-task")
	require.NoError(t, err)

	err = repo.CreateTaskSessionWithWorkflowSessionRoute(t.Context(), &models.TaskSession{ID: "zero-entry", TaskID: "allocation-task"}, &route)
	require.ErrorIs(t, err, repoerrors.ErrWorkflowAllocationStaleEntry)
	rows, err := repo.ListTaskSessions(t.Context(), "allocation-task")
	require.NoError(t, err)
	require.Empty(t, rows)
}

func TestWorkflowSessionRouteCommitBindsMonotonicOwner(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := t.Context()
	firstRoute := allocationRouteFixture(t, repo)
	require.NoError(t, repo.CreateTaskSessionWithWorkflowSessionRoute(ctx, &models.TaskSession{
		ID: "owner-a", TaskID: "allocation-task", AgentProfileID: "profile-a", State: models.TaskSessionStateCreated,
	}, &firstRoute))
	promoted, err := repo.SetSessionPrimaryWithWorkflowSessionRouteIfNonterminal(ctx, "owner-a", firstRoute)
	require.NoError(t, err)
	require.True(t, promoted)

	task, err := repo.GetTask(ctx, "allocation-task")
	require.NoError(t, err)
	first, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	require.True(t, ok)
	require.Equal(t, "committed", first.Phase)
	require.EqualValues(t, 1, first.OwnerEpoch)
	require.True(t, first.OwnerEntryIDSet)
	entryID, err := repo.GetLatestTaskStepTransitionID(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, entryID, first.OwnerEntryID)

	// Replaying a committed route is idempotent and keeps its owner epoch.
	promoted, err = repo.SetSessionPrimaryWithWorkflowSessionRouteIfNonterminal(ctx, "owner-a", firstRoute)
	require.NoError(t, err)
	require.True(t, promoted)
	task, err = repo.GetTask(ctx, "allocation-task")
	require.NoError(t, err)
	replayed, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	require.True(t, ok)
	require.EqualValues(t, first.OwnerEpoch, replayed.OwnerEpoch)

	// A deliberate later entry gets a distinct monotonically increasing epoch.
	task.WorkflowStepID = "step-b"
	require.NoError(t, repo.UpdateTask(ctx, task))
	nextEntry, err := repo.GetLatestTaskStepTransitionID(ctx, task.ID)
	require.NoError(t, err)
	nextRoute := models.WorkflowSessionRoute{
		OperationID: "accepted-allocation-next", EntryIdentity: fmt.Sprintf("entry:%020d", nextEntry),
		DestinationStepID: "step-b", TargetKind: "profile", AgentProfileID: "profile-a", Phase: "prepared",
	}
	require.NoError(t, repo.CreateTaskSessionWithWorkflowSessionRoute(ctx, &models.TaskSession{
		ID: "owner-b", TaskID: "allocation-task", AgentProfileID: "profile-a", State: models.TaskSessionStateCreated,
	}, &nextRoute))
	promoted, err = repo.SetSessionPrimaryWithWorkflowSessionRouteIfNonterminal(ctx, "owner-b", nextRoute)
	require.NoError(t, err)
	require.True(t, promoted)
	task, err = repo.GetTask(ctx, "allocation-task")
	require.NoError(t, err)
	next, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	require.True(t, ok)
	require.EqualValues(t, first.OwnerEpoch+1, next.OwnerEpoch)
	require.Equal(t, nextEntry, next.OwnerEntryID)
	require.True(t, next.OwnerEntryIDSet)
}

func TestWorkflowSessionRouteCommitRejectsMissingTransitionIdentity(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := t.Context()
	route := allocationRouteFixture(t, repo)
	destination := &models.TaskSession{
		ID: "owner-a", TaskID: "allocation-task", AgentProfileID: "profile-a", State: models.TaskSessionStateCreated,
	}
	require.NoError(t, repo.CreateTaskSessionWithWorkflowSessionRoute(ctx, destination, &route))

	_, err := repo.db.ExecContext(ctx, repo.db.Rebind(`DELETE FROM task_step_transitions WHERE task_id = ?`), destination.TaskID)
	require.NoError(t, err)

	promoted, err := repo.SetSessionPrimaryWithWorkflowSessionRouteIfNonterminal(ctx, destination.ID, route)
	require.ErrorContains(t, err, "workflow session route entry was superseded before promotion")
	require.False(t, promoted)

	updatedDestination, err := repo.GetTaskSession(ctx, destination.ID)
	require.NoError(t, err)
	require.False(t, updatedDestination.IsPrimary)
	updatedTask, err := repo.GetTask(ctx, destination.TaskID)
	require.NoError(t, err)
	updatedRoute, ok := models.LoadWorkflowSessionRoute(updatedTask.Metadata)
	require.True(t, ok)
	require.Equal(t, "prepared", updatedRoute.Phase)
	require.False(t, updatedRoute.OwnerEntryIDSet)
}

func TestWorkflowAllocationConcurrentTransactions(t *testing.T) {
	verifyWorkflowAllocationConcurrentTransactions(t, newRepoForSessionTests(t))
}

func verifyWorkflowAllocationConcurrentTransactions(t *testing.T, repo *Repository) {
	t.Helper()
	route := allocationRouteFixture(t, repo)
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- repo.CreateTaskSessionWithWorkflowSessionRoute(context.Background(), &models.TaskSession{ID: fmt.Sprintf("candidate-%d", i), TaskID: "allocation-task", State: models.TaskSessionStateCreated}, &route)
		}()
	}
	close(start)
	wg.Wait()
	first, second := <-errs, <-errs
	require.NotEqual(t, first == nil, second == nil, "exactly one allocation must commit")
	if first != nil {
		require.ErrorIs(t, first, repoerrors.ErrWorkflowAllocationRecorded)
	} else {
		require.ErrorIs(t, second, repoerrors.ErrWorkflowAllocationRecorded)
	}
	rows, err := repo.ListTaskSessions(t.Context(), "allocation-task")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	task, err := repo.GetTask(t.Context(), "allocation-task")
	require.NoError(t, err)
	recorded, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	require.True(t, ok)
	require.Equal(t, rows[0].ID, recorded.DestinationID)
}
