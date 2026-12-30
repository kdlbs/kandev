package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	"github.com/stretchr/testify/require"
)

func TestLaunchUsesNativeWorkspacePath(t *testing.T) {
	store := newInMemoryWorktreeStore()
	original := newNativeWorkspacePreparer(t, store)
	taskDir := "retained-task"
	first := initBareGitRepo(t, "first")
	second := initBareGitRepo(t, "second")
	prep, err := original.Prepare(t.Context(), &EnvPrepareRequest{
		TaskID: taskDir, SessionID: "original", TaskEnvironmentID: "env", TaskDirName: taskDir, WorkspaceLayout: workspaceLayoutTaskRoot,
		Repositories: []RepoPrepareSpec{
			{RepositoryID: "first", RepositoryPath: first, RepoName: "first", BaseBranch: "main"},
			{RepositoryID: "second", RepositoryPath: second, RepoName: "second", BaseBranch: "main"},
		},
	}, nil)
	require.NoError(t, err)
	require.True(t, prep.Success, prep.ErrorMessage)
	require.NoError(t, os.Mkdir(filepath.Join(prep.WorktreePath, "second"), 0755))
	resolver := &countingProfileResolver{info: &AgentProfileInfo{ProfileID: "profile", AgentName: "auggie"}}
	for _, tc := range []struct {
		name, path, layout, priorPath string
		wantError                     bool
	}{
		{name: "retained root", path: prep.WorkspacePath, layout: workspaceLayoutTaskRoot},
		{name: "retained first checkout", path: prep.WorktreePath, layout: workspaceLayoutRepository},
		{name: "promote same directory", path: prep.WorkspacePath, layout: workspaceLayoutTaskRoot, priorPath: prep.WorkspacePath},
		{name: "replace different directory", path: prep.WorkspacePath, layout: workspaceLayoutTaskRoot, priorPath: prep.WorktreePath},
		{name: "missing", path: filepath.Join(t.TempDir(), "missing"), layout: workspaceLayoutTaskRoot, wantError: true},
		{name: "unrelated", path: t.TempDir(), layout: workspaceLayoutTaskRoot, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr, backend := newEnvironmentExecutionTestManagerWithProfileResolver(t, nil, resolver)
			mgr.preparerRegistry = NewPreparerRegistry(mgr.logger)
			preparer := newNativeWorkspacePreparer(t, store)
			mgr.preparerRegistry.Register(models.ExecutorTypeWorktree, preparer)
			mgr.worktreeMgr = preparer.worktreeMgr
			if !tc.wantError {
				mgr.SetWorkspaceInfoProvider(&fakeTaskEnvironmentProvider{info: &WorkspaceInfo{
					TaskEnvironmentID: "env", WorkspacePath: tc.path,
				}})
			}
			var previous *AgentExecution
			if tc.priorPath != "" {
				previous = &AgentExecution{
					ID: "workspace-only", TaskID: taskDir, SessionID: "resume", TaskEnvironmentID: "env",
					WorkspacePath: tc.priorPath, ExecutorType: string(models.ExecutorTypeWorktree), RuntimeName: executor.NameStandalone,
				}
				require.NoError(t, mgr.executionStore.Add(previous))
			}
			execution, err := mgr.Launch(t.Context(), &LaunchRequest{
				TaskID: taskDir, SessionID: "resume", AgentProfileID: "profile", TaskEnvironmentID: "env",
				ExecutorType: string(models.ExecutorTypeWorktree), UseWorktree: true, WorkspaceReuseRequired: true,
				ACPSessionID: "existing-native", StartAgent: true,
				RepositoryPath: first, RepositoryID: "first", TaskDirName: taskDir,
				WorkspaceLayout: tc.layout, NativeWorkspacePath: tc.path,
				Repositories: []RepoLaunchSpec{
					{RepositoryID: "first", RepositoryPath: first, RepoName: "first", BaseBranch: "main", WorktreeID: prep.Worktrees[0].WorktreeID},
					{RepositoryID: "second", RepositoryPath: second, RepoName: "second", BaseBranch: "main", WorktreeID: prep.Worktrees[1].WorktreeID},
				},
			})
			if tc.wantError {
				var blocked *RestoreRequiredError
				require.ErrorAs(t, err, &blocked)
				require.Equal(t, RestoreReasonWorkspaceIncompatible, blocked.Decision.Reason)
				require.Nil(t, backend.lastRequest)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.path, execution.WorkspacePath)
			if tc.priorPath == tc.path {
				require.Same(t, previous, execution)
				require.Nil(t, backend.lastRequest)
				return
			}
			if previous != nil {
				require.NotSame(t, previous, execution)
			}
			require.NotNil(t, backend.lastRequest)
			require.Equal(t, tc.path, backend.lastRequest.WorkspacePath)
		})
	}
}

