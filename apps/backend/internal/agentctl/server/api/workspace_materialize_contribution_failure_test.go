package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-001.13
func TestWorkspaceMaterializeRepository_ReportsContributionFetchFailure(t *testing.T) {
	_, source, head := createMaterializeRemoteContributionRepos(t)
	targetURL := materializeGitServer(t, false)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	t.Cleanup(gateway.Close)

	const sourceURL = "https://github.com/contributor/widget.git"
	configPath := filepath.Join(t.TempDir(), "gitconfig")
	writeConfig := func(rewrite string) {
		t.Helper()
		value := fmt.Sprintf("[url %q]\n insteadOf = %s\n", rewrite, sourceURL)
		require.NoError(t, os.WriteFile(configPath, []byte(value), 0o600))
	}
	writeConfig("file://" + filepath.ToSlash(source))
	workspace := t.TempDir()
	cfg := &config.InstanceConfig{WorkDir: workspace, AuthToken: "test-token", AgentEnv: []string{
		"GIT_CONFIG_GLOBAL=" + configPath, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0",
	}}
	log := newTestLogger()
	server := NewServer(cfg, process.NewManager(cfg, log), nil, nil, log)
	request := MaterializeRepositoryRequest{
		RepositoryURL: targetURL, Destination: "retained", BaseBranch: "main", CheckoutBranch: "feature/remote",
		RemoteContribution: &models.RemoteContribution{
			Version: models.RemoteContributionVersion, Provider: models.RemoteContributionProviderGitHub,
			Kind: models.RemoteContributionKindPullRequest, CanonicalURL: "https://github.com/acme/widget/pull/7",
			Number: 7, State: models.RemoteContributionStateOpen, BaseBranch: "main", HeadBranch: "feature/remote",
			HeadSHA: head, CollaborationAllowed: true,
			SourceRepository: models.RemoteContributionRepository{
				Host: "github.com", Path: "contributor/widget", RemoteURL: sourceURL,
			},
		},
	}
	response := materializeRepositoryRequest(t, server, request)
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	retained := filepath.Join(workspace, request.Destination)
	dirty := filepath.Join(retained, "local.txt")
	require.NoError(t, os.WriteFile(dirty, []byte("local work"), 0o600))

	writeConfig(strings.Replace(gateway.URL, "://", "://test-user:test-secret@", 1) + "/source.git")
	for _, destination := range []string{"fresh", "retained"} {
		t.Run(destination, func(t *testing.T) {
			request.Destination = destination
			response := materializeRepositoryRequest(t, server, request)
			require.Equal(t, http.StatusUnprocessableEntity, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), "HTTP 504")
			require.Contains(t, response.Body.String(), `"contribution_fetch_reason":"http_504"`)
			require.NotContains(t, response.Body.String(), "test-secret")
			require.NotContains(t, response.Body.String(), gateway.URL)
		})
	}
	require.NoDirExists(t, filepath.Join(workspace, "fresh"))
	require.Equal(t, head, strings.TrimSpace(materializeGitOutputForTest(t, retained, "rev-parse", "HEAD")))
	require.FileExists(t, dirty)
}
