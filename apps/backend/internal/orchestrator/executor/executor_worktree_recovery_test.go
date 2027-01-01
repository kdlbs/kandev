package executor

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

func seedRelocationAdmissionEnvironment(t *testing.T, repo *mockRepository, oldPath string) *models.TaskEnvironment {
	t.Helper()
	row := &models.TaskEnvironmentRepo{
		ID:                "env-repo-relocate",
		TaskEnvironmentID: "env-relocate",
		RepositoryID:      "repo-relocate",
		BranchSlug:        "fix-b",
		WorktreeID:        "wt-relocate",
		WorktreePath:      oldPath,
		WorktreeBranch:    "fix-b",
		WorktreeOrigin:    models.WorktreeOriginAdopted,
		Status:            models.TaskEnvironmentRepoStatusActive,
	}
	env := &models.TaskEnvironment{
		ID:                  "env-relocate",
		TaskID:              "task-owner",
		OwnershipGeneration: 1,
		ExecutorType:        string(models.ExecutorTypeWorktree),
		Status:              models.TaskEnvironmentStatusReady,
		WorkspacePath:       filepath.Dir(oldPath),
		TaskDirName:         "task-owner",
		Repos:               []*models.TaskEnvironmentRepo{row},
	}
	repo.taskEnvironments[env.ID] = env
	repo.taskEnvironmentRepos[env.ID] = env.Repos
	repo.repositories["repo-relocate"] = &models.Repository{
		ID: "repo-relocate", Name: "relocate", LocalPath: "/repos/relocate",
	}
	return env
}

func relocationAdmissionSession(env *models.TaskEnvironment) *models.TaskSession {
	return &models.TaskSession{
		ID:                "session-relocate",
		TaskID:            "task-owner",
		TaskEnvironmentID: env.ID,
		AgentProfileID:    "profile-relocate",
		State:             models.TaskSessionStateCreated,
	}
}

func TestAdmitSelectedWorktreeRecovery_ReconcilesMovedWorktree(t *testing.T) {
	oldPath := filepath.Join(t.TempDir(), "missing-old")
	newPath := filepath.Join(t.TempDir(), "moved-new")
	repo := newMockRepository()
	env := seedRelocationAdmissionEnvironment(t, repo, oldPath)
	session := relocationAdmissionSession(env)
	session.TaskID = "task-borrower"

	refreshed := *env
	rowCopy := *env.Repos[0]
	rowCopy.WorktreePath = newPath
	refreshed.Repos = []*models.TaskEnvironmentRepo{&rowCopy}
	repo.getTaskEnvironmentFunc = func(context.Context, string) (*models.TaskEnvironment, error) {
		return &refreshed, nil
	}

	var reconcileTaskID string
	reconcileCalls := 0
	var admissionRequest worktree.RecoveryAdmissionRequest
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.SetMovedWorktreeReconciler(func(_ context.Context, taskID string) error {
		reconcileCalls++
		reconcileTaskID = taskID
		return nil
	})
	exec.SetSelectedWorktreeRecoveryAdmission(func(_ context.Context, req worktree.RecoveryAdmissionRequest) (*worktree.RecoveryAdmission, error) {
		admissionRequest = req
		return nil, nil
	})

	if _, err := exec.admitSelectedWorktreeRecovery(context.Background(), "task-borrower", session, env, string(models.ExecutorTypeWorktree), false, 0, true); err != nil {
		t.Fatalf("admitSelectedWorktreeRecovery: %v", err)
	}
	if reconcileCalls != 1 {
		t.Fatalf("moved-worktree reconciler calls = %d, want 1", reconcileCalls)
	}
	if reconcileTaskID != "task-owner" {
		t.Fatalf("reconciler task ID = %q, want environment owner task-owner", reconcileTaskID)
	}
	if len(admissionRequest.Slots) != 1 || admissionRequest.Slots[0].Worktree.Path != newPath {
		t.Fatalf("admission slots = %+v, want relocated path %q", admissionRequest.Slots, newPath)
	}
	if len(env.Repos) != 1 || env.Repos[0].WorktreePath != newPath {
		t.Fatalf("environment rows were not reloaded after relocation: %+v", env.Repos)
	}
}

func TestAdmitSelectedWorktreeRecovery_SkipsReconcileForHealthyRoot(t *testing.T) {
	existing := t.TempDir()
	repo := newMockRepository()
	env := seedRelocationAdmissionEnvironment(t, repo, existing)
	session := relocationAdmissionSession(env)

	reconcileCalls := 0
	var admissionRequest worktree.RecoveryAdmissionRequest
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.SetMovedWorktreeReconciler(func(context.Context, string) error {
		reconcileCalls++
		return nil
	})
	exec.SetSelectedWorktreeRecoveryAdmission(func(_ context.Context, req worktree.RecoveryAdmissionRequest) (*worktree.RecoveryAdmission, error) {
		admissionRequest = req
		return nil, nil
	})

	if _, err := exec.admitSelectedWorktreeRecovery(context.Background(), "task-owner", session, env, string(models.ExecutorTypeWorktree), false, 0, true); err != nil {
		t.Fatalf("admitSelectedWorktreeRecovery: %v", err)
	}
	if reconcileCalls != 0 {
		t.Fatalf("healthy environment invoked reconciler %d times, want 0", reconcileCalls)
	}
	if len(admissionRequest.Slots) != 1 || admissionRequest.Slots[0].Worktree.Path != existing {
		t.Fatalf("healthy admission slots = %+v, want %q", admissionRequest.Slots, existing)
	}
}

