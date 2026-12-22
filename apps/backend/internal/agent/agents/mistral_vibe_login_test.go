package agents

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// fakeVibeLoginSources scripts every resolver seam without touching the real
// environment, keyring, or filesystem.
type fakeVibeLoginSources struct {
	env        map[string]string
	keyring    map[string]string // service + "\x00" + account -> value
	keyringErr error
	dotenv     string
	home       string
	now        time.Time
}

func (f *fakeVibeLoginSources) resolver() *MistralVibeLoginResolver {
	return &MistralVibeLoginResolver{
		Getenv: func(k string) string { return f.env[k] },
		Keyring: func(service, account string) (string, error) {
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
			return nil, errors.New("not found")
		},
		HomeDir: func() (string, error) { return f.home, nil },
		Now:     func() time.Time { return f.now },
	}
}

var vibeLoginTestNow = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

const vibeLoginTestToken = "sk-vibe-test-token"

func vibeKeyringKey(service, account string) string { return service + "\x00" + account }

// --- RED 1: precedence ---------------------------------------------------------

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
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): `{"access_token":"oidc-token","expires_at":"2027-01-01T00:00:00Z"}`,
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
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): `{"access_token":"oidc-token","expires_at":"2027-01-01T00:00:00Z","headers":{"x-tenant":"t1"}}`,
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReady || login.Kind != MistralVibeLoginOIDC {
		t.Fatalf("login = %+v, want ready OIDC", login)
	}
	if login.Token != "oidc-token" || login.Headers["x-tenant"] != "t1" {
		t.Fatalf("login = %+v, want OIDC token and tenant headers", login)
	}
}

// --- RED 3: expired OIDC ---------------------------------------------------------

func TestMistralVibeReadOnly_ExpiredOIDCRequiresReauth(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): `{"access_token":"oidc-token","expires_at":"2020-01-01T00:00:00Z"}`,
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

// --- RED: store unavailable --------------------------------------------------------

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

// --- RED: secret-tool failure classification -------------------------------------

func TestClassifySecretToolError_SilentExitIsNotFound(t *testing.T) {
	err := classifySecretToolError(context.Background(), &exec.ExitError{})
	if !errors.Is(err, errMistralVibeKeyringNotFound) {
		t.Fatalf("err = %v, want keyring not found", err)
	}
}

func TestClassifySecretToolError_StderrMessageIsUnconsultable(t *testing.T) {
	err := classifySecretToolError(context.Background(), &exec.ExitError{Stderr: []byte("Cannot autolaunch D-Bus without X11 $DISPLAY")})
	if !errors.Is(err, errMistralVibeKeyringUnconsultable) {
		t.Fatalf("err = %v, want keyring unconsultable", err)
	}
}

func TestClassifySecretToolError_MissingBinaryIsUnsupported(t *testing.T) {
	err := classifySecretToolError(context.Background(), &exec.Error{Name: "secret-tool", Err: exec.ErrNotFound})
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
	err := classifySecretToolError(ctx, &exec.ExitError{})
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

// --- RED: unparseable OIDC expiry --------------------------------------------------

func TestMistralVibeReadOnly_UnparseableOIDCExpiryRequiresReauth(t *testing.T) {
	f := &fakeVibeLoginSources{
		keyring: map[string]string{
			vibeKeyringKey("ai.mistral.vibe.oidc", "cli-oidc:v1:tokens"): `{"access_token":"oidc-token","expires_at":"not-a-date"}`,
		},
		home: "/home/u",
		now:  vibeLoginTestNow,
	}
	login := f.resolver().Resolve()
	if login.State != MistralVibeLoginReauth {
		t.Fatalf("state = %q, want reauth_required", login.State)
	}
}

// Python keyring's SecretService backend stores the account name under the
// "username" attribute (keyring backend.py default scheme), which is what
// `vibe login` writes on Linux. Looking up the "account" attribute never
// matches those items, so keyring-only logins were missed.
func TestSecretToolLookupArgsUsesUsernameAttribute(t *testing.T) {
	args := secretToolLookupArgs("ai.mistral.vibe", "MISTRAL_API_KEY")
	want := []string{"lookup", "service", "ai.mistral.vibe", "username", "MISTRAL_API_KEY"}
	if strings.Join(args, " ") != strings.Join(want, " ") {
		t.Errorf("secretToolLookupArgs = %v, want %v", args, want)
	}
}

// --- RED: macOS Keychain lookup (mirrors vibe/utils/keyring.py) ------------------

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
	err := classifySecurityLookupError(context.Background(),
		"security: SecKeychainSearchCopyNext: The specified item could not be found in the keychain.",
		&exec.ExitError{})
	if !errors.Is(err, errMistralVibeKeyringNotFound) {
		t.Fatalf("err = %v, want keyring not found", err)
	}
}

func TestClassifySecurityLookupError_OtherExitIsUnconsultable(t *testing.T) {
	err := classifySecurityLookupError(context.Background(),
		"security: user interaction is not allowed",
		&exec.ExitError{})
	if !errors.Is(err, errMistralVibeKeyringUnconsultable) {
		t.Fatalf("err = %v, want keyring unconsultable", err)
	}
}

func TestClassifySecurityLookupError_MissingBinaryIsUnsupported(t *testing.T) {
	err := classifySecurityLookupError(context.Background(), "",
		&exec.Error{Name: "security", Err: exec.ErrNotFound})
	if !errors.Is(err, errMistralVibeKeyringUnsupported) {
		t.Fatalf("err = %v, want keyring unsupported", err)
	}
}

func TestClassifySecurityLookupError_DeadlineIsUnconsultable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := classifySecurityLookupError(ctx,
		"security: SecKeychainSearchCopyNext: The specified item could not be found in the keychain.",
		&exec.ExitError{})
	if !errors.Is(err, errMistralVibeKeyringUnconsultable) {
		t.Fatalf("err = %v, want keyring unconsultable", err)
	}
}
