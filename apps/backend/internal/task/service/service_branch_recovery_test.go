package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/worktree"
)

// stubWorktreeRecovery implements WorktreeProvider + BranchStatusProber.
type stubWorktreeRecovery struct {
	worktrees     []*worktree.Worktree
	statuses      map[string]string // branch → status
	exactStatuses map[string]string
}

func (s *stubWorktreeRecovery) OnTaskDeleted(context.Context, string) error { return nil }
func (s *stubWorktreeRecovery) GetAllByTaskID(context.Context, string) ([]*worktree.Worktree, error) {
	return s.worktrees, nil
}
func (s *stubWorktreeRecovery) BranchRecoveryStatus(_ context.Context, _, branch string) string {
	return s.statuses[branch]
}
func (s *stubWorktreeRecovery) RecoverBranchStatus(_ context.Context, wt *worktree.Worktree) string {
	if status := s.exactStatuses[wt.Branch]; status != "" {
		return status
	}
	return s.statuses[wt.Branch]
}

// stubTaskRepoRepo supplies repository reads used by branch recovery and task events.
type stubTaskRepoRepo struct {
	repository.TaskRepoRepository
	repos   []*models.TaskRepository
	updated []*models.TaskRepository
}

func (s *stubTaskRepoRepo) ListTaskRepositories(context.Context, string) ([]*models.TaskRepository, error) {
	return s.repos, nil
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

	out := svc.RecoverTaskBranches(context.Background(), "task-1")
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

	out := svc.RecoverTaskBranches(context.Background(), "task-1")
	if len(out) != 1 || out[0].Status != worktree.BranchStatusMissing {
		t.Fatalf("recovery = %+v, want single missing entry", out)
	}
	if len(repos.updated) != 0 {
		t.Errorf("checkout_branch must not be written for a missing branch: %+v", repos.updated)
	}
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

	out := svc.RecoverTaskBranches(context.Background(), "task-1")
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

	svc.RecoverTaskBranches(context.Background(), "task-1")
	if len(repos.updated) != 0 {
		t.Errorf("existing checkout_branch (PR head) must not be overwritten: %+v", repos.updated)
	}
}

