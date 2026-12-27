package workflowsync

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/reposync"
)

func TestProviderCatalogMergesPluginProviders(t *testing.T) {
	svc, _ := setupTestService(t, nil)
	svc.SetPluginProviderSource(func() []reposync.PluginProvider {
		return []reposync.PluginProvider{{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}}
	})
	entries := svc.ProviderCatalog()
	require.Len(t, entries, 3)
	assert.Equal(t, reposync.CatalogEntry{ID: ProviderGitHub}, entries[0])
	assert.Equal(t, reposync.CatalogEntry{ID: ProviderGitLab}, entries[1])
	assert.True(t, entries[2].PluginContributed)
	assert.Equal(t, "azure_devops", entries[2].ID)
	assert.Equal(t, "kandev-plugin-azure-devops", entries[2].PluginID)
}

// A config naming a plugin-contributed provider saves with its Git remote and
// stores no credential field anywhere in the config.
func TestSetConfigPluginProviderStoresGitRemote(t *testing.T) {
	svc, _ := setupTestService(t, nil)
	svc.SetPluginProviderSource(func() []reposync.PluginProvider {
		return []reposync.PluginProvider{{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}}
	})
	cfg, err := svc.SetConfigForWorkspace(context.Background(), "ws-1", &SetConfigRequest{
		Provider:  "azure_devops",
		GitRemote: "https://dev.azure.com/ptbcp/_git/flows",
	})
	require.NoError(t, err)
	assert.Equal(t, "azure_devops", cfg.Provider)
	assert.Equal(t, "https://dev.azure.com/ptbcp/_git/flows", cfg.GitRemote)
	assert.Empty(t, cfg.RepoOwner)
	assert.Empty(t, cfg.RepoName)
	assert.Empty(t, cfg.GitHubHost)

	stored, err := svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Equal(t, "https://dev.azure.com/ptbcp/_git/flows", stored.GitRemote)
}

// Without the contributing plugin (catalog empty), the provider is not a
// valid sync source and the save fails actionably.
func TestSetConfigPluginProviderRejectedWithoutPlugin(t *testing.T) {
	svc, _ := setupTestService(t, nil)
	_, err := svc.SetConfigForWorkspace(context.Background(), "ws-1", &SetConfigRequest{
		Provider:  "azure_devops",
		GitRemote: "https://dev.azure.com/ptbcp/_git/flows",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidConfig)
}

// A stored config whose plugin was removed or deactivated fails the sync with
// an actionable message instead of being silently dropped. The source is
// lazy, so swapping it simulates the removal without a restart.
func TestSyncFailsActionablyWhenPluginProviderDisappears(t *testing.T) {
	source := func() []reposync.PluginProvider {
		return []reposync.PluginProvider{{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}}
	}
	svc, _ := setupTestService(t, nil)
	svc.SetPluginProviderSource(source)
	_, err := svc.SetConfigForWorkspace(context.Background(), "ws-1", &SetConfigRequest{
		Provider:  "azure_devops",
		GitRemote: "https://dev.azure.com/ptbcp/_git/flows",
	})
	require.NoError(t, err)

	// Simulate plugin removal: the lazy source now reports nothing.
	svc.SetPluginProviderSource(func() []reposync.PluginProvider { return nil })

	_, err = svc.SyncWorkspace(context.Background(), "ws-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no longer available")
	assert.Contains(t, err.Error(), "plugin")

	cfg, err := svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.Contains(t, cfg.LastError, "no longer available")
}

// The catalog endpoint serves the merged providers.
func TestHandlersGetProviders(t *testing.T) {
	svc, _ := setupTestService(t, nil)
	svc.SetPluginProviderSource(func() []reposync.PluginProvider {
		return []reposync.PluginProvider{{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}}
	})
	router := newTestRouter(t, svc)
	w := doJSON(t, router, http.MethodGet, "/api/v1/workflow-sync/providers", nil)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Providers []reposync.CatalogEntry `json:"providers"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Providers, 3)
	assert.Equal(t, "azure_devops", body.Providers[2].ID)
	assert.True(t, body.Providers[2].PluginContributed)
}
