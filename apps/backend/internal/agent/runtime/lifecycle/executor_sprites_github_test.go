package lifecycle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	sprites "github.com/superfly/sprites-go"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSpriteGitHubLaunch(t *testing.T) {
	req := &ExecutorCreateRequest{ExecutorProfileResolved: true, ExecutorProfileConfig: map[string]string{"sprites_github_login": "alex"}, Env: map[string]string{"GH_TOKEN": "sentinel", "GITHUB_TOKEN": "sentinel"}, Metadata: map[string]any{"repository_clone_url": "git@github.com:org/project.git", MetadataKeySetupScript: DefaultPrepareScript("sprites") + "\n{{kandev.agentctl.start}}\n"}}
	r := &SpritesExecutor{}
	script, err := r.resolvePrepareScript(req)
	require.NoError(t, err)
	require.NotContains(t, script, "sentinel")
	require.Contains(t, script, "https://github.com/org/project.git")
	require.Contains(t, script, "(\nunset GH_TOKEN GITHUB_TOKEN\n")
	require.NotContains(t, spritePrepareProgress("begin senti", req), "senti")
	require.Contains(t, spritePrepareProgress("begin sentinel", req), "[REDACTED]")
	controller, err := r.spriteControllerLaunchEnv(req)
	require.NoError(t, err)
	require.NotContains(t, strings.Join(controller, " "), "sentinel")
	require.Equal(t, "sentinel", agentctlInstanceRequest(req, "/workspace").Env["GH_TOKEN"])
	require.True(t, shouldRefreshSpriteCredentials(t.Context(), req))
	req.Metadata[MetadataKeySpriteHostLoginUsed] = true
	req.ExecutorProfileConfig = nil
	req.Env = nil
	require.True(t, shouldRefreshSpriteCredentials(t.Context(), req))
	require.Empty(t, agentctlInstanceRequest(req, "/workspace").Env["GH_TOKEN"])
	require.True(t, ShouldPersistMetadataKey(MetadataKeySpriteHostLoginUsed))
	require.True(t, IsSessionScopedMetadataKey(MetadataKeySpriteHostLoginUsed))
}

func TestSpriteGitHubLaunchInstaller(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0700))
	}
	write("gh", "echo '  --attach file'")
	write("curl", "touch \"$HOME/download\"; exit 1")
	run := func() error {
		cmd := exec.CommandContext(t.Context(), "bash", "-ec", spriteGitHubInstall)
		cmd.Env = []string{"HOME=" + dir, "PATH=" + linuxGuestTestPath(t, dir+":/usr/bin:/bin")}
		return cmd.Run()
	}
	require.NoError(t, run())
	require.NoFileExists(t, filepath.Join(dir, "download"))
	write("gh", "echo old")
	write("curl", "touch \"$HOME/download\"; printf corrupt")
	require.Error(t, run())
	require.FileExists(t, filepath.Join(dir, "download"))
}

