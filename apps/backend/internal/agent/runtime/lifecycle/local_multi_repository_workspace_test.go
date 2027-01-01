package lifecycle

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

func initSiblingGitRepos(t *testing.T) (string, string) {
	t.Helper()
	parent := canonicalTempDir(t)
	primary := filepath.Join(parent, "primary")
	secondary := filepath.Join(parent, "secondary")
	for _, dir := range []string{primary, secondary} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create repository directory %q: %v", dir, err)
		}
		initGitRepoAt(t, dir)
	}
	return primary, secondary
}

func localMultiRepoLaunch(primary, secondary string) *LaunchRequest {
	return &LaunchRequest{
		ExecutorType:    string(models.ExecutorTypeLocal),
		WorkspaceLayout: "repository",
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "repo-1", RepositoryPath: primary, RepoName: "primary"},
			{RepositoryID: "repo-2", RepositoryPath: secondary, RepoName: "secondary"},
		},
	}
}

func localMixedRepositoryLaunch(t *testing.T) *LaunchRequest {
	t.Helper()
	isolateGitEnv(t)
	primary, secondary := initSiblingGitRepos(t)
	req := localMultiRepoLaunch(primary, secondary)
	req.TaskID, req.WorkspaceID, req.SessionID = "task-1", "ws-1", "session-1"
	req.AgentProfileID = "profile-1"
	req.RepositoryID, req.RepositoryPath = "repo-1", primary
	req.WorkspaceFolders = []WorkspaceFolderSpec{{Name: "notes", LocalPath: canonicalTempDir(t)}}
	return req
}

func TestLocalMultiRepositoryManagedRootResumeRepointsRepository(t *testing.T) {
	home := canonicalTempDir(t)
	req := localMixedRepositoryLaunch(t)
	secondary := req.Repositories[1].RepositoryPath
	launch := func() (*AgentExecution, *mockAgentServer) {
		t.Helper()
		manager, backend := newEnvironmentExecutionTestManagerWithProfileResolver(t, nil, &countingProfileResolver{
			info: &AgentProfileInfo{ProfileID: req.AgentProfileID, AgentName: "claude-acp"},
		})
		manager.dataDir = home
		server := newMockAgentServer(t)
		t.Cleanup(server.Close)
		backend.client = createTestClient(t, server.server.URL)
		t.Cleanup(backend.client.Close)
		execution, err := manager.Launch(t.Context(), req)
		require.NoError(t, err)
		require.NoError(t, manager.StartAgentProcess(t.Context(), execution.ID))
		return execution, server
	}

	first, initial := launch()
	require.Contains(t, initial.getActionLog(), "agent.session.new")
	require.NotEmpty(t, first.ACPSessionID())
	require.Equal(t, filepath.Join(home, "tasks", req.WorkspaceID, req.TaskID), first.WorkspacePath)
	link := filepath.Join(first.WorkspacePath, "secondary")
	require.True(t, sameDirectory(link, secondary))

	req.WorkspacePath, req.WorkspaceReuseRequired = first.WorkspacePath, true
	req.ACPSessionID = first.ACPSessionID()
	req.Repositories[1].RepositoryPath = initGitRepo(t)
	require.NoError(t, os.RemoveAll(secondary), "remove the prior checkout so its managed link is dangling")
	resumed, restored := launch()
	require.Equal(t, first.WorkspacePath, resumed.WorkspacePath)
	require.True(t, sameDirectory(link, req.Repositories[1].RepositoryPath))
	require.Contains(t, restored.getActionLog(), "agent.session.load")
	require.NotContains(t, restored.getActionLog(), "agent.session.new")
}

