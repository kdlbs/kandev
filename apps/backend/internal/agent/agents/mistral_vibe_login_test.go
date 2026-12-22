package agents

import (
	"context"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeVibeLoginSources scripts every resolver seam without touching the real
// environment, keyring, or filesystem.
type fakeVibeLoginSources struct {
	env           map[string]string
	keyring       map[string]string // service + "\x00" + account -> value
	keyringErrors map[string]error
	keyringErr    error
	dotenv        string
	files         map[string]string // full path -> content (e.g. oidc_tokens.json)
	home          string
	now           time.Time
}

func (f *fakeVibeLoginSources) resolver() *MistralVibeLoginResolver {
	return &MistralVibeLoginResolver{
		Getenv: func(k string) string { return f.env[k] },
		Keyring: func(_ context.Context, service, account string) (string, error) {
			if err := f.keyringErrors[service+"\x00"+account]; err != nil {
				return "", err
			}
			if f.keyringErr != nil {
				return "", f.keyringErr
			}
			v, ok := f.keyring[service+"\x00"+account]
			if !ok {
				return "", errMistralVibeKeyringNotFound
			}
			return v, nil
		},
		ReadFile: func(path string) ([]byte, error) {
			if path == f.home+"/.vibe/.env" && f.dotenv != "" {
				return []byte(f.dotenv), nil
			}
			if v, ok := f.files[path]; ok {
				return []byte(v), nil
			}
			return nil, os.ErrNotExist
		},
		HomeDir: func() (string, error) { return f.home, nil },
		Now:     func() time.Time { return f.now },
	}
}

var vibeLoginTestNow = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

const vibeLoginTestToken = "sk-vibe-test-token"

func vibeKeyringKey(service, account string) string { return service + "\x00" + account }

func TestMistralVibeLoginPrecedence_EnvBeatsAll(t *testing.T) {
	f := &fakeVibeLoginSources{
		env:     map[string]string{"MISTRAL_API_KEY": vibeLoginTestToken},
		keyring: map[string]string{vibeKeyringKey("ai.mistral.vibe", "MISTRAL_API_KEY"): "keyring-token"},
		dotenv:  "MISTRAL_API_KEY=dotenv-token\n",
		home:    "/home/u",
		now:     vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReady {
		t.Fatalf("state = %q, want ready", login.State)
	}
	if login.Kind != MistralVibeLoginEnv {
		t.Fatalf("kind = %q, want env", login.Kind)
	}
	if login.Token != vibeLoginTestToken {
		t.Fatalf("token = %q, want env token", login.Token)
	}
}

func TestMistralVibeLoginPrecedence_KeyringThenLegacy(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe", "MISTRAL_API_KEY"): "current-token",
			vibeKeyringKey("vibe", "MISTRAL_API_KEY"):            "legacy-token",
		},
		dotenv: "MISTRAL_API_KEY=dotenv-token\n",
		home:   "/home/u",
		now:    vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.Kind != MistralVibeLoginKeyring || login.Token != "current-token" {
		t.Fatalf("login = %+v, want current keyring service to win", login)
	}

	f.keyring = map[string]string{vibeKeyringKey("vibe", "MISTRAL_API_KEY"): "legacy-token"}
	login = f.resolver().Resolve()
	if login.Kind != MistralVibeLoginKeyring || login.Token != "legacy-token" {
		t.Fatalf("login = %+v, want legacy keyring service fallback", login)
	}
}

func TestMistralVibeLoginPrecedence_DotEnvBeatsOIDC(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): vibeOIDCPayload("oidc-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
		},
		dotenv: "MISTRAL_API_KEY=dotenv-token\n",
		home:   "/home/u",
		now:    vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.Kind != MistralVibeLoginDotEnv || login.Token != "dotenv-token" {
		t.Fatalf("login = %+v, want dotenv over OIDC", login)
	}
}

func TestMistralVibeLoginPrecedence_OIDCLastResort(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): vibeOIDCPayload("oidc-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReady || login.Kind != MistralVibeLoginOIDC {
		t.Fatalf("login = %+v, want ready OIDC", login)
	}
	if login.Token != "oidc-token" {
		t.Fatalf("login = %+v, want the OIDC access token", login)
	}
}

func TestMistralVibeReadOnly_ExpiredOIDCRequiresReauth(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): vibeOIDCPayload("oidc-token", vibeEpoch(vibeLoginTestNow.Add(-time.Hour))),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReauth {
		t.Fatalf("state = %q, want reauth_required", login.State)
	}
	if login.Token != "" {
		t.Fatalf("expired credential must not be returned, got %q", login.Token)
	}
}

