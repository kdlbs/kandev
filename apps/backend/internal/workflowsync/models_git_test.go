package workflowsync

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func gitRequest(repoURL string) *SetConfigRequest {
	return &SetConfigRequest{Provider: ProviderGit, RepoURL: repoURL}
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.1
func TestNormalize_GitAcceptsHTTPSAndSSHURLs(t *testing.T) {
	for _, raw := range []string{
		"https://dev.azure.com/acme/p/_git/repo",
		"ssh://git@ssh.dev.azure.com:22/v3/org/proj/_git/repo",
		"git@github.com:org/repo.git",
	} {
		req := gitRequest(" " + raw + " ")
		require.NoError(t, req.Normalize(), raw)
		assert.Equal(t, raw, req.RepoURL, raw)
		assert.Equal(t, ProviderGit, req.Provider, raw)
		assert.Equal(t, DefaultBranch, req.Branch, raw)
		assert.Equal(t, DefaultPath, req.Path, raw)
		assert.Empty(t, req.RepoOwner, raw)
		assert.Empty(t, req.RepoName, raw)
		assert.Empty(t, req.ProjectPath, raw)
		assert.Empty(t, req.GitHubHost, raw)
	}
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.1
func TestNormalize_GitRejectsInvalidURLsAndMixedCoordinates(t *testing.T) {
	for _, raw := range []string{
		"", "   ",
		"http://example.com/repo",
		"git://example.com/repo",
		"https://user@example.com/repo",
		"https://user:pass@example.com/repo",
		"ssh://user:pass@example.com/repo",
		"ftp://example.com/repo",
	} {
		req := gitRequest(raw)
		assert.ErrorIs(t, req.Normalize(), ErrInvalidConfig, raw)
	}
	for _, mixed := range []*SetConfigRequest{
		{Provider: ProviderGit, RepoURL: "https://example.com/r", RepoOwner: "acme"},
		{Provider: ProviderGit, RepoURL: "https://example.com/r", RepoName: "flows"},
		{Provider: ProviderGit, RepoURL: "https://example.com/r", ProjectPath: "g/p"},
	} {
		assert.ErrorIs(t, mixed.Normalize(), ErrInvalidConfig)
	}
}

// A provider switch must not carry a stale clone URL into the new config.
func TestNormalize_ProviderSwitchClearsRepoURL(t *testing.T) {
	gh := &SetConfigRequest{RepoOwner: "acme", RepoName: "flows", RepoURL: "https://example.com/repo.git"}
	require.NoError(t, gh.Normalize())
	assert.Empty(t, gh.RepoURL)

	gl := &SetConfigRequest{Provider: ProviderGitLab, ProjectPath: "acme/team/project", RepoURL: "ssh://git@example.org/repo.git"}
	require.NoError(t, gl.Normalize())
	assert.Empty(t, gl.RepoURL)
}

func TestFingerprint_IncludesRepoURL(t *testing.T) {
	base := gitRequest("https://example.com/repo.git")
	require.NoError(t, base.Normalize())
	other := gitRequest("https://example.com/other.git")
	require.NoError(t, other.Normalize())

	assert.NotEqual(t, base.fingerprint(), other.fingerprint())
	same := gitRequest("https://example.com/repo.git")
	require.NoError(t, same.Normalize())
	assert.Equal(t, base.fingerprint(), same.fingerprint())
}

// The credential fields are request-only: they bind from the documented JSON
// names and never serialize on the stored Config.
func TestSetConfigRequest_BindsGitCredentialFields(t *testing.T) {
	var req SetConfigRequest
	require.NoError(t, json.Unmarshal([]byte(
		`{"provider":"git","repo_url":"https://example.com/repo.git","git_username":"user","git_token":"tok"}`,
	), &req))
	assert.Equal(t, ProviderGit, req.Provider)
	assert.Equal(t, "https://example.com/repo.git", req.RepoURL)
	assert.Equal(t, "user", req.GitUsername)
	assert.Equal(t, "tok", req.GitToken)
}

func TestConfig_GitJSONSurfaceIsWriteOnly(t *testing.T) {
	cfg := &Config{Provider: ProviderGit, RepoURL: "https://example.com/repo.git", GitCredentialConfigured: true}
	raw, err := json.Marshal(cfg)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"repo_url":"https://example.com/repo.git"`)
	assert.Contains(t, string(raw), `"git_credential_configured":true`)
	assert.NotContains(t, string(raw), "git_token")
	assert.NotContains(t, string(raw), "git_username")
}
