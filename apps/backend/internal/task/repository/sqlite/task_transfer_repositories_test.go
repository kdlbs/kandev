package sqlite

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/delivery"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// Repository-backed transfer fixtures. A shared local Git repository is
// registered in both workspaces, and a provider repository is registered
// under the same provider identity in both workspaces.
//
// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7
// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.9
// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-005.3

const (
	transferRepoSourceLocal       = "repo-src-local"
	transferRepoSourceGitHub      = "repo-src-github"
	transferRepoDestinationLocal  = "repo-dst-local"
	transferRepoDestinationGitHub = "repo-dst-github"
	transferRepoEnvironment       = "env-transfer"
	transferRepoSession           = "session-stopped"
)

type repositoryTransferFixture struct {
	repo      *Repository
	task      *models.Task
	gitDir    string
	commonDir string
	slotBHead string
}

func forwardRepositoryMapping() map[string]string {
	return map[string]string{
		transferRepoSourceLocal:  transferRepoDestinationLocal,
		transferRepoSourceGitHub: transferRepoDestinationGitHub,
	}
}

func newRepositoryTransferFixture(t *testing.T, repo *Repository) *repositoryTransferFixture {
	t.Helper()
	ctx := context.Background()
	fixture := &repositoryTransferFixture{repo: repo}
	fixture.gitDir, fixture.commonDir, fixture.slotBHead = initRepositoryTransferGit(t)

	for _, workspace := range []*models.Workspace{
		{ID: "ws-source", Name: "Source", OwnerID: "owner-1"},
		{ID: "ws-destination", Name: "Destination", OwnerID: "owner-1"},
	} {
		if err := repo.CreateWorkspace(ctx, workspace); err != nil {
			t.Fatalf("CreateWorkspace: %v", err)
		}
	}
	for _, workflow := range []*models.Workflow{
		{ID: "wf-source", WorkspaceID: "ws-source", Name: "Source workflow"},
		{ID: "wf-destination", WorkspaceID: "ws-destination", Name: "Destination workflow"},
	} {
		if err := repo.CreateWorkflow(ctx, workflow); err != nil {
			t.Fatalf("CreateWorkflow: %v", err)
		}
	}
	for _, step := range []struct{ id, workflow string }{
		{"step-source-work", "wf-source"}, {"step-destination-work", "wf-destination"},
	} {
		mustExecTransferTest(t, repo, `INSERT INTO workflow_steps (id, workflow_id, name, position) VALUES (?, ?, 'Work', 0)`,
			step.id, step.workflow)
	}
	task := &models.Task{
		ID: "task-repository-transfer", WorkspaceID: "ws-source", WorkflowID: "wf-source",
		WorkflowStepID: "step-source-work", Title: "Repository transfer", State: v1.TaskStateInProgress,
	}
	if err := repo.CreateTask(ctx, task); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	for _, registration := range []*models.Repository{
		{ID: transferRepoSourceLocal, WorkspaceID: "ws-source", Name: "app", SourceType: "local", LocalPath: fixture.gitDir},
		{ID: transferRepoDestinationLocal, WorkspaceID: "ws-destination", Name: "app", SourceType: "local", LocalPath: fixture.gitDir},
		{ID: transferRepoSourceGitHub, WorkspaceID: "ws-source", Name: "acme/widgets", SourceType: "provider",
			Provider: "github", ProviderOwner: "acme", ProviderName: "widgets"},
		{ID: transferRepoDestinationGitHub, WorkspaceID: "ws-destination", Name: "acme/widgets", SourceType: "provider",
			Provider: "github", ProviderOwner: "acme", ProviderName: "widgets"},
	} {
		if err := repo.CreateRepository(ctx, registration); err != nil {
			t.Fatalf("CreateRepository %s: %v", registration.ID, err)
		}
	}
	for _, attachment := range []*models.TaskRepository{
		{ID: "tr-local", TaskID: task.ID, RepositoryID: transferRepoSourceLocal, BaseBranch: "main", CheckoutBranch: "feature/slot-a"},
		{ID: "tr-github", TaskID: task.ID, RepositoryID: transferRepoSourceGitHub, BaseBranch: "main", Position: 1,
			Metadata: map[string]interface{}{"ordinary": "link metadata"}},
	} {
		if err := repo.CreateTaskRepository(ctx, attachment); err != nil {
			t.Fatalf("CreateTaskRepository %s: %v", attachment.ID, err)
		}
	}

	now := time.Now().UTC()
	mustExecTransferTest(t, repo, `INSERT INTO task_environments
		(id, task_id, ownership_generation, executor_type, status, created_at, updated_at)
		VALUES (?, ?, 1, 'local_pc', 'ready', ?, ?)`, transferRepoEnvironment, task.ID, now, now)
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: transferRepoSession, TaskID: task.ID, State: models.TaskSessionStateCompleted, IsPrimary: true,
		RepositoryID: transferRepoSourceLocal, BaseBranch: "main", TaskEnvironmentID: transferRepoEnvironment,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	mustExecTransferTest(t, repo, `INSERT INTO task_environment_repos
		(id, task_environment_id, repository_id, branch_slug, worktree_id, worktree_path, worktree_branch,
		 worktree_source_common_dir, status, created_at, updated_at)
		VALUES ('slot-active', ?, ?, 'slot-a', 'wt-a', ?, 'feature/slot-a', ?, 'active', ?, ?)`,
		transferRepoEnvironment, transferRepoSourceLocal, filepath.Join(fixture.gitDir, ".wt-a"), fixture.commonDir, now, now)
	mustExecTransferTest(t, repo, `INSERT INTO task_environment_repos
		(id, task_environment_id, repository_id, branch_slug, worktree_id, worktree_path, worktree_branch,
		 worktree_recovery_head_sha, worktree_source_common_dir, position, status, created_at, updated_at, deleted_at)
		VALUES ('slot-deleted', ?, ?, 'slot-b', 'wt-b', ?, 'feature/slot-b', ?, ?, 1, 'deleted', ?, ?, ?)`,
		transferRepoEnvironment, transferRepoSourceLocal, filepath.Join(fixture.gitDir, ".wt-b"),
		fixture.slotBHead, fixture.commonDir, now, now, now)

	if _, err := delivery.NewWithDB(repo.db, repo.db, nil); err != nil {
		t.Fatalf("init delivery ledger schema: %v", err)
	}
	mustExecTransferTest(t, repo, `INSERT INTO task_delivery_ledger
		(id, task_id, repository_id, workspace_id, last_evaluated_at, evaluation_seq, created_at, updated_at)
		VALUES ('ledger-local', ?, ?, 'ws-source', ?, 1, ?, ?)`, task.ID, transferRepoSourceLocal, now, now, now)
	mustExecTransferTest(t, repo, `CREATE TABLE github_task_prs (id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL,
		task_id TEXT NOT NULL, repository_id TEXT NOT NULL DEFAULT '', owner TEXT NOT NULL, repo TEXT NOT NULL,
		pr_number INTEGER NOT NULL)`)
	mustExecTransferTest(t, repo, `INSERT INTO github_task_prs (id, workspace_id, task_id, repository_id, owner, repo, pr_number)
		VALUES ('pr-link', 'ws-source', ?, ?, 'acme', 'widgets', 7)`, task.ID, transferRepoSourceGitHub)
	mustExecTransferTest(t, repo, `CREATE TABLE github_pr_watches (id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL DEFAULT '',
		session_id TEXT NOT NULL DEFAULT '', task_id TEXT NOT NULL, repository_id TEXT NOT NULL DEFAULT '',
		owner TEXT NOT NULL, repo TEXT NOT NULL, pr_number INTEGER NOT NULL, branch TEXT NOT NULL)`)
	mustExecTransferTest(t, repo, `INSERT INTO github_pr_watches
		(id, workspace_id, session_id, task_id, repository_id, owner, repo, pr_number, branch)
		VALUES ('pr-watch', 'ws-source', ?, ?, ?, 'acme', 'widgets', 7, 'feature/slot-a')`,
		transferRepoSession, task.ID, transferRepoSourceGitHub)
	mustExecTransferTest(t, repo, `INSERT INTO task_review_runs (id, task_id, session_id, status, created_at)
		VALUES ('review-run', ?, ?, 'completed', ?)`, task.ID, transferRepoSession, now)
	mustExecTransferTest(t, repo, `INSERT INTO task_review_findings
		(id, run_id, task_id, repository_id, repository_name, file_path, start_line, end_line, title, created_at, updated_at)
		VALUES ('finding-anchor', 'review-run', ?, ?, 'app', 'main.go', 1, 2, 'Anchor', ?, ?)`,
		task.ID, transferRepoSourceLocal, now, now)

	stored, err := repo.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	fixture.task = stored
	return fixture
}

