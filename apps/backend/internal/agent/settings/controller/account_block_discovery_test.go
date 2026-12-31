package controller

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agent/settings/models"
)

type staticAccountBlockState map[string]bool

func (s staticAccountBlockState) AccountBlockHeld(id string) (bool, bool) {
	held, ok := s[id]
	return held, ok
}

func TestProfileBroadcastOmitsAccountBlockState(t *testing.T) {
	f := newReplaceModelFixture(t)
	profile := f.profile(t, nil)
	f.ctrl.SetAccountBlockStateReader(staticAccountBlockState{profile.ID: true})

	f.ctrl.broadcastProfileUpdated(context.Background(), profile.ID)
	f.hub.mu.Lock()
	defer f.hub.mu.Unlock()
	require.Len(t, f.hub.msg, 1)
	require.NotContains(t, strings.ToLower(string(f.hub.msg[0].Payload)), "account_block_held")
}

func TestGeneralAgentCatalogsOmitAccountBlockState(t *testing.T) {
	ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
	profile := &models.AgentProfile{AgentID: agentID, Name: "Blocked", Model: "model"}
	require.NoError(t, repo.CreateAgentProfile(ctx, profile))
	ctrl.SetAccountBlockStateReader(staticAccountBlockState{profile.ID: true})

	general, err := ctrl.ListAgents(ctx)
	require.NoError(t, err)
	var generalAgent *dto.AgentDTO
	for i := range general.Agents {
		if general.Agents[i].ID == agentID {
			generalAgent = &general.Agents[i]
		}
	}
	require.NotNil(t, generalAgent)
	require.Len(t, generalAgent.Profiles, 1)
	require.Nil(t, generalAgent.Profiles[0].AccountBlockHeld)
	single, err := ctrl.GetAgent(ctx, agentID)
	require.NoError(t, err)
	require.Nil(t, single.Profiles[0].AccountBlockHeld)

	settings, err := ctrl.ListAgentsForSettings(ctx)
	require.NoError(t, err)
	var settingsAgent *dto.AgentDTO
	for i := range settings.Agents {
		if settings.Agents[i].ID == agentID {
			settingsAgent = &settings.Agents[i]
		}
	}
	require.NotNil(t, settingsAgent)
	require.Len(t, settingsAgent.Profiles, 1)
	require.NotNil(t, settingsAgent.Profiles[0].AccountBlockHeld)
	require.True(t, *settingsAgent.Profiles[0].AccountBlockHeld)
	settingsSingle, err := ctrl.GetAgentForSettings(ctx, agentID)
	require.NoError(t, err)
	require.NotNil(t, settingsSingle.Profiles[0].AccountBlockHeld)
	require.True(t, *settingsSingle.Profiles[0].AccountBlockHeld)
}
