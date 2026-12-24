package backendapp

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/orgunit"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

func testSSORefreshTenantDeleteFence(t *testing.T, engine string) {
	f := newRefreshFixture(t, engine, true)
	f.createUser("owner", f.orgA.ID, usermodels.RoleAdmin, usermodels.StatusActive)
	f.createWorkspace("ws-shared", "owner", f.orgA.ID, f.shared.ID)
	foreignRoot := f.createUnit(f.orgB.ID, "", orgunit.KindRoot, "", "Org B")
	foreignUnit := f.createUnit(f.orgB.ID, foreignRoot.ID, orgunit.KindStandard, "", "Foreign")
	foreignUser := f.createUser("foreign-owner", f.orgB.ID, usermodels.RoleAdmin, usermodels.StatusActive)
	f.createWorkspace("ws-foreign", foreignUser.ID, f.orgB.ID, foreignUnit.ID)
	if err := f.harness.taskRepo.UpsertWorkspaceMember(f.ctx, &taskmodels.WorkspaceMember{
		WorkspaceID: "ws-foreign", UserID: foreignUser.ID, Role: "maintainer", AddedBy: "manual-foreign",
	}); err != nil {
		t.Fatalf("foreign direct membership: %v", err)
	}
	if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
		UnitID: foreignUnit.ID, UserID: foreignUser.ID, Role: "maintainer", AddedBy: "manual-foreign",
	}); err != nil {
		t.Fatalf("foreign manual membership: %v", err)
	}
	f.seedBinding([]authstore.SSORoleRule{{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.shared.ID}})
	f.adapter.assertion.Groups = []string{"team"}
	result := f.mustSignIn("", "tenant-delete-signin")
	link, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, result.User.ID)
	if err != nil {
		t.Fatalf("lookup tenant link: %v", err)
	}
	if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
		UnitID: f.shared.ID, UserID: result.User.ID, Role: "viewer", AddedBy: "manual-tenant",
	}); err != nil {
		t.Fatalf("tenant manual membership: %v", err)
	}
	manualDigest := f.manualRowDigest()
	foreignDigest := f.directRowDigest()
	foreignUnitDigest := f.unitRowDigest(f.orgB.ID)

	t.Run("reference-first", func(t *testing.T) {
		data := &refreshDataRecorder{}
		svc := f.newOrgService(data, nil)
		if err := svc.Delete(f.ctx, f.orgA.ID, f.orgA.Slug); !errors.Is(err, org.ErrManagedReferences) {
			t.Fatalf("referenced tenant delete = %v, want ErrManagedReferences", err)
		}
		if data.deleted {
			t.Fatal("tenant cleanup ran despite managed reference refusal")
		}
		if _, err := f.orgs.Get(f.ctx, f.orgA.ID); err != nil {
			t.Fatalf("tenant removed despite reference refusal: %v", err)
		}
		// Expired retained grants still block deletion until cleaned.
		f.now = f.now.Add(9 * time.Hour)
		if err := svc.Delete(f.ctx, f.orgA.ID, f.orgA.Slug); !errors.Is(err, org.ErrManagedReferences) {
			t.Fatalf("expired grant tenant delete = %v, want ErrManagedReferences", err)
		}
		f.now = f.now.Add(-9 * time.Hour)
		if got := f.manualRowDigest(); got != manualDigest {
			t.Fatalf("manual rows changed on refusal: %s -> %s", manualDigest, got)
		}
		if got := f.unitRowDigest(f.orgB.ID); got != foreignUnitDigest {
			t.Fatalf("foreign unit rows changed on refusal: %s -> %s", foreignUnitDigest, got)
		}
		if got := f.directRowDigest(); got != foreignDigest {
			t.Fatalf("direct rows changed on refusal: %s -> %s", foreignDigest, got)
		}
	})

	t.Run("deletion-first", func(t *testing.T) {
		localUser := f.createUser("tenant-local", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
		f.createLocalIdentity(localUser, "tenantpass123")
		localToken, _, localIdentity := f.loginLocal(localUser.Email, "tenantpass123")
		_, pat, err := f.auth.MintToken(f.ctx, localUser.ID, "tenant-pat", 0)
		if err != nil {
			t.Fatalf("mint tenant PAT: %v", err)
		}
		heldStart, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start held tenant callback: %v", err)
		}
		heldState := f.adapter.state
		f.exec(`INSERT INTO org_deletions (org_id, started_at, updated_at) VALUES (?, ?, ?)`, f.orgA.ID, f.now, f.now)
		defer f.exec(`DELETE FROM org_deletions WHERE org_id = ?`, f.orgA.ID)
		if _, _, _, _, err := f.auth.LoginWithBrowser(f.ctx, localUser.Email, "tenantpass123", "test", "127.0.0.1", ""); err == nil {
			t.Fatal("password login succeeded during tenant deletion")
		}
		if _, ok, err := f.auth.ResolveSessionToken(f.ctx, localToken, "127.0.0.1"); err != nil || ok {
			t.Fatalf("existing session during tenant deletion = ok %v err %v, want invalid", ok, err)
		}
		if _, ok, err := f.auth.ResolveBearer(f.ctx, pat); err != nil || ok {
			t.Fatalf("PAT during tenant deletion = ok %v err %v, want invalid", ok, err)
		}
		if _, ok := f.auth.RevalidateIdentity(f.ctx, localIdentity); ok {
			t.Fatal("live socket revalidation accepted deleting tenant")
		}
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, heldState, "held-deletion", heldStart.BrowserSecret, "test", "127.0.0.1", authn.Identity{}); err == nil {
			t.Fatal("held callback succeeded after deletion intent")
		}
		if _, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
			t.Fatal("new sign-in started after deletion intent")
		}
		f.adapter.assertion.Subject = "deletion-first-new"
		f.adapter.assertion.Email = "deletion-first@example.com"
		if _, err := f.signIn("", "deletion-first-signin"); err == nil {
			t.Fatal("new subject sign-in succeeded after deletion intent")
		}
		err = f.authStore.WithAuthMutation(f.ctx, func(tx *sqlx.Tx) error {
			return orgunit.ReplaceLinkGrantsInTransaction(f.ctx, tx, link.ID, []orgunit.UnitGrant{{
				BindingID: f.binding.ID, LinkID: link.ID, RuleID: "rule-team", UserID: result.User.ID,
				OrgID: f.orgA.ID, ScopeKind: "organization", UnitID: f.shared.ID, Role: "maintainer",
				BindingRevision: f.binding.Revision, LinkGeneration: link.LinkGeneration,
			}})
		})
		if err == nil {
			t.Fatal("grant writer succeeded after deletion intent committed")
		}
		if _, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, 1,
			auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{},
				RoleRules: []authstore.SSORoleRule{{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.child.ID}}, Enabled: true}); err == nil {
			t.Fatal("policy writer succeeded after deletion intent committed")
		}
		binding, _ := f.authStore.GetSSOProviderBinding(f.ctx, f.binding.ID)
		if binding.Revision != 1 {
			t.Fatalf("fenced policy writer changed revision to %d", binding.Revision)
		}
	})

	t.Run("scoped-cleanup", func(t *testing.T) {
		// Second link in another account must survive selected-link cleanup.
		f.adapter.assertion.Subject = "second-account-subject"
		f.adapter.assertion.Email = "second-account@example.com"
		second := f.mustSignIn("", "tenant-second-signin")
		secondLink, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, second.User.ID)
		if err != nil {
			t.Fatalf("lookup second link: %v", err)
		}
		if err := f.auth.RevokeSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, link.ID); err != nil {
			t.Fatalf("revoke first link: %v", err)
		}
		// A fresh sign-in after revocation restores a current-generation snapshot;
		// cleanup must not erase authority that is no longer a revoked remnant.
		f.adapter.assertion.Subject = "refresh-subject"
		f.adapter.assertion.Email = "member@example.com"
		f.adapter.assertion.Groups = []string{"team"}
		f.mustSignIn("", "tenant-fresh-after-revoke")
		if err := f.auth.ClearRevokedLinkGrants(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, link.ID); !errors.Is(err, auth.ErrSSOControlConflict) {
			t.Fatalf("clear current-generation snapshot = %v, want conflict", err)
		}
		if grants := f.managedGrants(link.ID); len(grants) != 1 {
			t.Fatalf("stale cleanup removed live grants: %+v", grants)
		}
		if err := f.auth.RevokeSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, link.ID); err != nil {
			t.Fatalf("re-revoke first link: %v", err)
		}
		if err := f.auth.ClearRevokedLinkGrants(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, link.ID); err != nil {
			t.Fatalf("clear revoked link grants: %v", err)
		}
		if grants := f.managedGrants(link.ID); len(grants) != 0 {
			t.Fatalf("scoped cleanup left grants: %+v", grants)
		}
		if grants := f.managedGrants(secondLink.ID); len(grants) != 1 {
			t.Fatalf("scoped cleanup removed unrelated grants: %+v", grants)
		}
		if got := f.manualRowDigest(); got != manualDigest {
			t.Fatalf("scoped cleanup changed manual rows: %s -> %s", manualDigest, got)
		}
		if got := f.directRowDigest(); got != foreignDigest {
			t.Fatalf("scoped cleanup changed direct rows: %s -> %s", foreignDigest, got)
		}
		data := &refreshDataRecorder{}
		if err := f.newOrgService(data, nil).Delete(f.ctx, f.orgA.ID, f.orgA.Slug); !errors.Is(err, org.ErrManagedReferences) {
			t.Fatalf("delete with remaining link grant = %v, want ErrManagedReferences", err)
		}
		if data.deleted {
			t.Fatal("cleanup ran with remaining unrelated link grant")
		}
		if err := f.auth.RevokeSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, secondLink.ID); err != nil {
			t.Fatalf("revoke second link: %v", err)
		}
		if err := f.auth.ClearRevokedLinkGrants(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, secondLink.ID); err != nil {
			t.Fatalf("clear second link grants: %v", err)
		}
		// Current rule target still references the tenant even with zero grants.
		if err := f.newOrgService(data, nil).Delete(f.ctx, f.orgA.ID, f.orgA.Slug); !errors.Is(err, org.ErrManagedReferences) {
			t.Fatalf("delete with zero-grant rule target = %v, want ErrManagedReferences", err)
		}
		if data.deleted {
			t.Fatal("cleanup ran with current rule target reference")
		}
	})

	t.Run("interrupted-cleanup", func(t *testing.T) {
		current, err := f.authStore.GetSSOProviderBinding(f.ctx, f.binding.ID)
		if err != nil {
			t.Fatalf("reload binding before rule removal: %v", err)
		}
		if _, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, current.Revision,
			auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, RoleRules: []authstore.SSORoleRule{}, Enabled: true}); err != nil {
			t.Fatalf("remove rule target: %v", err)
		}
		blocker := &refreshDataRecorder{fail: true}
		svc := f.newOrgService(blocker, nil)
		if err := svc.Delete(f.ctx, f.orgA.ID, f.orgA.Slug); err == nil {
			t.Fatal("interrupted cleanup unexpectedly succeeded")
		}
		if blocker.deleted {
			t.Fatal("blocking recorder reported deletion")
		}
		var markers int
		if err := f.db.Get(&markers, f.db.Rebind(`SELECT COUNT(*) FROM org_deletions WHERE org_id = ?`), f.orgA.ID); err != nil || markers != 1 {
			t.Fatalf("deletion marker after interruption = %d err=%v, want 1", markers, err)
		}
		// The durable marker fences new references and counts orgA as deleting
		// for the last-tenant guard.
		f.adapter.assertion.Subject = "interrupted-new-subject"
		f.adapter.assertion.Email = "interrupted@example.com"
		if _, err := f.signIn("", "interrupted-signin"); err == nil {
			t.Fatal("sign-in succeeded during interrupted deletion")
		}
		if err := f.newOrgService(nil, nil).Delete(f.ctx, f.orgB.ID, f.orgB.Slug); !errors.Is(err, org.ErrCannotDeleteLast) {
			t.Fatalf("delete other tenant while orgA deleting = %v, want ErrCannotDeleteLast", err)
		}
		retryData := &refreshDataRecorder{}
		if err := f.newOrgService(retryData, nil).Delete(f.ctx, f.orgA.ID, f.orgA.Slug); err != nil {
			t.Fatalf("resumed deletion: %v", err)
		}
		if !retryData.deleted {
			t.Fatal("resumed deletion did not run cleanup")
		}
		if _, err := f.orgs.Get(f.ctx, f.orgA.ID); !errors.Is(err, org.ErrOrgNotFound) {
			t.Fatalf("deleted orgA still present: %v", err)
		}
		if markers := f.countRows(`SELECT COUNT(*) FROM org_deletions WHERE org_id = ?`, f.orgA.ID); markers != 0 {
			t.Fatalf("deletion marker remained after retry: %d", markers)
		}
		if _, err := f.orgs.Get(f.ctx, f.orgB.ID); err != nil {
			t.Fatalf("foreign tenant removed: %v", err)
		}
		if got := f.unitRowDigest(f.orgB.ID); got != foreignUnitDigest {
			t.Fatalf("foreign units changed after deletion: %s -> %s", foreignUnitDigest, got)
		}
		if got := f.directRowDigest(); got != foreignDigest {
			t.Fatalf("foreign direct rows changed after deletion: %s -> %s", foreignDigest, got)
		}
	})

	t.Run("last-tenant", func(t *testing.T) {
		data := &refreshDataRecorder{}
		if err := f.newOrgService(data, nil).Delete(f.ctx, f.orgB.ID, f.orgB.Slug); !errors.Is(err, org.ErrCannotDeleteLast) {
			t.Fatalf("last tenant delete = %v, want ErrCannotDeleteLast", err)
		}
		if data.deleted {
			t.Fatal("last-tenant cleanup ran despite refusal")
		}
		if _, err := f.orgs.Get(f.ctx, f.orgB.ID); err != nil {
			t.Fatalf("last surviving tenant removed: %v", err)
		}
	})
}

func (f *refreshFixture) unitRowDigest(orgID string) string {
	f.t.Helper()
	var rows []string
	if err := f.db.SelectContext(f.ctx, &rows, f.db.Rebind(
		`SELECT id || '|' || org_id || '|' || parent_id || '|' || kind || '|' || path FROM org_units WHERE org_id = ? ORDER BY id`), orgID); err != nil {
		f.t.Fatalf("read unit rows for %s: %v", orgID, err)
	}
	return fmt.Sprint(rows)
}