func initRepositoryTransferGit(t *testing.T) (string, string, string) {
	t.Helper()
	dir := t.TempDir()
	runRepositoryTransferGit(t, dir, "init", "-q", "-b", "main")
	runRepositoryTransferGit(t, dir, "-c", "user.email=transfer@example.invalid", "-c", "user.name=Transfer",
		"commit", "-q", "--allow-empty", "-m", "initial")
	runRepositoryTransferGit(t, dir, "branch", "feature/slot-a")
	runRepositoryTransferGit(t, dir, "branch", "feature/slot-b")
	commonDir := runRepositoryTransferGit(t, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	head := runRepositoryTransferGit(t, dir, "rev-parse", "refs/heads/feature/slot-b")
	return dir, commonDir, head
}

func runRepositoryTransferGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func (f *repositoryTransferFixture) proof(t *testing.T, destinationWorkspaceID string, mapping map[string]string) *models.TaskTransferRepositoryProof {
	t.Helper()
	snapshot, err := f.repo.ReadTaskTransferRepositorySnapshot(context.Background(), f.task.ID, destinationWorkspaceID)
	if err != nil {
		t.Fatalf("ReadTaskTransferRepositorySnapshot: %v", err)
	}
	return &models.TaskTransferRepositoryProof{Snapshot: *snapshot, Mapping: mapping, Storage: models.TaskTransferStorageReusable}
}

func (f *repositoryTransferFixture) command(t *testing.T, key string, mapping map[string]string) models.TaskTransferCommand {
	t.Helper()
	command := taskTransferCommand(f.task)
	command.IdempotencyKey = key
	command.RepositoryProof = f.proof(t, "ws-destination", mapping)
	return command
}

// bindings returns every operational repository reference keyed by its
// stable row identity.
func (f *repositoryTransferFixture) bindings(t *testing.T) map[string]string {
	t.Helper()
	queries := map[string]string{
		"task_repositories":      `SELECT id, repository_id FROM task_repositories WHERE task_id = ?`,
		"task_sessions":          `SELECT id, repository_id FROM task_sessions WHERE task_id = ?`,
		"task_environment_repos": `SELECT ter.id, ter.repository_id FROM task_environment_repos ter JOIN task_environments te ON te.id = ter.task_environment_id WHERE te.task_id = ?`,
		"task_delivery_ledger":   `SELECT id, repository_id FROM task_delivery_ledger WHERE task_id = ?`,
		"github_task_prs":        `SELECT id, repository_id FROM github_task_prs WHERE task_id = ?`,
		"github_pr_watches":      `SELECT id, repository_id FROM github_pr_watches WHERE task_id = ?`,
		"task_review_findings":   `SELECT id, repository_id FROM task_review_findings WHERE task_id = ?`,
	}
	bindings := map[string]string{}
	for relation, query := range queries {
		var rows []struct {
			ID           string `db:"id"`
			RepositoryID string `db:"repository_id"`
		}
		if err := f.repo.db.Select(&rows, f.repo.db.Rebind(query), f.task.ID); err != nil {
			t.Fatalf("read %s bindings: %v", relation, err)
		}
		for _, row := range rows {
			bindings[relation+"/"+row.ID] = row.RepositoryID
		}
	}
	return bindings
}

func (f *repositoryTransferFixture) placement(t *testing.T) string {
	t.Helper()
	var workspaceID string
	if err := f.repo.db.Get(&workspaceID, f.repo.db.Rebind(`SELECT workspace_id FROM tasks WHERE id = ?`), f.task.ID); err != nil {
		t.Fatalf("read placement: %v", err)
	}
	return workspaceID
}

func assertRepositoryBindingsMapped(t *testing.T, before, after map[string]string, mapping map[string]string) {
	t.Helper()
	if len(after) != len(before) {
		t.Fatalf("binding rows changed: before=%v after=%v", before, after)
	}
	for key, sourceID := range before {
		if got, want := after[key], mapping[sourceID]; got != want {
			t.Errorf("%s repository = %q, want %q", key, got, want)
		}
	}
}

func TestTransferTaskRepositoryBindings(t *testing.T) {
	runRepositoryTransferBindingsScenario(t, newRepoForWorkflowSourceTests(t))
}

func runRepositoryTransferBindingsScenario(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, repo)
	before := fixture.bindings(t)
	if len(before) != 9 {
		t.Fatalf("fixture bindings = %v, want 9 live references", before)
	}

	command := fixture.command(t, "repository-transfer", forwardRepositoryMapping())
	receipt, err := repo.TransferTask(ctx, command)
	if err != nil {
		t.Fatalf("TransferTask: %v", err)
	}
	if fixture.placement(t) != "ws-destination" {
		t.Fatal("task placement did not move with its repository bindings")
	}
	moved := fixture.bindings(t)
	assertRepositoryBindingsMapped(t, before, moved, forwardRepositoryMapping())
	assertRepositoryTransferSlots(t, fixture, map[string]string{
		"slot-active": "active|feature/slot-a", "slot-deleted": "deleted|feature/slot-b",
	})
	var workspaces []string
	if err := repo.db.Select(&workspaces, repo.db.Rebind(`SELECT workspace_id FROM github_task_prs WHERE task_id = ?
		UNION ALL SELECT workspace_id FROM task_delivery_ledger WHERE task_id = ?`), fixture.task.ID, fixture.task.ID); err != nil {
		t.Fatalf("read observation workspaces: %v", err)
	}
	for _, workspaceID := range workspaces {
		if workspaceID != "ws-destination" {
			t.Fatalf("observation workspace = %q, want destination", workspaceID)
		}
	}

	replayCommand := command
	replayCommand.RepositoryProof = nil
	replay, err := repo.TransferTask(ctx, replayCommand)
	if err != nil || !replay.IdempotentReplay || replay.OperationID != receipt.OperationID {
		t.Fatalf("exact replay = %+v, %v; want receipt %s", replay, err, receipt.OperationID)
	}
	assertRepositoryBindingsMapped(t, moved, fixture.bindings(t), map[string]string{
		transferRepoDestinationLocal: transferRepoDestinationLocal, transferRepoDestinationGitHub: transferRepoDestinationGitHub,
	})

	store, err := worktree.NewSQLiteStore(repo.db, repo.db)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	if err := store.CreateWorktree(ctx, &worktree.Worktree{
		ID: "wt-b", SessionID: transferRepoSession, TaskID: fixture.task.ID, RepositoryID: transferRepoDestinationLocal,
		BranchSlug: "slot-b", Branch: "feature/slot-b", Path: filepath.Join(fixture.gitDir, ".wt-b"),
		BranchOwner: "kandev", Status: worktree.StatusActive,
	}); err != nil {
		t.Fatalf("CreateWorktree reactivation in destination: %v", err)
	}
	assertRepositoryTransferSlots(t, fixture, map[string]string{
		"slot-active": "active|feature/slot-a", "slot-deleted": "active|feature/slot-b",
	})
	var reactivated struct {
		RepositoryID string `db:"repository_id"`
		CommonDir    string `db:"worktree_source_common_dir"`
	}
	if err := repo.db.Get(&reactivated, repo.db.Rebind(`SELECT repository_id, worktree_source_common_dir
		FROM task_environment_repos WHERE id = 'slot-deleted'`)); err != nil {
		t.Fatalf("read reactivated slot: %v", err)
	}
	if reactivated.RepositoryID != transferRepoDestinationLocal || reactivated.CommonDir != fixture.commonDir {
		t.Fatalf("reactivated slot = %+v, want destination registration and common dir %s", reactivated, fixture.commonDir)
	}
	if head := runRepositoryTransferGit(t, fixture.gitDir, "rev-parse", "refs/heads/feature/slot-b"); head != fixture.slotBHead {
		t.Fatalf("branch head = %s, want %s", head, fixture.slotBHead)
	}

	stored, err := repo.GetTask(ctx, fixture.task.ID)
	if err != nil {
		t.Fatalf("GetTask after move: %v", err)
	}
	back := models.TaskTransferCommand{
		TaskID: stored.ID, ExpectedSourceWorkspaceID: "ws-destination", ExpectedSourceWorkflowID: "wf-destination",
		ExpectedSourceStepID: "step-destination-work", ExpectedTaskUpdatedAt: stored.UpdatedAt,
		DestinationWorkspaceID: "ws-source", DestinationWorkflowID: "wf-source", DestinationStepID: "step-source-work",
		IdempotencyKey: "repository-transfer-back", PreservationPolicy: models.TaskTransferPreservationPolicyV1,
		Actor:             models.TaskTransferActor{Kind: models.TaskTransferActorHuman, ID: "owner-1"},
		AuthorizedOwnerID: "owner-1", OwnerPredicateSet: true,
	}
	back.RepositoryProof = fixture.proof(t, "ws-source", map[string]string{
		transferRepoDestinationLocal: transferRepoSourceLocal, transferRepoDestinationGitHub: transferRepoSourceGitHub,
	})
	if _, err := repo.TransferTask(ctx, back); err != nil {
		t.Fatalf("TransferTask back: %v", err)
	}
	identity := map[string]string{transferRepoSourceLocal: transferRepoSourceLocal, transferRepoSourceGitHub: transferRepoSourceGitHub}
	assertRepositoryBindingsMapped(t, before, fixture.bindings(t), identity)
	assertRepositoryTransferSlots(t, fixture, map[string]string{
		"slot-active": "active|feature/slot-a", "slot-deleted": "active|feature/slot-b",
	})
}

