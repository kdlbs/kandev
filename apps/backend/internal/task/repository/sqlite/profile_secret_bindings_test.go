package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func bindingPatch(slot, secret string, revision int64) models.ProfileSecretBindingPatch {
	return models.ProfileSecretBindingPatch{SlotID: slot, ProfileKind: "agent", ProfileID: "profile", SecretID: secret, ExpectedRevision: revision}
}

func checkProfileSecretBindingPersistence(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := t.Context()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "bindings", Name: "Bindings"}))
	absent, err := repo.GetProfileSecretBinding(ctx, "bindings", "one")
	require.NoError(t, err)
	require.Nil(t, absent)
	rows, err := repo.PatchProfileSecretBindings(ctx, "bindings", []models.ProfileSecretBindingPatch{bindingPatch("one", "secret-one", 0)})
	require.NoError(t, err)
	require.Equal(t, int64(1), rows[0].Revision)
	first := rows[0]
	rows, err = repo.PatchProfileSecretBindings(ctx, "bindings", []models.ProfileSecretBindingPatch{bindingPatch("one", "secret-one", 1)})
	require.NoError(t, err)
	require.Equal(t, first, rows[0])
	require.NoError(t, repo.initSchema())
	restarted := NewWithInitializedDB(repo.db, repo.ro, nil)
	saved, err := restarted.GetProfileSecretBinding(ctx, "bindings", "one")
	require.NoError(t, err)
	require.Equal(t, first, *saved)
	_, err = repo.PatchProfileSecretBindings(ctx, "bindings", []models.ProfileSecretBindingPatch{bindingPatch("two", "secret-two", 0), bindingPatch("one", "stale", 0)})
	require.ErrorIs(t, err, models.ErrProfileSecretBindingConflict)
	absent, err = repo.GetProfileSecretBinding(ctx, "bindings", "two")
	require.NoError(t, err)
	require.Nil(t, absent)
	rows, err = repo.PatchProfileSecretBindings(ctx, "bindings", []models.ProfileSecretBindingPatch{bindingPatch("one", "", 1)})
	require.NoError(t, err)
	require.Equal(t, int64(2), rows[0].Revision)
	rows, err = repo.PatchProfileSecretBindings(ctx, "bindings", []models.ProfileSecretBindingPatch{bindingPatch("one", "secret-one", 2)})
	require.NoError(t, err)
	require.Equal(t, int64(3), rows[0].Revision)
	_, err = repo.PatchProfileSecretBindings(ctx, "bindings", []models.ProfileSecretBindingPatch{bindingPatch("one", "stale", 1)})
	require.ErrorIs(t, err, models.ErrProfileSecretBindingConflict)
	reassigned := bindingPatch("one", "secret-one", 3)
	reassigned.ProfileID = "other"
	_, err = repo.PatchProfileSecretBindings(ctx, "bindings", []models.ProfileSecretBindingPatch{reassigned})
	require.ErrorIs(t, err, models.ErrProfileSecretBindingConflict)
	denied := errors.New("manager demoted")
	_, err = repo.PatchProfileSecretBindingsAuthorized(ctx, "bindings", []models.ProfileSecretBindingPatch{bindingPatch("two", "denied", 0)}, func(context.Context) error { return denied })
	require.ErrorIs(t, err, denied)
	rows, err = repo.ListProfileSecretBindings(ctx, "bindings")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.NoError(t, repo.DeleteProfileSecretBindingsByProfile(ctx, "agent", "profile"))
	rows, err = repo.ListProfileSecretBindings(ctx, "bindings")
	require.NoError(t, err)
	require.Empty(t, rows)
	_, err = repo.PatchProfileSecretBindings(ctx, "bindings", []models.ProfileSecretBindingPatch{bindingPatch("one", "secret-one", 0)})
	require.NoError(t, err)
	require.NoError(t, repo.DeleteWorkspace(ctx, "bindings"))
	rows, err = repo.ListProfileSecretBindings(ctx, "bindings")
	require.NoError(t, err)
	require.Empty(t, rows)
}

func TestProfileSecretBindingPersistence(t *testing.T) {
	checkProfileSecretBindingPersistence(t, newRepoForEntityTests(t))
}
func TestPostgresProfileSecretBindingPersistence(t *testing.T) {
	checkProfileSecretBindingPersistence(t, openPostgresRepo(t))
}
