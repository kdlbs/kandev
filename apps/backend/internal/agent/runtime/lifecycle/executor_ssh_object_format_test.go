package lifecycle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// newSSHPrepareFixtureWithObjectFormat seeds a bare origin and a task
// workspace with the given Git object format. An empty format keeps the host
// default so the existing tests still exercise it.
func newSSHPrepareFixtureWithObjectFormat(t *testing.T, format string) (root, origin, workspace string) {
	t.Helper()
	root = t.TempDir()
	origin = filepath.Join(root, "origin.git")
	seed := filepath.Join(root, "seed")
	workspace = filepath.Join(root, "workspace")
	formatArgs := []string{}
	if format != "" {
		formatArgs = append(formatArgs, "--object-format="+format)
	}
	runIn(t, root, "git", append(append([]string{"init", "--quiet", "--bare", "--initial-branch=main"}, formatArgs...), origin)...)
	runIn(t, root, "git", append(append([]string{"init", "--quiet", "--initial-branch=main"}, formatArgs...), seed)...)
	runIn(t, seed, "git", "config", "user.email", "test@example.com")
	runIn(t, seed, "git", "config", "user.name", "Test")
	runIn(t, seed, "sh", "-c", "printf repository > README.md")
	runIn(t, seed, "git", "add", "README.md")
	runIn(t, seed, "git", "commit", "--quiet", "-m", "init")
	runIn(t, seed, "git", "remote", "add", "origin", origin)
	runIn(t, seed, "git", "push", "--quiet", "origin", "main")
	writeFixtureFile(t, filepath.Join(workspace, ".kandev", "sessions", "session-1", "session.json"), "{}")
	return root, origin, workspace
}

// replaceSSHPrepareOrigin rewrites the remote at its existing path so a
// retained checkout keeps the same configured origin URL while the remote
// repository changes object format.
func replaceSSHPrepareOrigin(t *testing.T, root, origin, format string) {
	t.Helper()
	if err := os.RemoveAll(origin); err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(root, "replacement-seed")
	runIn(t, root, "git", "init", "--quiet", "--bare", "--initial-branch=main", "--object-format="+format, origin)
	runIn(t, root, "git", "init", "--quiet", "--initial-branch=main", "--object-format="+format, seed)
	runIn(t, seed, "git", "config", "user.email", "test@example.com")
	runIn(t, seed, "git", "config", "user.name", "Test")
	runIn(t, seed, "sh", "-c", "printf replacement > README.md")
	runIn(t, seed, "git", "add", "README.md")
	runIn(t, seed, "git", "commit", "--quiet", "-m", "replacement")
	runIn(t, seed, "git", "remote", "add", "origin", origin)
	runIn(t, seed, "git", "push", "--quiet", "origin", "main")
}

func runResolvedSSHPrepare(t *testing.T, root, workspace string, metadata map[string]interface{}, extraEnv ...string) (string, error) {
	t.Helper()
	script, err := (&SSHExecutor{}).resolvePrepareScript(&ExecutorCreateRequest{
		TaskID:   "task-1",
		Metadata: metadata,
	}, workspace, "/remote/bin/agentctl")
	if err != nil {
		return "", err
	}
	cmd := exec.Command("bash", "-e", "-c", script)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), extraEnv...)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func requireGitAndBash(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
}