func assertRepositoryTransferSlots(t *testing.T, fixture *repositoryTransferFixture, want map[string]string) {
	t.Helper()
	var rows []struct {
		ID     string `db:"id"`
		Status string `db:"status"`
		Branch string `db:"worktree_branch"`
	}
	if err := fixture.repo.db.Select(&rows, fixture.repo.db.Rebind(`SELECT id, status, worktree_branch
		FROM task_environment_repos WHERE task_environment_id = ?`), transferRepoEnvironment); err != nil {
		t.Fatalf("read slots: %v", err)
	}
	got := map[string]string{}
	for _, row := range rows {
		got[row.ID] = row.Status + "|" + row.Branch
	}
	if len(got) != len(want) {
		t.Fatalf("slots = %v, want %v", got, want)
	}
	for id, state := range want {
		if got[id] != state {
			t.Fatalf("slot %s = %q, want %q (all slots %v)", id, got[id], state, got)
		}
	}
}

func TestTransferTaskRepositoryBindingsRejectUnprovableContext(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand
		reason  repoerrors.TaskTransferConflictReason
	}{
		{"unknown in-scope reference", func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand {
			mustExecTransferTest(t, f.repo, `CREATE TABLE task_transfer_repository_probe
				(id TEXT PRIMARY KEY, task_id TEXT NOT NULL, repository_id TEXT NOT NULL)`)
			mustExecTransferTest(t, f.repo, `INSERT INTO task_transfer_repository_probe VALUES ('probe', ?, ?)`,
				f.task.ID, transferRepoSourceLocal)
			return f.command(t, "unknown-reference", forwardRepositoryMapping())
		}, repoerrors.TaskTransferRepositoryUnsupported},
		{"stale destination revision", func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand {
			command := f.command(t, "stale-mapping", forwardRepositoryMapping())
			mustExecTransferTest(t, f.repo, `UPDATE repositories SET updated_at = ? WHERE id = ?`,
				time.Now().UTC().Add(time.Minute), transferRepoDestinationLocal)
			return command
		}, repoerrors.TaskTransferRepositoryMappingRequired},
		{"source drift", func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand {
			now := time.Now().UTC()
			mustExecTransferTest(t, f.repo, `INSERT INTO task_repositories
				(id, task_id, repository_id, base_branch, created_at, updated_at)
				VALUES ('tr-drift', ?, ?, 'drift', ?, ?)`, f.task.ID, transferRepoDestinationGitHub, now, now)
			return f.command(t, "source-drift", forwardRepositoryMapping())
		}, repoerrors.TaskTransferRepositoryUnsupported},
		{"ambiguous destination match", func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand {
			return f.command(t, "ambiguous", map[string]string{transferRepoSourceLocal: transferRepoDestinationLocal})
		}, repoerrors.TaskTransferRepositoryMappingRequired},
		{"mapping is not one-to-one", func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand {
			return f.command(t, "not-injective", map[string]string{
				transferRepoSourceLocal: transferRepoDestinationLocal, transferRepoSourceGitHub: transferRepoDestinationLocal,
			})
		}, repoerrors.TaskTransferRepositoryMappingRequired},
		{"slot collision with retained destination slot", func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand {
			now := time.Now().UTC()
			mustExecTransferTest(t, f.repo, `INSERT INTO task_environment_repos
				(id, task_environment_id, repository_id, branch_slug, status, created_at, updated_at, deleted_at)
				VALUES ('slot-collision', ?, ?, 'slot-b', 'deleted', ?, ?, ?)`,
				transferRepoEnvironment, transferRepoDestinationLocal, now, now, now)
			return f.command(t, "slot-collision", forwardRepositoryMapping())
		}, repoerrors.TaskTransferRepositoryUnsupported},
		{"bound branch policy", func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand {
			mustExecTransferTest(t, f.repo, `UPDATE task_repositories SET branch_policy_id = 'policy-source' WHERE id = 'tr-local'`)
			return f.command(t, "branch-policy", forwardRepositoryMapping())
		}, repoerrors.TaskTransferRepositoryUnsupported},
		{"confirmed different provider resource", func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand {
			mustExecTransferTest(t, f.repo, `UPDATE repositories SET provider_repo_id = '41' WHERE id = ?`, transferRepoSourceGitHub)
			mustExecTransferTest(t, f.repo, `UPDATE repositories SET provider_repo_id = '42' WHERE id = ?`, transferRepoDestinationGitHub)
			return f.command(t, "provider-mismatch", forwardRepositoryMapping())
		}, repoerrors.TaskTransferRepositoryUnsupported},
		{"inventory changed after preflight", func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand {
			command := f.command(t, "inventory-changed", forwardRepositoryMapping())
			now := time.Now().UTC()
			mustExecTransferTest(t, f.repo, `INSERT INTO task_environment_repos
				(id, task_environment_id, repository_id, branch_slug, status, created_at, updated_at)
				VALUES ('slot-late', ?, ?, 'slot-c', 'active', ?, ?)`, transferRepoEnvironment, transferRepoSourceLocal, now, now)
			return command
		}, repoerrors.TaskTransferRepositoryRuntimeBusy},
		{"no repository proof", func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand {
			command := f.command(t, "no-proof", forwardRepositoryMapping())
			command.RepositoryProof = nil
			return command
		}, repoerrors.TaskTransferRepositoryRuntimeBusy},
		{"retained storage unproved", func(t *testing.T, f *repositoryTransferFixture) models.TaskTransferCommand {
			command := f.command(t, "unproved-storage", forwardRepositoryMapping())
			command.RepositoryProof.Storage = models.TaskTransferStorageUnproved
			return command
		}, repoerrors.TaskTransferRepositoryRuntimeBusy},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
			command := tc.prepare(t, fixture)
			before := fixture.bindings(t)
			_, err := fixture.repo.TransferTask(context.Background(), command)
			if reason, ok := repoerrors.TaskTransferConflictReasonOf(err); !ok || reason != tc.reason {
				t.Fatalf("TransferTask error = %v (reason %q), want %q", err, reason, tc.reason)
			}
			if fixture.placement(t) != "ws-source" {
				t.Fatal("rejected transfer changed task placement")
			}
			identity := map[string]string{}
			for _, repositoryID := range before {
				identity[repositoryID] = repositoryID
			}
			assertRepositoryBindingsMapped(t, before, fixture.bindings(t), identity)
		})
	}
}

