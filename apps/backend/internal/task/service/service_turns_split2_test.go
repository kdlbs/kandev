package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGetWorkspaceInfoForSession_KubernetesRunningRecordOwnsExecutorAndCurrentConnection(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	if err := repo.CreateExecutor(ctx, &models.Executor{
		ID: "recorded-kubernetes", Name: "Kubernetes", Type: models.ExecutorTypeKubernetes,
		Config: map[string]string{
			lifecycle.MetadataKeyKubernetesAuthMode:              "in_cluster",
			lifecycle.MetadataKeyKubernetesConfigNamespace:       "kandev-agents",
			lifecycle.MetadataKeyKubernetesRequestTimeoutSeconds: "45",
		},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateExecutor(ctx, &models.Executor{
		ID: "repointed-local", Name: "Local", Type: models.ExecutorTypeLocal,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-k8s", TaskID: "task-123", ExecutorID: "repointed-local",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "running-k8s", SessionID: "session-k8s", TaskID: "task-123",
		ExecutorID: "recorded-kubernetes", Runtime: agentruntime.RuntimeKubernetes,
		AgentExecutionID: "recorded-execution",
		Metadata: map[string]interface{}{
			lifecycle.MetadataKeyKubernetesAuthMode:              "kubeconfig",
			lifecycle.MetadataKeyKubernetesKubeconfigPath:        "/old/kubeconfig",
			lifecycle.MetadataKeyKubernetesKubeContext:           "old-context",
			lifecycle.MetadataKeyKubernetesConfigNamespace:       "kandev-agents",
			lifecycle.MetadataKeyKubernetesRequestTimeoutSeconds: "30",
			lifecycle.MetadataKeyKubernetesNamespace:             "kandev-agents",
			lifecycle.MetadataKeyKubernetesPodName:               "recorded-pod",
			lifecycle.MetadataKeyKubernetesPodUID:                "recorded-pod-uid",
			lifecycle.MetadataKeyKubernetesProfileSnapshot:       "recorded-snapshot",
		},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-k8s")

	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession() error = %v", err)
	}
	if info.ExecutorType != string(models.ExecutorTypeKubernetes) || info.RuntimeName != agentruntime.RuntimeKubernetes {
		t.Fatalf("executor projection = type %q runtime %q", info.ExecutorType, info.RuntimeName)
	}
	if got := info.Metadata["executor_id"]; got != "recorded-kubernetes" {
		t.Fatalf("executor ID metadata = %v, want the recorded Kubernetes executor", got)
	}
	if got := info.Metadata[lifecycle.MetadataKeyKubernetesPodUID]; got != "recorded-pod-uid" {
		t.Fatalf("recorded Pod UID = %v", got)
	}
	if got := info.Metadata[lifecycle.MetadataKeyKubernetesAuthMode]; got != "in_cluster" {
		t.Fatalf("auth mode = %v, want current in_cluster", got)
	}
	if got := info.Metadata[lifecycle.MetadataKeyKubernetesRequestTimeoutSeconds]; got != "45" {
		t.Fatalf("request timeout = %v, want current 45", got)
	}
	if got := info.Metadata[lifecycle.MetadataKeyKubernetesKubeconfigPath]; got != "" {
		t.Fatalf("kubeconfig path = %v, want authoritative empty", got)
	}
	if got := info.Metadata[lifecycle.MetadataKeyKubernetesKubeContext]; got != "" {
		t.Fatalf("kube context = %v, want authoritative empty", got)
	}
}

func TestGetWorkspaceInfoForSession_KubernetesWithoutRunningRowUsesCurrentConnection(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	if err := repo.CreateExecutor(ctx, &models.Executor{
		ID: "kubernetes-executor", Name: "Kubernetes", Type: models.ExecutorTypeKubernetes,
		Config: map[string]string{
			lifecycle.MetadataKeyKubernetesAuthMode:              "kubeconfig",
			lifecycle.MetadataKeyKubernetesKubeconfigPath:        "/etc/kandev/kubeconfig",
			lifecycle.MetadataKeyKubernetesConfigNamespace:       "kandev-agents",
			lifecycle.MetadataKeyKubernetesRequestTimeoutSeconds: "45",
		},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-k8s", TaskID: "task-123", ExecutorID: "kubernetes-executor",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-k8s")

	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession() error = %v", err)
	}
	if info.ExecutorType != string(models.ExecutorTypeKubernetes) {
		t.Fatalf("ExecutorType = %q, want Kubernetes", info.ExecutorType)
	}
	if got := info.Metadata[lifecycle.MetadataKeyKubernetesKubeconfigPath]; got != "/etc/kandev/kubeconfig" {
		t.Fatalf("kubeconfig path = %v, want current connection metadata", got)
	}
	if got := info.Metadata[lifecycle.MetadataKeyKubernetesConfigNamespace]; got != "kandev-agents" {
		t.Fatalf("namespace = %v, want current connection metadata", got)
	}
}

func TestGetWorkspaceInfoForSession_KubernetesRunningRecordFailsClosedWithoutExecutor(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-k8s-missing", TaskID: "task-123", ExecutorID: "unrelated-executor",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "running-k8s-missing", SessionID: "session-k8s-missing", TaskID: "task-123",
		ExecutorID: "deleted-kubernetes", Runtime: agentruntime.RuntimeKubernetes,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	_, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-k8s-missing")

	if err == nil || !strings.Contains(err.Error(), "executor not found") {
		t.Fatalf("GetWorkspaceInfoForSession() error = %v", err)
	}
}

func TestGetWorkspaceInfoForSession_KubernetesRunningRecordFailsClosedAfterExecutorTypeChange(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	if err := repo.CreateExecutor(ctx, &models.Executor{
		ID: "changed-kubernetes", Name: "Changed", Type: models.ExecutorTypeLocal,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-k8s-changed", TaskID: "task-123", ExecutorID: "unrelated-executor",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "running-k8s-changed", SessionID: "session-k8s-changed", TaskID: "task-123",
		ExecutorID: "changed-kubernetes", Runtime: agentruntime.RuntimeKubernetes,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	_, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-k8s-changed")

	if err == nil || !strings.Contains(err.Error(), "executor is no longer Kubernetes") {
		t.Fatalf("GetWorkspaceInfoForSession() error = %v", err)
	}
}

func TestGetWorkspaceInfoForSession_FailsClosedWhenRuntimeInventoryReadFails(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-inventory-error", TaskID: "task-123",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	svc.executors = failGetExecutorRunningRepository{
		ExecutorRepository: repo,
		err:                errors.New("database unavailable"),
	}

	_, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-inventory-error")

	if err == nil || !strings.Contains(err.Error(), "load runtime inventory") {
		t.Fatalf("GetWorkspaceInfoForSession() error = %v, want runtime inventory read failure", err)
	}
}

func TestGetWorkspaceInfoForSession_IncludesEnvironmentReconnectMetadata(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	now := time.Now().UTC()

	if err := repo.CreateExecutor(ctx, &models.Executor{
		ID:        "exec-1",
		Name:      "Docker",
		Type:      models.ExecutorTypeLocalDocker,
		Status:    "active",
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("failed to create executor: %v", err)
	}

	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID:            "env-123",
		TaskID:        "task-123",
		ExecutorType:  string(models.ExecutorTypeLocalDocker),
		Status:        models.TaskEnvironmentStatusReady,
		WorkspacePath: "/host/repo",
		ContainerID:   "container-from-env",
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		t.Fatalf("failed to create task environment: %v", err)
	}

	session := &models.TaskSession{
		ID:                "session-1",
		TaskID:            "task-123",
		TaskEnvironmentID: "env-123",
		ExecutorID:        "exec-1",
		AgentProfileSnapshot: map[string]interface{}{
			"agent_name": "codex",
		},
		State:     models.TaskSessionStateCompleted,
		StartedAt: now,
		UpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               "er-1",
		SessionID:        "session-1",
		TaskID:           "task-123",
		ExecutorID:       "exec-1",
		Runtime:          "docker",
		AgentExecutionID: "running-exec",
		ContainerID:      "container-from-running",
		Metadata: map[string]interface{}{
			lifecycle.MetadataKeyAuthTokenSecret:      "secret-token",
			lifecycle.MetadataKeyBootstrapNonceSecret: "secret-nonce",
			lifecycle.MetadataKeyImageTagOverride:     "kandev:test",
			"task_description":                        "drop me",
		},
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-1")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession returned error: %v", err)
	}

	if info.WorkspacePath != "/host/repo" {
		t.Fatalf("WorkspacePath = %q, want /host/repo", info.WorkspacePath)
	}
	if info.AgentExecutionID != "running-exec" {
		t.Fatalf("AgentExecutionID = %q, want running-exec", info.AgentExecutionID)
	}
	if info.Metadata[lifecycle.MetadataKeyContainerID] != "container-from-running" {
		t.Fatalf("container metadata = %v, want container-from-running", info.Metadata[lifecycle.MetadataKeyContainerID])
	}
	if info.Metadata[lifecycle.MetadataKeyAuthTokenSecret] != "secret-token" {
		t.Fatalf("auth secret metadata missing: %v", info.Metadata)
	}
	if info.Metadata[lifecycle.MetadataKeyBootstrapNonceSecret] != "secret-nonce" {
		t.Fatalf("nonce secret metadata missing: %v", info.Metadata)
	}
	if info.Metadata[lifecycle.MetadataKeyImageTagOverride] != "kandev:test" {
		t.Fatalf("image override metadata missing: %v", info.Metadata)
	}
	if _, ok := info.Metadata["task_description"]; ok {
		t.Fatalf("launch-only metadata should not be retained: %v", info.Metadata)
	}
}

func TestGetWorkspaceInfoForSession_NoExecutorRunning(t *testing.T) {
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

	// No executor running record - should still succeed with empty executor fields
	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-1")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession returned error: %v", err)
	}
	if info.RuntimeName != "" {
		t.Errorf("expected empty RuntimeName, got %q", info.RuntimeName)
	}
	if info.AgentExecutionID != "" {
		t.Errorf("expected empty AgentExecutionID, got %q", info.AgentExecutionID)
	}
	if info.ExecutorType != "" {
		t.Errorf("expected empty ExecutorType, got %q", info.ExecutorType)
	}
}

// TestGetWorkspaceInfoForSession_AlignsTaskEnvironmentIDOnFallback locks in
// the fix in applyTaskEnvironmentToWorkspaceInfo: when the session's stored
// TaskEnvironmentID points to a missing/stale row, GetWorkspaceInfoForSession
// falls back to GetTaskEnvironmentByTaskID. The previous implementation kept
// info.TaskEnvironmentID pointing at the stale ID while picking up
// metadata/workspace path from the fallback env — a downstream ID/metadata
// mismatch that broke reconciler keying. The fix always aligns the ID with
// the env we resolved against.
func TestGetWorkspaceInfoForSession_AlignsTaskEnvironmentIDOnFallback(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	now := time.Now().UTC()

	// Real env exists under a different ID than what the session points at.
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID:            "real-env",
		TaskID:        "task-123",
		Status:        models.TaskEnvironmentStatusReady,
		WorkspacePath: "/host/real-env",
		ContainerID:   "container-real",
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		t.Fatalf("failed to create task environment: %v", err)
	}

	// Session stores a stale TaskEnvironmentID — the env it points at has
	// been deleted or rolled over, but the session row still references it.
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                "session-1",
		TaskID:            "task-123",
		TaskEnvironmentID: "stale-env",
		AgentProfileSnapshot: map[string]interface{}{
			"agent_name": "auggie",
		},
		State:     models.TaskSessionStateCompleted,
		StartedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-1")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession returned error: %v", err)
	}

	if info.TaskEnvironmentID != "real-env" {
		t.Fatalf("TaskEnvironmentID = %q, want real-env (alignment fix should overwrite the session's stale ID)", info.TaskEnvironmentID)
	}
	if info.WorkspacePath != "/host/real-env" {
		t.Fatalf("WorkspacePath = %q, want /host/real-env (metadata must come from the resolved env, same as the ID)", info.WorkspacePath)
	}
	if got := info.Metadata["container_id"]; got != "container-real" {
		t.Fatalf("metadata container_id = %v, want container-real", got)
	}
}

