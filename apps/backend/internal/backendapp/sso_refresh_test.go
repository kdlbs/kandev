package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	t              *testing.T
	ctx            context.Context
	engine         string
	tenancy        bool
	db             *sqlx.DB
	pool           *db.Pool
	harness        bootStateTestHarness
	orgs           *org.Store
	orgService     *org.Service
	units          *orgunit.Service
	authStore      *authstore.Store
	auth           *auth.Service
	adapter        *refreshSSOAdapter
	now            time.Time
	liveClock      bool
	liveDigest     string
	liveSlot       string
	liveIssuer     string
	liveEndpoint   string
	liveClientID   string
	liveGroupClaim string
	liveRef        string
	liveErr        error
	adminIdentity  authn.Identity
	adminToken     string
	adminBrowser   string
	orgA           *org.Org
	orgB           *org.Org
	root           *orgunit.Unit
	shared         *orgunit.Unit
	child          *orgunit.Unit
	sibling        *orgunit.Unit
	binding        authstore.SSOProviderBinding
}

type refreshSSOAdapter struct {
	assertion     auth.SSOV2Assertion
	state         string
	states        []string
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

func newRefreshFixture(t *testing.T, engine string, tenancy bool) *refreshFixture {
	t.Helper()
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
	authStore, err := authstore.New(harness.db, harness.db)
	if err != nil {
		t.Fatalf("auth store: %v", err)
	}
	unitStore, err := orgunit.NewStore(pool)
	if err != nil {
		t.Fatalf("org unit store: %v", err)
	}
	f := &refreshFixture{
		t: t, ctx: ctx, engine: engine, tenancy: tenancy, db: harness.db, pool: pool, harness: harness,
		orgs: orgs, units: orgunit.NewService(unitStore, nil), authStore: authStore,
		now:        time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC),
		liveDigest: "config-digest", liveSlot: "slot-1",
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
	f.exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`)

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
	svc.SetOrgStatusChecker(func(ctx context.Context, id string) (bool, error) {
		tenant, err := orgs.Get(ctx, id)
		if err != nil {
			return false, err
		}
		return tenant.Status == string(org.StatusActive), nil
	})
	svc.SetSSOBindingLiveConfig(func(_ context.Context, binding authstore.SSOProviderBinding) (string, string, error) {
		if f.liveErr != nil {
			return "", "", f.liveErr
		}
		if (f.liveIssuer != "" && f.liveIssuer != binding.Issuer) ||
			(f.liveEndpoint != "" && f.liveEndpoint != binding.AuthorizationEndpoint) ||
			(f.liveClientID != "" && f.liveClientID != binding.ClientID) ||
			(f.liveGroupClaim != "" && f.liveGroupClaim != binding.GroupClaim) ||
			(f.liveRef != "" && f.liveRef != binding.ClientSecretRef) {
			return "", "", errors.New("live binding metadata mismatch")
		}
		return f.liveDigest, f.liveSlot, nil
	})
	adapter := &refreshSSOAdapter{assertion: auth.SSOV2Assertion{
		Issuer: "https://idp.example", Subject: "refresh-subject", Email: "member@example.com",
		EmailVerified: true, DisplayName: "Refresh Member",
	}}
	svc.SetSSOV2Adapter(adapter)
	f.auth = svc
	f.adapter = adapter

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
	if f.liveClock {
		return time.Now().UTC()
	}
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
		(binding_id, revision, config_sha256, approved_digest, slot_revision, created_at)
		VALUES ('binding-refresh', 1, ?, 'approved-digest', ?, ?)`, f.liveDigest, f.liveSlot, f.now)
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

func testSSORefreshReplace(t *testing.T, engine string) {
	f := newRefreshFixture(t, engine, true)
	f.createUser("owner", f.orgA.ID, usermodels.RoleAdmin, usermodels.StatusActive)
	f.createWorkspace("ws-shared", "owner", f.orgA.ID, f.shared.ID)
	f.createWorkspace("ws-child", "owner", f.orgA.ID, f.child.ID)
	f.createWorkspace("ws-sibling", "owner", f.orgA.ID, f.sibling.ID)
	f.seedBinding([]authstore.SSORoleRule{
		{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.shared.ID},
		{ID: "rule-team-viewer", Group: "team-viewer", Role: "viewer", UnitID: f.shared.ID},
		{ID: "rule-child", Group: "child-team", Role: "collaborator", UnitID: f.child.ID},
		{Group: "platform-admin", Role: "admin"},
	})
	f.adapter.assertion.Groups = []string{"team", "team-viewer", "platform-admin"}
	var userID, linkID string
	var manualBefore, directBefore string

	t.Run("exact-replacement", func(t *testing.T) {
		result := f.mustSignIn("", "replace-1")
		userID = result.User.ID
		link, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, userID)
		if err != nil {
			t.Fatalf("lookup link: %v", err)
		}
		linkID = link.ID
		grants := f.managedGrants(link.ID)
		if len(grants) != 2 || grants[0].RuleID != "rule-team" || grants[1].RuleID != "rule-team-viewer" {
			t.Fatalf("grants = %+v, want both exact shared rules", grants)
		}
		if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
			UnitID: f.shared.ID, UserID: userID, Role: "viewer", AddedBy: "manual-owner",
		}); err != nil {
			t.Fatalf("manual viewer: %v", err)
		}
		if err := f.harness.taskRepo.UpsertWorkspaceMember(f.ctx, &taskmodels.WorkspaceMember{
			WorkspaceID: "ws-shared", UserID: userID, Role: "collaborator", AddedBy: "owner",
		}); err != nil {
			t.Fatalf("direct collaborator: %v", err)
		}
		manualBefore = f.manualRowDigest()
		directBefore = f.directRowDigest()
		identity, ok, err := f.auth.ResolveSessionToken(f.ctx, result.SessionToken, "127.0.0.1")
		if err != nil || !ok || !identity.MappedOrgAdmin {
			t.Fatalf("resolved identity = %+v ok=%v err=%v, want mapped admin", identity, ok, err)
		}
		if role := f.workspaceRole(identity, "ws-shared"); role != "maintainer" {
			t.Fatalf("shared role = %q, want strongest maintainer", role)
		}
		if role := f.workspaceRole(identity, "ws-child"); role != "maintainer" {
			t.Fatalf("child role = %q, want inherited maintainer", role)
		}
		if f.workspaceReadable(identity, "ws-sibling") {
			t.Fatal("managed unit reach leaked to sibling")
		}
		if grants := f.managedGrants(link.ID); len(grants) != 2 {
			t.Fatalf("replacement changed exact grants: %+v", grants)
		}
		f.adapter.assertion.Groups = []string{"team-viewer"}
		lowered := f.mustSignIn("", "replace-lowered")
		loweredLink, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, lowered.User.ID)
		if err != nil {
			t.Fatalf("lookup lowered link: %v", err)
		}
		grants = f.managedGrants(loweredLink.ID)
		if len(grants) != 1 || grants[0].RuleID != "rule-team-viewer" || grants[0].Role != "viewer" {
			t.Fatalf("lowered grants = %+v, want only viewer rule", grants)
		}
		loweredIdentity, _, _ := f.auth.ResolveSessionToken(f.ctx, lowered.SessionToken, "127.0.0.1")
		if role := f.workspaceRole(loweredIdentity, "ws-child"); role != "viewer" {
			t.Fatalf("child role after lowering = %q, want viewer", role)
		}
		f.assertManualAndDirectUnchanged(t, manualBefore, directBefore)
	})

	t.Run("complete-empty-admitted", func(t *testing.T) {
		f.adapter.assertion.Groups = []string{"other"}
		result := f.mustSignIn("", "replace-empty")
		link, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, result.User.ID)
		if err != nil {
			t.Fatalf("lookup empty link: %v", err)
		}
		if grants := f.managedGrants(link.ID); len(grants) != 0 {
			t.Fatalf("grants after admitted empty set = %+v, want none", grants)
		}
		identity, ok, err := f.auth.ResolveSessionToken(f.ctx, result.SessionToken, "127.0.0.1")
		if err != nil || !ok || identity.MappedOrgAdmin {
			t.Fatalf("empty identity = %+v ok=%v err=%v, want member without mapped admin", identity, ok, err)
		}
		if role := f.workspaceRole(identity, "ws-shared"); role != "collaborator" {
			t.Fatalf("shared role after empty = %q, want direct collaborator", role)
		}
		if role := f.workspaceRole(identity, "ws-child"); role != "viewer" {
			t.Fatalf("child role after empty = %q, want inherited manual viewer", role)
		}
		f.assertManualAndDirectUnchanged(t, manualBefore, directBefore)
	})

	t.Run("newest-across-browsers", func(t *testing.T) {
		f.adapter.assertion.Groups = []string{"team"}
		auditsBefore := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'signin' AND outcome = 'success'`)
		first, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start browser A: %v", err)
		}
		stateA := f.adapter.state
		second, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start browser B: %v", err)
		}
		stateB := f.adapter.state
		newer, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, stateB, "newer", second.BrowserSecret, "test", "127.0.0.1", authn.Identity{})
		if err != nil {
			t.Fatalf("finish newer browser: %v", err)
		}
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, stateA, "older", first.BrowserSecret, "test", "127.0.0.1", authn.Identity{}); !errors.Is(err, auth.ErrSSOAttemptInvalid) {
			t.Fatalf("older callback error = %v, want ErrSSOAttemptInvalid", err)
		}
		if auditsAfter := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'signin' AND outcome = 'success'`); auditsAfter != auditsBefore+1 {
			t.Fatalf("stale finish changed success audit count: before=%d after=%d", auditsBefore, auditsAfter)
		}
		if _, ok, err := f.auth.ResolveSessionToken(f.ctx, newer.SessionToken, "127.0.0.1"); err != nil || !ok {
			t.Fatalf("newer session invalid: ok=%v err=%v", ok, err)
		}
		events := f.auditEvents(newer.User.ID)
		foundDenied := false
		for _, event := range events {
			if event.Outcome == "denied" && event.ReasonCode == "stale_attempt" {
				foundDenied = true
			}
		}
		if !foundDenied {
			t.Fatalf("stale attempt audit missing from %+v", events)
		}
	})

	t.Run("connect-only", func(t *testing.T) {
		user := f.createUser("connect-member", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
		f.createLocalIdentity(user, "connectpass123")
		_, token, browser, _, err := f.auth.LoginWithBrowser(f.ctx, user.Email, "connectpass123", "test", "127.0.0.1", "")
		if err != nil {
			t.Fatalf("local login: %v", err)
		}
		identity, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1")
		if err != nil || !ok {
			t.Fatalf("resolve connect member: %+v %v %v", identity, ok, err)
		}
		f.adapter.assertion.Subject = "connect-subject"
		f.adapter.assertion.Email = user.Email
		f.adapter.assertion.Groups = []string{"team"}
		if _, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, browser, "wrong-password", identity); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("connect with wrong password = %v, want ErrInvalidCredentials", err)
		}
		started, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, browser, "connectpass123", identity)
		if err != nil {
			t.Fatalf("start connect: %v", err)
		}
		connected, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "connect-code", started.BrowserSecret, "test", "127.0.0.1", identity)
		if err != nil || !connected.Connected || connected.SessionToken != "" {
			t.Fatalf("connect result = %+v err=%v", connected, err)
		}
		link, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, user.ID)
		if err != nil {
			t.Fatalf("lookup connected link: %v", err)
		}
		if grants := f.managedGrants(link.ID); len(grants) != 0 {
			t.Fatalf("connect wrote grants: %+v", grants)
		}
		if sessions := f.countRows(`SELECT COUNT(*) FROM auth_sessions WHERE user_id = ? AND credential_provenance = 'sso'`, user.ID); sessions != 0 {
			t.Fatalf("connect created %d SSO sessions", sessions)
		}
	})

	t.Run("invalid-target", func(t *testing.T) {
		f.adapter.assertion.Subject = "invalid-target-subject"
		f.adapter.assertion.Email = "invalid@example.com"
		f.adapter.assertion.Groups = []string{"team"}
		before := f.mustSignIn("", "invalid-before")
		link, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, before.User.ID)
		if err != nil {
			t.Fatalf("lookup invalid link: %v", err)
		}
		badRule := authstore.SSORoleRule{ID: "rule-personal", Group: "team", Role: "maintainer", UnitID: "missing-unit"}
		_, err = f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, 1,
			auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, RoleRules: []authstore.SSORoleRule{badRule}, Enabled: true})
		if err == nil {
			t.Fatal("invalid target policy update succeeded")
		}
		if grants := f.managedGrants(link.ID); len(grants) != 1 || grants[0].RuleID != "rule-team" {
			t.Fatalf("invalid target changed prior access: %+v", grants)
		}
		// A corrupted rule without a current target reference must also fail closed.
		f.exec(`UPDATE auth_sso_bindings SET role_rules_json = ? WHERE id = ?`,
			`[{"id":"rule-personal","group":"team","role":"maintainer","unit_id":"missing-unit"}]`, f.binding.ID)
		if _, err := f.signIn("", "invalid-direct"); err == nil {
			t.Fatal("refresh with missing rule target succeeded")
		}
		if grants := f.managedGrants(link.ID); len(grants) != 1 || grants[0].RuleID != "rule-team" {
			t.Fatalf("invalid direct binding changed prior access: %+v", grants)
		}
	})
	_ = linkID
}

