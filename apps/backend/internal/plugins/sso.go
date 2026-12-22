package plugins

import (
	"context"
	"encoding/base64"
	"errors"
	"net/mail"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	pluginruntime "github.com/kandev/kandev/internal/plugins/runtime"
	"github.com/kandev/kandev/internal/plugins/store"
	"github.com/kdlbs/kandev/pluginsdk"
)

// SSOProvider is a login option surfaced on the pre-auth login screen,
// contributed by an active auth-capable plugin's manifest auth_providers.
// InitiateURL is the plugin webhook the login button navigates to, which
// 302-redirects the browser to the IdP.
type SSOProvider struct {
	ID          string
	DisplayName string
	InitiateURL string
}

// SSOProviders returns the external login options from every active,
// auth-capable plugin that declares auth_providers. A provider whose Initiate
// does not match one of the plugin's declared webhook keys is skipped (its
// button would 404), mirroring the webhook handler's own key check. A
// provider whose Initiate webhook does not have `access: public` is also
// skipped: the login button is the visitor's very first request, with no
// session or PAT to present, so a non-public initiate webhook would 401 the
// moment it's clicked. Records declaring a private auth contract are never
// exposed through this legacy discovery path.
func (s *Service) SSOProviders() []SSOProvider {
	var out []SSOProvider
	for _, rec := range s.List() {
		if rec.Status != StatusActive || !rec.Capabilities.Auth || rec.AuthContract != 0 {
			continue
		}
		for _, p := range rec.AuthProviders {
			wh, declared := findWebhookDeclaration(rec, p.Initiate)
			if p.ID == "" || p.Initiate == "" || !declared ||
				wh.EffectiveAccess(rec.APIVersion) != manifest.WebhookAccessPublic {
				continue
			}
			out = append(out, SSOProvider{
				ID:          p.ID,
				DisplayName: p.DisplayName,
				InitiateURL: "/api/plugins/" + rec.ID + "/webhooks/" + p.Initiate,
			})
		}
	}
	return out
}

// Sentinel errors for the private verified-claims exchange. Errors never
// include response payloads, tokens, claims or plugin text.
var (
	ErrSSOV2BindingRejected = errors.New("plugins: approved binding rejected")
	ErrSSOV2Unavailable     = errors.New("plugins: verified claims unavailable")
	ErrSSOV2Rejected        = errors.New("plugins: verified claims rejected")
	ErrSSOV2Protocol        = errors.New("plugins: invalid verified claims response")
)

// SSOV2Binding is the synthetic approved host binding for the private typed
// exchange. Production discovery, persistence and activation do not create
// one in this order; tests supply it directly.
type SSOV2Binding struct {
	PluginID          string
	PackageDigest     string
	ConfigSHA256      string
	ApprovedDigest    string
	RuntimeGeneration uint64
	Binding           string
	Revision          uint64
	Issuer            string
	Endpoint          string
	ClientID          string
	RedirectURI       string
	GroupClaim        string
}

// SSOV2Attempt binds one host start/finish pair to its approved binding.
type SSOV2Attempt struct {
	Binding SSOV2Binding
	ID      string
	State   string
	Nonce   string
}

// SSOV2Identity contains only validated identity facts returned by Finish.
type SSOV2Identity struct {
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
	DisplayName   string
	Groups        []string
}

