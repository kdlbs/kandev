package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/auth"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestSSOControlBindingReadDeniesUnpreparedAdmin(t *testing.T) {
	router, _ := newAPIFixture(t, true)
	admin := &apiClient{t: t, router: router}
	setupOn(t, admin, "localhost")
	if rec := admin.do(http.MethodGet, "/api/v1/sso/admin/bindings", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("unprepared binding read returned %d", rec.Code)
	}
}

func TestSSOControlBindingReadIsAvailableToLocalAdmin(t *testing.T) {
	router, _ := newSSOControlFixture(t)
	admin := &apiClient{t: t, router: router}
	setupOn(t, admin, "localhost")

	rec := admin.do(http.MethodGet, "/api/v1/sso/admin/bindings", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("local admin SSO binding read = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if got, want := rec.Body.String(), `{"bindings":[]}`; got != want {
		t.Fatalf("local admin SSO binding read body = %q, want %q", got, want)
	}
}

func TestSSOControlBindingReadDeniesMember(t *testing.T) {
	router, _ := newSSOControlFixture(t)
	admin := &apiClient{t: t, router: router}
	setupOn(t, admin, "localhost")
	created := admin.do(http.MethodPost, "/api/v1/users", map[string]any{
		"email": "member@x.dev", "password": "memberpass123", "display_name": "Member", "role": "member",
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create member: %d body=%s", created.Code, created.Body.String())
	}

	member := &apiClient{t: t, router: router}
	login := member.do(http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": "member@x.dev", "password": "memberpass123",
	})
	if login.Code != http.StatusOK {
		t.Fatalf("member login: %d body=%s", login.Code, login.Body.String())
	}
	denied := member.do(http.MethodGet, "/api/v1/sso/admin/bindings", nil)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("member SSO binding read = %d body=%s, want 403", denied.Code, denied.Body.String())
	}
}

