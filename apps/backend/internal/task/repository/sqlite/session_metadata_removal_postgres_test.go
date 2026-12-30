package sqlite

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/common/sessioncatalog"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-SESSION-CATALOG-001.6
func TestRemovingACPModelStateKeepsProviderCatalogPostgres(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(database, database, nil)
	require.NoError(t, err)
	exerciseRemovingACPModelStateKeepsProviderCatalog(t, repo)
}

// A provider write committed while the removal waits on the session row is
// the record the removal keeps: it is read after the guarded row write locks
// the session, never from the caller's earlier snapshot.
// @covers AC-AGENTS-SESSION-CATALOG-001.6
func TestRemovingACPModelStateKeepsConcurrentProviderCatalogPostgres(t *testing.T) {
	ctx := context.Background()
	seeder, writer, holderDB := newTaskPostgresRepoPair(t)
	require.NoError(t, seeder.CreateTask(ctx, &models.Task{ID: "removal-race-task", Title: "Removal race"}))
	require.NoError(t, seeder.CreateTaskSession(ctx, &models.TaskSession{
		ID: "removal-race-session", TaskID: "removal-race-task", State: models.TaskSessionStateIdle,
		Metadata: map[string]any{models.SessionMetaKeyACPModelState: map[string]any{
			"current_model_id": "old-model", sessioncatalog.ProviderMetadataField: map[string]any{"revision": 7, "profile_id": "old-profile"},
		}},
	}))
	session, err := writer.GetTaskSession(ctx, "removal-race-session")
	require.NoError(t, err)
	writerPID := pgBackendPID(t, writer.db)
	holder, err := holderDB.BeginTxx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = holder.Rollback() })
	_, err = holder.ExecContext(ctx, `UPDATE task_sessions SET metadata = jsonb_set(jsonb_set(metadata::jsonb,
		'{acp_model_state,catalog_discovery,revision}', '8'), '{concurrent}', '"kept"')::text WHERE id = $1`, session.ID)
	require.NoError(t, err)

	type outcome struct {
		changed bool
		err     error
	}
	done := make(chan outcome, 1)
	go func() {
		changed, removeErr := writer.UpdateTaskSessionIfCurrentStateRemovingMetadataKeys(ctx, session, models.TaskSessionStateIdle,
			[]string{models.SessionMetaKeyACPModelState})
		done <- outcome{changed, removeErr}
	}()
	waitForWaitingLocks(t, holder, writerPID, 1, "metadata removal behind the provider write")
	require.NoError(t, holder.Commit())

	result := <-done
	require.NoError(t, result.err)
	require.True(t, result.changed)
	stored, err := seeder.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	require.Equal(t, "kept", stored.Metadata["concurrent"])
	require.Equal(t, map[string]any{sessioncatalog.ProviderMetadataField: map[string]any{"revision": float64(8), "profile_id": "old-profile"}},
		stored.Metadata[models.SessionMetaKeyACPModelState])
}

// @covers AC-AGENTS-SESSION-CATALOG-001.6
func TestSettingACPModelStateKeepsProviderCatalogPostgres(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(database, database, nil)
	require.NoError(t, err)
	exerciseSettingACPModelStateKeepsProviderCatalog(t, repo)
}

// A provider write committed while the reset waits on the session row is the
// record the reset keeps, never the caller's earlier copy.
// @covers AC-AGENTS-SESSION-CATALOG-001.6
func TestSettingACPModelStateKeepsConcurrentProviderCatalogPostgres(t *testing.T) {
	ctx := context.Background()
	seeder, writer, holderDB := newTaskPostgresRepoPair(t)
	require.NoError(t, seeder.CreateTask(ctx, &models.Task{ID: "reset-race-task", Title: "Reset race"}))
	require.NoError(t, seeder.CreateTaskSession(ctx, &models.TaskSession{
		ID: "reset-race-session", TaskID: "reset-race-task", State: models.TaskSessionStateIdle,
		Metadata: map[string]any{models.SessionMetaKeyACPModelState: map[string]any{
			"current_model_id": "old-model", sessioncatalog.ProviderMetadataField: map[string]any{"revision": 7, "profile_id": "old-profile"},
		}},
	}))
	writerPID := pgBackendPID(t, writer.db)
	holder, err := holderDB.BeginTxx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = holder.Rollback() })
	_, err = holder.ExecContext(ctx, `UPDATE task_sessions SET metadata = jsonb_set(jsonb_set(metadata::jsonb,
		'{acp_model_state,catalog_discovery,revision}', '8'), '{concurrent}', '"kept"')::text WHERE id = $1`, "reset-race-session")
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() {
		done <- writer.SetSessionModelStateKeepingProviderCatalog(ctx, "reset-race-session", map[string]any{
			"settings_source_execution_id":       "new-execution",
			sessioncatalog.ProviderMetadataField: map[string]any{"revision": 7, "profile_id": "old-profile"},
		})
	}()
	waitForWaitingLocks(t, holder, writerPID, 1, "settings reset behind the provider write")
	require.NoError(t, holder.Commit())

	require.NoError(t, <-done)
	stored, err := seeder.GetTaskSession(ctx, "reset-race-session")
	require.NoError(t, err)
	require.Equal(t, "kept", stored.Metadata["concurrent"])
	require.Equal(t, map[string]any{
		"settings_source_execution_id":       "new-execution",
		sessioncatalog.ProviderMetadataField: map[string]any{"revision": float64(8), "profile_id": "old-profile"},
	}, stored.Metadata[models.SessionMetaKeyACPModelState])
}