// The fixture substitutes a local archive and its digest at the SDK boundary.
// Production must send the installer before any login material.
func TestSpriteGitHubLaunchTransport(t *testing.T) {
	dir := t.TempDir()
	const binary = "gh_2.108.0_linux_amd64/bin/gh"
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, binary)), 0700))
	write := func(name, body string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0700))
	}
	write("uname", "echo x86_64")
	write("gh", "echo legacy")
	write("curl", `test ! -e "$HOME/downloaded" || exit 1
touch "$HOME/downloaded"
cat "$HOME/release"`)
	write(binary, `case "$*" in
 "pr comment --help") echo "  --attach file" ;;
 "api user") test "$GH_TOKEN" = "$GITHUB_TOKEN" && test "$GH_TOKEN" = "$EXPECTED" && echo alex ;;
 *) exit 1 ;;
esac`)
	pack := exec.CommandContext(t.Context(), "tar", "czf", "release", binary)
	pack.Dir = dir
	require.NoError(t, pack.Run())
	archive, err := os.ReadFile(filepath.Join(dir, "release"))
	require.NoError(t, err)
	digest := fmt.Sprintf("digest=%x", sha256.Sum256(archive))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.String(), "sentinel") {
			t.Error("credential in installer request")
		}
		var request struct {
			Argv []string `json:"argv"`
			Env  []string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Env) != 0 || len(request.Argv) != 3 || request.Argv[2] != spriteGitHubInstall {
			t.Errorf("unexpected installer request: %v", err)
			http.Error(w, "invalid installer", 400)
			return
		}
		script := regexp.MustCompile("digest=[a-f0-9]{64}").ReplaceAllString(spriteGitHubInstall, digest)
		cmd := exec.CommandContext(r.Context(), "bash", "-ec", script)
		cmd.Env = []string{"HOME=" + dir, "PATH=" + linuxGuestTestPath(t, dir+":/usr/bin:/bin")}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		path, err := cmd.Output()
		if err != nil {
			t.Errorf("install: %v: %s", err, stderr.String())
			http.Error(w, "install failed", 500)
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		if err := json.NewEncoder(w).Encode(map[string]string{"type": "stdout", "data": string(path)}); err != nil {
			t.Error(err)
		}
		_, _ = fmt.Fprintln(w, `{"type":"exec","exit_status":0}`)
	}))
	defer server.Close()
	executor := &SpritesExecutor{spriteAPIBaseURL: server.URL}
	sprite := sprites.New("fixture", sprites.WithDisableControl()).Sprite("fixture")
	for _, value := range []string{"sentinel1", "sentinel2"} {
		req := &ExecutorCreateRequest{ExecutorProfileResolved: true, ExecutorProfileConfig: map[string]string{"sprites_github_login": "alex"}, Env: map[string]string{"GH_TOKEN": value, "GITHUB_TOKEN": value, "PATH": "/profile/bin"}}
		require.NoError(t, executor.prepareSpriteGitHub(t.Context(), sprite, req, spriteBackendV2, "fixture"))
		instance := agentctlInstanceRequest(req, "/workspace")
		require.Contains(t, instance.Env["PATH"], ":/profile/bin:")
		child := exec.CommandContext(t.Context(), "sh", "-ec", `gh api user && gh pr comment --help`)
		child.Env = []string{"EXPECTED=" + value}
		for key, v := range instance.Env {
			child.Env = append(child.Env, key+"="+v)
		}
		output, err := child.Output()
		require.NoError(t, err)
		require.Equal(t, "alex\n  --attach file\n", string(output))
	}
}

func TestSpriteGitHubLaunchRecoveredWorkspace(t *testing.T) {
	var calls int
	m := &Manager{
		managedRuntimeSingleUserOwner: func() (string, bool) { return "owner", true },
		spriteGitHubLogin: func(_ context.Context, login string) (string, error) {
			calls++
			require.Equal(t, "alex", login)
			return "synthetic-token", nil
		},
	}
	req := &ExecutorCreateRequest{
		ExecutorProfileResolved: true, ExecutorType: "sprites", TaskID: "task", SessionID: "session", WorkspaceID: "workspace",
		ExecutorProfileConfig: map[string]string{"sprites_github_login": "alex"},
	}
	info := &WorkspaceInfo{OwnerUserID: "owner", WorkspaceRepositories: []WorkspaceRepositorySpec{{PRNumber: 12}}}
	require.Error(t, m.resolveRecoveredSpriteLogin(t.Context(), info, req))
	info.WorkspaceRepositories[0].PRNumber = 0
	req.ApprovedSecretEnvKeys = []string{"GITHUB_TOKEN"}
	require.Error(t, m.resolveRecoveredSpriteLogin(t.Context(), info, req))
	require.Zero(t, calls)
	req.ApprovedSecretEnvKeys = nil
	require.NoError(t, m.resolveRecoveredSpriteLogin(t.Context(), info, req))
	require.Equal(t, 1, calls)
	require.Equal(t, "synthetic-token", req.Env["GH_TOKEN"])
	require.Equal(t, req.Env["GH_TOKEN"], req.Env["GITHUB_TOKEN"])
}
