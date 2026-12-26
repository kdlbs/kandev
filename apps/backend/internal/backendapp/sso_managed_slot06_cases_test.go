package backendapp

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/orgunit"
	"github.com/kandev/kandev/internal/secrets"
)

func testSSOManagedSlotMatching(t *testing.T, engine string) {
	testSSOManagedSlotMatchingWithFixture(t, engine, newSSO06Fixture)
}

func testSSOManagedSlotMatchingWithFixture(t *testing.T, engine string, newFixture sso06FixtureFactory) {
	f := newFixture(t, engine).prepareManagedAccess()
	result := f.mustSignIn("", "managed-slot-matching")
	identity, ok, err := f.auth.ResolveSessionToken(f.ctx, result.SessionToken, "127.0.0.1")
	if err != nil || !ok {
		t.Fatalf("resolve typed sign-in: ok=%v err=%v", ok, err)
	}
	assertManagedAccessGranted(t, f, identity)
}

func runSSOManagedSlot06Case(t *testing.T, engine, leaf string) {
	t.Helper()
	switch leaf {
	case "matching-slot":
		testSSOManagedSlotMatching(t, engine)
	case "single":
		testSSOManagedSlotSingle(t, engine)
	case "bulk":
		testSSOManagedSlotBulk(t, engine)
	case "members":
		testSSOManagedSlotMembers(t, engine)
	case "descendant":
		testSSOManagedSlotDescendant(t, engine)
	case "missing-ref", "missing-value", "wrong-existing-slot", "prefixed-ref", "revision-error":
		testSSOManagedSlotInvalidApproval(t, engine, leaf)
	case "rotation":
		testSSOManagedSlotRotation(t, engine, false)
	case "manual-preserved":
		testSSOManagedSlotRotation(t, engine, true)
	case "reapproval-only":
		testSSOManagedSlotReapprovalOnly(t, engine)
	case "fresh-sign-in":
		testSSOManagedSlotFreshSignIn(t, engine)
	case "slot-revision-only":
		testSSOManagedSlotRevisionOnly(t, engine)
	case "guarded-reader":
		testSSOManagedSlotGuardedReader(t, engine)
	case "bounded-reads":
		testSSOManagedSlotBoundedReads(t, engine)
	case "inactive":
		testSSOManagedSlotInactive(t, engine)
	case "legacy":
		testSSOManagedSlotLegacy(t, engine)
	default:
		t.Fatalf("unhandled managed-slot-06 leaf %q", leaf)
	}
}

func testSSOManagedSlotSingle(t *testing.T, engine string) {
	sso := newSSO06Fixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("managed-slot-single")
	role, err := f.units.InheritedRoleForWorkspace(f.ctx, identity.UserID, f.shared.ID, f.orgA.ID)
	if err != nil || role != "maintainer" {
		t.Fatalf("single inherited role = %q err=%v, want maintainer", role, err)
	}
	decision, err := f.harness.taskSvc.WorkspaceDecisionByID(authn.WithIdentity(f.ctx, identity), "ws-shared")
	if err != nil || string(decision.Role) != "maintainer" {
		t.Fatalf("single workspace decision = %+v err=%v, want maintainer", decision, err)
	}
}

func testSSOManagedSlotBulk(t *testing.T, engine string) {
	sso := newSSO06Fixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("managed-slot-bulk")
	roles, err := f.units.InheritedRolesForWorkspaces(f.ctx, identity.UserID,
		[]string{"ws-shared", "ws-child", "ws-manual"},
		[]string{f.shared.ID, f.child.ID, f.sibling.ID},
		[]string{f.orgA.ID, f.orgA.ID, f.orgA.ID})
	if err != nil || roles["ws-shared"] != "maintainer" || roles["ws-child"] != "maintainer" || roles["ws-manual"] != "" {
		t.Fatalf("bulk roles = %v err=%v, want managed child and no unrelated workspace", roles, err)
	}
}

