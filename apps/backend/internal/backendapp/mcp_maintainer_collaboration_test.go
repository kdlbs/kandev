package backendapp

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

type readOnlyCatalogConversation struct{}

func (readOnlyCatalogConversation) Enabled() bool                       { return true }
func (readOnlyCatalogConversation) IsConversation(context.Context) bool { return true }
func (readOnlyCatalogConversation) CallerTaskID(context.Context) string { return "shared-mcp-task" }
func (readOnlyCatalogConversation) Authorize(_ context.Context, _ string, action models.WorkspaceCollaborationAction) error {
	if action == models.CollaborationRead {
		return nil
	}
	return taskservice.ErrForbidden
}

func TestMCPCatalogManagementPreservesConversationControlBoundary(t *testing.T) {
	f := newSharedMCPFixture(t)
	f.h.taskSvc.SetWorkspaceCollaboration(readOnlyCatalogConversation{}, nil)
	owner := sharedMCPContext("owner")
	before, err := f.catalog.Get(owner, f.definition.WorkspaceID, f.definition.ID)
	require.NoError(t, err)
	require.False(t, before.CanManage)
	config := mcpconfig.MCPServerConfiguration{URL: "https://changed.example.test"}
	_, err = f.catalog.Update(owner, mcpconfig.UpdateDefinitionInput{WorkspaceID: before.WorkspaceID, ID: before.ID, ExpectedRevision: before.Revision, Configuration: &config})
	require.ErrorIs(t, err, mcpconfig.ErrMCPManagementAccess)
	require.ErrorIs(t, f.catalog.Delete(owner, before.WorkspaceID, before.ID, before.Revision, true), mcpconfig.ErrMCPManagementAccess)
	_, err = f.catalog.Create(owner, mcpconfig.CreateDefinitionInput{WorkspaceID: before.WorkspaceID, RuntimeName: "new-server", DisplayName: "New server", ExecutionMode: mcpconfig.ExecutionModeRemote, Transport: mcpconfig.ServerTypeHTTP, Configuration: config})
	require.ErrorIs(t, err, mcpconfig.ErrMCPManagementAccess)
	after, err := f.catalog.Get(owner, before.WorkspaceID, before.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)
}
