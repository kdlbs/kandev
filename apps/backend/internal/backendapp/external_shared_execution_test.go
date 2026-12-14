package backendapp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agent/profileenv"
	settingscontroller "github.com/kandev/kandev/internal/agent/settings/controller"
	settingsdto "github.com/kandev/kandev/internal/agent/settings/dto"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	externalmcp "github.com/kandev/kandev/internal/externalagent/mcp"
	externalprofiles "github.com/kandev/kandev/internal/externalagent/profiles"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

const sharedExecutionProfileID = "shared-codex-profile"

func newSharedExecutionFixture(t *testing.T) (*externalAgentFixture, *mcpconfig.CatalogService, *externalMCPRepository, *externalmcp.Service) {
	t.Helper()
	f := newExternalAgentFixture(t)
	repo := newExternalMCPRepository()
	catalog := mcpconfig.NewCatalogService(repo)
	selections := mcpconfig.NewSelectionService(repo, repo)
	profiles := externalMCPProfileAccess{owners: map[string]controllerProfileOwnership{
		sharedExecutionProfileID: {ID: sharedExecutionProfileID, AgentID: "codex"},
	}}
	service := externalMCPManagementService(catalog, selections, f, profiles)
	service.SetReferenceVisibility(allowExternalMCPReferences{})
	f.handler.SetExternalMCPManagementService(service)
	return f, catalog, repo, service
}

