package storeconformance

import (
	"context"
	"database/sql"
	"testing"

	testconformance "github.com/kdlbs/kandev/apps/backend/internal/testutil/storeconformance"
)

func TestPreviousStableUpgrade_AddsCopilotManagedPluginsWarningColumn(t *testing.T) {
	manifest := loadUpgradeManifest(t)
	for _, engine := range []testconformance.EngineName{testconformance.EngineSQLite, testconformance.EnginePostgres} {
		engine := engine
		t.Run(string(engine)+"/"+previousStableTag, func(t *testing.T) {
			fixture := fixtureForEngine(t, manifest, engine)
			database := testconformance.OpenEngine(t, engine, "")
			if err := applyFixture(t, database, fixture); err != nil {
				t.Fatalf("apply %s fixture: %v", engine, err)
			}
			ctx := context.Background()
			if _, err := database.DB.ExecContext(ctx, database.DB.Rebind(`
				INSERT INTO task_sessions (id, task_id, state, started_at, updated_at)
				VALUES (?, ?, 'WAITING_FOR_INPUT', ?, ?)`),
				"fixture-v0930-warning-session", "fixture-v0930-task",
				"2026-01-01 00:00:00", "2026-01-01 00:00:00"); err != nil {
				t.Fatalf("seed legacy session: %v", err)
			}
			if err := runCurrentInitialization(database); err != nil {
				t.Fatalf("current initialization: %v", err)
			}
			var warningAt sql.NullTime
			if err := database.DB.QueryRowxContext(ctx, database.DB.Rebind(`
				SELECT copilot_managed_plugins_warning_at FROM task_sessions WHERE id = ?`),
				"fixture-v0930-warning-session").Scan(&warningAt); err != nil {
				t.Fatalf("read upgraded warning column: %v", err)
			}
			if warningAt.Valid {
				t.Fatalf("upgraded warning timestamp = %v, want NULL", warningAt.Time)
			}
		})
	}
}
