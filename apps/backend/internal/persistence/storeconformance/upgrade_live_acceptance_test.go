package storeconformance

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	dbutil "github.com/kandev/kandev/internal/db"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	testconformance "github.com/kandev/kandev/internal/testutil/storeconformance"
)

func runPreviousStableUpgradeLiveAcceptance(t *testing.T) {
	t.Helper()
	manifest := loadUpgradeManifest(t)
	for _, engineName := range []testconformance.EngineName{testconformance.EngineSQLite, testconformance.EnginePostgres} {
		engineName := engineName
		t.Run(string(engineName)+"/"+previousStableTag, func(t *testing.T) {
			fixture := fixtureForEngine(t, manifest, engineName)
			engine := testconformance.OpenEngine(t, engineName, "")
			if err := applyFixture(t, engine, fixture); err != nil {
				t.Fatalf("apply %s fixture: %v", engineName, err)
			}
			ctx := context.Background()
			var taskID string
			if err := engine.DB.QueryRowxContext(ctx, engine.DB.Rebind(`SELECT id FROM tasks ORDER BY created_at ASC LIMIT 1`)).Scan(&taskID); err != nil {
				t.Fatalf("read fixture task: %v", err)
			}
			var sessionID string
			err := engine.DB.QueryRowxContext(ctx, engine.DB.Rebind(`SELECT id FROM task_sessions WHERE task_id = ? LIMIT 1`), taskID).Scan(&sessionID)
			if err == sql.ErrNoRows {
				sessionID = "fixture-live-session"
				now := time.Now().UTC()
				if _, insertErr := engine.DB.ExecContext(ctx, engine.DB.Rebind(`
					INSERT INTO task_sessions (id, task_id, state, started_at, updated_at) VALUES (?, ?, 'WAITING_FOR_INPUT', ?, ?)
				`), sessionID, taskID, now, now); insertErr != nil {
					t.Fatalf("seed legacy session: %v", insertErr)
				}
			} else if err != nil {
				t.Fatalf("read fixture session: %v", err)
			}
			occurred := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
			legacyID := "legacy-live-event-1"
			_, err = engine.DB.ExecContext(ctx, engine.DB.Rebind(`
				INSERT INTO task_usage_events (
					usage_event_id, task_id, session_id, turn_id,
					agent_profile_id, agent_type, model, provider,
					tokens_in, tokens_cached_read, tokens_cached_write, tokens_out, tokens_thought,
					tokens_total, cost_subcents, cost_source, estimated, contract_version,
					occurred_at, created_at
				) VALUES (?, ?, ?, 'legacy-turn', 'legacy-profile', 'legacy-agent',
					'legacy-model', 'legacy-provider', 1000, 100, 0, 200, 0, 1300, 42, 'provider_reported', 0, 1, ?, ?)
			`), legacyID, taskID, sessionID, occurred, occurred)
			if err != nil {
				t.Fatalf("seed legacy usage row: %v", err)
			}
			var beforeTokensIn, beforeTokensTotal, beforeCost int64
			var beforeUsageID, beforeCostSource string
			if err := engine.DB.QueryRowxContext(ctx, engine.DB.Rebind(`
				SELECT usage_event_id, tokens_in, tokens_total, cost_subcents, cost_source
				  FROM task_usage_events WHERE usage_event_id = ?
			`), legacyID).Scan(&beforeUsageID, &beforeTokensIn, &beforeTokensTotal, &beforeCost, &beforeCostSource); err != nil {
				t.Fatalf("capture legacy row before upgrade: %v", err)
			}

			if err := runCurrentInitialization(engine); err != nil {
				t.Fatalf("first upgrade: %v", err)
			}
			// Replay all migrations on the already-upgraded database.
			if err := runCurrentInitialization(engine); err != nil {
				t.Fatalf("second upgrade: %v", err)
			}
			var afterTokensIn, afterTokensTotal, afterCost int64
			var afterUsageID, afterCostSource string
			if err := engine.DB.QueryRowxContext(ctx, engine.DB.Rebind(`
				SELECT usage_event_id, tokens_in, tokens_total, cost_subcents, cost_source
				  FROM task_usage_events WHERE usage_event_id = ?
			`), legacyID).Scan(&afterUsageID, &afterTokensIn, &afterTokensTotal, &afterCost, &afterCostSource); err != nil {
				t.Fatalf("read legacy row after upgrade: %v", err)
			}
			if afterUsageID != beforeUsageID || afterTokensIn != beforeTokensIn ||
				afterTokensTotal != beforeTokensTotal || afterCost != beforeCost || afterCostSource != beforeCostSource ||
				afterTokensIn != 1000 || afterTokensTotal != 1300 || afterCost != 42 {
				t.Fatalf("legacy row changed: before=(%q,%d,%d,%d,%q) after=(%q,%d,%d,%d,%q)",
					beforeUsageID, beforeTokensIn, beforeTokensTotal, beforeCost, beforeCostSource,
					afterUsageID, afterTokensIn, afterTokensTotal, afterCost, afterCostSource)
			}
			for _, table := range []string{
				"task_usage_counters", "task_usage_receipts", "task_usage_turn_bindings",
				"task_usage_pending_observations", "task_usage_office_obligations", "task_usage_corrections",
			} {
				var count int
				if err := engine.DB.QueryRowxContext(ctx, engine.DB.Rebind(`SELECT COUNT(*) FROM `+table)).Scan(&count); err != nil {
					t.Fatalf("count %s after upgrade: %v", table, err)
				}
				if count != 0 {
					t.Fatalf("%s rows after upgrade = %d, want empty without historical scan", table, count)
				}
			}
			// Reopen with fresh repository services and read the legacy row.
			repo, err := tasksqlite.NewWithDB(engine.DB, engine.DB, nil)
			if err != nil {
				t.Fatalf("fresh task repository: %v", err)
			}
			rows, err := repo.ListTaskUsageEvents(ctx, taskID, 0)
			if err != nil {
				t.Fatalf("fresh list rows: %v", err)
			}
			found := false
			for _, row := range rows {
				if row.UsageEventID == legacyID && row.TokensIn == 1000 && row.TokensTotal == 1300 && row.CostSubcents == 42 {
					found = true
				}
			}
			if !found {
				t.Fatalf("fresh repository did not read legacy row unchanged: %#v", rows)
			}
			if engineName == testconformance.EngineSQLite {
				backupPath := filepath.Join(t.TempDir(), "upgrade-backup.db")
				if err := dbutil.BackupSQLite(ctx, engine.DB.DB, backupPath); err != nil {
					t.Fatalf("backup upgraded sqlite: %v", err)
				}
				conn, openErr := dbutil.OpenSQLite(backupPath)
				if openErr != nil {
					t.Fatalf("open backup copy: %v", openErr)
				}
				defer func() { _ = conn.Close() }()
				var backupCost int64
				if err := conn.QueryRowContext(ctx, `SELECT cost_subcents FROM task_usage_events WHERE usage_event_id = ?`, legacyID).Scan(&backupCost); err != nil {
					t.Fatalf("query restored backup copy: %v", err)
				}
				if backupCost != 42 {
					t.Fatalf("backup copy legacy cost = %d, want 42", backupCost)
				}
			}
		})
	}
}
