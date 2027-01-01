package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/testutil"
	"github.com/kandev/kandev/internal/workflow/models"
)

// DeleteStep skips task cleanup when the active schema has no tasks table.
// A tasks table in a sibling schema must not make that probe report present.
func TestPostgresDeleteStepIgnoresTasksTableInOtherSchema(t *testing.T) {
	repo := setupPostgresDecisionTestRepo(t, testutil.PostgresDSNFromEnv(t), 2)
	ctx := context.Background()
	var currentSchema string
	require.NoError(t, repo.db.GetContext(ctx, &currentSchema, `SELECT current_schema()`))
	otherSchema := currentSchema + "_other"
	_, err := repo.db.ExecContext(ctx, `CREATE SCHEMA `+otherSchema)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = repo.db.Exec(`DROP SCHEMA IF EXISTS ` + otherSchema + ` CASCADE`) })
	_, err = repo.db.ExecContext(ctx, `CREATE TABLE `+otherSchema+`.tasks (id TEXT PRIMARY KEY)`)
	require.NoError(t, err)

	require.NoError(t, repo.CreateStep(ctx, &models.WorkflowStep{ID: "a", WorkflowID: "wf-test", Name: "A"}))
	require.NoError(t, repo.DeleteStep(ctx, "a"))
	_, err = repo.GetStep(ctx, "a")
	require.ErrorIs(t, err, models.ErrWorkflowStepNotFound)
}