// StartSSOV2 dispatches the private typed start exchange from a synthetic
// approved binding. It has no production caller and never falls back to a
// webhook or login bridge.
func (s *Service) StartSSOV2(ctx context.Context, attempt SSOV2Attempt) (string, error) {
	if err := validateSSOV2Attempt(attempt); err != nil {
		return "", err
	}
	remote, generation, release, err := s.acquireSSOV2Dispatch(ctx, attempt.Binding)
	if err != nil {
		return "", err
	}
	defer release()
	resp, err := remote.StartAuthV2(ctx, newSSOV2StartRequest(attempt))
	if err != nil {
		return "", ssoV2TransportError(ctx)
	}
	if _, err := s.verifySSOV2Dispatch(ctx, attempt.Binding, generation, remote); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if resp == nil {
		return "", ErrSSOV2Protocol
	}
	if resp.Error != nil {
		return "", classifySSOV2PluginError(resp.Error)
	}
	if resp.Success == nil || resp.Success.Attempt != attempt.ID {
		return "", ErrSSOV2Protocol
	}
	if err := ValidateSSOV2AuthorizationURL(resp.Success.AuthorizationURL, attempt.Binding.Endpoint,
		attempt.State, attempt.Binding.RedirectURI, attempt.Binding.ClientID, attempt.Nonce); err != nil {
		return "", err
	}
	return resp.Success.AuthorizationURL, nil
}

// FinishSSOV2 dispatches the private typed finish exchange from a synthetic
// approved binding. Only a matching post-RPC loaded identity and complete,
// bounded validated facts can return a non-zero identity.
func (s *Service) FinishSSOV2(ctx context.Context, attempt SSOV2Attempt, code string) (SSOV2Identity, error) {
	if err := validateSSOV2Attempt(attempt); err != nil {
		return SSOV2Identity{}, err
	}
	if !validSSOV2Opaque(code) {
		return SSOV2Identity{}, ErrSSOV2BindingRejected
	}
	remote, generation, release, err := s.acquireSSOV2Dispatch(ctx, attempt.Binding)
	if err != nil {
		return SSOV2Identity{}, err
	}
	defer release()
	resp, err := remote.FinishAuthV2(ctx, newSSOV2FinishRequest(attempt, code))
	if err != nil {
		return SSOV2Identity{}, ssoV2TransportError(ctx)
	}
	if _, err := s.verifySSOV2Dispatch(ctx, attempt.Binding, generation, remote); err != nil {
		return SSOV2Identity{}, err
	}
	if err := ctx.Err(); err != nil {
		return SSOV2Identity{}, err
	}
	return validateSSOV2FinishResponse(resp, attempt)
}

func newSSOV2StartRequest(attempt SSOV2Attempt) *pluginsdk.AuthV2StartRequest {
	binding := attempt.Binding
	return &pluginsdk.AuthV2StartRequest{
		Version: pluginsdk.AuthV2Version, Binding: binding.Binding, Revision: binding.Revision,
		Attempt: attempt.ID, Issuer: binding.Issuer, ClientID: binding.ClientID,
		RedirectURI: binding.RedirectURI, State: attempt.State, Nonce: attempt.Nonce, GroupClaim: binding.GroupClaim,
	}
}

func newSSOV2FinishRequest(attempt SSOV2Attempt, code string) *pluginsdk.AuthV2FinishRequest {
	binding := attempt.Binding
	return &pluginsdk.AuthV2FinishRequest{
		Version: pluginsdk.AuthV2Version, Binding: binding.Binding, Revision: binding.Revision,
		Attempt: attempt.ID, State: attempt.State, Code: code,
	}
}

func ssoV2TransportError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrSSOV2Unavailable
}

func classifySSOV2PluginError(e *pluginsdk.AuthV2Error) error {
	if e == nil || e.Error == "" {
		return ErrSSOV2Protocol
	}
	switch e.Error {
	case "unavailable":
		return ErrSSOV2Unavailable
	case "expired", "invalid_token":
		return ErrSSOV2Rejected
	default:
		return ErrSSOV2Protocol
	}
}

