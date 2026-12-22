package reconcile

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	dbutil "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
)

func TestUsageRepairRejectsUnprovedAmountAndMovesAttribution(t *testing.T) {
	ctx := context.Background()
	t.Run("unproved replacement amount is rejected", func(t *testing.T) {
		f := newReconcileFixture(t)
		raw, err := os.ReadFile(f.evidencePath)
		if err != nil {
			t.Fatal(err)
		}
		line := strings.Split(string(raw), "\n")[0]
		line = strings.ReplaceAll(line, `"cost_subcents":300`, `"cost_subcents":7654321`)
		if err := os.WriteFile(f.evidencePath, []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		backup := filepath.Join(t.TempDir(), "backup.db")
		if err := dbutil.BackupSQLite(ctx, f.db.DB, backup); err != nil {
			t.Fatal(err)
		}
		audit, err := RunAudit(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(audit.Proposals) != 0 || !audit.blocked || len(audit.Rejected) == 0 {
			t.Fatalf("unproved audit = proposals %d rejected %#v", len(audit.Proposals), audit.Rejected)
		}
		_, err = RunRepair(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20,
			ApplyDigest: audit.Digest, BackupPath: backup})
		if err == nil {
			t.Fatal("unproved replacement amount was applied")
		}
		if _, _, _, cost := effectiveSessionRollup(t, f); cost != 611 {
			t.Fatalf("session cost = %d, want unchanged 611", cost)
		}
	})

	t.Run("proved move updates reads and reverses cleanly", func(t *testing.T) {
		f := newReconcileFixture(t)
		if err := f.taskRepo.CreateTaskSession(ctx, &models.TaskSession{
			ID: "s2", TaskID: "t1", AgentProfileID: "agent-1", State: models.TaskSessionStateWaitingForInput,
		}); err != nil {
			t.Fatal(err)
		}
		if err := f.taskRepo.UpsertTaskUsageTurnBinding(ctx, &models.TaskUsageTurnBinding{
			BindingID: "binding-move-dest", TaskID: "t1", SessionID: "s2", TurnID: "turn-1",
			Provider: "opencode", ProviderThreadID: "thread-1", ProviderTurnID: "native-turn-2",
			ProviderResponseID: "resp-evt-2", Model: "gpt-5-mini", Scope: "direct", AgentProfileID: "agent-1",
		}); err != nil {
			t.Fatal(err)
		}
		occurred := f.originalOccurs
		line, _ := json.Marshal(map[string]any{
			"id": "move-evt-2", "target_event_id": "evt-2", "workspace_id": "demo", "task_id": "t1",
			"session_id": "s2", "source_task_id": "t1", "source_session_id": "s1",
			"turn_id": "turn-1", "agent_profile_id": "agent-1", "agent_type": "opencode-acp",
			"provider": "opencode", "model": "gpt-5-mini",
			"provider_thread_id": "thread-1", "provider_turn_id": "native-turn-2",
			"provider_response_id": "resp-evt-2", "native_scope": "direct",
			"measurement_source": "response", "usage_completeness": "exact",
			"tokens_in": 100, "tokens_cached_read": 20, "tokens_cached_write": 0,
			"tokens_out": 10, "cost_subcents": 111, "cost_source": "provider_reported",
			"derivation": "cumulative", "provider_cumulative_before_subcents": 10000,
			"provider_cumulative_after_subcents": 10111,
			"occurred_at":                        occurred.Format(time.RFC3339Nano), "coverage": "complete",
		})
		evidencePath := filepath.Join(t.TempDir(), "move.jsonl")
		if err := os.WriteFile(evidencePath, append(line, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		opts := Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1", EvidencePath: evidencePath, Limit: 100, MaxBytes: 1 << 20}
		audit, err := RunAudit(ctx, opts, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(audit.Proposals) != 1 || audit.Proposals[0].Kind != "move" || len(audit.Rejected) != 0 {
			t.Fatalf("move audit = %#v", audit)
		}
		backup := filepath.Join(t.TempDir(), "backup.db")
		if err := dbutil.BackupSQLite(ctx, f.db.DB, backup); err != nil {
			t.Fatal(err)
		}
		opts.ApplyDigest = audit.Digest
		opts.BackupPath = backup
		applied, err := RunRepair(ctx, opts)
		if err != nil {
			t.Fatalf("move apply: %v", err)
		}
		events, err := f.taskRepo.ListSessionUsageEventsByTurn(ctx, "s2", "turn-1")
		if err != nil || len(events) != 1 || events[0].UsageEventID != "evt-2" || events[0].SessionID != "s2" {
			t.Fatalf("moved session events = %#v err=%v", events, err)
		}
		sourceEvents, err := f.taskRepo.ListSessionUsageEventsByTurn(ctx, "s1", "turn-1")
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range sourceEvents {
			if event.UsageEventID == "evt-2" {
				t.Fatalf("raw moved event still visible in source session: %#v", sourceEvents)
			}
		}
		sourceTotals, err := f.taskRepo.GetSessionUsageTotals(ctx, "s1")
		if err != nil || sourceTotals.CostSubcents != 500 {
			t.Fatalf("source session totals = %#v err=%v, want 500", sourceTotals, err)
		}
		destTotals, err := f.taskRepo.GetSessionUsageTotals(ctx, "s2")
		if err != nil || destTotals.CostSubcents != 111 {
			t.Fatalf("destination session totals = %#v err=%v, want 111", destTotals, err)
		}
		taskTotals, err := f.taskRepo.GetTaskUsageTotals(ctx, "t1")
		if err != nil || taskTotals.CostSubcents != 611 {
			t.Fatalf("task totals after move = %#v err=%v, want 611", taskTotals, err)
		}
		undoDry, err := RunUndo(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RunUndo(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, ApplyDigest: undoDry.InverseDigest, BackupPath: backup}); err != nil {
			t.Fatalf("move undo: %v", err)
		}
		sourceTotals, _ = f.taskRepo.GetSessionUsageTotals(ctx, "s1")
		destTotals, _ = f.taskRepo.GetSessionUsageTotals(ctx, "s2")
		if sourceTotals.CostSubcents != 611 || destTotals.CostSubcents != 0 {
			t.Fatalf("after undo source=%d dest=%d, want 611/0", sourceTotals.CostSubcents, destTotals.CostSubcents)
		}
	})
}

func TestUsageAuditContinuationOpaqueAndApplyAtSameLimits(t *testing.T) {
	ctx := context.Background()
	f := newReconcileFixture(t)
	for _, id := range []string{"s-extra-a", "s-extra-b"} {
		if err := f.taskRepo.CreateTaskSession(ctx, &models.TaskSession{ID: id, TaskID: "t1",
			State: models.TaskSessionStateWaitingForInput}); err != nil {
			t.Fatal(err)
		}
	}
	opts := Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 1, MaxBytes: 1 << 20}
	var report *Report
	sessions := make(map[string]bool)
	cursor := ""
	for page := 0; page < 64; page++ {
		opts.Cursor = cursor
		next, err := RunAudit(ctx, opts, false)
		if err != nil {
			t.Fatalf("audit page %d: %v", page, err)
		}
		raw, _ := base64.RawURLEncoding.DecodeString(next.Cursor)
		for _, rawID := range []string{"evt-1", "evt-2", "t1", "s1", "thread-1", "resp-missing"} {
			if strings.Contains(string(raw), rawID) {
				t.Fatalf("cursor leaked raw identifier %q: %s", rawID, raw)
			}
		}
		if len(next.Cursor) > 8192 {
			t.Fatalf("cursor grew beyond bound: %d bytes", len(next.Cursor))
		}
		report = next
		for _, comparison := range report.Comparisons {
			if comparison.Kind == "session_rollup" {
				sessions[comparison.Ref] = true
			}
		}
		if !next.Incomplete {
			break
		}
		if next.Cursor == "" {
			t.Fatal("incomplete audit page had no cursor")
		}
		cursor = next.Cursor
	}
	if report == nil || report.Incomplete || len(report.Proposals) != 2 || len(sessions) != 3 {
		t.Fatalf("final paged audit = %#v", report)
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := dbutil.BackupSQLite(ctx, f.db.DB, backup); err != nil {
		t.Fatal(err)
	}
	opts.Cursor = ""
	opts.ApplyDigest = report.Digest
	opts.BackupPath = backup
	applied, err := RunRepair(ctx, opts)
	if err != nil {
		t.Fatalf("apply with unchanged limits: %v", err)
	}
	if applied.AppliedCount != 2 {
		t.Fatalf("applied = %d, want 2", applied.AppliedCount)
	}
}

func TestUsageAuditDetectsShiftedOfficePeriod(t *testing.T) {
	ctx := context.Background()
	f := newReconcileFixture(t)
	if _, err := f.db.Exec(`UPDATE office_cost_events SET occurred_at = ? WHERE usage_event_id = 'evt-1'`,
		f.originalOccurs.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	opts := Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20}
	audit, err := RunAudit(ctx, opts, false)
	if err != nil {
		t.Fatal(err)
	}
	var mismatch bool
	for _, comparison := range audit.Comparisons {
		if comparison.Kind == "office_budget_period" && comparison.Status == statusMismatch {
			mismatch = true
		}
	}
	if !mismatch {
		t.Fatalf("shifted office period not detected: %#v", audit.Comparisons)
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := dbutil.BackupSQLite(ctx, f.db.DB, backup); err != nil {
		t.Fatal(err)
	}
	opts.ApplyDigest = audit.Digest
	opts.BackupPath = backup
	if _, err := RunRepair(ctx, opts); err == nil {
		t.Fatal("repair applied over shifted office period")
	}
}

func TestUsageAuditDetectsShiftedWorkflowStepProjection(t *testing.T) {
	ctx := context.Background()
	f := newReconcileFixture(t)
	if _, err := f.db.Exec(`UPDATE task_usage_turn_bindings SET workflow_step_id = 'step-b' WHERE binding_id = 'binding-1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO task_session_turns (id, task_session_id, task_id, started_at, metadata, created_at, updated_at)
		VALUES ('turn-1', 's1', 't1', ?, ?, ?, ?)`, f.originalOccurs,
		`{"workflow_step_id_at_start":"step-a"}`, f.originalOccurs, f.originalOccurs); err != nil {
		t.Fatal(err)
	}
	opts := Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20}
	audit, err := RunAudit(ctx, opts, false)
	if err != nil {
		t.Fatal(err)
	}
	var mismatch bool
	for _, comparison := range audit.Comparisons {
		if comparison.Kind == "workflow_step_read" && comparison.Status == statusMismatch {
			mismatch = true
		}
	}
	if !mismatch {
		t.Fatalf("shifted workflow step not detected: %#v", audit.Comparisons)
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := dbutil.BackupSQLite(ctx, f.db.DB, backup); err != nil {
		t.Fatal(err)
	}
	opts.ApplyDigest = audit.Digest
	opts.BackupPath = backup
	if _, err := RunRepair(ctx, opts); err == nil {
		t.Fatal("repair applied over shifted workflow step projection")
	}
}
