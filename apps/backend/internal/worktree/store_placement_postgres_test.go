package worktree

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
)

func TestSQLiteStore_CreateWorktreePlacementOnPostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	_, err := tasksqlite.NewWithDB(db, db, nil)
	require.NoError(t, err)
	store, err := NewSQLiteStore(db, db)
	require.NoError(t, err)
	testCreateWorktreePlacement(t, store)
}

func TestSQLiteStore_CreateWorktreeReactivationPlacementOnPostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	_, err := tasksqlite.NewWithDB(db, db, nil)
	require.NoError(t, err)
	store, err := NewSQLiteStore(db, db)
	require.NoError(t, err)
	testCreateWorktreeReactivationPlacement(t, store)
}

// Other writers lock the task before they change its sessions.
func TestPostgresCreateWorktreeLocksTheTaskBeforeItsSession(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	db := testutil.OpenIsolatedPostgres(t, dsn)
	_, err := tasksqlite.NewWithDB(db, db, nil)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO workspaces (id,name,created_at,updated_at) VALUES ('workspace','Workspace',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
		INSERT INTO tasks (id,workspace_id,title,created_at,updated_at) VALUES ('task','workspace','Task',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
		INSERT INTO task_environments (id,task_id,executor_type,status,workspace_path,created_at,updated_at)
			VALUES ('env','task','worktree','ready','/task',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
		INSERT INTO task_sessions (id,task_id,state,task_environment_id,started_at,updated_at)
			VALUES ('session','task','RUNNING','env',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`)
	require.NoError(t, err)
	holderDB, writer, observer := openWorktreePostgresConnection(t, dsn, db), openWorktreePostgresConnection(t, dsn, db), openWorktreePostgresConnection(t, dsn, db)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	holder, err := holderDB.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = holder.Rollback() }()
	_, err = holder.ExecContext(ctx, `SELECT id FROM tasks WHERE id = 'task' FOR UPDATE`)
	require.NoError(t, err)
	store, err := NewSQLiteStore(writer, writer)
	require.NoError(t, err)
	var pid int
	require.NoError(t, writer.Get(&pid, `SELECT pg_backend_pid()`))
	done := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		done <- store.CreateWorktree(ctx, &Worktree{ID: "worktree", SessionID: "session", RepositoryID: "repo", BranchSlug: "main", Path: "/task/repo", Branch: "main"})
	}()
	t.Cleanup(func() { cancel(); _ = holder.Rollback(); <-finished })
	require.NoError(t, waitForWorktreePostgresLock(ctx, observer, pid, finished))
	_, err = holder.ExecContext(ctx, `UPDATE task_sessions SET base_commit_sha = '' WHERE id = 'session'`)
	require.NoError(t, err)
	require.NoError(t, holder.Commit())
	require.NoError(t, <-done)
}
