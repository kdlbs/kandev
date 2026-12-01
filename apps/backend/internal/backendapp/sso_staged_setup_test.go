package backendapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/plugins"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

const unapprovedSetupPlugin = "kandev-sso-unapproved-test"

type stagedSSOSetupSandbox struct {
	cfg             *config.Config
	conn            *sqlx.DB
	store           *authstore.Store
	users           userstore.AccountRepository
	orgs            *org.Service
	defaultOrg      *org.Org
	stagingAuth     *auth.Service
	approved, other *pluginstore.Record
	idp             *httptest.Server
	deny            atomic.Bool
}

func prepareStagedSSOSandbox(t *testing.T, cfg *config.Config, binary []byte) *stagedSSOSetupSandbox {
	t.Helper()
	cfg.HomeDir = t.TempDir()
	cfg.Auth.SessionTTLHours = 24
	cfg.Features.Auth, cfg.Features.MultiTenancy = false, false
	writer, err := db.OpenSQLite(filepath.Join(cfg.HomeDir, "ssotest.sqlite"))
	require.NoError(t, err)
	d := &stagedSSOSetupSandbox{cfg: cfg, conn: sqlx.NewDb(writer, "sqlite3")}
	t.Cleanup(func() { _ = d.conn.Close() })
	users, closeUsers, err := userstore.Provide(d.conn, d.conn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = closeUsers() })
	d.users = users
	d.store, err = authstore.New(d.conn, d.conn)
	require.NoError(t, err)
	stagedConfig := *cfg
	d.stagingAuth, err = auth.NewService(t.Context(), auth.Deps{Cfg: &stagedConfig, Store: d.store, Users: users})
	require.NoError(t, err)
	orgStore, err := org.NewStore(db.NewPool(d.conn, d.conn))
	require.NoError(t, err)
	d.orgs = org.NewService(orgStore, nil, nil, true, testLogger(t))
	d.defaultOrg, err = orgStore.Create(t.Context(), "Default organization", "default", true)
	require.NoError(t, err)
	stage, closeStage, err := plugins.Provide(cfg, db.NewPool(d.conn, d.conn), nil, nil, testLogger(t))
	require.NoError(t, err)
	d.approved = installProductionIntentAdapter(t, stage, productionTestPlugin, binary)
	d.other = installProductionIntentAdapter(t, stage, unapprovedSetupPlugin, binary)
	require.NoError(t, closeStage())
	d.idp = httptest.NewTLSServer(http.HandlerFunc(d.authorize))
	t.Cleanup(d.idp.Close)
	return d
}

