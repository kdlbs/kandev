package service

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/kandev/kandev/internal/worktree"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7
// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.9

type transferServiceFactory func(*testing.T) (*Service, *sqliterepo.Repository, *sqlx.DB)

func newSQLiteTransferService(t *testing.T) (*Service, *sqliterepo.Repository, *sqlx.DB) {
	svc, _, repo := createTestService(t)
	return svc, repo, sqlx.NewDb(repo.DB(), "sqlite3")
}

func newPostgresTransferService(t *testing.T) (*Service, *sqliterepo.Repository, *sqlx.DB) {
	t.Helper()
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := sqliterepo.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	// The unit tree owns a separate schema that a transfer does not touch.
	unitDB, _ := serviceTestSQLiteTemplate.Open(t)
	svc, _, _ := createTestServiceOnRepository(t, unitDB, repo,
		func(repo *sqliterepo.Repository) repository.TaskRepository { return repo },
		func(repo *sqliterepo.Repository) repository.SessionRepository { return repo })
	return svc, repo, db
}

// storageTransferFixture is a stopped Worktree task with one linked checkout of
// a local repository registered in both workspaces.
type storageTransferFixture struct {
	svc      *Service
	repo     *sqliterepo.Repository
	db       *sqlx.DB
	ctx      context.Context
	task     *models.Task
	gitDir   string
	taskRoot string
	checkout string
}

func storageTransferGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

// newStorageTransferBase seeds the task and its local repository in both
// workspaces. It leaves the task root and checkout for the caller to provision.
func newStorageTransferBase(t *testing.T, newService transferServiceFactory) *storageTransferFixture {
	t.Helper()
	svc, repo, db := newService(t)
	f := &storageTransferFixture{svc: svc, repo: repo, db: db, gitDir: initServiceTransferGit(t)}
	f.task = seedServiceTaskTransferOn(t, repo, db, "owner-1")
	f.ctx = authn.WithIdentity(context.Background(), authn.Identity{UserID: "owner-1", Role: authn.RoleMember})
	seedServiceTransferRepositories(t, repo, f.task.ID,
		&models.Repository{ID: "source-local", WorkspaceID: "transfer-ws-source", Name: "app", SourceType: "local", LocalPath: f.gitDir},
		&models.Repository{ID: "destination-local", WorkspaceID: "transfer-ws-destination", Name: "app", SourceType: "local", LocalPath: f.gitDir})
	f.taskRoot = filepath.Join(t.TempDir(), "transfer-task-dir")
	f.checkout = filepath.Join(f.taskRoot, "app")
	return f
}

