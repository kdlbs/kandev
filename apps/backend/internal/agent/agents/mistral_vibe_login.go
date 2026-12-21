package agents

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Read-only resolution of the existing Mistral Vibe login, following Vibe's
// own credential precedence: process environment, then the keyring (current
// service then legacy), then $VIBE_HOME/.env, then unexpired OIDC tokens.
// Nothing is written, rotated, or refreshed, and the credential value is
// never logged or persisted: collectors receive only the source kind and
// usability state via Projection. The token exists transiently so the launch
// path can inject it into the agent environment.

const (
	mistralVibeKeyringService       = "ai.mistral.vibe"
	mistralVibeKeyringLegacyService = "vibe"
	mistralVibeKeyringAccount       = "MISTRAL_API_KEY"
	mistralVibeOIDCService          = "ai.mistral.vibe.oidc"
	mistralVibeOIDCAccount          = "cli-oidc:v1:tokens"
	mistralVibeEnvKey               = "MISTRAL_API_KEY"
)

// MistralVibeLoginKind identifies where a login came from. Safe to report.
type MistralVibeLoginKind string

const (
	MistralVibeLoginEnv     MistralVibeLoginKind = "env"
	MistralVibeLoginKeyring MistralVibeLoginKind = "keyring"
	MistralVibeLoginDotEnv  MistralVibeLoginKind = "dotenv"
	MistralVibeLoginOIDC    MistralVibeLoginKind = "oidc"
)

// MistralVibeLoginState is the usability state projected to collectors and
// the launch guard.
type MistralVibeLoginState string

const (
	MistralVibeLoginReady       MistralVibeLoginState = "ready"
	MistralVibeLoginSetup       MistralVibeLoginState = "setup_required"
	MistralVibeLoginReauth      MistralVibeLoginState = "reauth_required"
	MistralVibeLoginUnavailable MistralVibeLoginState = "unavailable"
)

var (
	errMistralVibeKeyringNotFound    = errors.New("mistral vibe: keyring entry not found")
	errMistralVibeKeyringUnsupported = errors.New("mistral vibe: keyring unsupported on this platform")
)

// MistralVibeLogin is a resolved Vibe login. Token and Headers are transient:
// they exist only to authorize launches and collector calls and must never be
// logged, persisted, or included in error strings.
type MistralVibeLogin struct {
	Kind    MistralVibeLoginKind
	State   MistralVibeLoginState
	Token   string
	Headers map[string]string
}

// Projection returns only the source kind and usability state — the portion
// authorized collectors and UI states may see.
func (l MistralVibeLogin) Projection() (MistralVibeLoginKind, MistralVibeLoginState) {
	return l.Kind, l.State
}

// MistralVibeLoginResolver resolves the Vibe login read-only. Every source is
// a seam so tests can script them without touching the real environment.
type MistralVibeLoginResolver struct {
	Getenv   func(string) string
	Keyring  func(service, account string) (string, error)
	ReadFile func(path string) ([]byte, error)
	HomeDir  func() (string, error)
	Now      func() time.Time
}

// Resolve walks Vibe's precedence and returns the first usable login. A
// keyring failure other than not-found is remembered: when nothing else
// yields a login, an unconsultable store means "unavailable" rather than a
// silent "setup required".
func (r *MistralVibeLoginResolver) Resolve() MistralVibeLogin {
	if v := strings.TrimSpace(r.Getenv(mistralVibeEnvKey)); v != "" {
		return MistralVibeLogin{Kind: MistralVibeLoginEnv, State: MistralVibeLoginReady, Token: v}
	}

	var keyringErr error
	for _, service := range []string{mistralVibeKeyringService, mistralVibeKeyringLegacyService} {
		v, err := r.Keyring(service, mistralVibeKeyringAccount)
		if err == nil && strings.TrimSpace(v) != "" {
			return MistralVibeLogin{Kind: MistralVibeLoginKeyring, State: MistralVibeLoginReady, Token: strings.TrimSpace(v)}
		}
		if err != nil && !errors.Is(err, errMistralVibeKeyringNotFound) {
			keyringErr = err
		}
	}

	if login, ok := r.resolveDotEnv(); ok {
		return login
	}

	if login, state := r.resolveOIDC(); state == MistralVibeLoginReady || state == MistralVibeLoginReauth {
		return login
	}

	if keyringErr != nil {
		return MistralVibeLogin{State: MistralVibeLoginUnavailable}
	}
	return MistralVibeLogin{State: MistralVibeLoginSetup}
}

