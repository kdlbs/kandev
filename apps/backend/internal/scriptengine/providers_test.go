package scriptengine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

// shellUnquote runs `printf %s <arg>` through /bin/sh so the test can prove that
// a single-quoted, shell-escaped value parses back to the intended literal
// without any command substitution firing.
func shellUnquote(t *testing.T, arg string) string {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	out, err := exec.Command("sh", "-c", "printf %s "+arg).CombinedOutput()
	if err != nil {
		t.Fatalf("sh failed for %q: %v\n%s", arg, err, out)
	}
	return string(out)
}

func TestAgentInstallProvider(t *testing.T) {
	t.Run("empty scripts produce empty placeholder", func(t *testing.T) {
		provider := AgentInstallProvider(nil)
		vars := provider()
		if got := vars["kandev.agents.install"]; got != "" {
			t.Fatalf("expected empty, got %q", got)
		}
	})

	t.Run("deduplicates scripts", func(t *testing.T) {
		scripts := []string{
			"npm install -g @anthropic-ai/claude-code@2.1.50",
			"npm install -g @openai/codex@0.104.0",
			"npm install -g @anthropic-ai/claude-code@2.1.50",
		}
		provider := AgentInstallProvider(scripts)
		vars := provider()
		want := "(\ncd \"$HOME\" || exit\nnpm install -g @anthropic-ai/claude-code@2.1.50\n" +
			"npm install -g @openai/codex@0.104.0\n)"
		if got := vars["kandev.agents.install"]; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("trims whitespace and skips empty", func(t *testing.T) {
		scripts := []string{"  npm install -g foo  ", "", "   ", "npm install -g bar"}
		provider := AgentInstallProvider(scripts)
		vars := provider()
		want := "(\ncd \"$HOME\" || exit\nnpm install -g foo\nnpm install -g bar\n)"
		if got := vars["kandev.agents.install"]; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestAgentInstallProviderRunsOutsideRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	repository := filepath.Join(root, "repository")
	home := filepath.Join(root, "home")
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{repository, home, bin} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if output, err := exec.Command("git", "init", "-q", repository).CombinedOutput(); err != nil {
		t.Fatalf("initialize temporary repository: %v: %s", err, output)
	}
	if err := os.WriteFile(filepath.Join(repository, ".npmrc"), []byte("fail=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	npm := "#!/bin/sh\nprintf '%s' \"$PWD\" >\"$HOME/install.cwd\"\n[ ! -f .npmrc ]\n"
	if err := os.WriteFile(filepath.Join(bin, "npm"), []byte(npm), 0o700); err != nil {
		t.Fatal(err)
	}
	script := AgentInstallProvider([]string{"npm install -g example-agent"})()["kandev.agents.install"]
	cmd := exec.Command("bash", "-e", "-c", script)
	cmd.Dir = repository
	cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+bin+":"+os.Getenv("PATH"))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("agent installation failed: %v: %s", err, output)
	}
	if data, err := os.ReadFile(filepath.Join(home, "install.cwd")); err != nil || string(data) != home {
		t.Fatalf("install working directory = %q, err=%v, want %q", data, err, home)
	}
}

func TestAgentctlProviderSupportsExecutorBinaryPath(t *testing.T) {
	vars := AgentctlProviderWithOptions(8765, "/workspace", AgentctlProviderOptions{
		BinaryPath: "/opt/kandev/agentctl",
		Start:      true,
	})()

	if got, want := vars["kandev.agentctl.install"], "chmod +x '/opt/kandev/agentctl'"; got != want {
		t.Fatalf("kandev.agentctl.install = %q, want %q", got, want)
	}
}

func TestAgentctlProviderShellQuotesExecutorBinaryAndWorkspacePaths(t *testing.T) {
	binaryPath := "/opt/kandev agentctl'$(touch /tmp/pwned)"
	workspacePath := "/workspace/project name'$(touch /tmp/workspace-pwned)"
	vars := AgentctlProviderWithOptions(8765, workspacePath, AgentctlProviderOptions{
		BinaryPath: binaryPath,
		Start:      true,
	})()

	if got, want := vars["kandev.agentctl.install"], "chmod +x "+shellQuote(binaryPath); got != want {
		t.Fatalf("kandev.agentctl.install = %q, want %q", got, want)
	}
	start := vars["kandev.agentctl.start"]
	wantStart := "nohup " + shellQuote(binaryPath) + " --port 8765 --workdir " + shellQuote(workspacePath) + " > /tmp/agentctl.log 2>&1 &"
	if !strings.Contains(start, "health_url='http://127.0.0.1:8765/health'") || strings.Index(start, wantStart) < strings.Index(start, "health_url=") ||
		!strings.Contains(start, `curl -fsS --connect-timeout 1 --max-time 1 "$health_url"`) {
		t.Fatalf("kandev.agentctl.start = %q, want a quoted launch and health probe", start)
	}
}

func TestAgentctlProviderCanLeaveStartToManagedBootstrap(t *testing.T) {
	vars := AgentctlProviderWithOptions(8765, "/workspace", AgentctlProviderOptions{
		BinaryPath: "/opt/kandev/agentctl",
		Start:      false,
	})()

	if got := vars["kandev.agentctl.start"]; got != "" {
		t.Fatalf("kandev.agentctl.start = %q, want empty managed-bootstrap expansion", got)
	}
}

func TestAgentctlProviderPreservesLegacyExpansions(t *testing.T) {
	got := AgentctlProvider(8765, "/workspace")()
	if got["kandev.agentctl.port"] != "8765" || got["kandev.agentctl.install"] != "chmod +x '/usr/local/bin/agentctl'" {
		t.Fatalf("AgentctlProvider() = %#v", got)
	}
	if !strings.Contains(got["kandev.agentctl.start"], "health_url='http://127.0.0.1:8765/health'") ||
		!strings.Contains(got["kandev.agentctl.start"], "nohup 'agentctl' --port 8765 --workdir '/workspace'") {
		t.Fatalf("legacy start command lost its executable or paths: %q", got["kandev.agentctl.start"])
	}
}

func TestAgentctlProviderWaitsForHealth(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(home, "controller.pid")
	t.Cleanup(func() { stopProviderTestProcess(t, pidFile) })
	for name, content := range map[string]string{
		"agentctl": "#!/bin/sh\nprintf '%s' \"$$\" >\"$HOME/controller.pid\"\nprintf started >\"$HOME/controller.started\"\nexec /bin/sleep 30\n",
		"curl":     "#!/bin/sh\nprintf checked >\"$HOME/controller.health\"\n[ -f \"$HOME/controller.started\" ]\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	start := AgentctlProvider(8765, "/workspace")()["kandev.agentctl.start"]
	cmd := exec.Command("bash", "-e", "-c", start)
	cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+bin+":"+os.Getenv("PATH"))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("agentctl start failed: %v: %s\nscript:\n%s", err, output, start)
	}
	if data, err := os.ReadFile(filepath.Join(home, "controller.health")); err != nil || string(data) != "checked" {
		t.Fatalf("health probe result = %q, err=%v", data, err)
	}
}

func TestAgentctlProviderChecksExistingHealthBeforeStart(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	started := filepath.Join(root, "started")
	pidFile := filepath.Join(root, "pid")
	logFile := filepath.Join(root, "controller.log")
	t.Cleanup(func() { stopProviderTestProcess(t, pidFile) })
	if err := os.WriteFile(logFile, []byte("existing log"), 0o600); err != nil {
		t.Fatal(err)
	}
	commands := map[string]string{
		"agentctl": "#!/bin/sh\nprintf '%s' \"$$\" >" + shellQuote(pidFile) + "\nprintf started >" + shellQuote(started) + "\nexec /bin/sleep 30\n",
		"curl":     "#!/bin/sh\n/bin/sleep 0.1\nexit 0\n",
	}
	for name, content := range commands {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	start := AgentctlProvider(8765, "/workspace")()["kandev.agentctl.start"]
	start = strings.ReplaceAll(start, "/tmp/agentctl.log", logFile)
	cmd := exec.Command("bash", "-e", "-c", start)
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("start command failed: %v: %s", err, output)
	}
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Fatalf("healthy controller was started again: %v", err)
	}
	if data, err := os.ReadFile(logFile); err != nil || string(data) != "existing log" {
		t.Fatalf("healthy controller log = %q, err=%v", data, err)
	}
}

func TestAgentctlProviderAllowsSlowHealthWhenControllerKeepsRunning(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{home, bin} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	pidFile := filepath.Join(home, "controller.pid")
	t.Cleanup(func() { stopProviderTestProcess(t, pidFile) })
	commands := map[string]string{
		"agentctl": "#!/bin/sh\nprintf '%s' \"$$\" >\"$HOME/controller.pid\"\nexec /bin/sleep 30\n",
		"curl":     "#!/bin/sh\nexit 1\n",
	}
	for name, content := range commands {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	start := AgentctlProvider(8765, "/workspace")()["kandev.agentctl.start"]
	cmd := exec.Command("bash", "-e", "-c", start)
	cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+bin+":"+os.Getenv("PATH"))
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("slow controller health failed start: %v: %s", err, output)
	}
	if _, err := os.Stat(pidFile); err != nil {
		t.Fatalf("controller was not left running for the backend health wait: %v", err)
	}
}

func TestAgentctlProviderFailsWhenStartedControllerExits(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{home, bin} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"agentctl": "#!/bin/sh\nexit 7\n",
		"curl":     "#!/bin/sh\nexit 1\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	start := AgentctlProvider(8765, "/workspace")()["kandev.agentctl.start"]
	cmd := exec.Command("bash", "-e", "-c", start)
	cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+bin+":"+os.Getenv("PATH"))
	if output, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("exited controller was accepted: %s", output)
	}
}

