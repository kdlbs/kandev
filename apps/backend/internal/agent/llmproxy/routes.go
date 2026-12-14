// Package llmproxy implements the backend LLM credential broker and the
// server-defined provider route registry.
package llmproxy

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"
	"sync"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

var (
	// ErrDenied marks a tuple that is not authorized to receive credentials.
	ErrDenied = errors.New("llm proxy binding denied")
	// ErrAuthRequired marks an authoritative revocation or expiry.
	ErrAuthRequired = errors.New("llm proxy authentication required")
	// ErrUnavailable marks a retryable authorization or transport failure.
	ErrUnavailable = errors.New("llm proxy authorization unavailable")
	// ErrConflict marks a stale generation transition.
	ErrConflict = errors.New("llm proxy generation conflict")
)

// RegistryEntry describes one immutable upstream route.
type RegistryEntry struct {
	ID       string
	Provider llmproxy.Provider
	// UpstreamURL is the fixed HTTPS origin. Path is the base path.
	UpstreamURL string
	// AllowedAuthKinds is the closed set this route accepts. Empty means the
	// default kind only.
	AllowedAuthKinds []llmproxy.AuthKind
	DefaultAuthKind  llmproxy.AuthKind
	// AllowPrivateDestination permits an operator-pinned private address. It is
	// used by trusted gateway entries only.
	AllowPrivateDestination bool
	// PinnedAddresses are the exact destination IPs a private gateway entry
	// may reach. Empty permits only an IP-literal upstream host.
	PinnedAddresses []string
	// VersionPrefix is added to a versionless upstream request path exactly
	// once. An already versioned suffix is preserved unchanged.
	VersionPrefix string
}

// Route is a validated registry entry with parsed destination.
type Route struct {
	Entry    RegistryEntry
	Upstream *url.URL
}

// Registry owns the server-defined route table.
type Registry struct {
	mu     sync.RWMutex
	routes map[string]Route
}

// NewRegistry builds the immutable route registry. Built-in origins are
// fixed; gateway origins must be registered through this constructor or
// RegisterGateway before use.
func NewRegistry(entries []RegistryEntry, builtinOverrides map[string]string) (*Registry, error) {
	registry := &Registry{routes: make(map[string]Route)}
	for _, entry := range entries {
		if _, exists := registry.routes[entry.ID]; exists {
			return nil, fmt.Errorf("duplicate llm proxy route %q", entry.ID)
		}
		if override, ok := builtinOverrides[entry.ID]; ok {
			entry.UpstreamURL = override
		}
		route, err := validateEntry(entry)
		if err != nil {
			return nil, err
		}
		registry.routes[entry.ID] = route
	}
	return registry, nil
}

// NewBuiltinRegistry builds the built-in route families, including the fixed
// OpenCode provider aliases. Gateway routes must be added through
// RegisterGateway from the trusted server registry.
func NewBuiltinRegistry(builtinOverrides map[string]string) (*Registry, error) {
	entries := []RegistryEntry{
		{
			ID:               "/openai",
			Provider:         llmproxy.ProviderOpenAI,
			UpstreamURL:      "https://api.openai.com",
			AllowedAuthKinds: []llmproxy.AuthKind{llmproxy.AuthBearer},
			DefaultAuthKind:  llmproxy.AuthBearer,
			VersionPrefix:    "/v1",
		},
		{
			ID:               "/anthropic",
			Provider:         llmproxy.ProviderAnthropic,
			UpstreamURL:      "https://api.anthropic.com",
			AllowedAuthKinds: []llmproxy.AuthKind{llmproxy.AuthXAPIKey, llmproxy.AuthBearer},
			DefaultAuthKind:  llmproxy.AuthXAPIKey,
		},
		{
			ID:               "/gemini",
			Provider:         llmproxy.ProviderGemini,
			UpstreamURL:      "https://generativelanguage.googleapis.com",
			AllowedAuthKinds: []llmproxy.AuthKind{llmproxy.AuthGoogleAPIKey, llmproxy.AuthBearer},
			DefaultAuthKind:  llmproxy.AuthGoogleAPIKey,
		},
		{
			ID:               "/opencode/openai",
			Provider:         llmproxy.ProviderOpenAI,
			UpstreamURL:      "https://api.openai.com",
			AllowedAuthKinds: []llmproxy.AuthKind{llmproxy.AuthBearer},
			DefaultAuthKind:  llmproxy.AuthBearer,
			VersionPrefix:    "/v1",
		},
		{
			ID:               "/opencode/anthropic",
			Provider:         llmproxy.ProviderAnthropic,
			UpstreamURL:      "https://api.anthropic.com",
			AllowedAuthKinds: []llmproxy.AuthKind{llmproxy.AuthXAPIKey, llmproxy.AuthBearer},
			DefaultAuthKind:  llmproxy.AuthXAPIKey,
			VersionPrefix:    "/v1",
		},
	}
	registry, err := NewRegistry(entries, builtinOverrides)
	if err != nil {
		return &Registry{routes: map[string]Route{}}, err
	}
	return registry, nil
}

// RegisterGateway adds one operator-owned gateway entry.
func (r *Registry) RegisterGateway(entry RegistryEntry) error {
	if !strings.HasPrefix(entry.ID, "/gateway/") {
		return fmt.Errorf("gateway route %q must use /gateway/<id>", entry.ID)
	}
	if entry.Provider == "" {
		entry.Provider = llmproxy.ProviderGateway
	}
	if entry.Provider != llmproxy.ProviderGateway {
		return fmt.Errorf("gateway route %q must use the gateway provider", entry.ID)
	}
	route, err := validateEntry(entry)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.routes[entry.ID]; exists {
		return fmt.Errorf("duplicate llm proxy route %q", entry.ID)
	}
	r.routes[entry.ID] = route
	return nil
}

