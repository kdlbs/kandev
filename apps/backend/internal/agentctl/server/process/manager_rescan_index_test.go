package process

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/common/logger"
)

// TestRescanRepositories_ReplacesTrackerBuiltBeforeIndex covers a linked
// worktree discovered while git was still checking it out. The tracker built
// in that gap has no Git index, so polling never starts. A later rescan after
// the index exists must replace that tracker instead of reusing it.
func TestRescanRepositories_ReplacesTrackerBuiltBeforeIndex(t *testing.T) {
	taskRoot := t.TempDir()
	primary := filepath.Join(taskRoot, "primary")
	initGitRepoAt(t, primary)
	linked := filepath.Join(taskRoot, ".claude", "worktrees", "fix-b")
	if err := os.MkdirAll(filepath.Dir(linked), 0o755); err != nil {
		t.Fatalf("mkdir linked parent: %v", err)
	}
	runObserverGit(t, primary, "worktree", "add", "--no-checkout", "-b", "fix-b", linked, "main")

	log, _ := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	m := NewManager(&config.InstanceConfig{
		WorkDir:              primary,
		TaskWorkspaceRoot:    taskRoot,
		WorkspaceSourceRoots: []string{linked},
	}, log)
	t.Cleanup(m.stopWorkspaceTrackers)
	sub := m.SubscribeWorkspaceStream()
	defer m.UnsubscribeWorkspaceStream(sub)

	oldTracker := findRepositoryTracker(m, ".claude/worktrees/fix-b")
	if oldTracker == nil {
		t.Fatalf("no tracker for linked worktree, trackers = %+v", m.repoTrackers)
	}
	if oldTracker.gitIndexPath != "" {
		t.Fatalf("tracker built before index has gitIndexPath %q, want empty", oldTracker.gitIndexPath)
	}

	runObserverGit(t, linked, "reset", "--hard", "HEAD")
	if err := m.RescanRepositories(context.Background(), ""); err != nil {
		t.Fatalf("rescan after index appears: %v", err)
	}

	var matches []*WorkspaceTracker
	for _, tracker := range m.repoTrackers {
		if tracker.RepositoryName() == ".claude/worktrees/fix-b" {
			matches = append(matches, tracker)
		}
	}
	if len(matches) != 1 {
		t.Fatalf("trackers for moved scope = %d, want 1", len(matches))
	}
	newTracker := matches[0]
	if newTracker == oldTracker {
		t.Fatal("rescan reused the index-less tracker")
	}
	if newTracker.gitIndexPath == "" || !newTracker.live() {
		t.Fatalf("replacement tracker index = %q live = %v, want indexed live tracker", newTracker.gitIndexPath, newTracker.live())
	}
	newTracker.workspaceSubMu.RLock()
	_, subscribed := newTracker.workspaceStreamSubscribers[sub]
	newTracker.workspaceSubMu.RUnlock()
	if !subscribed {
		t.Fatal("replacement tracker did not inherit the workspace stream subscriber")
	}
	oldTracker.workspaceSubMu.RLock()
	_, stale := oldTracker.workspaceStreamSubscribers[sub]
	oldTracker.workspaceSubMu.RUnlock()
	if stale {
		t.Fatal("retired index-less tracker retained the workspace stream subscriber")
	}
	select {
	case <-oldTracker.stopCh:
	default:
		t.Fatal("retired index-less tracker was not stopped")
	}
}

func findRepositoryTracker(m *Manager, name string) *WorkspaceTracker {
	for _, tracker := range m.repoTrackers {
		if tracker.RepositoryName() == name {
			return tracker
		}
	}
	return nil
}
