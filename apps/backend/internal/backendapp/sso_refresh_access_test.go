package backendapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/orgunit"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

func testSSORefreshRevoke(t *testing.T, engine string) {
	f := newRefreshFixture(t, engine, true)
	f.createUser("owner", f.orgA.ID, usermodels.RoleAdmin, usermodels.StatusActive)
	f.createWorkspace("ws-shared", "owner", f.orgA.ID, f.shared.ID)
	f.seedBinding([]authstore.SSORoleRule{
		{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.shared.ID},
		{Group: "platform-admin", Role: "admin"},
	})
	f.adapter.assertion.Groups = []string{"team", "platform-admin"}

	t.Run("admitted-loss", func(t *testing.T) {
		first := f.mustSignIn("", "revoke-signin")
		identity, ok, err := f.auth.ResolveSessionToken(f.ctx, first.SessionToken, "127.0.0.1")
		if err != nil || !ok || !identity.MappedOrgAdmin || !f.workspaceReadable(identity, "ws-shared") {
			t.Fatalf("initial managed access failed: %+v %v %v", identity, ok, err)
		}
		f.adapter.assertion.Groups = []string{"other"}
		second := f.mustSignIn("", "revoke-narrow")
		identity, ok, err = f.auth.ResolveSessionToken(f.ctx, second.SessionToken, "127.0.0.1")
		if err != nil || !ok || identity.MappedOrgAdmin || f.workspaceReadable(identity, "ws-shared") {
			t.Fatalf("narrowed managed access survived: %+v %v %v", identity, ok, err)
		}
		if oldIdentity, oldOK, err := f.auth.ResolveSessionToken(f.ctx, first.SessionToken, "127.0.0.1"); err == nil && oldOK {
			if oldIdentity.MappedOrgAdmin || f.workspaceReadable(oldIdentity, "ws-shared") {
				t.Fatalf("prior session retained removed managed access: %+v", oldIdentity)
			}
		}
	})

	t.Run("selected-link", func(t *testing.T) {
		f.adapter.assertion = auth.SSOV2Assertion{
			Issuer: "https://idp.example", Subject: "selected-link-subject", Email: "selected@example.com",
			EmailVerified: true, DisplayName: "Selected", Groups: []string{"team"},
		}
		selected := f.mustSignIn("", "revoke-selected")
		if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
			UnitID: f.shared.ID, UserID: selected.User.ID, Role: "viewer", AddedBy: "manual",
		}); err != nil {
			t.Fatalf("selected manual viewer: %v", err)
		}
		selectedLink, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, selected.User.ID)
		if err != nil {
			t.Fatalf("lookup selected link: %v", err)
		}
		f.adapter.assertion.Subject = "unrelated-link-subject"
		f.adapter.assertion.Email = "unrelated@example.com"
		unrelated := f.mustSignIn("", "revoke-unrelated")
		unrelatedLink, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, unrelated.User.ID)
		if err != nil {
			t.Fatalf("lookup unrelated link: %v", err)
		}
		if err := f.auth.RevokeSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, selectedLink.ID); err != nil {
			t.Fatalf("revoke selected link: %v", err)
		}
		revoked, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, selected.User.ID)
		if err != nil || revoked.LinkGeneration != selectedLink.LinkGeneration+1 {
			t.Fatalf("revoked link generation = %+v err=%v", revoked, err)
		}
		identity, ok, err := f.auth.ResolveSessionToken(f.ctx, selected.SessionToken, "127.0.0.1")
		if err != nil || !ok {
			t.Fatalf("revoked session should preserve manual access: %+v %v %v", identity, ok, err)
		}
		if role := f.workspaceRole(identity, "ws-shared"); role != "viewer" {
			t.Fatalf("selected account role after revoke = %q, want manual viewer", role)
		}
		unrelatedIdentity, ok, err := f.auth.ResolveSessionToken(f.ctx, unrelated.SessionToken, "127.0.0.1")
		if err != nil || !ok || !f.workspaceReadable(unrelatedIdentity, "ws-shared") {
			t.Fatalf("unrelated link lost access: %+v %v %v", unrelatedIdentity, ok, err)
		}
		if grants := f.managedGrants(unrelatedLink.ID); len(grants) != 1 {
			t.Fatalf("unrelated link grants = %+v, want preserved", grants)
		}
		events := f.auditEvents(selected.User.ID)
		if len(events) == 0 || events[len(events)-1].Kind != "link_revoke" {
			t.Fatalf("selected link audit = %+v", events)
		}
	})

	t.Run("disable-reenable", func(t *testing.T) {
		user := f.createUser("disable-member", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
		f.createLocalIdentity(user, "disablepass123")
		if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
			UnitID: f.shared.ID, UserID: user.ID, Role: "viewer", AddedBy: "manual",
		}); err != nil {
			t.Fatalf("disable manual viewer: %v", err)
		}
		_, localToken, localBrowser, _, err := f.auth.LoginWithBrowser(f.ctx, user.Email, "disablepass123", "test", "127.0.0.1", "")
		if err != nil {
			t.Fatalf("local login before connect: %v", err)
		}
		localIdentity, _, _ := f.auth.ResolveSessionToken(f.ctx, localToken, "127.0.0.1")
		f.adapter.assertion = auth.SSOV2Assertion{
			Issuer: "https://idp.example", Subject: "disable-subject", Email: user.Email,
			EmailVerified: true, DisplayName: "Disable", Groups: []string{"team"},
		}
		connectStart, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, localBrowser, "disablepass123", localIdentity)
		if err != nil {
			t.Fatalf("start disable connect: %v", err)
		}
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "disable-connect", connectStart.BrowserSecret, "test", "127.0.0.1", localIdentity); err != nil {
			t.Fatalf("finish disable connect: %v", err)
		}
		sso := f.mustSignIn("", "disable-sso")
		patRecord, pat, err := f.auth.MintToken(f.ctx, user.ID, "disable-pat", 0)
		if err != nil || patRecord == nil {
			t.Fatalf("mint disable PAT: %v", err)
		}
		// Start an anonymous callback before disable so the account watermark
		// must reject it after re-enable.
		heldStart, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start held callback: %v", err)
		}
		heldState := f.adapter.state
		operatorCtx := authn.WithIdentity(f.ctx, f.adminIdentity)
		if _, err := f.auth.AdminSetRoleStatus(operatorCtx, user.ID, "", usermodels.StatusDisabled); err != nil {
			t.Fatalf("disable user: %v", err)
		}
		if _, ok, _ := f.auth.ResolveSessionToken(f.ctx, localToken, "127.0.0.1"); ok {
			t.Fatal("local session survived disable")
		}
		if _, ok, _ := f.auth.ResolveBearer(f.ctx, pat); ok {
			t.Fatal("PAT survived disable")
		}
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, heldState, "held-before-disable", heldStart.BrowserSecret, "test", "127.0.0.1", authn.Identity{}); err == nil {
			t.Fatal("held callback completed while user disabled")
		}
		if _, err := f.auth.AdminSetRoleStatus(operatorCtx, user.ID, "", usermodels.StatusActive); err != nil {
			t.Fatalf("re-enable user: %v", err)
		}
		f.adapter.assertion.Groups = []string{"other"}
		fresh := f.mustSignIn("", "revoke-reenable")
		identity, ok, err := f.auth.ResolveSessionToken(f.ctx, fresh.SessionToken, "127.0.0.1")
		if err != nil || !ok || identity.MappedOrgAdmin || !f.workspaceReadable(identity, "ws-shared") {
			t.Fatalf("manual rights after re-enable missing: %+v %v %v", identity, ok, err)
		}
		if role := f.workspaceRole(identity, "ws-shared"); role != "viewer" {
			t.Fatalf("role after re-enable = %q, want manual viewer", role)
		}
		if _, ok, _ := f.auth.ResolveSessionToken(f.ctx, sso.SessionToken, "127.0.0.1"); ok {
			t.Fatal("old SSO session survived disable")
		}
		// A fresh local login works again, but old credentials stay revoked.
		if _, _, err := f.loginLocalIfValid(user.Email, "disablepass123"); err != nil {
			t.Fatalf("local login after re-enable: %v", err)
		}
	})

	t.Run("older-unresolved-subject", func(t *testing.T) {
		f.adapter.assertion = auth.SSOV2Assertion{
			Issuer: "https://idp.example", Subject: "unknown-at-start-subject", Email: "unknown@example.com",
			EmailVerified: true, DisplayName: "Unknown", Groups: []string{"team"},
		}
		older, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start older unknown: %v", err)
		}
		olderState := f.adapter.state
		newer, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start newer unknown: %v", err)
		}
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "newer-unknown", newer.BrowserSecret, "test", "127.0.0.1", authn.Identity{}); err != nil {
			t.Fatalf("finish newer unknown: %v", err)
		}
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, olderState, "older-unknown", older.BrowserSecret, "test", "127.0.0.1", authn.Identity{}); !errors.Is(err, auth.ErrSSOAttemptInvalid) {
			t.Fatalf("older unknown callback = %v, want stale attempt rejection", err)
		}
		// A callback started before selected link revocation cannot restore it.
		f.adapter.assertion.Subject = "unknown-at-start-subject"
		held, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start held known: %v", err)
		}
		heldState := f.adapter.state
		link, err := f.authStore.LookupSSOLink(f.ctx, f.binding.ID, f.binding.Issuer, "unknown-at-start-subject")
		if err != nil {
			t.Fatalf("lookup unknown link: %v", err)
		}
		if err := f.auth.RevokeSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, link.ID); err != nil {
			t.Fatalf("revoke held link: %v", err)
		}
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, heldState, "held-after-revoke", held.BrowserSecret, "test", "127.0.0.1", authn.Identity{}); !errors.Is(err, auth.ErrSSOAttemptInvalid) {
			t.Fatalf("held callback after revocation = %v, want stale attempt rejection", err)
		}
	})

	t.Run("disconnect-retire", func(t *testing.T) {
		// Local account disconnect preserves local access and tombstones subject.
		user := f.createUser("disconnect-member", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
		f.createLocalIdentity(user, "disconnectpass")
		if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
			UnitID: f.shared.ID, UserID: user.ID, Role: "viewer", AddedBy: "manual",
		}); err != nil {
			t.Fatalf("disconnect manual viewer: %v", err)
		}
		localToken, localBrowser, localIdentity := f.loginLocal(user.Email, "disconnectpass")
		f.adapter.assertion = auth.SSOV2Assertion{
			Issuer: "https://idp.example", Subject: "disconnect-subject", Email: user.Email,
			EmailVerified: true, DisplayName: "Disconnect", Groups: []string{"team"},
		}
		started, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, localBrowser, "disconnectpass", localIdentity)
		if err != nil {
			t.Fatalf("start disconnect connect: %v", err)
		}
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "disconnect-connect", started.BrowserSecret, "test", "127.0.0.1", localIdentity); err != nil {
			t.Fatalf("finish disconnect connect: %v", err)
		}
		sso := f.mustSignIn("", "disconnect-sso")
		link, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, user.ID)
		if err != nil {
			t.Fatalf("lookup disconnect link: %v", err)
		}
		if err := f.auth.DisconnectSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, link.ID); err != nil {
			t.Fatalf("disconnect link: %v", err)
		}
		if _, err := f.authStore.LookupSSOLink(f.ctx, f.binding.ID, f.binding.Issuer, "disconnect-subject"); !errors.Is(err, authstore.ErrNotFound) {
			t.Fatalf("disconnected link still present: %v", err)
		}
		if _, ok, err := f.auth.ResolveSessionToken(f.ctx, localToken, "127.0.0.1"); err != nil || !ok {
			t.Fatalf("local session lost after disconnect: ok=%v err=%v", ok, err)
		}
		if _, ok, _ := f.auth.ResolveSessionToken(f.ctx, sso.SessionToken, "127.0.0.1"); ok {
			t.Fatal("SSO session survived disconnect")
		}
		if role := f.workspaceRole(localIdentity, "ws-shared"); role != "viewer" {
			t.Fatalf("manual access after disconnect = %q, want viewer", role)
		}
		if _, err := f.signIn("", "disconnect-reprovision"); err == nil {
			t.Fatal("retired subject was reprovisioned")
		}

		// Sole-identity active account must be disabled first; retirement then
		// clears managed references and tombstones the subject.
		f.adapter.assertion = auth.SSOV2Assertion{
			Issuer: "https://idp.example", Subject: "sole-subject", Email: "sole@example.com",
			EmailVerified: true, DisplayName: "Sole", Groups: []string{"team"},
		}
		sole := f.mustSignIn("", "sole-signin")
		soleLink, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, sole.User.ID)
		if err != nil {
			t.Fatalf("lookup sole link: %v", err)
		}
		if err := f.auth.DisconnectSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, soleLink.ID); !errors.Is(err, auth.ErrSSODenied) {
			t.Fatalf("sole active disconnect = %v, want ErrSSODenied", err)
		}
		operatorCtx := authn.WithIdentity(f.ctx, f.adminIdentity)
		if _, err := f.auth.AdminSetRoleStatus(operatorCtx, sole.User.ID, "", usermodels.StatusDisabled); err != nil {
			t.Fatalf("disable sole user: %v", err)
		}
		if err := f.auth.DisconnectSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, soleLink.ID); err != nil {
			t.Fatalf("disconnect disabled sole user: %v", err)
		}
		if retired := f.countRows(`SELECT COUNT(*) FROM auth_sso_retired_subjects WHERE binding_id = ? AND subject = 'sole-subject'`, f.binding.ID); retired != 1 {
			t.Fatalf("sole subject tombstone rows = %d, want 1", retired)
		}
		if _, err := f.signIn("", "sole-reprovision"); err == nil {
			t.Fatal("sole retired subject was reprovisioned")
		}

		// Retire clears the binding's managed references while preserving
		// unrelated manual rows and tombstones every link.
		if _, err := f.auth.RetireSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, 1); err != nil {
			t.Fatalf("retire binding: %v", err)
		}
		if retired := f.countRows(`SELECT COUNT(*) FROM auth_sso_retired_subjects WHERE binding_id = ?`, f.binding.ID); retired < 2 {
			t.Fatalf("retire tombstones = %d, want affected links", retired)
		}
		if grants := f.countRows(`SELECT COUNT(*) FROM sso_unit_grants WHERE binding_id = ?`, f.binding.ID); grants != 0 {
			t.Fatalf("retire left %d managed grants", grants)
		}
		if role := f.workspaceRole(localIdentity, "ws-shared"); role != "viewer" {
			t.Fatalf("retire changed manual access: %q", role)
		}
		events := f.auditEvents(user.ID)
		for index := 1; index < len(events); index++ {
			if events[index].Sequence < events[index-1].Sequence {
				t.Fatalf("audit sequence not ordered: %+v", events)
			}
		}
	})
}

