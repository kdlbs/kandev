package repository

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/testutil"
	"github.com/kandev/kandev/internal/workflow/models"
)

// The end position moves while the append waits for the workflow row, so an
// append that read it before the lock would store a stale position.
//
// @covers AC-TASKS-WORKFLOW-STEP-ORDERING-002.3
func TestPostgresAppendStepReadsPositionAfterWorkflowLock(t *testing.T) {
	repo := setupPostgresDecisionTestRepo(t, testutil.PostgresDSNFromEnv(t), 2)
	seedReorderSteps(t, repo)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	blocker, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = blocker.Rollback() })
	_, err = blocker.ExecContext(ctx, `SELECT id FROM workflows WHERE id = 'wf-test' FOR UPDATE`)
	require.NoError(t, err)
	var blockerPID int
	require.NoError(t, blocker.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&blockerPID))

	step := &models.WorkflowStep{ID: "appended", WorkflowID: "wf-test", Name: "Appended"}
	finished := make(chan error, 1)
	go func() {
		_, err := repo.AppendStepWithDemotedStartSteps(ctx, step)
		finished <- err
	}()
	for {
		var waiting bool
		require.NoError(t, blocker.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE NOT granted AND $1 = ANY(pg_blocking_pids(pid)))`, blockerPID).Scan(&waiting))
		if waiting {
			break
		}
		runtime.Gosched()
	}
	_, err = blocker.ExecContext(ctx, `UPDATE workflow_steps SET position = 7 WHERE id = 'c'`)
	require.NoError(t, err)
	require.NoError(t, blocker.Commit())
	require.NoError(t, <-finished)

	stored, err := repo.GetStep(ctx, "appended")
	require.NoError(t, err)
	require.Equal(t, 8, stored.Position)
}
