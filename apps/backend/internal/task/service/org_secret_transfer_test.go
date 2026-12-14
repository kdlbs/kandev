package service

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/stretchr/testify/require"
)

func TestOrgSecretTransferUsesCurrentWorkspaceWithoutRewritingExposure(t *testing.T) {
	svc, _, repo := createTestService(t)
	task := seedServiceTaskTransfer(t, repo, "owner-1")
	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	repo.DB().SetMaxOpenConns(4)
	database := sqlx.NewDb(repo.DB(), "sqlite3")
	store, cleanup, err := secrets.Provide(database, database, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, cleanup()) })
	credentials := secrets.NewService(secrets.NewUserVisibleStore(store), nil)
	credentials.SetAuthEnabled(func() bool { return true })
	credentials.SetSharedSecretAuthority(func(ctx context.Context, workspaceID, userID string) (authz.Decision, error) {
		if userID != "" {
			ctx = authn.WithIdentity(ctx, authn.Identity{UserID: userID, Role: authn.RoleAdmin})
		}
		return svc.WorkspaceDecisionByID(ctx, workspaceID)
	})
	admin := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner-1", Role: authn.RoleAdmin})
	item, err := credentials.Create(admin, &secrets.CreateSecretRequest{Name: "transfer-org-fixture", Value: "synthetic-transfer-value", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{task.WorkspaceID}})
	require.NoError(t, err)
	value, err := credentials.ResolveWorkspaceValue(admin, secrets.WorkspaceSecretUse{TaskID: task.ID, ActorUserID: "owner-1", EnvKey: "TEAM_TOKEN"}, item.ID, task.WorkspaceID)
	require.NoError(t, err)
	require.Equal(t, "synthetic-transfer-value", value)
	svc.SetOrgSecretAuthority(credentials)
	svc.SetSharedSecretUseChecker(credentials.AuthorizeSharedSecretTaskUse)
	require.NoError(t, svc.AuthorizeTaskPromptScope(admin, task.ID))
	command := serviceTaskTransferCommand(task)
	_, err = svc.TransferTask(admin, command)
	require.NoError(t, err)
	require.ErrorIs(t, svc.AuthorizeTaskPromptScope(admin, task.ID), ErrSharedSecretNotPermitted)
	require.ErrorIs(t, svc.AuthorizeTaskScope(admin, task.ID, authz.ScopeSessionExec), ErrSharedSecretNotPermitted)
	require.NoError(t, svc.AuthorizeTaskScope(admin, task.ID, authz.ScopeSessionControl))
	destinations := []string{command.DestinationWorkspaceID}
	_, err = credentials.UpdateOrgSecret(admin, item.ID, &secrets.UpdateSecretRequest{AllowedWorkspaceIDs: &destinations})
	require.NoError(t, err)
	require.NoError(t, svc.AuthorizeTaskPromptScope(admin, task.ID))
	uses, err := store.SharedSecretUsesForTask(t.Context(), task.ID)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, task.WorkspaceID, uses[0].WorkspaceID, "moving a task must not rewrite historical attribution")
}
