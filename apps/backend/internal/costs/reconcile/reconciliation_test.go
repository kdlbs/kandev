package reconcile

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	dbutil "github.com/kandev/kandev/internal/db"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

type reconcileFixture struct {
	dbPath         string
	taskRepo       *tasksqlite.Repository
	officeRepo     *officesqlite.Repository
	db             *sqlx.DB
	evidencePath   string
	workspaceID    string
	taskID         string
	sessionID      string
	originalOccurs time.Time
}

func newReconcileFixture(t *testing.T) *reconcileFixture {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "fixture.db")
	conn, err := dbutil.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	taskRepo, err := tasksqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("task repo: %v", err)
	}
	officeRepo, err := officesqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("office repo: %v", err)
	}
	if err := taskRepo.CreateTask(ctx, &models.Task{ID: "t1", WorkspaceID: "demo", Title: "fixture", Priority: "medium"}); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := taskRepo.CreateTaskSession(ctx, &models.TaskSession{ID: "s1", TaskID: "t1", State: models.TaskSessionStateWaitingForInput}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	occurred := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	makeEvent := func(id, providerTurnID string, cost int64) *models.TaskUsageEvent {
		cached, out := int64(20), int64(10)
		return &models.TaskUsageEvent{
			UsageEventID: id, TaskID: "t1", SessionID: "s1", TurnID: "turn-1",
			AgentProfileID: "agent-1", AgentType: "opencode-acp", Model: "gpt-5-mini",
			Provider: "opencode", ProviderThreadID: "thread-1", ProviderTurnID: providerTurnID,
			ProviderResponseID: "resp-" + id, NativeScope: "direct", MeasurementSource: "response",
			UsageCompleteness: "exact", UsageSchemaVersion: 1,
			TokensIn: 100, TokensCachedRead: &cached, TokensCachedWrite: func() *int64 { z := int64(0); return &z }(),
			TokensOut: &out, TokensTotal: 130, CostSubcents: cost, CostSource: "provider_reported",
			ContractVersion: 1, OccurredAt: occurred, CreatedAt: occurred,
		}
	}
	if err := taskRepo.CreateTaskUsageEvent(ctx, makeEvent("evt-1", "native-turn-1", 500)); err != nil {
		t.Fatalf("seed evt-1: %v", err)
	}
	if err := taskRepo.CreateTaskUsageEvent(ctx, makeEvent("evt-2", "native-turn-2", 111)); err != nil {
		t.Fatalf("seed evt-2: %v", err)
	}
	for _, binding := range []*models.TaskUsageTurnBinding{
		{BindingID: "binding-1", TaskID: "t1", SessionID: "s1", TurnID: "turn-1",
			Provider: "opencode", ProviderThreadID: "thread-1", ProviderTurnID: "native-turn-1",
			ProviderResponseID: "resp-evt-1", Model: "gpt-5-mini", Scope: "direct", AgentProfileID: "agent-1"},
		{BindingID: "binding-2", TaskID: "t1", SessionID: "s1", TurnID: "turn-1",
			Provider: "opencode", ProviderThreadID: "thread-1", ProviderTurnID: "native-turn-2",
			ProviderResponseID: "resp-evt-2", Model: "gpt-5-mini", Scope: "direct", AgentProfileID: "agent-1"},
		{BindingID: "binding-missing", TaskID: "t1", SessionID: "s1", TurnID: "turn-1",
			Provider: "opencode", ProviderThreadID: "thread-1", ProviderTurnID: "native-turn-missing",
			ProviderResponseID: "resp-missing", Model: "gpt-5-mini", Scope: "direct", AgentProfileID: "agent-1"},
	} {
		if err := taskRepo.UpsertTaskUsageTurnBinding(ctx, binding); err != nil {
			t.Fatalf("seed binding: %v", err)
		}
	}
	usageEventID := "evt-1"
	costSource := officemodels.CostSourceProviderReported
	contract := int64(1)
	officeEvent := &officemodels.CostEvent{
		SessionID: "s1", TaskID: "t1", AgentProfileID: "agent-1", Model: "gpt-5-mini",
		Provider: "opencode", TokensIn: 100, TokensCachedIn: 20, CostSubcents: 500,
		UsageEventID: &usageEventID, CostSource: &costSource, CostContractVersion: &contract,
		OccurredAt: occurred,
	}
	if err := officeRepo.CreateCostEvent(ctx, officeEvent); err != nil {
		t.Fatalf("seed office event: %v", err)
	}
	usageEventID2 := "evt-2"
	officeEvent2 := &officemodels.CostEvent{
		SessionID: "s1", TaskID: "t1", AgentProfileID: "agent-1", Model: "gpt-5-mini",
		Provider: "opencode", TokensIn: 100, TokensCachedIn: 20, CostSubcents: 111,
		UsageEventID: &usageEventID2, CostSource: &costSource, CostContractVersion: &contract,
		OccurredAt: occurred,
	}
	if err := officeRepo.CreateCostEvent(ctx, officeEvent2); err != nil {
		t.Fatalf("seed office event 2: %v", err)
	}
	evidencePath := filepath.Join(dir, "fixture.jsonl")
	lines := []map[string]any{
		{
			"id": "item-adjust", "target_event_id": "evt-1", "workspace_id": "demo", "task_id": "t1",
			"session_id": "s1", "turn_id": "turn-1", "agent_profile_id": "agent-1",
			"agent_type": "opencode-acp", "provider": "opencode", "model": "gpt-5-mini",
			"provider_thread_id": "thread-1", "provider_turn_id": "native-turn-1",
			"provider_response_id": "resp-evt-1", "native_scope": "direct",
			"measurement_source": "response", "usage_completeness": "exact",
			"tokens_in": 100, "tokens_cached_read": 20, "tokens_cached_write": 0,
			"tokens_out": 10, "cost_subcents": 300, "cost_source": "provider_reported",
			"derivation": "cumulative", "provider_cumulative_before_subcents": 10250,
			"provider_cumulative_after_subcents": 10550,
			"occurred_at":                        occurred.Format(time.RFC3339Nano), "coverage": "complete",
		},
		{
			"id": "item-add", "workspace_id": "demo", "task_id": "t1", "session_id": "s1",
			"turn_id": "turn-1", "agent_profile_id": "agent-1", "agent_type": "opencode-acp",
			"provider": "opencode", "model": "gpt-5-mini", "provider_thread_id": "thread-1",
			"provider_turn_id": "native-turn-missing", "provider_response_id": "resp-missing",
			"native_scope": "direct", "measurement_source": "response", "usage_completeness": "exact",
			"tokens_in": 5, "tokens_cached_read": 0, "tokens_cached_write": 0,
			"tokens_out": 2, "cost_subcents": 250, "cost_source": "provider_reported",
			"derivation": "cumulative", "provider_cumulative_before_subcents": 10000,
			"provider_cumulative_after_subcents": 10250,
			"token_derivation":                   "cumulative",
			"provider_tokens_before":             map[string]any{"tokens_in": 0, "tokens_cached_read": 0, "tokens_cached_write": 0, "tokens_out": 0},
			"provider_tokens_after":              map[string]any{"tokens_in": 5, "tokens_cached_read": 0, "tokens_cached_write": 0, "tokens_out": 2},
			"occurred_at":                        occurred.Add(time.Minute).Format(time.RFC3339Nano), "coverage": "complete",
		},
		{
			"id": "item-partial", "target_event_id": "evt-2", "workspace_id": "demo", "task_id": "t1",
			"session_id": "s1", "tokens_in": 100, "cost_subcents": 999,
			"coverage": "partial",
		},
		{
			"id": "item-other-workspace", "target_event_id": "evt-1", "workspace_id": "denied",
			"task_id": "t1", "session_id": "s1", "tokens_in": 1, "tokens_cached_read": 0,
			"tokens_cached_write": 0, "tokens_out": 0, "cost_subcents": 1,
			"cost_source": "provider_reported", "occurred_at": occurred.Format(time.RFC3339Nano),
			"coverage": "complete",
		},
	}
	var builder strings.Builder
	for _, line := range lines {
		raw, _ := json.Marshal(line)
		builder.Write(raw)
		builder.WriteByte('\n')
	}
	if err := os.WriteFile(evidencePath, []byte(builder.String()), 0o600); err != nil {
		t.Fatalf("write evidence: %v", err)
	}
	return &reconcileFixture{dbPath: dbPath, taskRepo: taskRepo, officeRepo: officeRepo, db: db,
		evidencePath: evidencePath, workspaceID: "demo", taskID: "t1", sessionID: "s1", originalOccurs: occurred}
}

