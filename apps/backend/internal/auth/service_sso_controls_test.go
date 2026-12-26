package auth

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestSSOControlMutationRequiresFreshLocalPasswordSession(t *testing.T) {
	f := newPreparedSSOFixture(t)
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

func TestSSOControlsStayDeniedUntilPrepared(t *testing.T) {
	for _, profileVersion := range []int{1, 2} {
		t.Run(fmt.Sprintf("auth-v%d", profileVersion), func(t *testing.T) {
			f := newServiceFixture(t, false)
			setupEnabled(t, f)
			if profileVersion == 2 {
				tx, err := f.authDB.BeginTxx(context.Background(), nil)
				if err != nil {
					t.Fatal(err)
				}
				if err := store.PrepareSSOSchemaInTransaction(context.Background(), tx, 2); err != nil {
					_ = tx.Rollback()
					t.Fatalf("prepare 2/2 control fixture: %v", err)
				}
				if err := tx.Commit(); err != nil {
					t.Fatal(err)
				}
				prepared, err := store.New(f.authDB, f.authDB)
				if err != nil {
					t.Fatalf("reopen v2 auth store: %v", err)
				}
				f.svc.store = prepared
			}
			ctx := context.Background()
			_, token, err := f.svc.Login(ctx, "admin@x.dev", "adminpass123", "test", "127.0.0.1")
			if err != nil {
				t.Fatalf("login local admin: %v", err)
			}
			actor, ok, err := f.svc.ResolveSessionToken(ctx, token, "127.0.0.1")
			if err != nil || !ok {
				t.Fatalf("resolve local admin: actor=%+v ok=%v err=%v", actor, ok, err)
			}
			if f.svc.SSOAdminCapability(ctx, actor) {
				t.Fatal("unprepared schema exposed SSO admin capability")
			}
			if _, err := f.svc.SSOControlBindings(ctx, actor); !errors.Is(err, ErrSSODenied) {
				t.Fatalf("binding read error = %v, want denial", err)
			}
			if _, err := f.svc.SSOControlLinks(ctx, actor, "binding-1"); !errors.Is(err, ErrSSODenied) {
				t.Fatalf("link read error = %v, want denial", err)
			}
			applyCalled, liveCalled := false, false
			f.svc.SetSSOBindingLiveConfig(func(context.Context, store.SSOProviderBinding) (string, string, string, error) {
				liveCalled = true
				return "config", "slot", "package", nil
			})
			if err := f.svc.WithSSOControlMutation(ctx, actor, "adminpass123", func(*sqlx.Tx) error {
				applyCalled = true
				return nil
			}); !errors.Is(err, ErrSSODenied) {
				t.Fatalf("control mutation error = %v, want denial", err)
			}
			if _, err := f.svc.CreateSSODraft(ctx, actor, "adminpass123", SSODraftInput{}); !errors.Is(err, ErrSSODenied) {
				t.Fatalf("draft create error = %v, want denial", err)
			}
			if applyCalled || liveCalled {
				t.Fatalf("unprepared control reached mutation or adapter: apply=%v live=%v", applyCalled, liveCalled)
			}
			var bindings, audits, version int
			if err := f.authDB.Get(&bindings, `SELECT COUNT(*) FROM auth_sso_bindings`); err != nil {
				t.Fatal(err)
			}
			if err := f.authDB.Get(&audits, `SELECT COUNT(*) FROM auth_sso_audit_events`); err != nil {
				t.Fatal(err)
			}
			if err := f.authDB.Get(&version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil {
				t.Fatal(err)
			}
			if bindings != 0 || audits != 0 || version != profileVersion {
				t.Fatalf("unprepared control changed data: bindings=%d audits=%d version=%d", bindings, audits, version)
			}
		})
	}
}

func TestSSOControlMutationRejectsPATMappedAndUnprovenSessions(t *testing.T) {
	f := newPreparedSSOFixture(t)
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
	f := newPreparedSSOFixture(t)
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
	f := newPreparedSSOFixture(t)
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
	f := newPreparedSSOFixture(t)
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
	f := newPreparedSSOFixture(t)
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
