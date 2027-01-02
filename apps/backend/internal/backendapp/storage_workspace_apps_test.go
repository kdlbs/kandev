package backendapp

import (
	"os"
	"sync"
	"testing"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestProvideRepositoriesGatesWorkspaceAppSchema(t *testing.T) {
	const feature = "features.workbench"
	const env = "KANDEV_FEATURES_WORKBENCH"
	t.Setenv(env, "")
	require.NoError(t, os.Unsetenv(env))
	ctx := t.Context()
	home := t.TempDir()
	boot := func() (*db.Pool, *Repositories, func()) {
		t.Helper()
		cfg := &config.Config{HomeDir: home, Database: config.DatabaseConfig{Driver: "sqlite"}}
		pool, repos, cleanups, err := provideRepositories(ctx, cfg, newTestLogger(), "test")
		require.NoError(t, err)
		closeBoot := sync.OnceFunc(func() {
			for i := len(cleanups) - 1; i >= 0; i-- {
				if cleanups[i] != nil {
					require.NoError(t, cleanups[i]())
				}
			}
		})
		t.Cleanup(closeBoot)
		return pool, repos, closeBoot
	}

	pool, repos, closeBoot := boot()
	hasColumn, err := db.ColumnExistsContext(ctx, pool.Reader(), "workspaces", "app_preferences")
	require.NoError(t, err)
	require.False(t, hasColumn, "default boot created the Workbench column")
	workspace := &models.Workspace{ID: "existing", Name: "Existing workspace"}
	require.NoError(t, repos.Task.CreateWorkspace(ctx, workspace))
	name := "Renamed workspace"
	renamed, err := repos.Task.UpdateWorkspaceFields(ctx, workspace.ID, models.WorkspaceFieldUpdate{Name: &name}, &workspace.UpdatedAt)
	require.NoError(t, err)
	require.Equal(t, name, renamed.Name)
	require.Nil(t, renamed.AppPreferences)
	require.NoError(t, repos.RuntimeFlags.SetOverride(ctx, feature, true))
	closeBoot()

	_, repos, closeBoot = boot()
	preferences := &models.WorkspaceAppPreferences{Enabled: map[string]bool{models.OfficeAppID: false}}
	saved, err := repos.Task.UpdateWorkspaceFields(ctx, workspace.ID, models.WorkspaceFieldUpdate{
		AppPreferences: preferences,
	}, &renamed.UpdatedAt)
	require.NoError(t, err)
	require.Equal(t, name, saved.Name)
	require.Equal(t, preferences, saved.AppPreferences)
	require.NoError(t, repos.RuntimeFlags.SetOverride(ctx, feature, false))
	closeBoot()

	_, repos, closeBoot = boot()
	hidden, err := repos.Task.GetWorkspace(ctx, workspace.ID)
	require.NoError(t, err)
	require.Equal(t, name, hidden.Name)
	require.Nil(t, hidden.AppPreferences)
	require.NoError(t, repos.RuntimeFlags.SetOverride(ctx, feature, true))
	closeBoot()

	_, repos, _ = boot()
	restored, err := repos.Task.GetWorkspace(ctx, workspace.ID)
	require.NoError(t, err)
	require.Equal(t, preferences, restored.AppPreferences)
}