func TestTransferTaskRepositoryBindingsIgnoreUnknownRowsOfOtherTasks(t *testing.T) {
	fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
	mustExecTransferTest(t, fixture.repo, `CREATE TABLE task_transfer_repository_probe
		(id TEXT PRIMARY KEY, task_id TEXT NOT NULL, repository_id TEXT NOT NULL)`)
	mustExecTransferTest(t, fixture.repo, `INSERT INTO task_transfer_repository_probe VALUES ('probe', 'other-task', ?)`,
		transferRepoSourceLocal)
	if _, err := fixture.repo.TransferTask(context.Background(),
		fixture.command(t, "unrelated-unknown", forwardRepositoryMapping())); err != nil {
		t.Fatalf("TransferTask with an unrelated unknown row: %v", err)
	}
	var repositoryID string
	if err := fixture.repo.db.Get(&repositoryID, `SELECT repository_id FROM task_transfer_repository_probe WHERE id = 'probe'`); err != nil {
		t.Fatal(err)
	}
	if repositoryID != transferRepoSourceLocal {
		t.Fatalf("unrelated row changed to %q", repositoryID)
	}
}

func TestTransferTaskRepositoryProofInvalidatedUnderReservationStaysRetryable(t *testing.T) {
	runRepositoryProofInvalidatedScenario(t, newRepoForWorkflowSourceTests(t))
}

