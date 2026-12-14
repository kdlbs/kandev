package backendapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"github.com/stretchr/testify/require"
)

type sharedMCPFixture struct {
	h          bootStateTestHarness
	store      secrets.SecretStore
	service    *secrets.Service
	catalog    *mcpconfig.CatalogService
	selections *mcpconfig.SelectionService
	resolver   *mcpconfig.Resolver
	definition *mcpconfig.MCPServerDefinition
	secretID   string
	log        *logger.Logger
}

func sharedMCPContext(user string) context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{UserID: user})
}

func (f *sharedMCPFixture) newService() *secrets.Service {
	service := secrets.NewService(secrets.NewUserVisibleStore(f.store), f.log)
	service.SetAuthEnabled(func() bool { return true })
	service.SetSharedSecretAuthority(func(ctx context.Context, workspaceID, userID string) (authz.Decision, error) {
		if userID != "" {
			ctx = authn.WithIdentity(ctx, authn.Identity{UserID: userID})
		}
		return f.h.taskSvc.WorkspaceDecisionByID(ctx, workspaceID)
	})
	return service
}

func newSharedMCPFixture(t *testing.T) *sharedMCPFixture {
	t.Helper()
	f := &sharedMCPFixture{h: newBootStateTestHarness(t)}
	// Authority reads need a connection while the secret transaction holds its writer.
	f.h.db.SetMaxOpenConns(4)
	var err error
	f.log, err = logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	agents, closeAgents, err := settingsstore.Provide(f.h.db, f.h.db, f.log)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeAgents()) })
	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	store, closeSecrets, err := secrets.Provide(f.h.db, f.h.db, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeSecrets()) })
	f.store = store
	require.NoError(t, f.h.taskRepo.CreateWorkspace(t.Context(), &models.Workspace{ID: "shared-mcp-workspace", Name: "Shared MCP", OwnerID: "owner"}))
	for _, member := range []models.WorkspaceMember{
		{WorkspaceID: "shared-mcp-workspace", UserID: "collaborator", Role: "collaborator", AddedBy: "owner"},
		{WorkspaceID: "shared-mcp-workspace", UserID: "viewer", Role: "viewer", AddedBy: "owner"},
	} {
		require.NoError(t, f.h.taskRepo.UpsertWorkspaceMember(t.Context(), &member))
	}
	require.NoError(t, f.h.taskRepo.CreateTask(t.Context(), &models.Task{ID: "shared-mcp-task", WorkspaceID: "shared-mcp-workspace", Title: "Use MCP", State: "created", Priority: "medium"}))
	require.NoError(t, f.h.taskRepo.CreateTaskSession(t.Context(), &models.TaskSession{ID: "shared-mcp-session", TaskID: "shared-mcp-task", ExecutorProfileID: "deleted-executor-profile", State: models.TaskSessionStateCompleted}))
	f.service = f.newService()
	item, err := f.service.Create(sharedMCPContext("owner"), &secrets.CreateSecretRequest{Name: "TEAM_MCP", Value: "shared-mcp-private-value", Scope: secrets.ScopeWorkspace, WorkspaceID: "shared-mcp-workspace", OwnerKind: secrets.OwnerKindWorkspace, UsePolicy: secrets.UsePolicyCollaborators})
	require.NoError(t, err)
	f.secretID = item.ID
	params := routeParams{taskSvc: f.h.taskSvc, secretsSvc: f.service}
	f.catalog = mcpconfig.NewCatalogService(agents)
	f.catalog.SetWorkspaceAuthorizer(f.h.taskSvc.AuthorizeWorkspaceAccess)
	configureMCPCatalogAuthority(params, f.catalog)
	f.definition, err = f.catalog.Create(sharedMCPContext("owner"), mcpconfig.CreateDefinitionInput{WorkspaceID: "shared-mcp-workspace", RuntimeName: "team-tools", DisplayName: "Team tools", ExecutionMode: mcpconfig.ExecutionModeRemote, Transport: mcpconfig.ServerTypeHTTP, Configuration: mcpconfig.MCPServerConfiguration{URL: "https://mcp.example.test"}, SecretBindings: []mcpconfig.MCPSecretBinding{{InputName: "Authorization", SecretID: item.ID}}})
	require.NoError(t, err)
	f.selections = mcpconfig.NewSelectionService(agents, agents)
	f.selections.SetWorkspaceAuthorizer(f.h.taskSvc.AuthorizeWorkspaceAccess)
	f.selections.SetOwnerValidator(mcpSelectionOwnerValidator(params))
	require.NoError(t, f.selections.Replace(sharedMCPContext("owner"), mcpconfig.SelectionScopeTask, "shared-mcp-workspace", "shared-mcp-task", []string{f.definition.ID}))
	manager := &lifecycle.Manager{}
	manager.SetSecretRuntimeResolver(f.service)
	f.resolver = mcpconfig.NewResolver(agents, agents)
	f.resolver.SetSecretResolver(manager.ResolveMCPSecret)
	return f
}