func TestSSOPolicyUpdateRequiresFreshProofAndKeepsTrustSecretRedacted(t *testing.T) {
	router, db := newSSOControlFixture(t)
	admin := &apiClient{t: t, router: router}
	setupOn(t, admin, "kandev.example")
	seedSSOControlBinding(t, db)
	path := "https://kandev.example/api/v1/sso/admin/bindings/binding-1/policy"
	policy := map[string]any{
		"revision": 1, "password": "adminpass123", "enabled": true,
		"admission_domains": []string{"example.com", "acme.com"},
		"admission_groups":  []string{}, "role_rules": []any{},
	}
	sameOrigin := func(req *http.Request) {
		req.Header.Set("Origin", "https://kandev.example")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	crossSite := admin.do(http.MethodPut, path, policy, func(req *http.Request) {
		req.Header.Set("Origin", "https://evil.example")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
	})
	if crossSite.Code != http.StatusForbidden {
		t.Fatalf("cross-site policy update = %d, want 403", crossSite.Code)
	}
	assertSSOPolicyRevision(t, db, 1)

	wrongPassword := map[string]any{
		"revision": 1, "password": "wrong-password", "enabled": true,
		"admission_domains": []string{"example.com", "acme.com"},
		"admission_groups":  []string{}, "role_rules": []any{},
	}
	wrong := admin.do(http.MethodPut, path, wrongPassword, sameOrigin)
	if wrong.Code != http.StatusForbidden {
		t.Fatalf("policy update with stale password proof = %d, want 403", wrong.Code)
	}
	assertSSOPolicyRevision(t, db, 1)

	request := admin.do(http.MethodPut, path, policy, sameOrigin)
	if request.Code != http.StatusOK {
		t.Fatalf("local admin SSO policy update = %d body=%s, want 200", request.Code, request.Body.String())
	}
	if got, want := request.Header().Get("Cache-Control"), "no-store"; got != want {
		t.Fatalf("policy response Cache-Control = %q, want %q", got, want)
	}
	if got := request.Body.String(); containsAny(got, "client_secret_ref", "secret-reference") {
		t.Fatalf("policy response exposed trust secret reference: %s", got)
	}
	var revision int64
	var domains string
	if err := db.QueryRow(`SELECT revision, admission_domains_json FROM auth_sso_bindings WHERE id = 'binding-1'`).Scan(&revision, &domains); err != nil {
		t.Fatalf("read updated SSO policy: %v", err)
	}
	if revision != 2 || domains != `["acme.com","example.com"]` {
		t.Fatalf("stored policy revision=%d domains=%s, want revision 2 and both exact domains", revision, domains)
	}
}

func assertSSOPolicyRevision(t *testing.T, db *sqlx.DB, want int64) {
	t.Helper()
	var got int64
	if err := db.QueryRow(`SELECT revision FROM auth_sso_bindings WHERE id = 'binding-1'`).Scan(&got); err != nil {
		t.Fatalf("read SSO policy revision: %v", err)
	}
	if got != want {
		t.Fatalf("SSO policy revision = %d after denied request, want %d", got, want)
	}
}

func newSSOControlFixture(t *testing.T) (*gin.Engine, *sqlx.DB) {
	t.Helper()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open auth database: %v", err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	users, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("create user store: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	store, err := authstore.NewWithLatestSSOSchema(conn, conn)
	if err != nil {
		t.Fatalf("create auth store: %v", err)
	}
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	svc, err := auth.NewService(context.Background(), auth.Deps{Cfg: cfg, Store: store, Users: users})
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	svc.SetSSOBindingLiveConfig(func(context.Context, authstore.SSOProviderBinding) (string, string, string, error) {
		return "config-digest", "slot-1", "package-digest", nil
	})
	gin.SetMode(gin.TestMode)
	router := gin.New()
	if err := router.SetTrustedProxies(nil); err != nil {
		t.Fatalf("clear trusted proxy defaults: %v", err)
	}
	router.Use(authhttpmw.Middleware(svc))
	RegisterRoutes(router, svc, nil, nil)
	return router, conn
}

func seedSSOControlBinding(t *testing.T, db *sqlx.DB) {
	t.Helper()
	now := time.Now().UTC()
	if _, err := db.Exec(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id,
		 group_claim, default_role, admission_domains_json, admission_groups_json, role_rules_json,
		 trust_unverified_email, sync_role, client_secret_ref, org_id, scope_kind, package_digest,
		 revision, enabled, created_at, updated_at)
		VALUES ('binding-1', 'plugin-1', 'provider-1', 'https://idp.example', 'https://idp.example/auth',
			 'https://kandev.example', 'client-1', 'groups', 'member', '["example.com"]', '[]', '[]',
			 ?, ?, 'secret-reference', '', 'instance', 'package-digest', 1, TRUE, ?, ?)`, false, false, now, now); err != nil {
		t.Fatalf("seed SSO binding: %v", err)
	}
	coverage := authstore.SSOCoverageSHA256([]string{}, []authstore.SSORoleRule{})
	if _, err := db.Exec(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, coverage_sha256, created_at)
		VALUES ('binding-1', 1, 'config-digest', 'approved-digest', 'slot-1', ?, ?)`, coverage, now); err != nil {
		t.Fatalf("seed SSO binding revision: %v", err)
	}
}

