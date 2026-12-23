package sqlite

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/task/models"
)

func TestInterruptedUsageRecovery(t *testing.T) {
	ctx := context.Background()
	repo := newUsageEventsTestRepo(t)
	createUsageEventsTestTask(t, repo, "task-interrupted")
	createUsageEventsTestSession(t, repo, "session-interrupted", "task-interrupted")
	base := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	seedInterruptedUsageTurn(t, repo, "task-interrupted", "session-interrupted", base, "turn-1", 0, "binding-1", "model-one", true)
	seedInterruptedUsageTurn(t, repo, "task-interrupted", "session-interrupted", base, "turn-2", 2, "binding-2", "model-two", true)
	seedInterruptedUsageTurn(t, repo, "task-interrupted", "session-interrupted", base, "turn-3", 4, "binding-3", "model-three", true)
	acceptInterruptedUsageEvent(t, repo, interruptedUsageEvent("event-1", "turn-1", 1000, base.Add(2*time.Minute)))

	current := interruptedUsageEvent("event-3", "turn-3", 6000, base.Add(6*time.Minute))
	current.CounterBaselinePresent = true
	current.CounterBaselineSubcents = 5000
	acceptInterruptedUsageEvent(t, repo, current)

	rows, err := repo.ListTaskUsageEvents(ctx, "task-interrupted", 0)
	if err != nil {
		t.Fatalf("list usage rows: %v", err)
	}
	var recovered *models.TaskUsageEvent
	for _, row := range rows {
		if row.TurnID == "turn-2" && row.UsageCompleteness == interruptedUsageCompleteness {
			recovered = row
		}
	}
	if recovered == nil {
		t.Fatal("interrupted turn has no partial recovery row")
	}
	if recovered.CostSubcents != 4000 || recovered.CostSource != interruptedUsageProviderCost ||
		recovered.TokensIn != 0 || recovered.TokensOut != nil || recovered.UsageBindingID != "binding-2" || recovered.Model != "model-two" {
		t.Fatalf("recovered row = %+v, want cost-only 4000 on turn-2 with its binding and model", recovered)
	}
	if got := usageCostForTurn(t, repo, "turn-3"); got != 1000 {
		t.Fatalf("resumed turn cost = %d, want 1000", got)
	}
	if got := usageCostForTask(t, repo, "task-interrupted"); got != 6000 {
		t.Fatalf("task cost after recovery = %d, want 6000", got)
	}

	duplicate, err := repo.AcceptTaskUsageEvent(ctx, current)
	if err != nil || duplicate.Status != models.UsageAcceptanceDuplicate {
		t.Fatalf("retry acceptance = %+v, %v; want duplicate", duplicate, err)
	}
	late := interruptedUsageEvent("event-2-late", "turn-2", 5000, base.Add(7*time.Minute))
	late.TokensIn, late.TokensTotal = 12, 12
	lateAcceptance, err := repo.AcceptTaskUsageEvent(ctx, late)
	if err != nil || lateAcceptance.Status != models.UsageAcceptanceGap || lateAcceptance.Reason != counterDecreaseGap {
		t.Fatalf("late terminal acceptance = %+v, %v; want counter decrease gap", lateAcceptance, err)
	}
	if got := usageCostForTask(t, repo, "task-interrupted"); got != 6000 {
		t.Fatalf("task cost after late terminal = %d, want 6000", got)
	}
	if got := usageCostForTurn(t, repo, "turn-2"); got != 4000 {
		t.Fatalf("interrupted turn cost after late tokens = %d, want 4000", got)
	}
	var obligations, rowsCount int
	if err := repo.db.Get(&obligations, `SELECT COUNT(*) FROM task_usage_office_obligations`); err != nil {
		t.Fatalf("count Office obligations: %v", err)
	}
	if err := repo.db.Get(&rowsCount, `SELECT COUNT(*) FROM task_usage_events`); err != nil {
		t.Fatalf("count usage rows: %v", err)
	}
	if obligations != rowsCount {
		t.Fatalf("Office obligations = %d, usage rows = %d; want one obligation per row", obligations, rowsCount)
	}
}

