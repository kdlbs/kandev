package backendapp

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agent/registry"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	settingscontroller "github.com/kandev/kandev/internal/agent/settings/controller"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	externalprofiles "github.com/kandev/kandev/internal/externalagent/profiles"
	orchestratorexecutor "github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

func TestExternalSharedExecutionWorkflow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	f.harness.db.SetMaxOpenConns(4)
	admin := f.userContext(t)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)

	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	secretStore, closeSecrets, err := secrets.Provide(f.harness.db, f.harness.db, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeSecrets()) })
	secretAPI := secrets.NewService(secrets.NewUserVisibleStore(secretStore), log)
	secretAPI.SetAuthEnabled(func() bool { return true })
	secretAPI.SetSharedSecretAuthority(func(ctx context.Context, workspaceID, userID string) (authz.Decision, error) {
		if userID != "" {
			ctx = authn.WithIdentity(ctx, authn.Identity{UserID: userID})
		}
		return f.harness.taskSvc.WorkspaceDecisionByID(ctx, workspaceID)
	})
	f.harness.taskSvc.SetSecretStore(secrets.NewUserVisibleStore(secretStore))
	f.harness.taskSvc.SetWorkspaceProfileSecretAuthority(secretAPI)
	f.harness.taskSvc.SetOrgSecretAuthority(secretAPI)
	f.harness.taskSvc.SetSharedSecretUseChecker(secretAPI.AuthorizeSharedSecretTaskUse)

	profilesRepo, closeProfiles, err := settingsstore.Provide(f.harness.db, f.harness.db, log)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeProfiles()) })
	reg := registry.NewRegistry(log)
	agent := agents.NewCodexACP()
	require.NoError(t, reg.Register(agent))
	require.NoError(t, profilesRepo.CreateAgent(admin, &settingsmodels.Agent{ID: agent.ID(), Name: agent.ID()}))
	profileSettings := settingscontroller.NewController(profilesRepo, nil, reg, nil, log)
	params := routeParams{
		agentSettingsRepo: profilesRepo, agentSettingsController: profileSettings,
		taskSvc: f.harness.taskSvc, secretsSvc: secretAPI,
	}
	_, catalog, selections := configureMCPServices(params)
	configureExternalMCPManagement(params, f.handler, catalog, selections)
	profileService := externalprofiles.NewService(
		profileSettings, nil, externalProfileOrganizationAccess{},
		externalProfileWorkspaceAccess{tasks: f.harness.taskSvc}, nil,
	)
	profileService.SetReferenceVisibility(externalProfileReferenceVisibility{
		secrets: secretAPI, tasks: f.harness.taskSvc,
	})
	f.handler.SetExternalManagementProfileService(profileService)
	f.harness.taskSvc.SetAgentProfileValidation(profilesRepo, nil)

	workspaceA := f.createWorkspaceWithMember(t, "Shared A", "collaborator-a", admin)
	workspaceB := f.createWorkspaceWithMember(t, "Shared B", "collaborator-b", admin)
	providerKeyA := createWorkspaceSecret(t, secretAPI, admin, workspaceA, "provider-a", "provider-key-a")
	providerKeyB := createWorkspaceSecret(t, secretAPI, admin, workspaceB, "provider-b", "provider-key-b")

	token, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{
			Mode:         store.ExternalAgentWorkspaceModeSelected,
			WorkspaceIDs: []string{workspaceA, workspaceB},
		},
		Access: store.ExternalAgentAccessManage,
		ManagementGrants: []string{
			store.ExternalAgentGrantWorkspaces,
			store.ExternalAgentGrantAgentProfiles,
			store.ExternalAgentGrantConfigureExecution,
		},
	})
	createdProfile := f.do(http.MethodPost, "/api/v1/external/agents/codex-acp/profiles", token, `{
		"name":"Shared Codex",
		"provider_kind":"openai_compatible",
		"provider_base_url":"https://codex-provider.example/v1",
		"provider_api_key_workspace_provided":true
	}`)
	require.Equal(t, http.StatusCreated, createdProfile.Code, createdProfile.Body.String())
	var createdProfileBody struct {
		Profile struct {
			ID        string `json:"id"`
			Execution *struct {
				ProviderAPIKeyWorkspaceSlotID string `json:"provider_api_key_workspace_slot_id"`
			} `json:"execution"`
		} `json:"profile"`
	}
	require.NoError(t, json.Unmarshal(createdProfile.Body.Bytes(), &createdProfileBody))
	profileID := createdProfileBody.Profile.ID
	require.NotEmpty(t, profileID)
	require.NotNil(t, createdProfileBody.Profile.Execution)
	providerSlot := createdProfileBody.Profile.Execution.ProviderAPIKeyWorkspaceSlotID
	require.NotEmpty(t, providerSlot)

	bindProviderSlot(t, f, admin, profileID, workspaceA, providerKeyA, 0, providerSlot)
	bindProviderSlot(t, f, admin, profileID, workspaceB, providerKeyB, 0, providerSlot)

	orgSecret, err := secretAPI.Create(authn.WithIdentity(context.Background(),
		authn.Identity{UserID: "default-user", Role: authn.RoleAdmin}),
		&secrets.CreateSecretRequest{
			Name: "Shared MCP credential", Value: "shared-org-value",
			OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg,
		})
	require.NoError(t, err)
	for _, workspaceID := range []string{workspaceA, workspaceB} {
		_, err := secretAPI.GetOrgReference(admin, orgSecret.ID, workspaceID)
		require.NoError(t, err)
	}
	definitionA := createExternalMCPDefinition(
		t, f, token, workspaceA, "shared-tools-a", orgSecret.ID,
	)
	definitionB := createExternalMCPDefinition(
		t, f, token, workspaceB, "shared-tools-b", orgSecret.ID,
	)
	require.NotEqual(t, definitionA, definitionB)

	selectionPathA := "/api/v1/external/workspaces/" + workspaceA +
		"/agent-profiles/" + profileID + "/mcp-selections"
	selectionPathB := "/api/v1/external/workspaces/" + workspaceB +
		"/agent-profiles/" + profileID + "/mcp-selections"
	selectDefinition(t, f, token, selectionPathA, definitionA)
	selectDefinition(t, f, token, selectionPathB, definitionB)
	// Reconciliation skips writes when the saved selection already matches.
	selectDefinition(t, f, token, selectionPathA, definitionA)
	selectDefinition(t, f, token, selectionPathB, definitionB)

	taskRows, sessionRows := sharedExecutionRowCounts(t, f)
	require.Zero(t, taskRows)
	require.Zero(t, sessionRows)

	launch := newSharedLaunch(t, f, reg, profilesRepo, secretAPI, mcpconfig.NewResolver(profilesRepo, profilesRepo), profileID)
	check := func(member, workspace, key, server string) {
		t.Helper()
		req, err := launch(member, workspace)
		require.ErrorIs(t, err, errKubernetesLaunchCaptured)
		require.NotNil(t, req)
		require.Equal(t, key, req.Env["OPENAI_API_KEY"])
		require.NotNil(t, req.ProviderGatewayAuth)
		gateway, ok := req.ProviderGatewayAuth.Meta["gateway"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "https://codex-provider.example/v1", gateway["baseUrl"])
		require.Equal(t, map[string]any{"Authorization": "Bearer " + key}, gateway["headers"])
		require.Len(t, req.McpServers, 1)
		require.Equal(t, server, req.McpServers[0].Name)
		require.Equal(t, "shared-org-value", req.McpServers[0].Headers["Authorization"])
	}
	check("collaborator-a", workspaceA, "provider-key-a", "shared-tools-a")
	check("collaborator-b", workspaceB, "provider-key-b", "shared-tools-b")
	bindProviderSlot(t, f, admin, profileID, workspaceA, "", 1, providerSlot)
	revoked, err := launch("collaborator-a", workspaceA)
	require.ErrorIs(t, err, lifecycle.ErrProviderMisconfigured)
	require.Nil(t, revoked)
	check("collaborator-b", workspaceB, "provider-key-b", "shared-tools-b")

	// A subsequent comparison issues no writes: revisions and selections stay fixed.
	definitionBefore := getExternalMCPDefinition(t, f, token, workspaceA, definitionA)
	selectDefinition(t, f, token, selectionPathA, definitionA)
	definitionAfter := getExternalMCPDefinition(t, f, token, workspaceA, definitionA)
	require.Equal(t, definitionBefore.Revision, definitionAfter.Revision)
}

