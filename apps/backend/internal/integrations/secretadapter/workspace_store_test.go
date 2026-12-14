package secretadapter

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/stretchr/testify/require"
)

func encryptedAdapterStore(t *testing.T) (secrets.SecretStore, *sqlx.DB) {
	t.Helper()
	conn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "secrets.db"))
	require.NoError(t, err)
	database := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	store, cleanup, err := secrets.Provide(database, database, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	return store, database
}

func TestWorkspaceIntegrationCredentialsUseServiceOwnership(t *testing.T) {
	for _, id := range []string{"jira:ws:token", "jira:ws:oauth_access_token", "jira:ws:oauth_refresh_token", "linear:ws:token", "sentry:instance:instance-id:token", "sentry:ws:token", "gitlab:ws:token", "github:workspace:ws:pat", "github:workspace:ws:host:ghe.example:8443:pat"} {
		t.Run(id, func(t *testing.T) {
			raw, database := encryptedAdapterStore(t)
			adapter := New(raw)
			alice := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
			bob := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob"})
			require.NoError(t, adapter.Set(alice, id, "connection", "alice-value"))
			value, err := adapter.Reveal(bob, id)
			require.NoError(t, err)
			require.Equal(t, "alice-value", value)
			require.NoError(t, adapter.Set(bob, id, "connection", "bob-value"))
			value, err = adapter.Reveal(alice, id)
			require.NoError(t, err)
			require.Equal(t, "bob-value", value)
			var owner string
			require.NoError(t, database.Get(&owner, `SELECT user_id FROM secrets WHERE id = ?`, id))
			require.Empty(t, owner)
			visible := secrets.NewUserVisibleStore(raw)
			_, err = visible.Reveal(alice, id)
			require.ErrorIs(t, err, secrets.ErrNotFound)
			items, err := visible.List(bob)
			require.NoError(t, err)
			require.Empty(t, items)
			require.NoError(t, adapter.Delete(bob, id))
			exists, err := adapter.Exists(alice, id)
			require.NoError(t, err)
			require.False(t, exists)
			identity, _ := authn.IdentityFromContext(alice)
			require.Equal(t, "alice", identity.UserID)
			require.False(t, identity.Synthetic)
		})
	}
}

func TestWorkspaceAdapterReadsExistingUserScopedRowsWithoutRekey(t *testing.T) {
	raw, database := encryptedAdapterStore(t)
	adapter := New(raw)
	alice := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	bob := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob"})
	id := "linear:legacy:token"
	require.NoError(t, raw.Create(alice, &secrets.SecretWithValue{Secret: secrets.Secret{ID: id, Name: "legacy"}, Value: "legacy-value"}))
	_, err := database.Exec(`UPDATE secrets SET user_id = 'alice' WHERE id = ?`, id)
	require.NoError(t, err)
	value, err := adapter.Reveal(bob, id)
	require.NoError(t, err)
	require.Equal(t, "legacy-value", value)
	require.NoError(t, adapter.Set(bob, id, "legacy", "rotated"))
	metadata, err := raw.Get(alice, id)
	require.NoError(t, err)
	require.Equal(t, "alice", metadata.OwnerUserID)
	require.NoError(t, adapter.Delete(bob, id))
}

func TestWorkspaceAdapterLeavesPersonalKeysScoped(t *testing.T) {
	raw, _ := encryptedAdapterStore(t)
	adapter := New(raw)
	alice := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	bob := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob"})
	for _, id := range []string{"personal-token", "jira:personal:notes", "github:user:ws:alice:access", "github:user:ws:alice:host:ghe.example:refresh"} {
		require.NoError(t, adapter.Set(alice, id, "personal", "alice-value"))
		_, err := adapter.Reveal(bob, id)
		require.ErrorIs(t, err, secrets.ErrNotFound)
		exists, err := adapter.Exists(bob, id)
		require.NoError(t, err)
		require.False(t, exists)
		require.Error(t, adapter.Set(bob, id, "personal", "bob-value"))
		require.ErrorIs(t, adapter.Delete(bob, id), secrets.ErrNotFound)
		value, err := adapter.Reveal(alice, id)
		require.NoError(t, err)
		require.Equal(t, "alice-value", value)
	}
}

func TestWorkspaceAdapterPreservesRequestCancellation(t *testing.T) {
	raw, _ := encryptedAdapterStore(t)
	ctx, cancel := context.WithCancel(authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"}))
	cancel()
	require.ErrorIs(t, New(raw).Set(ctx, "linear:ws:token", "connection", "value"), context.Canceled)
}