func testSSOManagedSlotMembers(t *testing.T, engine string) {
	sso := newSSO06Fixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("managed-slot-members")
	members, err := f.units.Store().ListMembers(f.ctx, f.shared.ID)
	if err != nil {
		t.Fatalf("list effective members: %v", err)
	}
	found := false
	for _, member := range members {
		if member.UserID == identity.UserID && member.Role == "maintainer" && member.Source == orgunit.MemberSourceManaged {
			found = true
		}
	}
	if !found {
		t.Fatalf("managed member not projected: %+v", members)
	}
	roles, err := f.units.Store().UserRoles(f.ctx, identity.UserID)
	if err != nil || roles[f.shared.ID] != "maintainer" {
		t.Fatalf("user roles = %v err=%v, want managed maintainer", roles, err)
	}
	access, err := f.units.Store().ListUnitMemberAccess(f.ctx, f.shared.ID)
	if err != nil {
		t.Fatalf("list member access: %v", err)
	}
	accessFound := false
	for _, row := range access {
		if row.UserID == identity.UserID && row.EffectiveRole == "maintainer" && len(row.Managed) == 1 {
			accessFound = row.Managed[0].Status == "active"
		}
	}
	if !accessFound {
		t.Fatalf("managed source access not projected: %+v", access)
	}
	readers, err := f.units.Store().AncestorMemberIDs(f.ctx, f.shared.Path)
	if err != nil || !stringSetHas(readers, identity.UserID) {
		t.Fatalf("ancestor readers = %v err=%v, want managed user", readers, err)
	}
}

func testSSOManagedSlotDescendant(t *testing.T, engine string) {
	testSSOManagedSlotDescendantWithFixture(t, engine, newSSO06Fixture)
}

func testSSOManagedSlotDescendantWithFixture(t *testing.T, engine string, newFixture sso06FixtureFactory) {
	sso := newFixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("managed-slot-descendant")
	if _, err := f.harness.taskSvc.GetWorkspace(authn.WithIdentity(f.ctx, identity), "ws-child"); err != nil {
		t.Fatalf("managed descendant read: %v", err)
	}
	decision, err := f.harness.taskSvc.WorkspaceDecisionByID(authn.WithIdentity(f.ctx, identity), "ws-child")
	if err != nil || string(decision.Role) != "maintainer" {
		t.Fatalf("descendant decision = %+v err=%v, want maintainer", decision, err)
	}
	visible, err := f.harness.taskSvc.ListWorkspaces(authn.WithIdentity(f.ctx, identity))
	if err != nil {
		t.Fatalf("list reachable workspaces: %v", err)
	}
	seen := map[string]bool{}
	for _, workspace := range visible {
		seen[workspace.ID] = true
	}
	if !seen["ws-shared"] || !seen["ws-child"] || seen["ws-manual"] {
		t.Fatalf("reachable workspace IDs = %v, want shared/child and no unrelated workspace", seen)
	}
}

func testSSOManagedSlotInvalidApproval(t *testing.T, engine, kind string) {
	testSSOManagedSlotInvalidApprovalWithFixture(t, engine, kind, newSSO06Fixture)
}

