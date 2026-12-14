package secrets

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
)

// sharedAuthorityForRoles resolves decisions from a fixed user-to-role map.
func sharedAuthorityForRoles(roles map[string]authz.WorkspaceRole) SharedSecretAuthority {
	return func(ctx context.Context, _ string, userID string) (authz.Decision, error) {
		if userID == "" {
			if identity, ok := authn.IdentityFromContext(ctx); ok {
				userID = identity.UserID
			}
		}
		role, ok := roles[userID]
		if !ok {
			return authz.Denied(), nil
		}
		return authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}, nil
	}
}

func sharedTestContext(userID string) context.Context {
	if userID == "" {
		return context.Background()
	}
	return authn.WithIdentity(context.Background(), authn.Identity{UserID: userID})
}

func newSharedTestService(t *testing.T, roles map[string]authz.WorkspaceRole) (*Service, *sqliteStore) {
	t.Helper()
	store := newTestSQLiteStore(t)
	svc := NewService(NewUserVisibleStore(store), nil)
	svc.SetAuthEnabled(func() bool { return true })
	svc.SetSharedSecretAuthority(sharedAuthorityForRoles(roles))
	return svc, store
}

func createSharedSecret(t *testing.T, svc *Service, ctx context.Context, workspaceID, name, value string, policy SharedSecretUsePolicy) *SecretListItem {
	t.Helper()
	item, err := svc.Create(ctx, &CreateSecretRequest{
		Name: name, Value: value, Scope: ScopeWorkspace, WorkspaceID: workspaceID,
		OwnerKind: OwnerKindWorkspace, UsePolicy: policy,
	})
	if err != nil {
		t.Fatalf("create shared secret: %v", err)
	}
	return item
}

func TestSharedSecretCreateRequiresManager(t *testing.T) {
	roles := map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "collab": authz.WorkspaceRoleCollaborator, "viewer": authz.WorkspaceRoleViewer,
	}
	svc, _ := newSharedTestService(t, roles)

	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "team-value", "")
	if item.OwnerKind != OwnerKindWorkspace || item.UsePolicy != UsePolicyOwner || !item.CanManage {
		t.Fatalf("created shared secret = %+v", item)
	}
	for _, userID := range []string{"collab", "viewer"} {
		_, err := svc.Create(sharedTestContext(userID), &CreateSecretRequest{
			Name: "DENIED", Value: "value", Scope: ScopeWorkspace, WorkspaceID: "ws-1",
			OwnerKind: OwnerKindWorkspace,
		})
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("create as %s = %v, want ErrForbidden", userID, err)
		}
	}
}

func TestSharedSecretDefaultsToOwnerPolicy(t *testing.T) {
	svc, store := newSharedTestService(t, map[string]authz.WorkspaceRole{"owner": authz.WorkspaceRoleOwner})
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", "")
	stored, err := store.GetShared(context.Background(), item.ID, "ws-1")
	if err != nil {
		t.Fatalf("get shared: %v", err)
	}
	if stored.UsePolicy != UsePolicyOwner {
		t.Fatalf("policy = %q, want owner", stored.UsePolicy)
	}
}

func TestSharedSecretMutationsRequireManager(t *testing.T) {
	roles := map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "collab": authz.WorkspaceRoleCollaborator,
	}
	svc, _ := newSharedTestService(t, roles)
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", "")

	policy := UsePolicyCollaborators
	updated, err := svc.UpdateWorkspaceSecret(sharedTestContext("owner"), item.ID, "ws-1", &UpdateSecretRequest{UsePolicy: &policy})
	if err != nil {
		t.Fatalf("manager update: %v", err)
	}
	if updated.UsePolicy != UsePolicyCollaborators {
		t.Fatalf("policy = %q", updated.UsePolicy)
	}
	if _, err := svc.UpdateWorkspaceSecret(sharedTestContext("collab"), item.ID, "ws-1", &UpdateSecretRequest{Name: stringPtr("hijacked")}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("collaborator update = %v, want ErrForbidden", err)
	}
	if _, err := svc.RevealWorkspaceSecret(sharedTestContext("collab"), item.ID, "ws-1"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("collaborator reveal = %v, want ErrForbidden", err)
	}
	if err := svc.DeleteWorkspaceSecret(sharedTestContext("collab"), item.ID, "ws-1", true); !errors.Is(err, ErrForbidden) {
		t.Fatalf("collaborator delete = %v, want ErrForbidden", err)
	}
	value, err := svc.RevealWorkspaceSecret(sharedTestContext("owner"), item.ID, "ws-1")
	if err != nil || value != "value" {
		t.Fatalf("manager reveal = %q, %v", value, err)
	}
	if err := svc.DeleteWorkspaceSecret(sharedTestContext("owner"), item.ID, "ws-1", true); err != nil {
		t.Fatalf("manager delete: %v", err)
	}
}

