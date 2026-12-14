package service

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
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

type repositoryReadInterleaving struct {
	repository.RepositoryEntityRepository
	afterRead func(*models.Repository)
}

func (r *repositoryReadInterleaving) GetRepository(ctx context.Context, id string) (*models.Repository, error) {
	row, err := r.RepositoryEntityRepository.GetRepository(ctx, id)
	if err == nil && r.afterRead != nil {
		next := r.afterRead
		r.afterRead = nil
		next(row)
	}
	return row, err
}

func TestMaintainerRepositoryEchoReturnsCommittedBindings(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := t.Context()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "echo-workspace", OwnerID: "owner", Name: "Workspace"}))
	require.NoError(t, repo.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{WorkspaceID: "echo-workspace", UserID: "maintainer", Role: "maintainer"}))
	row := &models.Repository{ID: "echo-repository", WorkspaceID: "echo-workspace", Name: "Before", SourceType: "provider"}
	require.NoError(t, repo.CreateRepositoryWithSecretBindings(ctx, row, []models.RepositorySecretBinding{{Key: "TOKEN", SecretID: "before"}}))
	var ownerVersion *models.Repository
	svc.repoEntities = &repositoryReadInterleaving{RepositoryEntityRepository: repo, afterRead: func(stale *models.Repository) {
		replacement := []models.RepositorySecretBinding{{Key: "TOKEN", SecretID: "owner-replacement"}}
		ownerRow := *stale
		require.NoError(t, repo.UpdateRepositoryWithSecretBindingsAndCheckoutIntent(ctx, &ownerRow, replacement, models.RepositoryCheckoutIntent{}))
		var err error
		ownerVersion, err = repo.GetRepository(ctx, row.ID)
		require.NoError(t, err)
		_, err = repo.DB().ExecContext(ctx, `CREATE TRIGGER reject_echo_write BEFORE INSERT ON repository_secret_bindings BEGIN SELECT RAISE(ABORT,'binding echo wrote'); END`)
		require.NoError(t, err)
	}}
	eventBus.ClearEvents()
	name := "Maintainer rename"
	echo := []RepositorySecretBindingInput{{Key: "TOKEN", SecretID: "before"}}
	updated, err := svc.UpdateRepository(ctxAs("maintainer"), row.ID, &UpdateRepositoryRequest{Name: &name, SecretBindings: &echo})
	require.NoError(t, err)
	require.Equal(t, ownerVersion.SecretBindings, updated.SecretBindings)
	require.True(t, updated.UpdatedAt.After(ownerVersion.UpdatedAt))
	stored, err := repo.GetRepository(ctx, row.ID)
	require.NoError(t, err)
	require.Equal(t, stored.SecretBindings, updated.SecretBindings)
	published := eventBus.GetPublishedEvents()
	require.Len(t, published, 1)
	require.Equal(t, []map[string]string{{"key": "TOKEN", "secret_id": "owner-replacement"}}, published[0].Data.(map[string]interface{})["secret_bindings"])
}
