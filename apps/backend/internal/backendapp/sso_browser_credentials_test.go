package backendapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/persistence/requiredstores"
	userstore "github.com/kandev/kandev/internal/user/store"
)

const (
	ssoTestCallback = testSSOOrigin + "/api/v1/auth/sso/callback/adapter/oidc"
	ssoTestSession  = "kandev_session_8443"
	ssoTestAuthMe   = testSSOOrigin + "/api/v1/auth/me"
)

type ssoCredentialFixture struct {
	conn   *sqlx.DB
	store  *authstore.Store
	svc    *auth.Service
	router *gin.Engine
	token  string
	pat    string
}

func newSSOCredentialFixture(t *testing.T, cookieBase string) ssoCredentialFixture {
	t.Helper()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetMaxOpenConns(1)
	return newSSOCredentialFixtureWithDB(t, cookieBase, conn)
}

func newSSOCredentialFixtureWithDB(t *testing.T, cookieBase string, conn *sqlx.DB) ssoCredentialFixture {
	t.Helper()
	users, closeUserStore, err := userstore.Provide(conn, conn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = closeUserStore() })
	st, err := authstore.New(conn, conn)
	require.NoError(t, err)
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.CookieName = cookieBase
	cfg.Auth.CanonicalOrigin = testSSOOrigin
	log := testLogger(t)
	svc, err := auth.NewService(t.Context(), auth.Deps{Cfg: cfg, Store: st, Users: users, Log: log})
	require.NoError(t, err)
	u, token, err := svc.Setup(t.Context(), "operator@example.test", "operatorPassword123", "Operator", "", "")
	require.NoError(t, err)
	_, pat, err := svc.MintToken(t.Context(), u.ID, "SSO control", 0)
	require.NoError(t, err)
	router := gin.New()
	routes := authhttpmw.NewSSOBrowserRoutes(cfg.Auth.CanonicalOrigin, []string{"192.0.2.10"})
	router.Use(routes.AuthenticateRequests(svc))
	authhttpapi.RegisterRoutes(router, svc, nil, log)
	routes.RegisterRoutes(router, nil)
	return ssoCredentialFixture{conn, st, svc, router, token, pat}
}

func (f ssoCredentialFixture) request(target string, pat bool, cookies ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	for _, cookie := range cookies {
		r.Header.Add("Cookie", cookie)
	}
	if pat {
		r.Header.Set("Authorization", "Bearer "+f.pat)
	}
	return serveSSOBrowserTest(f.router, r)
}

func TestSSOClosedBrowserRoutes(t *testing.T) {
	f := newSSOCredentialFixture(t, "")
	lastSeen := time.Now().UTC().Add(-time.Hour)
	require.NoError(t, updateSSOCredentialTenant(f, lastSeen))
	for _, tc := range []struct {
		path, outcome string
	}{
		{ssoTestCallback + "?sso_error=unavailable&state=private", "expired"},
		{testSSOOrigin + "/api/v1/auth/sso/start/adapter/oidc", "not_allowed"},
	} {
		rec := f.request(tc.path, true, ssoTestSession+"="+f.token)
		require.Equal(t, http.StatusSeeOther, rec.Code)
		require.Equal(t, "/login/sso-outcome?sso_error="+tc.outcome, rec.Header().Get("Location"))
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		require.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
		require.Empty(t, rec.Header().Values("Set-Cookie"))
	}
	session, err := f.store.GetSessionByTokenHash(t.Context(), auth.HashToken(f.token))
	require.NoError(t, err)
	require.Equal(t, lastSeen, session.LastSeenAt)
}

