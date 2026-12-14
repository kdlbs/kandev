package sqlite

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestKubernetesEnvironmentStorageLayoutPersists(t *testing.T) {
	repo := newRepoForEntityTests(t)
	testKubernetesEnvironmentStorageLayoutPersists(t, repo)
}

func TestPostgresKubernetesEnvironmentStorageLayoutPersists(t *testing.T) {
	repo, _, _ := newTaskPostgresRepoPair(t)
	testKubernetesEnvironmentStorageLayoutPersists(t, repo)
}

func testKubernetesEnvironmentStorageLayoutPersists(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	seedRecoveryClaimEnvironment(t, repo, "task-layout", "env-layout")
	claim, err := repo.ClaimKubernetesEnvironment(ctx, "env-layout", "task-layout", 1, "create")
	require.NoError(t, err)
	require.Empty(t, claim.StorageLayout, "new inventory starts on the legacy layout")

	claim.StorageLayout = "split-v1"
	require.NoError(t, repo.SaveKubernetesEnvironment(ctx, claim, true))
	require.NoError(t, repo.runMigrations(ctx))
	reloaded, err := repo.GetKubernetesEnvironment(ctx, "env-layout")
	require.NoError(t, err)
	require.Equal(t, "split-v1", reloaded.StorageLayout)
	mutation, err := repo.ClaimKubernetesEnvironment(ctx, "env-layout", "task-layout", 1, "mutate")
	require.NoError(t, err)
	mutation.StorageLayout = ""
	require.ErrorIs(t, repo.SaveKubernetesEnvironment(ctx, mutation, true),
		models.ErrKubernetesEnvironmentConflict)
	reloaded, err = repo.GetKubernetesEnvironment(ctx, "env-layout")
	require.NoError(t, err)
	require.Equal(t, "split-v1", reloaded.StorageLayout)
}

func TestKubernetesEnvironmentLegacyRowDefaultsToEmptyLayout(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedRecoveryClaimEnvironment(t, repo, "task-legacy-layout", "env-legacy-layout")
	_, err := repo.db.ExecContext(ctx, `INSERT INTO task_environment_kubernetes
  (environment_id, task_id, ownership_generation)
  VALUES ('env-legacy-layout', 'task-legacy-layout', 1)`)
	require.NoError(t, err)
	record, err := repo.GetKubernetesEnvironment(ctx, "env-legacy-layout")
	require.NoError(t, err)
	require.Empty(t, record.StorageLayout)
}
