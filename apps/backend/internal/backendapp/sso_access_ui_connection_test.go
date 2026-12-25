package backendapp

import (
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth"
	authstore "github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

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
