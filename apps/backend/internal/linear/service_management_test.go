package linear

import (
	"context"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/integrations/workspacescope"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestMaintainerIntegrationAuthorityBeforeEffects(t *testing.T) {
	f := newSvcFixture(t)
	ctx := t.Context()
	require.NoError(t, f.store.UpsertConfigForWorkspace(ctx, "protected", &LinearConfig{AuthMethod: AuthMethodAPIKey}))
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
	req := &SetConfigRequest{AuthMethod: AuthMethodAPIKey, Secret: "replacement"}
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

func TestNewConnectionCannotAdoptRetainedProtectedCredential(t *testing.T) {
	f := newSvcFixture(t)
	require.NoError(t, f.secrets.Set(t.Context(), SecretKeyForWorkspace("new"), "retained", "central-token"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	_, err := f.svc.SetConfigForWorkspace(t.Context(), "new", &SetConfigRequest{AuthMethod: AuthMethodAPIKey})
	require.ErrorIs(t, err, ErrInvalidConfig)
	cfg, err := f.store.GetConfigForWorkspace(t.Context(), "new")
	require.NoError(t, err)
	require.Nil(t, cfg)
	value, err := f.secrets.Reveal(t.Context(), SecretKeyForWorkspace("new"))
	require.NoError(t, err)
	require.Equal(t, "central-token", value)
	result, err := f.svc.TestConnectionForWorkspace(t.Context(), "new", &SetConfigRequest{AuthMethod: AuthMethodAPIKey})
	require.NoError(t, err)
	require.False(t, result.OK)
	require.Zero(t, f.factoryHit.Load())

	result, err = f.svc.TestConnectionForWorkspace(t.Context(), "new", &SetConfigRequest{AuthMethod: AuthMethodAPIKey, Secret: "own-token"})
	require.NoError(t, err)
	require.True(t, result.OK)
	require.EqualValues(t, 1, f.factoryHit.Load())

}
