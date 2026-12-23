package lifecycle

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestSanitizeRuntimeConfigOptionsPreservesPartialCatalogOmissions(t *testing.T) {
	options := sanitizeRuntimeConfigOptionsWithCatalog(map[string]string{
		"legacy":    "enabled",
		"ultracode": "off",
	}, &CachedModelState{
		ConfigOptions:           []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
		VerifiedConfigOptionIDs: []string{"ultracode"},
	})

	require.Equal(t, map[string]string{
		"legacy":    "enabled",
		"ultracode": "off",
	}, options)
}

func TestSanitizeRuntimeConfigOptionsDropsOmissionsFromCompleteCatalog(t *testing.T) {
	options := sanitizeRuntimeConfigOptionsWithCatalog(map[string]string{
		"legacy":    "enabled",
		"ultracode": "off",
	}, &CachedModelState{
		ConfigOptionsComplete: true,
		ConfigOptions:         []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
	})

	require.Equal(t, map[string]string{"ultracode": "off"}, options)
}

func TestSanitizeRuntimeConfigOptionsPreservesSettledPartialCatalogOmissions(t *testing.T) {
	options := sanitizeRuntimeConfigOptionsWithCatalog(map[string]string{
		"legacy":    "enabled",
		"ultracode": "off",
	}, &CachedModelState{
		ConfigOptionsSettled:    true,
		VerifiedConfigOptionIDs: []string{"ultracode"},
	})

	require.Equal(t, map[string]string{
		"legacy":    "enabled",
		"ultracode": "off",
	}, options)
}

func TestSanitizeRuntimeConfigOptionsDropsOmissionsFromSettledEmptyCatalog(t *testing.T) {
	options := sanitizeRuntimeConfigOptionsWithCatalog(map[string]string{
		"legacy":    "enabled",
		"ultracode": "off",
	}, &CachedModelState{ConfigOptionsSettled: true})

	require.Empty(t, options)
}

func TestRestoreDisplayOnlyCatalogFiltersCategoriesWithoutAuthorizingTypes(t *testing.T) {
	catalog := restoreSessionRuntimeConfigCatalogFromEvidence(
		nil,
		&streams.SessionModelState{
			SessionID:                 "new-session",
			CurrentModelID:            "model-b",
			SessionSettingsGeneration: 4,
			ConfigOptionsDisplayOnly:  true,
			ConfigOptions: []streams.ConfigOption{
				{ID: "primary_model", Category: "model", Type: "select"},
				{ID: "ultracode", Type: "boolean"},
			},
		},
		nil,
		"new-session",
		"model-b",
	)

	require.NotNil(t, catalog.filter)
	require.Nil(t, catalog.typeEvidence)
	options := sanitizeRuntimeConfigOptionsWithCatalog(map[string]string{
		"legacy":        "enabled",
		"primary_model": "model-b",
		"ultracode":     "off",
	}, catalog.filter)
	require.Equal(t, map[string]string{
		"legacy":    "enabled",
		"ultracode": "off",
	}, options)
	require.Equal(t, "off", restoreRuntimeConfigOptionValue(catalog.typeEvidence, "ultracode", "off"))
}
