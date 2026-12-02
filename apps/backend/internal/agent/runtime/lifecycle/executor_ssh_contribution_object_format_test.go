package lifecycle

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runSSHContributionScriptOutput(t *testing.T, workspace, script string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "sh", "-c", script)
	cmd.Dir = workspace
	output, err := cmd.CombinedOutput()
	return string(output), err
}

// @covers AC-TASKS-REMOTE-CONTRIBUTION-TASKS-001.2
// @covers AC-EXECUTORS-SSH-EXECUTOR-001.25
func TestSSHRemoteContributionObjectFormat(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Run("sha256 target and source", func(t *testing.T) {
		fixture := newSSHContributionFixtureWithFormats(t, "sha256", "sha256")
		script := sshRemoteContributionScript(fixture.workspace, fixture.targetURL, fixture.binding)
		runSSHContributionScript(t, fixture.workspace, script)
		if got := strings.TrimSpace(runSSHContributionGit(t, fixture.workspace, "rev-parse", "--show-object-format")); got != "sha256" {
			t.Fatalf("contribution checkout object format = %q, want sha256", got)
		}
		if got := strings.TrimSpace(runSSHContributionGit(t, fixture.workspace, "rev-parse", "HEAD")); got != fixture.sourceSHA {
			t.Fatalf("contribution HEAD = %q, want %q", got, fixture.sourceSHA)
		}
		if got := strings.TrimSpace(runSSHContributionGit(t, fixture.workspace, "branch", "--show-current")); got != fixture.binding.HeadBranch {
			t.Fatalf("contribution branch = %q, want %q", got, fixture.binding.HeadBranch)
		}
		if got := strings.TrimSpace(runSSHContributionGit(t, fixture.workspace, "config", "--get", "remote.origin.url")); got != fixture.targetURL {
			t.Fatalf("contribution origin = %q, want the target %q", got, fixture.targetURL)
		}
		wantUpstream := fixture.binding.ContributionRemoteName() + "/" + fixture.binding.HeadBranch
		if got := strings.TrimSpace(runSSHContributionGit(t, fixture.workspace, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")); got != wantUpstream {
			t.Fatalf("contribution upstream = %q, want %q", got, wantUpstream)
		}
		if _, err := os.Stat(filepath.Join(fixture.workspace, ".kandev", "sessions", "session-1", "session.json")); err != nil {
			t.Fatalf("contribution preparation removed session files: %v", err)
		}
		exclude, err := os.ReadFile(filepath.Join(fixture.workspace, ".git", "info", "exclude"))
		if err != nil || !strings.Contains(string(exclude), "/.kandev/") {
			t.Fatalf("workspace exclude = %q, %v; want /.kandev/", exclude, err)
		}
		runSSHContributionScript(t, fixture.workspace, script)
	})

	t.Run("incompatible source leaves an existing checkout intact", func(t *testing.T) {
		fixture := newSSHContributionFixtureWithFormats(t, "sha256", "sha1")
		runSSHContributionGit(t, fixture.workspace, "init", "-q", "--object-format=sha256")
		runSSHContributionGit(t, fixture.workspace, "config", "user.email", "test@example.com")
		runSSHContributionGit(t, fixture.workspace, "config", "user.name", "Test User")
		runSSHContributionGit(t, fixture.workspace, "remote", "add", "origin", fixture.targetURL)
		runSSHContributionGit(t, fixture.workspace, "fetch", "--no-tags", "origin",
			"+refs/heads/main:refs/remotes/origin/main")
		runSSHContributionGit(t, fixture.workspace, "checkout", "-q", "-b", fixture.binding.HeadBranch, "origin/main")
		writeFixtureFile(t, filepath.Join(fixture.workspace, "local.txt"), "local")
		runSSHContributionGit(t, fixture.workspace, "add", "local.txt")
		runSSHContributionGit(t, fixture.workspace, "commit", "-q", "-m", "local work")
		head := strings.TrimSpace(runSSHContributionGit(t, fixture.workspace, "rev-parse", "HEAD"))

		output, err := runSSHContributionScriptOutput(t, fixture.workspace,
			sshRemoteContributionScript(fixture.workspace, fixture.targetURL, fixture.binding))
		if err == nil {
			t.Fatalf("contribution with an incompatible source unexpectedly succeeded:\n%s", output)
		}
		for _, want := range []string{"retained checkout uses sha256", "contribution source branch requires sha1"} {
			if !strings.Contains(output, want) {
				t.Fatalf("failure output = %q, want %q", output, want)
			}
		}
		if strings.Contains(output, "start a fresh task workspace") {
			t.Fatalf("contribution source mismatch advises a fresh task: %q", output)
		}
		if got := strings.TrimSpace(runSSHContributionGit(t, fixture.workspace, "rev-parse", "HEAD")); got != head {
			t.Fatalf("incompatible source moved HEAD from %q to %q", head, got)
		}
		if got := strings.TrimSpace(runSSHContributionGit(t, fixture.workspace, "branch", "--show-current")); got != fixture.binding.HeadBranch {
			t.Fatalf("incompatible source changed branch to %q", got)
		}
		if data, readErr := os.ReadFile(filepath.Join(fixture.workspace, "local.txt")); readErr != nil || strings.TrimSpace(string(data)) != "local" {
			t.Fatalf("incompatible source lost local work: %q, %v", data, readErr)
		}
	})

	t.Run("missing source branch reports an absent ref", func(t *testing.T) {
		fixture := newSSHContributionFixtureWithFormats(t, "sha256", "sha256")
		binding := *fixture.binding
		binding.HeadBranch = "feature/missing"
		output, err := runSSHContributionScriptOutput(t, fixture.workspace,
			sshRemoteContributionScript(fixture.workspace, fixture.targetURL, &binding))
		if err == nil {
			t.Fatalf("contribution with a missing source branch unexpectedly succeeded:\n%s", output)
		}
		if !strings.Contains(output, "kandev: contribution source branch is missing") {
			t.Fatalf("failure output = %q, want a confirmed missing source branch", output)
		}
	})

	t.Run("stale provider head fails before checkout", func(t *testing.T) {
		fixture := newSSHContributionFixtureWithFormats(t, "sha256", "sha256")
		binding := *fixture.binding
		binding.HeadSHA = strings.Repeat("0", 64)
		output, err := runSSHContributionScriptOutput(t, fixture.workspace,
			sshRemoteContributionScript(fixture.workspace, fixture.targetURL, &binding))
		if err == nil {
			t.Fatalf("contribution with a stale provider head unexpectedly succeeded:\n%s", output)
		}
		if !strings.Contains(output, "contribution source head changed") {
			t.Fatalf("failure output = %q, want the stale head reason", output)
		}
	})
}

// @covers AC-EXECUTORS-SSH-EXECUTOR-001.27
func TestSSHRemoteContributionMaterializeReportsManagedFailure(t *testing.T) {
	fixture := newSSHContributionFixture(t)
	server := newFakeSSHServer(t, func(string, string) sshExecResult {
		return sshExecResult{
			Stdout:   "using ghp-materialize-secret",
			Stderr:   "kandev: contribution source branch requires a compatible object format",
			ExitCode: 1,
		}
	})
	var failedOutput string
	req := &ExecutorCreateRequest{
		Metadata: map[string]interface{}{"repository_clone_url": fixture.targetURL},
		Env:      map[string]string{envKeyGitHubToken: "ghp-materialize-secret"},
		OnProgress: func(step PrepareStep, _, _ int) {
			if step.Status == PrepareStepFailed {
				failedOutput = step.Output
			}
		},
	}
	err := (&SSHExecutor{logger: newTestLogger()}).materializeSSHRemoteContribution(
		context.Background(), server.dial(t), "", fixture.workspace, req, SSHRemotePlatform{}, fixture.binding)
	if err == nil || err.Error() != "ssh: remote contribution checkout failed" {
		t.Fatalf("materialize error = %v, want the generic contribution failure", err)
	}
	if !strings.Contains(failedOutput, "kandev: contribution source branch requires a compatible object format") {
		t.Fatalf("failed progress = %q, want the managed diagnostic", failedOutput)
	}
	if strings.Contains(failedOutput, "ghp-materialize-secret") || !strings.Contains(failedOutput, "<redacted>") {
		t.Fatalf("failed progress leaked a credential: %q", failedOutput)
	}
}

// @covers AC-TASKS-REMOTE-CONTRIBUTION-TASKS-001.2
// @covers AC-EXECUTORS-SSH-WINDOWS-001.8
func TestSSHWindowsExecRemoteContributionObjectFormat(t *testing.T) {
	requireWindowsExecution(t)
	t.Run("sha256 target and source", func(t *testing.T) {
		fixture := newSSHContributionFixtureWithFormats(t, "sha256", "sha256")
		run := windowsContributionRunner(t, fixture)
		run(t)
		if got := windowsFixtureGit(t, fixture.workspace, "rev-parse", "--show-object-format"); got != "sha256" {
			t.Fatalf("contribution checkout object format = %q, want sha256", got)
		}
		if got := windowsFixtureGit(t, fixture.workspace, "rev-parse", "HEAD"); got != fixture.sourceSHA {
			t.Fatalf("contribution HEAD = %q, want %q", got, fixture.sourceSHA)
		}
		wantUpstream := fixture.binding.ContributionRemoteName() + "/" + fixture.binding.HeadBranch
		if got := windowsFixtureGit(t, fixture.workspace, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); got != wantUpstream {
			t.Fatalf("contribution upstream = %q, want %q", got, wantUpstream)
		}
		if _, err := os.Stat(filepath.Join(fixture.workspace, ".kandev", "sessions", "session-1", "session.json")); err != nil {
			t.Fatalf("contribution preparation removed session files: %v", err)
		}
		run(t)
	})

	t.Run("incompatible source leaves an existing checkout intact", func(t *testing.T) {
		fixture := newSSHContributionFixtureWithFormats(t, "sha256", "sha1")
		windowsFixtureGit(t, fixture.workspace, "init", "-q", "--object-format=sha256")
		windowsFixtureGit(t, fixture.workspace, "config", "user.email", "test@example.com")
		windowsFixtureGit(t, fixture.workspace, "config", "user.name", "Test User")
		windowsFixtureGit(t, fixture.workspace, "remote", "add", "origin", fixture.targetURL)
		windowsFixtureGit(t, fixture.workspace, "fetch", "--no-tags", "origin",
			"+refs/heads/main:refs/remotes/origin/main")
		windowsFixtureGit(t, fixture.workspace, "checkout", "-q", "-b", fixture.binding.HeadBranch, "origin/main")
		writeFixtureFile(t, filepath.Join(fixture.workspace, "local.txt"), "local")
		windowsFixtureGit(t, fixture.workspace, "add", "local.txt")
		windowsFixtureGit(t, fixture.workspace, "commit", "-q", "-m", "local work")
		head := windowsFixtureGit(t, fixture.workspace, "rev-parse", "HEAD")

		client := newLocalWindowsSSHServer(t).dial(t)
		script := sshWindowsRemoteContributionScript(fixture.workspace, fixture.targetURL, fixture.binding)
		_, stderr, err := runPowerShell(context.Background(), client, "powershell", script, false)
		if err == nil {
			t.Fatal("contribution with an incompatible source unexpectedly succeeded")
		}
		for _, want := range []string{"retained checkout uses sha256", "contribution source branch requires sha1"} {
			if !strings.Contains(stderr, want) {
				t.Fatalf("stderr = %q, want %q", stderr, want)
			}
		}
		if strings.Contains(stderr, "start a fresh task workspace") {
			t.Fatalf("contribution source mismatch advises a fresh task: %q", stderr)
		}
		if got := windowsFixtureGit(t, fixture.workspace, "rev-parse", "HEAD"); got != head {
			t.Fatalf("incompatible source moved HEAD from %q to %q", head, got)
		}
		if got := windowsFixtureGit(t, fixture.workspace, "branch", "--show-current"); got != fixture.binding.HeadBranch {
			t.Fatalf("incompatible source changed branch to %q", got)
		}
		if data, readErr := os.ReadFile(filepath.Join(fixture.workspace, "local.txt")); readErr != nil || strings.TrimSpace(string(data)) != "local" {
			t.Fatalf("incompatible source lost local work: %q, %v", data, readErr)
		}
	})
}
