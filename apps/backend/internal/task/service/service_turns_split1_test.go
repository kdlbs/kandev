package service

import (
	"context"
	"fmt"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentruntime"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/worktree"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func (nilTaskSessionRepo) UpdateTaskSessionRuntimeConfigIfCurrentRoute(
	context.Context,
	string,
	models.SessionRuntimeConfigOwner,
	func(map[string]interface{}),
) (bool, error) {
	return false, nil
}

func (nilTaskSessionRepo) SetSessionMetadataKey(context.Context, string, string, interface{}) error {
	panic("SetSessionMetadataKey should not be called for a nil session")
}

// createTestEnvironment creates a task environment row for tests that seed
// environment-repository worktrees directly.
func createTestEnvironment(t *testing.T, repo *sqliterepo.Repository, envID, taskID string) {
	t.Helper()
	if err := repo.CreateTaskEnvironment(context.Background(), &models.TaskEnvironment{
		ID: envID, TaskID: taskID, ExecutorType: "worktree",
		WorkspacePath: "/tmp", Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment(%s): %v", envID, err)
	}
}

// createTestEnvironmentWithRepos is like createTestEnvironment but seeds the
// canonical repository inventory atomically with the ready environment.
// CreateTaskEnvironment requires a ready environment for a repo-backed task
// to carry its inventory up front, so tests whose task has task_repositories
// rows must use this instead of a separate CreateTaskEnvironmentRepo call.
func createTestEnvironmentWithRepos(t *testing.T, repo *sqliterepo.Repository, envID, taskID string, repos []*models.TaskEnvironmentRepo) {
	t.Helper()
	if err := repo.CreateTaskEnvironment(context.Background(), &models.TaskEnvironment{
		ID: envID, TaskID: taskID, ExecutorType: "worktree",
		WorkspacePath: "/tmp", Status: models.TaskEnvironmentStatusReady,
		Repos: repos,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment(%s): %v", envID, err)
	}
}

func TestGetWorkspaceInfoForSession_BasicFields(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	now := time.Now().UTC()

	session := &models.TaskSession{
		ID:                 "session-1",
		TaskID:             "task-123",
		TaskEnvironmentID:  "env-123",
		AgentProfileID:     "profile-1",
		ExecutionProfileID: "claude-opus",
		ExecutorProfileID:  "executor-profile-1",
		State:              models.TaskSessionStateCompleted,
		AgentProfileSnapshot: map[string]interface{}{
			"agent_name": "auggie",
		},
		Metadata: map[string]interface{}{
			"acp_session_id": "acp-123",
		},
		StartedAt: now,
		UpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	// Add a worktree to the session's environment
	createTestEnvironment(t, repo, "env-123", "task-123")
	if err := repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
		ID:                "wt1",
		TaskEnvironmentID: "env-123",
		WorktreeID:        "wid1",
		RepositoryID:      "repo1",
		WorktreePath:      "/tmp/worktrees/session-1",
		WorktreeBranch:    "feature/test",
		CreatedAt:         now,
	}); err != nil {
		t.Fatalf("failed to create worktree: %v", err)
	}

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-1")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession returned error: %v", err)
	}

	if info.TaskID != "task-123" {
		t.Errorf("expected TaskID 'task-123', got %q", info.TaskID)
	}
	if info.SessionID != "session-1" {
		t.Errorf("expected SessionID 'session-1', got %q", info.SessionID)
	}
	if info.DeliveryIncarnationID != session.QueueIncarnationID || info.DeliveryHarnessGeneration != 1 || info.DeliveryStreamID != session.QueueIncarnationID+":g1" {
		t.Fatalf("workspace restore lost persisted delivery identity: incarnation=%q generation=%d stream=%q", info.DeliveryIncarnationID, info.DeliveryHarnessGeneration, info.DeliveryStreamID)
	}
	if info.TaskEnvironmentID != "env-123" {
		t.Errorf("expected TaskEnvironmentID 'env-123', got %q", info.TaskEnvironmentID)
	}
	if info.WorkspacePath != "/tmp/worktrees/session-1" {
		t.Errorf("expected WorkspacePath '/tmp/worktrees/session-1', got %q", info.WorkspacePath)
	}
	if info.AgentProfileID != "profile-1" {
		t.Errorf("expected AgentProfileID 'profile-1', got %q", info.AgentProfileID)
	}
	if info.ExecutionProfileID != "claude-opus" {
		t.Errorf("expected ExecutionProfileID 'claude-opus', got %q", info.ExecutionProfileID)
	}
	if info.ExecutorProfileID != "executor-profile-1" {
		t.Errorf("expected ExecutorProfileID 'executor-profile-1', got %q", info.ExecutorProfileID)
	}
	if info.AgentID != "auggie" {
		t.Errorf("expected AgentID 'auggie', got %q", info.AgentID)
	}
	if info.ACPSessionID != "acp-123" {
		t.Errorf("expected ACPSessionID 'acp-123', got %q", info.ACPSessionID)
	}
}

