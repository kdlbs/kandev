package reposync

import (
	"sort"
	"strings"
)

// PluginProvider is a repository provider contributed by an installed, active
// plugin. ID is the provider id the plugin declares in its manifest
// repository_providers; PluginID names the contributing plugin so failures can
// point at it.
type PluginProvider struct {
	ID       string
	PluginID string
}

// CatalogEntry is one selectable sync source provider as served by the sync
// settings API.
type CatalogEntry struct {
	ID                string `json:"id"`
	PluginContributed bool   `json:"plugin_contributed"`
	PluginID          string `json:"plugin_id,omitempty"`
}

// ProviderCatalog is the set of providers a sync config may name: the
// built-in providers plus those contributed by installed, active plugins.
// The nil catalog is usable and contains only the built-ins, matching a
// backend with no plugins service.
type ProviderCatalog struct {
	pluginProviders map[string]PluginProvider
}

// NewProviderCatalog builds a catalog from plugin-contributed providers.
// Built-in ids always win — a plugin declaring "github" or "gitlab" cannot
// shadow a built-in — and the first declaration of a duplicate plugin id
// wins. Ids are matched case-insensitively, matching the Git credential
// path's provider matching.
func NewProviderCatalog(pluginProviders []PluginProvider) *ProviderCatalog {
	c := &ProviderCatalog{pluginProviders: make(map[string]PluginProvider, len(pluginProviders))}
	for _, provider := range pluginProviders {
		id := normalizeProviderID(provider.ID)
		if id == "" || isBuiltInProviderID(id) {
			continue
		}
		if _, duplicate := c.pluginProviders[id]; duplicate {
			continue
		}
		c.pluginProviders[id] = PluginProvider{ID: id, PluginID: strings.TrimSpace(provider.PluginID)}
	}
	return c
}

// Entries lists every selectable provider: built-ins first, then
// plugin-contributed providers sorted by id.
func (c *ProviderCatalog) Entries() []CatalogEntry {
	entries := []CatalogEntry{{ID: ProviderGitHub}, {ID: ProviderGitLab}}
	if c == nil {
		return entries
	}
	pluginIDs := make([]string, 0, len(c.pluginProviders))
	for id := range c.pluginProviders {
		pluginIDs = append(pluginIDs, id)
	}
	sort.Strings(pluginIDs)
	for _, id := range pluginIDs {
		entries = append(entries, CatalogEntry{
			ID: id, PluginContributed: true, PluginID: c.pluginProviders[id].PluginID,
		})
	}
	return entries
}

// IsPluginProvider reports whether providerID is contributed by an installed,
// active plugin. Built-in providers are never plugin-contributed.
func (c *ProviderCatalog) IsPluginProvider(providerID string) bool {
	_, found := c.pluginProvider(providerID)
	return found
}

// PluginProvider returns the contributed provider declaration for
// providerID.
func (c *ProviderCatalog) PluginProvider(providerID string) (PluginProvider, bool) {
	return c.pluginProvider(providerID)
}

func (c *ProviderCatalog) pluginProvider(providerID string) (PluginProvider, bool) {
	if c == nil || c.pluginProviders == nil {
		return PluginProvider{}, false
	}
	provider, found := c.pluginProviders[normalizeProviderID(providerID)]
	return provider, found
}

func normalizeProviderID(providerID string) string {
	return strings.ToLower(strings.TrimSpace(providerID))
}

func isBuiltInProviderID(providerID string) bool {
	return providerID == ProviderGitHub || providerID == ProviderGitLab
}
