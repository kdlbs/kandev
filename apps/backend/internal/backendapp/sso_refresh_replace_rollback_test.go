package backendapp

import (
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/orgunit"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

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
	var userID, linkID, firstToken string
	var manualBefore, directBefore string

	t.Run("exact-replacement", func(t *testing.T) {
		result := f.mustSignIn("", "replace-1")
		userID = result.User.ID
		firstToken = result.SessionToken
		link, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, userID)
		if err != nil {
			t.Fatalf("lookup link: %v", err)
		}
		linkID = link.ID
		grants := f.managedGrants(link.ID)
		if len(grants) != 2 || grants[0].RuleID != "rule-team" || grants[1].RuleID != "rule-team-viewer" {
			t.Fatalf("grants = %+v, want both exact shared rules", grants)
		}
		assertSSOAuditDelta(t, f, userID,
			[]string{"rule-team", "rule-team-viewer"},
			storedSSOAuditRoleChanges{
				MappedAdmin: true, RuleIDs: []string{"rule-team", "rule-team-viewer"},
				PreviousMappedAdmin: false, MappedAdminChanged: true,
				AddedRuleIDs:   []string{"rule-team", "rule-team-viewer"},
				RevokedRuleIDs: []string{}, RoleChanges: []storedSSOAuditRoleChange{
					{RuleID: "rule-team", ToRole: "maintainer", ToUnitID: f.shared.ID},
					{RuleID: "rule-team-viewer", ToRole: "viewer", ToUnitID: f.shared.ID},
				},
			})
		// Repeating the same admitted set records a success audit with no
		// added, revoked or role-change delta.
		unchanged := f.mustSignIn("", "replace-unchanged")
		if unchanged.User.ID != userID {
			t.Fatalf("unchanged sign-in user = %q, want %q", unchanged.User.ID, userID)
		}
		assertSSOAuditDelta(t, f, userID,
			[]string{"rule-team", "rule-team-viewer"},
			storedSSOAuditRoleChanges{
				MappedAdmin: true, RuleIDs: []string{"rule-team", "rule-team-viewer"},
				PreviousMappedAdmin: true, MappedAdminChanged: false,
				AddedRuleIDs: []string{}, RevokedRuleIDs: []string{},
				RoleChanges: []storedSSOAuditRoleChange{},
			})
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
		f.assertManualAndDirectUnchanged(t, manualBefore, directBefore)
	})

	t.Run("complete-empty-admitted", func(t *testing.T) {
		// Downgrade from two rules and mapped admin to one viewer rule before
		// removing all managed access.
		f.adapter.assertion.Groups = []string{"team-viewer"}
		downgraded := f.mustSignIn("", "replace-downgrade")
		if downgraded.User.ID != userID {
			t.Fatalf("downgraded user = %q, want existing linked user %q", downgraded.User.ID, userID)
		}
		assertSSOAuditDelta(t, f, userID,
			[]string{"rule-team", "rule-team-viewer"},
			storedSSOAuditRoleChanges{
				MappedAdmin: false, RuleIDs: []string{"rule-team-viewer"},
				PreviousMappedAdmin: true, MappedAdminChanged: true,
				AddedRuleIDs: []string{}, RevokedRuleIDs: []string{"rule-team"},
				RoleChanges: []storedSSOAuditRoleChange{
					{RuleID: "rule-team", FromRole: "maintainer", FromUnitID: f.shared.ID},
				},
			})
		auditsBefore := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'signin' AND outcome = 'success'`)
		f.adapter.assertion.Groups = []string{}
		result := f.mustSignIn("", "replace-empty")
		if result.User.ID != userID {
			t.Fatalf("complete-empty user = %q, want existing linked user %q", result.User.ID, userID)
		}
		link, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, result.User.ID)
		if err != nil {
			t.Fatalf("lookup empty link: %v", err)
		}
		if link.ID != linkID {
			t.Fatalf("complete-empty link = %q, want existing link %q", link.ID, linkID)
		}
		if grants := f.managedGrants(link.ID); len(grants) != 0 {
			t.Fatalf("grants after literal complete-empty response = %+v, want none", grants)
		}
		var linkMapped, authorityMapped bool
		if err := f.db.GetContext(f.ctx, &linkMapped, f.db.Rebind(
			`SELECT mapped_org_admin FROM auth_sso_links WHERE id = ? AND binding_id = ?`), link.ID, f.binding.ID); err != nil {
			t.Fatalf("read complete-empty link keyed row: %v", err)
		}
		if err := f.db.GetContext(f.ctx, &authorityMapped, f.db.Rebind(
			`SELECT mapped_org_admin FROM sso_unit_link_authority WHERE link_id = ? AND binding_id = ?`), link.ID, f.binding.ID); err != nil {
			t.Fatalf("read complete-empty authority keyed row: %v", err)
		}
		if linkMapped || authorityMapped {
			t.Fatalf("complete-empty retained mapped admin rows: link=%v authority=%v", linkMapped, authorityMapped)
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
		if _, ok, _ := f.auth.ResolveSessionToken(f.ctx, firstToken, "127.0.0.1"); ok {
			t.Fatal("prior SSO session survived complete-empty access replacement")
		}
		if auditsAfter := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'signin' AND outcome = 'success'`); auditsAfter != auditsBefore+1 {
			t.Fatalf("complete-empty success audit count = %d, want %d", auditsAfter, auditsBefore+1)
		}
		assertSSOAuditDelta(t, f, userID,
			[]string{"rule-team-viewer"},
			storedSSOAuditRoleChanges{
				MappedAdmin: false, RuleIDs: []string{},
				PreviousMappedAdmin: false, MappedAdminChanged: false,
				AddedRuleIDs: []string{}, RevokedRuleIDs: []string{"rule-team-viewer"},
				RoleChanges: []storedSSOAuditRoleChange{
					{RuleID: "rule-team-viewer", FromRole: "viewer", FromUnitID: f.shared.ID},
				},
			})
		f.assertManualAndDirectUnchanged(t, manualBefore, directBefore)

		f.adapter.assertion.Groups = []string{"team-viewer"}
		lowered := f.mustSignIn("", "replace-lowered")
		loweredLink, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, lowered.User.ID)
		if err != nil {
			t.Fatalf("lookup lowered link: %v", err)
		}
		grants := f.managedGrants(loweredLink.ID)
		if len(grants) != 1 || grants[0].RuleID != "rule-team-viewer" || grants[0].Role != "viewer" {
			t.Fatalf("lowered grants = %+v, want only viewer rule", grants)
		}
		loweredIdentity, _, _ := f.auth.ResolveSessionToken(f.ctx, lowered.SessionToken, "127.0.0.1")
		if role := f.workspaceRole(loweredIdentity, "ws-child"); role != "viewer" {
			t.Fatalf("child role after lowering = %q, want viewer", role)
		}
		assertSSOAuditDelta(t, f, userID,
			[]string{"rule-team-viewer"},
			storedSSOAuditRoleChanges{
				MappedAdmin: false, RuleIDs: []string{"rule-team-viewer"},
				PreviousMappedAdmin: false, MappedAdminChanged: false,
				AddedRuleIDs: []string{"rule-team-viewer"}, RevokedRuleIDs: []string{},
				RoleChanges: []storedSSOAuditRoleChange{
					{RuleID: "rule-team-viewer", ToRole: "viewer", ToUnitID: f.shared.ID},
				},
			})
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
		auditBefore := assertSSOAuditDelta(t, f, userID,
			[]string{"rule-team"},
			storedSSOAuditRoleChanges{
				MappedAdmin: false, RuleIDs: []string{"rule-team"},
				PreviousMappedAdmin: false, MappedAdminChanged: false,
				AddedRuleIDs: []string{"rule-team"}, RevokedRuleIDs: []string{},
				RoleChanges: []storedSSOAuditRoleChange{
					{RuleID: "rule-team", ToRole: "maintainer", ToUnitID: f.shared.ID},
				},
			})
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
			assertSSOAuditUnchanged(t, f, userID, auditBefore)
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
		assertSSOAuditUnchanged(t, f, userID, auditBefore)
	})

	t.Run("after-grant-delete", func(t *testing.T) {
		before := f.managedGrants(linkID)
		auditBefore := latestSSOSuccessAudit(t, f, userID)
		f.installInsertFailure("sso_unit_grants", "fail_grant_insert")
		if _, err := f.signIn("", "rollback-delete-fail"); err == nil {
			t.Fatal("injected grant write failure succeeded")
		}
		f.removeInsertFailure("fail_grant_insert")
		after := f.managedGrants(linkID)
		if len(after) != len(before) || after[0].RuleID != "rule-team" {
			t.Fatalf("failed refresh changed prior grants: %+v", after)
		}
		assertSSOAuditUnchanged(t, f, userID, auditBefore)
		// A fresh start after the failed commit commits once.
		if _, err := f.signIn("", "rollback-delete-retry"); err != nil {
			t.Fatalf("fresh retry failed: %v", err)
		}
		if grants := f.managedGrants(linkID); len(grants) != 1 || grants[0].RuleID != "rule-team" {
			t.Fatalf("fresh retry grants = %+v", grants)
		}
		assertSSOAuditDelta(t, f, userID,
			[]string{"rule-team"},
			storedSSOAuditRoleChanges{
				MappedAdmin: false, RuleIDs: []string{"rule-team"},
				PreviousMappedAdmin: false, MappedAdminChanged: false,
				AddedRuleIDs: []string{}, RevokedRuleIDs: []string{},
				RoleChanges: []storedSSOAuditRoleChange{},
			})
	})

	t.Run("session-write", func(t *testing.T) {
		f.adapter.assertion.Subject = "rollback-session"
		f.adapter.assertion.Email = "rollback-session@example.com"
		auditBefore := latestSSOSuccessAudit(t, f, userID)
		successAuditsBefore := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'signin' AND outcome = 'success'`)
		f.installInsertFailure("auth_sessions", "fail_session_insert")
		if _, err := f.signIn("", "rollback-session-fail"); err == nil {
			t.Fatal("injected session write failure succeeded")
		}
		f.removeInsertFailure("fail_session_insert")
		if _, err := f.authStore.LookupSSOLink(f.ctx, f.binding.ID, f.binding.Issuer, "rollback-session"); !errors.Is(err, authstore.ErrNotFound) {
			t.Fatalf("failed session write left link: %v", err)
		}
		if auditsAfter := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'signin' AND outcome = 'success'`); auditsAfter != successAuditsBefore {
			t.Fatalf("failed session write changed success audit count: %d -> %d", successAuditsBefore, auditsAfter)
		}
		assertSSOAuditUnchanged(t, f, userID, auditBefore)
	})

	t.Run("success-audit", func(t *testing.T) {
		f.adapter.assertion.Subject = "rollback-audit"
		f.adapter.assertion.Email = "rollback-audit@example.com"
		auditBefore := latestSSOSuccessAudit(t, f, userID)
		successAuditsBefore := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'signin' AND outcome = 'success'`)
		f.installInsertFailure("auth_sso_audit_events", "fail_audit_insert")
		if _, err := f.signIn("", "rollback-audit-fail"); err == nil {
			t.Fatal("injected audit failure succeeded")
		}
		f.removeInsertFailure("fail_audit_insert")
		if _, err := f.authStore.LookupSSOLink(f.ctx, f.binding.ID, f.binding.Issuer, "rollback-audit"); !errors.Is(err, authstore.ErrNotFound) {
			t.Fatalf("failed audit left link: %v", err)
		}
		if auditsAfter := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'signin' AND outcome = 'success'`); auditsAfter != successAuditsBefore {
			t.Fatalf("failed audit insert changed success audit count: %d -> %d", successAuditsBefore, auditsAfter)
		}
		assertSSOAuditUnchanged(t, f, userID, auditBefore)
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
		assertSSOAuditDelta(t, f, result.User.ID,
			[]string{"rule-team"},
			storedSSOAuditRoleChanges{
				MappedAdmin: false, RuleIDs: []string{"rule-team"},
				PreviousMappedAdmin: false, MappedAdminChanged: false,
				AddedRuleIDs: []string{"rule-team"}, RevokedRuleIDs: []string{},
				RoleChanges: []storedSSOAuditRoleChange{
					{RuleID: "rule-team", ToRole: "maintainer", ToUnitID: f.shared.ID},
				},
			})
		if _, ok, err := f.auth.ResolveSessionToken(f.ctx, result.SessionToken, "127.0.0.1"); err != nil || !ok {
			t.Fatalf("lost acknowledgement session invalid: ok=%v err=%v", ok, err)
		}
	})
}
