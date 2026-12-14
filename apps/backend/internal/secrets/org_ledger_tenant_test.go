package secrets

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/org"
)

// @covers AC-WORKSPACES-ORG-SECRETS-006.4
func TestOrgSecretTenantCleanupAfterForceDeletedSource(t *testing.T) {
	runOrgEngines(t, func(t *testing.T) {
		svc, store := orgTestService(t)
		svc.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
			return authz.Decision{Role: authz.WorkspaceRoleOwner, Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleOwner)}, nil
		})
		tenant := authn.WithIdentity(t.Context(), authn.Identity{UserID: "current-admin", Role: authn.RoleAdmin, OrgID: "stale-tenant"})
		foreign := orgContext(authn.RoleAdmin, "foreign")
		current := map[string]authn.Identity{
			"current-admin": {UserID: "current-admin", Role: authn.RoleAdmin, OrgID: "tenant"},
			"admin":         {UserID: "admin", Role: authn.RoleAdmin, OrgID: "foreign"},
		}
		svc.SetOrgIdentityResolver(func(_ context.Context, userID string) (authn.Identity, bool) {
			identity, ok := current[userID]
			return identity, ok
		})
		first, err := svc.Create(tenant, &CreateSecretRequest{Name: "central", Value: "tenant-synthetic", OwnerKind: OwnerKindOrg})
		require.NoError(t, err)
		other, err := svc.Create(foreign, &CreateSecretRequest{Name: "foreign", Value: "foreign-synthetic", OwnerKind: OwnerKindOrg})
		require.NoError(t, err)
		_, err = svc.ResolveOrgValue(tenant, WorkspaceSecretUse{TaskID: "tenant-task"}, first.ID, "workspace")
		require.NoError(t, err)
		_, err = svc.ResolveOrgValue(foreign, WorkspaceSecretUse{TaskID: "foreign-task"}, other.ID, "foreign-workspace")
		require.NoError(t, err)
		shared, err := svc.Create(tenant, &CreateSecretRequest{Name: "shared", Value: "shared-synthetic", OwnerKind: OwnerKindWorkspace, Scope: ScopeWorkspace, WorkspaceID: "workspace"})
		require.NoError(t, err)
		_, err = svc.ResolveWorkspaceValue(tenant, WorkspaceSecretUse{TaskID: "shared-task"}, shared.ID, "workspace")
		require.NoError(t, err)
		ownUses, err := store.SharedSecretUsesForTask(tenant, "tenant-task")
		require.NoError(t, err)
		require.Len(t, ownUses, 1)
		if ownUses[0].OrgID != "tenant" {
			t.Errorf("runtime writer tenant = %q", ownUses[0].OrgID)
		}
		require.NoError(t, svc.Delete(tenant, first.ID, true))
		require.NoError(t, svc.Delete(foreign, other.ID, true))
		require.NoError(t, store.initSchema())
		require.NoError(t, store.DeleteOrgSecrets(tenant, "tenant"))
		removed, err := store.SharedSecretUsesForTask(tenant, "tenant-task")
		require.NoError(t, err)
		require.Empty(t, removed, "tenant deletion must clean history after its source value was force deleted")
		preserved, err := store.SharedSecretUsesForTask(foreign, "foreign-task")
		require.NoError(t, err)
		require.Len(t, preserved, 1)
		require.Equal(t, "foreign", preserved[0].OrgID)
		preserved, err = store.SharedSecretUsesForTask(tenant, "shared-task")
		require.NoError(t, err)
		require.Len(t, preserved, 1)
		require.Equal(t, OwnerKindWorkspace, preserved[0].OwnerKind)
	})
}

