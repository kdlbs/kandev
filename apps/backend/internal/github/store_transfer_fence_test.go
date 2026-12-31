package github

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/logger"
	taskmodels "github.com/kandev/kandev/internal/task/models"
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
		"watch of a workspace read before the repository": func(ctx context.Context, store *Store) error {
			err := store.CreatePRWatch(ctx, &PRWatch{TaskID: "task-1", RepositoryID: "repo-destination", WorkspaceID: "ws-source",
				Owner: "acme", Repo: "widgets", PRNumber: 7, Branch: "feature"})
			if _, resetErr := store.db.Exec(`UPDATE repositories SET workspace_id = 'ws-source' WHERE id = 'repo-destination'`); resetErr != nil {
				return resetErr
			}
			return err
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
		"automation prompt": func(ctx context.Context, store *Store) error {
			prompt := "Fix it"
			_, err := store.UpdateTaskCIOptions(ctx, "task-1", TaskCIOptionsPatch{expectedWorkspaceID: "ws-source", AutoFixPromptOverride: &prompt})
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

// A resume authorized for the source must neither write the source binding back
// nor start a new lifetime in the destination.
func TestPostgresTransferFenceRefusesResumeOfReboundWatch(t *testing.T) {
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
	if _, err := store.RetirePRWatch(ctx, watch, time.Now().UTC()); err != nil {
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
		resumed, err := worker.ResumePRWatch(ctx, watch, time.Now().UTC())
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
	if !errors.Is(result.err, repoerrors.ErrTaskRepositoryPlacementChanged) {
		t.Fatalf("ResumePRWatch = %+v, %v; want ErrTaskRepositoryPlacementChanged", result.watch, result.err)
	}
	after, err := store.GetPRWatch(ctx, watch.ID)
	if err != nil || after == nil || after.RetiredAt == nil || after.RepositoryID != "repo-destination" || after.WorkspaceID != "ws-destination" {
		t.Fatalf("rebound watch = %+v, %v; want it retired in the destination", after, err)
	}
}

// A status fetched for an unwatched pull request must not land on the
// association after a move has rebound it.
func TestTransferFenceRejectsStaleTaskPRUpdate(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	if _, err := store.db.Exec(seedMovedTaskSQL); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateTaskPR(ctx, &TaskPR{TaskID: "task-1", RepositoryID: "repo-source", WorkspaceID: "ws-source",
		Owner: "acme", Repo: "widgets", PRNumber: 7, PRTitle: "Before", HeadBranch: "feature", BaseBranch: "main",
		State: "open", CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	stale, err := store.GetTaskPR(ctx, "task-1")
	if err != nil || stale == nil {
		t.Fatalf("GetTaskPR = %+v, %v", stale, err)
	}
	stale.PRTitle = "Read with the source connection"
	for _, statement := range append(moveTaskSQL,
		`UPDATE github_task_prs SET repository_id = 'repo-destination', workspace_id = 'ws-destination' WHERE task_id = 'task-1'`) {
		if _, err := store.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.UpdateTaskPR(ctx, stale); !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
		t.Fatalf("UpdateTaskPR error = %v, want ErrTaskRepositoryPlacementChanged", err)
	}
	after, err := store.GetTaskPR(ctx, "task-1")
	if err != nil || after.PRTitle != "Before" {
		t.Fatalf("rebound association = %+v, %v; want it unchanged", after, err)
	}
}

// Writers of one task take its row before any narrower lock. A second order
// would let PostgreSQL abort one of two ordinary writes.
func TestPostgresTransferFenceLocksTaskFirst(t *testing.T) {
	enabled := true
	for name, tc := range map[string]struct {
		// held counts the narrower locks a writer needs to find its task.
		held  int
		write func(context.Context, *Store) error
	}{
		"create watch": {0, func(ctx context.Context, store *Store) error {
			return store.CreatePRWatch(ctx, &PRWatch{TaskID: "task-1", RepositoryID: "repo-source", WorkspaceID: "ws-source",
				Owner: "acme", Repo: "widgets", PRNumber: 7, Branch: "feature"})
		}},
		"result of a group member's watch": {1, func(ctx context.Context, store *Store) error {
			watch, err := store.GetPRWatch(ctx, "member-watch")
			if err != nil {
				return err
			}
			issues := newMultiTaskIssueStore()
			issues.addTask(&taskmodels.Task{ID: "task-1", WorkspaceID: "ws-source"}, "repo-source")
			service := NewService(nil, "", nil, store, nil, logger.Default())
			service.SetTaskIssueStore(issues)
			service.SetWorkspaceGroupOwnerResolver(&fakeWorkspaceGroupOwnerResolver{ownerTaskID: "task-1"})
			_, _, err = service.applyPRWatchDiscoveryResult(ctx, watch, nil, time.Now().UTC())
			return err
		}},
		"automation switch": {0, func(ctx context.Context, store *Store) error {
			_, err := store.UpdateTaskCIOptionsWithPRAutomation(ctx, "task-1", TaskCIOptionsPatch{},
				[]*TaskPR{{RepositoryID: "repo-source", PRNumber: 7}}, TaskPRAutomationOptionsPatch{AutoFixEnabled: &enabled}, false)
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			dsn := testutil.PostgresDSNFromEnv(t)
			db := testutil.OpenIsolatedPostgres(t, dsn)
			if _, err := db.Exec(`CREATE TABLE workspaces (id TEXT PRIMARY KEY);
				` + placementTablesSQL + `CREATE TABLE tasks (id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, archived_at TIMESTAMPTZ);
				` + seedMovedTaskSQL); err != nil {
				t.Fatal(err)
			}
			if _, err := NewStore(db, db); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO github_task_ci_options (task_id, created_at, updated_at) VALUES ('task-1', now(), now())`); err != nil {
				t.Fatal(err)
			}
			var schema string
			if err := db.GetContext(ctx, &schema, `SELECT current_schema()`); err != nil {
				t.Fatal(err)
			}
			writerDB := openPRWatchRetirementPostgresConnection(t, testutil.PostgresDSNWithSearchPath(t, dsn, schema))
			writer, err := NewStore(writerDB, writerDB)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO tasks (id, workspace_id) VALUES ('task-member', 'ws-source')`); err != nil {
				t.Fatal(err)
			}
			if err := writer.CreatePRWatch(ctx, &PRWatch{ID: "member-watch", TaskID: "task-member", SessionID: "session-member",
				RepositoryID: "repo-source", WorkspaceID: "ws-source", Owner: "acme", Repo: "widgets", Branch: "feature"}); err != nil {
				t.Fatal(err)
			}
			var pid int
			if err := writerDB.GetContext(ctx, &pid, `SELECT pg_backend_pid()`); err != nil {
				t.Fatal(err)
			}
			holder, err := db.BeginTxx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = holder.Rollback() }()
			if _, err := holder.ExecContext(ctx, `SELECT id FROM tasks WHERE id = 'task-1' FOR UPDATE`); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- tc.write(ctx, writer) }()
			for waiting := false; !waiting; {
				select {
				case err := <-done:
					t.Fatalf("writer finished without the task lock: %v", err)
				default:
				}
				if err := holder.GetContext(ctx, &waiting, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
					WHERE pid = $1 AND wait_event_type = 'Lock')`, pid); err != nil {
					t.Fatalf("writer never waited for the task: %v", err)
				}
			}
			var held int
			if err := holder.GetContext(ctx, &held, `SELECT COUNT(*) FROM pg_locks l LEFT JOIN pg_class c ON c.oid = l.relation
				WHERE l.pid = $1 AND l.granted AND (l.locktype = 'advisory' OR (c.relname LIKE 'github_%' AND l.mode = 'RowExclusiveLock'))`, pid); err != nil {
				t.Fatal(err)
			}
			if held != tc.held {
				t.Fatalf("writer holds %d narrower locks while waiting for the task, want %d", held, tc.held)
			}
			if err := holder.Rollback(); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatalf("write after the task was released: %v", err)
			}
		})
	}
}

// Provider work that was authorized or answered in the source workspace must
// not change the rows a move has rebound, even though they keep their IDs.
func TestTransferFenceIgnoresProviderWorkOfSourceWorkspace(t *testing.T) {
	ctx := context.Background()
	service, store, _ := setupSyncTest(t)
	if _, err := store.db.Exec(seedMovedTaskSQL); err != nil {
		t.Fatal(err)
	}
	watch := &PRWatch{TaskID: "task-1", RepositoryID: "repo-source", WorkspaceID: "ws-source", Owner: "acme", Repo: "widgets", Branch: "feature"}
	if err := store.CreatePRWatch(ctx, watch); err != nil {
		t.Fatal(err)
	}
	observedAt := time.Now().UTC()
	if err := store.CreateTaskPR(ctx, &TaskPR{TaskID: "task-1", RepositoryID: "repo-source", WorkspaceID: "ws-source",
		Owner: "acme", Repo: "widgets", PRNumber: 7, PRTitle: "Before", HeadBranch: "feature", BaseBranch: "main", HeadSHA: "abc",
		State: "open", CreatedAt: observedAt, InboxEvidence: &InboxEvidence{BaseSHA: "b", IdentityObservedAt: observedAt,
			Reviews: &InboxEvidenceGroup{HeadSHA: "abc", ObservedAt: observedAt, RequestedReviewCount: intPtr(1)}}}); err != nil {
		t.Fatal(err)
	}
	stale, err := store.GetTaskPR(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range append(moveTaskSQL,
		`UPDATE github_task_prs SET repository_id = 'repo-destination', workspace_id = 'ws-destination', github_host = 'unused.example' WHERE task_id = 'task-1'`) {
		if _, err := store.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	before, err := store.GetTaskPR(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	status := &PRStatus{PR: &PR{Number: 7, Title: "Read in the source workspace", RepoOwner: "acme", RepoName: "widgets",
		State: "open", HeadBranch: "feature", BaseBranch: "main", HeadSHA: "abc", ObservedAt: observedAt}}
	if err := service.syncTaskPRFromWorkspace(ctx, "ws-source", "task-1", status); err != nil {
		t.Fatalf("sync status of the source workspace: %v", err)
	}
	if _, changed, err := store.MarkTaskPRInboxEvidenceStale(ctx, stale, "", "", observedAt.Add(time.Minute)); err != nil || changed {
		t.Fatalf("MarkTaskPRInboxEvidenceStale changed = %v, %v; want no change", changed, err)
	}
	if detached, changed, err := store.DetachTaskPR(ctx, stale); err != nil || changed || detached != nil {
		t.Fatalf("DetachTaskPR = %+v, %v, %v; want a missing association", detached, changed, err)
	}
	if err := store.UpdatePRWatchBranchIfSearching(ctx, watch, "read-in-source"); err != nil {
		t.Fatalf("UpdatePRWatchBranchIfSearching: %v", err)
	}
	if err := store.UpdatePRWatchRepository(ctx, watch, "other", "source"); err != nil {
		t.Fatalf("UpdatePRWatchRepository: %v", err)
	}
	after, err := store.GetTaskPR(ctx, "task-1")
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Fatalf("association = %+v, %v; want %+v", after, err, before)
	}
	rebound, err := store.GetPRWatch(ctx, watch.ID)
	if err != nil || rebound == nil || rebound.Branch != "feature" || rebound.Owner != "acme" {
		t.Fatalf("watch = %+v, %v; want its branch and repository unchanged", rebound, err)
	}
}
