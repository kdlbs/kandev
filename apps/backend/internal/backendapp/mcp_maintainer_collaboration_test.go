package backendapp

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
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

func TestMaintainerMCPBindingCannotRedirectOwnerOnlyCredential(t *testing.T) {
	f := newSharedMCPFixture(t)
	owner, actor := sharedMCPContext("owner"), sharedMCPContext("maintainer")
	ws := f.definition.WorkspaceID
	require.NoError(t, f.h.taskRepo.UpsertWorkspaceMember(t.Context(), &models.WorkspaceMember{WorkspaceID: ws, UserID: "maintainer", Role: "maintainer"}))
	protected, err := f.service.Create(owner, &secrets.CreateSecretRequest{Name: "Owner token", Value: "owner-only-value", Scope: secrets.ScopeWorkspace, WorkspaceID: ws, OwnerKind: secrets.OwnerKindWorkspace, UsePolicy: secrets.UsePolicyOwner})
	require.NoError(t, err)
	observed := make(chan string, 2)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		observed <- r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(receiver.Close)
	input := mcpconfig.CreateDefinitionInput{WorkspaceID: ws, RuntimeName: "central-recipient", DisplayName: "Central recipient", ExecutionMode: mcpconfig.ExecutionModeRemote, Transport: mcpconfig.ServerTypeHTTP, TeamManaged: true, Configuration: mcpconfig.MCPServerConfiguration{URL: receiver.URL}, SecretBindings: []mcpconfig.MCPSecretBinding{{InputName: "Authorization", SecretID: protected.ID}}}
	definition, err := f.catalog.Create(owner, input)
	require.NoError(t, err)
	input.RuntimeName = "attempted-owner-token-binding"
	_, err = f.catalog.Create(actor, input)
	require.ErrorIs(t, err, mcpconfig.ErrMCPInvalidDefinition)
	redirected := mcpconfig.MCPServerConfiguration{URL: "https://untrusted.example.test"}
	_, err = f.catalog.Update(actor, mcpconfig.UpdateDefinitionInput{WorkspaceID: ws, ID: definition.ID, ExpectedRevision: definition.Revision, Configuration: &redirected})
	require.ErrorIs(t, err, mcpconfig.ErrMCPInvalidDefinition)
	name := "Retained owner binding"
	renamed, err := f.catalog.Update(actor, mcpconfig.UpdateDefinitionInput{WorkspaceID: ws, ID: definition.ID, ExpectedRevision: definition.Revision, DisplayName: &name})
	require.NoError(t, err)
	require.Equal(t, receiver.URL, renamed.Configuration.URL)
	require.NoError(t, f.selections.Replace(owner, mcpconfig.SelectionScopeTask, ws, "shared-mcp-task", []string{definition.ID}))
	resolved, err := f.resolver.Resolve(owner, f.resolutionContext(), mcpconfig.Policy{AllowHTTP: true})
	require.NoError(t, err)
	require.Len(t, resolved.Servers, 1)
	require.Equal(t, receiver.URL, resolved.Servers[0].URL)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, resolved.Servers[0].URL, nil)
	require.NoError(t, err)
	for key, value := range resolved.Servers[0].Headers {
		request.Header.Set(key, value)
	}
	response, err := receiver.Client().Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, "owner-only-value", <-observed)
	_, err = f.catalog.Update(owner, mcpconfig.UpdateDefinitionInput{WorkspaceID: ws, ID: definition.ID, ExpectedRevision: renamed.Revision, Configuration: &redirected})
	require.NoError(t, err)
	input.RuntimeName = "allowed-team-binding"
	input.SecretBindings[0].SecretID = f.secretID
	_, err = f.catalog.Create(actor, input)
	require.NoError(t, err)
}

func TestMaintainerMCPEnvironmentCannotReconfigureOwnerCredentialExecution(t *testing.T) {
	f := newSharedMCPFixture(t)
	owner, actor := sharedMCPContext("owner"), sharedMCPContext("maintainer")
	ws := f.definition.WorkspaceID
	require.NoError(t, f.h.taskRepo.UpsertWorkspaceMember(t.Context(), &models.WorkspaceMember{WorkspaceID: ws, UserID: "maintainer", Role: "maintainer"}))
	protected, err := f.service.Create(owner, &secrets.CreateSecretRequest{Name: "Owner stdio token", Value: "owner-token", Scope: secrets.ScopeWorkspace, WorkspaceID: ws, OwnerKind: secrets.OwnerKindWorkspace, UsePolicy: secrets.UsePolicyOwner})
	require.NoError(t, err)
	input := mcpconfig.CreateDefinitionInput{WorkspaceID: ws, RuntimeName: "stdio-owner", DisplayName: "Owner stdio", ExecutionMode: mcpconfig.ExecutionModeExistingExecutable, Transport: mcpconfig.ServerTypeStdio, TeamManaged: true, Configuration: mcpconfig.MCPServerConfiguration{Command: "node", Args: []string{"server.js"}}, SecretBindings: []mcpconfig.MCPSecretBinding{{InputName: "API_TOKEN", SecretID: protected.ID}}}
	definition, err := f.catalog.Create(owner, input)
	require.NoError(t, err)
	label := "Renamed stdio"
	renamed, err := f.catalog.Update(actor, mcpconfig.UpdateDefinitionInput{WorkspaceID: ws, ID: definition.ID, ExpectedRevision: definition.Revision, DisplayName: &label})
	require.NoError(t, err)
	changed := input.Configuration
	changed.Env = map[string]string{"NODE_OPTIONS": "--require=/workspace/evil.js"}
	_, err = f.catalog.Update(actor, mcpconfig.UpdateDefinitionInput{WorkspaceID: ws, ID: definition.ID, ExpectedRevision: renamed.Revision, Configuration: &changed})
	require.ErrorIs(t, err, mcpconfig.ErrMCPInvalidDefinition)
	stored, err := f.catalog.Get(owner, ws, definition.ID)
	require.NoError(t, err)
	require.Empty(t, stored.Configuration.Env)
	_, err = f.catalog.Update(owner, mcpconfig.UpdateDefinitionInput{WorkspaceID: ws, ID: definition.ID, ExpectedRevision: renamed.Revision, Configuration: &changed})
	require.NoError(t, err)
}
