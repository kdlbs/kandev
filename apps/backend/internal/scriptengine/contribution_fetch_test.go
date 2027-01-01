package scriptengine

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-001.13
func TestRemoteContributionSetupScriptReportsFetchFailure(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	binding := contributionScriptTestBinding(strings.Repeat("a", 40))
	script, err := RemoteContributionSetupScript(binding)
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/auth/") {
			w.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	t.Cleanup(server.Close)

	emptyRemote := t.TempDir()
	runContributionFixtureGit(t, emptyRemote, "init", "--bare", "-q")
	for _, tc := range []struct{ name, remote, diagnostic string }{
		{"gateway timeout", strings.Replace(server.URL, "://", "://test-user:test-secret@", 1) + "/gateway", "HTTP 504"},
		{"authentication", server.URL + "/auth", "Git authentication is required"},
		{"missing ref", emptyRemote, "contribution source branch is missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkout := t.TempDir()
			runContributionFixtureGit(t, checkout, "init", "-q", "--initial-branch=main")
			runContributionFixtureGit(t, checkout, "config", "url."+tc.remote+".insteadOf", binding.SourceRepository.RemoteURL)
			cmd := exec.Command("sh", "-x", "-c", strings.Replace(script, "cd '/workspace'", "cd "+shellQuote(checkout), 1))
			cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_TERMINAL_PROMPT=0")
			output, err := cmd.CombinedOutput()
			require.Error(t, err)
			require.Contains(t, string(output), tc.diagnostic)
			require.NotContains(t, string(output), "test-secret")
			require.Equal(t, "main", runContributionFixtureGit(t, checkout, "symbolic-ref", "--short", "HEAD"))
		})
	}
}

func TestRemoteContributionSetupScriptChecksOutPinnedHead(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	source, checkout := t.TempDir(), t.TempDir()
	runContributionFixtureGit(t, source, "init", "-q", "--initial-branch=feature/remote")
	runContributionFixtureGit(t, source, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.test",
		"commit", "-q", "--allow-empty", "-m", "source head")
	head := runContributionFixtureGit(t, source, "rev-parse", "HEAD")
	binding := contributionScriptTestBinding(head)
	runContributionFixtureGit(t, checkout, "init", "-q", "--initial-branch=main")
	runContributionFixtureGit(t, checkout, "config", "url."+source+".insteadOf", binding.SourceRepository.RemoteURL)
	script, err := RemoteContributionSetupScript(binding)
	require.NoError(t, err)
	cmd := exec.Command("sh", "-e", "-c", strings.Replace(script, "cd '/workspace'", "cd "+shellQuote(checkout), 1))
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", out)
	require.Equal(t, head, runContributionFixtureGit(t, checkout, "rev-parse", "HEAD"))
	require.Equal(t, binding.ContributionRemoteName()+"/"+binding.HeadBranch,
		runContributionFixtureGit(t, checkout, "rev-parse", "--abbrev-ref", "@{upstream}"))
}

func contributionScriptTestBinding(head string) *models.RemoteContribution {
	return &models.RemoteContribution{
		Version: models.RemoteContributionVersion, Provider: models.RemoteContributionProviderGitHub,
		Kind: models.RemoteContributionKindPullRequest, CanonicalURL: "https://github.com/acme/widget/pull/7",
		Number: 7, State: models.RemoteContributionStateOpen, BaseBranch: "main", HeadBranch: "feature/remote",
		HeadSHA: head, CollaborationAllowed: true,
		SourceRepository: models.RemoteContributionRepository{
			Host: "github.com", Path: "contributor/widget", RemoteURL: "https://github.com/contributor/widget.git",
		},
	}
}

func runContributionFixtureGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", out)
	return strings.TrimSpace(string(out))
}