func TestGetWorkspaceInfoForSessionRestoresOfficeAgentIdentityFromRuntimeInventory(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	sessionID := "session-office-recovery"
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                 sessionID,
		TaskID:             "task-123",
		AgentProfileID:     "assignee",
		ExecutionProfileID: "execution-profile",
		State:              models.TaskSessionStateRunning,
		StartedAt:          now,
		UpdatedAt:          now,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:                 sessionID,
		SessionID:          sessionID,
		TaskID:             "task-123",
		ExecutionProfileID: "execution-profile",
		Runtime:            agentruntime.RuntimeStandalone,
		Status:             models.ExecutorRunningStatusReady,
		AgentExecutionID:   "execution-office-recovery",
		Metadata: map[string]interface{}{
			lifecycle.MetadataKeyOfficeAgentProfileID: "reviewer",
		},
	}); err != nil {
		t.Fatalf("UpsertExecutorRunning: %v", err)
	}

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", sessionID)
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession: %v", err)
	}
	if info.AgentProfileID != "reviewer" {
		t.Fatalf("AgentProfileID = %q, want reviewer from runtime inventory", info.AgentProfileID)
	}
}

func TestGetWorkspaceInfoForSessionCarriesRetainedBuiltinBinding(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	sessionID := "session-builtin-binding"
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: "task-123", AgentProfileID: "profile",
		State: models.TaskSessionStateRunning, StartedAt: now, UpdatedAt: now,
	}))
	binding := map[string]interface{}{"builtin_packages": map[string]interface{}{"task_id": "task-123"}}
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: sessionID, SessionID: sessionID, TaskID: "task-123",
		Runtime: agentruntime.RuntimeStandalone, Status: models.ExecutorRunningStatusReady,
		AgentExecutionID: "execution-builtin",
		Metadata:         map[string]interface{}{mcpprofile.BuiltinBindingMetadataKey: binding},
	}))

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", sessionID)
	require.NoError(t, err)
	require.Equal(t, binding, info.Metadata[mcpprofile.BuiltinBindingMetadataKey],
		"workspace restore must carry the persisted binding as retained evidence")
}

func TestApplyTaskEnvironmentToWorkspaceInfoUsesEnvironmentProfileAsFallback(t *testing.T) {
	info := &lifecycle.WorkspaceInfo{}
	applyTaskEnvironmentToWorkspaceInfo(info, &models.TaskEnvironment{
		ID:                "env-1",
		ExecutorProfileID: "executor-profile",
		WorkspacePath:     "/workspace/task-1",
	})

	if info.ExecutorProfileID != "executor-profile" {
		t.Fatalf("ExecutorProfileID = %q, want executor-profile", info.ExecutorProfileID)
	}
	if info.WorkspacePath != "/workspace/task-1" {
		t.Fatalf("WorkspacePath = %q, want /workspace/task-1", info.WorkspacePath)
	}

	info.ExecutorProfileID = "session-profile"
	applyTaskEnvironmentToWorkspaceInfo(info, &models.TaskEnvironment{
		ID:                "env-2",
		ExecutorProfileID: "stale-environment-profile",
	})
	if info.ExecutorProfileID != "session-profile" {
		t.Fatalf("ExecutorProfileID = %q after session value, want session-profile", info.ExecutorProfileID)
	}
}