// --- read-only contract ----------------------------------------------------------

func TestMistralVibeReadOnly_ProjectionExcludesCredential(t *testing.T) {
	f := &fakeVibeLoginSources{
		env:  map[string]string{"MISTRAL_API_KEY": vibeLoginTestToken},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	kind, state := login.Projection()
	if kind != MistralVibeLoginEnv || state != MistralVibeLoginReady {
		t.Fatalf("projection = (%q, %q)", kind, state)
	}
	projected := string(kind) + string(state)
	if strings.Contains(projected, vibeLoginTestToken) {
		t.Fatal("projection must never contain the credential value")
	}
}

func TestMistralVibeReadOnly_NothingFoundIsSetup(t *testing.T) {
	f := &fakeVibeLoginSources{keyring: map[string]string{}, home: "/home/u", now: vibeLoginTestNow}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginSetup {
		t.Fatalf("state = %q, want setup_required", login.State)
	}
	if login.Token != "" {
		t.Fatal("no credential may be returned")
	}
}

func TestMistralVibeStoreUnavailable_UnsupportedKeyring(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyringErr: errMistralVibeKeyringUnsupported,
		home:       "/home/u",
		now:        vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginUnavailable {
		t.Fatalf("state = %q, want unavailable", login.State)
	}
	if login.Token != "" {
		t.Fatal("no credential may be returned")
	}
}

func TestMistralVibeStoreUnavailable_DotEnvStillWorksWhenKeyringDown(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyringErr: errMistralVibeKeyringUnsupported,
		dotenv:     "MISTRAL_API_KEY=dotenv-token\n",
		home:       "/home/u",
		now:        vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReady || login.Kind != MistralVibeLoginDotEnv {
		t.Fatalf("login = %+v, want dotenv fallback when keyring is down", login)
	}
}

func TestClassifySecretToolError_SilentExitIsNotFound(t *testing.T) {
	err := classifySecretToolError(context.Background(), "", "", &exec.ExitError{})
	if !errors.Is(err, errMistralVibeKeyringNotFound) {
		t.Fatalf("err = %v, want keyring not found", err)
	}
}

func TestClassifySecretToolError_StderrMessageIsUnconsultable(t *testing.T) {
	err := classifySecretToolError(context.Background(), "", "Cannot autolaunch D-Bus without X11 $DISPLAY", &exec.ExitError{})
	if !errors.Is(err, errMistralVibeKeyringUnconsultable) {
		t.Fatalf("err = %v, want keyring unconsultable", err)
	}
}

func TestClassifySecretToolError_MissingBinaryIsUnsupported(t *testing.T) {
	err := classifySecretToolError(context.Background(), "", "", &exec.Error{Name: "secret-tool", Err: exec.ErrNotFound})
	if !errors.Is(err, errMistralVibeKeyringUnsupported) {
		t.Fatalf("err = %v, want keyring unsupported", err)
	}
}

// A lookup that hits its deadline must read as an unconsultable store, not
// as a missing entry: a killed secret-tool exits with no stderr, which the
// silent-exit rule would otherwise misclassify as not-found.
func TestClassifySecretToolError_DeadlineIsUnconsultable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := classifySecretToolError(ctx, "", "", &exec.ExitError{})
	if !errors.Is(err, errMistralVibeKeyringUnconsultable) {
		t.Fatalf("err = %v, want keyring unconsultable", err)
	}
}

func TestMistralVibeStoreUnavailable_UnconsultableKeyring(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyringErr: errMistralVibeKeyringUnconsultable,
		home:       "/home/u",
		now:        vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginUnavailable {
		t.Fatalf("state = %q, want unavailable", login.State)
	}
}

func TestMistralVibeReadOnly_NonNumericExpiryRequiresReauth(t *testing.T) {
	// A present but non-numeric expiry cannot be proven: the login must be
	// re-established (reauth), not treated as absent.
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): `{"access_token":"oidc-token","expires_at":"not-a-date"}`,
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReauth {
		t.Fatalf("state = %q, want reauth_required for an unproven expiry", login.State)
	}
}

func TestSecretToolLookupArgsUsesUsernameAttribute(t *testing.T) {
	args := secretToolLookupArgs("ai.mistral.vibe", "MISTRAL_API_KEY")
	want := []string{"lookup", "service", "ai.mistral.vibe", "username", "MISTRAL_API_KEY"}
	if strings.Join(args, " ") != strings.Join(want, " ") {
		t.Errorf("secretToolLookupArgs = %v, want %v", args, want)
	}
}

