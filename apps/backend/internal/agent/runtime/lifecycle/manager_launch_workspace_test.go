package lifecycle

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// TestResolveResumeWorktreePathUsesProviderPath pins the worktree-resume
// branch: the workspace comes from the persisted session, and the main repo's
// git dir is derived from the request so the executor can find the parent repo.
func TestResolveResumeWorktreePathUsesProviderPath(t *testing.T) {
	mgr := newTestManager(t)
	mgr.workspaceInfoProvider = &mockWorkspaceInfoProvider{infos: map[string]*WorkspaceInfo{
		"session-1": {SessionID: "session-1", WorkspacePath: "/work/task-1/backend"},
	}}
	req := &LaunchRequest{
		TaskID: "task-1", SessionID: "session-1",
		RepositoryPath: "/repos/backend", WorktreeID: "wt-1",
	}

	ws, gitDir, worktreeID, branch := mgr.resolveResumeWorktreePath(context.Background(), req)

	require.Equal(t, "/work/task-1/backend", ws)
	require.Equal(t, filepath.Join("/repos/backend", ".git"), gitDir)
	require.Equal(t, "wt-1", worktreeID)
	require.Empty(t, branch, "a resume reuses the existing branch rather than naming a new one")
}

func TestResolveResumeWorktreePathWithoutRepositoryPath(t *testing.T) {
	mgr := newTestManager(t)
	mgr.workspaceInfoProvider = &mockWorkspaceInfoProvider{infos: map[string]*WorkspaceInfo{
		"session-1": {SessionID: "session-1", WorkspacePath: "/work/task-1"},
	}}

	ws, gitDir, _, _ := mgr.resolveResumeWorktreePath(context.Background(),
		&LaunchRequest{TaskID: "task-1", SessionID: "session-1"})

	require.Equal(t, "/work/task-1", ws)
	require.Empty(t, gitDir)
}

func TestResolveResumeWorktreePathUnresolvableWorkspace(t *testing.T) {
	mgr := newTestManager(t)

	ws, gitDir, worktreeID, branch := mgr.resolveResumeWorktreePath(context.Background(),
		&LaunchRequest{TaskID: "task-1", SessionID: "session-1", WorktreeID: "wt-1"})

	require.Empty(t, ws)
	require.Empty(t, gitDir)
	require.Empty(t, worktreeID, "an unresolvable workspace must not leak a worktree ID")
	require.Empty(t, branch)
}

// TestLaunchResolveWorkspacePathSkipsCloneBasedExecutors pins the containment
// rule: a host checkout must never be handed to a clone-based executor.
func TestLaunchResolveWorkspacePathSkipsCloneBasedExecutors(t *testing.T) {
	log := newTestRegistryLogger()
	registry := NewExecutorRegistry(log)
	registry.Register(&capabilityExecutor{
		MockExecutor:  MockExecutor{name: "sprites"},
		requiresClone: true,
	})
	mgr := NewManager(newTestRegistry(), &MockEventBus{}, registry, nil, nil, nil,
		ExecutorFallbackWarn, "", log)
	cleanupManagerStopCh(t, mgr)

	ws, gitDir, worktreeID, branch := mgr.launchResolveWorkspacePath(context.Background(), &LaunchRequest{
		ExecutorType:   string(models.ExecutorTypeSprites),
		WorkspacePath:  "/host/checkout",
		RepositoryPath: "/repos/backend",
		SessionID:      "session-1",
	})

	require.Empty(t, ws, "a clone-based executor owns its own filesystem")
	require.Empty(t, gitDir)
	require.Empty(t, worktreeID)
	require.Empty(t, branch)
}

func TestLaunchResolveWorkspacePathFallsBackToRepositoryPath(t *testing.T) {
	mgr := newTestManager(t)

	ws, _, _, _ := mgr.launchResolveWorkspacePath(context.Background(), &LaunchRequest{
		RepositoryPath: "/repos/backend",
		SessionID:      "session-1",
	})

	require.Equal(t, "/repos/backend", ws,
		"a launch with no explicit workspace works directly in the repository")
}

