package controller

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agent/settings/models"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.1
func TestProfileWorkspaceSlots(t *testing.T) {
	ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
	yes, no := true, false
	got, err := ctrl.CreateProfile(ctx, CreateProfileRequest{AgentID: agentID, Name: "workspace", Model: "code", ProviderKind: models.ProviderKindOpenAICompatible, ProviderBaseURL: " https://provider.example/v1 ", ProviderAPIKeyWorkspaceProvided: &yes, EnvVars: []dto.ProfileEnvVarDTO{{Key: "TOKEN", WorkspaceProvided: &yes}}})
	require.NoError(t, err)
	require.NotEmpty(t, got.ProviderAPIKeyWorkspaceSlotID)
	require.NotEmpty(t, got.EnvVars[0].WorkspaceSecretSlotID)
	saved, err := repo.GetAgentProfile(ctx, got.ID)
	require.NoError(t, err)
	require.Equal(t, got.ProviderAPIKeyWorkspaceSlotID, saved.ProviderAPIKeyWorkspaceSlotID)
	clone, err := ctrl.DuplicateProfile(ctx, DuplicateProfileRequest{ID: got.ID})
	require.NoError(t, err)
	require.NotEmpty(t, clone.ProviderAPIKeyWorkspaceSlotID)
	require.NotEqual(t, saved.ProviderAPIKeyWorkspaceSlotID, clone.ProviderAPIKeyWorkspaceSlotID)
	require.NotEqual(t, saved.EnvVars[0].WorkspaceSecretSlotID, clone.EnvVars[0].WorkspaceSecretSlotID)

	name := "renamed"
	updated, err := ctrl.UpdateProfile(ctx, UpdateProfileRequest{ID: got.ID, Name: &name})
	require.NoError(t, err)
	require.Equal(t, got.ProviderAPIKeyWorkspaceSlotID, updated.ProviderAPIKeyWorkspaceSlotID)
	url := "https://other.example/v1"
	updated, err = ctrl.UpdateProfile(ctx, UpdateProfileRequest{ID: got.ID, ProviderBaseURL: &url})
	require.NoError(t, err)
	require.NotEqual(t, got.ProviderAPIKeyWorkspaceSlotID, updated.ProviderAPIKeyWorkspaceSlotID)
	direct := "direct"
	_, err = ctrl.UpdateProfile(ctx, UpdateProfileRequest{ID: got.ID, ProviderAPIKeySecretID: &direct})
	require.Error(t, err)
	updated, err = ctrl.UpdateProfile(ctx, UpdateProfileRequest{ID: got.ID, ProviderAPIKeySecretID: &direct, ProviderAPIKeyWorkspaceProvided: &no})
	require.NoError(t, err)
	require.Empty(t, updated.ProviderAPIKeyWorkspaceSlotID)
}