// Vibe on darwin reads the Keychain through security(1) with these exact
// arguments; the resolver must ask the same store the same way.
func TestSecurityLookupArgsMirrorVibe(t *testing.T) {
	args := securityLookupArgs("ai.mistral.vibe", "MISTRAL_API_KEY")
	want := []string{"find-generic-password", "-s", "ai.mistral.vibe", "-a", "MISTRAL_API_KEY", "-w"}
	if strings.Join(args, " ") != strings.Join(want, " ") {
		t.Errorf("securityLookupArgs = %v, want %v", args, want)
	}
}

func TestClassifySecurityLookupError_NotFoundSubstringIsNotFound(t *testing.T) {
	err := classifySecurityLookupError(context.Background(), "",
		"security: SecKeychainSearchCopyNext: The specified item could not be found in the keychain.",
		&exec.ExitError{})
	if !errors.Is(err, errMistralVibeKeyringNotFound) {
		t.Fatalf("err = %v, want keyring not found", err)
	}
}

func TestClassifySecurityLookupError_OtherExitIsUnconsultable(t *testing.T) {
	err := classifySecurityLookupError(context.Background(), "",
		"security: user interaction is not allowed",
		&exec.ExitError{})
	if !errors.Is(err, errMistralVibeKeyringUnconsultable) {
		t.Fatalf("err = %v, want keyring unconsultable", err)
	}
}

func TestClassifySecurityLookupError_MissingBinaryIsUnsupported(t *testing.T) {
	err := classifySecurityLookupError(context.Background(), "", "",
		&exec.Error{Name: "security", Err: exec.ErrNotFound})
	if !errors.Is(err, errMistralVibeKeyringUnsupported) {
		t.Fatalf("err = %v, want keyring unsupported", err)
	}
}

func TestClassifySecurityLookupError_DeadlineIsUnconsultable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := classifySecurityLookupError(ctx, "",
		"security: SecKeychainSearchCopyNext: The specified item could not be found in the keychain.",
		&exec.ExitError{})
	if !errors.Is(err, errMistralVibeKeyringUnconsultable) {
		t.Fatalf("err = %v, want keyring unconsultable", err)
	}
}

// An OIDC entry that exists but cannot be parsed is an unreadable login,
// not an absent one: the state is unavailable, not setup_required.
func TestMistralVibeReadOnly_CorruptOIDCEntryIsUnavailable(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): `not-json`,
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginUnavailable {
		t.Fatalf("state = %q, want unavailable", login.State)
	}
}

// --- real Vibe payload shape (verified against the mistral-vibe 3.1.4 and
// 3.2.7 source distributions: OidcTokens.model_dump_json() stores expires_at
// as a unix epoch float and no headers) -------------------------------------

func vibeEpoch(t time.Time) float64 { return float64(t.Unix()) }

// vibeEpochJSON renders a unix epoch float the way pydantic serializes it:
// integral floats keep a trailing ".0".
func vibeEpochJSON(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// vibeOIDCPayload renders the stored cli-oidc:v1:tokens payload the way Vibe
// writes it (OidcTokens.model_dump_json() in vibe/setup/auth/_oidc_credentials.py).
func vibeOIDCPayload(token string, expiresAt float64) string {
	return `{"version":1,"issuer":"https://auth.mistral.ai","client_id":"cid","audience":"aud","subject":"u1","access_token":` +
		strconv.Quote(token) + `,"refresh_token":"rt","id_token":"idt","expires_at":` +
		vibeEpochJSON(expiresAt) + `,"nonce":null,"id_token_expires_at":null,"tenant":null,"session_id":"s1"}`
}

// vibeTokenStoreFile renders a $VIBE_HOME/oidc_tokens.json store file
// (FileTokenStore format: {"version":1,"entries":{key: json-string}}).
func vibeTokenStoreFile(entries map[string]string) string {
	quoted := make([]string, 0, len(entries))
	for k, v := range entries {
		quoted = append(quoted, strconv.Quote(k)+":"+strconv.Quote(v))
	}
	sort.Strings(quoted)
	return `{"version":1,"entries":{` + strings.Join(quoted, ",") + `}}`
}

func TestMistralVibeReadOnly_RealVibePayloadParses(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): vibeOIDCPayload("oidc-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReady || login.Kind != MistralVibeLoginOIDC || login.Token != "oidc-token" {
		t.Fatalf("login = %+v, want ready OIDC with token from a real Vibe payload", login)
	}
}

