package sqlite

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestPostgresProfileSecretBindingConcurrentAbsentInsert(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	primary := openPostgresRepo(t)
	workerDB := openSecondPostgresConnection(t, dsn, primary.db)
	worker := NewWithInitializedDB(workerDB, workerDB, nil)
	observerDB := openSecondPostgresConnection(t, dsn, primary.db)
	var workerPID int
	require.NoError(t, workerDB.Get(&workerPID, `SELECT pg_backend_pid()`))
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	require.NoError(t, primary.CreateWorkspace(ctx, &models.Workspace{ID: "concurrent-bindings", Name: "Bindings"}))
	holder, err := primary.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = holder.Rollback() }()
	_, err = holder.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, secrets.WorkspaceLockKey("concurrent-bindings"))
	require.NoError(t, err)
	done := make(chan struct{})
	var patchErr error
	go func() {
		defer close(done)
		_, patchErr = worker.PatchProfileSecretBindings(ctx, "concurrent-bindings", []models.ProfileSecretBindingPatch{bindingPatch("one", "loser", 0)})
	}()
	t.Cleanup(func() { cancel(); <-done })
	require.NoError(t, waitForPostgresLock(ctx, observerDB, workerPID, done))
	now := time.Now().UTC()
	_, err = holder.ExecContext(ctx, `INSERT INTO workspace_profile_secret_bindings
 (workspace_id,slot_id,profile_kind,profile_id,secret_id,revision,created_at,updated_at)
 VALUES ('concurrent-bindings','one','agent','profile','winner',1,$1,$1)`, now)
	require.NoError(t, err)
	require.NoError(t, holder.Commit())
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.ErrorIs(t, patchErr, models.ErrProfileSecretBindingConflict)
	binding, err := primary.GetProfileSecretBinding(ctx, "concurrent-bindings", "one")
	require.NoError(t, err)
	require.Equal(t, "winner", binding.SecretID)
}

func TestPostgresProfileSecretBindingAuthorizationAfterWait(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	primary := openPostgresRepo(t)
	workerDB := openSecondPostgresConnection(t, dsn, primary.db)
	worker := NewWithInitializedDB(workerDB, workerDB, nil)
	observerDB := openSecondPostgresConnection(t, dsn, primary.db)
	var workerPID int
	require.NoError(t, workerDB.Get(&workerPID, `SELECT pg_backend_pid()`))
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	require.NoError(t, primary.CreateWorkspace(ctx, &models.Workspace{ID: "manager-bindings", Name: "Bindings"}))
	holder, err := primary.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = holder.Rollback() }()
	_, err = holder.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, secrets.WorkspaceLockKey("manager-bindings"))
	require.NoError(t, err)
	done := make(chan struct{})
	var authorized atomic.Bool
	var patchErr error
	go func() {
		defer close(done)
		_, patchErr = worker.PatchProfileSecretBindingsAuthorized(ctx, "manager-bindings", []models.ProfileSecretBindingPatch{bindingPatch("one", "secret", 0)}, func(context.Context) error { authorized.Store(true); return context.Canceled })
	}()
	t.Cleanup(func() { cancel(); <-done })
	require.NoError(t, waitForPostgresLock(ctx, observerDB, workerPID, done))
	require.False(t, authorized.Load())
	require.NoError(t, holder.Commit())
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.True(t, authorized.Load())
	require.ErrorIs(t, patchErr, context.Canceled)
	binding, err := primary.GetProfileSecretBinding(ctx, "manager-bindings", "one")
	require.NoError(t, err)
	require.Nil(t, binding)
}
