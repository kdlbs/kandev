package backendapp

import (
	"strings"

	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/promptsync"
	"github.com/kandev/kandev/internal/reposync"
	"github.com/kandev/kandev/internal/syncclone"
	"github.com/kandev/kandev/internal/workflowsync"
)

// wirePluginSyncProviders installs the plugin-contributed provider source on
// both sync services. Either service may be nil when its store failed to
// initialize; the source is lazy, so plugin install order does not matter.
func wirePluginSyncProviders(workflowSync *workflowsync.Service, promptSync *promptsync.Service, pluginsSvc *plugins.Service) {
	source := pluginSyncProviderSource(pluginsSvc)
	if workflowSync != nil {
		workflowSync.SetPluginProviderSource(source)
	}
	if promptSync != nil {
		promptSync.SetPluginProviderSource(source)
	}
}

// wirePluginSyncFetch installs the Git fetcher for plugin-contributed sync
// sources on both sync services. Each fetch resolves the Git credential from
// the workspace's connection through the contributing plugin; the credential
// is transient and never persisted. Either service may be nil when its store
// failed to initialize.
func wirePluginSyncFetch(
	workflowSync *workflowsync.Service, promptSync *promptsync.Service,
	pluginsSvc *plugins.Service, baseDir string,
) {
	fetcher := syncclone.NewFetcher(syncclone.Config{
		BaseDir:    baseDir,
		Credential: newSyncCredentialResolver(pluginsSvc),
	})
	if workflowSync != nil {
		workflowSync.SetPluginSourceFetch(fetcher.Fetch)
	}
	if promptSync != nil {
		promptSync.SetPluginSourceFetch(fetcher.Fetch)
	}
}

// pluginSyncProviderSource builds the plugin-contributed provider source for
// the sync provider catalog. The registry is enumerated on every call (never
// cached) so plugin installs, removals, and activation changes take effect
// without a restart. Only active plugins contribute; a nil service (no
// plugins wiring) contributes nothing.
func pluginSyncProviderSource(svc *plugins.Service) func() []reposync.PluginProvider {
	return func() []reposync.PluginProvider {
		if svc == nil || svc.Registry() == nil {
			return nil
		}
		var providers []reposync.PluginProvider
		for _, record := range svc.Registry().List() {
			if record.Status != plugins.StatusActive {
				continue
			}
			for _, declared := range record.RepositoryProviders {
				id := strings.TrimSpace(declared)
				if id == "" {
					continue
				}
				providers = append(providers, reposync.PluginProvider{ID: id, PluginID: record.ID})
			}
		}
		return providers
	}
}