func TestAgentctlProviderAllowsRunningControllerWithoutCurl(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	started := filepath.Join(root, "started")
	pidFile := filepath.Join(root, "pid")
	t.Cleanup(func() { stopProviderTestProcess(t, pidFile) })
	if err := os.WriteFile(filepath.Join(bin, "agentctl"), []byte("#!/bin/sh\nprintf '%s' \"$$\" >"+
		shellQuote(pidFile)+"\nprintf started >"+shellQuote(started)+"\nexec /bin/sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, utility := range []string{"cat", "nohup", "sleep"} {
		path, err := exec.LookPath(utility)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(bin, utility)); err != nil {
			t.Fatal(err)
		}
	}
	start := AgentctlProvider(8765, "/workspace")()["kandev.agentctl.start"]
	cmd := exec.Command("bash", "-e", "-c", start)
	cmd.Env = []string{"PATH=" + bin, "HOME=" + root}
	output, err := cmd.CombinedOutput()
	if err != nil {
		stopProviderTestProcess(t, pidFile)
		t.Fatalf("controller without curl failed start: %v: %s", err, output)
	}
	if err := waitForProviderTestFile(started); err != nil {
		t.Fatalf("controller was not started: %v\nscript:\n%s\noutput: %s", err, start, output)
	}
	stopProviderTestProcess(t, pidFile)
}

