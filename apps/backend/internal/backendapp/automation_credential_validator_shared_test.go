package backendapp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/automation"
)

func TestAutomationCredentialValidatorAcceptsSharedAvailableWithoutGrant(t *testing.T) {
	manager := &automationCredentialLifecycleFake{}
	validator := lifecycleAutomationCredentialValidator{
		manager: manager,
		prepareCreator: func(ctx context.Context, _, _, _ string) (context.Context, error) {
			return ctx, nil
		},
	}
	a := &automation.Automation{
		ID: "automation-1", WorkspaceID: "ws-1", CreatedByUserID: "collab",
		CredentialChoices: []automation.CredentialChoiceProjection{{
			Kind: automation.CredentialChoiceWorkspace, RepositoryID: "repo-1",
			Key: "SERVICE_KEY", State: automation.CredentialChoiceSharedAvailable,
		}},
	}
	require.NoError(t, validator.ValidateAutomationCredentials(context.Background(), a, []string{"repo-1"}))
	require.Empty(t, manager.environment.CredentialBindings,
		"a policy-authorized Shared secret must not require a grant binding")
	require.Equal(t, "automation-1", manager.environment.AutomationID)
}

func TestAutomationCredentialValidatorReportsSharedUnavailable(t *testing.T) {
	manager := &automationCredentialLifecycleFake{environmentErr: &agentruntime.AutomationCredentialEnvironmentError{
		Field: "SERVICE_KEY", Source: "repository app",
	}}
	validator := lifecycleAutomationCredentialValidator{
		manager: manager,
		prepareCreator: func(ctx context.Context, _, _, _ string) (context.Context, error) {
			return ctx, nil
		},
	}
	a := &automation.Automation{
		ID: "automation-1", WorkspaceID: "ws-1", CreatedByUserID: "collab",
		CredentialChoices: []automation.CredentialChoiceProjection{{
			Kind: automation.CredentialChoiceWorkspace, RepositoryID: "repo-1",
			Key: "SERVICE_KEY", State: automation.CredentialChoiceSharedAvailable,
		}},
	}
	err := validator.ValidateAutomationCredentials(context.Background(), a, []string{"repo-1"})
	require.Error(t, err)
	require.Equal(t, "SERVICE_KEY", automation.CredentialValidationDetails(err)["field"])
}
