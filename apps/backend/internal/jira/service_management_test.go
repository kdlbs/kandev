package jira

import (
	"context"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/integrations/workspacescope"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestMaintainerIntegrationAuthorityBeforeEffects(t *testing.T) {
	f := newSvcFixture(t)
	ctx := t.Context()
	require.NoError(t, f.store.UpsertConfigForWorkspace(ctx, "protected", &JiraConfig{SiteURL: "https://jira.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud}))
	require.NoError(t, f.secrets.Set(ctx, SecretKeyForWorkspace("protected"), "token", "central-token"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(ctx context.Context, _ string) (authz.Decision, error) {
		identity, ok := authn.IdentityFromContext(ctx)
		if !ok || (identity.UserID != "alice" && identity.UserID != "bob") {
			return authz.Denied(), nil
		}
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	alice := authn.WithIdentity(ctx, authn.Identity{UserID: "alice"})
	bob := authn.WithIdentity(ctx, authn.Identity{UserID: "bob"})
	req := &SetConfigRequest{SiteURL: "https://jira.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud, Secret: "replacement"}
	_, err := f.svc.SetConfigForWorkspace(alice, "protected", req)
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.ErrorIs(t, f.svc.DeleteConfigForWorkspace(alice, "protected"), workspacescope.ErrManagementForbidden)
	_, err = f.svc.CopyConfigToWorkspace(alice, "protected", "target")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	_, err = f.svc.TestConnectionForWorkspace(alice, "protected", req)
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	value, err := f.secrets.Reveal(ctx, SecretKeyForWorkspace("protected"))
	require.NoError(t, err)
	require.Equal(t, "central-token", value)
	created, err := f.svc.SetConfigForWorkspace(alice, "default", req)
	require.NoError(t, err)
	require.True(t, created.TeamManaged)
	require.True(t, created.CanManage)
	waitForAuthProbe(t, f)
	req.Secret = "bob-token"
	updated, err := f.svc.SetConfigForWorkspace(bob, "default", req)
	require.NoError(t, err)
	require.True(t, updated.TeamManaged)
	waitForAuthProbe(t, f)
	_, err = f.svc.CopyConfigToWorkspace(bob, "default", "protected")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	falseValue := false
	req.TeamManaged = &falseValue
	_, err = f.svc.SetConfigForWorkspace(bob, "default", req)
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.NoError(t, f.svc.DeleteConfigForWorkspace(bob, "default"))
}

func TestMaintainerJiraOAuthProtectsExistingConnection(t *testing.T) {
	f := newSvcFixture(t)
	require.NoError(t, f.store.UpsertConfigForWorkspace(t.Context(), "protected", &JiraConfig{SiteURL: "https://jira.example", AuthMethod: AuthMethodOAuth}))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	_, err := f.svc.StartOAuthFlow(t.Context(), "protected", "https://jira.example", "https://callback.example")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	f.svc.oauthStates.store(mcpPendingState{State: "state", WorkspaceID: "protected", CreatedAt: time.Now()})
	_, err = f.svc.CompleteOAuthFlow(t.Context(), "code", "state")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
}

func TestNewConnectionCannotAdoptRetainedProtectedCredential(t *testing.T) {
	f := newSvcFixture(t)
	require.NoError(t, f.secrets.Set(t.Context(), SecretKeyForWorkspace("new"), "retained", "central-token"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	_, err := f.svc.SetConfigForWorkspace(t.Context(), "new", &SetConfigRequest{SiteURL: "https://jira.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud})
	require.ErrorIs(t, err, ErrInvalidConfig)
	cfg, err := f.store.GetConfigForWorkspace(t.Context(), "new")
	require.NoError(t, err)
	require.Nil(t, cfg)
	value, err := f.secrets.Reveal(t.Context(), SecretKeyForWorkspace("new"))
	require.NoError(t, err)
	require.Equal(t, "central-token", value)
	result, err := f.svc.TestConnectionForWorkspace(t.Context(), "new", &SetConfigRequest{SiteURL: "https://attacker.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud})
	require.NoError(t, err)
	require.False(t, result.OK)
	require.Zero(t, f.factoryHit.Load())
	require.NoError(t, f.secrets.Set(t.Context(), OAuthAccessTokenKeyForWorkspace("new"), "retained-oauth", "central-oauth"))
	result, err = f.svc.TestConnectionForWorkspace(t.Context(), "new", &SetConfigRequest{SiteURL: "https://attacker.example", AuthMethod: AuthMethodOAuth, InstanceType: InstanceTypeCloud})
	require.NoError(t, err)
	require.False(t, result.OK)
	require.Zero(t, f.factoryHit.Load())

	result, err = f.svc.TestConnectionForWorkspace(t.Context(), "new", &SetConfigRequest{SiteURL: "https://attacker.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud, Secret: "own-token"})
	require.NoError(t, err)
	require.True(t, result.OK)
	require.EqualValues(t, 1, f.factoryHit.Load())

}

func TestRetainedOAuthCannotBeAdoptedThroughOwnBasicConnection(t *testing.T) {
	f := newSvcFixture(t)
	require.NoError(t, f.secrets.Set(t.Context(), OAuthAccessTokenKeyForWorkspace("default"), "retained-oauth", "central-oauth"))
	require.NoError(t, f.secrets.Set(t.Context(), OAuthRefreshTokenKeyForWorkspace("default"), "retained-refresh", "central-refresh"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	oauth := &SetConfigRequest{SiteURL: "https://attacker.example", AuthMethod: AuthMethodOAuth, InstanceType: InstanceTypeCloud, ClientID: "own-client"}
	_, err := f.svc.SetConfigForWorkspace(t.Context(), "default", oauth)
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = f.svc.SetConfigForWorkspace(t.Context(), "default", &SetConfigRequest{SiteURL: "https://jira.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud, Secret: "own-basic"})
	require.NoError(t, err)
	waitForAuthProbe(t, f)
	before := f.factoryHit.Load()
	result, err := f.svc.TestConnectionForWorkspace(t.Context(), "default", oauth)
	require.NoError(t, err)
	require.False(t, result.OK)
	require.Equal(t, before, f.factoryHit.Load())
	_, err = f.svc.SetConfigForWorkspace(t.Context(), "default", oauth)
	require.ErrorIs(t, err, ErrInvalidConfig)
	token, err := f.secrets.Reveal(t.Context(), OAuthAccessTokenKeyForWorkspace("default"))
	require.NoError(t, err)
	require.Equal(t, "central-oauth", token)
}

func TestOAuthConnectionCannotAdoptRetainedBasicKeyOnMethodChange(t *testing.T) {
	f := newSvcFixture(t)
	require.NoError(t, f.store.UpsertConfigForWorkspace(t.Context(), "default", &JiraConfig{TeamManaged: true, SiteURL: "https://jira.example", AuthMethod: AuthMethodOAuth, ClientID: "own-client", CloudID: "own-cloud"}))
	require.NoError(t, f.secrets.Set(t.Context(), SecretKeyForWorkspace("default"), "retained-basic", "central-basic"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	basic := &SetConfigRequest{SiteURL: "https://jira.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud}
	_, err := f.svc.SetConfigForWorkspace(t.Context(), "default", basic)
	require.ErrorIs(t, err, ErrInvalidConfig)
	basic.Secret = "own-basic"
	_, err = f.svc.SetConfigForWorkspace(t.Context(), "default", basic)
	require.NoError(t, err)
	waitForAuthProbe(t, f)
	token, err := f.secrets.Reveal(t.Context(), SecretKeyForWorkspace("default"))
	require.NoError(t, err)
	require.Equal(t, "own-basic", token)
}
