package workflowsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/authcircuit"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/reposync"
)

// fakeGitSources is a minimal reposync.GitSourceProvider double: it models the
// shape workflowsync consumes, not the gitsync clone mechanics.
type fakeGitSources struct {
	entries []reposync.Entry
	content map[string][]byte
	listErr error
	lastSrc reposync.Source
	calls   int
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
	return f.content[path], nil
}

// fakeCredentialStore is the secrets surface Workflow Sync consumes for the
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

func setupGitTestService(t *testing.T, gitProvider reposync.GitSourceProvider) (*Service, *fakeApplier) {
	t.Helper()
	store := setupTestStore(t)
	applier := &fakeApplier{}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	require.NoError(t, err)
	return NewService(store, nil, nil, gitProvider, applier, log), applier
}

const gitTestRepoURL = "https://example.com/acme/flows.git"

func configureGitWorkspace(t *testing.T, svc *Service, workspaceID string) {
	t.Helper()
	_, err := svc.SetConfigForWorkspace(context.Background(), workspaceID, &SetConfigRequest{
		Provider: ProviderGit,
		RepoURL:  gitTestRepoURL,
	})
	require.NoError(t, err)
}

func gitFetchFiles(t *testing.T, git *fakeGitSources, names ...string) {
	t.Helper()
	git.entries = make([]reposync.Entry, 0, len(names))
	git.content = map[string][]byte{}
	for _, name := range names {
		git.entries = append(git.entries, reposync.Entry{
			Name: name, Path: DefaultPath + "/" + name, IsFile: true,
		})
		git.content[DefaultPath+"/"+name] = []byte(validExportYAML)
	}
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.2, AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.3
func TestSyncWorkspace_GitProvider_DispatchesAndApplies(t *testing.T) {
	git := &fakeGitSources{}
	gitFetchFiles(t, git, "dev.yml")
	svc, applier := setupGitTestService(t, git)
	configureGitWorkspace(t, svc, "ws-1")

	result, err := svc.SyncWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	assert.NotNil(t, result)
	require.Equal(t, 1, applier.callCount())

	src := git.lastSrc
	assert.Equal(t, "ws-1", src.WorkspaceID)
	assert.Equal(t, ProviderGit, src.Provider)
	assert.Equal(t, gitTestRepoURL, src.RepoURL)
	assert.Equal(t, DefaultBranch, src.Branch)
	assert.Equal(t, DefaultPath, src.Path)
	assert.Equal(t, reposync.CredentialIntegrationWorkflowSync, src.CredentialIntegration)

	cfg, err := svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	assert.True(t, cfg.LastOk)
}

// Every sync re-lists through the same source, so the applier sees the moved
// file set; reconcile semantics themselves are the applier's, provider-agnostic
// and already covered by the GitHub/GitLab suites.
func TestSyncWorkspace_GitProvider_RefetchesOnEachSync(t *testing.T) {
	git := &fakeGitSources{}
	gitFetchFiles(t, git, "dev.yml")
	svc, applier := setupGitTestService(t, git)
	configureGitWorkspace(t, svc, "ws-1")

	_, err := svc.SyncWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	gitFetchFiles(t, git, "prod.yml")
	_, err = svc.SyncWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)

	require.Equal(t, 2, applier.callCount())
	require.Len(t, applier.calls[1], 1)
	assert.Equal(t, DefaultPath+"/prod.yml", applier.calls[1][0].Path)
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.2
func TestSyncWorkspace_GitProvider_NilProviderFailsWithoutSuspending(t *testing.T) {
	svc, applier := setupGitTestService(t, nil)
	configureGitWorkspace(t, svc, "ws-1")

	_, err := svc.SyncWorkspace(context.Background(), "ws-1")
	assert.ErrorIs(t, err, reposync.ErrGitSourceNotConfigured)
	assert.Equal(t, 0, applier.callCount())

	cfg, gerr := svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, gerr)
	// A wiring failure is a configuration problem: it backs off, never suspends.
	assert.False(t, cfg.PollSuspended)
	assert.Equal(t, authcircuit.FailureClassConfig, cfg.FailureClass)
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.4
func TestSyncWorkspace_Git_AuthFailureSuspendsAndSaveResumes(t *testing.T) {
	git := &fakeGitSources{listErr: fmt.Errorf("clone failed: %w", reposync.ErrGitSourceAuthRequired)}
	svc, _ := setupGitTestService(t, git)
	configureGitWorkspace(t, svc, "ws-1")

	_, err := svc.SyncWorkspace(context.Background(), "ws-1")
	require.Error(t, err)

	cfg, err := svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	assert.True(t, cfg.PollSuspended)
	assert.Equal(t, authcircuit.FailureClassAuth, cfg.FailureClass)
	assert.Equal(t, "git source requires authentication; configure a git credential", cfg.PollSuspensionReason)
	assert.Equal(t, 1, cfg.ConsecutiveFailures)

	// Saving the config resets the circuit and resumes polling.
	git.listErr = nil
	gitFetchFiles(t, git, "dev.yml")
	_, err = svc.SetConfigForWorkspace(context.Background(), "ws-1", &SetConfigRequest{
		Provider: ProviderGit, RepoURL: gitTestRepoURL,
	})
	require.NoError(t, err)

	cfg, err = svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	assert.False(t, cfg.PollSuspended)
	assert.Empty(t, cfg.PollSuspensionReason)
	assert.Equal(t, authcircuit.FailureClass(""), cfg.FailureClass)
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.4
func TestSyncWorkspace_Git_ForceSyncResumesSuspendedConfig(t *testing.T) {
	git := &fakeGitSources{listErr: fmt.Errorf("clone failed: %w", reposync.ErrGitSourceAuthRequired)}
	svc, _ := setupGitTestService(t, git)
	configureGitWorkspace(t, svc, "ws-1")

	_, err := svc.SyncWorkspace(context.Background(), "ws-1")
	require.Error(t, err)
	cfg, err := svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	require.True(t, cfg.PollSuspended)

	git.listErr = nil
	gitFetchFiles(t, git, "dev.yml")
	_, err = svc.SyncWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)

	cfg, err = svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	assert.False(t, cfg.PollSuspended)
	assert.Empty(t, cfg.PollSuspensionReason)
	assert.True(t, cfg.LastOk)
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.3
func TestSyncWorkspace_Git_SSHFailuresNameTheHost(t *testing.T) {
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
			svc, _ := setupGitTestService(t, git)
			_, err := svc.SetConfigForWorkspace(context.Background(), "ws-1", &SetConfigRequest{
				Provider: ProviderGit,
				RepoURL:  "ssh://git@code.example.org:2222/acme/flows.git",
			})
			require.NoError(t, err)

			_, err = svc.SyncWorkspace(context.Background(), "ws-1")
			require.Error(t, err)

			cfg, gerr := svc.GetConfigForWorkspace(context.Background(), "ws-1")
			require.NoError(t, gerr)
			assert.True(t, cfg.PollSuspended)
			assert.Equal(t, authcircuit.FailureClassAuth, cfg.FailureClass)
			assert.Equal(t, tt.reason, cfg.PollSuspensionReason)
		})
	}
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.3
func TestSyncWorkspace_Git_MissingRepoOrDirectoryNamesCoordinates(t *testing.T) {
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
			svc, _ := setupGitTestService(t, git)
			_, err := svc.SetConfigForWorkspace(context.Background(), "ws-1", &SetConfigRequest{
				Provider: ProviderGit, RepoURL: gitTestRepoURL, Path: tt.path,
			})
			require.NoError(t, err)

			_, err = svc.SyncWorkspace(context.Background(), "ws-1")
			require.Error(t, err)

			cfg, gerr := svc.GetConfigForWorkspace(context.Background(), "ws-1")
			require.NoError(t, gerr)
			assert.True(t, cfg.PollSuspended)
			assert.Equal(t, authcircuit.FailureClassConfig, cfg.FailureClass)
			assert.Equal(t, tt.reason, cfg.PollSuspensionReason)
		})
	}
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.4
func TestSyncWorkspace_Git_TransientFailureBacksOff(t *testing.T) {
	git := &fakeGitSources{listErr: fmt.Errorf("clone failed: %w", errors.New("connection reset by peer"))}
	svc, _ := setupGitTestService(t, git)
	configureGitWorkspace(t, svc, "ws-1")

	_, err := svc.SyncWorkspace(context.Background(), "ws-1")
	require.Error(t, err)

	cfg, gerr := svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, gerr)
	assert.False(t, cfg.PollSuspended)
	assert.Equal(t, authcircuit.FailureClassTransient, cfg.FailureClass)
	assert.NotNil(t, cfg.NextRetryAt)
	// Raw git output never reaches storage, even scrubbed.
	assert.NotContains(t, cfg.LastError, "connection reset")
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1, AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.4
func TestSetConfigForWorkspace_GitCredentialLifecycle(t *testing.T) {
	svc, _ := setupGitTestService(t, nil)
	creds := newFakeCredentialStore()
	svc.SetGitCredentialStore(creds)
	ctx := context.Background()
	key := GitCredentialSecretID("ws-1")

	_, err := svc.SetConfigForWorkspace(ctx, "ws-1", &SetConfigRequest{
		Provider: ProviderGit, RepoURL: gitTestRepoURL, GitUsername: "user", GitToken: "tok",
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

	cfg, err := svc.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	assert.True(t, cfg.GitCredentialConfigured)

	// Replacing the pair takes effect immediately.
	_, err = svc.SetConfigForWorkspace(ctx, "ws-1", &SetConfigRequest{
		Provider: ProviderGit, RepoURL: gitTestRepoURL, GitUsername: "user2", GitToken: "tok2",
	})
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal([]byte(creds.values[key]), &stored))
	assert.Equal(t, "user2", stored.Username)
	assert.Equal(t, "tok2", stored.Token)

	// An empty pair removes the credential.
	_, err = svc.SetConfigForWorkspace(ctx, "ws-1", &SetConfigRequest{
		Provider: ProviderGit, RepoURL: gitTestRepoURL,
	})
	require.NoError(t, err)
	assert.NotContains(t, creds.values, key)
	cfg, err = svc.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	assert.False(t, cfg.GitCredentialConfigured)
}

func TestSetConfigForWorkspace_GitCredentialStoreErrorFailsSave(t *testing.T) {
	svc, _ := setupGitTestService(t, nil)
	creds := newFakeCredentialStore()
	creds.setErr = errors.New("vault unavailable")
	svc.SetGitCredentialStore(creds)

	_, err := svc.SetConfigForWorkspace(context.Background(), "ws-1", &SetConfigRequest{
		Provider: ProviderGit, RepoURL: gitTestRepoURL, GitUsername: "user", GitToken: "tok",
	})
	assert.Error(t, err)
}

func TestGitCredentialSecretID(t *testing.T) {
	assert.Equal(t, "workflowsync:ws-1:git_credential", GitCredentialSecretID("ws-1"))
}

// The credential belongs to the git source: saving any other provider removes
// it, so no orphaned secret survives a provider switch.
func TestSetConfigForWorkspace_ProviderSwitchRemovesGitCredential(t *testing.T) {
	svc, _ := setupGitTestService(t, nil)
	creds := newFakeCredentialStore()
	svc.SetGitCredentialStore(creds)
	ctx := context.Background()
	key := GitCredentialSecretID("ws-1")

	// A github save with no stored secret succeeds: the delete is best-effort.
	_, err := svc.SetConfigForWorkspace(ctx, "ws-1", &SetConfigRequest{RepoOwner: "acme", RepoName: "flows"})
	require.NoError(t, err)

	_, err = svc.SetConfigForWorkspace(ctx, "ws-1", &SetConfigRequest{
		Provider: ProviderGit, RepoURL: gitTestRepoURL, GitUsername: "user", GitToken: "tok",
	})
	require.NoError(t, err)
	require.Contains(t, creds.values, key)

	_, err = svc.SetConfigForWorkspace(ctx, "ws-1", &SetConfigRequest{RepoOwner: "acme", RepoName: "flows"})
	require.NoError(t, err)
	assert.NotContains(t, creds.values, key)
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1
func TestDeleteConfigForWorkspace_GitRemovesSecretAndCache(t *testing.T) {
	svc, applier := setupGitTestService(t, nil)
	creds := newFakeCredentialStore()
	creds.values[GitCredentialSecretID("ws-1")] = `{"username":"user","token":"tok"}`
	remover := &fakeGitCacheRemover{}
	svc.SetGitCredentialStore(creds)
	svc.SetGitCacheRemover(remover)
	configureGitWorkspace(t, svc, "ws-1")

	require.NoError(t, svc.DeleteConfigForWorkspace(context.Background(), "ws-1"))

	assert.NotContains(t, creds.values, GitCredentialSecretID("ws-1"))
	require.Len(t, remover.removed, 1)
	assert.Equal(t, gitTestRepoURL, remover.removed[0].RepoURL)
	assert.Equal(t, []string{"ws-1"}, applier.released)
}

func TestDeleteConfigForWorkspace_GitCleanupIsBestEffort(t *testing.T) {
	svc, _ := setupGitTestService(t, nil)
	creds := newFakeCredentialStore()
	creds.deleteErr = errors.New("vault unavailable")
	remover := &fakeGitCacheRemover{err: errors.New("cache busy")}
	svc.SetGitCredentialStore(creds)
	svc.SetGitCacheRemover(remover)
	configureGitWorkspace(t, svc, "ws-1")

	assert.NoError(t, svc.DeleteConfigForWorkspace(context.Background(), "ws-1"))
}

// A service without a credential store (minimal builds, the backend test
// wrapper) must still delete a git config: the credential seam is optional
// and its absence must not fault the removal.
func TestDeleteConfigForWorkspace_GitWithoutCredentialStore(t *testing.T) {
	svc, _ := setupGitTestService(t, nil)
	remover := &fakeGitCacheRemover{}
	svc.SetGitCacheRemover(remover)
	configureGitWorkspace(t, svc, "ws-1")

	require.NoError(t, svc.DeleteConfigForWorkspace(context.Background(), "ws-1"))

	require.Len(t, remover.removed, 1)
	assert.Equal(t, gitTestRepoURL, remover.removed[0].RepoURL)
}

// The git credential has no connection fingerprint: it changes only through
// SetConfig, which already resets the circuit. GitHub keeps its own provider.
func TestCredentialFingerprintProvider_GitHasNone(t *testing.T) {
	store := setupTestStore(t)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	require.NoError(t, err)
	svc := NewService(store, fakeFingerprintGitHubClients{fingerprint: "github-fp"}, nil, nil, &fakeApplier{}, log)

	assert.Nil(t, svc.credentialFingerprintProvider(ProviderGit))
	assert.NotNil(t, svc.credentialFingerprintProvider(ProviderGitHub))
}

// hostBindingGitHubClients fails every GitHub host operation: a git config
// must never consult provider connections, even when GitHub is wired.
type hostBindingGitHubClients struct {
	fakeGitHubClients
}

func (hostBindingGitHubClients) BindWorkspaceGitHubHost(context.Context, string, string) (context.Context, error) {
	return nil, errors.New("github host binding must not run for git sources")
}

func (hostBindingGitHubClients) CommitWorkspaceGitHubHost(_ context.Context, _ string, _ func(context.Context) error) error {
	return errors.New("github host commit must not run for git sources")
}

func TestSyncWorkspace_Git_NeverBindsGitHubHost(t *testing.T) {
	git := &fakeGitSources{}
	gitFetchFiles(t, git, "dev.yml")
	store := setupTestStore(t)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	require.NoError(t, err)
	svc := NewService(store, hostBindingGitHubClients{}, nil, git, &fakeApplier{}, log)
	configureGitWorkspace(t, svc, "ws-1")

	_, err = svc.SyncWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
}
