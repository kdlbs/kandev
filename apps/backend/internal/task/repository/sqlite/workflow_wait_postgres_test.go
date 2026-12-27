package sqlite

import (
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestPostgresWorkflowWaitAndCompletionAreMutuallyExclusive(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	db := testutil.OpenIsolatedPostgres(t, dsn)
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	seedTurnStepStampSession(t, repo, "task", "step-a", "session")
	_, _, entryID, err := repo.GetTaskWorkflowStepEntry(t.Context(), "task")
	require.NoError(t, err)
	task, err := repo.GetTask(t.Context(), "task")
	require.NoError(t, err)
	session, err := repo.GetTaskSession(t.Context(), "session")
	require.NoError(t, err)
	turn := &models.Turn{ID: "turn-race", TaskID: task.ID, TaskSessionID: session.ID, StartedAt: time.Now().UTC()}
	_, err = repo.CreateTurnWithStepStamp(t.Context(), turn)
	require.NoError(t, err)
	wait := workflowWaitForTurn(task, session, turn.ID, entryID, "wait-race")
	storeWorkflowWaitSource(t, repo, wait)

	secondDB := openSecondPostgresConnection(t, dsn, db)
	secondRepo, err := NewWithDB(secondDB, secondDB, nil)
	require.NoError(t, err)

	start := make(chan struct{})
	var group sync.WaitGroup
	var inserted, claimed bool
	var waitErr, claimErr error
	group.Add(2)
	go func() {
		defer group.Done()
		<-start
		_, inserted, waitErr = repo.RegisterWorkflowWait(t.Context(), wait)
	}()
	go func() {
		defer group.Done()
		<-start
		_, claimed, claimErr = secondRepo.ClaimStepCompletionSignal(t.Context(), task.ID, session.ID,
			models.PendingStepCompletionSignal{
				StepID: task.WorkflowStepID, WorkflowStepTransitionID: &entryID,
				SourceTurnID: turn.ID, Summary: "done",
			})
	}()
	close(start)
	group.Wait()

	require.NotEqual(t, inserted, claimed, "exactly one turn disposition should commit")
	if inserted {
		require.NoError(t, waitErr)
		require.ErrorIs(t, claimErr, ErrStepCompletionWaitConflict)
		return
	}
	require.NoError(t, claimErr)
	require.ErrorIs(t, waitErr, ErrWorkflowWaitCompletionConflict)
}

func TestPostgresWorkflowWaitRegistrationVersusTurnClose(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	db := testutil.OpenIsolatedPostgres(t, dsn)
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	seedTurnStepStampSession(t, repo, "task", "step-a", "session")
	_, _, entryID, err := repo.GetTaskWorkflowStepEntry(t.Context(), "task")
	require.NoError(t, err)
	task, err := repo.GetTask(t.Context(), "task")
	require.NoError(t, err)
	session, err := repo.GetTaskSession(t.Context(), "session")
	require.NoError(t, err)
	turn := &models.Turn{ID: "turn-close-race", TaskID: task.ID, TaskSessionID: session.ID, StartedAt: time.Now().UTC()}
	_, err = repo.CreateTurnWithStepStamp(t.Context(), turn)
	require.NoError(t, err)
	wait := workflowWaitForTurn(task, session, turn.ID, entryID, "wait-close-race")
	storeWorkflowWaitSource(t, repo, wait)

	secondDB := openSecondPostgresConnection(t, dsn, db)
	secondRepo, err := NewWithDB(secondDB, secondDB, nil)
	require.NoError(t, err)
	start := make(chan struct{})
	var group sync.WaitGroup
	var inserted bool
	var waitErr, closeErr error
	group.Add(2)
	go func() {
		defer group.Done()
		<-start
		_, inserted, waitErr = repo.RegisterWorkflowWait(t.Context(), wait)
	}()
	go func() {
		defer group.Done()
		<-start
		closeErr = secondRepo.CompleteTurn(t.Context(), turn.ID)
	}()
	close(start)
	group.Wait()

	require.NoError(t, closeErr)
	if inserted {
		require.NoError(t, waitErr)
		return
	}
	require.ErrorIs(t, waitErr, ErrWorkflowWaitTurnClosed)
}
