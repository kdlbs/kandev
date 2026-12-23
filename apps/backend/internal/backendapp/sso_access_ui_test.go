package backendapp

import (
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/orgunit"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

func TestSSOAccessUI(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			t.Run("policy", func(t *testing.T) {
				t.Run("draft-readback", func(t *testing.T) { testAccessPolicyDraftReadback(t, engine) })
				t.Run("authority", func(t *testing.T) { testAccessPolicyAuthority(t, engine) })
				t.Run("targets-and-conflict", func(t *testing.T) { testAccessPolicyTargetsAndConflict(t, engine) })
			})
			t.Run("binding-coverage-05", func(t *testing.T) {
				t.Run("exact-union", testAccessExactUnion)
				t.Run("changed-set", func(t *testing.T) { testAccessChangedSet(t, engine) })
				t.Run("reapproval", func(t *testing.T) { testAccessReapproval(t, engine) })
				t.Run("stale-start", func(t *testing.T) { testAccessStaleStart(t, engine) })
				t.Run("stale-finish", func(t *testing.T) { testAccessStaleFinish(t, engine) })
				t.Run("same-set-policy-edit", func(t *testing.T) { testAccessSameSetEdit(t, engine) })
			})
			t.Run("managed-05", func(t *testing.T) {
				t.Run("independent-sources", func(t *testing.T) { testAccessManagedIndependentSources(t, engine) })
				t.Run("expiry", func(t *testing.T) { testAccessManagedExpiry(t, engine) })
				t.Run("scoped-revoke", func(t *testing.T) { testAccessManagedScopedRevoke(t, engine) })
			})
			t.Run("connection", func(t *testing.T) {
				t.Run("explicit-connect", func(t *testing.T) { testAccessConnectionExplicit(t, engine) })
				t.Run("cancelled-or-obsolete", func(t *testing.T) { testAccessConnectionCancelled(t, engine) })
				t.Run("provider-unavailable", func(t *testing.T) { testAccessConnectionOutage(t, engine) })
			})
		})
	}
}

func newAccessFixture(t *testing.T, engine string, tenancy bool) *refreshFixture {
	t.Helper()
	f := newRefreshFixture(t, engine, tenancy)
	f.createUser("owner", f.orgA.ID, usermodels.RoleAdmin, usermodels.StatusActive)
	f.createWorkspace("ws-shared", "owner", f.orgA.ID, f.shared.ID)
	f.createWorkspace("ws-child", "owner", f.orgA.ID, f.child.ID)
	return f
}

func accessDraftInput(f *refreshFixture, scopeKind, orgID string) auth.SSODraftInput {
	return auth.SSODraftInput{
		PluginID: "plugin-draft", ProviderID: "provider-draft",
		Issuer: "https://idp.example", AuthorizationEndpoint: "https://idp.example/auth",
		CanonicalOrigin: "https://kandev.example", ClientID: "client-draft",
		GroupClaim: "groups", ClientSecretRef: "secret-draft",
		ScopeKind: scopeKind, OrgID: orgID,
		AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{"team"},
		RoleRules: []authstore.SSORoleRule{},
	}
}

func testAccessPolicyDraftReadback(t *testing.T, engine string) {
	f := newAccessFixture(t, engine, false)
	f.exec(`UPDATE auth_sso_mode SET mode = 'legacy' WHERE id = 1`)
	f.auth = f.restartAuthService()
	modeBefore, _ := f.authStore.GetSSOMode(f.ctx)
	beforeSessions := f.countRows(`SELECT COUNT(*) FROM auth_sessions`)
	created, err := f.auth.CreateSSODraft(f.ctx, f.adminIdentity, "adminpass123",
		accessDraftInput(f, "instance", ""))
	if err != nil {
		t.Fatalf("create operator draft: %v", err)
	}
	if created.Enabled || created.Suspended || created.Revision != 1 || created.Status != "draft" ||
		created.CoverageApproved || created.CallbackURL == "" || len(created.RequiredGroups) != 1 {
		t.Fatalf("draft readback = %+v", created)
	}
	saved, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", created.ID, created.Revision,
		auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com", "acme.com"}, AdmissionGroups: []string{"team", "release"}, Enabled: false})
	if err != nil {
		t.Fatalf("save draft policy: %v", err)
	}
	if saved.Enabled || saved.Revision <= created.Revision || saved.CoverageApproved {
		t.Fatalf("saved draft = %+v", saved)
	}
	bindings, err := f.auth.SSOControlBindings(f.ctx, f.adminIdentity)
	if err != nil || len(bindings) != 1 || len(bindings[0].AdmissionGroups) != 2 ||
		len(bindings[0].AdmissionDomains) != 2 || len(bindings[0].RoleRules) != 0 {
		t.Fatalf("draft readback after reload = %+v err=%v", bindings, err)
	}
	modeAfter, _ := f.authStore.GetSSOMode(f.ctx)
	if modeAfter != modeBefore || modeAfter != authstore.SSOModeLegacy {
		t.Fatalf("draft changed SSO mode: before=%s after=%s", modeBefore, modeAfter)
	}
	if afterSessions := f.countRows(`SELECT COUNT(*) FROM auth_sessions`); afterSessions != beforeSessions {
		t.Fatalf("draft changed session rows: before=%d after=%d", beforeSessions, afterSessions)
	}
	if providers := f.auth.SSOProvidersForLogin(f.ctx); len(providers) != 0 {
		t.Fatalf("legacy draft exposed providers: %+v", providers)
	}
	if _, err := f.auth.StartSSOV2(f.ctx, created.ID, "", authn.Identity{}); err == nil {
		t.Fatal("legacy draft allowed v2 sign-in")
	}
	if _, ok, err := f.auth.ResolveSessionToken(f.ctx, f.adminToken, "127.0.0.1"); err != nil || !ok {
		t.Fatalf("draft save disturbed existing session: ok=%v err=%v", ok, err)
	}

	scoped := newAccessFixture(t, engine, true)
	draft, err := scoped.auth.CreateSSODraft(scoped.ctx, scoped.adminIdentity, "adminpass123",
		accessDraftInput(scoped, "organization", scoped.orgA.ID))
	if err != nil {
		t.Fatalf("create organization draft: %v", err)
	}
	rule := authstore.SSORoleRule{ID: "rule-draft-recovery", Group: "team", Role: "collaborator", UnitID: scoped.shared.ID}
	savedDraft, err := scoped.auth.UpdateSSOPolicy(scoped.ctx, scoped.adminIdentity, "adminpass123",
		draft.ID, draft.Revision, auth.SSOPolicyUpdate{
			AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, Enabled: false,
			RoleRules: []authstore.SSORoleRule{rule},
		})
	if err != nil {
		t.Fatalf("save draft unit rule: %v", err)
	}
	if refs := scoped.countRows(`SELECT COUNT(*) FROM sso_unit_rule_targets WHERE binding_id = ?`, draft.ID); refs != 0 {
		t.Fatalf("pending draft registered %d live rule references", refs)
	}
	recovery, err := scoped.auth.CheckSSORecovery(scoped.ctx, scoped.adminIdentity, "adminpass123", draft.ID)
	if err != nil || !recovery.Ready {
		t.Fatalf("disabled draft recovery = %+v err=%v, want ready", recovery, err)
	}
	scoped.liveDigest = "draft-config-completed"
	scoped.liveSlot = "draft-slot-completed"
	coverage := authstore.SSOCoverageSHA256(savedDraft.AdmissionGroups, savedDraft.RoleRules)
	approved, err := scoped.auth.ReapproveSSOBindingConfirmed(scoped.ctx, scoped.adminIdentity, "adminpass123",
		draft.ID, savedDraft.Revision, auth.SSOCoverageConfirmation{CoverageSHA256: coverage, CoverageConfirmed: true})
	if err != nil {
		t.Fatalf("approve draft after adapter settings completion: %v", err)
	}
	approvedStored, err := scoped.authStore.GetSSOProviderBinding(scoped.ctx, draft.ID)
	if err != nil || approved.ConfigSHA256 != scoped.liveDigest || approvedStored.SlotRevision != scoped.liveSlot ||
		approved.Enabled || !approved.CoverageApproved || approved.Status != "inactive" {
		t.Fatalf("approved draft readback = %+v stored=%+v err=%v", approved, approvedStored, err)
	}
}