func TestGetWorkspaceInfoForSession_ProjectsPersistedWorktreeIdentity(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()

	if err := repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-recovery", WorkspaceID: "ws-1", Name: "api", LocalPath: "/source/api", DefaultBranch: "main",
	}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: "task-repo-recovery", TaskID: "task-123", RepositoryID: "repo-recovery", BaseBranch: "main", CheckoutBranch: "feature/recovery",
	}); err != nil {
		t.Fatalf("CreateTaskRepository: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-recovery", TaskID: "task-123", TaskEnvironmentID: "env-recovery",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	createTestEnvironmentWithRepos(t, repo, "env-recovery", "task-123", []*models.TaskEnvironmentRepo{
		{
			ID: "session-worktree-recovery", TaskEnvironmentID: "env-recovery", WorktreeID: "worktree-recovery", RepositoryID: "repo-recovery",
			BranchSlug: "feature-recovery", WorktreePath: "/tasks/task-recovery/api-feature-recovery", CreatedAt: now,
		},
	})

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-recovery")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession: %v", err)
	}
	if len(info.WorkspaceRepositories) != 1 {
		t.Fatalf("WorkspaceRepositories = %#v, want one repository", info.WorkspaceRepositories)
	}
	got := info.WorkspaceRepositories[0]
	if got.WorktreeID != "worktree-recovery" || got.BranchSlug != "feature-recovery" || got.BranchIdentitySlug != "feature-recovery" {
		t.Fatalf("recovery repository identity = %+v, want persisted worktree ID and branch slug", got)
	}
}

func TestGetWorkspaceInfoForSession_ProjectsDistinctWorktreesForSameRepositoryBranches(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()

	if err := repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-multi-recovery", WorkspaceID: "ws-1", Name: "api", LocalPath: "/source/api", DefaultBranch: "main",
	}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	for position, branch := range []string{"feature/one", "feature/two"} {
		if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{
			ID: fmt.Sprintf("task-repo-multi-%d", position), TaskID: "task-123", RepositoryID: "repo-multi-recovery",
			BaseBranch: "main", CheckoutBranch: branch, Position: position,
		}); err != nil {
			t.Fatalf("CreateTaskRepository %q: %v", branch, err)
		}
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-multi-recovery", TaskID: "task-123", TaskEnvironmentID: "env-multi-recovery",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	createTestEnvironmentWithRepos(t, repo, "env-multi-recovery", "task-123", []*models.TaskEnvironmentRepo{
		{ID: "session-worktree-one", TaskEnvironmentID: "env-multi-recovery", WorktreeID: "worktree-one", RepositoryID: "repo-multi-recovery", BranchSlug: "feature-one", CreatedAt: now},
		{ID: "session-worktree-two", TaskEnvironmentID: "env-multi-recovery", WorktreeID: "worktree-two", RepositoryID: "repo-multi-recovery", BranchSlug: "feature-two", CreatedAt: now},
	})

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-multi-recovery")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession: %v", err)
	}
	if len(info.WorkspaceRepositories) != 2 {
		t.Fatalf("WorkspaceRepositories = %#v, want two branch-specific repositories", info.WorkspaceRepositories)
	}
	for _, got := range info.WorkspaceRepositories {
		wantWorktreeID := map[string]string{"feature/one": "worktree-one", "feature/two": "worktree-two"}[got.CheckoutBranch]
		if got.WorktreeID != wantWorktreeID || got.BranchSlug != got.BranchIdentitySlug {
			t.Fatalf("recovery repository for %q = %+v, want worktree %q and matching branch identity", got.CheckoutBranch, got, wantWorktreeID)
		}
	}
}

func TestGetWorkspaceInfoForSession_LeavesLegacyRepositoryIdentityEmpty(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)

	if err := repo.CreateRepository(ctx, &models.Repository{ID: "repo-legacy", WorkspaceID: "ws-1", Name: "api", LocalPath: "/source/api"}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{ID: "task-repo-legacy", TaskID: "task-123", RepositoryID: "repo-legacy", BaseBranch: "main"}); err != nil {
		t.Fatalf("CreateTaskRepository: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session-legacy", TaskID: "task-123", State: models.TaskSessionStateCompleted}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-legacy")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession: %v", err)
	}
	got := info.WorkspaceRepositories[0]
	if got.WorktreeID != "" || got.BranchSlug != "" || got.BranchIdentitySlug != "" {
		t.Fatalf("legacy recovery identity = %+v, want empty persisted worktree fields", got)
	}
}

