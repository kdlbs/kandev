package secrets

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
)

func ensureHandleTestWorkspace(t *testing.T, store *sqliteStore, workspaceID string) {
	t.Helper()
	if _, err := store.db.Exec(`CREATE TABLE IF NOT EXISTS workspaces (id TEXT PRIMARY KEY)`); err != nil {
		t.Fatalf("create workspaces table: %v", err)
	}
	if _, err := store.db.Exec(`INSERT INTO workspaces (id) VALUES (?)`, workspaceID); err != nil {
		t.Fatalf("insert workspace: %v", err)
	}
}

func TestLLMProxyHandleCreateFailsAfterWorkspaceDeletion(t *testing.T) {
	store := newTestSQLiteStore(t)
	ensureHandleTestWorkspace(t, store, "ws-race")
	if _, err := store.db.Exec(`DELETE FROM workspaces WHERE id = ?`, "ws-race"); err != nil {
		t.Fatalf("delete workspace: %v", err)
	}
	err := store.CreateLLMProxyHandle(context.Background(), &LLMProxySecretHandle{
		WorkspaceID: "ws-race", Name: "key", RouteID: "/openai", AuthKind: string(llmproxy.AuthBearer),
	}, "upstream")
	require.True(t, errors.Is(err, ErrWorkspaceAccessDenied))
}

func TestLLMProxyHandleStoreRoundTripAndWorkspaceCleanup(t *testing.T) {
	store := newTestSQLiteStore(t)
	ensureHandleTestWorkspace(t, store, "ws-1")
	ctx := context.Background()
	handle := &LLMProxySecretHandle{
		WorkspaceID: "ws-1",
		Name:        "OpenAI admin key",
		RouteID:     "/openai",
		AuthKind:    string(llmproxy.AuthBearer),
		CreatedBy:   "admin-1",
	}
	require.NoError(t, store.CreateLLMProxyHandle(ctx, handle, "sk-admin"))
	require.NotEmpty(t, handle.ID)

	loaded, err := store.GetLLMProxyHandle(ctx, handle.ID)
	require.NoError(t, err)
	require.Equal(t, "ws-1", loaded.WorkspaceID)
	require.Equal(t, "/openai", loaded.RouteID)

	value, err := store.RevealLLMProxyHandle(ctx, handle.ID, "ws-1")
	require.NoError(t, err)
	require.Equal(t, "sk-admin", value)
	_, err = store.RevealLLMProxyHandle(ctx, handle.ID, "ws-2")
	require.True(t, errors.Is(err, ErrNotFound))

	handles, err := store.ListLLMProxyHandles(ctx, "ws-1")
	require.NoError(t, err)
	require.Len(t, handles, 1)

	require.NoError(t, store.DeleteWorkspaceSecrets(ctx, "ws-1"))
	_, err = store.GetLLMProxyHandle(ctx, handle.ID)
	require.True(t, errors.Is(err, ErrNotFound))
}

func TestLLMProxyHandleServiceRequiresMultiUserAuth(t *testing.T) {
	store := newTestSQLiteStore(t)
	service := NewService(store, nil)
	service.SetAuthEnabled(func() bool { return false })
	_, err := service.CreateLLMProxyHandle(context.Background(), "ws-1", &CreateLLMProxySecretHandleRequest{
		Name: "key", Value: "secret", RouteID: "/openai",
	})
	require.True(t, errors.Is(err, ErrLLMProxyHandlesRequireAuth))
}

func TestLLMProxyHandleMutationRequiresAdmin(t *testing.T) {
	store := newTestSQLiteStore(t)
	ensureHandleTestWorkspace(t, store, "ws-1")
	service := NewService(store, nil)
	service.SetAuthEnabled(func() bool { return true })
	service.SetLLMProxyHandleRouteValidator(func(context.Context, string, string) (string, error) {
		return string(llmproxy.AuthBearer), nil
	})
	service.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		return authz.Decision{
			Role:   authz.WorkspaceRoleOwner,
			Scopes: authz.NewSet(authz.ScopeWorkspaceRead, authz.ScopeSessionPrompt, authz.ScopeSecretManage),
		}, nil
	})
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "owner-1", Role: authn.RoleMember})
	_, err := service.CreateLLMProxyHandle(ctx, "ws-1", &CreateLLMProxySecretHandleRequest{
		Name: "key", Value: "upstream", RouteID: "/openai",
	})
	require.True(t, errors.Is(err, ErrForbidden))
}

func TestAuthorizeLLMProxySecretReferenceUsesLiveMembership(t *testing.T) {
	store := newTestSQLiteStore(t)
	service := NewService(store, nil)
	service.SetAuthEnabled(func() bool { return true })
	secret := &SecretWithValue{
		Secret: Secret{Name: "workspace key", Scope: ScopeWorkspace, WorkspaceID: "ws-1"},
		Value:  "upstream",
	}
	require.NoError(t, store.Create(context.Background(), secret))

	decision := authz.Decision{
		Role:   authz.WorkspaceRoleCollaborator,
		Scopes: authz.NewSet(authz.ScopeWorkspaceRead, authz.ScopeSessionPrompt),
	}
	service.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		return decision, nil
	})
	require.NoError(t, service.AuthorizeLLMProxySecretReference(
		context.Background(), secret.ID, "ws-1", "collaborator-1", false))

	decision = authz.Decision{Role: authz.WorkspaceRoleNone, Scopes: authz.NewSet()}
	err := service.AuthorizeLLMProxySecretReference(context.Background(), secret.ID, "ws-1", "collaborator-1", false)
	require.True(t, errors.Is(err, ErrLLMProxyCredentialAuthRequired))
}

