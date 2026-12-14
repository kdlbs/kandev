package sqlite

import (
	"context"
	"errors"
	"github.com/jmoiron/sqlx"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/physicalclaim"

	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

// @covers AC-TASKS-WORKTREE-INVENTORY-REPAIR-004.8
func TestPostgresAliasIdentity(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	db := testutil.OpenIsolatedPostgres(t, dsn)
	if _, err := NewWithDB(db, db, nil); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO workspaces (id,name,created_at,updated_at) VALUES ('workspace','Workspace',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
		`INSERT INTO tasks (id,workspace_id,title,created_at,updated_at) VALUES ('first','workspace','First',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),('second','workspace','Second',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
		`INSERT INTO task_environments (id,task_id,executor_type,status,workspace_path,created_at,updated_at) VALUES ('env-first','first','worktree','ready','/first',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),('env-second','second','worktree','ready','/second',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
		`INSERT INTO task_sessions (id,task_id,state,task_environment_id,started_at,updated_at) VALUES ('second','second','COMPLETED','env-second',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	holderDB := openSecondPostgresConnection(t, dsn, db)
	writer := openSecondPostgresConnection(t, dsn, db)
	observer := openSecondPostgresConnection(t, dsn, db)
	s, err := NewWithDB(writer, writer, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	holder, err := holderDB.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback() }()
	if err := physicalclaim.Lock(ctx, holder, "physical"); err != nil {
		t.Fatal(err)
	}
	if _, err := holder.ExecContext(ctx, `INSERT INTO task_environment_repos (id,task_environment_id,repository_id,branch_slug,worktree_id,status,created_at,updated_at) VALUES ('first','env-first','repo','main','physical','active',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}

	var pid int
	if err := writer.Get(&pid, `SELECT pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		done <- s.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{ID: "second", TaskEnvironmentID: "env-second", WorktreeID: "physical", RepositoryID: "repo", BranchSlug: "main", WorktreePath: "/second/repo", WorktreeBranch: "main"})
	}()
	t.Cleanup(func() { cancel(); _ = holder.Rollback(); <-finished })
	if err := waitForPostgresLock(ctx, observer, pid, finished); err != nil {
		t.Fatal(err)
	}
	if err := holder.Commit(); err != nil {
		t.Fatal(err)
	}
	var ambiguous *models.WorktreeIdentityAmbiguousError
	if err := <-done; !errors.As(err, &ambiguous) {
		t.Fatalf("competing claim committed: %v", err)
	}
	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM task_environment_repos WHERE worktree_id='physical'`); err != nil || count != 1 {
		t.Fatalf("claims=%d: %v", count, err)
	}
	proveAliasTransitionFreshness(t, s, holderDB, writer, observer)
}

func proveAliasTransitionFreshness(t *testing.T, r *Repository, holderDB, writer, observer *sqlx.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	env, err := r.GetTaskEnvironment(ctx, "env-first")
	if err != nil {
		t.Fatal(err)
	}
	holder, err := holderDB.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback() }()
	if err := physicalclaim.Lock(ctx, holder, "physical"); err != nil {
		t.Fatal(err)
	}
	var pid int
	if err := writer.Get(&pid, `SELECT pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		done <- r.PersistTaskEnvironmentTransition(ctx, env, []*models.TaskEnvironmentRepo{{RepositoryID: "repo", BranchSlug: "main", WorktreeID: "physical", WorktreePath: "/first/repo", WorktreeBranch: "main"}}, false)
	}()
	t.Cleanup(func() { cancel(); _ = holder.Rollback(); <-finished })
	if err := waitForPostgresLock(ctx, observer, pid, finished); err != nil {
		t.Fatal(err)
	}
	if _, err := holder.ExecContext(ctx, `UPDATE task_environment_repos SET worktree_id='replacement' WHERE id='first'`); err != nil {
		t.Fatal(err)
	}
	if err := holder.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, models.ErrWorkspaceReuseUnsafe) {
		t.Errorf("stale transition accepted: %v", err)
	}
	var id string
	if err := writer.Get(&id, `SELECT worktree_id FROM task_environment_repos WHERE id='first'`); err != nil || id != "replacement" {
		t.Fatalf("replacement changed: %q %v", id, err)
	}
}