func TestGetWorkspaceInfoForSession_UsesRepositoryDefaultBranchIdentity(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()

	if err := repo.CreateRepository(ctx, &models.Repository{ID: "repo-default-branch", WorkspaceID: "ws-1", Name: "api", LocalPath: "/source/api", DefaultBranch: "main"}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{ID: "task-repo-default-branch", TaskID: "task-123", RepositoryID: "repo-default-branch"}); err != nil {
		t.Fatalf("CreateTaskRepository: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session-default-branch", TaskID: "task-123", TaskEnvironmentID: "env-default-branch", State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	createTestEnvironmentWithRepos(t, repo, "env-default-branch", "task-123", []*models.TaskEnvironmentRepo{
		{ID: "session-worktree-default-branch", TaskEnvironmentID: "env-default-branch", WorktreeID: "worktree-default-branch", RepositoryID: "repo-default-branch", CreatedAt: now},
	})

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-default-branch")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession: %v", err)
	}
	if got := info.WorkspaceRepositories[0]; got.TaskEnvironmentRepoID != "session-worktree-default-branch" ||
		got.WorktreeID != "worktree-default-branch" || got.BranchIdentitySlug != "main" {
		t.Fatalf("default branch recovery identity = %+v, want persisted main worktree", got)
	}
}

func TestGetWorkspaceInfoForSession_UsesHashDisambiguatedBranchIdentities(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()

	if err := repo.CreateRepository(ctx, &models.Repository{ID: "repo-hash-branches", WorkspaceID: "ws-1", Name: "api", LocalPath: "/source/api", DefaultBranch: "main"}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	taskRepos := []*models.TaskRepository{
		{ID: "task-repo-hash-one", TaskID: "task-123", RepositoryID: "repo-hash-branches", BaseBranch: "feature/a", Position: 0, Metadata: map[string]interface{}{"pr_number": 101}},
		{ID: "task-repo-hash-two", TaskID: "task-123", RepositoryID: "repo-hash-branches", BaseBranch: "feature-a", Position: 1, Metadata: map[string]interface{}{"pr_number": 202}},
	}
	for _, taskRepo := range taskRepos {
		if err := repo.CreateTaskRepository(ctx, taskRepo); err != nil {
			t.Fatalf("CreateTaskRepository %q: %v", taskRepo.ID, err)
		}
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session-hash-branches", TaskID: "task-123", TaskEnvironmentID: "env-hash-branches", State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	plans := worktree.BuildBranchIdentityPlans([]worktree.BranchIdentityInput{
		{RepositoryID: "repo-hash-branches", BaseBranch: "feature/a", DefaultBranch: "main", PRNumber: 101, Position: 0},
		{RepositoryID: "repo-hash-branches", BaseBranch: "feature-a", DefaultBranch: "main", PRNumber: 202, Position: 1},
	})
	envRepos := make([]*models.TaskEnvironmentRepo, 0, len(plans))
	for index, plan := range plans {
		envRepos = append(envRepos, &models.TaskEnvironmentRepo{
			ID: fmt.Sprintf("session-worktree-hash-%d", index), TaskEnvironmentID: "env-hash-branches", WorktreeID: fmt.Sprintf("worktree-hash-%d", index),
			RepositoryID: "repo-hash-branches", BranchSlug: plan.IdentitySlug, CreatedAt: now,
		})
	}
	createTestEnvironmentWithRepos(t, repo, "env-hash-branches", "task-123", envRepos)

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-hash-branches")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession: %v", err)
	}
	if len(info.WorkspaceRepositories) != len(plans) {
		t.Fatalf("WorkspaceRepositories = %#v, want %d branch-specific repositories", info.WorkspaceRepositories, len(plans))
	}
	for index, got := range info.WorkspaceRepositories {
		if got.WorktreeID != fmt.Sprintf("worktree-hash-%d", index) || got.BranchSlug != plans[index].IdentitySlug || got.BranchIdentitySlug != plans[index].IdentitySlug {
			t.Fatalf("hash-disambiguated recovery repository %d = %+v, want worktree %q and identity %q", index, got, fmt.Sprintf("worktree-hash-%d", index), plans[index].IdentitySlug)
		}
	}
}