func TestLocalManagedWorkspaceRejectsCaseAliasedRepositoryDestinations(t *testing.T) {
	for _, includeFolder := range []bool{false, true} {
		for _, existingLinks := range []bool{false, true} {
			name := "repositories"
			if includeFolder {
				name = "folder and repository"
			}
			if existingLinks {
				name += " with existing links"
			} else {
				name += " with missing links"
			}
			t.Run(name, func(t *testing.T) {
				root := canonicalTempDir(t)
				owner := worktree.OwnedDirectoryLinkOwner{TaskID: "task-1", TaskDirName: "task-1"}
				require.NoError(t, storageworkspaces.WriteOwnershipMarker(root, storageworkspaces.OwnershipMarker{
					TaskID: owner.TaskID, TaskDirName: owner.TaskDirName, LayoutVersion: storageworkspaces.LayoutVersionScratch,
				}))
				first, second := t.TempDir(), t.TempDir()
				probe, err := os.MkdirTemp(root, ".KandevCaseProbe-")
				require.NoError(t, err)
				probeAlias, err := os.Lstat(filepath.Join(root, strings.ToLower(filepath.Base(probe))))
				aliases := err == nil && sameFilePathInfo(t, probe, probeAlias)
				require.NoError(t, os.Remove(probe))
				repoNameA, repoNameB := "API", "api"
				var folders []WorkspaceFolderSpec
				if includeFolder {
					repoNameA, repoNameB = "Notes", "notes"
					folders = []WorkspaceFolderSpec{{Name: repoNameA, LocalPath: first}}
				}
				oldFirst, oldSecond := t.TempDir(), t.TempDir()
				if existingLinks {
					_, err := worktree.CreateOwnedDirectoryLink(root, repoNameA, oldFirst)
					require.NoError(t, err)
					firstInfo, err := os.Lstat(filepath.Join(root, repoNameA))
					require.NoError(t, err)
					secondInfo, err := os.Lstat(filepath.Join(root, repoNameB))
					if os.IsNotExist(err) {
						_, err = worktree.CreateOwnedDirectoryLink(root, repoNameB, oldSecond)
						require.NoError(t, err)
						secondInfo, err = os.Lstat(filepath.Join(root, repoNameB))
					}
					require.NoError(t, err)
					aliases = os.SameFile(firstInfo, secondInfo)
					if !aliases {
						require.True(t, sameDirectory(filepath.Join(root, repoNameA), oldFirst))
						require.True(t, sameDirectory(filepath.Join(root, repoNameB), oldSecond))
					}
				}
				req := &LaunchRequest{
					TaskID: owner.TaskID, WorkspaceLayout: workspaceLayoutTaskRoot,
					ExecutorType: string(models.ExecutorTypeLocal), WorkspaceFolders: folders,
				}
				if includeFolder {
					req.Repositories = []RepoLaunchSpec{{RepositoryID: "repo-1", RepoName: repoNameB, RepositoryPath: second}}
				} else {
					req.Repositories = []RepoLaunchSpec{
						{RepositoryID: "repo-1", RepoName: repoNameA, RepositoryPath: first},
						{RepositoryID: "repo-2", RepoName: repoNameB, RepositoryPath: second},
					}
				}
				manager := newTestManager(t)
				err = manager.reconcileWorkspaceSourcesForLaunch(t.Context(), req, root)
				if aliases {
					require.Error(t, err, "case-aliased destinations must be rejected before either link changes")
					switch {
					case existingLinks:
						require.True(t, sameDirectory(filepath.Join(root, repoNameA), oldFirst))
					case includeFolder:
						require.True(t, sameDirectory(filepath.Join(root, repoNameA), first))
					default:
						_, firstErr := os.Lstat(filepath.Join(root, repoNameA))
						require.ErrorIs(t, firstErr, os.ErrNotExist)
					}
					return
				}
				require.NoError(t, err)
				require.True(t, sameDirectory(filepath.Join(root, repoNameA), first))
				require.True(t, sameDirectory(filepath.Join(root, repoNameB), second))
			})
		}
	}
}

func sameFilePathInfo(t *testing.T, path string, info os.FileInfo) bool {
	t.Helper()
	pathInfo, err := os.Lstat(path)
	require.NoError(t, err)
	return os.SameFile(pathInfo, info)
}

