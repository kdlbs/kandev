package lifecycle

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestSanitizeResetRuntimeConfigOptionsPreservesPartialCatalogOmissions(t *testing.T) {
	options := sanitizeRuntimeConfigOptionsForReset(map[string]string{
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

func TestSanitizeResetRuntimeConfigOptionsDropsOmissionsFromCompleteCatalog(t *testing.T) {
	options := sanitizeRuntimeConfigOptionsForReset(map[string]string{
		"legacy":    "enabled",
		"ultracode": "off",
	}, &CachedModelState{
		ConfigOptionsComplete: true,
		ConfigOptions:         []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
	})

	require.Equal(t, map[string]string{"ultracode": "off"}, options)
}

func TestSanitizeResetRuntimeConfigOptionsPreservesSettledPartialCatalogOmissions(t *testing.T) {
	options := sanitizeRuntimeConfigOptionsForReset(map[string]string{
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

func TestSanitizeResetRuntimeConfigOptionsDropsOmissionsFromSettledEmptyCatalog(t *testing.T) {
	options := sanitizeRuntimeConfigOptionsForReset(map[string]string{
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
	options := sanitizeRuntimeConfigOptionsForReset(map[string]string{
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

func TestRestoreDisplayOnlyCachedFallbackRequiresCurrentSessionTypes(t *testing.T) {
	state := &CachedModelState{
		CurrentModelID:           "model-b",
		ConfigOptionsDisplayOnly: true,
		ConfigOptions:            []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
	}
	wrongSession := &streams.SessionModelState{
		SessionID:             "old-session",
		CurrentModelID:        "model-b",
		ConfigOptionsComplete: true,
		ConfigOptions:         []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
	}
	tests := []struct {
		name     string
		latest   *streams.SessionModelState
		verified *streams.SessionModelState
	}{
		{name: "no current client report"},
		{
			name: "current session report without typed options",
			latest: &streams.SessionModelState{
				SessionID: "new-session", CurrentModelID: "model-b",
			},
		},
		{
			name:     "wrong-session type evidence",
			verified: wrongSession,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			catalog := restoreSessionRuntimeConfigCatalogFromEvidence(
				state, test.latest, test.verified, "new-session", "model-b",
			)
			require.NotNil(t, catalog.filter)
			require.Nil(t, catalog.typeEvidence)
			require.Equal(t, "off", restoreRuntimeConfigOptionValue(catalog.typeEvidence, "ultracode", "off"))
		})
	}
}

func TestCaptureResetRuntimeConfigPreservesPartialCatalogOmissions(t *testing.T) {
	mgr := newTestManager(t)
	mgr.workspaceInfoProvider = &mockWorkspaceInfoProvider{
		infos: map[string]*WorkspaceInfo{
			"session-1": {
				SessionID:               "session-1",
				RuntimeModel:            "mock-smart",
				SessionMode:             "acceptEdits",
				RuntimeConfigOptions:    map[string]string{"effort": "low", "legacy": "enabled"},
				RuntimeConfigOptionsSet: true,
			},
		},
	}
	exec := runtimeConfigResetExecution(nil, true)
	exec.SetModelState(&CachedModelState{
		CurrentModelID: "mock-smart",
		ConfigOptions:  []streams.ConfigOption{{ID: "effort", CurrentValue: "max"}},
	})

	config := mgr.captureSessionRuntimeConfigForReset(context.Background(), exec, nil)

	require.Equal(t, map[string]string{"effort": "low", "legacy": "enabled"}, config.ConfigOptions)
}