func seedSSOControlLink(t *testing.T, db *sqlx.DB) (string, string) {
	t.Helper()
	now := time.Now().UTC()
	userID, linkID := "linked-user-1", "link-1"
	if _, err := db.Exec(`INSERT INTO users
		(id, email, display_name, role, org_id, is_operator, status, settings, settings_revision, created_at, updated_at)
		VALUES (?, 'linked@example.com', 'Linked', 'member', '', 0, 'active', '{}', 0, ?, ?)`, userID, now, now); err != nil {
		t.Fatalf("seed linked user: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO auth_sso_links
		(id, binding_id, issuer, subject, user_id, mapped_org_admin, credential_provenance, created_at,
		 link_generation, last_sequence)
		VALUES (?, 'binding-1', 'https://idp.example', 'linked-subject', ?, FALSE, 'sso', ?, 0, 0)`,
		linkID, userID, now); err != nil {
		t.Fatalf("seed SSO link: %v", err)
	}
	return userID, linkID
}

func sameSSOControlOrigin(req *http.Request) {
	req.Header.Set("Origin", "https://kandev.example")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
}

func crossSSOControlOrigin(req *http.Request) {
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
}

func TestSSOControlOperatorLinkActionsRequireProofOriginAndReadBack(t *testing.T) {
	router, db := newSSOControlFixture(t)
	admin := &apiClient{t: t, router: router}
	setupOn(t, admin, "kandev.example")
	seedSSOControlBinding(t, db)
	_, linkID := seedSSOControlLink(t, db)
	revokePath := "https://kandev.example/api/v1/sso/admin/bindings/binding-1/links/" + linkID + "/revoke"
	linksPath := "https://kandev.example/api/v1/sso/admin/bindings/binding-1/links"
	readGeneration := func() int64 {
		t.Helper()
		rec := admin.do(http.MethodGet, linksPath, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("read links = %d body=%s", rec.Code, rec.Body.String())
		}
		var body struct {
			Links []auth.SSOControlLink `json:"links"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Links) != 1 {
			t.Fatalf("links readback = %s err=%v", rec.Body.String(), err)
		}
		return body.Links[0].LinkGeneration
	}
	if got := readGeneration(); got != 0 {
		t.Fatalf("initial link generation = %d, want 0", got)
	}
	if rec := admin.do(http.MethodPost, revokePath, map[string]any{"password": "adminpass123"}, crossSSOControlOrigin); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site revoke = %d body=%s, want 403", rec.Code, rec.Body.String())
	}
	if rec := admin.do(http.MethodPost, revokePath, map[string]any{"password": "wrong"}, sameSSOControlOrigin); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong-password revoke = %d body=%s, want 403", rec.Code, rec.Body.String())
	}
	if got := readGeneration(); got != 0 {
		t.Fatalf("denied revoke changed link generation to %d", got)
	}
	created := admin.do(http.MethodPost, "/api/v1/users", map[string]any{
		"email": "member@x.dev", "password": "memberpass123", "display_name": "Member", "role": "member",
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create member: %d body=%s", created.Code, created.Body.String())
	}
	member := &apiClient{t: t, router: router}
	if login := member.do(http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": "member@x.dev", "password": "memberpass123",
	}); login.Code != http.StatusOK {
		t.Fatalf("member login: %d body=%s", login.Code, login.Body.String())
	}
	if rec := member.do(http.MethodPost, revokePath, map[string]any{"password": "memberpass123"}, sameSSOControlOrigin); rec.Code != http.StatusForbidden {
		t.Fatalf("member revoke = %d body=%s, want 403", rec.Code, rec.Body.String())
	}
	revoked := admin.do(http.MethodPost, revokePath, map[string]any{"password": "adminpass123"}, sameSSOControlOrigin)
	if revoked.Code != http.StatusOK {
		t.Fatalf("local admin revoke = %d body=%s, want 200", revoked.Code, revoked.Body.String())
	}
	var revokeBody struct {
		Link auth.SSOControlLink `json:"link"`
	}
	if err := json.Unmarshal(revoked.Body.Bytes(), &revokeBody); err != nil || revokeBody.Link.LinkGeneration != 1 {
		t.Fatalf("revoke response = %s err=%v", revoked.Body.String(), err)
	}
	if got := readGeneration(); got != 1 {
		t.Fatalf("revoked link generation readback = %d, want 1", got)
	}
	clearPath := "https://kandev.example/api/v1/sso/admin/bindings/binding-1/links/" + linkID + "/clear-grants"
	if rec := admin.do(http.MethodPost, clearPath, map[string]any{"password": "adminpass123"}, crossSSOControlOrigin); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site clear grants = %d, want 403", rec.Code)
	}
	if rec := admin.do(http.MethodPost, clearPath, map[string]any{"password": "adminpass123"}, sameSSOControlOrigin); rec.Code != http.StatusOK {
		t.Fatalf("clear grants = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
}

func TestSSOControlOperatorBindingRecoveryAndReapprovalRoutes(t *testing.T) {
	router, db := newSSOControlFixture(t)
	admin := &apiClient{t: t, router: router}
	setupOn(t, admin, "kandev.example")
	seedSSOControlBinding(t, db)
	now := time.Now().UTC()
	if _, err := db.Exec(`UPDATE auth_sso_bindings SET revision = 2, suspended = TRUE,
		pending_write_id = 'write-1', pending_write_revision = 2 WHERE id = 'binding-1'`); err != nil {
		t.Fatalf("seed suspended binding: %v", err)
	}
	coverage := authstore.SSOCoverageSHA256([]string{}, nil)
	if _, err := db.Exec(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, coverage_sha256, created_at)
		VALUES ('binding-1', 2, 'config-digest', 'approved-digest', 'slot-1', ?, ?)`, coverage, now); err != nil {
		t.Fatalf("seed suspended revision: %v", err)
	}
	readBinding := func() auth.SSOControlBinding {
		t.Helper()
		rec := admin.do(http.MethodGet, "https://kandev.example/api/v1/sso/admin/bindings", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("read bindings = %d body=%s", rec.Code, rec.Body.String())
		}
		var body struct {
			Bindings []auth.SSOControlBinding `json:"bindings"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Bindings) != 1 {
			t.Fatalf("bindings readback = %s err=%v", rec.Body.String(), err)
		}
		return body.Bindings[0]
	}
	recoverPath := "https://kandev.example/api/v1/sso/admin/bindings/binding-1/recover-write"
	if rec := admin.do(http.MethodPost, recoverPath, map[string]any{"revision": 2, "password": "adminpass123"}, crossSSOControlOrigin); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site recover = %d, want 403", rec.Code)
	}
	if rec := admin.do(http.MethodPost, recoverPath, map[string]any{"revision": 2, "password": "adminpass123"}, sameSSOControlOrigin); rec.Code != http.StatusOK {
		t.Fatalf("recover write = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if binding := readBinding(); !binding.Suspended || binding.Revision != 2 {
		t.Fatalf("binding after recovery readback = %+v, want suspended revision 2", binding)
	}
	reapprovePath := "https://kandev.example/api/v1/sso/admin/bindings/binding-1/reapprove"
	if rec := admin.do(http.MethodPost, reapprovePath, map[string]any{"revision": 2, "password": "wrong"}, sameSSOControlOrigin); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong-password reapprove = %d, want 403", rec.Code)
	}
	if rec := admin.do(http.MethodPost, reapprovePath, map[string]any{
		"revision": 2, "password": "adminpass123", "coverage_confirmed": true,
		"coverage_sha256": readBinding().RequiredGroupsSHA256,
	}, sameSSOControlOrigin); rec.Code != http.StatusOK {
		t.Fatalf("reapprove = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if binding := readBinding(); binding.Suspended || binding.Revision != 3 {
		t.Fatalf("binding after reapprove readback = %+v, want active revision 3", binding)
	}
}