func newNativeWorkspacePreparer(t *testing.T, store worktree.Store) *WorktreePreparer {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	log := newTestLocalLogger()
	mgr, err := worktree.NewManager(worktree.Config{Enabled: true, TasksBasePath: root, BranchPrefix: "feat/"}, store, log)
	require.NoError(t, err)
	return NewWorktreePreparer(mgr, log)
}

func TestLaunchBranchReplacementNativeWorkspace(t *testing.T) {
	for _, layout := range []string{workspaceLayoutRepository, workspaceLayoutTaskRoot} {
		t.Run(layout, func(t *testing.T) {
			store := newInMemoryWorktreeStore()
			preparer := newNativeWorkspacePreparer(t, store)
			source := initBareGitRepo(t, "source")
			remote := initBareGitRepo(t, "remote")
			runGitForPreparerTest(t, source, "remote", "add", "origin", remote)
			initial, err := preparer.Prepare(t.Context(), &EnvPrepareRequest{
				TaskID: "task", SessionID: "old", TaskEnvironmentID: "env", TaskDirName: "task",
				RepositoryID: "repo", RepositoryPath: source, RepoName: "source", BaseBranch: "main",
				WorkspaceLayout: layout,
			}, nil)
			require.NoError(t, err)
			require.True(t, initial.Success, initial.ErrorMessage)
			runGitForPreparerTest(t, source, "worktree", "remove", initial.WorktreePath)
			runGitForPreparerTest(t, source, "branch", "-D", initial.WorktreeBranch)
			root := filepath.Dir(initial.WorktreePath)
			require.NoError(t, os.RemoveAll(root))
			recorded := ""
			if layout == workspaceLayoutTaskRoot {
				recorded = root
			}
			resolver := &countingProfileResolver{info: &AgentProfileInfo{ProfileID: "profile", AgentName: "auggie"}}
			mgr, backend := newEnvironmentExecutionTestManagerWithProfileResolver(t, nil, resolver)
			mgr.preparerRegistry = NewPreparerRegistry(mgr.logger)
			mgr.preparerRegistry.Register(models.ExecutorTypeWorktree, preparer)
			mgr.SetWorktreeManager(preparer.worktreeMgr)
			_, err = mgr.Launch(t.Context(), &LaunchRequest{
				TaskID: "task", SessionID: "resume", TaskEnvironmentID: "env", TaskDirName: "task", AgentProfileID: "profile",
				RepositoryID: "repo", RepositoryPath: source, RepoName: "source", BaseBranch: "main",
				ExecutorType: string(models.ExecutorTypeWorktree), UseWorktree: true, AllowBranchReplacement: true,
				WorktreeID: initial.WorktreeID, WorkspaceLayout: layout, NativeWorkspacePath: recorded,
				ACPSessionID: "existing-native", StartAgent: true,
			})
			require.NoError(t, err)
			replacement, err := store.GetWorktreeByID(t.Context(), initial.WorktreeID)
			require.NoError(t, err)
			require.NotEqual(t, initial.WorktreePath, replacement.Path)
			require.NotEqual(t, initial.WorktreeBranch, replacement.Branch)
			if layout == workspaceLayoutRepository {
				recorded = replacement.Path
			}
			require.Equal(t, recorded, backend.lastRequest.WorkspacePath)
		})
	}
}

type nativeWorkspaceAdoptionStore struct {
	*inMemoryWorktreeStore
	receipts map[string]*models.WorkspaceAdoptionReceipt
}

func (s *nativeWorkspaceAdoptionStore) GetCurrentWorkspaceAdoption(_ context.Context, id string) (*models.WorkspaceAdoptionReceipt, error) {
	return s.receipts[id], nil
}

