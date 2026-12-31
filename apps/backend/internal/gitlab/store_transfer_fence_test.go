package gitlab

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	internaldb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/testutil"
)

// placementTablesSQL creates the task-owned tables that every write of a
// repository reference checks.
const placementTablesSQL = `CREATE TABLE IF NOT EXISTS repositories (id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL,
		provider TEXT DEFAULT '', provider_repo_id TEXT DEFAULT '', provider_host TEXT DEFAULT '',
		provider_owner TEXT DEFAULT '', provider_name TEXT DEFAULT '', remote_url TEXT DEFAULT '',
		local_path TEXT DEFAULT '', updated_at TIMESTAMP);
	CREATE TABLE IF NOT EXISTS task_repositories (id TEXT, task_id TEXT NOT NULL, repository_id TEXT NOT NULL);
	`

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8

func TestTransferFenceRejectsStaleMRWatchWrites(t *testing.T) {
	runTransferFenceMRScenario(t, newTestStore)
}

func TestPostgresTransferFenceRejectsStaleMRWatchWrites(t *testing.T) {
	testutil.PostgresDSNFromEnv(t)
	runTransferFenceMRScenario(t, func(t *testing.T) *Store {
		db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
		if _, err := db.Exec(`CREATE TABLE workspaces (id TEXT PRIMARY KEY, created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP);
			` + placementTablesSQL + `CREATE TABLE tasks (id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, archived_at TIMESTAMPTZ)`); err != nil {
			t.Fatal(err)
		}
		store, err := NewStore(db, db)
		if err != nil {
			t.Fatal(err)
		}
		return store
	})
}

func runTransferFenceMRScenario(t *testing.T, newStore func(*testing.T) *Store) {
	t.Helper()
	for name, write := range map[string]func(context.Context, *Store) error{
		"watch": func(ctx context.Context, store *Store) error {
			return store.CreateMRWatch(ctx, &MRWatch{SessionID: "session-1", TaskID: "task-1", RepositoryID: "repo-source",
				ProjectPath: "acme/widgets", MRIID: 7, Branch: "feature"})
		},
		"association": func(ctx context.Context, store *Store) error {
			return store.UpsertTaskMR(ctx, &TaskMR{TaskID: "task-1", RepositoryID: "repo-source", Host: "https://gitlab.com",
				ProjectPath: "acme/widgets", MRIID: 7, MRTitle: "Change", HeadBranch: "feature", BaseBranch: "main", State: "opened"})
		},
		"automation options": func(ctx context.Context, store *Store) error {
			prompt := "Fix it"
			_, err := store.UpdateTaskMRAutomationOptionsWithMRs(ctx, "task-1",
				TaskMRAutomationPatch{expectedWorkspaceID: "ws-source", AutoFixPromptOverride: &prompt}, nil, nil, TaskMRAutomationSwitchPatch{})
			return err
		},
		"review request state": func(ctx context.Context, store *Store) error {
			return store.SetTaskMRReviewRequestState(ctx, "task-1", "repo-source", "acme/widgets", 7, true)
		},
		"observed state": func(ctx context.Context, store *Store) error {
			return store.SetTaskMRObservedState(ctx, "task-1", "repo-source", "acme/widgets", 7, "opened")
		},
		"lifecycle prompt": func(ctx context.Context, store *Store) error {
			return store.RecordTaskMRLifecyclePrompt(ctx, TaskMRLifecyclePrompt{TaskID: "task-1", RepositoryID: "repo-source",
				ProjectPath: "acme/widgets", MRIID: 7, Event: "merged"})
		},
		"automation error": func(ctx context.Context, store *Store) error {
			return store.RecordTaskMRAutomationError(ctx, "task-1", "repo-source", "acme/widgets", 7, "failed")
		},
		"sync error": func(ctx context.Context, store *Store) error {
			return store.RecordTaskMRSyncError(ctx, "task-1", "repo-source", "acme/widgets", 7, "failed")
		},
		"fix attempt": func(ctx context.Context, store *Store) error {
			return store.RecordTaskMRFixAttempt(ctx, TaskMRFixAttempt{TaskID: "task-1", RepositoryID: "repo-source",
				ProjectPath: "acme/widgets", MRIID: 7, Signature: "s", CheckpointJSON: "{}"})
		},
		"fix checkpoint": func(ctx context.Context, store *Store) error {
			return store.RefreshTaskMRFixCheckpoint(ctx, "task-1", "repo-source", "acme/widgets", 7, "s", "{}")
		},
		"fix exhausted": func(ctx context.Context, store *Store) error {
			return store.MarkTaskMRAutoFixExhausted(ctx, "task-1", "repo-source", "acme/widgets", 7, "limit")
		},
		"merge attempt": func(ctx context.Context, store *Store) error {
			return store.RecordTaskMRMergeAttempt(ctx, TaskMRMergeAttempt{TaskID: "task-1", RepositoryID: "repo-source",
				ProjectPath: "acme/widgets", MRIID: 7, Signature: "s"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			store := newStore(t)
			if _, err := store.db.Exec(`INSERT INTO tasks (id, workspace_id) VALUES ('task-1', 'ws-destination');
				INSERT INTO repositories (id, workspace_id) VALUES ('repo-source', 'ws-source'), ('repo-destination', 'ws-destination');
				INSERT INTO task_repositories (task_id, repository_id) VALUES ('task-1', 'repo-destination')`); err != nil {
				t.Fatal(err)
			}
			if err := write(ctx, store); !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
				t.Fatalf("stale write error = %v, want ErrTaskRepositoryPlacementChanged", err)
			}
			var rows int
			if err := store.db.Get(&rows, `SELECT (SELECT COUNT(*) FROM gitlab_mr_watches) + (SELECT COUNT(*) FROM gitlab_task_mrs)
				+ (SELECT COUNT(*) FROM gitlab_task_mr_state)`); err != nil || rows != 0 {
				t.Fatalf("rows after stale write = %d, %v; want none", rows, err)
			}
			if _, err := store.db.Exec(`UPDATE tasks SET workspace_id = 'ws-source'`); err != nil {
				t.Fatal(err)
			}
			if err := write(ctx, store); err != nil {
				t.Fatalf("write in the task's own workspace: %v", err)
			}
		})
	}
}

