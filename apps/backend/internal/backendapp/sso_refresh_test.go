package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/orgunit"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/testutil"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestSSORefresh(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		engine := engine
		t.Run(engine, func(t *testing.T) {
			t.Run("replace", func(t *testing.T) { testSSORefreshReplace(t, engine) })
			t.Run("rollback", func(t *testing.T) { testSSORefreshRollback(t, engine) })
			t.Run("revoke", func(t *testing.T) { testSSORefreshRevoke(t, engine) })
			t.Run("deadline", func(t *testing.T) { testSSORefreshDeadline(t, engine) })
			t.Run("invalidation", func(t *testing.T) { testSSORefreshInvalidation(t, engine) })
			t.Run("tenant-delete-fence-04", func(t *testing.T) { testSSORefreshTenantDeleteFence(t, engine) })
			t.Run("binding-config-04", func(t *testing.T) { testSSORefreshBindingConfig(t, engine) })
		})
	}
}

type refreshFixture struct {
	t                 *testing.T
	ctx               context.Context
	engine            string
	tenancy           bool
	db                *sqlx.DB
	pool              *db.Pool
	harness           bootStateTestHarness
	orgs              *org.Store
	orgService        *org.Service
	units             *orgunit.Service
	authStore         *authstore.Store
	auth              *auth.Service
	adapter           *refreshSSOAdapter
	now               time.Time
	clockMu           sync.Mutex
	liveClock         bool
	liveDigest        string
	liveSlot          string
	livePackageDigest string
	liveIssuer        string
	liveEndpoint      string
	liveClientID      string
	liveGroupClaim    string
	liveRef           string
	liveErr           error
	adminIdentity     authn.Identity
	adminToken        string
	adminBrowser      string
	orgA              *org.Org
	orgB              *org.Org
	root              *orgunit.Unit
	shared            *orgunit.Unit
	child             *orgunit.Unit
	sibling           *orgunit.Unit
	binding           authstore.SSOProviderBinding
}

type refreshSSOAdapter struct {
	assertion     auth.SSOV2Assertion
	state         string
	states        []string
	startEntered  chan struct{}
	startRelease  chan struct{}
	finishEntered chan struct{}
	finishRelease chan struct{}
	pinEntered    chan struct{}
	pinRelease    chan struct{}
	finishErr     error
}

func (a *refreshSSOAdapter) Resolve(_ context.Context, binding authstore.SSOProviderBinding, redirect string) (auth.SSOV2BindingSnapshot, error) {
	return auth.SSOV2BindingSnapshot{
		PluginID: binding.PluginID, PackageDigest: binding.PackageDigest,
		ConfigSHA256: binding.ConfigSHA256, ApprovedDigest: binding.ApprovedDigest,
		RuntimeGeneration: 1, BindingID: binding.ID, Revision: binding.Revision,
		Issuer: binding.Issuer, Endpoint: binding.AuthorizationEndpoint,
		ClientID: binding.ClientID, RedirectURI: redirect, GroupClaim: binding.GroupClaim,
	}, nil
}

func (a *refreshSSOAdapter) Start(_ context.Context, _ auth.SSOV2BindingSnapshot, _, state, _ string) (string, error) {
	if a.startEntered != nil {
		a.startEntered <- struct{}{}
		<-a.startRelease
	}
	a.state = state
	a.states = append(a.states, state)
	return "https://idp.example/authorize", nil
}

func (a *refreshSSOAdapter) Finish(context.Context, auth.SSOV2BindingSnapshot, string, string, string, string) (auth.SSOV2Assertion, error) {
	if a.finishEntered != nil {
		a.finishEntered <- struct{}{}
		<-a.finishRelease
	}
	if a.finishErr != nil {
		return auth.SSOV2Assertion{}, a.finishErr
	}
	return a.assertion, nil
}

func (a *refreshSSOAdapter) Pin(context.Context, auth.SSOV2BindingSnapshot) (func(), error) {
	if a.pinEntered != nil {
		a.pinEntered <- struct{}{}
		<-a.pinRelease
	}
	return func() {}, nil
}

