package workflowsync

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/gitsync"
	"github.com/kandev/kandev/internal/reposync"
)

// TestSyncWorkspace_GitProvider_LivePrivateRepository syncs a real private
// repository over HTTPS using a credential supplied through the git credential
// seam, proving the generic git source authenticates and pulls a genuine
// remote. It is opt-in: it runs only when the KANDEV_GIT_SYNC_LIVE_* variables
// are set and is skipped otherwise, so it never runs in CI.
func TestSyncWorkspace_GitProvider_LivePrivateRepository(t *testing.T) {
	repoURL := os.Getenv("KANDEV_GIT_SYNC_LIVE_REPO")
	token := os.Getenv("KANDEV_GIT_SYNC_LIVE_TOKEN")
	if repoURL == "" || token == "" {
		t.Skip("live private-repo sync test disabled; set KANDEV_GIT_SYNC_LIVE_REPO and KANDEV_GIT_SYNC_LIVE_TOKEN")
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
	_, err = svc.SetConfigForWorkspace(ctx, "ws-live", &SetConfigRequest{
		Provider: ProviderGit,
		RepoURL:  repoURL,
	})
	require.NoError(t, err)

	result, err := svc.SyncWorkspace(ctx, "ws-live")
	require.NoError(t, err)
	assert.NotNil(t, result)
	require.Equal(t, 1, applier.callCount())

	applied := applier.calls[0]
	require.Len(t, applied, 1)
	assert.Equal(t, DefaultPath+"/dev.yaml", applied[0].Path)
	require.NotNil(t, applied[0].Export, "workflow export must parse from the live repo")
	require.Len(t, applied[0].Export.Workflows, 1)
	assert.Equal(t, "Dev Flow", applied[0].Export.Workflows[0].Name)

	cfg, err := svc.GetConfigForWorkspace(ctx, "ws-live")
	require.NoError(t, err)
	assert.True(t, cfg.LastOk)
}