func testAccessPolicyAuthority(t *testing.T, engine string) {
	for _, tenancy := range []bool{false, true} {
		f := newAccessFixture(t, engine, tenancy)
		scopeKind, orgID := "instance", ""
		if tenancy {
			scopeKind, orgID = "organization", f.orgA.ID
		}
		member := f.createUser("member-policy", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
		f.createLocalIdentity(member, "memberpass123")
		memberToken, memberIdentity, loginErr := f.loginLocalIfValid(member.Email, "memberpass123")
		if loginErr != nil || memberToken == "" {
			t.Fatal("member local login failed")
		}
		_, pat, err := f.auth.MintToken(f.ctx, f.adminIdentity.UserID, "policy-pat", 0)
		if err != nil {
			t.Fatalf("mint PAT: %v", err)
		}
		patIdentity, ok, _ := f.auth.ResolveBearer(f.ctx, pat)
		if !ok {
			t.Fatal("resolve PAT identity")
		}
		for name, candidate := range map[string]authn.Identity{
			"member": memberIdentity, "PAT": patIdentity, "synthetic": {Synthetic: true, UserID: "synthetic"},
		} {
			if _, err := f.auth.SSOControlBindings(f.ctx, candidate); !errors.Is(err, auth.ErrSSODenied) {
				t.Fatalf("%s binding read = %v, want denied", name, err)
			}
			if _, err := f.auth.CreateSSODraft(f.ctx, candidate, "memberpass123",
				accessDraftInput(f, scopeKind, orgID)); !errors.Is(err, auth.ErrSSODenied) {
				t.Fatalf("%s draft create = %v, want denied", name, err)
			}
		}
		if _, err := f.auth.CreateSSODraft(f.ctx, f.adminIdentity, "wrong-password",
			accessDraftInput(f, scopeKind, orgID)); !errors.Is(err, auth.ErrSSODenied) {
			t.Fatalf("draft create with wrong proof = %v, want denied", err)
		}
		created, err := f.auth.CreateSSODraft(f.ctx, f.adminIdentity, "adminpass123",
			accessDraftInput(f, scopeKind, orgID))
		if err != nil {
			t.Fatalf("operator draft create tenancy=%v: %v", tenancy, err)
		}
		if _, err := f.auth.UpdateSSOPolicy(f.ctx, memberIdentity, "memberpass123", created.ID, created.Revision,
			auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{"team"}, Enabled: false}); !errors.Is(err, auth.ErrSSODenied) {
			t.Fatalf("member policy update = %v, want denied", err)
		}
	}
}