func newRefreshFixture(t *testing.T, engine string, tenancy bool, initialSSOMode ...authstore.SSOMode) *refreshFixture {
	t.Helper()
	mode := authstore.SSOModeActive
	if len(initialSSOMode) > 1 {
		t.Fatal("newRefreshFixture accepts at most one initial SSO mode")
	}
	if len(initialSSOMode) == 1 {
		mode = initialSSOMode[0]
	}
	var harness bootStateTestHarness
	if engine == "postgres" {
		database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
		harness = newBootStateTestHarnessWithDB(t, database)
	} else {
		harness = newBootStateTestHarness(t)
	}
	ctx := context.Background()
	pool := db.NewPool(harness.db, harness.db)
	orgs, err := org.NewStore(pool)
	if err != nil {
		t.Fatalf("org store: %v", err)
	}
	authStore, err := authstore.NewWithLatestSSOSchema(harness.db, harness.db)
	if err != nil {
		t.Fatalf("auth store: %v", err)
	}
	unitStore, err := orgunit.NewStoreWithLatestSSOGrantSchema(pool)
	if err != nil {
		t.Fatalf("org unit store: %v", err)
	}
	f := &refreshFixture{
		t: t, ctx: ctx, engine: engine, tenancy: tenancy, db: harness.db, pool: pool, harness: harness,
		orgs: orgs, units: orgunit.NewService(unitStore, nil), authStore: authStore,
		now:        time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC),
		liveDigest: "config-digest", liveSlot: "slot-1", livePackageDigest: "package-digest",
	}
	f.units.SetWorkspaceCounter(harness.taskRepo)
	f.units.SetAuthEnabled(true)
	f.units.SetTenancyEnabled(tenancy)
	f.units.SetNow(f.clockNow)
	harness.taskSvc.SetUnitPlacer(f.units)
	harness.taskSvc.SetUnitReach(f.units)
	harness.taskSvc.SetUserDirectory(newUserDirectoryAdapter(harness.accountRepo))
	harness.taskSvc.SetUserOrgResolver(func(ctx context.Context, userID string) (string, error) {
		user, err := harness.accountRepo.GetUser(ctx, userID)
		if err != nil {
			return "", err
		}
		return user.OrgID, nil
	})
	taskservice.SetTenancyEnforced(tenancy)
	t.Cleanup(func() { taskservice.SetTenancyEnforced(false) })
	f.exec(`UPDATE auth_sso_mode SET mode = ? WHERE id = 1`, string(mode))
	unitStore.SetValidatedSSOMode(mode == authstore.SSOModeActive)

	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Features.MultiTenancy = tenancy
	cfg.Auth.SessionTTLHours = 720
	svc, err := auth.NewService(ctx, auth.Deps{Cfg: cfg, Store: authStore, Users: harness.accountRepo})
	if err != nil {
		t.Fatalf("auth service: %v", err)
	}
	svc.SetNow(f.clockNow)
	svc.SetSSOTenantGuard(org.ActiveInAuthTransaction)
	svc.SetOrgStatusChecker(organizationStatusChecker(orgs))
	svc.SetSSOBindingLiveConfig(func(_ context.Context, binding authstore.SSOProviderBinding) (string, string, string, error) {
		if f.liveErr != nil {
			return "", "", "", f.liveErr
		}
		if (f.liveIssuer != "" && f.liveIssuer != binding.Issuer) ||
			(f.liveEndpoint != "" && f.liveEndpoint != binding.AuthorizationEndpoint) ||
			(f.liveClientID != "" && f.liveClientID != binding.ClientID) ||
			(f.liveGroupClaim != "" && f.liveGroupClaim != binding.GroupClaim) ||
			(f.liveRef != "" && f.liveRef != binding.ClientSecretRef) {
			return "", "", "", errors.New("live binding metadata mismatch")
		}
		return f.liveDigest, f.liveSlot, f.livePackageDigest, nil
	})
	adapter := &refreshSSOAdapter{assertion: auth.SSOV2Assertion{
		Issuer: "https://idp.example", Subject: "refresh-subject", Email: "member@example.com",
		EmailVerified: true, DisplayName: "Refresh Member",
	}}
	svc.SetSSOV2Adapter(adapter)
	f.auth = svc
	f.adapter = adapter
	f.units.SetBindingApprovalChecker(func(ctx context.Context, approval orgunit.ManagedBindingApproval) bool {
		return f.auth.SSOBindingLiveApproved(ctx, approval.BindingID, approval.PluginID,
			approval.ClientSecretRef, approval.PackageDigest, approval.ConfigSHA256, approval.ApprovedDigest,
			approval.SlotRevision, approval.BindingRevision)
	})

	if _, _, err := svc.Setup(ctx, "admin@example.com", "adminpass123", "Local Admin", "test", "127.0.0.1"); err != nil {
		t.Fatalf("local setup: %v", err)
	}
	f.orgA = f.createOrg("org-a", "active", true)
	f.orgB = f.createOrg("org-b", "active", false)
	if tenancy {
		f.exec(`UPDATE users SET org_id = ?, is_operator = 1 WHERE id = ?`, f.orgA.ID, userstore.DefaultUserID)
	} else {
		f.exec(`UPDATE users SET is_operator = 1 WHERE id = ?`, userstore.DefaultUserID)
	}
	f.root = f.createUnit(f.orgA.ID, "", orgunit.KindRoot, "", "Org A")
	f.shared = f.createUnit(f.orgA.ID, f.root.ID, orgunit.KindStandard, "", "Shared")
	f.child = f.createUnit(f.orgA.ID, f.shared.ID, orgunit.KindStandard, "", "Child")
	f.sibling = f.createUnit(f.orgA.ID, f.root.ID, orgunit.KindStandard, "", "Sibling")

	_, token, browser, _, err := svc.LoginWithBrowser(ctx, "admin@example.com", "adminpass123", "test", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("local admin login: %v", err)
	}
	identity, ok, err := svc.ResolveSessionToken(ctx, token, "127.0.0.1")
	if err != nil || !ok {
		t.Fatalf("resolve local admin: identity=%+v ok=%v err=%v", identity, ok, err)
	}
	f.adminIdentity, f.adminToken, f.adminBrowser = identity, token, browser
	f.orgService = f.newOrgService(nil, nil)
	return f
}