// TestLaunchResolveWorkspacePathDefersWorktreeCreation pins that a fresh
// worktree launch returns nothing — the WorktreePreparer owns creation.
func TestLaunchResolveWorkspacePathDefersWorktreeCreation(t *testing.T) {
	mgr := newTestManager(t)

	ws, _, _, _ := mgr.launchResolveWorkspacePath(context.Background(), &LaunchRequest{
		UseWorktree:    true,
		RepositoryPath: "/repos/backend",
		SessionID:      "session-1",
	})

	require.Empty(t, ws, "a first worktree launch has no ACP session and defers to the preparer")
}

func TestValidateLaunchWorkspaceAdmissionRejectsUnrelatedRepository(t *testing.T) {
	source := initGitRepo(t)
	other := initGitRepo(t)
	req := &LaunchRequest{
		ExecutorType:   string(models.ExecutorTypeLocal),
		RepositoryID:   "repository-1",
		RepositoryPath: source,
		WorkspacePath:  other,
	}

	if err := validateLaunchWorkspaceAdmission(context.Background(), req, other); err == nil {
		t.Fatal("validateLaunchWorkspaceAdmission() accepted an unrelated repository")
	}
}

func TestValidateLaunchWorkspaceAdmissionDefersMissingWorktreeResume(t *testing.T) {
	source := initGitRepo(t)
	missing := filepath.Join(t.TempDir(), "removed-worktree")
	req := &LaunchRequest{
		ExecutorType:   string(models.ExecutorTypeWorktree),
		RepositoryID:   "repository-1",
		RepositoryPath: source,
		ACPSessionID:   "acp-session-1",
	}

	if err := validateLaunchWorkspaceAdmission(context.Background(), req, missing); err != nil {
		t.Fatalf("validateLaunchWorkspaceAdmission() rejected a missing worktree resume: %v", err)
	}
}

// TestValidateLaunchWorkspaceAdmissionUsesSanitizedRepositoryDirectory pins the
// multi-repo task root layout: launch specs carry the repository display name,
// which the worktree manager sanitized into the directory segment it actually
// created. Admission must look under that same segment.
func TestValidateLaunchWorkspaceAdmissionUsesSanitizedRepositoryDirectory(t *testing.T) {
	root := t.TempDir()
	first := initGitRepo(t)
	second := initGitRepo(t)
	addLinkedWorktree(t, first, filepath.Join(root, worktree.SanitizeRepoDirName("kdlbs/kandev")))
	addLinkedWorktree(t, second, filepath.Join(root, worktree.SanitizeRepoDirName("kdlbs/docs")))

	req := &LaunchRequest{
		ExecutorType: string(models.ExecutorTypeLocal),
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "repository-1", RepositoryPath: first, RepoName: "kdlbs/kandev"},
			{RepositoryID: "repository-2", RepositoryPath: second, RepoName: "kdlbs/docs"},
		},
	}

	if err := validateLaunchWorkspaceAdmission(context.Background(), req, root); err != nil {
		t.Fatalf("validateLaunchWorkspaceAdmission() rejected a sanitized repository directory: %v", err)
	}
}

func TestValidateLaunchWorkspaceAdmissionUsesNestedRepositoryRelativePaths(t *testing.T) {
	root := t.TempDir()
	first := initGitRepo(t)
	second := initGitRepo(t)
	firstPath := filepath.Join(root, "first")
	secondPath := filepath.Join(firstPath, "kandev", "second")
	addLinkedWorktree(t, first, firstPath)
	if err := os.MkdirAll(filepath.Dir(secondPath), 0o755); err != nil {
		t.Fatal(err)
	}
	addLinkedWorktree(t, second, secondPath)

	req := &LaunchRequest{
		ExecutorType:    string(models.ExecutorTypeWorktree),
		ACPSessionID:    "acp-session-1",
		WorkspaceLayout: "task_root",
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "repository-1", RepositoryPath: first, RepoName: "first", WorkspaceRelativePath: "first"},
			{RepositoryID: "repository-2", RepositoryPath: second, RepoName: "second", WorkspaceRelativePath: "first/kandev/second"},
		},
	}

	if err := validateLaunchWorkspaceAdmission(context.Background(), req, root); err != nil {
		t.Fatalf("validateLaunchWorkspaceAdmission() rejected nested repository paths: %v", err)
	}
}

