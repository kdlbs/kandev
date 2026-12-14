package sqlite

import (
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestProfileSecretBindingDatabaseRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bindings.db")
	open := func() *Repository {
		raw, err := db.OpenSQLite(path)
		require.NoError(t, err)
		pool := sqlx.NewDb(raw, "sqlite3")
		t.Cleanup(func() { _ = pool.Close() })
		repo, err := NewWithDB(pool, pool, nil)
		require.NoError(t, err)
		return repo
	}
	before := open()
	require.NoError(t, before.CreateWorkspace(t.Context(), &models.Workspace{ID: "restart-bindings", Name: "Bindings"}))
	written, err := before.PatchProfileSecretBindings(t.Context(), "restart-bindings", []models.ProfileSecretBindingPatch{bindingPatch("one", "secret", 0)})
	require.NoError(t, err)
	require.NoError(t, before.db.Close())
	after := open()
	stored, err := after.GetProfileSecretBinding(t.Context(), "restart-bindings", "one")
	require.NoError(t, err)
	require.Equal(t, written[0], *stored)
}

func TestProfileSecretBindingExecutorHardDeletion(t *testing.T) {
	for _, guarded := range []bool{false, true} {
		name := "plain"
		if guarded {
			name = "ownership checked"
		}
		t.Run(name, func(t *testing.T) { checkExecutorProfileBindingDeletion(t, newRepoForEntityTests(t), guarded) })
	}
}

func checkExecutorProfileBindingDeletion(t *testing.T, repo *Repository, guarded bool) {
	ctx := t.Context()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "executor-bindings", Name: "Bindings"}))
	seedExecutorForProfiles(t, repo, "executor-bindings")
	profile := &models.ExecutorProfile{ID: "profile", ExecutorID: "executor-bindings", Name: "Profile"}
	require.NoError(t, repo.CreateExecutorProfile(ctx, profile))
	executor := bindingPatch("executor", "secret", 0)
	executor.ProfileKind = "executor"
	_, err := repo.PatchProfileSecretBindings(ctx, "executor-bindings", []models.ProfileSecretBindingPatch{executor, bindingPatch("agent", "agent-secret", 0)})
	require.NoError(t, err)
	if guarded {
		shared := ""
		require.NoError(t, repo.DeleteExecutorProfileIfOwnershipUnmodified(ctx, profile, &shared))
	} else {
		require.NoError(t, repo.DeleteExecutorProfile(ctx, profile.ID))
	}
	rows, err := repo.ListProfileSecretBindings(ctx, "executor-bindings")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "agent", rows[0].SlotID)
}
