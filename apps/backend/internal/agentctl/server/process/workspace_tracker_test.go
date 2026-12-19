package process

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/subproc"
)

// setupTestRepo creates a git repository with a remote for testing.
// Returns the repo path and a cleanup function.
// isolateTestGitEnv unsets GIT_* env vars that may be set by parent git hooks
// (pre-commit). This protects both test helper commands AND the WorkspaceTracker's
// internal git commands from operating on the wrong repository.
// Cannot use t.Setenv("", "") because GIT_DIR="" makes git fail differently.
func isolateTestGitEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE",
		"GIT_AUTHOR_DATE", "GIT_COMMITTER_DATE",
	} {
		if val, ok := os.LookupEnv(key); ok {
			_ = os.Unsetenv(key)
			t.Cleanup(func() { _ = os.Setenv(key, val) })
		}
	}
}

func setupTestRepo(t *testing.T) (string, func()) {
	t.Helper()
	localDir, _, cleanup := setupTestRepoWithRemote(t)
	return localDir, cleanup
}

func setupTestRepoWithRemote(t *testing.T) (localDir, remoteDir string, cleanup func()) {
	t.Helper()

	isolateTestGitEnv(t)

	// Create temp directory for the "remote" bare repo
	remoteDir, err := os.MkdirTemp("", "test-remote-*")
	if err != nil {
		t.Fatalf("failed to create remote dir: %v", err)
	}

	// Create temp directory for the local repo
	localDir, err = os.MkdirTemp("", "test-local-*")
	if err != nil {
		_ = os.RemoveAll(remoteDir)
		t.Fatalf("failed to create local dir: %v", err)
	}

	cleanup = func() {
		_ = os.RemoveAll(remoteDir)
		_ = os.RemoveAll(localDir)
	}

	// Initialize bare remote repo with explicit branch name for consistency
	runGit(t, remoteDir, "init", "--bare", "--initial-branch=main")

	// Initialize local repo with explicit branch name
	runGit(t, localDir, "init", "--initial-branch=main")
	runGit(t, localDir, "config", "user.email", "test@test.com")
	runGit(t, localDir, "config", "user.name", "Test User")
	runGit(t, localDir, "config", "core.hooksPath", "/dev/null") // Disable hooks in test repo
	// Pin line-ending handling so on-disk content survives commit/checkout
	// roundtrips byte-for-byte. Without this, Windows defaults to
	// core.autocrlf=true and converts LF to CRLF on checkout, which breaks
	// tests that compare os.ReadFile output against an LF-only literal.
	runGit(t, localDir, "config", "core.autocrlf", "false")
	runGit(t, localDir, "config", "core.eol", "lf")

	// Create initial commit
	writeFile(t, localDir, "README.md", "# Test Repo")
	runGit(t, localDir, "add", ".")
	runGit(t, localDir, "commit", "-m", "Initial commit")

	// Add remote and push
	runGit(t, localDir, "remote", "add", "origin", localGitRemoteURL(remoteDir))
	runGit(t, localDir, "push", "-u", "origin", "main")

	return localDir, remoteDir, cleanup
}

