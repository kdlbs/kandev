package controller

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agent/settings/models"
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