func TestGetWorkspaceInfoForSession_SessionNotFound(t *testing.T) {
	svc, _, _ := createTestService(t)
	ctx := context.Background()

	_, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent session")
	}
}

func TestGetWorkspaceInfoForEnvironment(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	now := time.Now().UTC()
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID:        "env-123",
		TaskID:    "task-123",
		Status:    models.TaskEnvironmentStatusReady,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("failed to create task environment: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                "session-1",
		TaskID:            "task-123",
		TaskEnvironmentID: "env-123",
		State:             models.TaskSessionStateCompleted,
		AgentProfileSnapshot: map[string]interface{}{
			"agent_name": "auggie",
		},
		StartedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("failed to create session: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                "session-2",
		TaskID:            "task-123",
		TaskEnvironmentID: "env-123",
		State:             models.TaskSessionStateCompleted,
		AgentProfileSnapshot: map[string]interface{}{
			"agent_name": "auggie",
		},
		StartedAt: now.Add(time.Minute),
		UpdatedAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("failed to create newer session: %v", err)
	}

	info, err := svc.GetWorkspaceInfoForEnvironment(ctx, "env-123")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForEnvironment returned error: %v", err)
	}
	if info.SessionID != "session-2" {
		t.Errorf("SessionID = %q, want session-2", info.SessionID)
	}
	if info.TaskEnvironmentID != "env-123" {
		t.Errorf("TaskEnvironmentID = %q, want env-123", info.TaskEnvironmentID)
	}
}