func (f *refreshFixture) loginLocalIfValid(email, password string) (string, authn.Identity, error) {
	f.t.Helper()
	_, token, _, _, err := f.auth.LoginWithBrowser(f.ctx, email, password, "test", "127.0.0.1", "")
	if err != nil {
		return "", authn.Identity{}, err
	}
	identity, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1")
	if err != nil || !ok {
		return "", authn.Identity{}, errors.New("session did not resolve")
	}
	return token, identity, nil
}

func testSSORefreshDeadline(t *testing.T, engine string) {
	f := newRefreshFixture(t, engine, true)
	f.createUser("owner", f.orgA.ID, usermodels.RoleAdmin, usermodels.StatusActive)
	f.createWorkspace("ws-shared", "owner", f.orgA.ID, f.shared.ID)
	f.createWorkspace("ws-child", "owner", f.orgA.ID, f.child.ID)
	f.createWorkspace("ws-sibling", "owner", f.orgA.ID, f.sibling.ID)
	f.seedBinding([]authstore.SSORoleRule{
		{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.shared.ID},
		{ID: "rule-sibling", Group: "team", Role: "collaborator", UnitID: f.sibling.ID},
		{Group: "platform-admin", Role: "admin"},
	})
	// Local account with password, manual viewer and direct collaborator.
	user := f.createUser("deadline-member", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
	f.createLocalIdentity(user, "deadlinepass123")
	if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
		UnitID: f.shared.ID, UserID: user.ID, Role: "viewer", AddedBy: "manual",
	}); err != nil {
		t.Fatalf("deadline manual viewer: %v", err)
	}
	if err := f.harness.taskRepo.UpsertWorkspaceMember(f.ctx, &taskmodels.WorkspaceMember{
		WorkspaceID: "ws-shared", UserID: user.ID, Role: "collaborator", AddedBy: "owner",
	}); err != nil {
		t.Fatalf("deadline direct collaborator: %v", err)
	}
	localToken, localBrowser, localIdentity := f.loginLocal(user.Email, "deadlinepass123")
	f.adapter.assertion = auth.SSOV2Assertion{
		Issuer: "https://idp.example", Subject: "deadline-subject", Email: user.Email,
		EmailVerified: true, DisplayName: "Deadline", Groups: []string{"team", "platform-admin"},
	}
	connectStart, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, localBrowser, "deadlinepass123", localIdentity)
	if err != nil {
		t.Fatalf("start deadline connect: %v", err)
	}
	if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "deadline-connect", connectStart.BrowserSecret, "test", "127.0.0.1", localIdentity); err != nil {
		t.Fatalf("finish deadline connect: %v", err)
	}
	baseline := f.now
	sso := f.mustSignIn("", "deadline-signin")
	ssoIdentity, ok, err := f.auth.ResolveSessionToken(f.ctx, sso.SessionToken, "127.0.0.1")
	if err != nil || !ok {
		t.Fatalf("resolve deadline SSO identity: %+v %v %v", ssoIdentity, ok, err)
	}
	_, pat, err := f.auth.MintToken(f.ctx, user.ID, "deadline-pat", 0)
	if err != nil {
		t.Fatalf("mint deadline PAT: %v", err)
	}
	localToken, _, localIdentity = f.loginLocal(user.Email, "deadlinepass123")
	link, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, user.ID)
	if err != nil {
		t.Fatalf("lookup deadline link: %v", err)
	}
	var originalValidUntil time.Time
	if err := f.db.Get(&originalValidUntil, f.db.Rebind(`SELECT valid_until FROM sso_unit_link_authority WHERE link_id = ?`), link.ID); err != nil {
		t.Fatalf("read original deadline: %v", err)
	}
	if !originalValidUntil.Equal(baseline.Add(8 * time.Hour)) {
		t.Fatalf("deadline = %s, want captured verification + 8h = %s", originalValidUntil, baseline.Add(8*time.Hour))
	}

	t.Run("verified-time-boundary", func(t *testing.T) {
		f.now = baseline.Add(8*time.Hour - time.Second)
		identity, ok, err := f.auth.ResolveSessionToken(f.ctx, sso.SessionToken, "127.0.0.1")
		if err != nil || !ok || !identity.MappedOrgAdmin || !f.workspaceReadable(identity, "ws-shared") {
			t.Fatalf("before deadline lost authority: %+v %v %v", identity, ok, err)
		}
		patIdentity, ok, err := f.auth.ResolveBearer(f.ctx, pat)
		if err != nil || !ok || !patIdentity.MappedOrgAdmin || !f.workspaceReadable(patIdentity, "ws-shared") {
			t.Fatalf("before deadline PAT lost managed authority: %+v %v %v", patIdentity, ok, err)
		}
		f.now = baseline.Add(8 * time.Hour)
		if _, ok, err := f.auth.ResolveSessionToken(f.ctx, sso.SessionToken, "127.0.0.1"); err != nil || ok {
			t.Fatalf("at deadline SSO session remained valid: ok=%v err=%v", ok, err)
		}
		localAtDeadline, ok, err := f.auth.ResolveSessionToken(f.ctx, localToken, "127.0.0.1")
		if err != nil || !ok {
			t.Fatalf("local session invalid at managed deadline: %+v %v %v", localAtDeadline, ok, err)
		}
		if localAtDeadline.MappedOrgAdmin {
			t.Fatalf("local session retained mapped admin at deadline: %+v", localAtDeadline)
		}
		if role := f.workspaceRole(localAtDeadline, "ws-shared"); role != "collaborator" {
			t.Fatalf("local fallback role = %q, want direct collaborator", role)
		}
		if role := f.workspaceRole(localAtDeadline, "ws-child"); role != "viewer" {
			t.Fatalf("local child fallback role = %q, want inherited manual viewer", role)
		}
		patAtDeadline, ok, err := f.auth.ResolveBearer(f.ctx, pat)
		if err != nil || !ok || patAtDeadline.MappedOrgAdmin {
			t.Fatalf("PAT retained managed rights at deadline: %+v %v %v", patAtDeadline, ok, err)
		}
		if role := f.workspaceRole(patAtDeadline, "ws-shared"); role != "collaborator" {
			t.Fatalf("PAT fallback role = %q, want direct collaborator", role)
		}
		f.now = baseline
	})

	t.Run("no-renewal-on-failure", func(t *testing.T) {
		f.now = baseline.Add(2 * time.Hour)
		f.adapter.assertion.EmailVerified = false
		if _, err := f.signIn("", "deadline-denied"); err == nil {
			t.Fatal("denied refresh succeeded")
		}
		f.adapter.assertion.EmailVerified = true
		f.adapter.assertion.Groups = []string{"other"}
		f.adapter.finishErr = errors.New("provider unavailable")
		if _, err := f.signIn("", "deadline-unavailable"); err == nil {
			t.Fatal("unavailable refresh succeeded")
		}
		f.adapter.finishErr = nil
		f.adapter.assertion.Groups = []string{"team", "platform-admin"}
		// Local use and PAT use never extend the captured deadline.
		_, _, _ = f.loginLocal(user.Email, "deadlinepass123")
		if _, ok, _ := f.auth.ResolveBearer(f.ctx, pat); !ok {
			t.Fatal("PAT stopped resolving before managed deadline")
		}
		var afterValidUntil time.Time
		if err := f.db.Get(&afterValidUntil, f.db.Rebind(`SELECT valid_until FROM sso_unit_link_authority WHERE link_id = ?`), link.ID); err != nil {
			t.Fatalf("read deadline after failures: %v", err)
		}
		if !afterValidUntil.Equal(originalValidUntil) {
			t.Fatalf("failed/local use extended deadline: before=%s after=%s", originalValidUntil, afterValidUntil)
		}
		f.now = baseline.Add(8 * time.Hour)
		if _, ok, _ := f.auth.ResolveSessionToken(f.ctx, sso.SessionToken, "127.0.0.1"); ok {
			t.Fatal("failed refresh extended SSO session past deadline")
		}
		f.now = baseline
	})

	t.Run("idle-and-queued-socket", func(t *testing.T) {
		f.now = baseline.Add(8*time.Hour - time.Second)
		if _, ok := f.auth.RevalidateIdentity(f.ctx, localIdentity); !ok {
			t.Fatal("local identity failed revalidation before deadline")
		}
		patIdentity, _, _ := f.auth.ResolveBearer(f.ctx, pat)
		if _, ok := f.auth.RevalidateIdentity(f.ctx, patIdentity); !ok {
			t.Fatal("PAT identity failed revalidation before deadline")
		}
		f.now = baseline.Add(8 * time.Hour)
		if _, ok := f.auth.RevalidateIdentity(f.ctx, localIdentity); !ok {
			t.Fatal("local identity should remain valid after managed deadline")
		}
		revalidated, ok := f.auth.RevalidateIdentity(f.ctx, localIdentity)
		if !ok || revalidated.MappedOrgAdmin || !revalidated.ManagedUntil.IsZero() {
			t.Fatalf("local identity revalidation at deadline = %+v ok=%v", revalidated, ok)
		}
		patRevalidated, ok := f.auth.RevalidateIdentity(f.ctx, patIdentity)
		if !ok || patRevalidated.MappedOrgAdmin || !patRevalidated.ManagedUntil.IsZero() {
			t.Fatalf("PAT revalidation at deadline = %+v ok=%v", patRevalidated, ok)
		}
		if role := f.workspaceRole(patRevalidated, "ws-shared"); role != "collaborator" {
			t.Fatalf("PAT revalidation fallback role = %q, want collaborator", role)
		}
		if _, ok := f.auth.RevalidateIdentity(f.ctx, ssoIdentity); ok {
			t.Fatal("expired SSO identity revalidated for socket delivery")
		}
		// A local session or PAT stays connected when managed workspace access
		// expires: queued managed-only frames are dropped while manual/direct
		// workspace frames still deliver.
		for _, socketCase := range []struct {
			name     string
			identity authn.Identity
		}{
			{name: "local", identity: localIdentity},
			{name: "pat", identity: patIdentity},
		} {
			f.now = baseline
			socket := newRefreshSocket(t, f, socketCase.identity)
			socket.queueWorkspace(t, "ws-sibling", "sso.managed.queued")
			socket.queueWorkspace(t, "ws-shared", "sso.manual.queued")
			socket.queueWorkspace(t, "ws-shared", "sso.manual.queued")
			f.now = baseline.Add(8 * time.Hour)
			done := socket.startWriter()
			for attempt := 0; attempt < 2; attempt++ {
				if action := socket.nextAction(t); action != "sso.manual.queued" {
					t.Fatalf("%s socket delivered %q, want manual workspace frame after dropping managed-only frame",
						socketCase.name, action)
				}
			}
			socket.stopWriter(t, done)
		}
		f.now = baseline

		// A queued event is not delivered after the deadline even when no
		// revocation notification reaches the socket.
		queued := newRefreshSocket(t, f, ssoIdentity)
		queued.queueEvent(t, "sso.deadline.queued")
		f.now = baseline.Add(8 * time.Hour)
		queuedDone := make(chan struct{})
		go func() {
			queued.client.WritePump()
			close(queuedDone)
		}()
		queued.assertNoDelivery(t)
		select {
		case <-queuedDone:
		case <-time.After(2 * time.Second):
			t.Fatal("queued socket writer did not stop")
		}

		// An idle SSO socket closes at its real managed deadline without a
		// message or notification.
		f.now = time.Now().UTC()
		f.liveClock = true
		defer func() {
			f.liveClock = false
			f.now = baseline
		}()
		idleResult := f.mustSignIn("", "deadline-idle-socket")
		idleLink, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, idleResult.User.ID)
		if err != nil {
			t.Fatalf("lookup idle link: %v", err)
		}
		idleIdentity, ok, err := f.auth.ResolveSessionToken(f.ctx, idleResult.SessionToken, "127.0.0.1")
		if err != nil || !ok || idleIdentity.SessionID == "" {
			t.Fatalf("resolve idle identity: %+v %v %v", idleIdentity, ok, err)
		}
		deadline := time.Now().UTC().Add(300 * time.Millisecond)
		f.exec(`UPDATE sso_unit_link_authority SET verified_at = ?, valid_until = ? WHERE link_id = ?`,
			time.Now().UTC().Add(-time.Second), deadline, idleLink.ID)
		f.exec(`UPDATE auth_sessions SET expires_at = ? WHERE id = ?`, deadline, idleIdentity.SessionID)
		idleIdentity, ok, err = f.auth.ResolveSessionToken(f.ctx, idleResult.SessionToken, "127.0.0.1")
		if err != nil || !ok || idleIdentity.ManagedUntil.IsZero() {
			t.Fatalf("resolve idle deadline: %+v %v %v", idleIdentity, ok, err)
		}
		idle := newRefreshSocket(t, f, idleIdentity)
		idleDone := make(chan struct{})
		go func() {
			idle.client.WritePump()
			close(idleDone)
		}()
		idle.assertNoDelivery(t)
		select {
		case <-idleDone:
		case <-time.After(2 * time.Second):
			t.Fatal("idle socket writer did not stop")
		}
	})
}

