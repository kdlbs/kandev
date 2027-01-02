package service

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/worktree"
)

// stubWorktreeRecovery implements WorktreeProvider + BranchStatusProber.
type stubWorktreeRecovery struct {
	worktrees     []*worktree.Worktree
	historyErr    error
	statuses      map[string]string // branch → status
	exactStatuses map[string]string
	probeCalls    int
	exactCalls    int
}

type sqliteBranchHistoryProbe struct {
	store        *worktree.SQLiteStore
	historyCalls int
	statusCalls  int
}

func (s *sqliteBranchHistoryProbe) OnTaskDeleted(context.Context, string) error { return nil }
func (s *sqliteBranchHistoryProbe) ListBranchHistoryByTaskID(
	ctx context.Context,
	taskID string,
) ([]*worktree.Worktree, error) {
	s.historyCalls++
	return s.store.ListBranchHistoryByTaskID(ctx, taskID)
}
func (s *sqliteBranchHistoryProbe) BranchRecoveryStatus(context.Context, string, string) string {
	s.statusCalls++
	return worktree.BranchStatusLocal
}

func (s *stubWorktreeRecovery) OnTaskDeleted(context.Context, string) error { return nil }
func (s *stubWorktreeRecovery) GetAllByTaskID(context.Context, string) ([]*worktree.Worktree, error) {
	return s.worktrees, nil
}
func (s *stubWorktreeRecovery) ListBranchHistoryByTaskID(context.Context, string) ([]*worktree.Worktree, error) {
	return s.worktrees, s.historyErr
}
func (s *stubWorktreeRecovery) BranchRecoveryStatus(_ context.Context, _, branch string) string {
	s.probeCalls++
	return s.statuses[branch]
}
func (s *stubWorktreeRecovery) RecoverBranchStatus(_ context.Context, wt *worktree.Worktree) string {
	s.exactCalls++
	if status := s.exactStatuses[wt.Branch]; status != "" {
		return status
	}
	return s.statuses[wt.Branch]
}

type stubRepositoryNames struct {
	repository.RepositoryEntityRepository
	names map[string]string
}

func (s *stubRepositoryNames) GetRepository(_ context.Context, id string) (*models.Repository, error) {
	return &models.Repository{ID: id, Name: s.names[id]}, nil
}

// stubTaskRepoRepo supplies repository reads used by branch recovery and task events.
type stubTaskRepoRepo struct {
	repository.TaskRepoRepository
	repos   []*models.TaskRepository
	updated []*models.TaskRepository
	listErr error
}

func (s *stubTaskRepoRepo) ListTaskRepositories(context.Context, string) ([]*models.TaskRepository, error) {
	return s.repos, s.listErr
}
func (s *stubTaskRepoRepo) ListTaskRepositoriesByTaskIDs(
	_ context.Context,
	taskIDs []string,
) (map[string][]*models.TaskRepository, error) {
	requested := make(map[string]struct{}, len(taskIDs))
	for _, taskID := range taskIDs {
		requested[taskID] = struct{}{}
	}
	grouped := make(map[string][]*models.TaskRepository)
	for _, repo := range s.repos {
		if _, ok := requested[repo.TaskID]; ok {
			grouped[repo.TaskID] = append(grouped[repo.TaskID], repo)
		}
	}
	return grouped, nil
}
func (s *stubTaskRepoRepo) UpdateTaskRepository(_ context.Context, tr *models.TaskRepository) error {
	s.updated = append(s.updated, tr)
	return nil
}

func recoveryTestService(t *testing.T, wt *stubWorktreeRecovery, repos *stubTaskRepoRepo) (*Service, *MockEventBus) {
	t.Helper()
	svc, eventBus, _ := createTestService(t)
	svc.SetWorktreeCleanup(wt)
	svc.taskRepos = repos
	return svc, eventBus
}

func mustRecoverTaskBranches(t *testing.T, svc *Service, taskID string) []BranchRecovery {
	t.Helper()
	out, err := svc.RecoverTaskBranches(context.Background(), taskID)
	if err != nil {
		t.Fatalf("recover task branches: %v", err)
	}
	return out
}

