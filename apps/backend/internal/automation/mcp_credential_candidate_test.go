package automation

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	p "github.com/kdlbs/kandev/apps/backend/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

func TestAutomationMCPCredentialSaveValidatesCandidateSelection(t *testing.T) {
	svc := newTestService(t)
	ctx := WithNativePluginToolIntent(t.Context())
	svc.SetMCPSelectionReaders(automationMCPOptionsCatalog{definitions: []*mcpconfig.MCPServerDefinition{
		{ID: "old", WorkspaceID: "workspace", Enabled: true}, {ID: "new", WorkspaceID: "workspace", Enabled: true},
	}}, nil)
	old := &MCPSelection{BuiltinPackages: []p.PackageID{p.PackageCore}, DefinitionIDs: []string{"old"}}
	a, err := svc.CreateAutomation(ctx, &CreateAutomationRequest{WorkspaceID: "workspace", Name: "Reports", MCPSelection: old})
	require.NoError(t, err)
	var validated *MCPSelection
	svc.SetCredentialValidator(credentialValidatorFunc(func(_ context.Context, candidate *Automation, _ []string) error {
		validated = candidate.MCPSelection.Clone()
		return nil
	}))
	replacement := &MCPSelection{BuiltinPackages: []p.PackageID{p.PackageCore}, DefinitionIDs: []string{"new"}}
	updated, err := svc.UpdateAutomation(ctx, a.ID, &UpdateAutomationRequest{MCPSelection: replacement, ExpectedMCPSelectionRevision: &a.MCPSelectionRevision})
	require.NoError(t, err)
	require.Equal(t, []string{"new"}, validated.DefinitionIDs)
	require.Equal(t, []string{"new"}, updated.MCPSelection.DefinitionIDs)
	// A mode change retires the old template before credential validation.
	mode, workflow := TaskModeNormalTask, "workflow"
	_, err = svc.UpdateAutomation(ctx, a.ID, &UpdateAutomationRequest{TaskMode: &mode, WorkflowID: &workflow, ExpectedMCPSelectionRevision: &updated.MCPSelectionRevision})
	require.NoError(t, err)
	require.Nil(t, validated)
}
