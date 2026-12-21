package reposync

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/gitlab"
)

var errTestInvalid = errors.New("invalid test source")

func TestTargetNormalizeUsesCallerDefaultPathAndSentinel(t *testing.T) {
	target := Target{RepoOwner: " acme ", RepoName: "eng", Path: "/"}
	require.NoError(t, target.Normalize(".kandev/prompts", errTestInvalid))
	assert.Equal(t, ProviderGitHub, target.Provider)
	assert.Equal(t, "acme", target.RepoOwner)
	assert.Equal(t, ".kandev/prompts", target.Path)
	assert.Equal(t, DefaultBranch, target.Branch)
	assert.Equal(t, DefaultIntervalSeconds, target.IntervalSeconds)

	bad := Target{Provider: ProviderGitLab, ProjectPath: "single"}
	assert.ErrorIs(t, bad.Normalize(".kandev/prompts", errTestInvalid), errTestInvalid)
}

type fakeGitHub struct {
	GitHubClientProvider
	entries []github.RepoContentEntry
	files   map[string][]byte
	listed  string
}

func (f *fakeGitHub) ListRepoDirectoryForWorkspace(_ context.Context, _, _, _, path, _ string) ([]github.RepoContentEntry, error) {
	f.listed = path
	return f.entries, nil
}

func (f *fakeGitHub) GetRepoFileContentForWorkspace(_ context.Context, _, _, _, path, _ string) ([]byte, error) {
	return f.files[path], nil
}

func TestReaderListsAndReadsGitHub(t *testing.T) {
	gh := &fakeGitHub{
		entries: []github.RepoContentEntry{{Name: "a.md", Path: "p/a.md", Type: "file"}, {Name: "sub", Path: "p/sub", Type: "dir"}},
		files:   map[string][]byte{"p/a.md": []byte("hello")},
	}
	reader := Reader{GitHub: gh}
	src := Source{Provider: ProviderGitHub, RepoOwner: "o", RepoName: "r", Branch: "main", Path: "p"}
	entries, err := reader.List(context.Background(), src)
	require.NoError(t, err)
	assert.Equal(t, "p", gh.listed)
	assert.Equal(t, []Entry{{Name: "a.md", Path: "p/a.md", IsFile: true}, {Name: "sub", Path: "p/sub", IsDir: true}}, entries)
	get, err := reader.Getter(src)
	require.NoError(t, err)
	content, err := get(context.Background(), "p/a.md")
	require.NoError(t, err)
	assert.Equal(t, "hello", string(content))
}

func TestReaderWithoutClientReportsNotConfigured(t *testing.T) {
	reader := Reader{}
	_, err := reader.List(context.Background(), Source{Provider: ProviderGitHub})
	assert.ErrorIs(t, err, ErrGitHubClientNotConfigured)
	_, err = reader.List(context.Background(), Source{Provider: ProviderGitLab})
	assert.ErrorIs(t, err, ErrGitLabClientNotConfigured)
	_, err = reader.Getter(Source{Provider: ProviderGitLab})
	assert.ErrorIs(t, err, ErrGitLabClientNotConfigured)
}

type fakeGitLab struct {
	GitLabClientProvider
	entries []gitlab.RepoTreeEntry
}

func (f *fakeGitLab) ListRepoTreeForWorkspace(context.Context, string, string, string, string) ([]gitlab.RepoTreeEntry, error) {
	return f.entries, nil
}

func TestReaderMapsGitLabTreeEntries(t *testing.T) {
	reader := Reader{GitLab: &fakeGitLab{entries: []gitlab.RepoTreeEntry{
		{Name: "a.md", Path: "p/a.md", Type: gitlab.TreeEntryTypeBlob},
		{Name: "sub", Path: "p/sub", Type: gitlab.TreeEntryTypeTree},
	}}}
	entries, err := reader.List(context.Background(), Source{Provider: ProviderGitLab, ProjectPath: "g/p", Path: "p"})
	require.NoError(t, err)
	assert.Equal(t, []Entry{{Name: "a.md", Path: "p/a.md", IsFile: true}, {Name: "sub", Path: "p/sub", IsDir: true}}, entries)
}

func TestTargetNormalizeGitAcceptsHTTPSAndSSHURLs(t *testing.T) {
	for _, raw := range []string{
		"https://dev.azure.com/acme/p/_git/repo",
		"https://example.com/org/repo.git",
		"ssh://git@ssh.dev.azure.com:22/v3/org/proj/_git/repo",
		"ssh://git@github.com/org/repo.git",
		"git@github.com:org/repo.git",
	} {
		target := Target{Provider: ProviderGit, RepoURL: " " + raw + " ", GitHubHost: "https://github.com"}
		require.NoError(t, target.Normalize(".kandev/workflows", errTestInvalid), raw)
		assert.Equal(t, raw, target.RepoURL, raw)
		assert.Empty(t, target.GitHubHost, raw)
		assert.Equal(t, DefaultBranch, target.Branch, raw)
	}
}