func coldLocalMixedWorkspace(t *testing.T) (*Manager, *createInstanceExecutor, *WorkspaceInfo) {
	t.Helper()
	req := localMixedRepositoryLaunch(t)
	initial, _ := newEnvironmentExecutionTestManager(t, nil)
	initial.dataDir = canonicalTempDir(t)
	first, err := initial.Launch(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, initial.scratchWorkspacePath(req), first.WorkspacePath)
	require.True(t, sameDirectory(filepath.Join(first.WorkspacePath, "secondary"), req.Repositories[1].RepositoryPath))
	info := &WorkspaceInfo{
		TaskID: req.TaskID, WorkspaceID: req.WorkspaceID, SessionID: req.SessionID, AgentID: first.AgentID,
		TaskEnvironmentID: "env-1", ValidatedTaskEnvironmentID: "env-1",
		ExecutorType: req.ExecutorType, ValidatedExecutorType: req.ExecutorType,
		WorkspacePath: first.WorkspacePath, WorkspaceLayout: req.WorkspaceLayout,
		WorkspaceRepositories: workspaceRepositorySpecsFromLaunch(req), WorkspaceFolders: req.WorkspaceFolders,
	}
	manager, backend := newEnvironmentExecutionTestManager(t, &mockWorkspaceInfoProvider{
		infos: map[string]*WorkspaceInfo{info.SessionID: info},
	})
	manager.dataDir = initial.dataDir
	return manager, backend, info
}

func TestLocalMultiRepositoryManagedRootColdStart(t *testing.T) {
	for _, scenario := range []struct {
		name        string
		environment bool
		primary     bool
		missingLink bool
	}{
		{name: "session"},
		{name: "environment", environment: true},
		{name: "session missing link", missingLink: true},
		{name: "session primary checkout moved", primary: true},
		{name: "environment primary checkout moved", environment: true, primary: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			manager, backend, info := coldLocalMixedWorkspace(t)
			index := 1
			if scenario.primary {
				index = 0
			}
			repository := &info.WorkspaceRepositories[index]
			link := filepath.Join(info.WorkspacePath, workspaceRepositoryEntryName(repository.RepoName))
			original, target := repository.RepositoryPath, repository.RepositoryPath
			if scenario.missingLink {
				require.NoError(t, os.Remove(link))
			} else {
				target = initGitRepo(t)
				repository.RepositoryPath = target
			}
			ensure, id := manager.GetOrEnsureExecution, info.SessionID
			if scenario.environment {
				ensure, id = manager.GetOrEnsureExecutionForEnvironment, info.TaskEnvironmentID
			}
			execution, err := ensure(t.Context(), id)
			require.NoError(t, err, "CreateInstance calls = %d", backend.createCount.Load())
			require.EqualValues(t, 1, backend.createCount.Load())
			require.Equal(t, info.WorkspacePath, execution.WorkspacePath)
			require.True(t, sameDirectory(link, target))
			require.DirExists(t, original)
			require.NoError(t, validateWorkspaceInfoForExecution(t.Context(), info))
		})
	}
}