func TestInterruptedUsageRecoveryWithoutTurnOwnerRecordsGap(t *testing.T) {
	ctx := context.Background()
	repo := newUsageEventsTestRepo(t)
	const taskID, sessionID = "task-ownerless-gap", "session-ownerless-gap"
	createUsageEventsTestTask(t, repo, taskID)
	createUsageEventsTestSession(t, repo, sessionID, taskID)
	base := time.Date(2026, 12, 22, 10, 30, 0, 0, time.UTC)
	seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "ownerless-predecessor", 0, "", "", true)
	seedInterruptedUsageEventForTask(
		t, repo, taskID, sessionID, "ownerless-predecessor", 1000, "epoch-1", false, 0, base.Add(2*time.Minute),
	)

	current := interruptedUsageEvent("event-ownerless-current", "", 2000, base.Add(4*time.Minute))
	current.TaskID, current.SessionID = taskID, sessionID
	current.CounterKey = interruptedUsageCounterKey(sessionID, current.CounterEpoch)
	current.CounterBaselinePresent, current.CounterBaselineSubcents = true, 1500
	if _, err := repo.AcceptTaskUsageEvent(ctx, current); err != nil {
		t.Fatalf("accept ownerless current event: %v", err)
	}

	var gaps int
	if err := repo.db.Get(&gaps, repo.db.Rebind(`
		SELECT COUNT(*) FROM task_usage_receipts
		 WHERE task_id = ? AND session_id = ? AND status = ? AND reason = ?
		   AND counter_high_water = ?
	`), taskID, sessionID, models.UsageAcceptanceGap, interruptedUsageGapReason, 1500); err != nil {
		t.Fatalf("count unattributed interval gaps: %v", err)
	}
	if gaps != 1 {
		t.Fatalf("ownerless interval gaps = %d, want 1", gaps)
	}
	var currentCost int64
	if err := repo.db.Get(&currentCost, repo.db.Rebind(`
		SELECT cost_subcents FROM task_usage_events WHERE usage_event_id = ?
	`), current.UsageEventID); err != nil {
		t.Fatalf("read current event cost: %v", err)
	}
	if currentCost != 500 {
		t.Fatalf("current event cost = %d, want its 500 above the restored baseline", currentCost)
	}
}

