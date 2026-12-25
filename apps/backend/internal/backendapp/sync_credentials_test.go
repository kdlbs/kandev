package backendapp

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/manifest"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
	"github.com/kandev/kandev/internal/reposync"
	"github.com/kdlbs/kandev/pluginsdk"
)

type fakeSyncCredentialRemote struct {
	response *pluginsdk.ResolveGitCredentialResponse
	err      error
	request  *pluginsdk.ResolveGitCredentialRequest
}

func (f *fakeSyncCredentialRemote) ResolveGitCredential(
	_ context.Context, req *pluginsdk.ResolveGitCredentialRequest,
) (*pluginsdk.ResolveGitCredentialResponse, error) {
	f.request = req
	return f.response, f.err
}

type fakeSyncFinder struct {
	remote pluginCredentialRemote
	found  bool
}

func (f fakeSyncFinder) Provider(string) (string, string, pluginCredentialRemote, bool) {
	if !f.found {
		return "", "", nil, false
	}
	return "kandev-plugin-azure-devops", "0.2.1", f.remote, true
}

// workspace-resolve: a valid workspace connection returns a transient
// credential scoped to the workspace — ProviderID and WorkspaceID set, task,
// session, and repository scope empty. The resolver has no storage, so the
// credential is returned for one fetch and nowhere else.
func TestSyncCredentialResolveWorkspaceScoped(t *testing.T) {
	remote := &fakeSyncCredentialRemote{
		response: &pluginsdk.ResolveGitCredentialResponse{Username: "kandev", Secret: "pat-secret"},
	}
	resolver := syncCredentialResolver{finder: fakeSyncFinder{remote: remote, found: true}}

	username, password, err := resolver.Resolve(context.Background(), "azure_devops", "ws-1", "dev.azure.com", "/org/_git/repo")
	require.NoError(t, err)
	assert.Equal(t, "kandev", username)
	assert.Equal(t, "pat-secret", password)
	require.NotNil(t, remote.request)
	assert.Equal(t, "azure_devops", remote.request.ProviderID)
	assert.Equal(t, "ws-1", remote.request.WorkspaceID)
	assert.Empty(t, remote.request.TaskID)
	assert.Empty(t, remote.request.SessionID)
	assert.Empty(t, remote.request.RepositoryID)
	assert.Equal(t, "dev.azure.com", remote.request.Host)
	assert.Equal(t, "/org/_git/repo", remote.request.Path)
}

// no-connection: the plugin fails closed with credential-unavailable, so the
// fetch fails with the actionable connect-the-provider sentinel.
func TestSyncCredentialNoConnectionIsActionable(t *testing.T) {
	remote := &fakeSyncCredentialRemote{err: errors.New("Azure DevOps Git credential unavailable")}
	resolver := syncCredentialResolver{finder: fakeSyncFinder{remote: remote, found: true}}

	_, _, err := resolver.Resolve(context.Background(), "azure_devops", "ws-1", "dev.azure.com", "/org/_git/repo")
	assert.ErrorIs(t, err, reposync.ErrConnectionRequired)
	assert.Equal(t, reposync.ErrConnectionRequired.Error(), reposync.SafeErrorMessage(err, "generic"))
}

// runtime-down: the plugin is active in the registry but its runtime is not
// running. The production enumeration path (registry + runtime) must fail
// with the provider-unavailable sentinel — no panic, no fallback.
func TestSyncCredentialRuntimeDownIsActionable(t *testing.T) {
	registry := plugins.NewRegistry()
	registry.Add(&pluginstore.Record{
		Manifest: manifest.Manifest{ID: "kandev-plugin-azure-devops", RepositoryProviders: []string{"azure_devops"}},
		Status:   plugins.StatusActive,
	})
	svc := plugins.NewService(pluginstore.NewFSStore(t.TempDir()), registry, nil, logger.Default())
	svc.SetRuntime(stoppedSyncRuntime{})

	resolve := newSyncCredentialResolver(svc)
	require.NotNil(t, resolve)
	_, _, err := resolve(context.Background(), "azure_devops", "ws-1", "dev.azure.com", "/org/_git/repo")
	assert.ErrorIs(t, err, reposync.ErrProviderUnavailable)
}

