package secrets

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/testutil"
)

func TestSharedSecretTeamManagementAcrossMaintainers(t *testing.T) {
	svc, store := newSharedTestService(t, map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "first": authz.WorkspaceRoleMaintainer,
		"second": authz.WorkspaceRoleMaintainer, "collaborator": authz.WorkspaceRoleCollaborator,
	})
	svc.SetWorkspaceAuthorizer(func(context.Context, string) error { return ErrForbidden })
	owner, first, second := sharedTestContext("owner"), sharedTestContext("first"), sharedTestContext("second")
	protected := createSharedSecret(t, svc, owner, "ws", "protected", "central-value", UsePolicyOwner)
	team := createSharedSecret(t, svc, first, "ws", "team", "team-value", UsePolicyCollaborators)
	if protected.TeamManaged || !team.TeamManaged || !team.CanManage {
		t.Fatalf("authority flags protected=%+v team=%+v", protected, team)
	}
	req := &CreateSecretRequest{Name: "owner-team", Value: "value", Scope: ScopeWorkspace, OwnerKind: OwnerKindWorkspace, WorkspaceID: "ws", TeamManaged: true}
	ownerTeam, err := svc.Create(owner, req)
	if err != nil || !ownerTeam.TeamManaged {
		t.Fatalf("owner team create=%+v, %v", ownerTeam, err)
	}
	for _, ctx := range []context.Context{first, second} {
		for _, id := range []string{team.ID, ownerTeam.ID} {
			if _, err := svc.UpdateWorkspaceSecret(ctx, id, "ws", &UpdateSecretRequest{Name: stringPtr("edited")}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := svc.UpdateWorkspaceSecret(ctx, protected.ID, "ws", &UpdateSecretRequest{Value: stringPtr("attack")}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("protected update=%v", err)
		}
		if _, err := svc.RevealWorkspaceSecret(ctx, protected.ID, "ws"); !errors.Is(err, ErrForbidden) {
			t.Fatalf("protected reveal=%v", err)
		}
		if err := svc.DeleteWorkspaceSecret(ctx, protected.ID, "ws", true); !errors.Is(err, ErrForbidden) {
			t.Fatalf("protected delete=%v", err)
		}
	}
	stored, err := store.GetShared(context.Background(), team.ID, "ws")
	if err != nil || !stored.TeamManaged {
		t.Fatalf("team flag after omitted update=%+v,%v", stored, err)
	}
	if usable, err := svc.SharedSecretUsable(second, stored, ""); err != nil || !usable {
		t.Fatalf("maintainer runtime=%v,%v", usable, err)
	}
	central, err := store.GetShared(context.Background(), protected.ID, "ws")
	if err != nil {
		t.Fatal(err)
	}
	if usable, err := svc.SharedSecretUsable(second, central, ""); err != nil || usable {
		t.Fatalf("owner-only runtime=%v,%v", usable, err)
	}
	items, err := svc.ListScoped(second, SecretListOptions{Scope: ScopeWorkspace, WorkspaceID: "ws"})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.CanManage != item.TeamManaged {
			t.Fatalf("row management=%+v", item)
		}
	}
	if _, err := svc.UpdateWorkspaceSecret(sharedTestContext("collaborator"), team.ID, "ws", &UpdateSecretRequest{Name: stringPtr("attack")}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("collaborator update=%v", err)
	}
	if err := svc.DeleteWorkspaceSecret(second, team.ID, "ws", true); err != nil {
		t.Fatal(err)
	}
	value, err := store.RevealShared(context.Background(), protected.ID, "ws")
	if err != nil || value != "central-value" {
		t.Fatalf("protected value changed=%q,%v", value, err)
	}
}

func TestSharedSecretTeamManagementSchemaReplay(t *testing.T) {
	verifySharedTeamMigration(t, newTestSQLiteStore(t))
}

func TestPostgresSharedSecretTeamManagementSchemaReplay(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	crypto, err := NewMasterKeyProvider(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store, cleanup, err := Provide(database, database, crypto)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cleanup() })
	verifySharedTeamMigration(t, store)
}

func verifySharedTeamMigration(t *testing.T, store *sqliteStore) {
	t.Helper()
	ctx := context.Background()
	legacy := &SecretWithValue{Secret: Secret{Name: "legacy", Scope: ScopeWorkspace, WorkspaceID: "ws"}, Value: "old-value"}
	if err := store.CreateShared(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("ALTER TABLE secrets DROP COLUMN team_managed"); err != nil {
		t.Fatal(err)
	}
	if err := store.initSchema(); err != nil {
		t.Fatal(err)
	}
	protected, err := store.GetShared(ctx, legacy.ID, "ws")
	if err != nil || protected.TeamManaged {
		t.Fatalf("legacy protection=%+v,%v", protected, err)
	}
	team := &SecretWithValue{Secret: Secret{Name: "team", Scope: ScopeWorkspace, WorkspaceID: "ws", TeamManaged: true}, Value: "team-value"}
	if err := store.CreateShared(ctx, team); err != nil {
		t.Fatal(err)
	}
	persisted, err := store.GetShared(ctx, team.ID, "ws")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.initSchema(); err != nil {
		t.Fatal(err)
	}
	snapshot, value, revision, err := store.RevealSharedSnapshot(ctx, team.ID, "ws")
	if err != nil || !snapshot.TeamManaged || value != "team-value" || revision == "" || !snapshot.CreatedAt.Equal(persisted.CreatedAt) {
		t.Fatalf("replay snapshot=%+v,%q,%q,%v", snapshot, value, revision, err)
	}
	items, err := store.ListShared(ctx, "ws")
	if err != nil || len(items) != 2 {
		t.Fatalf("replay list=%+v,%v", items, err)
	}
}

func TestOrgSecretMaintainerUseRetainsAdminManagement(t *testing.T) {
	svc, _ := orgTestService(t)
	svc.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		role := authz.WorkspaceRoleMaintainer
		return authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}, nil
	})
	admin := orgContext(authn.RoleAdmin, "tenant")
	member := orgContext(authn.RoleMember, "tenant")
	for _, policy := range []OrgSecretAccessPolicy{AccessPolicySelectedWorkspaces, AccessPolicyAdminsOnly} {
		req := &CreateSecretRequest{Name: "central", Value: "synthetic", OwnerKind: OwnerKindOrg, AccessPolicy: policy}
		if policy == AccessPolicySelectedWorkspaces {
			req.AllowedWorkspaceIDs = []string{"ws"}
		}
		item, err := svc.Create(admin, req)
		if err != nil {
			t.Fatal(err)
		}
		secret, err := svc.GetOrgSecret(admin, item.ID)
		if err != nil {
			t.Fatal(err)
		}
		usable, err := svc.OrgSecretUsable(member, secret, "ws", "")
		if err != nil || usable != (policy == AccessPolicySelectedWorkspaces) {
			t.Fatalf("policy %s maintainer use=%v,%v", policy, usable, err)
		}
		if _, err := svc.UpdateOrgSecret(member, item.ID, &UpdateSecretRequest{Name: stringPtr("attack")}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("org update=%v", err)
		}
		if err := svc.DeleteOrgSecret(member, item.ID, true); !errors.Is(err, ErrForbidden) {
			t.Fatalf("org delete=%v", err)
		}
	}
}
