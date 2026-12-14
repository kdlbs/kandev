package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestUpdateExecutorProfileWorkspaceSlotProvisioningCompatibility(t *testing.T) {
	svc, _, repo := createTestService(t)
	executor := createTestExecutor(t, svc, "Sprites", models.ExecutorTypeSprites)
	profile, err := svc.CreateExecutorProfile(t.Context(), &CreateExecutorProfileRequest{ExecutorID: executor.ID, Name: "Sprites", EnvVars: []models.ProfileEnvVar{{Key: spritesTokenEnvKey, Value: "synthetic-token"}}})
	require.NoError(t, err)
	yes := true
	_, err = svc.UpdateExecutorProfile(t.Context(), profile.ID, &UpdateExecutorProfileRequest{EnvVars: []models.ProfileEnvVar{{Key: spritesTokenEnvKey, WorkspaceProvided: &yes}}})
	require.ErrorIs(t, err, ErrInvalidExecutorConfig)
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

func TestExecutorProfileWorkspaceSlotValidationClassification(t *testing.T) {
	yes := true
	_, err := prepareExecutorProfileEnv([]models.ProfileEnvVar{{Key: "TOKEN", Value: "literal", WorkspaceProvided: &yes}}, nil, models.ExecutorTypeLocal)
	require.ErrorIs(t, err, ErrInvalidExecutorConfig)
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.1
func TestExecutorProfileWorkspaceSlotRemovalIntent(t *testing.T) {
	svc, _, repo := createTestService(t)
	executor := createTestExecutor(t, svc, "Local", models.ExecutorTypeLocal)
	yes := true
	profile, err := svc.CreateExecutorProfile(t.Context(), &CreateExecutorProfileRequest{ExecutorID: executor.ID, Name: "Slots", EnvVars: []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceProvided: &yes}, {Key: "LITERAL", Value: "old"}}})
	require.NoError(t, err)
	req := &UpdateExecutorProfileRequest{EnvVars: []models.ProfileEnvVar{{Key: "LITERAL", Value: "next"}}}
	_, err = svc.UpdateExecutorProfile(t.Context(), profile.ID, req)
	require.ErrorIs(t, err, ErrInvalidExecutorConfig)
	req.RemovedWorkspaceSecretSlotIDs = []string{profile.EnvVars[0].WorkspaceSecretSlotID}
	updated, err := svc.UpdateExecutorProfile(t.Context(), profile.ID, req)
	require.NoError(t, err)
	require.Equal(t, req.EnvVars, updated.EnvVars)
	stored, err := repo.GetExecutorProfile(t.Context(), profile.ID)
	require.NoError(t, err)
	require.Len(t, stored.EnvVars, 1)
	require.Equal(t, "LITERAL", stored.EnvVars[0].Key)
}