func TestLocalMultiRepositoryManagedRootColdStartRefusals(t *testing.T) {
	for _, scenario := range []string{"missing source", "not a checkout", "explicit placement", "other owner"} {
		t.Run(scenario, func(t *testing.T) {
			manager, backend, info := coldLocalMixedWorkspace(t)
			repository := &info.WorkspaceRepositories[1]
			original := repository.RepositoryPath
			switch scenario {
			case "missing source":
				repository.RepositoryPath = filepath.Join(t.TempDir(), "missing")
			case "not a checkout":
				repository.RepositoryPath = canonicalTempDir(t)
			case "explicit placement":
				repository.RepositoryPath = initGitRepo(t)
				repository.WorkspaceRelativePath = "task-1/secondary"
			case "other owner":
				repository.RepositoryPath = initGitRepo(t)
				require.NoError(t, os.Remove(filepath.Join(info.WorkspacePath, storageworkspaces.OwnershipMarkerFilename)))
				require.NoError(t, storageworkspaces.WriteOwnershipMarker(info.WorkspacePath, storageworkspaces.OwnershipMarker{
					TaskID: "other", WorkspaceID: info.WorkspaceID, TaskDirName: info.TaskID, LayoutVersion: storageworkspaces.LayoutVersionScratch,
				}))
			}
			_, err := manager.GetOrEnsureExecution(t.Context(), info.SessionID)
			require.ErrorIs(t, err, ErrSessionWorkspaceNotReady)
			require.Zero(t, backend.createCount.Load())
			require.True(t, sameDirectory(filepath.Join(info.WorkspacePath, "secondary"), original))
			if scenario == "missing source" {
				require.ErrorContains(t, err, repository.RepositoryPath)
				require.ErrorContains(t, err, repository.RepositoryID)
				require.NotContains(t, err.Error(), "stat "+repository.RepositoryPath)
				require.ErrorIs(t, err, os.ErrNotExist)
				require.NotErrorIs(t, err, models.ErrWorkspaceReusePermanent)
				require.NoError(t, os.Mkdir(repository.RepositoryPath, 0o755))
				initGitRepoAt(t, repository.RepositoryPath)
				_, err = manager.GetOrEnsureExecution(t.Context(), info.SessionID)
				require.NoError(t, err)
				require.EqualValues(t, 1, backend.createCount.Load())
				require.True(t, sameDirectory(filepath.Join(info.WorkspacePath, "secondary"), repository.RepositoryPath))
			}
		})
	}
}

func TestLocalMultiRepositoryManagedRootRepointBoundaries(t *testing.T) {
	for _, scenario := range []string{
		"missing marker", "other task", "other workspace", "semantic marker",
		"user root", "unmanaged copy", "linked root", "nested entry",
	} {
		t.Run(scenario, func(t *testing.T) {
			manager := newTestManager(t)
			manager.dataDir = canonicalTempDir(t)
			req := localMultiRepoLaunch(canonicalTempDir(t), canonicalTempDir(t))
			req.TaskID, req.WorkspaceID = "task-1", "ws-1"
			req.WorkspaceFolders = []WorkspaceFolderSpec{{Name: "notes", LocalPath: canonicalTempDir(t)}}
			root := manager.scratchWorkspacePath(req)
			marker := storageworkspaces.OwnershipMarker{
				TaskID: req.TaskID, TaskDirName: req.TaskID, WorkspaceID: req.WorkspaceID,
				LayoutVersion: storageworkspaces.LayoutVersionScratch,
			}
			switch scenario {
			case "other task":
				marker.TaskID = "other"
			case "other workspace":
				marker.WorkspaceID = "other"
			case "semantic marker":
				marker.LayoutVersion = storageworkspaces.LayoutVersionSemantic
			case "user root":
				root = req.Repositories[0].RepositoryPath
			case "unmanaged copy":
				root = filepath.Join(canonicalTempDir(t), "tasks", req.WorkspaceID, req.TaskID)
			case "linked root":
				require.NoError(t, os.MkdirAll(filepath.Dir(root), 0o755))
				require.NoError(t, os.Symlink(canonicalTempDir(t), root))
			}
			require.NoError(t, os.MkdirAll(root, 0o755))
			physical, err := filepath.EvalSymlinks(root)
			require.NoError(t, err)
			if scenario != "missing marker" {
				require.NoError(t, storageworkspaces.WriteOwnershipMarker(physical, marker))
			}
			_, err = worktree.CreateOwnedDirectoryLink(physical, "notes", req.WorkspaceFolders[0].LocalPath)
			require.NoError(t, err)
			parent := physical
			if scenario == "nested entry" {
				parent = filepath.Join(physical, "nested")
				req.Repositories[1].WorkspaceRelativePath = "task-1/nested/secondary"
			}
			original := canonicalTempDir(t)
			link, err := worktree.CreateOwnedDirectoryLink(parent, "secondary", original)
			require.NoError(t, err)
			require.Error(t, manager.reconcileWorkspaceSourcesForLaunch(t.Context(), req, root))
			require.True(t, sameDirectory(link, original))
		})
	}
}