func TestMistralVibeReadOnly_RealVibePayload314Shape(t *testing.T) {
	// 3.1.4 predates the session_id field; the payload must still parse.
	payload := `{"version":1,"issuer":"https://auth.mistral.ai","client_id":"cid","audience":"aud","subject":"u1","access_token":"oidc-token","refresh_token":"rt","id_token":"idt","expires_at":` +
		vibeEpochJSON(vibeEpoch(vibeLoginTestNow.Add(time.Hour))) + `,"nonce":null,"id_token_expires_at":null,"tenant":null}`
	f := &fakeVibeLoginSources{
		keyring: map[string]string{vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): payload},
		home:    "/home/u",
		now:     vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReady || login.Token != "oidc-token" {
		t.Fatalf("login = %+v, want ready OIDC from the 3.1.4 payload shape", login)
	}
}

func TestMistralVibeReadOnly_MissingExpiryIsReauth(t *testing.T) {
	payload := `{"version":1,"access_token":"oidc-token"}`
	f := &fakeVibeLoginSources{
		keyring: map[string]string{vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): payload},
		home:    "/home/u",
		now:     vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReauth {
		t.Fatalf("state = %q, want reauth_required when expiry cannot be proven", login.State)
	}
}

func TestMistralVibeReadOnly_OIDCFileStoreFallback(t *testing.T) {
	// Auto mode on a host without a keyring backend: Vibe 3.2.7 keeps the
	// login in $VIBE_HOME/oidc_tokens.json and the resolver must read it.
	f := &fakeVibeLoginSources{
		keyring: map[string]string{},
		files: map[string]string{
			"/home/u/.vibe/oidc_tokens.json": vibeTokenStoreFile(map[string]string{
				"cli-oidc:v1:tokens": vibeOIDCPayload("file-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
			}),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReady || login.Kind != MistralVibeLoginOIDC || login.Token != "file-token" {
		t.Fatalf("login = %+v, want ready OIDC from the file store", login)
	}
}

func TestMistralVibeReadOnly_FileStoreFallbackEntryWinsTie(t *testing.T) {
	// Vibe's auto mode prefers the :fallback entry on ties (only auto mode
	// writes it); equal expiries must resolve to the fallback token.
	expiry := vibeEpoch(vibeLoginTestNow.Add(time.Hour))
	f := &fakeVibeLoginSources{
		keyring: map[string]string{},
		files: map[string]string{
			"/home/u/.vibe/oidc_tokens.json": vibeTokenStoreFile(map[string]string{
				"cli-oidc:v1:tokens":          vibeOIDCPayload("plain-token", expiry),
				"cli-oidc:v1:tokens:fallback": vibeOIDCPayload("fallback-token", expiry),
			}),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.Token != "fallback-token" {
		t.Fatalf("token = %q, want the :fallback entry to win the tie", login.Token)
	}
}

func TestMistralVibeReadOnly_FileStoreNewerPlainEntryWins(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{},
		files: map[string]string{
			"/home/u/.vibe/oidc_tokens.json": vibeTokenStoreFile(map[string]string{
				"cli-oidc:v1:tokens":          vibeOIDCPayload("plain-token", vibeEpoch(vibeLoginTestNow.Add(2*time.Hour))),
				"cli-oidc:v1:tokens:fallback": vibeOIDCPayload("fallback-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
			}),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.Token != "plain-token" {
		t.Fatalf("token = %q, want the newer plain entry to win", login.Token)
	}
}

func TestMistralVibeReadOnly_TokenStoreEnvFileSkipsKeyring(t *testing.T) {
	f := &fakeVibeLoginSources{
		env: map[string]string{"VIBE_TOKEN_STORE": "file"},
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): vibeOIDCPayload("keyring-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
		},
		files: map[string]string{
			"/home/u/.vibe/oidc_tokens.json": vibeTokenStoreFile(map[string]string{
				"cli-oidc:v1:tokens": vibeOIDCPayload("file-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
			}),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.Token != "file-token" {
		t.Fatalf("token = %q, want VIBE_TOKEN_STORE=file to skip the keyring", login.Token)
	}
}

func TestMistralVibeReadOnly_TokenStoreEnvKeyringSkipsFile(t *testing.T) {
	f := &fakeVibeLoginSources{
		env:     map[string]string{"VIBE_TOKEN_STORE": "keyring"},
		keyring: map[string]string{},
		files: map[string]string{
			"/home/u/.vibe/oidc_tokens.json": vibeTokenStoreFile(map[string]string{
				"cli-oidc:v1:tokens": vibeOIDCPayload("file-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
			}),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginSetup {
		t.Fatalf("state = %q, want setup_required when VIBE_TOKEN_STORE=keyring ignores the file", login.State)
	}
}

func TestMistralVibeReadOnly_TokenStoreEnvMemoryIsUnavailable(t *testing.T) {
	// A memory store persists nothing another process can read, so the store
	// is unconsultable rather than empty.
	f := &fakeVibeLoginSources{
		env: map[string]string{"VIBE_TOKEN_STORE": "memory"},
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): vibeOIDCPayload("keyring-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginUnavailable {
		t.Fatalf("state = %q, want unavailable: a memory store cannot be consulted", login.State)
	}
}

func TestMistralVibeReadOnly_NewerFileFallbackSupersedesExpiredKeyring(t *testing.T) {
	// Vibe 3.2.7 writes the file :fallback entry when a keyring write fails
	// during refresh, so it can hold a newer session than the keyring entry.
	// A readable but expired keyring entry must not mask the newer file login.
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): vibeOIDCPayload("stale-keyring-token", vibeEpoch(vibeLoginTestNow.Add(-time.Hour))),
		},
		files: map[string]string{
			"/home/u/.vibe/oidc_tokens.json": vibeTokenStoreFile(map[string]string{
				"cli-oidc:v1:tokens:fallback": vibeOIDCPayload("fresh-file-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
			}),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReady || login.Token != "fresh-file-token" {
		t.Fatalf("login = %+v, want the newer file :fallback session to win", login)
	}
}

func TestMistralVibeReadOnly_OlderFileFallbackDoesNotSupersedeKeyring(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): vibeOIDCPayload("keyring-token", vibeEpoch(vibeLoginTestNow.Add(2*time.Hour))),
		},
		files: map[string]string{
			"/home/u/.vibe/oidc_tokens.json": vibeTokenStoreFile(map[string]string{
				"cli-oidc:v1:tokens:fallback": vibeOIDCPayload("older-file-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
			}),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.Token != "keyring-token" {
		t.Fatalf("token = %q, want the newer keyring entry to win", login.Token)
	}
}

func TestMistralVibeReadOnly_InvalidTokenStoreEnvIsUnavailable(t *testing.T) {
	f := &fakeVibeLoginSources{
		env: map[string]string{"VIBE_TOKEN_STORE": "bogus"},
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): vibeOIDCPayload("keyring-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginUnavailable {
		t.Fatalf("state = %q, want unavailable for an invalid VIBE_TOKEN_STORE (Vibe raises too)", login.State)
	}
}

func TestMistralVibeReadOnly_ExplicitKeyringLookupFailureIsUnavailable(t *testing.T) {
	f := &fakeVibeLoginSources{
		env:     map[string]string{"VIBE_TOKEN_STORE": "keyring"},
		keyring: map[string]string{},
		keyringErrors: map[string]error{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): errMistralVibeKeyringUnconsultable,
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginUnavailable {
		t.Fatalf("state = %q, want unavailable when the explicit keyring lookup fails", login.State)
	}
}

func TestMistralVibeReadOnly_AutoModeUsesFileWhenOIDCKeyringIsUnavailable(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{},
		keyringErrors: map[string]error{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): errMistralVibeKeyringUnsupported,
		},
		files: map[string]string{
			"/home/u/.vibe/oidc_tokens.json": vibeTokenStoreFile(map[string]string{
				"cli-oidc:v1:tokens:fallback": vibeOIDCPayload("file-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour))),
			}),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReady || login.Token != "file-token" {
		t.Fatalf("login = %+v, want the auto-mode file fallback", login)
	}
}

func TestMistralVibeReadOnly_CorruptTokenStoreFileIsUnavailable(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{},
		files:   map[string]string{"/home/u/.vibe/oidc_tokens.json": "not-json"},
		home:    "/home/u",
		now:     vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginUnavailable {
		t.Fatalf("state = %q, want unavailable for a corrupt token store file (fail closed)", login.State)
	}
}

func TestMistralVibeReadOnly_UnsupportedTokenStoreFileVersion(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{},
		files: map[string]string{
			"/home/u/.vibe/oidc_tokens.json": `{"version":2,"entries":{}}`,
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginUnavailable {
		t.Fatalf("state = %q, want unavailable for an unsupported store file version", login.State)
	}
}

func TestMistralVibeReadOnly_HexEncodedLegacyEntryParses(t *testing.T) {
	// macOS security(1) prints legacy non-ASCII entries as hex; Vibe decodes
	// them (_decode_stored_json) and so must the resolver.
	payload := vibeOIDCPayload("oidc-token", vibeEpoch(vibeLoginTestNow.Add(time.Hour)))
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): hex.EncodeToString([]byte(payload)),
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReady || login.Token != "oidc-token" {
		t.Fatalf("login = %+v, want ready OIDC from a hex-encoded legacy entry", login)
	}
}
