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
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/auth"
	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/marketplace"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	"github.com/kandev/kandev/internal/webapp"
)

const fixtureProviderKey = "fixture/oidc"

type ssoFixtureSite struct {
	Origin         string `json:"origin"`
	Email          string `json:"email"`
	PackageDigest  string `json:"packageDigest,omitempty"`
	SourceID       string `json:"sourceId,omitempty"`
	SourceURL      string `json:"sourceUrl,omitempty"`
	StagingOrigin  string `json:"stagingOrigin,omitempty"`
	ApprovedPlugin string `json:"approvedPlugin,omitempty"`
	OtherPlugin    string `json:"otherPlugin,omitempty"`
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
	switch os.Getenv("KANDEV_SSO_FIXTURE_MODE") {
	case "settings":
		sites = []ssoFixtureSite{startSSOSettingsFixture(t, assets)}
	case "native":
		sites = []ssoFixtureSite{startSSONativeSettingsFixture(t, assets)}
	case "setup":
		sites = []ssoFixtureSite{startSSOSetupBrowserFixture(t, assets)}
	default:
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
	site := serveSSOSettingsFixture(t, assets, p)
	return ssoFixtureSite{Origin: site.URL, Email: "operator@example.test"}
}

func startSSONativeSettingsFixture(t *testing.T, assets fs.FS) ssoFixtureSite {
	t.Helper()
	f := newSSOCredentialFixture(t, "fixture_session")
	operator, err := f.conn.Exec(`UPDATE users SET is_operator = 1 WHERE email = 'operator@example.test'`)
	require.NoError(t, err)
	count, err := operator.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	flags := config.FeaturesConfig{Auth: true, MultiTenancy: true}
	native, digest, source := startSSONativeFixture(t, db.NewPool(f.conn, f.conn), flags)
	plugins.RegisterRoutes(f.router, native, nil, testLogger(t))
	p := routeParams{router: f.router, authSvc: f.svc, features: flags, services: &Services{Plugins: native}, log: testLogger(t)}
	site := serveSSOSettingsFixture(t, assets, p)
	return ssoFixtureSite{Origin: site.URL, Email: "operator@example.test", PackageDigest: digest, SourceID: source.ID, SourceURL: source.URL}
}

func serveSSOSettingsFixture(t *testing.T, assets fs.FS, p routeParams) *httptest.Server {
	t.Helper()
	handler := webapp.NewHandler(assets, webAppHandlerOptions(p)...)
	p.router.NoRoute(func(c *gin.Context) { handler.ServeHTTP(c.Writer, c.Request) })
	site := httptest.NewTLSServer(p.router)
	t.Cleanup(site.Close)
	return site
}

func startSSONativeFixture(t *testing.T, pool *db.Pool, flags config.FeaturesConfig) (*plugins.Service, string, *marketplace.SourceRecord) {
	t.Helper()
	cfg := &config.Config{HomeDir: t.TempDir(), Features: flags}
	archive, err := os.Open(os.Getenv("KANDEV_SSO_FIXTURE_PACKAGE"))
	require.NoError(t, err)
	defer func() { _ = archive.Close() }()
	dir := filepath.Join(cfg.HomeDir, "plugins")
	extracted, err := pkgtar.Install(archive, dir)
	require.NoError(t, err)
	require.NoError(t, pluginstore.NewFSStore(dir).Save(&pluginstore.Record{
		Manifest: *extracted.Manifest, Status: plugins.StatusActive, InstallPath: extracted.InstallPath,
		PackageSHA256: extracted.PackageSHA256, ChecksumsSHA256: extracted.ChecksumsSHA256,
	}))
	index := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"schema_version":1,"source":{"name":"Disposable source"},"plugins":[]}`)
	}))
	t.Cleanup(index.Close)
	sources, err := marketplace.NewSourceStore(pool)
	require.NoError(t, err)
	source, err := sources.Add("Disposable source", index.URL)
	require.NoError(t, err)
	svc, cleanup, err := plugins.Provide(cfg, pool, nil, nil, testLogger(t))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, cleanup()) })
	return svc, extracted.PackageSHA256, source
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
	adapter := seedE2ESSOAdapter(t, f, issuer, label, email)
	flow := auth.NewSSOFlow(delivery, adapter)
	availability := agentctlclient.NewAvailability(nil, testLogger(t))
	availability.MarkAvailable()
	p := routeParams{
		router: router, authSvc: f.svc, browserBoot: &protectedBrowserBoot{routes: routes, delivery: delivery, flow: flow},
		features: config.FeaturesConfig{Auth: true}, log: testLogger(t),
		agentRuntimeAvailability: availability,
	}
	p.browserBoot.offers = func(ctx context.Context) []auth.SSOProvider { return adapter.offers(ctx, nil) }
	p.browserBoot.linkOffers = func(ctx context.Context, org string) []auth.SSOProvider { return adapter.offers(ctx, &org) }
	p.browserBoot.adapterActive = func(key authstore.SSOProviderKey, revision string) bool {
		return key.PluginID+"/"+key.ProviderID == fixtureProviderKey && revision == policyFixtureRevision
	}
	f.svc.SetSSOAdapterAvailability(p.browserBoot.adapterActive)
	router.Use(corsMiddleware(), routes.AuthenticateRequests(f.svc, delivery))
	routes.RegisterRoutes(router, flow)
	p.browserBoot.register(p)
	router.GET("/api/v1/_test/sso/dispatches", func(c *gin.Context) {
		adapter.mu.Lock()
		count := adapter.dispatches
		adapter.mu.Unlock()
		c.JSON(http.StatusOK, gin.H{"count": count})
	})
	authhttpapi.RegisterRoutes(router, f.svc, nil, p.log, p.browserBoot.credentialTransport())
	authhttpapi.RegisterSSOApprovalRoutes(router, f.svc, func() []authhttpapi.SSODeclaration {
		return []authhttpapi.SSODeclaration{{
			SSOProviderKey: authstore.SSOProviderKey{PluginID: "fixture", ProviderID: "oidc"},
			Label:          "Fixture OIDC", Revision: policyFixtureRevision,
		}}
	}, origin, nil)
	router.GET("/api/v1/_test/sso/current", func(c *gin.Context) {
		var current struct {
			SessionID string `db:"session_id" json:"sessionId"`
			Slot      string `db:"name" json:"slot"`
			Revision  int64  `db:"revision" json:"revision"`
		}
		err := f.conn.GetContext(c.Request.Context(), &current, `SELECT owner.session_id, slot.name, owner.revision
			FROM auth_browser_owners AS owner JOIN auth_browser_slots AS slot ON slot.session_id = owner.session_id
			JOIN auth_sessions AS sess ON sess.id = owner.session_id AND sess.token_sha256 = slot.token_sha256`)
		if err != nil {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.JSON(http.StatusOK, current)
	})
	router.POST("/api/v1/_test/sso/revoke-current", func(c *gin.Context) {
		var current struct {
			ID     string `db:"id"`
			UserID string `db:"user_id"`
		}
		ctx := c.Request.Context()
		if err := f.conn.GetContext(ctx, &current, `SELECT sess.id, sess.user_id FROM auth_sessions AS sess
			JOIN auth_browser_owners AS owner ON owner.session_id = sess.id`); err != nil {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		if err := f.svc.Logout(ctx, current.ID, current.UserID); err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		c.Status(http.StatusNoContent)
	})
	router.POST("/api/v1/_test/sso/expire-current", func(c *gin.Context) {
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
	router.POST("/api/v1/_test/sso/near-renewal", func(c *gin.Context) {
		ctx := c.Request.Context()
		if err := f.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
			// A browser can keep its previous envelope after its short
			// confirmation window has passed.
			if _, err := tx.ExecContext(ctx, `DELETE FROM auth_browser_leases`); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `UPDATE auth_browser_owners SET lease_until = ?`, time.Now().UTC().Add(f.svc.SessionTTL()-time.Minute))
			return err
		}); err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		c.Status(http.StatusNoContent)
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
	fence                  uint64
	dispatches             int
}

func seedE2ESSOAdapter(t *testing.T, f ssoCredentialFixture, issuer, subject, email string) *ssoE2EAdapter {
	t.Helper()
	policy, err := f.store.SaveSSOProviderPolicy(t.Context(), authstore.SSOProviderPolicy{
		SSOProviderKey:  authstore.SSOProviderKey{PluginID: "fixture", ProviderID: "oidc"},
		SSOProviderPins: authstore.SSOProviderPins{Issuer: issuer, Endpoint: issuer + "/authorize"},
		Label:           "Fixture OIDC", DefaultRole: usermodels.RoleMember, AdapterRevision: policyFixtureRevision, Enabled: true,
	})
	require.NoError(t, err)
	return &ssoE2EAdapter{svc: f.svc, issuer: issuer, subject: subject, email: email, attempts: map[string]string{}, fence: uint64(policy.Fence)}
}

func (a *ssoE2EAdapter) offers(ctx context.Context, org *string) []auth.SSOProvider {
	key := authstore.SSOProviderKey{PluginID: "fixture", ProviderID: "oidc"}
	if offer, ok := a.svc.ApprovedSSOOffer(ctx, key, policyFixtureRevision, "Fixture OIDC", org); ok {
		return []auth.SSOProvider{offer}
	}
	return nil
}

func (a *ssoE2EAdapter) Select(_ context.Context, plugin, provider string) (auth.SSOAdapterPins, error) {
	if plugin+"/"+provider != fixtureProviderKey {
		return auth.SSOAdapterPins{}, auth.SSOExpired
	}
	return auth.SSOAdapterPins{Issuer: a.issuer, Endpoint: a.issuer + "/authorize", Fence: a.fence, AdapterRevision: policyFixtureRevision, Enabled: true}, nil
}

func (a *ssoE2EAdapter) Dispatch(_ context.Context, in auth.SSOAdapterRequest) (auth.SSOAdapterResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.dispatches++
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
	return a.svc.PrepareApprovedSSOSignIn(ctx, in, assertion, nil)
}
