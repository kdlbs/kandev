package sqlite

import (
	"slices"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceAppsCreateVersionAndInheritedPreferences(t *testing.T) {
	check := func(t *testing.T, repo *Repository) {
		t.Helper()
		ctx := t.Context()
		inherited := &models.WorkspaceAppPreferences{
			Enabled: map[string]bool{"kanban": false, "future": true},
			Home:    "future",
		}
		workspace := &models.Workspace{Name: "Inherited", AppPreferences: inherited}
		require.NoError(t, repo.CreateWorkspace(ctx, workspace))
		require.Equal(t, workspace.UpdatedAt.Truncate(time.Microsecond), workspace.UpdatedAt)
		readback, err := repo.GetWorkspace(ctx, workspace.ID)
		require.NoError(t, err)
		require.Equal(t, workspace.UpdatedAt, readback.UpdatedAt)
		require.Equal(t, inherited, readback.AppPreferences)
		enabled := &models.WorkspaceAppPreferences{Enabled: map[string]bool{"kanban": true}}
		saved, err := repo.UpdateWorkspaceFields(ctx, workspace.ID, models.WorkspaceFieldUpdate{
			AppPreferences: enabled,
		}, &workspace.UpdatedAt)
		require.NoError(t, err)
		require.Equal(t, enabled, saved.AppPreferences)
	}
	t.Run("sqlite", func(t *testing.T) { check(t, newRepoForHealTests(t)) })
	t.Run("postgres", func(t *testing.T) { check(t, openPostgresRepo(t)) })
}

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
	index := slices.IndexFunc(items, func(item *models.Workspace) bool { return item.ID == ws.ID })
	require.GreaterOrEqual(t, index, 0)
	require.Equal(t, updated.AppPreferences, items[index].AppPreferences)
	require.NoError(t, repo.db.GetContext(ctx, &raw, "SELECT app_preferences FROM workspaces WHERE id = 'apps'"))
	require.Equal(t, &value, raw)
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind("UPDATE workspaces SET app_preferences = ? WHERE id = 'apps'"), `{"enabled":{"kanban":null}}`)
	require.NoError(t, err)
	malformed, err := repo.GetWorkspace(ctx, ws.ID)
	require.NoError(t, err)
	require.Nil(t, malformed.AppPreferences)
}

func TestWorkspaceAppsDisabledKeepsSavedSwitches(t *testing.T) {
	check := func(t *testing.T, repo *Repository) {
		t.Helper()
		ctx := t.Context()
		saved := &models.WorkspaceAppPreferences{
			Enabled: map[string]bool{models.KanbanAppID: false, models.OfficeAppID: false},
		}
		workspace := &models.Workspace{Name: "Saved", AppPreferences: saved}
		require.NoError(t, repo.CreateWorkspace(ctx, workspace))

		require.NoError(t, repo.ConfigureWorkspaceApps(ctx, false))
		name := "Renamed"
		_, err := repo.UpdateWorkspaceFields(ctx, workspace.ID, models.WorkspaceFieldUpdate{Name: &name}, nil)
		require.NoError(t, err)
		hidden, err := repo.GetWorkspace(ctx, workspace.ID)
		require.NoError(t, err)
		require.Nil(t, hidden.AppPreferences)
		app, err := repo.OfficeApp(ctx, workspace.ID)
		require.NoError(t, err)
		require.False(t, app.Off)
		off, err := repo.OfficeOffWorkspaceIDs(ctx)
		require.NoError(t, err)
		require.Empty(t, off)

		require.NoError(t, repo.ConfigureWorkspaceApps(ctx, true))
		restored, err := repo.GetWorkspace(ctx, workspace.ID)
		require.NoError(t, err)
		require.Equal(t, name, restored.Name)
		require.Equal(t, saved, restored.AppPreferences)
	}
	t.Run("sqlite", func(t *testing.T) { check(t, newRepoForHealTests(t)) })
	t.Run("postgres", func(t *testing.T) { check(t, openPostgresRepo(t)) })
}
