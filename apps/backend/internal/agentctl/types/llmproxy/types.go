// Package llmproxy defines the wire contract shared by the backend LLM
// credential broker and the agentctl loopback proxy.
package llmproxy

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Capability is advertised by an agentctl build that implements the offline
// LLM proxy contract.
const Capability = "llm_proxy.v1"

// AdapterCapability is advertised by an agentctl build that can render typed
// provider adapters inside the child process.
const AdapterCapability = "llm_proxy_agent_adapters.v1"

// AdapterID is the closed set of supported agent-side proxy renderers.
type AdapterID string

const (
	AdapterCodexACP      AdapterID = "codex_acp"
	AdapterCodexAppServe AdapterID = "codex_app_server"
	AdapterClaude        AdapterID = "claude"
	AdapterOpenCode      AdapterID = "opencode"
	AdapterOMP           AdapterID = "omp"
)

// Valid reports whether the adapter is part of the closed contract.
func (a AdapterID) Valid() bool {
	switch a {
	case AdapterCodexACP, AdapterCodexAppServe, AdapterClaude, AdapterOpenCode, AdapterOMP:
		return true
	default:
		return false
	}
}

// TunnelSubprotocol is the WebSocket subprotocol used by the opt-in Mode A2
// control tunnel.
const TunnelSubprotocol = "llm_proxy.v1"

// Modes supported by the proxy. A1 and A1-static egress directly from
// agentctl; A2 streams through the authenticated control channel.
type Mode string

const (
	ModeA1       Mode = "a1"
	ModeA1Static Mode = "a1_static"
	ModeA2       Mode = "a2"
)

// Valid reports whether the mode is part of the closed contract.
func (m Mode) Valid() bool {
	switch m {
	case ModeA1, ModeA1Static, ModeA2:
		return true
	default:
		return false
	}
}

// Direct reports whether the mode egresses from the helper itself.
func (m Mode) Direct() bool {
	return m == ModeA1 || m == ModeA1Static
}

// Provider is the bounded metric and routing label for an upstream.
type Provider string

const (
	ProviderOpenAI    Provider = "openai"
	ProviderAnthropic Provider = "anthropic"
	ProviderGemini    Provider = "gemini"
	ProviderGateway   Provider = "gateway"
	ProviderUnknown   Provider = "unknown"
)

// Valid reports whether the provider is part of the closed label set.
func (p Provider) Valid() bool {
	switch p {
	case ProviderOpenAI, ProviderAnthropic, ProviderGemini, ProviderGateway:
		return true
	default:
		return false
	}
}

// AuthKind selects the upstream credential header. An empty value uses the
// route default.
type AuthKind string

const (
	AuthBearer       AuthKind = "authorization_bearer"
	AuthXAPIKey      AuthKind = "x_api_key"
	AuthGoogleAPIKey AuthKind = "x_goog_api_key"
)

// Valid reports whether the auth kind is part of the closed contract.
func (a AuthKind) Valid() bool {
	switch a {
	case AuthBearer, AuthXAPIKey, AuthGoogleAPIKey:
		return true
	default:
		return false
	}
}

// HeaderName returns the HTTP header written for this auth kind.
func (a AuthKind) HeaderName() string {
	switch a {
	case AuthBearer:
		return "Authorization"
	case AuthXAPIKey:
		return "X-Api-Key"
	case AuthGoogleAPIKey:
		return "X-Goog-Api-Key"
	default:
		return ""
	}
}

// FormatValue returns the wire value for this auth kind. Bearer values include
// the scheme; provider key headers use the bare secret.
func (a AuthKind) FormatValue(secret string) string {
	if a == AuthBearer {
		return "Bearer " + secret
	}
	return secret
}

// Owner identifies the exact backend execution bound to a proxy snapshot.
type Owner struct {
	SessionID         string `json:"session_id"`
	ExecutionID       string `json:"execution_id"`
	HarnessGeneration uint64 `json:"harness_generation"`
}