// Multi-repo: the workspace path agentctl boots with must be the task root
// (parent of every per-repo subdir) so its scanRepositorySubdirs detects all
// repos and starts a per-repo tracker for each. Returning a single repo's
// path would collapse fan-out into the legacy single-tracker mode and
// suppress the per-repo events the Changes panel needs to render headers.
func TestGetWorkspaceInfoForSession_MultiRepoReturnsTaskRoot(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	now := time.Now().UTC()

	session := &models.TaskSession{
		ID:                "session-multi",
		TaskID:            "task-123",
		TaskEnvironmentID: "env-session-worktrees",
		State:             models.TaskSessionStateCompleted,
		StartedAt:         now,
		UpdatedAt:         now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("create session: %v", err)
	}
	createTestEnvironment(t, repo, "env-session-worktrees", "task-123")
	for i, path := range []string{
		"/tmp/tasks/do-nothing_mvo/kandev",
		"/tmp/tasks/do-nothing_mvo/thm",
	} {
		if err := repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
			ID:                fmt.Sprintf("wt%d", i),
			TaskEnvironmentID: "env-session-worktrees",
			WorktreeID:        fmt.Sprintf("wid%d", i),
			RepositoryID:      fmt.Sprintf("repo%d", i),
			Position:          i,
			WorktreePath:      path,
			CreatedAt:         now,
		}); err != nil {
			t.Fatalf("create worktree %d: %v", i, err)
		}
	}

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", session.ID)
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession: %v", err)
	}
	if info.WorkspacePath != "/tmp/tasks/do-nothing_mvo" {
		t.Errorf("expected WorkspacePath '/tmp/tasks/do-nothing_mvo' (task root), got %q",
			info.WorkspacePath)
	}
}

