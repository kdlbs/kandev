package lifecycle

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

func TestSpriteGitPushAuth(t *testing.T) {
	req := &ExecutorCreateRequest{ExecutorProfileResolved: true, ExecutorProfileConfig: map[string]string{"sprites_github_login": "alex"}}
	for _, token := range []string{"fixture-first", "fixture-rotated", ""} {
		req.Env = map[string]string{"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "user.name", "GIT_CONFIG_VALUE_0": "fixture"}
		if token != "" {
			req.Env["GH_TOKEN"] = token
			req.Env["GITHUB_TOKEN"] = token
		} else {
			req.ExecutorProfileConfig = nil
		}
		child, err := spritesAgentctlCreateRequest(req)
		require.NoError(t, err)
		require.Equal(t, "fixture", child.Env["GIT_CONFIG_VALUE_0"])
		out, err := runIsolatedGitCredentialFill(t, child.Env, "org/project.git")
		if token == "" {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err)
		require.Contains(t, out, "password="+token+"\n")
		for k, v := range child.Env {
			if strings.HasPrefix(k, "GIT_CONFIG_") {
				require.NotContains(t, v, token)
			}
		}
		home := t.TempDir()
		cmd := exec.CommandContext(t.Context(), "git", "credential", "fill")
		cmd.Dir = home
		cmd.Env = isolatedGitCredentialEnvironment(home, child.Env)
		cmd.Stdin = strings.NewReader("protocol=https\nhost=github.com.example.org\n\n")
		require.Error(t, cmd.Run())
		controller, err := (&SpritesExecutor{}).spriteControllerLaunchEnv(req)
		require.NoError(t, err)
		require.NotContains(t, strings.Join(controller, " "), token)
	}
}

const pushTaskBranch = "feature/it's-$task"

func spritePushRepo(t *testing.T, single bool) (string, func(...string) string) {
	t.Helper()
	isolateGitEnv(t)
	root := t.TempDir()
	seed := initBareGitRepo(t, "seed")
	runGitForPreparerTest(t, root, "clone", "--bare", seed, "origin")
	args := []string{"clone", "--branch", "main"}
	if single {
		args = append(args, "--depth=1")
	}
	runGitForPreparerTest(t, root, append(args, "file://"+filepath.ToSlash(filepath.Join(root, "origin")), "repo")...)
	repo := filepath.Join(root, "repo")
	git := func(args ...string) string {
		t.Helper()
		return strings.TrimSpace(runGitForPreparerTest(t, repo, args...))
	}
	if single {
		git("fetch", "--unshallow", "origin")
	}
	git("checkout", "-b", pushTaskBranch)
	return repo, git
}

func TestSpriteGitPushFresh(t *testing.T) {
	for _, single := range []bool{true, false} {
		t.Run(map[bool]string{true: "saved", false: "default"}[single], func(t *testing.T) {
			repo, git := spritePushRepo(t, single)
			before := git("ls-remote", "origin")
			require.NoError(t, runSpritePushSetup(t, repo))
			require.Equal(t, before, git("ls-remote", "origin"))
			for range 2 {
				git("-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-m", "change")
				git("push")
				git("fetch")
				require.Equal(t, "origin/"+pushTaskBranch, git("rev-parse", "--abbrev-ref", "@{u}"))
				require.Equal(t, git("rev-parse", "HEAD"), git("rev-parse", "@{u}"))
				require.Equal(t, git("rev-parse", "HEAD")+"\trefs/heads/"+pushTaskBranch, git("ls-remote", "origin", "refs/heads/"+pushTaskBranch))
			}
			require.Equal(t, git("rev-parse", "main")+"\trefs/heads/main", git("ls-remote", "origin", "refs/heads/main"))
			git("--git-dir=../origin", "config", "receive.denyNonFastForwards", "true")
			git("reset", "--soft", "HEAD~1")
			cmd := exec.CommandContext(t.Context(), "git", "push")
			cmd.Dir = repo
			out, err := cmd.CombinedOutput()
			require.Error(t, err)
			require.Contains(t, string(out), "rejected")
		})
	}
}

func TestSpriteGitPushResume(t *testing.T) {
	repo, git := spritePushRepo(t, true)
	git("push", "origin", "HEAD")
	file := filepath.Join(repo, "README.md")
	require.NoError(t, os.WriteFile(file, []byte("stage"), 0600))
	git("add", "README.md")
	require.NoError(t, os.WriteFile(file, []byte("dirty"), 0600))
	before := git("status", "--porcelain")
	lock := filepath.Join(repo, ".git", "config.lock")
	require.NoError(t, os.WriteFile(lock, nil, 0600))
	require.Error(t, runSpritePushSetup(t, repo))
	require.NoError(t, os.Remove(lock))
	for range 2 {
		require.NoError(t, runSpritePushSetup(t, repo))
	}
	require.Equal(t, before, git("status", "--porcelain"))
	require.Equal(t, "stage", git("show", ":README.md"))
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	require.Equal(t, "dirty", string(data))
	require.Equal(t, 2, len(strings.Split(git("config", "--get-all", "remote.origin.fetch"), "\n")))
	git("push")
	require.Equal(t, "origin/"+pushTaskBranch, git("rev-parse", "--abbrev-ref", "@{u}"))
}

func runSpritePushSetup(t *testing.T, repo string) error {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Argv []string
			Env  []string
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Env) != 0 || len(request.Argv) != 6 || request.Argv[4] != spritesWorkspacePath || request.Argv[5] != pushTaskBranch {
			t.Error("unexpected Sprite Git setup arguments or environment")
			http.Error(w, "invalid command", 400)
			return
		}
		request.Argv[4] = repo
		cmd := exec.CommandContext(r.Context(), request.Argv[0], request.Argv[1:]...)
		cmd.Env = isolatedGitCredentialEnvironment(repo, nil)
		status := 0
		if err := cmd.Run(); err != nil {
			status = 1
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = fmt.Fprintf(w, "{\"type\":\"exec\",\"exit_status\":%d}\n", status)
	}))
	defer server.Close()
	executor := &SpritesExecutor{spriteAPIBaseURL: server.URL}
	sprite := sprites.New("fixture", sprites.WithDisableControl()).Sprite("fixture")
	req := &ExecutorCreateRequest{Metadata: map[string]any{MetadataKeyWorktreeBranch: pushTaskBranch, MetadataKeyBaseBranch: "origin/main"}}
	return executor.prepareSpritePush(t.Context(), "fixture", sprite, spriteBackendV2, req)
}

