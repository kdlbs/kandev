package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/i18n"
	"github.com/kandev/kandev/internal/orgunit"
	usermodels "github.com/kandev/kandev/internal/user/models"
	"github.com/kandev/kandev/internal/webapp"
)

const browserFixtureBindingID = "binding-browser"

type browserSSOAdapter struct {
	mu       sync.Mutex
	baseURL  string
	state    string
	mode     string
	identity auth.SSOV2Assertion
}

func (a *browserSSOAdapter) Resolve(
	_ context.Context, binding authstore.SSOProviderBinding, redirect string,
) (auth.SSOV2BindingSnapshot, error) {
	return auth.SSOV2BindingSnapshot{
		PluginID: binding.PluginID, PackageDigest: binding.PackageDigest,
		ConfigSHA256: binding.ConfigSHA256, ApprovedDigest: binding.ApprovedDigest,
		RuntimeGeneration: 1, BindingID: binding.ID, Revision: binding.Revision,
		Issuer: binding.Issuer, Endpoint: binding.AuthorizationEndpoint,
		ClientID: binding.ClientID, RedirectURI: redirect, GroupClaim: binding.GroupClaim,
	}, nil
}

func (a *browserSSOAdapter) Start(
	_ context.Context, binding auth.SSOV2BindingSnapshot, _, state, _ string,
) (string, error) {
	a.mu.Lock()
	a.state = state
	baseURL := a.baseURL
	a.mu.Unlock()
	query := url.Values{}
	query.Set("state", state)
	query.Set("redirect_uri", binding.RedirectURI)
	return baseURL + "/__idp/authorize?" + query.Encode(), nil
}

func (a *browserSSOAdapter) Finish(
	_ context.Context, binding auth.SSOV2BindingSnapshot, _, _, _, code string,
) (auth.SSOV2Assertion, error) {
	a.mu.Lock()
	mode := a.mode
	assertion := a.identity
	a.mu.Unlock()
	if mode == "outage" {
		return auth.SSOV2Assertion{}, auth.ErrSSOAdapterBusy
	}
	if mode == "cancel" || code == "denied" {
		return auth.SSOV2Assertion{}, auth.ErrSSOAdapterBusy
	}
	if assertion.Issuer == "" {
		assertion.Issuer = binding.Issuer
	}
	return assertion, nil
}

func (a *browserSSOAdapter) Pin(context.Context, auth.SSOV2BindingSnapshot) (func(), error) {
	return func() {}, nil
}

func (a *browserSSOAdapter) setMode(mode string) {
	a.mu.Lock()
	a.mode = mode
	a.mu.Unlock()
}

func (a *browserSSOAdapter) setIdentity(identity auth.SSOV2Assertion) {
	a.mu.Lock()
	a.identity = identity
	a.mu.Unlock()
}

func (a *browserSSOAdapter) currentMode() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mode
}

func (a *browserSSOAdapter) currentState() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state
}

type browserSSOFixture struct {
	t              *testing.T
	f              *refreshFixture
	adapter        *browserSSOAdapter
	baseURL        string
	preparedLegacy bool
}

