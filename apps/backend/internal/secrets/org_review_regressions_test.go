package secrets

import (
	"context"
	"errors"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"github.com/stretchr/testify/require"
	"sync/atomic"
	"testing"
	"time"
)

// @covers AC-WORKSPACES-ORG-SECRETS-006.4
func TestOrgReviewCreateRefreshesManagerAfterTenantCleanup(t *testing.T) {
	svc, store := orgTestService(t)
	ctx := orgContext(authn.RoleAdmin, "tenant")
	captured, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	var calls atomic.Int32
	var active atomic.Bool
	active.Store(true)
	svc.SetOrgIdentityResolver(func(context.Context, string) (authn.Identity, bool) {
		identity, _ := authn.IdentityFromContext(ctx)
		if calls.Add(1) == 1 {
			close(captured)
			<-release
			return identity, true
		}
		return identity, active.Load()
	})
	done := make(chan error, 1)
	go func() {
		_, err := svc.Create(ctx, &CreateSecretRequest{Name: "late", Value: "synthetic", OwnerKind: OwnerKindOrg})
		done <- err
	}()
	<-captured
	active.Store(false)
	require.NoError(t, store.DeleteOrgSecrets(ctx, "tenant"))
	close(release)
	require.Error(t, <-done)
	rows, err := store.ListOrg(ctx, "tenant")
	require.NoError(t, err)
	require.Empty(t, rows)
}

// @covers AC-WORKSPACES-ORG-SECRETS-001.3 AC-WORKSPACES-ORG-SECRETS-006.4
func TestOrgReviewPostgresWorkspaceDeletionSurvivesConcurrentEdits(t *testing.T) {
	for _, selection := range []bool{false, true} {
		t.Run(map[bool]string{false: "name-only", true: "hidden-selection"}[selection], func(t *testing.T) {
			conn := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
			conn.SetMaxOpenConns(4)
			crypto, err := NewMasterKeyProvider(t.TempDir())
			require.NoError(t, err)
			store, _, err := Provide(conn, conn, crypto)
			require.NoError(t, err)
			repo, err := tasksqlite.NewWithDB(conn, conn, nil)
			require.NoError(t, err)
			ctx := t.Context()
			require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "old", Name: "Old"}))
			secret := &SecretWithValue{Secret: Secret{Name: "central", Scope: ScopeGlobal, OwnerKind: OwnerKindOrg, OrgID: "tenant", AccessPolicy: AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"old"}}, Value: "synthetic"}
			require.NoError(t, store.CreateOrg(ctx, secret))
			deletion, err := conn.BeginTxx(ctx, nil)
			require.NoError(t, err)
			defer func() { _ = deletion.Rollback() }()
			_, err = deletion.ExecContext(ctx, conn.Rebind(`SELECT pg_advisory_xact_lock(?)`), WorkspaceLockKey("old"))
			require.NoError(t, err)
			req := &UpdateSecretRequest{}
			var merge func(context.Context, []string) ([]string, error)
			if selection {
				ids := []string{}
				req.AllowedWorkspaceIDs = &ids
				merge = func(_ context.Context, ids []string) ([]string, error) { return ids, nil }
			} else {
				name := "renamed"
				req.Name = &name
			}
			done := make(chan error, 1)
			go func() { _, updateErr := store.UpdateOrg(ctx, secret.ID, "tenant", req, merge); done <- updateErr }()
			var completed bool
			require.Eventually(t, func() bool {
				select {
				case e := <-done:
					require.NoError(t, e)
					completed = true
					return true
				default:
				}
				var waiting int
				e := conn.Get(&waiting, conn.Rebind(`SELECT COUNT(*) FROM pg_locks WHERE locktype='advisory' AND NOT granted AND objid=((?::bigint & 4294967295)::oid) AND classid=(((?::bigint >> 32) & 4294967295)::oid)`), WorkspaceLockKey("old"), WorkspaceLockKey("old"))
				require.NoError(t, e)
				return waiting > 0
			}, 5*time.Second, 10*time.Millisecond)
			_, err = deletion.ExecContext(ctx, `DELETE FROM workspaces WHERE id='old'`)
			require.NoError(t, err)
			require.NoError(t, store.DeleteWorkspaceSecretsTx(ctx, deletion, "old"))
			require.NoError(t, deletion.Commit())
			if !completed {
				require.NoError(t, <-done)
			}
			got, err := store.GetOrg(ctx, secret.ID, "tenant")
			require.NoError(t, err)
			require.Empty(t, got.AllowedWorkspaceIDs, "editing must not restore a workspace removed by deletion")
		})
	}
}

