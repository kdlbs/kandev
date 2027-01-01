package backendapp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	settingscontroller "github.com/kandev/kandev/internal/agent/settings/controller"
	settingsdto "github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/auth/store"
	externalprofiles "github.com/kandev/kandev/internal/externalagent/profiles"
)

type allowExternalProfileReferences struct{}

func (allowExternalProfileReferences) SecretReferenceVisible(context.Context, string) bool {
	return true
}

type externalExecutionSettings struct {
	agent         settingsdto.AgentDTO
	profile       settingsdto.AgentProfileDTO
	createResult  settingsdto.AgentProfileDTO
	updateResult  settingsdto.AgentProfileDTO
	createRequest settingscontroller.CreateProfileRequest
	updateRequest settingscontroller.UpdateProfileRequest
	createCalls   int
	updateCalls   int
}

func (f *externalExecutionSettings) ListAgents(context.Context) (*settingsdto.ListAgentsResponse, error) {
	return &settingsdto.ListAgentsResponse{Agents: []settingsdto.AgentDTO{f.agent}}, nil
}

func (f *externalExecutionSettings) GetAgent(context.Context, string) (*settingsdto.AgentDTO, error) {
	return &f.agent, nil
}

func (f *externalExecutionSettings) ProfileOwnership(
	_ context.Context, profileID string,
) (settingscontroller.ProfileOwnership, error) {
	return settingscontroller.ProfileOwnership{ID: profileID, AgentID: f.agent.ID}, nil
}

func (f *externalExecutionSettings) CreateProfile(
	_ context.Context, request settingscontroller.CreateProfileRequest,
) (*settingsdto.AgentProfileDTO, error) {
	f.createCalls++
	f.createRequest = request
	return &f.createResult, nil
}

func (f *externalExecutionSettings) UpdateProfile(
	_ context.Context, request settingscontroller.UpdateProfileRequest,
) (*settingsdto.AgentProfileDTO, error) {
	f.updateCalls++
	f.updateRequest = request
	return &f.updateResult, nil
}

func (f *externalExecutionSettings) DeleteProfile(
	context.Context, string, bool,
) (*settingsdto.AgentProfileDTO, error) {
	return &f.profile, nil
}

