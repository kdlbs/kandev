package promptsync

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	promptmodels "github.com/kandev/kandev/internal/prompts/models"
	promptservice "github.com/kandev/kandev/internal/prompts/service"
	promptstore "github.com/kandev/kandev/internal/prompts/store"
	"github.com/kandev/kandev/internal/reposync"
)

// fakePromptApplier records the desired state each apply receives.
type fakePromptApplier struct {
	mu     sync.Mutex
	input  promptservice.SyncApplyInput
	calls  int
	err    error
	result *promptservice.SyncApplyResult
}

func (f *fakePromptApplier) ApplySyncedPrompts(_ context.Context, input promptservice.SyncApplyInput) (*promptservice.SyncApplyResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.input = input
	if f.err != nil {
		return nil, f.err
	}
	if f.result != nil {
		return f.result, nil
	}
	return &promptservice.SyncApplyResult{}, nil
}

func (f *fakePromptApplier) ReleaseSyncedPrompts(context.Context, promptstore.ReleaseOptions) (int64, error) {
	return 0, nil
}

func (f *fakePromptApplier) UnresolvedPromptReferences(context.Context, []string) ([][]string, error) {
	return nil, nil
}

func (f *fakePromptApplier) ListPrompts(context.Context) ([]*promptmodels.Prompt, error) {
	return nil, nil
}

func (f *fakePromptApplier) SavePromptVersions(context.Context, string, promptservice.VersionSave) (*promptmodels.Prompt, error) {
	return nil, nil
}

func (f *fakePromptApplier) GetPromptByID(context.Context, string) (*promptmodels.Prompt, error) {
	return nil, nil
}

func newPluginTestService(t *testing.T, fetch reposync.PluginSourceFetch, applier PromptApplier) *Service {
	t.Helper()
	database := openTestDB(t)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	svc := NewService(newTestStore(t, database), nil, nil, applier, nil, log)
	svc.SetPluginProviderSource(func() []reposync.PluginProvider {
		return []reposync.PluginProvider{{ID: "azure_devops", PluginID: "kandev-plugin-azure-devops"}}
	})
	svc.SetPluginSourceFetch(fetch)
	return svc
}

func setPluginPromptConfig(t *testing.T, svc *Service) {
	t.Helper()
	_, err := svc.SetConfig(context.Background(), &SetConfigRequest{
		WorkspaceID: "ws-1",
		Provider:    "azure_devops",
		GitRemote:   "https://dev.azure.com/ptbcp/_git/prompts",
	})
	require.NoError(t, err)
}

// A plugin-provider sync fetches the source over Git in one atomic operation
// and applies the Markdown prompt files it contains. The fetcher receives the
// configured source coordinates.
func TestSyncPluginProviderFetchesViaGit(t *testing.T) {
	var got reposync.Source
	applier := &fakePromptApplier{}
	svc := newPluginTestService(t, func(_ context.Context, src reposync.Source) ([]reposync.SourceFile, error) {
		got = src
		return []reposync.SourceFile{
			{Path: DefaultPath + "/beta.md", Content: []byte("beta content")},
			{Path: DefaultPath + "/alpha.md", Content: []byte("alpha content")},
			{Path: DefaultPath + "/notes.txt", Content: []byte("ignore me")},
		}, nil
	}, applier)
	setPluginPromptConfig(t, svc)

	result, err := svc.Sync(context.Background())
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, "ws-1", got.WorkspaceID)
	assert.Equal(t, "azure_devops", got.Provider)
	assert.Equal(t, "https://dev.azure.com/ptbcp/_git/prompts", got.GitRemote)
	assert.Equal(t, DefaultPath, got.Path)
	require.Equal(t, 1, applier.calls)
	require.Len(t, applier.input.Desired, 2)
	assert.Equal(t, "alpha", applier.input.Desired[0].Name)
	assert.Equal(t, "beta", applier.input.Desired[1].Name)
}