// runRepositoryProofInvalidatedScenario changes a destination registration
// between preflight and reservation without touching the request's source
// predicate. The durable Web attempt must stay retryable under the same key.
func runRepositoryProofInvalidatedScenario(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, repo)
	command := fixture.command(t, "repository-retry", forwardRepositoryMapping())
	command.DurableRejection = true
	mustExecTransferTest(t, repo, `UPDATE repositories SET updated_at = ? WHERE id = ?`,
		time.Now().UTC().Add(time.Minute), transferRepoDestinationGitHub)

	_, err := repo.TransferTask(ctx, command)
	if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferRepositoryMappingRequired {
		t.Fatalf("stale proof error = %v, want repository_mapping_required", err)
	}
	if results := repositoryTransferAuditResults(t, repo, command.IdempotencyKey); strings.Join(results, ",") != "conflict" {
		t.Fatalf("stale proof audit = %v, want one conflict row", results)
	}
	if fixture.placement(t) != "ws-source" {
		t.Fatal("stale proof changed placement")
	}

	command.RepositoryProof = fixture.proof(t, "ws-destination", forwardRepositoryMapping())
	receipt, err := repo.TransferTask(ctx, command)
	if err != nil {
		t.Fatalf("same-key retry with a current proof: %v", err)
	}
	command.RepositoryProof = nil
	replay, err := repo.TransferTask(ctx, command)
	if err != nil || !replay.IdempotentReplay || replay.OperationID != receipt.OperationID {
		t.Fatalf("replay = %+v, %v", replay, err)
	}
}