func TestSSOControlRetireRouteRequiresRevisionAndReadsBack(t *testing.T) {
	router, db := newSSOControlFixture(t)
	admin := &apiClient{t: t, router: router}
	setupOn(t, admin, "kandev.example")
	seedSSOControlBinding(t, db)
	retirePath := "https://kandev.example/api/v1/sso/admin/bindings/binding-1/retire"
	if rec := admin.do(http.MethodPost, retirePath, map[string]any{"revision": 2, "password": "adminpass123"}, sameSSOControlOrigin); rec.Code != http.StatusConflict {
		t.Fatalf("stale retire = %d body=%s, want 409", rec.Code, rec.Body.String())
	}
	if rec := admin.do(http.MethodPost, retirePath, map[string]any{"revision": 1, "password": "adminpass123"}, crossSSOControlOrigin); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site retire = %d, want 403", rec.Code)
	}
	if rec := admin.do(http.MethodPost, retirePath, map[string]any{"revision": 1, "password": "adminpass123"}, sameSSOControlOrigin); rec.Code != http.StatusOK {
		t.Fatalf("retire = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
	read := admin.do(http.MethodGet, "https://kandev.example/api/v1/sso/admin/bindings", nil)
	if read.Code != http.StatusOK {
		t.Fatalf("read bindings after retire = %d body=%s", read.Code, read.Body.String())
	}
	var body struct {
		Bindings []auth.SSOControlBinding `json:"bindings"`
	}
	if err := json.Unmarshal(read.Body.Bytes(), &body); err != nil || len(body.Bindings) != 1 ||
		body.Bindings[0].Enabled || body.Bindings[0].Revision != 2 {
		t.Fatalf("binding after retire readback = %s err=%v", read.Body.String(), err)
	}
}

func containsAny(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if strings.Contains(value, candidate) {
			return true
		}
	}
	return false
}
