package gitlab

import (
	"context"
	"errors"
	"testing"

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
			if err := store.db.Get(&rows, `SELECT (SELECT COUNT(*) FROM gitlab_mr_watches) + (SELECT COUNT(*) FROM gitlab_task_mrs)`); err != nil || rows != 0 {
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
