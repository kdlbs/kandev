//go:build ssofixture

package backendapp

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/webapp"
)

const fixtureProviderKey = "fixture/oidc"

type ssoFixtureSite struct {
	Origin string `json:"origin"`
	Email  string `json:"email"`
}

// This exact-name Go test is the disposable Playwright host. It cannot be
// selected by a production executable or runtime profile.
func TestSSODisposableBrowserFixture(t *testing.T) {
	dist := os.Getenv("KANDEV_SSO_FIXTURE_DIST")
	require.NotEmpty(t, dist)
	assets := os.DirFS(dist)
	_, err := os.Stat(dist + "/index.html")
	require.NoError(t, err)
	var sites []ssoFixtureSite
	if os.Getenv("KANDEV_SSO_FIXTURE_MODE") == "settings" {
		sites = []ssoFixtureSite{startSSOSettingsFixture(t, assets)}
	} else {
		sites = startSSOFlowFixtures(t, assets)
	}
	ready, err := json.Marshal(sites)
	require.NoError(t, err)
	fmt.Printf("SSO_FIXTURE_JSON %s\n", ready)
	ctx, cancel := signal.NotifyContext(t.Context(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	<-ctx.Done()
}

func startSSOFlowFixtures(t *testing.T, assets fs.FS) []ssoFixtureSite {
	t.Helper()
	idp := httptest.NewTLSServer(http.HandlerFunc(ssoFixtureAuthorize))
	t.Cleanup(idp.Close)
	issuer := strings.Replace(idp.URL, "127.0.0.1", "localhost", 1)
	return []ssoFixtureSite{
		startSSOBrowserFixture(t, assets, issuer, "first"),
		startSSOBrowserFixture(t, assets, issuer, "second"),
	}
}

func startSSOSettingsFixture(t *testing.T, assets fs.FS) ssoFixtureSite {
	t.Helper()
	f := newSSOCredentialFixture(t, "fixture_session")
	catalog := func() []authhttpapi.SSODeclaration {
		return []authhttpapi.SSODeclaration{{
			SSOProviderKey: authstore.SSOProviderKey{PluginID: "fixture", ProviderID: "oidc"},
			Label:          "Fixture OIDC", Revision: policyFixtureRevision,
		}}
	}
	authhttpapi.RegisterSSOApprovalRoutes(f.router, f.svc, catalog, testSSOOrigin, nil)
	p := routeParams{router: f.router, authSvc: f.svc, features: config.FeaturesConfig{Auth: true}, log: testLogger(t)}
	handler := webapp.NewHandler(assets, webAppHandlerOptions(p)...)
	f.router.NoRoute(func(c *gin.Context) { handler.ServeHTTP(c.Writer, c.Request) })
	site := httptest.NewTLSServer(f.router)
	t.Cleanup(site.Close)
	return ssoFixtureSite{Origin: site.URL, Email: "operator@example.test"}
}

func startSSOBrowserFixture(t *testing.T, assets fs.FS, issuer, label string) ssoFixtureSite {
	t.Helper()
	f := newSSOCredentialFixture(t, "fixture_session")
	router := gin.New()
	site := httptest.NewUnstartedServer(router)
	origin := "https://" + site.Listener.Addr().String()
	email := label + "-sso@example.test"
	key := make([]byte, 32)
	copy(key, "disposable-sso-fixture:"+label)
	delivery, err := auth.NewBrowserDelivery(f.svc, key, origin)
	require.NoError(t, err)
	routes := authhttpmw.NewSSOBrowserRoutes(origin, nil)
	adapter := &ssoE2EAdapter{svc: f.svc, issuer: issuer, subject: label, email: email, attempts: map[string]string{}}
	flow := auth.NewSSOFlow(delivery, adapter)
	p := routeParams{
		router: router, authSvc: f.svc, browserBoot: &protectedBrowserBoot{routes: routes, delivery: delivery},
		features: config.FeaturesConfig{Auth: true}, log: testLogger(t),
	}
	router.Use(corsMiddleware(), func(c *gin.Context) {
		if admission, err := delivery.AdmitNavigation(c.Request); err == nil && admission.Identity.SessionID != "" {
			authn.SetOnGin(c, admission.Identity)
		}
	})
	routes.RegisterRoutes(router, flow)
	p.browserBoot.register(p)
	authhttpapi.RegisterRoutes(router, f.svc, nil, p.log)
	router.POST("/__sso_fixture/expire-current", func(c *gin.Context) {
		result, err := f.conn.ExecContext(c.Request.Context(), `UPDATE auth_sessions SET expires_at = ?
			WHERE id IN (SELECT session_id FROM auth_browser_owners)`, time.Now().UTC().Add(-time.Hour))
		if err == nil {
			var expired int64
			expired, err = result.RowsAffected()
			if err == nil && expired == 1 {
				c.Status(http.StatusNoContent)
				return
			}
		}
		c.Status(http.StatusInternalServerError)
	})
	router.GET("/api/v1/app-state", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, initialBrowserBoot(c.Request, p, webapp.ClassifyRoute(c.Query("path"))))
	})
	handler := webapp.NewHandler(assets, webAppHandlerOptions(p)...)
	router.NoRoute(func(c *gin.Context) { handler.ServeHTTP(c.Writer, c.Request) })
	site.StartTLS()
	t.Cleanup(site.Close)
	return ssoFixtureSite{Origin: origin, Email: email}
}

