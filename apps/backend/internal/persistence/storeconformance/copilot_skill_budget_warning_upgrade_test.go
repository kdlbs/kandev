package storeconformance

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"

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
			seedLegacySessionNotice(t, database, ctx)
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
			var notices []struct {
				Condition   string `db:"condition"`
				Description string `db:"description"`
				Revision    int64  `db:"revision"`
			}
			require.NoError(t, database.DB.SelectContext(ctx, &notices, database.DB.Rebind(`
				SELECT condition, description, revision FROM task_session_notices
				WHERE session_id = ? ORDER BY first_at`), "legacy-session-with-notices"))
			require.Len(t, notices, 2)
			require.Equal(t, "managed_plugins", notices[0].Condition)
			require.Equal(t, "skill_budget", notices[1].Condition)
			require.Equal(t, "Original warning details", notices[1].Description)
			require.EqualValues(t, 3, notices[1].Revision)
		})
	}
}

func seedLegacySessionNotice(t *testing.T, database testconformance.Engine, ctx context.Context) {
	t.Helper()
	for _, statement := range []string{
		`ALTER TABLE task_sessions ADD COLUMN copilot_managed_plugins_warning_at TIMESTAMP`,
		`ALTER TABLE task_sessions ADD COLUMN copilot_skill_budget_warning_at TIMESTAMP`,
		`ALTER TABLE task_sessions ADD COLUMN copilot_skill_budget_warning_text TEXT`,
		`ALTER TABLE task_sessions ADD COLUMN copilot_skill_budget_warning_revision INTEGER NOT NULL DEFAULT 0`,
		`INSERT INTO task_sessions (
			id, task_id, state, started_at, updated_at, copilot_managed_plugins_warning_at,
			copilot_skill_budget_warning_at, copilot_skill_budget_warning_text, copilot_skill_budget_warning_revision
		) VALUES ('legacy-session-with-notices', 'fixture-v0930-task', 'WAITING_FOR_INPUT',
			'2026-01-01 00:00:00', '2026-01-01 00:00:00', '2026-01-01 01:00:00',
			'2026-01-01 02:00:00', 'Original warning details', 3)`,
	} {
		_, err := database.DB.ExecContext(ctx, statement)
		require.NoError(t, err)
	}
}
