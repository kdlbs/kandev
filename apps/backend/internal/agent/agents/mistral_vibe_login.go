package agents

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Read-only resolution of the existing Mistral Vibe login, following Vibe's
// own credential precedence: process environment, then the keyring (current
// service then legacy), then $VIBE_HOME/.env, then unexpired OIDC tokens from
// the keyring or Vibe 3.2.7's file store. Nothing is written, rotated, or
// refreshed, and the credential value is never logged or persisted. The
// resolved value is returned only to authorized in-process callers (the
// launch guard reads the state alone);
// collectors and UI states receive only the source kind and usability state
// via Projection.

const (
	mistralVibeKeyringService       = "ai.mistral.vibe"
	mistralVibeKeyringLegacyService = "vibe"
	mistralVibeKeyringAccount       = "MISTRAL_API_KEY"
	mistralVibeOIDCService          = "ai.mistral.vibe.oidc"
	mistralVibeOIDCAccount          = "cli-oidc:v1:tokens"
	mistralVibeEnvKey               = "MISTRAL_API_KEY"
	// mistralVibeTokenStoreEnv is Vibe 3.2.7's store override
	// (vibe/utils/token_store.py: keyring, file, or memory; unset means auto).
	mistralVibeTokenStoreEnv = "VIBE_TOKEN_STORE"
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

// MistralVibeLogin is a resolved Vibe login. Token is transient: it exists
// only to authorize authenticated collector calls and must never be logged,
// persisted, or included in error strings.
type MistralVibeLogin struct {
	Kind  MistralVibeLoginKind
	State MistralVibeLoginState
	Token string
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
	Keyring  func(context.Context, string, string) (string, error)
	ReadFile func(path string) ([]byte, error)
	HomeDir  func() (string, error)
	Now      func() time.Time
}

// Resolve walks Vibe's precedence and returns the first usable login. A
// keyring failure other than not-found is remembered: when nothing else
// yields a login, an unconsultable store means "unavailable" rather than a
// silent "setup required".
func (r *MistralVibeLoginResolver) Resolve() MistralVibeLogin {
	return r.ResolveContext(context.Background())
}

// ResolveContext resolves the Vibe login while honoring caller cancellation.
func (r *MistralVibeLoginResolver) ResolveContext(ctx context.Context) MistralVibeLogin {
	if ctx.Err() != nil {
		return MistralVibeLogin{State: MistralVibeLoginUnavailable}
	}
	if v := strings.TrimSpace(r.Getenv(mistralVibeEnvKey)); v != "" {
		return MistralVibeLogin{Kind: MistralVibeLoginEnv, State: MistralVibeLoginReady, Token: v}
	}

	var keyringErr error
	for _, service := range []string{mistralVibeKeyringService, mistralVibeKeyringLegacyService} {
		v, err := r.Keyring(ctx, service, mistralVibeKeyringAccount)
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

	if login, state := r.resolveOIDC(ctx); state != MistralVibeLoginSetup {
		return login
	}

	if keyringErr != nil {
		return MistralVibeLogin{State: MistralVibeLoginUnavailable}
	}
	return MistralVibeLogin{State: MistralVibeLoginSetup}
}

// vibeHomeDir resolves $VIBE_HOME, defaulting to ~/.vibe.
func (r *MistralVibeLoginResolver) vibeHomeDir() (string, bool) {
	dir := strings.TrimSpace(r.Getenv("VIBE_HOME"))
	if dir != "" {
		return dir, true
	}
	home, err := r.HomeDir()
	if err != nil {
		return "", false
	}
	return home + "/.vibe", true
}

// resolveDotEnv reads MISTRAL_API_KEY from $VIBE_HOME/.env (default
// ~/.vibe/.env). VIBE_HOME itself comes from the process environment.
func (r *MistralVibeLoginResolver) resolveDotEnv() (MistralVibeLogin, bool) {
	dir, ok := r.vibeHomeDir()
	if !ok {
		return MistralVibeLogin{}, false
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

// mistralVibeOIDCEntry is the stored cli-oidc:v1:tokens payload. Vibe writes
// OidcTokens.model_dump_json() (vibe/setup/auth/_oidc_credentials.py):
// expires_at is a unix epoch float and no headers are stored — callers derive
// the Authorization header from the access token. Unknown fields are ignored
// so additive Vibe changes keep parsing.
type mistralVibeOIDCEntry struct {
	Version     *int            `json:"version"`
	AccessToken string          `json:"access_token"`
	ExpiresAt   json.RawMessage `json:"expires_at"`
}

// expiry returns the unix epoch expiry and whether it is a usable number. A
// missing, null, or non-numeric expiry is unproven.
func (e mistralVibeOIDCEntry) expiry() (float64, bool) {
	if len(e.ExpiresAt) == 0 || string(e.ExpiresAt) == "null" {
		return 0, false
	}
	f, err := strconv.ParseFloat(string(e.ExpiresAt), 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// decodeMistralVibeStoredJSON mirrors Vibe's _decode_stored_json: macOS
// security(1) prints legacy entries as hex, so a body not starting with '{'
// is tried as hex before being used as-is.
func decodeMistralVibeStoredJSON(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "{") {
		return raw
	}
	if decoded, err := hex.DecodeString(raw); err == nil && strings.HasPrefix(string(decoded), "{") {
		return string(decoded)
	}
	return raw
}

// parseMistralVibeOIDCEntry decodes one stored payload. An unparseable body,
// an unsupported version, or a missing token means the entry cannot be read.
func parseMistralVibeOIDCEntry(raw string) (mistralVibeOIDCEntry, bool) {
	var entry mistralVibeOIDCEntry
	if err := json.Unmarshal([]byte(decodeMistralVibeStoredJSON(raw)), &entry); err != nil {
		return mistralVibeOIDCEntry{}, false
	}
	if entry.Version != nil && *entry.Version != 1 {
		return mistralVibeOIDCEntry{}, false
	}
	if entry.AccessToken == "" {
		return mistralVibeOIDCEntry{}, false
	}
	return entry, true
}

func mistralVibeExpiryOf(entry mistralVibeOIDCEntry) float64 {
	f, _ := entry.expiry()
	return f
}

// oidcLoginFromEntry maps a parsed entry to a login state: expired, or an
// expiry that cannot be proven, means the login must be re-established.
func (r *MistralVibeLoginResolver) oidcLoginFromEntry(entry mistralVibeOIDCEntry) (MistralVibeLogin, MistralVibeLoginState) {
	expires, ok := entry.expiry()
	if !ok || float64(r.Now().UnixNano())/1e9 >= expires {
		return MistralVibeLogin{Kind: MistralVibeLoginOIDC, State: MistralVibeLoginReauth}, MistralVibeLoginReauth
	}
	return MistralVibeLogin{Kind: MistralVibeLoginOIDC, State: MistralVibeLoginReady, Token: entry.AccessToken}, MistralVibeLoginReady
}

// resolveOIDC reads the stored OIDC login. A readable keyring entry is
// compared against the file store's :fallback entry and the newer session
// wins, as Vibe 3.2.7 does (_read_keyring_with_linux_fallback); recency is
// compared by expiry here, where Vibe also compares JWT iat. With no readable
// keyring entry, the file store at $VIBE_HOME/oidc_tokens.json is the
// auto-mode fallback for hosts without a usable keyring backend. A store that
// exists but cannot be read fails closed as unavailable; no entry anywhere
// means setup. The file fallback is read on every platform (Vibe restricts
// its auto fallback to Linux and macOS over SSH; explicit VIBE_TOKEN_STORE=file
// is honored everywhere).
func (r *MistralVibeLoginResolver) resolveOIDC(ctx context.Context) (MistralVibeLogin, MistralVibeLoginState) {
	switch store := strings.ToLower(strings.TrimSpace(r.Getenv(mistralVibeTokenStoreEnv))); store {
	case "keyring":
		entry, state := r.readOIDCKeyringEntry(ctx)
		if entry == nil {
			if state == MistralVibeLoginSetup {
				return MistralVibeLogin{}, state
			}
			return MistralVibeLogin{Kind: MistralVibeLoginOIDC, State: state}, state
		}
		return r.oidcLoginFromEntry(*entry)
	case "file":
		return r.resolveOIDCFile()
	case "memory":
		// A memory store persists nothing another process can consult.
		return MistralVibeLogin{State: MistralVibeLoginUnavailable}, MistralVibeLoginUnavailable
	case "":
	default:
		// Vibe raises on an invalid VIBE_TOKEN_STORE; fail closed the same way.
		return MistralVibeLogin{State: MistralVibeLoginUnavailable}, MistralVibeLoginUnavailable
	}
	entry, state := r.readOIDCKeyringEntry(ctx)
	if entry == nil {
		fileLogin, fileState := r.resolveOIDCFile()
		if fileState != MistralVibeLoginSetup {
			return fileLogin, fileState
		}
		if state == MistralVibeLoginUnavailable {
			return MistralVibeLogin{Kind: MistralVibeLoginOIDC, State: state}, state
		}
		return fileLogin, fileState
	}
	if fallback, ok := r.readOIDCFileFallbackEntry(); ok && mistralVibeExpiryOf(fallback) > mistralVibeExpiryOf(*entry) {
		return r.oidcLoginFromEntry(fallback)
	}
	return r.oidcLoginFromEntry(*entry)
}

// readOIDCKeyringEntry returns the parsed cli-oidc:v1:tokens keyring entry
// with an empty state, or nil with setup (no entry) or unavailable (the store
// cannot be consulted or the entry cannot be parsed).
func (r *MistralVibeLoginResolver) readOIDCKeyringEntry(ctx context.Context) (*mistralVibeOIDCEntry, MistralVibeLoginState) {
	raw, err := r.Keyring(ctx, mistralVibeOIDCService, mistralVibeOIDCAccount)
	if err != nil {
		if errors.Is(err, errMistralVibeKeyringNotFound) {
			return nil, MistralVibeLoginSetup
		}
		return nil, MistralVibeLoginUnavailable
	}
	if strings.TrimSpace(raw) == "" {
		return nil, MistralVibeLoginSetup
	}
	entry, ok := parseMistralVibeOIDCEntry(raw)
	if !ok {
		return nil, MistralVibeLoginUnavailable
	}
	return &entry, ""
}

// readOIDCFileStore reads and validates $VIBE_HOME/oidc_tokens.json
// (FileTokenStore format). The state is empty when the store parsed, setup
// when the file is absent or the home is unresolvable, and unavailable when
// the file exists but is corrupt or an unsupported version.
func (r *MistralVibeLoginResolver) readOIDCFileStore() (map[string]string, MistralVibeLoginState) {
	dir, ok := r.vibeHomeDir()
	if !ok {
		return nil, MistralVibeLoginSetup
	}
	raw, err := r.ReadFile(dir + "/oidc_tokens.json")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, MistralVibeLoginSetup
		}
		return nil, MistralVibeLoginUnavailable
	}
	var store struct {
		Version int               `json:"version"`
		Entries map[string]string `json:"entries"`
	}
	if err := json.Unmarshal(raw, &store); err != nil || store.Version != 1 || store.Entries == nil {
		return nil, MistralVibeLoginUnavailable
	}
	return store.Entries, ""
}

// readOIDCFileFallbackEntry reads only the :fallback entry of the file store,
// for recency comparison against a readable keyring entry. A missing,
// corrupt, or unreadable store yields ok=false: Vibe ignores an invalid
// fallback file while the keyring is readable.
func (r *MistralVibeLoginResolver) readOIDCFileFallbackEntry() (mistralVibeOIDCEntry, bool) {
	entries, state := r.readOIDCFileStore()
	if state != "" {
		return mistralVibeOIDCEntry{}, false
	}
	return parseMistralVibeOIDCEntry(entries[mistralVibeOIDCAccount+":fallback"])
}

// resolveOIDCFile reads the file store as the login source. When both the
// plain and the :fallback entry parse, the newer expiry wins and ties favor
// :fallback, as Vibe's auto mode does; one corrupt entry is ignored when the
// other is valid, and both corrupt fail closed.
func (r *MistralVibeLoginResolver) resolveOIDCFile() (MistralVibeLogin, MistralVibeLoginState) {
	entries, state := r.readOIDCFileStore()
	if state == MistralVibeLoginSetup {
		return MistralVibeLogin{}, state
	}
	if state == MistralVibeLoginUnavailable {
		return MistralVibeLogin{State: state}, state
	}
	plainEntry, plainOK := parseMistralVibeOIDCEntry(entries[mistralVibeOIDCAccount])
	fallbackEntry, fallbackOK := parseMistralVibeOIDCEntry(entries[mistralVibeOIDCAccount+":fallback"])
	switch {
	case plainOK && fallbackOK:
		if mistralVibeExpiryOf(plainEntry) > mistralVibeExpiryOf(fallbackEntry) {
			return r.oidcLoginFromEntry(plainEntry)
		}
		return r.oidcLoginFromEntry(fallbackEntry)
	case plainOK:
		return r.oidcLoginFromEntry(plainEntry)
	case fallbackOK:
		return r.oidcLoginFromEntry(fallbackEntry)
	default:
		_, hasPlain := entries[mistralVibeOIDCAccount]
		_, hasFallback := entries[mistralVibeOIDCAccount+":fallback"]
		if hasPlain || hasFallback {
			// Entries exist but none parse: fail closed.
			return MistralVibeLogin{State: MistralVibeLoginUnavailable}, MistralVibeLoginUnavailable
		}
		return MistralVibeLogin{}, MistralVibeLoginSetup
	}
}

// DefaultMistralVibeLoginResolver wires the resolver to the real process
// environment. The keyring seam dispatches to the store Vibe itself uses on
// each platform: the macOS Keychain via security(1) on darwin, SecretService
// via secret-tool on linux, and Credential Manager on Windows. Platforms
// with no readable store report it as unsupported.
func DefaultMistralVibeLoginResolver() *MistralVibeLoginResolver {
	return &MistralVibeLoginResolver{
		Getenv:   os.Getenv,
		Keyring:  mistralVibePlatformKeyringLookup,
		ReadFile: os.ReadFile,
		HomeDir:  os.UserHomeDir,
		Now:      time.Now,
	}
}

// mistralVibeKeyringLookupTimeout bounds every keyring command so an
// unanswered store or unlock prompt cannot hold the launch guard's session
// slot forever. A lookup that hits the deadline maps to
// errMistralVibeKeyringUnconsultable.
const mistralVibeKeyringLookupTimeout = 5 * time.Second

const osLinux = "linux"

// mistralVibePlatformKeyringLookup dispatches to the platform store Vibe
// writes to (vibe/utils/keyring.py: darwin uses /usr/bin/security, other
// platforms use the Python keyring library, which on linux is SecretService).
func mistralVibePlatformKeyringLookup(ctx context.Context, service, account string) (string, error) {
	switch runtime.GOOS {
	case "darwin":
		return mistralVibeSecurityLookup(ctx, service, account)
	case osLinux:
		return mistralVibeSecretToolLookup(ctx, service, account)
	case osWindows:
		return mistralVibeWindowsLookup(ctx, service, account)
	default:
		return "", errMistralVibeKeyringUnsupported
	}
}

// mistralVibeKeyringCommand runs one keyring lookup command under the lookup
// deadline and classifies the outcome. classify maps a failure, given the
// command's stdout and stderr, to a keyring error; a successful empty output
// means the entry does not exist.
func mistralVibeKeyringCommand(parent context.Context, name string, args []string, classify func(ctx context.Context, stdout, stderr string, err error) error) (string, error) {
	ctx, cancel := context.WithTimeout(parent, mistralVibeKeyringLookupTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		var exitErr *exec.ExitError
		stderr := ""
		if errors.As(err, &exitErr) {
			stderr = string(exitErr.Stderr)
		}
		return "", classify(ctx, string(out), stderr, err)
	}
	v := strings.TrimSpace(string(out))
	if v == "" {
		return "", errMistralVibeKeyringNotFound
	}
	return v, nil
}

// mistralVibeSecretToolLookup reads one SecretService entry via secret-tool.
func mistralVibeSecretToolLookup(ctx context.Context, service, account string) (string, error) {
	return mistralVibeKeyringCommand(ctx, "secret-tool", secretToolLookupArgs(service, account), classifySecretToolError)
}

// secretToolLookupArgs builds the secret-tool lookup argv using the
// "username" attribute, the scheme Python keyring's SecretService backend
// writes for the account name.
func secretToolLookupArgs(service, account string) []string {
	return []string{"lookup", "service", service, "username", account}
}

// classifySecretToolError maps a secret-tool failure to a keyring error. A
// deadline or cancellation maps to unconsultable. A nonzero exit with no
// stderr output means the entry does not exist; a nonzero exit that reports
// on stderr (locked collection, unreachable SecretService) means the store
// itself could not be consulted; any other failure (missing binary) means
// the platform has no SecretService support.
func classifySecretToolError(ctx context.Context, _ string, stderr string, err error) error {
	if ctx.Err() != nil {
		return errMistralVibeKeyringUnconsultable
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if strings.TrimSpace(stderr) == "" {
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
// the store Vibe writes to on darwin.
func mistralVibeSecurityLookup(ctx context.Context, service, account string) (string, error) {
	return mistralVibeKeyringCommand(ctx, "/usr/bin/security", securityLookupArgs(service, account), classifySecurityLookupError)
}

// classifySecurityLookupError maps a security(1) failure to a keyring error,
// mirroring vibe/utils/keyring.py: the not-found substring in the combined
// stdout and stderr means the entry does not exist, any other nonzero exit
// means the Keychain could not be consulted (locked, user interaction not
// allowed), and a missing binary means the platform has no Keychain support.
// A deadline or cancellation maps to unconsultable.
func classifySecurityLookupError(ctx context.Context, stdout, stderr string, err error) error {
	if ctx.Err() != nil {
		return errMistralVibeKeyringUnconsultable
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if strings.Contains(strings.ToLower(stdout+stderr), mistralVibeSecurityNotFoundSubstring) {
			return errMistralVibeKeyringNotFound
		}
		return errMistralVibeKeyringUnconsultable
	}
	return errMistralVibeKeyringUnsupported
}