func ssoFixtureAuthorize(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	target, err := url.Parse(query.Get("redirect_uri"))
	if err != nil || r.URL.Path != "/authorize" || target.Scheme != "https" || target.Hostname() != "127.0.0.1" ||
		r.Header.Get("Cookie") != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	target.RawQuery = url.Values{"state": {query.Get("state")}, "code": {"fixture-code"}}.Encode()
	http.Redirect(w, r, target.String(), http.StatusSeeOther)
}

type ssoE2EAdapter struct {
	svc                    *auth.Service
	issuer, subject, email string
	mu                     sync.Mutex
	attempts               map[string]string
}

func (a *ssoE2EAdapter) Select(_ context.Context, plugin, provider string) (auth.SSOAdapterPins, error) {
	if plugin+"/"+provider != fixtureProviderKey {
		return auth.SSOAdapterPins{}, auth.SSOExpired
	}
	return auth.SSOAdapterPins{Issuer: a.issuer, Endpoint: a.issuer + "/authorize", Fence: 1, Enabled: true}, nil
}

func (a *ssoE2EAdapter) Dispatch(_ context.Context, in auth.SSOAdapterRequest) (auth.SSOAdapterResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !in.Callback {
		a.attempts[in.State] = in.Binding
		query := url.Values{"state": {in.State}, "redirect_uri": {in.RedirectURI}, "response_type": {"code"}}
		return auth.SSOAdapterResult{Location: in.Pins.Endpoint + "?" + query.Encode()}, nil
	}
	query, err := url.ParseQuery(in.Query)
	if err != nil || query.Get("code") != "fixture-code" || a.attempts[in.State] != in.Binding || in.Binding == "" {
		return auth.SSOAdapterResult{Failure: auth.SSOExpired}, nil
	}
	delete(a.attempts, in.State)
	assertion, err := json.Marshal(auth.SSOAssertion{
		Version: 2, AuthProvider: in.ProviderID, Issuer: a.issuer, Subject: a.subject, Binding: in.Binding,
		Email: a.email, EmailVerified: true,
	})
	return auth.SSOAdapterResult{Assertion: assertion}, err
}

func (a *ssoE2EAdapter) PrepareAccount(ctx context.Context, in auth.SSOAdapterRequest, assertion auth.SSOAssertion) (auth.SSOAccountCommit, error) {
	return a.svc.PrepareSSOSignIn(ctx, in, assertion, auth.SSOSignInTarget{Guard: func(context.Context, *sqlx.Tx) error { return nil }})
}
