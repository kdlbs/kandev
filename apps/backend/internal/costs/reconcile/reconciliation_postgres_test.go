package reconcile

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	dbutil "github.com/kandev/kandev/internal/db"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
)

func TestPostgresUsageRepairTransactionFailureAndUndo(t *testing.T) {
	ctx := context.Background()
	baseDSN := testutil.PostgresDSNFromEnv(t)
	schema := "kandev_reconcile_" + uuid.NewString()[:8]
	admin, err := sql.Open("pgx", baseDSN)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE")
		_ = admin.Close()
	})
	dbPath := testutil.PostgresDSNWithSearchPath(t, baseDSN, schema)
	raw, err := dbutil.OpenPostgres(dbPath, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	db := sqlx.NewDb(raw, "pgx")
	t.Cleanup(func() { _ = db.Close() })
	taskRepo, err := tasksqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	officeRepo, err := officesqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := taskRepo.CreateWorkspace(ctx, &models.Workspace{ID: "demo", Name: "Demo"}); err != nil {
		t.Fatal(err)
	}
	if err := taskRepo.CreateTask(ctx, &models.Task{ID: "t1", WorkspaceID: "demo", Title: "fixture", Priority: "medium"}); err != nil {
		t.Fatal(err)
	}
	if err := taskRepo.CreateTaskSession(ctx, &models.TaskSession{ID: "s1", TaskID: "t1", State: models.TaskSessionStateWaitingForInput}); err != nil {
		t.Fatal(err)
	}
	occurred := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	cached, out, zero := int64(20), int64(10), int64(0)
	for _, item := range []struct {
		id, response string
		cost         int64
	}{{"evt-1", "resp-evt-1", 500}, {"evt-2", "resp-evt-2", 111}} {
		event := &models.TaskUsageEvent{
			UsageEventID: item.id, TaskID: "t1", SessionID: "s1", TurnID: "turn-1",
			AgentProfileID: "agent-1", AgentType: "opencode-acp", Model: "gpt-5-mini",
			Provider: "opencode", ProviderThreadID: "thread-1", ProviderTurnID: "native-turn-1",
			ProviderResponseID: item.response, NativeScope: "direct", MeasurementSource: "response",
			UsageCompleteness: "exact", UsageSchemaVersion: 1, TokensIn: 100, TokensCachedRead: &cached,
			TokensCachedWrite: &zero, TokensOut: &out, TokensTotal: 130, CostSubcents: item.cost,
			CostSource: "provider_reported", ContractVersion: 1, OccurredAt: occurred, CreatedAt: occurred,
		}
		if err := taskRepo.CreateTaskUsageEvent(ctx, event); err != nil {
			t.Fatalf("seed %s: %v", item.id, err)
		}
		usageID := item.id
		source := officemodels.CostSourceProviderReported
		contract := int64(1)
		if err := officeRepo.CreateCostEvent(ctx, &officemodels.CostEvent{
			SessionID: "s1", TaskID: "t1", AgentProfileID: "agent-1", Model: "gpt-5-mini",
			Provider: "opencode", TokensIn: 100, TokensCachedIn: 20, CostSubcents: item.cost,
			UsageEventID: &usageID, CostSource: &source, CostContractVersion: &contract,
			OccurredAt: occurred,
		}); err != nil {
			t.Fatalf("seed office %s: %v", item.id, err)
		}
	}
	if err := taskRepo.UpsertTaskUsageTurnBinding(ctx, &models.TaskUsageTurnBinding{
		BindingID: "binding-1", TaskID: "t1", SessionID: "s1", TurnID: "turn-1",
		Provider: "opencode", ProviderThreadID: "thread-1", ProviderTurnID: "native-turn-1",
		Model: "gpt-5-mini", Scope: "direct", AgentProfileID: "agent-1",
	}); err != nil {
		t.Fatal(err)
	}
	evidencePath := filepath.Join(t.TempDir(), "pg.jsonl")
	line, _ := json.Marshal(map[string]any{
		"id": "adjust-1", "target_event_id": "evt-1", "workspace_id": "demo", "task_id": "t1",
		"session_id": "s1", "turn_id": "turn-1", "agent_profile_id": "agent-1",
		"agent_type": "opencode-acp", "provider": "opencode", "model": "gpt-5-mini",
		"provider_thread_id": "thread-1", "provider_turn_id": "native-turn-1",
		"provider_response_id": "resp-evt-1", "native_scope": "direct",
		"measurement_source": "response", "usage_completeness": "exact",
		"tokens_in": 100, "tokens_cached_read": 20, "tokens_cached_write": 0,
		"tokens_out": 10, "cost_subcents": 300, "cost_source": "provider_reported",
		"derivation": "cumulative", "provider_cumulative_before_subcents": 10000,
		"provider_cumulative_after_subcents": 10300,
		"occurred_at":                        occurred.Format(time.RFC3339Nano), "coverage": "complete",
	})
	if err := os.WriteFile(evidencePath, append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if err := os.WriteFile(backup, []byte("independent postgres backup confirmation"), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := Options{DBPath: dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: evidencePath, Limit: 100, MaxBytes: 1 << 20}
	audit, err := RunAudit(ctx, opts, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(audit.Proposals) != 1 || len(audit.Rejected) != 0 {
		t.Fatalf("PG audit proposals=%d rejected=%#v", len(audit.Proposals), audit.Rejected)
	}
	if _, err := db.Exec(`CREATE OR REPLACE FUNCTION fail_usage_office_adjust() RETURNS trigger AS $$
		BEGIN
			IF NEW.usage_event_id LIKE 'correction:%' THEN
				RAISE EXCEPTION 'injected office failure';
			END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER fail_usage_office_adjust_trigger BEFORE INSERT ON office_cost_events
		FOR EACH ROW EXECUTE FUNCTION fail_usage_office_adjust()`); err != nil {
		t.Fatal(err)
	}
	opts.ApplyDigest = audit.Digest
	opts.BackupPath = backup
	if _, err := RunRepair(ctx, opts); err == nil {
		t.Fatal("PG repair succeeded despite injected office failure")
	}
	var corrections int
	if err := db.Get(&corrections, `SELECT COUNT(*) FROM task_usage_corrections`); err != nil || corrections != 0 {
		t.Fatalf("corrections after PG failure = %d err=%v, want 0", corrections, err)
	}
	var sessionCost, officeCost int64
	if err := db.Get(&sessionCost, `SELECT cost_subcents FROM task_sessions WHERE id = 's1'`); err != nil || sessionCost != 611 {
		t.Fatalf("PG session cost after rollback = %d err=%v, want 611", sessionCost, err)
	}
	if err := db.Get(&officeCost, `SELECT COALESCE(SUM(cost_subcents),0) FROM office_cost_events WHERE task_id = 't1'`); err != nil || officeCost != 611 {
		t.Fatalf("PG office total after rollback = %d err=%v, want 611", officeCost, err)
	}
	if _, err := db.Exec(`DROP TRIGGER fail_usage_office_adjust_trigger ON office_cost_events`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP FUNCTION fail_usage_office_adjust()`); err != nil {
		t.Fatal(err)
	}
	if _, err := RunAudit(ctx, Options{DBPath: dbPath, WorkspaceID: "demo", TaskID: "t1", EvidencePath: evidencePath, Limit: 100, MaxBytes: 1 << 20}, false); err != nil {
		t.Fatalf("audit after rollback: %v", err)
	}
	applied, err := RunRepair(ctx, opts)
	if err != nil {
		t.Fatalf("PG repair after rollback: %v", err)
	}
	if applied.AppliedCount != 1 {
		t.Fatalf("PG applied = %d, want 1", applied.AppliedCount)
	}
	if err := db.Get(&sessionCost, `SELECT cost_subcents FROM task_sessions WHERE id = 's1'`); err != nil || sessionCost != 411 {
		t.Fatalf("PG session cost after apply = %d err=%v, want 411", sessionCost, err)
	}
	if err := db.Get(&officeCost, `SELECT COALESCE(SUM(cost_subcents),0) FROM office_cost_events WHERE task_id = 't1'`); err != nil || officeCost != 411 {
		t.Fatalf("PG office total after apply = %d err=%v, want 411", officeCost, err)
	}
	undoDry, err := RunUndo(ctx, Options{DBPath: dbPath, WorkspaceID: "demo", TaskID: "t1",
		ReceiptID: applied.ReceiptID, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RunUndo(ctx, Options{DBPath: dbPath, WorkspaceID: "demo", TaskID: "t1",
		ReceiptID: applied.ReceiptID, ApplyDigest: undoDry.InverseDigest, BackupPath: backup}); err != nil {
		t.Fatalf("PG undo: %v", err)
	}
	if err := db.Get(&sessionCost, `SELECT cost_subcents FROM task_sessions WHERE id = 's1'`); err != nil || sessionCost != 611 {
		t.Fatalf("PG session cost after undo = %d err=%v, want 611", sessionCost, err)
	}
}