// @covers AC-EXECUTORS-SSH-EXECUTOR-001.25
func TestSSHDefaultPrepareScriptMatchesRemoteObjectFormat(t *testing.T) {
	requireGitAndBash(t)
	for _, tc := range []struct {
		name        string
		format      string
		hostDefault string
	}{
		{name: "sha1 remote on sha256 host default", format: "sha1", hostDefault: "sha256"},
		{name: "sha256 remote on sha1 host default", format: "sha256", hostDefault: "sha1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, origin, workspace := newSSHPrepareFixtureWithObjectFormat(t, tc.format)
			oid := strings.TrimSpace(string(runIn(t, origin, "git", "rev-parse", "refs/heads/main")))
			runIn(t, origin, "git", "update-ref", "refs/heads/topic/refs/heads/main", oid)
			metadata := map[string]interface{}{
				"repository_clone_url":     origin,
				MetadataKeyBaseBranch:      "main",
				MetadataKeyWorktreeBranch:  "feature/object-format",
				MetadataKeyRepoSetupScript: "printf setup > setup-marker",
			}
			output, err := runResolvedSSHPrepare(t, root, workspace, metadata, "GIT_DEFAULT_HASH="+tc.hostDefault)
			if err != nil {
				t.Fatalf("SSH prepare script failed: %v\n%s", err, output)
			}
			if got := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "--show-object-format"))); got != tc.format {
				t.Fatalf("repository object format = %q, want %q", got, tc.format)
			}
			if got := strings.TrimSpace(string(runIn(t, workspace, "git", "branch", "--show-current"))); got != "feature/object-format" {
				t.Fatalf("prepared branch = %q, want feature/object-format", got)
			}
			if got := strings.TrimSpace(string(runIn(t, workspace, "cat", "README.md"))); got != "repository" {
				t.Fatalf("prepared repository content = %q, want repository", got)
			}
			if got := strings.TrimSpace(string(runIn(t, workspace, "cat", "setup-marker"))); got != "setup" {
				t.Fatalf("setup marker = %q, want setup", got)
			}
			if _, err := os.Stat(filepath.Join(workspace, ".kandev", "sessions", "session-1", "session.json")); err != nil {
				t.Fatalf("prepare removed the task session files: %v", err)
			}
			runIn(t, workspace, "sh", "-c", "printf local > local.txt")
			output, err = runResolvedSSHPrepare(t, root, workspace, metadata, "GIT_DEFAULT_HASH="+tc.hostDefault)
			if err != nil {
				t.Fatalf("reused SSH prepare script failed: %v\n%s", err, output)
			}
			if got := strings.TrimSpace(string(runIn(t, workspace, "cat", "local.txt"))); got != "local" {
				t.Fatalf("reused workspace lost local file: %q", got)
			}
		})
	}
}