func TestRecoverTaskBranches_RestoresCheckoutBranchWhenBranchSurvives(t *testing.T) {
	wt := &stubWorktreeRecovery{
		worktrees: []*worktree.Worktree{{
			RepositoryID:   "repo-1",
			RepositoryPath: "/repos/one",
			Branch:         "feature/old-work",
		}},
		statuses: map[string]string{"feature/old-work": worktree.BranchStatusRemote},
	}
	repos := &stubTaskRepoRepo{
		repos: []*models.TaskRepository{{TaskID: "task-1", RepositoryID: "repo-1"}},
	}
	svc, eventBus := recoveryTestService(t, wt, repos)
	if err := svc.tasks.CreateTask(context.Background(), &models.Task{
		ID: "task-1", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-1", Title: "t",
	}); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	eventBus.ClearEvents()

	out := mustRecoverTaskBranches(t, svc, "task-1")
	if len(out) != 1 {
		t.Fatalf("recovery entries = %d, want 1", len(out))
	}
	if out[0].Status != worktree.BranchStatusRemote || out[0].Branch != "feature/old-work" {
		t.Errorf("recovery = %+v, want remote feature/old-work", out[0])
	}
	if len(repos.updated) != 1 || repos.updated[0].CheckoutBranch != "feature/old-work" {
		t.Fatalf("checkout_branch not restored: updated = %+v", repos.updated)
	}
	// checkout_branch rides on task events — a successful restore must
	// re-publish task.updated so WS clients pick up the repository change.
	published := eventBus.GetPublishedEvents()
	found := false
	for _, ev := range published {
		if ev.Type == events.TaskUpdated {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a %s event after checkout_branch restore, got %d events", events.TaskUpdated, len(published))
	}
}

func TestRecoverTaskBranches_MissingBranchReportsWithoutUpdate(t *testing.T) {
	wt := &stubWorktreeRecovery{
		worktrees: []*worktree.Worktree{{
			RepositoryID:   "repo-1",
			RepositoryPath: "/repos/one",
			Branch:         "feature/never-pushed",
		}},
		statuses: map[string]string{"feature/never-pushed": worktree.BranchStatusMissing},
	}
	repos := &stubTaskRepoRepo{
		repos: []*models.TaskRepository{{TaskID: "task-1", RepositoryID: "repo-1"}},
	}
	svc, _ := recoveryTestService(t, wt, repos)

	out := mustRecoverTaskBranches(t, svc, "task-1")
	if len(out) != 1 || out[0].Status != worktree.BranchStatusMissing {
		t.Fatalf("recovery = %+v, want single missing entry", out)
	}
	if len(repos.updated) != 0 {
		t.Errorf("checkout_branch must not be written for a missing branch: %+v", repos.updated)
	}
}

func TestRecoverTaskBranches_ReportsUnknownWhenRepositoryPathIsUnavailable(t *testing.T) {
	wt := &stubWorktreeRecovery{
		worktrees: []*worktree.Worktree{{
			RepositoryID: "repo-1", Branch: "feature/unavailable",
		}},
		exactStatuses: map[string]string{"feature/unavailable": worktree.BranchStatusUnknown},
	}
	repos := &stubTaskRepoRepo{
		repos: []*models.TaskRepository{{TaskID: "task-1", RepositoryID: "repo-1"}},
	}
	svc, _ := recoveryTestService(t, wt, repos)

	out := mustRecoverTaskBranches(t, svc, "task-1")
	if len(out) != 1 || out[0].Status != worktree.BranchStatusUnknown {
		t.Fatalf("recovery = %+v, want one unknown result", out)
	}
	if len(repos.updated) != 0 {
		t.Fatalf("checkout_branch updates = %+v, want no update", repos.updated)
	}
}

func TestRecoverTaskBranches_OnlyRestoresLocalOrRemote(t *testing.T) {
	statuses := map[string]string{
		"feature/local":   worktree.BranchStatusLocal,
		"feature/remote":  worktree.BranchStatusRemote,
		"feature/missing": worktree.BranchStatusMissing,
		"feature/changed": worktree.BranchStatusChanged,
		"feature/unknown": worktree.BranchStatusUnknown,
	}
	wt := &stubWorktreeRecovery{exactStatuses: statuses, statuses: statuses}
	repos := &stubTaskRepoRepo{}
	for i, branch := range []string{"feature/local", "feature/remote", "feature/missing", "feature/changed", "feature/unknown"} {
		repoID := "repo-" + branch[len("feature/"):]
		wt.worktrees = append(wt.worktrees, &worktree.Worktree{
			RepositoryID: repoID, RepositoryPath: "/repos/" + repoID, Branch: branch, BranchSlug: branch,
			CreatedAt: time.Unix(int64(i+1), 0),
		})
		repos.repos = append(repos.repos, &models.TaskRepository{TaskID: "task-1", RepositoryID: repoID})
	}
	svc, _ := recoveryTestService(t, wt, repos)

	out := mustRecoverTaskBranches(t, svc, "task-1")
	if len(out) != len(statuses) {
		t.Fatalf("recovery entries = %d, want %d", len(out), len(statuses))
	}
	if wt.exactCalls != len(statuses) || wt.probeCalls != 0 {
		t.Fatalf("recovery probes = exact %d, simple %d; want one exact probe per branch", wt.exactCalls, wt.probeCalls)
	}
	if len(repos.updated) != 2 {
		t.Fatalf("checkout_branch updates = %+v, want only local and remote", repos.updated)
	}
	updatedBranches := map[string]bool{}
	for _, repo := range repos.updated {
		updatedBranches[repo.CheckoutBranch] = true
	}
	if !updatedBranches["feature/local"] || !updatedBranches["feature/remote"] {
		t.Fatalf("checkout_branch updates = %v, want local and remote", updatedBranches)
	}
}

func TestRecoverTaskBranchesReturnsErrorWhenInputsCannotBeRead(t *testing.T) {
	tests := []struct {
		name  string
		wt    *stubWorktreeRecovery
		repos *stubTaskRepoRepo
	}{
		{
			name: "branch history",
			wt: &stubWorktreeRecovery{
				historyErr: errors.New("history read failed"),
				worktrees:  []*worktree.Worktree{{RepositoryID: "repo-1", Branch: "feature/one"}},
			},
			repos: &stubTaskRepoRepo{repos: []*models.TaskRepository{{TaskID: "task-1", RepositoryID: "repo-1"}}},
		},
		{
			name: "task repository attachments",
			wt: &stubWorktreeRecovery{
				worktrees: []*worktree.Worktree{{RepositoryID: "repo-1", Branch: "feature/one"}},
			},
			repos: &stubTaskRepoRepo{listErr: errors.New("attachment read failed")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := recoveryTestService(t, tt.wt, tt.repos)
			out, err := svc.RecoverTaskBranches(context.Background(), "task-1")
			if err == nil {
				t.Fatal("recovery returned no error for unreadable inputs")
			}
			if out != nil {
				t.Fatalf("recovery results = %+v, want none", out)
			}
			if tt.wt.exactCalls != 0 || tt.wt.probeCalls != 0 || len(tt.repos.updated) != 0 {
				t.Fatalf("probe calls = exact %d simple %d, updates = %+v", tt.wt.exactCalls, tt.wt.probeCalls, tt.repos.updated)
			}
		})
	}
}

func TestRecoverTaskBranches_ReportsEachBranchIdentity(t *testing.T) {
	old := time.Now().Add(-time.Hour)
	recent := time.Now().Add(-time.Minute)
	wt := &stubWorktreeRecovery{
		worktrees: []*worktree.Worktree{
			{RepositoryID: "repo-shared", RepositoryPath: "/repos/shared", Branch: "feature/api-old", BranchSlug: "", CreatedAt: old},
			{RepositoryID: "repo-shared", RepositoryPath: "/repos/shared", Branch: "feature/api", BranchSlug: "", CreatedAt: recent},
			{RepositoryID: "repo-shared", RepositoryPath: "/repos/shared", Branch: "feature/api-deleted", BranchSlug: "", Status: worktree.StatusDeleted, CreatedAt: recent.Add(time.Hour)},
			{RepositoryID: "repo-shared", RepositoryPath: "/repos/shared", Branch: "feature/ui", BranchSlug: "ui", CreatedAt: recent},
			{RepositoryID: "repo-shared", RepositoryPath: "/repos/shared", Branch: "feature/detached", BranchSlug: "detached", Status: models.TaskEnvironmentRepoStatusDetached, CreatedAt: recent},
			{RepositoryID: "repo-single", RepositoryPath: "/repos/single", Branch: "feature/web-old", BranchSlug: "web", CreatedAt: old},
			{RepositoryID: "repo-single", RepositoryPath: "/repos/single", Branch: "feature/web", BranchSlug: "web", CreatedAt: recent},
		},
		exactStatuses: map[string]string{
			"feature/api": worktree.BranchStatusLocal,
			"feature/ui":  worktree.BranchStatusRemote,
			"feature/web": worktree.BranchStatusRemote,
		},
	}
	repos := &stubTaskRepoRepo{repos: []*models.TaskRepository{
		{TaskID: "task-1", RepositoryID: "repo-shared", CheckoutBranch: "feature/api"},
		{TaskID: "task-1", RepositoryID: "repo-shared", CheckoutBranch: "feature/ui"},
		{TaskID: "task-1", RepositoryID: "repo-single"},
	}}
	svc, _ := recoveryTestService(t, wt, repos)
	svc.repoEntities = &stubRepositoryNames{names: map[string]string{"repo-shared": "api", "repo-single": "web"}}

	out := mustRecoverTaskBranches(t, svc, "task-1")
	if len(out) != 3 {
		t.Fatalf("recovery entries = %+v, want one result per attachment identity", out)
	}
	want := []BranchRecovery{
		{TaskID: "task-1", RepositoryID: "repo-shared", RepositoryName: "api", Branch: "feature/api", Status: worktree.BranchStatusLocal},
		{TaskID: "task-1", RepositoryID: "repo-shared", RepositoryName: "api", Branch: "feature/ui", Status: worktree.BranchStatusRemote},
		{TaskID: "task-1", RepositoryID: "repo-single", RepositoryName: "web", Branch: "feature/web", Status: worktree.BranchStatusRemote},
	}
	for i := range want {
		if out[i] != want[i] {
			t.Errorf("recovery[%d] = %+v, want %+v", i, out[i], want[i])
		}
	}
	if len(repos.updated) != 1 || repos.updated[0].RepositoryID != "repo-single" || repos.updated[0].CheckoutBranch != "feature/web" {
		t.Fatalf("checkout_branch updates = %+v, want only the singly attached repository", repos.updated)
	}
}

func TestRecoverTaskBranches_AfterArchiveCleanup(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	const taskID = "task-branch-history"
	if err := svc.tasks.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-1", Title: "branch history",
	}); err != nil {
		t.Fatalf("seed task: %v", err)
	}

	store, err := worktree.NewSQLiteStore(repo.DBX(), repo.DBX())
	if err != nil {
		t.Fatalf("new worktree store: %v", err)
	}
	manager, err := worktree.NewManager(worktree.Config{TasksBasePath: t.TempDir()}, store, logger.Default())
	if err != nil {
		t.Fatalf("new worktree manager: %v", err)
	}
	svc.SetWorktreeCleanup(manager)
	if _, err := repo.DB().ExecContext(ctx, `
		INSERT INTO workspaces (id, name, created_at, updated_at)
		VALUES ('ws-1', 'Workspace', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}

	type repositorySeed struct {
		id     string
		name   string
		path   string
		branch string
	}
	repositories := []repositorySeed{
		{id: "repo-history-a", name: "api", path: initRecoveryGitRepo(t, "feature/new"), branch: "feature/new"},
		{id: "repo-history-b", name: "web", path: initRecoveryGitRepo(t, "feature/web"), branch: "feature/web"},
		{id: "repo-history-detached", name: "detached", path: initRecoveryGitRepo(t, "feature/detached"), branch: "feature/detached"},
	}
	gitInRecoveryTest(t, repositories[0].path, "branch", "feature/old")
	for _, repository := range repositories {
		if _, err := repo.DB().ExecContext(ctx, `
			INSERT INTO repositories (id, workspace_id, name, source_type, local_path, created_at, updated_at)
			VALUES (?, 'ws-1', ?, 'local', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		`, repository.id, repository.name, repository.path); err != nil {
			t.Fatalf("seed repository %s: %v", repository.id, err)
		}
	}
	const environmentID = "env-history"
	const sessionID = "session-history"
	if _, err := repo.DB().ExecContext(ctx, `
		INSERT INTO task_environments (id, task_id, executor_type, status, workspace_path, created_at, updated_at)
		VALUES (?, ?, 'worktree', 'ready', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, environmentID, taskID, filepath.Join(t.TempDir(), environmentID)); err != nil {
		t.Fatalf("seed environment: %v", err)
	}
	if _, err := repo.DB().ExecContext(ctx, `
		INSERT INTO task_sessions (id, task_id, state, task_environment_id, started_at, updated_at)
		VALUES (?, ?, 'COMPLETED', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, sessionID, taskID, environmentID); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	compactHead := gitInRecoveryTest(t, repositories[1].path, "rev-parse", repositories[1].branch)
	gitInRecoveryTest(t, repositories[1].path, "branch", "-D", repositories[1].branch)
	branchRows := []struct {
		id, repositoryID, branch, slug, recoveryHead string
		createdAt                                    time.Time
	}{
		{"wt-history-old-empty", repositories[0].id, "feature/old", "", "", time.Now().Add(-time.Hour)},
		{"wt-history-new-named", repositories[0].id, repositories[0].branch, "primary", "", time.Now().Add(-time.Minute)},
		{"wt-history-web", repositories[1].id, repositories[1].branch, "web", compactHead, time.Now()},
		{"wt-history-detached", repositories[2].id, repositories[2].branch, "detached", "", time.Now()},
	}
	for _, branch := range branchRows {
		repositoryPath := repositories[0].path
		switch branch.repositoryID {
		case repositories[1].id:
			repositoryPath = repositories[1].path
		case repositories[2].id:
			repositoryPath = repositories[2].path
		}
		if err := store.CreateWorktree(ctx, &worktree.Worktree{
			ID: branch.id, SessionID: sessionID, TaskID: taskID, TaskEnvironmentID: environmentID,
			RepositoryID: branch.repositoryID, RepositoryPath: repositoryPath,
			Path: filepath.Join(t.TempDir(), branch.id), Branch: branch.branch, BranchSlug: branch.slug,
			BranchOwner: worktree.BranchOwnerManaged, RecoveryHeadSHA: branch.recoveryHead,
			Status: worktree.StatusActive, CreatedAt: branch.createdAt, UpdatedAt: branch.createdAt,
		}); err != nil {
			t.Fatalf("seed branch record %s: %v", branch.id, err)
		}
		if _, err := repo.DB().ExecContext(ctx, `
			UPDATE task_environment_repos SET status = ?, deleted_at = CURRENT_TIMESTAMP WHERE worktree_id = ?
		`, worktree.StatusDeleted, branch.id); err != nil {
			t.Fatalf("mark branch record %s deleted: %v", branch.id, err)
		}
	}

	repos := &stubTaskRepoRepo{repos: []*models.TaskRepository{
		{TaskID: taskID, RepositoryID: repositories[0].id},
		{TaskID: taskID, RepositoryID: repositories[1].id},
	}}
	svc.taskRepos = repos

	inventory, err := store.GetWorktreesByTaskID(ctx, taskID)
	if err != nil {
		t.Fatalf("get active worktree inventory: %v", err)
	}
	if len(inventory) != 0 {
		t.Fatalf("active inventory = %+v, want deleted worktrees excluded", inventory)
	}

	out, err := svc.RecoverTaskBranches(ctx, taskID)
	if err != nil {
		t.Fatalf("recover task branches after cleanup: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("recovery = %+v, want one branch result for each attached repository", out)
	}
	if out[0].RepositoryID != repositories[0].id || out[0].Branch != repositories[0].branch || out[0].Status != worktree.BranchStatusLocal {
		t.Errorf("newer branch recovery = %+v, want local branch %s", out[0], repositories[0].branch)
	}
	if out[1].RepositoryID != repositories[1].id || out[1].Branch != repositories[1].branch || out[1].Status != worktree.BranchStatusLocal {
		t.Errorf("web branch recovery = %+v, want local branch %s", out[1], repositories[1].branch)
	}
	if len(repos.updated) != 2 {
		t.Fatalf("checkout_branch updates = %+v, want both attached repositories restored", repos.updated)
	}
	for _, updated := range repos.updated {
		if updated.CheckoutBranch == "" {
			t.Errorf("checkout_branch was not restored for %s", updated.RepositoryID)
		}
	}

	history, err := store.ListBranchHistoryByTaskID(ctx, taskID)
	if err != nil {
		t.Fatalf("list branch history after recovery: %v", err)
	}
	if len(history) != 4 {
		t.Fatalf("retained branch history = %d rows, want 4 including detached repository and old empty-slug row", len(history))
	}
}

func TestRecoverTaskBranchesIgnoresRowsWithoutWorktreeID(t *testing.T) {
	for _, executorType := range []models.ExecutorType{models.ExecutorTypeSSH, models.ExecutorTypeLocal} {
		t.Run(string(executorType), func(t *testing.T) {
			svc, _, repo := createTestService(t)
			ctx := context.Background()
			taskID := "task-no-worktree-" + string(executorType)
			if err := svc.tasks.CreateTask(ctx, &models.Task{
				ID: taskID, WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-1", Title: "no worktree",
			}); err != nil {
				t.Fatalf("seed task: %v", err)
			}

			store, err := worktree.NewSQLiteStore(repo.DBX(), repo.DBX())
			if err != nil {
				t.Fatalf("new worktree store: %v", err)
			}
			const repositoryID = "repo-no-worktree"
			if _, err := repo.DB().ExecContext(ctx, `
				INSERT INTO workspaces (id, name, created_at, updated_at)
				VALUES ('ws-1', 'Workspace', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
			`); err != nil {
				t.Fatalf("seed workspace: %v", err)
			}
			if _, err := repo.DB().ExecContext(ctx, `
				INSERT INTO repositories (id, workspace_id, name, source_type, local_path, created_at, updated_at)
				VALUES (?, 'ws-1', ?, 'local', '/repos/no-worktree', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
			`, repositoryID, repositoryID); err != nil {
				t.Fatalf("seed repository: %v", err)
			}
			const environmentID = "env-no-worktree"
			if _, err := repo.DB().ExecContext(ctx, `
				INSERT INTO task_environments (id, task_id, executor_type, status, workspace_path, created_at, updated_at)
				VALUES (?, ?, ?, 'ready', '/tasks/no-worktree', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
			`, environmentID, taskID, string(executorType)); err != nil {
				t.Fatalf("seed %s task environment: %v", executorType, err)
			}
			if _, err := repo.DB().ExecContext(ctx, `
				INSERT INTO task_environment_repos (
					id, task_environment_id, repository_id, branch_slug, worktree_id,
					worktree_branch, worktree_branch_owner, status, created_at, updated_at
				) VALUES (?, ?, ?, '', '', ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
			`, "row-no-worktree", environmentID, repositoryID, "feature/remote-only", worktree.BranchOwnerManaged,
				worktree.StatusActive); err != nil {
				t.Fatalf("seed %s branch tracking row: %v", executorType, err)
			}

			branchProbe := &sqliteBranchHistoryProbe{store: store}
			svc.SetWorktreeCleanup(branchProbe)
			taskRepos := &stubTaskRepoRepo{repos: []*models.TaskRepository{{
				TaskID: taskID, RepositoryID: repositoryID,
			}}}
			svc.taskRepos = taskRepos

			recovery, err := svc.RecoverTaskBranches(ctx, taskID)
			if err != nil {
				t.Fatalf("recover task branches: %v", err)
			}
			if len(recovery) != 0 {
				t.Fatalf("recovery = %+v, want no branch without a worktree ID", recovery)
			}
			if branchProbe.historyCalls != 1 || branchProbe.statusCalls != 0 {
				t.Fatalf("branch history/probe calls = %d/%d, want one history read and no probe",
					branchProbe.historyCalls, branchProbe.statusCalls)
			}
			if len(taskRepos.updated) != 0 {
				t.Fatalf("checkout_branch writes = %+v, want none", taskRepos.updated)
			}
		})
	}
}

func TestRecoverTaskBranchesIncludesLocalWorktreeID(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	const taskID = "task-local-adopted-worktree"
	if err := svc.tasks.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-1", Title: "adopted worktree",
	}); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	if _, err := repo.DB().ExecContext(ctx, `
		INSERT INTO workspaces (id, name, created_at, updated_at)
		VALUES ('ws-1', 'Workspace', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	const repositoryID = "repo-local-adopted-worktree"
	if _, err := repo.DB().ExecContext(ctx, `
		INSERT INTO repositories (id, workspace_id, name, source_type, local_path, created_at, updated_at)
		VALUES (?, 'ws-1', 'adopted', 'local', '/repos/adopted', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, repositoryID); err != nil {
		t.Fatalf("seed repository: %v", err)
	}
	const environmentID = "env-local-adopted-worktree"
	if _, err := repo.DB().ExecContext(ctx, `
		INSERT INTO task_environments (id, task_id, executor_type, status, workspace_path, created_at, updated_at)
		VALUES (?, ?, ?, 'ready', '/tasks/adopted', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, environmentID, taskID, string(models.ExecutorTypeLocal)); err != nil {
		t.Fatalf("seed local task environment: %v", err)
	}
	const branch = "feature/adopted"
	if _, err := repo.DB().ExecContext(ctx, `
		INSERT INTO task_environment_repos (
			id, task_environment_id, repository_id, branch_slug, worktree_id,
			worktree_branch, worktree_branch_owner, status, created_at, updated_at
		) VALUES ('row-local-adopted', ?, ?, 'adopted', 'wt-local-adopted', ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, environmentID, repositoryID, branch, worktree.BranchOwnerManaged, worktree.StatusActive); err != nil {
		t.Fatalf("seed adopted worktree: %v", err)
	}

	store, err := worktree.NewSQLiteStore(repo.DBX(), repo.DBX())
	if err != nil {
		t.Fatalf("new worktree store: %v", err)
	}
	branchProbe := &sqliteBranchHistoryProbe{store: store}
	svc.SetWorktreeCleanup(branchProbe)
	taskRepos := &stubTaskRepoRepo{repos: []*models.TaskRepository{{TaskID: taskID, RepositoryID: repositoryID}}}
	svc.taskRepos = taskRepos

	recovery, err := svc.RecoverTaskBranches(ctx, taskID)
	if err != nil {
		t.Fatalf("recover task branches: %v", err)
	}
	if len(recovery) != 1 || recovery[0].Branch != branch || recovery[0].Status != worktree.BranchStatusLocal {
		t.Fatalf("recovery = %+v, want the adopted local worktree branch", recovery)
	}
	if branchProbe.historyCalls != 1 || branchProbe.statusCalls != 1 {
		t.Fatalf("branch history/probe calls = %d/%d, want one each", branchProbe.historyCalls, branchProbe.statusCalls)
	}
	if len(taskRepos.updated) != 1 || taskRepos.updated[0].CheckoutBranch != branch {
		t.Fatalf("checkout_branch updates = %+v, want %q", taskRepos.updated, branch)
	}
}

func initRecoveryGitRepo(t *testing.T, branch string) string {
	t.Helper()
	repositoryPath := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repositoryPath, 0o755); err != nil {
		t.Fatalf("create repository directory: %v", err)
	}
	gitInRecoveryTest(t, repositoryPath, "init", "--initial-branch=main")
	gitInRecoveryTest(t, repositoryPath, "config", "user.name", "Kandev Test")
	gitInRecoveryTest(t, repositoryPath, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(repositoryPath, "README.md"), []byte("branch recovery\n"), 0o644); err != nil {
		t.Fatalf("write repository file: %v", err)
	}
	gitInRecoveryTest(t, repositoryPath, "add", "README.md")
	gitInRecoveryTest(t, repositoryPath, "commit", "-m", "initial")
	gitInRecoveryTest(t, repositoryPath, "branch", branch)
	return repositoryPath
}

func gitInRecoveryTest(t *testing.T, repositoryPath string, args ...string) string {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = repositoryPath
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, output)
	}
	return strings.TrimSpace(string(output))
}

func TestRecoverTaskBranches_UsesExactCompactedHeadRecovery(t *testing.T) {
	wt := &stubWorktreeRecovery{
		worktrees: []*worktree.Worktree{{
			RepositoryID: "repo-1", RepositoryPath: "/repos/one", Branch: "feature/compacted",
			BranchOwner: worktree.BranchOwnerManaged, RecoveryHeadSHA: "accepted-head",
		}},
		statuses:      map[string]string{"feature/compacted": worktree.BranchStatusMissing},
		exactStatuses: map[string]string{"feature/compacted": worktree.BranchStatusLocal},
	}
	repos := &stubTaskRepoRepo{repos: []*models.TaskRepository{{TaskID: "task-1", RepositoryID: "repo-1"}}}
	svc, _ := recoveryTestService(t, wt, repos)

	out := mustRecoverTaskBranches(t, svc, "task-1")
	if len(out) != 1 || out[0].Status != worktree.BranchStatusLocal {
		t.Fatalf("recovery = %+v, want exact local recovery", out)
	}
	if len(repos.updated) != 1 || repos.updated[0].CheckoutBranch != "feature/compacted" {
		t.Fatalf("checkout branch was not restored after exact recovery: %+v", repos.updated)
	}
}

func TestRecoverTaskBranches_NeverOverwritesExistingCheckoutBranch(t *testing.T) {
	wt := &stubWorktreeRecovery{
		worktrees: []*worktree.Worktree{{
			RepositoryID:   "repo-1",
			RepositoryPath: "/repos/one",
			Branch:         "feature/old-work",
		}},
		statuses: map[string]string{"feature/old-work": worktree.BranchStatusLocal},
	}
	repos := &stubTaskRepoRepo{
		repos: []*models.TaskRepository{{
			TaskID: "task-1", RepositoryID: "repo-1", CheckoutBranch: "pr-head-branch",
		}},
	}
	svc, _ := recoveryTestService(t, wt, repos)

	_ = mustRecoverTaskBranches(t, svc, "task-1")
	if len(repos.updated) != 0 {
		t.Errorf("existing checkout_branch (PR head) must not be overwritten: %+v", repos.updated)
	}
}

func TestRecoverTaskBranches_PicksNewestWorktreePerRepo(t *testing.T) {
	old := time.Now().Add(-2 * time.Hour)
	recent := time.Now().Add(-time.Minute)
	wt := &stubWorktreeRecovery{
		worktrees: []*worktree.Worktree{
			{RepositoryID: "repo-1", RepositoryPath: "/repos/one", Branch: "feature/first-session", BranchSlug: "session", CreatedAt: old},
			{RepositoryID: "repo-1", RepositoryPath: "/repos/one", Branch: "feature/latest-session", BranchSlug: "session", CreatedAt: recent},
		},
		statuses: map[string]string{
			"feature/first-session":  worktree.BranchStatusLocal,
			"feature/latest-session": worktree.BranchStatusLocal,
		},
	}
	repos := &stubTaskRepoRepo{
		repos: []*models.TaskRepository{{TaskID: "task-1", RepositoryID: "repo-1"}},
	}
	svc, _ := recoveryTestService(t, wt, repos)

	out := mustRecoverTaskBranches(t, svc, "task-1")
	if len(out) != 1 || out[0].Branch != "feature/latest-session" {
		t.Fatalf("recovery = %+v, want single entry for the newest branch", out)
	}
	if len(repos.updated) != 1 || repos.updated[0].CheckoutBranch != "feature/latest-session" {
		t.Fatalf("checkout_branch = %+v, want feature/latest-session", repos.updated)
	}
}
