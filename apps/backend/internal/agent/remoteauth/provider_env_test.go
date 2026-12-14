package remoteauth

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestProviderEnvKeysFreeHandACP(t *testing.T) {
	t.Parallel()

	agent := agents.NewFreeHandACP()
	require.Equal(t, []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY"}, ProviderEnvKeys(agent))

	require.True(t, DeclaresProviderEnv(agent, []models.ProfileEnvVar{
		{Key: "OPENAI_API_KEY", Value: "key"},
	}))
	require.True(t, DeclaresProviderEnv(agent, []models.ProfileEnvVar{
		{Key: "ANTHROPIC_API_KEY", Value: "key"},
	}))
	require.False(t, DeclaresProviderEnv(agent, []models.ProfileEnvVar{
		{Key: "HTTP_PROXY", Value: "http://proxy"},
	}))
}