func testAccessPolicyTargetsAndConflict(t *testing.T, engine string) {
	f := newAccessFixture(t, engine, true)
	created, err := f.auth.CreateSSODraft(f.ctx, f.adminIdentity, "adminpass123",
		accessDraftInput(f, "organization", f.orgA.ID))
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	// Invalid roles, root/personal targets and group-only admin overlap are refused.
	invalidPolicies := []auth.SSOPolicyUpdate{
		{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{},
			RoleRules: []authstore.SSORoleRule{{ID: "bad-role", Group: "team", Role: "owner", UnitID: f.shared.ID}}},
		{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{},
			RoleRules: []authstore.SSORoleRule{{ID: "root-target", Group: "team", Role: "viewer", UnitID: f.root.ID}}},
		{AdmissionDomains: []string{}, AdmissionGroups: []string{"platform-admin"},
			RoleRules: []authstore.SSORoleRule{{Group: "platform-admin", Role: "admin"}}},
	}
	for index, update := range invalidPolicies {
		update.Enabled = false
		if _, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", created.ID, created.Revision, update); !errors.Is(err, auth.ErrSSOPolicyInvalid) {
			t.Fatalf("invalid policy %d = %v, want ErrSSOPolicyInvalid", index, err)
		}
	}
	valid, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", created.ID, created.Revision,
		auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, Enabled: false,
			RoleRules: []authstore.SSORoleRule{{ID: "rule-team", Group: "team", Role: "collaborator", UnitID: f.shared.ID}}})
	if err != nil {
		t.Fatalf("save valid policy: %v", err)
	}
	if refs := f.countRows(`SELECT COUNT(*) FROM sso_unit_rule_targets WHERE binding_id = ?`, created.ID); refs != 0 {
		t.Fatalf("pending draft registered %d deletion references", refs)
	}
	if _, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", created.ID, created.Revision,
		auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, Enabled: false,
			RoleRules: []authstore.SSORoleRule{{ID: "rule-team", Group: "team", Role: "collaborator", UnitID: f.child.ID}}}); !errors.Is(err, auth.ErrSSOControlConflict) {
		t.Fatalf("stale policy save = %v, want conflict", err)
	}
	stored, err := f.authStore.GetSSOProviderBinding(f.ctx, created.ID)
	if err != nil || stored.Revision != valid.Revision {
		t.Fatalf("denied stale save changed revision: %+v err=%v", stored, err)
	}
	if _, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", created.ID, valid.Revision,
		auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, Enabled: false,
			RoleRules: []authstore.SSORoleRule{{ID: "rule-personal", Group: "team", Role: "viewer", UnitID: f.personalUnit(t).ID}}}); !errors.Is(err, auth.ErrSSOPolicyInvalid) {
		t.Fatalf("personal target policy = %v, want ErrSSOPolicyInvalid", err)
	}
	// A committed deletion intent blocks policy saves and approvals.
	if _, err := f.db.ExecContext(f.ctx, f.db.Rebind(`INSERT INTO org_deletions
		(org_id, started_at, updated_at) VALUES (?, ?, ?)`),
		f.orgA.ID, f.now, f.now); err != nil {
		t.Fatalf("seed deletion intent: %v", err)
	}
	if _, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", created.ID, valid.Revision,
		auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, Enabled: false,
			RoleRules: []authstore.SSORoleRule{{ID: "rule-team", Group: "team", Role: "collaborator", UnitID: f.child.ID}}}); !errors.Is(err, auth.ErrSSODenied) {
		t.Fatalf("policy save during deletion = %v, want denied", err)
	}
}

func (f *refreshFixture) personalUnit(t *testing.T) *orgunit.Unit {
	t.Helper()
	return f.createUnit(f.orgA.ID, f.root.ID, orgunit.KindPersonal, "owner", "Personal")
}

func testAccessExactUnion(t *testing.T) {
	rules := []authstore.SSORoleRule{
		{ID: "r1", Group: "team", Role: "viewer"},
		{ID: "r2", Group: "platform-admin", Role: "admin"},
		{ID: "r3", Group: "team", Role: "maintainer"},
	}
	g1 := authstore.SSOCoverageSHA256([]string{"team", "platform-admin"}, rules)
	g2 := authstore.SSOCoverageSHA256([]string{"platform-admin"}, []authstore.SSORoleRule{
		{ID: "r2", Group: "platform-admin", Role: "admin"},
		{ID: "r1", Group: "team", Role: "viewer"},
		{ID: "r3", Group: "team", Role: "maintainer"},
	})
	if g1 != g2 {
		t.Fatal("duplicate or reordered rules changed exact union digest")
	}
	if got := authstore.SSORequiredGroups([]string{"team", "team"}, rules); len(got) != 2 ||
		got[0] != "platform-admin" || got[1] != "team" {
		t.Fatalf("required groups = %v", got)
	}
	if authstore.SSOCoverageSHA256(nil, nil) == "" {
		t.Fatal("empty explicit union digest missing")
	}
	emptyExact := authstore.SSOCoverageSHA256([]string{}, []authstore.SSORoleRule{})
	if emptyExact != authstore.SSOCoverageSHA256(nil, nil) ||
		emptyExact == authstore.SSOCoverageSHA256([]string{"Team"}, nil) {
		t.Fatal("exact byte distinctions were folded")
	}
	if authstore.SSOCoverageMatchesJSON(`["team"]`, `[{"group":"team","role":"viewer"}]`, "") {
		t.Fatal("empty stored coverage approved a group set")
	}
}

func seedCoverageFixture(t *testing.T, engine string) (*refreshFixture, authstore.SSORoleRule) {
	t.Helper()
	f := newAccessFixture(t, engine, true)
	rule := authstore.SSORoleRule{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.shared.ID}
	f.seedBinding([]authstore.SSORoleRule{rule, {Group: "platform-admin", Role: "admin"}})
	f.adapter.assertion = auth.SSOV2Assertion{
		Issuer: "https://idp.example", Subject: "coverage-subject", Email: "coverage@example.com",
		EmailVerified: true, DisplayName: "Coverage", Groups: []string{"team", "platform-admin"},
	}
	return f, rule
}

func testAccessChangedSet(t *testing.T, engine string) {
	f, rule := seedCoverageFixture(t, engine)
	first := f.mustSignIn("", "coverage-first")
	identity, ok, err := f.auth.ResolveSessionToken(f.ctx, first.SessionToken, "127.0.0.1")
	if err != nil || !ok || !identity.MappedOrgAdmin || !f.workspaceReadable(identity, "ws-shared") {
		t.Fatalf("baseline managed access = %+v %v %v", identity, ok, err)
	}
	if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
		UnitID: f.shared.ID, UserID: first.User.ID, Role: "viewer", AddedBy: "manual",
	}); err != nil {
		t.Fatalf("seed manual viewer: %v", err)
	}
	_, pat, err := f.auth.MintToken(f.ctx, first.User.ID, "coverage-pat", 0)
	if err != nil {
		t.Fatalf("mint PAT: %v", err)
	}
	updated, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, f.binding.Revision,
		auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, Enabled: true,
			RoleRules: []authstore.SSORoleRule{rule, {Group: "release-admin", Role: "admin"}}})
	if err != nil {
		t.Fatalf("changed set save: %v", err)
	}
	if !updated.Suspended || updated.CoverageApproved || updated.CoverageSHA256 != "" || updated.Status != "suspended" {
		t.Fatalf("changed set readback = %+v", updated)
	}
	if providers := f.auth.SSOProvidersForLogin(f.ctx); len(providers) != 0 {
		t.Fatalf("suspended binding exposed discovery: %+v", providers)
	}
	if _, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
		t.Fatal("suspended binding allowed start")
	}
	after, ok, err := f.auth.ResolveSessionToken(f.ctx, first.SessionToken, "127.0.0.1")
	if err != nil || !ok || after.MappedOrgAdmin || !after.ManagedUntil.IsZero() {
		t.Fatalf("old session retained managed authority after changed set: %+v ok=%v err=%v", after, ok, err)
	}
	if role := f.workspaceRole(after, "ws-shared"); role != "viewer" {
		t.Fatalf("manual access after suspension = %q, want viewer", role)
	}
	if patIdentity, ok, _ := f.auth.ResolveBearer(f.ctx, pat); ok && (patIdentity.MappedOrgAdmin || !patIdentity.ManagedUntil.IsZero()) {
		t.Fatalf("PAT retained managed authority after suspension: %+v", patIdentity)
	}
	restarted := f.restartAuthService()
	if _, err := restarted.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
		t.Fatal("suspension did not survive restart")
	}
	var coverage string
	if err := f.db.GetContext(f.ctx, &coverage, f.db.Rebind(`SELECT coverage_sha256 FROM auth_sso_binding_revisions
		WHERE binding_id = ? AND revision = ?`), f.binding.ID, updated.Revision); err != nil || coverage != "" {
		t.Fatalf("suspended revision coverage = %q err=%v, want empty", coverage, err)
	}
}

