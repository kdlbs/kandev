package storeconformance

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	testconformance "github.com/kdlbs/kandev/apps/backend/internal/testutil/storeconformance"
)

func TestPreviousStableUpgrade_BackfillsManagedPluginsSessionNotice(t *testing.T) {
	manifest := loadUpgradeManifest(t)
	for _, engine := range []testconformance.EngineName{testconformance.EngineSQLite, testconformance.EnginePostgres} {
		t.Run(string(engine)+"/"+previousStableTag, func(t *testing.T) {
			fixture := fixtureForEngine(t, manifest, engine)
			database := testconformance.OpenEngine(t, engine, "")
			require.NoError(t, applyFixture(t, database, fixture))
			ctx := t.Context()
			_, err := database.DB.ExecContext(ctx, `ALTER TABLE task_sessions ADD COLUMN copilot_managed_plugins_warning_at TIMESTAMP`)
			require.NoError(t, err)
			_, err = database.DB.ExecContext(ctx, `
				INSERT INTO task_sessions (id, task_id, state, started_at, updated_at, copilot_managed_plugins_warning_at)
				VALUES ('legacy-session-with-notice', 'fixture-v0930-task', 'WAITING_FOR_INPUT',
				        '2026-01-01 00:00:00', '2026-01-01 00:00:00', '2026-01-01 01:00:00')`)
			require.NoError(t, err)
			require.NoError(t, runCurrentInitialization(database))

			var notices []models.SessionNotice
			require.NoError(t, database.DB.SelectContext(ctx, &notices, database.DB.Rebind(`
				SELECT notice_key, agent_type, condition, severity, title, description, first_at, revision
				FROM task_session_notices WHERE session_id = ?`), "legacy-session-with-notice"))
			require.Len(t, notices, 1)
			require.Equal(t, "condition:copilot-acp:managed_plugins", notices[0].Key)
			require.Equal(t, "managed_plugins", notices[0].Condition)
			require.Equal(t, time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC), notices[0].FirstAt.UTC())
			require.Zero(t, notices[0].Revision)
		})
	}
}
