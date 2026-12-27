package workflowsync

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/reposync"
)

func pluginFetchService(t *testing.T, fetch reposync.PluginSourceFetch) (*Service, *fakeApplier) {
	t.Helper()
	svc, applier := setupTestService(t, nil)
	svc.SetPluginProviderSource(func() []reposync.PluginProvider {
		return []reposync.PluginProvider{{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}}
	})
	svc.SetPluginSourceFetch(fetch)
	return svc, applier
}

func setPluginConfig(t *testing.T, svc *Service) {
	t.Helper()
	_, err := svc.SetConfigForWorkspace(context.Background(), "ws-1", &SetConfigRequest{
		Provider:  "azure_devops",
		GitRemote: "https://dev.azure.com/ptbcp/_git/flows",
	})
	require.NoError(t, err)
}

// A plugin-provider sync fetches the source over Git in one operation and
// applies the syncable definition files sorted by path. The fetcher receives
// the configured source coordinates.
func TestSyncPluginProviderFetchesViaGit(t *testing.T) {
	var got reposync.Source
	svc, applier := pluginFetchService(t, func(_ context.Context, src reposync.Source) ([]reposync.SourceFile, error) {
		got = src
		return []reposync.SourceFile{
			{Path: DefaultPath + "/b.yml", Content: []byte(validExportYAML)},
			{Path: DefaultPath + "/a.yml", Content: []byte(validExportYAML)},
			{Path: DefaultPath + "/notes.txt", Content: []byte("ignore me")},
		}, nil
	})
	setPluginConfig(t, svc)

	result, err := svc.SyncWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, "ws-1", got.WorkspaceID)
	assert.Equal(t, "azure_devops", got.Provider)
	assert.Equal(t, "https://dev.azure.com/ptbcp/_git/flows", got.GitRemote)
	assert.Equal(t, DefaultPath, got.Path)
	require.Len(t, applier.calls, 1)
	files := applier.calls[0]
	require.Len(t, files, 2)
	assert.Equal(t, DefaultPath+"/a.yml", files[0].Path)
	assert.Equal(t, DefaultPath+"/b.yml", files[1].Path)
}

// A fetch failure is recorded on the config with the sanitized message and
// never applies anything.
func TestSyncPluginProviderFetchFailureIsRecorded(t *testing.T) {
	svc, applier := pluginFetchService(t, func(context.Context, reposync.Source) ([]reposync.SourceFile, error) {
		return nil, errors.New("clone exploded")
	})
	setPluginConfig(t, svc)

	_, err := svc.SyncWorkspace(context.Background(), "ws-1")
	require.Error(t, err)
	assert.Empty(t, applier.calls)
	cfg, getErr := svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, getErr)
	require.NotNil(t, cfg)
	assert.NotEmpty(t, cfg.LastError)
	assert.NotContains(t, cfg.LastError, "clone exploded")
}

// An oversized fetched file fails the sync actionably instead of applying a
// truncated definition.
func TestSyncPluginProviderTooLargeFileFails(t *testing.T) {
	svc, applier := pluginFetchService(t, func(context.Context, reposync.Source) ([]reposync.SourceFile, error) {
		return []reposync.SourceFile{
			{Path: DefaultPath + "/huge.yml", TooLarge: true},
		}, nil
	})
	setPluginConfig(t, svc)

	_, err := svc.SyncWorkspace(context.Background(), "ws-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "too large")
	assert.Empty(t, applier.calls)
}

// A stored plugin config without a wired fetcher fails with the
// provider-unavailable family instead of panicking or silently succeeding.
func TestSyncPluginProviderWithoutFetcherFailsActionably(t *testing.T) {
	svc, applier := setupTestService(t, nil)
	svc.SetPluginProviderSource(func() []reposync.PluginProvider {
		return []reposync.PluginProvider{{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}}
	})
	setPluginConfig(t, svc)

	_, err := svc.SyncWorkspace(context.Background(), "ws-1")
	require.Error(t, err)
	assert.ErrorIs(t, err, reposync.ErrProviderUnavailable)
	assert.Empty(t, applier.calls)
}

// A plugin-contributed provider never binds the GitHub host boundary: its
// fetch goes over Git and must not fail on a workspace GitHub host mismatch.
func TestBindGitHubHostSkipsPluginProviders(t *testing.T) {
	svc, _ := pluginFetchService(t, nil)
	pluginCfg := &Config{Provider: "azure_devops"}
	assert.False(t, svc.bindsGitHubHost(pluginCfg))
	assert.True(t, svc.bindsGitHubHost(&Config{Provider: ProviderGitHub}))
	assert.False(t, svc.bindsGitHubHost(&Config{Provider: ProviderGitLab}))
	// An unknown provider keeps the built-in path (and its error path).
	assert.True(t, svc.bindsGitHubHost(&Config{Provider: "bitbucket"}))
}
