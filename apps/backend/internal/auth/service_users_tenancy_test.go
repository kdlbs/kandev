package auth

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/testutil"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

type tenancyFixture struct {
	svc    *Service
	users  userstore.Repository
	ctxA   context.Context
	ctxB   context.Context
	adminA *usermodels.User
	adminB *usermodels.User
}

func TestListUsersIsScopedToCallerOrganization(t *testing.T) {
	f := newTenancyFixture(t)
	memberA := createTenantUser(t, f, f.ctxA, "member-a@x.dev", usermodels.RoleMember)

	usersA, err := f.svc.ListUsers(f.ctxA)
	if err != nil {
		t.Fatalf("ListUsers org A: %v", err)
	}
	assertUserIDs(t, usersA, f.adminA.ID, memberA.ID)
	if containsUser(usersA, f.adminB.ID) {
		t.Fatal("org A list leaked the org B administrator")
	}

	usersB, err := f.svc.ListUsers(f.ctxB)
	if err != nil {
		t.Fatalf("ListUsers org B: %v", err)
	}
	assertUserIDs(t, usersB, f.adminB.ID)
}

func TestForeignAccountIsAbsentAndKeepsCredentials(t *testing.T) {
	f := newTenancyFixture(t)
	_, token, err := f.svc.MintToken(context.Background(), f.adminB.ID, "ci", 0)
	if err != nil {
		t.Fatalf("mint org B token: %v", err)
	}
	before, err := f.users.GetUser(context.Background(), f.adminB.ID)
	if err != nil {
		t.Fatalf("get org B admin: %v", err)
	}

	if _, err := f.svc.AdminSetRoleStatus(f.ctxA, f.adminB.ID, "", usermodels.StatusDisabled); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("foreign disable error = %v, want ErrUserNotFound", err)
	}
	after, err := f.users.GetUser(context.Background(), f.adminB.ID)
	if err != nil {
		t.Fatalf("get org B admin after rejection: %v", err)
	}
	if after.Role != before.Role || after.Status != before.Status {
		t.Fatalf("foreign rejection changed the target: before=%+v after=%+v", before, after)
	}
	if _, ok, err := f.svc.ResolveBearer(context.Background(), token); !ok || err != nil {
		t.Fatalf("foreign rejection revoked the target token: ok=%v err=%v", ok, err)
	}
}

func TestLastActiveAdminGuardIsPerOrganization(t *testing.T) {
	f := newTenancyFixture(t)

	if _, err := f.svc.AdminSetRoleStatus(f.ctxA, f.adminA.ID, usermodels.RoleMember, ""); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("demote sole org A admin with an org B admin present: %v, want ErrLastAdmin", err)
	}
	secondA := createTenantUser(t, f, f.ctxA, "admin-a2@x.dev", usermodels.RoleAdmin)
	if _, err := f.svc.AdminSetRoleStatus(f.ctxA, f.adminA.ID, usermodels.RoleMember, ""); err != nil {
		t.Fatalf("demote with a second org A admin: %v", err)
	}
	if _, err := f.svc.AdminSetRoleStatus(f.ctxA, f.adminA.ID, usermodels.RoleAdmin, ""); err != nil {
		t.Fatalf("promote the first org A admin back: %v", err)
	}
	if _, err := f.svc.AdminSetRoleStatus(f.ctxA, secondA.ID, "", usermodels.StatusDisabled); err != nil {
		t.Fatalf("disable second org A admin: %v", err)
	}
}