// localGitRemoteURL makes temporary repository paths explicit file URLs. Git
// can parse a Windows drive prefix as an SSH host when it is used as a remote.
func localGitRemoteURL(path string) string {
	path = strings.ReplaceAll(path, `\`, "/")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// localGitRemotePath keeps temporary repository paths in the form that Git
// recognizes as local paths on every platform.
func localGitRemotePath(path string) string {
	return filepath.ToSlash(path)
}

func TestLocalGitRemotePathUsesForwardSlashes(t *testing.T) {
	remotePath := filepath.Join(t.TempDir(), "remote.git")
	if got := localGitRemotePath(remotePath); strings.ContainsRune(got, '\\') {
		t.Fatalf("localGitRemotePath(%q) = %q, want forward slashes", remotePath, got)
	}
}

func TestLocalGitRemoteURLUsesFileURI(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{
			name: "Windows drive path",
			path: `C:\Temp dir\remote.git`,
			want: "file:///C:/Temp%20dir/remote.git",
		},
		{
			name: "POSIX path",
			path: "/tmp/remote repo.git",
			want: "file:///tmp/remote%20repo.git",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := localGitRemoteURL(tt.path); got != tt.want {
				t.Fatalf("localGitRemoteURL(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	// Use git -C flag to ensure we're in the right directory
	// This is more reliable than cmd.Dir as it prevents git from
	// walking up to find a parent .git directory
	// Force unsigned commits/tags for test repos so tests are hermetic and do not
	// depend on user-level signing keys (GPG/SSH).
	fullArgs := append([]string{
		"-C", dir,
		"-c", "commit.gpgsign=false",
		"-c", "tag.gpgsign=false",
	}, args...)
	cmd := exec.Command("git", fullArgs...)
	// Filter out GIT_* env vars (GIT_DIR, GIT_WORK_TREE, GIT_INDEX_FILE, etc.)
	// that git sets when running hooks. Without this, test git commands leak into
	// the parent repo when executed from a pre-commit hook context because GIT_DIR
	// overrides the -C flag.
	cmd.Env = hermeticTestGitEnv(os.Environ())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\nOutput: %s", args, err, out)
	}
	return string(out)
}

// filterTestGitEnv removes GIT_* environment variables that can leak from
// parent processes (especially git hooks) and cause test git operations to
// modify the wrong repository.
func filterTestGitEnv(env []string) []string {
	result := make([]string, 0, len(env))
	for _, e := range env {
		if strings.HasPrefix(e, "GIT_") {
			continue
		}
		result = append(result, e)
	}
	return result
}

// hermeticTestGitEnv keeps repository fixtures independent from the runner's
// Git configuration and authentication helpers. A global hook or credential
// manager can otherwise block a local file-transport command indefinitely.
func hermeticTestGitEnv(env []string) []string {
	clean := filterTestGitEnv(env)
	clean = append(clean,
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
	)
	return subproc.PrepareGitEnvironment(clean)
}

func TestHermeticTestGitEnvDisablesAmbientGitConfiguration(t *testing.T) {
	env := hermeticTestGitEnv([]string{
		"GIT_CONFIG_GLOBAL=ambient-global-config",
		"GIT_TERMINAL_PROMPT=1",
		"GCM_INTERACTIVE=Always",
		"KEEP_ME=yes",
	})
	values := environmentMap(env)

	if values["GIT_CONFIG_GLOBAL"] != os.DevNull {
		t.Fatalf("GIT_CONFIG_GLOBAL = %q, want %q", values["GIT_CONFIG_GLOBAL"], os.DevNull)
	}
	if values["GIT_CONFIG_NOSYSTEM"] != "1" {
		t.Fatalf("GIT_CONFIG_NOSYSTEM = %q, want 1", values["GIT_CONFIG_NOSYSTEM"])
	}
	if values["GIT_TERMINAL_PROMPT"] != "0" {
		t.Fatalf("GIT_TERMINAL_PROMPT = %q, want 0", values["GIT_TERMINAL_PROMPT"])
	}
	if values["GCM_INTERACTIVE"] != "Never" {
		t.Fatalf("GCM_INTERACTIVE = %q, want Never", values["GCM_INTERACTIVE"])
	}
	if values["KEEP_ME"] != "yes" {
		t.Fatalf("KEEP_ME = %q, want yes", values["KEEP_ME"])
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write file %s: %v", name, err)
	}
}

func TestRunGit_DisablesCommitSigning(t *testing.T) {
	repoDir, err := os.MkdirTemp("", "test-signing-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(repoDir) }()

	runGit(t, repoDir, "init", "--initial-branch=main")
	runGit(t, repoDir, "config", "user.email", "test@test.com")
	runGit(t, repoDir, "config", "user.name", "Test User")
	runGit(t, repoDir, "config", "core.hooksPath", os.DevNull)
	runGit(t, repoDir, "config", "commit.gpgsign", "true")
	runGit(t, repoDir, "config", "gpg.format", "ssh")
	runGit(t, repoDir, "config", "user.signingkey", "~/.ssh/id_ed25519.pub")

	writeFile(t, repoDir, "README.md", "# Signing Override Test")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "Unsigned test commit")

	head := strings.TrimSpace(runGit(t, repoDir, "rev-parse", "HEAD"))
	if head == "" {
		t.Fatal("expected HEAD commit SHA to be present")
	}
}

func TestIsOnRemote(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)
	ctx := context.Background()

	// Get the initial commit SHA (which is on origin/main)
	initialSHA := runGit(t, repoDir, "rev-parse", "HEAD")
	initialSHA = initialSHA[:len(initialSHA)-1] // trim newline

	// Test: initial commit should be on remote
	if !wt.isOnRemote(ctx, initialSHA) {
		t.Errorf("expected initial commit %s to be on remote", initialSHA)
	}

	// Create a local commit (not pushed)
	writeFile(t, repoDir, "local.txt", "local content")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "Local commit")

	localSHA := runGit(t, repoDir, "rev-parse", "HEAD")
	localSHA = localSHA[:len(localSHA)-1]

	// Test: local commit should NOT be on remote
	if wt.isOnRemote(ctx, localSHA) {
		t.Errorf("expected local commit %s to NOT be on remote", localSHA)
	}

	// Push the local commit
	runGit(t, repoDir, "push")

	// Test: after push, commit should be on remote
	if !wt.isOnRemote(ctx, localSHA) {
		t.Errorf("expected pushed commit %s to be on remote", localSHA)
	}
}

func TestFilterLocalCommits(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)
	ctx := context.Background()

	// Get initial commit SHA
	initialSHA := runGit(t, repoDir, "rev-parse", "HEAD")
	initialSHA = initialSHA[:len(initialSHA)-1]

	// Create two local commits
	writeFile(t, repoDir, "file1.txt", "content1")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "Local commit 1")
	local1SHA := runGit(t, repoDir, "rev-parse", "HEAD")
	local1SHA = local1SHA[:len(local1SHA)-1]

	writeFile(t, repoDir, "file2.txt", "content2")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "Local commit 2")
	local2SHA := runGit(t, repoDir, "rev-parse", "HEAD")
	local2SHA = local2SHA[:len(local2SHA)-1]

	// Create test commits slice with mix of remote and local commits
	commits := []*streams.GitCommitNotification{
		{CommitSHA: initialSHA, Message: "Initial commit", Timestamp: time.Now()},
		{CommitSHA: local1SHA, Message: "Local commit 1", Timestamp: time.Now()},
		{CommitSHA: local2SHA, Message: "Local commit 2", Timestamp: time.Now()},
	}

	// Filter commits
	filtered := wt.filterLocalCommits(ctx, commits)

	// Should only have the 2 local commits, not the initial (remote) commit
	if len(filtered) != 2 {
		t.Errorf("expected 2 local commits, got %d", len(filtered))
	}

	for _, c := range filtered {
		if c.CommitSHA == initialSHA {
			t.Errorf("initial commit should have been filtered out")
		}
	}
}

func TestGetGitStatus_AheadBehindWithoutUpstream(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)
	ctx := context.Background()

	// Create a new branch without setting upstream
	runGit(t, repoDir, "checkout", "-b", "feature-branch")

	// Make a local commit
	writeFile(t, repoDir, "feature.txt", "feature content")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "Feature commit")

	// Get git status - should still calculate ahead/behind against origin/main
	status, err := wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("failed to get git status: %v", err)
	}

	// Should be 1 ahead of origin/main
	if status.Ahead != 1 {
		t.Errorf("expected ahead=1, got %d", status.Ahead)
	}

	// Should be 0 behind
	if status.Behind != 0 {
		t.Errorf("expected behind=0, got %d", status.Behind)
	}

	// Branch should be feature-branch
	if status.Branch != "feature-branch" {
		t.Errorf("expected branch=feature-branch, got %s", status.Branch)
	}
}

func TestGetGitStatus_ReportsUpstreamHeadForHistoryStates(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)
	ctx := context.Background()

	runGit(t, repoDir, "checkout", "-b", "feature/pr")
	runGit(t, repoDir, "push", "-u", "origin", "feature/pr")
	pushedHead := strings.TrimSpace(runGit(t, repoDir, "rev-parse", "HEAD"))

	status, err := wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("getGitStatus (aligned): %v", err)
	}
	if got := remoteHeadFromWire(t, status); got != pushedHead {
		t.Fatalf("remote_head_commit (aligned) = %q, want %q", got, pushedHead)
	}

	writeFile(t, repoDir, "local.txt", "local")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "local contribution")
	status, err = wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("getGitStatus (local ahead): %v", err)
	}
	if got := remoteHeadFromWire(t, status); got != pushedHead {
		t.Fatalf("remote_head_commit (local ahead) = %q, want %q", got, pushedHead)
	}

	remoteURL := strings.TrimSpace(runGit(t, repoDir, "remote", "get-url", "origin"))
	providerRoot := t.TempDir()
	runGit(t, providerRoot, "clone", remoteURL, "provider")
	providerDir := filepath.Join(providerRoot, "provider")
	runGit(t, providerDir, "config", "user.email", "provider@test.com")
	runGit(t, providerDir, "config", "user.name", "Provider User")
	runGit(t, providerDir, "config", "core.hooksPath", os.DevNull)
	runGit(t, providerDir, "checkout", "-b", "feature/pr", "origin/feature/pr")
	writeFile(t, providerDir, "provider.txt", "provider")
	runGit(t, providerDir, "add", ".")
	runGit(t, providerDir, "commit", "-m", "provider contribution")
	providerHead := strings.TrimSpace(runGit(t, providerDir, "rev-parse", "HEAD"))
	runGit(t, providerDir, "push", "origin", "HEAD:feature/pr")
	runGit(t, repoDir, "fetch", "origin")

	status, err = wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("getGitStatus (provider ahead): %v", err)
	}
	if got := remoteHeadFromWire(t, status); got != providerHead {
		t.Fatalf("remote_head_commit (provider ahead) = %q, want %q", got, providerHead)
	}

	runGit(t, providerDir, "checkout", "--orphan", "rewritten")
	runGit(t, providerDir, "rm", "-rf", ".")
	writeFile(t, providerDir, "rewritten.txt", "rewritten")
	runGit(t, providerDir, "add", ".")
	runGit(t, providerDir, "commit", "-m", "rewritten contribution")
	rewrittenHead := strings.TrimSpace(runGit(t, providerDir, "rev-parse", "HEAD"))
	runGit(t, providerDir, "push", "--force", "origin", "HEAD:feature/pr")
	runGit(t, repoDir, "fetch", "origin")

	status, err = wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("getGitStatus (diverged): %v", err)
	}
	if got := remoteHeadFromWire(t, status); got != rewrittenHead {
		t.Fatalf("remote_head_commit (diverged) = %q, want %q", got, rewrittenHead)
	}
}

func remoteHeadFromWire(t *testing.T, status types.GitStatusUpdate) string {
	t.Helper()
	wire, err := json.Marshal(status)
	if err != nil {
		t.Fatalf("marshal git status: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(wire, &payload); err != nil {
		t.Fatalf("unmarshal git status: %v", err)
	}
	value, ok := payload["remote_head_commit"].(string)
	if !ok {
		t.Fatalf("remote_head_commit missing from git status: %s", wire)
	}
	return value
}

// TestGetGitStatus_AheadBehindAfterRebase verifies that ahead/behind counts
// reflect divergence from the base branch (origin/main), not the remote tracking
// branch. After a rebase, the remote tracking branch has stale SHAs, so comparing
// against it produces inflated counts.
func TestGetGitStatus_AheadBehindAfterRebase(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)
	ctx := context.Background()

	// Create a feature branch with upstream tracking
	runGit(t, repoDir, "checkout", "-b", "feature-rebase")
	runGit(t, repoDir, "push", "-u", "origin", "feature-rebase")

	// Make 2 commits on the feature branch
	writeFile(t, repoDir, "feature1.txt", "feature 1")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "Feature commit 1")

	writeFile(t, repoDir, "feature2.txt", "feature 2")
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "Feature commit 2")

	// Push feature commits so remote tracking branch has them
	runGit(t, repoDir, "push")

	// Switch to main, add commits, push
	runGit(t, repoDir, "checkout", "main")
	for i := 0; i < 5; i++ {
		writeFile(t, repoDir, "main"+string(rune('0'+i))+".txt", "main content")
		runGit(t, repoDir, "add", ".")
		runGit(t, repoDir, "commit", "-m", "Main commit")
	}
	runGit(t, repoDir, "push")

	// Switch back to feature and rebase onto main
	runGit(t, repoDir, "checkout", "feature-rebase")
	runGit(t, repoDir, "fetch", "origin")
	runGit(t, repoDir, "rebase", "origin/main")

	// Now: local feature-rebase has 2 feature commits on top of main (rebased)
	// But origin/feature-rebase still points to old pre-rebase commits
	// git rev-list --left-right --count feature-rebase...origin/feature-rebase
	// would show ~7 ahead (2 rebased + 5 main commits), not 2

	status, err := wt.getGitStatus(ctx)
	if err != nil {
		t.Fatalf("failed to get git status: %v", err)
	}

	// Should be 2 ahead of origin/main (the 2 feature commits)
	if status.Ahead != 2 {
		t.Errorf("expected ahead=2, got %d", status.Ahead)
	}

	// Should be 0 behind origin/main (just rebased)
	if status.Behind != 0 {
		t.Errorf("expected behind=0, got %d", status.Behind)
	}
}

// TestFilterLocalCommits_PullAndResetScenario tests the exact scenario where:
// 1. Session starts at commit X
// 2. Upstream (origin/main) gets new commits
// 3. User does git fetch && git reset --hard origin/main
// 4. The upstream commits should be filtered out
func TestFilterLocalCommits_PullAndResetScenario(t *testing.T) {
	isolateTestGitEnv(t)

	// Create temp directories
	remoteDir, err := os.MkdirTemp("", "test-remote-*")
	if err != nil {
		t.Fatalf("failed to create remote dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(remoteDir) }()

	localDir, err := os.MkdirTemp("", "test-local-*")
	if err != nil {
		t.Fatalf("failed to create local dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(localDir) }()

	// Another clone to simulate upstream changes
	upstreamClone, err := os.MkdirTemp("", "test-upstream-*")
	if err != nil {
		t.Fatalf("failed to create upstream clone dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(upstreamClone) }()

	// Initialize bare remote repo with explicit branch name
	runGit(t, remoteDir, "init", "--bare", "--initial-branch=main")

	// Initialize local repo (the "session" repo) with explicit branch name
	runGit(t, localDir, "init", "--initial-branch=main")
	runGit(t, localDir, "config", "user.email", "test@test.com")
	runGit(t, localDir, "config", "user.name", "Test User")
	runGit(t, localDir, "config", "core.hooksPath", "/dev/null") // Disable hooks in test repo
	writeFile(t, localDir, "README.md", "# Test Repo")
	runGit(t, localDir, "add", ".")
	runGit(t, localDir, "commit", "-m", "Initial commit (X)")
	runGit(t, localDir, "remote", "add", "origin", localGitRemoteURL(remoteDir))
	runGit(t, localDir, "push", "-u", "origin", "main")

	// Record the starting point (commit X)
	startingSHA := runGit(t, localDir, "rev-parse", "HEAD")
	startingSHA = startingSHA[:len(startingSHA)-1]

	// Clone to upstream clone and make commits there (simulating main evolving)
	runGit(t, upstreamClone, "clone", localGitRemoteURL(remoteDir), ".")
	runGit(t, upstreamClone, "config", "user.email", "upstream@test.com")
	runGit(t, upstreamClone, "config", "user.name", "Upstream User")
	runGit(t, upstreamClone, "config", "core.hooksPath", "/dev/null") // Disable hooks in test repo

	// Make upstream commits Y and Z
	writeFile(t, upstreamClone, "upstream1.txt", "upstream content 1")
	runGit(t, upstreamClone, "add", ".")
	runGit(t, upstreamClone, "commit", "-m", "Upstream commit Y")
	// Note: We don't need to capture Y's SHA, just Z's for verification

	writeFile(t, upstreamClone, "upstream2.txt", "upstream content 2")
	runGit(t, upstreamClone, "add", ".")
	runGit(t, upstreamClone, "commit", "-m", "Upstream commit Z")
	upstreamZ := runGit(t, upstreamClone, "rev-parse", "HEAD")
	upstreamZ = upstreamZ[:len(upstreamZ)-1]

	// Push upstream commits
	runGit(t, upstreamClone, "push")

	// Now in the local repo (session), fetch and reset to origin/main
	runGit(t, localDir, "fetch", "origin")
	runGit(t, localDir, "reset", "--hard", "origin/main")

	// Verify HEAD is now at Z
	currentHead := runGit(t, localDir, "rev-parse", "HEAD")
	currentHead = currentHead[:len(currentHead)-1]
	if currentHead != upstreamZ {
		t.Fatalf("expected HEAD to be at %s, got %s", upstreamZ, currentHead)
	}

	// Create workspace tracker and test filtering
	log := newTestLogger(t)
	wt := NewWorkspaceTracker(localDir, log)
	ctx := context.Background()

	// Simulate what checkGitChanges would do: get commits since starting point
	commits := wt.getCommitsSince(ctx, startingSHA)

	// Should have 2 commits (Y and Z)
	if len(commits) != 2 {
		t.Fatalf("expected 2 commits since starting point, got %d", len(commits))
	}

	// Filter local commits - should filter out ALL of them since they're on remote
	filtered := wt.filterLocalCommits(ctx, commits)

	// Should have 0 commits after filtering (all are upstream commits)
	if len(filtered) != 0 {
		t.Errorf("expected 0 local commits after filtering upstream, got %d", len(filtered))
		for _, c := range filtered {
			t.Errorf("  unexpected commit: %s - %s", c.CommitSHA[:8], c.Message)
		}
	}
}

func TestGetFileContent_BinaryDetection(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)

	// Test 1: Valid UTF-8 text file returns isBinary=false with raw content
	textContent := "Hello, world!\nLine 2\n"
	writeFile(t, repoDir, "text.txt", textContent)

	content, size, isBinary, _, err := wt.GetFileContent("text.txt")
	if err != nil {
		t.Fatalf("GetFileContent(text.txt) error: %v", err)
	}
	if isBinary {
		t.Error("expected isBinary=false for text file")
	}
	if content != textContent {
		t.Errorf("expected content %q, got %q", textContent, content)
	}
	if size != int64(len(textContent)) {
		t.Errorf("expected size %d, got %d", len(textContent), size)
	}

	// Test 2: Non-UTF-8 binary file returns isBinary=true with base64-encoded content
	binaryContent := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0xFF, 0xFE}
	if err := os.WriteFile(filepath.Join(repoDir, "image.png"), binaryContent, 0o644); err != nil {
		t.Fatalf("failed to write binary file: %v", err)
	}

	content, size, isBinary, _, err = wt.GetFileContent("image.png")
	if err != nil {
		t.Fatalf("GetFileContent(image.png) error: %v", err)
	}
	if !isBinary {
		t.Error("expected isBinary=true for binary file")
	}
	if size != int64(len(binaryContent)) {
		t.Errorf("expected size %d, got %d", len(binaryContent), size)
	}

	// Verify content is valid base64 that decodes to original bytes
	decoded, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		t.Fatalf("failed to decode base64 content: %v", err)
	}
	if string(decoded) != string(binaryContent) {
		t.Errorf("decoded content doesn't match original binary")
	}

	// Test 3: Empty file returns isBinary=false
	writeFile(t, repoDir, "empty.txt", "")

	_, _, isBinary, _, err = wt.GetFileContent("empty.txt")
	if err != nil {
		t.Fatalf("GetFileContent(empty.txt) error: %v", err)
	}
	if isBinary {
		t.Error("expected isBinary=false for empty file")
	}

	// Test 4: Path traversal is rejected
	_, _, _, _, err = wt.GetFileContent("../../etc/passwd")
	if err == nil {
		t.Error("expected error for path traversal, got nil")
	}
}

func TestGetFileContent_ExternalAbsolutePath(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	externalDir := t.TempDir()
	externalPath := filepath.Join(externalDir, "sprite-doc.txt")
	externalContent := "outside workspace\n"
	if err := os.WriteFile(externalPath, []byte(externalContent), 0o644); err != nil {
		t.Fatalf("failed to write external file: %v", err)
	}

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)

	content, size, isBinary, resolvedPath, err := wt.GetFileContent(externalPath)
	if err != nil {
		t.Fatalf("GetFileContent(external absolute path) error: %v", err)
	}
	if content != externalContent {
		t.Fatalf("content = %q, want %q", content, externalContent)
	}
	if size != int64(len(externalContent)) {
		t.Fatalf("size = %d, want %d", size, len(externalContent))
	}
	if isBinary {
		t.Fatal("expected text file to not be binary")
	}
	if resolvedPath != "" {
		t.Fatalf("resolvedPath = %q, want empty for external file", resolvedPath)
	}

	_, _, _, _, err = wt.GetFileContent(externalDir)
	if err == nil {
		t.Fatal("expected error for external absolute directory")
	}

	_, _, _, _, err = wt.GetFileContent(filepath.Join(externalDir, "missing.txt"))
	if err == nil {
		t.Fatal("expected error for missing external absolute file")
	}
}

// TestGetFileContent_StripsReadSelector covers the file-open boundary fix: a
// path carrying an omp read-selector (e.g. "<file>:43-94") must still open,
// both for an in-workspace file and for an external absolute file (the
// CLAUDE.md:93-113 "path traversal detected" repro).
func TestGetFileContent_StripsReadSelector(t *testing.T) {
	workDir, wt := setupTestDir(t)

	inside := filepath.Join(workDir, "notes.txt")
	insideContent := "l1\nl2\nl3\nl4\n"
	if err := os.WriteFile(inside, []byte(insideContent), 0o644); err != nil {
		t.Fatalf("write in-workspace file: %v", err)
	}
	content, _, _, _, err := wt.GetFileContent("notes.txt:2-3")
	if err != nil {
		t.Fatalf("GetFileContent(in-workspace + selector) error: %v", err)
	}
	if content != insideContent {
		t.Fatalf("content = %q, want full file %q", content, insideContent)
	}

	externalDir := t.TempDir()
	externalPath := filepath.Join(externalDir, "CLAUDE.md")
	externalContent := "global config\n"
	if err := os.WriteFile(externalPath, []byte(externalContent), 0o644); err != nil {
		t.Fatalf("write external file: %v", err)
	}
	content, _, _, _, err = wt.GetFileContent(externalPath + ":93-113")
	if err != nil {
		t.Fatalf("GetFileContent(external absolute + selector) error: %v", err)
	}
	if content != externalContent {
		t.Fatalf("content = %q, want %q", content, externalContent)
	}
}

// TestGetFileContent_ExpandsTildeWithMultiRange covers OMP reads that arrive as
// a "~"-prefixed home path with a multi-range selector
// (e.g. "~/.kandev/x/README.md:16-20,32-40,69-69,85-96"): the tilde must be
// expanded and the whole multi-range selector stripped for the open to succeed.
func TestGetFileContent_ExpandsTildeWithMultiRange(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)        // os.UserHomeDir() on unix/macOS
	t.Setenv("USERPROFILE", home) // os.UserHomeDir() on Windows
	sub := filepath.Join(home, "notes")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	want := "global config\n"
	if err := os.WriteFile(filepath.Join(sub, "GLOBAL.md"), []byte(want), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, wt := setupTestDir(t)
	got, _, _, _, err := wt.GetFileContent("~/notes/GLOBAL.md:16-20,32-40,69-69,85-96")
	if err != nil {
		t.Fatalf("GetFileContent(tilde + multi-range) error: %v", err)
	}
	if got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

// TestGetFileContent_PrefersLiteralColonPath verifies a real workspace file
// whose name literally contains a colon (e.g. "notes.txt:2-3") opens as-is and
// is NOT mistaken for a "notes.txt" + read selector.
func TestGetFileContent_PrefersLiteralColonPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("colon is not a legal filename character on Windows")
	}
	workDir, wt := setupTestDir(t)
	if err := os.WriteFile(filepath.Join(workDir, "notes.txt"), []byte("plain\n"), 0o644); err != nil {
		t.Fatalf("write notes.txt: %v", err)
	}
	literal := "literal-colon-file\n"
	if err := os.WriteFile(filepath.Join(workDir, "notes.txt:2-3"), []byte(literal), 0o644); err != nil {
		t.Fatalf("write literal: %v", err)
	}
	got, _, _, _, err := wt.GetFileContent("notes.txt:2-3")
	if err != nil {
		t.Fatalf("GetFileContent error: %v", err)
	}
	if got != literal {
		t.Fatalf("expected literal colon file %q, got %q (selector wrongly stripped)", literal, got)
	}
}

// TestGetFileContent_PrefersLiteralTildePath verifies a workspace file under a
// literal "~" directory opens as-is and is NOT expanded to the user's home.
func TestGetFileContent_PrefersLiteralTildePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// Decoy at the home-expanded location to prove expansion is not used.
	if err := os.WriteFile(filepath.Join(home, "config.txt"), []byte("home-decoy\n"), 0o644); err != nil {
		t.Fatalf("write decoy: %v", err)
	}
	workDir, wt := setupTestDir(t)
	tildeDir := filepath.Join(workDir, "~")
	if err := os.MkdirAll(tildeDir, 0o755); err != nil {
		t.Fatalf("mkdir ~: %v", err)
	}
	want := "workspace-tilde\n"
	if err := os.WriteFile(filepath.Join(tildeDir, "config.txt"), []byte(want), 0o644); err != nil {
		t.Fatalf("write tilde file: %v", err)
	}
	got, _, _, _, err := wt.GetFileContent("~/config.txt")
	if err != nil {
		t.Fatalf("GetFileContent error: %v", err)
	}
	if got != want {
		t.Fatalf("expected workspace tilde file %q, got %q (path wrongly home-expanded)", want, got)
	}
}

// TestGetFileContent_MissingTildePathReportsHomeLocation reproduces the
// "Failed to open file" bug: clicking an agent read link like
// "~/.kandev/.../account-mapping.spec.ts" for a file that does not exist must
// not glue the tilde onto the workspace root
// (".../<workspace>/~/.kandev/...: no such file"). The error must name the real
// home-expanded location and must not read as a path-traversal attempt.
func TestGetFileContent_MissingTildePathReportsHomeLocation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	_, wt := setupTestDir(t)

	_, _, _, _, err := wt.GetFileContent("~/notes/missing/account-mapping.spec.ts:760-860")
	if err == nil {
		t.Fatal("expected error for missing tilde path, got nil")
	}
	// The tilde must never be path-joined onto the workspace root.
	mangled := string(os.PathSeparator) + "~" + string(os.PathSeparator)
	if strings.Contains(err.Error(), mangled) {
		t.Fatalf("error joins tilde onto workspace (mangled path): %v", err)
	}
	// The error must name the real home-expanded location.
	want := filepath.Join(home, "notes", "missing", "account-mapping.spec.ts")
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q does not name expanded home path %q", err.Error(), want)
	}
	// A missing file is not a traversal attempt.
	if strings.Contains(err.Error(), "path traversal") {
		t.Fatalf("missing tilde file reported as traversal: %v", err)
	}
}

// TestGetFileContent_MissingAbsolutePathNotTraversal verifies that an absolute
// path to a non-existent file (read-only external access per ADR 0016) reports
// a plain "file not found" naming the path, not the alarming "path traversal
// detected".
func TestGetFileContent_MissingAbsolutePathNotTraversal(t *testing.T) {
	_, wt := setupTestDir(t)
	missing := filepath.Join(t.TempDir(), "nope", "file.txt")

	_, _, _, _, err := wt.GetFileContent(missing)
	if err == nil {
		t.Fatal("expected error for missing absolute path, got nil")
	}
	if strings.Contains(err.Error(), "path traversal") {
		t.Fatalf("missing absolute file reported as traversal: %v", err)
	}
	if !strings.Contains(err.Error(), missing) {
		t.Fatalf("error %q does not name the requested path %q", err.Error(), missing)
	}
}

// setupTestDir creates a temp directory with a WorkspaceTracker (no git required).
func setupTestDir(t *testing.T) (string, *WorkspaceTracker) {
	t.Helper()
	dir := t.TempDir()
	log := newTestLogger(t)
	wt := NewWorkspaceTracker(dir, log)
	return dir, wt
}

func TestWorkspaceTrackerStop_Idempotent(t *testing.T) {
	_, wt := setupTestDir(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	wt.Start(ctx)
	wt.Stop()
	wt.Stop()
}

func TestCreateFile(t *testing.T) {
	t.Run("basic creation", func(t *testing.T) {
		dir, wt := setupTestDir(t)
		err := wt.CreateFile("hello.txt")
		if err != nil {
			t.Fatalf("CreateFile failed: %v", err)
		}
		info, err := os.Stat(filepath.Join(dir, "hello.txt"))
		if err != nil {
			t.Fatalf("file not found after creation: %v", err)
		}
		if info.Size() != 0 {
			t.Errorf("expected empty file, got size %d", info.Size())
		}
	})

	t.Run("content is empty", func(t *testing.T) {
		dir, wt := setupTestDir(t)
		_ = wt.CreateFile("empty.txt")
		data, err := os.ReadFile(filepath.Join(dir, "empty.txt"))
		if err != nil {
			t.Fatalf("ReadFile failed: %v", err)
		}
		if len(data) != 0 {
			t.Errorf("expected empty content, got %d bytes", len(data))
		}
	})

	t.Run("path traversal rejected", func(t *testing.T) {
		_, wt := setupTestDir(t)
		err := wt.CreateFile("../../etc/passwd")
		if err == nil {
			t.Fatal("expected error for path traversal, got nil")
		}
		if !strings.Contains(err.Error(), "path traversal") {
			t.Errorf("expected path traversal error, got: %v", err)
		}
	})

	t.Run("already existing file", func(t *testing.T) {
		dir, wt := setupTestDir(t)
		writeFile(t, dir, "exists.txt", "content")
		err := wt.CreateFile("exists.txt")
		if err == nil {
			t.Fatal("expected error for existing file, got nil")
		}
		if !strings.Contains(err.Error(), "already exists") {
			t.Errorf("expected 'already exists' error, got: %v", err)
		}
	})

	t.Run("intermediate directory creation", func(t *testing.T) {
		dir, wt := setupTestDir(t)
		err := wt.CreateFile("subdir/deep/file.txt")
		if err != nil {
			t.Fatalf("CreateFile with subdirs failed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "subdir", "deep", "file.txt")); err != nil {
			t.Fatalf("nested file not found: %v", err)
		}
	})
}

func TestDeleteFile(t *testing.T) {
	t.Run("basic deletion", func(t *testing.T) {
		dir, wt := setupTestDir(t)
		writeFile(t, dir, "doomed.txt", "bye")
		err := wt.DeleteFile("doomed.txt")
		if err != nil {
			t.Fatalf("DeleteFile failed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "doomed.txt")); !os.IsNotExist(err) {
			t.Errorf("expected file to be deleted, stat returned: %v", err)
		}
	})

	t.Run("path traversal rejected", func(t *testing.T) {
		_, wt := setupTestDir(t)
		err := wt.DeleteFile("../../etc/passwd")
		if err == nil {
			t.Fatal("expected error for path traversal, got nil")
		}
		if !strings.Contains(err.Error(), "path traversal") {
			t.Errorf("expected path traversal error, got: %v", err)
		}
	})

	t.Run("non-existent file", func(t *testing.T) {
		_, wt := setupTestDir(t)
		err := wt.DeleteFile("ghost.txt")
		if err == nil {
			t.Fatal("expected error for non-existent file, got nil")
		}
		if !strings.Contains(err.Error(), "does not exist") {
			t.Errorf("expected 'does not exist' error, got: %v", err)
		}
	})

	t.Run("directory deletion succeeds", func(t *testing.T) {
		dir, wt := setupTestDir(t)
		targetDir := filepath.Join(dir, "mydir")
		if err := os.Mkdir(targetDir, 0o755); err != nil {
			t.Fatalf("mkdir failed: %v", err)
		}
		err := wt.DeleteFile("mydir")
		if err != nil {
			t.Fatalf("expected directory deletion to succeed, got: %v", err)
		}
		if _, err := os.Stat(targetDir); !os.IsNotExist(err) {
			t.Fatalf("expected directory to be deleted, got err: %v", err)
		}
	})
}

func TestRenameFile(t *testing.T) {
	t.Run("renames file", func(t *testing.T) {
		dir, wt := setupTestDir(t)
		oldPath := filepath.Join(dir, "from.txt")
		newPath := filepath.Join(dir, "to.txt")
		if err := os.WriteFile(oldPath, []byte("hello"), 0o644); err != nil {
			t.Fatalf("write failed: %v", err)
		}
		if err := wt.RenameFile("from.txt", "to.txt"); err != nil {
			t.Fatalf("RenameFile failed: %v", err)
		}
		if _, err := os.Stat(newPath); err != nil {
			t.Fatalf("expected new path to exist, got: %v", err)
		}
		if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
			t.Fatalf("expected old path to be gone, got: %v", err)
		}
	})

	t.Run("renames directory", func(t *testing.T) {
		dir, wt := setupTestDir(t)
		oldDir := filepath.Join(dir, "dir-a")
		newDir := filepath.Join(dir, "dir-b")
		if err := os.Mkdir(oldDir, 0o755); err != nil {
			t.Fatalf("mkdir failed: %v", err)
		}
		if err := os.WriteFile(filepath.Join(oldDir, "file.txt"), []byte("hello"), 0o644); err != nil {
			t.Fatalf("write failed: %v", err)
		}
		if err := wt.RenameFile("dir-a", "dir-b"); err != nil {
			t.Fatalf("RenameFile failed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(newDir, "file.txt")); err != nil {
			t.Fatalf("expected file to be moved with directory, got: %v", err)
		}
	})
}

func TestRewriteDiffPaths(t *testing.T) {
	tests := []struct {
		name    string
		diff    string
		oldPath string
		newPath string
		want    string
	}{
		{
			name:    "p0 format (no a/ b/ prefix)",
			diff:    "--- CLAUDE.md\n+++ CLAUDE.md\n@@ -1,2 +1,2 @@\n-old\n+new",
			oldPath: "CLAUDE.md",
			newPath: "real/CLAUDE.md",
			want:    "--- real/CLAUDE.md\n+++ real/CLAUDE.md\n@@ -1,2 +1,2 @@\n-old\n+new",
		},
		{
			name:    "with a/ b/ prefix",
			diff:    "--- a/CLAUDE.md\n+++ b/CLAUDE.md\n@@ -1 +1 @@\n-old\n+new",
			oldPath: "CLAUDE.md",
			newPath: "real/CLAUDE.md",
			want:    "--- real/CLAUDE.md\n+++ real/CLAUDE.md\n@@ -1 +1 @@\n-old\n+new",
		},
		{
			name:    "no match leaves diff unchanged",
			diff:    "--- other.txt\n+++ other.txt\n@@ -1 +1 @@\n-old\n+new",
			oldPath: "CLAUDE.md",
			newPath: "real/CLAUDE.md",
			want:    "--- other.txt\n+++ other.txt\n@@ -1 +1 @@\n-old\n+new",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rewriteDiffPaths(tt.diff, tt.oldPath, tt.newPath)
			if got != tt.want {
				t.Errorf("rewriteDiffPaths() =\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestApplyFileDiff_RegularFile(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	// Resolve symlinks so workDir matches git's toplevel (macOS /var -> /private/var)
	repoDir, _ = filepath.EvalSymlinks(repoDir)
	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)

	// Create a tracked file and commit it (git apply needs the file in the index)
	original := "line1\nline2\nline3\n"
	writeFile(t, repoDir, "test.txt", original)
	runGit(t, repoDir, "add", "test.txt")
	runGit(t, repoDir, "commit", "-m", "add test.txt")

	// Build a unified diff that changes line2 -> modified
	diff := "--- test.txt\n+++ test.txt\n@@ -1,3 +1,3 @@\n line1\n-line2\n+modified\n line3\n"

	hash, resolution, err := wt.ApplyFileDiff(context.Background(), "test.txt", "test.txt", diff, "", nil)
	if err != nil {
		t.Fatalf("ApplyFileDiff failed: %v", err)
	}
	if hash == "" {
		t.Fatal("expected non-empty hash")
	}
	if resolution != "applied" {
		t.Errorf("expected resolution 'applied', got %q", resolution)
	}

	// Verify file content
	content, err := os.ReadFile(filepath.Join(repoDir, "test.txt"))
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	expected := "line1\nmodified\nline3\n"
	if string(content) != expected {
		t.Errorf("content = %q, want %q", string(content), expected)
	}
}

func TestApplyFileDiff_Symlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating POSIX symlinks requires Windows Developer Mode or admin")
	}
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	// Resolve symlinks so workDir matches git's toplevel (macOS /var -> /private/var)
	repoDir, _ = filepath.EvalSymlinks(repoDir)
	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)

	// Create a real file in a subdirectory
	realDir := filepath.Join(repoDir, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("failed to create real dir: %v", err)
	}
	original := "line1\nline2\nline3\n"
	writeFile(t, repoDir, "real/target.md", original)

	// Create a symlink at the repo root pointing to the real file
	symlinkPath := filepath.Join(repoDir, "LINK.md")
	if err := os.Symlink(filepath.Join(repoDir, "real", "target.md"), symlinkPath); err != nil {
		t.Fatalf("failed to create symlink: %v", err)
	}

	// Commit both files so git apply works
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "add real file and symlink")

	// Build a diff targeting the symlink path
	diff := "--- LINK.md\n+++ LINK.md\n@@ -1,3 +1,3 @@\n line1\n-line2\n+patched\n line3\n"

	hash, resolution, err := wt.ApplyFileDiff(context.Background(), "LINK.md", "LINK.md", diff, "", nil)
	if err != nil {
		t.Fatalf("ApplyFileDiff through symlink failed: %v", err)
	}
	if hash == "" {
		t.Fatal("expected non-empty hash")
	}
	if resolution != "applied" {
		t.Errorf("expected resolution 'applied', got %q", resolution)
	}

	// Verify the real file was patched (not replaced by a regular file)
	realContent, err := os.ReadFile(filepath.Join(repoDir, "real", "target.md"))
	if err != nil {
		t.Fatalf("failed to read real file: %v", err)
	}
	expected := "line1\npatched\nline3\n"
	if string(realContent) != expected {
		t.Errorf("real file content = %q, want %q", string(realContent), expected)
	}

	// Verify the symlink still exists (not replaced)
	linkInfo, err := os.Lstat(symlinkPath)
	if err != nil {
		t.Fatalf("failed to lstat symlink: %v", err)
	}
	if linkInfo.Mode()&os.ModeSymlink == 0 {
		t.Error("LINK.md is no longer a symlink after patching")
	}

	// Verify reading through the symlink gives the same content
	symlinkContent, err := os.ReadFile(symlinkPath)
	if err != nil {
		t.Fatalf("failed to read symlink: %v", err)
	}
	if string(symlinkContent) != expected {
		t.Errorf("symlink content = %q, want %q", string(symlinkContent), expected)
	}
}

func TestApplyFileDiff_ConflictDetection(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	// Resolve symlinks so workDir matches git's toplevel (macOS /var -> /private/var)
	repoDir, _ = filepath.EvalSymlinks(repoDir)
	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)

	writeFile(t, repoDir, "conflict.txt", "original\n")
	runGit(t, repoDir, "add", "conflict.txt")
	runGit(t, repoDir, "commit", "-m", "add conflict.txt")

	// Get hash of the original content
	origHash := calculateSHA256("original\n")

	// Now modify the file behind the diff's back
	writeFile(t, repoDir, "conflict.txt", "modified-by-someone-else\n")

	diff := "--- conflict.txt\n+++ conflict.txt\n@@ -1 +1 @@\n-original\n+patched\n"

	_, _, err := wt.ApplyFileDiff(context.Background(), "conflict.txt", "conflict.txt", diff, origHash, nil)
	if err == nil {
		t.Fatal("expected conflict error, got nil")
	}
	if !strings.Contains(err.Error(), "conflict detected") {
		t.Errorf("expected 'conflict detected' error, got: %v", err)
	}
}

func TestGetFileContent_SymlinkResolvedPath(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	repoDir, _ = filepath.EvalSymlinks(repoDir)
	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)

	// Create a real file and a symlink
	realDir := filepath.Join(repoDir, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("failed to create dir: %v", err)
	}
	writeFile(t, repoDir, "real/target.md", "content\n")

	symlinkPath := filepath.Join(repoDir, "LINK.md")
	if err := os.Symlink(filepath.Join(repoDir, "real", "target.md"), symlinkPath); err != nil {
		t.Skip("symlinks not supported")
	}

	t.Run("symlink returns resolved path", func(t *testing.T) {
		_, _, _, resolvedPath, err := wt.GetFileContent("LINK.md")
		if err != nil {
			t.Fatalf("GetFileContent error: %v", err)
		}
		if resolvedPath != filepath.Join("real", "target.md") {
			t.Errorf("resolvedPath = %q, want %q", resolvedPath, filepath.Join("real", "target.md"))
		}
	})

	t.Run("regular file returns empty resolved path", func(t *testing.T) {
		_, _, _, resolvedPath, err := wt.GetFileContent(filepath.Join("real", "target.md"))
		if err != nil {
			t.Fatalf("GetFileContent error: %v", err)
		}
		if resolvedPath != "" {
			t.Errorf("resolvedPath = %q, want empty string for non-symlink", resolvedPath)
		}
	})
}

func TestApplyFileDiff_ConflictWithDesiredContent(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	repoDir, _ = filepath.EvalSymlinks(repoDir)
	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)

	writeFile(t, repoDir, "file.txt", "original\n")
	runGit(t, repoDir, "add", "file.txt")
	runGit(t, repoDir, "commit", "-m", "add file.txt")

	origHash := calculateSHA256("original\n")

	// Modify file behind the diff's back (simulating agent edit)
	writeFile(t, repoDir, "file.txt", "modified-by-agent\n")

	diff := "--- file.txt\n+++ file.txt\n@@ -1 +1 @@\n-original\n+user-version\n"
	desiredContent := "user-desired-content\n"

	newHash, resolution, err := wt.ApplyFileDiff(context.Background(), "file.txt", "file.txt", diff, origHash, &desiredContent)
	if err != nil {
		t.Fatalf("ApplyFileDiff with desiredContent should not fail: %v", err)
	}
	if resolution != "overwritten" {
		t.Errorf("resolution = %q, want %q", resolution, "overwritten")
	}
	if newHash == "" {
		t.Fatal("expected non-empty hash")
	}

	// Verify file contains the desired content
	content, err := os.ReadFile(filepath.Join(repoDir, "file.txt"))
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	if string(content) != desiredContent {
		t.Errorf("content = %q, want %q", string(content), desiredContent)
	}
}

func TestApplyFileDiff_ConflictWithoutDesiredContent(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	repoDir, _ = filepath.EvalSymlinks(repoDir)
	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)

	writeFile(t, repoDir, "file.txt", "original\n")
	runGit(t, repoDir, "add", "file.txt")
	runGit(t, repoDir, "commit", "-m", "add file.txt")

	origHash := calculateSHA256("original\n")
	writeFile(t, repoDir, "file.txt", "modified-by-agent\n")

	diff := "--- file.txt\n+++ file.txt\n@@ -1 +1 @@\n-original\n+user-version\n"

	// Without desiredContent, conflict should still fail
	_, _, err := wt.ApplyFileDiff(context.Background(), "file.txt", "file.txt", diff, origHash, nil)
	if err == nil {
		t.Fatal("expected conflict error, got nil")
	}
	if !strings.Contains(err.Error(), "conflict detected") {
		t.Errorf("expected 'conflict detected' error, got: %v", err)
	}
}

func TestApplyFileDiff_SymlinkConflictWithDesiredContent(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	repoDir, _ = filepath.EvalSymlinks(repoDir)
	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)

	// Create real file and symlink
	realDir := filepath.Join(repoDir, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("failed to create dir: %v", err)
	}
	writeFile(t, repoDir, "real/target.md", "original\n")

	symlinkPath := filepath.Join(repoDir, "LINK.md")
	if err := os.Symlink(filepath.Join(repoDir, "real", "target.md"), symlinkPath); err != nil {
		t.Skip("symlinks not supported")
	}

	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "add files")

	origHash := calculateSHA256("original\n")

	// Modify the real file behind the diff's back
	writeFile(t, repoDir, "real/target.md", "agent-modified\n")

	diff := "--- LINK.md\n+++ LINK.md\n@@ -1 +1 @@\n-original\n+user-version\n"
	desiredContent := "user-content\n"

	newHash, resolution, err := wt.ApplyFileDiff(context.Background(), "LINK.md", "LINK.md", diff, origHash, &desiredContent)
	if err != nil {
		t.Fatalf("ApplyFileDiff with desiredContent through symlink should not fail: %v", err)
	}
	if resolution != "overwritten" {
		t.Errorf("resolution = %q, want %q", resolution, "overwritten")
	}
	if newHash == "" {
		t.Fatal("expected non-empty hash")
	}

	// Verify the real target file has the desired content
	content, err := os.ReadFile(filepath.Join(repoDir, "real", "target.md"))
	if err != nil {
		t.Fatalf("failed to read real file: %v", err)
	}
	if string(content) != desiredContent {
		t.Errorf("real file content = %q, want %q", string(content), desiredContent)
	}

	// Verify the symlink still exists
	linkInfo, err := os.Lstat(symlinkPath)
	if err != nil {
		t.Fatalf("failed to lstat symlink: %v", err)
	}
	if linkInfo.Mode()&os.ModeSymlink == 0 {
		t.Error("LINK.md is no longer a symlink after overwrite")
	}
}

func TestGetFileContentAtRef(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	defer cleanup()

	log := newTestLogger(t)
	wt := NewWorkspaceTracker(repoDir, log)
	ctx := context.Background()

	// Commit a text file at HEAD so we can reference it by ref
	writeFile(t, repoDir, "hello.txt", "line1\nline2\nline3\n")
	runGit(t, repoDir, "add", "hello.txt")
	runGit(t, repoDir, "commit", "-m", "add hello.txt")

	t.Run("existing file at HEAD returns content", func(t *testing.T) {
		content, size, isBinary, err := wt.GetFileContentAtRef(ctx, "hello.txt", "HEAD")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if isBinary {
			t.Error("expected isBinary=false for text file")
		}
		if content != "line1\nline2\nline3\n" {
			t.Errorf("unexpected content: %q", content)
		}
		if size != int64(len("line1\nline2\nline3\n")) {
			t.Errorf("unexpected size: %d", size)
		}
	})

	t.Run("file not found at ref returns sentinel error", func(t *testing.T) {
		_, _, _, err := wt.GetFileContentAtRef(ctx, "nonexistent.txt", "HEAD")
		if err == nil {
			t.Fatal("expected error for missing file, got nil")
		}
		if !strings.Contains(err.Error(), "file not found at ref") {
			t.Errorf("expected 'file not found at ref' error, got: %v", err)
		}
	})

	t.Run("binary file is base64 encoded", func(t *testing.T) {
		binaryContent := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0xFF, 0xFE}
		if err := os.WriteFile(filepath.Join(repoDir, "image.png"), binaryContent, 0o644); err != nil {
			t.Fatalf("failed to write binary file: %v", err)
		}
		runGit(t, repoDir, "add", "image.png")
		runGit(t, repoDir, "commit", "-m", "add binary file")

		content, _, isBinary, err := wt.GetFileContentAtRef(ctx, "image.png", "HEAD")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !isBinary {
			t.Error("expected isBinary=true for binary file")
		}
		decoded, decErr := base64.StdEncoding.DecodeString(content)
		if decErr != nil {
			t.Fatalf("failed to decode base64: %v", decErr)
		}
		if string(decoded) != string(binaryContent) {
			t.Error("decoded binary content does not match original")
		}
	})

	t.Run("path traversal rejected", func(t *testing.T) {
		_, _, _, err := wt.GetFileContentAtRef(ctx, "../../etc/passwd", "HEAD")
		if err == nil {
			t.Fatal("expected error for path traversal, got nil")
		}
		if !strings.Contains(err.Error(), "path traversal") {
			t.Errorf("expected path traversal error, got: %v", err)
		}
	})

	t.Run("absolute path rejected", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			// filepath.IsAbs is platform-specific: on Windows it only treats
			// drive-letter paths (C:\...) as absolute, so `/etc/passwd` is
			// considered relative and the product's path-traversal check
			// (correctly) doesn't fire. A meaningful Windows version of this
			// case would use a path like `C:\Windows\System32\config\sam`
			// and is left for a separate cleanup.
			t.Skip("absolute-path semantics differ on Windows")
		}
		_, _, _, err := wt.GetFileContentAtRef(ctx, "/etc/passwd", "HEAD")
		if err == nil {
			t.Fatal("expected error for absolute path, got nil")
		}
		if !strings.Contains(err.Error(), "path traversal") {
			t.Errorf("expected path traversal error, got: %v", err)
		}
	})

	t.Run("file exists in older commit but deleted at HEAD", func(t *testing.T) {
		writeFile(t, repoDir, "temporary.txt", "I will be deleted\n")
		runGit(t, repoDir, "add", "temporary.txt")
		runGit(t, repoDir, "commit", "-m", "add temporary.txt")
		oldRef := strings.TrimSpace(runGit(t, repoDir, "rev-parse", "HEAD"))

		runGit(t, repoDir, "rm", "temporary.txt")
		runGit(t, repoDir, "commit", "-m", "delete temporary.txt")

		// File should be found at the old commit
		content, _, _, err := wt.GetFileContentAtRef(ctx, "temporary.txt", oldRef)
		if err != nil {
			t.Fatalf("expected content at old ref, got error: %v", err)
		}
		if content != "I will be deleted\n" {
			t.Errorf("unexpected content: %q", content)
		}

		// File should NOT be found at HEAD
		_, _, _, err = wt.GetFileContentAtRef(ctx, "temporary.txt", "HEAD")
		if err == nil {
			t.Fatal("expected error for deleted file at HEAD, got nil")
		}
		if !strings.Contains(err.Error(), "file not found at ref") {
			t.Errorf("expected 'file not found at ref' error, got: %v", err)
		}
	})
}

func TestEmitFileChanges(t *testing.T) {
	t.Run("zero changes sends refresh", func(t *testing.T) {
		_, wt := setupTestDir(t)
		sub := wt.SubscribeWorkspaceStream()
		defer wt.UnsubscribeWorkspaceStream(sub)

		// Drain initial git status message from subscribe
		select {
		case <-sub:
		case <-time.After(time.Second):
		}

		wt.emitFileChanges(nil)

		select {
		case msg := <-sub:
			if msg.FileChange == nil {
				t.Fatal("expected FileChange, got nil")
			}
			if msg.FileChange.Operation != types.FileOpRefresh {
				t.Errorf("expected refresh op, got %q", msg.FileChange.Operation)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for message")
		}
	})

	t.Run("specific changes sent individually", func(t *testing.T) {
		_, wt := setupTestDir(t)
		sub := wt.SubscribeWorkspaceStream()
		defer wt.UnsubscribeWorkspaceStream(sub)

		// Drain the initial git status message from subscribe
		select {
		case <-sub:
		case <-time.After(time.Second):
		}

		changes := []types.FileChangeNotification{
			{Timestamp: time.Now(), Path: "a.txt", Operation: types.FileOpCreate},
			{Timestamp: time.Now(), Path: "b.txt", Operation: types.FileOpWrite},
		}
		wt.emitFileChanges(changes)

		for i, want := range changes {
			select {
			case msg := <-sub:
				if msg.FileChange == nil {
					t.Fatalf("change %d: expected FileChange, got nil", i)
				}
				if msg.FileChange.Path != want.Path {
					t.Errorf("change %d: path = %q, want %q", i, msg.FileChange.Path, want.Path)
				}
			case <-time.After(time.Second):
				t.Fatalf("change %d: timed out", i)
			}
		}
	})

	t.Run("over 50 changes sends refresh", func(t *testing.T) {
		_, wt := setupTestDir(t)
		sub := wt.SubscribeWorkspaceStream()
		defer wt.UnsubscribeWorkspaceStream(sub)

		// Drain initial message
		select {
		case <-sub:
		case <-time.After(time.Second):
		}

		changes := make([]types.FileChangeNotification, 51)
		for i := range changes {
			changes[i] = types.FileChangeNotification{
				Timestamp: time.Now(),
				Path:      "file.txt",
				Operation: types.FileOpWrite,
			}
		}
		wt.emitFileChanges(changes)

		select {
		case msg := <-sub:
			if msg.FileChange == nil {
				t.Fatal("expected FileChange, got nil")
			}
			if msg.FileChange.Operation != types.FileOpRefresh {
				t.Errorf("expected refresh op, got %q", msg.FileChange.Operation)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for message")
		}
	})
}
