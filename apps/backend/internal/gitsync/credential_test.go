package gitsync

import (
	"context"
	"errors"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/reposync"
)

// TestGitCredentialHelperReadsFromChildEnvironment proves the injected helper
// receives the credential through the child environment only: the helper
// command itself is static and the token travels in its own env entry.
func TestGitCredentialHelperReadsFromChildEnvironment(t *testing.T) {
	t.Parallel()
	env := gitEnvironment(&Credential{Username: "fixture", Token: "fixture-token"})
	cmd := exec.Command("git", "credential", "fill")
	cmd.Env = env
	cmd.Stdin = strings.NewReader("protocol=https\nhost=example.com\n\n")
	out, err := cmd.Output()
	require.NoError(t, err)
	assert.Contains(t, string(out), "username=fixture")
	assert.Contains(t, string(out), "password=fixture-token")
}

// httpGitServer serves the fixture origin over smart HTTP, optionally
// requiring the fixture basic-auth credential, mirroring a private HTTPS repo.
func httpGitServer(t *testing.T, origin string, requireAuth bool) string {
	t.Helper()
	git, err := exec.LookPath("git")
	require.NoError(t, err)
	backend := &cgi.Handler{
		Path: git,
		Args: []string{"http-backend"},
		Env:  []string{"GIT_PROJECT_ROOT=" + filepath.Dir(origin), "GIT_HTTP_EXPORT_ALL=1"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requireAuth {
			user, password, ok := r.BasicAuth()
			if !ok || user != "fixture" || password != "fixture-token" {
				w.Header().Set("WWW-Authenticate", `Basic realm="gitsync"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	return server.URL + "/" + filepath.Base(origin)
}

func TestGitSourceAuthenticatedHTTPSFetch(t *testing.T) {
	t.Parallel()
	_, origin := newGitSourceFixture(t)
	url := httpGitServer(t, origin, true)
	client := NewClient(t.TempDir())
	client.SetCredentialLookup(func(context.Context, reposync.Source) (Credential, bool) {
		return Credential{Username: "fixture", Token: "fixture-token"}, true
	})
	src := gitSource(url, "main", "p")
	entries, err := client.ListGitSource(context.Background(), src)
	require.NoError(t, err)
	assert.Contains(t, entries, reposync.Entry{Name: "a.md", Path: "p/a.md", IsFile: true})
	content, err := client.GetGitSourceFile(context.Background(), src, "p/a.md")
	require.NoError(t, err)
	assert.Equal(t, "alpha", string(content))
}

func TestGitSourceHTTPSWithoutCredentialRequiresAuth(t *testing.T) {
	t.Parallel()
	_, origin := newGitSourceFixture(t)
	url := httpGitServer(t, origin, true)
	client := NewClient(t.TempDir())
	_, err := client.ListGitSource(context.Background(), gitSource(url, "main", "p"))
	require.Error(t, err)
	assert.ErrorIs(t, err, reposync.ErrGitSourceAuthRequired)
}

// TestCredentialForNeverConsultsLookupForSSH proves AC-004.4 at the seam:
// an SSH source authenticates with the host identity and never applies the
// configured HTTPS credential — the lookup is not even consulted.
func TestCredentialForNeverConsultsLookupForSSH(t *testing.T) {
	t.Parallel()
	consulted := false
	client := NewClient(t.TempDir())
	client.SetCredentialLookup(func(context.Context, reposync.Source) (Credential, bool) {
		consulted = true
		return Credential{Username: "fixture", Token: "fixture-token"}, true
	})

	for _, raw := range []string{"ssh://git@example.com/repo.git", "git@example.com:repo.git"} {
		assert.Nil(t, client.credentialFor(context.Background(), gitSource(raw, "main", "p")), raw)
	}
	assert.False(t, consulted)

	cred := client.credentialFor(context.Background(), gitSource("https://example.com/repo.git", "main", "p"))
	require.NotNil(t, cred)
	assert.True(t, consulted)
	assert.Equal(t, "fixture", cred.Username)
}

// TestGitSourceErrorOutputIsScrubbed proves credential material never escapes
// through a returned error: the token and any userinfo in git output are
// redacted before the error reaches the caller.
func TestGitSourceErrorOutputIsScrubbed(t *testing.T) {
	t.Parallel()
	const token = "fixture-secret-token"
	client := NewClient(t.TempDir())
	client.SetCredentialLookup(func(context.Context, reposync.Source) (Credential, bool) {
		return Credential{Username: "fixture", Token: token}, true
	})
	client.exec = func(_ context.Context, _ string, _ *Credential, _ ...string) (string, error) {
		return "fatal: unable to access 'https://fixture:" + token + "@example.com/repo/': " +
				"Authentication failed; password=" + token,
			errors.New("exit status 128")
	}
	_, err := client.ListGitSource(context.Background(),
		gitSource("https://example.com/repo", "main", "p"))
	require.Error(t, err)
	assert.ErrorIs(t, err, reposync.ErrGitSourceAuthDenied)
	assert.NotContains(t, err.Error(), token)
	assert.NotContains(t, err.Error(), "fixture:"+token)
}
