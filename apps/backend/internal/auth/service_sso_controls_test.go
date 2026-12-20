package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestSSOControlMutationRequiresFreshLocalPasswordSession(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	_, token, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "test", "127.0.0.1")
	if err != nil {
		t.Fatalf("login local admin: %v", err)
	}
	identity, ok, err := f.svc.ResolveSessionToken(ctx, token, "127.0.0.1")
	if err != nil || !ok {
		t.Fatalf("resolve local admin session: identity=%+v ok=%v err=%v", identity, ok, err)
	}
	called := false
	apply := func(*sqlx.Tx) error { called = true; return nil }
	if err := f.svc.WithSSOControlMutation(ctx, identity, "wrong-password", apply); !errors.Is(err, ErrSSODenied) {
		t.Fatalf("mutation with wrong password = %v, want ErrSSODenied", err)
	}
	if called {
		t.Fatal("mutation callback ran after wrong password proof")
	}
	if err := f.svc.WithSSOControlMutation(ctx, identity, "adminpass123", apply); err != nil {
		t.Fatalf("mutation with fresh local proof: %v", err)
	}
	if !called {
		t.Fatal("mutation callback did not run for the local administrator")
	}
}

func TestSSOControlMutationRejectsPATMappedAndUnprovenSessions(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	_, token, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "test", "127.0.0.1")
	if err != nil {
		t.Fatalf("login local admin: %v", err)
	}
	identity, ok, err := f.svc.ResolveSessionToken(ctx, token, "127.0.0.1")
	if err != nil || !ok {
		t.Fatalf("resolve local admin session: identity=%+v ok=%v err=%v", identity, ok, err)
	}
	cases := []struct {
		name   string
		change func(*authn.Identity)
	}{
		{name: "PAT", change: func(identity *authn.Identity) { identity.TokenID = "pat-1" }},
		{name: "mapped administrator", change: func(identity *authn.Identity) { identity.MappedOrgAdmin = true }},
		{name: "legacy provenance", change: func(identity *authn.Identity) { identity.CredentialProvenance = store.CredentialProvenanceLegacy }},
		{name: "no browser session", change: func(identity *authn.Identity) { identity.SessionID = "" }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			candidate := identity
			test.change(&candidate)
			called := false
			err := f.svc.WithSSOControlMutation(ctx, candidate, "adminpass123", func(*sqlx.Tx) error {
				called = true
				return nil
			})
			if !errors.Is(err, ErrSSODenied) || called {
				t.Fatalf("control mutation error=%v callback=%v, want denial before callback", err, called)
			}
		})
	}
}

