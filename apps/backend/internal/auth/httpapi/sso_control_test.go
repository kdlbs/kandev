package httpapi

import (
	"context"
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

func TestSSOControlBindingReadIsAvailableToLocalAdmin(t *testing.T) {
	router, _ := newAPIFixture(t, true)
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
	router, _ := newAPIFixture(t, true)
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
	store, err := authstore.New(conn, conn)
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
	if _, err := db.Exec(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, created_at)
		VALUES ('binding-1', 1, 'config-digest', 'approved-digest', ?)`, now); err != nil {
		t.Fatalf("seed SSO binding revision: %v", err)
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
