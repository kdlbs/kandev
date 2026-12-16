package linear

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestTeamManagedSchemaUpgradeAndReplay(t *testing.T) {
	store := newTestStore(t)
	ctx := t.Context()

	require.NoError(t, store.UpsertConfigForWorkspace(ctx, "legacy", &LinearConfig{AuthMethod: AuthMethodAPIKey}))
	before, err := store.GetConfigForWorkspace(ctx, "legacy")
	require.NoError(t, err)
	_, err = store.db.Exec("ALTER TABLE linear_configs DROP COLUMN team_managed")
	require.NoError(t, err)
	store, err = NewStore(store.db, store.ro)
	require.NoError(t, err)
	protected, err := store.GetConfigForWorkspace(ctx, "legacy")
	require.NoError(t, err)
	require.False(t, protected.TeamManaged)
	require.Equal(t, before.CreatedAt, protected.CreatedAt)
	require.Equal(t, before.UpdatedAt, protected.UpdatedAt)
	_, err = store.db.Exec("UPDATE linear_configs SET team_managed = TRUE")
	require.NoError(t, err)
	store, err = NewStore(store.db, store.ro)
	require.NoError(t, err)
	team, err := store.GetConfigForWorkspace(ctx, "legacy")
	require.NoError(t, err)
	require.True(t, team.TeamManaged)
	require.Equal(t, before.CreatedAt, team.CreatedAt)
	require.Equal(t, before.UpdatedAt, team.UpdatedAt)
}
