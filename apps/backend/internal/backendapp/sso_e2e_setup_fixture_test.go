//go:build ssofixture

package backendapp

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/webapp"
)

func startSSOSetupBrowserFixture(t *testing.T, assets fs.FS) ssoFixtureSite {
	t.Helper()
	router := gin.New()
	site := httptest.NewUnstartedServer(router)
	cfg := ssoApplicationConfig()
	cfg.Auth.CanonicalOrigin = "https://" + site.Listener.Addr().String()
	executable, err := os.Executable()
	require.NoError(t, err)
	binary := filepath.Join(t.TempDir(), "setup-adapter")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "./internal/plugins/runtime/testdata/fixtureplugin")
	cmd.Dir = filepath.Dir(filepath.Dir(executable))
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", output)
	contents, err := os.ReadFile(binary)
	require.NoError(t, err)
	d := prepareStagedSSOSandbox(t, cfg, contents)
	d.stage(t, false, false)
	staging := serveSSOPreAuthReview(t, assets, d)
	svc, adapters := d.restart(t)
	routes := authhttpmw.NewSSOBrowserRoutes(cfg.Auth.CanonicalOrigin, nil)
	boot, err := newProductionBrowserBoot(cfg, routes, svc, adapters, deriveBrowserProofKey([]byte(t.Name())))
	require.NoError(t, err)
	p := routeParams{router: router, authSvc: svc, browserBoot: boot, features: cfg.Features,
		services: &Services{Plugins: adapters, Org: d.orgs}, log: testLogger(t)}
	router.Use(corsMiddleware(), routes.AuthenticateRequests(svc, boot.delivery))
	routes.RegisterRoutes(router, boot.flow)
	boot.register(p)
	authhttpapi.RegisterRoutes(router, svc, nil, p.log, boot.credentialTransport())
	d.registerSetupFixtureObservations(router)
	handler := webapp.NewHandler(assets, webAppHandlerOptions(p)...)
	router.NoRoute(func(c *gin.Context) { handler.ServeHTTP(c.Writer, c.Request) })
	site.StartTLS()
	t.Cleanup(site.Close)
	return ssoFixtureSite{Origin: site.URL, StagingOrigin: staging.URL, ApprovedPlugin: d.approved.ID, OtherPlugin: d.other.ID,
		Email: "production-wiring-fixture@example.test"}
}

func serveSSOPreAuthReview(t *testing.T, assets fs.FS, d *stagedSSOSetupSandbox) *httptest.Server {
	t.Helper()
	router := gin.New()
	router.Use(authhttpmw.Middleware(d.stagingAuth))
	catalog := func() []authhttpapi.SSODeclaration {
		return []authhttpapi.SSODeclaration{
			{SSOProviderKey: authstore.SSOProviderKey{PluginID: d.approved.ID, ProviderID: "oidc"}, Label: d.approved.ID, Revision: d.approved.AgentToolPolicyVersion},
			{SSOProviderKey: authstore.SSOProviderKey{PluginID: d.other.ID, ProviderID: "oidc"}, Label: d.other.ID, Revision: d.other.AgentToolPolicyVersion},
		}
	}
	authhttpapi.RegisterSSOApprovalRoutes(router, d.stagingAuth, catalog, d.cfg.Auth.CanonicalOrigin, nil)
	p := routeParams{router: router, authSvc: d.stagingAuth, log: testLogger(t)}
	return serveSSOSettingsFixture(t, assets, p)
}

func (d *stagedSSOSetupSandbox) registerSetupFixtureObservations(router *gin.Engine) {
	router.POST("/api/v1/_test/sso/deny-setup", func(c *gin.Context) {
		d.deny.Store(c.Query("deny") == "1")
		c.Status(http.StatusNoContent)
	})
	router.GET("/api/v1/_test/sso/setup-state", func(c *gin.Context) {
		ctx := c.Request.Context()
		completed, err := d.store.SetupCompleted(ctx)
		if err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		winning, err := d.store.GetSSOProviderPolicy(ctx, authstore.SSOProviderKey{PluginID: d.approved.ID, ProviderID: "oidc"})
		if err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		remaining, err := d.store.GetSSOProviderPolicy(ctx, authstore.SSOProviderKey{PluginID: d.other.ID, ProviderID: "oidc"})
		if err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		var sessions []struct {
			ID       string `db:"id" json:"id"`
			Revision int64  `db:"revision" json:"revision"`
			Slot     string `db:"name" json:"slot"`
		}
		err = d.conn.SelectContext(ctx, &sessions, `SELECT sess.id, slot.name, owner.revision
			FROM auth_browser_owners AS owner JOIN auth_browser_slots AS slot ON slot.session_id = owner.session_id
			JOIN auth_sessions AS sess ON sess.id = owner.session_id AND sess.token_sha256 = slot.token_sha256
			ORDER BY sess.created_at, sess.id`)
		if err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		c.JSON(http.StatusOK, gin.H{"completed": completed, "winningStaged": winning.SetupDefaultOrg,
			"otherStaged": remaining.SetupDefaultOrg, "sessions": sessions})
	})
}