func waitForProviderTestFile(path string) error {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("%s did not appear", path)
}

func stopProviderTestProcess(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 1 {
		t.Fatalf("invalid test controller pid %q: %v", data, err)
	}
	process, err := os.FindProcess(pid)
	if err == nil {
		_ = process.Kill()
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("test controller process %d remained after exact-PID cleanup", pid)
}

func TestRepositoryProvider_UsesRepositorySetupScriptKey(t *testing.T) {
	provider := RepositoryProvider(map[string]any{
		"repository_path":         "/tmp/repo",
		"base_branch":             "main",
		"repository_setup_script": "npm ci",
		"setup_script":            "should-not-be-used",
	}, nil, nil, nil)

	vars := provider()
	if got := vars["repository.setup_script"]; got != "npm ci" {
		t.Fatalf("repository.setup_script = %q, want %q", got, "npm ci")
	}
}

func TestRemoteContributionSetupScriptRejectsInvalidBinding(t *testing.T) {
	script, err := RemoteContributionSetupScript(&models.RemoteContribution{})
	if err == nil {
		t.Fatal("RemoteContributionSetupScript() accepted an invalid binding")
	}
	if script != "" {
		t.Fatalf("script = %q, want empty script on validation error", script)
	}
}

func TestContributionDestinationSetupScriptPreservesOriginAndRoutesPushes(t *testing.T) {
	destination := &models.ContributionDestination{
		Version:  models.ContributionDestinationVersion,
		Provider: models.ContributionDestinationProviderGitHub,
		SourceRepository: models.ContributionDestinationRepository{
			Host: "github.com", Path: "kdlbs/kandev", ProviderID: "100", RemoteURL: "https://github.com/kdlbs/kandev.git",
		},
		TargetRepository: models.ContributionDestinationRepository{
			Host: "github.com", Path: "agent/kandev", ProviderID: "200", RemoteURL: "https://github.com/agent/kandev.git",
		},
	}
	script, err := ContributionDestinationSetupScriptAt(destination, "/remote/task")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"cd '/remote/task'",
		"remote.$destination_remote.pushurl",
		"branch.$current_branch.pushRemote",
		"https://github.com/agent/kandev.git",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("destination setup script missing %q", want)
		}
	}
	if strings.Contains(script, "remote.origin") || strings.Contains(script, "origin.url") {
		t.Error("destination setup script rewrites origin")
	}
}

