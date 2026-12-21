package gitsync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/reposync"
)

func gitSource(url, branch, path string) reposync.Source {
	return reposync.Source{
		Provider: reposync.ProviderGit,
		RepoURL:  url,
		Branch:   branch,
		Path:     path,
	}
}

// fixtureGit runs one git command for a test fixture with an isolated
// environment, mirroring the clean environment production fetches use.
func fixtureGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
	}
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
}

func writeFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func commitFixture(t *testing.T, origin, relPath, content string) {
	t.Helper()
	writeFixtureFile(t, filepath.Join(origin, relPath), content)
	fixtureGit(t, origin, "add", "-A")
	fixtureGit(t, origin, "-c", "user.name=fixture", "-c", "user.email=fixture@kandev.test",
		"commit", "-m", "update "+relPath)
}

// newGitSourceFixture builds a repository with a configured directory, an
// excluded sibling directory, and a root file, and returns its file:// URL
// together with the origin directory for further commits.
func newGitSourceFixture(t *testing.T) (string, string) {
	t.Helper()
	origin := filepath.Join(t.TempDir(), "origin")
	writeFixtureFile(t, filepath.Join(origin, "p", "a.md"), "alpha")
	writeFixtureFile(t, filepath.Join(origin, "p", "sub", "b.md"), "beta")
	writeFixtureFile(t, filepath.Join(origin, "other", "o.md"), "other-file")
	writeFixtureFile(t, filepath.Join(origin, "root.txt"), "root")
	fixtureGit(t, origin, "init", "-b", "main")
	fixtureGit(t, origin, "add", "-A")
	fixtureGit(t, origin, "-c", "user.name=fixture", "-c", "user.email=fixture@kandev.test",
		"commit", "-m", "init")
	return "file://" + filepath.ToSlash(origin), origin
}

func TestGitSourceListAndGet(t *testing.T) {
	t.Parallel()
	url, _ := newGitSourceFixture(t)
	client := NewClient(t.TempDir())
	src := gitSource(url, "main", "p")
	entries, err := client.ListGitSource(context.Background(), src)
	require.NoError(t, err)
	assert.Equal(t, []reposync.Entry{
		{Name: "a.md", Path: "p/a.md", IsFile: true},
		{Name: "sub", Path: "p/sub", IsDir: true},
	}, entries)
	content, err := client.GetGitSourceFile(context.Background(), src, "p/a.md")
	require.NoError(t, err)
	assert.Equal(t, "alpha", string(content))
	nested, err := client.GetGitSourceFile(context.Background(), src, "p/sub/b.md")
	require.NoError(t, err)
	assert.Equal(t, "beta", string(nested))
}

func TestGitSourceGetSelfHealsMissingCache(t *testing.T) {
	t.Parallel()
	url, _ := newGitSourceFixture(t)
	client := NewClient(t.TempDir())
	src := gitSource(url, "main", "p")
	content, err := client.GetGitSourceFile(context.Background(), src, "p/a.md")
	require.NoError(t, err)
	assert.Equal(t, "alpha", string(content))
}

func TestGitSourceRefreshPicksUpUpstreamCommit(t *testing.T) {
	t.Parallel()
	url, origin := newGitSourceFixture(t)
	client := NewClient(t.TempDir())
	src := gitSource(url, "main", "p")
	_, err := client.ListGitSource(context.Background(), src)
	require.NoError(t, err)
	commitFixture(t, origin, "p/c.md", "gamma")
	entries, err := client.ListGitSource(context.Background(), src)
	require.NoError(t, err)
	assert.Contains(t, entries, reposync.Entry{Name: "c.md", Path: "p/c.md", IsFile: true})
	content, err := client.GetGitSourceFile(context.Background(), src, "p/c.md")
	require.NoError(t, err)
	assert.Equal(t, "gamma", string(content))
}

