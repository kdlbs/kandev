package promptsync

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/reposync"
)

func newCatalogTestService(t *testing.T) *Service {
	t.Helper()
	database := openTestDB(t)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	return NewService(newTestStore(t, database), nil, nil, nil, nil, log)
}

func TestProviderCatalogMergesPluginProviders(t *testing.T) {
	svc := newCatalogTestService(t)
	svc.SetPluginProviderSource(func() []reposync.PluginProvider {
		return []reposync.PluginProvider{{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}}
	})
	entries := svc.ProviderCatalog()
	require.Len(t, entries, 3)
	assert.Equal(t, reposync.CatalogEntry{ID: reposync.ProviderGitHub}, entries[0])
	assert.Equal(t, reposync.CatalogEntry{ID: reposync.ProviderGitLab}, entries[1])
	assert.True(t, entries[2].PluginContributed)
	assert.Equal(t, "azure_devops", entries[2].ID)
	assert.Equal(t, "kandev-plugin-azure-devops", entries[2].PluginID)
}

// A config naming a plugin-contributed provider saves with its Git remote and
// stores no credential field anywhere in the config.
func TestSetConfigPluginProviderStoresGitRemote(t *testing.T) {
	svc := newCatalogTestService(t)
	svc.SetPluginProviderSource(func() []reposync.PluginProvider {
		return []reposync.PluginProvider{{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}}
	})
	cfg, err := svc.SetConfig(context.Background(), &SetConfigRequest{
		WorkspaceID: "ws-1",
		Provider:    "azure_devops",
		GitRemote:   "https://dev.azure.com/ptbcp/_git/prompts",
	})
	require.NoError(t, err)
	assert.Equal(t, "azure_devops", cfg.Provider)
	assert.Equal(t, "https://dev.azure.com/ptbcp/_git/prompts", cfg.GitRemote)

	stored, err := svc.GetConfig(context.Background())
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Equal(t, "https://dev.azure.com/ptbcp/_git/prompts", stored.GitRemote)
}

// Without the contributing plugin (catalog empty), the provider is not a
// valid sync source and the save fails actionably.
func TestSetConfigPluginProviderRejectedWithoutPlugin(t *testing.T) {
	svc := newCatalogTestService(t)
	_, err := svc.SetConfig(context.Background(), &SetConfigRequest{
		WorkspaceID: "ws-1",
		Provider:    "azure_devops",
		GitRemote:   "https://dev.azure.com/ptbcp/_git/prompts",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidConfig)
}

// A stored config whose plugin was removed or deactivated fails the sync with
// an actionable message instead of being silently dropped. The source is
// lazy, so swapping it simulates the removal without a restart.
func TestSyncFailsActionablyWhenPluginProviderDisappears(t *testing.T) {
	svc := newCatalogTestService(t)
	svc.SetPluginProviderSource(func() []reposync.PluginProvider {
		return []reposync.PluginProvider{{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}}
	})
	_, err := svc.SetConfig(context.Background(), &SetConfigRequest{
		WorkspaceID: "ws-1",
		Provider:    "azure_devops",
		GitRemote:   "https://dev.azure.com/ptbcp/_git/prompts",
	})
	require.NoError(t, err)

	// Simulate plugin removal: the lazy source now reports nothing.
	svc.SetPluginProviderSource(func() []reposync.PluginProvider { return nil })

	_, err = svc.Sync(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no longer available")
	assert.Contains(t, err.Error(), "plugin")

	cfg, err := svc.GetConfig(context.Background())
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.Contains(t, cfg.LastError, "no longer available")
}

// The catalog endpoint serves the merged providers.
func TestHandlersGetProviders(t *testing.T) {
	svc := newCatalogTestService(t)
	svc.SetPluginProviderSource(func() []reposync.PluginProvider {
		return []reposync.PluginProvider{{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}}
	})
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router, svc, log)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/prompt-sync/providers", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Providers []reposync.CatalogEntry `json:"providers"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Providers, 3)
	assert.Equal(t, "azure_devops", body.Providers[2].ID)
	assert.True(t, body.Providers[2].PluginContributed)
}
