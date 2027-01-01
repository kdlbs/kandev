package auth

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/auth/store"
)

func TestLoginWithBrowserReturnsCommittedGenerationForCookieName(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	if _, err := f.authDB.ExecContext(ctx, `UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("activate seeded test mode: %v", err)
	}
	f.svc.ssoMode.Store(store.SSOModeActive)

	_, token, browserSecret, generation, err := f.svc.LoginWithBrowser(ctx,
		"admin@x.dev", "adminpass123", "test", "127.0.0.1", "")
	if err != nil || token == "" || browserSecret == "" || generation != 1 {
		t.Fatalf("local browser login token=%v browser=%v generation=%d err=%v; want token, browser owner, and generation 1",
			token != "", browserSecret != "", generation, err)
	}
	var committed int64
	if err := f.authDB.GetContext(ctx, &committed, f.authDB.Rebind(
		`SELECT generation FROM auth_sso_browser_generations WHERE browser_id = ?`), HashToken(browserSecret)); err != nil {
		t.Fatalf("read committed generation: %v", err)
	}
	if committed != generation {
		t.Fatalf("returned generation = %d, stored generation = %d", generation, committed)
	}

	if _, _, _, nextGeneration, err := f.svc.LoginWithBrowser(ctx,
		"admin@x.dev", "adminpass123", "test", "127.0.0.1", browserSecret); err != nil || nextGeneration != 2 {
		t.Fatalf("racing browser login generation = %d err=%v, want 2", nextGeneration, err)
	}
	if got, want := f.svc.SessionCookieNameForGeneration(nil, generation), "kandev_session_g1"; got != want {
		t.Fatalf("first login cookie name after later generation = %q, want committed name %q", got, want)
	}
}