func testAccessReapproval(t *testing.T, engine string) {
	f, rule := seedCoverageFixture(t, engine)
	first := f.mustSignIn("", "reapprove-first")
	updated, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, f.binding.Revision,
		auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, Enabled: true,
			RoleRules: []authstore.SSORoleRule{rule, {Group: "release-admin", Role: "admin"}}})
	if err != nil {
		t.Fatalf("changed set save: %v", err)
	}
	current, _ := f.authStore.GetSSOProviderBinding(f.ctx, f.binding.ID)
	coverage := authstore.SSOCoverageSHA256(current.AdmissionGroups, current.RoleRules)
	if _, err := f.auth.ReapproveSSOBindingConfirmed(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, updated.Revision,
		auth.SSOCoverageConfirmation{}); !errors.Is(err, auth.ErrSSODenied) {
		t.Fatalf("missing coverage confirmation = %v, want denied", err)
	}
	if _, err := f.auth.ReapproveSSOBindingConfirmed(f.ctx, f.adminIdentity, "wrong", f.binding.ID, updated.Revision,
		auth.SSOCoverageConfirmation{CoverageSHA256: coverage, CoverageConfirmed: true}); !errors.Is(err, auth.ErrSSODenied) {
		t.Fatalf("wrong password reapproval = %v, want denied", err)
	}
	if _, err := f.auth.ReapproveSSOBindingConfirmed(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, updated.Revision,
		auth.SSOCoverageConfirmation{CoverageSHA256: "wrong", CoverageConfirmed: true}); !errors.Is(err, auth.ErrSSOControlConflict) {
		t.Fatalf("mismatched coverage digest = %v, want conflict", err)
	}
	if _, err := f.auth.ReapproveSSOBindingConfirmed(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, updated.Revision-1,
		auth.SSOCoverageConfirmation{CoverageSHA256: coverage, CoverageConfirmed: true}); !errors.Is(err, auth.ErrSSOControlConflict) {
		t.Fatalf("stale revision reapproval = %v, want conflict", err)
	}
	f.liveDigest = "drifted-config"
	if _, err := f.auth.ReapproveSSOBindingConfirmed(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, updated.Revision,
		auth.SSOCoverageConfirmation{CoverageSHA256: coverage, CoverageConfirmed: true}); !errors.Is(err, auth.ErrSSODenied) {
		t.Fatalf("drifted config reapproval = %v, want denied", err)
	}
	f.liveDigest = "config-digest"
	f.exec(`UPDATE auth_sso_bindings SET pending_write_id = 'pending-1', pending_write_revision = ? WHERE id = ?`,
		updated.Revision, f.binding.ID)
	if _, err := f.auth.ReapproveSSOBindingConfirmed(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID,
		updated.Revision, auth.SSOCoverageConfirmation{CoverageSHA256: coverage, CoverageConfirmed: true}); !errors.Is(err, auth.ErrSSOControlConflict) {
		t.Fatalf("reapproval with pending write = %v, want conflict", err)
	}
	f.exec(`UPDATE auth_sso_bindings SET pending_write_id = '', pending_write_revision = 0 WHERE id = ?`, f.binding.ID)
	if _, err := f.auth.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, updated.Revision); err != nil {
		t.Fatalf("reapprove coverage: %v", err)
	}
	if providers := f.auth.SSOProvidersForLogin(f.ctx); len(providers) != 1 {
		t.Fatalf("reapproved discovery = %+v, want one provider", providers)
	}
	old, ok, err := f.auth.ResolveSessionToken(f.ctx, first.SessionToken, "127.0.0.1")
	if err != nil || !ok || old.MappedOrgAdmin || f.workspaceReadable(old, "ws-shared") {
		t.Fatalf("old session regained managed access after approval: %+v ok=%v err=%v", old, ok, err)
	}
	f.adapter.assertion.Groups = []string{"team", "release-admin"}
	fresh := f.mustSignIn("", "reapprove-fresh")
	freshIdentity, ok, err := f.auth.ResolveSessionToken(f.ctx, fresh.SessionToken, "127.0.0.1")
	if err != nil || !ok || !freshIdentity.MappedOrgAdmin || !f.workspaceReadable(freshIdentity, "ws-shared") {
		t.Fatalf("fresh sign-in after approval = %+v ok=%v err=%v", freshIdentity, ok, err)
	}

	fenced, fencedRule := seedCoverageFixture(t, engine)
	fencedFences, err := fenced.auth.SuspendSSOBindingsForPluginWrite(
		authn.WithIdentity(fenced.ctx, fenced.adminIdentity), "plugin-refresh", "write-config-05")
	if err != nil || len(fencedFences) != 1 {
		t.Fatalf("suspend before config change = %+v err=%v", fencedFences, err)
	}
	fenced.liveDigest = "config-after-write"
	if err := fenced.auth.CompleteSSOBindingPluginWrite(fenced.ctx, fencedFences); err != nil {
		t.Fatalf("complete fenced config change: %v", err)
	}
	fencedCurrent, err := fenced.authStore.GetSSOProviderBinding(fenced.ctx, fenced.binding.ID)
	if err != nil || !fencedCurrent.Suspended || fencedCurrent.ConfigSHA256 != "config-after-write" {
		t.Fatalf("post-write suspension readback = %+v err=%v", fencedCurrent, err)
	}
	fencedCoverage := authstore.SSOCoverageSHA256(fencedCurrent.AdmissionGroups, fencedCurrent.RoleRules)
	fenced.liveDigest = "unexpected-drift"
	if _, err := fenced.auth.ReapproveSSOBindingConfirmed(fenced.ctx, fenced.adminIdentity, "adminpass123",
		fenced.binding.ID, fencedCurrent.Revision,
		auth.SSOCoverageConfirmation{CoverageSHA256: fencedCoverage, CoverageConfirmed: true}); !errors.Is(err, auth.ErrSSODenied) {
		t.Fatalf("post-completion drift reapproval = %v, want denial", err)
	}
	fenced.liveDigest = "config-after-write"
	reapproved, err := fenced.auth.ReapproveSSOBindingConfirmed(fenced.ctx, fenced.adminIdentity, "adminpass123",
		fenced.binding.ID, fencedCurrent.Revision,
		auth.SSOCoverageConfirmation{CoverageSHA256: fencedCoverage, CoverageConfirmed: true})
	if err != nil || reapproved.Suspended || reapproved.ConfigSHA256 != "config-after-write" ||
		!reapproved.CoverageApproved || reapproved.Enabled != true || len(fencedRule.ID) == 0 {
		t.Fatalf("reapproval after fenced config change = %+v err=%v", reapproved, err)
	}

	recovered, _ := seedCoverageFixture(t, engine)
	recoveredFences, err := recovered.auth.SuspendSSOBindingsForPluginWrite(
		authn.WithIdentity(recovered.ctx, recovered.adminIdentity), "plugin-refresh", "write-config-recover-05")
	if err != nil || len(recoveredFences) != 1 {
		t.Fatalf("suspend before recovered config change = %+v err=%v", recoveredFences, err)
	}
	recovered.liveDigest = "config-after-recovery"
	recoveredBinding, err := recovered.authStore.GetSSOProviderBinding(recovered.ctx, recovered.binding.ID)
	if err != nil {
		t.Fatalf("reload suspended binding: %v", err)
	}
	if _, err := recovered.auth.RecoverSSOBindingWrite(recovered.ctx, recovered.adminIdentity, "adminpass123",
		recovered.binding.ID, recoveredBinding.Revision); err != nil {
		t.Fatalf("recover fenced config change: %v", err)
	}
	recoveredCurrent, err := recovered.authStore.GetSSOProviderBinding(recovered.ctx, recovered.binding.ID)
	if err != nil || recoveredCurrent.PendingWriteID != "" || recoveredCurrent.ConfigSHA256 != "config-after-recovery" {
		t.Fatalf("recovered binding readback = %+v err=%v", recoveredCurrent, err)
	}
	recoveredCoverage := authstore.SSOCoverageSHA256(recoveredCurrent.AdmissionGroups, recoveredCurrent.RoleRules)
	recoveredApproved, err := recovered.auth.ReapproveSSOBindingConfirmed(recovered.ctx, recovered.adminIdentity,
		"adminpass123", recovered.binding.ID, recoveredCurrent.Revision,
		auth.SSOCoverageConfirmation{CoverageSHA256: recoveredCoverage, CoverageConfirmed: true})
	if err != nil || recoveredApproved.Suspended || recoveredApproved.ConfigSHA256 != "config-after-recovery" {
		t.Fatalf("reapproval after recovered config change = %+v err=%v", recoveredApproved, err)
	}
}

