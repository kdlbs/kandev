package mcpconfig

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// @covers AC-OFFICE-AUTOMATION-MCP-001.2, AC-OFFICE-AUTOMATION-MCP-003.5
func TestAutomationMCPSelectionUnion(t *testing.T) {
	catalogRepo := newCatalogRepositoryFake()
	catalog := NewCatalogService(catalogRepo)
	d, err := catalog.Create(t.Context(), CreateDefinitionInput{WorkspaceID: "workspace", RuntimeName: "reports", DisplayName: "Reports", ExecutionMode: ExecutionModeRemote, Transport: ServerTypeHTTP, Configuration: MCPServerConfiguration{URL: "https://reports.example.test/mcp"}})
	require.NoError(t, err)
	selections := newSelectionRepositoryFake()
	selections.values[selections.key(SelectionScopeProfile, "workspace", "profile")] = []string{d.ID}
	rc := ResolutionContext{WorkspaceID: "workspace", TaskID: "task", ProfileID: "profile", Automation: &AutomationMCPContribution{AutomationID: "automation", WorkspaceID: "workspace", TaskID: "task", Revision: 1, DefinitionIDs: []string{d.ID}}}
	result, err := NewResolver(catalogRepo, selections).Resolve(t.Context(), rc, Policy{AllowHTTP: true})
	require.NoError(t, err)
	require.Len(t, result.Servers, 1)
	require.Len(t, result.Servers[0].Origins, 2)
	require.Equal(t, "automation", string(result.Servers[0].Origins[1].Scope))
}

func TestAutomationMCPDefinitionDeletionRequiresConfirmation(t *testing.T) {
	repo := newCatalogRepositoryFake()
	catalog := NewCatalogService(repo)
	writer, ok := any(catalog).(interface {
		SetAutomationUsageReader(func(context.Context, string) (map[string]int, error))
	})
	require.True(t, ok, "catalog deletion must include automation references")

	d, err := catalog.Create(t.Context(), CreateDefinitionInput{WorkspaceID: "workspace", RuntimeName: "reports", DisplayName: "Reports", ExecutionMode: ExecutionModeRemote, Transport: ServerTypeHTTP, Configuration: MCPServerConfiguration{URL: "https://reports.example.test/mcp"}})
	require.NoError(t, err)
	writer.SetAutomationUsageReader(func(context.Context, string) (map[string]int, error) { return map[string]int{d.ID: 1}, nil })
	require.ErrorIs(t, catalog.Delete(t.Context(), "workspace", d.ID, d.Revision, false), ErrMCPDefinitionSelected)
	_, err = catalog.Get(t.Context(), "workspace", d.ID)
	require.NoError(t, err)
	require.NoError(t, catalog.Delete(t.Context(), "workspace", d.ID, d.Revision, true))
	_, err = catalog.Get(t.Context(), "workspace", d.ID)
	require.ErrorIs(t, err, ErrMCPServerDefinitionNotFound)
}

func TestAutomationMCPPreflightNeedsNoInventedTask(t *testing.T) {
	contribution := &AutomationMCPContribution{AutomationID: "auto-1", WorkspaceID: "workspace", Revision: 1, DefinitionIDs: []string{"portal"}}
	rc := ResolutionContext{WorkspaceID: "workspace", Automation: contribution, ValidateOnly: true}
	origins := make(map[string][]SelectionOrigin)
	if err := AddAutomationMCPOrigins(rc, origins); err != nil {
		t.Fatalf("preflight before task creation: %v", err)
	}
	if len(origins["portal"]) != 1 {
		t.Fatal("preflight lost automation-only MCP")
	}
	rc.ValidateOnly = false
	if err := AddAutomationMCPOrigins(rc, make(map[string][]SelectionOrigin)); err == nil {
		t.Fatal("delivery without task must remain invalid")
	}
}

func TestAutomationMCPPreflightAllowsUnsavedSelection(t *testing.T) {
	contribution := &AutomationMCPContribution{WorkspaceID: "workspace", DefinitionIDs: []string{"reports"}}
	rc := ResolutionContext{WorkspaceID: "workspace", Automation: contribution, ValidateOnly: true}
	require.NoError(t, AddAutomationMCPOrigins(rc, map[string][]SelectionOrigin{}))
	rc.ValidateOnly = false
	require.Error(t, AddAutomationMCPOrigins(rc, map[string][]SelectionOrigin{}))
	rc.ValidateOnly = true
	contribution.Revision = -1
	require.Error(t, AddAutomationMCPOrigins(rc, map[string][]SelectionOrigin{}))
	contribution.Revision = 0
	contribution.WorkspaceID = "foreign"
	require.Error(t, AddAutomationMCPOrigins(rc, map[string][]SelectionOrigin{}))
	contribution.WorkspaceID = "workspace"
	contribution.TaskID = "other-task"
	require.Error(t, AddAutomationMCPOrigins(rc, map[string][]SelectionOrigin{}))
}
