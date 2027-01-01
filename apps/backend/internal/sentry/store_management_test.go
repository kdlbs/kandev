package sentry

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestTeamManagedSchemaUpgradeAndReplay(t *testing.T) {
	store := newTestStore(t)
	ctx := t.Context()

	require.NoError(t, store.CreateInstance(ctx, &SentryConfig{ID: "legacy", WorkspaceID: "workspace", Name: "Legacy", AuthMethod: AuthMethodAuthToken, URL: DefaultSentryURL}))
	before, err := store.GetInstance(ctx, "legacy")
	require.NoError(t, err)
	_, err = store.db.Exec("ALTER TABLE sentry_configs DROP COLUMN team_managed")
	require.NoError(t, err)
	store, err = NewStore(store.db, store.ro)
	require.NoError(t, err)
	protected, err := store.GetInstance(ctx, "legacy")
	require.NoError(t, err)
	require.False(t, protected.TeamManaged)
	require.Equal(t, before.CreatedAt, protected.CreatedAt)
	require.Equal(t, before.UpdatedAt, protected.UpdatedAt)
	_, err = store.db.Exec("UPDATE sentry_configs SET team_managed = TRUE")
	require.NoError(t, err)
	store, err = NewStore(store.db, store.ro)
	require.NoError(t, err)
	team, err := store.GetInstance(ctx, "legacy")
	require.NoError(t, err)
	require.True(t, team.TeamManaged)
	require.Equal(t, before.CreatedAt, team.CreatedAt)
	require.Equal(t, before.UpdatedAt, team.UpdatedAt)
}
