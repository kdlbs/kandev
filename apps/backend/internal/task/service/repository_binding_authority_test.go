package service

import (
	"context"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestMaintainerRepositoryEditsPreserveOwnerCredentialAssignments(t *testing.T) {
	svc, _, repo := createTestService(t)
	require.NoError(t, repo.CreateWorkspace(t.Context(), &models.Workspace{ID: "protected-bindings", OwnerID: "owner", Name: "Protected"}))
	require.NoError(t, repo.UpsertWorkspaceMember(t.Context(), &models.WorkspaceMember{WorkspaceID: "protected-bindings", UserID: "maintainer", Role: "maintainer"}))
	retained := []models.RepositorySecretBinding{{Key: "TOKEN", SecretID: "unavailable"}, {Key: "SECOND", SecretID: "also-unavailable"}}
	row := &models.Repository{ID: "bound-repo", WorkspaceID: "protected-bindings", Name: "Before", SourceType: "provider"}
	require.NoError(t, repo.CreateRepositoryWithSecretBindings(t.Context(), row, retained))
	storedBefore, err := repo.GetRepository(t.Context(), row.ID)
	require.NoError(t, err)
	retained = storedBefore.SecretBindings
	ctx := ctxAs("maintainer")
	name := "Authored"
	updated, err := svc.UpdateRepository(ctx, row.ID, &UpdateRepositoryRequest{Name: &name})
	require.NoError(t, err)
	require.Equal(t, retained, updated.SecretBindings)
	unchanged := []RepositorySecretBindingInput{{Key: "TOKEN", SecretID: "unavailable"}, {Key: "SECOND", SecretID: "also-unavailable"}}
	_, err = repo.DB().ExecContext(t.Context(), `CREATE TRIGGER reject_binding_echo BEFORE INSERT ON repository_secret_bindings BEGIN SELECT RAISE(ABORT, 'owner binding insert attempted'); END`)
	require.NoError(t, err)
	name = "Authored with reordered bindings"
	updated, err = svc.UpdateRepository(ctx, row.ID, &UpdateRepositoryRequest{Name: &name, SecretBindings: &unchanged})
	require.NoError(t, err)
	require.Equal(t, retained, updated.SecretBindings)
	ownerName := "Owner write must roll back"
	_, err = svc.UpdateRepository(ctxAs("owner"), row.ID, &UpdateRepositoryRequest{Name: &ownerName, SecretBindings: &unchanged})
	require.ErrorContains(t, err, "owner binding insert attempted")
	for _, replacement := range [][]RepositorySecretBindingInput{{}, {{Key: "TOKEN", SecretID: "another"}, {Key: "SECOND", SecretID: "also-unavailable"}}, {{Key: "TOKEN", SecretID: "unavailable"}, {Key: "TOKEN", SecretID: "unavailable"}}} {
		deniedName := "Denied"
		_, err := svc.UpdateRepository(ctx, row.ID, &UpdateRepositoryRequest{Name: &deniedName, SecretBindings: &replacement})
		require.ErrorIs(t, err, ErrForbidden)
	}
	require.ErrorIs(t, svc.DeleteRepository(ctx, row.ID), ErrForbidden)
	stored, err := repo.GetRepository(t.Context(), row.ID)
	require.NoError(t, err)
	require.Equal(t, name, stored.Name)
	require.Equal(t, retained, stored.SecretBindings)
	_, err = svc.CreateRepository(ctx, &CreateRepositoryRequest{WorkspaceID: "protected-bindings", Name: "Denied new binding", SourceType: "provider", SecretBindings: unchanged})
	require.ErrorIs(t, err, ErrForbidden)
}

type sessionBlockedRepository struct {
	repository.RepositoryEntityRepository
}

func (*sessionBlockedRepository) DeleteRepositoryIfUnbound(context.Context, string) (bool, error) {
	return false, repoerrors.ErrRepositoryActiveTaskSessions
}

func TestConditionalRepositoryDeletionReportsActiveSession(t *testing.T) {
	svc, _, repo := createTestService(t)
	require.NoError(t, repo.CreateWorkspace(t.Context(), &models.Workspace{ID: "workspace", OwnerID: "owner", Name: "Workspace"}))
	require.NoError(t, repo.UpsertWorkspaceMember(t.Context(), &models.WorkspaceMember{WorkspaceID: "workspace", UserID: "maintainer", Role: "maintainer"}))
	svc.repoEntities = &sessionBlockedRepository{RepositoryEntityRepository: repo}
	row := &models.Repository{ID: "repository", WorkspaceID: "workspace"}
	require.ErrorIs(t, svc.deleteRepositoryWithCredentialAuthority(ctxAs("maintainer"), row), ErrActiveTaskSessions)
	pruned, err := svc.pruneRepositoryWithCredentialAuthority(ctxAs("maintainer"), row, repo)
	require.NoError(t, err)
	require.False(t, pruned)
}
