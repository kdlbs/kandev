package store

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/testutil"
)

func TestSSOIdentityStorageSQLite(t *testing.T) {
	verifySSOIdentityStorage(t, newTestStore(t))
}

func TestSSOIdentityStoragePostgres(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	s, err := New(database, database)
	require.NoError(t, err)
	verifySSOIdentityStorage(t, s)
}

func verifySSOIdentityStorage(t *testing.T, s *Store) {
	t.Helper()
	ctx := t.Context()
	const (
		provider = "oidc"
		plugin   = "kandev-plugin-first"
		subject  = "identity-subject"
	)
	legacy := &LoginIdentity{UserID: "legacy-user", Provider: plugin + "/" + provider, Subject: subject}
	require.NoError(t, s.CreateIdentity(ctx, legacy))
	_, err := GetSSOIdentity(ctx, s.ro, plugin, provider, subject)
	require.ErrorIs(t, err, ErrNotFound)
	create := func(owner, adapter, providerID, sub string) error {
		return (&SSOIdentity{
			UserID: owner, PluginID: adapter, ProviderID: providerID,
			Issuer: "https://idp.example.test", Subject: sub, CreatedAt: time.Now().UTC(),
		}).Insert(ctx, s.db)
	}
	require.NoError(t, create("user-a", plugin, provider, subject))
	require.NoError(t, create("user-b", "kandev-plugin-second", provider, subject))
	require.NoError(t, create("user-c", plugin, "other", subject))
	require.Error(t, create("user-d", plugin, provider, subject))
	require.Error(t, create("user-a", plugin, provider, "other-subject"))
	identity, err := GetSSOIdentity(ctx, s.ro, plugin, provider, subject)
	require.NoError(t, err)
	require.Equal(t, "user-a", identity.UserID)
	err = DeleteSSOProviderIdentities(ctx, s.db, plugin, provider)
	require.NoError(t, err)
	_, err = GetSSOIdentity(ctx, s.ro, plugin, provider, subject)
	require.ErrorIs(t, err, ErrNotFound)
	identity, err = GetSSOIdentity(ctx, s.ro, plugin, "other", subject)
	require.NoError(t, err)
	require.Equal(t, "user-c", identity.UserID)
	got, err := s.GetIdentityByProviderSubject(ctx, legacy.Provider, legacy.Subject)
	require.NoError(t, err)
	require.Equal(t, legacy.ID, got.ID)
}