func (b *browserSSOFixture) seedBinding() error {
	now := time.Now().UTC()
	rules := []authstore.SSORoleRule{
		{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: b.f.shared.ID},
		{Group: "platform-admin", Role: "admin"},
	}
	domainJSON, _ := json.Marshal([]string{"example.com"})
	groupJSON, _ := json.Marshal([]string{})
	ruleJSON, _ := json.Marshal(rules)
	coverage := authstore.SSOCoverageSHA256([]string{}, rules)
	if _, err := b.f.db.ExecContext(b.f.ctx, b.f.db.Rebind(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id,
		 group_claim, default_role, admission_domains_json, admission_groups_json, role_rules_json,
		 client_secret_ref, org_id, scope_kind, package_digest, revision, enabled, suspended,
		 created_at, updated_at)
		VALUES (?, 'plugin-browser', 'provider-browser', ?, ?, ?, 'client-browser', 'groups', 'member',
		 ?, ?, ?, 'secret-browser', ?, 'organization', 'package-digest', 1, TRUE, FALSE, ?, ?)`),
		browserFixtureBindingID, b.baseURL+"/__idp", b.baseURL+"/__idp/authorize", b.baseURL,
		string(domainJSON), string(groupJSON), string(ruleJSON), b.f.orgA.ID, now, now); err != nil {
		return fmt.Errorf("insert browser SSO binding: %w", err)
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, b.f.db.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, coverage_sha256, created_at)
		VALUES (?, 1, ?, 'approved-digest', ?, ?, ?)`),
		browserFixtureBindingID, b.f.liveDigest, b.f.liveSlot, coverage, now); err != nil {
		return fmt.Errorf("insert browser SSO binding revision: %w", err)
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, b.f.db.Rebind(`INSERT INTO sso_unit_rule_targets
		(binding_id, rule_id, org_id, scope_kind, unit_id, binding_revision)
		VALUES (?, 'rule-team', ?, 'organization', ?, 1)`),
		browserFixtureBindingID, b.f.orgA.ID, b.f.shared.ID); err != nil {
		return fmt.Errorf("insert browser SSO rule target: %w", err)
	}
	return nil
}

func (b *browserSSOFixture) reset() error {
	b.f.setLiveClock()
	if _, err := b.f.db.ExecContext(b.f.ctx, `DELETE FROM sso_unit_grants`); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, `DELETE FROM sso_unit_link_authority`); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, `DELETE FROM sso_unit_user_grant_generations`); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, `DELETE FROM auth_sso_links`); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, `DELETE FROM auth_sso_attempts`); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, `DELETE FROM auth_sso_audit_events`); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, `DELETE FROM auth_sso_browser_generations`); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, `DELETE FROM auth_sso_user_watermarks`); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, `DELETE FROM auth_sso_retired_subjects`); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, b.f.db.Rebind(`DELETE FROM auth_sso_binding_revisions WHERE binding_id = ?`), browserFixtureBindingID); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, b.f.db.Rebind(`DELETE FROM sso_unit_rule_targets WHERE binding_id = ?`), browserFixtureBindingID); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, b.f.db.Rebind(`DELETE FROM auth_sso_bindings WHERE id = ?`), browserFixtureBindingID); err != nil {
		return err
	}
	if _, err := b.f.db.ExecContext(b.f.ctx, b.f.db.Rebind(`DELETE FROM unit_members WHERE unit_id = ?`), b.f.shared.ID); err != nil {
		return err
	}
	if err := b.seedBinding(); err != nil {
		return err
	}
	linked, err := b.f.harness.accountRepo.GetUserByEmail(b.f.ctx, "linked-member@example.com")
	if err != nil {
		return fmt.Errorf("load linked fixture member: %w", err)
	}
	if !b.preparedLegacy {
		// Seed one linked member through the real connect + fresh sign-in path so
		// the unit dialog always has both a manual and a managed source.
		b.adapter.setMode("allow")
		b.adapter.setIdentity(auth.SSOV2Assertion{
			Issuer: b.baseURL + "/__idp", Subject: "linked-member-subject",
			Email: linked.Email, EmailVerified: true, DisplayName: linked.DisplayName,
			Groups: []string{"team"},
		})
		_, browser, identity := b.f.loginLocal(linked.Email, "linked-member-password")
		startedConnect, err := b.f.auth.StartSSOV2Connect(b.f.ctx, browserFixtureBindingID, browser, "linked-member-password", identity)
		if err != nil {
			return fmt.Errorf("start linked member connect: %w", err)
		}
		if _, err := b.f.auth.FinishSSOV2(b.f.ctx, browserFixtureBindingID, b.adapter.currentState(),
			"linked-connect", startedConnect.BrowserSecret, "fixture", "127.0.0.1", identity); err != nil {
			return fmt.Errorf("finish linked member connect: %w", err)
		}
		startedSignIn, err := b.f.auth.StartSSOV2(b.f.ctx, browserFixtureBindingID, "", authn.Identity{})
		if err != nil {
			return fmt.Errorf("start linked member sign-in: %w", err)
		}
		if _, err := b.f.auth.FinishSSOV2(b.f.ctx, browserFixtureBindingID, b.adapter.currentState(),
			"linked-signin", startedSignIn.BrowserSecret, "fixture", "127.0.0.1", authn.Identity{}); err != nil {
			return fmt.Errorf("finish linked member sign-in: %w", err)
		}
	}
	if err := b.f.units.Store().SetMember(b.f.ctx, &orgunit.Member{
		UnitID: b.f.shared.ID, UserID: linked.ID, Role: "viewer", AddedBy: "manual",
	}); err != nil {
		return fmt.Errorf("seed linked member manual membership: %w", err)
	}
	b.adapter.setMode("allow")
	b.adapter.setIdentity(auth.SSOV2Assertion{
		Issuer: b.baseURL + "/__idp", Subject: "member-subject",
		Email: "member@example.com", EmailVerified: true, DisplayName: "Member",
		Groups: []string{"team", "platform-admin"},
	})
	return nil
}

