package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestKubernetesRecoveryRequestRestoresLLMProxyPolicy(t *testing.T) {
	t.Parallel()

	intent := llmproxy.Intent{
		Mode:    llmproxy.ModeA2,
		Adapter: llmproxy.AdapterCodexACP,
		Owner:   llmproxy.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 4},
		Routes:  []llmproxy.Route{{ID: "/openai", Provider: llmproxy.ProviderOpenAI}},
		Credentials: []llmproxy.CredentialRef{
			{RouteID: "/openai", HandleID: "handle-1", WorkspaceID: "ws-1"},
		},
	}
	record := &models.ExecutorRunning{
		AgentExecutionID: "exec-1",
		SessionID:        "session-1",
		TaskID:           "task-1",
		Metadata: map[string]interface{}{
			MetadataKeyLLMProxyIntent:        intent,
			MetadataKeyAgentAuthMode:         string(authmode.Managed),
			MetadataKeyAgentAuthModeExplicit: true,
		},
	}
	req, ok := kubernetesRecoveryRequest(record)
	require.True(t, ok)
	require.NotNil(t, req.LLMProxy)
	require.Equal(t, llmproxy.ModeA2, req.LLMProxy.Mode)
	require.Equal(t, authmode.Managed, req.AgentAuthMode)
	require.True(t, req.AgentAuthModeExplicit)
	require.Contains(t, req.AgentProviderEnvKeys, "OPENAI_API_KEY")
}
