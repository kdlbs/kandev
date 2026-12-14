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
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.13
func TestCreate_SubmoduleDeadlineReleasesRepository(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("checks Linux process states")
	}
	for _, mode := range []string{"full", "sparse"} {
		t.Run(mode, func(t *testing.T) {
			testSubmoduleDeadline(t, mode == "sparse")
		})
	}
}

func testSubmoduleDeadline(t *testing.T, sparse bool) {
	t.Helper()
	repo, _ := initRepoWithSubmodule(t)
	git, err := exec.LookPath("git")
	require.NoError(t, err)
	pidFile := filepath.Join(t.TempDir(), "pids")
	t.Setenv("KANDEV_TEST_SUBMODULE_PIDS", pidFile)
	t.Setenv("KANDEV_TEST_SUBMODULE_GIT", git)
	bin := writeFakeGitScript(t, `
for arg do
  if [ "$arg" = submodule ]; then
    case "$PWD" in
      */slow/repo)
        sleep 30 &
        printf '%s %s\n' "$$" "$!" > "$KANDEV_TEST_SUBMODULE_PIDS"
        wait
        ;;
    esac
    exit 0
  fi
done
exec "$KANDEV_TEST_SUBMODULE_GIT" "$@"
`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	manager, store := newMultiRepoTestManager(t)
	manager.submoduleTimeout = 2 * time.Second
	req := CreateRequest{TaskID: "slow", TaskDirName: "slow", SessionID: "slow",
		RepositoryID: "repo", RepoName: "repo", RepositoryPath: repo, BaseBranch: "main"}
	if sparse {
		req.CheckoutOptions = &models.RepositoryCheckoutOptions{Version: 1, DownloadMode: models.DownloadStandard, SparseDirectories: []string{"libs"}}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type result struct {
		worktree *Worktree
		err      error
	}
	start := func(req CreateRequest) <-chan result {
		results := make(chan result, 1)
		go func() {
			wt, err := manager.Create(ctx, req)
			results <- result{wt, err}
		}()
		return results
	}
	read := func(results <-chan result) *Worktree {
		t.Helper()
		select {
		case got := <-results:
			require.NoError(t, got.err)
			return got.worktree
		case <-time.After(4 * time.Second):
			t.Fatal("worktree creation still holds the repository after the submodule budget")
			return nil
		}
	}
	slow := start(req)
	var pids []string
	require.Eventually(t, func() bool {
		data, err := os.ReadFile(pidFile)
		pids = strings.Fields(string(data))
		return err == nil && len(pids) == 2
	}, 3*time.Second, 10*time.Millisecond)
	peerReq := req
	peerReq.TaskID, peerReq.TaskDirName, peerReq.SessionID = "peer", "peer", ""
	peer := start(peerReq)
	require.Eventually(t, func() bool {
		manager.repoLockMu.Lock()
		defer manager.repoLockMu.Unlock()
		entry := manager.repoLocks[repo]
		return entry != nil && entry.refCount == 2
	}, time.Second, 10*time.Millisecond, "peer never queued behind repository lock")
	created := read(slow)
	require.NotNil(t, read(peer))
	require.NoError(t, ctx.Err())
	for _, pid := range pids {
		require.Eventually(t, func() bool {
			stat, err := os.ReadFile(filepath.Join("/proc", pid, "stat"))
			_, state, _ := strings.Cut(string(stat), ") ")
			return errors.Is(err, os.ErrNotExist) || strings.HasPrefix(state, "Z ")
		}, 2*time.Second, 10*time.Millisecond, "Git process %s still running", pid)
	}
	require.Len(t, store.worktrees, 1)
	reopened, err := NewManager(manager.config, store, newTestLogger())
	require.NoError(t, err)
	reused, err := reopened.Create(ctx, req)
	require.NoError(t, err)
	require.Equal(t, created.ID, reused.ID)
}
