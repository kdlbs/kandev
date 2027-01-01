package syncclone

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/reposync"
)

// fixtureRepo creates a local git repository with an initial commit and
// returns its path. The git config is isolated from the developer's global
// config so fixture and fetch behavior are deterministic.
func fixtureRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	dir := t.TempDir()
	git(t, dir, "init", "-b", "main", dir)
	writeFixtureFile(t, dir, ".kandev/workflows/alpha.yml", "name: alpha\n")
	commitFixture(t, dir, "init")
	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
}

func writeFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
}

func commitFixture(t *testing.T, repo, message string) {
	t.Helper()
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-m", message)
}

func fileRemoteURL(dir string) string {
	slash := filepath.ToSlash(dir)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return (&url.URL{Scheme: "file", Path: slash}).String()
}

func fixtureSource(repoDir string) reposync.Source {
	return reposync.Source{
		WorkspaceID: "ws-1", Provider: "azure_devops",
		GitRemote: fileRemoteURL(repoDir), Branch: "main", Path: ".kandev/workflows",
	}
}

func fakeCredential(t *testing.T) (*CredentialFunc, *[]string) {
	t.Helper()
	var calls []string
	var fn CredentialFunc = func(_ context.Context, providerID, workspaceID, host, path string) (string, string, error) {
		calls = append(calls, providerID+"|"+workspaceID+"|"+host+"|"+path)
		return "kandev", "test-secret", nil
	}
	return &fn, &calls
}

func TestFetchClonesAndReadsDefinitionFiles(t *testing.T) {
	repo := fixtureRepo(t)
	writeFixtureFile(t, repo, ".kandev/workflows/beta.yml", "name: beta\n")
	commitFixture(t, repo, "add beta")

	cred, calls := fakeCredential(t)
	fetcher := NewFetcher(Config{BaseDir: t.TempDir(), Credential: *cred, AllowLocalFile: true})
	files, err := fetcher.Fetch(context.Background(), fixtureSource(repo))
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.Equal(t, []string{".kandev/workflows/alpha.yml", ".kandev/workflows/beta.yml"},
		[]string{files[0].Path, files[1].Path})
	assert.Equal(t, "name: alpha\n", string(files[0].Content))
	require.Len(t, *calls, 1)
	// A file remote carries no host; the path is the remote's URL path.
	wantPath := mustParse(t, fixtureSource(repo).GitRemote).Path
	assert.Equal(t, "azure_devops|ws-1||"+wantPath, (*calls)[0])
}

func TestFetchRefreshesCachedClone(t *testing.T) {
	repo := fixtureRepo(t)
	cred, _ := fakeCredential(t)
	fetcher := NewFetcher(Config{BaseDir: t.TempDir(), Credential: *cred, AllowLocalFile: true})
	src := fixtureSource(repo)

	first, err := fetcher.Fetch(context.Background(), src)
	require.NoError(t, err)
	require.Len(t, first, 1)

	writeFixtureFile(t, repo, ".kandev/workflows/gamma.yml", "name: gamma\n")
	commitFixture(t, repo, "add gamma")

	second, err := fetcher.Fetch(context.Background(), src)
	require.NoError(t, err)
	require.Len(t, second, 2)
	assert.Equal(t, ".kandev/workflows/gamma.yml", second[1].Path)
	assert.Equal(t, "name: gamma\n", string(second[1].Content))
}

func TestFetchRecoversFromCorruptedCache(t *testing.T) {
	repo := fixtureRepo(t)
	cred, _ := fakeCredential(t)
	fetcher := NewFetcher(Config{BaseDir: t.TempDir(), Credential: *cred, AllowLocalFile: true})
	src := fixtureSource(repo)

	_, err := fetcher.Fetch(context.Background(), src)
	require.NoError(t, err)

	// Corrupt the cached checkout: a missing .git makes the cache unusable.
	dir := fetcher.cacheDir(src.WorkspaceID, src.Provider, mustParse(t, src.GitRemote))
	require.NoError(t, os.RemoveAll(filepath.Join(dir, ".git")))

	files, err := fetcher.Fetch(context.Background(), src)
	require.NoError(t, err)
	require.Len(t, files, 1)
}

func TestFetchMissingDirectoryFailsActionably(t *testing.T) {
	repo := fixtureRepo(t)
	cred, _ := fakeCredential(t)
	fetcher := NewFetcher(Config{BaseDir: t.TempDir(), Credential: *cred, AllowLocalFile: true})
	src := fixtureSource(repo)
	src.Path = ".kandev/missing"
	_, err := fetcher.Fetch(context.Background(), src)
	assert.ErrorIs(t, err, reposync.ErrSyncDirectoryNotFound)
}

// Git cannot store an empty directory, so an existing directory always
// carries at least a placeholder file. The fetch reports it as a present
// directory (the file set applies as-is); only a missing path is the
// ErrSyncDirectoryNotFound failure.
func TestFetchExistingDirectoryIsNotMissing(t *testing.T) {
	repo := fixtureRepo(t)
	cred, _ := fakeCredential(t)
	fetcher := NewFetcher(Config{BaseDir: t.TempDir(), Credential: *cred, AllowLocalFile: true})
	src := fixtureSource(repo)
	src.Path = ".kandev/empty"
	writeFixtureFile(t, repo, ".kandev/empty/.gitkeep", "")
	commitFixture(t, repo, "add directory placeholder")
	files, err := fetcher.Fetch(context.Background(), src)
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, ".kandev/empty/.gitkeep", files[0].Path)
}

