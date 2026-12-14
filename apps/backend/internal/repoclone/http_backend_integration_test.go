package repoclone

import (
	"context"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

func TestSmartHTTPCloneAndFetchThroughManagedCredential(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	projectRoot := t.TempDir()
	source := filepath.Join(projectRoot, "source")
	runHTTPBackendGit(t, gitPath, "init", "--initial-branch=main", source)
	runHTTPBackendGit(t, gitPath, "-C", source, "config", "user.email", "e2e@example.test")
	runHTTPBackendGit(t, gitPath, "-C", source, "config", "user.name", "E2E")
	if err := os.WriteFile(filepath.Join(source, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	runHTTPBackendGit(t, gitPath, "-C", source, "add", "README.md")
	runHTTPBackendGit(t, gitPath, "-C", source, "commit", "-m", "initial")

	bare := filepath.Join(projectRoot, "team", "widgets.git")
	if err := os.MkdirAll(filepath.Dir(bare), 0o755); err != nil {
		t.Fatalf("create bare parent: %v", err)
	}
	runHTTPBackendGit(t, gitPath, "clone", "--bare", source, bare)

	backend := &cgi.Handler{
		Path: gitPath,
		Args: []string{"http-backend"},
		Env: []string{
			"GIT_PROJECT_ROOT=" + projectRoot,
			"GIT_HTTP_EXPORT_ALL=1",
		},
	}
	var authenticatedRequests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, ok := r.BasicAuth()
		if !ok || username != "oauth2" || password != "token" {
			w.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		authenticatedRequests.Add(1)
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	cloneURL := server.URL + "/team/widgets.git"

	cloner := NewCloner(Config{BasePath: t.TempDir()}, ProtocolHTTPS, "", logger.Default())
	cloner.SetGitCredentialProvider(staticGitCredentialProvider{})
	cloner.SetPluginInsecureHTTPPolicy(func(provider string) bool { return provider == "forgejo" })
	request := GitCredentialRequest{
		WorkspaceID: "workspace-1", RepositoryID: "repository-1", Provider: "forgejo",
		ProviderHost: server.URL, CloneURL: cloneURL, Owner: "team", Name: "widgets",
		ProviderRepositoryID: "repo-1",
	}
	repositoryPath, err := cloner.EnsureWorkspaceClonedWithCredentialRequest(
		context.Background(), request, "", "",
	)
	if err != nil {
		t.Fatalf("EnsureWorkspaceClonedWithCredentialRequest() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(repositoryPath, "README.md")); err != nil {
		t.Fatalf("clone did not contain README: %v", err)
	}
	cloneRequests := authenticatedRequests.Load()
	if cloneRequests == 0 {
		t.Fatal("clone succeeded without authenticated HTTP requests")
	}

	// A second commit proves strict refresh fetches over the same HTTP origin.
	if err := os.WriteFile(filepath.Join(source, "second.txt"), []byte("second\n"), 0o644); err != nil {
		t.Fatalf("write second file: %v", err)
	}
	runHTTPBackendGit(t, gitPath, "-C", source, "add", "second.txt")
	runHTTPBackendGit(t, gitPath, "-C", source, "commit", "-m", "second")
	wantCommit := runHTTPBackendGitOutput(t, gitPath, "-C", source, "rev-parse", "HEAD")
	runHTTPBackendGit(t, gitPath, "--git-dir="+bare, "fetch", source, "main:main")

	if err := cloner.RefreshWorkspaceRepositoryWithCredentialRequest(
		context.Background(), request, repositoryPath, "", "",
	); err != nil {
		t.Fatalf("RefreshWorkspaceRepositoryWithCredentialRequest() error = %v", err)
	}
	gotCommit := runHTTPBackendGitOutput(t, gitPath, "-C", repositoryPath, "rev-parse", "origin/main")
	if gotCommit != wantCommit {
		t.Fatalf("fetched origin/main = %q, want %q", gotCommit, wantCommit)
	}
	if authenticatedRequests.Load() <= cloneRequests {
		t.Fatal("fetch succeeded without a new authenticated HTTP request")
	}

	cloner.SetPluginInsecureHTTPPolicy(func(string) bool { return false })
	if err := cloner.RefreshWorkspaceRepositoryWithCredentialRequest(
		context.Background(), request, repositoryPath, "", "",
	); err == nil {
		t.Fatal("refresh succeeded after the HTTP opt-in was disabled")
	}
}

func runHTTPBackendGit(t *testing.T, gitPath string, args ...string) {
	t.Helper()
	_ = runHTTPBackendGitOutput(t, gitPath, args...)
}

func runHTTPBackendGitOutput(t *testing.T, gitPath string, args ...string) string {
	t.Helper()
	command := exec.Command(gitPath, args...)
	command.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_TERMINAL_PROMPT=0",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}
