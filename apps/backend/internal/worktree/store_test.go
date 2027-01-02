package worktree

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	dbutil "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/recoveryclaim"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// newTestStore opens a SQLite DB with the task repository schema (which owns
// the task_environment_repos tables the store reads and writes) and
// constructs a *SQLiteStore on it.
func newTestStore(t *testing.T) *SQLiteStore {
	t.Helper()
	dbConn, err := dbutil.OpenSQLite(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })

	if _, err := tasksqlite.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("init task schema: %v", err)
	}
	store, err := NewSQLiteStore(db, db)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return store
}

// seedSessionWithEnvironment creates a task, an environment, and a session
// linked to that environment so worktree records can be persisted.
func (s *SQLiteStore) seedSessionWithEnvironment(t *testing.T, sessionID, taskID string) {
	t.Helper()
	ctx := context.Background()
	envID := "env-" + sessionID
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO tasks (id, workspace_id, title, created_at, updated_at)
		VALUES (?, 'workspace', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, taskID, taskID); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO task_environments (id, task_id, executor_type, status, workspace_path, created_at, updated_at)
		VALUES (?, ?, 'worktree', 'ready', '/tmp/' || ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, envID, taskID, taskID); err != nil {
		t.Fatalf("seed environment: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO task_sessions (id, task_id, state, task_environment_id, started_at, updated_at)
		VALUES (?, ?, 'COMPLETED', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, sessionID, taskID, envID); err != nil {
		t.Fatalf("seed session: %v", err)
	}
}

func TestSQLiteStore_ReinitializesSchema(t *testing.T) {
	dbConn, err := dbutil.OpenSQLite(filepath.Join(t.TempDir(), "worktree-replay.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })

	if _, err := tasksqlite.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("first task schema init: %v", err)
	}
	if _, err := NewSQLiteStore(db, db); err != nil {
		t.Fatalf("first worktree schema init: %v", err)
	}
	if _, err := tasksqlite.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("second task schema init: %v", err)
	}
	if _, err := NewSQLiteStore(db, db); err != nil {
		t.Fatalf("second worktree schema init: %v", err)
	}
}

func TestSQLiteStore_ProjectsStableTaskDirName(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	store.seedSessionWithEnvironment(t, "session-stable-root", "task-current-owner")
	if _, err := store.db.ExecContext(ctx, `
		UPDATE task_environments
		SET task_dir_name = ?
		WHERE id = ?
	`, "original-task-root_abc", "env-session-stable-root"); err != nil {
		t.Fatalf("set task directory name: %v", err)
	}

	wt := &Worktree{
		ID:              "wt-stable-root",
		SessionID:       "session-stable-root",
		RepositoryID:    "repo-stable-root",
		Path:            "/tmp/stable-root/repo",
		Branch:          "feature/stable-root",
		SourceClonePath: "/managed/workspaces/workspace-1/github/acme/repo",
		SourceCommonDir: "/managed/workspaces/workspace-1/github/acme/repo/.git",
		Status:          StatusActive,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}
	if err := store.CreateWorktree(ctx, wt); err != nil {
		t.Fatalf("create worktree: %v", err)
	}

	got, err := store.GetWorktreeByID(ctx, wt.ID)
	if err != nil {
		t.Fatalf("get worktree: %v", err)
	}
	if got == nil {
		t.Fatal("get worktree returned nil")
	}
	if got.TaskDirName != "original-task-root_abc" {
		t.Fatalf("TaskDirName = %q, want original-task-root_abc", got.TaskDirName)
	}
	if got.SourceClonePath != wt.SourceClonePath || got.SourceCommonDir != wt.SourceCommonDir {
		t.Fatalf("source clone identity = (%q, %q), want (%q, %q)", got.SourceClonePath, got.SourceCommonDir, wt.SourceClonePath, wt.SourceCommonDir)
	}
}

func TestSQLiteStore_ReadRecoverySelectionSnapshotIncludesCompleteActiveInventory(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	store.seedSessionWithEnvironment(t, "session-recovery-selection", "task-recovery-selection")
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO workspaces (id, name, created_at, updated_at)
		VALUES ('workspace', 'Workspace', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO repositories (
			id, workspace_id, name, source_type, local_path, provider, provider_host,
			provider_owner, provider_name, remote_url, created_at, updated_at
		) VALUES
			('repo-selection-a', 'workspace', 'widget-a', 'github', '/repos/widget-a', 'github', 'github.com', 'acme', 'widget-a', 'https://github.com/acme/widget-a.git', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
			('repo-selection-b', 'workspace', 'widget-b', 'local', '/repos/widget-b', '', '', '', '', '', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`); err != nil {
		t.Fatalf("seed repositories: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO task_environment_repos (
			id, task_environment_id, repository_id, branch_slug, worktree_id, worktree_path,
			worktree_branch, worktree_source_clone_path, worktree_source_common_dir,
			position, status, created_at, updated_at
		) VALUES
			('slot-selection-a', 'env-session-recovery-selection', 'repo-selection-a', 'main', 'wt-selection-a', '/tasks/widget-a', 'feature/a', '/repos/old-a', '/repos/old-a/.git', 0, 'active', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
			('slot-selection-b', 'env-session-recovery-selection', 'repo-selection-b', 'main', '', '', '', '', '', 1, '', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
			('slot-selection-deleted', 'env-session-recovery-selection', 'repo-selection-b', 'deleted', 'wt-deleted', '/tasks/deleted', 'feature/deleted', '', '', 2, 'deleted', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`); err != nil {
		t.Fatalf("seed environment inventory: %v", err)
	}

	expected := models.WorkspaceRecoverySelectionSnapshot{
		TaskID: "task-recovery-selection", SessionID: "session-recovery-selection",
		SessionPersisted: true, SessionTaskEnvironmentID: "env-session-recovery-selection",
		TaskEnvironmentID: "env-session-recovery-selection",
	}
	snapshot, err := store.ReadRecoverySelectionSnapshot(ctx, expected)
	if err != nil {
		t.Fatalf("read selected inventory: %v", err)
	}
	if snapshot.TaskID != "task-recovery-selection" || snapshot.SessionID != "session-recovery-selection" || !snapshot.SessionPersisted ||
		snapshot.SessionTaskEnvironmentID != "env-session-recovery-selection" ||
		snapshot.TaskEnvironmentID != "env-session-recovery-selection" || snapshot.OwnershipGeneration != 1 {
		t.Fatalf("selection identity = %+v", snapshot)
	}
	if len(snapshot.Slots) != 2 {
		t.Fatalf("active slot count = %d, want 2 including unmaterialized sibling", len(snapshot.Slots))
	}
	if snapshot.Slots[0].EnvironmentRepoID != "slot-selection-a" ||
		snapshot.Slots[0].WorktreeID != "wt-selection-a" || snapshot.Slots[0].RepositoryLocalPath != "/repos/widget-a" ||
		!snapshot.Slots[0].RepositoryPresent {
		t.Fatalf("materialized slot identity = %+v", snapshot.Slots[0])
	}
	if snapshot.Slots[1].EnvironmentRepoID != "slot-selection-b" || snapshot.Slots[1].WorktreeID != "" ||
		snapshot.Slots[1].RepositoryLocalPath != "/repos/widget-b" || !snapshot.Slots[1].RepositoryPresent ||
		snapshot.Slots[1].Status != "active" {
		t.Fatalf("unmaterialized active slot identity = %+v", snapshot.Slots[1])
	}
}

func TestSQLiteStore_ReadRecoverySelectionSnapshotTracksProspectiveSessionAbsence(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	store.seedSessionWithEnvironment(t, "session-existing", "task-prospective-session")
	expected := models.WorkspaceRecoverySelectionSnapshot{
		TaskID: "task-prospective-session", SessionID: "session-prospective",
		SessionTaskEnvironmentID: "env-session-existing", TaskEnvironmentID: "env-session-existing",
	}
	before, err := store.ReadRecoverySelectionSnapshot(ctx, expected)
	if err != nil {
		t.Fatalf("read absent prospective session: %v", err)
	}
	if before.SessionPersisted || before.SessionID != expected.SessionID ||
		before.SessionTaskEnvironmentID != expected.SessionTaskEnvironmentID {
		t.Fatalf("prospective session snapshot = %+v, want selected session absent", before)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO task_sessions (id, task_id, state, task_environment_id, started_at, updated_at)
		VALUES (?, ?, 'CREATED', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, expected.SessionID, expected.TaskID, expected.TaskEnvironmentID); err != nil {
		t.Fatalf("insert prospective session: %v", err)
	}
	after, err := store.ReadRecoverySelectionSnapshot(ctx, expected)
	if err != nil {
		t.Fatalf("read newly persisted session: %v", err)
	}
	if !after.SessionPersisted || before.Equal(after) {
		t.Fatalf("newly persisted session was not detected: before=%+v after=%+v", before, after)
	}
}

func TestSQLiteStore_CreateWorktreeRejectsReboundEnvironment(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	store.seedSessionWithEnvironment(t, "session-rebound", "task-original")
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO tasks (id, workspace_id, title, created_at, updated_at)
		VALUES ('task-rebound', 'workspace', 'Rebound', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`); err != nil {
		t.Fatalf("seed rebound task: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO task_environments (id, task_id, executor_type, status, workspace_path, created_at, updated_at)
		VALUES ('env-rebound', 'task-rebound', 'worktree', 'ready', '/tmp/rebound', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`); err != nil {
		t.Fatalf("seed rebound environment: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		UPDATE task_sessions SET task_environment_id = 'env-rebound' WHERE id = 'session-rebound'
	`); err != nil {
		t.Fatalf("rebind session: %v", err)
	}

	wt := &Worktree{
		ID:                "wt-rebound",
		SessionID:         "session-rebound",
		TaskEnvironmentID: "env-session-rebound",
		RepositoryID:      "repo-rebound",
		BranchSlug:        "branch-rebound",
		Path:              "/tmp/rebound/repo",
		Branch:            "feature/rebound",
		Status:            StatusActive,
	}
	if err := store.CreateWorktree(ctx, wt); !errors.Is(err, models.ErrWorkspaceReuseUnsafe) {
		t.Fatalf("CreateWorktree rebound error = %v, want ErrWorkspaceReuseUnsafe", err)
	}
	var count int
	if err := store.db.GetContext(ctx, &count, `SELECT COUNT(*) FROM task_environment_repos WHERE worktree_id = 'wt-rebound'`); err != nil {
		t.Fatalf("count rebound inventory: %v", err)
	}
	if count != 0 {
		t.Fatalf("rebound worktree inventory rows = %d, want 0", count)
	}
}

func TestSQLiteStore_CompareAndSwapWorktree(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	store.seedSessionWithEnvironment(t, "session-cas", "task-cas")
	expected := &Worktree{
		ID:           "wt-cas-original",
		SessionID:    "session-cas",
		RepositoryID: "repo-cas",
		BranchSlug:   "main",
		Path:         "/tmp/cas-original",
		Branch:       "feature/cas",
		Status:       StatusActive,
	}
	if err := store.CreateWorktree(ctx, expected); err != nil {
		t.Fatalf("create worktree: %v", err)
	}

	replacement := *expected
	replacement.ID = "wt-cas-replacement"
	replacement.Path = "/tmp/cas-replacement"
	replacement.Branch = "feature/cas-recovered"
	replacement.UpdatedAt = time.Now().UTC().Add(time.Second)
	swapped, err := store.CompareAndSwapWorktree(ctx, expected, &replacement)
	if err != nil {
		t.Fatalf("compare-and-swap: %v", err)
	}
	if !swapped {
		t.Fatal("compare-and-swap rejected the unchanged durable row")
	}

	current, err := store.GetWorktreeByID(ctx, replacement.ID)
	if err != nil {
		t.Fatalf("load replacement: %v", err)
	}
	if current == nil || current.Path != replacement.Path || current.Branch != replacement.Branch {
		t.Fatalf("replacement = %+v, want path %q and branch %q", current, replacement.Path, replacement.Branch)
	}
	if swapped, err := store.CompareAndSwapWorktree(ctx, expected, &replacement); err != nil {
		t.Fatalf("stale compare-and-swap: %v", err)
	} else if swapped {
		t.Fatal("stale compare-and-swap unexpectedly succeeded")
	}
}

func TestSQLiteStore_CompareAndSwapWorktreeWithRecoveryClaim(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	store.seedSessionWithEnvironment(t, "session-guarded-cas", "task-guarded-cas")
	expected := &Worktree{
		ID:                "wt-guarded-cas-original",
		SessionID:         "session-guarded-cas",
		RepositoryID:      "repo-guarded-cas",
		BranchSlug:        "main",
		Path:              "/tmp/guarded-cas-original",
		Branch:            "feature/guarded-cas",
		TaskEnvironmentID: "env-session-guarded-cas",
		Status:            StatusActive,
	}
	if err := store.CreateWorktree(ctx, expected); err != nil {
		t.Fatalf("create worktree: %v", err)
	}

	claim, err := store.AcquireTaskEnvironmentRecoveryClaim(ctx, models.TaskEnvironmentRecoveryClaimRequest{
		TaskEnvironmentID:   expected.TaskEnvironmentID,
		OwnerTaskID:         "task-guarded-cas",
		OwnershipGeneration: 1,
		SessionID:           "session-guarded-cas-recovery",
		OperationID:         "operation-guarded-cas",
		ExecutorType:        string(models.ExecutorTypeWorktree),
	})
	if err != nil {
		t.Fatalf("acquire recovery claim: %v", err)
	}
	defer func() { _ = store.ReleaseTaskEnvironmentRecoveryClaim(ctx, claim) }()

	replacement := *expected
	replacement.ID = "wt-guarded-cas-replacement"
	replacement.Path = "/tmp/guarded-cas-replacement"
	replacement.Branch = "feature/guarded-cas-recovered"
	replacement.UpdatedAt = time.Now().UTC().Add(time.Second)
	swapped, err := store.CompareAndSwapWorktreeWithRecoveryClaim(ctx, expected, &replacement, claim)
	if err != nil {
		t.Fatalf("guarded compare-and-swap: %v", err)
	}
	if !swapped {
		t.Fatal("guarded compare-and-swap rejected the current durable row")
	}

	staleClaim := *claim
	staleClaim.OwnershipGeneration++
	if _, err := store.CompareAndSwapWorktreeWithRecoveryClaim(ctx, &replacement, expected, &staleClaim); !errors.Is(err, recoveryclaim.ErrClaimMismatch) {
		t.Fatalf("stale guarded compare-and-swap error = %v, want ErrClaimMismatch", err)
	}
	current, err := store.GetWorktreeByID(ctx, replacement.ID)
	if err != nil {
		t.Fatalf("load replacement: %v", err)
	}
	if current == nil || current.Path != replacement.Path || current.Branch != replacement.Branch {
		t.Fatalf("replacement after stale publication = %+v, want path %q and branch %q", current, replacement.Path, replacement.Branch)
	}
}

func TestSQLiteStore_ListActiveWorktreePaths(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	now := time.Now().UTC()

	mustCreate := func(sessionID, taskID string, wt *Worktree) {
		t.Helper()
		store.seedSessionWithEnvironment(t, sessionID, taskID)
		if err := store.CreateWorktree(ctx, wt); err != nil {
			t.Fatalf("create %s: %v", wt.ID, err)
		}
	}

	// Active worktree with a real path — should appear.
	mustCreate("sess-1", "task-1", &Worktree{
		ID:           "wt-active-1",
		SessionID:    "sess-1",
		RepositoryID: "repo-1",
		Path:         "/tmp/kandev/tasks/task1/repoA",
		Branch:       "feature/task1",
		Status:       StatusActive,
		CreatedAt:    now, UpdatedAt: now,
	})

	// Active worktree with empty path — must be filtered out (the GC
	// can't act on an empty path anyway, and the SQL guard prevents
	// accidental wildcard matches).
	mustCreate("sess-2", "task-2", &Worktree{
		ID:           "wt-active-empty",
		SessionID:    "sess-2",
		RepositoryID: "repo-2",
		Path:         "",
		Branch:       "feature/task2",
		Status:       StatusActive,
		CreatedAt:    now, UpdatedAt: now,
	})

	// "Deleted" status worktree — must be filtered out.
	deletedAt := now
	mustCreate("sess-3", "task-3", &Worktree{
		ID:           "wt-deleted",
		SessionID:    "sess-3",
		RepositoryID: "repo-3",
		Path:         "/tmp/kandev/tasks/task3/repoA",
		Branch:       "feature/task3",
		Status:       "deleted",
		CreatedAt:    now, UpdatedAt: now,
		DeletedAt: &deletedAt,
	})

	// Second active worktree to confirm ordering doesn't matter.
	mustCreate("sess-4", "task-4", &Worktree{
		ID:           "wt-active-2",
		SessionID:    "sess-4",
		RepositoryID: "repo-4",
		Path:         "/tmp/kandev/tasks/task4/repoB",
		Branch:       "feature/task4",
		Status:       StatusActive,
		CreatedAt:    now, UpdatedAt: now,
	})

	got, err := store.ListActiveWorktreePaths(ctx)
	if err != nil {
		t.Fatalf("list paths: %v", err)
	}
	sort.Strings(got)

	want := []string{
		"/tmp/kandev/tasks/task1/repoA",
		"/tmp/kandev/tasks/task4/repoB",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSQLiteStore_CountWorktreeBranchOwnersCountsPhysicalRepositoryClaimants(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	repoPath := filepath.Join(t.TempDir(), "repo")

	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO workspaces (id, name, created_at, updated_at)
		VALUES ('workspace', 'workspace', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	for _, repoID := range []string{"repo-owner-a", "repo-owner-b"} {
		if _, err := store.db.ExecContext(ctx, `
			INSERT INTO repositories (
				id, workspace_id, name, local_path, created_at, updated_at
			) VALUES (?, 'workspace', ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		`, repoID, repoID, repoPath); err != nil {
			t.Fatalf("seed repository %s: %v", repoID, err)
		}
	}
	for _, seed := range []struct {
		sessionID string
		taskID    string
		repoID    string
		wtID      string
	}{
		{"session-claimant-a", "task-claimant-a", "repo-owner-a", "wt-claimant-a"},
		{"session-claimant-b", "task-claimant-b", "repo-owner-b", "wt-claimant-b"},
	} {
		store.seedSessionWithEnvironment(t, seed.sessionID, seed.taskID)
		if err := store.CreateWorktree(ctx, &Worktree{
			ID:             seed.wtID,
			SessionID:      seed.sessionID,
			RepositoryID:   seed.repoID,
			RepositoryPath: repoPath,
			Path:           filepath.Join(t.TempDir(), seed.wtID),
			Branch:         "feature/shared",
			BranchOwner:    BranchOwnerManaged,
			IntegrationRef: "main",
			Status:         StatusDeleted,
			CreatedAt:      now,
			UpdatedAt:      now,
			DeletedAt:      &now,
		}); err != nil {
			t.Fatalf("create %s: %v", seed.wtID, err)
		}
	}

	got, err := store.CountWorktreeBranchOwners(ctx, repoPath, "feature/shared")
	if err != nil {
		t.Fatalf("count branch owners: %v", err)
	}
	if got != 2 {
		t.Fatalf("branch owners = %d, want 2", got)
	}
}

func TestSQLiteStore_IgnoresInventoryOnlyRows(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	store.seedSessionWithEnvironment(t, "session-inventory", "task-inventory")

	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO task_environment_repos (
			id, task_environment_id, repository_id, branch_slug,
			worktree_id, worktree_path, worktree_branch, position,
			status, created_at, updated_at
		) VALUES (?, ?, ?, ?, '', ?, '', 0, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, "env-repo-inventory", "env-session-inventory", "repo-inventory", "main", "/tmp/source-checkout", StatusActive); err != nil {
		t.Fatalf("insert inventory-only row: %v", err)
	}

	physical := &Worktree{
		ID:              "wt-physical",
		SessionID:       "session-inventory",
		RepositoryID:    "repo-physical",
		SourceClonePath: "/managed/source/repo",
		SourceCommonDir: "/managed/source/repo/.git",
		Path:            "/tmp/physical-worktree",
		Branch:          "feature/task",
		Status:          StatusActive,
	}
	if err := store.CreateWorktree(ctx, physical); err != nil {
		t.Fatalf("create physical worktree: %v", err)
	}

	byTask, err := store.GetWorktreesByTaskID(ctx, "task-inventory")
	if err != nil {
		t.Fatalf("get worktrees by task: %v", err)
	}
	if len(byTask) != 1 || byTask[0].ID != physical.ID {
		t.Fatalf("task worktrees = %+v, want only %q", byTask, physical.ID)
	}
	if byTask[0].SourceClonePath != physical.SourceClonePath || byTask[0].SourceCommonDir != physical.SourceCommonDir {
		t.Fatalf("task worktree source identity = (%q, %q), want (%q, %q)",
			byTask[0].SourceClonePath, byTask[0].SourceCommonDir, physical.SourceClonePath, physical.SourceCommonDir)
	}

	paths, err := store.ListActiveWorktreePaths(ctx)
	if err != nil {
		t.Fatalf("list active worktree paths: %v", err)
	}
	if len(paths) != 1 || paths[0] != physical.Path {
		t.Fatalf("active worktree paths = %v, want only %q", paths, physical.Path)
	}
}

func TestSQLiteStore_ListBranchHistoryByTaskIDIncludesDeletedWorktrees(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	store.seedSessionWithEnvironment(t, "session-branch-history", "task-branch-history")
	deletedAt := time.Now().UTC()
	if err := store.CreateWorktree(ctx, &Worktree{
		ID:             "wt-branch-history-deleted",
		SessionID:      "session-branch-history",
		RepositoryID:   "repo-branch-history",
		RepositoryPath: "/repos/branch-history",
		Path:           "/tasks/branch-history/repo",
		Branch:         "feature/branch-history",
		BranchSlug:     "",
		Status:         StatusDeleted,
		DeletedAt:      &deletedAt,
		CreatedAt:      deletedAt.Add(-time.Hour),
		UpdatedAt:      deletedAt,
	}); err != nil {
		t.Fatalf("create deleted worktree: %v", err)
	}
	var environmentID string
	if err := store.db.QueryRowContext(ctx, `SELECT id FROM task_environments WHERE task_id = ?`, "task-branch-history").Scan(&environmentID); err != nil {
		t.Fatalf("load task environment: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO task_environment_repos (
			id, task_environment_id, repository_id, branch_slug, worktree_id,
			worktree_branch, worktree_branch_owner, status, created_at, updated_at
		) VALUES (?, ?, ?, ?, '', ?, ?, ?, ?, ?)
	`, "row-managed-local", environmentID, "repo-managed-local", "", "feature/managed-local",
		BranchOwnerManaged, StatusActive, deletedAt.Add(time.Minute), deletedAt.Add(time.Minute)); err != nil {
		t.Fatalf("seed managed local branch history: %v", err)
	}

	inventory, err := store.GetWorktreesByTaskID(ctx, "task-branch-history")
	if err != nil {
		t.Fatalf("get worktree inventory: %v", err)
	}
	if len(inventory) != 0 {
		t.Fatalf("active inventory = %+v, want deleted row excluded", inventory)
	}

	history, err := store.ListBranchHistoryByTaskID(ctx, "task-branch-history")
	if err != nil {
		t.Fatalf("list branch history: %v", err)
	}
	if len(history) != 2 || history[0].ID != "" || history[0].Branch != "feature/managed-local" || history[1].ID != "wt-branch-history-deleted" {
		t.Fatalf("branch history = %+v, want empty-worktree managed branch and deleted branch record", history)
	}
	if history[1].Status != StatusDeleted || history[1].BranchSlug != "" {
		t.Fatalf("deleted branch record = %+v, want tombstone and empty slug retained", history[1])
	}
}