func TestTransferTaskRepositoryOneSidedProviderIDStaysRetryable(t *testing.T) {
	runRepositoryOneSidedProviderIDScenario(t, newRepoForWorkflowSourceTests(t))
}

// runRepositoryOneSidedProviderIDScenario backfills the provider repository ID
// on the destination registration only. The PR watch and link stay
// equivalent by host, owner, and name, so a durable Web attempt is a
// retryable storage refusal, never a terminal barrier, and commits once
// retained storage is proved.
func runRepositoryOneSidedProviderIDScenario(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, repo)
	mustExecTransferTest(t, repo, `UPDATE repositories SET provider_repo_id = '42' WHERE id = ?`, transferRepoDestinationGitHub)
	command := fixture.command(t, "one-sided-provider-id", forwardRepositoryMapping())
	command.DurableRejection = true
	command.RepositoryProof.Storage = models.TaskTransferStorageUnproved

	_, err := repo.TransferTask(ctx, command)
	if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferRepositoryRuntimeBusy {
		t.Fatalf("unproved transfer error = %v, want repository_runtime_busy", err)
	}
	if results := repositoryTransferAuditResults(t, repo, command.IdempotencyKey); strings.Join(results, ",") != "conflict" {
		t.Fatalf("audit = %v, want one non-barrier conflict row", results)
	}
	if fixture.placement(t) != "ws-source" {
		t.Fatal("unproved transfer changed placement")
	}

	command.RepositoryProof = fixture.proof(t, "ws-destination", forwardRepositoryMapping())
	if _, err := repo.TransferTask(ctx, command); err != nil {
		t.Fatalf("same-key transfer with proved storage: %v", err)
	}
	var watchRepositoryID string
	if err := repo.db.Get(&watchRepositoryID, repo.db.Rebind(`SELECT repository_id FROM github_pr_watches WHERE id = 'pr-watch'`)); err != nil {
		t.Fatalf("read PR watch: %v", err)
	}
	if watchRepositoryID != transferRepoDestinationGitHub {
		t.Fatalf("PR watch repository = %q, want destination", watchRepositoryID)
	}
}

