package github

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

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
		"automation switch": func(ctx context.Context, store *Store) error {
			enabled := true
			_, err := store.UpdateTaskCIOptionsWithPRAutomation(ctx, "task-1", TaskCIOptionsPatch{}, []*TaskPR{pr()},
				TaskPRAutomationOptionsPatch{AutoFixEnabled: &enabled}, false)
			return err
		},
		"automation state": func(ctx context.Context, store *Store) error {
			return store.SetTaskPRObservedState(ctx, "task-1", "repo-source", 7, "open")
		},
		"fork CI approval": func(ctx context.Context, store *Store) error {
			_, err := store.ClaimForkCIApproval(ctx, ForkCIApprovalClaim{WorkspaceID: "ws-source", Owner: "acme", Repo: "widgets",
				RunID: 1, RunAttempt: 1, HeadSHA: "abc", TaskID: "task-1", RepositoryID: "repo-source", PRNumber: 7})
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
			if err := store.db.Get(&rows, `SELECT (SELECT COUNT(*) FROM github_pr_watches) + (SELECT COUNT(*) FROM github_task_prs)
				+ (SELECT COUNT(*) FROM github_task_pr_automation_options) + (SELECT COUNT(*) FROM github_task_ci_pr_state)
				+ (SELECT COUNT(*) FROM github_fork_ci_approval_claims)`); err != nil || rows != 0 {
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

const seedMovedTaskSQL = `INSERT INTO tasks (id, workspace_id) VALUES ('task-1', 'ws-source');
	INSERT INTO repositories (id, workspace_id) VALUES ('repo-source', 'ws-source'), ('repo-destination', 'ws-destination');
	INSERT INTO task_repositories (task_id, repository_id) VALUES ('task-1', 'repo-source')`

// moveTaskSQL is the part of a transfer that provider rows depend on.
var moveTaskSQL = []string{
	`UPDATE tasks SET workspace_id = 'ws-destination' WHERE id = 'task-1'`,
	`UPDATE task_repositories SET repository_id = 'repo-destination' WHERE task_id = 'task-1'`,
	`UPDATE github_pr_watches SET repository_id = 'repo-destination', workspace_id = 'ws-destination' WHERE task_id = 'task-1'`,
}

// A provider answer read with the source connection must not update the watch a
// move has rebound, even though the watch keeps its ID.
func TestTransferFenceDropsPollResultOfReboundWatch(t *testing.T) {
	pull := &PR{Number: 7, Title: "Change", RepoOwner: "acme", RepoName: "widgets", State: "open", HeadBranch: "feature", BaseBranch: "main"}
	for name, tc := range map[string]struct {
		number int
		apply  func(context.Context, *Service, *PRWatch) error
	}{
		"status": {7, func(ctx context.Context, service *Service, stale *PRWatch) error {
			status := &PRStatus{PR: pull, ChecksState: "success"}
			_, err := service.store.ApplyPRWatchResult(ctx, stale.ID, func(tx *sqlx.Tx, current *PRWatch) error {
				return service.applyPRWatchStatusResultTx(ctx, tx, current, stale, stale.TaskID, status, status,
					time.Now().UTC(), false, false, true, &prWatchStatusResultApplication{})
			})
			return err
		}},
		"discovered pull request": {0, func(ctx context.Context, service *Service, stale *PRWatch) error {
			_, err := service.store.ApplyPRWatchResult(ctx, stale.ID, func(tx *sqlx.Tx, current *PRWatch) error {
				return service.applyPRWatchDiscoveryResultTx(ctx, tx, current, stale, stale.TaskID, pull,
					time.Now().UTC(), &prWatchDiscoveryResultApplication{})
			})
			return err
		}},
		"no pull request found": {0, func(ctx context.Context, service *Service, stale *PRWatch) error {
			_, _, err := service.applyPRWatchDiscoveryResult(ctx, stale, nil, time.Now().UTC())
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			service, store, _ := setupSyncTest(t)
			if _, err := store.db.Exec(seedMovedTaskSQL); err != nil {
				t.Fatal(err)
			}
			watch := &PRWatch{TaskID: "task-1", RepositoryID: "repo-source", WorkspaceID: "ws-source",
				Owner: "acme", Repo: "widgets", PRNumber: tc.number, Branch: "feature"}
			if err := store.CreatePRWatch(ctx, watch); err != nil {
				t.Fatal(err)
			}
			stale, err := store.GetPRWatch(ctx, watch.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, statement := range moveTaskSQL {
				if _, err := store.db.Exec(statement); err != nil {
					t.Fatal(err)
				}
			}
			if err := tc.apply(ctx, service, stale); err != nil {
				t.Fatalf("apply stale result: %v", err)
			}
			after, err := store.GetPRWatch(ctx, watch.ID)
			if err != nil {
				t.Fatal(err)
			}
			var associations int
			if err := store.db.Get(&associations, `SELECT COUNT(*) FROM github_task_prs`); err != nil {
				t.Fatal(err)
			}
			if after.LastCheckedAt != nil || after.PRNumber != tc.number || associations != 0 {
				t.Fatalf("stale result changed the rebound watch: %+v, associations %d", after, associations)
			}
		})
	}
}

// A resume that read the retired watch before a move must not write the source
// binding back.
func TestPostgresTransferFenceResumesReboundWatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := testutil.PostgresDSNFromEnv(t)
	db := testutil.OpenIsolatedPostgres(t, dsn)
	if _, err := db.Exec(`CREATE TABLE workspaces (id TEXT PRIMARY KEY);
		` + placementTablesSQL + `CREATE TABLE tasks (id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, archived_at TIMESTAMPTZ);
		` + seedMovedTaskSQL); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(db, db)
	if err != nil {
		t.Fatal(err)
	}
	watch := &PRWatch{TaskID: "task-1", RepositoryID: "repo-source", WorkspaceID: "ws-source",
		Owner: "acme", Repo: "widgets", PRNumber: 7, Branch: "feature"}
	if err := store.CreatePRWatch(ctx, watch); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RetirePRWatch(ctx, watch.ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := db.GetContext(ctx, &schema, `SELECT current_schema()`); err != nil {
		t.Fatal(err)
	}
	scoped := testutil.PostgresDSNWithSearchPath(t, dsn, schema)
	mover := openPRWatchRetirementPostgresConnection(t, scoped)
	workerDB := openPRWatchRetirementPostgresConnection(t, scoped)
	worker, err := NewStore(workerDB, workerDB)
	if err != nil {
		t.Fatal(err)
	}
	var workerPID int
	if err := workerDB.GetContext(ctx, &workerPID, `SELECT pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	move, err := mover.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = move.Rollback() }()
	for _, statement := range moveTaskSQL {
		if _, err := move.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	type outcome struct {
		watch *PRWatch
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		resumed, err := worker.ResumePRWatch(ctx, watch.ID, time.Now().UTC())
		done <- outcome{resumed, err}
	}()
	for waiting := false; !waiting; {
		if err := db.GetContext(ctx, &waiting, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE pid = $1 AND wait_event_type = 'Lock')`, workerPID); err != nil {
			t.Fatalf("resume never waited for the move: %v", err)
		}
	}
	if err := move.Commit(); err != nil {
		t.Fatal(err)
	}
	result := <-done
	if result.err != nil || result.watch == nil {
		t.Fatalf("ResumePRWatch = %+v, %v", result.watch, result.err)
	}
	if result.watch.RepositoryID != "repo-destination" || result.watch.WorkspaceID != "ws-destination" {
		t.Fatalf("resumed watch binding = %s in %s, want the destination", result.watch.RepositoryID, result.watch.WorkspaceID)
	}
}
