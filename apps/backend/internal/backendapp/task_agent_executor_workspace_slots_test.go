package backendapp

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestTaskAgentExecutorCompatibilityWorkspaceSlotProof(t *testing.T) {
	agent := agents.NewClaudeACP()
	validator := taskAgentExecutorCompatibilityValidator{
		profiles:      compatibilityAgentReaderStub{agent: &settingsmodels.Agent{Name: agent.ID()}},
		agentRegistry: newCompatibilityRegistry(t, agent),
	}
	profile := &settingsmodels.AgentProfile{ID: "profile", AgentID: "agent-row", EnvVars: []models.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", WorkspaceSecretSlotID: "slot"}}}
	executor := &models.Executor{ID: "ssh", Type: models.ExecutorTypeSSH, Status: models.ExecutorStatusActive}
	executorProfile := &models.ExecutorProfile{ID: "executor-profile"}
	ctx := models.WithExecutorWorkspace(authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice", Role: authn.RoleMember}), "workspace")
	require.ErrorIs(t, validator.ValidateAgentProfileForExecutor(ctx, profile, executor, executorProfile), remoteauth.ErrAdmissionRefused)
	calls := 0
	denied := false
	validator.SetWorkspaceSlotValidator(func(_ context.Context, slotID, workspaceID string) error {
		require.Equal(t, "slot", slotID)
		require.Equal(t, "workspace", workspaceID)
		calls++
		if denied {
			return errors.New("workspace credential denied")
		}
		return nil
	})
	require.NoError(t, validator.ValidateAgentProfileForExecutor(ctx, profile, executor, executorProfile))
	denied = true
	require.ErrorIs(t, validator.ValidateAgentProfileForExecutor(ctx, profile, executor, executorProfile), remoteauth.ErrAdmissionRefused)
	require.Equal(t, 2, calls)
}
