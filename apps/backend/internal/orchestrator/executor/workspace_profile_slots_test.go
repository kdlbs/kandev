package executor

import (
	"context"
	"testing"

	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceProfileSlotNativeExecutorAssembly(t *testing.T) {
	executor := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	req := &LaunchAgentRequest{WorkspaceID: "search", ExecutorType: string(models.ExecutorTypeLocal), Env: map[string]string{}}
	err := executor.resolveLaunchEnvironment(t.Context(), req, []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "slot-1"}, {Key: "BLANK"}}, nil)
	require.NoError(t, err)
	require.True(t, req.EnvironmentResolutionRequired)
	calls := 0
	env, _, err := runtimeenv.Resolve(t.Context(), req.EnvironmentDefinitions, func(_ context.Context, definition runtimeenv.Definition) (string, error) {
		calls++
		require.Equal(t, "slot-1", definition.WorkspaceSecretSlotID)
		require.Empty(t, definition.SecretID)
		return "synthetic", nil
	})
	require.NoError(t, err)
	require.Equal(t, "synthetic", env["TEAM_TOKEN"])
	require.NotContains(t, env, "BLANK")
	require.Equal(t, 1, calls)
}

func TestWorkspaceProfileSlotGitSelection(t *testing.T) {
	executor := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	token := []models.ProfileEnvVar{{Key: "GH_TOKEN", WorkspaceSecretSlotID: "token-slot"}}
	repository := &models.Repository{Provider: "github", SourceType: "remote", RemoteURL: "https://github.com/team/repo.git"}
	require.Empty(t, managedGitCredentialProviderForProfile(repository, true, nil, token), "explicit workspace token excludes managed lease")
	require.Equal(t, "github", managedGitCredentialProviderForProfile(repository, true, nil, nil), "opposite control reaches managed lease route")
	for _, key := range []string{"HOME", "GH_CONFIG_DIR", "XDG_CONFIG_HOME"} {
		_, ok := executor.hostGitHubProbeEnvironment(t.Context(), nil, []models.ProfileEnvVar{{Key: key, WorkspaceSecretSlotID: "directory-slot"}})
		require.False(t, ok, "unresolved directory slot must not probe backend account")
	}
}
