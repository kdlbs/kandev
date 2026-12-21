package workflowsync

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/gitsync"
	"github.com/kandev/kandev/internal/reposync"
)

// liveGit runs one git command for the live fixture with ambient credentials,
// which is how a developer's own machine authenticates to their GitHub.
func liveGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
}

// liveProbeYAML renders a minimal valid workflow export with a unique name.
func liveProbeYAML(name string) string {
	return fmt.Sprintf(`version: 1
type: kandev_workflow
workflows:
  - name: %s
    steps:
      - name: Todo
        position: 0
        is_start_step: true
`, name)
}

// TestSyncWorkspace_GitProvider_LiveResyncPicksUpNewCommit proves the git
// source refreshes rather than serving a stale cache: it syncs a baseline,
// pushes a brand-new workflow to the live repository, syncs again through the
// same client, and asserts the new workflow is fetched. Opt-in like the other
// live tests; it cleans the probe up so the fixture repo stays clean.
func TestSyncWorkspace_GitProvider_LiveResyncPicksUpNewCommit(t *testing.T) {
	repoURL := os.Getenv("KANDEV_GIT_SYNC_LIVE_REPO")
	token := os.Getenv("KANDEV_GIT_SYNC_LIVE_TOKEN")
	if repoURL == "" || token == "" {
		t.Skip("live resync test disabled; set KANDEV_GIT_SYNC_LIVE_REPO and KANDEV_GIT_SYNC_LIVE_TOKEN")
	}
	username := os.Getenv("KANDEV_GIT_SYNC_LIVE_USER")
	if username == "" {
		username = "git"
	}

	cacheDir := filepath.Join(t.TempDir(), "git-sync-cache")
	require.NoError(t, os.MkdirAll(cacheDir, 0o755))
	gitClient := gitsync.NewClient(cacheDir)
	gitClient.SetCredentialLookup(func(context.Context, reposync.Source) (gitsync.Credential, bool) {
		return gitsync.Credential{Username: username, Token: token}, true
	})

	store := setupTestStore(t)
	applier := &fakeApplier{}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	require.NoError(t, err)
	svc := NewService(store, nil, nil, gitClient, applier, log)

	ctx := context.Background()
	_, err = svc.SetConfigForWorkspace(ctx, "ws-resync", &SetConfigRequest{
		Provider: ProviderGit,
		RepoURL:  repoURL,
	})
	require.NoError(t, err)

	// Baseline sync records the repository's current workflow count.
	_, err = svc.SyncWorkspace(ctx, "ws-resync")
	require.NoError(t, err)
	require.Equal(t, 1, applier.callCount())
	baseline := len(applier.calls[0])

	// Push a brand-new workflow through the live repository.
	probeName := fmt.Sprintf("resync_probe_%d.yaml", time.Now().UnixNano())
	probePath := DefaultPath + "/" + probeName
	work := filepath.Join(t.TempDir(), "work")
	liveGit(t, "", "clone", repoURL, work)
	liveGit(t, work, "config", "user.name", "JnManso")
	liveGit(t, work, "config", "user.email", "jnmanso@users.noreply.github.com")
	require.NoError(t, os.MkdirAll(filepath.Join(work, DefaultPath), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(work, probePath), []byte(liveProbeYAML("Resync Probe")), 0o644))
	liveGit(t, work, "add", "-A")
	liveGit(t, work, "commit", "-m", "add resync probe")
	liveGit(t, work, "push", "-q", "origin", "HEAD")

	// Remove the probe again so the fixture repo is left clean; best effort.
	t.Cleanup(func() {
		_ = os.Remove(filepath.Join(work, probePath))
		_ = exec.Command("git", "-C", work, "add", "-A").Run()
		_ = exec.Command("git", "-C", work, "commit", "-m", "remove resync probe").Run()
		_ = exec.Command("git", "-C", work, "push", "-q", "origin", "HEAD").Run()
	})

	// Re-sync through the same client must fetch the new commit, not a stale cache.
	_, err = svc.SyncWorkspace(ctx, "ws-resync")
	require.NoError(t, err)
	require.Equal(t, 2, applier.callCount())

	applied := applier.calls[1]
	require.Len(t, applied, baseline+1)
	var found bool
	for _, f := range applied {
		if f.Path == probePath {
			found = true
			require.NotNil(t, f.Export, "newly pushed workflow must parse")
		}
	}
	assert.True(t, found, "re-sync must fetch the newly pushed workflow %s", probePath)
}
