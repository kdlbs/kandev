package sqlite

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

func TestPostgresProfileSecretBindingFirstInsertSerializesDeletion(t *testing.T) {
	for _, guarded := range []bool{false, true} {
		name := "plain"
		if guarded {
			name = "ownership checked"
		}
		t.Run(name, func(t *testing.T) { checkFirstBindingDeleteRace(t, guarded) })
	}
}

func checkFirstBindingDeleteRace(t *testing.T, guarded bool) {
	t.Helper()
	primary := openPostgresRepo(t)
	dsn := testutil.PostgresDSNFromEnv(t)
	writerDB := openSecondPostgresConnection(t, dsn, primary.db)
	writer := NewWithInitializedDB(writerDB, writerDB, nil)
	deleterDB := openSecondPostgresConnection(t, dsn, primary.db)
	deleter := NewWithInitializedDB(deleterDB, deleterDB, nil)
	observer := openSecondPostgresConnection(t, dsn, primary.db)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	require.NoError(t, primary.CreateWorkspace(ctx, &models.Workspace{ID: "delete-race", Name: "Race"}))
	seedExecutorForProfiles(t, primary, "executor")
	profile := &models.ExecutorProfile{ID: "profile", ExecutorID: "executor", Name: "Inputs"}
	require.NoError(t, primary.CreateExecutorProfile(ctx, profile))
	_, err := primary.PatchProfileSecretBindings(ctx, "delete-race", []models.ProfileSecretBindingPatch{bindingPatch("agent", "unrelated", 0)})
	require.NoError(t, err)
	patch := bindingPatch("executor", "selected", 0)
	patch.ProfileKind = models.ProfileSecretKindExecutor
	validated, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	patched := make(chan error, 1)
	go func() {
		_, patchErr := writer.PatchProfileSecretBindingsAuthorized(ctx, "delete-race", []models.ProfileSecretBindingPatch{patch}, func(context.Context) error {
			close(validated)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		patched <- patchErr
	}()
	t.Cleanup(func() { unblock(); cancel(); <-patched })
	select {
	case <-validated:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var pid int
	require.NoError(t, deleterDB.Get(&pid, `SELECT pg_backend_pid()`))
	deleted, deleteDone := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(deleteDone)
		if guarded {
			shared := ""
			deleted <- deleter.DeleteExecutorProfileIfOwnershipUnmodified(ctx, profile, &shared)
		} else {
			deleted <- deleter.DeleteExecutorProfile(ctx, profile.ID)
		}
	}()
	t.Cleanup(func() { cancel(); <-deleteDone })
	require.NoError(t, waitForPostgresLock(ctx, observer, pid, deleteDone), "profile deletion must wait for the first binding's parent fence")
	unblock()
	select {
	case <-deleteDone:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.NoError(t, <-deleted)
	// Keep the patch result available for cleanup's guaranteed goroutine join.
	patchErr := <-patched
	patched <- patchErr
	require.NoError(t, patchErr)
	rows, err := primary.ListProfileSecretBindings(ctx, "delete-race")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "agent", rows[0].SlotID, "hard deletion removes its committed binding, preserving unrelated input")
}

func TestPostgresProfileSecretBindingDeletionWinsFirstInsert(t *testing.T) {
	primary := openPostgresRepo(t)
	dsn := testutil.PostgresDSNFromEnv(t)
	writerDB := openSecondPostgresConnection(t, dsn, primary.db)
	writer := NewWithInitializedDB(writerDB, writerDB, nil)
	observer := openSecondPostgresConnection(t, dsn, primary.db)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	require.NoError(t, primary.CreateWorkspace(ctx, &models.Workspace{ID: "deleted-first", Name: "Race"}))
	seedExecutorForProfiles(t, primary, "executor")
	require.NoError(t, primary.CreateExecutorProfile(ctx, &models.ExecutorProfile{ID: "profile", ExecutorID: "executor", Name: "Inputs"}))
	holder, err := primary.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = holder.Rollback() }()
	require.NoError(t, primary.lockExecutorOwnershipTx(ctx, holder, "executor"))
	require.NoError(t, deleteExecutorProfileSecretBindings(ctx, holder, "profile"))
	_, err = holder.ExecContext(ctx, `DELETE FROM executor_profiles WHERE id = 'profile'`)
	require.NoError(t, err)
	var pid int
	require.NoError(t, writerDB.Get(&pid, `SELECT pg_backend_pid()`))
	done := make(chan struct{})
	var patchErr error
	go func() {
		defer close(done)
		patch := bindingPatch("executor", "selected", 0)
		patch.ProfileKind = models.ProfileSecretKindExecutor
		_, patchErr = writer.PatchProfileSecretBindings(ctx, "deleted-first", []models.ProfileSecretBindingPatch{patch})
	}()
	t.Cleanup(func() { cancel(); <-done })
	require.NoError(t, waitForPostgresLock(ctx, observer, pid, done))
	require.NoError(t, holder.Commit())
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.ErrorIs(t, patchErr, models.ErrProfileSecretBindingConflict)
	rows, err := primary.ListProfileSecretBindings(ctx, "deleted-first")
	require.NoError(t, err)
	require.Empty(t, rows, "a writer admitted after hard deletion cannot recreate orphan bindings")
}