func TestTransferTaskRepositoryUnsupportedContextIsTerminalForDurableRequests(t *testing.T) {
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
	mustExecTransferTest(t, fixture.repo, `UPDATE task_repositories SET branch_policy_id = 'policy-source' WHERE id = 'tr-local'`)
	command := fixture.command(t, "repository-terminal", forwardRepositoryMapping())
	command.DurableRejection = true
	if _, err := fixture.repo.TransferTask(ctx, command); !errors.Is(err, repoerrors.ErrTaskTransferConflict) {
		t.Fatalf("unsupported context error = %v", err)
	}
	if results := repositoryTransferAuditResults(t, fixture.repo, command.IdempotencyKey); strings.Join(results, ",") != "failed" {
		t.Fatalf("unsupported context audit = %v, want one failed barrier", results)
	}
	mustExecTransferTest(t, fixture.repo, `UPDATE task_repositories SET branch_policy_id = '' WHERE id = 'tr-local'`)
	command.RepositoryProof = fixture.proof(t, "ws-destination", forwardRepositoryMapping())
	_, err := fixture.repo.TransferTask(ctx, command)
	if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferOperationRejected {
		t.Fatalf("exact retry after terminal rejection = %v, want operation_rejected", err)
	}
	if fixture.placement(t) != "ws-source" {
		t.Fatal("terminal rejection changed placement")
	}
}

