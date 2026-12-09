package storeconformance

import (
	"context"
	"database/sql"
	"testing"

	testconformance "github.com/kandev/kandev/internal/testutil/storeconformance"
)

func TestPreviousStableUpgrade_AddsCopilotSkillBudgetWarningColumns(t *testing.T) {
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
				"fixture-v0930-skill-budget-session", "fixture-v0930-task",
				"2026-01-01 00:00:00", "2026-01-01 00:00:00"); err != nil {
				t.Fatalf("seed legacy session: %v", err)
			}
			if err := runCurrentInitialization(database); err != nil {
				t.Fatalf("current initialization: %v", err)
			}
			var warningAt sql.NullTime
			var warningText sql.NullString
			var revision int64
			if err := database.DB.QueryRowxContext(ctx, database.DB.Rebind(`
				SELECT copilot_skill_budget_warning_at, copilot_skill_budget_warning_text,
				       copilot_skill_budget_warning_revision
				FROM task_sessions WHERE id = ?`),
				"fixture-v0930-skill-budget-session").Scan(&warningAt, &warningText, &revision); err != nil {
				t.Fatalf("read upgraded warning columns: %v", err)
			}
			if warningAt.Valid || warningText.Valid || revision != 0 {
				t.Fatalf("upgraded warning = (%v, %v, %d), want empty values and revision 0",
					warningAt, warningText, revision)
			}
		})
	}
}
