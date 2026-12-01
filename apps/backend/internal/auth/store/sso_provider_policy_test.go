package store

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/testutil"
)

func TestSQLiteSSOPolicyRepin(t *testing.T) {
	verifySSOPolicyRepin(t, newTestStore(t))
}

func TestPostgresSSOPolicyRepin(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	s, err := New(database, database)
	require.NoError(t, err)
	verifySSOPolicyRepin(t, s)
}

func verifySSOPolicyRepin(t *testing.T, s *Store) {
	t.Helper()
	ctx := t.Context()
	initial := SSOProviderPolicy{
		SSOProviderKey:  SSOProviderKey{PluginID: "fixture-one", ProviderID: "oidc"},
		SSOProviderPins: SSOProviderPins{Issuer: "https://idp.example.test", Endpoint: "https://idp.example.test/old"},
		Enabled:         true, AdapterRevision: "installed-a", DefaultRole: "member",
	}
	approved, err := s.SaveSSOProviderPolicy(ctx, initial)
	require.NoError(t, err)
	neighbors := []SSOProviderKey{{PluginID: approved.PluginID, ProviderID: "other"}, {PluginID: "fixture-two", ProviderID: approved.ProviderID}}
	const subject = "fixture-account"
	for _, key := range append([]SSOProviderKey{approved.SSOProviderKey}, neighbors...) {
		link := SSOIdentity{UserID: key.PluginID + "/" + key.ProviderID, PluginID: key.PluginID, ProviderID: key.ProviderID,
			Issuer: approved.Issuer, Subject: subject, CreatedAt: time.Now().UTC()}
		require.NoError(t, link.Insert(ctx, s.db))
	}
	legacy := &LoginIdentity{UserID: "v1-account", Provider: "fixture-one/oidc", Subject: subject}
	require.NoError(t, s.CreateIdentity(ctx, legacy))

	replacement := approved.SSOProviderPins
	replacement.Endpoint = "https://idp.example.test/replacement"
	ordinary := approved
	ordinary.Endpoint = replacement.Endpoint
	_, err = s.SaveSSOProviderPolicy(ctx, ordinary)
	require.ErrorIs(t, err, ErrSSOPinnedPair)
	_, err = s.RepinSSOProvider(ctx, approved.SSOProviderKey, approved.Revision, replacement, false)
	require.ErrorIs(t, err, ErrSSORepinConfirmation)
	_, err = s.RepinSSOProvider(ctx, approved.SSOProviderKey, approved.Revision+1, replacement, true)
	require.ErrorIs(t, err, ErrSSOPolicyRevision)

	t.Run("RollbackAfterLinkDeletionAndAllWrites", func(t *testing.T) {
		tx, err := s.db.BeginTxx(t.Context(), nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = tx.Rollback() })
		repinned, err := repinSSOProvider(t.Context(), tx, approved.SSOProviderKey, approved.Revision, replacement)
		require.NoError(t, err)
		assertSSOPolicyRepin(t, tx, approved, repinned, replacement, subject)
		require.NoError(t, tx.Rollback())
		original, err := s.GetSSOProviderPolicy(t.Context(), approved.SSOProviderKey)
		require.NoError(t, err)
		require.Equal(t, approved, original)
		_, err = s.LookupSSOIdentity(t.Context(), approved.PluginID, approved.ProviderID, subject)
		require.NoError(t, err)
	})

	repinned, err := s.RepinSSOProvider(ctx, approved.SSOProviderKey, approved.Revision, replacement, true)
	require.NoError(t, err)
	assertSSOPolicyRepin(t, s.ro, approved, repinned, replacement, subject)
	for _, key := range neighbors {
		_, err := s.LookupSSOIdentity(ctx, key.PluginID, key.ProviderID, subject)
		require.NoError(t, err)
	}
	retained, err := s.GetIdentityByProviderSubject(ctx, legacy.Provider, legacy.Subject)
	require.NoError(t, err)
	require.Equal(t, legacy.ID, retained.ID)
	found, err := s.GetSSOProviderPolicy(ctx, approved.SSOProviderKey)
	require.NoError(t, err)
	require.Equal(t, repinned, found)
}

func assertSSOPolicyRepin(t *testing.T, tx sqlx.ExtContext, prev, next SSOProviderPolicy, pins SSOProviderPins, subject string) {
	t.Helper()
	require.Equal(t, pins, next.SSOProviderPins)
	require.Equal(t, prev.Revision+1, next.Revision)
	require.Equal(t, prev.Fence+1, next.Fence)
	_, err := GetSSOIdentity(t.Context(), tx, prev.PluginID, prev.ProviderID, subject)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestSSOPolicyFencesSecurityChangesButNotLabelOrDisable(t *testing.T) {
	s := newTestStore(t)
	ctx := t.Context()
	approved, err := s.SaveSSOProviderPolicy(ctx, SSOProviderPolicy{
		SSOProviderKey:  SSOProviderKey{PluginID: "fixture", ProviderID: "oidc"},
		SSOProviderPins: SSOProviderPins{Issuer: "https://idp.example.test", Endpoint: "https://idp.example.test/authorize"},
		Enabled:         true, DefaultRole: "member", AdapterRevision: "installed-a",
	})
	require.NoError(t, err)
	changed := approved
	changed.Label = "Company sign-in"
	changed.Enabled = false
	changed, err = s.SaveSSOProviderPolicy(ctx, changed)
	require.NoError(t, err)
	require.Equal(t, approved.Fence, changed.Fence)
	require.Equal(t, approved.Revision+1, changed.Revision)
	tx, err := s.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	require.ErrorIs(t, LockSSOProviderFence(ctx, tx, approved), ErrSSOPolicyDisabled)
	require.NoError(t, tx.Rollback())
	changed.Enabled = true
	reenabled, err := s.SaveSSOProviderPolicy(ctx, changed)
	require.NoError(t, err)
	require.Equal(t, approved.Fence+1, reenabled.Fence)
	reenabled.AdapterRevision = "installed-b"
	replaced, err := s.SaveSSOProviderPolicy(ctx, reenabled)
	require.NoError(t, err)
	require.Equal(t, approved.Fence+2, replaced.Fence)
	verify := func(expect SSOProviderPolicy) error {
		tx, err := s.db.BeginTxx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		return LockSSOProviderFence(ctx, tx, expect)
	}
	require.ErrorIs(t, verify(approved), ErrSSOPolicyFence)
	require.NoError(t, verify(replaced))
}
