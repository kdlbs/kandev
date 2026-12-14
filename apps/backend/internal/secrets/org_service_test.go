package secrets

import (
	"context"
	"errors"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/org"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
)

// @covers AC-WORKSPACES-ORG-SECRETS-001.1 AC-WORKSPACES-ORG-SECRETS-006.2
func testOrgSecretCreationAndReplay(t *testing.T) {
	store := newOrgTestStore(t)
	svc := NewService(NewUserVisibleStore(store), nil)
	svc.SetAuthEnabled(func() bool { return true })
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "admin", Role: authn.RoleAdmin})
	item, err := svc.Create(ctx, &CreateSecretRequest{Name: "CENTRAL_KEY", Value: "synthetic-value", OwnerKind: SecretOwnerKind("org")})
	if err != nil {
		t.Fatalf("create org secret: %v", err)
	}
	if !strings.HasPrefix(item.ID, "org-secret:") {
		t.Fatalf("org id lacks ownership classification: %q", item.ID)
	}
	if item.OwnerKind != SecretOwnerKind("org") {
		t.Fatalf("owner = %q", item.OwnerKind)
	}
	metadata, err := store.GetOrg(ctx, item.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if metadata.AccessPolicy != AccessPolicyAdminsOnly || metadata.OrgID != "" {
		t.Fatalf("writer defaults not preserved: %+v", metadata)
	}
	if !metadata.CreatedAt.Equal(item.CreatedAt) || !metadata.UpdatedAt.Equal(item.UpdatedAt) {
		t.Fatalf("create timestamps = (%s, %s), want stored (%s, %s)", item.CreatedAt, item.UpdatedAt, metadata.CreatedAt, metadata.UpdatedAt)
	}
	if _, err := svc.Get(ctx, item.ID); err != nil {
		t.Fatalf("management metadata: %v", err)
	}
	if err := store.initSchema(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, item.ID); err == nil {
		t.Fatal("personal metadata exposed org secret")
	}
	if _, err := store.Reveal(ctx, item.ID); err == nil {
		t.Fatal("personal reveal exposed org secret")
	}
}

func orgContext(role authn.Role, tenant string) context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{UserID: string(role), Role: role, OrgID: tenant})
}
func orgTestService(t *testing.T) (*Service, *sqliteStore) {
	store := newOrgTestStore(t)
	svc := NewService(NewUserVisibleStore(store), nil)
	svc.SetAuthEnabled(func() bool { return true })
	svc.SetSharedSecretAuthority(func(_ context.Context, wid, uid string) (authz.Decision, error) {
		role := authz.WorkspaceRoleCollaborator
		if wid == "hidden" {
			role = authz.WorkspaceRoleNone
		}
		if uid == "viewer" {
			role = authz.WorkspaceRoleViewer
		}
		return authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}, nil
	})
	return svc, store
}

// @covers AC-WORKSPACES-ORG-SECRETS-001.2 AC-WORKSPACES-ORG-SECRETS-006.1
func testOrgSecretPolicyMatrix(t *testing.T) {
	svc, store := orgTestService(t)
	admin := orgContext(authn.RoleAdmin, "tenant")
	for _, policy := range []OrgSecretAccessPolicy{AccessPolicyAdminsOnly, AccessPolicyOrg, AccessPolicySelectedWorkspaces} {
		req := &CreateSecretRequest{Name: "central", Value: "synthetic", OwnerKind: OwnerKindOrg, AccessPolicy: policy}
		if policy == AccessPolicySelectedWorkspaces {
			req.AllowedWorkspaceIDs = []string{"allowed"}
		}
		item, err := svc.Create(admin, req)
		if err != nil {
			t.Fatal(err)
		}
		for _, role := range []authn.Role{authn.RoleAdmin, authn.RoleMember, authn.RoleGuest} {
			for _, wid := range []string{"", "allowed", "other", "hidden"} {
				want := policy == AccessPolicyAdminsOnly && role == authn.RoleAdmin || policy == AccessPolicyOrg && role != authn.RoleGuest || policy == AccessPolicySelectedWorkspaces && wid == "allowed"
				if wid == "hidden" {
					want = false
				}
				value, resolveErr := svc.ResolveOrgValue(orgContext(role, "tenant"), WorkspaceSecretUse{ValidateOnly: true, TaskID: "task"}, item.ID, wid)
				if value != "" {
					t.Error("validation returned an executable value")
				}
				if (resolveErr == nil) != want {
					t.Errorf("policy=%s role=%s workspace=%s err=%v want=%t", policy, role, wid, resolveErr, want)
				}
			}
		}
		for _, ctx := range []context.Context{context.Background(), orgContext(authn.RoleAdmin, "foreign"), authn.WithIdentity(context.Background(), authn.Identity{UserID: "admin", Role: authn.RoleAdmin, Instance: true}), authn.WithIdentity(context.Background(), authn.Identity{UserID: "admin", Role: authn.RoleAdmin, Synthetic: true})} {
			if _, err := svc.ResolveOrgValue(ctx, WorkspaceSecretUse{ValidateOnly: true}, item.ID, "allowed"); err == nil {
				t.Error("untrusted actor accepted")
			}
		}
		uses, err := store.SharedSecretUsesForTask(context.Background(), "task")
		if err != nil || len(uses) != 0 {
			t.Fatalf("validation wrote uses: %v %v", uses, err)
		}
	}
}

