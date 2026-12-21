package promptsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/authcircuit"
	"github.com/kandev/kandev/internal/common/logger"
	promptservice "github.com/kandev/kandev/internal/prompts/service"
	promptstore "github.com/kandev/kandev/internal/prompts/store"
	"github.com/kandev/kandev/internal/reposync"
)

// fakeGitSources is a minimal reposync.GitSourceProvider double: it models the
// shape Prompt Sync consumes, not the gitsync clone mechanics.
type fakeGitSources struct {
	entries  []reposync.Entry
	content  map[string][]byte
	listErr  error
	tooLarge map[string]bool
	lastSrc  reposync.Source
	calls    int
}

func (f *fakeGitSources) ListGitSource(_ context.Context, src reposync.Source) ([]reposync.Entry, error) {
	f.lastSrc = src
	f.calls++
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.entries, nil
}

func (f *fakeGitSources) GetGitSourceFile(_ context.Context, _ reposync.Source, path string) ([]byte, error) {
	if f.tooLarge[path] {
		return nil, fmt.Errorf("file exceeds the read limit: %w", reposync.ErrGitSourceFileTooLarge)
	}
	return f.content[path], nil
}

// fakeCredentialStore is the secrets surface Prompt Sync consumes for the
// git credential: Set upserts, Delete removes, Exists reports presence.
type fakeCredentialStore struct {
	values    map[string]string
	setErr    error
	deleteErr error
}

func newFakeCredentialStore() *fakeCredentialStore {
	return &fakeCredentialStore{values: map[string]string{}}
}

func (f *fakeCredentialStore) Set(_ context.Context, id, _, value string) error {
	if f.setErr != nil {
		return f.setErr
	}
	f.values[id] = value
	return nil
}

func (f *fakeCredentialStore) Delete(_ context.Context, id string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	delete(f.values, id)
	return nil
}

func (f *fakeCredentialStore) Exists(_ context.Context, id string) (bool, error) {
	_, ok := f.values[id]
	return ok, nil
}

// fakeGitCacheRemover records RemoveCache calls; the error models a
// best-effort failure that must never fail config removal.
type fakeGitCacheRemover struct {
	removed []reposync.Source
	err     error
}

func (f *fakeGitCacheRemover) RemoveCache(src reposync.Source) error {
	f.removed = append(f.removed, src)
	return f.err
}

func newGitFixture(t *testing.T, git reposync.GitSourceProvider) (*Service, *fakeGitHub, *promptservice.Service) {
	t.Helper()
	database := openTestDB(t)
	repo, _, err := promptstore.Provide(database, database)
	require.NoError(t, err)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	gh := &fakeGitHub{files: map[string]string{}, fingerprint: "fp-1"}
	prompts := promptservice.NewService(repo)
	svc := NewService(newTestStore(t, database), gh, nil, git, prompts, nil, log)
	return svc, gh, prompts
}

const gitTestRepoURL = "https://example.com/acme/prompts.git"

func configureGit(t *testing.T, svc *Service, workspaceID string) {
	t.Helper()
	_, err := svc.SetConfig(context.Background(), &SetConfigRequest{
		WorkspaceID: workspaceID, Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL,
	})
	require.NoError(t, err)
}

func gitFetchFiles(t *testing.T, git *fakeGitSources, names ...string) {
	t.Helper()
	git.entries = make([]reposync.Entry, 0, len(names))
	git.content = map[string][]byte{}
	git.tooLarge = nil
	for _, name := range names {
		git.entries = append(git.entries, reposync.Entry{
			Name: name, Path: DefaultPath + "/" + name, IsFile: true,
		})
		git.content[DefaultPath+"/"+name] = []byte("Prompt " + name)
	}
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.1, AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.2
func TestSync_GitProvider_DispatchesAndApplies(t *testing.T) {
	git := &fakeGitSources{}
	gitFetchFiles(t, git, "a.md", "b.md")
	svc, _, prompts := newGitFixture(t, git)
	configureGit(t, svc, "ws-1")

	result, err := svc.Sync(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, result.Created)

	src := git.lastSrc
	assert.Equal(t, "ws-1", src.WorkspaceID)
	assert.Equal(t, reposync.ProviderGit, src.Provider)
	assert.Equal(t, gitTestRepoURL, src.RepoURL)
	assert.Equal(t, reposync.DefaultBranch, src.Branch)
	assert.Equal(t, DefaultPath, src.Path)
	assert.Equal(t, reposync.CredentialIntegrationPromptSync, src.CredentialIntegration)

	cfg, err := svc.GetConfig(context.Background())
	require.NoError(t, err)
	assert.True(t, cfg.LastOk)

	// Every sync re-lists through the same source, so reconcile semantics
	// (create/update/delete) stay provider-agnostic.
	gitFetchFiles(t, git, "a.md")
	result, err = svc.Sync(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"b"}, result.Deleted)
	_, err = prompts.GetPromptByName(context.Background(), "a")
	require.NoError(t, err)
}

