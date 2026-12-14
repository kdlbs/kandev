package backendapp

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/automation"
	"github.com/stretchr/testify/require"
)

func TestAutomationMCPCredentialValidatorProjectsSavedSelection(t *testing.T) {
	manager := &automationCredentialLifecycleFake{}
	validator := lifecycleAutomationCredentialValidator{
		manager: manager,
		prepareCreator: func(ctx context.Context, workspace, creator, executor string) (context.Context, error) {
			require.Equal(t, "workspace", workspace)
			require.Equal(t, "creator", creator)
			return authn.WithIdentity(ctx, authn.Identity{UserID: creator}), nil
		},
	}
	a := &automation.Automation{ID: "automation", WorkspaceID: "workspace", CreatedByUserID: "creator",
		AutomationRevision: 7, MCPSelectionRevision: 3, ContinuationTaskID: "continued-task",
		ContinuationPolicy: automation.ContinuationPolicyReuseThread,
		MCPSelection:       &automation.MCPSelection{DefinitionIDs: []string{"selected-mcp"}},
	}
	require.NoError(t, validator.ValidateAutomationCredentials(t.Context(), a, nil))
	require.Equal(t, []string{"selected-mcp"}, manager.environment.MCPDefinitionIDs)
	require.Equal(t, int64(3), manager.environment.AutomationRevision)
	require.Equal(t, "continued-task", manager.environment.TaskID)
	require.Empty(t, manager.environment.SessionID)
	a.MCPSelection.DefinitionIDs[0] = "changed-after-validation"
	require.Equal(t, []string{"selected-mcp"}, manager.environment.MCPDefinitionIDs)
	a.ContinuationPolicy = automation.ContinuationPolicyNewTask
	require.NoError(t, validator.ValidateAutomationCredentials(t.Context(), a, nil))
	require.Empty(t, manager.environment.TaskID, "new-task policy must not validate a stale continuation")
}

func TestAutomationMCPCredentialValidatorProjectsExplicitTarget(t *testing.T) {
	for _, target := range []automation.CredentialTarget{{TaskID: "actual-task", SessionID: "actual-session"}, {}} {
		t.Run(target.TaskID, func(t *testing.T) {
			manager := &automationCredentialLifecycleFake{}
			validator := lifecycleAutomationCredentialValidator{manager: manager, prepareCreator: func(ctx context.Context, _, _, _ string) (context.Context, error) { return ctx, nil }}
			a := &automation.Automation{ID: "automation", WorkspaceID: "workspace", ContinuationTaskID: "saved-task"}
			ctx := automation.WithCredentialTarget(t.Context(), target.TaskID, target.SessionID)
			require.NoError(t, validator.ValidateAutomationCredentials(ctx, a, nil))
			require.Equal(t, target.TaskID, manager.environment.TaskID)
			require.Equal(t, target.SessionID, manager.environment.SessionID)
			require.Equal(t, "saved-task", a.ContinuationTaskID)
		})
	}
}
