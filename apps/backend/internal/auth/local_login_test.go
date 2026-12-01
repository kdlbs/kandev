package auth

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/testutil"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

const (
	localInviteEmail     = "new-member@example.test"
	localMemberEmail     = "member@example.test"
	localFixturePlugin   = "fixture"
	localFixtureProvider = "oidc"
	localFixtureRevision = "rev-1"
	locallyForcedMode    = "admins"
)

func TestSQLiteSSOLocalLoginCommit(t *testing.T) {
	runSSOLocalLoginCommit(t, openBrowserFixtureSQLite)
}

func TestPostgresSSOLocalLoginCommit(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	runSSOLocalLoginCommit(t, func(t *testing.T) *sqlx.DB {
		return testutil.OpenIsolatedPostgres(t, dsn)
	})
}

func runSSOLocalLoginCommit(t *testing.T, open func(*testing.T) *sqlx.DB) {
	t.Helper()
	for _, tc := range []struct {
		name string
		run  func(*testing.T, *sqlx.DB, *linkReplacementFixture)
	}{
		{"Password", restrictAfterPasswordVerification},
		{"InviteCreate", restrictedInviteCreation},
		{"InviteAccept", restrictAfterInvitePreparation},
		{"LastRecoveryAuthority", disableLastRecoveryAuthority},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := open(t)
			tc.run(t, conn, newLinkReplacementFixture(t, conn))
		})
	}
}

