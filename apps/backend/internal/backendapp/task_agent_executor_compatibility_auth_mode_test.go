package backendapp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestTaskAgentExecutorCompatibilityAuthMode(t *testing.T) {
	t.Parallel()

	t.Run("explicit executor mode passes remote admission without credentials", func(t *testing.T) {
		agent := agents.NewClaudeACP()
		validator := taskAgentExecutorCompatibilityValidator{
			profiles:      compatibilityAgentReaderStub{agent: &settingsmodels.Agent{Name: agent.ID()}},
			agentRegistry: newCompatibilityRegistry(t, agent),
		}

		err := validator.ValidateAgentProfileForExecutor(
			context.Background(),
			&settingsmodels.AgentProfile{ID: "claude", AgentID: "agent-row"},
			&models.Executor{ID: "ssh", Type: models.ExecutorTypeSSH, Status: models.ExecutorStatusActive},
			&models.ExecutorProfile{ID: "profile", Config: map[string]string{"auth_mode": "executor"}},
		)

		require.NoError(t, err)
	})

	t.Run("executor mode passes for Copilot which has no remote auth spec", func(t *testing.T) {
		agent := agents.NewCopilotACP()
		validator := taskAgentExecutorCompatibilityValidator{
			profiles:      compatibilityAgentReaderStub{agent: &settingsmodels.Agent{Name: agent.ID()}},
			agentRegistry: newCompatibilityRegistry(t, agent),
		}

		err := validator.ValidateAgentProfileForExecutor(
			context.Background(),
			&settingsmodels.AgentProfile{ID: "copilot", AgentID: "agent-row"},
			&models.Executor{ID: "ssh", Type: models.ExecutorTypeSSH, Status: models.ExecutorStatusActive},
			&models.ExecutorProfile{ID: "profile", Config: map[string]string{"auth_mode": "executor"}},
		)

		require.NoError(t, err)
	})

	t.Run("implicit SSH profile with provider profile env resolves managed", func(t *testing.T) {
		agent := agents.NewClaudeACP()
		validator := taskAgentExecutorCompatibilityValidator{
			profiles:      compatibilityAgentReaderStub{agent: &settingsmodels.Agent{Name: agent.ID()}},
			agentRegistry: newCompatibilityRegistry(t, agent),
		}

		err := validator.ValidateAgentProfileForExecutor(
			context.Background(),
			&settingsmodels.AgentProfile{
				ID:      "claude",
				AgentID: "agent-row",
				EnvVars: []models.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", Value: "synthetic-key"}},
			},
			&models.Executor{ID: "ssh", Type: models.ExecutorTypeSSH, Status: models.ExecutorStatusActive},
			&models.ExecutorProfile{ID: "profile"},
		)

		require.NoError(t, err)
	})

	t.Run("implicit SSH profile without provider intent defaults to executor", func(t *testing.T) {
		agent := agents.NewClaudeACP()
		validator := taskAgentExecutorCompatibilityValidator{
			profiles:      compatibilityAgentReaderStub{agent: &settingsmodels.Agent{Name: agent.ID()}},
			agentRegistry: newCompatibilityRegistry(t, agent),
		}

		err := validator.ValidateAgentProfileForExecutor(
			context.Background(),
			&settingsmodels.AgentProfile{ID: "claude", AgentID: "agent-row"},
			&models.Executor{ID: "ssh", Type: models.ExecutorTypeSSH, Status: models.ExecutorStatusActive},
			&models.ExecutorProfile{ID: "profile"},
		)

		require.NoError(t, err)
	})

	t.Run("explicit managed mode without a configured route fails", func(t *testing.T) {
		agent := agents.NewClaudeACP()
		validator := taskAgentExecutorCompatibilityValidator{
			profiles:      compatibilityAgentReaderStub{agent: &settingsmodels.Agent{Name: agent.ID()}},
			agentRegistry: newCompatibilityRegistry(t, agent),
		}

		err := validator.ValidateAgentProfileForExecutor(
			context.Background(),
			&settingsmodels.AgentProfile{ID: "claude", AgentID: "agent-row"},
			&models.Executor{ID: "ssh", Type: models.ExecutorTypeSSH, Status: models.ExecutorStatusActive},
			&models.ExecutorProfile{ID: "profile", Config: map[string]string{"auth_mode": "managed"}},
		)

		require.Error(t, err)
	})

	t.Run("malformed stored mode fails closed", func(t *testing.T) {
		agent := agents.NewClaudeACP()
		validator := taskAgentExecutorCompatibilityValidator{
			profiles:      compatibilityAgentReaderStub{agent: &settingsmodels.Agent{Name: agent.ID()}},
			agentRegistry: newCompatibilityRegistry(t, agent),
		}

		err := validator.ValidateAgentProfileForExecutor(
			context.Background(),
			&settingsmodels.AgentProfile{ID: "claude", AgentID: "agent-row"},
			&models.Executor{ID: "ssh", Type: models.ExecutorTypeSSH, Status: models.ExecutorStatusActive},
			&models.ExecutorProfile{ID: "profile", Config: map[string]string{"auth_mode": "bogus"}},
		)

		require.Error(t, err)
	})
}
