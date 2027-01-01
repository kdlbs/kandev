package auth

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

func TestActiveSSOMappedAdminCannotMutateLocalRecoveryAuthorities(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	target := insertSSOAuthorityUser(t, f, "recovery-target", "recovery@x.dev", usermodels.RoleAdmin, "bound-org", true, "recovery-pass")
	member, err := f.svc.AdminCreateUser(ctx, "member@x.dev", "memberpass123", "Member", usermodels.RoleMember)
	if err != nil {
		t.Fatalf("create member promotion target: %v", err)
	}
	activateSSOAuthorityMode(t, f)
	mapped := authn.Identity{UserID: "mapped-admin", Role: authn.RoleMember, MappedOrgAdmin: true, OrgID: "bound-org"}
	mappedCtx := authn.WithIdentity(ctx, mapped)
	var usersBefore, invitesBefore int
	if err := f.authDB.GetContext(ctx, &usersBefore, `SELECT COUNT(*) FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := f.authDB.GetContext(ctx, &invitesBefore, `SELECT COUNT(*) FROM auth_invites`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AdminCreateUser(mappedCtx, "puppet@x.dev", "puppetpass123", "Puppet", usermodels.RoleAdmin); !errors.Is(err, ErrSSODenied) {
		t.Fatalf("mapped admin creation = %v, want ErrSSODenied", err)
	}
	if _, _, err := f.svc.CreateInvite(mappedCtx, mapped.UserID, "invite@x.dev", usermodels.RoleAdmin, 0); !errors.Is(err, ErrSSODenied) {
		t.Fatalf("mapped admin invite = %v, want ErrSSODenied", err)
	}
	if _, err := f.svc.AdminSetRoleStatus(mappedCtx, member.ID, usermodels.RoleAdmin, ""); !errors.Is(err, ErrSSODenied) {
		t.Fatalf("mapped admin promotion = %v, want ErrSSODenied", err)
	}
	if _, err := f.svc.AdminSetRoleStatus(mappedCtx, target.ID, usermodels.RoleMember, ""); !errors.Is(err, ErrSSODenied) {
		t.Fatalf("mapped admin demotion of recovery authority = %v, want ErrSSODenied", err)
	}
	if _, err := f.svc.AdminSetRoleStatus(mappedCtx, target.ID, "", usermodels.StatusDisabled); !errors.Is(err, ErrSSODenied) {
		t.Fatalf("mapped admin disable of operator authority = %v, want ErrSSODenied", err)
	}
	var usersAfter, invitesAfter int
	if err := f.authDB.GetContext(ctx, &usersAfter, `SELECT COUNT(*) FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := f.authDB.GetContext(ctx, &invitesAfter, `SELECT COUNT(*) FROM auth_invites`); err != nil {
		t.Fatal(err)
	}
	unchanged, err := f.users.GetUser(ctx, target.ID)
	if err != nil || unchanged.Role != usermodels.RoleAdmin || unchanged.Status != usermodels.StatusActive || !unchanged.IsOperator {
		t.Fatalf("denied recovery target = %+v err=%v, want active local operator admin", unchanged, err)
	}
	credential, err := f.svc.store.GetLocalIdentity(ctx, target.ID)
	if err != nil || credential.PasswordHash == "" {
		t.Fatalf("denied recovery credential = %+v err=%v, want retained local password", credential, err)
	}
	unchangedMember, err := f.users.GetUser(ctx, member.ID)
	if err != nil || unchangedMember.Role != usermodels.RoleMember {
		t.Fatalf("denied promotion changed member = %+v err=%v", unchangedMember, err)
	}
	if usersAfter != usersBefore || invitesAfter != invitesBefore {
		t.Fatalf("denied mapped mutations changed rows: users %d->%d invites %d->%d", usersBefore, usersAfter, invitesBefore, invitesAfter)
	}
}

func TestActiveSSODemotionRequiresIndependentLocalPasswordAdmin(t *testing.T) {
	for _, candidate := range []struct {
		name     string
		password string
		link     bool
	}{
		{name: "passwordless administrator"},
		{name: "linked local administrator", password: "candidate-pass", link: true},
		{name: "independent local administrator", password: "candidate-pass"},
	} {
		t.Run(candidate.name, func(t *testing.T) {
			f := newServiceFixture(t, true)
			ctx := context.Background()
			setupEnabled(t, f)
			insertSSOAuthorityUser(t, f, "candidate-admin", "candidate@x.dev", usermodels.RoleAdmin, "", false, candidate.password)
			if candidate.link {
				binding := seedSSOV2TestBinding(t, f, "candidate-link", "instance", "", []string{"x.dev"})
				if err := f.svc.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
					return store.InsertSSOLinkInTransaction(ctx, tx, &store.SSOLink{
						BindingID: binding.ID, Issuer: binding.Issuer, Subject: "candidate-subject",
						UserID: "candidate-admin", CredentialProvenance: store.CredentialProvenanceLocalPassword,
					})
				}); err != nil {
					t.Fatalf("link candidate recovery admin: %v", err)
				}
			}
			activateSSOAuthorityMode(t, f)
			_, err := f.svc.AdminSetRoleStatus(ctx, "default-user", usermodels.RoleMember, "")
			if candidate.name == "independent local administrator" {
				if err != nil {
					t.Fatalf("demote with independent local admin = %v", err)
				}
				return
			}
			if !errors.Is(err, ErrLastAdmin) {
				t.Fatalf("demote without independent local admin = %v, want ErrLastAdmin", err)
			}
			unchanged, err := f.users.GetUser(ctx, "default-user")
			if err != nil || unchanged.Role != usermodels.RoleAdmin || unchanged.Status != usermodels.StatusActive {
				t.Fatalf("denied demotion changed target = %+v err=%v", unchanged, err)
			}
		})
	}
}

