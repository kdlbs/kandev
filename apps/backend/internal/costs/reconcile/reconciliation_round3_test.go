package reconcile

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	dbutil "github.com/kandev/kandev/internal/db"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officeservice "github.com/kandev/kandev/internal/office/service"
	"github.com/kandev/kandev/internal/task/models"
)

func seedLegacyACPRow(t *testing.T, f *reconcileFixture, eventID, turnID, bindingID string, cost int64) {
	t.Helper()
	ctx := context.Background()
	if err := f.taskRepo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "s-legacy", TaskID: "t1", AgentProfileID: "agent-1",
		State: models.TaskSessionStateWaitingForInput,
	}); err != nil {
		t.Fatalf("create legacy session: %v", err)
	}
	if err := f.taskRepo.CreateTurn(ctx, &models.Turn{
		ID: turnID, TaskSessionID: "s-legacy", TaskID: "t1",
		UsageBindingID: bindingID,
		StartedAt:      f.originalOccurs, CreatedAt: f.originalOccurs, UpdatedAt: f.originalOccurs,
	}); err != nil {
		t.Fatalf("create legacy turn: %v", err)
	}
	cached, zero, out := int64(20), int64(0), int64(10)
	event := &models.TaskUsageEvent{
		UsageEventID: eventID, TaskID: "t1", SessionID: "s-legacy", TurnID: turnID,
		UsageBindingID: bindingID, AgentProfileID: "agent-1", AgentType: "opencode-acp",
		Model: "gpt-5-mini", Provider: "opencode",
		TokensIn: 100, TokensCachedRead: &cached, TokensCachedWrite: &zero, TokensOut: &out,
		TokensTotal: 130, CostSubcents: cost, CostSource: "provider_reported",
		ContractVersion: 1, OccurredAt: f.originalOccurs, CreatedAt: f.originalOccurs,
	}
	if err := f.taskRepo.CreateTaskUsageEvent(ctx, event); err != nil {
		t.Fatalf("create legacy usage event: %v", err)
	}
	usageEventID := eventID
	costSource := officemodels.CostSourceProviderReported
	contract := int64(1)
	if err := f.officeRepo.CreateCostEvent(ctx, &officemodels.CostEvent{
		SessionID: "s-legacy", TaskID: "t1", AgentProfileID: "agent-1", Model: "gpt-5-mini",
		Provider: "opencode", TokensIn: 100, TokensCachedIn: 20, CostSubcents: cost,
		UsageEventID: &usageEventID, CostSource: &costSource, CostContractVersion: &contract,
		OccurredAt: f.originalOccurs,
	}); err != nil {
		t.Fatalf("seed legacy office event: %v", err)
	}
}