func TestSpriteGitPushResumePreservesRouting(t *testing.T) {
	for label, args := range map[string][]string{
		"switched":        {"checkout", "main"},
		"detached":        {"checkout", "--detach"},
		"custom push":     {"config", "remote.origin.pushurl", "https://example.org/fork"},
		"custom upstream": {"branch", "--set-upstream-to=origin/main"},
		"excluded":        {"config", "--add", "remote.origin.fetch", "^refs/heads/feature/*"},
		"opt out":         {"config", "push.autoSetupRemote", "false"},
	} {
		t.Run(label, func(t *testing.T) {
			repo, git := spritePushRepo(t, true)
			git(args...)
			before := git("config", "--local", "--list")
			require.NoError(t, runSpritePushSetup(t, repo))
			if label == "opt out" {
				require.Equal(t, "false", git("config", "push.autoSetupRemote"))
			} else {
				require.Equal(t, before, git("config", "--local", "--list"))
			}
		})
	}
	req := &ExecutorCreateRequest{Metadata: map[string]any{MetadataKeyWorktreeBranch: pushTaskBranch}}
	req.RemoteContributions = map[string]models.RemoteContribution{"": {}}
	require.Empty(t, spritePushBranch(req))
	req.RemoteContributions = nil
	req.Metadata[metadataCheckoutBranch] = pushTaskBranch
	require.Empty(t, spritePushBranch(req))
	delete(req.Metadata, metadataCheckoutBranch)
	req.Metadata[metadataCheckoutRef] = "refs/pull/42/head"
	require.Empty(t, spritePushBranch(req))
}
