package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Read-only resolution of the existing Mistral Vibe login, following Vibe's
// own credential precedence: process environment, then the keyring (current
// service then legacy), then $VIBE_HOME/.env, then unexpired OIDC tokens.
// Nothing is written, rotated, or refreshed, and the credential value is
// never logged or persisted. The resolved value is returned only to
// authorized in-process callers (the launch guard reads the state alone);
// collectors and UI states receive only the source kind and usability state
// via Projection.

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
	errMistralVibeKeyringNotFound      = errors.New("mistral vibe: keyring entry not found")
	errMistralVibeKeyringUnconsultable = errors.New("mistral vibe: keyring store unconsultable")
	errMistralVibeKeyringUnsupported   = errors.New("mistral vibe: keyring unsupported on this platform")
)

// MistralVibeLogin is a resolved Vibe login. Token and Headers are transient:
// they exist only to authorize authenticated collector calls and must never be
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
// defensively: unparseable JSON or a missing token means no entry, while an
// unparseable expiry means the login must be re-established.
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
		// The entry exists with a token but its validity cannot be proven:
		// the login needs to be re-established, not set up from scratch.
		return MistralVibeLogin{Kind: MistralVibeLoginOIDC, State: MistralVibeLoginReauth}, MistralVibeLoginReauth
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
// environment. The keyring seam dispatches to the store Vibe itself uses on
// each platform: the macOS Keychain via security(1) on darwin, SecretService
// via secret-tool on linux. Platforms with no readable store report it as
// unsupported rather than silently skipping it.
func DefaultMistralVibeLoginResolver() *MistralVibeLoginResolver {
	return &MistralVibeLoginResolver{
		Getenv:   os.Getenv,
		Keyring:  mistralVibePlatformKeyringLookup,
		ReadFile: os.ReadFile,
		HomeDir:  os.UserHomeDir,
		Now:      time.Now,
	}
}

// mistralVibeKeyringLookupTimeout bounds every keyring command. Vibe bounds
// its own Keychain calls the same way (SECURITY_TIMEOUT_SECONDS = 60 in
// vibe/utils/keyring.py): an unanswered store or unlock prompt must not hold
// the launch guard's session slot forever. A lookup that hits the deadline
// maps to errMistralVibeKeyringUnconsultable.
const mistralVibeKeyringLookupTimeout = 60 * time.Second

// mistralVibePlatformKeyringLookup dispatches to the platform store Vibe
// writes to (vibe/utils/keyring.py: darwin uses /usr/bin/security, other
// platforms use the Python keyring library, which on linux is SecretService).
func mistralVibePlatformKeyringLookup(service, account string) (string, error) {
	switch runtime.GOOS {
	case "darwin":
		return mistralVibeSecurityLookup(service, account)
	case "linux":
		return mistralVibeSecretToolLookup(service, account)
	default:
		return "", errMistralVibeKeyringUnsupported
	}
}

// mistralVibeSecretToolLookup reads one SecretService entry via secret-tool.
// A missing binary maps to errMistralVibeKeyringUnsupported; the exit status
// is classified by classifySecretToolError.
func mistralVibeSecretToolLookup(service, account string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mistralVibeKeyringLookupTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "secret-tool", secretToolLookupArgs(service, account)...).Output()
	if err != nil {
		return "", classifySecretToolError(ctx, err)
	}
	v := strings.TrimSpace(string(out))
	if v == "" {
		return "", errMistralVibeKeyringNotFound
	}
	return v, nil
}

// secretToolLookupArgs builds the secret-tool lookup argv. Python keyring's
// SecretService backend stores the account name under the "username"
// attribute (the default scheme in keyring's backend.py), which is what
// `vibe login` writes on Linux; looking up "account" never matches those
// items.
func secretToolLookupArgs(service, account string) []string {
	return []string{"lookup", "service", service, "username", account}
}

// classifySecretToolError maps a secret-tool failure to a keyring error. A
// deadline or cancellation means the store did not answer (unconsultable) —
// checked first because a killed process exits silently, which the
// silent-exit rule below would misread as not-found. A nonzero exit with no
// stderr message means the entry does not exist; a nonzero exit that reports
// on stderr (locked collection, unreachable SecretService) means the store
// itself could not be consulted; any other failure (missing binary) means
// the platform has no SecretService support.
func classifySecretToolError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return errMistralVibeKeyringUnconsultable
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if len(bytes.TrimSpace(exitErr.Stderr)) == 0 {
			return errMistralVibeKeyringNotFound
		}
		return errMistralVibeKeyringUnconsultable
	}
	return errMistralVibeKeyringUnsupported
}

// mistralVibeSecurityNotFoundSubstring is the message security(1) prints
// when the requested Keychain item does not exist (lowercased match, as
// vibe/utils/keyring.py does).
const mistralVibeSecurityNotFoundSubstring = "could not be found"

// securityLookupArgs builds the security(1) argv mirroring Vibe's own
// Keychain read (vibe/utils/keyring.py _get_password on darwin).
func securityLookupArgs(service, account string) []string {
	return []string{"find-generic-password", "-s", service, "-a", account, "-w"}
}

// mistralVibeSecurityLookup reads one macOS Keychain entry via security(1),
// the store Vibe writes to on darwin. The deadline and failure
// classification mirror the secret-tool lookup.
func mistralVibeSecurityLookup(service, account string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mistralVibeKeyringLookupTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/security", securityLookupArgs(service, account)...).Output()
	if err != nil {
		var exitErr *exec.ExitError
		combined := string(out)
		if errors.As(err, &exitErr) {
			combined += string(exitErr.Stderr)
		}
		return "", classifySecurityLookupError(ctx, combined, err)
	}
	v := strings.TrimSpace(string(out))
	if v == "" {
		return "", errMistralVibeKeyringNotFound
	}
	return v, nil
}

// classifySecurityLookupError maps a security(1) failure to a keyring error,
// mirroring vibe/utils/keyring.py: the not-found substring in the combined
// output means the entry does not exist, any other nonzero exit means the
// Keychain could not be consulted (locked, user interaction not allowed),
// and a missing binary means the platform has no Keychain support. A
// deadline or cancellation is unconsultable, checked first for the same
// reason as in classifySecretToolError.
func classifySecurityLookupError(ctx context.Context, combinedOutput string, err error) error {
	if ctx.Err() != nil {
		return errMistralVibeKeyringUnconsultable
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if strings.Contains(strings.ToLower(combinedOutput), mistralVibeSecurityNotFoundSubstring) {
			return errMistralVibeKeyringNotFound
		}
		return errMistralVibeKeyringUnconsultable
	}
	return errMistralVibeKeyringUnsupported
}