func writeEvidenceLines(t *testing.T, path string, lines ...map[string]any) {
	t.Helper()
	var raw []byte
	for _, line := range lines {
		encoded, err := json.Marshal(line)
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, encoded...)
		raw = append(raw, '\n')
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func legacyHistoricalEvidence(target, eventID, turnID, bindingID string, occurred time.Time) map[string]any {
	return map[string]any{
		"id": target, "target_event_id": eventID, "workspace_id": "demo", "task_id": "t1",
		"session_id": "s-legacy", "turn_id": turnID, "agent_profile_id": "agent-1",
		"agent_type": "opencode-acp", "provider": "opencode", "model": "gpt-5-mini",
		"usage_binding_id": bindingID, "cost_currency": "USD",
		"measurement_source": "historical_boundary", "usage_completeness": "exact",
		"tokens_in": 100, "tokens_cached_read": 20, "tokens_cached_write": 0,
		"tokens_out": 10, "cost_subcents": 300, "cost_source": "provider_reported",
		"derivation": "cumulative", "provider_cumulative_before_subcents": 10250,
		"provider_cumulative_after_subcents": 10550,
		"occurred_at":                        occurred.Format(time.RFC3339Nano),
		"coverage":                           "complete",
	}
}

func TestReviewRound3LegacyHistoricalBoundaryRecovery(t *testing.T) {
	ctx := context.Background()
	t.Run("authorized legacy ACP row recovers without inventing native bindings", func(t *testing.T) {
		f := newReconcileFixture(t)
		seedLegacyACPRow(t, f, "evt-legacy", "turn-legacy", "legacy-binding-1", 500)
		var bindingsBefore int
		if err := f.db.Get(&bindingsBefore, `SELECT COUNT(*) FROM task_usage_turn_bindings`); err != nil {
			t.Fatal(err)
		}
		evidencePath := filepath.Join(t.TempDir(), "legacy.jsonl")
		writeEvidenceLines(t, evidencePath, legacyHistoricalEvidence(
			"item-legacy", "evt-legacy", "turn-legacy", "legacy-binding-1", f.originalOccurs))
		opts := Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: evidencePath, Limit: 100, MaxBytes: 1 << 20}
		audit, err := RunAudit(ctx, opts, false)
		if err != nil {
			t.Fatalf("audit: %v", err)
		}
		if len(audit.Proposals) != 1 || audit.Proposals[0].Kind != "adjust" || len(audit.Rejected) != 0 {
			t.Fatalf("legacy audit = proposals %d rejected %#v", len(audit.Proposals), audit.Rejected)
		}
		backup := filepath.Join(t.TempDir(), "backup.db")
		if err := dbutil.BackupSQLite(ctx, f.db.DB, backup); err != nil {
			t.Fatal(err)
		}
		opts.ApplyDigest = audit.Digest
		opts.BackupPath = backup
		applied, err := RunRepair(ctx, opts)
		if err != nil {
			t.Fatalf("legacy apply: %v", err)
		}
		if applied.AppliedCount != 1 {
			t.Fatalf("applied = %d, want 1", applied.AppliedCount)
		}
		rows, err := f.taskRepo.ListTaskUsageEvents(ctx, "t1", 0)
		if err != nil {
			t.Fatal(err)
		}
		var legacyCost int64
		for _, row := range rows {
			if row.UsageEventID == "evt-legacy" {
				legacyCost = row.CostSubcents
				if row.UsageBindingID != "legacy-binding-1" {
					t.Fatalf("legacy row binding = %q, want preserved", row.UsageBindingID)
				}
			}
		}
		if legacyCost != 300 {
			t.Fatalf("effective legacy cost = %d, want 300", legacyCost)
		}
		if got := officeTotal(t, f); got != 911 {
			t.Fatalf("office total after legacy apply = %d, want 911", got)
		}
		var bindingsAfter int
		if err := f.db.Get(&bindingsAfter, `SELECT COUNT(*) FROM task_usage_turn_bindings`); err != nil || bindingsAfter != bindingsBefore {
			t.Fatalf("native bindings after apply = %d want %d err=%v", bindingsAfter, bindingsBefore, err)
		}
		undoDry, err := RunUndo(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RunUndo(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, ApplyDigest: undoDry.InverseDigest, BackupPath: backup}); err != nil {
			t.Fatalf("legacy undo: %v", err)
		}
		var restored int64
		if err := f.db.Get(&restored, `SELECT COALESCE(SUM(cost_subcents), 0) FROM task_usage_events WHERE task_id = 't1'`); err != nil || restored != 1111 {
			t.Fatalf("raw task cost after legacy undo = %d err=%v, want 1111", restored, err)
		}
	})

	t.Run("missing legacy turn binding stays blocked", func(t *testing.T) {
		f := newReconcileFixture(t)
		ctx := context.Background()
		seedLegacyACPRow(t, f, "evt-legacy", "turn-legacy", "legacy-binding-1", 500)
		// Deliberately remove the task_session_turns row carrying the binding.
		if _, err := f.db.Exec(`DELETE FROM task_session_turns WHERE id = 'turn-legacy'`); err != nil {
			t.Fatal(err)
		}
		evidencePath := filepath.Join(t.TempDir(), "legacy-missing.jsonl")
		writeEvidenceLines(t, evidencePath, legacyHistoricalEvidence(
			"item-legacy-missing", "evt-legacy", "turn-legacy", "legacy-binding-1", f.originalOccurs))
		audit, err := RunAudit(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: evidencePath, Limit: 100, MaxBytes: 1 << 20}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(audit.Proposals) != 0 || !audit.blocked || len(audit.Rejected) == 0 ||
			audit.Rejected[0].Reason != unverifiedLegacyBinding {
			t.Fatalf("missing legacy binding audit = proposals %d blocked %v rejected %#v",
				len(audit.Proposals), audit.blocked, audit.Rejected)
		}
	})

	t.Run("historical boundary cannot invent native response identity", func(t *testing.T) {
		f := newReconcileFixture(t)
		seedLegacyACPRow(t, f, "evt-legacy", "turn-legacy", "legacy-binding-1", 500)
		item := legacyHistoricalEvidence("item-invented", "evt-legacy", "turn-legacy", "legacy-binding-1", f.originalOccurs)
		item["provider_response_id"] = "invented-response"
		evidencePath := filepath.Join(t.TempDir(), "legacy-invented.jsonl")
		writeEvidenceLines(t, evidencePath, item)
		audit, err := RunAudit(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			EvidencePath: evidencePath, Limit: 100, MaxBytes: 1 << 20}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(audit.Proposals) != 0 || !audit.blocked {
			t.Fatalf("invented response audit = proposals %d blocked %v rejected %#v",
				len(audit.Proposals), audit.blocked, audit.Rejected)
		}
	})
}

func seedMoveToDestinationWithPendingObligation(t *testing.T, f *reconcileFixture) string {
	t.Helper()
	ctx := context.Background()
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
	var obligationID string
	if err := f.db.Get(&obligationID, `SELECT obligation_id FROM task_usage_office_obligations
		WHERE usage_event_id = 'evt-2' AND task_id = 't1'`); err != nil {
		t.Fatalf("read pending obligation: %v", err)
	}
	return obligationID
}

func applyEvt2MoveToS2(t *testing.T, f *reconcileFixture) (Options, *Report, string) {
	t.Helper()
	ctx := context.Background()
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
		"occurred_at":                        f.originalOccurs.Format(time.RFC3339Nano),
		"coverage":                           "complete",
	})
	evidencePath := filepath.Join(t.TempDir(), "move-payload.jsonl")
	if err := os.WriteFile(evidencePath, append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: evidencePath, Limit: 100, MaxBytes: 1 << 20}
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
	return opts, applied, backup
}

