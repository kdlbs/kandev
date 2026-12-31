package lifecycle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestRequiredPrepareScriptPreservesExistingSSHCheckout(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	isolateGitEnv(t)
	root, origin, workspace := newSSHPrepareFixture(t)
	req := &ExecutorCreateRequest{TaskID: "task-1", Metadata: map[string]interface{}{
		"repository_clone_url":     origin,
		MetadataKeyBaseBranch:      "main",
		MetadataKeyWorktreeBranch:  "feature/task-1",
		MetadataKeyRepoSetupScript: "printf must-not-run > repo-setup-marker",
	}}
	executor := &SSHExecutor{}
	prepare, err := executor.resolvePrepareScript(req, workspace, "/remote/bin/agentctl")
	if err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("bash", "-e", "-c", prepare).CombinedOutput(); err != nil {
		t.Fatalf("initial prepare failed: %v\n%s", err, output)
	}
	if err := os.WriteFile(filepath.Join(workspace, "local.txt"), []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(workspace, "repo-setup-marker")); err != nil {
		t.Fatal(err)
	}
	runIn(t, workspace, "git", "add", "local.txt")
	runIn(t, workspace, "git", "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "local work")
	localHead := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "HEAD")))

	required, err := executor.resolveRequiredPrepareScript(req, workspace, "/remote/bin/agentctl", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, failingScript := range []struct {
		name   string
		script string
	}{
		{name: "failure before required steps", script: "exit 7\n" + required},
		{name: "failure after required steps", script: required + "\nexit 7"},
	} {
		cmd := exec.Command("bash", "-e", "-c", failingScript.script)
		cmd.Dir = root
		if output, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("%s unexpectedly passed: %s", failingScript.name, output)
		}
	}
	cmd := exec.Command("bash", "-e", "-c", required)
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("required prepare steps failed after retries: %v\n%s\nscript:\n%s", err, output, required)
	}
	if got := strings.TrimSpace(string(runIn(t, workspace, "git", "branch", "--show-current"))); got != "feature/task-1" {
		t.Fatalf("required steps changed branch to %q", got)
	}
	if got := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "HEAD"))); got != localHead {
		t.Fatalf("required steps changed local HEAD from %s to %s", localHead, got)
	}
	if got := strings.TrimSpace(string(runIn(t, workspace, "cat", "local.txt"))); got != "local" {
		t.Fatalf("required steps lost local file: %q", got)
	}
	if _, err := os.Stat(filepath.Join(workspace, "repo-setup-marker")); !os.IsNotExist(err) {
		t.Fatalf("repository setup ran during required steps: %v", err)
	}
}

func TestRequiredPrepareRequestPreservesContributionBindings(t *testing.T) {
	req := &ExecutorCreateRequest{
		RemoteContributions: map[string]models.RemoteContribution{"source": {}},
		ContributionDestinations: map[string]models.ContributionDestination{
			"destination": {},
		},
	}
	got := requiredPrepareRequest(req, "ssh")
	if _, ok := got.RemoteContributions["source"]; len(got.RemoteContributions) != 1 || !ok {
		t.Fatalf("required request remote contributions = %#v", got.RemoteContributions)
	}
	if _, ok := got.ContributionDestinations["destination"]; len(got.ContributionDestinations) != 1 || !ok {
		t.Fatalf("required request contribution destinations = %#v", got.ContributionDestinations)
	}
}