func TestValidateLaunchWorkspaceAdmissionLocalSingleRepository(t *testing.T) {
	repository := initGitRepo(t)
	req := &LaunchRequest{
		ExecutorType:    string(models.ExecutorTypeLocal),
		WorkspaceLayout: "repository",
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "repo-1", RepositoryPath: repository, RepoName: "primary"},
		},
	}

	require.NoError(t, validateLaunchWorkspaceAdmission(context.Background(), req, repository))
}

func TestValidateWorkspaceInfoForExecutionRejectsRepositoryFilePermanently(t *testing.T) {
	file := writeMarker(t, t.TempDir())
	err := validateWorkspaceInfoForExecution(context.Background(), &WorkspaceInfo{
		ExecutorType:          string(models.ExecutorTypeLocal),
		WorkspacePath:         file,
		WorkspaceRepositories: []WorkspaceRepositorySpec{{RepositoryID: "repo-1", RepositoryPath: file}},
	})
	require.ErrorIs(t, err, worktree.ErrReuseWorktreeUnavailable)
	require.ErrorIs(t, err, models.ErrWorkspaceReusePermanent)
	require.ErrorIs(t, err, models.ErrWorkspaceReuseUnsafe)
}

func TestValidateLaunchWorkspaceAdmissionLocalMultiRepositoryUsesEachLocalPath(t *testing.T) {
	primary, secondary := initSiblingGitRepos(t)
	req := localMultiRepoLaunch(primary, secondary)

	require.NoError(t, validateLaunchWorkspaceAdmission(context.Background(), req, primary),
		"a local multi-repository launch must validate secondary repositories at their registered local paths")
}