func testSSOManagedSlotInvalidApprovalWithFixture(
	t *testing.T, engine, kind string, newFixture sso06FixtureFactory,
) {
	sso := newFixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("managed-slot-invalid-" + kind)
	otherRef := "other-existing-slot"
	if kind == "wrong-existing-slot" {
		if err := sso.vault.Set(f.ctx, otherRef, "unrelated", "synthetic-other-secret"); err != nil {
			t.Fatalf("persist unrelated populated slot: %v", err)
		}
		values, err := sso.secretStore.ValueRevisions(f.ctx, []string{otherRef})
		if err != nil || values[otherRef] == "" || values[otherRef] == secrets.MissingValueRevision {
			t.Fatalf("read unrelated slot revision = %q err=%v", values[otherRef], err)
		}
		f.exec(`UPDATE auth_sso_binding_revisions SET slot_revision = ? WHERE binding_id = ? AND revision = ?`,
			values[otherRef], f.binding.ID, f.binding.Revision)
	}
	if kind == "missing-value" {
		if err := sso.secretStore.delete(f.ctx, sso.secretRef); err != nil {
			t.Fatalf("delete configured slot: %v", err)
		}
	}
	if kind == "revision-error" {
		sso.installLiveReader(fakeSSOSecretRevisions{err: errors.New("synthetic revision outage")})
	}
	if kind == "missing-ref" || kind == "wrong-existing-slot" || kind == "prefixed-ref" {
		ref := ""
		switch kind {
		case "wrong-existing-slot":
			ref = otherRef
		case "prefixed-ref":
			ref = "vault:" + sso.secretRef
		}
		f.exec(`UPDATE auth_sso_bindings SET client_secret_ref = ? WHERE id = ?`, ref, f.binding.ID)
	}
	assertManagedAccessRevoked(t, f, identity)
	if _, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
		t.Fatalf("StartSSOV2 accepted %s", kind)
	}
	revision := sso.suspendBinding()
	if _, err := f.auth.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, revision); err == nil {
		t.Fatalf("reapproval accepted %s", kind)
	}
	assertManagedAccessRevoked(t, f, identity)
}

func testSSOManagedSlotRotation(t *testing.T, engine string, checkManual bool) {
	testSSOManagedSlotRotationWithFixture(t, engine, checkManual, newSSO06Fixture)
}

func testSSOManagedSlotRotationWithFixture(
	t *testing.T, engine string, checkManual bool, newFixture sso06FixtureFactory,
) {
	sso := newFixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, token := sso.signInIdentity("managed-slot-rotation")
	sso.setManualViewer(identity.UserID)
	if role := f.workspaceRole(identity, "ws-manual"); role != "viewer" {
		t.Fatalf("manual control before rotation = %q, want viewer", role)
	}
	started, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
	if err != nil {
		t.Fatalf("start callback before rotation: %v", err)
	}
	state := f.adapter.state
	policyBefore, err := sso.pluginService.Get(sso06PluginID)
	if err != nil {
		t.Fatalf("read plugin policy version: %v", err)
	}
	bindingBefore := f.reloadBinding()
	sso.rotateSecret()
	bindingAfter := f.reloadBinding()
	policyAfter, err := sso.pluginService.Get(sso06PluginID)
	if err != nil {
		t.Fatalf("read rotated plugin policy version: %v", err)
	}
	values, err := sso.secretStore.ValueRevisions(f.ctx, []string{sso.secretRef})
	if err != nil {
		t.Fatalf("read rotated slot revision: %v", err)
	}
	configDigestAfter, err := sso.pluginService.SSOConfigDigest(sso06PluginID)
	if err != nil {
		t.Fatalf("read rotated config digest: %v", err)
	}
	if !bindingAfter.Suspended || bindingAfter.ClientSecretRef != sso.secretRef ||
		values[sso.secretRef] == bindingBefore.SlotRevision || policyAfter.AgentToolPolicyVersion == policyBefore.AgentToolPolicyVersion {
		t.Fatalf("rotation did not fence the same slot: before=%+v after=%+v policy=%q->%q slot=%q",
			bindingBefore, bindingAfter, policyBefore.AgentToolPolicyVersion, policyAfter.AgentToolPolicyVersion, values[sso.secretRef])
	}
	if configDigestAfter == bindingBefore.ConfigSHA256 {
		t.Fatalf("normal config replacement retained old approval digest %q", configDigestAfter)
	}
	if f.workspaceRole(identity, "ws-child") != "" {
		t.Fatal("managed-only descendant remained reachable after rotation")
	}
	assertManagedAccessRevoked(t, f, identity)
	if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, state, "stale-after-rotation", started.BrowserSecret,
		"test", "127.0.0.1", authn.Identity{}); err == nil {
		t.Fatal("callback started before rotation succeeded after rotation")
	}
	startCount := len(f.adapter.states)
	if _, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
		t.Fatal("new sign-in started while binding remained suspended")
	}
	if len(f.adapter.states) != startCount {
		t.Fatalf("suspended Start reached adapter: starts=%d->%d", startCount, len(f.adapter.states))
	}
	if checkManual {
		if role := f.workspaceRole(identity, "ws-manual"); role != "viewer" {
			t.Fatalf("manual control role after rotation = %q, want viewer", role)
		}
		members, err := f.units.Store().ListMembers(f.ctx, f.sibling.ID)
		if err != nil || len(members) != 1 || members[0].UserID != identity.UserID || members[0].Role != "viewer" {
			t.Fatalf("manual membership after rotation = %+v err=%v", members, err)
		}
	}
	if _, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1"); err != nil || !ok {
		t.Fatalf("existing session changed on slot rotation: ok=%v err=%v", ok, err)
	}
}

