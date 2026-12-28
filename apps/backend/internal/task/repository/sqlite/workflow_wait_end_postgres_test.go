package sqlite

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

// PostgreSQL twin of TestWorkflowWaitEndedAtFreezesAtFirstSettle: the trigger
// is a BEFORE UPDATE function there, so it must freeze the same value.
func TestPostgresWorkflowWaitEndedAtFreezesAtFirstSettle(t *testing.T) {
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
	turn := &models.Turn{ID: "turn-end", TaskID: task.ID, TaskSessionID: session.ID, StartedAt: time.Now().UTC()}
	_, err = repo.CreateTurnWithStepStamp(t.Context(), turn)
	require.NoError(t, err)
	wait := workflowWaitForTurn(task, session, turn.ID, entryID, "wait-end")
	storeWorkflowWaitSource(t, repo, wait)
	_, inserted, err := repo.RegisterWorkflowWait(t.Context(), wait)
	require.NoError(t, err)
	require.True(t, inserted)

	setState := func(state string, at time.Time) {
		t.Helper()
		_, err := repo.DB().ExecContext(t.Context(),
			repo.DBX().Rebind(`UPDATE workflow_waits SET state = ?, updated_at = ? WHERE wait_id = ?`),
			state, at, wait.WaitID)
		require.NoError(t, err)
	}
	endedAt := func() sql.NullTime {
		t.Helper()
		var value sql.NullTime
		require.NoError(t, repo.DBX().GetContext(t.Context(), &value,
			repo.DBX().Rebind(`SELECT ended_at FROM workflow_waits WHERE wait_id = ?`), wait.WaitID))
		return value
	}

	setState(models.WorkflowWaitStateWaiting, wait.CreatedAt.Add(time.Minute))
	require.False(t, endedAt().Valid, "a waiting wait has not ended")

	settled := wait.CreatedAt.Add(10 * time.Minute).Truncate(time.Microsecond)
	setState(models.WorkflowWaitStateReady, settled)
	require.True(t, endedAt().Valid)
	require.True(t, endedAt().Time.Equal(settled), "ended_at = %v, want %v", endedAt().Time, settled)

	setState(models.WorkflowWaitStateDispatched, wait.CreatedAt.Add(3*time.Hour))
	require.True(t, endedAt().Time.Equal(settled), "later dispatch moved ended_at to %v", endedAt().Time)
}