func (f *externalAgentFixture) createWorkspaceWithMember(
	t *testing.T, name, member string, ctx context.Context,
) string {
	t.Helper()
	workspace, err := f.harness.taskSvc.CreateWorkspace(ctx, &taskservice.CreateWorkspaceRequest{Name: name})
	require.NoError(t, err)
	require.NoError(t, f.harness.taskRepo.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{
		WorkspaceID: workspace.ID, UserID: member, Role: "collaborator", AddedBy: "default-user",
	}))
	return workspace.ID
}

func createWorkspaceSecret(
	t *testing.T, service *secrets.Service, ctx context.Context, workspaceID, name, value string,
) string {
	t.Helper()
	secret, err := service.Create(ctx, &secrets.CreateSecretRequest{
		Name: name, Value: value, Scope: secrets.ScopeWorkspace, WorkspaceID: workspaceID,
		OwnerKind: secrets.OwnerKindWorkspace, UsePolicy: secrets.UsePolicyCollaborators,
	})
	require.NoError(t, err)
	return secret.ID
}

func bindProviderSlot(
	t *testing.T,
	f *externalAgentFixture,
	ctx context.Context,
	profileID, workspaceID, secretID string,
	revision int64,
	slotID string,
) {
	t.Helper()
	_, err := f.harness.taskSvc.PatchWorkspaceProfileSecretBindings(ctx, workspaceID,
		[]models.ProfileSecretBindingPatch{{
			SlotID: slotID, ProfileKind: models.ProfileSecretKindAgent,
			ProfileID: profileID, SecretID: secretID, ExpectedRevision: revision,
		}})
	require.NoError(t, err)
}