// TestProviders_ShellEscapeDataPlaceholders is the scriptengine-level
// regression guard for the branch-name command-injection RCE. Every data
// placeholder that lands in shell text (branch/url/path) must be emitted as a
// fully self-contained single-quoted token (shellQuote), so a hostile value
// like "$(touch pwned)" or "a;b" is a literal even when a template — including
// a stored/legacy prepare_script — references the placeholder BARE.
func TestProviders_ShellEscapeDataPlaceholders(t *testing.T) {
	// A payload containing a single quote exercises the escape sequence: the
	// embedded `'` becomes `'"'"'`, and shellQuote wraps the whole in `'...'`.
	const evil = `x'$(touch pwned)`
	const wantQuoted = `'x'"'"'$(touch pwned)'` // '  x  '"'"'  $(touch pwned)  '

	// assertQuoted checks the provider emitted the fully-quoted token AND that
	// the token parses back to the original literal through a real shell (no
	// command substitution fires).
	assertQuoted := func(t *testing.T, key, got string) {
		t.Helper()
		if got != wantQuoted {
			t.Errorf("%s = %q, want %q", key, got, wantQuoted)
		}
		if out := shellUnquote(t, got); out != evil {
			t.Errorf("%s token %q evaluated to %q, want literal %q", key, got, out, evil)
		}
	}

	t.Run("WorktreeProvider quotes branch and paths", func(t *testing.T) {
		vars := WorktreeProvider(evil, evil, "wt-id", evil, evil)()
		for _, key := range []string{"worktree.base_path", "worktree.path", "worktree.branch", "worktree.base_branch"} {
			assertQuoted(t, key, vars[key])
		}
		// worktree.id is a kandev UUID, intentionally not quoted.
		if got := vars["worktree.id"]; got != "wt-id" {
			t.Errorf("worktree.id = %q, want unmodified", got)
		}
	})

	t.Run("WorkspaceProvider quotes path", func(t *testing.T) {
		assertQuoted(t, "workspace.path", WorkspaceProvider(evil)()["workspace.path"])
	})

	t.Run("RepositoryProvider quotes branch, paths and clone url", func(t *testing.T) {
		vars := RepositoryProvider(map[string]any{
			"base_branch":          evil,
			"repository_clone_url": evil,
			"repository_path":      evil,
		}, nil, nil, nil)()
		assertQuoted(t, "repository.branch", vars["repository.branch"])
		assertQuoted(t, "repository.clone_url", vars["repository.clone_url"])
		assertQuoted(t, "repository.path", vars["repository.path"])
		// repository.name is derived from the (hostile) path's last segment and
		// must also be quoted, since it can land in shell text.
		assertQuoted(t, "repository.name", vars["repository.name"])
	})

	t.Run("resolver-derived repository.ssh_url is quoted", func(t *testing.T) {
		// When no explicit clone URL is set, the provider resolves the remote
		// via repoURLResolver; that value is attacker-influenceable (a remote
		// URL) and must be quoted too.
		resolver := func(string) (string, error) { return evil, nil }
		vars := RepositoryProvider(map[string]any{
			"repository_path": "/tmp/repo",
		}, nil, resolver, nil)()
		assertQuoted(t, "repository.ssh_url", vars["repository.ssh_url"])
		assertQuoted(t, "repository.clone_url", vars["repository.clone_url"])
	})

	t.Run("repository.setup_script is NOT quoted (script fragment)", func(t *testing.T) {
		fragment := "npm ci\necho 'hi'"
		vars := RepositoryProvider(map[string]any{
			"repository_setup_script": fragment,
		}, nil, nil, nil)()
		if got := vars["repository.setup_script"]; got != fragment {
			t.Errorf("repository.setup_script = %q, want unmodified %q", got, fragment)
		}
	})
}