// @covers AC-AGENTS-PROFILE-DUPLICATE-001.3 AC-AGENTS-PROFILE-DUPLICATE-001.4
// @covers AC-AGENTS-PROFILE-DUPLICATE-001.5 AC-AGENTS-PROFILE-DUPLICATE-002.4
// @covers AC-AGENTS-PROFILE-DUPLICATE-002.5
func TestDuplicateProfileAppliesChangesToFreshWorkspaceSlots(t *testing.T) {
	ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
	agent, err := repo.GetAgent(ctx, agentID)
	require.NoError(t, err)
	agent.SupportsMCP = true
	require.NoError(t, repo.UpdateAgent(ctx, agent))
	yes := true
	original, err := ctrl.CreateProfile(ctx, CreateProfileRequest{
		AgentID: agentID, Name: "workspace", Model: "code",
		ProviderKind: models.ProviderKindOpenAICompatible, ProviderBaseURL: "https://provider.example/v1",
		ProviderAPIKeyWorkspaceProvided: &yes,
		EnvVars:                         []dto.ProfileEnvVarDTO{{Key: "TOKEN", WorkspaceProvided: &yes}},
	})
	require.NoError(t, err)
	require.NotEmpty(t, original.ProviderAPIKeyWorkspaceSlotID)
	require.NotEmpty(t, original.EnvVars[0].WorkspaceSecretSlotID)
	name := "workspace variant"
	providerSlot := original.ProviderAPIKeyWorkspaceSlotID
	envVars := []dto.ProfileEnvVarDTO{{
		Key: "TOKEN", WorkspaceProvided: &yes,
		WorkspaceSecretSlotID: original.EnvVars[0].WorkspaceSecretSlotID,
	}}
	copy, err := ctrl.DuplicateProfile(ctx, DuplicateProfileRequest{
		ID: original.ID,
		Changes: &UpdateProfileRequest{
			ID: original.ID, Name: &name, EnvVars: &envVars,
			ProviderAPIKeyWorkspaceSlotID: &providerSlot, ProviderAPIKeyWorkspaceProvided: &yes,
		},
		MCPConfig: &UpdateAgentProfileMcpConfigRequest{
			Enabled: false,
			Servers: map[string]mcpconfig.ServerDef{
				"custom": {Type: mcpconfig.ServerTypeStdio, Command: "node", Args: []string{"server.js"}},
			},
			Meta: map[string]any{"origin": "copy"},
		},
	})
	require.NoError(t, err)
	require.Equal(t, name, copy.Name)
	require.NotEmpty(t, copy.ProviderAPIKeyWorkspaceSlotID)
	require.NotEqual(t, original.ProviderAPIKeyWorkspaceSlotID, copy.ProviderAPIKeyWorkspaceSlotID)
	require.Len(t, copy.EnvVars, 1)
	require.Equal(t, "TOKEN", copy.EnvVars[0].Key)
	require.NotEmpty(t, copy.EnvVars[0].WorkspaceSecretSlotID)
	require.NotEqual(t, original.EnvVars[0].WorkspaceSecretSlotID, copy.EnvVars[0].WorkspaceSecretSlotID)
	config, err := repo.GetAgentProfileMcpConfig(ctx, copy.ID)
	require.NoError(t, err)
	require.False(t, config.Enabled)
	require.Contains(t, config.Servers, "custom")
	require.Equal(t, "copy", config.Meta["origin"])
	savedSource, err := repo.GetAgentProfile(ctx, original.ID)
	require.NoError(t, err)
	require.Equal(t, "workspace", savedSource.Name)
	require.Equal(t, original.ProviderAPIKeyWorkspaceSlotID, savedSource.ProviderAPIKeyWorkspaceSlotID)
	require.Equal(t, original.EnvVars[0].WorkspaceSecretSlotID, savedSource.EnvVars[0].WorkspaceSecretSlotID)
}
func TestProviderWorkspaceSlotRejectsInvalid(t *testing.T) {
	ctrl, _, ctx, agentID, _ := newProviderTestController(t)
	yes, no := true, false
	for _, req := range []CreateProfileRequest{
		{ProviderAPIKeyWorkspaceProvided: &yes},
		{ProviderKind: models.ProviderKindOpenAICompatible, ProviderBaseURL: "https://remote.example/v1", ProviderAPIKeyWorkspaceProvided: &no, ProviderAPIKeyWorkspaceSlotID: "arbitrary"},
		{ProviderKind: models.ProviderKindOpenAICompatible, ProviderBaseURL: "http://remote.example/v1", ProviderAPIKeyWorkspaceProvided: &yes},
		{ProviderKind: models.ProviderKindOpenAICompatible, ProviderBaseURL: "https://remote.example/v1", ProviderAPIKeyWorkspaceSlotID: "arbitrary", ProviderAPIKeyWorkspaceProvided: &yes},
		{ProviderKind: models.ProviderKindOpenAICompatible, ProviderBaseURL: "https://remote.example/v1", ProviderAPIKeySecretID: "direct", ProviderAPIKeyWorkspaceProvided: &yes},
	} {
		req.AgentID = agentID
		req.Model = "code"
		req.Name = "invalid"
		_, err := ctrl.CreateProfile(ctx, req)
		require.Error(t, err)
	}
}
func TestWorkspaceSlotsSkipHostDiscovery(t *testing.T) {
	ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
	utility := &recordingProfileDiscoveryUtility{}
	ctrl.hostUtility = utility
	profile := &models.AgentProfile{AgentID: agentID, Name: "slot discovery", Model: "code", EnvVars: []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceSecretSlotID: "slot"}}}
	require.NoError(t, repo.CreateAgentProfile(ctx, profile))
	response, err := ctrl.FetchProfileDynamicModels(ctx, "codex-acp", dto.ProfileCapabilityRequest{ProfileID: profile.ID, AuthorizationScope: "owner"})
	require.NoError(t, err)
	require.Equal(t, "not_configured", response.Status)
	require.False(t, utility.called)
	// A literal profile with the same utility reaches the actual host probe.
	profile.EnvVars = []models.ProfileEnvVar{{Key: "TOKEN", Value: "literal"}}
	require.NoError(t, repo.UpdateAgentProfile(ctx, profile))
	_, err = ctrl.FetchProfileDynamicModels(ctx, "codex-acp", dto.ProfileCapabilityRequest{ProfileID: profile.ID, AuthorizationScope: "owner"})
	require.NoError(t, err)
	require.True(t, utility.called)
}
func TestDynamicProfilesCannotDeclareWorkspaceSlots(t *testing.T) {
	ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
	ctrl.SetDynamicAgentRoutingEnabled(true)
	family := &models.Agent{ID: agents.DynamicAgentID, Name: agents.DynamicAgentID}
	require.NoError(t, repo.CreateAgent(ctx, family))
	candidate := &models.AgentProfile{AgentID: agentID, Name: "concrete", Model: "code"}
	require.NoError(t, repo.CreateAgentProfile(ctx, candidate))
	yes := true
	entries := []dto.ProfileEnvVarDTO{{Key: "TOKEN", WorkspaceProvided: &yes}}
	request := CreateProfileRequest{AgentID: family.ID, Name: "selector", Dynamic: &dto.DynamicAgentProfileDTO{Candidates: []dto.DynamicAgentCandidateDTO{{Position: 0, ExecutionProfileID: candidate.ID, Enabled: true}}}, EnvVars: entries}
	_, err := ctrl.CreateProfile(ctx, request)
	require.Error(t, err)
	request.EnvVars = nil
	profile, err := ctrl.CreateProfile(ctx, request)
	require.NoError(t, err)
	_, err = ctrl.UpdateProfile(ctx, UpdateProfileRequest{ID: profile.ID, EnvVars: &entries})
	require.Error(t, err)
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.3
func TestProfileWorkspaceSlotsRejectStaleNameOnlyUpdate(t *testing.T) {
	for _, change := range []string{"provider_destination", "provider_removal", "env_removal", "unrelated_name"} {
		t.Run(change, func(t *testing.T) {
			ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
			yes, no := true, false
			original, err := ctrl.CreateProfile(ctx, CreateProfileRequest{AgentID: agentID, Name: "workspace", Model: "code", ProviderKind: models.ProviderKindOpenAICompatible, ProviderBaseURL: "https://original.example/v1", ProviderAPIKeyWorkspaceProvided: &yes, EnvVars: []dto.ProfileEnvVarDTO{{Key: "TOKEN", WorkspaceProvided: &yes}}})
			require.NoError(t, err)
			concurrent := NewController(repo, nil, ctrl.agentRegistry, nil, ctrl.logger)
			concurrent.SetHostCLIRunner(ctrl.hostCLIRunner)
			ctrl.repo = &enabledIntentSnapshotStore{Repository: repo, afterSnapshot: func(ctx context.Context) error {
				req := UpdateProfileRequest{ID: original.ID}
				switch change {
				case "provider_destination":
					url := "https://replacement.example/v1"
					req.ProviderBaseURL = &url
				case "provider_removal":
					req.ProviderAPIKeyWorkspaceProvided = &no
				case "env_removal":
					env := []dto.ProfileEnvVarDTO{{Key: "TOKEN", Value: "literal", WorkspaceProvided: &no}}
					req.EnvVars = &env
				case "unrelated_name":
					name := "another name"
					req.Name = &name
				}
				_, err := concurrent.UpdateProfile(ctx, req)
				return err
			}}
			name := "delayed name"
			_, err = ctrl.UpdateProfile(ctx, UpdateProfileRequest{ID: original.ID, Name: &name})
			if change == "unrelated_name" {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, taskmodels.ErrProfileCredentialSourcesChanged)
			}
			stored, readErr := repo.GetAgentProfile(ctx, original.ID)
			require.NoError(t, readErr)
			switch change {
			case "provider_destination":
				require.Equal(t, "https://replacement.example/v1", stored.ProviderBaseURL)
				require.NotEqual(t, original.ProviderAPIKeyWorkspaceSlotID, stored.ProviderAPIKeyWorkspaceSlotID)
			case "provider_removal":
				require.Empty(t, stored.ProviderAPIKeyWorkspaceSlotID)
			case "env_removal":
				require.Empty(t, stored.EnvVars[0].WorkspaceSecretSlotID)
			case "unrelated_name":
				require.Equal(t, name, stored.Name)
				require.Equal(t, original.ProviderAPIKeyWorkspaceSlotID, stored.ProviderAPIKeyWorkspaceSlotID)
			}
		})
	}
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.1
func TestProfileWorkspaceSlotRemovalIntent(t *testing.T) {
	ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
	yes := true
	original, err := ctrl.CreateProfile(ctx, CreateProfileRequest{AgentID: agentID, Name: "workspace", Model: "code", EnvVars: []dto.ProfileEnvVarDTO{{Key: "TOKEN", WorkspaceProvided: &yes}, {Key: "LITERAL", Value: "old"}}})
	require.NoError(t, err)
	replacement := []dto.ProfileEnvVarDTO{{Key: "LITERAL", Value: "next"}}
	req := UpdateProfileRequest{ID: original.ID, EnvVars: &replacement}
	_, err = ctrl.UpdateProfile(ctx, req)
	require.Error(t, err)
	req.RemovedWorkspaceSecretSlotIDs = []string{original.EnvVars[0].WorkspaceSecretSlotID}
	updated, err := ctrl.UpdateProfile(ctx, req)
	require.NoError(t, err)
	require.Len(t, updated.EnvVars, 1)
	require.Equal(t, "LITERAL", updated.EnvVars[0].Key)
	saved, err := repo.GetAgentProfile(ctx, original.ID)
	require.NoError(t, err)
	require.Len(t, saved.EnvVars, 1)
}