func TestSharedSecretRejectedWhenAuthDisabled(t *testing.T) {
	store := newTestSQLiteStore(t)
	svc := NewService(NewUserVisibleStore(store), nil)
	svc.SetAuthEnabled(func() bool { return false })
	_, err := svc.Create(context.Background(), &CreateSecretRequest{
		Name: "TEAM_KEY", Value: "value", Scope: ScopeWorkspace, WorkspaceID: "ws-1",
		OwnerKind: OwnerKindWorkspace,
	})
	if err == nil {
		t.Fatal("shared create succeeded with authentication disabled")
	}
}

func TestSharedSecretListedForWorkspaceReaders(t *testing.T) {
	roles := map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "collab": authz.WorkspaceRoleCollaborator, "viewer": authz.WorkspaceRoleViewer,
	}
	svc, _ := newSharedTestService(t, roles)
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", UsePolicyCollaborators)

	for _, userID := range []string{"collab", "viewer"} {
		items, err := svc.ListScoped(sharedTestContext(userID), SecretListOptions{Scope: ScopeWorkspace, WorkspaceID: "ws-1"})
		if err != nil {
			t.Fatalf("list as %s: %v", userID, err)
		}
		if len(items) != 1 || items[0].ID != item.ID || items[0].CanManage {
			t.Fatalf("list as %s = %+v", userID, items)
		}
	}
	items, err := svc.ListScoped(sharedTestContext("owner"), SecretListOptions{Scope: ScopeWorkspace, WorkspaceID: "ws-1"})
	if err != nil || len(items) != 1 || !items[0].CanManage {
		t.Fatalf("manager list = %+v, %v", items, err)
	}
}

func TestCollaboratorListsOwnPersonalSecretAndSharedSecret(t *testing.T) {
	roles := map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "collab": authz.WorkspaceRoleCollaborator,
	}
	svc, _ := newSharedTestService(t, roles)
	svc.SetWorkspaceAuthorizer(func(context.Context, string) error { return nil })
	personal, err := svc.Create(sharedTestContext("collab"), &CreateSecretRequest{
		Name: "COLLAB_PERSONAL", Value: "personal-value", Scope: ScopeWorkspace, WorkspaceID: "ws-1",
	})
	if err != nil {
		t.Fatalf("create personal: %v", err)
	}
	shared := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "team-value", "")

	items, err := svc.ListScoped(sharedTestContext("collab"), SecretListOptions{Scope: ScopeWorkspace, WorkspaceID: "ws-1"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	byID := make(map[string]*SecretListItem, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	if got := byID[personal.ID]; got == nil || !got.CanManage {
		t.Fatalf("personal row = %+v, want can_manage=true", got)
	}
	if got := byID[shared.ID]; got == nil || got.CanManage {
		t.Fatalf("shared row = %+v, want can_manage=false", got)
	}
}

func TestSharedSecretCopyMoveRejected(t *testing.T) {
	svc, _ := newSharedTestService(t, map[string]authz.WorkspaceRole{"owner": authz.WorkspaceRoleOwner})
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", "")
	for _, copyFn := range []func(context.Context, string, string, *CopySecretRequest) (*SecretListItem, error){
		svc.Copy, svc.Move,
	} {
		_, err := copyFn(sharedTestContext("owner"), item.ID, "ws-1", &CopySecretRequest{
			Scope: ScopeWorkspace, WorkspaceID: "ws-2",
		})
		if !errors.Is(err, ErrSharedSecretNotTransferable) {
			t.Fatalf("transfer = %v, want ErrSharedSecretNotTransferable", err)
		}
	}
}