// newStorageTransferFixture adds a linked checkout the way a Worktree task
// leaves it, with an uncommitted file and a slot the transfer must verify.
func newStorageTransferFixture(t *testing.T, newService transferServiceFactory) *storageTransferFixture {
	t.Helper()
	f := newStorageTransferBase(t, newService)
	if err := os.MkdirAll(f.taskRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	storageTransferGit(t, f.gitDir, "worktree", "add", "-q", "-b", "feature/kept", f.checkout)
	if err := os.WriteFile(filepath.Join(f.checkout, "dirty.txt"), []byte("uncommitted"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.seedEnvironment(t, "worktree", f.taskRoot)
	f.seedSlot(t, "slot-active", "source-local", map[string]any{"worktree_id": "wt-kept", "worktree_path": f.checkout,
		"worktree_branch": "feature/kept", "worktree_source_clone_path": f.gitDir,
		"worktree_source_common_dir": filepath.Join(f.gitDir, ".git")}, false)
	return f
}

func (f *storageTransferFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.db.Exec(f.db.Rebind(query), args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func (f *storageTransferFixture) seedEnvironment(t *testing.T, executorType, workspacePath string) {
	t.Helper()
	now := time.Now().UTC()
	f.exec(t, `INSERT INTO task_environments
		(id, task_id, ownership_generation, executor_type, status, workspace_path, task_dir_name, created_at, updated_at)
		VALUES ('env-storage', ?, 1, ?, 'ready', ?, 'transfer-task-dir', ?, ?)`, f.task.ID, executorType, workspacePath, now, now)
	if err := f.repo.CreateTaskSession(context.Background(), &models.TaskSession{ID: "session-storage", TaskID: f.task.ID,
		State: models.TaskSessionStateCompleted, IsPrimary: true, RepositoryID: "source-local", TaskEnvironmentID: "env-storage",
		Metadata: map[string]interface{}{"acp_session_id": "native-handle"}}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
}

func (f *storageTransferFixture) seedSlot(t *testing.T, id, repositoryID string, fields map[string]any, deleted bool) {
	t.Helper()
	now := time.Now().UTC()
	status, deletedAt := "active", any(nil)
	if deleted {
		status, deletedAt = "deleted", now
	}
	columns, args := "", []any{id, "env-storage", repositoryID, id, status, now, now, deletedAt}
	for column, value := range fields {
		columns += ", " + column
		args = append(args, value)
	}
	f.exec(t, `INSERT INTO task_environment_repos (id, task_environment_id, repository_id, branch_slug, status,
		created_at, updated_at, deleted_at`+columns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?`+strings.Repeat(", ?", len(fields))+`)`, args...)
}

func (f *storageTransferFixture) transfer(t *testing.T) error {
	t.Helper()
	command := serviceTaskTransferCommand(f.task)
	command.DurableRejection = true
	_, err := f.svc.TransferTask(f.ctx, command)
	return err
}

func (f *storageTransferFixture) repositoryOf(t *testing.T, table, id string) string {
	t.Helper()
	var repositoryID string
	if err := f.db.Get(&repositoryID, f.db.Rebind(`SELECT repository_id FROM `+table+` WHERE id = ?`), id); err != nil {
		t.Fatalf("read %s: %v", table, err)
	}
	return repositoryID
}

func (f *storageTransferFixture) assertRefused(t *testing.T, err error, reason repoerrors.TaskTransferConflictReason, audit string) {
	t.Helper()
	if got, _ := repoerrors.TaskTransferConflictReasonOf(err); got != reason {
		t.Fatalf("TransferTask error = %v (reason %q), want %q", err, got, reason)
	}
	stored, err := f.repo.GetTask(context.Background(), f.task.ID)
	if err != nil || stored.WorkspaceID != "transfer-ws-source" {
		t.Fatalf("placement = %+v, %v; want unchanged source", stored, err)
	}
	if got := f.repositoryOf(t, "task_repositories", "attachment-source-local"); got != "source-local" {
		t.Fatalf("attachment = %q, want unchanged source", got)
	}
	var results []string
	if err := f.db.Select(&results, `SELECT result FROM task_transfer_audit`); err != nil || strings.Join(results, ",") != audit {
		t.Fatalf("audit = %v, %v; want %s", results, err, audit)
	}
}

func TestTransferTaskRepositoryStorage(t *testing.T) {
	runTransferTaskRepositoryStorage(t, newSQLiteTransferService)
}

func TestPostgresTransferTaskRepositoryStorage(t *testing.T) {
	testutil.PostgresDSNFromEnv(t)
	runTransferTaskRepositoryStorage(t, newPostgresTransferService)
}

func runTransferTaskRepositoryStorage(t *testing.T, newService transferServiceFactory) {
	t.Helper()
	t.Run("eligible dirty checkout survives removal of the source registration", func(t *testing.T) {
		f := newStorageTransferFixture(t, newService)
		// A deleted slot from before backing columns existed is verified through
		// the source registration's own path, which is shared here.
		storageTransferGit(t, f.gitDir, "branch", "feature/legacy")
		f.seedSlot(t, "slot-legacy", "source-local", map[string]any{"worktree_id": "wt-legacy",
			"worktree_path": filepath.Join(f.taskRoot, "gone"), "worktree_branch": "feature/legacy"}, true)
		head := storageTransferGit(t, f.checkout, "rev-parse", "HEAD")
		if err := f.transfer(t); err != nil {
			t.Fatalf("TransferTask: %v", err)
		}
		for table, id := range map[string]string{"task_repositories": "attachment-source-local",
			"task_sessions": "session-storage", "task_environment_repos": "slot-active"} {
			if got := f.repositoryOf(t, table, id); got != "destination-local" {
				t.Errorf("%s repository = %q, want destination", table, got)
			}
		}
		if err := f.repo.DeleteRepository(context.Background(), "source-local"); err != nil {
			t.Fatalf("DeleteRepository: %v", err)
		}
		if branch := storageTransferGit(t, f.checkout, "symbolic-ref", "--short", "HEAD"); branch != "feature/kept" {
			t.Errorf("branch = %q", branch)
		}
		if got := storageTransferGit(t, f.checkout, "rev-parse", "HEAD"); got != head {
			t.Errorf("head = %s, want %s", got, head)
		}
		if status := storageTransferGit(t, f.checkout, "status", "--porcelain"); status != "?? dirty.txt" {
			t.Errorf("status = %q, want the uncommitted file preserved", status)
		}
	})

	t.Run("source-marked root", func(t *testing.T) {
		f := newStorageTransferFixture(t, newService)
		if err := workspaces.WriteOwnershipMarker(f.taskRoot, workspaces.OwnershipMarker{TaskID: f.task.ID,
			WorkspaceID: "transfer-ws-source", TaskDirName: "transfer-task-dir", LayoutVersion: workspaces.LayoutVersionSemantic}); err != nil {
			t.Fatal(err)
		}
		markerPath := filepath.Join(f.taskRoot, workspaces.OwnershipMarkerFilename)
		marker, err := os.ReadFile(markerPath)
		if err != nil {
			t.Fatal(err)
		}
		f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryUnsupported, "failed")
		if after, err := os.ReadFile(markerPath); err != nil || string(after) != string(marker) {
			t.Fatalf("marker = %s, %v; want it intact", after, err)
		}
		if content, err := os.ReadFile(filepath.Join(f.checkout, "dirty.txt")); err != nil || string(content) != "uncommitted" {
			t.Fatalf("dirty file = %q, %v; want it intact", content, err)
		}
	})

	t.Run("root created by the worktree manager", func(t *testing.T) {
		f := newStorageTransferBase(t, newService)
		tasksBase, err := filepath.EvalSymlinks(filepath.Dir(f.taskRoot))
		if err != nil {
			t.Fatal(err)
		}
		created := createManagerTaskWorktree(t, f, tasksBase)
		f.checkout, f.taskRoot = created.Path, filepath.Dir(created.Path)
		marker, found, err := workspaces.ReadOwnershipMarker(f.taskRoot)
		if err != nil || !found || marker.WorkspaceID != "transfer-ws-source" {
			t.Fatalf("manager marker = %+v, found %v, %v; want the source workspace", marker, found, err)
		}
		if err := os.WriteFile(filepath.Join(f.checkout, "dirty.txt"), []byte("uncommitted"), 0o600); err != nil {
			t.Fatal(err)
		}
		f.seedEnvironment(t, "worktree", f.taskRoot)
		f.seedSlot(t, "slot-active", "source-local", map[string]any{"worktree_id": created.ID, "worktree_path": f.checkout,
			"worktree_branch": created.Branch, "worktree_source_clone_path": f.gitDir,
			"worktree_source_common_dir": filepath.Join(f.gitDir, ".git")}, false)
		markerPath := filepath.Join(f.taskRoot, workspaces.OwnershipMarkerFilename)
		markerBefore, err := os.ReadFile(markerPath)
		if err != nil {
			t.Fatal(err)
		}
		f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryUnsupported, "failed")
		if after, err := os.ReadFile(markerPath); err != nil || string(after) != string(markerBefore) {
			t.Fatalf("marker = %s, %v; want it intact", after, err)
		}
		if content, err := os.ReadFile(filepath.Join(f.checkout, "dirty.txt")); err != nil || string(content) != "uncommitted" {
			t.Fatalf("dirty file = %q, %v; want it intact", content, err)
		}
	})

	t.Run("source marker above a single-checkout root", func(t *testing.T) {
		f := newStorageTransferFixture(t, newService)
		if err := workspaces.WriteOwnershipMarker(f.taskRoot, workspaces.OwnershipMarker{TaskID: f.task.ID,
			WorkspaceID: "transfer-ws-source", TaskDirName: "transfer-task-dir", LayoutVersion: workspaces.LayoutVersionSemantic}); err != nil {
			t.Fatal(err)
		}
		f.exec(t, `UPDATE task_environments SET workspace_path = ?`, f.checkout)
		f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryUnsupported, "failed")
	})

	t.Run("root path scoped to the source workspace", func(t *testing.T) {
		f := newStorageTransferFixture(t, newService)
		scoped := filepath.Join(t.TempDir(), "transfer-ws-source", "task")
		if err := os.MkdirAll(scoped, 0o755); err != nil {
			t.Fatal(err)
		}
		moved := filepath.Join(scoped, "app")
		storageTransferGit(t, f.gitDir, "worktree", "move", f.checkout, moved)
		f.exec(t, `UPDATE task_environments SET workspace_path = ?`, scoped)
		f.exec(t, `UPDATE task_environment_repos SET worktree_path = ? WHERE id = 'slot-active'`, moved)
		f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryUnsupported, "failed")
	})

	t.Run("checkouts named after the source registration", func(t *testing.T) {
		f := newStorageTransferFixture(t, newService)
		f.exec(t, `UPDATE task_repositories SET base_branch = 'feat/a' WHERE id = 'attachment-source-local'`)
		f.exec(t, `INSERT INTO task_repositories (id, task_id, repository_id, base_branch, position, created_at, updated_at)
			VALUES ('attachment-second', ?, 'source-local', 'feat-a', 1, ?, ?)`, f.task.ID, time.Now().UTC(), time.Now().UTC())
		plans := worktree.BuildBranchIdentityPlans([]worktree.BranchIdentityInput{
			{RepositoryID: "source-local", BaseBranch: "feat/a"}, {RepositoryID: "source-local", BaseBranch: "feat-a", Position: 1}})
		f.exec(t, `UPDATE task_environment_repos SET branch_slug = ? WHERE id = 'slot-active'`, plans[0].IdentitySlug)
		f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryUnsupported, "failed")
	})

	t.Run("neutral path linked into a source-scoped root", func(t *testing.T) {
		f := newStorageTransferFixture(t, newService)
		scoped := filepath.Join(t.TempDir(), "transfer-ws-source", "task")
		if err := os.MkdirAll(scoped, 0o755); err != nil {
			t.Fatal(err)
		}
		storageTransferGit(t, f.gitDir, "worktree", "move", f.checkout, filepath.Join(scoped, "app"))
		linked := filepath.Join(t.TempDir(), "linked")
		if err := os.Symlink(scoped, linked); err != nil {
			t.Fatal(err)
		}
		f.exec(t, `UPDATE task_environments SET workspace_path = ?`, linked)
		f.exec(t, `UPDATE task_environment_repos SET worktree_path = ? WHERE id = 'slot-active'`, filepath.Join(linked, "app"))
		f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryUnsupported, "failed")
	})

	t.Run("checkout linked out of the workspace root", func(t *testing.T) {
		f := newStorageTransferFixture(t, newService)
		outside := t.TempDir()
		storageTransferGit(t, f.gitDir, "worktree", "move", f.checkout, filepath.Join(outside, "app"))
		if err := os.Symlink(outside, filepath.Join(f.taskRoot, "link")); err != nil {
			t.Fatal(err)
		}
		f.exec(t, `UPDATE task_environment_repos SET worktree_path = ? WHERE id = 'slot-active'`,
			filepath.Join(f.taskRoot, "link", "app"))
		f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryUnsupported, "failed")
	})

	t.Run("checkout on another branch is unproved", func(t *testing.T) {
		f := newStorageTransferFixture(t, newService)
		storageTransferGit(t, f.checkout, "switch", "-q", "-c", "feature/other")
		f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryRuntimeBusy, "conflict")
		storageTransferGit(t, f.checkout, "switch", "-q", "feature/kept")
		if err := f.transfer(t); err != nil {
			t.Fatalf("same-key transfer once the checkout is proved: %v", err)
		}
	})

	t.Run("workspace root without a verified checkout", func(t *testing.T) {
		f := newStorageTransferFixture(t, newService)
		f.exec(t, `UPDATE task_environments SET workspace_path = ?`, t.TempDir())
		f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryUnsupported, "failed")
	})

	runTransferTaskRepositoryLocalExecutorStorage(t, newService)
	runTransferTaskRepositorySourceCloneStorage(t, newService)
}

// A local executor works in the registered repository itself, so its slots name
// no checkout.
func runTransferTaskRepositoryLocalExecutorStorage(t *testing.T, newService transferServiceFactory) {
	t.Helper()
	localTask := func(t *testing.T) *storageTransferFixture {
		f := newStorageTransferFixture(t, newService)
		f.exec(t, `DELETE FROM task_environment_repos`)
		f.exec(t, `UPDATE task_environments SET executor_type = 'local_pc', workspace_path = ?, task_dir_name = ''`, f.gitDir)
		f.seedSlot(t, "slot-local", "source-local", nil, false)
		return f
	}
	// The default executor records no type on its environment.
	for _, executorType := range []string{"local_pc", ""} {
		t.Run("local executor in the shared repository, type "+executorType, func(t *testing.T) {
			f := localTask(t)
			f.exec(t, `UPDATE task_environments SET executor_type = ?`, executorType)
			if err := f.transfer(t); err != nil {
				t.Fatalf("TransferTask: %v", err)
			}
			if got := f.repositoryOf(t, "task_environment_repos", "slot-local"); got != "destination-local" {
				t.Fatalf("slot repository = %q, want destination", got)
			}
		})
	}
	t.Run("untyped environment outside this host", func(t *testing.T) {
		f := localTask(t)
		f.exec(t, `UPDATE task_environments SET executor_type = '', workspace_path = '/remote/tasks/transfer'`)
		f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryUnsupported, "failed")
	})
	t.Run("local executor in a checkout the destination does not register", func(t *testing.T) {
		f := localTask(t)
		f.exec(t, `UPDATE repositories SET local_path = ? WHERE id = 'source-local'`, f.checkout)
		f.exec(t, `UPDATE task_environments SET workspace_path = ?`, f.checkout)
		f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryUnsupported, "failed")
	})
}

// A provider repository's managed clone belongs to its workspace. A branch kept
// only there cannot follow the task, even when its checkout is long gone.
func runTransferTaskRepositorySourceCloneStorage(t *testing.T, newService transferServiceFactory) {
	t.Helper()
	for _, tc := range []struct {
		name   string
		fields func(clone string) map[string]any
		setup  func(t *testing.T, clone string)
	}{
		{"deleted slot with a retained branch", func(clone string) map[string]any {
			return map[string]any{"worktree_branch": "feature/only-here", "worktree_source_clone_path": clone,
				"worktree_source_common_dir": filepath.Join(clone, ".git")}
		}, func(t *testing.T, clone string) { storageTransferGit(t, clone, "branch", "feature/only-here") }},
		{"deleted slot with only backing metadata", func(clone string) map[string]any {
			return map[string]any{"worktree_source_clone_path": clone, "worktree_source_common_dir": filepath.Join(clone, ".git")}
		}, nil},
		{"legacy deleted slot without backing metadata", func(string) map[string]any {
			return map[string]any{"worktree_branch": "feature/only-here", "worktree_path": "/nonexistent/legacy"}
		}, func(t *testing.T, clone string) { storageTransferGit(t, clone, "branch", "feature/only-here") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newStorageTransferFixture(t, newService)
			clone := initServiceTransferGit(t)
			if tc.setup != nil {
				tc.setup(t, clone)
			}
			source := githubTransferRegistration("source-github", "transfer-ws-source")
			source.LocalPath = clone
			seedServiceTransferRepositories(t, f.repo, f.task.ID, source,
				githubTransferRegistration("destination-github", "transfer-ws-destination"))
			f.seedSlot(t, "slot-clone", "source-github", tc.fields(clone), true)
			f.assertRefused(t, f.transfer(t), repoerrors.TaskTransferRepositoryUnsupported, "failed")
			if got := f.repositoryOf(t, "task_environment_repos", "slot-clone"); got != "source-github" {
				t.Fatalf("slot repository = %q, want unchanged source", got)
			}
		})
	}
	t.Run("unmaterialized provider attachment", func(t *testing.T) {
		f := newStorageTransferFixture(t, newService)
		seedServiceTransferRepositories(t, f.repo, f.task.ID, githubTransferRegistration("source-github", "transfer-ws-source"),
			githubTransferRegistration("destination-github", "transfer-ws-destination"))
		if err := f.transfer(t); err != nil {
			t.Fatalf("TransferTask: %v", err)
		}
		if got := f.repositoryOf(t, "task_repositories", "attachment-source-github"); got != "destination-github" {
			t.Fatalf("attachment = %q, want destination", got)
		}
	})
}

// The first resume after a move reads the same conversation handle with the
// destination workspace and registration.
func TestTransferTaskRepositoryResumeReadsDestinationContext(t *testing.T) {
	f := newStorageTransferFixture(t, newSQLiteTransferService)
	before, err := f.svc.GetWorkspaceInfoForSession(f.ctx, f.task.ID, "session-storage")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession: %v", err)
	}
	if err := f.transfer(t); err != nil {
		t.Fatalf("TransferTask: %v", err)
	}
	after, err := f.svc.GetWorkspaceInfoForSession(f.ctx, f.task.ID, "session-storage")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession after move: %v", err)
	}
	if before.WorkspaceID != "transfer-ws-source" || after.WorkspaceID != "transfer-ws-destination" {
		t.Fatalf("workspace = %q then %q, want source then destination", before.WorkspaceID, after.WorkspaceID)
	}
	if after.ACPSessionID != "native-handle" || after.ACPSessionID != before.ACPSessionID || after.WorkspacePath != before.WorkspacePath {
		t.Fatalf("resume context = %+v, want the same conversation and checkout as %+v", after, before)
	}
	if len(after.WorkspaceRepositories) != 1 || after.WorkspaceRepositories[0].RepositoryID != "destination-local" {
		t.Fatalf("repositories = %+v, want the destination registration", after.WorkspaceRepositories)
	}
}