func (s *Service) acquireSSOV2Dispatch(
	ctx context.Context, binding SSOV2Binding,
) (*pluginsdk.RemotePlugin, pluginDispatchGeneration, func(), error) {
	if err := validateSSOV2Binding(binding); err != nil {
		return nil, pluginDispatchGeneration{}, nil, err
	}
	record, err := s.Get(binding.PluginID)
	if err != nil || !ssoV2RecordAdmissible(record) {
		return nil, pluginDispatchGeneration{}, nil, ErrSSOV2BindingRejected
	}
	generation := dispatchGeneration(record)
	leased, release, err := s.beginPluginDispatchContext(ctx, binding.PluginID, generation)
	if err != nil {
		if ctx.Err() != nil {
			return nil, pluginDispatchGeneration{}, nil, ctx.Err()
		}
		return nil, pluginDispatchGeneration{}, nil, ErrSSOV2BindingRejected
	}
	if !ssoV2RecordAdmissible(leased) {
		release()
		return nil, pluginDispatchGeneration{}, nil, ErrSSOV2BindingRejected
	}
	remote, err := s.verifySSOV2Dispatch(ctx, binding, generation, nil)
	if err != nil {
		release()
		return nil, pluginDispatchGeneration{}, nil, err
	}
	return remote, generation, release, nil
}

func (s *Service) verifySSOV2Dispatch(
	ctx context.Context, binding SSOV2Binding, generation pluginDispatchGeneration, expectedRemote *pluginsdk.RemotePlugin,
) (*pluginsdk.RemotePlugin, error) {
	if err := validateSSOV2Binding(binding); err != nil {
		return nil, err
	}
	record, err := s.Get(binding.PluginID)
	if err != nil || !ssoV2RecordAdmissible(record) || !generation.matches(record) {
		return nil, ErrSSOV2BindingRejected
	}
	if !s.ssoV2DiskDigestMatches(record.InstallPath, binding.PackageDigest) {
		return nil, ErrSSOV2BindingRejected
	}
	remote, ok := s.ssoV2RemoteWithIdentity(binding)
	if !ok || (expectedRemote != nil && remote != expectedRemote) {
		return nil, ErrSSOV2BindingRejected
	}
	// Read approval independently on both sides of the RPC. The process
	// can stay unchanged while the host revokes or replaces its binding.
	switch {
	case s.currentSSOV2BindingCheck != nil:
		if !s.currentSSOV2BindingCheck(ctx, binding) {
			return nil, ErrSSOV2BindingRejected
		}
	case s.currentSSOV2Binding != nil:
		if current, approved := s.currentSSOV2Binding(); !approved || current != binding {
			return nil, ErrSSOV2BindingRejected
		}
	default:
		return nil, ErrSSOV2BindingRejected
	}
	return remote, nil
}

func (s *Service) SetSSOV2BindingCheck(check func(context.Context, SSOV2Binding) bool) {
	s.currentSSOV2BindingCheck = check
}

// SSOV2PackageDigest returns the currently loaded package digest for a plugin
// so live approval and reapproval can bind the exact installed bytes.
func (s *Service) SSOV2PackageDigest(pluginID string) (string, error) {
	provider, ok := s.runtime.(interface {
		LoadedIdentity(string) (pluginruntime.LoadedIdentity, bool)
	})
	if !ok {
		return "", ErrSSOV2Unavailable
	}
	loaded, ok := provider.LoadedIdentity(pluginID)
	if !ok || loaded.PluginID != pluginID || loaded.PackageDigest == "" {
		return "", ErrSSOV2Unavailable
	}
	return loaded.PackageDigest, nil
}

// ResolveSSOV2Runtime fills the currently loaded generation for one stored
// binding. The later dispatch still rechecks the digest and approval.
func (s *Service) ResolveSSOV2Runtime(ctx context.Context, binding SSOV2Binding) (SSOV2Binding, error) {
	if err := validateSSOV2BindingConfig(binding); err != nil {
		return SSOV2Binding{}, err
	}
	record, err := s.Get(binding.PluginID)
	if err != nil || !ssoV2RecordAdmissible(record) {
		return SSOV2Binding{}, ErrSSOV2BindingRejected
	}
	provider, ok := s.runtime.(interface {
		RemoteWithIdentity(string) (*pluginsdk.RemotePlugin, pluginruntime.LoadedIdentity, bool)
	})
	if !ok {
		return SSOV2Binding{}, ErrSSOV2BindingRejected
	}
	remote, loaded, ok := provider.RemoteWithIdentity(binding.PluginID)
	if !ok || remote == nil || loaded.PluginID != binding.PluginID || loaded.PackageDigest != binding.PackageDigest ||
		!s.ssoV2DiskDigestMatches(record.InstallPath, binding.PackageDigest) {
		return SSOV2Binding{}, ErrSSOV2BindingRejected
	}
	if err := ctx.Err(); err != nil {
		return SSOV2Binding{}, err
	}
	binding.RuntimeGeneration = loaded.Generation
	return binding, nil
}