func (d *stagedSSOSetupSandbox) authorize(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	target, err := url.Parse(params.Get("redirect_uri"))
	if err != nil || r.URL.Path != "/authorize" || target.Scheme+"://"+target.Host != d.cfg.Auth.CanonicalOrigin {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	code := "fixture-code"
	if d.deny.Load() {
		code = "fixture-denied"
	}
	target.RawQuery = url.Values{"state": {params.Get("state")}, "code": {code}}.Encode()
	http.Redirect(w, r, target.String(), http.StatusSeeOther)
}

func (d *stagedSSOSetupSandbox) stagedPolicy(adapter *pluginstore.Record, destination string) authstore.SSOProviderPolicy {
	return authstore.SSOProviderPolicy{
		SSOProviderKey:  authstore.SSOProviderKey{PluginID: adapter.ID, ProviderID: "oidc"},
		SSOProviderPins: authstore.SSOProviderPins{Issuer: d.idp.URL, Endpoint: d.idp.URL + "/authorize"},
		Label:           adapter.ID, AdapterRevision: adapter.AgentToolPolicyVersion, Enabled: true,
		DefaultRole: usermodels.RoleMember, SetupDefaultOrg: destination == "", OrgID: destination,
		Admission: authstore.SSOAdmissionRules{RoleRules: []authstore.SSORoleRule{{Group: "bootstrap-admin", Role: usermodels.RoleAdmin}}},
	}
}

func (d *stagedSSOSetupSandbox) stage(t *testing.T, approveBoth bool, regularSecond bool) {
	t.Helper()
	actor := authn.Identity{UserID: userstore.DefaultUserID, Synthetic: true, Role: authn.RoleAdmin}
	ctx := authn.WithIdentity(t.Context(), actor)
	_, err := d.stagingAuth.SaveSSOApproval(ctx, d.stagedPolicy(d.approved, ""), nil, false)
	require.NoError(t, err)
	if regularSecond {
		// An existing regular approval for the default organization models
		// configuration present before this first-setup attempt.
		_, err = d.store.SaveSSOProviderPolicy(ctx, d.stagedPolicy(d.other, d.defaultOrg.ID))
	} else {
		_, err = d.stagingAuth.SaveSSOApproval(ctx, d.stagedPolicy(d.other, ""), nil, false)
	}
	require.NoError(t, err)
	d.cfg.Auth.NativePluginApprovals = []string{d.approved.PackageSHA256}
	if approveBoth {
		d.cfg.Auth.NativePluginApprovals = append(d.cfg.Auth.NativePluginApprovals, d.other.PackageSHA256)
	}
}

func (d *stagedSSOSetupSandbox) restart(t *testing.T) (*auth.Service, *plugins.Service) {
	t.Helper()
	d.cfg.Features.Auth, d.cfg.Features.MultiTenancy = true, true
	service, err := auth.NewService(t.Context(), auth.Deps{
		Cfg: d.cfg, Store: d.store, Users: d.users, TenantGuard: org.ActiveInAuthTransaction,
	})
	require.NoError(t, err)
	service.SetAdminCreatedHook(d.orgs.ClaimSetupAdmin)
	service.SetSSOSetupDefaultOrganization(d.orgs.ActiveDefaultID)
	service.SetOrgStatusChecker(func(ctx context.Context, id string) (bool, error) {
		tenant, err := d.orgs.Get(ctx, id)
		return err == nil && tenant.Active(), err
	})
	adapters, closePlugins, err := plugins.Provide(d.cfg, db.NewPool(d.conn, d.conn), nil, nil, testLogger(t))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closePlugins()) })
	adapters.StartActivePlugins(t.Context())
	return service, adapters
}

func testSetupEligibleDispatch(t *testing.T, binary []byte) {
	cfg := ssoApplicationConfig()
	d := prepareStagedSSOSandbox(t, cfg, binary)
	d.stage(t, false, false)
	svc, adapters := d.restart(t)
	require.True(t, adapters.SSOAdapterReady(d.approved.ID))
	require.False(t, adapters.SSOAdapterReady(d.other.ID))
	f := initProductionIntentRouter(t, cfg, svc, adapters, d.store, d.idp)
	boot := f.offeredAuth(t)
	require.Equal(t, string(auth.ModeSetup), boot.Mode)
	require.Len(t, boot.SSOProviders, 1)
	require.Equal(t, d.approved.ID+"/oidc", boot.SSOProviders[0].Key)
	for _, suffix := range []string{"start/" + d.other.ID + "/oidc", "callback/" + d.other.ID + "/oidc?state=not-an-issued-attempt"} {
		response := f.request(t, http.MethodGet, productionTestSSO+suffix, "")
		require.Equal(t, http.StatusSeeOther, response.Code)
		require.True(t, strings.HasPrefix(response.Header().Get("Location"), "/login/sso-outcome?"))
		require.Empty(t, response.Header().Values("Set-Cookie"))
	}
	d.deny.Store(true)
	loc := f.authorize(t, f.request(t, http.MethodGet, boot.SSOProviders[0].InitiateURL, ""))
	denied := f.request(t, http.MethodGet, loc.RequestURI(), "")
	require.Equal(t, "/login/sso-outcome?sso_error=not_allowed", denied.Header().Get("Location"))
	require.Empty(t, denied.Header().Values("Set-Cookie"))
	complete, err := d.store.SetupCompleted(t.Context())
	require.NoError(t, err)
	require.False(t, complete)
	d.deny.Store(false)
	loc = f.authorize(t, f.request(t, http.MethodGet, boot.SSOProviders[0].InitiateURL, ""))
	accepted := f.request(t, http.MethodGet, loc.RequestURI(), "")
	require.Equal(t, "/", accepted.Header().Get("Location"), accepted.Body.String())
	require.Len(t, accepted.Header().Values("Set-Cookie"), 1)
	d.checkSetupPlacement(t)
}

