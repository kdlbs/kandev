package sqlite

import (
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestDeleteRepositoryIfUnboundChecksStoredAssignments(t *testing.T) {
	repo := newRepoForEntityTests(t)
	seedWorkspace(t, repo, "bound-delete")
	row := &models.Repository{ID: "unbound-delete", WorkspaceID: "bound-delete", Name: "Repository"}
	require.NoError(t, repo.CreateRepository(t.Context(), row))
	stale, err := repo.GetRepository(t.Context(), row.ID)
	require.NoError(t, err)
	require.Empty(t, stale.SecretBindings)
	bindings := []models.RepositorySecretBinding{{Key: "TOKEN", SecretID: "protected"}}
	require.NoError(t, repo.UpdateRepositoryWithSecretBindings(t.Context(), row, bindings))
	deleted, err := repo.DeleteRepositoryIfUnbound(t.Context(), stale.ID)
	require.NoError(t, err)
	require.False(t, deleted)
	stored, err := repo.GetRepository(t.Context(), row.ID)
	require.NoError(t, err)
	require.Len(t, stored.SecretBindings, 1)
	require.Equal(t, "protected", stored.SecretBindings[0].SecretID)
	require.NoError(t, repo.UpdateRepositoryWithSecretBindings(t.Context(), stored, nil))
	deleted, err = repo.DeleteRepositoryIfUnbound(t.Context(), row.ID)
	require.NoError(t, err)
	require.True(t, deleted)
}

func TestUnboundRepositoryDeletePreservesActiveSessionReason(t *testing.T) {
	repo := newRepoForEntityTests(t)
	seedRepoLink(t, repo, "workspace", "repository", "task", "session", "IDLE")
	deleted, err := repo.DeleteRepositoryIfUnbound(t.Context(), "repository")
	require.False(t, deleted)
	require.ErrorIs(t, err, repoerrors.ErrRepositoryActiveTaskSessions)
	_, err = repo.GetRepository(t.Context(), "repository")
	require.NoError(t, err)
}

func TestPostgresRepositoryRetainedBindingsSnapshot(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	ctx := t.Context()
	seedWorkspace(t, repo, "binding-snapshot")
	row := &models.Repository{ID: "binding-snapshot-repo", WorkspaceID: "binding-snapshot", Name: "Before"}
	require.NoError(t, repo.CreateRepositoryWithSecretBindings(ctx, row, []models.RepositorySecretBinding{{Key: "TOKEN", SecretID: "before"}}))
	stale, err := repo.GetRepository(ctx, row.ID)
	require.NoError(t, err)
	replacement := []models.RepositorySecretBinding{{Key: "TOKEN", SecretID: "after"}}
	ownerRow := *stale
	require.NoError(t, repo.UpdateRepositoryWithSecretBindingsAndCheckoutIntent(ctx, &ownerRow, replacement, models.RepositoryCheckoutIntent{}))
	stale.Name = "Rename without binding write"
	require.NoError(t, repo.UpdateRepositoryWithCheckoutIntent(ctx, stale, models.RepositoryCheckoutIntent{}))
	committed, err := repo.GetRepository(ctx, row.ID)
	require.NoError(t, err)
	require.Equal(t, committed.SecretBindings, stale.SecretBindings)
	require.Equal(t, "after", stale.SecretBindings[0].SecretID)
	require.Equal(t, committed.UpdatedAt, stale.UpdatedAt)
}
