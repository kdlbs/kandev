package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestSelectedProviderBindingFailures(t *testing.T) {
	t.Parallel()

	newRequest := func(secretID string) *LaunchRequest {
		return &LaunchRequest{
			TaskID:                  "task-1",
			SessionID:               "session-1",
			ExecutorType:            string(models.ExecutorTypeSSH),
			AgentAuthMode:           authmode.Managed,
			ExecutorProfileResolved: true,
			ExecutorProfileConfig: map[string]string{
				"remote_auth_secrets": `{"agent:claude-acp:env:ANTHROPIC_API_KEY":"` + secretID + `"}`,
			},
		}
	}
	createSecret := func(t *testing.T, scope secrets.SecretScope, workspaceID string) (*inMemorySecretStore, string) {
		t.Helper()
		store := newInMemorySecretStore()
		secret := &secrets.SecretWithValue{
			Secret: secrets.Secret{Name: "selected", Scope: scope, WorkspaceID: workspaceID},
			Value:  "selected-value",
		}
		require.NoError(t, store.Create(context.Background(), secret))
		return store, secret.ID
	}

	t.Run("revoked binding fails before provisioning", func(t *testing.T) {
		store, secretID := createSecret(t, secrets.ScopeGlobal, "")
		store.revealErr = context.Canceled
		m := newTestManager(t)
		m.secretStore = store

		_, err := m.buildEnvForExecution(context.Background(), "execution-1", newRequest(secretID), agents.NewClaudeACP(),
			&AgentProfileInfo{ProfileID: "profile-1"})

		require.ErrorIs(t, err, ErrSelectedAuthUnavailable)
	})

	t.Run("selected binding conflicts with an explicit profile value", func(t *testing.T) {
		store, secretID := createSecret(t, secrets.ScopeGlobal, "")
		m := newTestManager(t)
		m.secretStore = store
		req := newRequest(secretID)
		req.EnvironmentResolutionRequired = true

		_, err := m.buildEnvForExecution(context.Background(), "execution-1", req, agents.NewClaudeACP(),
			&AgentProfileInfo{ProfileID: "profile-1", EnvVars: []models.ProfileEnvVar{
				{Key: "ANTHROPIC_API_KEY", Value: "profile-value"},
			}})

		require.Error(t, err)
		require.NotContains(t, err.Error(), "selected-value")
	})

	t.Run("executor mode suppresses the selected provider binding", func(t *testing.T) {
		store, secretID := createSecret(t, secrets.ScopeGlobal, "")
		m := newTestManager(t)
		m.secretStore = store
		req := newRequest(secretID)
		req.AgentAuthMode = authmode.Executor

		env, err := m.buildEnvForExecution(context.Background(), "execution-1", req, agents.NewClaudeACP(),
			&AgentProfileInfo{ProfileID: "profile-1"})

		require.NoError(t, err)
		require.NotContains(t, env, "ANTHROPIC_API_KEY")
	})

	t.Run("workspace binding requires the authorized workspace", func(t *testing.T) {
		store, secretID := createSecret(t, secrets.ScopeWorkspace, "workspace-1")
		m := newTestManager(t)
		m.secretStore = store
		req := newRequest(secretID)
		req.WorkspaceID = "workspace-2"

		_, err := m.buildEnvForExecution(context.Background(), "execution-1", req, agents.NewClaudeACP(),
			&AgentProfileInfo{ProfileID: "profile-1"})

		require.ErrorIs(t, err, ErrSelectedAuthUnavailable)
	})
}
