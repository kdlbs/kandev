package auth

import (
	"context"
	"database/sql"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/testutil"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

const (
	linkOrigin       = "https://kandev.example.test"
	linkUserEmail    = "operator@example.test"
	linkUserPassword = "operator-password-for-link-fixture"
)

func TestSQLiteSSOLinkSessionReplacement(t *testing.T) {
	runSSOLinkSessionReplacement(t, openBrowserFixtureSQLite)
}

func openBrowserFixtureSQLite(t *testing.T) *sqlx.DB {
	t.Helper()
	conn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "browser.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return sqlx.NewDb(conn, "sqlite3")
}

func TestPostgresSSOLinkSessionReplacement(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	runSSOLinkSessionReplacement(t, func(t *testing.T) *sqlx.DB {
		conn := testutil.OpenIsolatedPostgres(t, dsn)
		conn.SetMaxOpenConns(4)
		return conn
	})
}

func runSSOLinkSessionReplacement(t *testing.T, open func(*testing.T) *sqlx.DB) {
	t.Helper()
	cases := []struct {
		name string
		run  func(*testing.T, *linkReplacementFixture)
	}{
		{"RevocationWins", linkCallbackAfterRevocation},
		{"ReplacementWins", linkCallbackAfterReplacement},
		{"ConcurrentReplacement", func(t *testing.T, f *linkReplacementFixture) { overlappingIssuance(t, f, true) }},
		{"ConcurrentFirstIssuance", func(t *testing.T, f *linkReplacementFixture) { overlappingIssuance(t, f, false) }},
		{"FirstWinnerRevoked", func(t *testing.T, f *linkReplacementFixture) { staleFirstAfterRetirement(t, f, false) }},
		{"FirstWinnerExpired", func(t *testing.T, f *linkReplacementFixture) { staleFirstAfterRetirement(t, f, true) }},
		{"PasswordThenRevocationFencesSSO", passwordThenRevocationFencesSSO},
		{"SSOThenExpiryFencesInvite", ssoThenExpiryFencesInvite},
		{"OffOriginCustomCookie", offOriginCustomCookie},
		{"DelayedInitialPassword", delayedInitialPassword},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, newLinkReplacementFixture(t, open(t))) })
	}
}

type linkReplacementFixture struct {
	svc      *Service
	delivery *BrowserDelivery
	user     *usermodels.User
	binding  *http.Cookie
	clock    time.Time
	secret   string
	adapter  *fixtureSSOAdapter
}

func newLinkReplacementFixture(t *testing.T, conn *sqlx.DB) *linkReplacementFixture {
	t.Helper()
	return newBrowserFixture(t, conn, true)
}

func newBrowserFixture(t *testing.T, conn *sqlx.DB, setupComplete bool) *linkReplacementFixture {
	t.Helper()
	users, cleanup, err := userstore.Provide(conn, conn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	st, err := store.New(conn, conn)
	require.NoError(t, err)
	cfg := &config.Config{}
	cfg.Features.Auth, cfg.Auth.SessionTTLHours, cfg.Auth.CookieName = true, 24, "custom_session"
	svc, err := NewService(t.Context(), Deps{Cfg: cfg, Store: st, Users: users})
	require.NoError(t, err)
	var user *usermodels.User
	if setupComplete {
		var token string
		user, token, err = svc.Setup(t.Context(), linkUserEmail, linkUserPassword, "Operator", "", "")
		require.NoError(t, err)
		legacy, err := st.GetUnboundSessionByTokenHash(t.Context(), HashToken(token))
		require.NoError(t, err)
		require.NoError(t, svc.Logout(t.Context(), legacy.ID, user.ID))
	}
	key := []byte(strings.Repeat("q", 32))
	delivery, err := NewBrowserDelivery(svc, key, linkOrigin)
	require.NoError(t, err)
	f := &linkReplacementFixture{svc: svc, delivery: delivery, user: user, clock: time.Now().UTC(),
		secret: base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("b", 32)))}
	delivery.now = func() time.Time { return f.clock }
	f.binding, err = delivery.BeginBinding(httptest.NewRequest(http.MethodPost, linkOrigin, nil), f.secret)
	require.NoError(t, err)
	_, err = delivery.AdmitReadback(f.request(t, "/"), f.secret)
	require.NoError(t, err)
	policy, err := st.SaveSSOProviderPolicy(t.Context(), store.SSOProviderPolicy{
		SSOProviderKey:  store.SSOProviderKey{PluginID: "fixture", ProviderID: "oidc"},
		SSOProviderPins: store.SSOProviderPins{Issuer: "https://idp.example.test", Endpoint: "https://idp.example.test/authorize"},
		Enabled:         true, DefaultRole: usermodels.RoleMember, AdapterRevision: "rev-1",
	})
	require.NoError(t, err)
	f.adapter = &fixtureSSOAdapter{t: t, service: svc, pins: policyPins(policy)}
	return f
}