func TestGetWorkspaceInfoForSession_ProjectsOnlyLifecycleValidRepositories(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	validPath := t.TempDir()

	for _, repository := range []*models.Repository{
		{ID: "repo-provider-recovery", WorkspaceID: "ws-1", Name: "kdlbs/kandev", LocalPath: validPath, DefaultBranch: "main"},
		{ID: "repo-empty-path-recovery", WorkspaceID: "ws-1", Name: "ignored", DefaultBranch: "main"},
	} {
		if err := repo.CreateRepository(ctx, repository); err != nil {
			t.Fatalf("CreateRepository %q: %v", repository.ID, err)
		}
	}
	for position, repositoryID := range []string{"repo-provider-recovery", "repo-empty-path-recovery"} {
		if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{ID: fmt.Sprintf("task-repo-validity-%d", position), TaskID: "task-123", RepositoryID: repositoryID, BaseBranch: "main", Position: position}); err != nil {
			t.Fatalf("CreateTaskRepository %q: %v", repositoryID, err)
		}
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session-projection-validity", TaskID: "task-123", TaskEnvironmentID: "env-projection-validity", State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	createTestEnvironmentWithRepos(t, repo, "env-projection-validity", "task-123", []*models.TaskEnvironmentRepo{
		{ID: "session-worktree-projection-validity", TaskEnvironmentID: "env-projection-validity", WorktreeID: "worktree-projection-validity", RepositoryID: "repo-provider-recovery", BranchSlug: "main", CreatedAt: now},
	})

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-projection-validity")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession: %v", err)
	}
	if len(info.WorkspaceRepositories) != 1 {
		t.Fatalf("WorkspaceRepositories = %#v, want only the valid repository", info.WorkspaceRepositories)
	}
	got := info.WorkspaceRepositories[0]
	if got.RepositoryPath != validPath || got.RepoName != "kdlbs-kandev" || filepath.Base(got.RepoName) != got.RepoName {
		t.Fatalf("durable repository projection = %+v, want safe name and valid path", got)
	}
	if got.WorktreeID != "worktree-projection-validity" || got.BranchSlug != "main" || got.BranchIdentitySlug != "main" {
		t.Fatalf("durable repository identity = %+v, want persisted worktree identity", got)
	}
}

func TestGetWorkspaceInfoForSession_RuntimeConfigOptionsSetOnlyWhenOptionsPresent(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	now := time.Now().UTC()

	modelOnly := &models.TaskSession{
		ID:        "session-model-only",
		TaskID:    "task-123",
		State:     models.TaskSessionStateCompleted,
		StartedAt: now,
		UpdatedAt: now,
		Metadata: map[string]interface{}{
			models.SessionMetaKeyRuntimeConfig: models.SessionRuntimeConfig{Model: "gpt-5.3-codex-spark"},
		},
	}
	if err := repo.CreateTaskSession(ctx, modelOnly); err != nil {
		t.Fatalf("failed to create model-only session: %v", err)
	}
	modelOnlyInfo, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-model-only")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession model-only: %v", err)
	}
	if modelOnlyInfo.RuntimeConfigOptionsSet {
		t.Fatal("model-only runtime config should not mark config options as set")
	}

	withOptions := &models.TaskSession{
		ID:        "session-with-options",
		TaskID:    "task-123",
		State:     models.TaskSessionStateCompleted,
		StartedAt: now,
		UpdatedAt: now,
		Metadata: map[string]interface{}{
			models.SessionMetaKeyRuntimeConfig: models.SessionRuntimeConfig{
				Model:         "gpt-5.3-codex-spark",
				ConfigOptions: map[string]string{"reasoning_effort": "medium"},
			},
			models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
				Model:         "gpt-5.4",
				Mode:          "acceptEdits",
				ConfigOptions: map[string]string{"reasoning_effort": "low"},
			},
		},
	}
	if err := repo.CreateTaskSession(ctx, withOptions); err != nil {
		t.Fatalf("failed to create options session: %v", err)
	}
	optionsInfo, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-with-options")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession with options: %v", err)
	}
	if !optionsInfo.RuntimeConfigOptionsSet {
		t.Fatal("runtime config with options should mark config options as set")
	}
	if optionsInfo.RuntimeModel != "gpt-5.4" || optionsInfo.RuntimeConfigOptions["reasoning_effort"] != "low" {
		t.Fatalf("explicit overrides not applied last: %#v", optionsInfo)
	}
	if optionsInfo.ExplicitRuntimeConfigOptions["reasoning_effort"] != "low" {
		t.Fatalf("explicit runtime options were not projected separately: %#v", optionsInfo.ExplicitRuntimeConfigOptions)
	}
	if optionsInfo.SessionMode != "acceptEdits" {
		t.Fatalf("explicit mode override not applied: %#v", optionsInfo)
	}
}

