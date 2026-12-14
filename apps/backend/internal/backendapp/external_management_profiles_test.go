package backendapp

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	settingscontroller "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/controller"
	settingsdto "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	externalprofiles "github.com/kdlbs/kandev/apps/backend/internal/externalagent/profiles"
	officemodels "github.com/kdlbs/kandev/apps/backend/internal/office/models"
)

type externalProfileSettingsFixture struct {
	agent         settingsdto.AgentDTO
	profile       settingsdto.AgentProfileDTO
	created       settingsdto.AgentProfileDTO
	createRequest settingscontroller.CreateProfileRequest
	createCalls   int
}

func (f *externalProfileSettingsFixture) ListAgents(context.Context) (*settingsdto.ListAgentsResponse, error) {
	return &settingsdto.ListAgentsResponse{Agents: []settingsdto.AgentDTO{f.agent}}, nil
}

func (f *externalProfileSettingsFixture) GetAgent(_ context.Context, id string) (*settingsdto.AgentDTO, error) {
	if id != f.agent.ID {
		return nil, settingscontroller.ErrAgentNotFound
	}
	return &f.agent, nil
}

func (f *externalProfileSettingsFixture) ProfileOwnership(
	_ context.Context,
	profileID string,
) (settingscontroller.ProfileOwnership, error) {
	if profileID != f.profile.ID && profileID != f.created.ID {
		return settingscontroller.ProfileOwnership{}, settingscontroller.ErrAgentProfileNotFound
	}
	return settingscontroller.ProfileOwnership{ID: profileID, AgentID: f.agent.ID}, nil
}

func (f *externalProfileSettingsFixture) CreateProfile(
	_ context.Context,
	request settingscontroller.CreateProfileRequest,
) (*settingsdto.AgentProfileDTO, error) {
	f.createCalls++
	f.createRequest = request
	created := f.created
	created.AgentID = request.AgentID
	created.Name = request.Name
	return &created, nil
}

func (f *externalProfileSettingsFixture) UpdateProfile(
	_ context.Context,
	request settingscontroller.UpdateProfileRequest,
) (*settingsdto.AgentProfileDTO, error) {
	profile := f.profile
	return &profile, nil
}

func (f *externalProfileSettingsFixture) DeleteProfile(
	_ context.Context,
	profileID string,
	_ bool,
) (*settingsdto.AgentProfileDTO, error) {
	profile := f.profile
	profile.ID = profileID
	return &profile, nil
}

type externalProfileOfficeFixture struct {
	workspaceID string
	profile     *officemodels.AgentInstance
	created     *officemodels.AgentInstance
	createCalls int
}

func (f *externalProfileOfficeFixture) ListAgentInstances(
	_ context.Context,
	workspaceID string,
) ([]*officemodels.AgentInstance, error) {
	if workspaceID != f.workspaceID {
		return []*officemodels.AgentInstance{}, nil
	}
	return []*officemodels.AgentInstance{f.profile}, nil
}

func (f *externalProfileOfficeFixture) GetAgentFromConfig(
	_ context.Context,
	profileID string,
) (*officemodels.AgentInstance, error) {
	if f.profile == nil || f.profile.ID != profileID {
		return nil, sql.ErrNoRows
	}
	return f.profile, nil
}

func (f *externalProfileOfficeFixture) ApplyProfileConfiguration(
	_ context.Context,
	profile *officemodels.AgentInstance,
	profileID string,
) error {
	profile.AgentID = profileID
	return nil
}

func (f *externalProfileOfficeFixture) CreateAgentInstanceWithCaller(
	_ context.Context,
	profile, _ *officemodels.AgentInstance,
	_ string,
) error {
	f.createCalls++
	profile.ID = "office-created-profile"
	if profile.AgentID == "" {
		profile.AgentID = "native-office-default"
	}
	profile.Enabled = true
	f.created = profile
	return nil
}

func (f *externalProfileOfficeFixture) DeleteAgentInstance(context.Context, string) error {
	return nil
}