// An oversized fetched file is reported like a provider size refusal: the
// sync succeeds and the file becomes a warning, not a hard failure.
func TestSyncPluginProviderTooLargeFileIsWarning(t *testing.T) {
	applier := &fakePromptApplier{}
	svc := newPluginTestService(t, func(context.Context, reposync.Source) ([]reposync.SourceFile, error) {
		return []reposync.SourceFile{
			{Path: DefaultPath + "/huge.md", TooLarge: true},
			{Path: DefaultPath + "/small.md", Content: []byte("small content")},
		}, nil
	}, applier)
	setPluginPromptConfig(t, svc)

	result, err := svc.Sync(context.Background())
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, 1, applier.calls)
	require.Len(t, applier.input.Desired, 1)
	assert.Equal(t, "small", applier.input.Desired[0].Name)
	var found bool
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "larger") {
			found = true
		}
	}
	assert.True(t, found, "expected an oversized-file warning, got %v", result.Warnings)
}

// A fetch failure is recorded on the config with the sanitized message and
// never applies anything.
func TestSyncPluginProviderFetchFailureIsRecorded(t *testing.T) {
	applier := &fakePromptApplier{}
	svc := newPluginTestService(t, func(context.Context, reposync.Source) ([]reposync.SourceFile, error) {
		return nil, errors.New("clone exploded")
	}, applier)
	setPluginPromptConfig(t, svc)

	_, err := svc.Sync(context.Background())
	require.Error(t, err)
	assert.Equal(t, 0, applier.calls)
	cfg, getErr := svc.GetConfig(context.Background())
	require.NoError(t, getErr)
	require.NotNil(t, cfg)
	assert.NotEmpty(t, cfg.LastError)
	assert.NotContains(t, cfg.LastError, "clone exploded")
}

// A stored plugin config without a wired fetcher fails with the
// provider-unavailable family instead of panicking or silently succeeding.
func TestSyncPluginProviderWithoutFetcherFailsActionably(t *testing.T) {
	applier := &fakePromptApplier{}
	svc := newPluginTestService(t, nil, applier)
	setPluginPromptConfig(t, svc)

	_, err := svc.Sync(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, reposync.ErrProviderUnavailable)
	assert.Equal(t, 0, applier.calls)
}

// The fetch keeps only immediate Markdown files, sorted by path, and maps
// the fetcher's size marker onto the file's tooLarge flag.
func TestFetchPluginFilesFiltersMarkdownAndSorts(t *testing.T) {
	applier := &fakePromptApplier{}
	svc := newPluginTestService(t, func(context.Context, reposync.Source) ([]reposync.SourceFile, error) {
		return []reposync.SourceFile{
			{Path: DefaultPath + "/z.md", Content: []byte("z")},
			{Path: DefaultPath + "/a.md", Content: []byte("a")},
			{Path: DefaultPath + "/readme.MD", Content: []byte("case-insensitive")},
			{Path: DefaultPath + "/notes.txt", Content: []byte("filtered")},
			{Path: DefaultPath + "/huge.md", TooLarge: true},
		}, nil
	}, applier)
	cfg := &Config{WorkspaceID: "ws-1", Provider: "azure_devops", GitRemote: "https://dev.azure.com/org/_git/prompts", Path: DefaultPath}

	files, err := svc.fetchPluginFiles(context.Background(), cfg)
	require.NoError(t, err)
	require.Len(t, files, 4)
	assert.Equal(t, DefaultPath+"/a.md", files[0].path)
	assert.Equal(t, DefaultPath+"/huge.md", files[1].path)
	assert.True(t, files[1].tooLarge)
	assert.Equal(t, DefaultPath+"/readme.MD", files[2].path)
	assert.Equal(t, DefaultPath+"/z.md", files[3].path)
}

// The pre-save check reads the candidate source through the plugin fetch
// path; the request's Git remote must reach the fetcher unchanged.
func TestCheckPluginProviderPassesGitRemoteToFetcher(t *testing.T) {
	var got reposync.Source
	applier := &fakePromptApplier{}
	svc := newPluginTestService(t, func(_ context.Context, src reposync.Source) ([]reposync.SourceFile, error) {
		got = src
		return []reposync.SourceFile{{Path: DefaultPath + "/alpha.md", Content: []byte("alpha")}}, nil
	}, applier)

	_, err := svc.Check(context.Background(), &SetConfigRequest{
		WorkspaceID: "ws-1",
		Provider:    "azure_devops",
		GitRemote:   "https://dev.azure.com/ptbcp/_git/prompts",
		Branch:      "main",
	})
	require.NoError(t, err)
	assert.Equal(t, "https://dev.azure.com/ptbcp/_git/prompts", got.GitRemote)
	assert.Equal(t, "ws-1", got.WorkspaceID)
	assert.Equal(t, "azure_devops", got.Provider)
}