func TestConcurrentDemotionsKeepAnActiveAdmin(t *testing.T) {
	for attempt := 0; attempt < 10; attempt++ {
		f := newTenancyFixture(t)
		second := createTenantUser(t, f, f.ctxA, "admin-a2@x.dev", usermodels.RoleAdmin)

		var wg sync.WaitGroup
		start := make(chan struct{})
		results := make(chan error, 2)
		for _, target := range []*usermodels.User{f.adminA, second} {
			target := target
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, err := f.svc.AdminSetRoleStatus(f.ctxA, target.ID, usermodels.RoleMember, "")
				results <- err
			}()
		}
		close(start)
		wg.Wait()
		close(results)

		succeeded, rejected := 0, 0
		for err := range results {
			switch {
			case err == nil:
				succeeded++
			case errors.Is(err, ErrLastAdmin):
				rejected++
			default:
				t.Fatalf("attempt %d: unexpected error: %v", attempt, err)
			}
		}
		if succeeded != 1 || rejected != 1 {
			t.Fatalf("attempt %d: succeeded=%d rejected=%d, want one of each", attempt, succeeded, rejected)
		}
		usersA, err := f.svc.ListUsers(f.ctxA)
		if err != nil {
			t.Fatalf("attempt %d: ListUsers: %v", attempt, err)
		}
		activeAdmins := 0
		for _, user := range usersA {
			if user.Role == usermodels.RoleAdmin && user.Status == usermodels.StatusActive {
				activeAdmins++
			}
		}
		if activeAdmins == 0 {
			t.Fatalf("attempt %d: concurrent demotions removed every active admin", attempt)
		}
	}
}

func TestConcurrentRoleAndStatusUpdatesPreserveFinalState(t *testing.T) {
	for attempt := 0; attempt < 20; attempt++ {
		f := newTenancyFixture(t)
		target := createTenantUser(t, f, f.ctxA, "target@x.dev", usermodels.RoleMember)
		_, token, err := f.svc.MintToken(context.Background(), target.ID, "ci", 0)
		if err != nil {
			t.Fatalf("attempt %d: mint target token: %v", attempt, err)
		}

		var wg sync.WaitGroup
		start := make(chan struct{})
		results := make(chan error, 2)
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, err := f.svc.AdminSetRoleStatus(f.ctxA, target.ID, usermodels.RoleAdmin, "")
			results <- err
		}()
		go func() {
			defer wg.Done()
			<-start
			_, err := f.svc.AdminSetRoleStatus(f.ctxA, target.ID, "", usermodels.StatusDisabled)
			results <- err
		}()
		close(start)
		wg.Wait()
		close(results)
		for err := range results {
			if err != nil {
				t.Fatalf("attempt %d: concurrent update: %v", attempt, err)
			}
		}

		users, err := f.svc.ListUsers(f.ctxA)
		if err != nil {
			t.Fatalf("attempt %d: ListUsers: %v", attempt, err)
		}
		var final *usermodels.User
		for _, user := range users {
			if user.ID == target.ID {
				final = user
			}
		}
		if final == nil {
			t.Fatalf("attempt %d: target missing", attempt)
		}
		if final.Role != usermodels.RoleAdmin || final.Status != usermodels.StatusDisabled {
			t.Fatalf("attempt %d: concurrent partial updates produced %+v, want admin disabled", attempt, final)
		}
		if _, ok, err := f.svc.ResolveBearer(context.Background(), token); ok || err != nil {
			t.Fatalf("attempt %d: disabled target token still authenticates: ok=%v err=%v", attempt, ok, err)
		}
	}
}

func TestDisablingTenancyRestoresUnscopedAdministration(t *testing.T) {
	f := newTenancyFixture(t)
	f.svc.cfg.Features.MultiTenancy = false

	users, err := f.svc.ListUsers(f.ctxA)
	if err != nil {
		t.Fatalf("ListUsers with tenancy off: %v", err)
	}
	if !containsUser(users, f.adminB.ID) {
		t.Fatal("tenancy off must restore the unscoped list despite retained org IDs")
	}
	if _, err := f.svc.AdminSetRoleStatus(f.ctxA, f.adminB.ID, "", usermodels.StatusDisabled); err != nil {
		t.Fatalf("tenancy off must allow the previous unscoped update: %v", err)
	}
}

