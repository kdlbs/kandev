package secrets

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

// @covers AC-WORKSPACES-ORG-SECRETS-001.3 AC-WORKSPACES-ORG-SECRETS-001.4
func TestOrgSecretPostgresRevalidatesSubmittedWorkspaceAfterDeletion(t *testing.T) {
	conn := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	conn.SetMaxOpenConns(4)
	conn.SetMaxIdleConns(4)
	crypto, err := NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	store, _, err := Provide(conn, conn, crypto)
	require.NoError(t, err)
	repo, err := tasksqlite.NewWithDB(conn, conn, nil)
	require.NoError(t, err)
	ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "admin", Role: authn.RoleAdmin, OrgID: "tenant"})
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "new-target", Name: "Reachable before deletion", OwnerID: "admin", OrgID: "tenant"}))
	svc := NewService(NewUserVisibleStore(store), nil)
	svc.SetAuthEnabled(func() bool { return true })
	prevalidated := make(chan struct{})
	var once sync.Once
	svc.SetSharedSecretAuthority(func(ctx context.Context, wid, uid string) (authz.Decision, error) {
		_, lookup := repo.GetWorkspace(ctx, wid)
		if lookup != nil {
			return authz.Denied(), nil
		}
		once.Do(func() { close(prevalidated) })
		return authz.Decision{Role: authz.WorkspaceRoleOwner, Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleOwner)}, nil
	})
	item, err := svc.Create(ctx, &CreateSecretRequest{Name: "central", Value: "before", OwnerKind: OwnerKindOrg, AccessPolicy: AccessPolicySelectedWorkspaces})
	require.NoError(t, err)
	before, err := store.GetOrg(ctx, item.ID, "tenant")
	require.NoError(t, err)
	deletion, err := conn.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = deletion.Rollback() }()
	_, err = deletion.ExecContext(ctx, conn.Rebind(`SELECT pg_advisory_xact_lock(?)`), WorkspaceLockKey("new-target"))
	require.NoError(t, err)
	finished := make(chan error, 1)
	exited := make(chan struct{})
	selected := []string{"new-target"}
	rotated := "after"
	go func() {
		defer close(exited)
		_, e := svc.UpdateOrgSecret(ctx, item.ID, &UpdateSecretRequest{Value: &rotated, AllowedWorkspaceIDs: &selected})
		finished <- e
	}()
	t.Cleanup(func() { _ = deletion.Rollback(); <-exited })
	<-prevalidated
	require.Eventually(t, func() bool {
		var waiting int
		e := conn.Get(&waiting, conn.Rebind(`SELECT COUNT(*) FROM pg_locks WHERE locktype='advisory' AND NOT granted AND objid=((?::bigint & 4294967295)::oid) AND classid=(((?::bigint >> 32) & 4294967295)::oid)`), WorkspaceLockKey("new-target"), WorkspaceLockKey("new-target"))
		require.NoError(t, e)
		return waiting > 0
	}, 5*time.Second, 10*time.Millisecond)
	_, err = deletion.ExecContext(ctx, conn.Rebind(`DELETE FROM workspaces WHERE id=?`), "new-target")
	require.NoError(t, err)
	require.NoError(t, store.DeleteWorkspaceSecretsTx(ctx, deletion, "new-target"))
	require.NoError(t, deletion.Commit())
	require.ErrorIs(t, <-finished, ErrWorkspaceAccessDenied)
	after, err := store.GetOrg(ctx, item.ID, "tenant")
	require.NoError(t, err)
	require.Equal(t, before, after)
	value, err := store.RevealOrg(ctx, item.ID, "tenant")
	require.NoError(t, err)
	require.Equal(t, "before", value)
}
