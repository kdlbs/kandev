package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/testutil"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestPostgresSSOSetupConcurrency(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	runSSOSetupConcurrency(t, func(t *testing.T) *sqlx.DB {
		conn := testutil.OpenIsolatedPostgres(t, dsn)
		conn.SetMaxOpenConns(4)
		return conn
	})
}

func TestSQLiteSSOSetupConcurrency(t *testing.T) {
	runSSOSetupConcurrency(t, openBrowserFixtureSQLite)
}

func runSSOSetupConcurrency(t *testing.T, open func(*testing.T) *sqlx.DB) {
	t.Helper()
	t.Run("PasswordWins", func(t *testing.T) { testPasswordSetupWins(t, newSetupRaceFixture(t, open(t))) })
	t.Run("CompetingProviders", func(t *testing.T) { testSSOCompetingProviders(t, newSetupRaceFixture(t, open(t))) })
	t.Run("RestartAfterCredentialRemoval", func(t *testing.T) { testSSOSetupRestart(t, newSetupRaceFixture(t, open(t))) })
}

type setupRaceFixture struct {
	*linkReplacementFixture
	flow    *SSOFlow
	conn    *sqlx.DB
	adapter *setupRaceAdapter
}

func newSetupRaceFixture(t *testing.T, conn *sqlx.DB) setupRaceFixture {
	t.Helper()
	f := newBrowserFixture(t, conn, false)
	a := &setupRaceAdapter{svc: f.svc, gates: map[string]setupCallbackGate{}}
	for _, plugin := range []string{"first", "second"} {
		_, err := f.svc.store.SaveSSOProviderPolicy(t.Context(), store.SSOProviderPolicy{
			SSOProviderKey:  store.SSOProviderKey{PluginID: plugin, ProviderID: "oidc"},
			SSOProviderPins: store.SSOProviderPins{Issuer: "https://idp.example.test", Endpoint: "https://idp.example.test/authorize"},
			Enabled:         true, DefaultRole: usermodels.RoleMember, AdapterRevision: "setup-fixture",
			Admission: store.SSOAdmissionRules{RoleRules: []store.SSORoleRule{{Group: "admins", Role: usermodels.RoleAdmin}}},
		})
		require.NoError(t, err)
	}
	return setupRaceFixture{linkReplacementFixture: f, flow: NewSSOFlow(f.delivery, a), conn: conn, adapter: a}
}

func (f setupRaceFixture) newBrowser(t *testing.T, seed string) *http.Request {
	t.Helper()
	secret := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat(seed, 32)))
	r := httptest.NewRequest(http.MethodGet, linkOrigin, nil).WithContext(t.Context())
	binding, err := f.delivery.BeginBinding(r, secret)
	require.NoError(t, err)
	r.AddCookie(binding)
	_, err = f.delivery.AdmitReadback(r, secret)
	require.NoError(t, err)
	return r
}

func (f setupRaceFixture) start(t *testing.T, plugin string, r *http.Request) *http.Request {
	t.Helper()
	start := f.flow.Start(r, plugin, "oidc", "")
	require.Empty(t, start.Outcome, "eligible first-admin adapter must be admitted in ModeSetup")
	redirect, err := url.Parse(start.Location)
	require.NoError(t, err)
	callback := r.Clone(r.Context())
	callback.URL.RawQuery = url.Values{"state": {redirect.Query().Get("state")}}.Encode()
	return callback
}

func (f setupRaceFixture) launch(t *testing.T, plugin string, callback *http.Request) <-chan SSOResponse {
	t.Helper()
	gate := f.adapter.gates[plugin]
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	done := make(chan SSOResponse, 1)
	go func() { done <- f.flow.Callback(callback.WithContext(ctx), plugin, "oidc") }()
	select {
	case <-gate.entered:
	case <-ctx.Done():
		t.Fatal("setup did not dispatch to the admitted adapter")
	}
	return done
}

