package backendapp

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/orgunit"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

func (f *refreshFixture) reloadBinding() authstore.SSOProviderBinding {
	f.t.Helper()
	binding, err := f.authStore.GetSSOProviderBinding(f.ctx, f.binding.ID)
	if err != nil {
		f.t.Fatalf("reload binding: %v", err)
	}
	f.binding = binding
	return binding
}

func (f *refreshFixture) installUpdateFailure(table, name string) {
	f.t.Helper()
	if f.engine == "sqlite" {
		f.exec(`CREATE TRIGGER ` + name + ` BEFORE UPDATE ON ` + table +
			` BEGIN SELECT RAISE(ABORT, 'injected update failure'); END`)
		return
	}
	f.exec(`CREATE OR REPLACE FUNCTION ` + name + `() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'injected update failure'; END; $$ LANGUAGE plpgsql`)
	f.exec(`CREATE TRIGGER ` + name + ` BEFORE UPDATE ON ` + table + ` FOR EACH ROW EXECUTE FUNCTION ` + name + `()`)
}

func (f *refreshFixture) removeUpdateFailure(table, name string) {
	f.t.Helper()
	if f.engine == "sqlite" {
		f.exec(`DROP TRIGGER ` + name)
		return
	}
	f.exec(`DROP TRIGGER ` + name + ` ON ` + table)
	f.exec(`DROP FUNCTION ` + name + `()`)
}

func (f *refreshFixture) restartAuthService() *auth.Service {
	f.t.Helper()
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Features.MultiTenancy = f.tenancy
	cfg.Auth.SessionTTLHours = 720
	svc, err := auth.NewService(f.ctx, auth.Deps{Cfg: cfg, Store: f.authStore, Users: f.harness.accountRepo})
	if err != nil {
		f.t.Fatalf("restart auth service: %v", err)
	}
	svc.SetNow(f.clockNow)
	svc.SetSSOTenantGuard(org.ActiveInAuthTransaction)
	svc.SetOrgStatusChecker(organizationStatusChecker(f.orgs))
	svc.SetSSOBindingLiveConfig(func(_ context.Context, binding authstore.SSOProviderBinding) (string, string, string, error) {
		if f.liveErr != nil {
			return "", "", "", f.liveErr
		}
		if (f.liveIssuer != "" && f.liveIssuer != binding.Issuer) ||
			(f.liveEndpoint != "" && f.liveEndpoint != binding.AuthorizationEndpoint) ||
			(f.liveClientID != "" && f.liveClientID != binding.ClientID) ||
			(f.liveGroupClaim != "" && f.liveGroupClaim != binding.GroupClaim) ||
			(f.liveRef != "" && f.liveRef != binding.ClientSecretRef) {
			return "", "", "", errors.New("live binding metadata mismatch")
		}
		return f.liveDigest, f.liveSlot, f.livePackageDigest, nil
	})
	svc.SetSSOV2Adapter(f.adapter)
	f.units.SetBindingApprovalChecker(func(ctx context.Context, approval orgunit.ManagedBindingApproval) bool {
		return svc.SSOBindingLiveApproved(ctx, approval.BindingID, approval.PluginID,
			approval.ClientSecretRef, approval.PackageDigest, approval.ConfigSHA256, approval.ApprovedDigest,
			approval.SlotRevision, approval.BindingRevision)
	})
	return svc
}