func (f *linkReplacementFixture) request(t *testing.T, path string, cookies ...*http.Cookie) *http.Request {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, linkOrigin+path, nil).WithContext(t.Context())
	r.AddCookie(f.binding)
	for _, cookie := range cookies {
		r.AddCookie(cookie)
	}
	return r
}

func (f *linkReplacementFixture) login(t *testing.T, cookies ...*http.Cookie) (*http.Cookie, BrowserAdmission) {
	t.Helper()
	_, issued, err := f.delivery.PasswordLogin(f.request(t, "/", cookies...), linkUserEmail, linkUserPassword, "")
	require.NoError(t, err)
	admission, err := f.delivery.AdmitNavigation(f.request(t, "/", issued))
	require.NoError(t, err)
	require.Equal(t, f.user.ID, admission.Identity.UserID)
	return issued, admission
}

func (f *linkReplacementFixture) callback(t *testing.T, start SSOResponse, cookies ...*http.Cookie) *http.Request {
	t.Helper()
	require.Empty(t, start.Outcome)
	location, err := url.Parse(start.Location)
	require.NoError(t, err)
	state := location.Query().Get("state")
	require.NotEmpty(t, state)
	return f.request(t, "/?state="+url.QueryEscape(state), cookies...)
}

func (f *linkReplacementFixture) assertNoLinkedSubject(t *testing.T) {
	t.Helper()
	_, err := f.svc.store.LookupSSOIdentity(t.Context(), "fixture", "oidc", "fixture-subject")
	require.ErrorIs(t, err, store.ErrNotFound)
}

type heldLinkAdapter struct {
	*fixtureSSOAdapter
	entered chan struct{}
	resume  chan struct{}
}

func (a *heldLinkAdapter) Dispatch(ctx context.Context, in SSOAdapterRequest) (SSOAdapterResult, error) {
	if in.Callback {
		close(a.entered)
		select {
		case <-a.resume:
		case <-ctx.Done():
			return SSOAdapterResult{}, ctx.Err()
		}
	}
	return a.fixtureSSOAdapter.Dispatch(ctx, in)
}

func linkCallbackAfterRevocation(t *testing.T, f *linkReplacementFixture) {
	checkLostLink(t, f, func(_ *http.Cookie, session BrowserAdmission) {
		require.NoError(t, f.svc.Logout(t.Context(), session.Identity.SessionID, f.user.ID))
	})
}

func linkCallbackAfterReplacement(t *testing.T, f *linkReplacementFixture) {
	_, token, err := f.svc.CreateInvite(t.Context(), f.user.ID, "second@example.test", usermodels.RoleMember, 0)
	require.NoError(t, err)
	var winner *http.Cookie
	var second *usermodels.User
	checkLostLink(t, f, func(cookie *http.Cookie, _ BrowserAdmission) {
		second, winner, err = f.delivery.AcceptInvite(f.request(t, "/", cookie), token, "second@example.test", "different-user-password", "Second user", "")
		require.NoError(t, err)
	})
	got, err := f.delivery.AdmitNavigation(f.request(t, "/", winner))
	require.NoError(t, err)
	require.Equal(t, second.ID, got.Identity.UserID)
}