func TestExternalProfileExecutionRoundTrip(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	settings := &externalExecutionSettings{
		agent: settingsdto.AgentDTO{ID: "agent-1", Name: "Codex"},
		profile: settingsdto.AgentProfileDTO{
			ID: "global-profile", AgentID: "agent-1", Kind: "concrete", Name: "Shared Codex",
			Enabled: true, ExecutionGrade: "standard", Mode: "default",
			EnvVars: []settingsdto.ProfileEnvVarDTO{
				{Key: "LITERAL", Value: "literal-value"},
				{Key: "EMPTY", Value: ""},
				{Key: "BOUND", Value: "stale-private-value", SecretID: "secret-a"},
				{Key: "WORKSPACE_INPUT", WorkspaceSecretSlotID: "slot-a"},
			},
			ProviderKind: "openai_compatible", ProviderBaseURL: "https://provider.invalid/v1",
			ProviderAPIKeyWorkspaceSlotID: "provider-slot",
			ProviderAPIKeySecretID:        "stale-provider-secret",
			CommandPrefix:                 "sandbox --",
			CLIFlags:                      []settingsdto.CLIFlagDTO{{Flag: "--safe", Enabled: true}},
			MCPSelectionMode:              "selected",
			MCPSelectedServers:            []string{"server-a"},
		},
		createResult: settingsdto.AgentProfileDTO{
			ID: "created-profile", AgentID: "agent-1", Kind: "concrete", Name: "Created",
			Enabled: true, EnvVars: []settingsdto.ProfileEnvVarDTO{{Key: "LITERAL", Value: "created-value"}},
		},
		updateResult: settingsdto.AgentProfileDTO{
			ID: "global-profile", AgentID: "agent-1", Kind: "concrete", Name: "Shared Codex",
			Enabled: true, EnvVars: []settingsdto.ProfileEnvVarDTO{{Key: "LITERAL", Value: "updated-value"}},
		},
	}
	settings.agent.Profiles = []settingsdto.AgentProfileDTO{settings.profile}
	service := externalprofiles.NewService(
		settings, nil, externalProfileOrganizationAccess{},
		externalProfileWorkspaceAccess{tasks: f.harness.taskSvc}, nil,
	)
	service.SetReferenceVisibility(allowExternalProfileReferences{})
	f.handler.SetExternalManagementProfileService(service)
	token, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeAllAccessible},
		Access:         store.ExternalAgentAccessManage,
		ManagementGrants: []string{
			store.ExternalAgentGrantAgentProfiles,
			store.ExternalAgentGrantConfigureExecution,
		},
	})

	read := f.do(http.MethodGet, "/api/v1/external/agents/agent-1/profiles?include_execution=true", token, "")
	require.Equal(t, http.StatusOK, read.Code, read.Body.String())
	body := read.Body.String()
	require.Contains(t, body, `"execution":{`)
	require.Contains(t, body, `"value":"literal-value"`)
	require.Contains(t, body, `"key":"EMPTY","value":""`)
	require.Contains(t, body, `"secret_id":"secret-a"`)
	require.Contains(t, body, `"workspace_secret_slot_id":"slot-a"`)
	require.Contains(t, body, `"provider_api_key_workspace_slot_id":"provider-slot"`)
	require.NotContains(t, body, "stale-private-value")
	require.NotContains(t, body, "stale-provider-secret")
	require.NotContains(t, body, `"config_options"`)

	basic := f.do(http.MethodGet, "/api/v1/external/agents/agent-1/profiles", token, "")
	require.Equal(t, http.StatusOK, basic.Code, basic.Body.String())
	require.NotContains(t, basic.Body.String(), `"execution"`)
	require.NotContains(t, basic.Body.String(), "literal-value")

	withoutExecution, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope:   store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeAllAccessible},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantAgentProfiles},
	})
	deniedRead := f.do(http.MethodGet,
		"/api/v1/external/agents/agent-1/profiles?include_execution=true", withoutExecution, "")
	require.Equal(t, http.StatusForbidden, deniedRead.Code, deniedRead.Body.String())
	deniedCreate := f.do(http.MethodPost, "/api/v1/external/agents/agent-1/profiles", withoutExecution,
		`{"name":"Denied","auto_approve":false}`)
	require.Equal(t, http.StatusForbidden, deniedCreate.Code, deniedCreate.Body.String())
	require.Zero(t, settings.createCalls)

	created := f.do(http.MethodPost, "/api/v1/external/agents/agent-1/profiles", token, `{
		"name":"Created","env_vars":[
			{"key":"LITERAL","value":"literal-value"},
			{"key":"BOUND","secret_id":"secret-a"},
			{"key":"WORKSPACE_INPUT","workspace_provided":true}
		],
		"provider_kind":"openai_compatible","provider_base_url":"https://provider.invalid/v1",
		"provider_api_key_workspace_provided":true
	}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	require.Equal(t, 1, settings.createCalls)
	require.Len(t, settings.createRequest.EnvVars, 3)
	require.Equal(t, "secret-a", settings.createRequest.EnvVars[1].SecretID)
	require.Empty(t, settings.createRequest.EnvVars[1].Value)
	require.NotNil(t, settings.createRequest.EnvVars[2].WorkspaceProvided)
	require.True(t, *settings.createRequest.EnvVars[2].WorkspaceProvided)
	require.NotNil(t, settings.createRequest.ProviderAPIKeyWorkspaceProvided)
	require.True(t, *settings.createRequest.ProviderAPIKeyWorkspaceProvided)
	require.Contains(t, created.Body.String(), `"execution":{`)

	updated := f.do(http.MethodPatch,
		"/api/v1/external/agents/agent-1/profiles/global-profile", token, `{
		"env_vars":[{"key":"LITERAL","value":"updated-value"}],
		"removed_workspace_secret_slot_ids":["slot-a"],
		"provider_api_key_workspace_provided":false
	}`)
	require.Equal(t, http.StatusOK, updated.Code, updated.Body.String())
	require.Equal(t, 1, settings.updateCalls)
	require.NotNil(t, settings.updateRequest.EnvVars)
	require.Len(t, *settings.updateRequest.EnvVars, 1)
	require.Equal(t, []string{"slot-a"}, settings.updateRequest.RemovedWorkspaceSecretSlotIDs)
	require.NotNil(t, settings.updateRequest.ProviderAPIKeyWorkspaceProvided)
	require.False(t, *settings.updateRequest.ProviderAPIKeyWorkspaceProvided)
	require.Contains(t, updated.Body.String(), `"execution":{`)

	nullExecution := f.do(http.MethodPatch,
		"/api/v1/external/agents/agent-1/profiles/global-profile", token, `{"env_vars":null}`)
	require.Equal(t, http.StatusBadRequest, nullExecution.Code, nullExecution.Body.String())
	require.Equal(t, 1, settings.updateCalls)

	nullCreate := f.do(http.MethodPost, "/api/v1/external/agents/agent-1/profiles", token,
		`{"name":"Null","provider_api_key_workspace_provided":null}`)
	require.Equal(t, http.StatusBadRequest, nullCreate.Code, nullCreate.Body.String())

	for _, body := range []string{
		`{"name":"Null env","env_vars":[{"key":"A","value":null}]}`,
		`{"name":"Mixed value","env_vars":[{"key":"A","value":"x","secret_id":"secret-a"}]}`,
		`{"name":"Mixed workspace","env_vars":[{"key":"A","value":"x","workspace_provided":true}]}`,
		`{"name":"Mixed secret workspace","env_vars":[{"key":"A","secret_id":"secret-a","workspace_secret_slot_id":"slot-a"}]}`,
	} {
		response := f.do(http.MethodPost, "/api/v1/external/agents/agent-1/profiles", token, body)
		require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
	}
	require.Equal(t, 1, settings.createCalls, "invalid nested env_vars must not reach the native adapter")

	var createdResponse struct {
		Profile struct {
			Execution *struct {
				EnvVars []map[string]any `json:"env_vars"`
			} `json:"execution"`
		} `json:"profile"`
	}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &createdResponse))
	require.NotNil(t, createdResponse.Profile.Execution)
	require.Len(t, createdResponse.Profile.Execution.EnvVars, 1)

	entries := f.logs.FilterMessage("external_agent.profile_management").All()
	require.Len(t, entries, 2)
	operations := map[string]bool{}
	for _, entry := range entries {
		fields := entry.ContextMap()
		operation, _ := fields["operation"].(string)
		operations[operation] = true
		require.Equal(t, "default-user", fields["user_id"])
		require.NotEmpty(t, fields["token_id"])
		switch operation {
		case "createAgentProfile":
			require.Equal(t, "created", fields["result"])
		case "updateAgentProfile":
			require.Equal(t, "updated", fields["result"])
		}
		for key, value := range fields {
			require.NotContains(t, key, "secret")
			require.NotContains(t, fmt.Sprint(value), "private")
			require.NotContains(t, fmt.Sprint(value), "literal-value")
		}
	}
	require.True(t, operations["createAgentProfile"], operations)
	require.True(t, operations["updateAgentProfile"], operations)
}