func (f *refreshFixture) newOrgService(data org.DataMigrator, secrets org.SecretLifecycle) *org.Service {
	if data == nil {
		data = &refreshDataRecorder{}
	}
	svc := org.NewService(f.orgs, orgAccountAdapter{accounts: f.harness.accountRepo}, data, true, newTestLogger())
	if secrets != nil {
		svc.SetSecretLifecycle(secrets)
	}
	svc.SetUnitDeleter(f.units)
	return svc
}

type refreshDataRecorder struct {
	fail    bool
	deleted bool
}

func (r *refreshDataRecorder) AssignWorkspacesWithoutOrg(context.Context, string) (int64, error) {
	return 0, nil
}
func (r *refreshDataRecorder) DropCrossOrgWorkspaceMembers(context.Context) (int64, error) {
	return 0, nil
}
func (r *refreshDataRecorder) DeleteOrgData(context.Context, string) error {
	if r.fail {
		return errors.New("injected cleanup failure")
	}
	r.deleted = true
	return nil
}

func (f *refreshFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.ExecContext(f.ctx, f.db.Rebind(query), args...); err != nil {
		f.t.Fatalf("exec %s: %v", query, err)
	}
}

func (f *refreshFixture) clockNow() time.Time {
	f.clockMu.Lock()
	defer f.clockMu.Unlock()
	if f.liveClock {
		return time.Now().UTC()
	}
	return f.now
}

func (f *refreshFixture) setLiveClock() {
	f.clockMu.Lock()
	f.liveClock = true
	f.now = time.Now().UTC()
	f.clockMu.Unlock()
}

func (f *refreshFixture) advanceClock(delta time.Duration) time.Time {
	f.clockMu.Lock()
	defer f.clockMu.Unlock()
	if f.liveClock {
		f.liveClock = false
		f.now = time.Now().UTC()
	}
	f.now = f.now.Add(delta)
	return f.now
}