func TestAdmitSelectedWorktreeRecovery_ReconcileFailureKeepsFailClosedResult(t *testing.T) {
	oldPath := filepath.Join(t.TempDir(), "missing-old")
	repo := newMockRepository()
	env := seedRelocationAdmissionEnvironment(t, repo, oldPath)
	session := relocationAdmissionSession(env)
	reconcileErr := errors.New("moved worktree reconciliation failed")
	missingCheckoutErr := errors.New("recorded branch is checked out in another worktree")

	reconcileCalls := 0
	var admissionRequest worktree.RecoveryAdmissionRequest
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.SetMovedWorktreeReconciler(func(context.Context, string) error {
		reconcileCalls++
		return reconcileErr
	})
	exec.SetSelectedWorktreeRecoveryAdmission(func(_ context.Context, req worktree.RecoveryAdmissionRequest) (*worktree.RecoveryAdmission, error) {
		admissionRequest = req
		return nil, missingCheckoutErr
	})

	_, err := exec.admitSelectedWorktreeRecovery(context.Background(), "task-owner", session, env, string(models.ExecutorTypeWorktree), false, 0, true)
	if !errors.Is(err, missingCheckoutErr) {
		t.Fatalf("admission error = %v, want existing fail-closed error %v", err, missingCheckoutErr)
	}
	if reconcileCalls != 1 {
		t.Fatalf("reconciler calls = %d, want 1", reconcileCalls)
	}
	if len(admissionRequest.Slots) != 1 || admissionRequest.Slots[0].Worktree.Path != oldPath {
		t.Fatalf("failed reconciliation admission slots = %+v, want old path %q", admissionRequest.Slots, oldPath)
	}
}

func TestReuseExistingEnvironmentSynchronizesRelocatedRelativePath(t *testing.T) {
	const oldRelative = ".claude/worktrees/fix-b"
	const newRelative = ".claude/worktrees/fix-b-moved"
	repo := newMockRepository()
	env := &models.TaskEnvironment{
		ID:                  "env-relocate",
		TaskID:              "task-owner",
		OwnershipGeneration: 1,
		ExecutorType:        string(models.ExecutorTypeWorktree),
		Status:              models.TaskEnvironmentStatusReady,
		Repos: []*models.TaskEnvironmentRepo{{
			ID:                    "env-repo-relocate",
			TaskEnvironmentID:     "env-relocate",
			RepositoryID:          "repo-relocate",
			BranchSlug:            "fix-b",
			WorktreeID:            "wt-relocate",
			WorktreePath:          "/tasks/moved/fix-b",
			WorktreeBranch:        "fix-b",
			WorkspaceRelativePath: newRelative,
			WorktreeOrigin:        models.WorktreeOriginAdopted,
			Status:                models.TaskEnvironmentRepoStatusActive,
		}},
	}
	req := &LaunchAgentRequest{
		TaskID:                 "task-owner",
		TaskEnvironmentID:      env.ID,
		UseWorktree:            true,
		WorkspaceReuseRequired: true,
		Repositories: []RepoSpec{{
			RepositoryID:          "repo-relocate",
			BranchIdentitySlug:    "fix-b",
			CheckoutBranch:        "fix-b",
			WorkspaceRelativePath: oldRelative,
		}},
	}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.reuseExistingEnvironment(context.Background(), req, env)
	if len(req.Repositories) != 1 || req.Repositories[0].WorkspaceRelativePath != newRelative {
		t.Fatalf("reused request repositories = %+v, want relative path %q", req.Repositories, newRelative)
	}
	response := &LaunchAgentResponse{Worktrees: []RepoWorktreeResult{{
		RepositoryID:   "repo-relocate",
		BranchSlug:     "fix-b",
		WorktreeID:     "wt-relocate",
		WorktreePath:   "/tasks/moved/fix-b",
		WorktreeBranch: "fix-b",
	}}}
	repos := environmentReposForLaunch(req, response)
	if len(repos) != 1 || repos[0].WorkspaceRelativePath != newRelative {
		t.Fatalf("persisted environment repos = %+v, want relative path %q", repos, newRelative)
	}
}

func TestSyncLaunchRequestEnvironmentPathsUpdatesTopLevelRelativePath(t *testing.T) {
	env := &models.TaskEnvironment{Repos: []*models.TaskEnvironmentRepo{{
		RepositoryID:          "repo-relocate",
		BranchSlug:            "fix-b",
		WorktreeID:            "wt-relocate",
		WorkspaceRelativePath: ".claude/worktrees/fix-b-moved",
		Status:                models.TaskEnvironmentRepoStatusActive,
	}}}
	req := &LaunchAgentRequest{
		UseWorktree:            true,
		RepositoryID:           "repo-relocate",
		CheckoutBranch:         "fix-b",
		WorkspaceRelativePath:  ".claude/worktrees/fix-b",
		WorkspaceReuseRequired: true,
	}
	syncLaunchRequestEnvironmentPaths(req, env)
	if req.WorkspaceRelativePath != ".claude/worktrees/fix-b-moved" {
		t.Fatalf("top-level relative path = %q, want relocated path", req.WorkspaceRelativePath)
	}
}