func TestLocalMultiRepositoryLaunchValidatesAndLinksRegisteredCheckouts(t *testing.T) {
	primary, secondary := initSiblingGitRepos(t)
	if err := os.WriteFile(filepath.Join(secondary, "secondary.txt"), []byte("from-secondary"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := localMultiRepoLaunch(primary, secondary)

	require.NoError(t, validateLaunchWorkspaceAdmission(context.Background(), req, primary))
	require.NoError(t, reconcileWorkspaceRepositoriesAtLayout(
		primary, req.WorkspaceLayout, workspaceRepositorySpecsFromLaunch(req), nil,
		testWorkspaceLinkOwner(), "",
	))
	if _, err := os.Lstat(filepath.Join(primary, "primary")); !os.IsNotExist(err) {
		t.Fatalf("primary repository received a self-referential entry: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(primary, "secondary", "secondary.txt"))
	require.NoError(t, err)
	require.Equal(t, "from-secondary", string(got))

	preparer := NewLocalPreparer(newTestLocalLogger())
	result, err := preparer.Prepare(context.Background(), &EnvPrepareRequest{
		WorkspacePath:   primary,
		RepositoryPath:  primary,
		RepositoryID:    "repo-1",
		WorkspaceLayout: req.WorkspaceLayout,
	}, nil)
	require.NoError(t, err)
	require.True(t, result.Success)
}

func TestLocalMultiRepositoryPreservesTrackedLink(t *testing.T) {
	isolateGitEnv(t)
	for _, layout := range []string{"repository", workspaceLayoutCurrentRoot} {
		t.Run(layout, func(t *testing.T) {
			primary, secondary := initSiblingGitRepos(t)
			req := localMultiRepoLaunch(primary, secondary)
			req.WorkspaceLayout = layout
			req.Repositories[1].RepoName = "orgzly-II"
			personal := filepath.Join(filepath.Dir(primary), "personal")
			require.NoError(t, os.Mkdir(personal, 0o755))
			initGitRepoAt(t, personal)
			link := filepath.Join(primary, "orgzly-II")
			target := filepath.Join("..", "personal")
			require.NoError(t, os.Symlink(target, link))
			runGitForPreparerTest(t, primary, "add", "orgzly-II")
			runGitForPreparerTest(t, primary, "-c", "user.name=Test", "-c", "user.email=test@test.local", "commit", "-m", "track link")

			assert.Error(t, validateLaunchWorkspaceAdmission(context.Background(), req, primary))
			assert.Error(t, newTestManager(t).reconcileWorkspaceSourcesForLaunch(context.Background(), req, primary))
			got, err := os.Readlink(link)
			require.NoError(t, err)
			assert.Equal(t, target, got)
			assert.Empty(t, runGitForPreparerTest(t, primary, "status", "--porcelain"))
		})
	}
}

func TestLocalMultiRepositoryRollbackDuringAdmission(test *testing.T) {
	if runtime.GOOS == "windows" {
		test.Skip("requires a POSIX Git wrapper")
	}
	isolateGitEnv(test)
	primary, secondary := initSiblingGitRepos(test)
	entry, err := worktree.CreateOwnedDirectoryLink(primary, "secondary", secondary)
	require.NoError(test, err)
	realGit, err := exec.LookPath("git")
	require.NoError(test, err)
	bin := test.TempDir()
	script := `#!/bin/sh
if [ "$(pwd -P)" = "$SECONDARY_REPO" ] && [ "$2" = --show-toplevel ]; then
  rm "$PROVISIONAL_LINK" || exit 1
fi
exec "$REAL_GIT" "$@"
`
	require.NoError(test, os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700))
	test.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	test.Setenv("REAL_GIT", realGit)
	test.Setenv("SECONDARY_REPO", secondary)
	test.Setenv("PROVISIONAL_LINK", entry)
	req := localMultiRepoLaunch(primary, secondary)
	require.NoError(test, validateLaunchWorkspaceAdmission(test.Context(), req, primary))
	_, err = os.Lstat(entry)
	require.ErrorIs(test, err, os.ErrNotExist)
	require.NoError(test, newTestManager(test).reconcileWorkspaceSourcesForLaunch(test.Context(), req, primary))
	require.True(test, sameDirectory(entry, secondary))
}

func TestLocalMultiRepositoryExistingEntry(t *testing.T) {
	for _, kind := range []string{"dangling", "directory", "file", "subdirectory", "matching"} {
		t.Run(kind, func(t *testing.T) {
			primary, secondary := initSiblingGitRepos(t)
			req := localMultiRepoLaunch(primary, secondary)
			entry := filepath.Join(primary, "secondary")
			switch kind {
			case "dangling":
				require.NoError(t, os.Symlink("missing", entry))
			case "directory":
				require.NoError(t, os.Mkdir(entry, 0o755))
			case "file":
				require.NoError(t, os.WriteFile(entry, []byte("keep"), 0o600))
			case "subdirectory":
				child := filepath.Join(secondary, "child")
				require.NoError(t, os.Mkdir(child, 0o755))
				require.NoError(t, os.Symlink(child, entry))
			case "matching":
				require.NoError(t, os.Symlink(filepath.Join("..", "secondary"), entry))
			}
			before, err := os.Lstat(entry)
			require.NoError(t, err)
			admission := validateLaunchWorkspaceAdmission(context.Background(), req, primary)
			execution := validateWorkspaceInfoForExecution(context.Background(), &WorkspaceInfo{
				WorkspacePath: primary, WorkspaceLayout: req.WorkspaceLayout, ExecutorType: req.ExecutorType,
				WorkspaceRepositories: workspaceRepositorySpecsFromLaunch(req),
			})
			reconcile := newTestManager(t).reconcileWorkspaceSourcesForLaunch(context.Background(), req, primary)
			if kind == "matching" {
				require.NoError(t, admission)
				require.NoError(t, execution)
				require.NoError(t, reconcile)
			} else {
				assert.Error(t, admission)
				assert.Error(t, execution)
				assert.Error(t, reconcile)
			}
			after, err := os.Lstat(entry)
			require.NoError(t, err)
			require.True(t, os.SameFile(before, after))
		})
	}
}

func TestLocalMultiRepositoryLaterConflictLeavesNoLinks(t *testing.T) {
	for _, conflict := range []string{"occupied", "normalized", "missing source", "linked parent"} {
		t.Run(conflict, func(t *testing.T) {
			primary, secondary := initSiblingGitRepos(t)
			req := localMultiRepoLaunch(primary, secondary)
			req.Repositories[1].RepoName = "orgzly-II"
			third := RepoLaunchSpec{RepositoryID: "repo-3", RepositoryPath: initGitRepo(t), RepoName: "third"}
			switch conflict {
			case "occupied":
				require.NoError(t, os.WriteFile(filepath.Join(primary, "third"), []byte("keep"), 0o600))
			case "normalized":
				third.RepoName = "orgzly--II"
			case "missing source":
				third.RepositoryPath = filepath.Join(t.TempDir(), "missing")
			case "linked parent":
				require.NoError(t, os.Symlink(t.TempDir(), filepath.Join(primary, "nested")))
				third.WorkspaceRelativePath = "primary/nested/third"
			}
			req.Repositories = append(req.Repositories, third)
			assert.Error(t, validateLaunchWorkspaceAdmission(context.Background(), req, primary))
			assert.Error(t, newTestManager(t).reconcileWorkspaceSourcesForLaunch(context.Background(), req, primary))
			_, err := os.Lstat(filepath.Join(primary, "orgzly-II"))
			require.ErrorIs(t, err, os.ErrNotExist)
			if conflict == "occupied" {
				got, err := os.ReadFile(filepath.Join(primary, "third"))
				require.NoError(t, err)
				require.Equal(t, "keep", string(got))
			}
		})
	}
}

func TestValidateLaunchWorkspaceAdmissionLocalExplicitRelativePathIsNotBypassed(t *testing.T) {
	primary, secondary := initSiblingGitRepos(t)
	req := localMultiRepoLaunch(primary, secondary)
	req.WorkspaceLayout = workspaceLayoutCurrentRoot
	req.Repositories[1].WorkspaceRelativePath = "linked"
	require.NoError(t, os.Symlink(secondary, filepath.Join(primary, "linked")))

	require.NoError(t, validateLaunchWorkspaceAdmission(context.Background(), req, primary))

	require.NoError(t, os.Remove(filepath.Join(primary, "linked")))
	err := validateLaunchWorkspaceAdmission(context.Background(), req, primary)
	require.Error(t, err, "an explicit workspace_relative_path must not fall back to the repository local path")
}

func TestValidateLaunchWorkspaceAdmissionLocalExplicitRelativePathForRepositoryLayout(t *testing.T) {
	taskRoot := canonicalTempDir(t)
	primary := filepath.Join(taskRoot, "primary")
	secondary := filepath.Join(taskRoot, "secondary")
	for _, dir := range []string{primary, secondary} {
		require.NoError(t, os.MkdirAll(dir, 0o755))
		initGitRepoAt(t, dir)
	}
	linkPath := filepath.Join(taskRoot, "linked")
	require.NoError(t, os.Symlink(secondary, linkPath))
	req := &LaunchRequest{
		ExecutorType:    string(models.ExecutorTypeLocal),
		WorkspaceLayout: "repository",
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "repo-1", RepositoryPath: primary, RepoName: "primary"},
			{RepositoryID: "repo-2", RepositoryPath: secondary, RepoName: "secondary", WorkspaceRelativePath: "linked"},
		},
	}

	require.NoError(t, validateLaunchWorkspaceAdmission(context.Background(), req, primary))

	require.NoError(t, os.Remove(linkPath))
	err := validateLaunchWorkspaceAdmission(context.Background(), req, primary)
	require.Error(t, err, "explicit task-root relative placement must keep resolving from the task root")
}

func TestWorkspaceRepositoryCandidateResolvesExplicitPathFromTaskRootForRepositoryLayout(t *testing.T) {
	taskRoot := t.TempDir()
	workspace := filepath.Join(taskRoot, "primary")
	require.Equal(t,
		filepath.Join(taskRoot, "secondary"),
		workspaceRepositoryCandidate(workspace, "repository", "secondary", "secondary"),
	)
	require.Equal(t, "", workspaceRepositoryCandidate(workspace, "repository", "secondary", "../escape"))
}

func TestValidateLaunchWorkspaceAdmissionRejectsEscapingExplicitRelativePath(t *testing.T) {
	primary, secondary := initSiblingGitRepos(t)
	req := localMultiRepoLaunch(primary, secondary)
	req.Repositories[1].WorkspaceRelativePath = "../escape"

	err := validateLaunchWorkspaceAdmission(context.Background(), req, primary)
	require.Error(t, err)
	require.Contains(t, err.Error(), "workspace relative path")
	require.NotContains(t, strings.ToLower(err.Error()), "getfileattributesex")
}

func TestValidateLaunchWorkspaceAdmissionWorktreeUsesWorktreeCheckouts(t *testing.T) {
	primary, secondary := initSiblingGitRepos(t)
	taskRoot := t.TempDir()
	secondaryWorktree := filepath.Join(taskRoot, "secondary")
	require.NoError(t, os.MkdirAll(secondaryWorktree, 0o755))
	initGitRepoAt(t, secondaryWorktree)
	addLinkedWorktree(t, primary, filepath.Join(taskRoot, "primary"))
	req := &LaunchRequest{
		ExecutorType:    string(models.ExecutorTypeWorktree),
		WorkspaceLayout: workspaceLayoutTaskRoot,
		ACPSessionID:    "acp-session-1",
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "repo-1", RepositoryPath: primary, RepoName: "primary"},
			{RepositoryID: "repo-2", RepositoryPath: secondary, RepoName: "secondary"},
		},
	}

	err := validateLaunchWorkspaceAdmission(context.Background(), req, taskRoot)
	require.Error(t, err, "a worktree launch must reject an unrelated checkout instead of using the registered local path")
	require.NotContains(t, strings.ToLower(err.Error()), "getfileattributesex")

	require.NoError(t, os.RemoveAll(secondaryWorktree))
	addLinkedWorktree(t, secondary, secondaryWorktree)
	require.NoError(t, validateLaunchWorkspaceAdmission(context.Background(), req, taskRoot))
}

