package process

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types"
)

func TestWorktreeObserverPublishesOnlyInRootLinkedWorktrees(t *testing.T) {
	taskRoot := t.TempDir()
	primary := filepath.Join(taskRoot, "primary")
	initGitRepoAt(t, primary)
	linked := filepath.Join(taskRoot, ".claude", "worktrees", "fix-b")
	addObserverWorktree(t, primary, linked, "fix-b")
	outside := filepath.Join(t.TempDir(), "outside")
	addObserverWorktree(t, primary, outside, "outside")
	detached := filepath.Join(taskRoot, ".claude", "worktrees", "detached")
	if err := os.MkdirAll(filepath.Dir(detached), 0o755); err != nil {
		t.Fatalf("mkdir detached parent: %v", err)
	}
	runObserverGit(t, primary, "worktree", "add", "--detach", detached, "main")

	wt := NewWorkspaceTrackerForRepo(primary, "primary", newTestLogger(t))
	wt.SetWorkspaceRoot(taskRoot)
	sub := wt.SubscribeWorkspaceStream()
	t.Cleanup(func() {
		wt.Stop()
		wt.UnsubscribeWorkspaceStream(sub)
	})

	wt.observeWorktreeInventory(context.Background())
	inventory := nextWorktreeInventory(t, sub)
	if inventory.RepositoryName != "primary" {
		t.Fatalf("repository name = %q", inventory.RepositoryName)
	}
	if len(inventory.Entries) != 1 {
		t.Fatalf("entries = %+v, want only the in-root named worktree", inventory.Entries)
	}
	entry := inventory.Entries[0]
	if !sameTestPath(t, entry.Path, linked) || entry.Branch != "fix-b" || entry.HeadSHA == "" {
		t.Fatalf("unexpected entry: %+v", entry)
	}

	// A second observation with no change must not re-publish.
	wt.observeWorktreeInventory(context.Background())
	select {
	case message := <-sub:
		t.Fatalf("unchanged inventory re-published: %+v", message)
	default:
	}

	// Checking out a branch inside the detached worktree is caught on the
	// periodic full-list tick.
	runObserverGit(t, detached, "checkout", "-b", "detached-fixed")
	wt.worktreeObserver.ticks = worktreeFullListEveryNTicks - 1
	wt.observeWorktreeInventory(context.Background())
	inventory = nextWorktreeInventory(t, sub)
	if len(inventory.Entries) != 2 {
		t.Fatalf("entries after branch checkout = %+v, want two", inventory.Entries)
	}
}

func TestWorktreeObserverResolvesSymlinkedWorkspaceRoot(t *testing.T) {
	taskRoot := t.TempDir()
	primary := filepath.Join(taskRoot, "primary")
	initGitRepoAt(t, primary)
	linked := filepath.Join(taskRoot, ".claude", "worktrees", "fix-b")
	addObserverWorktree(t, primary, linked, "fix-b")
	link := filepath.Join(t.TempDir(), "task-link")
	if err := os.Symlink(taskRoot, link); err != nil {
		t.Skip("symlinks not supported")
	}

	wt := NewWorkspaceTrackerForRepo(primary, "primary", newTestLogger(t))
	wt.SetWorkspaceRoot(link)
	sub := wt.SubscribeWorkspaceStream()
	t.Cleanup(func() {
		wt.Stop()
		wt.UnsubscribeWorkspaceStream(sub)
	})

	wt.observeWorktreeInventory(context.Background())
	inventory := nextWorktreeInventory(t, sub)
	if len(inventory.Entries) != 1 || !sameTestPath(t, inventory.Entries[0].Path, linked) {
		t.Fatalf("entries through symlinked root = %+v, want %q", inventory.Entries, linked)
	}
}

func TestWorktreeObserverIgnoresNonRepositoryTracker(t *testing.T) {
	taskRoot := t.TempDir()
	wt := NewWorkspaceTrackerForRepo(taskRoot, "", newTestLogger(t))
	wt.SetWorkspaceRoot(taskRoot)
	sub := wt.SubscribeWorkspaceStream()
	t.Cleanup(func() {
		wt.Stop()
		wt.UnsubscribeWorkspaceStream(sub)
	})
	wt.observeWorktreeInventory(context.Background())
	select {
	case message := <-sub:
		t.Fatalf("non-repository tracker published inventory: %+v", message)
	default:
	}
}

