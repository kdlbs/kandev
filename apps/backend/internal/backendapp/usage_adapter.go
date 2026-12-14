package backendapp

import (
	"context"
	"os"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/credentials/hostusage"
	agentregistry "github.com/kdlbs/kandev/apps/backend/internal/agent/registry"
	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	agentusage "github.com/kdlbs/kandev/apps/backend/internal/agent/usage"
)

// usageHostCredentials is the backend host-account surface the quota adapter
// injects into provider clients. It exposes access-only resolvers plus the
// stable credential-source paths used as cache identities.
type usageHostCredentials interface {
	hostusage.ClaudeResolver
	hostusage.CodexResolver
	ClaudeCredentialsPath() string
	CodexAuthPath() string
}

// usageProviderAdapter implements officeagents.UsageProvider by:
//  1. Looking up the agent profile by ID from the settings store.
//  2. Looking up the agent type from the registry to get its billing type.
//  3. Delegating to the UsageService with the appropriate client registered.
type usageProviderAdapter struct {
	svc            *agentusage.UsageService
	settingsStore  settingsstore.Repository
	agentRegistry  *agentregistry.Registry
	proxyResolver  usageProxyResolver
	hostUsage      usageHostCredentials
	claudeUsageURL string
	codexUsageURL  string
}

// usageAdapterOption customizes production wiring for focused fixtures.
type usageAdapterOption func(*usageProviderAdapter)

// GetUsage implements officeagents.UsageProvider.
func (a *usageProviderAdapter) GetUsage(ctx context.Context, profileID string) (*agentusage.ProviderUsage, error) {
	profile, err := a.settingsStore.GetAgentProfile(ctx, profileID)
	if err != nil || profile == nil {
		return nil, nil //nolint:nilerr // profile missing or settings unavailable — fail-open
	}
	ag, ok := a.agentRegistry.Get(profile.AgentID)
	if !ok {
		return nil, nil
	}
	if a.proxyResolver != nil {
		if client, cacheKey, ok := a.proxyResolver.Resolve(profile); ok {
			a.svc.Register(profileID, client, cacheKey)
			return a.svc.GetUsage(ctx, profileID)
		}
	}
	if ag.BillingType() != agentusage.BillingTypeSubscription {
		return nil, nil
	}
	// Ensure client is registered for this profile.
	a.ensureRegistered(profileID, profile.AgentID)
	return a.svc.GetUsage(ctx, profileID)
}

// ensureRegistered creates and registers a usage client for the profile if not
// already registered. The host-usage adapter owns the credential files; the
// clients and their cache keys never carry credential values.
func (a *usageProviderAdapter) ensureRegistered(profileID, agentName string) {
	if a.hostUsage == nil {
		return
	}
	// The cache key stays the provider plus the credential-source path, so
	// profiles that share one host login share a cache entry and its backoff.
	switch agentName {
	case claudeACPAgentID:
		client := agentusage.NewClaudeUsageClient(agentusage.ClaudeUsageClientOptions{
			Credentials: a.hostUsage,
			Endpoint:    a.claudeUsageURL,
		})
		key := agentusage.CacheKey("anthropic", a.hostUsage.ClaudeCredentialsPath())
		a.svc.Register(profileID, client, key)
	case "codex-acp":
		// The path matches codex_acp.go's SourceFiles / Runtime mounts —
		// the real Codex CLI persists OAuth tokens at ~/.codex/auth.json,
		// not the earlier XDG-style ~/.config/codex/ guess.
		client := agentusage.NewCodexUsageClient(agentusage.CodexUsageClientOptions{
			Credentials: a.hostUsage,
			Endpoint:    a.codexUsageURL,
		})
		key := agentusage.CacheKey("openai", a.hostUsage.CodexAuthPath())
		a.svc.Register(profileID, client, key)
	}
}

// newUsageProviderAdapter creates an adapter and returns it. Production calls
// use the backend process home; focused fixtures may inject an adapter bound to
// a temporary host home and local provider endpoints.
func newUsageProviderAdapter(
	settingsStore settingsstore.Repository,
	agentRegistry *agentregistry.Registry,
	options ...usageAdapterOption,
) *usageProviderAdapter {
	adapter := &usageProviderAdapter{
		svc:           agentusage.NewUsageService(),
		settingsStore: settingsStore,
		agentRegistry: agentRegistry,
		proxyResolver: defaultUsageProxyResolver(),
	}
	for _, option := range options {
		option(adapter)
	}
	if adapter.hostUsage == nil {
		if home, err := os.UserHomeDir(); err == nil {
			adapter.hostUsage = hostusage.New(home)
		}
	}
	return adapter
}
