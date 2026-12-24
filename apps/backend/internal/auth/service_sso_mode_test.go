package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth/store"
)

func TestServiceLoadsDurableSSOMode(t *testing.T) {
	f := newServiceFixture(t, false)
	if got := f.svc.SSOMode(); got != store.SSOModeLegacy {
		t.Fatalf("initial SSO mode = %q, want legacy", got)
	}
	if _, err := f.authDB.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	loaded, err := NewService(context.Background(), Deps{
		Cfg: f.svc.cfg, Store: f.svc.store, Users: f.users,
	})
	if err != nil {
		t.Fatalf("reload service: %v", err)
	}
	if got := loaded.SSOMode(); got != store.SSOModeActive {
		t.Fatalf("reloaded SSO mode = %q, want active", got)
	}
}

func TestAuthenticateExternalRejectedInActiveSSOMode(t *testing.T) {
	f := newServiceFixture(t, true)
	if _, _, err := f.svc.Setup(context.Background(), "admin@x.dev", "adminpass123", "Admin", "", ""); err != nil {
		t.Fatalf("setup admin: %v", err)
	}
	if _, err := f.authDB.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	active, err := NewService(context.Background(), Deps{Cfg: f.svc.cfg, Store: f.svc.store, Users: f.users})
	if err != nil {
		t.Fatalf("load active mode: %v", err)
	}
	_, _, err = active.AuthenticateExternal(context.Background(), ExternalIdentity{
		Provider: "oidc:https://issuer.example", Subject: "subject-1", Email: "user@example.com",
	}, "ua", "127.0.0.1")
	if !errors.Is(err, ErrSSOLegacyModeUnavailable) {
		t.Fatalf("active mode legacy login error = %v, want ErrSSOLegacyModeUnavailable", err)
	}
}