func TestGitSourceBranchSwitchReusesCache(t *testing.T) {
	t.Parallel()
	url, origin := newGitSourceFixture(t)
	fixtureGit(t, origin, "branch", "dev")
	fixtureGit(t, origin, "checkout", "-q", "dev")
	commitFixture(t, origin, "p/dev-only.md", "dev")
	client := NewClient(t.TempDir())
	_, err := client.ListGitSource(context.Background(), gitSource(url, "main", "p"))
	require.NoError(t, err)
	entries, err := client.ListGitSource(context.Background(), gitSource(url, "dev", "p"))
	require.NoError(t, err)
	assert.Contains(t, entries, reposync.Entry{Name: "dev-only.md", Path: "p/dev-only.md", IsFile: true})
}

func TestGitSourceMissingBranchIsClassified(t *testing.T) {
	t.Parallel()
	url, _ := newGitSourceFixture(t)
	client := NewClient(t.TempDir())
	_, err := client.ListGitSource(context.Background(), gitSource(url, "no-such-branch", "p"))
	require.Error(t, err)
	assert.ErrorIs(t, err, reposync.ErrGitSourceNotFound)
}

func TestGitSourceMissingRepositoryIsClassified(t *testing.T) {
	t.Parallel()
	client := NewClient(t.TempDir())
	_, err := client.ListGitSource(context.Background(),
		gitSource("file:///nonexistent-kandev-gitsync-repo", "main", "p"))
	require.Error(t, err)
	assert.ErrorIs(t, err, reposync.ErrGitSourceNotFound)
}

func TestGitSourceMissingDirectoryIsClassified(t *testing.T) {
	t.Parallel()
	url, _ := newGitSourceFixture(t)
	client := NewClient(t.TempDir())
	_, err := client.ListGitSource(context.Background(), gitSource(url, "main", "no-such-dir"))
	require.Error(t, err)
	assert.ErrorIs(t, err, reposync.ErrGitSourceDirectoryMissing)
}

func TestGitSourceFileTooLarge(t *testing.T) {
	t.Parallel()
	url, origin := newGitSourceFixture(t)
	commitFixture(t, origin, "p/big.bin", string(make([]byte, (2<<20)+1)))
	commitFixture(t, origin, "p/edge.bin", string(make([]byte, 1<<20)))
	client := NewClient(t.TempDir())
	src := gitSource(url, "main", "p")
	_, err := client.GetGitSourceFile(context.Background(), src, "p/big.bin")
	require.Error(t, err)
	assert.ErrorIs(t, err, reposync.ErrGitSourceFileTooLarge)
	assert.True(t, reposync.IsFileTooLarge(err))
	content, err := client.GetGitSourceFile(context.Background(), src, "p/edge.bin")
	require.NoError(t, err)
	assert.Len(t, content, 1<<20)
}

func TestGitSourceCorruptedCacheReclones(t *testing.T) {
	t.Parallel()
	url, _ := newGitSourceFixture(t)
	client := NewClient(t.TempDir())
	src := gitSource(url, "main", "p")
	dir := client.cacheDir(src.RepoURL)
	_, err := client.ListGitSource(context.Background(), src)
	require.NoError(t, err)

	require.NoError(t, os.RemoveAll(filepath.Join(dir, ".git")))
	entries, err := client.ListGitSource(context.Background(), src)
	require.NoError(t, err)
	assert.NotEmpty(t, entries)

	require.NoError(t, os.Remove(filepath.Join(dir, "p", "a.md")))
	_, err = client.ListGitSource(context.Background(), src)
	require.NoError(t, err)
	content, err := client.GetGitSourceFile(context.Background(), src, "p/a.md")
	require.NoError(t, err)
	assert.Equal(t, "alpha", string(content))
}

func TestGitSourceRemoveCache(t *testing.T) {
	t.Parallel()
	url, _ := newGitSourceFixture(t)
	client := NewClient(t.TempDir())
	src := gitSource(url, "main", "p")
	_, err := client.ListGitSource(context.Background(), src)
	require.NoError(t, err)
	dir := client.cacheDir(src.RepoURL)
	require.NoError(t, client.RemoveCache(src))
	_, err = os.Stat(dir)
	assert.True(t, os.IsNotExist(err))
	entries, err := client.ListGitSource(context.Background(), src)
	require.NoError(t, err)
	assert.NotEmpty(t, entries)
}

