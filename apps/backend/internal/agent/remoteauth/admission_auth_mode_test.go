package remoteauth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

type countingSecretStore struct {
	secrets.SecretStore
	getCalls    int
	revealCalls int
}

func (s *countingSecretStore) Get(ctx context.Context, id string) (*secrets.Secret, error) {
	s.getCalls++
	return s.SecretStore.Get(ctx, id)
}

func (s *countingSecretStore) Reveal(ctx context.Context, id string) (string, error) {
	s.revealCalls++
	return s.SecretStore.Reveal(ctx, id)
}

func executorModeInput(agentID string, config map[string]string, store secrets.SecretStore) AdmissionInput {
	return AdmissionInput{
		AgentID:        agentID,
		ExecutorConfig: config,
		AuthMode:       authmode.Executor,
		Catalog:        BuildCatalogForHost([]agents.Agent{agents.NewClaudeACP()}, "linux", ""),
		SecretStore:    store,
	}
}

func TestRemoteAuthAdmissionAuthMode(t *testing.T) {
	t.Parallel()

	t.Run("executor mode passes for an agent without a catalog entry", func(t *testing.T) {
		store := &countingSecretStore{SecretStore: newAdmissionSecretStore(t)}

		err := ValidateCredentialAdmission(admissionTestActor(), executorModeInput(
			"copilot-acp",
			map[string]string{"remote_auth_secrets": `{"agent:copilot-acp:env:COPILOT_GITHUB_TOKEN":"stale"}`},
			store,
		))

		require.NoError(t, err)
		require.Zero(t, store.getCalls, "executor mode must not read selected bindings")
		require.Zero(t, store.revealCalls, "executor mode must not reveal provider values")
	})

	t.Run("executor mode still preserves cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(admissionTestActor())
		cancel()

		err := ValidateCredentialAdmission(ctx, executorModeInput("claude-acp", nil, nil))

		require.ErrorIs(t, err, ErrAdmissionRefused)
	})

	t.Run("managed admission still requires a catalog entry", func(t *testing.T) {
		store := newAdmissionSecretStore(t)

		err := ValidateCredentialAdmission(admissionTestActor(), AdmissionInput{
			AgentID:     "copilot-acp",
			AuthMode:    authmode.Managed,
			Catalog:     BuildCatalogForHost([]agents.Agent{agents.NewCopilotACP()}, "linux", ""),
			SecretStore: store,
		})

		require.ErrorIs(t, err, ErrAdmissionRefused)
	})
}

func TestRemoteAuthAdmissionBindingScopes(t *testing.T) {
	t.Parallel()

	selected := func(secretID string) map[string]string {
		return map[string]string{
			"remote_auth_secrets": `{"agent:claude-acp:env:ANTHROPIC_API_KEY":"` + secretID + `"}`,
		}
	}
	input := func(secretID, workspaceID string, store secrets.SecretStore) AdmissionInput {
		return AdmissionInput{
			AgentID:        "claude-acp",
			ExecutorConfig: selected(secretID),
			WorkspaceID:    workspaceID,
			Catalog:        claudeCatalog(),
			SecretStore:    store,
		}
	}

	t.Run("matching workspace scope passes", func(t *testing.T) {
		store := newAdmissionSecretStore(t)
		ctx := admissionTestActor()
		secretID := createAdmissionSecret(t, store, ctx, secrets.ScopeWorkspace, admissionTestSecretValue)

		err := ValidateCredentialAdmission(ctx, input(secretID, "workspace-1", store))

		require.NoError(t, err)
	})

	t.Run("foreign workspace fails without leaking the identifier", func(t *testing.T) {
		store := newAdmissionSecretStore(t)
		ctx := admissionTestActor()
		secretID := createAdmissionSecret(t, store, ctx, secrets.ScopeWorkspace, admissionTestSecretValue)

		err := ValidateCredentialAdmission(ctx, input(secretID, "workspace-2", store))

		require.ErrorIs(t, err, ErrAdmissionRefused)
		require.NotContains(t, err.Error(), secretID)
		require.NotContains(t, err.Error(), admissionTestSecretValue)
	})

	t.Run("workspace scope without workspace authority fails", func(t *testing.T) {
		store := newAdmissionSecretStore(t)
		ctx := admissionTestActor()
		secretID := createAdmissionSecret(t, store, ctx, secrets.ScopeWorkspace, admissionTestSecretValue)

		err := ValidateCredentialAdmission(ctx, input(secretID, "", store))

		require.ErrorIs(t, err, ErrAdmissionRefused)
	})

	t.Run("global scope resolves through the workspace reader", func(t *testing.T) {
		store := newAdmissionSecretStore(t)
		ctx := admissionTestActor()
		secretID := createAdmissionSecret(t, store, ctx, secrets.ScopeGlobal, admissionTestSecretValue)

		err := ValidateCredentialAdmission(ctx, input(secretID, "workspace-1", store))

		require.NoError(t, err)
	})

	t.Run("scope-aware reader unavailable fails closed", func(t *testing.T) {
		store := newAdmissionSecretStore(t)
		ctx := admissionTestActor()
		secretID := createAdmissionSecret(t, store, ctx, secrets.ScopeWorkspace, admissionTestSecretValue)
		globalOnly := &countingSecretStore{SecretStore: store}

		err := ValidateCredentialAdmission(ctx, input(secretID, "workspace-1", globalOnly))

		require.ErrorIs(t, err, ErrAdmissionRefused)
	})
}

