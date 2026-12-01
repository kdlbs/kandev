package auth

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/store"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestSetupPlacementFailureLeavesSetupRetryable(t *testing.T) {
	fixture := newServiceFixture(t, true)
	before, err := fixture.users.GetUser(t.Context(), userstore.DefaultUserID)
	if err != nil {
		t.Fatal(err)
	}
	placementErr := errors.New("place setup administrator")
	fixture.svc.SetAdminCreatedHook(func(context.Context, *sqlx.Tx, string) error { return placementErr })

	user, token, err := fixture.svc.Setup(
		context.Background(), "admin@example.com", "password123", "Admin", "browser", "127.0.0.1",
	)
	if !errors.Is(err, placementErr) {
		t.Fatalf("setup error = %v, want placement error", err)
	}
	if user != nil || token != "" {
		t.Fatalf("failed setup returned user=%+v token=%q", user, token)
	}
	if fixture.svc.Mode() != ModeSetup {
		t.Fatalf("mode after failed placement = %q, want setup", fixture.svc.Mode())
	}
	after, err := fixture.users.GetUser(t.Context(), userstore.DefaultUserID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Email != before.Email || after.DisplayName != before.DisplayName || after.Role != before.Role {
		t.Fatal("aborted setup published the new administrator's profile")
	}
	if complete, err := fixture.svc.store.SetupCompleted(t.Context()); err != nil || complete {
		t.Fatalf("aborted setup completion = %v, %v", complete, err)
	}

	fixture.svc.SetAdminCreatedHook(func(context.Context, *sqlx.Tx, string) error { return nil })
	if _, retryToken, retryErr := fixture.svc.Setup(
		context.Background(), "admin@example.com", "password123", "Admin", "browser", "127.0.0.1",
	); retryErr != nil || retryToken == "" {
		t.Fatalf("retry setup token=%q error=%v", retryToken, retryErr)
	}
	if complete, err := fixture.svc.store.SetupCompleted(t.Context()); err != nil || !complete {
		t.Fatalf("committed setup completion = %v, %v", complete, err)
	}
	if _, err := fixture.svc.users.UpdateUserRoleStatus(t.Context(), userstore.DefaultUserID, before.Role, "disabled"); err != nil {
		t.Fatal(err)
	}
	restarted, err := NewService(t.Context(), Deps{Cfg: fixture.svc.cfg, Store: fixture.svc.store, Users: fixture.svc.users})
	if err != nil {
		t.Fatal(err)
	}
	if restarted.Mode() != ModeEnabled {
		t.Fatalf("restart after disabled bootstrap account got mode %q, want enabled", restarted.Mode())
	}
	if _, _, err := restarted.Setup(t.Context(), "replacement@example.com", "password123", "", "browser", ""); !errors.Is(err, ErrSetupNotAvailable) {
		t.Fatalf("restart reopened setup: %v", err)
	}
}

func TestSetupSessionWriteFailureRollsBackSetup(t *testing.T) {
	fixture := newServiceFixture(t, true)
	ctx := t.Context()
	if err := fixture.svc.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, `CREATE TRIGGER reject_setup_session BEFORE INSERT ON auth_sessions
			BEGIN SELECT RAISE(ABORT, 'setup session refused'); END`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_, token, err := fixture.svc.Setup(ctx, "rollback@example.com", "password123", "", "browser", "")
	if err == nil || !strings.Contains(err.Error(), "setup session refused") || token != "" {
		t.Fatalf("failed session write returned token=%q error=%v", token, err)
	}
	if _, err := fixture.svc.users.GetUserByEmail(ctx, "rollback@example.com"); err == nil {
		t.Fatal("aborted setup kept the promoted account profile")
	}
	if _, err := fixture.svc.store.GetLocalIdentity(ctx, userstore.DefaultUserID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("aborted setup identity lookup = %v", err)
	}
	if complete, err := fixture.svc.store.SetupCompleted(ctx); err != nil || complete {
		t.Fatalf("aborted setup completion = %v, %v", complete, err)
	}
}

func TestCreateUserInOrgRollsBackAccountWhenIdentityCreationFails(t *testing.T) {
	fixture := newServiceFixture(t, false)
	ctx := context.Background()
	const email = "first-admin@example.com"
	if err := fixture.svc.store.CreateIdentity(ctx, &store.LoginIdentity{
		UserID: userstore.DefaultUserID, Provider: store.ProviderLocal, Subject: email,
	}); err != nil {
		t.Fatalf("seed colliding identity: %v", err)
	}

	err := fixture.svc.CreateUserInOrg(ctx, "org-a", email, "password123", "First Admin")
	if err == nil {
		t.Fatal("CreateUserInOrg succeeded despite identity collision")
	}
	if user, lookupErr := fixture.svc.users.GetUserByEmail(ctx, email); lookupErr == nil || user != nil {
		t.Fatalf("failed provisioning left account user=%+v error=%v", user, lookupErr)
	}
}