func testSSOManagedSlotReapprovalOnly(t *testing.T, engine string) {
	testSSOManagedSlotReapprovalOnlyWithFixture(t, engine, newSSO06Fixture)
}

func testSSOManagedSlotReapprovalOnlyWithFixture(t *testing.T, engine string, newFixture sso06FixtureFactory) {
	sso := newFixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("managed-slot-reapproval-only")
	sso.setManualViewer(identity.UserID)
	sso.rotateSecret()
	binding := f.reloadBinding()
	updated, err := f.auth.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", binding.ID, binding.Revision)
	if err != nil || updated.Suspended {
		t.Fatalf("reapproval = %+v err=%v", updated, err)
	}
	if role := f.workspaceRole(identity, "ws-child"); role != "" {
		t.Fatalf("reapproval alone restored managed role %q", role)
	}
	assertManagedAccessRevoked(t, f, identity)
	if role := f.workspaceRole(identity, "ws-manual"); role != "viewer" {
		t.Fatalf("manual role after reapproval = %q, want viewer", role)
	}
}

func testSSOManagedSlotFreshSignIn(t *testing.T, engine string) {
	testSSOManagedSlotFreshSignInWithFixture(t, engine, newSSO06Fixture)
}

func testSSOManagedSlotFreshSignInWithFixture(t *testing.T, engine string, newFixture sso06FixtureFactory) {
	sso := newFixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("managed-slot-before-rotation")
	sso.rotateSecret()
	binding := f.reloadBinding()
	if _, err := f.auth.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", binding.ID, binding.Revision); err != nil {
		t.Fatalf("reapprove rotated binding: %v", err)
	}
	if f.workspaceRole(identity, "ws-child") != "" {
		t.Fatal("old login retained managed descendant reach after reapproval")
	}
	assertManagedAccessRevoked(t, f, identity)
	newIdentity, _ := sso.signInIdentity("managed-slot-after-rotation")
	assertManagedAccessGranted(t, f, newIdentity)
}

func testSSOManagedSlotRevisionOnly(t *testing.T, engine string) {
	testSSOManagedSlotRevisionOnlyWithFixture(t, engine, newSSO06Fixture)
}