// @covers AC-WORKSPACES-ORG-SECRETS-006.4
func TestOrgReviewPostgresCleanupWaitsForAdmittedCreate(t *testing.T) {
	conn := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	conn.SetMaxOpenConns(4)
	crypto, err := NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	store, _, err := Provide(conn, conn, crypto)
	require.NoError(t, err)
	ctx := t.Context()
	admitted, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	created, deleted := make(chan error, 1), make(chan error, 1)
	v := &SecretWithValue{Secret: Secret{Name: "concurrent", Scope: ScopeGlobal, OwnerKind: OwnerKindOrg, OrgID: "tenant", AccessPolicy: AccessPolicyOrg}, Value: "synthetic"}
	go func() {
		created <- store.CreateOrg(ctx, v, func(context.Context) error { close(admitted); <-release; return nil })
	}()
	<-admitted
	go func() { deleted <- store.DeleteOrgSecrets(ctx, "tenant") }()
	completed := false
	require.Eventually(t, func() bool {
		select {
		case e := <-deleted:
			require.NoError(t, e)
			completed = true
			return true
		default:
		}
		var waiting int
		e := conn.Get(&waiting, conn.Rebind(`SELECT COUNT(*) FROM pg_locks WHERE locktype='advisory' AND NOT granted AND objid=((hashtextextended(?,0) & 4294967295)::oid) AND classid=(((hashtextextended(?,0) >> 32) & 4294967295)::oid)`), "org-secret-tenant:tenant", "org-secret-tenant:tenant")
		require.NoError(t, e)
		return waiting > 0
	}, 5*time.Second, 10*time.Millisecond)
	close(release)
	require.NoError(t, <-created)
	if !completed {
		require.NoError(t, <-deleted)
	}
	rows, err := store.ListOrg(ctx, "tenant")
	require.NoError(t, err)
	require.Empty(t, rows, "cleanup must include a create admitted before account removal")
}

// @covers AC-WORKSPACES-ORG-SECRETS-001.3
func TestOrgReviewMetadataSkipsDeletedWorkspaceOnly(t *testing.T) {
	for _, lookupErr := range []error{repoerrors.ErrWorkspaceNotFound, errors.New("storage unavailable")} {
		t.Run(lookupErr.Error(), func(t *testing.T) {
			svc, _ := orgTestService(t)
			ctx := orgContext(authn.RoleAdmin, "tenant")
			item, err := svc.Create(ctx, &CreateSecretRequest{Name: "central", Value: "synthetic", OwnerKind: OwnerKindOrg, AccessPolicy: AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"workspace"}})
			require.NoError(t, err)
			svc.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) { return authz.Denied(), lookupErr })
			row, err := svc.GetOrgSecret(ctx, item.ID)
			if errors.Is(lookupErr, repoerrors.ErrWorkspaceNotFound) {
				require.NoError(t, err)
				require.Empty(t, row.AllowedWorkspaceIDs)
				ids := []string{"workspace"}
				_, err = svc.UpdateOrgSecret(ctx, item.ID, &UpdateSecretRequest{AllowedWorkspaceIDs: &ids})
				require.ErrorIs(t, err, lookupErr)
			} else {
				require.ErrorIs(t, err, lookupErr)
			}
		})
	}
}

type orgReviewListStore struct {
	*sqliteStore
	afterList func()
	getErr    error
}

func (s orgReviewListStore) ListOrg(ctx context.Context, tenant string) ([]*SecretListItem, error) {
	rows, err := s.sqliteStore.ListOrg(ctx, tenant)
	if err == nil && s.afterList != nil {
		s.afterList()
	}
	return rows, err
}
func (s orgReviewListStore) GetOrg(ctx context.Context, id, tenant string, checks ...func(context.Context, *Secret) error) (*Secret, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return s.sqliteStore.GetOrg(ctx, id, tenant, checks...)
}

// @covers AC-WORKSPACES-ORG-SECRETS-002.4
func TestOrgReviewPickerSkipsDeletedRowsOnly(t *testing.T) {
	for _, storageFailure := range []bool{false, true} {
		t.Run(map[bool]string{false: "deleted", true: "storage failure"}[storageFailure], func(t *testing.T) {
			svc, store := orgTestService(t)
			admin := orgContext(authn.RoleAdmin, "tenant")
			item, err := svc.Create(admin, &CreateSecretRequest{Name: "central", Value: "synthetic", OwnerKind: OwnerKindOrg, AccessPolicy: AccessPolicyOrg})
			require.NoError(t, err)
			other, err := svc.Create(admin, &CreateSecretRequest{Name: "retained", Value: "synthetic", OwnerKind: OwnerKindOrg, AccessPolicy: AccessPolicyOrg})
			require.NoError(t, err)
			wrapped := orgReviewListStore{sqliteStore: store, afterList: func() { require.NoError(t, store.DeleteOrg(admin, item.ID, "tenant")) }}
			failure := errors.New("storage unavailable")
			if storageFailure {
				wrapped.getErr = failure
				wrapped.afterList = nil
			}
			reader := NewService(wrapped, nil)
			reader.SetAuthEnabled(func() bool { return true })
			rows, err := reader.ListOrgSecrets(orgContext(authn.RoleMember, "tenant"), "")
			if storageFailure {
				require.ErrorIs(t, err, failure)
			} else {
				require.NoError(t, err)
				require.Len(t, rows, 1)
				require.Equal(t, other.ID, rows[0].ID)
			}
		})
	}
}