func TestSSOControlAuthorityRequiresIndependentLocalCredentialAcrossTenancyModes(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	if _, err := f.authDB.ExecContext(ctx, `UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("activate seeded test mode: %v", err)
	}
	f.svc.ssoMode.Store(store.SSOModeActive)
	identity, token, _ := loginLocalWithBrowser(t, f, "admin@x.dev", "adminpass123")
	assertAuthority := func(name string, candidate authn.Identity, wantAllowed bool) {
		t.Helper()
		active, allowed, err := f.svc.SSOControlAuthority(ctx, candidate)
		if err != nil || !active || allowed != wantAllowed {
			t.Fatalf("%s authority active=%v allowed=%v err=%v, want active=true allowed=%v", name, active, allowed, err, wantAllowed)
		}
	}
	assertAuthority("local admin without tenancy", identity, true)

	pat := identity
	pat.TokenID = "pat-1"
	pat.CredentialProvenance = "pat"
	assertAuthority("PAT", pat, false)
	mapped := identity
	mapped.MappedOrgAdmin = true
	assertAuthority("mapped administrator", mapped, false)

	f.svc.cfg.Features.MultiTenancy = true
	f.svc.SetSSOTenantGuard(func(context.Context, *sqlx.Tx, string) (bool, error) { return true, nil })
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(
		`UPDATE users SET org_id = 'home-org', is_operator = 0 WHERE id = ?`), identity.UserID); err != nil {
		t.Fatalf("make local tenant admin non-operator: %v", err)
	}
	identity, ok, err := f.svc.ResolveSessionToken(ctx, token, "127.0.0.1")
	if err != nil || !ok {
		t.Fatalf("resolve non-operator tenant admin: identity=%+v ok=%v err=%v", identity, ok, err)
	}
	assertAuthority("non-operator tenant admin", identity, false)
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(
		`UPDATE users SET role = ?, is_operator = 1 WHERE id = ?`), usermodels.RoleMember, identity.UserID); err != nil {
		t.Fatalf("make local member an independent operator: %v", err)
	}
	identity, ok, err = f.svc.ResolveSessionToken(ctx, token, "127.0.0.1")
	if err != nil || !ok || !identity.Instance || identity.Role != authn.RoleMember {
		t.Fatalf("resolve member operator: identity=%+v ok=%v err=%v", identity, ok, err)
	}
	assertAuthority("local operator with tenancy", identity, true)

	binding := seedSSOV2TestBinding(t, f, "authority-link", "instance", "", []string{"example.com"})
	if err := f.svc.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return store.InsertSSOLinkInTransaction(ctx, tx, &store.SSOLink{
			BindingID: binding.ID, Issuer: binding.Issuer, Subject: "operator-link",
			UserID: identity.UserID, CredentialProvenance: store.CredentialProvenanceSSO,
		})
	}); err != nil {
		t.Fatalf("link local operator: %v", err)
	}
	assertAuthority("linked local operator", identity, false)
}

func TestDisabledSSOLinkDoesNotRemoveLocalControlAuthority(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	_, token, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "test", "127.0.0.1")
	if err != nil {
		t.Fatalf("login local admin: %v", err)
	}
	identity, ok, err := f.svc.ResolveSessionToken(ctx, token, "127.0.0.1")
	if err != nil || !ok {
		t.Fatalf("resolve local admin session: identity=%+v ok=%v err=%v", identity, ok, err)
	}
	binding := seedSSOV2TestBinding(t, f, "control-binding", "instance", "", []string{"example.com"})
	if err := f.svc.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return store.InsertSSOLinkInTransaction(ctx, tx, &store.SSOLink{
			BindingID: binding.ID, Issuer: binding.Issuer, Subject: "retained-subject",
			UserID: identity.UserID, CredentialProvenance: store.CredentialProvenanceSSO,
		})
	}); err != nil {
		t.Fatalf("insert linked identity: %v", err)
	}
	apply := func(*sqlx.Tx) error { return nil }
	if err := f.svc.WithSSOControlMutation(ctx, identity, "adminpass123", apply); !errors.Is(err, ErrSSODenied) {
		t.Fatalf("control mutation for linked account = %v, want ErrSSODenied", err)
	}
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`UPDATE auth_sso_bindings SET enabled = FALSE WHERE id = ?`), binding.ID); err != nil {
		t.Fatalf("disable retained binding: %v", err)
	}
	if err := f.svc.WithSSOControlMutation(ctx, identity, "adminpass123", apply); err != nil {
		t.Fatalf("control mutation after link became inert: %v", err)
	}
}

func TestTenantOperatorLocalAuthorityRequiresActiveHomeTenant(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.cfg.Features.MultiTenancy = true
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`UPDATE users SET org_id = 'home-org', is_operator = 1 WHERE id = ?`), userstore.DefaultUserID); err != nil {
		t.Fatalf("promote home-tenant operator fixture: %v", err)
	}
	f.svc.SetSSOTenantGuard(func(context.Context, *sqlx.Tx, string) (bool, error) { return false, nil })
	_, token, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "test", "127.0.0.1")
	if err != nil {
		t.Fatalf("login home-tenant operator: %v", err)
	}
	identity, ok, err := f.svc.ResolveSessionToken(ctx, token, "127.0.0.1")
	if err != nil || !ok {
		t.Fatalf("resolve operator session: identity=%+v ok=%v err=%v", identity, ok, err)
	}
	if err := f.svc.WithSSOControlMutation(ctx, identity, "adminpass123", func(*sqlx.Tx) error { return nil }); !errors.Is(err, ErrSSODenied) {
		t.Fatalf("inactive home-tenant operator mutation = %v, want ErrSSODenied", err)
	}
	f.svc.SetSSOTenantGuard(func(context.Context, *sqlx.Tx, string) (bool, error) { return true, nil })
	if err := f.svc.WithSSOControlMutation(ctx, identity, "adminpass123", func(*sqlx.Tx) error { return nil }); err != nil {
		t.Fatalf("active home-tenant operator mutation: %v", err)
	}
}

func TestSSOLinkedAccountCannotBeManuallyPromoted(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	member, err := f.svc.AdminCreateUser(ctx, "linked-member@x.dev", "memberpass123", "Linked member", usermodels.RoleMember)
	if err != nil {
		t.Fatalf("create linked member: %v", err)
	}
	binding := seedSSOV2TestBinding(t, f, "promotion-binding", "instance", "", []string{"x.dev"})
	if _, err := f.authDB.ExecContext(ctx, `UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("seed active SSO mode: %v", err)
	}
	f.svc.ssoMode.Store(store.SSOModeActive)
	if err := f.svc.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return store.InsertSSOLinkInTransaction(ctx, tx, &store.SSOLink{
			BindingID: binding.ID, Issuer: binding.Issuer, Subject: "linked-member-subject",
			UserID: member.ID, CredentialProvenance: store.CredentialProvenanceSSO,
		})
	}); err != nil {
		t.Fatalf("insert live link: %v", err)
	}
	adminIdentity, _, _ := loginLocalWithBrowser(t, f, "admin@x.dev", "adminpass123")
	adminCtx := authn.WithIdentity(ctx, adminIdentity)
	if _, err := f.svc.AdminSetRoleStatus(adminCtx, member.ID, usermodels.RoleAdmin, ""); err != ErrSSODenied {
		t.Fatalf("manual promotion with a live link = %v, want ErrSSODenied", err)
	}
	stored, err := f.users.GetUser(ctx, member.ID)
	if err != nil || stored.Role != usermodels.RoleMember {
		t.Fatalf("denied promotion changed stored role: user=%+v err=%v", stored, err)
	}
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`UPDATE auth_sso_bindings SET enabled = FALSE WHERE id = ?`), binding.ID); err != nil {
		t.Fatalf("disable SSO binding: %v", err)
	}
	promoted, err := f.svc.AdminSetRoleStatus(adminCtx, member.ID, usermodels.RoleAdmin, "")
	if err != nil || promoted.Role != usermodels.RoleAdmin {
		t.Fatalf("promotion after link became inert = %+v, %v; want allowed manual promotion", promoted, err)
	}
}
