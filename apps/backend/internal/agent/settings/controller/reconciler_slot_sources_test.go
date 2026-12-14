package controller

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/hostutility"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/acpcompat"
	"github.com/stretchr/testify/require"
)

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.3
func TestProfileReconcilerCompatibilityKeepsCurrentSlotSources(t *testing.T) {
	for _, userModified := range []bool{false, true} {
		name := "automatic"
		if userModified {
			name = "user_modified"
		}
		t.Run(name, func(t *testing.T) {
			ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
			profile := &models.AgentProfile{AgentID: agentID, Name: "Cursor", Model: "grok-4.5[effort=high]", UserModified: userModified, EnvVars: []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceSecretSlotID: "env-slot"}}}
			require.NoError(t, repo.CreateAgentProfile(ctx, profile))
			delayed, err := repo.ListAgentProfiles(ctx, agentID)
			require.NoError(t, err)
			require.Len(t, delayed, 1)
			current, err := repo.GetAgentProfile(ctx, profile.ID)
			require.NoError(t, err)
			current.EnvVars = nil
			require.NoError(t, repo.UpdateAgentProfile(ctx, current))
			reconciler := NewProfileReconciler(nil, nil, repo, ctrl.logger)
			reconciler.healProfile(ctx, delayed[0], hostutility.AgentCapabilities{Models: []hostutility.Model{{ID: "grok-4.5"}}, CurrentModelID: "grok-4.5"}, acpcompat.CursorAgentID)
			saved, err := repo.GetAgentProfile(ctx, profile.ID)
			require.NoError(t, err)
			require.Empty(t, saved.EnvVars, "compatibility migration cannot restore the removed source")
		})
	}
}