// PinSSOV2Binding holds the plugin's dispatch fence across the host account
// transaction so approval or runtime replacement cannot race the commit.
func (s *Service) PinSSOV2Binding(ctx context.Context, binding SSOV2Binding) (func(), error) {
	_, _, release, err := s.acquireSSOV2Dispatch(ctx, binding)
	return release, err
}

func (s *Service) ssoV2DiskDigestMatches(installPath, approvedDigest string) bool {
	digest, err := pkgtar.DigestTree(installPath)
	return err == nil && digest == approvedDigest
}

func (s *Service) ssoV2RemoteWithIdentity(binding SSOV2Binding) (*pluginsdk.RemotePlugin, bool) {
	if s.runtime == nil {
		return nil, false
	}
	provider, ok := s.runtime.(interface {
		RemoteWithIdentity(string) (*pluginsdk.RemotePlugin, pluginruntime.LoadedIdentity, bool)
	})
	if !ok {
		return nil, false
	}
	remote, loaded, ok := provider.RemoteWithIdentity(binding.PluginID)
	return remote, ok && remote != nil && loaded.PluginID == binding.PluginID &&
		loaded.Generation == binding.RuntimeGeneration && loaded.PackageDigest == binding.PackageDigest
}

func ssoV2RecordAdmissible(record *store.Record) bool {
	return record != nil && record.Status == StatusActive && record.IsManaged() &&
		record.Capabilities.Auth && record.AuthContract == manifest.AuthContractV2
}

func validateSSOV2Attempt(attempt SSOV2Attempt) error {
	if err := validateSSOV2Binding(attempt.Binding); err != nil {
		return err
	}
	if !validSSOV2Opaque(attempt.ID) || !validSSOV2Opaque(attempt.State) || !validSSOV2Opaque(attempt.Nonce) {
		return ErrSSOV2BindingRejected
	}
	return nil
}

func validateSSOV2Binding(binding SSOV2Binding) error {
	if binding.RuntimeGeneration == 0 {
		return ErrSSOV2BindingRejected
	}
	return validateSSOV2BindingConfig(binding)
}

func validateSSOV2BindingConfig(binding SSOV2Binding) error {
	if binding.PluginID == "" || !validSSOV2Digest(binding.PackageDigest) || binding.Binding == "" || binding.Revision == 0 ||
		!validSSOV2Opaque(binding.ClientID) || !validSSOV2GroupClaim(binding.GroupClaim) {
		return ErrSSOV2BindingRejected
	}
	issuer, err := parseSSOV2HTTPSURL(binding.Issuer, false)
	if err != nil || issuer.RawQuery != "" || issuer.Fragment != "" {
		return ErrSSOV2BindingRejected
	}
	if _, _, err := parseSSOV2Endpoint(binding.Endpoint); err != nil {
		return ErrSSOV2BindingRejected
	}
	redirect, err := parseSSOV2HTTPSURL(binding.RedirectURI, true)
	if err != nil || redirect.Fragment != "" || redirect.Path == "" {
		return ErrSSOV2BindingRejected
	}
	return nil
}

func validSSOV2Digest(digest string) bool {
	if len(digest) != len("sha256:")+64 || !strings.HasPrefix(digest, "sha256:") {
		return false
	}
	for _, char := range digest[len("sha256:"):] {
		if !isLowerHexRune(char) {
			return false
		}
	}
	return true
}

func isLowerHexRune(char rune) bool {
	return (char >= '0' && char <= '9') || (char >= 'a' && char <= 'f')
}