func TestProviderEnvKeysExcludeOpenCodeConfig(t *testing.T) {
	t.Parallel()

	openCode := agents.NewOpenCodeACP()
	keys := ProviderEnvKeys(openCode)
	require.NotContains(t, keys, "OPENCODE_CONFIG")
	require.NotContains(t, keys, "OPENCODE_CONFIG_CONTENT")
	require.NotContains(t, DefaultProviderEnvKeys(), "OPENCODE_CONFIG")
	require.NotContains(t, DefaultProviderEnvKeys(), "OPENCODE_CONFIG_CONTENT")
	for _, key := range []string{"OPENCODE_CONFIG", "OPENCODE_CONFIG_CONTENT"} {
		require.False(t, DeclaresProviderEnv(openCode, []models.ProfileEnvVar{
			{Key: key, Value: "/home/user/opencode.json"},
		}), "%s must not imply managed provider intent", key)
	}
	require.True(t, DeclaresProviderEnv(openCode, []models.ProfileEnvVar{
		{Key: "OPENAI_API_KEY", Value: "key"},
	}))
	require.Contains(t, keys, "OPENCODE_API_KEY")
	require.Contains(t, DefaultProviderEnvKeys(), "OPENCODE_API_KEY")
	require.True(t, DeclaresProviderEnv(openCode, []models.ProfileEnvVar{
		{Key: "OPENCODE_API_KEY", Value: "key"},
	}))
}

func TestProviderEnvKeysIncludesAgentAliases(t *testing.T) {
	t.Parallel()

	claude := ProviderEnvKeys(agents.NewClaudeACP())
	require.Contains(t, claude, "ANTHROPIC_API_KEY")
	require.Contains(t, claude, "CLAUDE_CODE_OAUTH_TOKEN")
	require.Contains(t, claude, "ANTHROPIC_BASE_URL")

	copilot := ProviderEnvKeys(agents.NewCopilotACP())
	require.Contains(t, copilot, "COPILOT_GITHUB_TOKEN")

	require.True(t, DeclaresProviderEnv(agents.NewClaudeACP(), []models.ProfileEnvVar{
		{Key: "HTTP_PROXY", Value: "http://proxy"},
		{Key: "ANTHROPIC_BASE_URL", Value: "https://gateway.example"},
	}))
	require.False(t, DeclaresProviderEnv(agents.NewClaudeACP(), []models.ProfileEnvVar{
		{Key: "HTTP_PROXY", Value: "http://proxy"},
	}))
	require.True(t, DeclaresProviderEnv(agents.NewAntigravityACP(), []models.ProfileEnvVar{
		{Key: "GOOGLE_CLOUD_PROJECT", Value: "project"},
	}))
}
