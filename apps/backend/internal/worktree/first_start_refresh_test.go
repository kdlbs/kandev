package worktree

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestRefreshWorktreeForFirstStartFastForwardsUnusedWorktree(t *testing.T) {
	fixture := newFirstStartRefreshFixture(t)
	wantHead := pushFirstStartRemoteCommit(t, fixture)

	var events []SyncProgressEvent
	fixture.request.OnSyncProgress = captureSyncProgress(&events)
	result, err := fixture.manager.RefreshWorktreeForFirstStart(context.Background(), fixture.request)
	if err != nil {
		t.Fatalf("RefreshWorktreeForFirstStart() error = %v", err)
	}
	if !result.Eligible || result.CommitsAhead != 1 || result.Warning != "" {
		t.Fatalf("result = %+v, want eligible one-commit refresh without warning", result)
	}
	if got := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD")); got != wantHead {
		t.Fatalf("HEAD = %s, want refreshed remote head %s", got, wantHead)
	}
	if _, err := os.Stat(filepath.Join(fixture.worktreePath, "remote-update.txt")); err != nil {
		t.Fatalf("refreshed file is missing: %v", err)
	}
	if len(events) < 2 || events[0].Status != SyncProgressRunning || events[len(events)-1].Status != SyncProgressCompleted {
		t.Fatalf("sync progress = %+v, want running then completed", events)
	}
}

func TestRefreshWorktreeForFirstStartLeavesIneligibleCheckoutUntouched(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*testing.T, firstStartRefreshFixture)
	}{
		{
			name: "tracked file change",
			setup: func(t *testing.T, fixture firstStartRefreshFixture) {
				writeRepoFile(t, fixture.worktreePath, "README.md", "user edit\n")
			},
		},
		{
			name: "untracked file",
			setup: func(t *testing.T, fixture firstStartRefreshFixture) {
				writeRepoFile(t, fixture.worktreePath, "local.txt", "user file\n")
			},
		},
		{
			name: "local commit",
			setup: func(t *testing.T, fixture firstStartRefreshFixture) {
				writeRepoFile(t, fixture.worktreePath, "local-commit.txt", "local commit\n")
				runGit(t, fixture.worktreePath, "add", "local-commit.txt")
				runGit(t, fixture.worktreePath, "commit", "-m", "local worktree commit")
				pushFirstStartRemoteCommit(t, fixture)
			},
		},
		{
			name: "rewritten base",
			setup: func(t *testing.T, fixture firstStartRefreshFixture) {
				remoteClone := filepath.Join(fixture.root, "rewritten-base")
				runGit(t, fixture.root, "clone", fixture.originPath, remoteClone)
				runGit(t, remoteClone, "config", "user.email", "remote@example.com")
				runGit(t, remoteClone, "config", "user.name", "Remote User")
				runGit(t, remoteClone, "config", "commit.gpgsign", "false")
				runGit(t, remoteClone, "checkout", "--orphan", "rewritten-main")
				runGit(t, remoteClone, "rm", "-rf", ".")
				writeRepoFile(t, remoteClone, "README.md", "rewritten base\n")
				runGit(t, remoteClone, "add", "README.md")
				runGit(t, remoteClone, "commit", "-m", "rewrite base history")
				runGit(t, remoteClone, "push", "--force", "origin", "rewritten-main:main")
				runGit(t, fixture.repositoryPath, "fetch", "origin", "main")
				runGit(t, fixture.repositoryPath, "reset", "--hard", "origin/main")
			},
		},
		{
			name: "git operation in progress",
			setup: func(t *testing.T, fixture firstStartRefreshFixture) {
				marker := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "--path-format=absolute", "--git-path", "MERGE_HEAD"))
				if err := os.WriteFile(marker, []byte("unfinished\n"), 0600); err != nil {
					t.Fatalf("write merge marker: %v", err)
				}
				pushFirstStartRemoteCommit(t, fixture)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newFirstStartRefreshFixture(t)
			test.setup(t, fixture)
			before := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD"))
			readmePath := filepath.Join(fixture.worktreePath, "README.md")
			readmeBefore, err := os.ReadFile(readmePath)
			if err != nil {
				t.Fatalf("read README before refresh: %v", err)
			}
			result, err := fixture.manager.RefreshWorktreeForFirstStart(context.Background(), fixture.request)
			if err != nil {
				t.Fatalf("RefreshWorktreeForFirstStart() error = %v", err)
			}
			if result.Eligible || result.Warning != "" {
				t.Fatalf("result = %+v, want an ineligible checkout without a warning", result)
			}
			if got := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD")); got != before {
				t.Fatalf("HEAD changed from %s to %s for ineligible checkout", before, got)
			}
			readmeAfter, err := os.ReadFile(readmePath)
			if err != nil || string(readmeAfter) != string(readmeBefore) {
				t.Fatalf("README changed from %q to %q for ineligible checkout; read error: %v", readmeBefore, readmeAfter, err)
			}
		})
	}
}

