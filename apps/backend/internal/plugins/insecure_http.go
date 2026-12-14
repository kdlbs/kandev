package plugins

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/plugins/store"
)

// ErrPluginNotRepositoryProvider rejects transport policy mutations for a
// plugin that declares no repository_providers. The setting has no effect for
// such plugins, so enabling it would imply a capability the manifest lacks.
var ErrPluginNotRepositoryProvider = errors.New("plugin does not declare repository providers")

const insecureHTTPTransportScheme = "http"

// SetPluginAllowInsecureHTTP persists the instance administrator's opt-in for
// plain-HTTP repository transport on one installed plugin. Plugins that declare
// no repository providers are rejected; the policy is read only for active
// owners, so an inactive plugin's persisted choice takes effect when it becomes
// active again. Turning the opt-in off immediately revokes that plugin's active
// HTTP-scheme Git credential leases.
func (s *Service) SetPluginAllowInsecureHTTP(id string, allow bool) (*store.Record, error) {
	lock := s.lifecycleLocks.lockFor(id)
	lock.Lock()
	defer lock.Unlock()

	s.mu.Lock()
	s.recordPersistMu.Lock()
	prev, ok := s.registry.Get(id)
	if !ok {
		s.recordPersistMu.Unlock()
		s.mu.Unlock()
		return nil, store.ErrNotFound
	}
	if len(prev.RepositoryProviders) == 0 {
		s.recordPersistMu.Unlock()
		s.mu.Unlock()
		return nil, ErrPluginNotRepositoryProvider
	}
	candidate := *prev
	candidate.AllowInsecureHTTP = allow
	// Publish to the registry only after the durable write succeeds so a
	// concurrent clone or credential authorization cannot observe an opt-in
	// that will be rolled back on a failed save.
	if err := s.store.Save(&candidate); err != nil {
		s.recordPersistMu.Unlock()
		s.mu.Unlock()
		return nil, fmt.Errorf("plugins: persist insecure HTTP policy: %w", err)
	}
	s.registry.Add(&candidate)
	revoker := s.revokeGitCredentialProviderScheme
	providers := append([]string(nil), candidate.RepositoryProviders...)
	s.recordPersistMu.Unlock()
	s.mu.Unlock()

	if prev.AllowInsecureHTTP && !allow && revoker != nil {
		for _, provider := range providers {
			revoker(strings.TrimSpace(provider), insecureHTTPTransportScheme)
		}
	}
	return &candidate, nil
}

// AllowsInsecureHTTPForProvider reports the live policy for a manifest-owned
// repository provider. It is false when no active plugin owns the provider or
// when the owner has not opted in.
func (s *Service) AllowsInsecureHTTPForProvider(providerID string) bool {
	if s == nil || s.registry == nil {
		return false
	}
	provider := strings.TrimSpace(providerID)
	if provider == "" {
		return false
	}
	ownerID, found := s.registry.activeRepositoryProviderOwner(provider, "")
	if !found {
		return false
	}
	return s.AllowsInsecureHTTPForPlugin(ownerID)
}

// AllowsInsecureHTTPForPlugin reports whether an active installed plugin has
// opted in to plain-HTTP repository transport. Inactive and unknown plugins are
// always false.
func (s *Service) AllowsInsecureHTTPForPlugin(pluginID string) bool {
	if s == nil || s.registry == nil {
		return false
	}
	record, ok := s.registry.Get(strings.TrimSpace(pluginID))
	return ok && record != nil && record.Status == StatusActive && record.AllowInsecureHTTP
}