func TestGitHubAuthProvider(t *testing.T) {
	t.Run("nil env returns fallback commands", func(t *testing.T) {
		provider := GitHubAuthProvider(nil)
		vars := provider()
		setup := vars["github.auth_setup"]
		if !strings.Contains(setup, "fallback") {
			t.Errorf("expected fallback comment, got %q", setup)
		}
		if strings.Contains(setup, "credential") {
			t.Error("expected no credential helper when no token")
		}
	})

	t.Run("empty env returns fallback commands", func(t *testing.T) {
		provider := GitHubAuthProvider(map[string]string{})
		vars := provider()
		setup := vars["github.auth_setup"]
		if !strings.Contains(setup, "fallback") {
			t.Errorf("expected fallback comment, got %q", setup)
		}
	})

	t.Run("GH_TOKEN present configures credential helper", func(t *testing.T) {
		provider := GitHubAuthProvider(map[string]string{"GH_TOKEN": "ghp_test123"})
		vars := provider()
		setup := vars["github.auth_setup"]
		if !strings.Contains(setup, "credential.https://github.com.helper") {
			t.Errorf("expected credential helper, got %q", setup)
		}
		// Must use /bin/sh, not /bin/bash
		if strings.Contains(setup, "/bin/bash") {
			t.Error("expected /bin/sh, not /bin/bash")
		}
		if !strings.Contains(setup, "/bin/sh") {
			t.Error("expected /bin/sh in credential helper")
		}
		// Token must NOT be hardcoded in the output script
		if strings.Contains(setup, "ghp_test123") {
			t.Error("token value must not appear literally in the script")
		}
		// Must use env var fallback pattern
		if !strings.Contains(setup, "${GH_TOKEN:-${GITHUB_TOKEN}}") {
			t.Error("expected ${GH_TOKEN:-${GITHUB_TOKEN}} fallback pattern")
		}
	})

	t.Run("GITHUB_TOKEN fallback configures credential helper", func(t *testing.T) {
		provider := GitHubAuthProvider(map[string]string{"GITHUB_TOKEN": "ghp_fallback"})
		vars := provider()
		setup := vars["github.auth_setup"]
		if !strings.Contains(setup, "credential.https://github.com.helper") {
			t.Errorf("expected credential helper with GITHUB_TOKEN fallback, got %q", setup)
		}
		if strings.Contains(setup, "ghp_fallback") {
			t.Error("token value must not appear literally in the script")
		}
	})

	t.Run("includes gh CLI setup", func(t *testing.T) {
		provider := GitHubAuthProvider(map[string]string{"GH_TOKEN": "ghp_test"})
		vars := provider()
		setup := vars["github.auth_setup"]
		if !strings.Contains(setup, "gh config set git_protocol https") {
			t.Error("expected gh CLI protocol config")
		}
		if !strings.Contains(setup, "gh auth setup-git") {
			t.Error("expected gh auth setup-git backup")
		}
	})

	// `gh auth setup-git` — emitted by the no-token branch above and by the
	// with-token branch itself — leaves credential.https://github.com.helper
	// multi-valued. A plain `git config --global <key> <value>` refuses to
	// overwrite a multi-valued key and exits 5, aborting the prepare script
	// under `set -euo pipefail`.
	t.Run("credential helper write uses --replace-all", func(t *testing.T) {
		provider := GitHubAuthProvider(map[string]string{"GH_TOKEN": "ghp_test"})
		vars := provider()
		setup := vars["github.auth_setup"]
		if !strings.Contains(setup, "git config --global --replace-all credential.https://github.com.helper") {
			t.Errorf("credential helper must be written with --replace-all, got %q", setup)
		}
	})
}

