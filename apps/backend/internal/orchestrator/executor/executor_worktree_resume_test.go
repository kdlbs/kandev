package executor

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// TestLaunchPreparedSession_SingleRepoWorktree_PersistsSubdirAsWorkspacePath is
// the regression guard for the -32002 Resource not found bug on session/load
// after backend restart for single-repo Worktree tasks. Before the fix,
// computeWorkspacePath collapsed resp.WorktreePath via filepath.Dir and
// wrote the task root as workspace_path, while the hot-start agent cwd was
// the repo subdir. On cold start the persisted (parent) workspace_path
// became the new cwd → SDK sanitized to a different folder and missed the
// agent's jsonl. After the fix, workspace_path == worktree_path (the subdir),
// matching the hot-start cwd.
func TestLaunchPreparedSession_SingleRepoWorktree_PersistsSubdirAsWorkspacePath(t *testing.T) {
	repo := newMockRepository()
	taskID := "task-wt-single-1"
	sessionID := "session-wt-single-1"
	repo.repositories["repo-only"] = &models.Repository{
		ID: "repo-only", Name: "only", LocalPath: "/repos/only", WorktreeBranchPrefix: "feat/",
	}
	repo.taskRepositories["tr-only"] = &models.TaskRepository{
		ID: "tr-only", TaskID: taskID, RepositoryID: "repo-only", Position: 0, BaseBranch: "main",
	}
	repo.sessions[sessionID] = &models.TaskSession{
		ID:             sessionID,
		TaskID:         taskID,
		AgentProfileID: "profile-123",
		State:          models.TaskSessionStateCreated,
		StartedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	const subdir = "/home/u/.kandev/tasks/test-task_abc/repo-only"

	agentManager := &mockAgentManager{
		launchAgentFunc: func(_ context.Context, _ *LaunchAgentRequest) (*LaunchAgentResponse, error) {
			// Single-repo Worktree preparer returns wt.Path (subdir with repo
			// folder), executor_standalone.go:147 mirrors it into
			// metadata["worktree_path"], the lifecycle adapter surfaces it as
			// resp.WorktreePath.
			return &LaunchAgentResponse{
				AgentExecutionID: "exec-1",
				WorktreeID:       "wt-1",
				WorktreePath:     subdir,
				WorktreeBranch:   "feat/test",
				PrepareResult: &lifecycle.EnvPrepareResult{
					Success:    true,
					WorktreeID: "wt-1",
				},
			}, nil
		},
	}
	exec := newTestExecutor(t, agentManager, repo)

	task := &v1.Task{ID: taskID, WorkspaceID: "ws-1", Title: "SingleRepoWorktree"}
	if _, err := exec.LaunchPreparedSession(context.Background(), task, sessionID, LaunchOptions{
		AgentProfileID: "profile-123",
		StartAgent:     false,
	}); err != nil {
		t.Fatalf("LaunchPreparedSession: %v", err)
	}

	if len(repo.taskEnvironments) != 1 {
		t.Fatalf("expected 1 task_environment, got %d", len(repo.taskEnvironments))
	}
	var env *models.TaskEnvironment
	for _, e := range repo.taskEnvironments {
		env = e
	}
	envRepos := env.Repos
	if len(envRepos) != 1 || envRepos[0].WorktreePath != subdir {
		t.Errorf("env repo worktree_path = %+v, want %q", envRepos, subdir)
	}
	if env.WorkspacePath != subdir {
		t.Errorf("workspace_path = %q, want %q (== worktree_path so process cwd matches between hot and cold start)",
			env.WorkspacePath, subdir)
	}
}

// @covers AC-TASKS-MANAGED-BRANCH-COMPACTION-001.1
func TestLaunchPreparedSession_SingleRepoWorktreePersistsBaseIntegrationRefForCompaction(t *testing.T) {
	repo := newMockRepository()
	const (
		taskID    = "task-wt-integration-ref"
		sessionID = "session-wt-integration-ref"
	)
	repo.repositories["repo-only"] = &models.Repository{
		ID: "repo-only", Name: "only", LocalPath: "/repos/only", DefaultBranch: "main",
	}
	repo.taskRepositories["tr-only"] = &models.TaskRepository{
		ID: "tr-only", TaskID: taskID, RepositoryID: "repo-only", Position: 0, BaseBranch: "main",
	}
	repo.sessions[sessionID] = &models.TaskSession{
		ID: sessionID, TaskID: taskID, AgentProfileID: "profile-123",
		State: models.TaskSessionStateCreated, StartedAt: time.Now(), UpdatedAt: time.Now(),
	}

	var launchedIntegrationRef string
	agentManager := &mockAgentManager{
		launchAgentFunc: func(_ context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
			launchedIntegrationRef = req.IntegrationRef
			return &LaunchAgentResponse{
				AgentExecutionID:       "exec-integration-ref",
				WorktreeID:             "wt-integration-ref",
				WorktreePath:           "/tasks/integration-ref/only",
				WorktreeBranch:         "feature/integration-ref",
				WorktreeBranchOwner:    "kandev",
				WorktreeIntegrationRef: req.IntegrationRef,
				PrepareResult: &lifecycle.EnvPrepareResult{
					Success: true, WorktreeID: "wt-integration-ref",
				},
			}, nil
		},
	}
	exec := newTestExecutor(t, agentManager, repo)

	task := &v1.Task{ID: taskID, WorkspaceID: "ws-1", Title: "Integration ref"}
	if _, err := exec.LaunchPreparedSession(context.Background(), task, sessionID, LaunchOptions{
		AgentProfileID: "profile-123",
		StartAgent:     false,
	}); err != nil {
		t.Fatalf("LaunchPreparedSession: %v", err)
	}
	if launchedIntegrationRef != "main" {
		t.Fatalf("launch IntegrationRef = %q, want task repository base", launchedIntegrationRef)
	}

	var envID string
	for id := range repo.taskEnvironments {
		envID = id
	}
	rows := repo.taskEnvironmentRepos[envID]
	if len(rows) != 1 {
		t.Fatalf("persisted environment repositories = %d, want 1", len(rows))
	}
	if rows[0].WorktreeBranchOwner != "kandev" || rows[0].WorktreeIntegrationRef != "main" {
		t.Fatalf("persisted compaction metadata = owner %q, integration ref %q; want kandev/main",
			rows[0].WorktreeBranchOwner, rows[0].WorktreeIntegrationRef)
	}
}