func TestLLMProxyHandleServiceChecksLiveWorkspaceRole(t *testing.T) {
	store := newTestSQLiteStore(t)
	ensureHandleTestWorkspace(t, store, "ws-1")
	service := NewService(store, nil)
	service.SetAuthEnabled(func() bool { return true })
	service.SetLLMProxyHandleRouteValidator(func(_ context.Context, routeID, authKind string) (string, error) {
		require.Equal(t, "/openai", routeID)
		return string(llmproxy.AuthBearer), nil
	})
	decision := authz.Decision{
		Role: authz.WorkspaceRoleOwner,
		Scopes: authz.NewSet(authz.ScopeWorkspaceRead, authz.ScopeSessionPrompt,
			authz.ScopeSecretManage),
	}
	service.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		return decision, nil
	})
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "admin-1", Role: authn.RoleAdmin})
	handle, err := service.CreateLLMProxyHandle(ctx, "ws-1", &CreateLLMProxySecretHandleRequest{
		Name: "key", Value: "upstream", RouteID: "/openai",
	})
	require.NoError(t, err)
	require.Equal(t, "admin-1", handle.CreatedBy)

	value, err := service.RevealLLMProxyHandleForActor(ctx, handle.ID, "ws-1", "admin-1")
	require.NoError(t, err)
	require.Equal(t, "upstream", value)

	decision = authz.Decision{
		Role:   authz.WorkspaceRoleCollaborator,
		Scopes: authz.NewSet(authz.ScopeWorkspaceRead),
	}
	_, err = service.RevealLLMProxyHandleForActor(ctx, handle.ID, "ws-1", "admin-1")
	require.True(t, errors.Is(err, ErrLLMProxyCredentialAuthRequired))
}

func TestValidateLLMProxyHandleSelection(t *testing.T) {
	store := newTestSQLiteStore(t)
	ensureHandleTestWorkspace(t, store, "ws-1")
	service := NewService(store, nil)
	service.SetAuthEnabled(func() bool { return true })
	service.SetLLMProxyHandleRouteValidator(func(context.Context, string, string) (string, error) {
		return string(llmproxy.AuthBearer), nil
	})
	service.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		return authz.Decision{
			Role:   authz.WorkspaceRoleCollaborator,
			Scopes: authz.NewSet(authz.ScopeWorkspaceRead, authz.ScopeSessionPrompt, authz.ScopeSecretManage),
		}, nil
	})
	adminCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "admin-1", Role: authn.RoleAdmin})
	handle, err := service.CreateLLMProxyHandle(adminCtx, "ws-1", &CreateLLMProxySecretHandleRequest{
		Name: "key", Value: "upstream", RouteID: "/openai",
	})
	require.NoError(t, err)

	memberCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "member-1", Role: authn.RoleMember})
	require.NoError(t, service.ValidateLLMProxyHandleSelection(
		memberCtx, handle.ID, "ws-1", "/openai", string(llmproxy.AuthBearer)))
	require.Error(t, service.ValidateLLMProxyHandleSelection(
		memberCtx, handle.ID, "ws-1", "/anthropic", string(llmproxy.AuthBearer)))
	require.Error(t, service.ValidateLLMProxyHandleSelection(
		memberCtx, handle.ID, "ws-2", "/openai", string(llmproxy.AuthBearer)))

	service.SetAuthEnabled(func() bool { return false })
	require.True(t, errors.Is(service.ValidateLLMProxyHandleSelection(
		memberCtx, handle.ID, "ws-1", "/openai", string(llmproxy.AuthBearer)),
		ErrLLMProxyHandlesRequireAuth))
}

func TestAuthorizeLLMProxySecretReferenceSyntheticActor(t *testing.T) {
	store := newTestSQLiteStore(t)
	service := NewService(store, nil)
	secret := &SecretWithValue{
		Secret: Secret{Name: "workspace key", Scope: ScopeWorkspace, WorkspaceID: "ws-1"},
		Value:  "upstream",
	}
	require.NoError(t, store.Create(context.Background(), secret))
	service.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		return authz.Decision{
			Role:   authz.WorkspaceRoleOwner,
			Scopes: authz.NewSet(authz.ScopeWorkspaceRead, authz.ScopeSessionPrompt),
		}, nil
	})

	service.SetAuthEnabled(func() bool { return false })
	require.NoError(t, service.AuthorizeLLMProxySecretReference(
		context.Background(), secret.ID, "ws-1", "default-user", true))

	service.SetAuthEnabled(func() bool { return true })
	err := service.AuthorizeLLMProxySecretReference(
		context.Background(), secret.ID, "ws-1", "default-user", true)
	require.True(t, errors.Is(err, ErrLLMProxyCredentialAuthRequired))
}