// resolveDotEnv reads MISTRAL_API_KEY from $VIBE_HOME/.env (default
// ~/.vibe/.env). VIBE_HOME itself comes from the process environment.
func (r *MistralVibeLoginResolver) resolveDotEnv() (MistralVibeLogin, bool) {
	dir := strings.TrimSpace(r.Getenv("VIBE_HOME"))
	if dir == "" {
		home, err := r.HomeDir()
		if err != nil {
			return MistralVibeLogin{}, false
		}
		dir = home + "/.vibe"
	}
	raw, err := r.ReadFile(dir + "/.env")
	if err != nil {
		return MistralVibeLogin{}, false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != mistralVibeEnvKey {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if v == "" {
			return MistralVibeLogin{}, false
		}
		return MistralVibeLogin{Kind: MistralVibeLoginDotEnv, State: MistralVibeLoginReady, Token: v}, true
	}
	return MistralVibeLogin{}, false
}

// mistralVibeOIDCEntry is the cli-oidc:v1:tokens keyring payload. The exact
// shape is owned by the Vibe login contract; the resolver reads it
// defensively and treats anything unparseable as absent.
type mistralVibeOIDCEntry struct {
	AccessToken string            `json:"access_token"`
	ExpiresAt   string            `json:"expires_at"`
	Headers     map[string]string `json:"headers"`
}

// resolveOIDC returns the OIDC login when unexpired, a reauth state when
// expired, and (zero, setup) when no usable entry exists.
func (r *MistralVibeLoginResolver) resolveOIDC() (MistralVibeLogin, MistralVibeLoginState) {
	raw, err := r.Keyring(mistralVibeOIDCService, mistralVibeOIDCAccount)
	if err != nil || strings.TrimSpace(raw) == "" {
		return MistralVibeLogin{}, MistralVibeLoginSetup
	}
	var entry mistralVibeOIDCEntry
	if err := json.Unmarshal([]byte(raw), &entry); err != nil || entry.AccessToken == "" {
		return MistralVibeLogin{}, MistralVibeLoginSetup
	}
	expires, err := time.Parse(time.RFC3339, entry.ExpiresAt)
	if err != nil {
		return MistralVibeLogin{}, MistralVibeLoginSetup
	}
	if !expires.After(r.Now()) {
		return MistralVibeLogin{Kind: MistralVibeLoginOIDC, State: MistralVibeLoginReauth}, MistralVibeLoginReauth
	}
	return MistralVibeLogin{
		Kind:    MistralVibeLoginOIDC,
		State:   MistralVibeLoginReady,
		Token:   entry.AccessToken,
		Headers: entry.Headers,
	}, MistralVibeLoginReady
}

// DefaultMistralVibeLoginResolver wires the resolver to the real process
// environment. The keyring seam uses secret-tool (libsecret); platforms
// without it report the store as unsupported rather than silently skipping it.
func DefaultMistralVibeLoginResolver() *MistralVibeLoginResolver {
	return &MistralVibeLoginResolver{
		Getenv:   os.Getenv,
		Keyring:  mistralVibeSecretToolLookup,
		ReadFile: os.ReadFile,
		HomeDir:  os.UserHomeDir,
		Now:      time.Now,
	}
}

// mistralVibeSecretToolLookup reads one SecretService entry via secret-tool.
// A missing binary maps to errMistralVibeKeyringUnsupported; an empty result
// or a nonzero exit maps to errMistralVibeKeyringNotFound.
func mistralVibeSecretToolLookup(service, account string) (string, error) {
	out, err := exec.Command("secret-tool", "lookup", "service", service, "account", account).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return "", errMistralVibeKeyringNotFound
		}
		return "", errMistralVibeKeyringUnsupported
	}
	v := strings.TrimSpace(string(out))
	if v == "" {
		return "", errMistralVibeKeyringNotFound
	}
	return v, nil
}