func fileHash(t *testing.T, path string) string {
	t.Helper()
	bytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read hash: %v", err)
	}
	sum := sha256.Sum256(bytes)
	return hex.EncodeToString(sum[:])
}

func TestUsageAuditReadOnly(t *testing.T) {
	f := newReconcileFixture(t)
	ctx := context.Background()
	beforeHash := fileHash(t, f.dbPath)
	report, err := RunAudit(ctx, Options{
		DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20,
	}, false)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if report.RowsVisited == 0 || report.BytesVisited == 0 || report.ElapsedMS < 0 {
		t.Fatalf("bounded audit metrics = rows %d bytes %d elapsed %d", report.RowsVisited, report.BytesVisited, report.ElapsedMS)
	}
	if len(report.Proposals) != 2 {
		t.Fatalf("proposals = %d, want 2: %#v", len(report.Proposals), report.Proposals)
	}
	if len(report.Rejected) != 1 || report.Rejected[0].Reason != "incomplete_coverage" {
		t.Fatalf("rejected = %#v, want partial coverage rejection", report.Rejected)
	}
	encoded, _ := json.Marshal(report)
	text := string(encoded)
	for _, raw := range []string{"evt-1", "t1", "s1", "thread-1", "resp-missing"} {
		if strings.Contains(text, `"`+raw+`"`) || strings.Contains(text, raw) {
			t.Fatalf("report leaked raw identifier %q: %s", raw, text)
		}
	}
	if afterHash := fileHash(t, f.dbPath); afterHash != beforeHash {
		t.Fatal("audit modified database bytes")
	}
	var correctionCount int
	if err := f.db.Get(&correctionCount, `SELECT COUNT(*) FROM task_usage_corrections`); err != nil || correctionCount != 0 {
		t.Fatalf("corrections after audit = %d err=%v, want 0", correctionCount, err)
	}

	// Bounded page reports incomplete with an opaque continuation cursor.
	page, err := RunAudit(ctx, Options{
		DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 1, MaxBytes: 1 << 20,
	}, false)
	if err != nil {
		t.Fatalf("bounded audit: %v", err)
	}
	if !page.Incomplete || page.Cursor == "" {
		t.Fatalf("bounded page incomplete=%v cursor=%q, want incomplete cursor", page.Incomplete, page.Cursor)
	}
	next, err := RunAudit(ctx, Options{
		DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 1, MaxBytes: 1 << 20, Cursor: page.Cursor,
	}, false)
	if err != nil {
		t.Fatalf("continuation audit: %v", err)
	}
	if next.RowsVisited == 0 {
		t.Fatal("continuation page visited no rows")
	}
	// Small byte budget reports an incomplete evidence/row scope.
	small, err := RunAudit(ctx, Options{
		DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 64,
	}, false)
	if err != nil {
		t.Fatalf("byte-bounded audit: %v", err)
	}
	if !small.Incomplete {
		t.Fatal("byte-bounded audit should be incomplete")
	}
	// Denied workspace has no visible rows or proposals.
	denied, err := RunAudit(ctx, Options{
		DBPath: f.dbPath, WorkspaceID: "denied", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20,
	}, false)
	if err != nil {
		t.Fatalf("denied audit: %v", err)
	}
	if denied.RowsVisited != 0 || len(denied.Proposals) != 0 {
		t.Fatalf("denied workspace leaked rows/proposals: %#v", denied)
	}
}

