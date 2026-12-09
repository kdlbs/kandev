package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestUpdateExecutorProfileWorkspaceSlotProvisioningCompatibility(t *testing.T) {
	svc, _, repo := createTestService(t)
	executor := createTestExecutor(t, svc, "Sprites", models.ExecutorTypeSprites)
	profile, err := svc.CreateExecutorProfile(t.Context(), &CreateExecutorProfileRequest{ExecutorID: executor.ID, Name: "Sprites", EnvVars: []models.ProfileEnvVar{{Key: spritesTokenEnvKey, Value: "synthetic-token"}}})
	require.NoError(t, err)
	yes := true
	_, err = svc.UpdateExecutorProfile(t.Context(), profile.ID, &UpdateExecutorProfileRequest{EnvVars: []models.ProfileEnvVar{{Key: spritesTokenEnvKey, WorkspaceProvided: &yes}}})
	require.Error(t, err)
	unchanged, err := repo.GetExecutorProfile(t.Context(), profile.ID)
	require.NoError(t, err)
	require.True(t, hasSpritesToken(unchanged.EnvVars))
	updated, err := svc.UpdateExecutorProfile(t.Context(), profile.ID, &UpdateExecutorProfileRequest{EnvVars: []models.ProfileEnvVar{{Key: spritesTokenEnvKey}}})
	require.NoError(t, err)
	require.Empty(t, updated.EnvVars)
	stored, err := repo.GetExecutorProfile(t.Context(), profile.ID)
	require.NoError(t, err)
	require.Empty(t, stored.EnvVars)
}

func TestExecutorProfileWorkspaceSlotsPreserveBlankLegacyEntries(t *testing.T) {
	svc, _, repo := createTestService(t)
	executor := createTestExecutor(t, svc, "Local", models.ExecutorTypeLocal)
	original := []models.ProfileEnvVar{{Key: "LEGACY_BLANK"}}
	profile, err := svc.CreateExecutorProfile(t.Context(), &CreateExecutorProfileRequest{ExecutorID: executor.ID, Name: "Legacy", EnvVars: original})
	require.NoError(t, err)
	require.Equal(t, original, profile.EnvVars)
	yes := true
	mixed := append([]models.ProfileEnvVar{{Key: "NEW_TOKEN", WorkspaceProvided: &yes}}, original...)
	updated, err := svc.UpdateExecutorProfile(t.Context(), profile.ID, &UpdateExecutorProfileRequest{EnvVars: mixed})
	require.NoError(t, err)
	require.NotEmpty(t, updated.EnvVars[0].WorkspaceSecretSlotID)
	require.Equal(t, original[0], updated.EnvVars[1])
	stored, err := repo.GetExecutorProfile(t.Context(), profile.ID)
	require.NoError(t, err)
	require.Equal(t, updated.EnvVars, stored.EnvVars)
}