// Entries returns a detached, stable-order snapshot of the registered routes.
// Callers may mutate the returned slices without affecting the registry.
func (r *Registry) Entries() []RegistryEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entries := make([]RegistryEntry, 0, len(r.routes))
	for _, route := range r.routes {
		entry := route.Entry
		entry.AllowedAuthKinds = append([]llmproxy.AuthKind(nil), entry.AllowedAuthKinds...)
		entry.PinnedAddresses = append([]string(nil), entry.PinnedAddresses...)
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	return entries
}

func validateEntry(entry RegistryEntry) (Route, error) {
	if err := llmproxy.ValidateRouteID(entry.ID); err != nil {
		return Route{}, err
	}
	upstream, err := url.Parse(entry.UpstreamURL)
	if err != nil {
		return Route{}, fmt.Errorf("route %q: %w", entry.ID, err)
	}
	if upstream.Scheme != "https" || upstream.Host == "" {
		return Route{}, fmt.Errorf("route %q must use an absolute https origin", entry.ID)
	}
	if upstream.User != nil || upstream.RawQuery != "" || upstream.Fragment != "" {
		return Route{}, fmt.Errorf("route %q must not carry userinfo, query, or fragment", entry.ID)
	}
	if !entry.Provider.Valid() {
		return Route{}, fmt.Errorf("route %q has an unsupported provider", entry.ID)
	}
	var authErr error
	entry, authErr = normalizeAuthKinds(entry)
	if authErr != nil {
		return Route{}, authErr
	}
	if err := validatePinnedAddresses(entry); err != nil {
		return Route{}, err
	}
	if entry.VersionPrefix != "" {
		if !strings.HasPrefix(entry.VersionPrefix, "/") ||
			strings.ContainsAny(entry.VersionPrefix, "\\\x00\r\n") ||
			strings.Contains(entry.VersionPrefix, "..") {
			return Route{}, fmt.Errorf("route %q has an invalid version prefix", entry.ID)
		}
	}
	return Route{Entry: entry, Upstream: upstream}, nil
}

func normalizeAuthKinds(entry RegistryEntry) (RegistryEntry, error) {
	if entry.DefaultAuthKind == "" {
		entry.DefaultAuthKind = defaultAuthKind(entry.Provider)
	}
	if !entry.DefaultAuthKind.Valid() {
		return entry, fmt.Errorf("route %q has an unsupported default auth kind", entry.ID)
	}
	if len(entry.AllowedAuthKinds) == 0 {
		entry.AllowedAuthKinds = []llmproxy.AuthKind{entry.DefaultAuthKind}
	}
	allowed := make(map[llmproxy.AuthKind]struct{}, len(entry.AllowedAuthKinds))
	for _, kind := range entry.AllowedAuthKinds {
		if !kind.Valid() {
			return entry, fmt.Errorf("route %q has an unsupported auth kind", entry.ID)
		}
		allowed[kind] = struct{}{}
	}
	if _, ok := allowed[entry.DefaultAuthKind]; !ok {
		return entry, fmt.Errorf("route %q default auth kind is not allowed", entry.ID)
	}
	return entry, nil
}

func validatePinnedAddresses(entry RegistryEntry) error {
	for _, pinned := range entry.PinnedAddresses {
		if ip := net.ParseIP(pinned); ip == nil {
			return fmt.Errorf("route %q has an invalid pinned address", entry.ID)
		}
	}
	return nil
}

// Lookup resolves a route ID and selected auth kind. An empty kind selects
// the route default.
func (r *Registry) Lookup(routeID string, kind llmproxy.AuthKind) (Route, llmproxy.AuthKind, error) {
	r.mu.RLock()
	route, ok := r.routes[routeID]
	r.mu.RUnlock()
	if !ok {
		return Route{}, "", fmt.Errorf("%w: route %q is not registered", ErrDenied, routeID)
	}
	selected := kind
	if selected == "" {
		selected = route.Entry.DefaultAuthKind
	}
	if !selected.Valid() {
		return Route{}, "", fmt.Errorf("%w: unsupported auth kind", ErrDenied)
	}
	allowed := false
	for _, candidate := range route.Entry.AllowedAuthKinds {
		if candidate == selected {
			allowed = true
			break
		}
	}
	if !allowed {
		return Route{}, "", fmt.Errorf("%w: route %q does not allow auth kind %q", ErrDenied, routeID, selected)
	}
	return route, selected, nil
}

// LookupID resolves a route by ID without selecting an auth kind.
func (r *Registry) LookupID(routeID string) (Route, error) {
	route, _, err := r.Lookup(routeID, "")
	return route, err
}

// MatchPath returns the longest registered route that prefixes path.
func (r *Registry) MatchPath(path string) (Route, string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var best Route
	found := false
	for routeID, route := range r.routes {
		if path != routeID && !strings.HasPrefix(path, routeID+"/") {
			continue
		}
		if !found || len(routeID) > len(best.Entry.ID) {
			best = route
			found = true
		}
	}
	if !found {
		return Route{}, "", false
	}
	suffix := strings.TrimPrefix(path, best.Entry.ID)
	if suffix == "" {
		suffix = "/"
	}
	return best, suffix, true
}

func defaultAuthKind(provider llmproxy.Provider) llmproxy.AuthKind {
	switch provider {
	case llmproxy.ProviderAnthropic:
		return llmproxy.AuthXAPIKey
	case llmproxy.ProviderGemini:
		return llmproxy.AuthGoogleAPIKey
	default:
		return llmproxy.AuthBearer
	}
}