// TestValidateLaunchWorkspaceAdmissionRejectsUnrelatedSanitizedWorktreeOnResume
// keeps the resume path fail-closed once the sanitized directory is the one
// inspected: a checkout of a different repository must not be admitted just
// because the raw display name resolves to nothing.
func TestValidateLaunchWorkspaceAdmissionRejectsUnrelatedSanitizedWorktreeOnResume(t *testing.T) {
	root := t.TempDir()
	first := initGitRepo(t)
	second := initGitRepo(t)
	unrelated := initGitRepo(t)
	addLinkedWorktree(t, first, filepath.Join(root, worktree.SanitizeRepoDirName("kdlbs/kandev")))
	addLinkedWorktree(t, unrelated, filepath.Join(root, worktree.SanitizeRepoDirName("kdlbs/docs")))

	req := &LaunchRequest{
		ExecutorType: string(models.ExecutorTypeWorktree),
		ACPSessionID: "acp-session-1",
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "repository-1", RepositoryPath: first, RepoName: "kdlbs/kandev"},
			{RepositoryID: "repository-2", RepositoryPath: second, RepoName: "kdlbs/docs"},
		},
	}

	if err := validateLaunchWorkspaceAdmission(context.Background(), req, root); err == nil {
		t.Fatal("validateLaunchWorkspaceAdmission() accepted an unrelated checkout at the sanitized directory")
	}
}

func addLinkedWorktree(t *testing.T, source, destination string) {
	t.Helper()
	cmd := exec.Command("git", "worktree", "add", "--detach", destination)
	cmd.Dir = source
	cmd.Env = newIsolatedGitEnv()
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git worktree add %q: %v: %s", destination, err, output)
	}
}

func TestTruncateID(t *testing.T) {
	require.Equal(t, "abc", truncateID("abc", 8))
	require.Equal(t, "abcdefgh", truncateID("abcdefgh", 8))
	require.Equal(t, "abcdefgh", truncateID("abcdefghijkl", 8))
}

func TestExecutorRunningStatusFromExecution(t *testing.T) {
	require.Equal(t, models.ExecutorRunningStatusStarting, executorRunningStatusFromExecution(nil))

	for status, want := range map[v1.AgentStatus]string{
		v1.AgentStatusRunning:   models.ExecutorRunningStatusRunning,
		v1.AgentStatusReady:     models.ExecutorRunningStatusReady,
		v1.AgentStatusFailed:    models.ExecutorRunningStatusFailed,
		v1.AgentStatusStopped:   models.ExecutorRunningStatusStopped,
		v1.AgentStatusCompleted: models.ExecutorRunningStatusComplete,
		v1.AgentStatusStarting:  models.ExecutorRunningStatusStarting,
		"":                      models.ExecutorRunningStatusStarting,
	} {
		require.Equal(t, want, executorRunningStatusFromExecution(&AgentExecution{Status: status}),
			"status %q", status)
	}
}

func TestIsTerminalExecutorRunningStatus(t *testing.T) {
	require.True(t, isTerminalExecutorRunningStatus(models.ExecutorRunningStatusFailed))
	require.True(t, isTerminalExecutorRunningStatus(models.ExecutorRunningStatusStopped))
	require.True(t, isTerminalExecutorRunningStatus(models.ExecutorRunningStatusComplete))
	require.False(t, isTerminalExecutorRunningStatus(models.ExecutorRunningStatusRunning),
		"a live row must keep its local liveness handle")
	require.False(t, isTerminalExecutorRunningStatus(models.ExecutorRunningStatusStarting))
}

// A first Local launch with several repositories is rooted at the primary
// checkout; secondary repositories are linked after admission, so admission
// must validate each one at its own checkout.
func TestValidateLaunchWorkspaceAdmissionAcceptsFreshLocalMultiRepository(t *testing.T) {
	first := initGitRepo(t)
	second := initGitRepo(t)
	req := &LaunchRequest{
		ExecutorType: string(models.ExecutorTypeLocal),
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "repository-1", RepositoryPath: first, RepoName: "first"},
			{RepositoryID: "repository-2", RepositoryPath: second, RepoName: "second"},
		},
	}

	if err := validateLaunchWorkspaceAdmission(context.Background(), req, first); err != nil {
		t.Fatalf("validateLaunchWorkspaceAdmission() rejected a fresh local multi-repository launch: %v", err)
	}
}
