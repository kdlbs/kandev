package backendapp

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	userstore "github.com/kandev/kandev/internal/user/store"
)

type bootSSOAdapter struct{}

func (bootSSOAdapter) Resolve(_ context.Context, binding authstore.SSOProviderBinding, redirect string) (auth.SSOV2BindingSnapshot, error) {
	return auth.SSOV2BindingSnapshot{
		PluginID: binding.PluginID, PackageDigest: binding.PackageDigest,
		ConfigSHA256: binding.ConfigSHA256, ApprovedDigest: binding.ApprovedDigest,
		RuntimeGeneration: 1, BindingID: binding.ID, Revision: binding.Revision,
		Issuer: binding.Issuer, Endpoint: binding.AuthorizationEndpoint,
		ClientID: binding.ClientID, RedirectURI: redirect, GroupClaim: binding.GroupClaim,
	}, nil
}

func (bootSSOAdapter) Start(context.Context, auth.SSOV2BindingSnapshot, string, string, string) (string, error) {
	return "", nil
}

func (bootSSOAdapter) Finish(context.Context, auth.SSOV2BindingSnapshot, string, string, string, string) (auth.SSOV2Assertion, error) {
	return auth.SSOV2Assertion{}, nil
}

func (bootSSOAdapter) Pin(context.Context, auth.SSOV2BindingSnapshot) (func(), error) {
	return func() {}, nil
}

func TestSSOProvidersForBootUsesSeededHostBinding(t *testing.T) {
	ctx := context.Background()
	conn := openSSOTestDatabase(t)
	users, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("user store: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	st, err := authstore.NewWithLatestSSOSchema(conn, conn)
	if err != nil {
		t.Fatalf("auth store: %v", err)
	}
	passwordHash, err := auth.HashPassword("operator-password")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if err := st.CreateIdentity(ctx, &authstore.LoginIdentity{
		UserID: userstore.DefaultUserID, Provider: authstore.ProviderLocal, PasswordHash: passwordHash,
	}); err != nil {
		t.Fatalf("create local identity: %v", err)
	}
	now := time.Now().UTC()
	if _, err := conn.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("seed active mode: %v", err)
	}
	if _, err := conn.Exec(conn.Rebind(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id,
		 group_claim, default_role, admission_domains_json, admission_groups_json, role_rules_json,
		 client_secret_ref, org_id, scope_kind, package_digest, revision, enabled, created_at, updated_at)
		VALUES ('binding-1', 'plugin-1', 'provider-1', 'https://idp.example', 'https://idp.example/auth',
		 'https://kandev.example', 'client-1', 'groups', 'member', '["example.com"]', '[]', '[]',
		 'secret-ref', '', 'instance', 'package-digest', 1, TRUE, ?, ?)`), now, now); err != nil {
		t.Fatalf("seed binding: %v", err)
	}
	if _, err := conn.Exec(conn.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, coverage_sha256, created_at)
		VALUES ('binding-1', 1, 'config-digest', 'approved-digest', ?, ?)`), authstore.SSOCoverageSHA256(nil, nil), now); err != nil {
		t.Fatalf("seed binding revision: %v", err)
	}
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	svc, err := auth.NewService(ctx, auth.Deps{Cfg: cfg, Store: st, Users: users})
	if err != nil {
		t.Fatalf("auth service: %v", err)
	}
	svc.SetSSOV2Adapter(bootSSOAdapter{})

	got := ssoProvidersForBoot(context.Background(), routeParams{authSvc: svc})
	want := []auth.SSOProvider{{
		ID: "provider-1", DisplayName: "provider-1", InitiateURL: "/api/v1/sso/binding-1/start",
	}}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("active SSO providers = %#v, want %#v", got, want)
	}
}