func TestMissingOrganizationScopeIsRejectedBeforeLookup(t *testing.T) {
	f := newTenancyFixture(t)
	unscoped := authn.WithIdentity(context.Background(), authn.Identity{
		UserID: "operator-without-org", Role: authn.RoleAdmin, Instance: true,
	})

	if _, err := f.svc.ListUsers(unscoped); !errors.Is(err, ErrOrganizationScopeRequired) {
		t.Fatalf("ListUsers without scope: %v, want ErrOrganizationScopeRequired", err)
	}
	if _, err := f.svc.AdminSetRoleStatus(unscoped, f.adminA.ID, "", usermodels.StatusDisabled); !errors.Is(err, ErrOrganizationScopeRequired) {
		t.Fatalf("AdminSetRoleStatus without scope: %v, want ErrOrganizationScopeRequired", err)
	}
	if _, err := f.svc.AdminCreateUser(unscoped, "no-org@x.dev", "password123", "No Org", usermodels.RoleMember); !errors.Is(err, ErrOrganizationScopeRequired) {
		t.Fatalf("AdminCreateUser without scope: %v, want ErrOrganizationScopeRequired", err)
	}
}

func newTenancyFixture(t *testing.T) *tenancyFixture {
	t.Helper()
	engine := os.Getenv("KANDEV_SSO_TEST_ENGINE")
	if engine == "" {
		engine = "sqlite"
	}
	var conn *sqlx.DB
	switch engine {
	case "sqlite":
		raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "auth-tenancy.db"))
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		conn = sqlx.NewDb(raw, "sqlite3")
		t.Cleanup(func() { _ = conn.Close() })
	case "postgres":
		conn = testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
		conn.SetMaxOpenConns(4)
		conn.SetMaxIdleConns(4)
	default:
		t.Fatalf("unsupported SSO test engine %q", engine)
	}
	users, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("user store: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	authStore, err := store.New(conn, conn)
	if err != nil {
		t.Fatalf("auth store: %v", err)
	}
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Features.MultiTenancy = true
	cfg.Auth.SessionTTLHours = 720
	svc, err := NewService(context.Background(), Deps{Cfg: cfg, Store: authStore, Users: users})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	if _, _, err := svc.Setup(context.Background(), "admin-a@x.dev", "adminpass123", "Admin A", "", ""); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := users.SetUserOrg(context.Background(), userstore.DefaultUserID, "org-a"); err != nil {
		t.Fatalf("assign org A: %v", err)
	}
	adminA, err := users.GetUser(context.Background(), userstore.DefaultUserID)
	if err != nil {
		t.Fatalf("get admin A: %v", err)
	}
	if err := svc.CreateUserInOrg(context.Background(), "org-b", "admin-b@x.dev", "adminpass123", "Admin B"); err != nil {
		t.Fatalf("create admin B: %v", err)
	}
	adminB, err := users.GetUserByEmail(context.Background(), "admin-b@x.dev")
	if err != nil {
		t.Fatalf("get admin B: %v", err)
	}
	return &tenancyFixture{
		svc:    svc,
		users:  users,
		adminA: adminA,
		adminB: adminB,
		ctxA:   tenancyContext(adminA.ID, "org-a"),
		ctxB:   tenancyContext(adminB.ID, "org-b"),
	}
}

func tenancyContext(userID, orgID string) context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{
		UserID: userID, Role: authn.RoleAdmin, OrgID: orgID,
	})
}

func createTenantUser(
	t *testing.T, f *tenancyFixture, ctx context.Context, email, role string,
) *usermodels.User {
	t.Helper()
	user, err := f.svc.AdminCreateUser(ctx, email, "memberpass123", "Tenant User", role)
	if err != nil {
		t.Fatalf("create %s: %v", email, err)
	}
	return user
}

func assertUserIDs(t *testing.T, users []*usermodels.User, want ...string) {
	t.Helper()
	if len(users) != len(want) {
		t.Fatalf("users = %d, want %d: %+v", len(users), len(want), users)
	}
	for _, id := range want {
		if !containsUser(users, id) {
			t.Fatalf("user %s missing from %+v", id, users)
		}
	}
}

func containsUser(users []*usermodels.User, id string) bool {
	for _, user := range users {
		if user.ID == id {
			return true
		}
	}
	return false
}