func effectiveSessionRollup(t *testing.T, f *reconcileFixture) (int64, int64, int64, int64) {
	t.Helper()
	var tokensIn, tokensCached, tokensOut, cost int64
	if err := f.db.QueryRow(`SELECT tokens_in, tokens_cached_in, tokens_out, cost_subcents FROM task_sessions WHERE id = 's1'`).
		Scan(&tokensIn, &tokensCached, &tokensOut, &cost); err != nil {
		t.Fatalf("session rollup: %v", err)
	}
	return tokensIn, tokensCached, tokensOut, cost
}

func officeTotal(t *testing.T, f *reconcileFixture) int64 {
	t.Helper()
	var total int64
	if err := f.db.Get(&total, `SELECT COALESCE(SUM(cost_subcents), 0) FROM office_cost_events WHERE task_id = 't1'`); err != nil {
		t.Fatalf("office total: %v", err)
	}
	return total
}

func TestUsageRepairRecovery(t *testing.T) {
	ctx := context.Background()
	t.Run("atomic failure rolls back every dependent write", func(t *testing.T) {
		f := newReconcileFixture(t)
		dry, err := RunAudit(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20, DryRun: true,
		}, false)
		if err != nil {
			t.Fatalf("dry run: %v", err)
		}
		backup := filepath.Join(t.TempDir(), "backup.db")
		if err := dbutil.BackupSQLite(ctx, f.db.DB, backup); err != nil {
			t.Fatalf("backup fixture: %v", err)
		}
		if _, err := f.db.Exec(`CREATE TRIGGER fail_office_adjust BEFORE INSERT ON office_cost_events
			WHEN NEW.usage_event_id LIKE 'correction:%' BEGIN SELECT RAISE(ABORT, 'injected office failure'); END`); err != nil {
			t.Fatal(err)
		}
		_, err = RunRepair(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20,
			ApplyDigest: dry.Digest, BackupPath: backup,
		})
		if err == nil {
			t.Fatal("repair unexpectedly succeeded against injected Office failure")
		}
		var corrections int
		_ = f.db.Get(&corrections, `SELECT COUNT(*) FROM task_usage_corrections`)
		if corrections != 0 {
			t.Fatalf("corrections after failed repair = %d, want 0", corrections)
		}
		if _, _, _, cost := effectiveSessionRollup(t, f); cost != 611 {
			t.Fatalf("rollup after failed repair = %d, want unchanged 611", cost)
		}
		if got := officeTotal(t, f); got != 611 {
			t.Fatalf("office total after failed repair = %d, want unchanged 611", got)
		}
	})

	t.Run("apply repeat undo and stale replay", func(t *testing.T) {
		f := newReconcileFixture(t)
		backup := filepath.Join(t.TempDir(), "backup.db")
		if err := dbutil.BackupSQLite(ctx, f.db.DB, backup); err != nil {
			t.Fatalf("backup fixture: %v", err)
		}
		backupBytes, err := os.ReadFile(backup)
		if err != nil {
			t.Fatal(err)
		}
		dry, err := RunAudit(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20, DryRun: true,
		}, false)
		if err != nil {
			t.Fatalf("dry run: %v", err)
		}
		if dry.Digest == "" || dry.InverseDigest == "" {
			t.Fatalf("dry run missing digest: %#v", dry)
		}
		if _, err := RunRepair(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20, ApplyDigest: dry.Digest,
		}); err == nil {
			t.Fatal("apply without backup confirmation succeeded")
		}
		if _, err := RunRepair(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20,
			ApplyDigest: "wrong-digest", BackupPath: backup,
		}); err == nil {
			t.Fatal("apply with stale digest succeeded")
		}
		applied, err := RunRepair(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20,
			ApplyDigest: dry.Digest, BackupPath: backup,
		})
		if err != nil {
			t.Fatalf("apply: %v", err)
		}
		if applied.AppliedCount != 2 || applied.ReceiptID == "" || applied.InverseDigest != dry.InverseDigest {
			t.Fatalf("apply report = %#v", applied)
		}
		replayed, err := f.taskRepo.AcceptTaskUsageEvent(ctx, &models.TaskUsageEvent{
			UsageEventID: "different-live-id", TaskID: "t1", SessionID: "s1", TurnID: "turn-1",
			Provider: "opencode", ProviderThreadID: "thread-1", ProviderTurnID: "native-turn-missing",
			ProviderResponseID: "resp-missing", MeasurementSource: "response",
			CostSource: "provider_reported", CostSubcents: 250, OccurredAt: f.originalOccurs,
		})
		if err != nil || replayed.Status != models.UsageAcceptanceDuplicate {
			t.Fatalf("replayed repair = %+v, error %v", replayed, err)
		}
		// Raw row unchanged; effective read overlay shows corrected totals.
		var rawCost int64
		if err := f.db.Get(&rawCost, `SELECT cost_subcents FROM task_usage_events WHERE usage_event_id = 'evt-1'`); err != nil || rawCost != 500 {
			t.Fatalf("raw evt-1 cost = %d err=%v, want immutable 500", rawCost, err)
		}
		effective, err := f.taskRepo.ListTaskUsageEvents(ctx, "t1", 0)
		if err != nil {
			t.Fatalf("effective list: %v", err)
		}
		var effectiveSum int64
		for _, row := range effective {
			effectiveSum += row.CostSubcents
		}
		if effectiveSum != 661 {
			t.Fatalf("effective task sum = %d, want 661 (300 corrected + 111 + 250 added): %#v", effectiveSum, effective)
		}
		if _, _, _, cost := effectiveSessionRollup(t, f); cost != 661 {
			t.Fatalf("session rollup after apply = %d, want 661", cost)
		}
		// Original raw 611 + adjustment -200 + added 250 = 661.
		if got := officeTotal(t, f); got != 661 {
			t.Fatalf("office total after apply = %d, want 661", got)
		}
		// Second apply with same digest changes nothing.
		repeat, err := RunRepair(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20,
			ApplyDigest: dry.Digest, BackupPath: backup,
		})
		if err != nil {
			t.Fatalf("repeat apply: %v", err)
		}
		if !repeat.Idempotent || repeat.AppliedCount != 0 || repeat.ReceiptID != applied.ReceiptID {
			t.Fatalf("repeat apply = %#v, want idempotent no-op", repeat)
		}
		if _, _, _, cost := effectiveSessionRollup(t, f); cost != 661 {
			t.Fatalf("rollup after repeat = %d, want 661", cost)
		}
		if got := officeTotal(t, f); got != 661 {
			t.Fatalf("office total after repeat = %d, want 661", got)
		}
		// Undo dry-run and apply.
		undoDry, err := RunUndo(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, DryRun: true,
		})
		if err != nil {
			t.Fatalf("undo dry run: %v", err)
		}
		if undoDry.InverseDigest == "" {
			t.Fatalf("undo dry run missing inverse digest: %#v", undoDry)
		}
		if _, err := RunUndo(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, ApplyDigest: "bad", BackupPath: backup,
		}); err == nil {
			t.Fatal("undo with wrong digest succeeded")
		}
		undone, err := RunUndo(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, ApplyDigest: undoDry.InverseDigest, BackupPath: backup,
		})
		if err != nil {
			t.Fatalf("undo apply: %v", err)
		}
		if undone.AppliedCount != 2 {
			t.Fatalf("undo applied = %d, want 2", undone.AppliedCount)
		}
		restored, err := f.taskRepo.ListTaskUsageEvents(ctx, "t1", 0)
		if err != nil {
			t.Fatalf("effective list after undo: %v", err)
		}
		var restoredSum int64
		for _, row := range restored {
			restoredSum += row.CostSubcents
		}
		if restoredSum != 611 {
			t.Fatalf("effective task sum after undo = %d, want 611 (500 + untouched raw 111)", restoredSum)
		}
		if _, _, _, cost := effectiveSessionRollup(t, f); cost != 611 {
			t.Fatalf("session rollup after undo = %d, want 611", cost)
		}
		if got := officeTotal(t, f); got != 611 {
			t.Fatalf("office total after undo = %d, want 611", got)
		}
		if _, err := RunUndo(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, ApplyDigest: undoDry.InverseDigest, BackupPath: backup,
		}); err == nil {
			t.Fatal("replayed undo after reversal succeeded")
		}
		if _, err := RunRepair(ctx, Options{
			DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20,
			ApplyDigest: dry.Digest, BackupPath: backup,
		}); err == nil {
			t.Fatal("replayed apply after undo succeeded")
		}
		// Backup restores the pre-repair snapshot on a copy.
		copyPath := filepath.Join(t.TempDir(), "restore.db")
		if err := os.WriteFile(copyPath, backupBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		conn, err := dbutil.OpenSQLite(copyPath)
		if err != nil {
			t.Fatalf("open restored backup: %v", err)
		}
		defer func() { _ = conn.Close() }()
		var restoredRaw int64
		if err := conn.QueryRow(`SELECT cost_subcents FROM task_usage_events WHERE usage_event_id = 'evt-1'`).Scan(&restoredRaw); err != nil || restoredRaw != 500 {
			t.Fatalf("backup restore raw cost = %d err=%v, want 500", restoredRaw, err)
		}
	})
}

