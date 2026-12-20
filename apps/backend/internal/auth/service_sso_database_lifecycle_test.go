package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

func TestSSOV2ConcurrentSubjectCallbacksResolveOneAccount(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	binding := seedSSOV2TestBinding(t, f, "concurrent-subject-binding", "instance", "", []string{"example.com"})
	activateSSOTestMode(t, f)
	adapter := &testSSOV2Adapter{
		assertion:     SSOV2Assertion{Issuer: binding.Issuer, Subject: "one-subject", Email: "concurrent@example.com", EmailVerified: true},
		finishEntered: make(chan struct{}, 2), finishRelease: make(chan struct{}),
	}
	f.svc.SetSSOV2Adapter(adapter)
	starts := make([]SSOV2StartResult, 2)
	states := make([]string, 2)
	for i := range starts {
		var err error
		starts[i], err = f.svc.StartSSOV2(ctx, binding.ID, "", authn.Identity{})
		if err != nil {
			t.Fatalf("start callback %d: %v", i, err)
		}
		states[i] = adapter.states[i]
	}
	type callbackResult struct {
		index  int
		result SSOV2FinishResult
		err    error
	}
	results := make(chan callbackResult, 2)
	for i := range starts {
		go func(index int) {
			result, err := f.svc.FinishSSOV2(ctx, binding.ID, states[index], "concurrent-code", starts[index].BrowserSecret,
				"test", "127.0.0.1", authn.Identity{})
			results <- callbackResult{index: index, result: result, err: err}
		}(i)
	}
	for range starts {
		select {
		case <-adapter.finishEntered:
		case <-time.After(5 * time.Second):
			t.Fatal("both callbacks did not reach provider Finish")
		}
	}
	close(adapter.finishRelease)

	var resolvedUserID string
	loser := -1
	for range starts {
		result := <-results
		if errors.Is(result.err, ErrSSOAttemptInvalid) {
			loser = result.index
			continue
		}
		if result.err != nil {
			t.Fatalf("callback %d: %v", result.index, result.err)
		}
		if result.result.User == nil || result.result.User.Role != usermodels.RoleMember {
			t.Fatalf("callback %d provisioned user = %+v, want an eligible member", result.index, result.result.User)
		}
		if resolvedUserID != "" && resolvedUserID != result.result.User.ID {
			t.Fatalf("concurrent callbacks resolved different accounts %q and %q", resolvedUserID, result.result.User.ID)
		}
		resolvedUserID = result.result.User.ID
	}
	if loser >= 0 {
		adapter.finishEntered = nil
		adapter.finishRelease = nil
		fresh, err := f.svc.StartSSOV2(ctx, binding.ID, starts[loser].BrowserSecret, authn.Identity{})
		if err != nil {
			t.Fatalf("start fresh attempt after losing callback: %v", err)
		}
		freshResult, err := f.svc.FinishSSOV2(ctx, binding.ID, adapter.states[len(adapter.states)-1], "fresh-code",
			fresh.BrowserSecret, "test", "127.0.0.1", authn.Identity{})
		if err != nil {
			t.Fatalf("fresh sign-in after losing callback: %v", err)
		}
		if resolvedUserID != "" && freshResult.User.ID != resolvedUserID {
			t.Fatalf("fresh sign-in changed account ID from %q to %q", resolvedUserID, freshResult.User.ID)
		}
		resolvedUserID = freshResult.User.ID
	}
	if resolvedUserID == "" {
		t.Fatal("concurrent callbacks did not establish an account")
	}
	var userCount, linkCount int
	if err := f.authDB.GetContext(ctx, &userCount, f.authDB.Rebind(`SELECT COUNT(*) FROM users WHERE email = ?`), "concurrent@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := f.authDB.GetContext(ctx, &linkCount, f.authDB.Rebind(`SELECT COUNT(*) FROM auth_sso_links WHERE binding_id = ? AND issuer = ? AND subject = ?`),
		binding.ID, binding.Issuer, "one-subject"); err != nil {
		t.Fatal(err)
	}
	user, err := f.users.GetUser(ctx, resolvedUserID)
	if err != nil || user.Role != usermodels.RoleMember || user.Status != usermodels.StatusActive {
		t.Fatalf("resolved subject account = %+v err=%v, want one active member", user, err)
	}
	if userCount != 1 || linkCount != 1 {
		t.Fatalf("concurrent callback rows: users=%d links=%d, want one each", userCount, linkCount)
	}
}