func testSSORefreshBindingConfig(t *testing.T, engine string) {
	f := newRefreshFixture(t, engine, true)
	f.createUser("owner", f.orgA.ID, usermodels.RoleAdmin, usermodels.StatusActive)
	f.createWorkspace("ws-shared", "owner", f.orgA.ID, f.shared.ID)
	f.createWorkspace("ws-child", "owner", f.orgA.ID, f.child.ID)
	f.seedBinding([]authstore.SSORoleRule{
		{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.shared.ID},
		{Group: "platform-admin", Role: "admin"},
	})
	f.adapter.assertion.Groups = []string{"team", "platform-admin"}
	baseline := f.mustSignIn("", "binding-config-signin")
	if err := f.units.Store().SetMember(f.ctx, &orgunit.Member{
		UnitID: f.shared.ID, UserID: baseline.User.ID, Role: "viewer", AddedBy: "manual-recovery",
	}); err != nil {
		t.Fatalf("binding manual viewer: %v", err)
	}
	managedToken := baseline.SessionToken
	assertManaged := func(t *testing.T, token string, want bool) {
		t.Helper()
		identity, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1")
		if err != nil || !ok {
			t.Fatalf("resolve token managed=%v: %+v %v %v", want, identity, ok, err)
		}
		if identity.MappedOrgAdmin != want {
			t.Fatalf("mapped admin = %v, want %v", identity.MappedOrgAdmin, want)
		}
		if want && identity.ManagedUntil.IsZero() {
			t.Fatal("managed identity missing deadline")
		}
		if !want && !identity.ManagedUntil.IsZero() {
			t.Fatalf("unmanaged identity kept deadline %s", identity.ManagedUntil)
		}
		wantRole := "viewer"
		if want {
			wantRole = "maintainer"
		}
		if role := f.workspaceRole(identity, "ws-shared"); role != wantRole {
			t.Fatalf("workspace role = %q, want %q", role, wantRole)
		}
		if role := f.workspaceRole(identity, "ws-child"); role != wantRole {
			t.Fatalf("child role = %q, want %q", role, wantRole)
		}
	}
	managedContext := func() context.Context {
		return authn.WithIdentity(f.ctx, f.adminIdentity)
	}
	reapprove := func(t *testing.T, expected int64) authstore.SSOProviderBinding {
		t.Helper()
		updated, err := f.auth.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, expected)
		if err != nil {
			t.Fatalf("reapprove binding at %d: %v", expected, err)
		}
		if updated.Suspended {
			t.Fatalf("reapproved binding still suspended: %+v", updated)
		}
		return f.reloadBinding()
	}
	freshManaged := func(t *testing.T, code string) string {
		t.Helper()
		result := f.mustSignIn("", code)
		assertManaged(t, result.SessionToken, true)
		return result.SessionToken
	}
	t.Run("live-mismatch", func(t *testing.T) {
		assertManaged(t, managedToken, true)
		mismatches := []struct {
			name  string
			apply func()
			reset func()
		}{
			{"issuer", func() { f.liveIssuer = "https://other.example" }, func() { f.liveIssuer = "" }},
			{"endpoint", func() { f.liveEndpoint = "https://idp.example/other" }, func() { f.liveEndpoint = "" }},
			{"client", func() { f.liveClientID = "other-client" }, func() { f.liveClientID = "" }},
			{"group-claim", func() { f.liveGroupClaim = "other-groups" }, func() { f.liveGroupClaim = "" }},
			{"bound-ref", func() { f.liveRef = "other-secret-ref" }, func() { f.liveRef = "" }},
			{"digest", func() { f.liveDigest = "drifted-config" }, func() { f.liveDigest = "config-digest" }},
		}
		for _, mismatch := range mismatches {
			mismatch.apply()
			if _, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
				t.Fatalf("start succeeded with mismatched %s", mismatch.name)
			}
			mismatch.reset()
		}
		started, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start before drift: %v", err)
		}
		f.liveDigest = "drifted-config"
		assertManaged(t, managedToken, false)
		if providers := f.auth.SSOProvidersForLogin(f.ctx); len(providers) != 0 {
			t.Fatalf("discovery exposed providers while live approval mismatched: %+v", providers)
		}
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "drifted-finish", started.BrowserSecret, "test", "127.0.0.1", authn.Identity{}); err == nil {
			t.Fatal("finish succeeded with drifted live approval")
		}
		f.liveDigest = "config-digest"
		assertManaged(t, managedToken, true)
		if providers := f.auth.SSOProvidersForLogin(f.ctx); len(providers) != 1 {
			t.Fatalf("discovery providers after live approval restored = %+v, want one", providers)
		}
		f.livePackageDigest = "other-package-digest"
		assertManaged(t, managedToken, false)
		if providers := f.auth.SSOProvidersForLogin(f.ctx); len(providers) != 0 {
			t.Fatalf("discovery exposed providers while package digest mismatched: %+v", providers)
		}
		f.livePackageDigest = "package-digest"
		assertManaged(t, managedToken, true)
		f.liveErr = errors.New("vault unreadable")
		assertManaged(t, managedToken, false)
		if providers := f.auth.SSOProvidersForLogin(f.ctx); len(providers) != 0 {
			t.Fatalf("discovery exposed providers while live config unreadable: %+v", providers)
		}
		if _, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
			t.Fatal("start succeeded with unreadable live config")
		}
		f.liveErr = nil
		assertManaged(t, managedToken, true)
	})

	t.Run("same-slot", func(t *testing.T) {
		started, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start before slot rotation: %v", err)
		}
		f.liveSlot = "slot-2"
		assertManaged(t, managedToken, false)
		if providers := f.auth.SSOProvidersForLogin(f.ctx); len(providers) != 0 {
			t.Fatalf("discovery exposed providers after slot rotation: %+v", providers)
		}
		if _, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
			t.Fatal("start succeeded after same-slot value rotation")
		}
		if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "same-slot-finish", started.BrowserSecret, "test", "127.0.0.1", authn.Identity{}); err == nil {
			t.Fatal("finish succeeded after same-slot value rotation")
		}
		f.liveSlot = "slot-1"
		assertManaged(t, managedToken, true)
	})

	t.Run("settings-and-vault-writers", func(t *testing.T) {
		if _, err := f.auth.SuspendSSOBindingsForPluginWrite(context.Background(), "plugin-refresh", "bad-write"); !errors.Is(err, auth.ErrSSODenied) {
			t.Fatalf("suspend without local authority = %v, want denial", err)
		}
		ctx := managedContext()
		fences, err := f.auth.SuspendSSOBindingsForPluginWrite(ctx, "plugin-refresh", "write-1")
		if err != nil || len(fences) != 1 || fences[0].Revision != 2 {
			t.Fatalf("suspend plugin write fences=%+v err=%v", fences, err)
		}
		binding := f.reloadBinding()
		if !binding.Suspended || binding.PendingWriteID != "write-1" || binding.Revision != 2 {
			t.Fatalf("binding after suspension = %+v", binding)
		}
		assertManaged(t, managedToken, false)
		if _, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
			t.Fatal("start succeeded while binding suspended")
		}
		if err := f.auth.CompleteSSOBindingPluginWrite(f.ctx, fences); err != nil {
			t.Fatalf("complete plugin write: %v", err)
		}
		binding = f.reloadBinding()
		if !binding.Suspended || binding.PendingWriteID != "" {
			t.Fatalf("binding after completion = %+v", binding)
		}
		reapprove(t, 2)
		assertManaged(t, managedToken, false)
		managedToken = freshManaged(t, "binding-reapproved-1")

		fences, err = f.auth.SuspendSSOBindingsForPluginSecretWrite(ctx, "plugin-refresh", "secret-ref", "write-2")
		if err != nil || len(fences) != 1 || fences[0].Revision != 4 {
			t.Fatalf("suspend secret write fences=%+v err=%v", fences, err)
		}
		assertManaged(t, managedToken, false)
		if err := f.auth.CompleteSSOBindingPluginWrite(f.ctx, fences); err != nil {
			t.Fatalf("complete secret write: %v", err)
		}
		f.liveSlot = "slot-2"
		reapprovedSecret := reapprove(t, 4)
		if reapprovedSecret.SlotRevision != "slot-2" {
			t.Fatalf("reapproval slot revision = %q, want rotated slot-2", reapprovedSecret.SlotRevision)
		}
		managedToken = freshManaged(t, "binding-reapproved-2")

		unchanged := f.reloadBinding()
		for _, call := range []struct {
			plugin, ref string
		}{{"plugin-refresh", "other-ref"}, {"other-plugin", "secret-ref"}} {
			fences, err := f.auth.SuspendSSOBindingsForPluginSecretWrite(ctx, call.plugin, call.ref, "write-noop")
			if err != nil || len(fences) != 0 {
				t.Fatalf("unmatched secret write %+v fences=%+v err=%v", call, fences, err)
			}
		}
		if binding := f.reloadBinding(); binding.Revision != unchanged.Revision || binding.Suspended {
			t.Fatalf("unmatched write changed binding: %+v", binding)
		}
		if _, err := f.auth.SuspendSSOBindingsForPluginSecretWrite(context.Background(), "plugin-refresh", "secret-ref", "denied-write"); !errors.Is(err, auth.ErrSSODenied) {
			t.Fatalf("secret write without authority = %v, want denial", err)
		}
	})

	t.Run("finish-orders", func(t *testing.T) {
		// Finish holds across its RPC while suspension commits first.
		successBefore := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'signin' AND outcome = 'success'`)
		f.adapter.finishEntered = make(chan struct{}, 1)
		f.adapter.finishRelease = make(chan struct{})
		started, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start held finish: %v", err)
		}
		state := f.adapter.state
		done := make(chan error, 1)
		go func() {
			_, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, state, "held-finish", started.BrowserSecret, "test", "127.0.0.1", authn.Identity{})
			done <- err
		}()
		<-f.adapter.finishEntered
		ctx := managedContext()
		fences, err := f.auth.SuspendSSOBindingsForPluginWrite(ctx, "plugin-refresh", "write-3")
		if err != nil || len(fences) != 1 {
			t.Fatalf("suspend during held finish: %+v %v", fences, err)
		}
		close(f.adapter.finishRelease)
		if err := <-done; err == nil {
			t.Fatal("held finish succeeded after suspension")
		}
		f.adapter.finishEntered, f.adapter.finishRelease = nil, nil
		if successAfter := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'signin' AND outcome = 'success'`); successAfter != successBefore {
			t.Fatalf("held finish wrote success audit: %d -> %d", successBefore, successAfter)
		}
		if err := f.auth.CompleteSSOBindingPluginWrite(f.ctx, fences); err != nil {
			t.Fatalf("complete held finish suspension: %v", err)
		}
		binding := f.reloadBinding()
		reapprove(t, binding.Revision)
		managedToken = freshManaged(t, "binding-finished-1")

		// Finish commits first; later suspension invalidates the committed session.
		committed := f.mustSignIn("", "finish-first")
		assertManaged(t, committed.SessionToken, true)
		fences, err = f.auth.SuspendSSOBindingsForPluginWrite(ctx, "plugin-refresh", "write-4")
		if err != nil || len(fences) != 1 {
			t.Fatalf("suspend after committed finish: %+v %v", fences, err)
		}
		assertManaged(t, committed.SessionToken, false)
		if err := f.auth.CompleteSSOBindingPluginWrite(f.ctx, fences); err != nil {
			t.Fatalf("complete post-finish suspension: %v", err)
		}
		binding = f.reloadBinding()
		reapprove(t, binding.Revision)
		managedToken = freshManaged(t, "binding-finished-2")
		_ = managedToken
	})

	t.Run("write-failure", func(t *testing.T) {
		before := f.reloadBinding()
		suspendAudits := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'binding_suspend'`)
		f.installUpdateFailure("auth_sso_bindings", "fail_binding_update")
		if _, err := f.auth.SuspendSSOBindingsForPluginWrite(managedContext(), "plugin-refresh", "write-5"); err == nil {
			f.removeUpdateFailure("auth_sso_bindings", "fail_binding_update")
			t.Fatal("suspension succeeded despite injected update failure")
		}
		f.removeUpdateFailure("auth_sso_bindings", "fail_binding_update")
		after := f.reloadBinding()
		if after.Revision != before.Revision || after.Suspended || after.PendingWriteID != "" {
			t.Fatalf("failed suspension changed binding: before=%+v after=%+v", before, after)
		}
		if count := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE kind = 'binding_suspend'`); count != suspendAudits {
			t.Fatalf("failed suspension wrote audit: %d -> %d", suspendAudits, count)
		}
		fences, err := f.auth.SuspendSSOBindingsForPluginWrite(managedContext(), "plugin-refresh", "write-5")
		if err != nil || len(fences) != 1 {
			t.Fatalf("suspend for write failure: %+v %v", fences, err)
		}
		binding := f.reloadBinding()
		if !binding.Suspended || binding.PendingWriteID != "write-5" {
			t.Fatalf("failed write state = %+v", binding)
		}
		if _, err := f.auth.RetireSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, binding.Revision); !errors.Is(err, auth.ErrSSOControlConflict) {
			t.Fatalf("retire with pending write = %v, want conflict", err)
		}
		if still := f.reloadBinding(); !still.Enabled || !still.Suspended || still.PendingWriteID != "write-5" || still.Revision != binding.Revision {
			t.Fatalf("retire with pending write changed binding: %+v", still)
		}
		assertManaged(t, managedToken, false)
		if _, err := f.auth.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, binding.Revision); !errors.Is(err, auth.ErrSSOControlConflict) {
			t.Fatalf("reapprove with pending write = %v, want conflict", err)
		}
		// A new host writer cannot replace the pending write marker.
		if _, err := f.auth.SuspendSSOBindingsForPluginWrite(managedContext(), "plugin-refresh", "write-6"); err == nil {
			t.Fatal("second suspension overwrote unresolved pending write")
		}
		restarted := f.restartAuthService()
		if _, err := restarted.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
			t.Fatal("restarted service started suspended binding")
		}
		if _, err := f.auth.RecoverSSOBindingWrite(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, binding.Revision-1); !errors.Is(err, auth.ErrSSOControlConflict) {
			t.Fatalf("recover stale revision = %v, want conflict", err)
		}
		recovered, err := f.auth.RecoverSSOBindingWrite(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, binding.Revision)
		if err != nil || !recovered.Suspended {
			t.Fatalf("recover write = %+v err=%v", recovered, err)
		}
		f.liveRef = "other-secret-ref"
		if _, err := f.auth.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, binding.Revision); !errors.Is(err, auth.ErrSSODenied) {
			t.Fatalf("reapprove with mismatched live binding = %v, want denial", err)
		}
		f.liveRef = ""
		reapprove(t, binding.Revision)
		managedToken = freshManaged(t, "binding-finished-3")
		_ = managedToken
	})

	t.Run("restart-and-reapproval", func(t *testing.T) {
		fences, err := f.auth.SuspendSSOBindingsForPluginWrite(managedContext(), "plugin-refresh", "write-7")
		if err != nil || len(fences) != 1 {
			t.Fatalf("suspend before restart: %+v %v", fences, err)
		}
		suspended := f.reloadBinding()
		restarted := f.restartAuthService()
		if _, err := restarted.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, suspended.Revision-1); !errors.Is(err, auth.ErrSSOControlConflict) {
			t.Fatalf("stale approval after restart = %v, want conflict", err)
		}
		recovered, err := restarted.RecoverSSOBindingWrite(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, suspended.Revision)
		if err != nil || !recovered.Suspended {
			t.Fatalf("restart recovery = %+v err=%v", recovered, err)
		}
		f.liveRef = "other-secret-ref"
		if _, err := restarted.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, suspended.Revision); !errors.Is(err, auth.ErrSSODenied) {
			t.Fatalf("stale live approval after restart = %v, want denial", err)
		}
		f.liveRef = ""
		f.livePackageDigest = "other-package-digest"
		if _, err := restarted.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, suspended.Revision); !errors.Is(err, auth.ErrSSODenied) {
			t.Fatalf("reapprove with replacement package digest = %v, want denial", err)
		}
		f.livePackageDigest = "package-digest"
		updated, err := restarted.ReapproveSSOBinding(f.ctx, f.adminIdentity, "adminpass123", f.binding.ID, suspended.Revision)
		if err != nil || updated.Suspended {
			t.Fatalf("fresh approval after restart = %+v err=%v", updated, err)
		}
		started, err := restarted.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start after restart reapproval: %v", err)
		}
		finished, err := restarted.FinishSSOV2(f.ctx, f.binding.ID, f.adapter.state, "restart-finish",
			started.BrowserSecret, "test", "127.0.0.1", authn.Identity{})
		if err != nil {
			t.Fatalf("finish after restart reapproval: %v", err)
		}
		identity, ok, err := restarted.ResolveSessionToken(f.ctx, finished.SessionToken, "127.0.0.1")
		if err != nil || !ok || !identity.MappedOrgAdmin || !f.workspaceReadable(identity, "ws-child") {
			t.Fatalf("restart fresh identity = %+v ok=%v err=%v", identity, ok, err)
		}
		type bindingAudit struct {
			Kind     string `db:"kind"`
			Sequence int64  `db:"sequence"`
		}
		var events []bindingAudit
		if err := f.db.SelectContext(f.ctx, &events, f.db.Rebind(`SELECT kind, sequence FROM auth_sso_audit_events
			WHERE binding_id = ? ORDER BY sequence, created_at, id`), f.binding.ID); err != nil {
			t.Fatalf("read binding audit events: %v", err)
		}
		seen := map[string]bool{}
		for index, event := range events {
			seen[event.Kind] = true
			if index > 0 && event.Sequence < events[index-1].Sequence {
				t.Fatalf("audit sequence out of order: %+v", events)
			}
		}
		for _, kind := range []string{"binding_suspend", "binding_recovery", "binding_reapprove"} {
			if !seen[kind] {
				t.Fatalf("audit missing %s: %+v", kind, events)
			}
		}
	})
}