// Validate rejects an incomplete owner tuple.
func (o Owner) Validate() error {
	if strings.TrimSpace(o.SessionID) == "" {
		return errors.New("session_id is required")
	}
	if strings.TrimSpace(o.ExecutionID) == "" {
		return errors.New("execution_id is required")
	}
	if o.HarnessGeneration == 0 {
		return errors.New("harness_generation is required")
	}
	return nil
}

// Equal reports whether two owner tuples are identical.
func (o Owner) Equal(other Owner) bool {
	return o == other
}

// Route is one authorized route in a binding. UpstreamURL is populated only
// for direct delivery and never returned by status reads.
type Route struct {
	ID          string   `json:"id"`
	Provider    Provider `json:"provider"`
	AuthKind    AuthKind `json:"auth_kind,omitempty"`
	UpstreamURL string   `json:"upstream_url,omitempty"`
	// VersionPrefix is the server route's version path. It is applied once to
	// a versionless request and is never caller-controlled.
	VersionPrefix string `json:"version_prefix,omitempty"`
	// AllowPrivateDestination is set only by trusted gateway registry entries
	// that pin a private address.
	AllowPrivateDestination bool     `json:"allow_private_destination,omitempty"`
	PinnedAddresses         []string `json:"pinned_addresses,omitempty"`
}

// Validate checks the closed fields of a route. It does not validate the
// server-owned upstream origin.
func (r Route) Validate() error {
	if err := ValidateRouteID(r.ID); err != nil {
		return err
	}
	if !r.Provider.Valid() {
		return fmt.Errorf("unsupported provider %q", r.Provider)
	}
	if r.AuthKind != "" && !r.AuthKind.Valid() {
		return fmt.Errorf("unsupported auth kind %q", r.AuthKind)
	}
	if r.VersionPrefix != "" {
		if !strings.HasPrefix(r.VersionPrefix, "/") || strings.Contains(r.VersionPrefix, "..") ||
			strings.ContainsAny(r.VersionPrefix, "\\\x00\r\n") {
			return fmt.Errorf("unsupported version prefix %q", r.VersionPrefix)
		}
	}
	for _, pinned := range r.PinnedAddresses {
		if net.ParseIP(pinned) == nil {
			return fmt.Errorf("invalid pinned address %q", pinned)
		}
	}
	return nil
}

// RouteStatus is the non-secret status projection of a route.
type RouteStatus struct {
	ID       string   `json:"id"`
	Provider Provider `json:"provider"`
	AuthKind AuthKind `json:"auth_kind,omitempty"`
}

// CredentialRef points at an authorized credential source. Only references
// cross the launch wire; credential material is resolved by the backend broker.
// HandleID selects an admin-bound workspace secret-use handle and is valid only
// with Mode A2.
type CredentialRef struct {
	RouteID     string `json:"route_id"`
	SecretID    string `json:"secret_id,omitempty"`
	TokenID     string `json:"token_id,omitempty"`
	HandleID    string `json:"handle_id,omitempty"`
	WorkspaceID string `json:"workspace_id,omitempty"`
}

// HasHandle reports whether the reference uses a protected secret-use handle.
func (r CredentialRef) HasHandle() bool { return strings.TrimSpace(r.HandleID) != "" }

// Validate checks that exactly one credential source is selected.
func (r CredentialRef) Validate() error {
	sources := 0
	for _, value := range []string{r.SecretID, r.TokenID, r.HandleID} {
		if strings.TrimSpace(value) != "" {
			sources++
		}
	}
	if sources != 1 {
		return fmt.Errorf("credential reference for route %q must select exactly one source", r.RouteID)
	}
	if r.HasHandle() && strings.TrimSpace(r.WorkspaceID) == "" {
		return fmt.Errorf("credential handle for route %q requires a workspace", r.RouteID)
	}
	if !r.HasHandle() && strings.TrimSpace(r.WorkspaceID) != "" {
		return fmt.Errorf("workspace is only valid with a credential handle")
	}
	return nil
}