func testAccessStaleStart(t *testing.T, engine string) {
	f, rule := seedCoverageFixture(t, engine)
	before := f.mustSignIn("", "stale-start-baseline")
	started, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
	if err != nil {
		t.Fatalf("start before suspension: %v", err)
	}
	staleState := f.adapter.state
	updated, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, f.binding.Revision,
		auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, Enabled: true,
			RoleRules: []authstore.SSORoleRule{rule, {Group: "release-admin", Role: "admin"}}})
	if err != nil {
		t.Fatalf("changed set save: %v", err)
	}
	if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, staleState, "stale-code", started.BrowserSecret,
		"test", "127.0.0.1", authn.Identity{}); err == nil {
		t.Fatal("stale started attempt committed after suspension")
	}
	current, _ := f.authStore.GetSSOProviderBinding(f.ctx, f.binding.ID)
	coverage := authstore.SSOCoverageSHA256(current.AdmissionGroups, current.RoleRules)
	if _, err := f.auth.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, updated.Revision); err != nil {
		_ = coverage
		t.Fatalf("reapprove: %v", err)
	}
	if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, staleState, "stale-code-2", started.BrowserSecret,
		"test", "127.0.0.1", authn.Identity{}); err == nil {
		t.Fatal("stale attempt regained authority after reapproval")
	}
	if links := f.countRows(`SELECT COUNT(*) FROM auth_sso_links WHERE binding_id = ?`, f.binding.ID); links != 1 {
		t.Fatalf("stale attempt wrote links: %d, want 1 baseline link", links)
	}
	if baseline, ok, err := f.auth.ResolveSessionToken(f.ctx, before.SessionToken, "127.0.0.1"); err != nil || !ok ||
		baseline.MappedOrgAdmin || f.workspaceReadable(baseline, "ws-shared") {
		t.Fatalf("stale-start changed preexisting access: %+v ok=%v err=%v", baseline, ok, err)
	}
}