func TestExternalManagementProfilesRoutesDiscoveryAndLegacyTaskOptions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	globalProfile := settingsdto.AgentProfileDTO{
		ID: "global-profile", AgentID: "agent-1", Kind: "concrete", Name: "Global profile",
		Model: "safe-model", Enabled: true, ConfigOptions: map[string]string{"credential": "private-config-value"},
		EnvVars:                []settingsdto.ProfileEnvVarDTO{{Key: "TOKEN", Value: "private-env-value"}},
		ProviderAPIKeySecretID: "private-secret-id",
	}
	settings := &externalProfileSettingsFixture{
		agent:   settingsdto.AgentDTO{ID: "agent-1", Name: "Claude", Profiles: []settingsdto.AgentProfileDTO{globalProfile}},
		profile: globalProfile,
		created: settingsdto.AgentProfileDTO{
			ID: "created-global-profile", Kind: "concrete", Model: "safe-created-model", Enabled: true,
			ConfigOptions: map[string]string{"credential": "private-created-config"},
			EnvVars:       []settingsdto.ProfileEnvVarDTO{{Key: "TOKEN", Value: "private-created-env"}},
		},
	}
	officeProfile := &officemodels.AgentInstance{
		ID: "office-profile", AgentID: "office-agent", WorkspaceID: f.officeWorkspace,
		Name: "Office profile", Model: "office-safe-model", Enabled: true,
		ConfigOptions: map[string]string{"credential": "private-office-config"},
		EnvVars:       []settingsmodels.ProfileEnvVar{{Key: "TOKEN", Value: "private-office-env"}},
	}
	office := &externalProfileOfficeFixture{workspaceID: f.officeWorkspace, profile: officeProfile}
	profileService := externalprofiles.NewService(
		settings, office, externalProfileOrganizationAccess{},
		externalProfileWorkspaceAccess{tasks: f.harness.taskSvc}, nil,
	)
	f.handler.SetExternalManagementProfileService(profileService)
	token, tokenRecord := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope:   store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeAllAccessible},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantAgentProfiles, store.ExternalAgentGrantWorkspaces},
	})

	response := f.do(http.MethodGet, "/api/v1/external/agents", token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), `"profiles"`)
	require.NotContains(t, response.Body.String(), "private-config-value")
	require.NotContains(t, response.Body.String(), "private-env-value")
	require.NotContains(t, response.Body.String(), "private-secret-id")
	require.NotContains(t, response.Body.String(), `"config_options"`)
	require.NotContains(t, response.Body.String(), `"env_vars"`)

	response = f.do(http.MethodPost, "/api/v1/external/agents/agent-1/profiles", token,
		`{"name":"Created global profile"}`)
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	require.Equal(t, "agent-1", settings.createRequest.AgentID)
	require.Equal(t, "Created global profile", settings.createRequest.Name)
	require.Empty(t, settings.createRequest.ConfigOptions)
	var createdGlobal struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &createdGlobal))
	require.Equal(t, "created-global-profile", createdGlobal.Profile.ID)
	require.NotContains(t, response.Body.String(), "private-created-config")
	require.NotContains(t, response.Body.String(), "private-created-env")
	require.NotContains(t, response.Body.String(), `"config_options"`)
	require.NotContains(t, response.Body.String(), `"env_vars"`)

	response = f.do(http.MethodPost, "/api/v1/external/agents/agent-1/profiles", token,
		`{"name":"Denied execution edit","auto_approve":false}`)
	require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	require.Equal(t, 1, settings.createCalls, "denied execution fields must not reach the native adapter")

	var stepID string
	require.NoError(t, f.harness.db.Get(&stepID,
		`SELECT id FROM workflow_steps WHERE workflow_id = ? AND name = ?`, f.workflow, "Todo"))
	stepPath := "/api/v1/external/workspaces/" + f.workspace + "/workflows/" + f.workflow + "/steps/" + stepID
	stepBody := `{"agent_profile_id":"` + createdGlobal.Profile.ID + `"}`
	response = f.do(http.MethodPatch, stepPath, token, stepBody)
	require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	var stepProfileID string
	require.NoError(t, f.harness.db.Get(&stepProfileID,
		`SELECT agent_profile_id FROM workflow_steps WHERE id = ?`, stepID))
	require.Empty(t, stepProfileID)

	executionToken, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeAllAccessible},
		Access:         store.ExternalAgentAccessManage,
		ManagementGrants: []string{
			store.ExternalAgentGrantAgentProfiles,
			store.ExternalAgentGrantWorkspaces,
			store.ExternalAgentGrantConfigureExecution,
		},
	})
	response = f.do(http.MethodPatch, stepPath, executionToken, stepBody)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.NoError(t, f.harness.db.Get(&stepProfileID,
		`SELECT agent_profile_id FROM workflow_steps WHERE id = ?`, stepID))
	require.Equal(t, createdGlobal.Profile.ID, stepProfileID)

	response = f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.officeWorkspace+"/agents", token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), "office-profile")
	require.NotContains(t, response.Body.String(), "private-office-config")
	require.NotContains(t, response.Body.String(), "private-office-env")
	require.NotContains(t, response.Body.String(), `"config_options"`)
	require.NotContains(t, response.Body.String(), `"env_vars"`)

	response = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.officeWorkspace+"/agents", token,
		`{"name":"Created Office profile","role":"worker"}`)
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	require.Equal(t, 1, office.createCalls)
	require.Equal(t, "Created Office profile", office.created.Name)
	require.Equal(t, f.officeWorkspace, office.created.WorkspaceID)
	require.NotEmpty(t, office.created.AgentID, "Office service applies its native default family")

	discovery := externalManagementCapabilitiesResponse(t, f, token)
	require.Contains(t, discovery.Operations.Read, "getCapabilities")
	require.Contains(t, discovery.Operations.Read, "listOfficeAgentProfiles")
	require.Contains(t, discovery.Operations.Write, "createOfficeAgentProfile")
	require.Contains(t, discovery.Operations.OrganizationRead, "listAgents")
	require.Contains(t, discovery.Operations.OrganizationWrite, "createAgentProfile")
	require.NotContains(t, discovery.Operations.Write, "deleteOfficeAgentProfile")

	profileAuditEntries := f.logs.FilterMessage("external_agent.profile_management").All()
	require.Len(t, profileAuditEntries, 2)
	for _, entry := range profileAuditEntries {
		fields := entry.ContextMap()
		require.Equal(t, tokenRecord.ID, fields["token_id"])
		require.Equal(t, "default-user", fields["user_id"])
		require.NotContains(t, entry.Message, "private")
		require.NotContains(t, fields, "profile_body")
	}

	f.handler.SetExternalAgentDependencies(externalProfileAgentCatalog{response: &settingsdto.ListAgentsResponse{
		Agents: []settingsdto.AgentDTO{settings.agent},
	}}, nil)
	readToken, _ := f.tokenFor(t, f.workspace, store.ExternalAgentAccessRead)
	response = f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.workspace+"/task-options", readToken, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var legacy struct {
		Agents []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Profiles []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"profiles"`
		} `json:"agents"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &legacy))
	require.Len(t, legacy.Agents, 1)
	require.Equal(t, "agent-1", legacy.Agents[0].ID)
	require.Len(t, legacy.Agents[0].Profiles, 1)
	require.Equal(t, "global-profile", legacy.Agents[0].Profiles[0].ID)
	require.Equal(t, "Global profile", legacy.Agents[0].Profiles[0].Name)
	require.NotContains(t, response.Body.String(), `"model"`)
	require.NotContains(t, response.Body.String(), "private-config-value")
	require.NotContains(t, response.Body.String(), "private-env-value")
}

type externalProfileAgentCatalog struct {
	response *settingsdto.ListAgentsResponse
}

func (f externalProfileAgentCatalog) ListAgents(context.Context) (*settingsdto.ListAgentsResponse, error) {
	return f.response, nil
}