// TestGitHubAuthCredentialWriteIsIdempotent is a behavioural regression test: it
// runs the complete auth setup against a real git binary and a real (temporary)
// global config twice. The first setup leaves the key multi-valued, so the
// second setup proves that the write handles the persistent state. Asserting
// the flag string alone would not catch a future rewrite that drops back to a
// single-value write by another spelling — git's exit 5 is the contract.
func TestGitHubAuthCredentialWriteIsIdempotent(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}

	home := t.TempDir()
	bin := t.TempDir()
	ghPath := filepath.Join(bin, "gh")
	ghScript := `#!/bin/sh
case "$1 $2" in
  "config set")
    exit 0
    ;;
  "auth setup-git")
    git config --global --add credential.https://github.com.helper ""
    git config --global --add credential.https://github.com.helper "!/fake/gh auth git-credential"
    exit 0
    ;;
esac
exit 0
`
	if err := os.WriteFile(ghPath, []byte(ghScript), 0o755); err != nil {
		t.Fatalf("write fake gh: %v", err)
	}

	env := []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + home,
		"GH_TOKEN=ghp_test",
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
	runGit := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	setup := GitHubAuthProvider(map[string]string{"GH_TOKEN": "ghp_test"})()["github.auth_setup"]

	// Run the complete setup twice. The fake gh command models the extra values
	// that `gh auth setup-git` adds after the token helper write.
	for i := 1; i <= 2; i++ {
		cmd := exec.Command("sh", "-c", setup)
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("run %d: full auth setup failed: %v: %s", i, err, out)
		}
	}

	out, err := runGit("config", "--global", "--get-all", "credential.https://github.com.helper")
	if err != nil {
		t.Fatalf("reading back config failed: %v: %s", err, out)
	}
	values := strings.Split(strings.TrimRight(out, "\r\n"), "\n")
	if len(values) != 3 {
		t.Fatalf("expected the full setup to leave three helper values, got %d: %q", len(values), values)
	}
	if !strings.Contains(values[0], "x-access-token") ||
		values[1] != "" || values[2] != "!/fake/gh auth git-credential" {
		t.Errorf("unexpected helper values after full setup: %q", values)
	}
}