func testAccessStaleFinish(t *testing.T, engine string) {
	f, rule := seedCoverageFixture(t, engine)
	started, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
	if err != nil {
		t.Fatalf("start attempt: %v", err)
	}
	state := f.adapter.state
	f.adapter.finishEntered = make(chan struct{}, 1)
	f.adapter.finishRelease = make(chan struct{})
	type finishOutcome struct {
		result auth.SSOV2FinishResult
		err    error
	}
	finished := make(chan finishOutcome, 1)
	go func() {
		result, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, state, "held-code", started.BrowserSecret,
			"test", "127.0.0.1", authn.Identity{})
		finished <- finishOutcome{result: result, err: err}
	}()
	select {
	case <-f.adapter.finishEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("finish did not reach provider RPC")
	}
	updated, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, f.binding.Revision,
		auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, Enabled: true,
			RoleRules: []authstore.SSORoleRule{rule, {Group: "release-admin", Role: "admin"}}})
	if err != nil {
		t.Fatalf("changed set save while finish held: %v", err)
	}
	close(f.adapter.finishRelease)
	outcome := <-finished
	if outcome.err == nil || outcome.result.SessionToken != "" || outcome.result.User != nil {
		t.Fatalf("held finish committed across suspension: %+v err=%v", outcome.result, outcome.err)
	}
	current, _ := f.authStore.GetSSOProviderBinding(f.ctx, f.binding.ID)
	coverage := authstore.SSOCoverageSHA256(current.AdmissionGroups, current.RoleRules)
	if _, err := f.auth.ReapproveSSOBindingConfirmed(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID,
		updated.Revision, auth.SSOCoverageConfirmation{CoverageSHA256: coverage, CoverageConfirmed: true}); err != nil {
		t.Fatalf("reapprove after held finish: %v", err)
	}
	if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, state, "held-code", started.BrowserSecret,
		"test", "127.0.0.1", authn.Identity{}); err == nil {
		t.Fatal("old held finish replayed after reapproval")
	}
	if links := f.countRows(`SELECT COUNT(*) FROM auth_sso_links WHERE binding_id = ?`, f.binding.ID); links != 0 {
		t.Fatalf("stale finish wrote links: %d", links)
	}
	if audits := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE binding_id = ? AND kind = 'signin' AND outcome = 'success'`, f.binding.ID); audits != 0 {
		t.Fatalf("stale finish wrote signin success audit: %d", audits)
	}
}

func testAccessSameSetEdit(t *testing.T, engine string) {
	f, rule := seedCoverageFixture(t, engine)
	first := f.mustSignIn("", "same-set-first")
	updated, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, f.binding.Revision,
		auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, Enabled: true,
			RoleRules: []authstore.SSORoleRule{{ID: rule.ID, Group: "team", Role: "viewer", UnitID: f.shared.ID},
				{Group: "platform-admin", Role: "admin"}}})
	if err != nil {
		t.Fatalf("same-set policy edit: %v", err)
	}
	if updated.Suspended || !updated.CoverageApproved || updated.Revision <= f.binding.Revision {
		t.Fatalf("same-set edit readback = %+v", updated)
	}
	old, ok, err := f.auth.ResolveSessionToken(f.ctx, first.SessionToken, "127.0.0.1")
	if err != nil || !ok || old.MappedOrgAdmin || f.workspaceReadable(old, "ws-shared") {
		t.Fatalf("same-set edit retained managed authority: %+v ok=%v err=%v", old, ok, err)
	}
	if providers := f.auth.SSOProvidersForLogin(f.ctx); len(providers) != 1 {
		t.Fatalf("same-set edit removed discovery: %+v", providers)
	}
	f.adapter.assertion.Groups = []string{"team", "platform-admin"}
	fresh := f.mustSignIn("", "same-set-fresh")
	freshIdentity, ok, err := f.auth.ResolveSessionToken(f.ctx, fresh.SessionToken, "127.0.0.1")
	if err != nil || !ok || f.workspaceRole(freshIdentity, "ws-shared") != "viewer" {
		t.Fatalf("fresh sign-in after same-set edit = %+v ok=%v err=%v", freshIdentity, ok, err)
	}
	beforeAudit := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE binding_id = ? AND kind = 'policy_update'`, f.binding.ID)
	noop, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, updated.Revision,
		auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{}, Enabled: true,
			RoleRules: []authstore.SSORoleRule{{ID: rule.ID, Group: "team", Role: "viewer", UnitID: f.shared.ID},
				{Group: "platform-admin", Role: "admin"}}})
	if err != nil || noop.Revision != updated.Revision {
		t.Fatalf("no-op policy save = %+v err=%v, want unchanged revision", noop, err)
	}
	if afterAudit := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE binding_id = ? AND kind = 'policy_update'`, f.binding.ID); afterAudit != beforeAudit {
		t.Fatalf("no-op policy save wrote audit: %d -> %d", beforeAudit, afterAudit)
	}
}

func findAccessRow(t *testing.T, f *refreshFixture, unitID, userID string) orgunit.UnitMemberAccess {
	t.Helper()
	rows, err := f.units.Store().ListUnitMemberAccess(f.ctx, unitID)
	if err != nil {
		t.Fatalf("list unit member access: %v", err)
	}
	for _, row := range rows {
		if row.UserID == userID {
			return row
		}
	}
	t.Fatalf("no access row for %s in %s: %+v", userID, unitID, rows)
	return orgunit.UnitMemberAccess{}
}

func testAccessManagedIndependentSources(t *testing.T, engine string) {
	f, rule := seedCoverageFixture(t, engine)
	f.adapter.assertion = auth.SSOV2Assertion{
		Issuer: "https://idp.example", Subject: "access-subject", Email: "access-sso@example.com",
		EmailVerified: true, DisplayName: "Access", Groups: []string{"team"},
	}
	user := f.mustSignIn("", "access-independent").User
	if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
		UnitID: f.shared.ID, UserID: user.ID, Role: "viewer", AddedBy: "manual",
	}); err != nil {
		t.Fatalf("seed manual membership: %v", err)
	}
	row := findAccessRow(t, f, f.shared.ID, user.ID)
	if row.Manual == nil || row.Manual.Role != "viewer" || row.EffectiveRole != "maintainer" ||
		row.EffectiveSource != "managed" || len(row.Managed) != 1 || row.Managed[0].Status != "active" ||
		row.Managed[0].ProviderID != "provider-refresh" || row.Managed[0].Role != rule.Role {
		t.Fatalf("independent source projection = %+v", row)
	}
	members, err := f.units.Store().ListMembers(f.ctx, f.shared.ID)
	if err != nil || len(members) != 1 || members[0].Role != "maintainer" {
		t.Fatalf("existing effective members projection changed = %+v err=%v", members, err)
	}
	var manualRole string
	if err := f.db.GetContext(f.ctx, &manualRole, f.db.Rebind(`SELECT role FROM unit_members
		WHERE unit_id = ? AND user_id = ?`), f.shared.ID, user.ID); err != nil || manualRole != "viewer" {
		t.Fatalf("manual row changed: role=%q err=%v", manualRole, err)
	}
}

func testAccessManagedExpiry(t *testing.T, engine string) {
	f, _ := seedCoverageFixture(t, engine)
	f.adapter.assertion = auth.SSOV2Assertion{
		Issuer: "https://idp.example", Subject: "expiry-subject", Email: "expiry-sso@example.com",
		EmailVerified: true, DisplayName: "Expiry", Groups: []string{"team"},
	}
	user := f.mustSignIn("", "access-expiry").User
	if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
		UnitID: f.shared.ID, UserID: user.ID, Role: "viewer", AddedBy: "manual",
	}); err != nil {
		t.Fatalf("seed manual membership: %v", err)
	}
	deadline := f.now.Add(8 * time.Hour)
	f.now = deadline.Add(-time.Second)
	before := findAccessRow(t, f, f.shared.ID, user.ID)
	if before.EffectiveRole != "maintainer" || len(before.Managed) != 1 || before.Managed[0].Status != "active" {
		t.Fatalf("just before deadline = %+v", before)
	}
	f.now = deadline
	at := findAccessRow(t, f, f.shared.ID, user.ID)
	if at.EffectiveRole != "viewer" || at.EffectiveSource != "manual" ||
		len(at.Managed) != 1 || at.Managed[0].Status != "expired" {
		t.Fatalf("exactly at deadline = %+v", at)
	}
}

func testAccessManagedScopedRevoke(t *testing.T, engine string) {
	f, _ := seedCoverageFixture(t, engine)
	var first, second *usermodels.User
	for index := range 2 {
		label := "revoke-first"
		if index == 1 {
			label = "revoke-second"
		}
		f.adapter.assertion = auth.SSOV2Assertion{
			Issuer: "https://idp.example", Subject: "subject-" + label,
			Email: label + "@example.com", EmailVerified: true, DisplayName: label, Groups: []string{"team"},
		}
		user := f.mustSignIn("", "signin-"+label).User
		if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
			UnitID: f.shared.ID, UserID: user.ID, Role: "viewer", AddedBy: "manual",
		}); err != nil {
			t.Fatalf("seed manual membership: %v", err)
		}
		if index == 0 {
			first = user
		} else {
			second = user
		}
	}
	firstLink, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, first.ID)
	if err != nil {
		t.Fatalf("lookup first link: %v", err)
	}
	secondLink, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, second.ID)
	if err != nil {
		t.Fatalf("lookup second link: %v", err)
	}
	if err := f.auth.RevokeSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, firstLink.ID); err != nil {
		t.Fatalf("revoke first link: %v", err)
	}
	f.auth = f.restartAuthService()
	revoked := findAccessRow(t, f, f.shared.ID, first.ID)
	if revoked.EffectiveRole != "viewer" || revoked.Manual == nil || revoked.Manual.Role != "viewer" ||
		len(revoked.Managed) != 1 || revoked.Managed[0].Status != "revoked" {
		t.Fatalf("revoked account projection = %+v", revoked)
	}
	untouched := findAccessRow(t, f, f.shared.ID, second.ID)
	if untouched.EffectiveRole != "maintainer" || len(untouched.Managed) != 1 ||
		untouched.Managed[0].Status != "active" || untouched.Managed[0].LinkID != secondLink.ID {
		t.Fatalf("unrelated account projection = %+v", untouched)
	}
	if role := f.workspaceRoleForUser(t, first.ID, "ws-shared"); role != "viewer" {
		t.Fatalf("revoked account effective workspace role = %q, want viewer", role)
	}
}

func (f *refreshFixture) workspaceRoleForUser(t *testing.T, userID, workspaceID string) string {
	t.Helper()
	identity, ok := f.auth.IdentityForUser(f.ctx, userID)
	if !ok {
		t.Fatalf("identity for %s unavailable", userID)
	}
	return f.workspaceRole(identity, workspaceID)
}

func testAccessConnectionExplicit(t *testing.T, engine string) {
	f, _ := seedCoverageFixture(t, engine)
	user := f.createUser("connect-member", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
	f.createLocalIdentity(user, "connectpass123")
	token, browser, identity := f.loginLocal(user.Email, "connectpass123")
	status, err := f.auth.SSOAccountStatusFor(f.ctx, identity, browser)
	if err != nil || !status.Eligible || status.Connected || status.ProviderID != "provider-refresh" {
		t.Fatalf("eligible account status = %+v err=%v", status, err)
	}
	f.adapter.assertion = auth.SSOV2Assertion{
		Issuer: "https://idp.example", Subject: "connect-subject", Email: user.Email,
		EmailVerified: true, DisplayName: "Connect", Groups: []string{"team"},
	}
	if _, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, browser, "wrong", identity); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("connect with wrong password = %v, want invalid credentials", err)
	}
	started, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, browser, "connectpass123", identity)
	if err != nil {
		t.Fatalf("start connect: %v", err)
	}
	connectState := f.adapter.state
	finished, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, connectState, "connect-code", started.BrowserSecret,
		"test", "127.0.0.1", identity)
	if err != nil || !finished.Connected || finished.SessionToken != "" || finished.User == nil || finished.User.ID != user.ID {
		t.Fatalf("connect finish = %+v err=%v", finished, err)
	}
	if role := f.workspaceRole(identity, "ws-shared"); role != "" {
		t.Fatalf("connect granted managed access before fresh login: %q", role)
	}
	if still, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1"); err != nil || !ok || still.UserID != user.ID {
		t.Fatalf("connect changed existing session: %+v ok=%v err=%v", still, ok, err)
	}
	status, _ = f.auth.SSOAccountStatusFor(f.ctx, identity, browser)
	if !status.Connected || status.Eligible {
		t.Fatalf("connected account status = %+v", status)
	}
	f.mustSignIn("", "connect-sso-login")
	identity, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1")
	if err != nil || !ok || f.workspaceRole(identity, "ws-shared") != "maintainer" {
		t.Fatalf("fresh SSO sign-in did not grant eligible access: %+v ok=%v err=%v", identity, ok, err)
	}
}

func testAccessConnectionCancelled(t *testing.T, engine string) {
	f, _ := seedCoverageFixture(t, engine)
	user := f.createUser("cancel-member", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
	f.createLocalIdentity(user, "cancelpass123")
	_, browser, identity := f.loginLocal(user.Email, "cancelpass123")
	f.adapter.assertion = auth.SSOV2Assertion{
		Issuer: "https://idp.example", Subject: "cancel-subject", Email: user.Email, EmailVerified: true,
	}
	started, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, browser, "cancelpass123", identity)
	if err != nil {
		t.Fatalf("start cancel connect: %v", err)
	}
	state := f.adapter.state
	pending, err := f.auth.SSOAccountStatusFor(f.ctx, identity, started.BrowserSecret)
	if err != nil || !pending.Cancellable || pending.CancelAttemptID == "" {
		t.Fatalf("connection status did not identify the pending attempt: %+v err=%v", pending, err)
	}
	foreign := identity
	foreign.UserID = "someone-else"
	if _, canceled, err := f.auth.CancelSSOV2(f.ctx, f.binding.ID, started.BrowserSecret, pending.CancelAttemptID, foreign); err != nil || canceled {
		t.Fatalf("foreign cancel = canceled=%v err=%v, want no-op", canceled, err)
	}
	if _, canceled, err := f.auth.CancelSSOV2(f.ctx, f.binding.ID, started.BrowserSecret, pending.CancelAttemptID, identity); err != nil || !canceled {
		t.Fatalf("owned cancel = canceled=%v err=%v, want true", canceled, err)
	}
	if _, canceled, err := f.auth.CancelSSOV2(f.ctx, f.binding.ID, started.BrowserSecret, pending.CancelAttemptID, identity); err != nil || canceled {
		t.Fatalf("second cancel = canceled=%v err=%v, want false", canceled, err)
	}
	if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, state, "cancel-code", started.BrowserSecret,
		"test", "127.0.0.1", identity); err == nil {
		t.Fatal("cancelled attempt committed")
	}
	// Provider denial consumes the owned attempt once and leaves local access intact.
	second, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, browser, "cancelpass123", identity)
	if err != nil {
		t.Fatalf("start denial connect: %v", err)
	}
	deniedState := f.adapter.state
	if _, canceled, err := f.auth.CancelSSOV2(f.ctx, f.binding.ID, second.BrowserSecret, pending.CancelAttemptID, identity); err != nil || canceled {
		t.Fatalf("cancel of superseded attempt = canceled=%v err=%v, want no-op", canceled, err)
	}
	intent, canceled, err := f.auth.CancelSSOV2ByProviderDenial(f.ctx, f.binding.ID, deniedState,
		second.BrowserSecret, identity)
	if err != nil || !canceled || intent != authstore.SSOAttemptConnect {
		t.Fatalf("provider denial = intent=%s canceled=%v err=%v", intent, canceled, err)
	}
	if _, canceled, err := f.auth.CancelSSOV2ByProviderDenial(f.ctx, f.binding.ID, deniedState,
		second.BrowserSecret, identity); err != nil || canceled {
		t.Fatalf("replayed provider denial = canceled=%v err=%v, want false", canceled, err)
	}
	if links := f.countRows(`SELECT COUNT(*) FROM auth_sso_links WHERE binding_id = ? AND user_id = ?`, f.binding.ID, user.ID); links != 0 {
		t.Fatalf("cancelled connection wrote %d links", links)
	}
	if _, ok, err := f.auth.ResolveSessionToken(f.ctx, f.adminToken, "127.0.0.1"); err != nil || !ok {
		t.Fatalf("cancellation disturbed local session: ok=%v err=%v", ok, err)
	}
}

func testAccessConnectionOutage(t *testing.T, engine string) {
	f, _ := seedCoverageFixture(t, engine)
	user := f.createUser("outage-member", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
	f.createLocalIdentity(user, "outagepass123")
	token, browser, identity := f.loginLocal(user.Email, "outagepass123")
	f.adapter.assertion = auth.SSOV2Assertion{
		Issuer: "https://idp.example", Subject: "outage-subject", Email: user.Email, EmailVerified: true,
	}
	f.adapter.finishErr = auth.ErrSSOAdapterBusy
	started, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, browser, "outagepass123", identity)
	if err != nil {
		t.Fatalf("start outage connect: %v", err)
	}
	if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "outage-code",
		started.BrowserSecret, "test", "127.0.0.1", identity); err == nil {
		t.Fatal("provider outage committed connect")
	}
	if links := f.countRows(`SELECT COUNT(*) FROM auth_sso_links WHERE binding_id = ? AND user_id = ?`, f.binding.ID, user.ID); links != 0 {
		t.Fatalf("outage wrote %d links", links)
	}
	if _, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1"); err != nil || !ok {
		t.Fatalf("outage changed existing local session: ok=%v err=%v", ok, err)
	}
	if status, err := f.auth.SSOAccountStatusFor(f.ctx, identity, browser); err != nil || !status.Eligible {
		t.Fatalf("outage changed connection eligibility: %+v err=%v", status, err)
	}
	if _, _, _, _, err := f.auth.LoginWithBrowser(f.ctx, user.Email, "outagepass123", "test", "127.0.0.1", ""); err != nil {
		t.Fatalf("local password path failed during outage: %v", err)
	}
	// A mismatched verified identity gets the same generic denial and writes nothing.
	f.adapter.finishErr = nil
	second, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, browser, "outagepass123", identity)
	if err != nil {
		t.Fatalf("start collision connect: %v", err)
	}
	f.adapter.assertion.Email = "someone-else@example.com"
	if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "collision-code",
		second.BrowserSecret, "test", "127.0.0.1", identity); !errors.Is(err, auth.ErrSSODenied) {
		t.Fatalf("account mismatch connect = %v, want generic denial", err)
	}
	if links := f.countRows(`SELECT COUNT(*) FROM auth_sso_links WHERE binding_id = ?`, f.binding.ID); links != 0 {
		t.Fatalf("collision wrote %d links", links)
	}
}