func (f *refreshFixture) manualRowDigest() string {
	f.t.Helper()
	var rows []string
	if err := f.db.SelectContext(f.ctx, &rows, `SELECT unit_id || '|' || user_id || '|' || role || '|' || added_by FROM unit_members ORDER BY unit_id, user_id`); err != nil {
		f.t.Fatalf("read unit members: %v", err)
	}
	return fmt.Sprint(rows)
}

func (f *refreshFixture) directRowDigest() string {
	f.t.Helper()
	var rows []string
	if err := f.db.SelectContext(f.ctx, &rows, `SELECT workspace_id || '|' || user_id || '|' || role || '|' || added_by FROM workspace_members ORDER BY workspace_id, user_id`); err != nil {
		f.t.Fatalf("read workspace members: %v", err)
	}
	return fmt.Sprint(rows)
}

func (f *refreshFixture) assertManualAndDirectUnchanged(t *testing.T, manual, direct string) {
	t.Helper()
	if got := f.manualRowDigest(); got != manual {
		t.Fatalf("manual rows changed: before=%s after=%s", manual, got)
	}
	if got := f.directRowDigest(); got != direct {
		t.Fatalf("direct rows changed: before=%s after=%s", direct, got)
	}
}

func testSSORefreshRollback(t *testing.T, engine string) {
	f := newRefreshFixture(t, engine, true)
	f.seedBinding([]authstore.SSORoleRule{{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.shared.ID}})
	// Require group admission so a complete set that fails admission leaves
	// the prior granted snapshot intact.
	f.exec(`UPDATE auth_sso_bindings SET admission_groups_json = ? WHERE id = ?`, `["team"]`, f.binding.ID)
	f.adapter.assertion.Groups = []string{"team"}
	var userID, linkID string
	var first auth.SSOV2FinishResult

	t.Run("denied-or-incomplete", func(t *testing.T) {
		first = f.mustSignIn("", "rollback-first")
		userID = first.User.ID
		link, _ := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, userID)
		linkID = link.ID
		before := f.managedGrants(linkID)
		sessionsBefore := f.countRows(`SELECT COUNT(*) FROM auth_sessions WHERE user_id = ?`, userID)
		successBefore := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE user_id = ? AND outcome = 'success'`, userID)
		cases := []struct {
			name   string
			change func()
		}{
			{"unverified", func() { f.adapter.assertion.EmailVerified = false }},
			{"malformed-email", func() { f.adapter.assertion.Email = "not-an-email" }},
			{"wrong-issuer", func() { f.adapter.assertion.Issuer = "https://other.example" }},
			{"admission-denied", func() { f.adapter.assertion.Groups = []string{"other"} }},
		}
		for _, test := range cases {
			f.adapter.assertion = auth.SSOV2Assertion{
				Issuer: "https://idp.example", Subject: "refresh-subject", Email: "member@example.com",
				EmailVerified: true, DisplayName: "Refresh Member", Groups: []string{"team"},
			}
			test.change()
			if _, err := f.signIn("", "rollback-"+test.name); err == nil {
				t.Fatalf("%s refresh succeeded", test.name)
			}
			if after := f.managedGrants(linkID); len(after) != len(before) || after[0].RuleID != "rule-team" {
				t.Fatalf("%s changed grants: %+v", test.name, after)
			}
			if sessions := f.countRows(`SELECT COUNT(*) FROM auth_sessions WHERE user_id = ?`, userID); sessions != sessionsBefore {
				t.Fatalf("%s changed session count: %d -> %d", test.name, sessionsBefore, sessions)
			}
			if success := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE user_id = ? AND outcome = 'success'`, userID); success != successBefore {
				t.Fatalf("%s changed success audit count: %d -> %d", test.name, successBefore, success)
			}
		}
		f.adapter.assertion = auth.SSOV2Assertion{
			Issuer: "https://idp.example", Subject: "refresh-subject", Email: "member@example.com",
			EmailVerified: true, DisplayName: "Refresh Member", Groups: []string{"team"},
		}
		f.adapter.finishErr = errors.New("provider unavailable")
		if _, err := f.signIn("", "rollback-unavailable"); err == nil {
			t.Fatal("provider unavailable refresh succeeded")
		}
		f.adapter.finishErr = nil
		if after := f.managedGrants(linkID); len(after) != len(before) || after[0].RuleID != "rule-team" {
			t.Fatalf("unavailable provider changed grants: %+v", after)
		}
	})

	t.Run("after-grant-delete", func(t *testing.T) {
		before := f.managedGrants(linkID)
		f.installInsertFailure("sso_unit_grants", "fail_grant_insert")
		if _, err := f.signIn("", "rollback-delete-fail"); err == nil {
			t.Fatal("injected grant write failure succeeded")
		}
		f.removeInsertFailure("fail_grant_insert")
		after := f.managedGrants(linkID)
		if len(after) != len(before) || after[0].RuleID != "rule-team" {
			t.Fatalf("failed refresh changed prior grants: %+v", after)
		}
		// A fresh start after the failed commit commits once.
		if _, err := f.signIn("", "rollback-delete-retry"); err != nil {
			t.Fatalf("fresh retry failed: %v", err)
		}
		if grants := f.managedGrants(linkID); len(grants) != 1 || grants[0].RuleID != "rule-team" {
			t.Fatalf("fresh retry grants = %+v", grants)
		}
	})

	t.Run("session-write", func(t *testing.T) {
		f.adapter.assertion.Subject = "rollback-session"
		f.adapter.assertion.Email = "rollback-session@example.com"
		f.installInsertFailure("auth_sessions", "fail_session_insert")
		if _, err := f.signIn("", "rollback-session-fail"); err == nil {
			t.Fatal("injected session write failure succeeded")
		}
		f.removeInsertFailure("fail_session_insert")
		if _, err := f.authStore.LookupSSOLink(f.ctx, f.binding.ID, f.binding.Issuer, "rollback-session"); !errors.Is(err, authstore.ErrNotFound) {
			t.Fatalf("failed session write left link: %v", err)
		}
	})

	t.Run("success-audit", func(t *testing.T) {
		f.adapter.assertion.Subject = "rollback-audit"
		f.adapter.assertion.Email = "rollback-audit@example.com"
		f.installInsertFailure("auth_sso_audit_events", "fail_audit_insert")
		if _, err := f.signIn("", "rollback-audit-fail"); err == nil {
			t.Fatal("injected audit failure succeeded")
		}
		f.removeInsertFailure("fail_audit_insert")
		if _, err := f.authStore.LookupSSOLink(f.ctx, f.binding.ID, f.binding.Issuer, "rollback-audit"); !errors.Is(err, authstore.ErrNotFound) {
			t.Fatalf("failed audit left link: %v", err)
		}
	})

	t.Run("lost-acknowledgement", func(t *testing.T) {
		f.adapter.assertion.Subject = "rollback-lost"
		f.adapter.assertion.Email = "rollback-lost@example.com"
		started, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start lost ack: %v", err)
		}
		result, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "rollback-lost-first",
			started.BrowserSecret, "test", "127.0.0.1", authn.Identity{})
		if err != nil || result.SessionToken == "" || result.User == nil {
			t.Fatalf("lost-ack result = %+v err=%v", result, err)
		}
		// Replaying the same callback after a lost acknowledgement must not
		// duplicate the commit or issue an obsolete session.
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "rollback-lost-first",
			started.BrowserSecret, "test", "127.0.0.1", authn.Identity{}); err == nil {
			t.Fatal("replayed callback succeeded after lost acknowledgement")
		}
		if sessions := f.countRows(`SELECT COUNT(*) FROM auth_sessions WHERE user_id = ?`, result.User.ID); sessions != 1 {
			t.Fatalf("lost acknowledgement sessions = %d, want 1", sessions)
		}
		if audits := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE user_id = ? AND outcome = 'success'`, result.User.ID); audits != 1 {
			t.Fatalf("lost acknowledgement success audits = %d, want 1", audits)
		}
		if _, ok, err := f.auth.ResolveSessionToken(f.ctx, result.SessionToken, "127.0.0.1"); err != nil || !ok {
			t.Fatalf("lost acknowledgement session invalid: ok=%v err=%v", ok, err)
		}
	})
}
