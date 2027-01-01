package github

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestTeamManagedSchemaUpgradeAndReplay(t *testing.T) {
	store := newTestStore(t)
	ctx := t.Context()
	seedConnectionWorkspaces(t, store, "legacy")

	require.NoError(t, store.UpsertWorkspaceConnection(ctx, &WorkspaceConnection{WorkspaceID: "legacy", Source: ConnectionSourcePAT, Login: "octocat", GitHubHost: defaultGitHubHost, Status: ConnectionStatusActive}))
	before, err := store.GetWorkspaceConnection(ctx, "legacy")
	require.NoError(t, err)
	_, err = store.db.Exec("ALTER TABLE github_workspace_connections DROP COLUMN team_managed")
	require.NoError(t, err)
	store, err = NewStore(store.db, store.ro)
	require.NoError(t, err)
	protected, err := store.GetWorkspaceConnection(ctx, "legacy")
	require.NoError(t, err)
	require.False(t, protected.TeamManaged)
	require.Equal(t, before.CreatedAt, protected.CreatedAt)
	require.Equal(t, before.UpdatedAt, protected.UpdatedAt)
	_, err = store.db.Exec("UPDATE github_workspace_connections SET team_managed = TRUE")
	require.NoError(t, err)
	store, err = NewStore(store.db, store.ro)
	require.NoError(t, err)
	team, err := store.GetWorkspaceConnection(ctx, "legacy")
	require.NoError(t, err)
	require.True(t, team.TeamManaged)
	require.Equal(t, before.CreatedAt, team.CreatedAt)
	require.Equal(t, before.UpdatedAt, team.UpdatedAt)
}