func TestGetWorkspaceInfoForAgentProjectWorkerSubset(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	if err := repo.CreateRepository(ctx, &models.Repository{ID: "secondary", WorkspaceID: "ws-1", Name: "secondary", LocalPath: "/source/secondary", DefaultBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{ID: "attachment", TaskID: "task-123", RepositoryID: "secondary", BaseBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	svc.SetAgentProjectPrimaryRepositoryIDResolver(func(context.Context, string, string) (string, error) { return "primary", nil })
	got, err := svc.resolveAgentProjectPrimaryRepositoryID(ctx, &models.Task{ID: "task-123", WorkspaceID: "ws-1", AgentProjectID: "project", AgentProjectTier: models.AgentProjectTierEconomy})
	if err != nil || got != "secondary" {
		t.Fatalf("worker primary = %q, err %v", got, err)
	}
}

func TestGetWorkspaceInfoForAgentProjectUsesPrimaryRepoAndContextRoots(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	if _, err := repo.DB().ExecContext(ctx, `INSERT INTO agent_projects (id, workspace_id, name) VALUES (?, ?, ?)`, "project-1", "ws-1", "Project"); err != nil {
		t.Fatalf("insert agent project: %v", err)
	}
	task, err := repo.GetTask(ctx, "task-123")
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	task.AgentProjectID = "project-1"
	task.AgentProjectTier = "coordinator"
	if err := repo.UpdateTask(ctx, task); err != nil {
		t.Fatalf("UpdateTask: %v", err)
	}
	now := time.Now().UTC()
	for position, item := range []struct{ id, name, source, checkout string }{
		{"repo-api", "api", "/source/api", "/tasks/project/api"},
		{"repo-web", "web", "/source/web", "/tasks/project/web"},
	} {
		if err := repo.CreateRepository(ctx, &models.Repository{
			ID: item.id, WorkspaceID: "ws-1", Name: item.name, LocalPath: item.source, DefaultBranch: "main",
		}); err != nil {
			t.Fatalf("CreateRepository(%s): %v", item.id, err)
		}
		if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{
			ID: "task-repo-" + item.id, TaskID: "task-123", RepositoryID: item.id,
			BaseBranch: "main", Position: position,
		}); err != nil {
			t.Fatalf("CreateTaskRepository(%s): %v", item.id, err)
		}
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-project", TaskID: "task-123", TaskEnvironmentID: "env-project",
		State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env-project", TaskID: "task-123", ExecutorType: "worktree", WorkspacePath: "/tasks/project/web",
		TaskDirName: "project-task_abc", Status: models.TaskEnvironmentStatusReady,
		Repos: []*models.TaskEnvironmentRepo{
			{ID: "env-repo-web", TaskEnvironmentID: "env-project", RepositoryID: "repo-web", WorktreeID: "worktree-web", WorktreePath: "/tasks/project/web", Position: 0, CreatedAt: now},
			{ID: "env-repo-api", TaskEnvironmentID: "env-project", RepositoryID: "repo-api", WorktreeID: "worktree-api", WorktreePath: "/tasks/project/api", Position: 1, CreatedAt: now},
		},
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	svc.SetAgentProjectContextPathResolver(func(projectID string) (string, error) {
		if projectID != "project-1" {
			t.Fatalf("context resolver project ID = %q", projectID)
		}
		return "/kandev/agent-projects/project-1/context", nil
	})
	svc.SetAgentProjectPrimaryRepositoryIDResolver(func(_ context.Context, workspaceID, projectID string) (string, error) {
		if workspaceID != "ws-1" || projectID != "project-1" {
			t.Fatalf("primary repository resolver identity = (%q, %q)", workspaceID, projectID)
		}
		return "repo-api", nil
	})

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-project")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession: %v", err)
	}
	if info.WorkspacePath != "/tasks/project/api" {
		t.Fatalf("project WorkspacePath = %q, want primary repo worktree", info.WorkspacePath)
	}
	if info.ProjectWorkspace == nil || info.ProjectWorkspace.ContextPath != "/kandev/agent-projects/project-1/context" {
		t.Fatalf("ProjectWorkspace = %#v, want canonical context root", info.ProjectWorkspace)
	}
	if info.ProjectWorkspace.PrimaryRepositoryID != "repo-api" {
		t.Fatalf("primary repository ID = %q, want repo-api", info.ProjectWorkspace.PrimaryRepositoryID)
	}
	wantRoots := []string{"/tasks/project/api", "/tasks/project/web"}
	gotRoots := slices.Clone(info.ProjectWorkspace.RepositoryWorktreePaths)
	slices.Sort(gotRoots)
	if !slices.Equal(gotRoots, wantRoots) {
		t.Fatalf("repository worktree roots = %v, want %v", info.ProjectWorkspace.RepositoryWorktreePaths, wantRoots)
	}
	for _, folder := range info.WorkspaceFolders {
		if folder.Name == "context" {
			t.Fatal("project context must not be reconciled as a repository folder")
		}
	}
}

// AbandonOpenTurns: turns left open by a previous crash must close with
// completed_at = started_at so analytics' active_duration_ms doesn't get
// poisoned with the dead window and the UI's running timer doesn't count
// from a stale start.
func TestAbandonOpenTurns_ZeroesDuration(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	stale := &models.Turn{
		ID:            "turn-stale",
		TaskSessionID: sessionID,
		TaskID:        "task-123",
		StartedAt:     time.Now().Add(-90 * time.Hour).UTC(),
	}
	if err := repo.CreateTurn(ctx, stale); err != nil {
		t.Fatalf("CreateTurn: %v", err)
	}

	if err := svc.AbandonOpenTurns(ctx, sessionID); err != nil {
		t.Fatalf("AbandonOpenTurns: %v", err)
	}

	got, err := repo.GetTurn(ctx, stale.ID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if got.CompletedAt == nil {
		t.Fatal("expected completed_at to be set")
	}
	if !got.CompletedAt.Equal(got.StartedAt) {
		t.Fatalf("expected completed_at == started_at (zero duration), got started=%v completed=%v",
			got.StartedAt, *got.CompletedAt)
	}
}

// AbandonOpenTurns sweeps the same pending tool calls that CompleteTurn does:
// otherwise the UI would show "running" tool calls forever on an abandoned turn.
func TestAbandonOpenTurns_CompletesPendingToolCalls(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	turn := &models.Turn{
		ID:            "turn-with-tool",
		TaskSessionID: sessionID,
		TaskID:        "task-123",
		StartedAt:     time.Now().UTC(),
	}
	if err := repo.CreateTurn(ctx, turn); err != nil {
		t.Fatalf("CreateTurn: %v", err)
	}

	toolMsg := &models.Message{
		ID:            "msg-tool-1",
		TaskSessionID: sessionID,
		TaskID:        "task-123",
		TurnID:        turn.ID,
		AuthorType:    models.MessageAuthorAgent,
		Type:          models.MessageTypeToolCall,
		Content:       "running tool",
		Metadata: map[string]interface{}{
			"tool_call_id": "tc-1",
			"status":       "running",
		},
	}
	if err := repo.CreateMessage(ctx, toolMsg); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}

	if err := svc.AbandonOpenTurns(ctx, sessionID); err != nil {
		t.Fatalf("AbandonOpenTurns: %v", err)
	}

	got, err := repo.GetMessageByToolCallID(ctx, sessionID, "tc-1")
	if err != nil {
		t.Fatalf("GetMessageByToolCallID: %v", err)
	}
	if got == nil {
		t.Fatal("expected tool call message to exist")
	}
	if status, _ := got.Metadata["status"].(string); status != "complete" {
		t.Fatalf("expected tool call status='complete', got %q", status)
	}
}

// AbandonOpenTurns publishes turn.completed for each closed turn so the WS
// gateway can broadcast the state change and the frontend clears its
// activeBySession entry.
func TestAbandonOpenTurns_PublishesTurnCompletedEvent(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	turn := &models.Turn{
		ID:            "turn-event",
		TaskSessionID: sessionID,
		TaskID:        "task-123",
		StartedAt:     time.Now().UTC(),
	}
	if err := repo.CreateTurn(ctx, turn); err != nil {
		t.Fatalf("CreateTurn: %v", err)
	}

	eventBus.ClearEvents()
	if err := svc.AbandonOpenTurns(ctx, sessionID); err != nil {
		t.Fatalf("AbandonOpenTurns: %v", err)
	}

	var found bool
	for _, ev := range eventBus.GetPublishedEvents() {
		if ev.Type == events.TurnCompleted {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected turn.completed event to be published")
	}
}

// AbandonOpenTurns is a no-op when no open turn exists (e.g. resume called on
// a session whose previous turn already completed cleanly).
func TestAbandonOpenTurns_NoOpenTurns(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	eventBus.ClearEvents()
	if err := svc.AbandonOpenTurns(ctx, sessionID); err != nil {
		t.Fatalf("AbandonOpenTurns: %v", err)
	}

	if got := len(eventBus.GetPublishedEvents()); got != 0 {
		t.Fatalf("expected no events when nothing to abandon, got %d", got)
	}
}