func testSSOManagedSlotRevisionOnlyWithFixture(t *testing.T, engine string, newFixture sso06FixtureFactory) {
	sso := newFixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("managed-slot-revision-only")
	if role := f.workspaceRole(identity, "ws-child"); role != "maintainer" {
		t.Fatalf("initial managed descendant role = %q, want maintainer", role)
	}
	sso.setManualViewer(identity.UserID)
	binding := f.reloadBinding()
	policyBefore, err := sso.pluginService.Get(sso06PluginID)
	if err != nil {
		t.Fatalf("read plugin policy version: %v", err)
	}
	digestBefore, err := sso.pluginService.SSOConfigDigest(sso06PluginID)
	if err != nil {
		t.Fatalf("read plugin config digest: %v", err)
	}
	if err := sso.secretStore.set(f.ctx, sso.secretRef, "test-store-rotation-only"); err != nil {
		t.Fatalf("inject backing-store slot revision: %v", err)
	}
	values, err := sso.secretStore.ValueRevisions(f.ctx, []string{sso.secretRef})
	if err != nil {
		t.Fatalf("read injected revision: %v", err)
	}
	policyAfter, err := sso.pluginService.Get(sso06PluginID)
	if err != nil {
		t.Fatalf("read unchanged plugin policy version: %v", err)
	}
	digestAfter, err := sso.pluginService.SSOConfigDigest(sso06PluginID)
	if err != nil {
		t.Fatalf("read unchanged plugin config digest: %v", err)
	}
	if binding.ClientSecretRef != sso.secretRef || values[sso.secretRef] == binding.SlotRevision ||
		policyBefore.AgentToolPolicyVersion != policyAfter.AgentToolPolicyVersion || digestBefore != digestAfter {
		t.Fatalf("slot-revision-only injection changed more than revision: binding=%+v rev=%q policy=%q->%q digest=%q->%q",
			binding, values[sso.secretRef], policyBefore.AgentToolPolicyVersion,
			policyAfter.AgentToolPolicyVersion, digestBefore, digestAfter)
	}
	if role := f.workspaceRole(identity, "ws-child"); role != "" {
		t.Fatalf("managed role after stale slot revision = %q", role)
	}
	assertManagedAccessRevoked(t, f, identity)
	if role := f.workspaceRole(identity, "ws-manual"); role != "viewer" {
		t.Fatalf("manual role after slot-only revision = %q, want viewer", role)
	}
}

func testSSOManagedSlotGuardedReader(t *testing.T, engine string) {
	sso := newSSO06Fixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("managed-slot-guarded-reader")
	probe := func(change func(tx *sqlx.Tx) error) {
		t.Helper()
		rollback := errors.New("rollback managed reader probe")
		err := store.WithAuthMutation(f.ctx, f.db, func(tx *sqlx.Tx) error {
			if err := change(tx); err != nil {
				return err
			}
			ctx := db.WithAuthorityReader(f.ctx, f.pool.Reader(), tx)
			role, err := f.units.InheritedRoleForWorkspace(ctx, identity.UserID, f.shared.ID, f.orgA.ID)
			if err != nil || role != "" {
				return fmt.Errorf("guarded live role = %q err=%v, want refusal", role, err)
			}
			return rollback
		})
		if !errors.Is(err, rollback) {
			t.Fatalf("guarded probe result = %v, want rollback sentinel", err)
		}
		if role, err := f.units.InheritedRoleForWorkspace(f.ctx, identity.UserID, f.shared.ID, f.orgA.ID); err != nil || role != "maintainer" {
			t.Fatalf("managed role after rollback = %q err=%v, want maintainer", role, err)
		}
	}
	probe(func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(f.ctx, tx.Rebind(`UPDATE auth_sso_bindings SET client_secret_ref = ? WHERE id = ?`),
			"other-existing-slot", f.binding.ID)
		return err
	})
	probe(func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(f.ctx, tx.Rebind(`UPDATE secrets SET nonce = ? WHERE id = ?`),
			[]byte("uncommitted-test-revision"), sso.secretRef)
		return err
	})
}

