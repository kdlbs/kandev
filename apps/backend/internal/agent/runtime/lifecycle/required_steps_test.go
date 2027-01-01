package lifecycle

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestDockerRequiredPrepareScriptSupportsNonstandardCheckoutOptions(t *testing.T) {
	req := &ExecutorCreateRequest{Metadata: map[string]interface{}{
		models.RepositoryCheckoutOptionsKey: &models.RepositoryCheckoutOptions{
			Version: 1, DownloadMode: models.DownloadOnDemand, SparseDirectories: []string{"app"},
		},
	}}
	script, err := resolveDockerRequiredPrepareScript(req, "local_docker")
	if err != nil {
		t.Fatalf("resolveDockerRequiredPrepareScript: %v", err)
	}
	if !strings.Contains(script, "git sparse-checkout set --cone --stdin") {
		t.Fatalf("required setup did not retain checkout options:\n%s", script)
	}
}

func TestDockerRequiredPrepareScriptAllowsTaskWithoutRepository(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	request := &ExecutorCreateRequest{Metadata: map[string]interface{}{
		MetadataKeyRepositoryConfigured: false,
	}}
	required, err := resolveDockerRequiredPrepareScript(request, "local_docker")
	if err != nil {
		t.Fatalf("resolveDockerRequiredPrepareScript: %v", err)
	}
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.Mkdir(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	required = strings.ReplaceAll(required, "/workspace", workspace)
	cmd := exec.Command("bash", "-e", "-c", required)
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("repositoryless required steps failed: %v\n%s\nscript:\n%s", err, output, required)
	}
}

func TestDockerRequiredStepsRejectPartialCheckout(t *testing.T) {
	isolateGitEnv(t)
	root, origin, _ := newSSHPrepareFixture(t)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "gitconfig"))
	workspace := filepath.Join(root, "partial-docker-workspace")
	if err := os.MkdirAll(filepath.Join(workspace, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	request := &ExecutorCreateRequest{TaskID: "task-1", Metadata: map[string]interface{}{
		"repository_clone_url": origin,
		MetadataKeyBaseBranch:  "main",
	}}
	required, err := resolveDockerRequiredPrepareScript(request, "local_docker")
	if err != nil {
		t.Fatalf("resolveDockerRequiredPrepareScript: %v", err)
	}
	required = strings.ReplaceAll(required, "/workspace", workspace)
	cmd := exec.Command("bash", "-e", "-c", required)
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "incomplete") {
		t.Fatalf("partial checkout result = %v, output %q; want a loud incomplete-checkout failure", err, output)
	}
}

func TestDockerCheckoutOptionsAcceptSavedDefaultTemplate(t *testing.T) {
	oldCloneGuard := "if [ ! -d {{workspace.path}}/.git ]; then\n  " + dockerCloneLine + "\nfi"
	savedDefault := strings.Replace(DefaultPrepareScript("local_docker"), oldCloneGuard, dockerCloneLine, 1)
	if !strings.Contains(savedDefault, dockerCloneLine) {
		t.Fatalf("saved default fixture lost clone command:\n%s", savedDefault)
	}
	options := &models.RepositoryCheckoutOptions{
		Version: 1, DownloadMode: models.DownloadOnDemand, SparseDirectories: []string{"app"},
	}
	if _, err := checkoutOptionsPrepareScript(savedDefault, options); err != nil {
		t.Fatalf("saved default template with checkout options: %v", err)
	}
}

func TestDockerRequiredStepsReuseCheckoutAfterRepositorySetupFailure(t *testing.T) {
	isolateGitEnv(t)
	root, origin, _ := newSSHPrepareFixture(t)
	workspace := filepath.Join(root, "docker-workspace")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "gitconfig"))
	request := &ExecutorCreateRequest{TaskID: "task-1", Metadata: map[string]interface{}{
		"repository_clone_url":     origin,
		MetadataKeyBaseBranch:      "main",
		MetadataKeyRepoSetupScript: "printf setup-failed; exit 9",
	}}
	prepare, err := (&DockerExecutor{}).resolvePrepareScript(request)
	if err != nil {
		t.Fatalf("resolvePrepareScript: %v", err)
	}
	prepare = strings.ReplaceAll(prepare, "/workspace", workspace)
	if output, err := exec.Command("bash", "-e", "-c", prepare).CombinedOutput(); err == nil {
		t.Fatalf("prepare unexpectedly passed: %s", output)
	} else if _, statErr := os.Stat(filepath.Join(workspace, ".git")); statErr != nil {
		t.Fatalf("prepare failed before producing checkout: %v\noutput: %s\nscript:\n%s", statErr, output, prepare)
	}
	required, err := resolveDockerRequiredPrepareScript(request, "local_docker")
	if err != nil {
		t.Fatalf("resolveDockerRequiredPrepareScript: %v", err)
	}
	required = strings.ReplaceAll(required, "/workspace", workspace)
	cmd := exec.Command("bash", "-e", "-c", required)
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("required setup did not safely reuse the checkout: %v\n%s\nscript:\n%s", err, output, required)
	}
}

func TestSSHRequiredWindowsPrepareUsesPowerShellTemplate(t *testing.T) {
	request := &ExecutorCreateRequest{Metadata: map[string]interface{}{}}
	script, err := (&SSHExecutor{}).resolveRequiredPrepareScript(
		request, `C:\Users\Kandev\tasks\task-1`, "", true,
	)
	if err != nil {
		t.Fatalf("resolveRequiredPrepareScript: %v", err)
	}
	if !strings.Contains(script, "Set-Location -LiteralPath") || strings.Contains(script, "set -euo pipefail") {
		t.Fatalf("required Windows setup is not PowerShell:\n%s", script)
	}
}

func TestScriptRunnerPreservesShellSemanticsForPrepareScripts(t *testing.T) {
	prepareInvocation, requiredInvocation, err := newScriptRunnerInvocations(
		"false; echo command-after-failure", "true", "/bin/sh", 2*time.Second,
	)
	if err != nil {
		t.Fatalf("newScriptRunnerInvocations: %v", err)
	}
	result, err := runScriptWithRequiredInvocations(
		context.Background(), prepareInvocation, requiredInvocation, runShellInvocation,
	)
	if err != nil {
		t.Fatalf("runScriptWithRequiredInvocations: %v", err)
	}
	if result.failed || result.exitCode != nil {
		t.Fatalf("prepare result = %+v, want the default shell status", result)
	}
	if !strings.Contains(result.output, "command-after-failure") {
		t.Fatalf("default shell did not continue after a non-final failure: %q", result.output)
	}
}

func TestSSHScriptRunnerUsesInheritedErrexitForPrepareScripts(t *testing.T) {
	prepareInvocation, requiredInvocation, err := newSSHScriptRunnerInvocations(
		"false; echo command-after-failure", "true", "/bin/sh", 2*time.Second,
	)
	if err != nil {
		t.Fatalf("newSSHScriptRunnerInvocations: %v", err)
	}
	result, err := runScriptWithRequiredInvocations(
		context.Background(), prepareInvocation, requiredInvocation, runShellInvocation,
	)
	if err != nil {
		t.Fatalf("runScriptWithRequiredInvocations: %v", err)
	}
	if !result.failed || result.exitCode == nil || *result.exitCode != 1 {
		t.Fatalf("SSH prepare result = %+v, want failure status 1", result)
	}
	if strings.Contains(result.output, "command-after-failure") {
		t.Fatalf("SSH prepare script continued after false: %q", result.output)
	}
}