func TestActiveSSORemovalProtectsTheLastIndependentOperator(t *testing.T) {
	f := newServiceFixture(t, true)
	ctx := context.Background()
	setupEnabled(t, f)
	f.svc.cfg.Features.MultiTenancy = true
	f.svc.SetSSOTenantGuard(func(_ context.Context, _ *sqlx.Tx, _ string) (bool, error) { return true, nil })
	f.svc.SetOrgStatusChecker(func(context.Context, string) (bool, error) { return true, nil })
	actor := insertSSOAuthorityUser(t, f, "home-admin", "home-admin@x.dev", usermodels.RoleAdmin, "home-org", false, "home-admin-pass")
	operator := insertSSOAuthorityUser(t, f, "home-operator", "home-operator@x.dev", usermodels.RoleMember, "home-org", true, "home-operator-pass")
	activateSSOAuthorityMode(t, f)
	actorCtx := authn.WithIdentity(ctx, authn.Identity{UserID: actor.ID, Role: authn.RoleAdmin, OrgID: actor.OrgID})
	if _, err := f.svc.AdminSetRoleStatus(actorCtx, operator.ID, "", usermodels.StatusDisabled); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("disable sole local operator = %v, want ErrLastAdmin", err)
	}
	unchanged, err := f.users.GetUser(ctx, operator.ID)
	if err != nil || unchanged.Status != usermodels.StatusActive || !unchanged.IsOperator {
		t.Fatalf("denied operator removal changed target = %+v err=%v", unchanged, err)
	}
}

func TestConcurrentActiveSSORemovalsKeepLocalAuthorities(t *testing.T) {
	t.Run("local password administrators", func(t *testing.T) {
		f := newServiceFixture(t, true)
		setupEnabled(t, f)
		second := insertSSOAuthorityUser(t, f, "second-admin", "second-admin@x.dev", usermodels.RoleAdmin, "", false, "second-admin-pass")
		activateSSOAuthorityMode(t, f)
		assertOneSSORemovalWins(t, f, context.Background(), []*usermodels.User{
			{ID: "default-user"}, second,
		}, usermodels.RoleMember, "")
	})
	t.Run("home tenant operators", func(t *testing.T) {
		f := newServiceFixture(t, true)
		ctx := context.Background()
		setupEnabled(t, f)
		f.svc.cfg.Features.MultiTenancy = true
		f.svc.SetSSOTenantGuard(func(_ context.Context, _ *sqlx.Tx, _ string) (bool, error) { return true, nil })
		f.svc.SetOrgStatusChecker(func(context.Context, string) (bool, error) { return true, nil })
		actor := insertSSOAuthorityUser(t, f, "home-admin", "home-admin@x.dev", usermodels.RoleAdmin, "home-org", false, "home-admin-pass")
		first := insertSSOAuthorityUser(t, f, "operator-one", "operator-one@x.dev", usermodels.RoleMember, "home-org", true, "operator-one-pass")
		second := insertSSOAuthorityUser(t, f, "operator-two", "operator-two@x.dev", usermodels.RoleMember, "home-org", true, "operator-two-pass")
		activateSSOAuthorityMode(t, f)
		actorCtx := authn.WithIdentity(ctx, authn.Identity{UserID: actor.ID, Role: authn.RoleAdmin, OrgID: actor.OrgID})
		assertOneSSORemovalWins(t, f, actorCtx, []*usermodels.User{first, second}, "", usermodels.StatusDisabled)
	})
}

func assertOneSSORemovalWins(
	t *testing.T, f *serviceFixture, ctx context.Context, targets []*usermodels.User, role, status string,
) {
	t.Helper()
	start := make(chan struct{})
	results := make(chan error, len(targets))
	var wg sync.WaitGroup
	for _, target := range targets {
		target := target
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := f.svc.AdminSetRoleStatus(ctx, target.ID, role, status)
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	wins, refused := 0, 0
	for err := range results {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, ErrLastAdmin):
			refused++
		default:
			t.Fatalf("concurrent authority removal = %v, want success or ErrLastAdmin", err)
		}
	}
	if wins != 1 || refused != 1 {
		t.Fatalf("authority removal results: success=%d refused=%d, want one each", wins, refused)
	}
}

func insertSSOAuthorityUser(
	t *testing.T, f *serviceFixture, id, email, role, orgID string, operator bool, password string,
) *usermodels.User {
	t.Helper()
	user := &usermodels.User{
		ID: id, Email: email, DisplayName: id, Role: role, Status: usermodels.StatusActive,
		OrgID: orgID, IsOperator: operator,
	}
	if err := f.users.CreateUser(context.Background(), user); err != nil {
		t.Fatalf("create SSO authority user %s: %v", id, err)
	}
	if password != "" {
		hash, err := HashPassword(password)
		if err != nil {
			t.Fatalf("hash SSO authority password: %v", err)
		}
		if err := f.svc.store.CreateIdentity(context.Background(), &store.LoginIdentity{
			UserID: id, Provider: store.ProviderLocal, Subject: email, PasswordHash: hash,
		}); err != nil {
			t.Fatalf("create SSO authority credential %s: %v", id, err)
		}
	}
	return user
}

func activateSSOAuthorityMode(t *testing.T, f *serviceFixture) {
	t.Helper()
	if _, err := f.authDB.ExecContext(context.Background(), `UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("activate seeded SSO mode: %v", err)
	}
	f.svc.ssoMode.Store(store.SSOModeActive)
}