// @covers AC-WORKSPACES-ORG-SECRETS-006.2 AC-WORKSPACES-ORG-SECRETS-006.4
func TestOrgSecretDefaultOrgHistoryTransition(t *testing.T) {
	runOrgEngines(t, func(t *testing.T) {
		svc, store := orgTestService(t)
		off := orgContext(authn.RoleAdmin, "")
		var implicitIDs []string
		for _, taskID := range []string{"surviving-source", "removed-source"} {
			item, err := svc.Create(off, &CreateSecretRequest{Name: taskID, Value: "synthetic-value", OwnerKind: OwnerKindOrg})
			require.NoError(t, err)
			_, err = svc.ResolveOrgValue(off, WorkspaceSecretUse{TaskID: taskID}, item.ID, "workspace")
			require.NoError(t, err)
			implicitIDs = append(implicitIDs, item.ID)
			if taskID == "removed-source" {
				require.NoError(t, svc.Delete(off, item.ID, true))
			}
		}
		foreign := orgContext(authn.RoleAdmin, "foreign")
		other, err := svc.Create(foreign, &CreateSecretRequest{Name: "foreign", Value: "foreign-value", OwnerKind: OwnerKindOrg})
		require.NoError(t, err)
		_, err = svc.ResolveOrgValue(foreign, WorkspaceSecretUse{TaskID: "foreign-task"}, other.ID, "workspace")
		require.NoError(t, err)
		require.NoError(t, svc.Delete(foreign, other.ID, true))
		old, err := store.SharedSecretUsesForTask(off, "removed-source")
		require.NoError(t, err)
		require.Len(t, old, 1)
		orgStore, err := org.NewStore(db.NewPool(store.db, store.ro))
		require.NoError(t, err)
		migration := org.NewService(orgStore, orgMigrationFixture{}, orgMigrationFixture{}, true, logger.Default())
		migration.SetSecretLifecycle(store)
		tenant, err := migration.EnsureDefaultOrg(t.Context(), "test")
		require.NoError(t, err)
		svc.SetOrganizationsEnabled(func() bool { return true })
		identity := orgContext(authn.RoleAdmin, tenant.ID)
		_, err = svc.Get(identity, implicitIDs[0])
		require.NoError(t, err)
		for range 2 {
			_, err = migration.EnsureDefaultOrg(t.Context(), "replay")
			require.NoError(t, err)
			require.NoError(t, store.initSchema())
		}
		svc.SetOrganizationsEnabled(func() bool { return false })
		for _, taskID := range []string{"surviving-source", "removed-source"} {
			assigned, e := store.SharedSecretUsesForTask(identity, taskID)
			require.NoError(t, e)
			require.Len(t, assigned, 1)
			require.Equal(t, tenant.ID, assigned[0].OrgID)
			if taskID == "removed-source" {
				require.Equal(t, old[0].ID, assigned[0].ID)
				require.True(t, old[0].UsedAt.Equal(assigned[0].UsedAt))
			}
		}
		preserved, err := store.SharedSecretUsesForTask(foreign, "foreign-task")
		require.NoError(t, err)
		require.Len(t, preserved, 1)
		require.Equal(t, "foreign", preserved[0].OrgID)
		require.NoError(t, store.DeleteOrgSecrets(identity, tenant.ID))
		for _, taskID := range []string{"surviving-source", "removed-source"} {
			remaining, e := store.SharedSecretUsesForTask(identity, taskID)
			require.NoError(t, e)
			require.Empty(t, remaining)
		}
		preserved, err = store.SharedSecretUsesForTask(foreign, "foreign-task")
		require.NoError(t, err)
		require.Len(t, preserved, 1)
	})
}

// @covers AC-WORKSPACES-ORG-SECRETS-006.2
func TestOrgSecretDefaultOrgAssignmentRollsBackOnLedgerFailure(t *testing.T) {
	runOrgEngines(t, func(t *testing.T) {
		svc, store := orgTestService(t)
		ctx := orgContext(authn.RoleAdmin, "")
		item, err := svc.Create(ctx, &CreateSecretRequest{Name: "before", Value: "synthetic", OwnerKind: OwnerKindOrg})
		require.NoError(t, err)
		_, err = svc.ResolveOrgValue(ctx, WorkspaceSecretUse{TaskID: "task"}, item.ID, "workspace")
		require.NoError(t, err)
		if dialect.IsPostgres(store.db.DriverName()) {
			_, err = store.db.Exec(`ALTER TABLE shared_secret_uses ADD CONSTRAINT reject_tenant_assignment CHECK (org_id='')`)
		} else {
			_, err = store.db.Exec(`CREATE TRIGGER reject_tenant_assignment BEFORE UPDATE OF org_id ON shared_secret_uses BEGIN SELECT RAISE(ABORT,'synthetic assignment failure'); END`)
		}
		require.NoError(t, err)
		_, err = store.AssignOrgSecretsWithoutOrg(ctx, "tenant")
		require.Error(t, err)
		unchanged, err := store.GetOrg(ctx, item.ID, "")
		require.NoError(t, err)
		require.Equal(t, "", unchanged.OrgID)
		uses, err := store.SharedSecretUsesForTask(ctx, "task")
		require.NoError(t, err)
		require.Len(t, uses, 1)
		require.Empty(t, uses[0].OrgID)
		if dialect.IsPostgres(store.db.DriverName()) {
			_, err = store.db.Exec(`ALTER TABLE shared_secret_uses DROP CONSTRAINT reject_tenant_assignment`)
		} else {
			_, err = store.db.Exec(`DROP TRIGGER reject_tenant_assignment`)
		}
		require.NoError(t, err)
		_, err = store.AssignOrgSecretsWithoutOrg(ctx, "tenant")
		require.NoError(t, err)
		assigned, err := store.GetOrg(ctx, item.ID, "tenant")
		require.NoError(t, err)
		require.True(t, unchanged.UpdatedAt.Equal(assigned.UpdatedAt))
		uses, err = store.SharedSecretUsesForTask(ctx, "task")
		require.NoError(t, err)
		require.Equal(t, "tenant", uses[0].OrgID)
	})
}
