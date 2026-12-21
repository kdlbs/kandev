package workflowsync

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func gitStoreRequest(t *testing.T, repoURL string) *SetConfigRequest {
	t.Helper()
	req := &SetConfigRequest{Provider: ProviderGit, RepoURL: repoURL}
	require.NoError(t, req.Normalize())
	return req
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.1
func TestStore_GitConfigRoundtrip(t *testing.T) {
	store := setupTestStore(t)
	ctx := context.Background()

	cfg, err := store.UpsertConfigForWorkspace(ctx, "ws-1", gitStoreRequest(t, "https://example.com/repo.git"))
	require.NoError(t, err)
	assert.Equal(t, ProviderGit, cfg.Provider)
	assert.Equal(t, "https://example.com/repo.git", cfg.RepoURL)
	// Git coordinates never carry the GitHub/GitLab fields.
	assert.Empty(t, cfg.RepoOwner)
	assert.Empty(t, cfg.RepoName)
	assert.Empty(t, cfg.ProjectPath)
	assert.Empty(t, cfg.GitHubHost)

	// An update replaces the clone URL.
	cfg, err = store.UpsertConfigForWorkspace(ctx, "ws-1", gitStoreRequest(t, "ssh://git@example.org/repo.git"))
	require.NoError(t, err)
	assert.Equal(t, "ssh://git@example.org/repo.git", cfg.RepoURL)
}

// A non-git row keeps an empty repo_url: the column belongs to the git source
// only and the GitHub/GitLab behavior is unchanged (AC-001.6).
func TestStore_NonGitRowKeepsEmptyRepoURL(t *testing.T) {
	store := setupTestStore(t)
	cfg, err := store.UpsertConfigForWorkspace(context.Background(), "ws-1", testRequest())
	require.NoError(t, err)
	assert.Empty(t, cfg.RepoURL)
}
