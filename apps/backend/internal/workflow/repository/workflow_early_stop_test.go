package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/workflow/models"
)

func TestWorkflowEarlyStopPersistenceAndClear(t *testing.T) {
	repo, database := setupTestRepoWithDB(t)
	ctx := context.Background()
	policy := &models.EarlyStopPolicy{MaxContinues: 3, Then: models.EarlyStopThenInitialAgent}
	step := &models.WorkflowStep{WorkflowID: "wf-test", Name: "Implement", Position: 0, EarlyStop: policy}
	require.NoError(t, repo.CreateStep(ctx, step))

	got, err := repo.GetStep(ctx, step.ID)
	require.NoError(t, err)
	require.Equal(t, policy, got.EarlyStop)
	var persisted string
	require.NoError(t, database.GetContext(ctx, &persisted, database.Rebind(`SELECT early_stop FROM workflow_steps WHERE id = ?`), step.ID))
	require.Contains(t, persisted, `"max_continues":3`)

	got.EarlyStop = nil
	got.EarlyStopSet = false
	require.NoError(t, repo.UpdateStep(ctx, got))
	got, err = repo.GetStep(ctx, step.ID)
	require.NoError(t, err)
	require.Equal(t, policy, got.EarlyStop)

	got.EarlyStop = nil
	got.EarlyStopSet = true
	require.NoError(t, repo.UpdateStep(ctx, got))
	got, err = repo.GetStep(ctx, step.ID)
	require.NoError(t, err)
	require.Nil(t, got.EarlyStop)
}