func (d *stagedSSOSetupSandbox) checkSetupPlacement(t *testing.T) {
	t.Helper()
	complete, err := d.store.SetupCompleted(t.Context())
	require.NoError(t, err)
	require.True(t, complete)
	user, err := d.users.GetUser(t.Context(), userstore.DefaultUserID)
	require.NoError(t, err)
	require.Equal(t, usermodels.RoleAdmin, user.Role)
	require.True(t, user.IsOperator)
	require.Equal(t, d.defaultOrg.ID, user.OrgID)
	winning, err := d.store.GetSSOProviderPolicy(t.Context(), authstore.SSOProviderKey{PluginID: d.approved.ID, ProviderID: "oidc"})
	require.NoError(t, err)
	require.Equal(t, d.defaultOrg.ID, winning.OrgID)
	require.False(t, winning.SetupDefaultOrg)
	other, err := d.store.GetSSOProviderPolicy(t.Context(), authstore.SSOProviderKey{PluginID: d.other.ID, ProviderID: "oidc"})
	require.NoError(t, err)
	require.True(t, other.SetupDefaultOrg)
	require.Empty(t, other.OrgID)
}

func testSetupToLoginDispatch(t *testing.T, binary []byte) {
	cfg := ssoApplicationConfig()
	d := prepareStagedSSOSandbox(t, cfg, binary)
	d.stage(t, true, true)
	svc, adapters := d.restart(t)
	f := initProductionIntentRouter(t, cfg, svc, adapters, d.store, d.idp)
	staging := f.authorize(t, f.request(t, http.MethodGet, productionTestSSO+"start/"+d.approved.ID+"/oidc", ""))
	ordinary := f.freshBrowser(t, "B")
	regular := ordinary.authorize(t, ordinary.request(t, http.MethodGet, productionTestSSO+"start/"+d.other.ID+"/oidc", ""))
	setup := f.freshBrowser(t, "C")
	pw := setup.request(t, http.MethodPost, "/api/v1/auth/setup", `{"email":"password-first@example.test","password":"fixture-password","display_name":"Password first"}`)
	require.Equal(t, http.StatusOK, pw.Code, pw.Body.String())
	blocked := f.request(t, http.MethodGet, staging.RequestURI(), "")
	require.Equal(t, "/login/sso-outcome?sso_error=not_allowed", blocked.Header().Get("Location"))
	require.Empty(t, blocked.Header().Values("Set-Cookie"))
	converted := ordinary.request(t, http.MethodGet, regular.RequestURI(), "")
	require.Equal(t, "/", converted.Header().Get("Location"))
	require.Len(t, converted.Header().Values("Set-Cookie"), 1)
	owner, err := d.users.GetUser(t.Context(), userstore.DefaultUserID)
	require.NoError(t, err)
	require.Equal(t, "password-first@example.test", owner.Email)
	require.True(t, owner.IsOperator)
	second, err := d.users.GetUserByEmail(t.Context(), "production-wiring-fixture@example.test")
	require.NoError(t, err)
	require.False(t, second.IsOperator)
	require.NotEqual(t, owner.ID, second.ID)
	staged, err := d.store.GetSSOProviderPolicy(t.Context(), authstore.SSOProviderKey{PluginID: d.approved.ID, ProviderID: "oidc"})
	require.NoError(t, err)
	require.True(t, staged.SetupDefaultOrg)
	require.Empty(t, staged.OrgID)
}