func TestPersistSessionRuntimeConfigOptionWritesExplicitOverride(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	session := &models.TaskSession{
		ID: "session-override", TaskID: "task-123",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	owner := runtimeConfigOwnerForTest(t, repo, session.ID)
	if err := svc.PersistSessionRuntimeConfigOption(ctx, session.ID, "reasoning_effort", "low", owner); err != nil {
		t.Fatalf("PersistSessionRuntimeConfigOption: %v", err)
	}

	stored, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
	if !ok || overrides.ConfigOptions["reasoning_effort"] != "low" {
		t.Fatalf("runtime overrides = %#v, %v", overrides, ok)
	}
	if _, ok := models.LoadSessionRuntimeConfig(stored.Metadata); ok {
		t.Fatal("explicit selection should not synthesize a provider snapshot")
	}
}

func TestPersistSessionRuntimeOverridesMergeConcurrentSelections(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	session := &models.TaskSession{
		ID: "session-concurrent-overrides", TaskID: "task-123",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	owner := runtimeConfigOwnerForTest(t, repo, session.ID)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		errs <- svc.PersistSessionRuntimeModel(ctx, session.ID, "mock-smart", owner)
	}()
	go func() {
		defer wg.Done()
		<-start
		errs <- svc.PersistSessionRuntimeConfigOption(ctx, session.ID, "effort", "low", owner)
	}()
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("persist override: %v", err)
		}
	}

	stored, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
	if !ok || overrides.Model != "mock-smart" || overrides.ConfigOptions["effort"] != "low" {
		t.Fatalf("merged overrides = %#v, %v", overrides, ok)
	}
}

func TestPersistSessionRuntimeModelMissingSessionDoesNotPanic(t *testing.T) {
	svc := &Service{sessions: nilTaskSessionRepo{}}

	err := svc.PersistSessionRuntimeModel(
		context.Background(), "missing-session", "gpt-5.3-codex-spark", models.SessionRuntimeConfigOwner{},
	)

	if err == nil {
		t.Fatal("expected missing session error")
	}
}

// TestGetWorkspaceInfoForSession_IncludesSessionMode verifies the persisted
// session permission mode is surfaced on WorkspaceInfo so the lifecycle can apply
// it as a mode override on a fresh launch. See issue #1183.
func TestGetWorkspaceInfoForSession_IncludesSessionMode(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	now := time.Now().UTC()

	session := &models.TaskSession{
		ID:        "session-1",
		TaskID:    "task-123",
		State:     models.TaskSessionStateRunning,
		Metadata:  map[string]interface{}{models.SessionMetaKeySessionMode: "acceptEdits"},
		StartedAt: now,
		UpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-1")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession returned error: %v", err)
	}
	if info.SessionMode != "acceptEdits" {
		t.Errorf("expected SessionMode 'acceptEdits', got %q", info.SessionMode)
	}
}

func TestGetWorkspaceInfoForSession_InfersTaskID(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	now := time.Now().UTC()

	session := &models.TaskSession{
		ID:        "session-1",
		TaskID:    "task-123",
		State:     models.TaskSessionStateCompleted,
		StartedAt: now,
		UpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	// Pass empty taskID - should be inferred from the session
	info, err := svc.GetWorkspaceInfoForSession(ctx, "", "session-1")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession returned error: %v", err)
	}
	if info.TaskID != "task-123" {
		t.Errorf("expected TaskID 'task-123' inferred from session, got %q", info.TaskID)
	}
}

func TestGetWorkspaceInfoForSession_ExecutorInfo(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	now := time.Now().UTC()

	// Create executor
	exec := &models.Executor{
		ID:        "exec-1",
		Name:      "My Sprites Executor",
		Type:      models.ExecutorTypeSprites,
		Status:    "active",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := repo.CreateExecutor(ctx, exec); err != nil {
		t.Fatalf("failed to create executor: %v", err)
	}

	// Create session with executor reference
	session := &models.TaskSession{
		ID:         "session-1",
		TaskID:     "task-123",
		ExecutorID: "exec-1",
		State:      models.TaskSessionStateCompleted,
		AgentProfileSnapshot: map[string]interface{}{
			"agent_name": "auggie",
		},
		StartedAt: now,
		UpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	// Create executor running record
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               "er-1",
		SessionID:        "session-1",
		TaskID:           "task-123",
		ExecutorID:       "exec-1",
		Runtime:          "sprites",
		AgentExecutionID: "agent-exec-abc123",
		CreatedAt:        now,
		UpdatedAt:        now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-1")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession returned error: %v", err)
	}

	if info.ExecutorType != "sprites" {
		t.Errorf("expected ExecutorType 'sprites', got %q", info.ExecutorType)
	}
	if info.RuntimeName != "sprites" {
		t.Errorf("expected RuntimeName 'sprites', got %q", info.RuntimeName)
	}
	if info.AgentExecutionID != "agent-exec-abc123" {
		t.Errorf("expected AgentExecutionID 'agent-exec-abc123', got %q", info.AgentExecutionID)
	}
}
