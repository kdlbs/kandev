package profileenv

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.1
func TestPrepareSlotsIdentity(t *testing.T) {
	yes, no := true, false
	in := []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceProvided: &yes}}
	got, err := PrepareSlots(in, nil)
	require.NoError(t, err)
	require.NotEmpty(t, got[0].WorkspaceSecretSlotID)
	require.Nil(t, got[0].WorkspaceProvided)
	edit := []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceProvided: &yes, WorkspaceSecretSlotID: got[0].WorkspaceSecretSlotID}}
	saved, err := PrepareSlots(edit, got)
	require.NoError(t, err)
	require.Equal(t, got, saved)
	replacement, err := PrepareSlots(in, got)
	require.NoError(t, err)
	require.NotEqual(t, got[0].WorkspaceSecretSlotID, replacement[0].WorkspaceSecretSlotID)
	_, err = PrepareSlots([]models.ProfileEnvVar{{Key: "TOKEN", Value: "literal"}}, got)
	require.Error(t, err)
	_, err = PrepareSlots([]models.ProfileEnvVar{{Key: " TOKEN ", Value: "literal"}}, got)
	require.Error(t, err)
	converted, err := PrepareSlots([]models.ProfileEnvVar{{Key: "TOKEN", Value: "literal", WorkspaceProvided: &no}}, got)
	require.NoError(t, err)
	require.Empty(t, converted[0].WorkspaceSecretSlotID)
	_, err = PrepareSlots(edit, nil)
	require.Error(t, err)
}
func TestPrepareSlotsRejectsInvalidSources(t *testing.T) {
	yes := true
	for _, entry := range []models.ProfileEnvVar{
		{Key: "TOKEN", Value: "literal", WorkspaceProvided: &yes}, {Key: "TOKEN", SecretID: "secret", WorkspaceProvided: &yes},
		{Key: " bad ", WorkspaceProvided: &yes}, {Key: "TOKEN", SecretID: " ", WorkspaceProvided: &yes},
		{Key: CopilotAppGrantKey, WorkspaceProvided: &yes}, {Key: "SPRITES_API_TOKEN", WorkspaceProvided: &yes}, {Key: "TOKEN", WorkspaceSecretSlotID: "arbitrary"},
	} {
		_, err := PrepareSlots([]models.ProfileEnvVar{entry}, nil)
		require.Error(t, err, "%+v", entry)
	}
}

func TestPrepareSlotsPreservesLegacyEntries(t *testing.T) {
	yes := true
	legacy := []models.ProfileEnvVar{{Key: "EMPTY"}, {Key: " legacy-key ", Value: "old"}, {Key: "DUPLICATE", Value: "one"}, {Key: "DUPLICATE", Value: "two"}}
	prepared, err := PrepareSlots(legacy, nil)
	require.NoError(t, err)
	require.Equal(t, legacy, prepared)
	mixed := append([]models.ProfileEnvVar{{Key: "NEW_SLOT", WorkspaceProvided: &yes}}, legacy...)
	prepared, err = PrepareSlots(mixed, nil)
	require.NoError(t, err)
	require.NotEmpty(t, prepared[0].WorkspaceSecretSlotID)
	require.Equal(t, legacy, prepared[1:])
}

func TestPrepareSlotsRejectsDuplicateSlotKeys(t *testing.T) {
	yes := true
	for _, other := range []models.ProfileEnvVar{{Key: "TOKEN", Value: "literal"}, {Key: " TOKEN ", Value: "legacy"}, {Key: "TOKEN", WorkspaceProvided: &yes}} {
		_, err := PrepareSlots([]models.ProfileEnvVar{{Key: "TOKEN", WorkspaceProvided: &yes}, other}, nil)
		require.Error(t, err)
	}
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.1
func TestPrepareSlotsRejectsOmittedWorkspaceSource(t *testing.T) {
	previous := []models.ProfileEnvVar{{Key: "FOO", WorkspaceSecretSlotID: "saved-slot"}, {Key: "BAR", Value: "literal"}}
	_, err := PrepareSlots(previous[1:], previous)
	require.Error(t, err, "a marker-free replacement cannot remove a saved slot")
	_, err = PrepareSlots(previous[1:], previous, "wrong-slot")
	require.Error(t, err, "removal names the saved opaque identity")
	kept, err := PrepareSlots(previous[1:], previous, "saved-slot")
	require.NoError(t, err)
	require.Equal(t, previous[1:], kept)
	removed, err := PrepareSlots(nil, previous[1:])
	require.NoError(t, err)
	require.Empty(t, removed, "legacy literal omissions retain replacement semantics")
}
