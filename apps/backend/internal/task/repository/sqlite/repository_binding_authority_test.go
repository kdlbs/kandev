package sqlite

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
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
