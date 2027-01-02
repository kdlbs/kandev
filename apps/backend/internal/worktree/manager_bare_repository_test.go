package worktree

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.36, AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.37
func TestBareRepositoryRefreshUsesFetchedBase(t *testing.T) {
	tests := []struct {
		name     string
		prNumber int
	}{
		{name: "ordinary task"},
		{name: "pull request task", prNumber: 42},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoPath, wantHead := initGitRepoWithRemoteAhead(t)
			localHead := strings.TrimSpace(runGit(t, repoPath, "rev-parse", "main"))
			runGit(t, repoPath, "config", "core.bare", "true")

			log, logs := newObservedWorktreeLogger(t)
			cfg := newTestConfig(t)
			mgr, err := NewManager(cfg, newMockStore(), log)
			if err != nil {
				t.Fatalf("NewManager() error = %v", err)
			}

			taskID := "task-bare"
			var events []SyncProgressEvent
			wt, err := mgr.Create(context.Background(), CreateRequest{
				TaskID:             taskID,
				SessionID:          "session-bare",
				RepositoryID:       "repo-bare",
				RepositoryPath:     repoPath,
				BaseBranch:         "main",
				PRNumber:           tt.prNumber,
				PullBeforeWorktree: true,
				TaskDirName:        taskID,
				RepoName:           "repo",
				OnSyncProgress:     captureSyncProgress(&events),
			})
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}
			if wt == nil {
				t.Fatal("Create() returned a nil worktree")
			}
			if got := strings.TrimSpace(runGit(t, wt.Path, "rev-parse", "HEAD")); got != wantHead {
				t.Fatalf("worktree HEAD = %q, want fetched base %q", got, wantHead)
			}
			if len(events) != 2 || events[1].Status != SyncProgressCompleted || events[1].Warning != "" {
				t.Fatalf("sync progress = %#v, want completed without a warning", events)
			}
			if got := strings.TrimSpace(runGit(t, repoPath, "config", "--bool", "core.bare")); got != "true" {
				t.Fatalf("core.bare = %q, want true", got)
			}
			if got := strings.TrimSpace(runGit(t, repoPath, "rev-parse", "main")); got != localHead {
				t.Fatalf("local main = %q, want unchanged base %q", got, localHead)
			}

			entries := logs.FilterMessage("base pull skipped for bare source repository").All()
			if len(entries) != 1 {
				t.Fatalf("observed %d bare-repository skip logs, want one", len(entries))
			}
			fields := entries[0].ContextMap()
			if fields["repository_path"] != repoPath || fields["branch"] != "main" || fields["reason"] != "source_repository_is_bare" {
				t.Fatalf("skip log fields = %v, want repository path, branch main, and fixed bare reason", fields)
			}
		})
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.5, AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.35, AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.36
func TestBareRepositoryRefreshKeepsDivergencePolicy(t *testing.T) {
	tests := []struct {
		name     string
		prNumber int
		wantSide string
	}{
		{name: "ordinary task keeps local base", wantSide: "local"},
		{name: "pull request uses fetched base", prNumber: 42, wantSide: "remote"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoPath, localHead, remoteHead := initGitRepoWithDivergedOrigin(t)
			runGit(t, repoPath, "config", "core.bare", "true")
			mgr := newRecreateTestManager(t)

			taskID := "task-diverged-bare"
			var events []SyncProgressEvent
			wt, err := mgr.Create(context.Background(), CreateRequest{
				TaskID:             taskID,
				SessionID:          "session-diverged-bare",
				RepositoryID:       "repo-diverged-bare",
				RepositoryPath:     repoPath,
				BaseBranch:         "main",
				PRNumber:           tt.prNumber,
				PullBeforeWorktree: true,
				TaskDirName:        taskID,
				RepoName:           "repo",
				OnSyncProgress:     captureSyncProgress(&events),
			})
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}

			wantHead := localHead
			if tt.wantSide == "remote" {
				wantHead = remoteHead
			}
			if got := strings.TrimSpace(runGit(t, wt.Path, "rev-parse", "HEAD")); got != wantHead {
				t.Fatalf("worktree HEAD = %q, want %s base %q", got, tt.wantSide, wantHead)
			}
			if len(events) != 2 || events[1].Status != SyncProgressCompleted || events[1].Warning == "" {
				t.Fatalf("sync progress = %#v, want completed with divergence warning", events)
			}
			if got := strings.TrimSpace(runGit(t, repoPath, "rev-parse", "main")); got != localHead {
				t.Fatalf("local main = %q, want unchanged base %q", got, localHead)
			}
			if got := strings.TrimSpace(runGit(t, repoPath, "rev-parse", "origin/main")); got != remoteHead {
				t.Fatalf("origin/main = %q, want unchanged base %q", got, remoteHead)
			}
		})
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.36
func TestBareRepositoryFirstStartRefreshUsesFetchedBase(t *testing.T) {
	fixture := newFirstStartRefreshFixture(t)
	localHead := strings.TrimSpace(runGit(t, fixture.repositoryPath, "rev-parse", "main"))
	wantHead := pushFirstStartRemoteCommit(t, fixture)
	runGit(t, fixture.repositoryPath, "config", "core.bare", "true")

	result, err := fixture.manager.RefreshWorktreeForFirstStart(context.Background(), fixture.request)
	if err != nil {
		t.Fatalf("RefreshWorktreeForFirstStart() error = %v", err)
	}
	if !result.Eligible || result.Warning != "" {
		t.Fatalf("result = %+v, want eligible refresh without a warning", result)
	}
	if got := strings.TrimSpace(runGit(t, fixture.worktreePath, "rev-parse", "HEAD")); got != wantHead {
		t.Fatalf("worktree HEAD = %q, want fetched base %q", got, wantHead)
	}
	if got := strings.TrimSpace(runGit(t, fixture.repositoryPath, "rev-parse", "main")); got != localHead {
		t.Fatalf("source main = %q, want unchanged base %q", got, localHead)
	}
	if got := strings.TrimSpace(runGit(t, fixture.repositoryPath, "config", "--bool", "core.bare")); got != "true" {
		t.Fatalf("core.bare = %q, want true", got)
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.10, AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.36
func TestBareRepositoryProbeFailureKeepsPullPolicy(t *testing.T) {
	repoPath, wantHead := initGitRepoWithRemoteAhead(t)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath(git) error = %v", err)
	}
	scriptDir := writeFakeGitScript(t, `
case "${1:-}" in
  rev-parse)
    if [ "${2:-}" = "--is-bare-repository" ]; then
      echo "probe failure" >&2
      exit 2
    fi
    ;;
esac
exec "${KD_REAL_GIT:?}" "$@"
`)
	t.Setenv("KD_REAL_GIT", realGit)
	t.Setenv("PATH", scriptDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	mgr := newRecreateTestManager(t)
	resolved, err := mgr.pullBaseBranch(context.Background(), repoPath, "main", nil)
	if err != nil {
		t.Fatalf("pullBaseBranch() error = %v", err)
	}
	if resolved != "main" {
		t.Fatalf("resolved base = %q, want main", resolved)
	}
	if got := strings.TrimSpace(runGit(t, repoPath, "rev-parse", "main")); got != wantHead {
		t.Fatalf("local main = %q, want pull result %q", got, wantHead)
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.10
func TestBareRepositoryRefreshCancellationDoesNotCreateWorktree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX Git wrapper fixture is unavailable on Windows")
	}
	repoPath, _ := initGitRepoWithRemoteAhead(t)
	runGit(t, repoPath, "config", "core.bare", "true")
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath(git) error = %v", err)
	}
	probeStarted := filepath.Join(t.TempDir(), "probe-started")
	scriptDir := writeFakeGitScript(t, `
if [ "${1:-}" = "rev-parse" ] && [ "${2:-}" = "--is-bare-repository" ]; then
  : > "${KD_PROBE_STARTED:?}"
  exec sleep 30
fi
exec "${KD_REAL_GIT:?}" "$@"
`)
	originalPath := os.Getenv("PATH")
	t.Setenv("KD_REAL_GIT", realGit)
	t.Setenv("KD_PROBE_STARTED", probeStarted)
	t.Setenv("PATH", scriptDir+string(os.PathListSeparator)+originalPath)

	mgr := newRecreateTestManager(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var events []SyncProgressEvent
	createErr := make(chan error, 1)
	go func() {
		_, err := mgr.Create(ctx, CreateRequest{
			TaskID:             "task-canceled-bare",
			SessionID:          "session-canceled-bare",
			RepositoryID:       "repo-canceled-bare",
			RepositoryPath:     repoPath,
			BaseBranch:         "main",
			PullBeforeWorktree: true,
			TaskDirName:        "task-canceled-bare",
			RepoName:           "repo",
			OnSyncProgress:     captureSyncProgress(&events),
		})
		createErr <- err
	}()
	waitForFile(t, probeStarted)
	cancel()

	if err := <-createErr; !errors.Is(err, context.Canceled) {
		t.Fatalf("Create() error = %v, want context.Canceled", err)
	}
	if len(events) != 2 || events[1].Status != SyncProgressFailed || events[1].Error != "canceled" {
		t.Fatalf("sync progress = %#v, want the running step to finish as canceled", events)
	}
	t.Setenv("PATH", originalPath)
	if got := strings.Count(runGit(t, repoPath, "worktree", "list", "--porcelain"), "\nworktree "); got != 0 {
		t.Fatalf("listed %d added worktrees after cancellation, want none", got)
	}
}