func testPasswordSetupWins(t *testing.T, f setupRaceFixture) {
	f.adapter.gates["first"] = newSetupCallbackGate()
	callback := f.start(t, "first", f.newBrowser(t, "a"))
	done := f.launch(t, "first", callback)
	user, issued, err := f.delivery.PasswordSetup(f.newBrowser(t, "b"), linkUserEmail, linkUserPassword, "Password wins", "")
	require.NoError(t, err)
	require.NotNil(t, issued)
	require.Equal(t, userstore.DefaultUserID, user.ID)
	close(f.adapter.gates["first"].resume)
	denied := <-done
	require.Equal(t, SSOExpired, denied.Outcome)
	require.Nil(t, denied.Cookie)
	f.checkSingleSetup(t)
	_, err = f.svc.store.LookupSSOIdentity(t.Context(), "first", "oidc", "fixture-first")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func testSSOCompetingProviders(t *testing.T, f setupRaceFixture) {
	f.adapter.gates["first"], f.adapter.gates["second"] = newSetupCallbackGate(), newSetupCallbackGate()
	first := f.start(t, "first", f.newBrowser(t, "a"))
	second := f.start(t, "second", f.newBrowser(t, "b"))
	winner, loser := f.launch(t, "first", first), f.launch(t, "second", second)
	close(f.adapter.gates["first"].resume)
	result := <-winner
	require.Equal(t, "/", result.Location)
	require.NotNil(t, result.Cookie)
	close(f.adapter.gates["second"].resume)
	denied := <-loser
	require.Equal(t, SSOExpired, denied.Outcome)
	require.Nil(t, denied.Cookie)
	f.checkSingleSetup(t)
	link, err := f.svc.store.LookupSSOIdentity(t.Context(), "first", "oidc", "fixture-first")
	require.NoError(t, err)
	require.Equal(t, userstore.DefaultUserID, link.UserID)
	_, err = f.svc.store.LookupSSOIdentity(t.Context(), "second", "oidc", "fixture-second")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func testSSOSetupRestart(t *testing.T, f setupRaceFixture) {
	callback := f.start(t, "first", f.newBrowser(t, "a"))
	issued := f.flow.Callback(callback, "first", "oidc")
	require.NotNil(t, issued.Cookie)
	f.checkSingleSetup(t)
	require.NoError(t, f.svc.store.WithAuthMutation(t.Context(), func(tx *sqlx.Tx) error {
		return store.DeleteSSOProviderIdentities(t.Context(), tx, "first", "oidc")
	}))
	reopened, err := store.New(f.conn, f.conn)
	require.NoError(t, err)
	restarted, err := NewService(t.Context(), Deps{Cfg: f.svc.cfg, Store: reopened, Users: f.svc.users})
	require.NoError(t, err)
	require.Equal(t, ModeEnabled, restarted.Mode())
	_, _, err = restarted.Setup(t.Context(), linkUserEmail, linkUserPassword, "Already initialized", "", "")
	require.ErrorIs(t, err, ErrSetupNotAvailable)
}

func (f setupRaceFixture) checkSingleSetup(t *testing.T) {
	t.Helper()
	complete, err := f.svc.store.SetupCompleted(t.Context())
	require.NoError(t, err)
	require.True(t, complete)
	var accounts, sessions int
	require.NoError(t, f.conn.Get(&accounts, `SELECT COUNT(*) FROM users`))
	require.NoError(t, f.conn.Get(&sessions, `SELECT COUNT(*) FROM auth_sessions`))
	require.Equal(t, 1, accounts)
	require.Equal(t, 1, sessions)
	account, err := f.svc.users.GetUser(t.Context(), userstore.DefaultUserID)
	require.NoError(t, err)
	require.Equal(t, usermodels.RoleAdmin, account.Role)
}

type setupCallbackGate struct{ entered, resume chan struct{} }

func newSetupCallbackGate() setupCallbackGate {
	return setupCallbackGate{entered: make(chan struct{}), resume: make(chan struct{})}
}

type setupRaceAdapter struct {
	svc   *Service
	gates map[string]setupCallbackGate
}

func (a *setupRaceAdapter) Select(ctx context.Context, plugin, provider string) (SSOAdapterPins, error) {
	return a.svc.SelectApprovedSSOAdapter(ctx, plugin, provider, "setup-fixture")
}

func (a *setupRaceAdapter) Dispatch(ctx context.Context, in SSOAdapterRequest) (SSOAdapterResult, error) {
	if !in.Callback {
		query := url.Values{"state": {in.State}, "redirect_uri": {in.RedirectURI}, "response_type": {"code"}}
		return SSOAdapterResult{Location: in.Pins.Endpoint + "?" + query.Encode()}, nil
	}
	if gate, held := a.gates[in.PluginID]; held {
		close(gate.entered)
		select {
		case <-gate.resume:
		case <-ctx.Done():
			return SSOAdapterResult{}, ctx.Err()
		}
	}
	assertion, err := json.Marshal(SSOAssertion{
		Version: 2, AuthProvider: in.ProviderID, Issuer: in.Pins.Issuer, Binding: in.Binding,
		Subject: "fixture-" + in.PluginID, Email: in.PluginID + "-setup@example.test", EmailVerified: true,
		Groups: []string{"admins"},
	})
	return SSOAdapterResult{Assertion: assertion}, err
}

func (a *setupRaceAdapter) PrepareAccount(ctx context.Context, in SSOAdapterRequest, assertion SSOAssertion) (SSOAccountCommit, error) {
	return a.svc.PrepareApprovedSSOSignIn(ctx, in, assertion, nil)
}