func TestRefreshWorktreeForFirstStartReportsFetchFailureAndKeepsAgentEligible(t *testing.T) {
	fixture := newFirstStartRefreshFixture(t)
	initialHead := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD"))
	runGit(t, fixture.repositoryPath, "remote", "set-url", "origin", "https://user:secret@127.0.0.1:1/missing.git")

	result, err := fixture.manager.RefreshWorktreeForFirstStart(context.Background(), fixture.request)
	if err != nil {
		t.Fatalf("RefreshWorktreeForFirstStart() error = %v", err)
	}
	if !result.Eligible || result.Warning == "" {
		t.Fatalf("result = %+v, want eligible worktree with a refresh warning", result)
	}
	if strings.Contains(result.Warning+result.WarningDetail, "secret") {
		t.Fatalf("credential leaked into warning: %+v", result)
	}
	if got := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD")); got != initialHead {
		t.Fatalf("HEAD = %s, want unchanged %s", got, initialHead)
	}
}

func TestRefreshWorktreeForFirstStartPreservesIgnoredFileAndReportsWarning(t *testing.T) {
	fixture := newFirstStartRefreshFixture(t)
	ignoredPath := filepath.Join(fixture.worktreePath, "local-state.json")
	if err := os.WriteFile(ignoredPath, []byte("user state\n"), 0600); err != nil {
		t.Fatalf("write ignored local file: %v", err)
	}
	ignorePath := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude"))
	if err := os.WriteFile(ignorePath, []byte("local-state.json\n"), 0600); err != nil {
		t.Fatalf("ignore local file: %v", err)
	}
	initialHead := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD"))
	pushFirstStartRemoteFile(t, fixture, "local-state.json")

	result, err := fixture.manager.RefreshWorktreeForFirstStart(context.Background(), fixture.request)
	if err != nil {
		t.Fatalf("RefreshWorktreeForFirstStart() error = %v", err)
	}
	if !result.Eligible || result.Warning == "" {
		t.Fatalf("result = %+v, want eligible worktree with a merge warning", result)
	}
	if got := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD")); got != initialHead {
		t.Fatalf("HEAD = %s, want unchanged %s", got, initialHead)
	}
	if got, err := os.ReadFile(ignoredPath); err != nil || string(got) != "user state\n" {
		t.Fatalf("ignored local file = %q, err=%v; want preserved contents", got, err)
	}
}

func TestRefreshWorktreeForFirstStartCancellationStopsBeforeMerge(t *testing.T) {
	fixture := newFirstStartRefreshFixture(t)
	wantHead := pushFirstStartRemoteCommit(t, fixture)
	initialHead := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD"))
	ctx, cancel := context.WithCancel(context.Background())
	fixture.request.CanRefresh = func(context.Context) bool {
		cancel()
		return true
	}

	_, err := fixture.manager.RefreshWorktreeForFirstStart(ctx, fixture.request)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RefreshWorktreeForFirstStart() error = %v, want context.Canceled", err)
	}
	if got := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD")); got != initialHead {
		t.Fatalf("HEAD = %s, want unchanged %s (remote head %s)", got, initialHead, wantHead)
	}
}