func TestFetchMissingBranchFailsActionably(t *testing.T) {
	repo := fixtureRepo(t)
	cred, _ := fakeCredential(t)
	fetcher := NewFetcher(Config{BaseDir: t.TempDir(), Credential: *cred, AllowLocalFile: true})
	src := fixtureSource(repo)
	src.Branch = "does-not-exist"
	_, err := fetcher.Fetch(context.Background(), src)
	assert.ErrorIs(t, err, reposync.ErrBranchNotFound)
}

func TestFetchCredentialErrorPropagates(t *testing.T) {
	repo := fixtureRepo(t)
	fetcher := NewFetcher(Config{BaseDir: t.TempDir(), AllowLocalFile: true, Credential: func(context.Context, string, string, string, string) (string, string, error) {
		return "", "", reposync.ErrConnectionRequired
	}})
	_, err := fetcher.Fetch(context.Background(), fixtureSource(repo))
	assert.ErrorIs(t, err, reposync.ErrConnectionRequired)
}

func TestFetchRejectsRemoteWithCredentials(t *testing.T) {
	fetcher := NewFetcher(Config{BaseDir: t.TempDir(), Credential: func(context.Context, string, string, string, string) (string, string, error) {
		return "u", "p", nil
	}})
	src := fixtureSource("/ignored")
	src.GitRemote = "https://user:token@example.com/org/_git/repo"
	_, err := fetcher.Fetch(context.Background(), src)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "credentials")
}

// The credential never reaches the cache: no file under the clone cache
// contains the secret.
func TestFetchNeverPersistsCredential(t *testing.T) {
	repo := fixtureRepo(t)
	const secret = "s3cr3t-credential-value"
	fetcher := NewFetcher(Config{BaseDir: t.TempDir(), AllowLocalFile: true, Credential: func(context.Context, string, string, string, string) (string, string, error) {
		return "kandev", secret, nil
	}})
	src := fixtureSource(repo)
	_, err := fetcher.Fetch(context.Background(), src)
	require.NoError(t, err)

	dir := fetcher.cacheDir(src.WorkspaceID, src.Provider, mustParse(t, src.GitRemote))
	var leaked []string
	require.NoError(t, filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, readErr := os.ReadFile(p)
		if readErr == nil && strings.Contains(string(content), secret) {
			leaked = append(leaked, p)
		}
		return nil
	}))
	assert.Empty(t, leaked)
}

func TestFetchSkipsDirectoriesAndSymlinks(t *testing.T) {
	repo := fixtureRepo(t)
	writeFixtureFile(t, repo, ".kandev/workflows/sub/nested.yml", "nested\n")
	if err := os.Symlink("alpha.yml", filepath.Join(repo, ".kandev/workflows/link.yml")); err == nil {
		commitFixture(t, repo, "add subdir and symlink")
	} else {
		commitFixture(t, repo, "add subdir")
	}

	cred, _ := fakeCredential(t)
	fetcher := NewFetcher(Config{BaseDir: t.TempDir(), Credential: *cred, AllowLocalFile: true})
	files, err := fetcher.Fetch(context.Background(), fixtureSource(repo))
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, ".kandev/workflows/alpha.yml", files[0].Path)
}

func TestReadSourceFilesRejectsSymlinkedDirectory(t *testing.T) {
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret.md"), []byte("host secret"), 0o600))
	checkout := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(checkout, ".kandev"), 0o755))
	if err := os.Symlink(outside, filepath.Join(checkout, ".kandev/prompts")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := readSourceFiles(checkout, ".kandev/prompts")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "symlink")
}

func TestFetchRejectsLocalFileRemoteByDefault(t *testing.T) {
	cred, _ := fakeCredential(t)
	fetcher := NewFetcher(Config{BaseDir: t.TempDir(), Credential: *cred})
	_, err := fetcher.Fetch(context.Background(), fixtureSource(t.TempDir()))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "https")
}

func TestClassifySyncGitErrorIgnoresURLDigits(t *testing.T) {
	err := &syncGitError{
		args:   "clone https://example.com/project-4031/workflows-401.git",
		output: "fatal: couldn't find remote ref refs/heads/missing",
		err:    errors.New("exit status 128"),
	}
	assert.ErrorIs(t, classifySyncGitError(err), reposync.ErrBranchNotFound)
	assert.NotErrorIs(t, classifySyncGitError(err), reposync.ErrCredentialRejected)

	authErr := &syncGitError{
		args:   "clone https://example.com/org/repo.git",
		output: "fatal: unable to access 'https://example.com/org/repo.git/': The requested URL returned error: 403",
		err:    errors.New("exit status 128"),
	}
	assert.ErrorIs(t, classifySyncGitError(authErr), reposync.ErrCredentialRejected)
}

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := parseSyncRemote(raw, true)
	require.NoError(t, err)
	return parsed
}
