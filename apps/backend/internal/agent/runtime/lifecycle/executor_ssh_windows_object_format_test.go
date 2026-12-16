package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// replaceWindowsGitOrigin rewrites the remote at its existing path so the
// retained checkout keeps the same configured origin URL.
func replaceWindowsGitOrigin(t *testing.T, root, format string) {
	t.Helper()
	origin := filepath.Join(root, "origin.git")
	seed := filepath.Join(root, "seed")
	if err := os.RemoveAll(origin); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(seed); err != nil {
		t.Fatal(err)
	}
	runWindowsTestGit(t, "init", "-q", "--bare", "-b", "main", "--object-format="+format, origin)
	runWindowsTestGit(t, "init", "-q", "-b", "main", "--object-format="+format, seed)
	if err := os.WriteFile(filepath.Join(seed, "README.md"), []byte("replacement\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runWindowsTestGit(t, "-C", seed, "add", ".")
	runWindowsTestGit(t, "-C", seed, "commit", "-q", "-m", "replacement")
	runWindowsTestGit(t, "-C", seed, "push", "-q", origin, "main")
}

func runWindowsPrepareFailure(t *testing.T, executor *SSHExecutor, client *ssh.Client, taskDir string,
	req *ExecutorCreateRequest, windows SSHRemotePlatform) (string, error) {
	t.Helper()
	var failedOutput string
	req.OnProgress = func(step PrepareStep, _, _ int) {
		if step.Status == PrepareStepFailed {
			failedOutput = step.Output
		}
	}
	err := executor.runPrepareScript(context.Background(), client, taskDir, req, windows, "")
	return failedOutput, err
}

// @covers AC-EXECUTORS-SSH-EXECUTOR-001.25
// @covers AC-EXECUTORS-SSH-EXECUTOR-001.27
func TestSSHWindowsExecObjectFormatRefMatching(t *testing.T) {
	requireWindowsExecution(t)
	client := newLocalWindowsSSHServer(t).dial(t)
	executor := NewSSHExecutor(nil, nil, nil, newTestLogger())
	windows := SSHRemotePlatform{GOOS: "windows", GOARCH: "amd64"}

	t.Run("exact ref alongside a suffix match", func(t *testing.T) {
		originRoot := filepath.Join(t.TempDir(), "origin")
		originURL := newWindowsGitOriginWithFormat(t, originRoot, "sha256")
		originPath := filepath.Join(originRoot, "origin.git")
		oid := runWindowsTestGit(t, "-C", originPath, "rev-parse", "refs/heads/main")
		runWindowsTestGit(t, "-C", originPath, "update-ref", "refs/heads/topic/refs/heads/main", oid)
		for _, shell := range windowsTestShells() {
			taskDir := filepath.Join(t.TempDir(), "task-ref-match")
			if err := os.MkdirAll(taskDir, 0o755); err != nil {
				t.Fatal(err)
			}
			req := &ExecutorCreateRequest{Metadata: map[string]interface{}{
				MetadataKeySSHShell: shell, "repository_clone_url": originURL,
				MetadataKeyBaseBranch: "main", MetadataKeyWorktreeBranch: "feature/ref-match",
			}}
			if err := executor.runPrepareScript(context.Background(), client, taskDir, req, windows, ""); err != nil {
				t.Fatalf("[%s] prepare with an exact ref and a suffix match: %v", shell, err)
			}
			if got := runWindowsTestGit(t, "-C", taskDir, "rev-parse", "--show-object-format"); got != "sha256" {
				t.Fatalf("[%s] object format = %q, want sha256", shell, got)
			}
			if got := runWindowsTestGit(t, "-C", taskDir, "branch", "--show-current"); got != "feature/ref-match" {
				t.Fatalf("[%s] branch = %q, want feature/ref-match", shell, got)
			}
		}
	})

	t.Run("suffix-only match reports a missing ref", func(t *testing.T) {
		originRoot := filepath.Join(t.TempDir(), "origin")
		originURL := newWindowsGitOriginWithFormat(t, originRoot, "sha1")
		originPath := filepath.Join(originRoot, "origin.git")
		oid := runWindowsTestGit(t, "-C", originPath, "rev-parse", "refs/heads/main")
		runWindowsTestGit(t, "-C", originPath, "update-ref", "refs/heads/topic/refs/heads/release", oid)
		runWindowsTestGit(t, "-C", originPath, "update-ref", "-d", "refs/heads/main")
		for _, shell := range windowsTestShells() {
			taskDir := filepath.Join(t.TempDir(), "task-suffix-only")
			if err := os.MkdirAll(taskDir, 0o755); err != nil {
				t.Fatal(err)
			}
			req := &ExecutorCreateRequest{Metadata: map[string]interface{}{
				MetadataKeySSHShell: shell, "repository_clone_url": originURL,
				MetadataKeyBaseBranch: "release",
			}}
			output, err := runWindowsPrepareFailure(t, executor, client, taskDir, req, windows)
			if err == nil {
				t.Fatalf("[%s] prepare selected a format from a suffix match", shell)
			}
			if !strings.Contains(output, "kandev: target base branch is missing") {
				t.Fatalf("[%s] failure output = %q, want a confirmed missing exact ref", shell, output)
			}
			if _, statErr := os.Stat(filepath.Join(taskDir, ".git")); !os.IsNotExist(statErr) {
				t.Fatalf("[%s] suffix-only probe created a repository: %v", shell, statErr)
			}
		}
	})
}

// @covers AC-EXECUTORS-SSH-EXECUTOR-001.27
func TestSSHWindowsExecLocalObjectFormatValidation(t *testing.T) {
	requireWindowsExecution(t)
	client := newLocalWindowsSSHServer(t).dial(t)
	// Older Git can echo an unrecognized --show-object-format flag and exit
	// successfully. The diagnostic must reject that output and report the
	// ordinary fetch failure.
	script := `$ErrorActionPreference = 'Stop'
function Invoke-KandevNative {
  param([Parameter(Mandatory = $true)][scriptblock]$Command)
  & cmd.exe /c exit 0
  Write-Output '--show-object-format'
}
` + sshWindowsObjectFormatHelpers + `
function Get-KandevRemoteObjectFormat {
  param([string]$Workspace, [string]$Remote, [string]$Ref)
  $script:__kProbeStatus = 0
  return 'sha256'
}
try {
  Write-KandevFetchFailure -Workspace 'C:\kandev\task' -Remote 'origin' -Ref 'refs/heads/main' -Label 'target base branch'
  Write-Output 'NO-THROW'
} catch {
  Write-Output ('THREW:' + $_.Exception.Message)
}
`
	for _, shell := range windowsTestShells() {
		stdout, stderr, err := runPowerShell(context.Background(), client, shell, script, false)
		if err != nil {
			t.Fatalf("[%s] script failed: %v\nstderr=%s", shell, err, stderr)
		}
		if !strings.Contains(stdout, "THREW:kandev: target base branch is unavailable") {
			t.Fatalf("[%s] output = %q, want the ordinary fetch failure", shell, stdout)
		}
		for _, unwanted := range []string{"retained checkout uses", "start a fresh task workspace", "--show-object-format"} {
			if strings.Contains(stdout, unwanted) {
				t.Fatalf("[%s] output = %q, must not contain %q", shell, stdout, unwanted)
			}
		}
	}
}

// @covers AC-EXECUTORS-SSH-WINDOWS-001.9
func TestSSHWindowsExecPrepareObjectFormatFailures(t *testing.T) {
	requireWindowsExecution(t)
	client := newLocalWindowsSSHServer(t).dial(t)
	executor := NewSSHExecutor(nil, nil, nil, newTestLogger())
	windows := SSHRemotePlatform{GOOS: "windows", GOARCH: "amd64"}

	t.Run("absent full ref", func(t *testing.T) {
		originURL := newWindowsGitOriginWithFormat(t, filepath.Join(t.TempDir(), "origin"), "sha256")
		for _, shell := range windowsTestShells() {
			taskDir := filepath.Join(t.TempDir(), "task-missing")
			if err := os.MkdirAll(taskDir, 0o755); err != nil {
				t.Fatal(err)
			}
			writeFixtureFile(t, filepath.Join(taskDir, ".kandev", "sessions", "session-1", "session.json"), "{}")
			req := &ExecutorCreateRequest{Metadata: map[string]interface{}{
				MetadataKeySSHShell: shell, "repository_clone_url": originURL,
				MetadataKeyBaseBranch: "release",
			}}
			output, err := runWindowsPrepareFailure(t, executor, client, taskDir, req, windows)
			if err == nil {
				t.Fatalf("[%s] prepare unexpectedly succeeded", shell)
			}
			if !strings.Contains(output, "kandev: target base branch is missing") {
				t.Fatalf("[%s] failure output = %q, want a confirmed missing branch", shell, output)
			}
			if _, statErr := os.Stat(filepath.Join(taskDir, ".git")); !os.IsNotExist(statErr) {
				t.Fatalf("[%s] failed probe created a repository: %v", shell, statErr)
			}
			if _, statErr := os.Stat(filepath.Join(taskDir, ".kandev", "sessions", "session-1", "session.json")); statErr != nil {
				t.Fatalf("[%s] failed probe removed session files: %v", shell, statErr)
			}
		}
	})

	t.Run("unavailable remote omits raw Git output", func(t *testing.T) {
		missingURL := "file:///" + filepath.ToSlash(filepath.Join(t.TempDir(), "sentinel-secret-missing.git"))
		for _, shell := range windowsTestShells() {
			taskDir := filepath.Join(t.TempDir(), "task-unavailable")
			if err := os.MkdirAll(taskDir, 0o755); err != nil {
				t.Fatal(err)
			}
			req := &ExecutorCreateRequest{Metadata: map[string]interface{}{
				MetadataKeySSHShell: shell, "repository_clone_url": missingURL,
				MetadataKeyBaseBranch: "main",
			}}
			output, err := runWindowsPrepareFailure(t, executor, client, taskDir, req, windows)
			if err == nil {
				t.Fatalf("[%s] prepare unexpectedly succeeded", shell)
			}
			if !strings.Contains(output, "kandev: target base branch is unavailable") {
				t.Fatalf("[%s] failure output = %q, want a stable unavailable reason", shell, output)
			}
			if strings.Contains(output, "sentinel-secret") {
				t.Fatalf("[%s] raw Git output leaked into prepare failure: %q", shell, output)
			}
		}
	})

	t.Run("retained checkout mismatch preserves local work", func(t *testing.T) {
		for _, shell := range windowsTestShells() {
			originRoot := filepath.Join(t.TempDir(), "origin-"+shell)
			originURL := newWindowsGitOriginWithFormat(t, originRoot, "sha1")
			taskDir := filepath.Join(t.TempDir(), "task-retained")
			if err := os.MkdirAll(taskDir, 0o755); err != nil {
				t.Fatal(err)
			}
			req := &ExecutorCreateRequest{Metadata: map[string]interface{}{
				MetadataKeySSHShell: shell, "repository_clone_url": originURL,
				MetadataKeyBaseBranch: "main", MetadataKeyWorktreeBranch: "feature/win-ssh",
			}}
			if err := executor.runPrepareScript(context.Background(), client, taskDir, req, windows, ""); err != nil {
				t.Fatalf("[%s] initial prepare: %v", shell, err)
			}
			if got := runWindowsTestGit(t, "-C", taskDir, "rev-parse", "--show-object-format"); got != "sha1" {
				t.Fatalf("[%s] starting object format = %q, want sha1", shell, got)
			}
			writeFixtureFile(t, filepath.Join(taskDir, "local.txt"), "local")
			head := runWindowsTestGit(t, "-C", taskDir, "rev-parse", "HEAD")
			replaceWindowsGitOrigin(t, originRoot, "sha256")

			req = &ExecutorCreateRequest{Metadata: map[string]interface{}{
				MetadataKeySSHShell: shell, "repository_clone_url": originURL,
				MetadataKeyBaseBranch: "main", MetadataKeyWorktreeBranch: "feature/win-ssh",
			}}
			output, err := runWindowsPrepareFailure(t, executor, client, taskDir, req, windows)
			if err == nil {
				t.Fatalf("[%s] prepare accepted a retained format mismatch", shell)
			}
			for _, want := range []string{"retained checkout uses sha1", "requires sha256", "start a fresh task workspace"} {
				if !strings.Contains(output, want) {
					t.Fatalf("[%s] failure output = %q, want %q", shell, output, want)
				}
			}
			if got := runWindowsTestGit(t, "-C", taskDir, "rev-parse", "HEAD"); got != head {
				t.Fatalf("[%s] mismatch moved HEAD from %q to %q", shell, head, got)
			}
			if data, readErr := os.ReadFile(filepath.Join(taskDir, "local.txt")); readErr != nil || strings.TrimSpace(string(data)) != "local" {
				t.Fatalf("[%s] mismatch lost local work: %q, %v", shell, data, readErr)
			}
		}
	})
}