func TestRefreshWorktreeForFirstStartRechecksEligibilityUnderRepositoryLock(t *testing.T) {
	fixture := newFirstStartRefreshFixture(t)
	wantHead := pushFirstStartRemoteCommit(t, fixture)
	initialHead := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD"))
	var events []SyncProgressEvent
	fixture.request.CanRefresh = func(context.Context) bool { return false }
	fixture.request.OnSyncProgress = captureSyncProgress(&events)

	result, err := fixture.manager.RefreshWorktreeForFirstStart(context.Background(), fixture.request)
	if err != nil {
		t.Fatalf("RefreshWorktreeForFirstStart() error = %v", err)
	}
	if result.Eligible || result.Warning != "" || len(events) != 0 {
		t.Fatalf("result = %+v, events=%+v, want locked eligibility refusal before fetch", result, events)
	}
	if got := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD")); got != initialHead {
		t.Fatalf("HEAD = %s, want unchanged %s (remote head %s)", got, initialHead, wantHead)
	}
}

type firstStartRefreshFixture struct {
	manager        *Manager
	request        FirstStartRefreshRequest
	repositoryPath string
	worktreePath   string
	originPath     string
	root           string
}

func newFirstStartRefreshFixture(t *testing.T) firstStartRefreshFixture {
	t.Helper()
	root := t.TempDir()
	originPath := filepath.Join(root, "origin.git")
	repositoryPath := filepath.Join(root, "repository")
	worktreePath := filepath.Join(root, "task", "repository")
	runGit(t, root, "init", "--bare", "-b", "main", originPath)
	runGit(t, root, "init", "-b", "main", repositoryPath)
	runGit(t, repositoryPath, "config", "user.email", "test@example.com")
	runGit(t, repositoryPath, "config", "user.name", "Test User")
	runGit(t, repositoryPath, "config", "commit.gpgsign", "false")
	writeRepoFile(t, repositoryPath, "README.md", "initial\n")
	runGit(t, repositoryPath, "add", "README.md")
	runGit(t, repositoryPath, "commit", "-m", "initial")
	runGit(t, repositoryPath, "remote", "add", "origin", originPath)
	runGit(t, repositoryPath, "push", "origin", "main")
	if err := os.MkdirAll(filepath.Dir(worktreePath), 0700); err != nil {
		t.Fatalf("create worktree parent: %v", err)
	}
	runGit(t, repositoryPath, "worktree", "add", "-b", "kandev/task", worktreePath, "main")

	store := newMockStore()
	wt := &Worktree{
		ID: "worktree-first-start", TaskID: "task-first-start", TaskDirName: "task-first-start",
		TaskEnvironmentID: "environment-first-start", RepositoryID: "repository-first-start",
		RepositoryPath: repositoryPath, Path: worktreePath, Branch: "kandev/task", BaseBranch: "main",
		BranchOwner: BranchOwnerManaged, Status: StatusActive,
	}
	if err := store.CreateWorktree(context.Background(), wt); err != nil {
		t.Fatalf("persist worktree record: %v", err)
	}
	manager, err := NewManager(newTestConfig(t), store, newTestLogger())
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	return firstStartRefreshFixture{
		manager:        manager,
		repositoryPath: repositoryPath,
		worktreePath:   worktreePath,
		originPath:     originPath,
		root:           root,
		request: FirstStartRefreshRequest{
			TaskID: "task-first-start", TaskEnvironmentID: "environment-first-start",
			RepositoryID: "repository-first-start", RepositoryPath: repositoryPath,
			WorktreeID: wt.ID, WorktreeOrigin: models.WorktreeOriginKandev,
			BaseBranch: "main", PullBeforeWorktree: true,
			CanRefresh: func(context.Context) bool { return true },
		},
	}
}

func pushFirstStartRemoteCommit(t *testing.T, fixture firstStartRefreshFixture) string {
	return pushFirstStartRemoteFile(t, fixture, "remote-update.txt")
}

func pushFirstStartRemoteFile(t *testing.T, fixture firstStartRefreshFixture, file string) string {
	t.Helper()
	remoteClone := filepath.Join(fixture.root, "remote-clone")
	runGit(t, fixture.root, "clone", fixture.originPath, remoteClone)
	runGit(t, remoteClone, "config", "user.email", "remote@example.com")
	runGit(t, remoteClone, "config", "user.name", "Remote User")
	runGit(t, remoteClone, "config", "commit.gpgsign", "false")
	writeRepoFile(t, remoteClone, file, "new base\n")
	runGit(t, remoteClone, "add", file)
	runGit(t, remoteClone, "commit", "-m", "remote update")
	head := strings.TrimSpace(runGit(t, remoteClone, "rev-parse", "HEAD"))
	runGit(t, remoteClone, "push", "origin", "main")
	return head
}
