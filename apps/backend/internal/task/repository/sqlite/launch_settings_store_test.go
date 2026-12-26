package sqlite_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func TestLaunchSettingsStoreStampsVersion(t *testing.T) {
	repo, database := newLaunchSettingsStoreRepo(t)
	ctx := context.Background()
	seed := models.SessionRuntimeConfig{
		Model:         "mock-smart",
		Mode:          "plan-mock",
		ConfigOptions: map[string]string{"effort": "high"},
	}
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID:    "task-launch-settings-versioned",
		Title: "Versioned launch settings",
		Metadata: map[string]interface{}{
			models.MetaKeyInitialSessionRuntimeConfig: seed,
		},
	}))
	values := map[string]interface{}{
		models.SessionMetaKeyRuntimeConfig:          seed,
		models.SessionMetaKeyRuntimeConfigOverrides: seed,
		models.SessionMetaKeyUserSessionSettings:    seed,
		models.SessionMetaKeyStartingConfigSeed:     seed,
		models.SessionMetaKeyOriginalEffectiveConfig: models.SessionOriginalEffectiveConfiguration{
			Model:         seed.Model,
			ConfigOptions: seed.ConfigOptions,
		},
	}
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:       "session-launch-settings-versioned",
		TaskID:   "task-launch-settings-versioned",
		Metadata: values,
	}))

	var taskJSON string
	require.NoError(t, database.GetContext(ctx, &taskJSON, `SELECT metadata FROM tasks WHERE id = ?`, "task-launch-settings-versioned"))
	var taskMetadata map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(taskJSON), &taskMetadata))
	require.JSONEq(t, `{"version":1,"model":"mock-smart","mode":"plan-mock","config_options":{"effort":"high"}}`, string(taskMetadata[models.MetaKeyInitialSessionRuntimeConfig]))

	var sessionJSON string
	require.NoError(t, database.GetContext(ctx, &sessionJSON, `SELECT metadata FROM task_sessions WHERE id = ?`, "session-launch-settings-versioned"))
	var sessionMetadata map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(sessionJSON), &sessionMetadata))
	for _, key := range []string{
		models.SessionMetaKeyRuntimeConfig,
		models.SessionMetaKeyRuntimeConfigOverrides,
		models.SessionMetaKeyUserSessionSettings,
		models.SessionMetaKeyStartingConfigSeed,
		models.SessionMetaKeyOriginalEffectiveConfig,
	} {
		var fields map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(sessionMetadata[key], &fields), key)
		require.JSONEq(t, "1", string(fields["version"]), key)
	}
}

func TestLaunchSettingsStoreUpdatesLegacyValueWithRawCAS(t *testing.T) {
	repo, database := newLaunchSettingsStoreRepo(t)
	ctx := context.Background()
	const sessionID = "session-launch-settings-legacy-cas"
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-launch-settings-legacy-cas", Title: "Legacy settings"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:     sessionID,
		TaskID: "task-launch-settings-legacy-cas",
		Metadata: map[string]interface{}{
			models.SessionMetaKeyRuntimeConfig:          json.RawMessage(`{"model":"mock-smart","config_options":{"effort":"medium"}}`),
			models.SessionMetaKeyRuntimeConfigOverrides: json.RawMessage(`{"model":"mock-smart","config_options":{"effort":"low"}}`),
		},
	}))

	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	updated, _, err := taskrepo.UpdateSessionRuntimeConfig(ctx, repo, session, func(config *models.SessionRuntimeConfig) {
		config.Mode = "plan-mock"
	})
	require.NoError(t, err)
	require.Equal(t, "plan-mock", updated.Mode)

	var sessionJSON string
	require.NoError(t, database.GetContext(ctx, &sessionJSON, `SELECT metadata FROM task_sessions WHERE id = ?`, sessionID))
	var metadata map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(sessionJSON), &metadata))
	var runtime map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(metadata[models.SessionMetaKeyRuntimeConfig], &runtime))
	require.JSONEq(t, "1", string(runtime["version"]))
	var overrides map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(metadata[models.SessionMetaKeyRuntimeConfigOverrides], &overrides))
	require.NotContains(t, overrides, "version")
}

func newLaunchSettingsStoreRepo(t *testing.T) (*tasksqlite.Repository, *sqlx.DB) {
	t.Helper()
	dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "launch-settings.db"))
	require.NoError(t, err)
	database := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	repo, err := tasksqlite.NewWithDB(database, database, nil)
	require.NoError(t, err)
	return repo, database
}
