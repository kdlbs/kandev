package service

import (
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
	"testing"
)

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.3
func TestExecutorWorkspaceSlotsRejectStaleNameOnlyUpdate(t *testing.T) {
	a, b := profileScriptStores(t)
	profile := seedProfileScripts(t, a)
	profile.EnvVars = []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceSecretSlotID: "original-slot"}}
	require.NoError(t, a.UpdateExecutorProfile(t.Context(), profile))

	name := "delayed name"
	held := heldProfileScriptSave(t, b, &UpdateExecutorProfileRequest{Name: &name})
	defer held.bus.Close()
	profile.EnvVars = nil
	require.NoError(t, a.UpdateExecutorProfile(t.Context(), profile))
	held.release()
	require.ErrorIs(t, (<-held.result).err, models.ErrProfileCredentialSourcesChanged)
	stored, err := a.GetExecutorProfile(t.Context(), profile.ID)
	require.NoError(t, err)
	require.Empty(t, stored.EnvVars)
}