func assertSSOCookieLookupFailure(t *testing.T) {
	t.Helper()
	f := newSSOCredentialFixture(t, "")
	f.router = newApplicationRouter(t, ssoApplicationConfig(), f.svc, requiredstores.NewHealth(ssoRequiredStoreTracker(t), nil, nil))
	r := httptest.NewRequest(http.MethodPost, testSSOOrigin, nil)
	delivery, err := auth.NewBrowserDelivery(f.svc, deriveBrowserProofKey([]byte(t.Name())), testSSOOrigin)
	require.NoError(t, err)
	const secret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	binding, err := delivery.BeginBinding(r, secret)
	require.NoError(t, err)
	r.AddCookie(binding)
	_, err = delivery.AdmitReadback(r, secret)
	require.NoError(t, err)
	_, session, err := delivery.PasswordLogin(r, "operator@example.test", "operatorPassword123", "")
	require.NoError(t, err)
	_, err = f.conn.Exec("DROP TABLE auth_sessions")
	require.NoError(t, err)
	cookie := session.Name + "=" + session.Value
	envelope := binding.Name + "=" + binding.Value
	assertSSOBrowserVariantStatus(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Add("Cookie", envelope+"; "+cookie)
		f.router.ServeHTTP(w, r)
	}), func(v ssoBrowserVariant) int {
		switch v.name {
		case "UntrustedForwarded", "WrongOrigin", "AmbiguousForwardedAuthority":
			return http.StatusUnauthorized
		default:
			return http.StatusServiceUnavailable
		}
	})
	t.Run("LinkPOST", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, testSSOOrigin+"/api/v1/auth/identities/links", strings.NewReader(`{"pluginId":"fixture","providerId":"oidc"}`))
		r.Header.Set("Origin", testSSOOrigin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Add("Cookie", envelope+"; "+cookie)
		rec := serveSSOBrowserTest(f.router, r)
		require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		require.Contains(t, rec.Header().Get("Content-Type"), "application/json")
		require.Empty(t, rec.Header().Values("Set-Cookie"))
	})
	t.Run("PortScopedCookie", func(t *testing.T) {
		assertSSOCredentialHTML(t, f.request(ssoTestCallback+"?state=opaque", true, envelope, cookie))
		pat, err := f.store.GetAPITokenByHash(t.Context(), auth.HashToken(f.pat))
		require.NoError(t, err)
		require.Nil(t, pat.LastUsedAt)
	})
	t.Run("AdjacentAPI", func(t *testing.T) {
		rec := f.request(ssoTestAuthMe, true, envelope, cookie)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Contains(t, rec.Body.String(), `"authenticated":true`)
	})
	t.Run("AdjacentWithoutUsablePAT", func(t *testing.T) {
		rec := f.request(ssoTestAuthMe, false, envelope, cookie)
		require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		require.Contains(t, rec.Header().Get("Content-Type"), "application/json")
	})
	t.Run("RepeatedCookieHeaders", func(t *testing.T) {
		assertSSORepeatedCookieHeaders(t, f, envelope, cookie, session.Name)
	})
	t.Run("CustomCookie", func(t *testing.T) {
		f := newSSOCredentialFixture(t, "custom_session")
		_, err := f.conn.Exec("DROP TABLE auth_sessions")
		require.NoError(t, err)
		assertSSOCredentialHTML(t, f.request(ssoTestCallback, true, "custom_session="+f.token))
	})
	t.Run("TouchDueTenantFailure", func(t *testing.T) {
		f := newSSOCredentialFixture(t, "")
		now := time.Now().UTC()
		lastSeen := now.Add(-time.Hour)
		require.NoError(t, updateSSOCredentialTenant(f, lastSeen))
		f.svc.SetOrgStatusChecker(func(_ context.Context, _ string) (bool, error) {
			return false, errors.New("test tenant lookup failure")
		})
		assertSSOCredentialHTML(t, f.request(ssoTestCallback, true, ssoTestSession+"="+f.token))
		session, err := f.store.GetSessionByTokenHash(t.Context(), auth.HashToken(f.token))
		require.NoError(t, err)
		require.Equal(t, lastSeen, session.LastSeenAt)
		pat, err := f.store.GetAPITokenByHash(t.Context(), auth.HashToken(f.pat))
		require.NoError(t, err)
		require.Nil(t, pat.LastUsedAt)
	})
}

func assertSSORepeatedCookieHeaders(t *testing.T, f ssoCredentialFixture, binding, cookie, name string) {
	t.Helper()
	for _, cookies := range [][]string{{"other=value", cookie}, {cookie, "other=value"}} {
		assertSSOCredentialHTML(t, f.request(ssoTestCallback+"?state=opaque", true, append(cookies, binding)...))
	}
	alternate := name + "=different"
	for _, cookies := range [][]string{{alternate, cookie}, {cookie, alternate}} {
		rec := f.request(ssoTestCallback+"?state=opaque", true, append(cookies, binding)...)
		require.Equal(t, http.StatusSeeOther, rec.Code)
		require.Equal(t, "/login/sso-outcome?sso_error=expired", rec.Header().Get("Location"))
		require.Empty(t, rec.Header().Values("Set-Cookie"))
	}
}

func updateSSOCredentialTenant(f ssoCredentialFixture, lastSeen time.Time) error {
	if _, err := f.conn.Exec("UPDATE users SET org_id = 'sso-test-tenant'"); err != nil {
		return err
	}
	_, err := f.conn.Exec("UPDATE auth_sessions SET last_seen_at = ?", lastSeen)
	return err
}

func assertSSOCredentialHTML(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	require.Empty(t, rec.Header().Values("Set-Cookie"))
	require.Empty(t, rec.Header().Get("Location"))
}