func testSSORefreshInvalidation(t *testing.T, engine string) {
	f := newRefreshFixture(t, engine, true)
	f.createUser("owner", f.orgA.ID, usermodels.RoleAdmin, usermodels.StatusActive)
	f.createWorkspace("ws-shared", "owner", f.orgA.ID, f.shared.ID)
	f.createWorkspace("ws-child", "owner", f.orgA.ID, f.child.ID)
	f.seedBinding([]authstore.SSORoleRule{
		{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.shared.ID},
		{Group: "platform-admin", Role: "admin"},
	})
	f.adapter.assertion.Groups = []string{"team", "platform-admin"}
	result := f.mustSignIn("", "invalidation-signin")
	identity, ok, err := f.auth.ResolveSessionToken(f.ctx, result.SessionToken, "127.0.0.1")
	if err != nil || !ok || !identity.MappedOrgAdmin || !f.workspaceReadable(identity, "ws-shared") {
		t.Fatalf("baseline invalidation identity failed: %+v %v %v", identity, ok, err)
	}

	t.Run("binding-revision", func(t *testing.T) {
		updated, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, 1,
			auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{},
				RoleRules: []authstore.SSORoleRule{{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.child.ID}}, Enabled: true})
		if err != nil {
			t.Fatalf("policy update: %v", err)
		}
		identity, ok, err := f.auth.ResolveSessionToken(f.ctx, result.SessionToken, "127.0.0.1")
		if err != nil || !ok {
			t.Fatalf("old session after policy update: %+v %v %v", identity, ok, err)
		}
		if identity.MappedOrgAdmin || f.workspaceReadable(identity, "ws-shared") || f.workspaceReadable(identity, "ws-child") {
			t.Fatalf("policy revision retained old managed authority: %+v", identity)
		}
		// Disable then re-enable the binding; old snapshots stay invalid and
		// only a fresh admitted login restores current eligible rights.
		if _, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, updated.Revision,
			auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{},
				RoleRules: []authstore.SSORoleRule{{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.child.ID}}, Enabled: false}); err != nil {
			t.Fatalf("disable binding: %v", err)
		}
		if _, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
			t.Fatal("disabled binding allowed start")
		}
		reenabled, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, updated.Revision+1,
			auth.SSOPolicyUpdate{AdmissionDomains: []string{"example.com"}, AdmissionGroups: []string{},
				RoleRules: []authstore.SSORoleRule{{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.child.ID}}, Enabled: true})
		if err != nil {
			t.Fatalf("re-enable binding: %v", err)
		}
		if reenabled.Revision <= updated.Revision {
			t.Fatalf("re-enable revision = %d, want advanced", reenabled.Revision)
		}
		reenabled, err = f.auth.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123",
			f.binding.ID, reenabled.Revision)
		if err != nil {
			t.Fatalf("reapprove changed policy coverage: %v", err)
		}
		if identity, ok, _ := f.auth.ResolveSessionToken(f.ctx, result.SessionToken, "127.0.0.1"); ok && (identity.MappedOrgAdmin || f.workspaceReadable(identity, "ws-child")) {
			t.Fatalf("re-enable resurrected old snapshot: %+v", identity)
		}
		f.adapter.assertion.Groups = []string{"team"}
		fresh := f.mustSignIn("", "invalidation-restored")
		freshIdentity, ok, err := f.auth.ResolveSessionToken(f.ctx, fresh.SessionToken, "127.0.0.1")
		if err != nil || !ok || freshIdentity.MappedOrgAdmin || !f.workspaceReadable(freshIdentity, "ws-child") || f.workspaceReadable(freshIdentity, "ws-shared") {
			t.Fatalf("fresh login did not restore current eligible rights: %+v %v %v", freshIdentity, ok, err)
		}
	})

	t.Run("user-and-link-generation", func(t *testing.T) {
		f.adapter.assertion.Groups = []string{"team"}
		fresh := f.mustSignIn("", "invalidation-generation")
		link, _ := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, fresh.User.ID)
		if err := f.auth.RevokeSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, link.ID); err != nil {
			t.Fatalf("revoke link: %v", err)
		}
		identity, ok, err := f.auth.ResolveSessionToken(f.ctx, fresh.SessionToken, "127.0.0.1")
		if err != nil || !ok {
			t.Fatalf("revoked link session resolution: %+v %v %v", identity, ok, err)
		}
		if f.workspaceReadable(identity, "ws-child") || f.workspaceReadable(identity, "ws-shared") {
			t.Fatal("link generation revocation retained managed access")
		}
		restored := f.mustSignIn("", "invalidation-generation-restored")
		restoredIdentity, _, _ := f.auth.ResolveSessionToken(f.ctx, restored.SessionToken, "127.0.0.1")
		if !f.workspaceReadable(restoredIdentity, "ws-child") {
			t.Fatal("fresh login after link revocation did not restore access")
		}
	})

	t.Run("protected-write-orders", func(t *testing.T) {
		f.adapter.assertion.Groups = []string{"team"}
		create := func(ctx context.Context, name string) error {
			_, err := f.harness.taskSvc.CreateWorkflow(ctx, &taskservice.CreateWorkflowRequest{
				WorkspaceID: "ws-child", Name: name,
			})
			return err
		}
		defer f.harness.taskRepo.SetManagedWriteTestHooks(nil, nil)

		// Write commits first: the protected writer holds the auth guard while
		// revocation waits; the committed row remains and authority is gone.
		first := f.mustSignIn("", "invalidation-protected-first")
		firstLink, _ := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, first.User.ID)
		firstIdentity, _, _ := f.auth.ResolveSessionToken(f.ctx, first.SessionToken, "127.0.0.1")
		firstCtx := authn.WithIdentity(f.ctx, firstIdentity)
		commitEntered := make(chan struct{}, 1)
		commitRelease := make(chan struct{})
		f.harness.taskRepo.SetManagedWriteTestHooks(nil, func() {
			commitEntered <- struct{}{}
			<-commitRelease
		})
		writeDone := make(chan error, 1)
		go func() { writeDone <- create(firstCtx, "committed-before-revocation") }()
		<-commitEntered
		revokeDone := make(chan error, 1)
		revokeStarted := make(chan struct{})
		go func() {
			close(revokeStarted)
			revokeDone <- f.auth.RevokeSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, firstLink.ID)
		}()
		<-revokeStarted
		select {
		case err := <-revokeDone:
			t.Fatalf("revocation completed while write held the auth guard: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
		close(commitRelease)
		if err := <-writeDone; err != nil {
			t.Fatalf("write that commits first failed: %v", err)
		}
		if err := <-revokeDone; err != nil {
			t.Fatalf("revocation after committed write: %v", err)
		}
		if workflows := f.countRows(`SELECT COUNT(*) FROM workflows WHERE workspace_id = 'ws-child' AND name = 'committed-before-revocation'`); workflows != 1 {
			t.Fatalf("committed write readback = %d, want 1", workflows)
		}
		if revalidated, ok := f.auth.RevalidateIdentity(f.ctx, firstIdentity); ok && f.workspaceReadable(revalidated, "ws-child") {
			t.Fatal("revocation after committed write retained managed access")
		}

		// Revocation commits first: a write paused after its first permission
		// check rechecks inside its writer transaction and persists nothing.
		f.harness.taskRepo.SetManagedWriteTestHooks(nil, nil)
		second := f.mustSignIn("", "invalidation-protected-second")
		secondLink, _ := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, second.User.ID)
		secondIdentity, _, _ := f.auth.ResolveSessionToken(f.ctx, second.SessionToken, "127.0.0.1")
		secondCtx := authn.WithIdentity(f.ctx, secondIdentity)
		admissionEntered := make(chan struct{}, 1)
		admissionRelease := make(chan struct{})
		f.harness.taskRepo.SetManagedWriteTestHooks(func() {
			admissionEntered <- struct{}{}
			<-admissionRelease
		}, nil)
		writeDone = make(chan error, 1)
		go func() { writeDone <- create(secondCtx, "after-revocation-race") }()
		<-admissionEntered
		if err := f.auth.RevokeSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, secondLink.ID); err != nil {
			t.Fatalf("revoke before write admission: %v", err)
		}
		close(admissionRelease)
		if err := <-writeDone; err == nil {
			t.Fatal("protected write succeeded after revocation committed")
		}
		if workflows := f.countRows(`SELECT COUNT(*) FROM workflows WHERE workspace_id = 'ws-child' AND name = 'after-revocation-race'`); workflows != 0 {
			t.Fatalf("revoked write persisted %d rows", workflows)
		}

		// A stale cached context after revocation also fails its transaction recheck.
		f.harness.taskRepo.SetManagedWriteTestHooks(nil, nil)
		if err := create(secondCtx, "stale-context"); err == nil {
			t.Fatal("protected write with stale context succeeded")
		}

		// At the managed deadline, a protected write loses managed authority.
		third := f.mustSignIn("", "invalidation-protected-deadline")
		thirdIdentity, _, _ := f.auth.ResolveSessionToken(f.ctx, third.SessionToken, "127.0.0.1")
		thirdCtx := authn.WithIdentity(f.ctx, thirdIdentity)
		if err := create(thirdCtx, "before-deadline"); err != nil {
			t.Fatalf("protected write before deadline: %v", err)
		}
		f.now = f.now.Add(8 * time.Hour)
		if err := create(thirdCtx, "at-deadline"); err == nil {
			t.Fatal("protected write succeeded at managed deadline")
		}
		f.now = f.now.Add(-8 * time.Hour)
		if workflows := f.countRows(`SELECT COUNT(*) FROM workflows WHERE workspace_id = 'ws-child' AND name = 'at-deadline'`); workflows != 0 {
			t.Fatalf("deadline write persisted %d rows", workflows)
		}

		// The deadline can elapse after transaction admission while the auth
		// guard is held; the commit recheck must reject the write.
		fourth := f.mustSignIn("", "invalidation-protected-commit-deadline")
		fourthIdentity, _, _ := f.auth.ResolveSessionToken(f.ctx, fourth.SessionToken, "127.0.0.1")
		fourthCtx := authn.WithIdentity(f.ctx, fourthIdentity)
		clock := f.now
		f.harness.taskRepo.SetManagedWriteTestHooks(nil, func() {
			f.now = f.now.Add(8 * time.Hour)
		})
		if err := create(fourthCtx, "deadline-crossed-before-commit"); err == nil {
			t.Fatal("protected write succeeded when managed deadline elapsed before commit")
		}
		f.harness.taskRepo.SetManagedWriteTestHooks(nil, nil)
		f.now = clock
		if workflows := f.countRows(`SELECT COUNT(*) FROM workflows WHERE workspace_id = 'ws-child' AND name = 'deadline-crossed-before-commit'`); workflows != 0 {
			t.Fatalf("deadline-crossed write persisted %d rows", workflows)
		}

		// A local credential captured before a later managed grant has a zero
		// ManagedUntil; it must still recheck newly granted authority inside the
		// write transaction and reject a write after that grant is revoked.
		zeroUser := f.createUser("zero-managed-member", f.orgA.ID, usermodels.RoleMember, usermodels.StatusActive)
		f.createLocalIdentity(zeroUser, "zeropass123")
		_, zeroBrowser, zeroIdentity := f.loginLocal(zeroUser.Email, "zeropass123")
		if !zeroIdentity.ManagedUntil.IsZero() {
			t.Fatalf("pre-grant identity unexpectedly carried managed deadline: %+v", zeroIdentity)
		}
		f.adapter.assertion = auth.SSOV2Assertion{
			Issuer: "https://idp.example", Subject: "zero-managed-subject", Email: zeroUser.Email,
			EmailVerified: true, DisplayName: "Zero", Groups: []string{"team"},
		}
		connectStart, err := f.auth.StartSSOV2Connect(f.ctx, f.binding.ID, zeroBrowser, "zeropass123", zeroIdentity)
		if err != nil {
			t.Fatalf("start zero-managed connect: %v", err)
		}
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "zero-managed-connect",
			connectStart.BrowserSecret, "test", "127.0.0.1", zeroIdentity); err != nil {
			t.Fatalf("finish zero-managed connect: %v", err)
		}
		f.mustSignIn("", "zero-managed-signin")
		if role := f.workspaceRole(zeroIdentity, "ws-child"); role != "maintainer" {
			t.Fatalf("later managed grant role = %q, want maintainer", role)
		}
		zeroLink, err := f.authStore.LookupUserSSOLink(f.ctx, f.binding.ID, zeroUser.ID)
		if err != nil {
			t.Fatalf("lookup zero-managed link: %v", err)
		}
		zeroAdmissionEntered := make(chan struct{}, 1)
		zeroAdmissionRelease := make(chan struct{})
		f.harness.taskRepo.SetManagedWriteTestHooks(func() {
			zeroAdmissionEntered <- struct{}{}
			<-zeroAdmissionRelease
		}, nil)
		writeDone = make(chan error, 1)
		go func() {
			writeDone <- create(authn.WithIdentity(f.ctx, zeroIdentity), "zero-managed-revoked")
		}()
		<-zeroAdmissionEntered
		if err := f.auth.RevokeSSOLink(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, zeroLink.ID); err != nil {
			t.Fatalf("revoke zero-managed grant: %v", err)
		}
		close(zeroAdmissionRelease)
		if err := <-writeDone; err == nil {
			t.Fatal("protected write with zero-ManagedUntil context succeeded after later grant revocation")
		}
		f.harness.taskRepo.SetManagedWriteTestHooks(nil, nil)
		if workflows := f.countRows(`SELECT COUNT(*) FROM workflows WHERE workspace_id = 'ws-child' AND name = 'zero-managed-revoked'`); workflows != 0 {
			t.Fatalf("zero-ManagedUntil revoked write persisted %d rows", workflows)
		}
	})

	t.Run("missed-notification", func(t *testing.T) {
		revalidated, ok := f.auth.RevalidateIdentity(f.ctx, identity)
		if ok && (revalidated.MappedOrgAdmin || f.workspaceReadable(revalidated, "ws-shared")) {
			t.Fatal("missed notification left revoked managed access")
		}
	})

	t.Run("fresh-login", func(t *testing.T) {
		f.adapter.assertion.Groups = []string{"team"}
		fresh := f.mustSignIn("", "invalidation-fresh")
		identity, _, _ := f.auth.ResolveSessionToken(f.ctx, fresh.SessionToken, "127.0.0.1")
		if !f.workspaceReadable(identity, "ws-child") || f.workspaceReadable(identity, "ws-shared") {
			t.Fatal("fresh login did not restore current eligible rights")
		}
		if _, ok := f.auth.RevalidateIdentity(f.ctx, identity); !ok {
			t.Fatal("fresh connection failed revalidation")
		}
	})
}
