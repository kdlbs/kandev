package github

import (
	"context"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/integrations/workspacescope"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestMaintainerGitHubConnectionAuthority(t *testing.T) {
	svc, secrets := newWorkspaceConnectionService(t, "octocat")
	central, err := svc.SetWorkspaceConnection(t.Context(), "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "central-token"})
	require.NoError(t, err)
	require.False(t, central.TeamManaged)
	svc.SetWorkspaceDecisionAuthorizer(func(ctx context.Context, _ string) (authz.Decision, error) {
		identity, _ := authn.IdentityFromContext(ctx)
		if identity.UserID != "alice" && identity.UserID != "bob" {
			return authz.Denied(), nil
		}
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	alice := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	bob := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob"})
	_, err = svc.SetWorkspaceConnection(alice, "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "replacement"})
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.ErrorIs(t, svc.DeleteWorkspaceConnection(alice, "ws-1"), workspacescope.ErrManagementForbidden)
	require.ErrorIs(t, svc.CopyWorkspaceConnectionToWorkspace(alice, "ws-1", "target"), workspacescope.ErrManagementForbidden)
	_, err = svc.StartAppInstallation(alice, "ws-1", "alice", "unknown")
	// The missing deployment App is reported without starting a flow; direct adapter rejects replacement independently.
	require.ErrorIs(t, err, ErrGitHubNotConfigured)
	err = (&serviceAppConnectionStore{service: svc}).ReplaceWorkspaceConnection(alice, &WorkspaceConnection{WorkspaceID: "ws-1", CredentialGeneration: central.CredentialGeneration + 1}, workspaceConnectionExpectation(central))
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.Equal(t, "central-token", secrets.values[WorkspacePATSecretKeyForHost("ws-1", central.GitHubHost)])
	require.NoError(t, func() error { _, err := svc.store.db.Exec(`INSERT INTO workspaces (id) VALUES ('team')`); return err }())
	team, err := svc.SetWorkspaceConnection(alice, "team", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "team-token"})
	require.NoError(t, err)
	require.True(t, team.TeamManaged)
	require.True(t, team.CanManage)
	_, err = svc.SetWorkspaceConnection(bob, "team", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "bob-token"})
	require.NoError(t, err)
	require.NoError(t, svc.DeleteWorkspaceConnection(bob, "team"))
}

func TestMaintainerGitHubOAuthCallbackRechecksAuthorityBeforeExchange(t *testing.T) {
	svc, _ := newWorkspaceConnectionService(t, "octocat")
	actor := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	_, err := svc.SetWorkspaceConnection(actor, "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "central-token"})
	require.NoError(t, err)
	oauth := &fakeGitHubAppOAuth{}
	installation := NewAppInstallationService(AppInstallationConfig{RegistrationID: "registration-test", Slug: "test-app", CallbackURL: "https://callback.example"}, NewOAuthFlowManager(svc.store), &serviceAppConnectionStore{service: svc}, &fakeAppInstallationVerifier{}, oauth)
	start, err := installation.Start(actor, "ws-1", "alice")
	require.NoError(t, err)
	svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	_, err = installation.Complete(actor, AppInstallationCallback{WorkspaceID: "ws-1", UserID: "alice", State: start.State, Code: "code", InstallationID: 1})
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.Empty(t, oauth.exchangeCode)
}

func TestMaintainerCannotCopyTeamGitHubCLICredentials(t *testing.T) {
	svc, _ := newWorkspaceConnectionService(t, "octocat")
	require.NoError(t, svc.store.UpsertWorkspaceConnection(t.Context(), &WorkspaceConnection{WorkspaceID: "ws-1", TeamManaged: true, Source: ConnectionSourceGHCLI, Login: "operator", GitHubHost: defaultGitHubHost, Status: ConnectionStatusActive}))
	seedConnectionWorkspaces(t, svc.store, "target")
	svc.SetWorkspaceDecisionAuthorizer(func(ctx context.Context, _ string) (authz.Decision, error) {
		identity, _ := authn.IdentityFromContext(ctx)
		role := authz.WorkspaceRoleMaintainer
		if identity.Role == authn.RoleAdmin {
			role = authz.WorkspaceRoleOwner
		}
		return authz.Decision{Scopes: authz.WorkspaceScopes(role)}, nil
	})
	member := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice", Role: authn.RoleMember})
	require.ErrorIs(t, svc.CopyWorkspaceConnectionToWorkspace(member, "ws-1", "target"), ErrGHCLIOperatorRequired)
	target, err := svc.store.GetWorkspaceConnection(t.Context(), "target")
	require.NoError(t, err)
	require.Nil(t, target)
	admin := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin})
	require.NoError(t, svc.CopyWorkspaceConnectionToWorkspace(admin, "ws-1", "target"))
}