func testSSOManagedSlotBoundedReads(t *testing.T, engine string) {
	sso := newSSO06Fixture(t, engine)
	rules := []store.SSORoleRule{
		{ID: "rule-team-shared", Group: "team", Role: "maintainer", UnitID: sso.refresh.shared.ID},
		{ID: "rule-ops-child", Group: "ops", Role: "collaborator", UnitID: sso.refresh.child.ID},
	}
	f := sso.prepareManagedAccessWithRules(rules, "team", "ops")
	identity, _ := sso.signInIdentity("managed-slot-bounded-reads")
	var linkID string
	if err := f.db.GetContext(f.ctx, &linkID, f.db.Rebind(
		`SELECT id FROM auth_sso_links WHERE binding_id = ? AND user_id = ?`), f.binding.ID, identity.UserID); err != nil {
		t.Fatalf("read managed link id: %v", err)
	}
	grants := f.managedGrants(linkID)
	if len(grants) != 2 {
		t.Fatalf("managed grant count = %d, want two grants on one binding", len(grants))
	}
	calls := 0
	f.units.SetBindingApprovalChecker(func(ctx context.Context, approval orgunit.ManagedBindingApproval) bool {
		calls++
		return f.auth.SSOBindingLiveApproved(ctx, approval.BindingID, approval.PluginID,
			approval.ClientSecretRef, approval.PackageDigest, approval.ConfigSHA256, approval.ApprovedDigest,
			approval.SlotRevision, approval.BindingRevision)
	})
	for _, wantCalls := range []int{1, 2} {
		roles, err := f.units.InheritedRolesForWorkspaces(f.ctx, identity.UserID,
			[]string{"ws-shared", "ws-child"}, []string{f.shared.ID, f.child.ID}, []string{f.orgA.ID, f.orgA.ID})
		if err != nil || roles["ws-shared"] != "maintainer" || roles["ws-child"] != "maintainer" {
			t.Fatalf("bulk managed roles = %v err=%v", roles, err)
		}
		if calls != wantCalls {
			t.Fatalf("live approval calls after read = %d, want %d", calls, wantCalls)
		}
	}
}

func testSSOManagedSlotInactive(t *testing.T, engine string) {
	sso := newSSO06Fixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, token := sso.signInIdentity("managed-slot-before-legacy")
	sso.setManualViewer(identity.UserID)
	sso.switchToLegacyMode()
	if providers := f.auth.SSOProvidersForLogin(f.ctx); len(providers) != 0 {
		t.Fatalf("staged v2 providers in legacy mode = %+v", providers)
	}
	if _, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
		t.Fatal("staged v2 binding started outside active mode")
	}
	if _, _, _, _, err := f.auth.LoginWithBrowser(f.ctx, "admin@example.com", "adminpass123", "test", "127.0.0.1", ""); err != nil {
		t.Fatalf("local password login in legacy mode: %v", err)
	}
	if _, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1"); err != nil || !ok {
		t.Fatalf("existing session in legacy mode: ok=%v err=%v", ok, err)
	}
	if role := f.workspaceRole(identity, "ws-manual"); role != "viewer" {
		t.Fatalf("manual role in legacy mode = %q, want viewer", role)
	}
}

func testSSOManagedSlotLegacy(t *testing.T, engine string) {
	sso := newSSO06Fixture(t, engine)
	f := sso.prepareManagedAccess()
	identity, session := sso.signInIdentity("managed-slot-before-legacy-provider")
	sso.setManualViewer(identity.UserID)
	sso.switchToLegacyMode()
	user, token, err := f.auth.AuthenticateExternal(f.ctx, auth.ExternalIdentity{
		Provider: "legacy:issuer", Subject: "legacy-subject", Email: "legacy@example.com", DisplayName: "Legacy User",
	}, "test", "127.0.0.1")
	if err != nil || user == nil || token == "" {
		t.Fatalf("legacy external login user=%v tokenPresent=%t err=%v", user != nil, token != "", err)
	}
	if _, ok, err := f.auth.ResolveSessionToken(f.ctx, session, "127.0.0.1"); err != nil || !ok {
		t.Fatalf("existing session after legacy provider login: ok=%v err=%v", ok, err)
	}
	if role := f.workspaceRole(identity, "ws-manual"); role != "viewer" {
		t.Fatalf("manual role after legacy provider login = %q, want viewer", role)
	}
}