func (b *browserSSOFixture) idpAuthorize(c *gin.Context) {
	redirect := c.Query("redirect_uri")
	state := c.Query("state")
	target, err := url.Parse(redirect)
	base, baseErr := url.Parse(b.baseURL)
	if err != nil || baseErr != nil || target.Scheme != base.Scheme || target.Host != base.Host {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	query := target.Query()
	query.Set("state", state)
	if b.adapter.currentMode() == "cancel" {
		query.Set("error", "access_denied")
	} else {
		query.Set("code", "fixture-code")
	}
	target.RawQuery = query.Encode()
	c.Redirect(http.StatusFound, target.String())
}

func (b *browserSSOFixture) applyMode(c *gin.Context) {
	var request struct {
		Mode    string   `json:"mode"`
		Email   string   `json:"email"`
		Subject string   `json:"subject"`
		Groups  []string `json:"groups"`
		Issuer  string   `json:"issuer"`
		Display string   `json:"display_name"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	if request.Mode == "" {
		request.Mode = "allow"
	}
	b.adapter.setMode(request.Mode)
	if request.Email != "" {
		issuer := request.Issuer
		if issuer == "" {
			issuer = b.baseURL + "/__idp"
		}
		b.adapter.setIdentity(auth.SSOV2Assertion{
			Issuer: issuer, Subject: request.Subject, Email: request.Email,
			EmailVerified: true, DisplayName: request.Display, Groups: request.Groups,
		})
	}
	c.JSON(http.StatusOK, gin.H{"mode": b.adapter.currentMode()})
}

func (b *browserSSOFixture) bootPayload(req *http.Request, route webapp.RouteClassification, _ webapp.BootPayloadOptions) webapp.BootPayload {
	features := config.FeaturesConfig{Auth: true, MultiTenancy: true}
	encoded, _ := json.Marshal(features)
	var featureMap map[string]any
	_ = json.Unmarshal(encoded, &featureMap)
	initial := map[string]any{"features": featureMap}
	var identity *authn.Identity
	if current, ok := authn.IdentityFromContext(req.Context()); ok {
		identity = &current
	}
	authState := b.f.auth.StateFor(req.Context(), identity)
	authState.SSOProviders = b.f.auth.SSOProvidersForLogin(req.Context())
	initial["auth"] = authState
	runtime := webapp.RuntimeConfig{
		APIPrefix: "/api/v1", WebSocketPath: "/ws", NonProduction: true, Locale: i18n.FromRequest(req),
	}
	return webapp.NewBootPayload(route, runtime, initial)
}

func newBrowserSSOFixture(t *testing.T) *browserSSOFixture {
	return newBrowserSSOFixtureWithMode(t, authstore.SSOModeActive)
}

func newBrowserSSOFixtureWithMode(t *testing.T, mode authstore.SSOMode) *browserSSOFixture {
	t.Helper()
	f := newRefreshFixture(t, "sqlite", true, mode)
	f.setLiveClock()
	for index := 1; index <= 12; index++ {
		f.createUnit(f.orgA.ID, f.root.ID, orgunit.KindStandard, "", fmt.Sprintf("Team %02d", index))
	}
	operator := f.createUser("operator", f.orgA.ID, usermodels.RoleAdmin, usermodels.StatusActive)
	f.createLocalIdentity(operator, "operator-password")
	f.exec(`UPDATE users SET is_operator = 1 WHERE id = ?`, operator.ID)
	member := f.createUser("member", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
	f.createLocalIdentity(member, "member-password")
	linked := f.createUser("linked-member", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
	f.createLocalIdentity(linked, "linked-member-password")
	adapter := &browserSSOAdapter{
		mode: "allow",
		identity: auth.SSOV2Assertion{
			Subject: "member-subject", Email: "member@example.com", EmailVerified: true,
			DisplayName: "Member", Groups: []string{"team", "platform-admin"},
		},
	}
	f.auth.SetSSOV2Adapter(adapter)
	return &browserSSOFixture{t: t, f: f, adapter: adapter, preparedLegacy: mode == authstore.SSOModeLegacy}
}

func (b *browserSSOFixture) router() (*gin.Engine, error) {
	assets, _, ok := webAssetsFS()
	if !ok {
		return nil, errors.New("web dist assets unavailable: set KANDEV_WEB_DIST_DIR")
	}
	router := gin.New()
	router.Use(gin.Recovery())
	router.POST("/__fixture/reset", func(c *gin.Context) {
		if err := b.reset(); err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Status(http.StatusNoContent)
	})
	router.POST("/__fixture/idp-mode", b.applyMode)
	router.POST("/__fixture/clock", func(c *gin.Context) {
		var request struct {
			AdvanceSeconds int64 `json:"advance_seconds"`
		}
		if err := c.ShouldBindJSON(&request); err != nil || request.AdvanceSeconds < 0 {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		now := b.f.advanceClock(time.Duration(request.AdvanceSeconds) * time.Second)
		c.JSON(http.StatusOK, gin.H{"now": now.Format(time.RFC3339Nano)})
	})
	router.GET("/__idp/authorize", b.idpAuthorize)

	router.Use(authhttpmw.Middleware(b.f.auth))
	log := newTestLogger()
	authhttpapi.RegisterRoutes(router, b.f.auth, nil, log)
	orgunit.NewController(b.f.units, log).RegisterRoutes(router)
	mountBrowserFixtureDataRoutes(router, b.f)

	webHandler := webapp.NewHandler(assets,
		webapp.WithRuntimeConfig(webapp.RuntimeConfig{
			APIPrefix: "/api/v1", WebSocketPath: "/ws", NonProduction: true, Locale: "en",
		}),
		webapp.WithPayloadBuilder(b.bootPayload),
	)
	router.GET("/api/v1/app-state", func(c *gin.Context) {
		routePath := c.Query("path")
		if routePath == "" {
			routePath = "/"
		}
		c.Header("Cache-Control", "no-store, no-transform")
		c.JSON(http.StatusOK, b.bootPayload(c.Request, webapp.ClassifyRoute(routePath), webapp.BootPayloadOptions{}))
	})
	router.NoRoute(func(c *gin.Context) {
		webHandler.ServeHTTP(c.Writer, c.Request)
	})
	return router, nil
}

func mountBrowserFixtureDataRoutes(router *gin.Engine, f *refreshFixture) {
	router.GET("/api/v1/users/directory", func(c *gin.Context) {
		identity, ok := authn.FromGin(c)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		users, err := f.harness.accountRepo.ListUsers(c.Request.Context())
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "directory unavailable"})
			return
		}
		out := make([]gin.H, 0, len(users))
		for _, user := range users {
			if user == nil || user.Status != usermodels.StatusActive {
				continue
			}
			if identity.OrgID != "" && user.OrgID != identity.OrgID {
				continue
			}
			name := user.DisplayName
			if name == "" {
				name = user.Email
			}
			out = append(out, gin.H{"id": user.ID, "display_name": name})
		}
		c.JSON(http.StatusOK, gin.H{"users": out, "total": len(out)})
	})
	router.GET("/api/v1/workspaces", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"workspaces": []any{}, "total": 0})
	})
	router.GET("/api/v1/workspaces/running-task-counts", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"counts": map[string]int{}})
	})
	router.GET("/api/v1/executors", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"executors": []any{}, "total": 0})
	})
	router.GET("/api/v1/agents", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"agents": []any{}, "total": 0})
	})
	router.GET("/api/v1/agents/discovery", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"agents": []any{}, "total": 0})
	})
	router.GET("/api/v1/agents/available", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"agents": []any{}, "tools": []any{}, "total": 0})
	})
	router.GET("/api/v1/user", func(c *gin.Context) {
		response, err := f.harness.userCtrl.GetCurrentUser(c.Request.Context())
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "user unavailable"})
			return
		}
		c.JSON(http.StatusOK, response)
	})
	router.GET("/api/v1/user/settings", func(c *gin.Context) {
		response, err := f.harness.userCtrl.GetUserSettings(c.Request.Context())
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "user settings unavailable"})
			return
		}
		c.JSON(http.StatusOK, response)
	})
	router.GET("/api/v1/features", func(c *gin.Context) {
		features := config.FeaturesConfig{Auth: true, MultiTenancy: true}
		c.JSON(http.StatusOK, features)
	})
}

type upgradeBrowserFixture struct {
	target *ssoUpgradeTarget
	cell   ssoUpgradeCell
}

func findUpgradeFixturePackageDir(t *testing.T) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("read fixture working directory: %v", err)
	}
	for dir := cwd; ; dir = filepath.Dir(dir) {
		for _, candidate := range []string{
			dir,
			filepath.Join(dir, "apps", "backend", "internal", "backendapp"),
			filepath.Join(dir, "internal", "backendapp"),
		} {
			if _, err := os.Stat(filepath.Join(candidate, ssoUpgradeSQLiteFixture)); err == nil {
				return candidate
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("upgrade fixture SQL not found from %s", cwd)
	return ""
}

func newUpgradeBrowserFixture(t *testing.T, root string, authVersion int) (*upgradeBrowserFixture, *ssoUpgradeRuntime) {
	t.Helper()
	packageDir := findUpgradeFixturePackageDir(t)
	if err := os.Chdir(packageDir); err != nil {
		t.Fatalf("switch to fixture package directory: %v", err)
	}
	for _, entry := range os.Environ() {
		if key, _, _ := strings.Cut(entry, "="); strings.HasPrefix(key, "KANDEV_FEATURES_") {
			if err := os.Unsetenv(key); err != nil {
				t.Fatalf("clear fixture feature environment %s: %v", key, err)
			}
		}
	}
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(filepath.Join(home, "data"), 0o700); err != nil {
		t.Fatalf("prepare upgrade browser home: %v", err)
	}
	target := &ssoUpgradeTarget{engine: "sqlite", root: root, home: home}
	target.cfg = &config.Config{HomeDir: home}
	target.cfg.Database.Driver = "sqlite"
	target.cfg.Database.Path = filepath.Join(home, "data", "kandev.db")
	target.applyPriorSchema(t)
	cell := ssoUpgradeCell{
		Name: "sqlite/local/tenancy-on", Engine: "sqlite",
		Mode: ssoUpgradeMode{Auth: true, MultiTenancy: true, LegacyPlugin: true, UsageHistory: true},
	}
	target.seed(t, cell)
	if authVersion == 2 {
		tx, err := target.rawDB(t).BeginTxx(t.Context(), nil)
		if err != nil {
			t.Fatalf("begin legacy 2/2 fixture preparation: %v", err)
		}
		if err := authstore.PrepareSSOSchemaInTransaction(t.Context(), tx, 2); err != nil {
			_ = tx.Rollback()
			t.Fatalf("prepare legacy auth v2 fixture: %v", err)
		}
		if err := orgunit.PrepareUnitGrantSchemaInTransaction(t.Context(), tx, 2); err != nil {
			_ = tx.Rollback()
			t.Fatalf("prepare legacy unit grant v2 fixture: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("commit legacy 2/2 fixture: %v", err)
		}
	}
	harness := &ssoUpgradeHarness{
		order:     "05",
		candidate: ssoUpgradeBuild{Name: "candidate", Revision: ssoCurrentRevision(t)},
	}
	runtime, err := harness.boot(t.Context(), harness.candidate, target, cell)
	if err != nil {
		t.Fatalf("boot upgraded browser fixture: %v", err)
	}
	return &upgradeBrowserFixture{target: target, cell: cell}, runtime
}

func (u *upgradeBrowserFixture) router(runtime *ssoUpgradeRuntime) (*gin.Engine, error) {
	assets, _, ok := webAssetsFS()
	if !ok {
		return nil, errors.New("web dist assets unavailable: set KANDEV_WEB_DIST_DIR")
	}
	router := gin.New()
	router.Use(gin.Recovery())
	router.POST("/__fixture/reset", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.Use(authhttpmw.Middleware(runtime.authSvc))
	log := newTestLogger()
	authhttpapi.RegisterRoutes(router, runtime.authSvc, nil, log)
	router.GET("/api/v1/users/directory", func(c *gin.Context) {
		identity, ok := authn.FromGin(c)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		users, err := runtime.repos.UserAccounts.ListUsers(c.Request.Context())
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "directory unavailable"})
			return
		}
		out := make([]gin.H, 0, len(users))
		for _, user := range users {
			if user == nil || user.Status != usermodels.StatusActive {
				continue
			}
			if identity.OrgID != "" && user.OrgID != identity.OrgID {
				continue
			}
			out = append(out, gin.H{"id": user.ID, "display_name": user.DisplayName})
		}
		c.JSON(http.StatusOK, gin.H{"users": out, "total": len(out)})
	})
	router.GET("/api/v1/workspaces", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"workspaces": []any{}, "total": 0})
	})
	router.GET("/api/v1/workspaces/running-task-counts", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"counts": map[string]int{}})
	})
	router.GET("/api/v1/executors", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"executors": []any{}, "total": 0})
	})
	router.GET("/api/v1/agents", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"agents": []any{}, "total": 0})
	})
	router.GET("/api/v1/agents/discovery", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"agents": []any{}, "total": 0})
	})
	router.GET("/api/v1/agents/available", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"agents": []any{}, "tools": []any{}, "total": 0})
	})
	router.GET("/api/v1/features", func(c *gin.Context) {
		c.JSON(http.StatusOK, config.FeaturesConfig{Auth: true, MultiTenancy: true, UsageHistory: true})
	})
	router.GET("/api/v1/user", func(c *gin.Context) {
		identity, ok := authn.FromGin(c)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		user, err := runtime.repos.UserAccounts.GetUser(c.Request.Context(), identity.UserID)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "user unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"user": user})
	})
	router.GET("/api/v1/user/settings", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"settings": gin.H{}})
	})
	webHandler := webapp.NewHandler(assets,
		webapp.WithRuntimeConfig(webapp.RuntimeConfig{
			APIPrefix: "/api/v1", WebSocketPath: "/ws", NonProduction: true, Locale: "en",
		}),
		webapp.WithPayloadBuilder(func(req *http.Request, route webapp.RouteClassification, _ webapp.BootPayloadOptions) webapp.BootPayload {
			return ssoUpgradeBrowserBootPayload(req, runtime, route)
		}),
	)
	router.GET("/api/v1/app-state", func(c *gin.Context) {
		routePath := c.Query("path")
		if routePath == "" {
			routePath = "/"
		}
		c.Header("Cache-Control", "no-store, no-transform")
		c.JSON(http.StatusOK, ssoUpgradeBrowserBootPayload(c.Request, runtime, webapp.ClassifyRoute(routePath)))
	})
	router.NoRoute(func(c *gin.Context) {
		webHandler.ServeHTTP(c.Writer, c.Request)
	})
	return router, nil
}

func ssoUpgradeBrowserBootPayload(req *http.Request, runtime *ssoUpgradeRuntime, route webapp.RouteClassification) webapp.BootPayload {
	features := config.FeaturesConfig{Auth: true, MultiTenancy: true, UsageHistory: true}
	encoded, _ := json.Marshal(features)
	var featureMap map[string]any
	_ = json.Unmarshal(encoded, &featureMap)
	initial := map[string]any{"features": featureMap}
	var identity *authn.Identity
	if current, ok := authn.IdentityFromContext(req.Context()); ok {
		identity = &current
	}
	authState := runtime.authSvc.StateFor(req.Context(), identity)
	authState.SSOProviders = ssoProvidersForBoot(req.Context(), routeParams{
		authSvc: runtime.authSvc, services: &Services{Plugins: runtime.pluginSv},
	})
	initial["auth"] = authState
	return webapp.NewBootPayload(route, webapp.RuntimeConfig{
		APIPrefix: "/api/v1", WebSocketPath: "/ws", NonProduction: true, Locale: "en",
	}, initial)
}

// TestSSOAccessUIBrowserFixture is compiled into bin/e2e-sso-fixture for the
// seeded team SSO browser journeys. Ordinary package runs skip it because the
// production binary never seeds an active binding or synthetic IdP.
func TestSSOAccessUIBrowserFixture(t *testing.T) {
	root := strings.TrimSpace(os.Getenv("KANDEV_E2E_SSO_FIXTURE_ROOT"))
	if root == "" {
		t.Skip("used only by the isolated seeded team SSO browser fixture")
	}
	if !strings.HasPrefix(filepath.Base(root), "kandev-e2e-") {
		t.Fatalf("refusing non-disposable SSO browser fixture root %q", root)
	}
	gin.SetMode(gin.ReleaseMode)
	variant := strings.TrimSpace(os.Getenv("KANDEV_E2E_SSO_FIXTURE_VARIANT"))
	if variant == "upgrade" || variant == "upgrade-v2" {
		authVersion := 1
		if variant == "upgrade-v2" {
			authVersion = 2
		}
		upgrade, runtime := newUpgradeBrowserFixture(t, root, authVersion)
		router, err := upgrade.router(runtime)
		if err != nil {
			t.Fatalf("upgrade browser fixture router: %v", err)
		}
		server := httptest.NewUnstartedServer(router)
		server.StartTLS()
		defer server.Close()
		if _, err := fmt.Fprintf(os.Stdout, "KANDEV_E2E_SSO_FIXTURE_URL=%s\n", server.URL); err != nil {
			t.Fatalf("print upgrade browser fixture URL: %v", err)
		}
		select {}
	}
	fixture := newBrowserSSOFixture(t)
	if variant == "prepared-legacy" {
		fixture = newBrowserSSOFixtureWithMode(t, authstore.SSOModeLegacy)
	}
	router, err := fixture.router()
	if err != nil {
		t.Fatalf("browser fixture router: %v", err)
	}
	server := httptest.NewUnstartedServer(router)
	server.StartTLS()
	defer server.Close()
	fixture.baseURL = server.URL
	fixture.adapter.baseURL = server.URL
	if err := fixture.reset(); err != nil {
		t.Fatalf("seed browser fixture: %v", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "KANDEV_E2E_SSO_FIXTURE_URL=%s\n", server.URL); err != nil {
		t.Fatalf("print browser fixture URL: %v", err)
	}
	select {}
}