func sameTestPath(t *testing.T, left, right string) bool {
	t.Helper()
	leftInfo, err := os.Stat(left)
	if err != nil {
		return false
	}
	rightInfo, err := os.Stat(right)
	if err != nil {
		return false
	}
	return os.SameFile(leftInfo, rightInfo)
}

func addObserverWorktree(t *testing.T, primary, path, branch string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir worktree parent: %v", err)
	}
	runObserverGit(t, primary, "worktree", "add", "-b", branch, path, "main")
}

func runObserverGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_NOSYSTEM=1", "HOME="+t.TempDir(),
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func nextWorktreeInventory(t *testing.T, sub types.WorkspaceStreamSubscriber) *types.WorktreeInventory {
	t.Helper()
	for {
		select {
		case message, ok := <-sub:
			if !ok {
				t.Fatal("workspace stream closed")
			}
			if message.Type == types.WorkspaceMessageTypeWorktreeInventory && message.WorktreeInventory != nil {
				return message.WorktreeInventory
			}
		default:
			t.Fatal("expected a worktree inventory message")
		}
	}
}

func TestWorktreeObserverReplaysLatestInventoryToNewSubscriber(t *testing.T) {
	taskRoot := t.TempDir()
	primary := filepath.Join(taskRoot, "primary")
	initGitRepoAt(t, primary)
	linked := filepath.Join(taskRoot, ".claude", "worktrees", "fix-b")
	addObserverWorktree(t, primary, linked, "fix-b")

	wt := NewWorkspaceTrackerForRepo(primary, "primary", newTestLogger(t))
	wt.SetWorkspaceRoot(taskRoot)
	wt.observeWorktreeInventory(context.Background())

	sub := wt.SubscribeWorkspaceStream()
	t.Cleanup(func() {
		wt.Stop()
		wt.UnsubscribeWorkspaceStream(sub)
	})
	inventory := nextWorktreeInventory(t, sub)
	if len(inventory.Entries) != 1 || !sameTestPath(t, inventory.Entries[0].Path, linked) {
		t.Fatalf("replayed inventory = %+v, want entry %q", inventory, linked)
	}
}

func TestWorktreeObserverWaitsForCheckoutIndex(t *testing.T) {
	taskRoot := t.TempDir()
	primary := filepath.Join(taskRoot, "primary")
	initGitRepoAt(t, primary)
	linked := filepath.Join(taskRoot, ".claude", "worktrees", "fix-b")
	if err := os.MkdirAll(filepath.Dir(linked), 0o755); err != nil {
		t.Fatalf("mkdir linked parent: %v", err)
	}
	// git worktree add registers the branch before checkout writes the index.
	runObserverGit(t, primary, "worktree", "add", "--no-checkout", "-b", "fix-b", linked, "main")
	if _, err := os.Stat(filepath.Join(primary, ".git", "worktrees", "fix-b", "index")); !os.IsNotExist(err) {
		t.Fatalf("expected no index before checkout completes, err=%v", err)
	}

	wt := NewWorkspaceTrackerForRepo(primary, "primary", newTestLogger(t))
	wt.SetWorkspaceRoot(taskRoot)
	sub := wt.SubscribeWorkspaceStream()
	t.Cleanup(func() {
		wt.Stop()
		wt.UnsubscribeWorkspaceStream(sub)
	})

	wt.observeWorktreeInventory(context.Background())
	select {
	case message := <-sub:
		if message.WorktreeInventory != nil && len(message.WorktreeInventory.Entries) != 0 {
			t.Fatalf("worktree without an index was published: %+v", message.WorktreeInventory.Entries)
		}
	default:
	}

	runObserverGit(t, linked, "reset", "--hard", "HEAD")
	wt.observeWorktreeInventory(context.Background())
	inventory := nextWorktreeInventory(t, sub)
	if len(inventory.Entries) != 1 || !sameTestPath(t, inventory.Entries[0].Path, linked) {
		t.Fatalf("inventory after checkout = %+v, want %q", inventory.Entries, linked)
	}
	if inventory.Entries[0].Branch != "fix-b" {
		t.Fatalf("branch after checkout = %q, want fix-b", inventory.Entries[0].Branch)
	}
}
