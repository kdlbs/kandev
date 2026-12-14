package worktree

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.13
func TestCreateWorktree_MissingRemoteBaseUsesRefreshedFallback(t *testing.T) {
	repoPath, wantHead := initManagedPRCheckoutBranch(t, 42, "feature/pr-branch")
	mgr, err := NewManager(newTestConfig(t), newMockStore(), newTestLogger())
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	var events []SyncProgressEvent

	wt, err := mgr.Create(context.Background(), CreateRequest{
		TaskID:                   "task-stacked-pr",
		SessionID:                "session-stacked-pr",
		TaskTitle:                "Review stacked PR",
		RepositoryID:             "repo-1",
		RepositoryPath:           repoPath,
		BaseBranch:               "feature/deleted-parent",
		FallbackBaseBranch:       "main",
		BaseBranchFallbackPolicy: models.BaseBranchFallbackPolicyRepositoryDefault,
		CheckoutBranch:           "feature/pr-branch",
		PRNumber:                 42,
		PullBeforeWorktree:       true,
		TaskDirName:              "task-stacked-pr",
		RepoName:                 "repo-1",
		OnSyncProgress:           captureSyncProgress(&events),
	})
	if err != nil {
		t.Fatalf("Create() unexpected error: %v", err)
	}
	if wt.BaseBranch != "main" {
		t.Fatalf("worktree BaseBranch = %q, want main", wt.BaseBranch)
	}
	if !strings.Contains(wt.BaseBranchFallbackWarning, "feature/deleted-parent") ||
		!strings.Contains(wt.BaseBranchFallbackWarning, "main") {
		t.Fatalf("fallback warning = %q, want old and new branches", wt.BaseBranchFallbackWarning)
	}
	if !strings.Contains(wt.BaseBranchFallbackWarning, "no longer exists on origin") {
		t.Fatalf("fallback warning = %q, want missing-origin explanation", wt.BaseBranchFallbackWarning)
	}
	gotHead := strings.TrimSpace(runGit(t, wt.Path, "rev-parse", "HEAD"))
	if gotHead != wantHead {
		t.Fatalf("worktree HEAD = %s, want checkout branch head %s", gotHead, wantHead)
	}
	for _, event := range events {
		if event.Status == SyncProgressFailed {
			t.Fatalf("sync progress contains failed event: %#v", events)
		}
	}
	if len(events) == 0 || events[len(events)-1].Status != SyncProgressCompleted {
		t.Fatalf("final sync progress = %#v, want completed", events)
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.13
func TestCreateWorktree_MissingRemoteBaseWithoutFallbackReportsMissingRef(t *testing.T) {
	repoPath := initGitRepoWithRemote(t)
	mgr, err := NewManager(newTestConfig(t), newMockStore(), newTestLogger())
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	var events []SyncProgressEvent

	_, err = mgr.Create(context.Background(), CreateRequest{
		TaskID:             "task-stacked-pr",
		SessionID:          "session-stacked-pr",
		RepositoryID:       "repo-1",
		RepositoryPath:     repoPath,
		BaseBranch:         "feature/deleted-parent",
		CheckoutBranch:     "feature/pr-branch",
		PRNumber:           42,
		PullBeforeWorktree: true,
		TaskDirName:        "task-stacked-pr",
		RepoName:           "repo-1",
		OnSyncProgress:     captureSyncProgress(&events),
	})
	if err == nil {
		t.Fatal("Create() succeeded without a fallback")
	}
	if !strings.Contains(err.Error(), "missing_remote_ref") {
		t.Fatalf("Create() error = %q, want missing_remote_ref", err)
	}
	if len(events) == 0 || events[len(events)-1].Status != SyncProgressFailed ||
		events[len(events)-1].Error != "missing_remote_ref" {
		t.Fatalf("final sync progress = %#v, want missing_remote_ref failure", events)
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.13
func TestCreateWorktree_MissingRemoteBaseAndFallbackReportsMissingRef(t *testing.T) {
	repoPath := initGitRepoWithRemote(t)
	mgr, err := NewManager(newTestConfig(t), newMockStore(), newTestLogger())
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	_, err = mgr.Create(context.Background(), CreateRequest{
		TaskID:                   "task-stacked-pr",
		SessionID:                "session-stacked-pr",
		RepositoryID:             "repo-1",
		RepositoryPath:           repoPath,
		BaseBranch:               "feature/deleted-parent",
		FallbackBaseBranch:       "feature/deleted-fallback",
		BaseBranchFallbackPolicy: models.BaseBranchFallbackPolicyRepositoryDefault,
		CheckoutBranch:           "feature/pr-branch",
		PRNumber:                 42,
		PullBeforeWorktree:       true,
		TaskDirName:              "task-stacked-pr",
		RepoName:                 "repo-1",
	})
	if err == nil {
		t.Fatal("Create() succeeded with a missing fallback")
	}
	if !strings.Contains(err.Error(), "missing_remote_ref") {
		t.Fatalf("Create() error = %q, want missing_remote_ref", err)
	}
	if errors.Is(err, ErrInvalidBaseBranch) {
		t.Fatalf("Create() error = %v, want required-refresh failure", err)
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.13
func TestCreateWorktree_PRBaseTransientRefreshFailureRemainsFatal(t *testing.T) {
	repoPath := initGitRepoWithRemote(t)
	mgr, err := NewManager(newTestConfig(t), newMockStore(), newTestLogger())
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	scriptDir := writeFakeGitScript(t, `
case "${1:-}" in
  fetch)
    echo "fatal: Authentication failed" >&2
    exit 1
    ;;
  *)
    exit 0
    ;;
esac
`)
	t.Setenv("PATH", scriptDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var events []SyncProgressEvent

	_, err = mgr.Create(context.Background(), CreateRequest{
		TaskID:             "task-stacked-pr",
		SessionID:          "session-stacked-pr",
		RepositoryID:       "repo-1",
		RepositoryPath:     repoPath,
		BaseBranch:         "main",
		FallbackBaseBranch: "develop",
		CheckoutBranch:     "feature/pr-branch",
		PRNumber:           42,
		PullBeforeWorktree: true,
		TaskDirName:        "task-stacked-pr",
		RepoName:           "repo-1",
		OnSyncProgress:     captureSyncProgress(&events),
	})
	if err == nil || !strings.Contains(err.Error(), "non_interactive_auth_failed") {
		t.Fatalf("Create() error = %v, want fatal auth classification", err)
	}
	if len(events) == 0 || events[len(events)-1].Status != SyncProgressFailed {
		t.Fatalf("final sync progress = %#v, want failed", events)
	}
}

// initPRRepoWithRewrittenBase returns a repository whose local stacked-PR base
// branch diverged from origin after the base was force-pushed upstream.
func initPRRepoWithRewrittenBase(t *testing.T, prNumber int, baseBranch string) (repoPath, prHead, localBase, remoteBase string) {
	t.Helper()
	repoPath, prHead = initGitRepoWithPullRef(t, prNumber, "feature/pr-branch")
	runGit(t, repoPath, "checkout", "-b", baseBranch, "main")
	writeRepoFile(t, repoPath, "parent.txt", "parent v1\n")
	runGit(t, repoPath, "add", "parent.txt")
	runGit(t, repoPath, "commit", "-m", "parent v1")
	runGit(t, repoPath, "push", "origin", baseBranch)
	localBase = strings.TrimSpace(runGit(t, repoPath, "rev-parse", baseBranch))
	runGit(t, repoPath, "checkout", "main")

	originURL := strings.TrimSpace(runGit(t, repoPath, "remote", "get-url", "origin"))
	rewriter := t.TempDir()
	runGit(t, rewriter, "clone", originURL, ".")
	runGit(t, rewriter, "config", "user.email", "remote@example.com")
	runGit(t, rewriter, "config", "user.name", "Remote User")
	runGit(t, rewriter, "config", "commit.gpgsign", "false")
	runGit(t, rewriter, "checkout", "-b", baseBranch, "origin/main")
	writeRepoFile(t, rewriter, "parent.txt", "parent v2\n")
	runGit(t, rewriter, "add", "parent.txt")
	runGit(t, rewriter, "commit", "-m", "parent v2 (rewritten)")
	runGit(t, rewriter, "push", "--force", "origin", baseBranch)
	remoteBase = strings.TrimSpace(runGit(t, rewriter, "rev-parse", "HEAD"))
	return repoPath, prHead, localBase, remoteBase
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.35
func TestCreateWorktree_PRBaseDivergedFromOriginUsesRefreshedRemoteBase(t *testing.T) {
	for _, tc := range []struct {
		name           string
		baseCheckedOut bool
	}{
		{name: "base not checked out"},
		{name: "base checked out in main repository", baseCheckedOut: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const baseBranch = "feature/parent"
			repoPath, prHead, localBase, remoteBase := initPRRepoWithRewrittenBase(t, 42, baseBranch)
			if tc.baseCheckedOut {
				runGit(t, repoPath, "checkout", baseBranch)
			}
			mgr, err := NewManager(newTestConfig(t), newMockStore(), newTestLogger())
			if err != nil {
				t.Fatalf("NewManager failed: %v", err)
			}
			var events []SyncProgressEvent

			wt, err := mgr.Create(context.Background(), CreateRequest{
				TaskID:             "task-stacked-pr",
				SessionID:          "session-stacked-pr",
				RepositoryID:       "repo-1",
				RepositoryPath:     repoPath,
				BaseBranch:         baseBranch,
				CheckoutBranch:     "feature/pr-branch",
				PRNumber:           42,
				PullBeforeWorktree: true,
				TaskDirName:        "task-stacked-pr",
				RepoName:           "repo-1",
				OnSyncProgress:     captureSyncProgress(&events),
			})
			if err != nil {
				t.Fatalf("Create() error = %v, want refreshed remote base", err)
			}
			if got := strings.TrimSpace(runGit(t, wt.Path, "rev-parse", "HEAD")); got != prHead {
				t.Fatalf("worktree HEAD = %s, want PR head %s", got, prHead)
			}
			if got := strings.TrimSpace(runGit(t, repoPath, "rev-parse", baseBranch)); got != localBase {
				t.Fatalf("local %s moved to %s, want untouched %s", baseBranch, got, localBase)
			}
			if got := strings.TrimSpace(runGit(t, repoPath, "rev-parse", "origin/"+baseBranch)); got != remoteBase {
				t.Fatalf("origin/%s = %s, want refreshed %s", baseBranch, got, remoteBase)
			}
			var baseSync *SyncProgressEvent
			for i := range events {
				if events[i].StepName == "Sync base branch" && events[i].Status != SyncProgressRunning {
					baseSync = &events[i]
				}
			}
			if baseSync == nil || baseSync.Status != SyncProgressCompleted {
				t.Fatalf("base sync progress = %#v, want completed", events)
			}
			if !strings.Contains(baseSync.Output, "origin/"+baseBranch) {
				t.Fatalf("base sync output = %q, want refreshed remote base selected", baseSync.Output)
			}
			if !strings.Contains(baseSync.Warning, baseBranch) || !strings.Contains(baseSync.Warning, "origin/"+baseBranch) {
				t.Fatalf("base sync warning = %q, want both diverged refs", baseSync.Warning)
			}
		})
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.35
func TestCreateWorktree_MissingPRBaseKeepsDivergedFallbackWarning(t *testing.T) {
	for _, tc := range []struct {
		name              string
		remoteSyncHandled bool
	}{
		{name: "provider refresh", remoteSyncHandled: true},
		{name: "git pull before worktree", remoteSyncHandled: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const fallback = "feature/parent"
			repoPath, _, _, _ := initPRRepoWithRewrittenBase(t, 42, fallback)
			if tc.remoteSyncHandled {
				runGit(t, repoPath, "fetch", "origin", "+refs/heads/*:refs/remotes/origin/*", "+refs/pull/42/head:refs/kandev/pull/42/head")
			}
			mgr, err := NewManager(newTestConfig(t), newMockStore(), newTestLogger())
			if err != nil {
				t.Fatalf("NewManager failed: %v", err)
			}

			wt, err := mgr.Create(context.Background(), CreateRequest{
				TaskID:                   "task-stacked-pr",
				SessionID:                "session-stacked-pr",
				RepositoryID:             "repo-1",
				RepositoryPath:           repoPath,
				BaseBranch:               "feature/deleted-parent",
				FallbackBaseBranch:       fallback,
				BaseBranchFallbackPolicy: models.BaseBranchFallbackPolicyRepositoryDefault,
				CheckoutBranch:           "feature/pr-branch",
				PRNumber:                 42,
				PullBeforeWorktree:       true,
				RemoteSyncHandled:        tc.remoteSyncHandled,
				TaskDirName:              "task-stacked-pr",
				RepoName:                 "repo-1",
			})
			if err != nil {
				t.Fatalf("Create() error = %v, want refreshed fallback base", err)
			}
			for _, want := range []string{"feature/deleted-parent", "no longer exists on origin", "origin/" + fallback, "diverged"} {
				if !strings.Contains(wt.BaseBranchFallbackWarning, want) {
					t.Fatalf("fallback warning = %q, want %q", wt.BaseBranchFallbackWarning, want)
				}
			}
		})
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.35
func TestCreateWorktree_PRBaseDivergedFromOriginRemoteSyncHandled(t *testing.T) {
	const baseBranch = "feature/parent"
	repoPath, prHead, localBase, remoteBase := initPRRepoWithRewrittenBase(t, 42, baseBranch)
	runGit(t, repoPath, "fetch", "origin", "+refs/heads/*:refs/remotes/origin/*", "+refs/pull/42/head:refs/kandev/pull/42/head")
	mgr, err := NewManager(newTestConfig(t), newMockStore(), newTestLogger())
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	wt, err := mgr.Create(context.Background(), CreateRequest{
		TaskID:             "task-stacked-pr-synced",
		SessionID:          "session-stacked-pr-synced",
		RepositoryID:       "repo-1",
		RepositoryPath:     repoPath,
		BaseBranch:         baseBranch,
		CheckoutBranch:     "feature/pr-branch",
		PRNumber:           42,
		PullBeforeWorktree: true,
		RemoteSyncHandled:  true,
		TaskDirName:        "task-stacked-pr-synced",
		RepoName:           "repo-1",
	})
	if err != nil {
		t.Fatalf("Create() error = %v, want refreshed remote base", err)
	}
	if got := strings.TrimSpace(runGit(t, wt.Path, "rev-parse", "HEAD")); got != prHead {
		t.Fatalf("worktree HEAD = %s, want PR head %s", got, prHead)
	}
	if got := strings.TrimSpace(runGit(t, repoPath, "rev-parse", baseBranch)); got != localBase {
		t.Fatalf("local %s moved to %s, want untouched %s", baseBranch, got, localBase)
	}
	if got := strings.TrimSpace(runGit(t, repoPath, "rev-parse", "origin/"+baseBranch)); got != remoteBase {
		t.Fatalf("origin/%s = %s, want refreshed %s", baseBranch, got, remoteBase)
	}
	if !strings.Contains(wt.BaseBranchFallbackWarning, baseBranch) || !strings.Contains(wt.BaseBranchFallbackWarning, "origin/"+baseBranch) {
		t.Fatalf("worktree warning = %q, want both diverged refs", wt.BaseBranchFallbackWarning)
	}
}
