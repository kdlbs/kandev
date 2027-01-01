package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

func TestUpdateSSOPolicyRequiresLocalRecoveryAuthorityInBoundScope(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.cfg.Features.MultiTenancy = true
	f.svc.SetSSOTenantGuard(func(context.Context, *sqlx.Tx, string) (bool, error) { return true, nil })
	f.svc.SetOrgStatusChecker(func(context.Context, string) (bool, error) { return true, nil })
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(
		`UPDATE users SET org_id = 'home-org', is_operator = 1 WHERE id = ?`), "default-user"); err != nil {
		t.Fatalf("seed local home operator: %v", err)
	}
	identity, _, _ := loginLocalWithBrowser(t, f, "admin@x.dev", "adminpass123")
	binding := seedSSOV2TestBinding(t, f, "no-bound-recovery", "organization", "bound-org", nil)
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(`UPDATE auth_sso_bindings SET enabled = FALSE WHERE id = ?`), binding.ID); err != nil {
		t.Fatalf("disable binding before enabling-policy attempt: %v", err)
	}
	binding, err := f.svc.store.GetSSOProviderBinding(ctx, binding.ID)
	if err != nil {
		t.Fatalf("read disabled binding: %v", err)
	}
	_, err = f.svc.UpdateSSOPolicy(ctx, identity, "adminpass123", binding.ID, binding.Revision,
		SSOPolicyUpdate{AdmissionDomains: []string{"x.dev"}, Enabled: true})
	if !errors.Is(err, ErrSSODenied) {
		t.Fatalf("enable binding without bound-scope recovery admin = %v, want ErrSSODenied", err)
	}
	stored, err := f.svc.store.GetSSOProviderBinding(ctx, binding.ID)
	if err != nil || stored.Enabled || stored.Revision != binding.Revision {
		t.Fatalf("denied policy update changed binding = %+v err=%v", stored, err)
	}
	var auditCount int
	if err := f.authDB.GetContext(ctx, &auditCount, f.authDB.Rebind(
		`SELECT COUNT(*) FROM auth_sso_audit_events WHERE binding_id = ? AND kind = 'policy_update'`), binding.ID); err != nil {
		t.Fatal(err)
	}
	if auditCount != 0 {
		t.Fatalf("denied policy update audit count = %d, want zero", auditCount)
	}
}

func TestUpdateSSOPolicyAllowsGroupOnlyAdminRuleWithSeparateAdmissionConstraint(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.cfg.Features.MultiTenancy = true
	f.svc.SetSSOTenantGuard(func(context.Context, *sqlx.Tx, string) (bool, error) { return true, nil })
	f.svc.SetOrgStatusChecker(func(context.Context, string) (bool, error) { return true, nil })
	if _, err := f.authDB.ExecContext(ctx, f.authDB.Rebind(
		`UPDATE users SET org_id = 'home-org', is_operator = 1 WHERE id = ?`), "default-user"); err != nil {
		t.Fatalf("seed local home operator: %v", err)
	}
	if err := f.svc.CreateUserInOrg(ctx, "bound-org", "bound-admin@x.dev", "bound-admin-pass", "Bound admin"); err != nil {
		t.Fatalf("create bound-scope recovery admin: %v", err)
	}
	identity, _, _ := loginLocalWithBrowser(t, f, "admin@x.dev", "adminpass123")
	binding := seedSSOV2TestBinding(t, f, "group-only-admin-rule", "organization", "bound-org", nil)
	updated, err := f.svc.UpdateSSOPolicy(ctx, identity, "adminpass123", binding.ID, binding.Revision,
		SSOPolicyUpdate{
			AdmissionGroups: []string{"team"},
			RoleRules:       []store.SSORoleRule{{Group: "platform-admin", Role: string(usermodels.RoleAdmin)}},
			Enabled:         true,
		})
	if err != nil {
		t.Fatalf("save group-only admin role rule: %v", err)
	}
	stored, err := f.svc.store.GetSSOProviderBinding(ctx, binding.ID)
	if err != nil {
		t.Fatalf("read group-only admin policy: %v", err)
	}
	adminGroupAlone := SSOV2Assertion{Email: "admin@x.dev", EmailVerified: true, Subject: "admin-subject", Groups: []string{"platform-admin"}}
	if admittedSSOAssertion(stored, adminGroupAlone) {
		t.Fatal("admin role group bypassed the separately configured team admission group")
	}
	teamMember := adminGroupAlone
	teamMember.Groups = []string{"team"}
	if !admittedSSOAssertion(stored, teamMember) || mappedSSOAdmin(stored, teamMember.Groups) {
		t.Fatal("team admission did not admit an ordinary member without the admin group")
	}
	teamAdmin := adminGroupAlone
	teamAdmin.Groups = []string{"team", "platform-admin"}
	if !admittedSSOAssertion(stored, teamAdmin) || !mappedSSOAdmin(stored, teamAdmin.Groups) {
		t.Fatal("team-admitted platform admin did not receive mapped organization administration")
	}
	_, err = f.svc.UpdateSSOPolicy(ctx, identity, "adminpass123", binding.ID, updated.Revision,
		SSOPolicyUpdate{RoleRules: []store.SSORoleRule{{Group: "platform-admin", Role: string(usermodels.RoleAdmin)}}, Enabled: true})
	if !errors.Is(err, ErrSSOPolicyInvalid) {
		t.Fatalf("policy with no admission constraint = %v, want ErrSSOPolicyInvalid", err)
	}
	_, err = f.svc.UpdateSSOPolicy(ctx, identity, "adminpass123", binding.ID, updated.Revision,
		SSOPolicyUpdate{
			AdmissionGroups: []string{"platform-admin"},
			RoleRules:       []store.SSORoleRule{{Group: "platform-admin", Role: string(usermodels.RoleAdmin)}},
			Enabled:         true,
		})
	if !errors.Is(err, ErrSSOPolicyInvalid) {
		t.Fatalf("admin role group as sole group admission = %v, want ErrSSOPolicyInvalid", err)
	}
}
