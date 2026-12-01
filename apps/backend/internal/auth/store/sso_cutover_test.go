package store

import (
	"errors"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/testutil"
)

func TestSQLiteSSOCutoverStore(t *testing.T) {
	t.Run("InitializedDatabase", func(t *testing.T) { testSSOCutoverStore(t, newTestStore(t), true) })
	t.Run("FreshDatabase", func(t *testing.T) { testSSOCutoverStore(t, newTestStore(t), false) })
	t.Run("AmbiguousLegacyState", func(t *testing.T) { testAmbiguousLegacyCutover(t, newTestStore(t)) })
}

func TestPostgresSSOCutoverStore(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	for _, tc := range []struct {
		name        string
		initialized bool
	}{{"InitializedDatabase", true}, {"FreshDatabase", false}} {
		t.Run(tc.name, func(t *testing.T) {
			database := testutil.OpenIsolatedPostgres(t, dsn)
			s, err := New(database, database)
			require.NoError(t, err)
			testSSOCutoverStore(t, s, tc.initialized)
		})
	}
	t.Run("AmbiguousLegacyState", func(t *testing.T) {
		database := testutil.OpenIsolatedPostgres(t, dsn)
		s, err := New(database, database)
		require.NoError(t, err)
		testAmbiguousLegacyCutover(t, s)
	})
}

func testSSOCutoverStore(t *testing.T, s *Store, initialized bool) {
	t.Helper()
	ctx := t.Context()
	const account = "default-user"
	if initialized {
		identity := &LoginIdentity{UserID: account, Provider: ProviderLocal, Subject: account, PasswordHash: "test-hash"}
		require.NoError(t, s.CreateIdentity(ctx, identity))
	}
	legacy := &LoginIdentity{UserID: account, Provider: "legacy-oidc", Subject: "known-subject"}
	require.NoError(t, s.CreateIdentity(ctx, legacy))
	token := &APIToken{UserID: account, Name: "retained", Prefix: "test", TokenHash: "original-api-token"}
	require.NoError(t, s.CreateAPIToken(ctx, token))
	now := time.Now().UTC()
	old := &Session{UserID: account, TokenHash: "without-provenance", ExpiresAt: now.Add(time.Hour)}
	require.NoError(t, s.CreateSession(ctx, old))
	owner := "browser-owner"
	lease, err := s.IssueBrowserLease(ctx, owner, now)
	require.NoError(t, err)
	_, err = s.ConfirmBrowserLease(ctx, owner, lease, now)
	require.NoError(t, err)
	kept, err := s.CommitBrowserCredential(ctx, owner, 0, "", &Session{UserID: account, TokenHash: "with-provenance",
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour)}, "provenance-slot", func() time.Time { return now }, nil)
	require.NoError(t, err)

	complete, err := s.SetupCompleted(ctx)
	require.NoError(t, err)
	require.False(t, complete)
	committed, err := ssoCutoverMarker(ctx, s.ro)
	require.NoError(t, err)
	require.False(t, committed)

	injected := errors.New("test: refuse first cutover commit")
	err = s.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		require.NoError(t, applySSOV2Cutover(ctx, tx, account))
		visible, err := ssoCutoverMarker(ctx, tx)
		require.NoError(t, err)
		require.True(t, visible)
		var remaining bool
		require.NoError(t, tx.GetContext(ctx, &remaining, tx.Rebind(`SELECT EXISTS (SELECT 1 FROM auth_sessions WHERE id = ?)`), old.ID))
		require.False(t, remaining)
		return injected
	})
	require.ErrorIs(t, err, injected)
	committed, err = ssoCutoverMarker(ctx, s.ro)
	require.NoError(t, err)
	require.False(t, committed)
	_, err = s.GetSessionByTokenHash(ctx, old.TokenHash)
	require.NoError(t, err)
	complete, err = s.SetupCompleted(ctx)
	require.NoError(t, err)
	require.False(t, complete)

	require.NoError(t, s.CommitSSOV2Cutover(ctx, account))
	complete, err = s.SetupCompleted(ctx)
	require.NoError(t, err)
	require.Equal(t, initialized, complete)
	committed, err = ssoCutoverMarker(ctx, s.ro)
	require.NoError(t, err)
	require.True(t, committed)
	_, err = s.GetSessionByTokenHash(ctx, old.TokenHash)
	require.ErrorIs(t, err, ErrNotFound)
	found, err := s.GetSessionByTokenHash(ctx, kept.TokenHash)
	require.NoError(t, err)
	require.Equal(t, kept.SessionID, found.ID)
	_, err = s.GetAPITokenByHash(ctx, token.TokenHash)
	require.NoError(t, err)
	_, err = s.GetIdentityByProviderSubject(ctx, legacy.Provider, legacy.Subject)
	require.NoError(t, err)

	postCutover := &Session{UserID: account, TokenHash: "post-marker-session", ExpiresAt: now.Add(time.Hour)}
	require.NoError(t, s.CreateSession(ctx, postCutover))
	reopened, err := New(s.db, s.ro)
	require.NoError(t, err)
	require.NoError(t, reopened.CommitSSOV2Cutover(ctx, account))
	_, err = reopened.GetSessionByTokenHash(ctx, postCutover.TokenHash)
	require.NoError(t, err, "restarting after the marker must not repeat the purge")
}

func testAmbiguousLegacyCutover(t *testing.T, s *Store) {
	t.Helper()
	ctx := t.Context()
	identity := &LoginIdentity{UserID: "different-user", Provider: ProviderLocal, Subject: "other@example.test", PasswordHash: "test-hash"}
	require.NoError(t, s.CreateIdentity(ctx, identity))
	legacy := &Session{UserID: identity.UserID, TokenHash: "ambiguous-session", ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, s.CreateSession(ctx, legacy))
	require.Error(t, s.CommitSSOV2Cutover(ctx, "default-user"))
	committed, err := ssoCutoverMarker(ctx, s.ro)
	require.NoError(t, err)
	require.False(t, committed)
	_, err = s.GetSessionByTokenHash(ctx, legacy.TokenHash)
	require.NoError(t, err)
}