func validSSOV2Opaque(value string) bool {
	return value != "" && len(value) <= 4096 && utf8.ValidString(value)
}

func validSSOV2GroupClaim(claim string) bool {
	if claim == "" || len(claim) > 256 || !utf8.ValidString(claim) {
		return false
	}
	for _, char := range claim {
		if char <= ' ' || char == 0x7f {
			return false
		}
	}
	return true
}

func parseSSOV2HTTPSURL(raw string, allowQuery bool) (*url.URL, error) {
	if raw == "" || strings.Contains(raw, "#") || strings.ContainsAny(raw, " \t\r\n") {
		return nil, ErrSSOV2Protocol
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil ||
		parsed.Opaque != "" || parsed.Fragment != "" || (!allowQuery && parsed.RawQuery != "") {
		return nil, ErrSSOV2Protocol
	}
	return parsed, nil
}

func parseSSOV2Endpoint(raw string) (*url.URL, map[string][]string, error) {
	parsed, err := parseSSOV2HTTPSURL(raw, true)
	if err != nil || parsed.Path == "" {
		return nil, nil, ErrSSOV2Protocol
	}
	fixed, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		return nil, nil, ErrSSOV2Protocol
	}
	for key, values := range fixed {
		if key == "" || len(values) != 1 {
			return nil, nil, ErrSSOV2Protocol
		}
	}
	return parsed, fixed, nil
}

// ValidateSSOV2AuthorizationURL checks the exact pinned HTTPS endpoint and
// its fixed query, plus the unique host-issued redirect, client, state, nonce,
// code flow and S256 PKCE challenge parameters. Substitutions, duplicates and
// fragments fail closed.
func ValidateSSOV2AuthorizationURL(location, endpoint, state, redirectURI, clientID, nonce string) error {
	approved, fixed, err := parseSSOV2Endpoint(endpoint)
	if err != nil || !validSSOV2Opaque(state) || !validSSOV2Opaque(redirectURI) ||
		!validSSOV2Opaque(clientID) || !validSSOV2Opaque(nonce) {
		return ErrSSOV2Protocol
	}
	target, err := parseSSOV2HTTPSURL(location, true)
	if err != nil || !ssoV2AuthorizationTargetMatches(target, approved) {
		return ErrSSOV2Protocol
	}
	query, err := url.ParseQuery(target.RawQuery)
	if err != nil || target.RawQuery == "" || !ssoV2UniqueQuery(query) {
		return ErrSSOV2Protocol
	}
	required := map[string]string{
		"redirect_uri": redirectURI, "client_id": clientID, "state": state, "nonce": nonce,
		"response_type": "code", "code_challenge_method": "S256",
	}
	if !ssoV2FixedQueryMatches(url.Values(fixed), query) ||
		!ssoV2RequiredQueryMatches(required, query) ||
		!ssoV2ResponseModeValid(query) ||
		!ssoV2QueryKeysAllowed(query, fixed) {
		return ErrSSOV2Protocol
	}
	return nil
}

func ssoV2AuthorizationTargetMatches(target, approved *url.URL) bool {
	return target.Scheme == approved.Scheme && target.Host == approved.Host &&
		target.EscapedPath() == approved.EscapedPath()
}

func ssoV2UniqueQuery(query url.Values) bool {
	for key, values := range query {
		if key == "" || len(values) != 1 || values[0] == "" {
			return false
		}
	}
	return true
}

func ssoV2FixedQueryMatches(fixed, query url.Values) bool {
	for key, values := range fixed {
		if len(query[key]) != 1 || query[key][0] != values[0] {
			return false
		}
	}
	return true
}

func ssoV2RequiredQueryMatches(required map[string]string, query url.Values) bool {
	for key, want := range required {
		if values := query[key]; len(values) != 1 || values[0] != want {
			return false
		}
	}
	values := query["code_challenge"]
	return len(values) == 1 && validSSOV2Challenge(values[0])
}