func (f *sharedMCPFixture) resolutionContext() mcpconfig.ResolutionContext {
	return mcpconfig.ResolutionContext{WorkspaceID: "shared-mcp-workspace", TaskID: "shared-mcp-task", SessionID: "shared-mcp-session", AutomationRunID: "shared-mcp-run"}
}

// @covers AC-WORKSPACES-SHARED-SECRETS-005.10
func TestSharedMCPDeliveryPersistsHistoricalTaskAdmission(t *testing.T) {
	f := newSharedMCPFixture(t)
	collaborator := sharedMCPContext("collaborator")
	f.h.taskSvc.SetSharedSecretUseChecker(f.service.AuthorizeSharedSecretTaskUse)
	require.NoError(t, f.h.taskSvc.AuthorizeTaskPromptScope(collaborator, "shared-mcp-task"))
	require.NoError(t, f.h.taskSvc.AuthorizeTaskScope(collaborator, "shared-mcp-task", authz.ScopeSessionExec))
	shared := f.store.(secrets.SharedSecretStore)
	uses, err := shared.ListSharedSecretUses(t.Context(), f.secretID, "shared-mcp-workspace", 10)
	require.NoError(t, err)
	require.Empty(t, uses, "saving catalog and selections must not create a use")
	result, err := f.resolver.Resolve(collaborator, f.resolutionContext(), mcpconfig.Policy{AllowHTTP: true})
	require.NoError(t, err)
	require.Len(t, result.Servers, 1)
	observed := make(chan string, 1)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		observed <- r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(receiver.Close)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, receiver.URL, nil)
	require.NoError(t, err)
	for key, value := range result.Servers[0].Headers {
		request.Header.Set(key, value)
	}
	response, err := receiver.Client().Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, "shared-mcp-private-value", <-observed)
	uses, err = shared.ListSharedSecretUses(t.Context(), f.secretID, "shared-mcp-workspace", 10)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	use := uses[0]
	require.Equal(t, "shared-mcp-workspace", use.WorkspaceID)
	require.Equal(t, "shared-mcp-task", use.TaskID)
	require.Equal(t, "shared-mcp-session", use.SessionID)
	require.Equal(t, "shared-mcp-run", use.AutomationRunID)
	require.Equal(t, "collaborator", use.ActorUserID)
	require.Equal(t, "mcp."+f.definition.ID+".Authorization", use.EnvKey)
	require.False(t, use.GrantAuthorized)
	policy := secrets.UsePolicyOwner
	_, err = f.service.UpdateWorkspaceSecret(sharedMCPContext("owner"), f.secretID, "shared-mcp-workspace", &secrets.UpdateSecretRequest{UsePolicy: &policy})
	require.NoError(t, err)
	require.NoError(t, f.selections.Replace(sharedMCPContext("owner"), mcpconfig.SelectionScopeTask, "shared-mcp-workspace", "shared-mcp-task", nil))
	f.h.taskSvc.SetSharedSecretUseChecker(f.newService().AuthorizeSharedSecretTaskUse)
	require.ErrorIs(t, f.h.taskSvc.AuthorizeTaskPromptScope(collaborator, "shared-mcp-task"), taskservice.ErrSharedSecretNotPermitted)
	require.ErrorIs(t, f.h.taskSvc.AuthorizeTaskScope(collaborator, "shared-mcp-task", authz.ScopeSessionExec), taskservice.ErrSharedSecretNotPermitted)
	require.NoError(t, f.h.taskSvc.AuthorizeTaskAccess(collaborator, "shared-mcp-task"))
	require.NoError(t, f.h.taskSvc.AuthorizeTaskAccess(sharedMCPContext("viewer"), "shared-mcp-task"))
	require.NoError(t, f.h.taskSvc.AuthorizeTaskPromptScope(sharedMCPContext("owner"), "shared-mcp-task"))
	policy = secrets.UsePolicyCollaborators
	_, err = f.service.UpdateWorkspaceSecret(sharedMCPContext("owner"), f.secretID, "shared-mcp-workspace", &secrets.UpdateSecretRequest{UsePolicy: &policy})
	require.NoError(t, err)
	require.NoError(t, f.h.taskSvc.AuthorizeTaskPromptScope(collaborator, "shared-mcp-task"))
	require.NoError(t, f.h.taskSvc.AuthorizeTaskScope(collaborator, "shared-mcp-task", authz.ScopeSessionExec))
}