func (f *refreshFixture) createOrg(id, status string, isDefault bool) *org.Org {
	f.t.Helper()
	flag := 0
	if isDefault {
		flag = 1
	}
	f.exec(`INSERT INTO orgs (id, name, slug, status, is_default, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, id, id, status, flag, f.now, f.now)
	row, err := f.orgs.Get(f.ctx, id)
	if err != nil {
		f.t.Fatalf("get org %s: %v", id, err)
	}
	return row
}

func (f *refreshFixture) createUser(id, orgID, role, status string) *usermodels.User {
	f.t.Helper()
	user := &usermodels.User{ID: id, Email: id + "@example.com", DisplayName: id, Role: role, Status: status, OrgID: orgID}
	if err := f.harness.accountRepo.CreateUser(f.ctx, user); err != nil {
		f.t.Fatalf("create user %s: %v", id, err)
	}
	return user
}

func (f *refreshFixture) createLocalIdentity(user *usermodels.User, password string) {
	f.t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		f.t.Fatalf("hash password: %v", err)
	}
	if err := f.authStore.CreateIdentity(f.ctx, &authstore.LoginIdentity{
		UserID: user.ID, Provider: authstore.ProviderLocal, Subject: user.Email, PasswordHash: hash,
	}); err != nil {
		f.t.Fatalf("local identity %s: %v", user.ID, err)
	}
}

func (f *refreshFixture) loginLocal(email, password string) (string, string, authn.Identity) {
	f.t.Helper()
	_, token, browser, _, err := f.auth.LoginWithBrowser(f.ctx, email, password, "test", "127.0.0.1", "")
	if err != nil {
		f.t.Fatalf("local login %s: %v", email, err)
	}
	identity, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1")
	if err != nil || !ok {
		f.t.Fatalf("resolve local login %s: %+v %v %v", email, identity, ok, err)
	}
	return token, browser, identity
}

func (f *refreshFixture) createUnit(orgID, parentID string, kind orgunit.Kind, owner, name string) *orgunit.Unit {
	f.t.Helper()
	unit, err := f.units.Store().Insert(f.ctx, &orgunit.Unit{OrgID: orgID, ParentID: parentID, Kind: kind, OwnerUserID: owner, Name: name})
	if err != nil {
		f.t.Fatalf("create unit %s: %v", name, err)
	}
	return unit
}

func (f *refreshFixture) createWorkspace(id, ownerID, orgID, unitID string) *taskmodels.Workspace {
	f.t.Helper()
	ws := &taskmodels.Workspace{ID: id, Name: id, OwnerID: ownerID, OrgID: orgID, UnitID: unitID}
	if err := f.harness.taskRepo.CreateWorkspace(f.ctx, ws); err != nil {
		f.t.Fatalf("create workspace %s: %v", id, err)
	}
	return ws
}

func (f *refreshFixture) seedBinding(rules []authstore.SSORoleRule) authstore.SSOProviderBinding {
	f.t.Helper()
	scopeKind, orgID := "organization", f.orgA.ID
	if !f.tenancy {
		scopeKind, orgID = "instance", ""
	}
	domainJSON, _ := json.Marshal([]string{"example.com"})
	groupJSON, _ := json.Marshal([]string{})
	ruleJSON, _ := json.Marshal(rules)
	f.exec(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id, group_claim,
		 default_role, admission_domains_json, admission_groups_json, role_rules_json, client_secret_ref,
		 org_id, scope_kind, package_digest, revision, enabled, created_at, updated_at)
		VALUES ('binding-refresh', 'plugin-refresh', 'provider-refresh', 'https://idp.example',
		 'https://idp.example/auth', 'https://kandev.example', 'client-refresh', 'groups', 'member', ?, ?, ?,
		 'secret-ref', ?, ?, 'package-digest', 1, TRUE, ?, ?)`,
		string(domainJSON), string(groupJSON), string(ruleJSON), orgID, scopeKind, f.now, f.now)
	f.exec(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, coverage_sha256, created_at)
		VALUES ('binding-refresh', 1, ?, 'approved-digest', ?, ?, ?)`, f.liveDigest, f.liveSlot,
		authstore.SSOCoverageSHA256([]string{}, rules), f.now)
	for _, rule := range rules {
		if rule.Role == "viewer" || rule.Role == "collaborator" || rule.Role == "maintainer" {
			f.exec(`INSERT INTO sso_unit_rule_targets
				(binding_id, rule_id, org_id, scope_kind, unit_id, binding_revision)
				VALUES ('binding-refresh', ?, ?, ?, ?, 1)`, rule.ID, orgID, scopeKind, rule.UnitID)
		}
	}
	binding, err := f.authStore.GetSSOProviderBinding(f.ctx, "binding-refresh")
	if err != nil {
		f.t.Fatalf("read binding: %v", err)
	}
	f.binding = binding
	return binding
}

func (f *refreshFixture) signIn(browserSecret, code string) (auth.SSOV2FinishResult, error) {
	f.t.Helper()
	started, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, browserSecret, authn.Identity{})
	if err != nil {
		return auth.SSOV2FinishResult{}, err
	}
	return f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, code, started.BrowserSecret, "test", "127.0.0.1", authn.Identity{})
}

func (f *refreshFixture) mustSignIn(browserSecret, code string) auth.SSOV2FinishResult {
	f.t.Helper()
	result, err := f.signIn(browserSecret, code)
	if err != nil {
		f.t.Fatalf("sign in %s: %v", code, err)
	}
	return result
}

func (f *refreshFixture) managedGrants(linkID string) []orgunit.UnitGrant {
	f.t.Helper()
	grants, err := f.units.Store().ListManagedGrants(f.ctx, linkID)
	if err != nil {
		f.t.Fatalf("list grants: %v", err)
	}
	return grants
}

func (f *refreshFixture) workspaceReadable(identity authn.Identity, workspaceID string) bool {
	f.t.Helper()
	ctx := authn.WithIdentity(f.ctx, identity)
	_, err := f.harness.taskSvc.GetWorkspace(ctx, workspaceID)
	if err == nil {
		return true
	}
	if errors.Is(err, taskrepo.ErrWorkspaceNotFound) {
		return false
	}
	f.t.Fatalf("workspace read %s: %v", workspaceID, err)
	return false
}

func (f *refreshFixture) workspaceRole(identity authn.Identity, workspaceID string) string {
	f.t.Helper()
	decision, err := f.harness.taskSvc.WorkspaceDecisionByID(authn.WithIdentity(f.ctx, identity), workspaceID)
	if err != nil {
		f.t.Fatalf("workspace decision %s: %v", workspaceID, err)
	}
	return string(decision.Role)
}

func (f *refreshFixture) auditEvents(userID string) []authstore.SSOAuditEvent {
	f.t.Helper()
	events, err := authstore.ListSSOAuditEventsForUser(f.ctx, f.db, userID)
	if err != nil {
		f.t.Fatalf("list audit events: %v", err)
	}
	return events
}

func (f *refreshFixture) countRows(query string, args ...any) int {
	f.t.Helper()
	var count int
	if err := f.db.GetContext(f.ctx, &count, f.db.Rebind(query), args...); err != nil {
		f.t.Fatalf("count %s: %v", query, err)
	}
	return count
}

func (f *refreshFixture) installInsertFailure(table, name string) {
	f.t.Helper()
	if f.engine == "sqlite" {
		f.exec(`CREATE TRIGGER ` + name + ` BEFORE INSERT ON ` + table +
			` BEGIN SELECT RAISE(ABORT, 'injected insert failure'); END`)
		return
	}
	f.exec(`CREATE OR REPLACE FUNCTION ` + name + `() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'injected insert failure'; END; $$ LANGUAGE plpgsql`)
	f.exec(`CREATE TRIGGER ` + name + ` BEFORE INSERT ON ` + table + ` FOR EACH ROW EXECUTE FUNCTION ` + name + `()`)
}

func (f *refreshFixture) removeInsertFailure(name string) {
	f.t.Helper()
	if f.engine == "sqlite" {
		f.exec(`DROP TRIGGER ` + name)
		return
	}
	f.exec(`DROP TRIGGER ` + name + ` ON ` + map[string]string{
		"fail_grant_insert": "sso_unit_grants", "fail_session_insert": "auth_sessions", "fail_audit_insert": "auth_sso_audit_events",
	}[name])
	f.exec(`DROP FUNCTION ` + name + `()`)
}