// Credential is RAM-held material for one route. ExpiresAt is set for
// short-lived Mode A1 tokens; static keys omit it.
type Credential struct {
	Value     string     `json:"value"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// RouteCredential pairs a route with its RAM-held credential material.
type RouteCredential struct {
	Route      Route      `json:"route"`
	Credential Credential `json:"credential"`
}

// Binding is the full snapshot installed on an agentctl instance.
type Binding struct {
	Mode        Mode              `json:"mode"`
	Owner       Owner             `json:"owner"`
	Generation  uint64            `json:"credential_generation"`
	Routes      []Route           `json:"routes,omitempty"`
	Credentials []RouteCredential `json:"credentials,omitempty"`
}

// Validate enforces mode, owner, generation, and credential shape.
func (b Binding) Validate() error {
	if !b.Mode.Valid() {
		return fmt.Errorf("unsupported delivery mode %q", b.Mode)
	}
	if err := b.Owner.Validate(); err != nil {
		return err
	}
	if b.Generation == 0 {
		return errors.New("credential_generation is required")
	}
	routeByID, err := validateBindingRoutes(b.Mode, b.Routes)
	if err != nil {
		return err
	}
	if err := validateBindingCredentials(b.Mode, b.Credentials, routeByID); err != nil {
		return err
	}
	if b.Mode.Direct() && len(b.Credentials) != len(b.Routes) {
		return errors.New("every direct route requires one credential")
	}
	if b.Mode == ModeA2 && len(b.Credentials) != 0 {
		return errors.New("mode a2 must not carry credential material")
	}
	return nil
}

func validateBindingRoutes(mode Mode, routes []Route) (map[string]Route, error) {
	routeByID := make(map[string]Route, len(routes))
	for _, route := range routes {
		if err := route.Validate(); err != nil {
			return nil, err
		}
		if _, exists := routeByID[route.ID]; exists {
			return nil, fmt.Errorf("duplicate route %q", route.ID)
		}
		if mode.Direct() {
			if err := validateUpstreamURL(route.UpstreamURL); err != nil {
				return nil, err
			}
		}
		routeByID[route.ID] = route
	}
	return routeByID, nil
}

func validateBindingCredentials(mode Mode, credentials []RouteCredential, routes map[string]Route) error {
	credentialIDs := make(map[string]struct{}, len(credentials))
	for _, rc := range credentials {
		if err := validateRouteCredential(mode, rc); err != nil {
			return err
		}
		if _, exists := credentialIDs[rc.Route.ID]; exists {
			return fmt.Errorf("duplicate credential route %q", rc.Route.ID)
		}
		credentialIDs[rc.Route.ID] = struct{}{}
		route, exists := routes[rc.Route.ID]
		if !exists || !sameRouteShape(route, rc.Route) {
			return fmt.Errorf("credential route %q does not match an authorized route", rc.Route.ID)
		}
	}
	return nil
}

func sameRouteShape(left, right Route) bool {
	return left.ID == right.ID &&
		left.Provider == right.Provider &&
		left.AuthKind == right.AuthKind &&
		left.UpstreamURL == right.UpstreamURL &&
		left.VersionPrefix == right.VersionPrefix &&
		left.AllowPrivateDestination == right.AllowPrivateDestination &&
		slices.Equal(left.PinnedAddresses, right.PinnedAddresses)
}

func validateUpstreamURL(raw string) error {
	upstream, err := url.Parse(raw)
	if err != nil || upstream.Scheme != "https" || upstream.Host == "" || upstream.User != nil {
		return errors.New("direct route requires an absolute https upstream url")
	}
	return nil
}

func validateRouteCredential(mode Mode, rc RouteCredential) error {
	if err := rc.Route.Validate(); err != nil {
		return err
	}
	if rc.Credential.Value == "" {
		return errors.New("credential value is required")
	}
	if mode == ModeA1 && rc.Credential.ExpiresAt == nil {
		return errors.New("mode a1 requires a credential expiry")
	}
	if !mode.Direct() {
		return errors.New("credential material is not accepted for mode a2")
	}
	return validateUpstreamURL(rc.Route.UpstreamURL)
}

// InstallRequest is a compare-and-swap install of a binding snapshot.
// ExpectedGeneration must match the currently installed generation; zero means
// no generation is currently installed.
type InstallRequest struct {
	ExpectedGeneration uint64  `json:"expected_generation"`
	Binding            Binding `json:"binding"`
}

// RevokeRequest advances the revocation marker for the exact owner. The new
// generation must be greater than every installed or previously revoked
// generation for that owner.
type RevokeRequest struct {
	Owner      Owner  `json:"owner"`
	Generation uint64 `json:"generation"`
}

// BindingStatus is the non-secret result of an install, revoke, or probe.
type BindingStatus struct {
	Installed   bool          `json:"installed"`
	Mode        Mode          `json:"mode,omitempty"`
	Owner       Owner         `json:"owner,omitempty"`
	Generation  uint64        `json:"credential_generation"`
	Routes      []RouteStatus `json:"routes,omitempty"`
	InstalledAt *time.Time    `json:"installed_at,omitempty"`
	ExpiresAt   *time.Time    `json:"expires_at,omitempty"`
}

// Intent is the non-secret launch intent carried before broker issuance. It
// contains route IDs and credential references only, never credential
// material or upstream destinations.
type Intent struct {
	Mode        Mode            `json:"mode"`
	Adapter     AdapterID       `json:"adapter,omitempty"`
	Owner       Owner           `json:"owner"`
	Routes      []Route         `json:"routes,omitempty"`
	Credentials []CredentialRef `json:"credentials,omitempty"`
}

// Validate checks a launch intent.
func (i Intent) Validate() error {
	if err := i.validateBasics(); err != nil {
		return err
	}
	if err := i.validateRouteIDs(); err != nil {
		return err
	}
	refs, hasHandle, err := i.validateCredentials()
	if err != nil {
		return err
	}
	if hasHandle && i.Mode != ModeA2 {
		return errors.New("protected credential handles require mode a2")
	}
	return i.validateRouteDestinations(refs)
}

func (i Intent) validateBasics() error {
	if !i.Mode.Valid() {
		return fmt.Errorf("unsupported delivery mode %q", i.Mode)
	}
	if i.Adapter != "" && !i.Adapter.Valid() {
		return fmt.Errorf("unsupported proxy adapter %q", i.Adapter)
	}
	if err := i.Owner.Validate(); err != nil {
		return err
	}
	if len(i.Routes) != len(i.Credentials) {
		return errors.New("every launch route requires one credential reference")
	}
	return nil
}

func (i Intent) validateRouteIDs() error {
	routeIDs := make(map[string]struct{}, len(i.Routes))
	for _, route := range i.Routes {
		if _, exists := routeIDs[route.ID]; exists {
			return fmt.Errorf("duplicate launch route %q", route.ID)
		}
		routeIDs[route.ID] = struct{}{}
	}
	return nil
}

func (i Intent) validateCredentials() (map[string]struct{}, bool, error) {
	refs := make(map[string]struct{}, len(i.Credentials))
	hasHandle := false
	for _, ref := range i.Credentials {
		if err := ref.Validate(); err != nil {
			return nil, false, err
		}
		if ref.HasHandle() {
			hasHandle = true
		}
		if _, exists := refs[ref.RouteID]; exists {
			return nil, false, fmt.Errorf("duplicate credential reference for route %q", ref.RouteID)
		}
		refs[ref.RouteID] = struct{}{}
	}
	return refs, hasHandle, nil
}

func (i Intent) validateRouteDestinations(refs map[string]struct{}) error {
	for _, route := range i.Routes {
		if err := route.Validate(); err != nil {
			return err
		}
		if route.UpstreamURL != "" || route.VersionPrefix != "" ||
			route.AllowPrivateDestination || len(route.PinnedAddresses) > 0 {
			return errors.New("launch intent must not carry route destinations")
		}
		if _, ok := refs[route.ID]; !ok {
			return fmt.Errorf("route %q has no credential reference", route.ID)
		}
	}
	return nil
}

// ErrorCodeAuthRequired is the bounded structured error returned when the
// broker or helper has authoritatively revoked or expired a binding.
const ErrorCodeAuthRequired = "auth_required"

// AuthRequiredBody is the fixed error document for auth_required responses.
const AuthRequiredBody = `{"code":"auth_required"}`

// Control metadata headers used by the backend to bind a Mode A2 tunnel to
// one exact execution and credential generation.
const (
	HeaderSessionID            = "X-Kandev-LLM-Proxy-Session"
	HeaderExecutionID          = "X-Kandev-LLM-Proxy-Execution"
	HeaderHarnessGeneration    = "X-Kandev-LLM-Proxy-Harness-Generation"
	HeaderCredentialGeneration = "X-Kandev-LLM-Proxy-Credential-Generation"
)

// ValidateRouteID checks the closed route namespace. Gateway IDs are
// single-segment, non-empty, and restricted to an opaque safe alphabet.
func ValidateRouteID(routeID string) error {
	if routeID == "" {
		return errors.New("route id is required")
	}
	if !strings.HasPrefix(routeID, "/") {
		return fmt.Errorf("route id %q must start with /", routeID)
	}
	parts := strings.Split(strings.TrimPrefix(routeID, "/"), "/")
	switch parts[0] {
	case "openai", "anthropic", "gemini":
		if len(parts) != 1 {
			return fmt.Errorf("route id %q has an unsupported path", routeID)
		}
		return nil
	case "opencode":
		if len(parts) != 2 || (parts[1] != "openai" && parts[1] != "anthropic") {
			return fmt.Errorf("route id %q has an unsupported path", routeID)
		}
		return nil
	case "gateway":
		return validateGatewayRouteID(routeID, parts)
	default:
		return fmt.Errorf("route id %q is not registered", routeID)
	}
}

func validateGatewayRouteID(routeID string, parts []string) error {
	if len(parts) != 2 || parts[1] == "" {
		return fmt.Errorf("gateway route id %q requires one admin id", routeID)
	}
	if parts[1] == "." || parts[1] == ".." {
		return fmt.Errorf("gateway route id %q is not canonical", routeID)
	}
	for _, r := range parts[1] {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			continue
		}
		return fmt.Errorf("gateway route id %q contains an invalid character", routeID)
	}
	return nil
}

// ProviderForRouteID returns the metric label for an authorized route ID.
func ProviderForRouteID(routeID string) Provider {
	switch {
	case strings.HasPrefix(routeID, "/openai"), routeID == "/opencode/openai":
		return ProviderOpenAI
	case strings.HasPrefix(routeID, "/anthropic"), routeID == "/opencode/anthropic":
		return ProviderAnthropic
	case strings.HasPrefix(routeID, "/gemini"):
		return ProviderGemini
	case strings.HasPrefix(routeID, "/gateway/"):
		return ProviderGateway
	default:
		return ProviderUnknown
	}
}

// MatchRoute returns the longest registered route ID that prefixes path.
func MatchRoute(path string, routes []Route) (Route, string, bool) {
	var best Route
	found := false
	for _, route := range routes {
		if path != route.ID && !strings.HasPrefix(path, route.ID+"/") {
			continue
		}
		if !found || len(route.ID) > len(best.ID) {
			best = route
			found = true
		}
	}
	if !found {
		return Route{}, "", false
	}
	suffix := strings.TrimPrefix(path, best.ID)
	if suffix == "" {
		suffix = "/"
	}
	return best, suffix, true
}
