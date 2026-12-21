package secrets

import (
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceIntegrationKeyClassifier(t *testing.T) {
	for _, id := range []string{"jira:ws:token", "jira:ws:oauth_access_token", "jira:ws:oauth_refresh_token", "linear:ws:token", "gitlab:ws:token", "sentry:instance:id:token", "sentry:ws:token", "github:workspace:ws:pat", "github:workspace:ws:host:ghe.example:8443:pat", "workflowsync:ws:git_credential", "promptsync:ws:git_credential"} {
		require.True(t, IsWorkspaceIntegrationID(id), id)
		require.True(t, IsInternalID(id), id)
	}
	for _, id := range []string{"personal", "jira:personal:notes", "jira::token", "linear:ws:token:extra", "sentry:instance::token", "github:user:ws:alice:access", "github:user:ws:alice:host:ghe.example:refresh", "github:workspace::pat", "github:workspace:ws:host::pat", "github:app:registration:private_key", "JIRA:ws:token", " jira:ws:token", "workflowsync::git_credential", "workflowsync:ws:other", "workflowsync:ws:git_credential:extra", "Workflowsync:ws:git_credential", "promptsync:git_credential", "promptsync::git_credential", "promptsync:ws:other", "promptsync:ws:git_credential:extra", "Promptsync:ws:git_credential"} {
		require.False(t, IsWorkspaceIntegrationID(id), id)
	}
}

func TestUserVisibleStoreRejectsWorkspaceIntegrationCredentials(t *testing.T) {
	raw := newTestSQLiteStore(t)
	alice := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	for _, id := range []string{"jira:ws:token", "linear:ws:token", "gitlab:ws:token", "sentry:instance:id:token", "github:workspace:ws:pat", "workflowsync:ws:git_credential", "promptsync:ws:git_credential"} {
		require.NoError(t, raw.Create(alice, &SecretWithValue{Secret: Secret{ID: id, Name: "integration"}, Value: "hidden"}))
		require.ErrorIs(t, ValidateGlobalReference(alice, raw, id), ErrNotFound)
		_, err := raw.GetForWorkspace(alice, id, "ws")
		require.ErrorIs(t, err, ErrNotFound)
		_, err = raw.GetBindableForWorkspace(alice, id, "ws")
		require.ErrorIs(t, err, ErrNotFound)
		_, err = raw.RevealGlobal(alice, id)
		require.ErrorIs(t, err, ErrNotFound)
		_, err = raw.RevealForWorkspace(alice, id, "ws")
		require.ErrorIs(t, err, ErrNotFound)
		visible := NewUserVisibleStore(raw)
		_, err = visible.Get(alice, id)
		require.ErrorIs(t, err, ErrNotFound)
		_, err = visible.Reveal(alice, id)
		require.ErrorIs(t, err, ErrNotFound)
		_, err = visible.(WorkspaceSecretBindingStore).GetBindableForWorkspace(alice, id, "ws")
		require.ErrorIs(t, err, ErrNotFound)
		items, err := visible.List(alice)
		require.NoError(t, err)
		require.Empty(t, items)
		choices, err := NewSecretStoreProvider(visible).ListAvailable(alice)
		require.NoError(t, err)
		require.Empty(t, choices)
		_, err = NewSecretStoreProvider(visible).GetCredential(alice, id)
		require.ErrorIs(t, err, ErrNotFound)
	}
}

func TestCopyIntegrationCredentialKeepsServiceOwnership(t *testing.T) {
	raw := newTestSQLiteStore(t)
	alice := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	bob := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob"})
	source, target := "linear:source:token", "linear:target:token"
	require.NoError(t, raw.Create(alice, &SecretWithValue{Secret: Secret{ID: source, Name: "source"}, Value: "secret"}))
	_, err := raw.db.Exec(`UPDATE secrets SET user_id = 'alice' WHERE id = ?`, source)
	require.NoError(t, err)
	tx, err := raw.db.BeginTxx(bob, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	require.NoError(t, raw.CopyCredentialTx(bob, tx, source, target))
	require.NoError(t, tx.Commit())
	value, err := raw.Reveal(alice, target)
	require.NoError(t, err)
	require.Equal(t, "secret", value)
	var owner string
	require.NoError(t, raw.db.Get(&owner, `SELECT user_id FROM secrets WHERE id = ?`, target))
	require.Empty(t, owner)
}

func TestPostgresWorkspaceIntegrationServiceOwnership(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	raw := newPGStore(t, database)
	alice := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	bob := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob"})
	id := "linear:workspace:token"
	require.NoError(t, raw.Create(alice, &SecretWithValue{Secret: Secret{ID: id, Name: "connection"}, Value: "first"}))
	metadata, err := raw.Get(bob, id)
	require.NoError(t, err)
	require.Empty(t, metadata.OwnerUserID)
	_, err = database.Exec(database.Rebind(`UPDATE secrets SET user_id = ? WHERE id = ?`), "alice", id)
	require.NoError(t, err)
	value := "rotated"
	require.NoError(t, raw.Update(bob, id, &UpdateSecretRequest{Value: &value}))
	got, err := raw.Reveal(bob, id)
	require.NoError(t, err)
	require.Equal(t, value, got)
	require.ErrorIs(t, ValidateGlobalReference(bob, raw, id), ErrNotFound)
	_, err = raw.RevealGlobal(bob, id)
	require.ErrorIs(t, err, ErrNotFound)
	tx, err := database.BeginTxx(bob, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	require.NoError(t, raw.CopyCredentialTx(bob, tx, id, "linear:target:token"))
	require.NoError(t, tx.Commit())
	require.NoError(t, raw.Delete(bob, id))
	require.NoError(t, raw.Create(alice, &SecretWithValue{Secret: Secret{ID: "personal", Name: "personal"}, Value: "private"}))
	_, err = raw.Reveal(bob, "personal")
	require.ErrorIs(t, err, ErrNotFound)
	require.ErrorIs(t, raw.Update(bob, "personal", &UpdateSecretRequest{Value: &value}), ErrNotFound)
	require.ErrorIs(t, raw.Delete(bob, "personal"), ErrNotFound)
}
