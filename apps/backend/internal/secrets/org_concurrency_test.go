package secrets

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

// @covers AC-WORKSPACES-ORG-SECRETS-001.3 AC-WORKSPACES-ORG-SECRETS-001.4
func TestOrgSecretPostgresConcurrentEligibilityAndRollback(t *testing.T) {
	conn := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	conn.SetMaxOpenConns(4)
	conn.SetMaxIdleConns(4)
	crypto, err := NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	store, _, err := Provide(conn, conn, crypto)
	require.NoError(t, err)
	ctx := context.Background()
	v := &SecretWithValue{Secret: Secret{Name: "synthetic", Scope: ScopeGlobal, OwnerKind: OwnerKindOrg, OrgID: "tenant", AccessPolicy: AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"hidden"}}, Value: "before"}
	require.NoError(t, store.CreateOrg(ctx, v))
	locked := make(chan struct{})
	release := make(chan struct{})
	firstDone := make(chan error, 1)
	secondDone := make(chan error, 1)
	secondRead := make(chan struct{}, 1)
	var workers sync.WaitGroup
	workers.Add(2)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
		workers.Wait()
	})
	go func() {
		defer workers.Done()
		_, updateErr := store.UpdateOrg(ctx, v.ID, "tenant", &UpdateSecretRequest{}, func(_ context.Context, ids []string) ([]string, error) {
			close(locked)
			<-release
			return append(ids, "first"), nil
		})
		firstDone <- updateErr
	}()
	<-locked
	go func() {
		defer workers.Done()
		_, updateErr := store.UpdateOrg(ctx, v.ID, "tenant", &UpdateSecretRequest{}, func(_ context.Context, ids []string) ([]string, error) {
			secondRead <- struct{}{}
			return append(ids, "second"), nil
		})
		secondDone <- updateErr
	}()
	// Wait for the competing transaction at the actual advisory lock, without
	// releasing the first snapshot until the database confirms serialization.
	require.Eventually(t, func() bool {
		select {
		case <-secondRead:
			t.Error("second update read before first committed")
			return true
		default:
		}
		var n int
		err := conn.Get(&n, conn.Rebind(`SELECT COUNT(*) FROM pg_locks WHERE locktype='advisory' AND NOT granted AND objid=((hashtextextended(?,0) & 4294967295)::oid) AND classid=(((hashtextextended(?,0) >> 32) & 4294967295)::oid)`), "org-secret:"+v.ID, "org-secret:"+v.ID)
		require.NoError(t, err)
		return n > 0
	}, 5*time.Second, 10*time.Millisecond)
	close(release)
	require.NoError(t, <-firstDone)
	require.NoError(t, <-secondDone)
	got, err := store.GetOrg(ctx, v.ID, "tenant")
	require.NoError(t, err)
	require.Equal(t, []string{"first", "hidden", "second"}, got.AllowedWorkspaceIDs)
	before := *got
	next := "after"
	injected := errors.New("eligibility rejected")
	_, err = store.UpdateOrg(ctx, v.ID, "tenant", &UpdateSecretRequest{Value: &next}, func(_ context.Context, _ []string) ([]string, error) { return nil, injected })
	require.ErrorIs(t, err, injected)
	got, err = store.GetOrg(ctx, v.ID, "tenant")
	require.NoError(t, err)
	require.True(t, reflect.DeepEqual(&before, got))
	value, err := store.RevealOrg(ctx, v.ID, "tenant")
	require.NoError(t, err)
	require.Equal(t, "before", value)
}

// @covers AC-WORKSPACES-ORG-SECRETS-006.4
func TestOrgSecretPostgresTenantDeletionDoesNotResurrectEligibility(t *testing.T) {
	conn := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	conn.SetMaxOpenConns(3)
	conn.SetMaxIdleConns(3)
	crypto, err := NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	store, _, err := Provide(conn, conn, crypto)
	require.NoError(t, err)
	ctx := context.Background()
	v := &SecretWithValue{Secret: Secret{Name: "synthetic", Scope: ScopeGlobal, OwnerKind: OwnerKindOrg, OrgID: "tenant", AccessPolicy: AccessPolicySelectedWorkspaces}, Value: "value"}
	require.NoError(t, store.CreateOrg(ctx, v))
	read := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, updateErr := store.UpdateOrg(ctx, v.ID, "tenant", &UpdateSecretRequest{}, func(_ context.Context, _ []string) ([]string, error) {
			close(read)
			<-release
			return []string{"workspace"}, nil
		})
		done <- updateErr
	}()
	<-read
	deletion := store.DeleteOrgSecrets(ctx, "tenant")
	close(release)
	update := <-done
	require.NoError(t, deletion)
	require.ErrorIs(t, update, ErrNotFound)
	var remaining int
	require.NoError(t, conn.Get(&remaining, `SELECT COUNT(*) FROM org_secret_workspaces`))
	require.Zero(t, remaining)
}
