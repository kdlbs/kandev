package sqlite

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

func TestPostgresDeleteRepositoryIfUnboundSerializesBindingWriter(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	database.SetMaxOpenConns(3)
	database.SetMaxIdleConns(3)
	repo, err := NewWithDB(database, database, nil)
	require.NoError(t, err)
	seedWorkspace(t, repo, "binding-delete-postgres")
	for _, commit := range []bool{true, false} {
		t.Run(fmt.Sprintf("binding_commit_%t", commit), func(t *testing.T) {
			testPostgresBindingWriterAndDelete(t, repo, commit)
		})
	}
}

func testPostgresBindingWriterAndDelete(t *testing.T, repo *Repository, commit bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	row := &models.Repository{ID: fmt.Sprintf("binding-delete-%t", commit), WorkspaceID: "binding-delete-postgres", Name: "Repository"}
	require.NoError(t, repo.CreateRepository(ctx, row))
	writer, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = writer.Rollback() }()
	var writerPID int
	require.NoError(t, writer.GetContext(ctx, &writerPID, `SELECT pg_backend_pid()`))
	// Use the same transaction primitives as UpdateRepositoryWithSecretBindings,
	// holding its repository lock until deletion has demonstrably reached it.
	require.NoError(t, repo.updateRepository(ctx, writer, row, nil))
	require.NoError(t, insertRepositorySecretBindings(ctx, repo.db, writer, row.ID,
		[]models.RepositorySecretBinding{{Key: "TOKEN", SecretID: "protected"}}))
	type result struct {
		deleted bool
		err     error
	}
	done := make(chan result, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		deleted, err := repo.DeleteRepositoryIfUnbound(ctx, row.ID)
		done <- result{deleted: deleted, err: err}
	}()
	defer func() { cancel(); _ = writer.Rollback(); <-finished }()
	require.NoError(t, waitForRepositoryBindingDeleteLock(ctx, repo.db, writerPID, finished))
	if commit {
		require.NoError(t, writer.Commit())
	} else {
		require.NoError(t, writer.Rollback())
	}
	outcome := <-done
	require.NoError(t, outcome.err)
	require.Equal(t, !commit, outcome.deleted)
	stored, err := repo.GetRepository(ctx, row.ID)
	if !commit {
		require.ErrorIs(t, err, repoerrors.ErrRepositoryNotFound)
		return
	}
	require.NoError(t, err)
	require.Len(t, stored.SecretBindings, 1)
	require.Equal(t, "protected", stored.SecretBindings[0].SecretID)
}

func waitForRepositoryBindingDeleteLock(ctx context.Context, database *sqlx.DB, writerPID int, finished <-chan struct{}) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiting bool
		err := database.GetContext(ctx, &waiting, `SELECT EXISTS (
   SELECT 1 FROM pg_stat_activity WHERE datname=current_database()
   AND state='active' AND wait_event_type='Lock'
   AND query LIKE '%SELECT updated_at FROM repositories%FOR UPDATE%'
   AND $1=ANY(pg_blocking_pids(pid)))`, writerPID)
		if err != nil {
			return err
		}
		if waiting {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-finished:
			return fmt.Errorf("repository deletion finished before waiting for the binding writer")
		case <-ticker.C:
		}
	}
}
