package backendapp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type proxyAdmissionSecretStore struct {
	secrets.SecretStore
}

func (proxyAdmissionSecretStore) Get(_ context.Context, id string) (*secrets.Secret, error) {
	return &secrets.Secret{ID: id, Name: "proxy", Scope: secrets.ScopeGlobal}, nil
}

func TestTaskAgentExecutorCompatibilityAcceptsProxyOnlyOMP(t *testing.T) {
	agent := agents.NewOmpACP()
	validator := taskAgentExecutorCompatibilityValidator{
		profiles:      compatibilityAgentReaderStub{agent: &settingsmodels.Agent{Name: agent.ID()}},
		agentRegistry: newCompatibilityRegistry(t, agent),
		secrets:       proxyAdmissionSecretStore{},
	}
	config := map[string]string{
		"auth_mode":          "managed",
		"llm_proxy_bindings": `{"omp-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"secret-1"}]}}`,
	}
	require.NoError(t, validator.ValidateAgentProfileForExecutor(
		context.Background(),
		&settingsmodels.AgentProfile{ID: "omp", AgentID: "agent-row"},
		&models.Executor{ID: "ssh", Type: models.ExecutorTypeSSH, Status: models.ExecutorStatusActive},
		&models.ExecutorProfile{ID: "profile", Config: config},
	))
}
