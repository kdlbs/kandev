package backendapp

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/pkgtar/pkgtartest"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
	"github.com/kandev/kandev/internal/webapp"
)

const productionTestPlugin = "kandev-sso-intents-test"
const productionTestSSO = "/api/v1/auth/sso/"

func TestSSOProductionIntents(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "intent-adapter")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "../plugins/runtime/testdata/fixtureplugin")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", output)
	bytes, err := os.ReadFile(binary)
	require.NoError(t, err)
	t.Run("EnabledOfferAndDispatch", func(t *testing.T) {
		f := newProductionIntentFixture(t, bytes)
		state := f.offeredAuth(t)
		require.Equal(t, string(auth.ModeEnabled), state.Mode)
		require.Len(t, state.SSOProviders, 1)
		offer := state.SSOProviders[0]
		require.Equal(t, productionTestPlugin+"/oidc", offer.Key)
		start := f.request(t, http.MethodGet, offer.InitiateURL, "")
		location := f.authorize(t, start)
		f.revokePasswordSuccessor(t)
		controllerDenied := f.request(t, http.MethodGet, location.RequestURI(), "")
		require.Equal(t, "/login/sso-outcome?sso_error=expired", controllerDenied.Header().Get("Location"))
		require.Empty(t, controllerDenied.Header().Values("Set-Cookie"))
		_, err := f.store.LookupSSOIdentity(t.Context(), productionTestPlugin, "oidc", "production-wiring-fixture-user")
		require.ErrorIs(t, err, authstore.ErrNotFound)
		location = f.authorize(t, f.request(t, http.MethodGet, offer.InitiateURL, ""))
		result := f.request(t, http.MethodGet, location.RequestURI(), "")
		require.Equal(t, http.StatusSeeOther, result.Code)
		require.Equal(t, "/", result.Header().Get("Location"))
		require.Len(t, result.Result().Cookies(), 1)
		require.NoError(t, result.Result().Body.Close())
		identity, err := f.store.LookupSSOIdentity(t.Context(), productionTestPlugin, "oidc", "production-wiring-fixture-user")
		require.NoError(t, err)
		require.NotEmpty(t, identity.UserID)
	})
	t.Run("SetupEligibleDispatch", func(t *testing.T) { testSetupEligibleDispatch(t, bytes) })
	t.Run("SetupToLoginDispatch", func(t *testing.T) { testSetupToLoginDispatch(t, bytes) })
}

type productionIntentFixture struct {
	p       routeParams
	store   *authstore.Store
	origin  string
	idp     *httptest.Server
	cookies []*http.Cookie
}

func newProductionIntentFixture(t *testing.T, binary []byte) *productionIntentFixture {
	t.Helper()
	cfg := ssoApplicationConfig()
	cfg.HomeDir = t.TempDir()
	cfg.Auth.SessionTTLHours = 24
	writer, err := db.OpenSQLite(filepath.Join(cfg.HomeDir, "ssotest.sqlite"))
	require.NoError(t, err)
	conn := sqlx.NewDb(writer, "sqlite3")
	t.Cleanup(func() { _ = conn.Close() })
	users, closeUsers, err := userstore.Provide(conn, conn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = closeUsers() })
	st, err := authstore.New(conn, conn)
	require.NoError(t, err)
	svc, err := auth.NewService(t.Context(), auth.Deps{Cfg: cfg, Store: st, Users: users})
	require.NoError(t, err)
	_, _, err = svc.Setup(t.Context(), "operator@example.test", "operatorPassword123", "Operator", "", "")
	require.NoError(t, err)
	pluginService, closePlugins, err := plugins.Provide(cfg, db.NewPool(conn, conn), nil, nil, testLogger(t))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closePlugins()) })
	installed := installProductionIntentAdapter(t, pluginService, productionTestPlugin, binary)
	idp := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		params := r.URL.Query()
		target, err := url.Parse(params.Get("redirect_uri"))
		if err != nil || r.URL.Path != "/authorize" || target.Scheme+"://"+target.Host != cfg.Auth.CanonicalOrigin {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		target.RawQuery = url.Values{"state": {params.Get("state")}, "code": {"fixture-code"}}.Encode()
		http.Redirect(w, r, target.String(), http.StatusSeeOther)
	}))
	t.Cleanup(idp.Close)
	_, err = st.SaveSSOProviderPolicy(t.Context(), authstore.SSOProviderPolicy{
		SSOProviderKey:  authstore.SSOProviderKey{PluginID: productionTestPlugin, ProviderID: "oidc"},
		SSOProviderPins: authstore.SSOProviderPins{Issuer: idp.URL, Endpoint: idp.URL + "/authorize"},
		AdapterRevision: installed.AgentToolPolicyVersion, Enabled: true, DefaultRole: usermodels.RoleMember,
	})
	require.NoError(t, err)
	return initProductionIntentRouter(t, cfg, svc, pluginService, st, idp)
}

