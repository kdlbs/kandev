package lifecycle

import (
	"encoding/json"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceIntegrationCredentialCannotBecomeSelectedProviderAuth(t *testing.T) {
	raw := newRuntimeSecretOwnerManager(t).secretStore
	alice, bob := userContext("alice"), userContext("bob")
	const integrationID = "jira:workspace-1:token"
	require.NoError(t, raw.Create(alice, &secrets.SecretWithValue{Secret: secrets.Secret{ID: integrationID, Name: "Jira connection", Scope: secrets.ScopeGlobal}, Value: "central-integration-token"}))
	require.NoError(t, raw.Create(bob, &secrets.SecretWithValue{Secret: secrets.Secret{ID: "bob-personal", Name: "Personal provider", Scope: secrets.ScopeGlobal}, Value: "own-provider-token"}))
	value, err := raw.Reveal(bob, integrationID)
	require.NoError(t, err, "native integration owners can resolve a shared connection independently of its creator")
	require.Equal(t, "central-integration-token", value)
	m := newTestManager(t)
	m.secretStore = raw
	for _, id := range []string{integrationID, "bob-personal"} {
		t.Run(id, func(t *testing.T) {
			selected, marshalErr := json.Marshal(map[string]string{"agent:claude-acp:env:ANTHROPIC_API_KEY": id})
			require.NoError(t, marshalErr)
			request := &LaunchRequest{TaskID: "task-1", SessionID: "session-1", WorkspaceID: "workspace-1", ExecutorType: string(models.ExecutorTypeSSH), AgentAuthMode: authmode.Managed, ExecutorProfileResolved: true, ExecutorProfileConfig: map[string]string{"remote_auth_secrets": string(selected)}}
			env, err := m.buildEnvForExecution(bob, "execution-1", request, agents.NewClaudeACP(), &AgentProfileInfo{ProfileID: "profile-1"})
			if id == integrationID {
				require.ErrorIs(t, err, ErrSelectedAuthUnavailable)
				require.NotContains(t, err.Error(), "central-integration-token")
				require.NotContains(t, env, "ANTHROPIC_API_KEY")
			} else {
				require.NoError(t, err)
				require.Equal(t, "own-provider-token", env["ANTHROPIC_API_KEY"])
			}
		})
	}
	// Legacy profile assembly omits unavailable references; strict assembly rejects them.
	for _, strict := range []bool{false, true} {
		env, err := m.buildEnvForExecution(bob, "legacy-execution", &LaunchRequest{WorkspaceID: "workspace-1", EnvironmentResolutionRequired: strict}, agents.NewClaudeACP(), &AgentProfileInfo{ProfileID: "legacy-profile", EnvVars: []models.ProfileEnvVar{{Key: "TOKEN", SecretID: integrationID}}})
		if strict {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
		}
		require.NotContains(t, env, "TOKEN")
	}
}