func TestSSOV2LateFinishAfterPasswordLoginOrLogoutDoesNotWrite(t *testing.T) {
	for _, action := range []string{"unchanged-browser", "password-login", "logout"} {
		t.Run(action, func(t *testing.T) {
			f := newServiceFixture(t, true)
			ctx := context.Background()
			setupEnabled(t, f)
			binding := seedSSOV2TestBinding(t, f, "stale-finish-binding", "instance", "", []string{"example.com"})
			activateSSOTestMode(t, f)
			adapter := &testSSOV2Adapter{
				assertion:     SSOV2Assertion{Issuer: binding.Issuer, Subject: "late-subject", Email: "late@example.com", EmailVerified: true},
				finishEntered: make(chan struct{}, 1), finishRelease: make(chan struct{}),
			}
			f.svc.SetSSOV2Adapter(adapter)
			identity, localToken, browserSecret := loginLocalWithBrowser(t, f, "admin@x.dev", "adminpass123")
			started, err := f.svc.StartSSOV2(ctx, binding.ID, browserSecret, identity)
			if err != nil {
				t.Fatalf("start SSO attempt: %v", err)
			}
			state := adapter.states[len(adapter.states)-1]
			type finishResult struct {
				result SSOV2FinishResult
				err    error
			}
			finished := make(chan finishResult, 1)
			go func() {
				result, err := f.svc.FinishSSOV2(ctx, binding.ID, state, "late-code", started.BrowserSecret,
					"test", "127.0.0.1", identity)
				finished <- finishResult{result: result, err: err}
			}()
			select {
			case <-adapter.finishEntered:
			case <-time.After(5 * time.Second):
				t.Fatal("callback did not reach provider Finish")
			}

			var nextLocalToken string
			switch action {
			case "password-login":
				_, nextLocalToken, _, _, err = f.svc.LoginWithBrowser(ctx, "admin@x.dev", "adminpass123", "test", "127.0.0.1", browserSecret)
				if err != nil {
					t.Fatalf("replace the browser credential with local login: %v", err)
				}
			case "logout":
				if err := f.svc.LogoutWithBrowser(ctx, identity.SessionID, identity.UserID, browserSecret); err != nil {
					t.Fatalf("logout the browser session: %v", err)
				}
			}
			generationBeforeFinish, err := f.svc.store.CurrentSSOBrowserGeneration(ctx, HashToken(browserSecret))
			if err != nil {
				t.Fatalf("read browser generation after competing action: %v", err)
			}
			close(adapter.finishRelease)
			outcome := <-finished
			if action == "unchanged-browser" {
				if outcome.err != nil || outcome.result.User == nil || outcome.result.User.Email != "late@example.com" {
					t.Fatalf("uncontested positive-control finish = %+v err=%v", outcome.result.User, outcome.err)
				}
			} else if outcome.err == nil {
				t.Fatalf("stale finish after %s succeeded", action)
			}
			generationAfterFinish, err := f.svc.store.CurrentSSOBrowserGeneration(ctx, HashToken(browserSecret))
			wantGeneration := generationBeforeFinish
			if action == "unchanged-browser" {
				wantGeneration++
			}
			if err != nil || generationAfterFinish != wantGeneration {
				t.Fatalf("late finish browser generation = %d err=%v, want %d", generationAfterFinish, err, wantGeneration)
			}
			var userCount, linkCount, ssoSessionCount int
			if err := f.authDB.GetContext(ctx, &userCount, f.authDB.Rebind(`SELECT COUNT(*) FROM users WHERE email = ?`), "late@example.com"); err != nil {
				t.Fatal(err)
			}
			if err := f.authDB.GetContext(ctx, &linkCount, f.authDB.Rebind(`SELECT COUNT(*) FROM auth_sso_links WHERE binding_id = ? AND subject = ?`), binding.ID, "late-subject"); err != nil {
				t.Fatal(err)
			}
			if err := f.authDB.GetContext(ctx, &ssoSessionCount, `SELECT COUNT(*) FROM auth_sessions WHERE credential_provenance = 'sso'`); err != nil {
				t.Fatal(err)
			}
			if action == "unchanged-browser" {
				if userCount != 1 || linkCount != 1 || ssoSessionCount != 1 {
					t.Fatalf("uncontested control rows: users=%d links=%d SSO sessions=%d, want 1/1/1", userCount, linkCount, ssoSessionCount)
				}
				if _, ok, err := f.svc.ResolveSessionToken(ctx, outcome.result.SessionToken, "127.0.0.1"); err != nil || !ok {
					t.Fatalf("SSO credential after positive control ok=%v err=%v", ok, err)
				}
			}
			if action != "unchanged-browser" && (userCount != 0 || linkCount != 0 || ssoSessionCount != 0) {
				t.Fatalf("stale finish wrote state: users=%d links=%d SSO sessions=%d, want 0/0/0", userCount, linkCount, ssoSessionCount)
			}
			if action == "password-login" {
				if _, ok, err := f.svc.ResolveSessionToken(ctx, nextLocalToken, "127.0.0.1"); err != nil || !ok {
					t.Fatalf("local credential after stale callback ok=%v err=%v", ok, err)
				}
			}
			if action == "logout" {
				if _, ok, err := f.svc.ResolveSessionToken(ctx, localToken, "127.0.0.1"); err != nil || ok {
					t.Fatalf("logged-out credential after stale callback ok=%v err=%v", ok, err)
				}
			}
		})
	}
}

func activateSSOTestMode(t *testing.T, f *serviceFixture) {
	t.Helper()
	if _, err := f.authDB.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("seed active SSO mode: %v", err)
	}
	f.svc.ssoMode.Store(store.SSOModeActive)
}