func installProductionIntentAdapter(t *testing.T, service *plugins.Service, id string, binary []byte) *pluginstore.Record {
	t.Helper()
	manifest := fmt.Sprintf(`id: %s
api_version: 2
version: 1.0.0
display_name: Fixture IdP
capabilities: {auth: true}
webhooks:
  - {key: sso-start, access: authenticated}
  - {key: sso-callback, access: authenticated}
auth_providers:
  - {id: oidc, display_name: Fixture IdP, initiate: sso-start, callback: sso-callback}
runtime:
  type: binary
  executables:
    %s-%s: server/plugin
`, id, runtime.GOOS, runtime.GOARCH)
	var archive bytes.Buffer
	require.NoError(t, pkgtartest.WritePackage(&archive, map[string][]byte{"manifest.yaml": []byte(manifest), "server/plugin": binary}))
	_, err := service.Install(t.Context(), &archive)
	require.NoError(t, err)
	require.True(t, service.SSOAdapterReady(id))
	admitted, err := service.Get(id)
	require.NoError(t, err)
	require.NotEmpty(t, admitted.AgentToolPolicyVersion)
	return admitted
}

func initProductionIntentRouter(t *testing.T, cfg *config.Config, svc *auth.Service, pSvc *plugins.Service, st *authstore.Store, idp *httptest.Server) *productionIntentFixture {
	t.Helper()
	router := gin.New()
	routes := authhttpmw.NewSSOBrowserRoutes(cfg.Auth.CanonicalOrigin, nil)
	transport, err := newProductionBrowserBoot(cfg, routes, svc, pSvc, deriveBrowserProofKey([]byte(t.Name())))
	require.NoError(t, err)
	p := routeParams{router: router, authSvc: svc, browserBoot: transport, services: &Services{Plugins: pSvc}, log: testLogger(t)}
	router.Use(routes.AuthenticateRequests(svc, transport.delivery))
	routes.RegisterRoutes(router, transport.flow)
	transport.register(p)
	authhttpapi.RegisterRoutes(router, svc, nil, p.log, transport.credentialTransport())
	f := &productionIntentFixture{p: p, origin: cfg.Auth.CanonicalOrigin, store: st, idp: idp}
	return f.freshBrowser(t, "A")
}

func (f *productionIntentFixture) freshBrowser(t *testing.T, digit string) *productionIntentFixture {
	t.Helper()
	browser := *f
	browser.cookies = nil
	proof := `"secret":"` + strings.Repeat(digit, 42) + `A"`
	bound := browser.request(t, http.MethodPost, "/api/v1/auth/browser/binding", "{"+proof+"}")
	require.Equal(t, http.StatusNoContent, bound.Code, bound.Body.String())
	delivery := bound.Result()
	browser.cookies = delivery.Cookies()
	require.NoError(t, delivery.Body.Close())
	require.Len(t, browser.cookies, 1)
	read := browser.request(t, http.MethodPost, "/api/v1/auth/browser/readback", "{"+proof+`,"path":"/"}`)
	require.Equal(t, http.StatusNoContent, read.Code)
	return &browser
}

func (f *productionIntentFixture) offeredAuth(t *testing.T) auth.StatePayload {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, f.origin+"/", nil).WithContext(t.Context())
	return initialBrowserBoot(req, f.p, webapp.ClassifyRoute("/")).InitialState[bootAuthKey].(auth.StatePayload)
}

func (f *productionIntentFixture) request(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, f.origin+path, strings.NewReader(body)).WithContext(t.Context())
	if method == http.MethodPost {
		req.Header.Set("Origin", f.origin)
		req.Header.Set("Content-Type", "application/json")
	}
	for _, cookie := range f.cookies {
		req.AddCookie(cookie)
	}
	return serveSSOBrowserTest(f.p.router, req)
}

func (f *productionIntentFixture) authorize(t *testing.T, start *httptest.ResponseRecorder) *url.URL {
	t.Helper()
	require.Equal(t, http.StatusSeeOther, start.Code)
	location := start.Header().Get("Location")
	require.True(t, strings.HasPrefix(location, f.idp.URL+"/authorize?"), "not sent to the disposable IdP")
	client := f.idp.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, location, nil)
	require.NoError(t, err)
	response, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	require.Equal(t, http.StatusSeeOther, response.StatusCode)
	target, err := response.Location()
	require.NoError(t, err)
	require.Equal(t, f.origin, target.Scheme+"://"+target.Host)
	return target
}

func (f *productionIntentFixture) revokePasswordSuccessor(t *testing.T) {
	t.Helper()
	bindingOnly := f.cookies
	password := f.request(t, http.MethodPost, "/api/v1/auth/login", `{"email":"operator@example.test","password":"operatorPassword123"}`)
	require.Equal(t, http.StatusOK, password.Code, password.Body.String())
	response := password.Result()
	cookies := response.Cookies()
	require.NoError(t, response.Body.Close())
	require.Len(t, cookies, 1)
	f.cookies = append(f.cookies, cookies[0])
	logout := f.request(t, http.MethodPost, "/api/v1/auth/logout", "")
	require.Equal(t, http.StatusNoContent, logout.Code, logout.Body.String())
	require.Empty(t, logout.Header().Values("Set-Cookie"))
	f.cookies = bindingOnly
}