func ssoV2ResponseModeValid(query url.Values) bool {
	values, ok := query["response_mode"]
	return !ok || (len(values) == 1 && values[0] == "query")
}

func ssoV2QueryKeysAllowed(query, fixed map[string][]string) bool {
	allowed := map[string]struct{}{
		"redirect_uri": {}, "client_id": {}, "state": {}, "nonce": {}, "response_type": {},
		"code_challenge": {}, "code_challenge_method": {}, "response_mode": {}, "scope": {},
	}
	for key := range fixed {
		allowed[key] = struct{}{}
	}
	for key := range query {
		if _, ok := allowed[key]; !ok {
			return false
		}
	}
	return true
}

func validSSOV2Challenge(challenge string) bool {
	if len(challenge) != 43 {
		return false
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(challenge)
	if err != nil || len(decoded) != 32 {
		return false
	}
	return base64.RawURLEncoding.EncodeToString(decoded) == challenge
}

func validateSSOV2FinishResponse(resp *pluginsdk.AuthV2FinishResponse, attempt SSOV2Attempt) (SSOV2Identity, error) {
	if resp == nil {
		return SSOV2Identity{}, ErrSSOV2Protocol
	}
	if resp.Error != nil {
		return SSOV2Identity{}, classifySSOV2PluginError(resp.Error)
	}
	if resp.Success == nil {
		return SSOV2Identity{}, ErrSSOV2Protocol
	}
	success := resp.Success
	if success.Version != pluginsdk.AuthV2Version || success.Attempt != attempt.ID ||
		success.Issuer != attempt.Binding.Issuer || !validSSOV2Subject(success.Subject) ||
		!success.EmailVerified || !validSSOV2Email(success.Email) || !utf8.ValidString(success.DisplayName) {
		return SSOV2Identity{}, ErrSSOV2Protocol
	}
	groups, err := validateSSOV2Groups(success.Groups)
	if err != nil {
		return SSOV2Identity{}, err
	}
	return SSOV2Identity{
		Issuer: success.Issuer, Subject: success.Subject, Email: success.Email,
		EmailVerified: true, DisplayName: success.DisplayName, Groups: groups,
	}, nil
}

func validSSOV2Subject(subject string) bool {
	return subject != "" && len(subject) <= 4096 && utf8.ValidString(subject) && strings.TrimSpace(subject) != ""
}

func validSSOV2Email(email string) bool {
	if email == "" || !utf8.ValidString(email) || strings.TrimSpace(email) != email ||
		strings.ContainsAny(email, " \t\r\n<>") {
		return false
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || address.Name != "" {
		return false
	}
	at := strings.LastIndexByte(email, '@')
	if at <= 0 || at == len(email)-1 || strings.Contains(email[at+1:], "@") {
		return false
	}
	return validSSOV2EmailPart(email[:at]) && validSSOV2EmailPart(email[at+1:])
}

func validSSOV2EmailPart(part string) bool {
	return part != "" && !strings.HasPrefix(part, ".") && !strings.HasSuffix(part, ".") && !strings.Contains(part, "..")
}

func validateSSOV2Groups(groups *pluginsdk.AuthV2GroupSet) ([]string, error) {
	if groups == nil || groups.Status != pluginsdk.AuthV2GroupSetStatusComplete {
		return nil, ErrSSOV2Protocol
	}
	if len(groups.Values) > pluginsdk.AuthV2MaxGroups {
		return nil, ErrSSOV2Protocol
	}
	seen := make(map[string]struct{}, len(groups.Values))
	out := make([]string, 0, len(groups.Values))
	for _, value := range groups.Values {
		if !validSSOV2GroupID(value) {
			return nil, ErrSSOV2Protocol
		}
		if _, duplicate := seen[value]; duplicate {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out, nil
}

func validSSOV2GroupID(value string) bool {
	return value != "" && len(value) <= pluginsdk.AuthV2MaxGroupBytes && utf8.ValidString(value) &&
		strings.TrimSpace(value) != "" && !strings.ContainsRune(value, 0)
}
