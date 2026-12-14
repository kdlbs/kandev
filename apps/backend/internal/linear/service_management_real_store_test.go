package linear

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/secretadapter"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/workspacescope"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/stretchr/testify/require"
)

func TestTeamConnectionUsesRealEncryptedStoreAcrossMaintainers(t *testing.T) {
	store := newTestStore(t)
	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	raw, cleanup, err := secrets.Provide(store.db, store.ro, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	adapter := secretadapter.New(raw)
	probed := make(chan struct{}, 4)
	svc := NewService(store, adapter, func(_ *LinearConfig, token string) Client {
		return &fakeClient{testAuthFn: func() (*TestConnectionResult, error) {
			return &TestConnectionResult{OK: token == "alice-token" || token == "bob-token"}, nil
		}}
	}, logger.Default())
	svc.SetProbeHook(func() { probed <- struct{}{} })
	svc.SetWorkspaceDecisionAuthorizer(func(ctx context.Context, _ string) (authz.Decision, error) {
		identity, _ := authn.IdentityFromContext(ctx)
		role := authz.WorkspaceRoleMaintainer
		if identity.UserID == "owner" {
			role = authz.WorkspaceRoleOwner
		}
		return authz.Decision{Scopes: authz.WorkspaceScopes(role)}, nil
	})
	alice := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	bob := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob"})
	created, err := svc.SetConfigForWorkspace(alice, "team", &SetConfigRequest{AuthMethod: AuthMethodAPIKey, Secret: "alice-token"})
	require.NoError(t, err)
	require.True(t, created.TeamManaged)
	<-probed
	result, err := svc.TestConnectionForWorkspace(bob, "team", &SetConfigRequest{AuthMethod: AuthMethodAPIKey})
	require.NoError(t, err)
	require.True(t, result.OK)
	_, err = svc.SetConfigForWorkspace(bob, "team", &SetConfigRequest{AuthMethod: AuthMethodAPIKey, Secret: "bob-token"})
	require.NoError(t, err)
	<-probed
	value, err := adapter.Reveal(alice, SecretKeyForWorkspace("team"))
	require.NoError(t, err)
	require.Equal(t, "bob-token", value)
	owner := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner"})
	_, err = svc.SetConfigForWorkspace(owner, "protected", &SetConfigRequest{AuthMethod: AuthMethodAPIKey, Secret: "central-token"})
	require.NoError(t, err)
	<-probed
	_, err = svc.SetConfigForWorkspace(bob, "protected", &SetConfigRequest{AuthMethod: AuthMethodAPIKey, Secret: "replacement"})
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.NoError(t, svc.DeleteConfigForWorkspace(bob, "team"))
	exists, err := adapter.Exists(alice, SecretKeyForWorkspace("team"))
	require.NoError(t, err)
	require.False(t, exists)
}
