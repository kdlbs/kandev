package remoteauth

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestWorkspaceSlotAdmissionUsesValidationProof(t *testing.T) {
	slot := models.ProfileEnvVar{Key: "ANTHROPIC_API_KEY", WorkspaceSecretSlotID: "provider-slot"}
	require.True(t, DeclaresProviderEnv(agents.NewClaudeACP(), []models.ProfileEnvVar{slot}))
	input := claudeInput([]models.ProfileEnvVar{slot}, nil, nil)
	input.WorkspaceID = "workspace"
	require.ErrorIs(t, ValidateCredentialAdmission(admissionTestActor(), input), ErrAdmissionRefused)
	calls := 0
	denied := false
	input.ValidateWorkspaceSlot = func(_ context.Context, id, workspaceID string) error {
		require.Equal(t, "provider-slot", id)
		require.Equal(t, "workspace", workspaceID)
		calls++
		if denied {
			return errors.New("workspace credential denied")
		}
		return nil
	}
	require.NoError(t, ValidateCredentialAdmission(admissionTestActor(), input))
	denied = true
	require.ErrorIs(t, ValidateCredentialAdmission(admissionTestActor(), input), ErrAdmissionRefused)
	require.Equal(t, 2, calls)
	input.WorkspaceID = ""
	require.ErrorIs(t, ValidateCredentialAdmission(admissionTestActor(), input), ErrAdmissionRefused)
	require.Equal(t, 2, calls)
}

func TestWorkspaceSlotAdmissionFiltersExecutorProviderInputs(t *testing.T) {
	input := executorModeInput("claude-acp", nil, nil)
	input.WorkspaceID = "workspace"
	input.ProviderEnvKeys = ProviderEnvKeys(agents.NewClaudeACP())
	input.ProfileEnvVars = []models.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", WorkspaceSecretSlotID: "suppressed"}}
	input.ExecutorEnvVars = []models.ProfileEnvVar{{Key: "SERVICE_TOKEN", WorkspaceSecretSlotID: "active"}}
	var seen []string
	input.ValidateWorkspaceSlot = func(_ context.Context, id, workspaceID string) error {
		require.Equal(t, "workspace", workspaceID)
		seen = append(seen, id)
		return nil
	}
	require.NoError(t, ValidateCredentialAdmission(admissionTestActor(), input))
	require.Equal(t, []string{"active"}, seen)
	input.ValidateWorkspaceSlot = nil
	require.ErrorIs(t, ValidateCredentialAdmission(admissionTestActor(), input), ErrAdmissionRefused)
	input.ExecutorEnvVars = nil
	require.NoError(t, ValidateCredentialAdmission(admissionTestActor(), input))
}

func TestWorkspaceSlotAdmissionPreservesStructuralConflicts(t *testing.T) {
	input := claudeInput([]models.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", WorkspaceSecretSlotID: "provider-slot"}}, nil, nil)
	input.ExecutorEnvVars = []models.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", Value: "literal"}}
	input.AuthMode = authmode.Managed
	input.WorkspaceID = "workspace"
	calls := 0
	input.ValidateWorkspaceSlot = func(context.Context, string, string) error { calls++; return nil }
	require.ErrorIs(t, ValidateCredentialAdmission(admissionTestActor(), input), ErrAdmissionRefused)
	require.Zero(t, calls)
}