// An unlink authorized for the source waits for a concurrent move and then
// finds nothing of its own to remove.
func TestPostgresTransferFenceKeepsMRMovedBeforeUnlink(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := testutil.PostgresDSNFromEnv(t)
	db := testutil.OpenIsolatedPostgres(t, dsn)
	if _, err := db.Exec(`CREATE TABLE workspaces (id TEXT PRIMARY KEY, created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP);
		` + placementTablesSQL + `CREATE TABLE tasks (id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, archived_at TIMESTAMPTZ);
		INSERT INTO tasks (id, workspace_id) VALUES ('task-1', 'ws-source');
		INSERT INTO repositories (id, workspace_id) VALUES ('repo-source', 'ws-source'), ('repo-destination', 'ws-destination');
		INSERT INTO task_repositories (task_id, repository_id) VALUES ('task-1', 'repo-source')`); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(db, db)
	if err != nil {
		t.Fatal(err)
	}
	link := &TaskMR{TaskID: "task-1", RepositoryID: "repo-source", Host: "https://gitlab.com", ProjectPath: "acme/widgets",
		MRIID: 7, MRTitle: "Change", HeadBranch: "feature", BaseBranch: "main", State: "opened"}
	if err := store.UpsertTaskMR(ctx, link); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := db.GetContext(ctx, &schema, `SELECT current_schema()`); err != nil {
		t.Fatal(err)
	}
	raw, err := internaldb.OpenPostgres(testutil.PostgresDSNWithSearchPath(t, dsn, schema), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	writerDB := sqlx.NewDb(raw, "pgx")
	defer func() { _ = writerDB.Close() }()
	writer, err := NewStore(writerDB, writerDB)
	if err != nil {
		t.Fatal(err)
	}
	move, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = move.Rollback() }()
	for _, statement := range []string{`UPDATE tasks SET workspace_id = 'ws-destination'`,
		`UPDATE task_repositories SET repository_id = 'repo-destination'`} {
		if _, err := move.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	var pid int
	if err := writerDB.GetContext(ctx, &pid, `SELECT pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- writer.DeleteTaskMRForWorkspace(ctx, "ws-source", link.ID) }()
	for waiting := false; !waiting; {
		select {
		case err := <-done:
			t.Fatalf("unlink did not wait for the move: %v", err)
		default:
		}
		if err := move.GetContext(ctx, &waiting, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE pid = $1 AND wait_event_type = 'Lock')`, pid); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := move.ExecContext(ctx, `UPDATE gitlab_task_mrs SET repository_id = 'repo-destination'`); err != nil {
		t.Fatal(err)
	}
	if err := move.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ErrTaskMRNotFound) {
		t.Fatalf("DeleteTaskMRForWorkspace error = %v, want ErrTaskMRNotFound", err)
	}
	var links int
	if err := db.Get(&links, `SELECT COUNT(*) FROM gitlab_task_mrs`); err != nil || links != 1 {
		t.Fatalf("links after the stale unlink = %d, %v; want 1", links, err)
	}
}

