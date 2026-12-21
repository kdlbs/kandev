package promptsync

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/reposync"
)

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.1
func TestStore_GitRoundtrip(t *testing.T) {
	database := openTestDB(t)
	store := newTestStore(t, database)
	ctx := context.Background()

	req := &SetConfigRequest{WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: "https://example.com/acme/prompts.git"}
	require.NoError(t, req.Normalize())
	cfg, err := store.Upsert(ctx, req)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/acme/prompts.git", cfg.RepoURL)

	got, err := store.Get(ctx)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "https://example.com/acme/prompts.git", got.RepoURL)
	assert.Equal(t, reposync.ProviderGit, got.Provider)
	assert.Equal(t, "ws-1", got.WorkspaceID)

	// A provider switch clears the stored clone URL.
	gh := &SetConfigRequest{WorkspaceID: "ws-1", RepoOwner: "acme", RepoName: "prompts"}
	require.NoError(t, gh.Normalize())
	cfg, err = store.Upsert(ctx, gh)
	require.NoError(t, err)
	assert.Empty(t, cfg.RepoURL)
}

// A database created before this feature has neither the repo_url column and
// its rows carry the implicit non-git meaning; the migration must add the
// column and leave the row readable.
func TestStore_MigratesLegacyRow(t *testing.T) {
	database := openTestDB(t)
	ctx := context.Background()
	_, err := database.Exec(`
		CREATE TABLE prompt_sync_config (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			provider TEXT NOT NULL,
			github_host TEXT NOT NULL DEFAULT '',
			repo_owner TEXT NOT NULL DEFAULT '',
			repo_name TEXT NOT NULL DEFAULT '',
			project_path TEXT NOT NULL DEFAULT '',
			branch TEXT NOT NULL,
			path TEXT NOT NULL,
			interval_seconds INTEGER NOT NULL,
			poll_enabled INTEGER NOT NULL DEFAULT 1,
			last_synced_at TIMESTAMP,
			last_ok INTEGER NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			last_warnings TEXT NOT NULL DEFAULT '[]',
			last_hash TEXT NOT NULL DEFAULT '',
			failure_class TEXT NOT NULL DEFAULT '',
			consecutive_failures INTEGER NOT NULL DEFAULT 0,
			next_attempt_at TIMESTAMP,
			last_error_class TEXT NOT NULL DEFAULT '',
			poll_suspended INTEGER NOT NULL DEFAULT 0,
			poll_suspension_reason TEXT NOT NULL DEFAULT '',
			credential_fingerprint TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		)
	`)
	require.NoError(t, err)
	_, err = database.Exec(`
		INSERT INTO prompt_sync_config (id, workspace_id, provider, branch, path, interval_seconds, created_at, updated_at)
		VALUES ('default', 'ws-1', 'gitlab', 'main', '.kandev/prompts', 300, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')
	`)
	require.NoError(t, err)

	store, err := NewStore(database, database)
	require.NoError(t, err)
	cfg, err := store.Get(ctx)
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.Empty(t, cfg.RepoURL)
	assert.Equal(t, reposync.ProviderGitLab, cfg.Provider)

	// The migrated row accepts a git configuration.
	req := &SetConfigRequest{WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: "https://example.com/repo.git"}
	require.NoError(t, req.Normalize())
	_, err = store.Upsert(ctx, req)
	require.NoError(t, err)
	cfg, err = store.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/repo.git", cfg.RepoURL)
}