func TestValidateLaunchWorkspaceAdmissionMissingRepositoryNamesRepositoryAndPath(t *testing.T) {
	primary, secondary := initSiblingGitRepos(t)
	missing := filepath.Join(filepath.Dir(secondary), "missing-secondary")
	req := localMultiRepoLaunch(primary, missing)
	req.Repositories[1].RepoName = "missing-repo"

	err := validateLaunchWorkspaceAdmission(context.Background(), req, primary)
	requireMissingLocalRepository(t, err, missing)
}

func TestValidateWorkspaceInfoForExecutionMissingRepositoryNamesRepositoryAndPath(t *testing.T) {
	primary, secondary := initSiblingGitRepos(t)
	missing := filepath.Join(filepath.Dir(secondary), "missing-secondary")
	info := &WorkspaceInfo{
		TaskEnvironmentID:          "env-1",
		ValidatedTaskEnvironmentID: "env-1",
		ValidatedExecutorType:      string(models.ExecutorTypeLocal),
		ExecutorType:               string(models.ExecutorTypeLocal),
		WorkspacePath:              primary,
		WorkspaceRepositories: []WorkspaceRepositorySpec{
			{RepositoryID: "repo-1", RepositoryPath: primary, RepoName: "primary"},
			{RepositoryID: "repo-2", RepositoryPath: missing, RepoName: "missing-repo"},
		},
	}

	err := validateWorkspaceInfoForExecution(context.Background(), info)
	requireMissingLocalRepository(t, err, missing)
}

func requireMissingLocalRepository(t *testing.T, err error, missing string) {
	t.Helper()
	require.Error(t, err)
	message := err.Error()
	require.Contains(t, message, "missing-repo")
	require.Contains(t, message, "repo-2")
	require.Contains(t, message, missing)
	require.Contains(t, strings.ToLower(message), "does not exist")
	require.NotContains(t, strings.ToLower(message), "getfileattributesex")
	require.NotContains(t, message, "stat "+missing)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.ErrorIs(t, err, worktree.ErrReuseWorktreeUnavailable)
	require.NotErrorIs(t, err, models.ErrWorkspaceReusePermanent)
	var cause *os.PathError
	require.ErrorAs(t, err, &cause)
	require.Equal(t, missing, cause.Path)
}
