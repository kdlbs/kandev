package sqlite

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-UI-WORKSPACE-APPS-001.1
func TestWorkspaceAppsLegacyAndStoredValues(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { assertWorkspaceAppsLegacyAndStoredValues(t, newRepoForHealTests(t)) })
	t.Run("postgres", func(t *testing.T) { assertWorkspaceAppsLegacyAndStoredValues(t, openPostgresRepo(t)) })
}

func assertWorkspaceAppsLegacyAndStoredValues(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := t.Context()
	ws := &models.Workspace{ID: "apps", Name: "Apps"}
	require.NoError(t, repo.CreateWorkspace(ctx, ws))
	_, err := repo.db.ExecContext(ctx, "ALTER TABLE workspaces DROP COLUMN app_preferences")
	require.NoError(t, err)
	require.NoError(t, repo.runMigrations(ctx))
	var raw *string
	require.NoError(t, repo.db.GetContext(ctx, &raw, "SELECT app_preferences FROM workspaces WHERE id = 'apps'"))
	require.Nil(t, raw)

	value := `{"enabled":{"kanban":false,"future":true},"home":"future"}`
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind("UPDATE workspaces SET app_preferences = ? WHERE id = 'apps'"), value)
	require.NoError(t, err)
	name := "Renamed"
	updated, err := repo.UpdateWorkspaceFields(ctx, ws.ID, models.WorkspaceFieldUpdate{Name: &name}, nil)
	require.NoError(t, err)
	require.Equal(t, "future", updated.AppPreferences.Home)
	require.Equal(t, map[string]bool{"kanban": false, "future": true}, updated.AppPreferences.Enabled)
	items, err := repo.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, updated.AppPreferences, items[0].AppPreferences)
	require.NoError(t, repo.db.GetContext(ctx, &raw, "SELECT app_preferences FROM workspaces WHERE id = 'apps'"))
	require.Equal(t, &value, raw)
}