// @covers AC-EXECUTORS-SSH-EXECUTOR-001.26
// @covers AC-EXECUTORS-SSH-EXECUTOR-001.27
func TestSSHDefaultPrepareScriptReportsGitFailure(t *testing.T) {
	requireGitAndBash(t)
	t.Run("absent full ref", func(t *testing.T) {
		root, origin, workspace := newSSHPrepareFixtureWithObjectFormat(t, "sha1")
		metadata := map[string]interface{}{
			"repository_clone_url":     origin,
			MetadataKeyBaseBranch:      "release",
			MetadataKeyRepoSetupScript: "printf setup > setup-marker",
		}
		output, err := runResolvedSSHPrepare(t, root, workspace, metadata)
		if err == nil {
			t.Fatalf("prepare unexpectedly succeeded:\n%s", output)
		}
		if !strings.Contains(output, "kandev: target base branch is missing") {
			t.Fatalf("failure output = %q, want a confirmed missing branch", output)
		}
		if _, statErr := os.Stat(filepath.Join(workspace, ".git")); !os.IsNotExist(statErr) {
			t.Fatalf("failed probe created a repository: %v", statErr)
		}
		if _, statErr := os.Stat(filepath.Join(workspace, "setup-marker")); !os.IsNotExist(statErr) {
			t.Fatalf("failed probe ran repository setup: %v", statErr)
		}
		if _, statErr := os.Stat(filepath.Join(workspace, ".kandev", "sessions", "session-1", "session.json")); statErr != nil {
			t.Fatalf("failed probe removed session files: %v", statErr)
		}

		oid := strings.TrimSpace(string(runIn(t, origin, "git", "rev-parse", "refs/heads/main")))
		runIn(t, origin, "git", "update-ref", "refs/heads/release", oid)
		output, err = runResolvedSSHPrepare(t, root, workspace, metadata)
		if err != nil {
			t.Fatalf("retry after a failed probe failed: %v\n%s", err, output)
		}
		if got := strings.TrimSpace(string(runIn(t, workspace, "git", "branch", "--show-current"))); got != "release" {
			t.Fatalf("retry prepared branch = %q, want release", got)
		}
	})

	t.Run("unavailable remote omits raw Git output", func(t *testing.T) {
		root, _, workspace := newSSHPrepareFixtureWithObjectFormat(t, "sha1")
		output, err := runResolvedSSHPrepare(t, root, workspace, map[string]interface{}{
			"repository_clone_url": "file://" + filepath.Join(root, "sentinel-secret-missing.git"),
			MetadataKeyBaseBranch:  "main",
		})
		if err == nil {
			t.Fatalf("prepare unexpectedly succeeded:\n%s", output)
		}
		if !strings.Contains(output, "kandev: target base branch is unavailable") {
			t.Fatalf("failure output = %q, want a stable unavailable reason", output)
		}
		if strings.Contains(output, "sentinel-secret") {
			t.Fatalf("raw Git output leaked into prepare failure: %q", output)
		}
	})

	t.Run("inexact ref suffix does not select a format", func(t *testing.T) {
		root, origin, workspace := newSSHPrepareFixtureWithObjectFormat(t, "sha1")
		oid := strings.TrimSpace(string(runIn(t, origin, "git", "rev-parse", "refs/heads/main")))
		runIn(t, origin, "git", "update-ref", "refs/heads/topic/refs/heads/release", oid)
		output, err := runResolvedSSHPrepare(t, root, workspace, map[string]interface{}{
			"repository_clone_url": origin,
			MetadataKeyBaseBranch:  "release",
		})
		if err == nil {
			t.Fatalf("prepare selected a format from a suffix match:\n%s", output)
		}
		if !strings.Contains(output, "kandev: target base branch is missing") {
			t.Fatalf("failure output = %q, want a confirmed missing exact ref", output)
		}
		if _, statErr := os.Stat(filepath.Join(workspace, ".git")); !os.IsNotExist(statErr) {
			t.Fatalf("inexact probe created a repository: %v", statErr)
		}
	})

	t.Run("retained checkout mismatch preserves local work", func(t *testing.T) {
		root, origin, workspace := newSSHPrepareFixtureWithObjectFormat(t, "sha1")
		metadata := map[string]interface{}{
			"repository_clone_url":    origin,
			MetadataKeyBaseBranch:     "main",
			MetadataKeyWorktreeBranch: "feature/object-format",
		}
		if output, err := runResolvedSSHPrepare(t, root, workspace, metadata); err != nil {
			t.Fatalf("initial prepare failed: %v\n%s", err, output)
		}
		runIn(t, workspace, "sh", "-c", "printf local > local.txt")
		head := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "HEAD")))
		replaceSSHPrepareOrigin(t, root, origin, "sha256")

		output, err := runResolvedSSHPrepare(t, root, workspace, metadata)
		if err == nil {
			t.Fatalf("prepare accepted a retained format mismatch:\n%s", output)
		}
		for _, want := range []string{"retained checkout uses sha1", "requires sha256", "start a fresh task workspace"} {
			if !strings.Contains(output, want) {
				t.Fatalf("failure output = %q, want %q", output, want)
			}
		}
		if got := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "HEAD"))); got != head {
			t.Fatalf("mismatch moved HEAD from %q to %q", head, got)
		}
		if got := strings.TrimSpace(string(runIn(t, workspace, "cat", "local.txt"))); got != "local" {
			t.Fatalf("mismatch lost local file: %q", got)
		}
		if _, statErr := os.Stat(filepath.Join(workspace, ".kandev", "sessions", "session-1", "session.json")); statErr != nil {
			t.Fatalf("mismatch removed session files: %v", statErr)
		}
	})

	t.Run("retained missing branch reports an absent ref", func(t *testing.T) {
		root, origin, workspace := newSSHPrepareFixtureWithObjectFormat(t, "sha1")
		metadata := map[string]interface{}{
			"repository_clone_url":    origin,
			MetadataKeyBaseBranch:     "main",
			MetadataKeyWorktreeBranch: "feature/object-format",
		}
		if output, err := runResolvedSSHPrepare(t, root, workspace, metadata); err != nil {
			t.Fatalf("initial prepare failed: %v\n%s", err, output)
		}
		head := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "HEAD")))
		runIn(t, origin, "git", "update-ref", "-d", "refs/heads/main")

		output, err := runResolvedSSHPrepare(t, root, workspace, metadata)
		if err == nil {
			t.Fatalf("prepare accepted a retained missing branch:\n%s", output)
		}
		if !strings.Contains(output, "kandev: target base branch is missing") {
			t.Fatalf("failure output = %q, want a confirmed missing branch", output)
		}
		if got := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "HEAD"))); got != head {
			t.Fatalf("missing branch moved HEAD from %q to %q", head, got)
		}
	})

	t.Run("matching checkout survives a transient Git failure", func(t *testing.T) {
		root, origin, workspace := newSSHPrepareFixtureWithObjectFormat(t, "sha256")
		metadata := map[string]interface{}{
			"repository_clone_url":    origin,
			MetadataKeyBaseBranch:     "main",
			MetadataKeyWorktreeBranch: "feature/object-format",
		}
		if output, err := runResolvedSSHPrepare(t, root, workspace, metadata); err != nil {
			t.Fatalf("initial prepare failed: %v\n%s", err, output)
		}
		runIn(t, workspace, "sh", "-c", "printf local > local.txt")
		runIn(t, workspace, "git", "add", "local.txt")
		runIn(t, workspace, "git", "-c", "user.name=k", "-c", "user.email=k@example.com", "commit", "-q", "-m", "local work")
		head := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "HEAD")))

		offlineOrigin := origin + ".offline"
		runIn(t, root, "mv", origin, offlineOrigin)
		output, err := runResolvedSSHPrepare(t, root, workspace, metadata)
		if err == nil {
			t.Fatalf("offline prepare unexpectedly succeeded:\n%s", output)
		}
		if !strings.Contains(output, "kandev: target base branch is unavailable") {
			t.Fatalf("failure output = %q, want a fetch diagnostic", output)
		}
		if strings.Contains(output, "retained checkout uses") {
			t.Fatalf("transient failure was reported as a format mismatch: %q", output)
		}
		runIn(t, root, "mv", offlineOrigin, origin)
		if output, err := runResolvedSSHPrepare(t, root, workspace, metadata); err != nil {
			t.Fatalf("retry after transient failure failed: %v\n%s", err, output)
		}
		if got := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "HEAD"))); got != head {
			t.Fatalf("retry moved HEAD from %q to %q", head, got)
		}
		if got := strings.TrimSpace(string(runIn(t, workspace, "cat", "local.txt"))); got != "local" {
			t.Fatalf("retry lost local file: %q", got)
		}
		if got := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "--show-object-format"))); got != "sha256" {
			t.Fatalf("retry changed object format to %q", got)
		}
	})

	t.Run("unknown local format falls back to the fetch diagnostic", func(t *testing.T) {
		root, origin, workspace := newSSHPrepareFixtureWithObjectFormat(t, "sha1")
		metadata := map[string]interface{}{
			"repository_clone_url":    origin,
			MetadataKeyBaseBranch:     "main",
			MetadataKeyWorktreeBranch: "feature/object-format",
		}
		if output, err := runResolvedSSHPrepare(t, root, workspace, metadata); err != nil {
			t.Fatalf("initial prepare failed: %v\n%s", err, output)
		}
		head := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "HEAD")))

		realGit, err := exec.LookPath("git")
		if err != nil {
			t.Skip("git not available")
		}
		wrapperDir := filepath.Join(root, "fake-git")
		if err := os.MkdirAll(wrapperDir, 0o755); err != nil {
			t.Fatal(err)
		}
		wrapper := "#!/bin/sh\nfor arg in \"$@\"; do\n" +
			"  case \"$arg\" in\n" +
			"    fetch) exit 1 ;;\n" +
			"    --show-object-format) printf '%s\\n' '--show-object-format'; exit 0 ;;\n" +
			"  esac\n" +
			"done\n" +
			"exec " + shellQuote(realGit) + " \"$@\"\n"
		if err := os.WriteFile(filepath.Join(wrapperDir, "git"), []byte(wrapper), 0o755); err != nil {
			t.Fatal(err)
		}
		path := wrapperDir + string(os.PathListSeparator) + os.Getenv("PATH")
		output, err := runResolvedSSHPrepare(t, root, workspace, metadata, "PATH="+path)
		if err == nil {
			t.Fatalf("prepare with an unknown local format unexpectedly succeeded:\n%s", output)
		}
		if !strings.Contains(output, "kandev: target base branch is unavailable") {
			t.Fatalf("failure output = %q, want the ordinary fetch diagnostic", output)
		}
		for _, unwanted := range []string{"retained checkout uses", "start a fresh task workspace", "--show-object-format"} {
			if strings.Contains(output, unwanted) {
				t.Fatalf("failure output = %q, must not contain %q", output, unwanted)
			}
		}
		if got := strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "HEAD"))); got != head {
			t.Fatalf("fetch failure moved HEAD from %q to %q", head, got)
		}
	})
}