func TestInterruptedUsageRecoveryLeavesModelEmptyForMalformedTurnMetadata(t *testing.T) {
	ctx := context.Background()
	repo := newUsageEventsTestRepo(t)
	const taskID, sessionID = "task-malformed-model", "session-malformed-model"
	createUsageEventsTestTask(t, repo, taskID)
	createUsageEventsTestSession(t, repo, sessionID, taskID)
	base := time.Date(2026, 12, 22, 10, 45, 0, 0, time.UTC)
	seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "model-predecessor", 0, "", "", true)
	seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "model-candidate", 2, "", "candidate-model", true)
	seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "model-current", 4, "", "current-model", true)
	if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE task_session_turns SET metadata = ? WHERE id = ?`), "{bad", "model-candidate"); err != nil {
		t.Fatalf("set malformed turn metadata: %v", err)
	}
	seedInterruptedUsageEventForTask(t, repo, taskID, sessionID, "model-predecessor", 1000, "epoch-1", false, 0, base.Add(2*time.Minute))

	current := interruptedUsageEvent("event-malformed-model-current", "model-current", 6000, base.Add(6*time.Minute))
	current.TaskID, current.SessionID = taskID, sessionID
	current.CounterKey = interruptedUsageCounterKey(sessionID, current.CounterEpoch)
	current.CounterBaselinePresent, current.CounterBaselineSubcents = true, 5000
	acceptInterruptedUsageEvent(t, repo, current)

	rows, err := repo.ListTaskUsageEvents(ctx, taskID, 0)
	if err != nil {
		t.Fatalf("list usage rows: %v", err)
	}
	for _, row := range rows {
		if row.TurnID == "model-candidate" && row.UsageCompleteness == interruptedUsageCompleteness {
			if row.Model != "" {
				t.Fatalf("recovered model = %q, want empty for malformed turn metadata", row.Model)
			}
			return
		}
	}
	t.Fatal("interrupted turn has no partial recovery row")
}

func TestInterruptedUsageRecoveryAmbiguity(t *testing.T) {
	tests := []struct {
		name            string
		predecessor     bool
		candidateCount  int
		counterExists   bool
		observed        bool
		baseline        bool
		newEpoch        bool
		decrease        bool
		wantGap         string
		wantCurrentCost int64
	}{
		{name: "no candidate", predecessor: true, candidateCount: 0, counterExists: true, observed: true, baseline: true, wantGap: interruptedUsageGapReason},
		{name: "multiple candidates", predecessor: true, candidateCount: 2, counterExists: true, observed: true, baseline: true, wantGap: interruptedUsageGapReason},
		{name: "no predecessor", candidateCount: 1, baseline: true, wantGap: interruptedUsageGapReason},
		{name: "unobserved counter", predecessor: true, candidateCount: 1, counterExists: true, observed: false, baseline: true, wantGap: "unknown_counter_interval"},
		{name: "missing baseline", candidateCount: 1, wantGap: "missing_baseline"},
		{name: "restored without baseline and no candidate", predecessor: true, counterExists: true, observed: true, wantCurrentCost: 5000},
		{name: "restored without baseline and one candidate", predecessor: true, candidateCount: 1, counterExists: true, observed: true, wantGap: "unknown_counter_interval"},
		{name: "new epoch", predecessor: true, candidateCount: 1, counterExists: true, observed: true, baseline: true, newEpoch: true, wantGap: interruptedUsageGapReason},
		{name: "counter decrease", predecessor: true, candidateCount: 1, counterExists: true, observed: true, baseline: true, decrease: true, wantGap: counterDecreaseGap},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			repo := newUsageEventsTestRepo(t)
			taskID, sessionID := "task-ambiguity", "session-ambiguity"
			createUsageEventsTestTask(t, repo, taskID)
			createUsageEventsTestSession(t, repo, sessionID, taskID)
			base := time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC)
			turnNumber := 1
			if test.predecessor {
				seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "turn-1", 0, "", "", true)
				seedInterruptedUsageEventForTask(t, repo, taskID, sessionID, "turn-1", 1000, "epoch-1", false, 0, base.Add(2*time.Minute))
				turnNumber = 2
			}
			for index := 0; index < test.candidateCount; index++ {
				seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, fmt.Sprintf("turn-%d", turnNumber+index), turnNumber+index, "", "", true)
			}
			currentNumber := turnNumber + test.candidateCount
			seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, fmt.Sprintf("turn-%d", currentNumber), currentNumber, "", "", true)

			if test.counterExists && test.predecessor {
				observed := 1
				if !test.observed {
					observed = 0
				}
				if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE task_usage_counters SET observed = ? WHERE counter_key = ?`), observed, interruptedUsageCounterKey(sessionID, "epoch-1")); err != nil {
					t.Fatalf("set observed state: %v", err)
				}
			}
			epoch := "epoch-1"
			if test.newEpoch {
				epoch = "epoch-2"
			}
			amount := int64(6000)
			if test.decrease {
				amount = 900
			}
			baselinePresent := test.baseline
			current := interruptedUsageEvent(fmt.Sprintf("current-%s", test.name), fmt.Sprintf("turn-%d", currentNumber), amount, base.Add(time.Duration(currentNumber*2+2)*time.Minute))
			current.CounterEpoch = epoch
			current.CounterKey = interruptedUsageCounterKey(sessionID, epoch)
			current.TaskID, current.SessionID = taskID, sessionID
			current.CounterBaselinePresent = baselinePresent
			current.CounterBaselineSubcents = 5000
			if !baselinePresent {
				current.CounterStartMode = "restored"
			}
			_, err := repo.AcceptTaskUsageEvent(ctx, current)
			if err != nil {
				t.Fatalf("accept current event: %v", err)
			}

			var reason string
			err = repo.db.Get(&reason, repo.db.Rebind(`SELECT reason FROM task_usage_receipts WHERE usage_event_id = ? ORDER BY created_at DESC LIMIT 1`),
				uuidUsageEventIDForRecoveryGap(test.name, current.UsageEventID))
			if test.wantGap == interruptedUsageGapReason {
				if err != nil || reason != interruptedUsageGapReason {
					t.Fatalf("gap receipt reason = %q, %v; want %q", reason, err, interruptedUsageGapReason)
				}
			} else if test.wantGap == "missing_baseline" || test.wantGap == "unknown_counter_interval" || test.wantGap == counterDecreaseGap {
				if err := repo.db.Get(&reason, repo.db.Rebind(`SELECT reason FROM task_usage_receipts WHERE usage_event_id = ? ORDER BY created_at DESC LIMIT 1`), current.UsageEventID); err != nil || reason != test.wantGap {
					t.Fatalf("current receipt reason = %q, %v; want %q", reason, err, test.wantGap)
				}
			}
			var recovered int
			if err := repo.db.Get(&recovered, repo.db.Rebind(`SELECT COUNT(*) FROM task_usage_events WHERE turn_id != ? AND usage_completeness = ?`), current.TurnID, interruptedUsageCompleteness); err != nil {
				t.Fatalf("count recovered rows: %v", err)
			}
			if recovered != 0 {
				t.Fatalf("recovered rows = %d, want 0 for ambiguous interval", recovered)
			}
			if test.wantCurrentCost > 0 {
				if got := usageCostForTurn(t, repo, current.TurnID); got != test.wantCurrentCost {
					t.Fatalf("current turn cost = %d, want %d", got, test.wantCurrentCost)
				}
			}
		})
	}
}

