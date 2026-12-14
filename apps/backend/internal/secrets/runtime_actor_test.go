package secrets

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceRuntimeResolutionRequiresAuthenticatedActor(t *testing.T) {
	store := newTestSQLiteStore(t)
	owner := sharedTestContext("owner")
	secret := &SecretWithValue{Secret: Secret{Name: "PERSONAL_MCP", Scope: ScopeGlobal}, Value: "synthetic-personal-value"}
	require.NoError(t, store.Create(owner, secret))
	svc := NewService(store, nil)
	svc.SetAuthEnabled(func() bool { return true })
	for _, ctx := range []context.Context{context.Background(), authn.WithIdentity(context.Background(), authn.Identity{Synthetic: true})} {
		value, err := svc.ResolveWorkspaceValue(ctx, WorkspaceSecretUse{TaskID: "task-1", EnvKey: "mcp.portal.Authorization", ActorUserID: "owner"}, secret.ID, "ws-1")
		require.Error(t, err, "an explicit actor ID must not authorize unscoped personal reads")
		require.Empty(t, value)
	}
	value, err := svc.ResolveWorkspaceValue(owner, WorkspaceSecretUse{TaskID: "task-1"}, secret.ID, "ws-1")
	require.NoError(t, err)
	require.Equal(t, "synthetic-personal-value", value)
	svc.SetAuthEnabled(func() bool { return false })
	value, err = svc.ResolveWorkspaceValue(context.Background(), WorkspaceSecretUse{}, secret.ID, "ws-1")
	require.NoError(t, err)
	require.Equal(t, "synthetic-personal-value", value, "auth-disabled compatibility")
}