// @covers AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-001.1
func TestSharedMCPCatalogProductionAuthorityRejectsURLOnlyEdit(t *testing.T) {
	f := newSharedMCPFixture(t)
	for _, user := range []string{"collaborator", "viewer"} {
		configuration := mcpconfig.MCPServerConfiguration{URL: "https://untrusted.example.test"}
		_, err := f.catalog.Update(sharedMCPContext(user), mcpconfig.UpdateDefinitionInput{WorkspaceID: f.definition.WorkspaceID, ID: f.definition.ID, ExpectedRevision: 1, Configuration: &configuration})
		require.ErrorIs(t, err, mcpconfig.ErrMCPManagementAccess)
	}
	stored, err := f.catalog.Get(sharedMCPContext("owner"), f.definition.WorkspaceID, f.definition.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), stored.Revision)
	require.Equal(t, f.definition.Configuration.URL, stored.Configuration.URL)
	configuration := mcpconfig.MCPServerConfiguration{URL: "https://updated.example.test"}
	updated, err := f.catalog.Update(sharedMCPContext("owner"), mcpconfig.UpdateDefinitionInput{WorkspaceID: stored.WorkspaceID, ID: stored.ID, ExpectedRevision: 1, Configuration: &configuration})
	require.NoError(t, err)
	require.Equal(t, int64(2), updated.Revision)
}

func TestSharedMCPValidationAndRevokedPolicyDoNotDeliverValues(t *testing.T) {
	f := newSharedMCPFixture(t)
	rc := f.resolutionContext()
	rc.ValidateOnly = true
	result, err := f.resolver.Resolve(sharedMCPContext("collaborator"), rc, mcpconfig.Policy{AllowHTTP: true})
	require.NoError(t, err)
	require.Empty(t, result.Servers)
	uses, err := f.store.(secrets.SharedSecretStore).ListSharedSecretUses(t.Context(), f.secretID, "shared-mcp-workspace", 10)
	require.NoError(t, err)
	require.Empty(t, uses)
	policy := secrets.UsePolicyOwner
	_, err = f.service.UpdateWorkspaceSecret(sharedMCPContext("owner"), f.secretID, "shared-mcp-workspace", &secrets.UpdateSecretRequest{UsePolicy: &policy})
	require.NoError(t, err)
	result, err = f.resolver.Resolve(sharedMCPContext("collaborator"), f.resolutionContext(), mcpconfig.Policy{AllowHTTP: true})
	require.ErrorIs(t, err, mcpconfig.ErrMCPSecretResolution)
	require.Nil(t, result)
	require.NotContains(t, err.Error(), "shared-mcp-private-value")
	uses, err = f.store.(secrets.SharedSecretStore).ListSharedSecretUses(t.Context(), f.secretID, "shared-mcp-workspace", 10)
	require.NoError(t, err)
	require.Empty(t, uses)
}

func TestSharedMCPUsageInsertFailureBlocksDelivery(t *testing.T) {
	f := newSharedMCPFixture(t)
	_, err := f.h.db.Exec(`CREATE TRIGGER reject_mcp_usage BEFORE INSERT ON shared_secret_uses BEGIN SELECT RAISE(ABORT, 'test usage write failure'); END`)
	require.NoError(t, err)
	result, err := f.resolver.Resolve(sharedMCPContext("collaborator"), f.resolutionContext(), mcpconfig.Policy{AllowHTTP: true})
	require.ErrorIs(t, err, mcpconfig.ErrMCPSecretResolution)
	require.Nil(t, result)
	require.NotContains(t, err.Error(), "shared-mcp-private-value")
	require.NotContains(t, err.Error(), "test usage write failure")
	uses, err := f.store.(secrets.SharedSecretStore).ListSharedSecretUses(t.Context(), f.secretID, "shared-mcp-workspace", 10)
	require.NoError(t, err)
	require.Empty(t, uses)
	f.h.taskSvc.SetSharedSecretUseChecker(f.newService().AuthorizeSharedSecretTaskUse)
	require.NoError(t, f.h.taskSvc.AuthorizeTaskPromptScope(sharedMCPContext("collaborator"), "shared-mcp-task"))
	_, err = f.h.db.Exec(`DROP TRIGGER reject_mcp_usage`)
	require.NoError(t, err)
	result, err = f.resolver.Resolve(sharedMCPContext("collaborator"), f.resolutionContext(), mcpconfig.Policy{AllowHTTP: true})
	require.NoError(t, err)
	require.Equal(t, "shared-mcp-private-value", result.Servers[0].Headers["Authorization"])
	uses, err = f.store.(secrets.SharedSecretStore).ListSharedSecretUses(t.Context(), f.secretID, "shared-mcp-workspace", 10)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, "collaborator", uses[0].ActorUserID)
}