// @covers AC-EXECUTORS-SSH-EXECUTOR-001.28
func TestSSHPrepareScriptUpgradesPriorBuiltin(t *testing.T) {
	template, err := os.ReadFile(filepath.Join("testdata", "ssh-prepare-pre-object-format.sh"))
	if err != nil {
		t.Fatal(err)
	}
	prior := string(template)
	if !isLegacySSHPrepareScript(prior) {
		t.Fatal("captured prior script does not match the recognized legacy checksum")
	}
	unbraced := strings.ReplaceAll(prior,
		"+refs/heads/${repository_branch}:refs/remotes/origin/${repository_branch}",
		"+refs/heads/$repository_branch:refs/remotes/origin/$repository_branch")
	if unbraced == prior {
		t.Fatal("prior script does not contain the managed fetch refspec")
	}

	for _, tc := range []struct{ name, script string }{
		{name: "braced snapshot", script: prior},
		{name: "unbraced snapshot", script: unbraced},
	} {
		t.Run(tc.name, func(t *testing.T) {
			posix, err := (&SSHExecutor{}).resolvePrepareScript(&ExecutorCreateRequest{
				Metadata: map[string]interface{}{MetadataKeySetupScript: tc.script},
			}, "/remote/task", "")
			if err != nil {
				t.Fatalf("resolvePrepareScript() error = %v", err)
			}
			for _, want := range []string{"kandev_probe_object_format", "ls-remote --exit-code --refs", "--object-format=sha256"} {
				if !strings.Contains(posix, want) {
					t.Fatalf("upgraded POSIX script missing %q:\n%s", want, posix)
				}
			}

			windows, err := (&SSHExecutor{}).resolveWindowsPrepareScript(&ExecutorCreateRequest{
				Metadata: map[string]interface{}{MetadataKeySetupScript: tc.script},
			}, `C:\kandev\task`)
			if err != nil {
				t.Fatalf("resolveWindowsPrepareScript() error = %v", err)
			}
			for _, want := range []string{"Get-KandevRemoteObjectFormat", "--object-format=sha256"} {
				if !strings.Contains(windows, want) {
					t.Fatalf("upgraded Windows script missing %q:\n%s", want, windows)
				}
			}
		})
	}

	t.Run("custom change preserves the stored script", func(t *testing.T) {
		custom := prior + "\nprintf custom > custom-marker\n"
		posix, err := (&SSHExecutor{}).resolvePrepareScript(&ExecutorCreateRequest{
			Metadata: map[string]interface{}{MetadataKeySetupScript: custom},
		}, "/remote/task", "")
		if err != nil {
			t.Fatalf("resolvePrepareScript() error = %v", err)
		}
		if strings.Contains(posix, "kandev_probe_object_format") {
			t.Fatal("a customized script was replaced by the current built-in")
		}
		if !strings.Contains(posix, "custom-marker") {
			t.Fatalf("custom change was dropped:\n%s", posix)
		}
		if strings.Contains(posix, "+refs/heads/$repository_branch:") {
			t.Fatalf("stored legacy refspec was not repaired:\n%s", posix)
		}

		windows, err := (&SSHExecutor{}).resolveWindowsPrepareScript(&ExecutorCreateRequest{
			Metadata: map[string]interface{}{MetadataKeySetupScript: custom},
		}, `C:\kandev\task`)
		if err != nil {
			t.Fatalf("resolveWindowsPrepareScript() error = %v", err)
		}
		if strings.Contains(windows, "Get-KandevRemoteObjectFormat") || !strings.Contains(windows, "custom-marker") {
			t.Fatalf("custom Windows script was not preserved:\n%s", windows)
		}
	})

	t.Run("empty script uses the current built-in", func(t *testing.T) {
		posix, err := (&SSHExecutor{}).resolvePrepareScript(&ExecutorCreateRequest{}, "/remote/task", "")
		if err != nil {
			t.Fatalf("resolvePrepareScript() error = %v", err)
		}
		if !strings.Contains(posix, "kandev_probe_object_format") {
			t.Fatalf("empty script did not select the current built-in:\n%s", posix)
		}
	})
}
