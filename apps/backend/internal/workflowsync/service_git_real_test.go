package workflowsync

import (
	"context"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/gitsync"
)

// realGit runs one git command for the end-to-end fixture with an isolated
// environment, mirroring the clean environment production fetches use.
func realGit(t *testing.T, dir string, args ...string) {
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

// httpsGitServer serves origin over smart HTTP behind TLS, mirroring a private
// HTTPS repository. The self-signed certificate is accepted by the test only
// because the caller disables verification for the local fixture.
func httpsGitServer(t *testing.T, origin string) string {
	t.Helper()
	git, err := exec.LookPath("git")
	require.NoError(t, err)
	backend := &cgi.Handler{
		Path: git,
		Args: []string{"http-backend"},
		Env: []string{
			"GIT_PROJECT_ROOT=" + filepath.Dir(origin),
			"GIT_HTTP_EXPORT_ALL=1",
		},
	}
	server := httptest.NewTLSServer(http.HandlerFunc(backend.ServeHTTP))
	t.Cleanup(server.Close)
	return server.URL + "/" + filepath.Base(origin)
}

// TestSyncWorkspace_GitProvider_RealHTTPSRepository is the end-to-end proof
// that the generic git source ingests an actual repository over the protocol
// the product allows: it serves a real local repo through git's smart HTTP
// backend over TLS, wires the real gitsync.Client (real clone/fetch) into the
// real workflowsync.Service, and asserts a committed workflow is listed,
// fetched, parsed, and handed to the applier. Only the final apply step is
// doubled; everything upstream of it is real.
func TestSyncWorkspace_GitProvider_RealHTTPSRepository(t *testing.T) {
	// The fixture server uses a self-signed certificate; the local-only fetch
	// skips verification so the real git client can reach it.
	t.Setenv("GIT_SSL_NO_VERIFY", "1")

	// 1. A real local repository holding one workflow under .kandev/workflows.
	origin := filepath.Join(t.TempDir(), "origin")
	require.NoError(t, os.MkdirAll(filepath.Join(origin, DefaultPath), 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(origin, DefaultPath, "dev.yml"), []byte(validExportYAML), 0o644))
	realGit(t, origin, "init", "-b", "main")
	realGit(t, origin, "add", "-A")
	realGit(t, origin, "-c", "user.name=fixture", "-c", "user.email=fixture@kandev.test",
		"commit", "-m", "add dev workflow")

	// 2. Serve it over real smart HTTP + TLS.
	repoURL := httpsGitServer(t, origin)

	// 3. Real git client + real service; only the applier is doubled.
	store := setupTestStore(t)
	applier := &fakeApplier{}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	require.NoError(t, err)
	cacheDir := filepath.Join(t.TempDir(), "git-sync-cache")
	require.NoError(t, os.MkdirAll(cacheDir, 0o755))
	gitClient := gitsync.NewClient(cacheDir)
	svc := NewService(store, nil, nil, gitClient, applier, log)

	// 4. Point the workspace at the HTTPS repository.
	_, err = svc.SetConfigForWorkspace(context.Background(), "ws-real", &SetConfigRequest{
		Provider: ProviderGit,
		RepoURL:  repoURL,
	})
	require.NoError(t, err)

	// 5. Sync: the workflow must arrive at the applier, parsed.
	result, err := svc.SyncWorkspace(context.Background(), "ws-real")
	require.NoError(t, err)
	assert.NotNil(t, result)
	require.Equal(t, 1, applier.callCount())

	applied := applier.calls[0]
	require.Len(t, applied, 1)
	assert.Equal(t, DefaultPath+"/dev.yml", applied[0].Path)
	require.NotNil(t, applied[0].Export, "workflow export must parse from the real repo")
	require.Len(t, applied[0].Export.Workflows, 1)
	assert.Equal(t, "Dev Flow", applied[0].Export.Workflows[0].Name)

	cfg, err := svc.GetConfigForWorkspace(context.Background(), "ws-real")
	require.NoError(t, err)
	assert.True(t, cfg.LastOk)
}