func TestGitSourceConcurrentListAndGet(t *testing.T) {
	t.Parallel()
	url, _ := newGitSourceFixture(t)
	client := NewClient(t.TempDir())
	src := gitSource(url, "main", "p")
	const workers = 8
	errs := make(chan error, workers*2)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			entries, err := client.ListGitSource(context.Background(), src)
			if err != nil {
				errs <- err
				return
			}
			if len(entries) == 0 {
				errs <- errors.New("empty listing")
				return
			}
			content, err := client.GetGitSourceFile(context.Background(), src, "p/a.md")
			if err != nil {
				errs <- err
				return
			}
			if string(content) != "alpha" {
				errs <- fmt.Errorf("content = %q, want alpha", content)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
}

// TestGitSourceCloneFallsBackWithoutFilter proves the partial-clone filter is
// dropped when a server rejects it: the first clone carries --filter=blob:none,
// the retry does not, and the failed clone leaves no partial directory.
func TestGitSourceCloneFallsBackWithoutFilter(t *testing.T) {
	t.Parallel()
	url, _ := newGitSourceFixture(t)
	client := NewClient(t.TempDir())
	var calls [][]string
	cloneCalls := 0
	client.exec = func(_ context.Context, _ string, _ *Credential, args ...string) (string, error) {
		calls = append(calls, args)
		if len(args) > 0 && args[0] == "clone" {
			cloneCalls++
			if cloneCalls == 1 {
				// Simulate a server that rejects partial-clone filters after
				// the clone already started creating the target directory.
				// The diagnostic rides in the combined output, mirroring the
				// real runner's stderr capture.
				_ = os.MkdirAll(args[len(args)-1], 0o755)
				return "fatal: server does not support fetch filters", errors.New("exit status 128")
			}
			if _, err := os.Stat(args[len(args)-1]); err == nil {
				t.Errorf("partial clone directory survived the failed attempt")
			}
		}
		return "", nil
	}
	src := gitSource(url, "main", "p")
	_, err := client.ListGitSource(context.Background(), src)
	// The fake clone never populates files, so the run stops at the listing
	// with the directory-missing error; the clone retry itself is asserted
	// through the recorded calls.
	assert.ErrorIs(t, err, reposync.ErrGitSourceDirectoryMissing)

	var filtered, unfiltered [][]string
	for _, call := range calls {
		if len(call) == 0 || call[0] != "clone" {
			continue
		}
		if containsFlag(call, "--filter=blob:none") {
			filtered = append(filtered, call)
		} else {
			unfiltered = append(unfiltered, call)
		}
	}
	require.Len(t, filtered, 1)
	require.Len(t, unfiltered, 1)
	assert.Equal(t, url, filtered[0][len(filtered[0])-2])
	assert.Equal(t, url, unfiltered[0][len(unfiltered[0])-2])
}

func containsFlag(args []string, flag string) bool {
	for _, arg := range args {
		if arg == flag {
			return true
		}
	}
	return false
}

func TestGitSourceRejectsInvalidCoordinates(t *testing.T) {
	t.Parallel()
	client := NewClient(t.TempDir())
	var called bool
	client.exec = func(_ context.Context, _ string, _ *Credential, _ ...string) (string, error) {
		called = true
		return "", nil
	}
	ctx := context.Background()
	_, err := client.ListGitSource(ctx, reposync.Source{
		Provider: reposync.ProviderGit, RepoURL: "https://example.com/r.git",
		Branch: "bad..ref", Path: "p",
	})
	assert.Error(t, err)
	_, err = client.ListGitSource(ctx, reposync.Source{
		Provider: reposync.ProviderGit, RepoURL: "https://example.com/r.git",
		Branch: "main", Path: "../escape",
	})
	assert.Error(t, err)
	_, err = client.GetGitSourceFile(ctx, reposync.Source{
		Provider: reposync.ProviderGit, RepoURL: "https://example.com/r.git",
		Branch: "main", Path: "p",
	}, "../escape")
	assert.Error(t, err)
	assert.False(t, called)
}
