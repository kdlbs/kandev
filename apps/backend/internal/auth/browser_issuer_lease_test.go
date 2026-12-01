package auth

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/testutil"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestSQLiteSSOBrowserFullTTL(t *testing.T) {
	runBrowserFullTTL(t, openBrowserFixtureSQLite)
}

func TestPostgresSSOBrowserFullTTL(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	runBrowserFullTTL(t, func(t *testing.T) *sqlx.DB { return testutil.OpenIsolatedPostgres(t, dsn) })
}

type heldBrowserIssuer struct {
	commit           func() (*http.Cookie, error)
	retry            func(*http.Request) (*http.Cookie, error)
	assertNoMutation func()
}

func runBrowserFullTTL(t *testing.T, open func(*testing.T) *sqlx.DB) {
	t.Helper()
	for _, tc := range []struct {
		name        string
		initialized bool
		admit       func(*testing.T, *linkReplacementFixture, *http.Request) heldBrowserIssuer
	}{
		{"SSOLogin", true, holdSSOLeaseIssuer},
		{"PasswordLogin", true, holdPasswordLeaseIssuer},
		{"InviteAccept", true, holdInviteLeaseIssuer},
		{"PasswordSetup", false, holdPasswordSetupLeaseIssuer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := open(t)
			f := newBrowserFixture(t, conn, tc.initialized)
			before := f.request(t, "/")
			held := tc.admit(t, f, before)
			f.clock = f.clock.Add(store.BrowserLeaseMaxAge - f.svc.SessionTTL() - time.Minute)
			renewed, err := f.delivery.BeginBinding(before, f.secret)
			require.NoError(t, err)
			f.clock = f.clock.Add(2 * time.Minute)
			_, err = f.delivery.AdmitReadback(before, f.secret)
			require.ErrorIs(t, err, store.ErrBrowserLeaseRequired)
			refused, err := held.commit()
			require.Error(t, err)
			require.Nil(t, refused)
			held.assertNoMutation()
			var sessions int
			require.NoError(t, conn.Get(&sessions, `SELECT COUNT(*) FROM auth_sessions`))
			require.Zero(t, sessions)

			f.binding = renewed
			confirmed := f.request(t, "/")
			_, err = f.delivery.AdmitReadback(confirmed, f.secret)
			require.NoError(t, err)
			issued, err := held.retry(confirmed)
			require.NoError(t, err)
			require.NotNil(t, issued)
			require.Equal(t, f.clock.Add(f.svc.SessionTTL()), issued.Expires)
			issuedSession, err := f.svc.store.GetSessionByTokenHash(t.Context(), HashToken(issued.Value))
			require.NoError(t, err)
			require.Equal(t, f.svc.SessionTTL(), issuedSession.ExpiresAt.Sub(issuedSession.CreatedAt))
		})
	}
}

func holdSSOLeaseIssuer(t *testing.T, f *linkReplacementFixture, r *http.Request) heldBrowserIssuer {
	flow := NewSSOFlow(f.delivery, f.adapter)
	callback := f.callback(t, flow.Start(r, "fixture", "oidc", ""))
	commit := func(callback *http.Request) (*http.Cookie, error) {
		result := flow.Callback(callback, "fixture", "oidc")
		if result.Outcome != "" {
			return result.Cookie, result.Outcome
		}
		return result.Cookie, nil
	}
	return heldBrowserIssuer{
		commit: func() (*http.Cookie, error) {
			cookie, err := commit(callback)
			require.ErrorIs(t, err, SSOExpired)
			require.Equal(t, 1, f.adapter.callbacks)
			return cookie, err
		},
		retry: func(r *http.Request) (*http.Cookie, error) {
			return commit(f.callback(t, flow.Start(r, "fixture", "oidc", "")))
		},
		assertNoMutation: func() { f.assertNoLinkedSubject(t) },
	}
}

func holdPasswordLeaseIssuer(t *testing.T, f *linkReplacementFixture, r *http.Request) heldBrowserIssuer {
	admission, err := f.delivery.AdmitNavigation(r)
	require.NoError(t, err)
	user, credential, err := f.svc.verifyPasswordLogin(t.Context(), linkUserEmail, linkUserPassword, "")
	require.NoError(t, err)
	return heldBrowserIssuer{
		commit: func() (*http.Cookie, error) {
			cookie, err := f.delivery.Commit(r, admission, user.ID, "", "", f.svc.guardPasswordLogin(user, credential))
			require.ErrorIs(t, err, store.ErrBrowserLeaseRequired)
			return cookie, err
		},
		retry: func(r *http.Request) (*http.Cookie, error) {
			_, cookie, err := f.delivery.PasswordLogin(r, linkUserEmail, linkUserPassword, "")
			return cookie, err
		},
		assertNoMutation: func() {
			stored, err := f.svc.store.GetLocalIdentity(t.Context(), user.ID)
			require.NoError(t, err)
			require.Equal(t, stored.PasswordHash, credential.PasswordHash)
		},
	}
}

func holdInviteLeaseIssuer(t *testing.T, f *linkReplacementFixture, r *http.Request) heldBrowserIssuer {
	const email, password = "lease-invite@example.test", "lease-invite-password"
	_, token, err := f.svc.CreateInvite(t.Context(), f.user.ID, email, usermodels.RoleMember, 0)
	require.NoError(t, err)
	admission, err := f.delivery.AdmitNavigation(r)
	require.NoError(t, err)
	user, apply, err := f.svc.prepareInviteAcceptance(t.Context(), token, email, password, "Invite lease fixture")
	require.NoError(t, err)
	return heldBrowserIssuer{
		commit: func() (*http.Cookie, error) {
			cookie, err := f.delivery.Commit(r, admission, user.ID, "", "", apply)
			require.ErrorIs(t, err, store.ErrBrowserLeaseRequired)
			return cookie, err
		},
		retry: func(r *http.Request) (*http.Cookie, error) {
			_, cookie, err := f.delivery.AcceptInvite(r, token, email, password, "Invite lease fixture", "")
			return cookie, err
		},
		assertNoMutation: func() {
			invite, err := f.svc.InspectInvite(t.Context(), token)
			require.NoError(t, err)
			require.Nil(t, invite.UsedBy)
		},
	}
}

func holdPasswordSetupLeaseIssuer(t *testing.T, f *linkReplacementFixture, r *http.Request) heldBrowserIssuer {
	admission, err := f.delivery.AdmitNavigation(r)
	require.NoError(t, err)
	prepared, err := f.svc.preparePasswordSetup(linkUserEmail, linkUserPassword, "Setup lease fixture")
	require.NoError(t, err)
	return heldBrowserIssuer{
		commit: func() (*http.Cookie, error) {
			cookie, err := f.delivery.Commit(r, admission, userstore.DefaultUserID, "", "", func(ctx context.Context, tx *sqlx.Tx) error {
				return f.svc.writePasswordSetup(ctx, tx, prepared)
			})
			require.ErrorIs(t, err, store.ErrBrowserLeaseRequired)
			return cookie, err
		},
		retry: func(r *http.Request) (*http.Cookie, error) {
			_, cookie, err := f.delivery.PasswordSetup(r, linkUserEmail, linkUserPassword, "Setup lease fixture", "")
			return cookie, err
		},
		assertNoMutation: func() {
			setup, err := f.svc.store.SetupCompleted(t.Context())
			require.NoError(t, err)
			require.False(t, setup)
			_, err = f.svc.store.GetLocalIdentity(t.Context(), userstore.DefaultUserID)
			require.ErrorIs(t, err, store.ErrNotFound)
		},
	}
}
