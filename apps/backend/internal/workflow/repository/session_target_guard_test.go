package repository

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/testutil"
	"github.com/kandev/kandev/internal/workflow/models"
)

func dependentStep() *models.WorkflowStep {
	return &models.WorkflowStep{
		ID: "dependent", WorkflowID: "wf-test", Name: "Dependent", Position: 3,
		SessionTarget: &models.WorkflowSessionTarget{Kind: models.WorkflowSessionTargetStep, StepID: "a"},
	}
}

// Import and sync validate the whole step set, then write it in document order.
func TestCreateStepAllowsSessionTargetWrittenLater(t *testing.T) {
	repo := setupTestRepo(t)
	require.NoError(t, repo.CreateStep(context.Background(), dependentStep()))
}

// forEachWorkspaceLock runs test with a workflow outside any workspace, which
// locks an advisory key, and with one that locks its workspace row.
func forEachWorkspaceLock(t *testing.T, test func(*testing.T, *Repository)) {
	t.Helper()
	dsn := testutil.PostgresDSNFromEnv(t)
	for name, workspaceID := range map[string]string{"advisory key": "", "workspace row": "ws-test"} {
		t.Run(name, func(t *testing.T) {
			repo := setupPostgresDecisionTestRepo(t, dsn, 2)
			if workspaceID != "" {
				_, err := repo.db.Exec(`CREATE TABLE workspaces (id TEXT PRIMARY KEY)`)
				require.NoError(t, err)
				_, err = repo.db.Exec(`INSERT INTO workspaces (id) VALUES ($1)`, workspaceID)
				require.NoError(t, err)
				_, err = repo.db.Exec(`UPDATE workflows SET workspace_id = $1 WHERE id = 'wf-test'`, workspaceID)
				require.NoError(t, err)
			}
			seedReorderSteps(t, repo)
			test(t, repo)
		})
	}
}

// commitWhileWaiting runs mutate in a transaction that holds the workflow's
// locks, starts operation, waits until it blocks, then commits.
func commitWhileWaiting(t *testing.T, repo *Repository, mutate func(context.Context, *sqlx.Tx) error, operation func(context.Context) error) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	blocker, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback() }()
	require.NoError(t, repo.lockOfficeEligibilityScopes(ctx, blocker.Tx, nil, nil, []string{"wf-test"}))
	require.NoError(t, mutate(ctx, blocker))
	var blockerPID int
	require.NoError(t, blocker.GetContext(ctx, &blockerPID, `SELECT pg_backend_pid()`))
	finished := make(chan error, 1)
	go func() { finished <- operation(ctx) }()
	for {
		var waiting bool
		require.NoError(t, blocker.GetContext(ctx, &waiting, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE NOT granted AND $1 = ANY(pg_blocking_pids(pid)))`, blockerPID))
		if waiting {
			break
		}
		runtime.Gosched()
	}
	require.NoError(t, blocker.Commit())
	return <-finished
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.14
func TestPostgresCreateStepRefusesConcurrentlyDeletedSessionTarget(t *testing.T) {
	forEachWorkspaceLock(t, func(t *testing.T, repo *Repository) {
		err := commitWhileWaiting(t, repo, func(ctx context.Context, tx *sqlx.Tx) error {
			return repo.deleteStepTx(ctx, tx.Tx, "a")
		}, func(ctx context.Context) error {
			_, err := repo.CreateStepWithDemotedStartSteps(ctx, dependentStep())
			return err
		})
		require.ErrorIs(t, err, models.ErrWorkflowStepNotFound)
		steps, err := repo.ListStepsByWorkflow(context.Background(), "wf-test")
		require.NoError(t, err)
		require.Len(t, steps, 2)
	})
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.14
func TestPostgresDeleteStepRefusesConcurrentlyAddedDependent(t *testing.T) {
	forEachWorkspaceLock(t, func(t *testing.T, repo *Repository) {
		err := commitWhileWaiting(t, repo, func(ctx context.Context, tx *sqlx.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE workflow_steps SET session_target = '{"kind":"step","step_id":"a"}' WHERE id = 'b'`)
			return err
		}, func(ctx context.Context) error {
			return repo.DeleteStepWithReferences(ctx, "wf-test", "a")
		})
		require.ErrorContains(t, err, "is the session target of")
		_, err = repo.GetStep(context.Background(), "a")
		require.NoError(t, err)
	})
}