func TestReviewRound3MoveUpdatesOfficeObligationPayloadRetryAndUndo(t *testing.T) {
	ctx := context.Background()
	t.Run("pending move undo restores payload before delivery", func(t *testing.T) {
		f := newReconcileFixture(t)
		obligationID := seedMoveToDestinationWithPendingObligation(t, f)
		_, applied, backup := applyEvt2MoveToS2(t, f)
		events, err := f.taskRepo.ListTaskUsageEvents(ctx, "t1", 0)
		if err != nil || len(events) != 2 {
			t.Fatalf("same-task move hid the usage row: events=%+v err=%v", events, err)
		}
		cursors, err := f.taskRepo.ListSessionUsageTurnCursors(ctx, "s2", 0, 1)
		if err != nil || len(cursors) != 1 || cursors[0].TurnID != "turn-1" {
			t.Fatalf("recovered turn cursor = %+v, err=%v", cursors, err)
		}
		next, err := f.taskRepo.ListSessionUsageTurnCursors(ctx, "s2", cursors[0].Cursor, 1)
		if err != nil || len(next) != 0 {
			t.Fatalf("recovered turn repeated after cursor: %+v, err=%v", next, err)
		}
		moved, err := f.officeRepo.GetUsageObligation(ctx, obligationID)
		if err != nil || moved == nil {
			t.Fatalf("moved obligation = %#v err=%v", moved, err)
		}
		if moved.Status != "pending" || moved.TaskID != "t1" || moved.SessionID != "s2" || moved.TurnID != "turn-1" {
			t.Fatalf("moved obligation columns = %#v, want pending destination s2", moved)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(moved.Payload), &payload); err != nil {
			t.Fatalf("moved obligation payload JSON: %v", err)
		}
		if payload["task_id"] != "t1" || payload["session_id"] != "s2" || payload["turn_id"] != "turn-1" ||
			payload["usage_event_id"] != "evt-2" || payload["cost_subcents"] != float64(111) ||
			payload["tokens_in"] != float64(100) {
			t.Fatalf("moved obligation payload = %#v, want destination ownership and preserved amounts", payload)
		}
		undoDry, err := RunUndo(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RunUndo(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, ApplyDigest: undoDry.InverseDigest, BackupPath: backup}); err != nil {
			t.Fatalf("move undo before retry: %v", err)
		}
		restored, err := f.officeRepo.GetUsageObligation(ctx, obligationID)
		if err != nil || restored == nil || restored.Status != "pending" || restored.SessionID != "s1" {
			t.Fatalf("restored obligation = %#v err=%v, want pending source s1", restored, err)
		}
		var restoredPayload map[string]any
		if err := json.Unmarshal([]byte(restored.Payload), &restoredPayload); err != nil {
			t.Fatal(err)
		}
		if restoredPayload["session_id"] != "s1" || restoredPayload["turn_id"] != "turn-1" {
			t.Fatalf("restored payload = %#v, want source ownership", restoredPayload)
		}
	})

	t.Run("delivery retry after move projects to destination and undo reverses", func(t *testing.T) {
		f := newReconcileFixture(t)
		obligationID := seedMoveToDestinationWithPendingObligation(t, f)
		_, applied, backup := applyEvt2MoveToS2(t, f)
		officeSvc := officeservice.NewService(officeservice.ServiceOptions{Repo: f.officeRepo, Logger: logger.Default()})
		delivered, err := officeSvc.DeliverPendingUsageObligations(ctx, "demo")
		if err != nil || delivered == 0 {
			t.Fatalf("delivery after move delivered=%d err=%v", delivered, err)
		}
		settled, err := f.officeRepo.GetUsageObligation(ctx, obligationID)
		if err != nil || settled == nil || settled.Status != "delivered" {
			t.Fatalf("delivered obligation = %#v err=%v, want settled", settled, err)
		}
		var movedSession string
		if err := f.db.Get(&movedSession, `SELECT session_id FROM office_cost_events WHERE usage_event_id = 'evt-2'`); err != nil || movedSession != "s2" {
			t.Fatalf("office event after move session = %q err=%v, want s2", movedSession, err)
		}
		undoDry, err := RunUndo(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RunUndo(ctx, Options{DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
			ReceiptID: applied.ReceiptID, ApplyDigest: undoDry.InverseDigest, BackupPath: backup}); err != nil {
			t.Fatalf("move undo after delivery: %v", err)
		}
		if err := f.db.Get(&movedSession, `SELECT session_id FROM office_cost_events WHERE usage_event_id = 'evt-2'`); err != nil || movedSession != "s1" {
			t.Fatalf("office event after undo session = %q err=%v, want s1", movedSession, err)
		}
		if _, _, _, cost := effectiveSessionRollup(t, f); cost != 611 {
			t.Fatalf("source session cost after move+undo = %d, want 611", cost)
		}
	})
}