func storeRestrictedMode(t *testing.T, conn *sqlx.DB) {
	t.Helper()
	ctx := t.Context()
	require.NoError(t, store.WithAuthMutation(ctx, conn, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO auth_login_settings (id, local_login) VALUES (1, 'admins') ON CONFLICT (id) DO UPDATE SET local_login = excluded.local_login`)
		return err
	}))
}

func restrictAfterPasswordVerification(t *testing.T, conn *sqlx.DB, f *linkReplacementFixture) {
	ctx := t.Context()
	_, err := f.svc.AdminCreateUser(ctx, localMemberEmail, linkUserPassword, "Member", usermodels.RoleMember)
	require.NoError(t, err)
	user, password, err := f.svc.verifyPasswordLogin(ctx, localMemberEmail, linkUserPassword, "")
	require.NoError(t, err)
	_, pat, err := f.svc.MintToken(ctx, user.ID, "unchanged", 0)
	require.NoError(t, err)
	storeRestrictedMode(t, conn)
	_, err = f.svc.issueLegacyCredential(ctx, user.ID, "", "", f.svc.guardPasswordLogin(user, password))
	require.ErrorContains(t, err, "local password sign-in is disabled")
	sessions, err := f.svc.ListSessions(ctx, user.ID)
	require.NoError(t, err)
	require.Empty(t, sessions)
	identity, ok, err := f.svc.ResolveBearer(ctx, pat)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, user.ID, identity.UserID)
}

func restrictedInviteCreation(t *testing.T, conn *sqlx.DB, f *linkReplacementFixture) {
	ctx := t.Context()
	storeRestrictedMode(t, conn)
	_, _, err := f.svc.CreateInvite(ctx, f.user.ID, localInviteEmail, usermodels.RoleMember, 0)
	require.ErrorContains(t, err, "local password sign-in is disabled")
	invites, err := f.svc.ListInvites(ctx)
	require.NoError(t, err)
	require.Empty(t, invites)
	_, _, err = f.svc.CreateInvite(ctx, f.user.ID, localInviteEmail, usermodels.RoleAdmin, 0)
	require.NoError(t, err)
}

func restrictAfterInvitePreparation(t *testing.T, conn *sqlx.DB, f *linkReplacementFixture) {
	ctx := t.Context()
	invite, token, err := f.svc.CreateInvite(ctx, f.user.ID, localInviteEmail, usermodels.RoleMember, 0)
	require.NoError(t, err)
	user, pending, err := f.svc.prepareInviteAcceptance(ctx, token, localInviteEmail, linkUserPassword, "Invited")
	require.NoError(t, err)
	storeRestrictedMode(t, conn)
	_, err = f.svc.issueLegacyCredential(ctx, user.ID, "", "", pending)
	require.ErrorContains(t, err, "local password sign-in is disabled")
	_, err = f.svc.users.GetUserByEmail(ctx, localInviteEmail)
	require.Error(t, err)
	unchanged, err := f.svc.store.GetInviteByTokenHash(ctx, HashToken(token))
	require.NoError(t, err)
	require.Equal(t, invite.Role, unchanged.Role)
	require.Equal(t, invite.OrgID, unchanged.OrgID)
	require.Nil(t, unchanged.UsedAt)
}

func disableLastRecoveryAuthority(t *testing.T, conn *sqlx.DB, f *linkReplacementFixture) {
	ctx := t.Context()
	second, err := f.svc.AdminCreateUser(ctx, "other-admin@example.test", linkUserPassword, "Other", usermodels.RoleAdmin)
	require.NoError(t, err)
	_, err = f.svc.AdminCreateUser(ctx, "password-only@example.test", linkUserPassword, "Local", usermodels.RoleAdmin)
	require.NoError(t, err)
	recordRecoveryEvidence(t, conn, f, f.user.ID)
	recordRecoveryEvidence(t, conn, f, second.ID)
	storeRestrictedMode(t, conn)

	start := make(chan struct{})
	results := make(chan error, 2)
	for _, id := range []string{f.user.ID, second.ID} {
		go func() {
			<-start
			_, err := f.svc.AdminSetRoleStatus(ctx, id, "", usermodels.StatusDisabled)
			results <- err
		}()
	}
	close(start)
	first, other := <-results, <-results
	if first != nil {
		first, other = other, first
	}
	require.NoError(t, first)
	require.ErrorIs(t, other, ErrLastSSORecovery)
}

func recordRecoveryEvidence(t *testing.T, conn *sqlx.DB, f *linkReplacementFixture, userID string) {
	t.Helper()
	ctx := t.Context()
	key := store.SSOProviderKey{PluginID: localFixturePlugin, ProviderID: localFixtureProvider}
	policy, err := f.svc.store.GetSSOProviderPolicy(ctx, key)
	require.NoError(t, err)
	require.NoError(t, store.WithAuthMutation(ctx, conn, func(tx *sqlx.Tx) error {
		identity := store.SSOIdentity{UserID: userID, PluginID: key.PluginID, ProviderID: key.ProviderID,
			Issuer: policy.Issuer, Subject: userID}
		if err := identity.Insert(ctx, tx); err != nil {
			return err
		}
		return store.RecordSSOLogin(ctx, tx, key, userID, policy.Fence)
	}))
}

func TestSSOLocalLoginRestrictionAndProviderLoss(t *testing.T) {
	conn := openBrowserFixtureSQLite(t)
	f := newLinkReplacementFixture(t, conn)
	ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: f.user.ID, Role: authn.RoleAdmin})
	f.svc.SetSSOAdapterAvailability(func(key store.SSOProviderKey, revision string) bool {
		return key.PluginID == localFixturePlugin && key.ProviderID == localFixtureProvider && revision == localFixtureRevision
	})
	require.ErrorIs(t, f.svc.SaveLocalLogin(ctx, LocalLoginNone), ErrLocalLoginEvidence)
	f.svc.cfg.Auth.LocalLoginOverride = locallyForcedMode
	require.ErrorIs(t, f.svc.ValidateLocalLoginOverride(ctx, nil), ErrLocalLoginEvidence)
	require.ErrorIs(t, f.svc.SaveLocalLogin(ctx, LocalLoginAll), ErrLocalLoginForced)
	recordRecoveryEvidence(t, conn, f, f.user.ID)
	require.NoError(t, f.svc.ValidateLocalLoginOverride(ctx, nil))
	f.svc.cfg.Auth.LocalLoginOverride = ""
	require.NoError(t, f.svc.SaveLocalLogin(ctx, LocalLoginNone))
	_, _, err := f.svc.Login(ctx, linkUserEmail, linkUserPassword, "", "")
	require.ErrorIs(t, err, ErrLocalLoginDisabled)
	require.ErrorIs(t, f.svc.PrepareSSOPluginLoss(ctx, localFixturePlugin, true), ErrSSOProviderLossMode)

	f.svc.SetSSOAdapterAvailability(nil)
	settings, err := f.svc.LocalLogin(ctx)
	require.NoError(t, err)
	require.Equal(t, LocalLoginSettings{Value: LocalLoginNone, Effective: LocalLoginAdmins}, settings)
	f.svc.cfg.Auth.LocalLoginOverride = locallyForcedMode
	require.NoError(t, f.svc.ValidateLocalLoginOverride(ctx, nil))
	f.svc.cfg.Auth.LocalLoginOverride = ""
	_, _, err = f.svc.Login(ctx, linkUserEmail, linkUserPassword, "", "")
	require.NoError(t, err)
	require.NoError(t, f.svc.SaveLocalLogin(ctx, LocalLoginAll))
	require.ErrorIs(t, f.svc.PrepareSSOPluginLoss(ctx, localFixturePlugin, false), ErrSSOProviderLossConfirmation)
	require.NoError(t, f.svc.PrepareSSOPluginLoss(ctx, localFixturePlugin, true))
	policy, err := f.svc.store.GetSSOProviderPolicy(ctx, store.SSOProviderKey{PluginID: localFixturePlugin, ProviderID: localFixtureProvider})
	require.NoError(t, err)
	require.False(t, policy.Enabled)
}

func TestSSOLocalLoginRoleMatrix(t *testing.T) {
	for _, tc := range []struct {
		role             string
		operator, admins bool
	}{
		{role: usermodels.RoleGuest},
		{role: usermodels.RoleMember},
		{role: usermodels.RoleAdmin, admins: true},
		{role: usermodels.RoleMember, operator: true, admins: true},
	} {
		require.True(t, LocalLoginAll.permits(tc.role, tc.operator))
		require.Equal(t, tc.admins, LocalLoginAdmins.permits(tc.role, tc.operator))
		require.False(t, LocalLoginNone.permits(tc.role, tc.operator))
	}
}

func TestSSOLocalLoginTenantAdminDoesNotCount(t *testing.T) {
	conn := openBrowserFixtureSQLite(t)
	f := newLinkReplacementFixture(t, conn)
	ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: f.user.ID, OrgID: "operator-org", Role: authn.RoleAdmin})
	f.svc.cfg.Features.MultiTenancy = true
	f.svc.tenantGuard = func(_ context.Context, _ *sqlx.Tx, id string) (bool, error) { return id == "operator-org", nil }
	f.svc.SetSSOAdapterAvailability(func(store.SSOProviderKey, string) bool { return true })
	_, err := conn.ExecContext(ctx, `UPDATE users SET org_id = 'operator-org' WHERE id = ?`, f.user.ID)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, `UPDATE auth_sso_provider_policies SET org_id = 'operator-org'`)
	require.NoError(t, err)
	recordRecoveryEvidence(t, conn, f, f.user.ID)
	require.ErrorIs(t, f.svc.SaveLocalLogin(ctx, LocalLoginAdmins), ErrUserScope)
	f.svc.cfg.Auth.LocalLoginOverride = locallyForcedMode
	require.ErrorIs(t, f.svc.ValidateLocalLoginOverride(ctx, nil), ErrLocalLoginEvidence)
}
