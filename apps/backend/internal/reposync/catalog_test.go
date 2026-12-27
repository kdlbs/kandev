package reposync

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProviderCatalogEntriesMergeBuiltInsAndPluginProviders(t *testing.T) {
	catalog := NewProviderCatalog([]PluginProvider{
		{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"},
	})
	entries := catalog.Entries()
	require.Len(t, entries, 3)
	assert.Equal(t, CatalogEntry{ID: ProviderGitHub}, entries[0])
	assert.Equal(t, CatalogEntry{ID: ProviderGitLab}, entries[1])
	assert.Equal(t, CatalogEntry{
		ID: "azure_devops", PluginContributed: true, PluginID: "kandev-plugin-azure-devops",
	}, entries[2])
}

// A catalog without plugin contributions (nil, or no plugins) still lists the
// built-ins, so a backend with no plugins service behaves as before.
func TestProviderCatalogWithoutPluginsListsBuiltIns(t *testing.T) {
	for name, catalog := range map[string]*ProviderCatalog{
		"nil":       nil,
		"empty":     NewProviderCatalog(nil),
		"no source": NewProviderCatalog([]PluginProvider{{ID: "  ", PluginID: "p"}}),
	} {
		t.Run(name, func(t *testing.T) {
			entries := catalog.Entries()
			require.Len(t, entries, 2)
			assert.Equal(t, ProviderGitHub, entries[0].ID)
			assert.Equal(t, ProviderGitLab, entries[1].ID)
			assert.False(t, entries[0].PluginContributed)
			assert.False(t, entries[1].PluginContributed)
		})
	}
}

// Built-in ids always win: a plugin declaring "github" cannot shadow the
// built-in provider.
func TestProviderCatalogBuiltInIDsWin(t *testing.T) {
	catalog := NewProviderCatalog([]PluginProvider{
		{ID: "github", PluginID: "shadow"},
		{ID: "azure_devops", PluginID: "azure"},
	})
	assert.False(t, catalog.IsPluginProvider(ProviderGitHub))
	assert.True(t, catalog.IsPluginProvider("azure_devops"))
	assert.Len(t, catalog.Entries(), 3)
}

// The first declaration of a duplicate plugin id wins, so the catalog is
// deterministic when two plugins claim the same provider.
func TestProviderCatalogDuplicateIDsFirstWins(t *testing.T) {
	catalog := NewProviderCatalog([]PluginProvider{
		{ID: "azure_devops", PluginID: "first"},
		{ID: "azure_devops", PluginID: "second"},
	})
	provider, found := catalog.PluginProvider("azure_devops")
	require.True(t, found)
	assert.Equal(t, "first", provider.PluginID)
}

func TestProviderCatalogLookupIsCaseInsensitive(t *testing.T) {
	catalog := NewProviderCatalog([]PluginProvider{{ID: "azure_devops", PluginID: "azure"}})
	assert.True(t, catalog.IsPluginProvider(" Azure_DevOps "))
	provider, found := catalog.PluginProvider("AZURE_DEVOPS")
	require.True(t, found)
	assert.Equal(t, "azure_devops", provider.ID)
	assert.False(t, catalog.IsPluginProvider(ProviderGitHub))
	assert.False(t, catalog.IsPluginProvider("bitbucket"))
}

func TestTargetNormalizePluginProviderStoresGitRemote(t *testing.T) {
	catalog := NewProviderCatalog([]PluginProvider{{ID: "azure_devops", PluginID: "azure"}})
	target := Target{
		Provider: "Azure_DevOps", GitHubHost: "github.enterprise",
		GitRemote: " https://dev.azure.com/ptbcp/_git/repo ",
	}
	require.NoError(t, target.Normalize(".kandev/workflows", errTestInvalid, catalog))
	assert.Equal(t, "azure_devops", target.Provider)
	assert.Equal(t, "https://dev.azure.com/ptbcp/_git/repo", target.GitRemote)
	assert.Empty(t, target.GitHubHost)
	assert.Empty(t, target.RepoOwner)
	assert.Empty(t, target.RepoName)
	assert.Empty(t, target.ProjectPath)
	// Shared defaults still apply regardless of provider.
	assert.Equal(t, DefaultBranch, target.Branch)
	assert.Equal(t, ".kandev/workflows", target.Path)
	assert.Equal(t, DefaultIntervalSeconds, target.IntervalSeconds)
}

func TestTargetNormalizePluginProviderValidation(t *testing.T) {
	catalog := NewProviderCatalog([]PluginProvider{{ID: "azure_devops", PluginID: "azure"}})
	cases := map[string]*Target{
		"missing git_remote":      {Provider: "azure_devops"},
		"whitespace remote":       {Provider: "azure_devops", GitRemote: "https://dev.azure.com/my org/_git/repo"},
		"project_path set":        {Provider: "azure_devops", GitRemote: "https://example.invalid/repo", ProjectPath: "a/b"},
		"repo_owner set":          {Provider: "azure_devops", GitRemote: "https://example.invalid/repo", RepoOwner: "acme"},
		"repo_name set":           {Provider: "azure_devops", GitRemote: "https://example.invalid/repo", RepoName: "repo"},
		"provider not in catalog": {Provider: "bitbucket", GitRemote: "https://example.invalid/repo"},
	}
	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			err := target.Normalize(".kandev/workflows", errTestInvalid, catalog)
			require.Error(t, err)
			assert.ErrorIs(t, err, errTestInvalid)
		})
	}
}

// Without the contributing plugin in the catalog, the provider is not a valid
// sync source: the config must fail actionably instead of being accepted.
func TestTargetNormalizePluginProviderRejectedWithoutCatalog(t *testing.T) {
	target := Target{Provider: "azure_devops", GitRemote: "https://dev.azure.com/ptbcp/_git/repo"}
	err := target.Normalize(".kandev/workflows", errTestInvalid, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, errTestInvalid)
	assert.Contains(t, err.Error(), "plugin")
}

// Built-in providers keep their coordinate fields and reject the plugin
// provider's Git remote.
func TestTargetNormalizeBuiltInProvidersRejectGitRemote(t *testing.T) {
	catalog := NewProviderCatalog([]PluginProvider{{ID: "azure_devops", PluginID: "azure"}})
	github := Target{Provider: ProviderGitHub, RepoOwner: "acme", RepoName: "flows", GitRemote: "https://example.invalid/repo"}
	assert.ErrorIs(t, github.Normalize(".kandev/workflows", errTestInvalid, catalog), errTestInvalid)
	gitlab := Target{Provider: ProviderGitLab, ProjectPath: "acme/team/project", GitRemote: "https://example.invalid/repo"}
	assert.ErrorIs(t, gitlab.Normalize(".kandev/workflows", errTestInvalid, catalog), errTestInvalid)
}
