package repoclone

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/devcontainer"
	"github.com/kandev/kandev/internal/common/logger"
)

func TestRefreshDownloadsTheFilesOfABranch(t *testing.T) {
	origin, firstBlob, _, allowed := checkoutOptionsGitServer(t)
	t.Setenv("GIT_SSL_NO_VERIFY", "true")
	cloner := NewCloner(Config{BasePath: t.TempDir()}, ProtocolHTTPS, "", logger.Default())
	cloner.SetGitCredentialProvider(&recordingCredentialProvider{password: "fixture-token"})
	request := GitCredentialRequest{
		WorkspaceID: "workspace", Provider: "github", ProviderHost: origin,
		CloneURL: origin + "/repo.git", Owner: "acme", Name: "repo",
	}
	if err := json.Unmarshal([]byte(`{"checkout_options":{"version":1,"download_mode":"on_demand"}}`), &request); err != nil {
		t.Fatal(err)
	}
	path, err := cloner.EnsureWorkspaceClonedWithCredentialRequest(t.Context(), request, "", "")
	if err != nil {
		t.Fatal(err)
	}

	// A commit that the clone does not know yet.
	work := t.TempDir()
	authenticated := "http." + origin + ".extraHeader=Authorization: Basic eDpmaXh0dXJlLXRva2Vu"
	checkoutOptionsGit(t, work, "-c", authenticated, "clone", origin+"/repo.git", ".")
	if err := os.WriteFile(filepath.Join(work, ".devcontainer.json"), []byte(`{"image":"debian:12"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	checkoutOptionsGit(t, work, "add", ".")
	checkoutOptionsGit(t, work, "-c", "user.name=F", "-c", "user.email=f@example.test", "-c", "commit.gpgsign=false", "commit", "-m", "x")
	checkoutOptionsGit(t, work, "-c", authenticated, "push", "origin", "main")

	request.FilesOfBranch = "main"
	if _, err := cloner.RefreshWorkspaceRepositoryWithCredentialRequestAndState(t.Context(), request, path, "", ""); err != nil {
		t.Fatal(err)
	}
	allowed.Store(false) // nothing may reach the server from here on
	source, err := devcontainer.OpenSource(t.Context(), path, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Config(t.Context()); err != nil {
		t.Fatalf("the configuration is not in the clone: %v", err)
	}
	objects := checkoutOptionsGit(t, path, "cat-file", "--batch-all-objects", "--batch-check=%(objectname)")
	if strings.Contains(objects, firstBlob) {
		t.Fatal("the refresh downloaded a file that only an older commit has")
	}
}