func TestTargetNormalizeGitRejectsInvalidURLsAndMixedCoordinates(t *testing.T) {
	for _, raw := range []string{
		"", "   ",
		"http://example.com/repo",
		"git://example.com/repo",
		"file:///tmp/repo",
		"ftp://example.com/repo",
		"https://user:pass@example.com/repo",
		"https://user@example.com/repo",
		"ssh://user:pass@example.com/repo",
		"https://exa mple.com/repo",
	} {
		target := Target{Provider: ProviderGit, RepoURL: raw}
		assert.ErrorIs(t, target.Normalize(".kandev/workflows", errTestInvalid), errTestInvalid, raw)
	}
	for _, mixed := range []Target{
		{Provider: ProviderGit, RepoURL: "https://example.com/r", RepoOwner: "o"},
		{Provider: ProviderGit, RepoURL: "https://example.com/r", RepoName: "n"},
		{Provider: ProviderGit, RepoURL: "https://example.com/r", ProjectPath: "g/p"},
	} {
		assert.ErrorIs(t, mixed.Normalize(".kandev/workflows", errTestInvalid), errTestInvalid)
	}
}

// A provider switch must leave no stale clone URL behind: repo_url belongs to
// the git provider only, so normalizing a github/gitlab target clears it.
func TestTargetNormalizeClearsRepoURLForOtherProviders(t *testing.T) {
	githubTarget := Target{Provider: ProviderGitHub, RepoOwner: "acme", RepoName: "flows", RepoURL: "https://example.com/repo.git"}
	require.NoError(t, githubTarget.Normalize(".kandev/workflows", errTestInvalid))
	assert.Empty(t, githubTarget.RepoURL)

	gitlabTarget := Target{Provider: ProviderGitLab, ProjectPath: "acme/team/project", RepoURL: "ssh://git@example.org/repo.git"}
	require.NoError(t, gitlabTarget.Normalize(".kandev/workflows", errTestInvalid))
	assert.Empty(t, gitlabTarget.RepoURL)
}

type fakeGitSource struct {
	entries  []Entry
	files    map[string][]byte
	lastSrc  Source
	lastPath string
}

func (f *fakeGitSource) ListGitSource(_ context.Context, src Source) ([]Entry, error) {
	f.lastSrc = src
	return f.entries, nil
}

func (f *fakeGitSource) GetGitSourceFile(_ context.Context, _ Source, path string) ([]byte, error) {
	f.lastPath = path
	return f.files[path], nil
}

func TestReaderDispatchesGitSource(t *testing.T) {
	git := &fakeGitSource{
		entries: []Entry{{Name: "a.md", Path: "p/a.md", IsFile: true}, {Name: "sub", Path: "p/sub", IsDir: true}},
		files:   map[string][]byte{"p/a.md": []byte("hello")},
	}
	reader := Reader{Git: git}
	src := Source{Provider: ProviderGit, RepoURL: "https://example.com/o/r.git", Branch: "main", Path: "p"}
	entries, err := reader.List(context.Background(), src)
	require.NoError(t, err)
	assert.Equal(t, src, git.lastSrc)
	assert.Equal(t, []Entry{{Name: "a.md", Path: "p/a.md", IsFile: true}, {Name: "sub", Path: "p/sub", IsDir: true}}, entries)
	get, err := reader.Getter(src)
	require.NoError(t, err)
	content, err := get(context.Background(), "p/a.md")
	require.NoError(t, err)
	assert.Equal(t, "hello", string(content))
	assert.Equal(t, "p/a.md", git.lastPath)
}

func TestReaderWithoutGitProviderReportsNotConfigured(t *testing.T) {
	reader := Reader{}
	_, err := reader.List(context.Background(), Source{Provider: ProviderGit})
	assert.ErrorIs(t, err, ErrGitSourceNotConfigured)
	_, err = reader.Getter(Source{Provider: ProviderGit})
	assert.ErrorIs(t, err, ErrGitSourceNotConfigured)
}

func TestIsFileTooLargeRecognizesGitSourceSizeError(t *testing.T) {
	assert.True(t, IsFileTooLarge(fmt.Errorf("read: %w", ErrGitSourceFileTooLarge)))
	assert.False(t, IsFileTooLarge(errors.New("other")))
}