func TestTransferTaskRepositoryRemoteContributionIsUnsupported(t *testing.T) {
	runRepositoryRemoteContributionScenario(t, newRepoForWorkflowSourceTests)
}

// runRepositoryRemoteContributionScenario persists a remote contribution on a
// source attachment. Even with proved storage, the move is a terminal
// rejection that leaves placement, bindings, and the binding metadata intact.
func runRepositoryRemoteContributionScenario(t *testing.T, newRepo func(*testing.T) *Repository) {
	t.Helper()
	valid := models.RemoteContribution{
		Version: models.RemoteContributionVersion, Provider: models.RemoteContributionProviderGitHub,
		Kind: models.RemoteContributionKindPullRequest, CanonicalURL: "https://github.com/acme/widgets/pull/7",
		Number: 7, State: models.RemoteContributionStateOpen, BaseBranch: "main", HeadBranch: "fix/widgets",
		HeadSHA: "0123456789abcdef0123456789abcdef01234567",
		SourceRepository: models.RemoteContributionRepository{
			Host: "github.com", Path: "contributor/widgets", ProviderID: "42",
			RemoteURL: "https://github.com/contributor/widgets.git",
		},
		CollaborationAllowed: true,
	}
	for _, tc := range []struct {
		name     string
		metadata func(t *testing.T) map[string]interface{}
	}{
		{"valid binding", func(t *testing.T) map[string]interface{} {
			metadata := map[string]interface{}{}
			if err := models.PutRemoteContribution(metadata, &valid); err != nil {
				t.Fatalf("PutRemoteContribution: %v", err)
			}
			return metadata
		}},
		{"malformed binding", func(*testing.T) map[string]interface{} {
			return map[string]interface{}{models.RemoteContributionMetadataKey: map[string]interface{}{"version": 99}}
		}},
		{"managed destination", func(*testing.T) map[string]interface{} {
			return map[string]interface{}{models.ContributionDestinationMetadataKey: map[string]interface{}{
				"version": 1, "credential_binding": map[string]interface{}{"source": "pat", "login": "dev", "credential_generation": 1}}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			fixture := newRepositoryTransferFixture(t, newRepo(t))
			if err := fixture.repo.CreateTaskRepository(ctx, &models.TaskRepository{
				ID: "tr-contribution", TaskID: fixture.task.ID, RepositoryID: transferRepoSourceGitHub,
				BaseBranch: "release", Metadata: tc.metadata(t),
			}); err != nil {
				t.Fatalf("CreateTaskRepository: %v", err)
			}
			var storedMetadata string
			readMetadata := func() string {
				var metadata string
				if err := fixture.repo.db.Get(&metadata, fixture.repo.db.Rebind(
					`SELECT metadata FROM task_repositories WHERE id = 'tr-contribution'`)); err != nil {
					t.Fatalf("read contribution metadata: %v", err)
				}
				return metadata
			}
			storedMetadata = readMetadata()
			before := fixture.bindings(t)
			command := fixture.command(t, "remote-contribution", forwardRepositoryMapping())
			command.DurableRejection = true

			_, err := fixture.repo.TransferTask(ctx, command)
			if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferRepositoryUnsupported {
				t.Fatalf("TransferTask error = %v, want repository_context_unsupported", err)
			}
			if results := repositoryTransferAuditResults(t, fixture.repo, command.IdempotencyKey); strings.Join(results, ",") != "failed" {
				t.Fatalf("audit = %v, want one failed barrier", results)
			}
			if fixture.placement(t) != "ws-source" {
				t.Fatal("rejected transfer changed placement")
			}
			identity := map[string]string{}
			for _, repositoryID := range before {
				identity[repositoryID] = repositoryID
			}
			assertRepositoryBindingsMapped(t, before, fixture.bindings(t), identity)
			if got := readMetadata(); got != storedMetadata {
				t.Fatalf("contribution metadata changed: %s, want %s", got, storedMetadata)
			}
		})
	}
}

func repositoryTransferAuditResults(t *testing.T, repo *Repository, key string) []string {
	t.Helper()
	var results []string
	if err := repo.db.Select(&results, repo.db.Rebind(
		`SELECT result FROM task_transfer_audit WHERE idempotency_key = ? ORDER BY created_at, id`), key); err != nil {
		t.Fatalf("read audit: %v", err)
	}
	return results
}