func checkLostLink(t *testing.T, f *linkReplacementFixture, supersede func(*http.Cookie, BrowserAdmission)) {
	t.Helper()
	cookie, original := f.login(t)
	adapter := &heldLinkAdapter{fixtureSSOAdapter: f.adapter, entered: make(chan struct{}), resume: make(chan struct{})}
	flow := NewSSOFlow(f.delivery, adapter)
	start := flow.StartLink(f.request(t, "/", cookie), "fixture", "oidc", "")
	req := f.callback(t, start, cookie)
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	done := make(chan SSOResponse, 1)
	go func() { done <- flow.Callback(req.WithContext(ctx), "fixture", "oidc") }()
	select {
	case <-adapter.entered:
	case <-ctx.Done():
		t.Fatal("callback never reached adapter")
	}
	supersede(cookie, original)
	close(adapter.resume)
	select {
	case denied := <-done:
		require.Equal(t, SSOSessionLost, denied.Outcome)
		require.Nil(t, denied.Cookie)
	case <-ctx.Done():
		t.Fatal("callback did not finish")
	}
	require.Equal(t, 1, f.adapter.callbacks)
	f.assertNoLinkedSubject(t)
}

func overlappingIssuance(t *testing.T, f *linkReplacementFixture, hasPredecessor bool) {
	var cookies []*http.Cookie
	if hasPredecessor {
		predecessor, _ := f.login(t)
		cookies = append(cookies, predecessor)
	}
	r := f.request(t, "/", cookies...)
	left, err := f.delivery.AdmitNavigation(r)
	require.NoError(t, err)
	right, err := f.delivery.AdmitNavigation(r)
	require.NoError(t, err)
	firstWrite, release := make(chan struct{}), make(chan struct{})
	type issuance struct {
		cookie *http.Cookie
		err    error
	}
	winner, loser := make(chan issuance, 1), make(chan issuance, 1)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	go func() {
		cookie, err := f.delivery.Commit(r.WithContext(ctx), left, f.user.ID, "winner", "", func(context.Context, *sqlx.Tx) error {
			close(firstWrite)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		winner <- issuance{cookie, err}
	}()
	select {
	case <-firstWrite:
	case <-ctx.Done():
		t.Fatal("winner did not enter the guarded mutation")
	}
	go func() {
		cookie, err := f.delivery.Commit(r.WithContext(ctx), right, f.user.ID, "loser", "", nil)
		loser <- issuance{cookie, err}
	}()
	close(release)
	won, lost := <-winner, <-loser
	require.NoError(t, won.err)
	require.NotNil(t, won.cookie)
	require.ErrorIs(t, lost.err, store.ErrBrowserPredecessorChanged)
	require.Nil(t, lost.cookie)
	verified, err := f.delivery.AdmitNavigation(f.request(t, "/", won.cookie))
	require.NoError(t, err)
	require.Equal(t, left.revision+1, verified.revision)
}

func (f *linkReplacementFixture) retire(t *testing.T, won BrowserAdmission, expire bool) {
	t.Helper()
	if expire {
		f.clock = f.clock.Add(25 * time.Hour)
		require.NoError(t, f.svc.store.DeleteExpiredSessions(t.Context(), f.clock))
	} else {
		require.NoError(t, f.svc.Logout(t.Context(), won.Identity.SessionID, won.Identity.UserID))
	}
	latest, err := f.delivery.AdmitNavigation(f.request(t, "/"))
	require.NoError(t, err)
	require.Empty(t, latest.Identity.SessionID)
	require.Equal(t, won.revision+1, latest.revision)
}

func staleFirstAfterRetirement(t *testing.T, f *linkReplacementFixture, expire bool) {
	r := f.request(t, "/")
	old, err := f.delivery.AdmitNavigation(r)
	require.NoError(t, err)
	_, winner := f.login(t)
	f.retire(t, winner, expire)
	cookie, err := f.delivery.Commit(r, old, f.user.ID, "stale-first", "", nil)
	require.ErrorIs(t, err, store.ErrBrowserPredecessorChanged)
	require.Nil(t, cookie)
	sessions, err := f.svc.store.ListSessionsByUser(t.Context(), f.user.ID)
	require.NoError(t, err)
	require.Empty(t, sessions)
}

func passwordThenRevocationFencesSSO(t *testing.T, f *linkReplacementFixture) {
	flow := NewSSOFlow(f.delivery, f.adapter)
	startRequest := f.request(t, "/")
	delayed := f.callback(t, flow.Start(startRequest, "fixture", "oidc", ""))
	_, winner := f.login(t)
	f.retire(t, winner, false)
	denied := flow.Callback(delayed, "fixture", "oidc")
	require.Equal(t, SSOExpired, denied.Outcome)
	require.Nil(t, denied.Cookie)
	require.Equal(t, 1, f.adapter.callbacks, "host must consume a current, valid callback before checking browser ownership")
	f.assertNoLinkedSubject(t)
	fresh := f.callback(t, flow.Start(startRequest, "fixture", "oidc", ""))
	completed := flow.Callback(fresh, "fixture", "oidc")
	require.Empty(t, completed.Outcome)
	require.NotNil(t, completed.Cookie)
	verified, err := f.delivery.AdmitNavigation(f.request(t, "/", completed.Cookie))
	require.NoError(t, err)
	require.NotEqual(t, f.user.ID, verified.Identity.UserID)
}

func ssoThenExpiryFencesInvite(t *testing.T, f *linkReplacementFixture) {
	const email = "invited@example.test"
	_, token, err := f.svc.CreateInvite(t.Context(), f.user.ID, email, usermodels.RoleMember, 0)
	require.NoError(t, err)
	r := f.request(t, "/")
	snapshot, err := f.delivery.AdmitNavigation(r)
	require.NoError(t, err)
	user, apply, err := f.svc.prepareInviteAcceptance(t.Context(), token, email, "invited-password", "Invited")
	require.NoError(t, err)
	flow := NewSSOFlow(f.delivery, f.adapter)
	issued := flow.Callback(f.callback(t, flow.Start(r, "fixture", "oidc", "")), "fixture", "oidc")
	require.NotNil(t, issued.Cookie)
	winner, err := f.delivery.AdmitNavigation(f.request(t, "/", issued.Cookie))
	require.NoError(t, err)
	f.retire(t, winner, true)
	cookie, err := f.delivery.Commit(r, snapshot, user.ID, "invite", "", apply)
	require.ErrorIs(t, err, store.ErrBrowserPredecessorChanged)
	require.Nil(t, cookie)
	invite, err := f.svc.InspectInvite(t.Context(), token)
	require.NoError(t, err)
	require.Nil(t, invite.UsedBy)
	_, err = f.svc.users.GetUserByEmail(t.Context(), email)
	require.ErrorIs(t, err, sql.ErrNoRows)
}

func offOriginCustomCookie(t *testing.T, f *linkReplacementFixture) {
	cookie, session := f.login(t)
	const alias = "https://kandev.example.test:8443"
	aliasDelivery, err := NewBrowserDelivery(f.svc, []byte(strings.Repeat("q", 32)), alias)
	require.NoError(t, err)
	r := httptest.NewRequest(http.MethodPost, alias, nil).WithContext(t.Context())
	r.AddCookie(f.binding)
	r.AddCookie(cookie)
	_, refused, err := aliasDelivery.PasswordLogin(r, linkUserEmail, linkUserPassword, "")
	require.ErrorIs(t, err, store.ErrBrowserLeaseRequired)
	require.Nil(t, refused)
	_, err = aliasDelivery.AdmitNavigation(r)
	require.ErrorIs(t, err, store.ErrBrowserLeaseRequired)
	stillLive, err := f.delivery.AdmitNavigation(f.request(t, "/", cookie))
	require.NoError(t, err)
	require.Equal(t, session.Identity.SessionID, stillLive.Identity.SessionID)
}

func delayedInitialPassword(t *testing.T, f *linkReplacementFixture) {
	flow := NewSSOFlow(f.delivery, f.adapter)
	r := f.request(t, "/")
	issuance := flow.Callback(f.callback(t, flow.Start(r, "fixture", "oidc", "")), "fixture", "oidc")
	require.NotNil(t, issuance.Cookie)
	presented := f.request(t, "/", issuance.Cookie)
	admission, err := f.delivery.AdmitNavigation(presented)
	require.NoError(t, err)
	hash, err := HashPassword("delayed-new-password")
	require.NoError(t, err)
	f.login(t, issuance.Cookie)
	require.ErrorIs(t, f.delivery.writeInitialPassword(presented, admission, hash), store.ErrBrowserPredecessorChanged)
	_, err = f.svc.store.GetLocalIdentity(t.Context(), admission.Identity.UserID)
	require.ErrorIs(t, err, store.ErrNotFound)
}