func TestNativeWorkspaceAdmissionAcceptsAdoptedSibling(t *testing.T) {
	store := &nativeWorkspaceAdoptionStore{inMemoryWorktreeStore: newInMemoryWorktreeStore(),
		receipts: make(map[string]*models.WorkspaceAdoptionReceipt)}
	preparer := newNativeWorkspacePreparer(t, store)
	firstSource := initBareGitRepo(t, "first")
	secondSource := initBareGitRepo(t, "second")
	prep, err := preparer.Prepare(t.Context(), &EnvPrepareRequest{
		TaskID: "task", WorkspaceID: "workspace", SessionID: "previous", TaskEnvironmentID: "env",
		TaskDirName: "task", WorkspaceLayout: workspaceLayoutTaskRoot,
		Repositories: []RepoPrepareSpec{
			{RepositoryID: "first", RepositoryPath: firstSource, RepoName: "first", BaseBranch: "main"},
			{RepositoryID: "second", RepositoryPath: secondSource, RepoName: "second", BaseBranch: "main"},
		},
	}, nil)
	require.NoError(t, err)
	require.True(t, prep.Success, prep.ErrorMessage)
	first, second := prep.Worktrees[0], prep.Worktrees[1]
	candidate := filepath.Join(prep.WorkspacePath, "second-new")
	origin := initBareGitRepo(t, "origin")
	runGitForPreparerTest(t, secondSource, "remote", "add", "origin", origin)
	runGitForPreparerTest(t, secondSource, "clone", "--no-local", "--branch", second.WorktreeBranch, secondSource, candidate)
	runGitForPreparerTest(t, candidate, "remote", "set-url", "origin", origin)
	marker, err := os.ReadFile(filepath.Join(second.WorktreePath, ".git"))
	require.NoError(t, err)
	admin, ok := strings.CutPrefix(strings.TrimSpace(string(marker)), "gitdir: ")
	require.True(t, ok)
	require.NoError(t, os.RemoveAll(admin))

	selection := models.WorkspaceAdoptionSelection{WorkspaceID: "workspace", Snapshot: models.WorkspaceRecoverySelectionSnapshot{
		TaskEnvironmentID: "env", EnvironmentOwnerTaskID: "task", TaskDirName: "task", WorkspacePath: prep.WorkspacePath,
		Slots: []models.WorkspaceRecoveryInventorySlot{{EnvironmentRepoID: "slot", RepositoryID: "second",
			WorktreePath: second.WorktreePath, WorktreeBranch: second.WorktreeBranch, RepositoryLocalPath: secondSource}},
	}}
	manager := preparer.worktreeMgr
	inspection, err := manager.InspectWorkspaceAdoption(t.Context(), selection, "slot", candidate)
	require.NoError(t, err)
	proof := inspection.Proof
	inspection.Close()
	store.receipts[second.WorktreeID] = &models.WorkspaceAdoptionReceipt{Preview: models.WorkspaceAdoptionPreview{
		Selection: selection, SlotID: "slot", Proof: proof,
	}}
	wt, err := store.GetWorktreeByID(t.Context(), second.WorktreeID)
	require.NoError(t, err)
	replacement := *wt
	replacement.Path = candidate
	require.NoError(t, store.UpdateWorktree(t.Context(), &replacement))
	manager.InvalidateWorkspaceAdoptionCache(second.WorktreeID)
	adopted, err := manager.ValidateWorkspaceAdoptionForReuse(t.Context(), worktree.CreateRequest{
		TaskEnvironmentID: "env", RepositoryID: "second", WorktreeID: second.WorktreeID,
	}, candidate)
	require.NoError(t, err)
	require.True(t, adopted)

	req := &LaunchRequest{
		TaskEnvironmentID: "env", ExecutorType: string(models.ExecutorTypeWorktree), UseWorktree: true, ACPSessionID: "native",
		WorkspaceLayout: workspaceLayoutRepository, NativeWorkspacePath: first.WorktreePath,
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "first", RepositoryPath: firstSource, RepoName: "first", WorktreeID: first.WorktreeID},
			{RepositoryID: "second", RepositoryPath: secondSource, RepoName: "second", WorktreeID: second.WorktreeID},
		},
	}
	require.NoError(t, validateLaunchWorkspaceAdmissionWithAdoption(t.Context(), req, first.WorktreePath, manager))
}