func createExternalMCPDefinition(
	t *testing.T, f *externalAgentFixture, token, workspaceID, runtimeName, secretID string,
) string {
	t.Helper()
	response := f.do(http.MethodPost,
		"/api/v1/external/workspaces/"+workspaceID+"/mcp-servers", token, `{
		"runtime_name":"`+runtimeName+`","display_name":"Shared tools",
		"execution_mode":"remote","transport":"streamable_http",
		"connection":{"url":"https://mcp.example.test/rpc"},
		"secret_bindings":[{"input_name":"Authorization","secret_id":"`+secretID+`"}]
	}`)
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	var server struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &server))
	require.NotEmpty(t, server.ID)
	return server.ID
}

func selectDefinition(
	t *testing.T, f *externalAgentFixture, token, path, definitionID string,
) {
	t.Helper()
	response := f.do(http.MethodGet, path, token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var current struct {
		DefinitionIDs []string `json:"definition_ids"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &current))
	require.NotNil(t, current.DefinitionIDs)
	if len(current.DefinitionIDs) == 1 && current.DefinitionIDs[0] == definitionID {
		return
	}
	expected, err := json.Marshal(current.DefinitionIDs)
	require.NoError(t, err)

	body := `{"expected_definition_ids":` + string(expected) +
		`,"definition_ids":["` + definitionID + `"]}`
	response = f.do(http.MethodPut, path, token, body)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
}

func sharedExecutionRowCounts(t *testing.T, f *externalAgentFixture) (int, int) {
	t.Helper()
	var tasks, sessions int
	require.NoError(t, f.harness.db.Get(&tasks,
		`SELECT COUNT(*) FROM tasks WHERE workspace_id IN (SELECT id FROM workspaces WHERE name LIKE 'Shared %')`))
	require.NoError(t, f.harness.db.Get(&sessions,
		`SELECT COUNT(*) FROM task_sessions WHERE task_id IN (SELECT id FROM tasks WHERE workspace_id IN (SELECT id FROM workspaces WHERE name LIKE 'Shared %'))`))
	return tasks, sessions
}

// The production launcher resolves credentials before the capturing backend
// stops the request at the Kubernetes instance creation boundary.
func newSharedLaunch(
	t *testing.T, f *externalAgentFixture, reg *registry.Registry,
	profiles settingsstore.Repository, secretAPI *secrets.Service,
	resolver *mcpconfig.Resolver, profileID string,
) func(string, string) (*lifecycle.ExecutorCreateRequest, error) {
	t.Helper()
	repo := f.harness.taskRepo
	log := newTestLogger()
	ctx := f.userContext(t)
	executorProfile, err := (kubernetesLaunchProfileReader{}).GetExecutorProfile(ctx, "profile-k8s")
	require.NoError(t, err)
	executorProfile.Name = "Shared workload"
	executorProfile.McpPolicy = `{"allow_streamable_http":true}`
	require.NoError(t, repo.CreateExecutor(ctx, &models.Executor{
		ID: executorProfile.ExecutorID, Name: "Shared",
		Type: models.ExecutorTypeKubernetes, Status: models.ExecutorStatusActive,
		Config: map[string]string{
			lifecycle.MetadataKeyKubernetesAuthMode:        "in_cluster",
			lifecycle.MetadataKeyKubernetesConfigNamespace: "kandev-agents",
		},
	}))
	require.NoError(t, repo.CreateExecutorProfile(ctx, executorProfile))
	backend := &capturingKubernetesBackend{}
	executors := lifecycle.NewExecutorRegistry(log)
	executors.Register(backend)
	events := bus.NewMemoryEventBus(log)
	t.Cleanup(events.Close)
	manager := lifecycle.NewManager(
		reg, events, executors, nil, lifecycle.NewStoreProfileResolver(profiles, reg),
		nil, lifecycle.ExecutorFallbackWarn, t.TempDir(), log,
	)
	t.Cleanup(func() { require.NoError(t, manager.Stop()) })
	manager.SetSecretRuntimeResolver(secretAPI)
	manager.SetWorkspaceProfileSlotResolver(f.harness.taskSvc.ResolveWorkspaceProfileSecret)
	manager.SetAgentProfileReader(profiles)
	manager.SetExecutorProfileReader(repo)

	resolver.SetSecretResolver(manager.ResolveMCPSecret)
	manager.SetMCPResolver(resolver)
	adapter := newLifecycleAdapter(manager, reg, log)
	orchestrator := orchestratorexecutor.NewExecutor(adapter, repo, log, orchestratorexecutor.ExecutorConfig{})
	orchestrator.SetCapabilities(adapter)
	return func(member, workspace string) (*lifecycle.ExecutorCreateRequest, error) {
		t.Helper()
		memberCtx := authn.WithIdentity(t.Context(), authn.Identity{UserID: member, Role: authn.RoleMember})
		task := &models.Task{ID: uuid.NewString(), WorkspaceID: workspace, Title: "Shared execution", State: "created"}
		require.NoError(t, repo.CreateTask(memberCtx, task))
		session := &models.TaskSession{
			ID: uuid.NewString(), TaskID: task.ID, State: models.TaskSessionStateCreated,
			AgentProfileID: profileID, ExecutionProfileID: profileID,
			ExecutorID: executorProfile.ExecutorID, ExecutorProfileID: executorProfile.ID,
		}
		require.NoError(t, repo.CreateTaskSession(memberCtx, session))
		backend.req = nil
		_, err := orchestrator.LaunchPreparedSession(memberCtx, task.ToAPI(), session.ID, orchestratorexecutor.LaunchOptions{AgentProfileID: profileID, StartAgent: true})
		return backend.req, err
	}
}

type externalMCPDefinitionSnapshot struct {
	Revision int64 `json:"revision"`
}

func getExternalMCPDefinition(
	t *testing.T, f *externalAgentFixture, token, workspaceID, definitionID string,
) externalMCPDefinitionSnapshot {
	t.Helper()
	response := f.do(http.MethodGet,
		"/api/v1/external/workspaces/"+workspaceID+"/mcp-servers/"+definitionID, token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var snapshot externalMCPDefinitionSnapshot
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &snapshot))
	return snapshot
}
