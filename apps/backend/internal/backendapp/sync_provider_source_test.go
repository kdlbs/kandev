package backendapp

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/manifest"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
	"github.com/kandev/kandev/internal/promptsync"
	"github.com/kandev/kandev/internal/reposync"
	"github.com/kandev/kandev/internal/workflowsync"
)

func TestPluginSyncProviderSourceEnumeratesActivePlugins(t *testing.T) {
	registry := plugins.NewRegistry()
	svc := plugins.NewService(pluginstore.NewFSStore(t.TempDir()), registry, nil, logger.Default())
	registry.Add(&pluginstore.Record{
		Manifest: manifest.Manifest{ID: "kandev-plugin-azure-devops", RepositoryProviders: []string{"azure_devops"}},
		Status:   plugins.StatusActive,
	})
	// Inactive plugins do not contribute: their providers are not selectable
	// until the plugin is activated again.
	registry.Add(&pluginstore.Record{
		Manifest: manifest.Manifest{ID: "kandev-plugin-inactive", RepositoryProviders: []string{"inactive_provider"}},
		Status:   plugins.StatusDisabled,
	})
	// Blank declarations are ignored.
	registry.Add(&pluginstore.Record{
		Manifest: manifest.Manifest{ID: "kandev-plugin-blank", RepositoryProviders: []string{"  ", ""}},
		Status:   plugins.StatusActive,
	})

	source := pluginSyncProviderSource(svc)
	providers := source()
	require.Len(t, providers, 1)
	assert.Equal(t, reposync.PluginProvider{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}, providers[0])
}

// The source is evaluated per call, so a plugin installed or activated after
// wiring shows up without a restart.
func TestPluginSyncProviderSourceReflectsRegistryChanges(t *testing.T) {
	registry := plugins.NewRegistry()
	svc := plugins.NewService(pluginstore.NewFSStore(t.TempDir()), registry, nil, logger.Default())
	source := pluginSyncProviderSource(svc)
	assert.Empty(t, source())

	registry.Add(&pluginstore.Record{
		Manifest: manifest.Manifest{ID: "kandev-plugin-late", RepositoryProviders: []string{"late_provider"}},
		Status:   plugins.StatusActive,
	})
	providers := source()
	require.Len(t, providers, 1)
	assert.Equal(t, "late_provider", providers[0].ID)

	registry.Remove("kandev-plugin-late")
	assert.Empty(t, source())
}

// TestWirePluginSyncProviders_WiresRealServices calls the real wiring function
// with real sync services backed by SQLite, so a regression that removes the
// SetPluginProviderSource installation fails this test.
func TestWirePluginSyncProviders_WiresRealServices(t *testing.T) {
	registry := plugins.NewRegistry()
	pluginsSvc := plugins.NewService(pluginstore.NewFSStore(t.TempDir()), registry, nil, logger.Default())
	registry.Add(&pluginstore.Record{
		Manifest: manifest.Manifest{ID: "kandev-plugin-azure-devops", RepositoryProviders: []string{"azure_devops"}},
		Status:   plugins.StatusActive,
	})

	workflowSync := newCatalogWiringWorkflowSyncService(t)
	promptSync := newCatalogWiringPromptSyncService(t)
	wirePluginSyncProviders(workflowSync, promptSync, pluginsSvc)

	for name, catalog := range map[string][]reposync.CatalogEntry{
		"workflowsync": workflowSync.ProviderCatalog(),
		"promptsync":   promptSync.ProviderCatalog(),
	} {
		t.Run(name, func(t *testing.T) {
			require.Len(t, catalog, 3)
			assert.Equal(t, reposync.CatalogEntry{
				ID: "azure_devops", PluginContributed: true, PluginID: "kandev-plugin-azure-devops",
			}, catalog[2])
		})
	}
}

func newCatalogWiringWorkflowSyncService(t *testing.T) *workflowsync.Service {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	rawDB, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	rawDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = rawDB.Close() })
	syncDB := sqlx.NewDb(rawDB, "sqlite3")
	syncStore, err := workflowsync.NewStore(syncDB, syncDB)
	require.NoError(t, err)
	return workflowsync.NewService(syncStore, nil, nil, nil, log)
}

func newCatalogWiringPromptSyncService(t *testing.T) *promptsync.Service {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	conn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "promptsync.db"))
	require.NoError(t, err)
	promptDB := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = promptDB.Close() })
	promptStore, err := promptsync.NewStore(promptDB, promptDB)
	require.NoError(t, err)
	return promptsync.NewService(promptStore, nil, nil, nil, nil, log)
}

func TestPluginSyncProviderSourceNilService(t *testing.T) {
	assert.Nil(t, pluginSyncProviderSource(nil)())
}