func TestInterruptedUsageGapReceiptIsCounterPredecessor(t *testing.T) {
	for _, includeSecondCandidate := range []bool{false, true} {
		name := "gap prevents attribution to earlier interrupted turn"
		if includeSecondCandidate {
			name = "gap leaves the later interrupted turn as sole candidate"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := newUsageEventsTestRepo(t)
			const taskID, sessionID = "task-gap-predecessor", "session-gap-predecessor"
			createUsageEventsTestTask(t, repo, taskID)
			createUsageEventsTestSession(t, repo, sessionID, taskID)
			base := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
			seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "turn-1", 0, "", "", true)
			seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "turn-2", 2, "", "", true)
			seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "turn-3", 4, "", "", true)
			seedInterruptedUsageEventForTask(t, repo, taskID, sessionID, "turn-1", 1000, "epoch-1", false, 0, base.Add(2*time.Minute))

			if includeSecondCandidate {
				seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "turn-4", 6, "", "", true)
				seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "turn-5", 8, "", "", true)
			} else {
				seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "turn-4", 6, "", "", true)
			}

			counterKey := interruptedUsageCounterKey(sessionID, "epoch-1")
			if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE task_usage_counters SET observed = 0 WHERE counter_key = ?`), counterKey); err != nil {
				t.Fatalf("mark counter interval unknown: %v", err)
			}
			gapEvent := interruptedUsageEvent("event-turn-3-gap", "turn-3", 5000, base.Add(5*time.Minute))
			gapEvent.TaskID, gapEvent.SessionID = taskID, sessionID
			gapEvent.CounterKey = counterKey
			gapEvent.CounterStartMode = "restored"
			gapEvent.TokensIn, gapEvent.TokensTotal = 8, 8
			gap, err := repo.AcceptTaskUsageEvent(ctx, gapEvent)
			if err != nil || gap.Status != models.UsageAcceptanceGap || gap.Reason != "unknown_counter_interval" {
				t.Fatalf("gap acceptance = %+v, %v; want unknown counter interval", gap, err)
			}

			currentTurnID := "turn-4"
			currentAt := base.Add(7 * time.Minute)
			if includeSecondCandidate {
				currentTurnID, currentAt = "turn-5", base.Add(9*time.Minute)
			}
			current := interruptedUsageEvent("event-current", currentTurnID, 9000, currentAt)
			current.TaskID, current.SessionID = taskID, sessionID
			current.CounterKey = counterKey
			current.CounterBaselinePresent, current.CounterBaselineSubcents = true, 8000
			if _, err := repo.AcceptTaskUsageEvent(ctx, current); err != nil {
				t.Fatalf("accept resumed event: %v", err)
			}

			if got := usageCostForTurn(t, repo, "turn-2"); got != 0 {
				t.Fatalf("earlier interrupted turn cost = %d, want 0", got)
			}
			if includeSecondCandidate {
				if got := usageCostForTurn(t, repo, "turn-4"); got != 3000 {
					t.Fatalf("later interrupted turn cost = %d, want 3000", got)
				}
				if got := usageCostForTask(t, repo, taskID); got != 5000 {
					t.Fatalf("task cost = %d, want 5000", got)
				}
			} else if got := usageCostForTurn(t, repo, "turn-4"); got != 1000 {
				t.Fatalf("current turn cost = %d, want 1000", got)
			}
		})
	}
}

func TestInterruptedUsageUnchangedReceiptIsCounterPredecessor(t *testing.T) {
	repo := newUsageEventsTestRepo(t)
	const taskID, sessionID = "task-unchanged-predecessor", "session-unchanged-predecessor"
	createUsageEventsTestTask(t, repo, taskID)
	createUsageEventsTestSession(t, repo, sessionID, taskID)
	base := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	for index, turnID := range []string{"turn-1", "turn-2", "turn-3", "turn-4", "turn-5"} {
		seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, turnID, index*2, "", "", true)
	}
	seedInterruptedUsageEventForTask(t, repo, taskID, sessionID, "turn-1", 1000, "epoch-1", false, 0, base.Add(2*time.Minute))

	unchanged := interruptedUsageEvent("event-turn-3-unchanged", "turn-3", 1000, base.Add(5*time.Minute))
	unchanged.TaskID, unchanged.SessionID = taskID, sessionID
	unchanged.CounterKey = interruptedUsageCounterKey(sessionID, unchanged.CounterEpoch)
	acceptInterruptedUsageEvent(t, repo, unchanged)

	current := interruptedUsageEvent("event-turn-5-restored", "turn-5", 2000, base.Add(10*time.Minute))
	current.TaskID, current.SessionID = taskID, sessionID
	current.CounterKey = interruptedUsageCounterKey(sessionID, current.CounterEpoch)
	current.CounterBaselinePresent, current.CounterBaselineSubcents = true, 1500
	acceptInterruptedUsageEvent(t, repo, current)

	if got := usageCostForTurn(t, repo, "turn-3"); got != 0 {
		t.Fatalf("unchanged endpoint turn cost = %d, want measured zero", got)
	}
	if got := usageCostForTurn(t, repo, "turn-2"); got != 0 {
		t.Fatalf("earlier interrupted turn cost = %d, want 0", got)
	}
	if got := usageCostForTurn(t, repo, "turn-4"); got != 500 {
		t.Fatalf("later interrupted turn cost = %d, want recovered 500", got)
	}
	if got := usageCostForTurn(t, repo, "turn-5"); got != 500 {
		t.Fatalf("current turn cost = %d, want its 500 above baseline", got)
	}
	var gaps int
	if err := repo.db.Get(&gaps, repo.db.Rebind(`SELECT COUNT(*) FROM task_usage_receipts WHERE task_id = ? AND turn_id = ? AND status = ? AND reason = ?`),
		taskID, "turn-5", models.UsageAcceptanceGap, interruptedUsageGapReason); err != nil {
		t.Fatalf("count unattributed interval gaps: %v", err)
	}
	if gaps != 0 {
		t.Fatalf("unattributed interval gap receipts = %d, want 0", gaps)
	}
}

func TestInterruptedUsageUnchangedReceiptPreventsEarlierTurnRecovery(t *testing.T) {
	repo := newUsageEventsTestRepo(t)
	const taskID, sessionID = "task-unchanged-no-candidate", "session-unchanged-no-candidate"
	createUsageEventsTestTask(t, repo, taskID)
	createUsageEventsTestSession(t, repo, sessionID, taskID)
	base := time.Date(2026, 12, 22, 13, 30, 0, 0, time.UTC)
	for index, turnID := range []string{"turn-1", "turn-2", "turn-3", "turn-4"} {
		seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, turnID, index*2, "", "", true)
	}
	seedInterruptedUsageEventForTask(t, repo, taskID, sessionID, "turn-1", 1000, "epoch-1", false, 0, base.Add(2*time.Minute))

	unchanged := interruptedUsageEvent("event-turn-3-unchanged", "turn-3", 1000, base.Add(5*time.Minute))
	unchanged.TaskID, unchanged.SessionID = taskID, sessionID
	unchanged.CounterKey = interruptedUsageCounterKey(sessionID, unchanged.CounterEpoch)
	acceptInterruptedUsageEvent(t, repo, unchanged)

	current := interruptedUsageEvent("event-turn-4-restored", "turn-4", 1500, base.Add(8*time.Minute))
	current.TaskID, current.SessionID = taskID, sessionID
	current.CounterKey = interruptedUsageCounterKey(sessionID, current.CounterEpoch)
	current.CounterBaselinePresent, current.CounterBaselineSubcents = true, 1500
	acceptInterruptedUsageEvent(t, repo, current)

	if got := usageCostForTurn(t, repo, "turn-3"); got != 0 {
		t.Fatalf("unchanged endpoint turn cost = %d, want measured zero", got)
	}
	if got := usageCostForTurn(t, repo, "turn-2"); got != 0 {
		t.Fatalf("earlier interrupted turn cost = %d, want 0", got)
	}
	if got := usageCostForTurn(t, repo, "turn-4"); got != 0 {
		t.Fatalf("current turn cost = %d, want 0 above its baseline", got)
	}
	var gaps int
	if err := repo.db.Get(&gaps, repo.db.Rebind(`SELECT COUNT(*) FROM task_usage_receipts WHERE task_id = ? AND turn_id = ? AND status = ? AND reason = ?`),
		taskID, "turn-4", models.UsageAcceptanceGap, interruptedUsageGapReason); err != nil {
		t.Fatalf("count unattributed interval gaps: %v", err)
	}
	if gaps != 1 {
		t.Fatalf("unattributed interval gap receipts = %d, want 1", gaps)
	}
}

func TestInterruptedUsageZeroCostReceiptIsCounterPredecessor(t *testing.T) {
	repo := newUsageEventsTestRepo(t)
	const taskID, sessionID = "task-zero-predecessor", "session-zero-predecessor"
	createUsageEventsTestTask(t, repo, taskID)
	createUsageEventsTestSession(t, repo, sessionID, taskID)
	base := time.Date(2026, 12, 22, 14, 0, 0, 0, time.UTC)
	seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "turn-1", 0, "", "", true)
	seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "turn-2", 2, "", "", true)
	seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "turn-3", 4, "", "", true)
	seedInterruptedUsageEventForTask(t, repo, taskID, sessionID, "turn-1", 0, "epoch-1", false, 0, base.Add(2*time.Minute))

	current := interruptedUsageEvent("event-zero-current", "turn-3", 2000, base.Add(6*time.Minute))
	current.TaskID, current.SessionID = taskID, sessionID
	current.CounterKey = interruptedUsageCounterKey(sessionID, current.CounterEpoch)
	current.CounterBaselinePresent, current.CounterBaselineSubcents = true, 1000
	acceptInterruptedUsageEvent(t, repo, current)

	if got := usageCostForTurn(t, repo, "turn-1"); got != 0 {
		t.Fatalf("zero-cost starting turn cost = %d, want measured zero", got)
	}
	if got := usageCostForTurn(t, repo, "turn-2"); got != 1000 {
		t.Fatalf("interrupted turn cost = %d, want recovered 1000", got)
	}
	if got := usageCostForTurn(t, repo, "turn-3"); got != 1000 {
		t.Fatalf("current turn cost = %d, want its 1000 above baseline", got)
	}
	var gaps int
	if err := repo.db.Get(&gaps, repo.db.Rebind(`SELECT COUNT(*) FROM task_usage_receipts WHERE task_id = ? AND status = ? AND reason = ?`),
		taskID, models.UsageAcceptanceGap, interruptedUsageGapReason); err != nil {
		t.Fatalf("count unattributed interval gaps: %v", err)
	}
	if gaps != 0 {
		t.Fatalf("unattributed interval gap receipts = %d, want 0", gaps)
	}
}

func TestInterruptedUsageRecoveryRollsBackWithCurrentEvent(t *testing.T) {
	repo := newUsageEventsTestRepo(t)
	createUsageEventsTestTask(t, repo, "task-interrupted-rollback")
	createUsageEventsTestSession(t, repo, "session-interrupted-rollback", "task-interrupted-rollback")
	base := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	seedInterruptedUsageTurn(t, repo, "task-interrupted-rollback", "session-interrupted-rollback", base, "rollback-turn-1", 0, "", "", true)
	seedInterruptedUsageTurn(t, repo, "task-interrupted-rollback", "session-interrupted-rollback", base, "rollback-turn-2", 2, "", "", true)
	seedInterruptedUsageTurn(t, repo, "task-interrupted-rollback", "session-interrupted-rollback", base, "rollback-turn-3", 4, "", "", true)
	seedInterruptedUsageEventForTask(t, repo, "task-interrupted-rollback", "session-interrupted-rollback", "rollback-turn-1", 1000, "epoch-1", false, 0, base.Add(2*time.Minute))
	if _, err := repo.db.Exec(`CREATE TRIGGER fail_current_interrupted_usage BEFORE INSERT ON task_usage_events WHEN NEW.usage_event_id = 'event-rollback-current' BEGIN SELECT RAISE(ABORT, 'injected current usage failure'); END`); err != nil {
		t.Fatalf("create failing trigger: %v", err)
	}
	current := interruptedUsageEvent("event-rollback-current", "rollback-turn-3", 6000, base.Add(6*time.Minute))
	current.TaskID, current.SessionID = "task-interrupted-rollback", "session-interrupted-rollback"
	current.CounterKey = interruptedUsageCounterKey(current.SessionID, current.CounterEpoch)
	current.CounterBaselinePresent, current.CounterBaselineSubcents = true, 5000
	if _, err := repo.AcceptTaskUsageEvent(context.Background(), current); err == nil {
		t.Fatal("accept current event succeeded despite the trigger")
	}
	if got := countTaskUsageEventRows(t, repo); got != 1 {
		t.Fatalf("rows after rollback = %d, want only predecessor row", got)
	}
	if got := usageCostForTask(t, repo, "task-interrupted-rollback"); got != 1000 {
		t.Fatalf("cost after rollback = %d, want 1000", got)
	}
	var counterHighWater int64
	if err := repo.db.Get(&counterHighWater, repo.db.Rebind(`SELECT high_water FROM task_usage_counters WHERE counter_key = ?`), interruptedUsageCounterKey("session-interrupted-rollback", "epoch-1")); err != nil {
		t.Fatalf("read counter: %v", err)
	}
	if counterHighWater != 1000 {
		t.Fatalf("counter after rollback = %d, want 1000", counterHighWater)
	}
	if _, err := repo.db.Exec(`DROP TRIGGER fail_current_interrupted_usage`); err != nil {
		t.Fatalf("drop failing trigger: %v", err)
	}
	if _, err := repo.AcceptTaskUsageEvent(context.Background(), current); err != nil {
		t.Fatalf("retry current event: %v", err)
	}
	if got := usageCostForTask(t, repo, "task-interrupted-rollback"); got != 6000 {
		t.Fatalf("cost after retry = %d, want 6000", got)
	}
}

func seedInterruptedUsageTurn(
	t *testing.T,
	repo *Repository,
	taskID string,
	sessionID string,
	base time.Time,
	id string,
	minute int,
	bindingID string,
	model string,
	completed bool,
) {
	t.Helper()
	startedAt := base.Add(time.Duration(minute) * time.Minute)
	turn := &models.Turn{
		ID: id, TaskID: taskID, TaskSessionID: sessionID,
		UsageBindingID: bindingID, StartedAt: startedAt, CreatedAt: startedAt,
	}
	if model != "" {
		turn.Metadata = map[string]interface{}{
			models.TurnMetaKeyRuntimeConfigSnapshot: models.TurnRuntimeConfigSnapshot{Model: model},
		}
	}
	if completed {
		completedAt := startedAt.Add(time.Minute)
		turn.CompletedAt = &completedAt
	}
	if err := repo.CreateTurn(context.Background(), turn); err != nil {
		t.Fatalf("create turn %s: %v", id, err)
	}
}

func seedInterruptedUsageEventForTask(
	t *testing.T,
	repo *Repository,
	taskID, sessionID, turnID string,
	cumulative int64,
	epoch string,
	baselinePresent bool,
	baseline int64,
	occurredAt time.Time,
) {
	t.Helper()
	event := interruptedUsageEvent("event-"+turnID, turnID, cumulative, occurredAt)
	event.TaskID, event.SessionID = taskID, sessionID
	event.CounterEpoch = epoch
	event.CounterKey = interruptedUsageCounterKey(sessionID, epoch)
	event.CounterBaselinePresent = baselinePresent
	event.CounterBaselineSubcents = baseline
	acceptInterruptedUsageEvent(t, repo, event)
}

func interruptedUsageEvent(eventID, turnID string, cumulative int64, occurredAt time.Time) *models.TaskUsageEvent {
	value := cumulative
	return &models.TaskUsageEvent{
		UsageEventID: eventID, DedupeKey: eventID,
		TaskID: "task-interrupted", SessionID: "session-interrupted", TurnID: turnID,
		AgentProfileID: "profile", AgentType: "opencode-acp", Model: "model-current", Provider: "opencode",
		CounterKey:  interruptedUsageCounterKey("session-interrupted", "epoch-1"),
		CounterMode: "cumulative", CounterCurrency: "USD", CounterEpoch: "epoch-1",
		CumulativeCostCents: &value, CostSource: interruptedUsageProviderCost, ContractVersion: 1,
		OccurredAt: occurredAt, CreatedAt: occurredAt, Transport: "acp", Lifecycle: "live",
	}
}

func interruptedUsageCounterKey(sessionID, epoch string) string {
	return "opencode:session:" + sessionID + ":epoch:" + epoch + ":usd_cost:USD"
}

func acceptInterruptedUsageEvent(t *testing.T, repo *Repository, event *models.TaskUsageEvent) {
	t.Helper()
	acceptance, err := repo.AcceptTaskUsageEvent(context.Background(), event)
	if err != nil {
		t.Fatalf("accept usage event %s: %v", event.UsageEventID, err)
	}
	if acceptance.Status != models.UsageAcceptanceAccepted {
		t.Fatalf("acceptance for %s = %+v, want accepted", event.UsageEventID, acceptance)
	}
}

func usageCostForTask(t *testing.T, repo *Repository, taskID string) int64 {
	t.Helper()
	var total int64
	if err := repo.db.Get(&total, repo.db.Rebind(`SELECT COALESCE(SUM(cost_subcents), 0) FROM task_usage_events WHERE task_id = ?`), taskID); err != nil {
		t.Fatalf("sum task cost: %v", err)
	}
	return total
}

func usageCostForTurn(t *testing.T, repo *Repository, turnID string) int64 {
	t.Helper()
	var total int64
	if err := repo.db.Get(&total, repo.db.Rebind(`SELECT COALESCE(SUM(cost_subcents), 0) FROM task_usage_events WHERE turn_id = ?`), turnID); err != nil {
		t.Fatalf("sum turn cost: %v", err)
	}
	return total
}

func uuidUsageEventIDForRecoveryGap(testName, eventID string) string {
	key := interruptedUsageGapDedupeKey(interruptedUsageCounterKey("session-ambiguity", "epoch-1"), eventID)
	if testName == "new epoch" {
		key = interruptedUsageGapDedupeKey(interruptedUsageCounterKey("session-ambiguity", "epoch-2"), eventID)
	}
	return uuid.NewSHA1(usageAcceptanceNamespace, []byte("usage-event:"+key)).String()
}
