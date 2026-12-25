package backendapp

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/reposync"
	"github.com/kandev/kandev/internal/syncclone"
	"github.com/kdlbs/kandev/pluginsdk"
)

// syncPluginCredentialFinder finds the live remote of the active plugin that
// contributes a repository provider. found=false covers both "no active
// plugin declares the provider" and "declared but runtime not running":
// the system design maps both to the same actionable provider-unavailable
// failure. Satisfied by pluginCredentialServiceAdapter.
type syncPluginCredentialFinder interface {
	Provider(providerID string) (pluginID string, version string, remote pluginCredentialRemote, found bool)
}

// syncCredentialResolver resolves the transient Git credential for a
// plugin-contributed sync provider, scoped to the workspace: no task,
// session, or repository. The credential is returned for one fetch and is
// never cached, logged, or persisted — the plugin owns its connection and
// secret.
type syncCredentialResolver struct {
	finder syncPluginCredentialFinder
}

// Resolve implements syncclone.CredentialFunc: providerID and workspaceID
// identify the connection, host and path identify the repository within the
// configured remote.
func (r syncCredentialResolver) Resolve(
	ctx context.Context, providerID, workspaceID, host, path string,
) (string, string, error) {
	_, _, remote, found := r.finder.Provider(providerID)
	if !found || remote == nil {
		return "", "", reposync.ErrProviderUnavailable
	}
	response, err := remote.ResolveGitCredential(ctx, &pluginsdk.ResolveGitCredentialRequest{
		ProviderID: providerID, WorkspaceID: workspaceID, Host: host, Path: path,
	})
	if err != nil {
		return "", "", classifySyncCredentialError(err)
	}
	if response == nil || strings.TrimSpace(response.Secret) == "" {
		return "", "", reposync.ErrConnectionRequired
	}
	return response.Username, response.Secret, nil
}

// classifySyncCredentialError maps a failed plugin credential resolution to
// an actionable sync sentinel. The plugin is the sole owner of its
// connections and fails closed with a single error, so any non-transport
// failure means the workspace has no usable connection for the provider;
// an unreachable runtime is the provider-unavailable failure, and transient
// RPC failures stay transient so they do not misreport a missing connection.
func classifySyncCredentialError(err error) error {
	switch status.Code(err) {
	case codes.Unavailable:
		return fmt.Errorf("%w: plugin runtime is unreachable", reposync.ErrProviderUnavailable)
	case codes.DeadlineExceeded, codes.ResourceExhausted:
		return fmt.Errorf("plugin credential resolution timed out or was rate limited: %w", err)
	default:
		return fmt.Errorf("%w: %v", reposync.ErrConnectionRequired, err)
	}
}

// newSyncCredentialResolver returns the sync Git credential resolver for
// plugin-contributed providers, or nil when no plugins service is wired.
// The lookup is lazy: the registry and runtime are consulted per fetch, so
// plugin installs, activation changes, and runtime restarts take effect
// without a restart.
func newSyncCredentialResolver(pluginsSvc *plugins.Service) syncclone.CredentialFunc {
	if pluginsSvc == nil {
		return nil
	}
	resolver := syncCredentialResolver{finder: pluginCredentialServiceAdapter{service: pluginsSvc}}
	return resolver.Resolve
}
