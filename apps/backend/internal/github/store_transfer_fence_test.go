package github

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/testutil"
)

// placementTablesSQL creates the task-owned tables that every write of a
// repository reference checks.
const placementTablesSQL = `CREATE TABLE IF NOT EXISTS repositories (id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL DEFAULT '');
	CREATE TABLE IF NOT EXISTS task_repositories (task_id TEXT NOT NULL, repository_id TEXT NOT NULL,
		position INTEGER NOT NULL DEFAULT 0);
	`

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8

func TestTransferFenceRejectsStalePRWatchWrites(t *testing.T) {
	runTransferFencePRScenario(t, newTestStore)
}

func TestPostgresTransferFenceRejectsStalePRWatchWrites(t *testing.T) {
	testutil.PostgresDSNFromEnv(t)
	runTransferFencePRScenario(t, func(t *testing.T) *Store {
		db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
		if _, err := db.Exec(`CREATE TABLE workspaces (id TEXT PRIMARY KEY);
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

// A provider refresh prepared before a move names the source repository. It
// must not add a second row next to the one the move rebound.
func runTransferFencePRScenario(t *testing.T, newStore func(*testing.T) *Store) {
	t.Helper()
	pr := func() *TaskPR {
		return &TaskPR{TaskID: "task-1", RepositoryID: "repo-source", WorkspaceID: "ws-source", Owner: "acme", Repo: "widgets",
			PRNumber: 7, PRURL: "https://github.com/acme/widgets/pull/7", PRTitle: "Change", HeadBranch: "feature",
			BaseBranch: "main", State: "open", CreatedAt: time.Now().UTC()}
	}
	for name, write := range map[string]func(context.Context, *Store) error{
		"watch": func(ctx context.Context, store *Store) error {
			return store.CreatePRWatch(ctx, &PRWatch{TaskID: "task-1", RepositoryID: "repo-source", WorkspaceID: "ws-source",
				Owner: "acme", Repo: "widgets", PRNumber: 7, Branch: "feature"})
		},
		"association": func(ctx context.Context, store *Store) error { return store.CreateTaskPR(ctx, pr()) },
		"observation": func(ctx context.Context, store *Store) error {
			_, _, err := store.CreateTaskPRObservation(ctx, pr())
			return err
		},
		"refresh": func(ctx context.Context, store *Store) error {
			_, err := store.ReplaceTaskPR(ctx, pr(), &PRStatus{})
			return err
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
			if err := store.db.Get(&rows, `SELECT (SELECT COUNT(*) FROM github_pr_watches) + (SELECT COUNT(*) FROM github_task_prs)`); err != nil || rows != 0 {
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
