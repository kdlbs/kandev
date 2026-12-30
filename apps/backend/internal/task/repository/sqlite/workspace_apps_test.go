package sqlite

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-UI-WORKSPACE-APPS-001.1
func TestWorkspaceAppsLegacyAndStoredValues(t *testing.T) {
	repo := newRepoForHealTests(t)
	ctx := t.Context()
	ws := &models.Workspace{ID: "apps", Name: "Apps"}
	require.NoError(t, repo.CreateWorkspace(ctx, ws))
	var raw *string
	require.NoError(t, repo.db.GetContext(ctx, &raw, "SELECT app_preferences FROM workspaces WHERE id = 'apps'"))
	require.Nil(t, raw)

	value := `{"enabled":{"kanban":false,"future":true},"home":"future"}`
	_, err := repo.db.ExecContext(ctx, "UPDATE workspaces SET app_preferences = ? WHERE id = 'apps'", value)
	require.NoError(t, err)
	name := "Renamed"
	_, err = repo.UpdateWorkspaceFields(ctx, ws.ID, models.WorkspaceFieldUpdate{Name: &name}, nil)
	require.NoError(t, err)
	require.NoError(t, repo.db.GetContext(ctx, &raw, "SELECT app_preferences FROM workspaces WHERE id = 'apps'"))
	require.Equal(t, &value, raw)
}