// Deleting the source workspace after a move removes its registrations. A
// provider answer that still names one must not be stored on the task.
func TestTransferFenceRejectsDeletedRegistration(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	if _, err := store.db.Exec(`INSERT INTO tasks (id, workspace_id) VALUES ('task-1', 'ws-destination');
		INSERT INTO repositories (id, workspace_id) VALUES ('repo-destination', 'ws-destination')`); err != nil {
		t.Fatal(err)
	}
	err := store.UpsertTaskMR(ctx, &TaskMR{TaskID: "task-1", RepositoryID: "repo-source", Host: "https://gitlab.com",
		ProjectPath: "acme/widgets", MRIID: 7, MRTitle: "Change", HeadBranch: "feature", BaseBranch: "main", State: "opened"})
	if !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
		t.Fatalf("UpsertTaskMR error = %v, want ErrTaskRepositoryPlacementChanged", err)
	}
	// A workspace without any registration cannot tell a deleted one apart.
	if _, err := store.db.Exec(`DELETE FROM repositories`); err != nil {
		t.Fatal(err)
	}
	_, err = (&Service{}).persistTaskMRLink(ctx, store, "ws-source", &TaskMR{TaskID: "task-1", RepositoryID: "repo-source",
		Host: "https://gitlab.com", ProjectPath: "acme/widgets", MRIID: 7, State: "opened"}, nil)
	if !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) || !errors.Is(err, ErrTaskMRNotFound) {
		t.Fatalf("persistTaskMRLink error = %v, want ErrTaskRepositoryPlacementChanged as ErrTaskMRNotFound", err)
	}
}

// A poll that found its watch invalid in the source must not remove the watch
// that the transfer has rebound.
func TestDeleteMRWatchKeepsReboundWatch(t *testing.T) {
	store, ctx := newTestStore(t), context.Background()
	watch := &MRWatch{SessionID: "session-1", TaskID: "task-1", RepositoryID: "repo-source", ProjectPath: "acme/widgets", MRIID: 7, Branch: "feature"}
	if err := store.CreateMRWatch(ctx, watch); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`UPDATE gitlab_mr_watches SET repository_id = 'repo-destination'`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		repositoryID string
		left         int
	}{{"repo-source", 1}, {"repo-destination", 0}} {
		if err := store.DeleteMRWatch(ctx, watch.ID, tc.repositoryID); err != nil {
			t.Fatal(err)
		}
		var left int
		if err := store.db.Get(&left, `SELECT COUNT(*) FROM gitlab_mr_watches`); err != nil || left != tc.left {
			t.Fatalf("watches after a delete for %s = %d, %v; want %d", tc.repositoryID, left, err, tc.left)
		}
	}
}