// A plugin that is not installed or not active resolves to the same
// provider-unavailable sentinel; an unreachable runtime mid-call (gRPC
// Unavailable) also maps there.
func TestSyncCredentialMissingPluginAndUnreachableRuntime(t *testing.T) {
	resolver := syncCredentialResolver{finder: fakeSyncFinder{found: false}}
	_, _, err := resolver.Resolve(context.Background(), "azure_devops", "ws-1", "dev.azure.com", "/org/_git/repo")
	assert.ErrorIs(t, err, reposync.ErrProviderUnavailable)

	remote := &fakeSyncCredentialRemote{err: status.Error(codes.Unavailable, "plugin process is down")}
	running := syncCredentialResolver{finder: fakeSyncFinder{remote: remote, found: true}}
	_, _, err = running.Resolve(context.Background(), "azure_devops", "ws-1", "dev.azure.com", "/org/_git/repo")
	assert.ErrorIs(t, err, reposync.ErrProviderUnavailable)
}

// An empty response or missing secret is a missing connection, not a
// credential to hand to Git. A blank username is allowed because
// repoclone.ConfigureGitAuthCommand supplies the x-access-token fallback.
func TestSyncCredentialEmptyResponseIsConnectionRequired(t *testing.T) {
	responses := []*pluginsdk.ResolveGitCredentialResponse{
		nil,
		{Username: "kandev", Secret: ""},
		{Username: "kandev", Secret: "   "},
	}
	for _, response := range responses {
		remote := &fakeSyncCredentialRemote{response: response}
		resolver := syncCredentialResolver{finder: fakeSyncFinder{remote: remote, found: true}}
		_, _, err := resolver.Resolve(context.Background(), "azure_devops", "ws-1", "dev.azure.com", "/org/_git/repo")
		assert.ErrorIs(t, err, reposync.ErrConnectionRequired)
	}

	remote := &fakeSyncCredentialRemote{response: &pluginsdk.ResolveGitCredentialResponse{Secret: "pat-only"}}
	resolver := syncCredentialResolver{finder: fakeSyncFinder{remote: remote, found: true}}
	username, secret, err := resolver.Resolve(context.Background(), "azure_devops", "ws-1", "dev.azure.com", "/org/_git/repo")
	require.NoError(t, err)
	assert.Empty(t, username)
	assert.Equal(t, "pat-only", secret)
}

func TestSyncCredentialTransientRPCErrorsAreNotConnectionRequired(t *testing.T) {
	for _, code := range []codes.Code{codes.DeadlineExceeded, codes.ResourceExhausted} {
		remote := &fakeSyncCredentialRemote{err: status.Error(code, "temporary")}
		resolver := syncCredentialResolver{finder: fakeSyncFinder{remote: remote, found: true}}
		_, _, err := resolver.Resolve(context.Background(), "azure_devops", "ws-1", "dev.azure.com", "/org/_git/repo")
		require.Error(t, err)
		assert.NotErrorIs(t, err, reposync.ErrConnectionRequired)
		assert.NotErrorIs(t, err, reposync.ErrProviderUnavailable)
	}
}

// stoppedSyncRuntime is a PluginRuntime whose every plugin is stopped: Get
// never reports a live remote.
type stoppedSyncRuntime struct{}

func (stoppedSyncRuntime) Start(context.Context, *pluginstore.Record, func(string) pluginsdk.Host) error {
	return nil
}
func (stoppedSyncRuntime) Stop(string)                                {}
func (stoppedSyncRuntime) Get(string) (*pluginsdk.RemotePlugin, bool) { return nil, false }
func (stoppedSyncRuntime) Ping(string) error                          { return nil }
func (stoppedSyncRuntime) Running(string) bool                        { return false }
func (stoppedSyncRuntime) RestartCount(string) int                    { return 0 }
func (stoppedSyncRuntime) StopAll()                                   {}