// @covers AC-WORKSPACES-ORG-SECRETS-001.3 AC-WORKSPACES-ORG-SECRETS-001.4
func testOrgSecretAtomicEligibilityUpdate(t *testing.T) {
	svc, store := orgTestService(t)
	ctx := orgContext(authn.RoleAdmin, "tenant")
	item, err := svc.Create(ctx, &CreateSecretRequest{Name: "central", Value: "before", OwnerKind: OwnerKindOrg, AccessPolicy: AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"allowed"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.db.Exec(store.db.Rebind(`INSERT INTO org_secret_workspaces(secret_id,workspace_id) VALUES (?, 'hidden')`), item.ID); err != nil {
		t.Fatal(err)
	}
	before, err := store.GetOrg(ctx, item.ID, "tenant")
	if err != nil {
		t.Fatal(err)
	}
	invalid := []string{"hidden"}
	value := "after"
	if _, err = svc.Update(ctx, item.ID, &UpdateSecretRequest{Value: &value, AllowedWorkspaceIDs: &invalid}); err == nil {
		t.Fatal("inaccessible addition accepted")
	}
	after, err := store.GetOrg(ctx, item.ID, "tenant")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("rejection mutated metadata: before=%+v after=%+v", before, after)
	}
	got, err := store.RevealOrg(ctx, item.ID, "tenant")
	if err != nil || got != "before" {
		t.Fatalf("rejection mutated value: %q %v", got, err)
	}
	selected := []string{"other"}
	if _, err = svc.Update(ctx, item.ID, &UpdateSecretRequest{Value: &value, AllowedWorkspaceIDs: &selected}); err != nil {
		t.Fatal(err)
	}
	after, err = store.GetOrg(ctx, item.ID, "tenant")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after.AllowedWorkspaceIDs, []string{"hidden", "other"}) {
		t.Fatalf("hidden entry lost: %v", after.AllowedWorkspaceIDs)
	}
	exposed, err := svc.Get(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(exposed.AllowedWorkspaceIDs, []string{"other"}) {
		t.Fatalf("hidden entry exposed: %v", exposed.AllowedWorkspaceIDs)
	}
	if _, err = svc.ResolveOrgValue(ctx, WorkspaceSecretUse{TaskID: "task", EnvKey: "TOKEN"}, item.ID, "other"); err != nil {
		t.Fatal(err)
	}
	if err = svc.Delete(ctx, item.ID, true); err != nil {
		t.Fatal(err)
	}
	uses, err := store.SharedSecretUsesForTask(ctx, "task")
	if err != nil || len(uses) != 1 || uses[0].OwnerKind != OwnerKindOrg {
		t.Fatalf("durable use = %+v, %v", uses, err)
	}
	if _, err = svc.ResolveOrgValue(ctx, WorkspaceSecretUse{}, item.ID, "other"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted reference = %v", err)
	}
}

type orgMigrationFixture struct{}

func (orgMigrationFixture) AssignWorkspacesWithoutOrg(context.Context, string) (int64, error) {
	return 0, nil
}
func (orgMigrationFixture) DropCrossOrgWorkspaceMembers(context.Context) (int64, error) {
	return 0, nil
}
func (orgMigrationFixture) DeleteOrgData(context.Context, string) error { return nil }
func (orgMigrationFixture) AssignUsersWithoutOrg(context.Context, string) (int64, error) {
	return 0, nil
}
func (orgMigrationFixture) SetOperator(context.Context, string, bool) error { return nil }
func (orgMigrationFixture) CountOperators(context.Context) (int, error)     { return 1, nil }
func (orgMigrationFixture) FirstAdminID(context.Context) (string, error)    { return "", nil }
func (orgMigrationFixture) DeleteUsersByOrg(context.Context, string) error  { return nil }

// @covers AC-WORKSPACES-ORG-SECRETS-006.2
func testOrgSecretDefaultOrgTransition(t *testing.T) {
	svc, store := orgTestService(t)
	off := orgContext(authn.RoleAdmin, "")
	item, err := svc.Create(off, &CreateSecretRequest{Name: "before", Value: "synthetic-value", OwnerKind: OwnerKindOrg})
	if err != nil {
		t.Fatal(err)
	}
	before, err := store.GetOrg(off, item.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := svc.Create(orgContext(authn.RoleAdmin, "foreign"), &CreateSecretRequest{Name: "foreign", Value: "other-value", OwnerKind: OwnerKindOrg})
	if err != nil {
		t.Fatal(err)
	}
	orgStore, err := org.NewStore(db.NewPool(store.db, store.ro))
	if err != nil {
		t.Fatal(err)
	}
	migration := org.NewService(orgStore, orgMigrationFixture{}, orgMigrationFixture{}, true, logger.Default())
	migration.SetSecretLifecycle(store)
	tenant, err := migration.EnsureDefaultOrg(context.Background(), "test")
	if err != nil {
		t.Fatal(err)
	}
	svc.SetOrganizationsEnabled(func() bool { return true })
	ctx := orgContext(authn.RoleAdmin, tenant.ID)
	got, err := svc.Get(ctx, item.ID)
	if err != nil {
		t.Fatalf("initialized tenant read: %v", err)
	}
	if got.OrgID != tenant.ID || !got.CreatedAt.Equal(before.CreatedAt) || !got.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("migration changed ownership/version: %+v", got)
	}
	if _, err = svc.Get(ctx, foreign.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign row leaked: %v", err)
	}
	if _, err = svc.ResolveOrgValue(off, WorkspaceSecretUse{}, item.ID, ""); err == nil {
		t.Fatal("orgless identity accepted while enabled")
	}
	if _, err = migration.EnsureDefaultOrg(context.Background(), "replay"); err != nil {
		t.Fatal(err)
	}
	if err = store.initSchema(); err != nil {
		t.Fatal(err)
	}
	svc.SetOrganizationsEnabled(func() bool { return false })
	if _, err = svc.Get(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Get(off, item.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("off wildcard exposed assigned row: %v", err)
	}
	value, err := svc.Reveal(ctx, item.ID)
	if err != nil || value != "synthetic-value" {
		t.Fatalf("value changed: %q %v", value, err)
	}
	preserved, err := store.GetOrg(ctx, foreign.ID, "foreign")
	if err != nil || preserved.OrgID != "foreign" {
		t.Fatalf("assigned tenant changed: %v %v", preserved, err)
	}
}

// @covers AC-WORKSPACES-ORG-SECRETS-001.4
func testOrgSecretRejectsInvalidFieldsAndUnreadableValidation(t *testing.T) {
	svc, store := orgTestService(t)
	ctx := orgContext(authn.RoleAdmin, "tenant")
	item, err := svc.Create(ctx, &CreateSecretRequest{Name: "central", Value: "synthetic", OwnerKind: OwnerKindOrg})
	if err != nil {
		t.Fatal(err)
	}
	selected := []string{"allowed"}
	if _, err = svc.Update(ctx, item.ID, &UpdateSecretRequest{AllowedWorkspaceIDs: &selected}); err == nil {
		t.Error("allowlist accepted under admins_only")
	}
	if _, err = store.db.Exec(store.db.Rebind(`UPDATE secrets SET encrypted_value=? WHERE id=?`), []byte("corrupt"), item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.ResolveOrgValue(ctx, WorkspaceSecretUse{ValidateOnly: true, TaskID: "task"}, item.ID, "allowed"); err == nil {
		t.Error("unreadable credential passed runtime validation")
	}
}

func TestOrgSecretCreationAndReplay(t *testing.T) { runOrgEngines(t, testOrgSecretCreationAndReplay) }

func TestOrgSecretPolicyMatrix(t *testing.T) { runOrgEngines(t, testOrgSecretPolicyMatrix) }

func TestOrgSecretAtomicEligibilityUpdate(t *testing.T) {
	runOrgEngines(t, testOrgSecretAtomicEligibilityUpdate)
}

func TestOrgSecretDefaultOrgTransition(t *testing.T) {
	runOrgEngines(t, testOrgSecretDefaultOrgTransition)
}

func TestOrgSecretRejectsInvalidFieldsAndUnreadableValidation(t *testing.T) {
	runOrgEngines(t, testOrgSecretRejectsInvalidFieldsAndUnreadableValidation)
}

func runOrgEngines(t *testing.T, run func(*testing.T)) {
	t.Helper()
	t.Run("sqlite", run)
	t.Run("postgres", func(t *testing.T) {
		if os.Getenv("KANDEV_TEST_POSTGRES_DSN") == "" {
			t.Skip("KANDEV_TEST_POSTGRES_DSN unavailable")
		}
		run(t)
	})
}
func newOrgTestStore(t *testing.T) *sqliteStore {
	t.Helper()
	if !strings.Contains(t.Name(), "/postgres") {
		return newTestSQLiteStore(t)
	}
	conn := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	crypto, err := NewMasterKeyProvider(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store, _, err := Provide(conn, conn, crypto)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestOrgSecretRejectsFieldsOnPersonalAndShared(t *testing.T) {
	svc, _ := orgTestService(t)
	svc.SetWorkspaceAuthorizer(func(context.Context, string) error { return nil })
	ctx := orgContext(authn.RoleAdmin, "tenant")
	p, err := svc.Create(ctx, &CreateSecretRequest{Name: "personal", Value: "synthetic", Scope: ScopeWorkspace, WorkspaceID: "allowed"})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	if _, err = svc.UpdateForWorkspace(ctx, p.ID, "allowed", &UpdateSecretRequest{AllowedWorkspaceIDs: &ids}); err == nil {
		t.Error("personal workspace accepted org field")
	}
	copied, err := svc.Copy(ctx, p.ID, "allowed", &CopySecretRequest{Scope: ScopeGlobal})
	if err != nil {
		t.Fatal(err)
	}
	if copied.OwnerKind != OwnerKindUser || copied.Scope != ScopeGlobal {
		t.Fatalf("unexpected personal copy: %+v", copied)
	}
}

// @covers AC-WORKSPACES-ORG-SECRETS-006.3
func TestOrgSecretManagementUsesCurrentAccount(t *testing.T) {
	svc, store := orgTestService(t)
	ctx := orgContext(authn.RoleAdmin, "tenant")
	item, err := svc.Create(ctx, &CreateSecretRequest{Name: "central", Value: "synthetic", OwnerKind: OwnerKindOrg})
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []func() error{
		func() error {
			_, e := svc.Copy(ctx, item.ID, "", &CopySecretRequest{Scope: ScopeWorkspace, WorkspaceID: "allowed"})
			return e
		},
		func() error {
			_, e := svc.Move(ctx, item.ID, "", &CopySecretRequest{Scope: ScopeWorkspace, WorkspaceID: "allowed"})
			return e
		},
	} {
		if err = method(); !errors.Is(err, ErrSecretValidation) {
			t.Errorf("org transfer = %v", err)
		}
	}
	svc.SetOrgIdentityResolver(func(context.Context, string) (authn.Identity, bool) {
		return authn.Identity{UserID: "admin", Role: authn.RoleMember, OrgID: "tenant"}, true
	})
	if _, err = svc.Reveal(ctx, item.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("stale admin management = %v", err)
	}
	if _, err = svc.ResolveOrgValue(ctx, WorkspaceSecretUse{}, item.ID, ""); !errors.Is(err, ErrOrgSecretNotPermitted) {
		t.Errorf("stale admin use = %v", err)
	}
	svc.SetOrgIdentityResolver(func(context.Context, string) (authn.Identity, bool) { return authn.Identity{}, false })
	if _, err = svc.ResolveOrgValue(ctx, WorkspaceSecretUse{}, item.ID, ""); !errors.Is(err, ErrOrgSecretNotPermitted) {
		t.Errorf("inactive actor = %v", err)
	}
	got, err := store.GetOrg(ctx, item.ID, "tenant")
	if err != nil || got.Name != "central" {
		t.Fatalf("denied mutation changed row: %v %v", got, err)
	}
}

// @covers AC-WORKSPACES-ORG-SECRETS-005.4 AC-WORKSPACES-ORG-SECRETS-006.4
func TestOrgSecretUsesAndWorkspaceCleanup(t *testing.T) {
	svc, store := orgTestService(t)
	ctx := orgContext(authn.RoleAdmin, "tenant")
	item, err := svc.Create(ctx, &CreateSecretRequest{Name: "central", Value: "synthetic", OwnerKind: OwnerKindOrg, AccessPolicy: AccessPolicyOrg})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.ResolveOrgValue(ctx, WorkspaceSecretUse{TaskID: "reachable-task", EnvKey: "TOKEN"}, item.ID, "allowed"); err != nil {
		t.Fatal(err)
	}
	if err = store.InsertSharedSecretUse(ctx, &SharedSecretUse{OrgID: "tenant", OwnerKind: OwnerKindOrg, SecretID: item.ID, WorkspaceID: "hidden", TaskID: "private-task", ActorUserID: "private-account", EnvKey: "PRIVATE_KEY"}); err != nil {
		t.Fatal(err)
	}
	uses, err := svc.ListOrgSecretUses(ctx, item.ID, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(uses) != 2 {
		t.Fatalf("uses=%v", uses)
	}
	for _, use := range uses {
		if use.WorkspaceID == "hidden" || use.TaskID == "private-task" || use.ActorUserID == "private-account" || use.EnvKey == "PRIVATE_KEY" {
			t.Fatalf("private use leaked: %+v", use)
		}
	}
	selected, err := svc.Create(ctx, &CreateSecretRequest{Name: "selected", Value: "synthetic-selected", OwnerKind: OwnerKindOrg, AccessPolicy: AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"allowed", "other"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.DeleteWorkspaceSecrets(ctx, "allowed"); err != nil {
		t.Fatal(err)
	}
	eligibility, err := store.GetOrg(ctx, selected.ID, "tenant")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(eligibility.AllowedWorkspaceIDs, []string{"other"}) {
		t.Fatalf("workspace eligibility cleanup = %v", eligibility.AllowedWorkspaceIDs)
	}
	value, err := svc.Reveal(ctx, item.ID)
	if err != nil || value != "synthetic" {
		t.Fatalf("workspace deletion removed central value: %q %v", value, err)
	}
	uses, err = svc.ListOrgSecretUses(ctx, item.ID, 50)
	if err != nil || len(uses) != 2 {
		t.Fatalf("workspace use cleanup = %v %v", uses, err)
	}
}

func TestOrgSecretPickerPreservesAuthDisabledPersonalAccess(t *testing.T) {
	store := newTestSQLiteStore(t)
	svc := NewService(NewUserVisibleStore(store), nil)
	personal, err := svc.Create(context.Background(), &CreateSecretRequest{Name: "personal", Value: "synthetic"})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := svc.ListScoped(context.Background(), SecretListOptions{Scope: ScopeGlobal, IncludeOrg: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != personal.ID {
		t.Fatalf("auth-disabled picker changed: %v", rows)
	}
}