func TestUsageAuditRejectsCrossOwnerAndConflictingEvidence(t *testing.T) {
	ctx := context.Background()
	f := newReconcileFixture(t)
	if err := f.taskRepo.CreateTask(ctx, &models.Task{ID: "other", WorkspaceID: "separate", Title: "unrelated", Priority: "medium"}); err != nil {
		t.Fatal(err)
	}
	if err := f.taskRepo.CreateTaskSession(ctx, &models.TaskSession{ID: "other-session", TaskID: "other", State: models.TaskSessionStateWaitingForInput}); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(f.evidencePath)
	if err != nil {
		t.Fatal(err)
	}
	firstLine := strings.Split(string(original), "\n")[0]
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := dbutil.BackupSQLite(ctx, f.db.DB, backup); err != nil {
		t.Fatal(err)
	}

	t.Run("session ownership is checked on audit and apply", func(t *testing.T) {
		evidencePath := filepath.Join(t.TempDir(), "scope.jsonl")
		line := strings.ReplaceAll(firstLine, `"session_id":"s1"`, `"session_id":"other-session"`)
		if err := os.WriteFile(evidencePath, []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		opts := Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1", EvidencePath: evidencePath, Limit: 100, MaxBytes: 1 << 20}
		audit, err := RunAudit(ctx, opts, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(audit.Proposals) != 0 || len(audit.Rejected) == 0 || audit.Rejected[0].Reason != "ownership_mismatch" {
			t.Fatalf("scope audit = %#v", audit)
		}
		opts.ApplyDigest = audit.Digest
		opts.BackupPath = backup
		if _, err := RunRepair(ctx, opts); err == nil {
			t.Fatal("repair accepted cross-owner evidence")
		}
		var cost int64
		if err := f.db.Get(&cost, `SELECT cost_subcents FROM task_sessions WHERE id = 'other-session'`); err != nil || cost != 0 {
			t.Fatalf("other workspace session cost = %d err=%v, want 0", cost, err)
		}
	})

	t.Run("conflicting evidence group blocks repair", func(t *testing.T) {
		evidencePath := filepath.Join(t.TempDir(), "conflict.jsonl")
		second := strings.NewReplacer("item-adjust", "contradiction", `"cost_subcents":300`, `"cost_subcents":100`).Replace(firstLine)
		if err := os.WriteFile(evidencePath, []byte(firstLine+"\n"+second+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		opts := Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1", EvidencePath: evidencePath, Limit: 100, MaxBytes: 1 << 20}
		audit, err := RunAudit(ctx, opts, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(audit.Proposals) != 0 || len(audit.Rejected) != 1 || audit.Rejected[0].Reason != "conflicting_evidence" {
			t.Fatalf("conflict audit = %#v", audit)
		}
		opts.ApplyDigest = audit.Digest
		opts.BackupPath = backup
		if _, err := RunRepair(ctx, opts); err == nil {
			t.Fatal("repair accepted conflicting evidence")
		}
		if _, _, _, cost := effectiveSessionRollup(t, f); cost != 611 {
			t.Fatalf("session rollup after rejected conflict = %d, want 611", cost)
		}
	})

	t.Run("backup must be independent valid database", func(t *testing.T) {
		opts := Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1", EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20}
		audit, err := RunAudit(ctx, opts, false)
		if err != nil {
			t.Fatal(err)
		}
		opts.ApplyDigest = audit.Digest
		opts.BackupPath = f.evidencePath
		if _, err := RunRepair(ctx, opts); err == nil {
			t.Fatal("repair accepted evidence file as backup")
		}
		notDB := filepath.Join(t.TempDir(), "not-a-db")
		if err := os.WriteFile(notDB, []byte("pre-change-backup"), 0o600); err != nil {
			t.Fatal(err)
		}
		opts.BackupPath = notDB
		if _, err := RunRepair(ctx, opts); err == nil {
			t.Fatal("repair accepted non-database backup")
		}
	})
}

func TestUsageAuditCursorBindingAndWorkflowOverlay(t *testing.T) {
	ctx := context.Background()
	f := newReconcileFixture(t)
	occurred := f.originalOccurs
	for i := 3; i <= 6; i++ {
		id := "evt-" + string(rune('0'+i))
		cached, out := int64(20), int64(10)
		event := &models.TaskUsageEvent{
			UsageEventID: id, TaskID: "t1", SessionID: "s1", TurnID: "turn-1",
			AgentProfileID: "agent-1", AgentType: "opencode-acp", Model: "gpt-5-mini",
			Provider: "opencode", ProviderThreadID: "thread-1", ProviderTurnID: "native-turn-" + id,
			ProviderResponseID: "resp-" + id, NativeScope: "direct", MeasurementSource: "response",
			UsageCompleteness: "exact", UsageSchemaVersion: 1, TokensIn: 10,
			TokensCachedRead: &cached, TokensCachedWrite: &out, TokensTotal: 40,
			CostSubcents: 5, CostSource: "provider_reported", ContractVersion: 1,
			OccurredAt: occurred.Add(time.Duration(i) * time.Minute), CreatedAt: occurred,
		}
		zero := int64(0)
		event.TokensCachedWrite = &zero
		if err := f.taskRepo.CreateTaskUsageEvent(ctx, event); err != nil {
			t.Fatal(err)
		}
		usageEventID := id
		costSource := officemodels.CostSourceProviderReported
		contract := int64(1)
		if err := f.officeRepo.CreateCostEvent(ctx, &officemodels.CostEvent{
			SessionID: "s1", TaskID: "t1", AgentProfileID: "agent-1", Model: "gpt-5-mini",
			Provider: "opencode", TokensIn: 100, TokensCachedIn: 20, CostSubcents: 5,
			UsageEventID: &usageEventID, CostSource: &costSource, CostContractVersion: &contract,
			OccurredAt: event.OccurredAt,
		}); err != nil {
			t.Fatal(err)
		}
	}
	first, err := RunAudit(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 2, MaxBytes: 1 << 20}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Incomplete || first.Cursor == "" || first.RowsVisited != 2 {
		t.Fatalf("first page rows=%d incomplete=%v cursor=%q", first.RowsVisited, first.Incomplete, first.Cursor)
	}
	second, err := RunAudit(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 2, MaxBytes: 1 << 20, Cursor: first.Cursor}, false)
	if err != nil {
		t.Fatal(err)
	}
	if second.RowsVisited != 2 {
		t.Fatalf("second page rows=%d, want 2", second.RowsVisited)
	}
	// A database revision change invalidates the continuation cursor.
	otherBackup := filepath.Join(t.TempDir(), "backup.db")
	if err := dbutil.BackupSQLite(ctx, f.db.DB, otherBackup); err != nil {
		t.Fatal(err)
	}
	dry, err := RunAudit(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20, DryRun: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := RunRepair(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20,
		ApplyDigest: dry.Digest, BackupPath: otherBackup})
	if err != nil {
		t.Fatalf("apply overlay fixture: %v", err)
	}
	events, err := f.taskRepo.ListTaskUsageEvents(ctx, "t1", 0)
	if err != nil {
		t.Fatal(err)
	}
	var effectiveCost int64
	for _, event := range events {
		effectiveCost += event.CostSubcents
	}
	if effectiveCost != 681 {
		t.Fatalf("effective ledger cost = %d, want 681", effectiveCost)
	}
	from, to := occurred.Add(-time.Hour), occurred.Add(2*time.Hour)
	spend, err := f.taskRepo.SumUsageForTasks(ctx, []string{"t1"}, from, to)
	if err != nil || spend.CostSubcents != 681 {
		t.Fatalf("task spend = %+v err=%v, want 681", spend, err)
	}
	if _, err := RunAudit(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 2, MaxBytes: 1 << 20, Cursor: first.Cursor}, false); err == nil {
		t.Fatal("stale continuation cursor remained valid after database revision changed")
	}
	totals, err := f.taskRepo.GetTaskUsageTotals(ctx, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if totals.CostSubcents != effectiveCost {
		t.Fatalf("task totals cost = %d, want %d", totals.CostSubcents, effectiveCost)
	}
	sessionTotals, err := f.taskRepo.GetSessionUsageTotals(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if sessionTotals.CostSubcents != effectiveCost {
		t.Fatalf("session totals cost = %d, want %d", sessionTotals.CostSubcents, effectiveCost)
	}
	turnCost, err := f.taskRepo.SumUsageForTurn(ctx, "s1", "turn-1", occurred.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	// Raw rows 611 plus -200 adjustment plus 250 added contribution, constrained
	// by the turn window (added contribution occurred one minute after evt-1).
	if turnCost != 681 {
		t.Fatalf("turn spend = %d, want effective 681", turnCost)
	}
	undoDry, err := RunUndo(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		ReceiptID: applied.ReceiptID, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RunUndo(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		ReceiptID: applied.ReceiptID, ApplyDigest: undoDry.InverseDigest, BackupPath: otherBackup}); err != nil {
		t.Fatalf("undo overlay fixture: %v", err)
	}
	restored, err := f.taskRepo.GetTaskUsageTotals(ctx, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if restored.CostSubcents != 631 {
		t.Fatalf("restored task totals cost = %d, want raw 631", restored.CostSubcents)
	}
}

func TestIsPostgresDSN(t *testing.T) {
	tests := []struct {
		source string
		want   bool
	}{
		{source: "postgres://localhost/example", want: true},
		{source: "postgresql://localhost/example", want: true},
		{source: "host=localhost dbname=example", want: true},
		{source: "  dbname=example host=/var/run/postgresql", want: true},
		{source: "example.db"},
		{source: "./fixtures/host=example.db"},
	}
	for _, tt := range tests {
		if got := isPostgresDSN(tt.source); got != tt.want {
			t.Errorf("isPostgresDSN(%q) = %t, want %t", tt.source, got, tt.want)
		}
	}
}