func TestRecoverTaskBranches_PicksNewestWorktreePerRepo(t *testing.T) {
	old := time.Now().Add(-2 * time.Hour)
	recent := time.Now().Add(-time.Minute)
	wt := &stubWorktreeRecovery{
		worktrees: []*worktree.Worktree{
			{RepositoryID: "repo-1", RepositoryPath: "/repos/one", Branch: "feature/first-session", CreatedAt: old},
			{RepositoryID: "repo-1", RepositoryPath: "/repos/one", Branch: "feature/latest-session", CreatedAt: recent},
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

	out := svc.RecoverTaskBranches(context.Background(), "task-1")
	if len(out) != 1 || out[0].Branch != "feature/latest-session" {
		t.Fatalf("recovery = %+v, want single entry for the newest branch", out)
	}
	if len(repos.updated) != 1 || repos.updated[0].CheckoutBranch != "feature/latest-session" {
		t.Fatalf("checkout_branch = %+v, want feature/latest-session", repos.updated)
	}
}

type holdObservingTaskRepoRepo struct {
	stubTaskRepoRepo
	observe func()
}

func (s *holdObservingTaskRepoRepo) UpdateTaskRepository(ctx context.Context, tr *models.TaskRepository) error {
	s.observe()
	return s.stubTaskRepoRepo.UpdateTaskRepository(ctx, tr)
}

func TestRecoverTaskBranches_HoldsTheTask(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	svc.SetWorktreeCleanup(&stubWorktreeRecovery{
		worktrees: []*worktree.Worktree{{RepositoryID: "repo-1", RepositoryPath: "/repos/one", Branch: "old"}},
		statuses:  map[string]string{"old": worktree.BranchStatusLocal},
	})
	held := 0
	svc.taskRepos = &holdObservingTaskRepoRepo{
		stubTaskRepoRepo: stubTaskRepoRepo{repos: []*models.TaskRepository{{TaskID: "task-1", RepositoryID: "repo-1"}}},
		observe: func() {
			if err := repo.DB().QueryRow(`SELECT COUNT(*) FROM task_runtime_creations WHERE task_id = 'task-1'`).Scan(&held); err != nil {
				t.Error(err)
			}
		}}
	if err := svc.tasks.CreateTask(ctx, &models.Task{ID: "task-1", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-1", Title: "t"}); err != nil {
		t.Fatal(err)
	}
	if out := svc.RecoverTaskBranches(ctx, "task-1"); len(out) != 1 || held != 1 {
		t.Fatalf("recovered %+v with %d holds, want one of each", out, held)
	}
}

// Two requests with one external ID race, and the loser cannot reserve its task.
func TestCreateTaskFindsTheWinnerWhenItsReservationFails(t *testing.T) {
	for _, raced := range []bool{true, false} {
		t.Run(fmt.Sprintf("raced=%t", raced), func(t *testing.T) { checkCreationWithoutReservation(t, raced) })
	}
}

func checkCreationWithoutReservation(t *testing.T, raced bool) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Workspace"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-1", WorkspaceID: "ws-1", Name: "Board"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateRepository(ctx, &models.Repository{ID: "repo-1", WorkspaceID: "ws-1", Name: "repo", LocalPath: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	winner := &models.Task{ID: "winner", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-1", Title: "t", ExternalID: "one"}
	svc.tasks = &losingTaskRepo{TaskRepository: repo, win: func() error {
		if !raced {
			return nil
		}
		return repo.CreateTask(ctx, winner)
	}}
	result, err := svc.CreateTask(ctx, &CreateTaskRequest{WorkspaceID: "ws-1", WorkflowID: "wf-1", Title: "t", ExternalID: "one",
		Repositories: []TaskRepositoryInput{{RepositoryID: "repo-1", BaseBranch: "main"}}})
	if err != nil || result.Task == nil || (result.Task.ID == "winner") != raced {
		t.Fatalf("CreateTask = %+v, %v; want the winner: %t", result, err, raced)
	}
}

type losingTaskRepo struct {
	repository.TaskRepository
	win func() error
}

func (r *losingTaskRepo) ReserveTaskCreation(context.Context, string) (context.Context, func(context.Context) error, error) {
	if err := r.win(); err != nil {
		return nil, nil, err
	}
	return nil, nil, errors.New("database is locked")
}

// Nothing repeats a base branch update that a pull request has caused.
func TestTaskRowsChangeWithoutAReservation(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	for _, create := range []func() error{
		func() error { return repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Workspace"}) },
		func() error {
			return repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-1", WorkspaceID: "ws-1", Name: "Board"})
		},
		func() error {
			return repo.CreateRepository(ctx, &models.Repository{ID: "repo-1", WorkspaceID: "ws-1", Name: "repo"})
		},
		func() error {
			return repo.CreateTask(ctx, &models.Task{ID: "task-1", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-1", Title: "t"})
		},
		func() error {
			return repo.CreateTaskRepository(ctx, &models.TaskRepository{ID: "attachment", TaskID: "task-1", RepositoryID: "repo-1", BaseBranch: "main"})
		},
		func() error {
			_, err := repo.DB().Exec(`CREATE TRIGGER refuse BEFORE INSERT ON task_runtime_creations BEGIN SELECT RAISE(ABORT, 'reservation unavailable'); END`)
			return err
		},
	} {
		if err := create(); err != nil {
			t.Fatal(err)
		}
	}
	updated, err := svc.UpdateRepositoryBaseBranchFromSystem(ctx, UpdateRepositoryBaseBranchRequest{
		TaskID: "task-1", TaskRepositoryID: "attachment", BaseBranch: "release"})
	if err != nil || updated.BaseBranch != "release" {
		t.Fatalf("UpdateRepositoryBaseBranchFromSystem = %+v, %v", updated, err)
	}
}
