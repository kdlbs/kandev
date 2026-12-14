package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestDockerCreateCarriesLLMProxyIntent(t *testing.T) {
	t.Parallel()

	intent := &llmproxy.Intent{
		Mode:    llmproxy.ModeA1Static,
		Adapter: llmproxy.AdapterCodexACP,
		Owner:   llmproxy.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 1},
		Routes:  []llmproxy.Route{{ID: "/openai", Provider: llmproxy.ProviderOpenAI}},
		Credentials: []llmproxy.CredentialRef{
			{RouteID: "/openai", SecretID: "secret-1"},
		},
	}
	req := &ExecutorCreateRequest{
		InstanceID:            "exec-1",
		TaskID:                "task-1",
		SessionID:             "session-1",
		AgentConfig:           agents.NewCodexACP(),
		AgentAuthMode:         authmode.Managed,
		AgentAuthModeExplicit: true,
		LLMProxy:              intent,
		Metadata:              map[string]interface{}{},
	}
	container, err := buildDockerContainerConfig(req, string(models.ExecutorTypeLocalDocker))
	require.NoError(t, err)
	require.Same(t, intent, container.LLMProxy)
	require.Equal(t, authmode.Managed, container.AgentAuthMode)
	require.True(t, container.AgentAuthModeExplicit)
	require.Contains(t, container.AgentProviderEnvKeys, "OPENAI_API_KEY")

	create := buildContainerCreateInstanceRequest(container, "codex-acp", false, false, false, false, nil)
	require.Same(t, intent, create.LLMProxy)
	require.Equal(t, string(authmode.Managed), create.AgentAuthMode)
	require.True(t, create.AgentAuthModeExplicit)
	require.Contains(t, create.AgentProviderEnvKeys, "OPENAI_API_KEY")

	without := &ExecutorCreateRequest{
		InstanceID: "exec-2", TaskID: "task-1", SessionID: "session-1",
		AgentConfig: agents.NewCodexACP(), Metadata: map[string]interface{}{},
	}
	container, err = buildDockerContainerConfig(without, string(models.ExecutorTypeLocalDocker))
	require.NoError(t, err)
	require.Nil(t, container.LLMProxy)
	create = buildContainerCreateInstanceRequest(container, "codex-acp", false, false, false, false, nil)
	require.Nil(t, create.LLMProxy)
}