func TestExternalSharedExecutionWorkflow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f, catalog, catalogRepo, mcpService := newSharedExecutionFixture(t)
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
	mcpService.SetReferenceVisibility(externalMCPReferenceVisibility{secrets: secretAPI})

	profilesRepo, closeProfiles, err := settingsstore.Provide(f.harness.db, f.harness.db, log)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeProfiles()) })
	require.NoError(t, profilesRepo.CreateAgent(admin, &settingsmodels.Agent{ID: "codex", Name: "codex"}))
	profileSettings := &persistentExternalProfiles{
		repo: profilesRepo, agentID: "codex", profileID: sharedExecutionProfileID,
	}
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
	createdProfile := f.do(http.MethodPost, "/api/v1/external/agents/codex/profiles", token, `{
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
	require.Equal(t, sharedExecutionProfileID, createdProfileBody.Profile.ID)
	require.NotNil(t, createdProfileBody.Profile.Execution)
	providerSlot := createdProfileBody.Profile.Execution.ProviderAPIKeyWorkspaceSlotID
	require.NotEmpty(t, providerSlot)

	bindProviderSlot(t, f, admin, workspaceA, providerKeyA, 0, providerSlot)
	bindProviderSlot(t, f, admin, workspaceB, providerKeyB, 0, providerSlot)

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
	catalog.SetSecretBindingValidator(func(ctx context.Context, workspaceID, secretID string) error {
		if secrets.IsOrgSecretID(secretID) {
			_, err := secretAPI.GetOrgReference(ctx, secretID, workspaceID)
			return err
		}
		_, err := secretAPI.GetForWorkspace(ctx, secretID, workspaceID)
		return err
	})

	definitionA := createExternalMCPDefinition(
		t, f, token, workspaceA, "shared-tools-a", orgSecret.ID,
	)
	definitionB := createExternalMCPDefinition(
		t, f, token, workspaceB, "shared-tools-b", orgSecret.ID,
	)
	require.NotEqual(t, definitionA, definitionB)

	selectionPathA := "/api/v1/external/workspaces/" + workspaceA +
		"/agent-profiles/" + sharedExecutionProfileID + "/mcp-selections"
	selectionPathB := "/api/v1/external/workspaces/" + workspaceB +
		"/agent-profiles/" + sharedExecutionProfileID + "/mcp-selections"
	selectDefinition(t, f, token, selectionPathA, definitionA)
	selectDefinition(t, f, token, selectionPathB, definitionB)
	// Reapplying the same snapshot is a successful no-op.
	selectDefinition(t, f, token, selectionPathA, definitionA)
	selectDefinition(t, f, token, selectionPathB, definitionB)

	taskRows, sessionRows := sharedExecutionRowCounts(t, f)
	require.Zero(t, taskRows)
	require.Zero(t, sessionRows)

	resolver := mcpconfig.NewResolver(catalogRepo, catalogRepo)
	resolver.SetSecretResolver(func(ctx context.Context, request mcpconfig.MCPSecretRequest) (string, error) {
		actor := ""
		if identity, ok := authn.IdentityFromContext(ctx); ok {
			actor = identity.UserID
		}
		return secretAPI.ResolveWorkspaceValue(ctx, secrets.WorkspaceSecretUse{
			TaskID: request.TaskID, SessionID: request.SessionID,
			AutomationRunID: request.AutomationRunID,
			EnvKey:          "mcp." + request.DefinitionID + "." + request.InputName,
			ActorUserID:     actor, ValidateOnly: request.ValidateOnly,
		}, request.SecretID, request.WorkspaceID)
	})
	executor := &sharedKubernetesExecutor{
		tasks: f.harness.taskSvc, secrets: secretAPI, resolver: resolver,
		providerSlot: providerSlot, profileID: sharedExecutionProfileID,
	}
	memberA := authn.WithIdentity(context.Background(), authn.Identity{UserID: "collaborator-a", Role: authn.RoleMember})
	memberB := authn.WithIdentity(context.Background(), authn.Identity{UserID: "collaborator-b", Role: authn.RoleMember})
	launchA, err := executor.Launch(memberA, sharedKubernetesLaunch{
		WorkspaceID: workspaceA, TaskID: "repo-free-task-a", SessionID: "repo-free-session-a",
		ActorUserID: "collaborator-a",
	})
	require.NoError(t, err)
	launchB, err := executor.Launch(memberB, sharedKubernetesLaunch{
		WorkspaceID: workspaceB, TaskID: "repo-free-task-b", SessionID: "repo-free-session-b",
		ActorUserID: "collaborator-b",
	})
	require.NoError(t, err)
	require.Equal(t, "provider-key-a", launchA.ProviderKey)
	require.Equal(t, "provider-key-b", launchB.ProviderKey)
	require.Len(t, launchA.MCPServers, 1)
	require.Len(t, launchB.MCPServers, 1)
	require.Equal(t, "shared-tools-a", launchA.MCPServers[0].Name)
	require.Equal(t, "shared-tools-b", launchB.MCPServers[0].Name)
	require.Equal(t, "shared-org-value", launchA.MCPServers[0].Headers["Authorization"])
	require.Equal(t, "shared-org-value", launchB.MCPServers[0].Headers["Authorization"])

	// A revoked workspace binding fails closed and never falls back to the other workspace.
	bindProviderSlot(t, f, admin, workspaceA, "", 1, providerSlot)
	revokedLaunch, err := executor.Launch(memberA, sharedKubernetesLaunch{
		WorkspaceID: workspaceA, TaskID: "repo-free-task-a2", SessionID: "repo-free-session-a2",
		ActorUserID: "collaborator-a",
	})
	require.Error(t, err)
	require.Empty(t, revokedLaunch.ProviderKey)
	require.Empty(t, revokedLaunch.MCPServers)
	stillB, err := executor.Launch(memberB, sharedKubernetesLaunch{
		WorkspaceID: workspaceB, TaskID: "repo-free-task-b2", SessionID: "repo-free-session-b2",
		ActorUserID: "collaborator-b",
	})
	require.NoError(t, err)
	require.Equal(t, "provider-key-b", stillB.ProviderKey)

	// A subsequent comparison issues no writes: revisions and selections stay fixed.
	definitionBefore := getExternalMCPDefinition(t, f, token, workspaceA, definitionA)
	selectDefinition(t, f, token, selectionPathA, definitionA)
	definitionAfter := getExternalMCPDefinition(t, f, token, workspaceA, definitionA)
	require.Equal(t, definitionBefore.Revision, definitionAfter.Revision)
}

type controllerProfileOwnership = settingscontroller.ProfileOwnership

func externalMCPManagementService(
	catalog *mcpconfig.CatalogService,
	selections *mcpconfig.SelectionService,
	f *externalAgentFixture,
	profiles externalMCPProfileAccess,
) *externalmcp.Service {
	return externalmcp.NewService(
		catalog, selections, externalProfileWorkspaceAccess{tasks: f.harness.taskSvc}, profiles,
	)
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
	workspaceID, secretID string,
	revision int64,
	slotID string,
) {
	t.Helper()
	_, err := f.harness.taskSvc.PatchWorkspaceProfileSecretBindings(ctx, workspaceID,
		[]models.ProfileSecretBindingPatch{{
			SlotID: slotID, ProfileKind: models.ProfileSecretKindAgent,
			ProfileID: sharedExecutionProfileID, SecretID: secretID, ExpectedRevision: revision,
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
	expected, err := json.Marshal(current.DefinitionIDs)
	require.NoError(t, err)
	if expected == nil {
		expected = []byte("[]")
	}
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

// sharedKubernetesExecutor is a test double for the shared Kubernetes
// executor. It assembles the same per-workspace provider key and MCP delivery
// that a repository-free member launch would receive, without a real cluster.
type sharedKubernetesExecutor struct {
	tasks        *taskservice.Service
	secrets      *secrets.Service
	resolver     *mcpconfig.Resolver
	providerSlot string
	profileID    string
}

type sharedKubernetesLaunch struct {
	WorkspaceID string
	TaskID      string
	SessionID   string
	ActorUserID string
}

type sharedKubernetesRequest struct {
	ProviderKey string
	MCPServers  []mcpconfig.ResolvedServer
}

func (e *sharedKubernetesExecutor) Launch(
	ctx context.Context, launch sharedKubernetesLaunch,
) (sharedKubernetesRequest, error) {
	var request sharedKubernetesRequest
	secretID, err := e.tasks.ResolveWorkspaceProfileSecret(
		ctx, launch.WorkspaceID, e.providerSlot,
	)
	if err != nil {
		return request, err
	}
	request.ProviderKey, err = e.secrets.ResolveWorkspaceValue(ctx, secrets.WorkspaceSecretUse{
		TaskID: launch.TaskID, SessionID: launch.SessionID, EnvKey: "provider API key",
		ActorUserID: launch.ActorUserID,
	}, secretID, launch.WorkspaceID)
	if err != nil {
		return request, err
	}
	resolution, err := e.resolver.Resolve(ctx, mcpconfig.ResolutionContext{
		WorkspaceID: launch.WorkspaceID, ProfileID: e.profileID,
		TaskID: launch.TaskID, SessionID: launch.SessionID,
	}, mcpconfig.Policy{AllowHTTP: true, AllowStreamableHTTP: true})
	if err != nil {
		return request, err
	}
	request.MCPServers = resolution.Servers
	return request, nil
}

type externalProfileRepo interface {
	GetAgent(context.Context, string) (*settingsmodels.Agent, error)
	ListAgentProfiles(context.Context, string) ([]*settingsmodels.AgentProfile, error)
	GetAgentProfile(context.Context, string) (*settingsmodels.AgentProfile, error)
	CreateAgentProfile(context.Context, *settingsmodels.AgentProfile) error
	UpdateAgentProfile(context.Context, *settingsmodels.AgentProfile) error
	DeleteAgentProfile(context.Context, string) error
}

type persistentExternalProfiles struct {
	repo      externalProfileRepo
	agentID   string
	profileID string
}

func (p *persistentExternalProfiles) ListAgents(ctx context.Context) (*settingsdto.ListAgentsResponse, error) {
	agent, err := p.GetAgent(ctx, p.agentID)
	if err != nil {
		return nil, err
	}
	return &settingsdto.ListAgentsResponse{Agents: []settingsdto.AgentDTO{*agent}}, nil
}

func (p *persistentExternalProfiles) GetAgent(
	ctx context.Context, agentID string,
) (*settingsdto.AgentDTO, error) {
	agent, err := p.repo.GetAgent(ctx, agentID)
	if err != nil || agent == nil {
		return nil, settingscontroller.ErrAgentNotFound
	}
	profiles, err := p.repo.ListAgentProfiles(ctx, agentID)
	if err != nil {
		return nil, err
	}
	result := &settingsdto.AgentDTO{ID: agent.ID, Name: agent.Name}
	for _, profile := range profiles {
		result.Profiles = append(result.Profiles, persistentProfileDTO(profile))
	}
	return result, nil
}

func (p *persistentExternalProfiles) ProfileOwnership(
	ctx context.Context, profileID string,
) (settingscontroller.ProfileOwnership, error) {
	profile, err := p.repo.GetAgentProfile(ctx, profileID)
	if errors.Is(err, sql.ErrNoRows) || profile == nil {
		return settingscontroller.ProfileOwnership{}, settingscontroller.ErrAgentProfileNotFound
	}
	if err != nil {
		return settingscontroller.ProfileOwnership{}, err
	}
	return settingscontroller.ProfileOwnership{
		ID: profile.ID, AgentID: profile.AgentID, WorkspaceID: profile.WorkspaceID,
	}, nil
}

func (p *persistentExternalProfiles) CreateProfile(
	ctx context.Context, request settingscontroller.CreateProfileRequest,
) (*settingsdto.AgentProfileDTO, error) {
	envVars, err := profileenv.PrepareSlots(profileEnvFromDTO(request.EnvVars), nil)
	if err != nil {
		return nil, err
	}
	providerSlot := ""
	if request.ProviderAPIKeyWorkspaceProvided != nil && *request.ProviderAPIKeyWorkspaceProvided {
		providerSlot = uuid.NewString()
	}
	profile := &settingsmodels.AgentProfile{
		ID: p.profileID, AgentID: p.agentID, Name: request.Name, Model: request.Model,
		FallbackModel: request.FallbackModel, ExecutionGrade: request.ExecutionGrade,
		Mode: request.Mode, ConfigOptions: request.ConfigOptions, Enabled: true,
		AllowIndexing: request.AllowIndexing, AutoApprove: request.AutoApprove,
		CLIPassthrough: request.CLIPassthrough, EnvVars: envVars,
		CommandPrefix: request.CommandPrefix, ProviderKind: request.ProviderKind,
		ProviderBaseURL:               request.ProviderBaseURL,
		ProviderAPIKeySecretID:        request.ProviderAPIKeySecretID,
		ProviderAPIKeyWorkspaceSlotID: providerSlot,
		CursorMCPAuthEnabled:          request.CursorMCPAuthEnabled != nil && *request.CursorMCPAuthEnabled,
		CursorPluginsMCPEnabled:       request.CursorPluginsMCPEnabled != nil && *request.CursorPluginsMCPEnabled,
	}
	if err := p.repo.CreateAgentProfile(ctx, profile); err != nil {
		return nil, err
	}
	result := persistentProfileDTO(profile)
	return &result, nil
}

func (p *persistentExternalProfiles) UpdateProfile(
	ctx context.Context, request settingscontroller.UpdateProfileRequest,
) (*settingsdto.AgentProfileDTO, error) {
	profile, err := p.repo.GetAgentProfile(ctx, request.ID)
	if err != nil {
		return nil, settingscontroller.ErrAgentProfileNotFound
	}
	if request.Name != nil {
		profile.Name = *request.Name
	}
	if request.EnvVars != nil {
		prepared, prepareErr := profileenv.PrepareSlots(
			profileEnvFromDTO(*request.EnvVars), profile.EnvVars, request.RemovedWorkspaceSecretSlotIDs...,
		)
		if prepareErr != nil {
			return nil, prepareErr
		}
		profile.EnvVars = prepared
	}
	if request.ProviderAPIKeyWorkspaceProvided != nil {
		if *request.ProviderAPIKeyWorkspaceProvided {
			profile.ProviderAPIKeyWorkspaceSlotID = uuid.NewString()
			profile.ProviderAPIKeySecretID = ""
		} else {
			profile.ProviderAPIKeyWorkspaceSlotID = ""
		}
	}
	if request.ProviderBaseURL != nil {
		profile.ProviderBaseURL = *request.ProviderBaseURL
	}
	if err := p.repo.UpdateAgentProfile(ctx, profile); err != nil {
		return nil, err
	}
	result := persistentProfileDTO(profile)
	return &result, nil
}

func (p *persistentExternalProfiles) DeleteProfile(
	ctx context.Context, profileID string, _ bool,
) (*settingsdto.AgentProfileDTO, error) {
	profile, err := p.repo.GetAgentProfile(ctx, profileID)
	if err != nil {
		return nil, settingscontroller.ErrAgentProfileNotFound
	}
	if err := p.repo.DeleteAgentProfile(ctx, profileID); err != nil {
		return nil, err
	}
	result := persistentProfileDTO(profile)
	return &result, nil
}

func persistentProfileDTO(profile *settingsmodels.AgentProfile) settingsdto.AgentProfileDTO {
	result := settingsdto.AgentProfileDTO{
		ID: profile.ID, AgentID: profile.AgentID, Name: profile.Name, Model: profile.Model,
		FallbackModel: profile.FallbackModel, ExecutionGrade: profile.ExecutionGrade,
		Mode: profile.Mode, ConfigOptions: profile.ConfigOptions, Enabled: profile.Enabled,
		AllowIndexing: profile.AllowIndexing, AutoApprove: profile.AutoApprove,
		CLIPassthrough: profile.CLIPassthrough, CommandPrefix: profile.CommandPrefix,
		ProviderKind: profile.ProviderKind, ProviderBaseURL: profile.ProviderBaseURL,
		ProviderAPIKeySecretID:        profile.ProviderAPIKeySecretID,
		ProviderAPIKeyWorkspaceSlotID: profile.ProviderAPIKeyWorkspaceSlotID,
		EnvVars:                       profileEnvToDTO(profile.EnvVars),
		CursorMCPAuthEnabled:          profile.CursorMCPAuthEnabled,
		CursorPluginsMCPEnabled:       profile.CursorPluginsMCPEnabled,
	}
	return result
}

func profileEnvFromDTO(entries []settingsdto.ProfileEnvVarDTO) []settingsmodels.ProfileEnvVar {
	result := make([]settingsmodels.ProfileEnvVar, 0, len(entries))
	for _, entry := range entries {
		result = append(result, settingsmodels.ProfileEnvVar{
			Key: entry.Key, Value: entry.Value, SecretID: entry.SecretID,
			WorkspaceProvided: entry.WorkspaceProvided, WorkspaceSecretSlotID: entry.WorkspaceSecretSlotID,
		})
	}
	return result
}

func profileEnvToDTO(entries []settingsmodels.ProfileEnvVar) []settingsdto.ProfileEnvVarDTO {
	result := make([]settingsdto.ProfileEnvVarDTO, 0, len(entries))
	for _, entry := range entries {
		result = append(result, settingsdto.ProfileEnvVarDTO{
			Key: entry.Key, Value: entry.Value, SecretID: entry.SecretID,
			WorkspaceSecretSlotID: entry.WorkspaceSecretSlotID,
		})
	}
	return result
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
