package secrets

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"github.com/stretchr/testify/require"
)

func orgAtomicPostgres(t *testing.T) (*sqliteStore, *sqlx.DB) {
	t.Helper()
	connection := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	connection.SetMaxOpenConns(4)
	connection.SetMaxIdleConns(4)
	crypto, err := NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	store, _, err := Provide(connection, connection, crypto)
	require.NoError(t, err)
	return store, connection
}

func orgAtomicLockOrCompletion(t *testing.T, conn *sqlx.DB, id string, done <-chan error) (bool, error) {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	key := "org-secret:" + id
	for {
		select {
		case err := <-done:
			return true, err
		default:
		}
		var waiting int
		err := conn.GetContext(t.Context(), &waiting, conn.Rebind(`SELECT COUNT(*) FROM pg_locks WHERE locktype='advisory' AND NOT granted AND objid=((hashtextextended(?,0) & 4294967295)::oid) AND classid=(((hashtextextended(?,0) >> 32) & 4294967295)::oid)`), key, key)
		require.NoError(t, err)
		if waiting > 0 {
			return false, nil
		}
		select {
		case <-ticker.C:
		case <-deadline.C:
			t.Fatal("secret lock boundary was not observed")
			return false, context.DeadlineExceeded
		}
	}
}

// @covers AC-WORKSPACES-ORG-SECRETS-003.1
func TestOrgAtomicPolicyAndWorkspaceDecisionShareRevision(t *testing.T) {
	store, conn := orgAtomicPostgres(t)
	service := NewService(NewUserVisibleStore(store), nil)
	service.SetAuthEnabled(func() bool { return true })
	var collaborator atomic.Bool
	var paused atomic.Bool
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var workers sync.WaitGroup
	t.Cleanup(func() { once.Do(func() { close(release) }); workers.Wait() })
	service.SetSharedSecretAuthority(func(_ context.Context, _, uid string) (authz.Decision, error) {
		role := authz.WorkspaceRoleCollaborator
		if uid == "member" {
			if paused.CompareAndSwap(true, false) {
				close(entered)
				<-release
			}
			if !collaborator.Load() {
				role = authz.WorkspaceRoleViewer
			}
		}
		return authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}, nil
	})
	admin := orgContext(authn.RoleAdmin, "tenant")
	request := func(name string) *CreateSecretRequest {
		return &CreateSecretRequest{Name: name, Value: "synthetic", OwnerKind: OwnerKindOrg, AccessPolicy: AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"allowed"}}
	}
	item, err := service.Create(admin, request("changing"))
	require.NoError(t, err)
	retained, err := service.Create(admin, request("retained"))
	require.NoError(t, err)
	type result struct {
		value string
		err   error
	}
	readDone := make(chan result, 1)
	writeDone := make(chan error, 1)
	paused.Store(true)
	workers.Add(1)
	go func() {
		defer workers.Done()
		v, e := service.ResolveOrgValue(orgContext(authn.RoleMember, "tenant"), WorkspaceSecretUse{TaskID: "coherent", ActorUserID: "member"}, item.ID, "allowed")
		readDone <- result{v, e}
	}()
	<-entered
	workers.Add(1)
	go func() {
		defer workers.Done()
		ids := []string{}
		_, updateErr := store.UpdateOrg(admin, item.ID, "tenant", &UpdateSecretRequest{AllowedWorkspaceIDs: &ids}, nil)
		writeDone <- updateErr
	}()
	completed, err := orgAtomicLockOrCompletion(t, conn, item.ID, writeDone)
	require.NoError(t, err)
	if completed {
		collaborator.Store(true)
	}
	once.Do(func() { close(release) })
	outcome := <-readDone
	if !completed {
		require.NoError(t, <-writeDone)
	}
	collaborator.Store(true)
	require.Error(t, outcome.err, "no revision ever admitted the viewer who became a collaborator after policy removal")
	require.Empty(t, outcome.value)
	uses, err := store.SharedSecretUsesForTask(t.Context(), "coherent")
	require.NoError(t, err)
	require.Empty(t, uses)
	v, err := service.ResolveOrgValue(orgContext(authn.RoleMember, "tenant"), WorkspaceSecretUse{TaskID: "valid", ActorUserID: "member"}, retained.ID, "allowed")
	require.NoError(t, err)
	require.Equal(t, "synthetic", v)
}

// @covers AC-WORKSPACES-ORG-SECRETS-001.4 AC-WORKSPACES-ORG-SECRETS-006.3
func TestOrgAtomicManagementRechecksAfterLockWait(t *testing.T) {
	for _, remove := range []bool{false, true} {
		t.Run(map[bool]string{false: "rotate", true: "delete"}[remove], func(t *testing.T) { testOrgAtomicManagementLockWait(t, remove) })
	}
}

func testOrgAtomicManagementLockWait(t *testing.T, remove bool) {
	store, conn := orgAtomicPostgres(t)
	service := NewService(NewUserVisibleStore(store), nil)
	service.SetAuthEnabled(func() bool { return true })
	var manager atomic.Bool
	manager.Store(true)
	service.SetOrgIdentityResolver(func(_ context.Context, uid string) (authn.Identity, bool) {
		role := authn.RoleMember
		if manager.Load() {
			role = authn.RoleAdmin
		}
		return authn.Identity{UserID: uid, Role: role, OrgID: "tenant"}, true
	})
	admin := orgContext(authn.RoleAdmin, "tenant")
	item, err := service.Create(admin, &CreateSecretRequest{Name: "central", Value: "before", OwnerKind: OwnerKindOrg})
	require.NoError(t, err)
	entered, release := make(chan struct{}), make(chan struct{})
	first, second := make(chan error, 1), make(chan error, 1)
	var once sync.Once
	var workers sync.WaitGroup
	t.Cleanup(func() { once.Do(func() { close(release) }); workers.Wait() })
	workers.Add(1)
	go func() {
		defer workers.Done()
		_, updateErr := store.UpdateOrg(admin, item.ID, "tenant", &UpdateSecretRequest{}, func(_ context.Context, ids []string) ([]string, error) { close(entered); <-release; return ids, nil })
		first <- updateErr
	}()
	<-entered
	workers.Add(1)
	go func() {
		defer workers.Done()
		if remove {
			second <- service.DeleteOrgSecret(admin, item.ID, true)
			return
		}
		value := "after"
		_, e := service.UpdateOrgSecret(admin, item.ID, &UpdateSecretRequest{Value: &value})
		second <- e
	}()
	completed, err := orgAtomicLockOrCompletion(t, conn, item.ID, second)
	require.NoError(t, err)
	require.False(t, completed)
	manager.Store(false)
	once.Do(func() { close(release) })
	require.NoError(t, <-first)
	require.Error(t, <-second)
	value, err := store.RevealOrg(t.Context(), item.ID, "tenant")
	require.NoError(t, err)
	require.Equal(t, "before", value)
}
