package backendapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/orgunit"
	taskhandlers "github.com/kandev/kandev/internal/task/handlers"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/testutil"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// @covers AC-AUTH-SSO-002.1
func TestSSOAccountLifecycle(t *testing.T) {
	t.Run("sqlite/identity/first-private-workspace", func(t *testing.T) {
		runFirstPrivateWorkspaceLifecycle(t, newBootStateTestHarness(t))
	})
	t.Run("postgres/identity/first-private-workspace", func(t *testing.T) {
		database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
		runFirstPrivateWorkspaceLifecycle(t, newBootStateTestHarnessWithDB(t, database))
	})
}

func runFirstPrivateWorkspaceLifecycle(t *testing.T, harness bootStateTestHarness) {
	ctx := context.Background()
	gin.SetMode(gin.TestMode)
	pool := db.NewPool(harness.db, harness.db)
	orgs, err := org.NewStore(pool)
	if err != nil {
		t.Fatalf("create organization store: %v", err)
	}
	orgA, err := orgs.Create(ctx, "Team A", "team-a", true)
	if err != nil {
		t.Fatalf("create primary organization: %v", err)
	}
	orgB, err := orgs.Create(ctx, "Team B", "team-b", false)
	if err != nil {
		t.Fatalf("create foreign organization: %v", err)
	}
	store, err := authstore.NewWithLatestSSOSchema(harness.db, harness.db)
	if err != nil {
		t.Fatalf("create auth store: %v", err)
	}
	unitsStore, err := orgunit.NewStoreWithLatestSSOGrantSchema(pool)
	if err != nil {
		t.Fatalf("create unit store: %v", err)
	}
	units := orgunit.NewService(unitsStore, nil)
	units.SetWorkspaceCounter(harness.taskRepo)
	harness.taskSvc.SetUnitPlacer(units)
	harness.taskSvc.SetUnitReach(units)
	taskservice.SetTenancyEnforced(true)
	t.Cleanup(func() { taskservice.SetTenancyEnforced(false) })

	seedLifecycleSSOBinding(t, harness.db, orgA.ID)
	if _, err := harness.db.ExecContext(ctx, `UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("seed active SSO fixture: %v", err)
	}
	unitsStore.SetAuthSSOSchemaVersion(store.SSOSchemaVersion())
	unitsStore.SetValidatedSSOMode(true)
	units.SetAuthEnabled(true)
	units.SetTenancyEnabled(true)
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Features.MultiTenancy = true
	cfg.Auth.SessionTTLHours = 720
	svc, err := auth.NewService(ctx, auth.Deps{Cfg: cfg, Store: store, Users: harness.accountRepo})
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	svc.SetOrgStatusChecker(func(ctx context.Context, id string) (bool, error) {
		tenant, err := orgs.Get(ctx, id)
		if err != nil {
			return false, err
		}
		return tenant.Status == string(org.StatusActive), nil
	})
	svc.SetSSOTenantGuard(org.ActiveInAuthTransaction)
	if _, _, err := svc.Setup(ctx, "local-admin@example.com", "local-admin-password", "Local Admin", "test", "127.0.0.1"); err != nil {
		t.Fatalf("setup independent local admin: %v", err)
	}
	if _, err := harness.db.ExecContext(ctx,
		harness.db.Rebind(`UPDATE users SET org_id = ? WHERE id = ?`), orgA.ID, userstore.DefaultUserID); err != nil {
		t.Fatalf("assign local admin tenant: %v", err)
	}
	adapter := &lifecycleSSOAdapter{assertion: auth.SSOV2Assertion{
		Issuer: "https://idp.example", Subject: "first-private-subject", Email: "first@example.com",
		EmailVerified: true,
	}}
	svc.SetSSOV2Adapter(adapter)

	var unitsBefore, membersBefore int
	if err := harness.db.GetContext(ctx, &unitsBefore, `SELECT COUNT(*) FROM org_units`); err != nil {
		t.Fatalf("count units before SSO: %v", err)
	}
	if err := harness.db.GetContext(ctx, &membersBefore, `SELECT COUNT(*) FROM unit_members`); err != nil {
		t.Fatalf("count unit members before SSO: %v", err)
	}
	started, err := svc.StartSSOV2(ctx, "binding-lifecycle", "", authn.Identity{})
	if err != nil {
		t.Fatalf("start SSO sign-in: %v", err)
	}
	finished, err := svc.FinishSSOV2(ctx, "binding-lifecycle", adapter.state, "first-code", started.BrowserSecret,
		"test", "127.0.0.1", authn.Identity{})
	if err != nil {
		t.Fatalf("finish SSO sign-in: %v", err)
	}
	if finished.User == nil || finished.User.OrgID != orgA.ID || finished.User.Role != usermodels.RoleMember {
		t.Fatalf("provisioned SSO user = %+v, want an organization member", finished.User)
	}
	assertLifecycleUnitCounts(t, harness.db, unitsBefore, membersBefore)

	log := newTestLogger()
	router := gin.New()
	if err := router.SetTrustedProxies(nil); err != nil {
		t.Fatalf("clear trusted proxy defaults: %v", err)
	}
	router.Use(authhttpmw.Middleware(svc))
	authhttpapi.RegisterRoutes(router, svc, nil, log)
	taskhandlers.RegisterWorkspaceRoutes(router, ws.NewDispatcher(), harness.taskSvc, log)
	server := httptest.NewTLSServer(router)
	client := server.Client()
	t.Cleanup(func() {
		client.CloseIdleConnections()
		server.Close()
	})
	requestHost := httptest.NewRequest(http.MethodPost, "https://kandev.example/api/v1/workspaces", nil)
	browserCookieName := svc.SSOBrowserCookieNameForRequest(requestHost)
	sessionCookieName := svc.SessionCookieNameForGeneration(requestHost, finished.SessionGeneration)
	createBody, err := json.Marshal(map[string]string{
		"name": "First private workspace", "owner_id": "untrusted-request-owner",
	})
	if err != nil {
		t.Fatalf("encode workspace request: %v", err)
	}
	request, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/workspaces", strings.NewReader(string(createBody)))
	if err != nil {
		t.Fatalf("build workspace request: %v", err)
	}
	request.Host = "kandev.example"
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: browserCookieName, Value: started.BrowserSecret})
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: finished.SessionToken})
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("POST first workspace: %v", err)
	}
	responseBody, readErr := readLifecycleBody(response)
	if readErr != nil {
		t.Fatalf("read first workspace response: %v", readErr)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("POST first workspace = %d body=%s, want 200", response.StatusCode, responseBody)
	}
	workspaces, err := harness.taskSvc.ListWorkspaces(ctx)
	if err != nil {
		t.Fatalf("read workspaces after creation: %v", err)
	}
	var created *taskmodels.Workspace
	for _, workspace := range workspaces {
		if workspace.Name == "First private workspace" {
			created = workspace
			break
		}
	}
	if created == nil {
		t.Fatalf("first workspace missing after successful POST: %#v", workspaces)
	}
	if created.OwnerID != finished.User.ID || created.OrgID != orgA.ID || created.UnitID == "" {
		t.Fatalf("workspace owner/tenant/unit = %q/%q/%q, want SSO owner, team A, and personal placement", created.OwnerID, created.OrgID, created.UnitID)
	}
	personal, err := unitsStore.Personal(ctx, finished.User.ID)
	if err != nil || personal.OrgID != orgA.ID || personal.Kind != orgunit.KindPersonal || personal.OwnerUserID != finished.User.ID || created.UnitID != personal.ID {
		t.Fatalf("personal unit = %+v workspace=%+v err=%v", personal, created, err)
	}
	assertLifecycleUnitCounts(t, harness.db, unitsBefore+2, membersBefore)

	colleague := createLifecycleLocalMember(t, ctx, harness, store, svc, orgA.ID, "colleague", "colleague@example.com")
	foreign := createLifecycleLocalMember(t, ctx, harness, store, svc, orgB.ID, "foreign", "foreign@example.com")
	root, err := unitsStore.Root(ctx, orgA.ID)
	if err != nil {
		t.Fatalf("read team A root unit: %v", err)
	}
	shared, err := units.Create(ctx, root.ID, "Manual access")
	if err != nil {
		t.Fatalf("create existing shared unit: %v", err)
	}
	if err := units.SetMember(ctx, shared.ID, colleague.id, "viewer", userstore.DefaultUserID); err != nil {
		t.Fatalf("grant existing unit access: %v", err)
	}
	unitWorkspace := &taskmodels.Workspace{
		ID: "manual-unit-workspace", Name: "Manual unit grant", OwnerID: userstore.DefaultUserID,
		OrgID: orgA.ID, UnitID: shared.ID,
	}
	if err := harness.taskRepo.CreateWorkspace(ctx, unitWorkspace); err != nil {
		t.Fatalf("create existing unit-granted workspace: %v", err)
	}
	memberWorkspace := &taskmodels.Workspace{
		ID: "manual-workspace-grant", Name: "Manual workspace grant", OwnerID: userstore.DefaultUserID, OrgID: orgA.ID,
	}
	if err := harness.taskRepo.CreateWorkspace(ctx, memberWorkspace); err != nil {
		t.Fatalf("create existing workspace-granted workspace: %v", err)
	}
	if err := harness.taskRepo.UpsertWorkspaceMember(ctx, &taskmodels.WorkspaceMember{
		WorkspaceID: memberWorkspace.ID, UserID: colleague.id, Role: "viewer", AddedBy: userstore.DefaultUserID,
	}); err != nil {
		t.Fatalf("grant existing workspace access: %v", err)
	}

	assertLifecycleWorkspaceRead(t, client, server.URL, svc, started.BrowserSecret, finished.SessionToken, created.ID, http.StatusOK)
	assertLifecycleWorkspaceRead(t, client, server.URL, svc, colleague.browser, colleague.token, created.ID, http.StatusNotFound)
	assertLifecycleWorkspaceRead(t, client, server.URL, svc, foreign.browser, foreign.token, created.ID, http.StatusNotFound)
	assertLifecycleWorkspaceRead(t, client, server.URL, svc, colleague.browser, colleague.token, unitWorkspace.ID, http.StatusOK)
	assertLifecycleWorkspaceRead(t, client, server.URL, svc, colleague.browser, colleague.token, memberWorkspace.ID, http.StatusOK)
}

type lifecycleLocalMember struct {
	id      string
	browser string
	token   string
}

func createLifecycleLocalMember(
	t *testing.T, ctx context.Context, harness bootStateTestHarness, store *authstore.Store, svc *auth.Service,
	orgID, id, email string,
) lifecycleLocalMember {
	t.Helper()
	user := &usermodels.User{
		ID: id, Email: email, DisplayName: id, Role: usermodels.RoleMember,
		Status: usermodels.StatusActive, OrgID: orgID,
	}
	if err := harness.accountRepo.CreateUser(ctx, user); err != nil {
		t.Fatalf("create local member %q: %v", id, err)
	}
	passwordHash, err := auth.HashPassword(id + "-password")
	if err != nil {
		t.Fatalf("hash local member password: %v", err)
	}
	if err := store.CreateIdentity(ctx, &authstore.LoginIdentity{
		UserID: user.ID, Provider: authstore.ProviderLocal, Subject: user.Email, PasswordHash: passwordHash,
	}); err != nil {
		t.Fatalf("create local member credential: %v", err)
	}
	_, token, browser, _, err := svc.LoginWithBrowser(ctx, user.Email, id+"-password", "test", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("login local member %q: %v", id, err)
	}
	return lifecycleLocalMember{id: id, browser: browser, token: token}
}

func assertLifecycleWorkspaceRead(
	t *testing.T, client *http.Client, serverURL string, svc *auth.Service, browser, token, workspaceID string, wantStatus int,
) {
	t.Helper()
	requestHost := httptest.NewRequest(http.MethodGet, "https://kandev.example/api/v1/workspaces/"+workspaceID, nil)
	browserCookieName := svc.SSOBrowserCookieNameForRequest(requestHost)
	sessionCookieName, err := svc.SessionCookieNameForBrowser(context.Background(), requestHost, browser)
	if err != nil {
		t.Fatalf("select workspace session cookie: %v", err)
	}
	request, err := http.NewRequest(http.MethodGet, serverURL+"/api/v1/workspaces/"+url.PathEscape(workspaceID), nil)
	if err != nil {
		t.Fatalf("build workspace read request: %v", err)
	}
	request.Host = "kandev.example"
	request.AddCookie(&http.Cookie{Name: browserCookieName, Value: browser})
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("GET workspace %q: %v", workspaceID, err)
	}
	_, readErr := readLifecycleBody(response)
	if readErr != nil {
		t.Fatalf("read workspace response: %v", readErr)
	}
	if response.StatusCode != wantStatus {
		t.Fatalf("GET workspace %q = %d, want %d", workspaceID, response.StatusCode, wantStatus)
	}
}

func assertLifecycleUnitCounts(t *testing.T, database *sqlx.DB, wantUnits, wantMembers int) {
	t.Helper()
	var units, members int
	if err := database.Get(&units, `SELECT COUNT(*) FROM org_units`); err != nil {
		t.Fatalf("count organization units: %v", err)
	}
	if err := database.Get(&members, `SELECT COUNT(*) FROM unit_members`); err != nil {
		t.Fatalf("count unit members: %v", err)
	}
	if units != wantUnits || members != wantMembers {
		t.Fatalf("unit rows after lifecycle step = %d units/%d memberships, want %d/%d", units, members, wantUnits, wantMembers)
	}
}

func seedLifecycleSSOBinding(t *testing.T, database *sqlx.DB, orgID string) {
	t.Helper()
	now := time.Now().UTC()
	if _, err := database.Exec(database.Rebind(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id,
		 group_claim, default_role, admission_domains_json, admission_groups_json, role_rules_json,
		 trust_unverified_email, sync_role, client_secret_ref, org_id, scope_kind, package_digest,
		 revision, enabled, created_at, updated_at)
		VALUES ('binding-lifecycle', 'plugin-lifecycle', 'provider-lifecycle', 'https://idp.example',
			 'https://idp.example/auth', 'https://kandev.example', 'client-lifecycle', 'groups', 'member',
			 '["example.com"]', '[]', '[]', ?, ?, 'secret-reference', ?, 'organization',
			 'package-digest', 1, TRUE, ?, ?)`), false, false, orgID, now, now); err != nil {
		t.Fatalf("seed lifecycle SSO binding: %v", err)
	}
	if _, err := database.Exec(database.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, coverage_sha256, created_at)
		VALUES ('binding-lifecycle', 1, 'config-digest', 'approved-digest', ?, CURRENT_TIMESTAMP)`), authstore.SSOCoverageSHA256(nil, nil)); err != nil {
		t.Fatalf("seed lifecycle binding revision: %v", err)
	}
}

func readLifecycleBody(response *http.Response) ([]byte, error) {
	defer func() { _ = response.Body.Close() }()
	return io.ReadAll(response.Body)
}

type lifecycleSSOAdapter struct {
	assertion auth.SSOV2Assertion
	state     string
}

func (a *lifecycleSSOAdapter) Resolve(_ context.Context, binding authstore.SSOProviderBinding, redirect string) (auth.SSOV2BindingSnapshot, error) {
	return auth.SSOV2BindingSnapshot{
		PluginID: binding.PluginID, PackageDigest: binding.PackageDigest,
		ConfigSHA256: binding.ConfigSHA256, ApprovedDigest: binding.ApprovedDigest,
		RuntimeGeneration: 1, BindingID: binding.ID, Revision: binding.Revision,
		Issuer: binding.Issuer, Endpoint: binding.AuthorizationEndpoint,
		ClientID: binding.ClientID, RedirectURI: redirect, GroupClaim: binding.GroupClaim,
	}, nil
}

func (a *lifecycleSSOAdapter) Start(_ context.Context, _ auth.SSOV2BindingSnapshot, _, state, _ string) (string, error) {
	a.state = state
	return "https://idp.example/authorize", nil
}

func (a *lifecycleSSOAdapter) Finish(context.Context, auth.SSOV2BindingSnapshot, string, string, string, string) (auth.SSOV2Assertion, error) {
	return a.assertion, nil
}

func (*lifecycleSSOAdapter) Pin(context.Context, auth.SSOV2BindingSnapshot) (func(), error) {
	return func() {}, nil
}