// The git source is its own connection: the credential workspace is still
// required and authorized, but its GitHub connection is never consulted.
// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.1
func TestSync_GitProvider_NeverTouchesGitHubConnection(t *testing.T) {
	git := &fakeGitSources{}
	gitFetchFiles(t, git, "a.md")
	svc, gh, _ := newGitFixture(t, git)
	configureGit(t, svc, "ws-1")

	_, err := svc.Sync(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, gh.binds, "no host binding for a git source")
	assert.Equal(t, 0, gh.commits)
	assert.Equal(t, 0, gh.lists, "no GitHub listing for a git source")

	cfg, err := svc.GetConfig(context.Background())
	require.NoError(t, err)
	assert.Empty(t, cfg.CredentialFingerprint, "a git source has no connection fingerprint")
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.2
func TestSync_GitProvider_NilProviderFailsWithoutSuspending(t *testing.T) {
	svc, gh, _ := newGitFixture(t, nil)
	configureGit(t, svc, "ws-1")

	_, err := svc.Sync(context.Background())
	assert.ErrorIs(t, err, reposync.ErrGitSourceNotConfigured)
	assert.Equal(t, 0, gh.lists)

	cfg, gerr := svc.GetConfig(context.Background())
	require.NoError(t, gerr)
	// A wiring failure is a configuration problem: it backs off, never suspends.
	assert.False(t, cfg.PollSuspended)
	assert.Equal(t, authcircuit.FailureClassConfig, cfg.FailureClass)
	assert.NotNil(t, cfg.NextAttemptAt)
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.4
func TestSync_Git_AuthFailureSuspendsAndSaveResumes(t *testing.T) {
	git := &fakeGitSources{listErr: fmt.Errorf("clone failed: %w", reposync.ErrGitSourceAuthRequired)}
	svc, _, _ := newGitFixture(t, git)
	configureGit(t, svc, "ws-1")

	_, err := svc.Sync(context.Background())
	require.Error(t, err)

	cfg, err := svc.GetConfig(context.Background())
	require.NoError(t, err)
	assert.True(t, cfg.PollSuspended)
	assert.Equal(t, authcircuit.FailureClassAuth, cfg.FailureClass)
	assert.Equal(t, "git source requires authentication; configure a git credential", cfg.PollSuspensionReason)
	assert.Equal(t, 1, cfg.ConsecutiveFailures)

	// Saving the config resets the circuit and resumes polling.
	git.listErr = nil
	gitFetchFiles(t, git, "a.md")
	_, err = svc.SetConfig(context.Background(), &SetConfigRequest{
		WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL,
	})
	require.NoError(t, err)

	cfg, err = svc.GetConfig(context.Background())
	require.NoError(t, err)
	assert.False(t, cfg.PollSuspended)
	assert.Empty(t, cfg.PollSuspensionReason)
	assert.Equal(t, authcircuit.FailureClass(""), cfg.FailureClass)
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.4
func TestSync_Git_ForceSyncResumesSuspendedConfig(t *testing.T) {
	git := &fakeGitSources{listErr: fmt.Errorf("clone failed: %w", reposync.ErrGitSourceAuthRequired)}
	svc, _, _ := newGitFixture(t, git)
	configureGit(t, svc, "ws-1")

	_, err := svc.Sync(context.Background())
	require.Error(t, err)
	cfg, err := svc.GetConfig(context.Background())
	require.NoError(t, err)
	require.True(t, cfg.PollSuspended)

	git.listErr = nil
	gitFetchFiles(t, git, "a.md")
	_, err = svc.Sync(context.Background())
	require.NoError(t, err)

	cfg, err = svc.GetConfig(context.Background())
	require.NoError(t, err)
	assert.False(t, cfg.PollSuspended)
	assert.Empty(t, cfg.PollSuspensionReason)
	assert.True(t, cfg.LastOk)
}

// The poller runs git configs like any other: a failed tick suspends, the
// suspended config is skipped, and a save resumes it.
// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.4
func TestSyncIfDue_GitRunsSuspendsAndSkips(t *testing.T) {
	git := &fakeGitSources{listErr: fmt.Errorf("clone failed: %w", reposync.ErrGitSourceAuthRequired)}
	svc, _, _ := newGitFixture(t, git)
	configureGit(t, svc, "ws-1")

	svc.SyncIfDue(context.Background())
	cfg, err := svc.GetConfig(context.Background())
	require.NoError(t, err)
	require.True(t, cfg.PollSuspended)
	calls := git.calls

	// The suspended config is skipped: no further fetches.
	svc.SyncIfDue(context.Background())
	assert.Equal(t, calls, git.calls)

	// A save resumes polling and the next tick fetches again.
	git.listErr = nil
	gitFetchFiles(t, git, "a.md")
	_, err = svc.SetConfig(context.Background(), &SetConfigRequest{
		WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL,
	})
	require.NoError(t, err)
	svc.SyncIfDue(context.Background())
	cfg, err = svc.GetConfig(context.Background())
	require.NoError(t, err)
	assert.True(t, cfg.LastOk)
	assert.Equal(t, calls+1, git.calls)
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.3
func TestSync_Git_SSHFailuresNameTheHost(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		reason string
	}{
		{
			name:   "unknown host key",
			err:    fmt.Errorf("fetch failed: %w", reposync.ErrGitSourceHostKeyUnknown),
			reason: "git host code.example.org host key is not trusted; add it to the backend host's known_hosts",
		},
		{
			name:   "denied key",
			err:    fmt.Errorf("fetch failed: %w", reposync.ErrGitSourceAuthDenied),
			reason: "git host code.example.org denied SSH key authentication; add a usable key or ssh-agent identity to the backend host",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			git := &fakeGitSources{listErr: tt.err}
			svc, _, _ := newGitFixture(t, git)
			_, err := svc.SetConfig(context.Background(), &SetConfigRequest{
				WorkspaceID: "ws-1", Provider: reposync.ProviderGit,
				RepoURL: "ssh://git@code.example.org:2222/acme/prompts.git",
			})
			require.NoError(t, err)

			_, err = svc.Sync(context.Background())
			require.Error(t, err)

			cfg, gerr := svc.GetConfig(context.Background())
			require.NoError(t, gerr)
			assert.True(t, cfg.PollSuspended)
			assert.Equal(t, authcircuit.FailureClassAuth, cfg.FailureClass)
			assert.Equal(t, tt.reason, cfg.PollSuspensionReason)
		})
	}
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.2
func TestSync_Git_MissingRepoOrDirectoryNamesCoordinates(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		path   string
		reason string
	}{
		{
			name:   "missing repository",
			err:    fmt.Errorf("clone failed: %w", reposync.ErrGitSourceNotFound),
			reason: "git repository or branch not found: " + gitTestRepoURL + " (branch main)",
		},
		{
			name:   "missing directory",
			err:    fmt.Errorf("list failed: %w", reposync.ErrGitSourceDirectoryMissing),
			path:   "docs/plans",
			reason: `configured directory not found in repository: "docs/plans" of ` + gitTestRepoURL,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			git := &fakeGitSources{listErr: tt.err}
			svc, _, _ := newGitFixture(t, git)
			_, err := svc.SetConfig(context.Background(), &SetConfigRequest{
				WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL, Path: tt.path,
			})
			require.NoError(t, err)

			_, err = svc.Sync(context.Background())
			require.Error(t, err)

			cfg, gerr := svc.GetConfig(context.Background())
			require.NoError(t, gerr)
			assert.True(t, cfg.PollSuspended)
			assert.Equal(t, authcircuit.FailureClassConfig, cfg.FailureClass)
			assert.Equal(t, tt.reason, cfg.PollSuspensionReason)
		})
	}
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.4
func TestSync_Git_TransientFailureBacksOff(t *testing.T) {
	git := &fakeGitSources{listErr: fmt.Errorf("clone failed: %w", errors.New("connection reset by peer"))}
	svc, _, _ := newGitFixture(t, git)
	configureGit(t, svc, "ws-1")

	_, err := svc.Sync(context.Background())
	require.Error(t, err)

	cfg, gerr := svc.GetConfig(context.Background())
	require.NoError(t, gerr)
	assert.False(t, cfg.PollSuspended)
	assert.Equal(t, authcircuit.FailureClassTransient, cfg.FailureClass)
	assert.NotNil(t, cfg.NextAttemptAt)
	// Raw git output never reaches storage, even scrubbed.
	assert.NotContains(t, cfg.LastError, "connection reset")
}

// An oversized file yields the existing too-large warning, not a run failure.
// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.2
func TestSync_Git_OversizedFileWarnsWithoutFailing(t *testing.T) {
	git := &fakeGitSources{}
	gitFetchFiles(t, git, "a.md")
	git.entries = append(git.entries, reposync.Entry{Name: "big.md", Path: DefaultPath + "/big.md", IsFile: true})
	git.tooLarge = map[string]bool{DefaultPath + "/big.md": true}
	svc, _, _ := newGitFixture(t, git)
	configureGit(t, svc, "ws-1")

	result, err := svc.Sync(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"a"}, result.Created)
	require.Len(t, result.Warnings, 1)
	assert.Contains(t, result.Warnings[0], "big.md")
}

// A git listing is never ErrListingIncomplete: the truncation contract is
// the GitHub contents API's, not the git source's.
// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.2
func TestSync_Git_LargeListingIsNeverIncomplete(t *testing.T) {
	git := &fakeGitSources{}
	git.entries = make([]reposync.Entry, 0, githubContentsListLimit)
	git.content = map[string][]byte{}
	git.tooLarge = map[string]bool{}
	for i := range githubContentsListLimit {
		name := fmt.Sprintf("prompt-%d.md", i)
		git.entries = append(git.entries, reposync.Entry{Name: name, Path: DefaultPath + "/" + name, IsFile: true})
		git.content[DefaultPath+"/"+name] = []byte("Prompt")
	}
	svc, _, _ := newGitFixture(t, git)
	configureGit(t, svc, "ws-1")

	result, err := svc.Sync(context.Background())
	require.NoError(t, err, "a git listing at the GitHub contents limit is complete")
	assert.Len(t, result.Created, githubContentsListLimit)
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1, AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.4
func TestSetConfig_GitCredentialLifecycle(t *testing.T) {
	svc, _, _ := newGitFixture(t, nil)
	creds := newFakeCredentialStore()
	svc.SetGitCredentialStore(creds)
	ctx := context.Background()
	key := GitCredentialSecretID("ws-1")

	_, err := svc.SetConfig(ctx, &SetConfigRequest{
		WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL,
		GitUsername: "user", GitToken: "tok",
	})
	require.NoError(t, err)
	require.Contains(t, creds.values, key)
	var stored struct {
		Username string `json:"username"`
		Token    string `json:"token"`
	}
	require.NoError(t, json.Unmarshal([]byte(creds.values[key]), &stored))
	assert.Equal(t, "user", stored.Username)
	assert.Equal(t, "tok", stored.Token)

	cfg, err := svc.GetConfig(ctx)
	require.NoError(t, err)
	assert.True(t, cfg.GitCredentialConfigured)

	// Replacing the pair takes effect immediately.
	_, err = svc.SetConfig(ctx, &SetConfigRequest{
		WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL,
		GitUsername: "user2", GitToken: "tok2",
	})
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal([]byte(creds.values[key]), &stored))
	assert.Equal(t, "user2", stored.Username)
	assert.Equal(t, "tok2", stored.Token)

	// An empty pair removes the credential.
	_, err = svc.SetConfig(ctx, &SetConfigRequest{
		WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL,
	})
	require.NoError(t, err)
	assert.NotContains(t, creds.values, key)
	cfg, err = svc.GetConfig(ctx)
	require.NoError(t, err)
	assert.False(t, cfg.GitCredentialConfigured)
}

func TestSetConfig_GitCredentialStoreErrorFailsSave(t *testing.T) {
	svc, _, _ := newGitFixture(t, nil)
	creds := newFakeCredentialStore()
	creds.setErr = errors.New("vault unavailable")
	svc.SetGitCredentialStore(creds)

	cfg, err := svc.SetConfig(context.Background(), &SetConfigRequest{
		WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL,
		GitUsername: "user", GitToken: "tok",
	})
	assert.Error(t, err)
	assert.NotNil(t, cfg, "the config is stored; a retry sees the new configuration")
}

// The credential belongs to the git source: saving any other provider removes
// it, so no orphaned secret survives a provider switch.
func TestSetConfig_ProviderSwitchRemovesGitCredential(t *testing.T) {
	svc, _, _ := newGitFixture(t, nil)
	creds := newFakeCredentialStore()
	svc.SetGitCredentialStore(creds)
	ctx := context.Background()
	key := GitCredentialSecretID("ws-1")

	// A github save with no stored secret succeeds: the delete is best-effort.
	_, err := svc.SetConfig(ctx, &SetConfigRequest{WorkspaceID: "ws-1", RepoOwner: "acme", RepoName: "prompts"})
	require.NoError(t, err)

	_, err = svc.SetConfig(ctx, &SetConfigRequest{
		WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL,
		GitUsername: "user", GitToken: "tok",
	})
	require.NoError(t, err)
	require.Contains(t, creds.values, key)

	_, err = svc.SetConfig(ctx, &SetConfigRequest{WorkspaceID: "ws-1", RepoOwner: "acme", RepoName: "prompts"})
	require.NoError(t, err)
	assert.NotContains(t, creds.values, key)
}

// Prompt Sync is install-wide: moving the configuration to another workspace
// must not leave the previous workspace's credential behind.
func TestSetConfig_Git_ChangingWorkspaceRemovesOrphanCredential(t *testing.T) {
	svc, _, _ := newGitFixture(t, nil)
	creds := newFakeCredentialStore()
	svc.SetGitCredentialStore(creds)
	ctx := context.Background()

	_, err := svc.SetConfig(ctx, &SetConfigRequest{
		WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL,
		GitUsername: "user", GitToken: "tok",
	})
	require.NoError(t, err)
	require.Contains(t, creds.values, GitCredentialSecretID("ws-1"))

	_, err = svc.SetConfig(ctx, &SetConfigRequest{
		WorkspaceID: "ws-2", Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL,
		GitUsername: "user2", GitToken: "tok2",
	})
	require.NoError(t, err)
	assert.NotContains(t, creds.values, GitCredentialSecretID("ws-1"), "the previous workspace's credential is orphaned")
	assert.Contains(t, creds.values, GitCredentialSecretID("ws-2"))
}

func TestGitCredentialSecretID(t *testing.T) {
	assert.Equal(t, "promptsync:ws-1:git_credential", GitCredentialSecretID("ws-1"))
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.4
func TestDeleteConfig_GitRemovesSecretAndCache(t *testing.T) {
	git := &fakeGitSources{}
	gitFetchFiles(t, git, "a.md")
	svc, _, prompts := newGitFixture(t, git)
	creds := newFakeCredentialStore()
	creds.values[GitCredentialSecretID("ws-1")] = `{"username":"user","token":"tok"}`
	remover := &fakeGitCacheRemover{}
	svc.SetGitCredentialStore(creds)
	svc.SetGitCacheRemover(remover)
	configureGit(t, svc, "ws-1")

	_, err := svc.Sync(context.Background())
	require.NoError(t, err)
	require.NoError(t, svc.DeleteConfig(context.Background(), Removal{}))

	assert.NotContains(t, creds.values, GitCredentialSecretID("ws-1"))
	require.Len(t, remover.removed, 1)
	assert.Equal(t, gitTestRepoURL, remover.removed[0].RepoURL)
	assert.Equal(t, reposync.ProviderGit, remover.removed[0].Provider)

	prompt, err := prompts.GetPromptByName(context.Background(), "a")
	require.NoError(t, err)
	assert.False(t, prompt.IsSynced())
}

func TestDeleteConfig_GitCleanupIsBestEffort(t *testing.T) {
	svc, _, _ := newGitFixture(t, nil)
	creds := newFakeCredentialStore()
	creds.deleteErr = errors.New("vault unavailable")
	remover := &fakeGitCacheRemover{err: errors.New("cache busy")}
	svc.SetGitCredentialStore(creds)
	svc.SetGitCacheRemover(remover)
	configureGit(t, svc, "ws-1")

	// Cleanup failures never fail config removal.
	assert.NoError(t, svc.DeleteConfig(context.Background(), Removal{}))
	cfg, err := svc.GetConfig(context.Background())
	require.NoError(t, err)
	assert.Nil(t, cfg)
}

// A Check against a git source reads it through the git provider without
// consulting the workspace's GitHub connection.
// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.1
func TestCheck_Git_DoesNotBindGitHubHost(t *testing.T) {
	git := &fakeGitSources{}
	gitFetchFiles(t, git, "a.md")
	svc, gh, _ := newGitFixture(t, git)

	result, err := svc.Check(context.Background(), &SetConfigRequest{
		WorkspaceID: "ws-1", Provider: reposync.ProviderGit, RepoURL: gitTestRepoURL,
	})
	require.NoError(t, err)
	assert.Empty(t, result.Conflicts)
	assert.Equal(t, 0, gh.binds, "a git check never consults the GitHub connection")
	assert.Equal(t, 1, git.calls)
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.1, AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1
func TestHandlers_SetConfig_GitRoundtrip(t *testing.T) {
	git := &fakeGitSources{}
	gitFetchFiles(t, git, "a.md")
	svc, _, _ := newGitFixture(t, git)
	creds := newFakeCredentialStore()
	svc.SetGitCredentialStore(creds)
	router := newTestRouter(t, svc, admin)

	bad := doRequest(router, http.MethodPost, "/api/v1/prompt-sync/config",
		`{"workspace_id":"ws-1","provider":"git","repo_url":"http://example.com/repo"}`)
	assert.Equal(t, http.StatusBadRequest, bad.Code)

	saved := doRequest(router, http.MethodPost, "/api/v1/prompt-sync/config", `{
		"workspace_id":"ws-1","provider":"git","repo_url":"`+gitTestRepoURL+`",
		"git_username":"user","git_token":"tok"}`)
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	var body struct {
		Config *Config     `json:"config"`
		Result *SyncResult `json:"result"`
	}
	require.NoError(t, json.Unmarshal(saved.Body.Bytes(), &body))
	assert.Equal(t, gitTestRepoURL, body.Config.RepoURL)
	assert.True(t, body.Config.GitCredentialConfigured)
	assert.Equal(t, []string{"a"}, body.Result.Created)
	assert.NotContains(t, saved.Body.String(), "git_token")
	assert.NotContains(t, saved.Body.String(), `"tok"`)

	got := doRequest(router, http.MethodGet, "/api/v1/prompt-sync/config", "")
	require.Equal(t, http.StatusOK, got.Code)
	assert.Contains(t, got.Body.String(), `"repo_url":"`+gitTestRepoURL+`"`)
	assert.Contains(t, got.Body.String(), `"git_credential_configured":true`)
	assert.NotContains(t, got.Body.String(), "git_token")
	assert.NotContains(t, got.Body.String(), `"tok"`)

	deleted := doRequest(router, http.MethodDelete, "/api/v1/prompt-sync/config", "")
	require.Equal(t, http.StatusOK, deleted.Code)
	assert.NotContains(t, creds.values, GitCredentialSecretID("ws-1"))
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.4
func TestPromptSync_GitConfigSurvivesRebuild(t *testing.T) {
	git := &fakeGitSources{}
	gitFetchFiles(t, git, "a.md")
	svc, _, prompts := newGitFixture(t, git)
	configureGit(t, svc, "ws-1")
	_, err := svc.Sync(context.Background())
	require.NoError(t, err)

	// A restart rebuilds the service over the same store; the configuration,
	// the synced prompts, and polling all survive.
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	git2 := &fakeGitSources{}
	gitFetchFiles(t, git2, "a.md")
	rebuilt := NewService(newTestStore(t, svc.store.db), nil, nil, git2, prompts, nil, log)

	cfg, err := rebuilt.GetConfig(context.Background())
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.Equal(t, gitTestRepoURL, cfg.RepoURL)
	assert.True(t, cfg.LastOk)

	result, err := rebuilt.Sync(context.Background())
	require.NoError(t, err)
	assert.True(t, result.Unchanged, "the rebuilt service reconciles from the stored configuration")
	assert.Equal(t, 1, git2.calls)
}

// A provider switch replaces the source: the next run reads through the new
// provider and the git source is no longer consulted.
// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.4
func TestPromptSync_Git_ProviderSwitchReplacesSource(t *testing.T) {
	git := &fakeGitSources{}
	gitFetchFiles(t, git, "a.md")
	svc, gh, prompts := newGitFixture(t, git)
	configureGit(t, svc, "ws-1")
	_, err := svc.Sync(context.Background())
	require.NoError(t, err)

	gh.files["g.md"] = "G"
	_, err = svc.SetConfig(context.Background(), &SetConfigRequest{
		WorkspaceID: "ws-1", RepoOwner: "acme", RepoName: "prompts",
	})
	require.NoError(t, err)
	result, err := svc.Sync(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"g"}, result.Created)
	assert.Equal(t, 1, git.calls, "the git source is not consulted after the switch")

	prompt, err := prompts.GetPromptByName(context.Background(), "g")
	require.NoError(t, err)
	assert.Equal(t, "G", prompt.Content)
}
