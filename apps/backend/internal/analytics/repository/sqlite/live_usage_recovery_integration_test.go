package sqlite

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	analyticsmodels "github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/costs/reconcile"
	dbutil "github.com/kandev/kandev/internal/db"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/pluginsdk"
)

func TestLiveUsageIntegratedWorkflowPreviewImportReconcileOfficeStats(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "integrated-usage.db")
	raw, err := dbutil.OpenSQLite(dbPath)
	require.NoError(t, err)
	db := sqlx.NewDb(raw, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	tasks, err := tasksqlite.NewWithDB(db, db, nil)
	require.NoError(t, err)
	analytics, err := NewWithDB(db, db)
	require.NoError(t, err)
	offices, err := officesqlite.NewWithDB(db, db, nil)
	require.NoError(t, err)
	tasks.SetUsageHistoryRetainer(analytics)

	created := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	require.NoError(t, tasks.CreateWorkspace(ctx, &taskmodels.Workspace{ID: "ws-int", Name: "Integrated"}))
	require.NoError(t, tasks.CreateTask(ctx, &taskmodels.Task{
		ID: "task-int", WorkspaceID: "ws-int", WorkflowID: "wf-int", WorkflowStepID: "step-build",
		Title: "Integrated workflow usage", CreatedAt: created, UpdatedAt: created,
	}))
	require.NoError(t, tasks.CreateTaskSession(ctx, &taskmodels.TaskSession{
		ID: "session-int", TaskID: "task-int", AgentProfileID: "agent-int",
		State: taskmodels.TaskSessionStateWaitingForInput, StartedAt: created,
	}))
	tx, err := analytics.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, analytics.CaptureUsageCollectionSessionTx(ctx, tx, "task-int", "session-int"))
	require.NoError(t, tx.Commit())
	completeUsageSourceAdoptionForTest(t, analytics)

	// Explicit plugin import (preview/Session Cost source) and its projection.
	page, err := analytics.ListUsageCollectionTargets(ctx, "collector-a", pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "ws-int", Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, page.Targets)
	binding := page.Targets[0].SubjectBinding
	imported := contractObservation(t, binding, "imported-int", 1, "gpt-5", 100)
	imported.Cost = &pluginsdk.UsageCostV1{Amount: analyticsmodels.Int64(40), Currency: stringPtr("USD"), Basis: pluginsdk.UsageCostBasisReported}
	imported.Quality.CostCoverageComplete = true
	sealContractObservation(t, &imported)
	require.Equal(t, "accepted", reportContractObservation(t, analytics, "collector-a", imported).Status)

	// Accepted native task usage, durable Office obligation and budget-period spend.
	zero, out := int64(0), int64(50)
	event := &taskmodels.TaskUsageEvent{
		UsageEventID: "evt-int-1", TaskID: "task-int", SessionID: "session-int", TurnID: "turn-int",
		AgentProfileID: "agent-int", AgentType: "opencode-acp", Model: "gpt-5", Provider: "opencode",
		ProviderThreadID: "thread-int", ProviderTurnID: "native-int", ProviderResponseID: "resp-int",
		NativeScope: "direct", MeasurementSource: "response", UsageCompleteness: "exact", UsageSchemaVersion: 1,
		TokensIn: 200, TokensCachedRead: &zero, TokensCachedWrite: &zero, TokensOut: &out, TokensTotal: 250,
		CostSubcents: 500, CostSource: "provider_reported", ContractVersion: 1,
		OccurredAt: created, CreatedAt: created,
	}
	acceptance, err := tasks.AcceptTaskUsageEvent(ctx, event)
	require.NoError(t, err)
	require.Equal(t, taskmodels.UsageAcceptanceAccepted, acceptance.Status, "reason=%s", acceptance.Reason)
	pending, err := offices.ListPendingUsageObligations(ctx, "ws-int", 10)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	usageEventID := event.UsageEventID
	source := officemodels.CostSourceProviderReported
	contractVersion := int64(1)
	officeEvent := &officemodels.CostEvent{
		SessionID: "session-int", TaskID: "task-int", AgentProfileID: "agent-int",
		Model: "gpt-5", Provider: "opencode", TokensIn: 200, TokensCachedIn: 0, CostSubcents: 500,
		UsageEventID: &usageEventID, CostSource: &source, CostContractVersion: &contractVersion, OccurredAt: created,
	}
	receiptID, _, err := offices.DeliverUsageObligation(ctx, officeEvent)
	require.NoError(t, err)
	settled, err := offices.SettleUsageObligation(ctx, pending[0].ObligationID, receiptID)
	require.NoError(t, err)
	require.True(t, settled)
	require.NoError(t, offices.CreateBudgetPolicy(ctx, &officemodels.BudgetPolicy{
		ID: "policy-int", WorkspaceID: "ws-int", ScopeType: "workspace", ScopeID: "ws-int",
		LimitSubcents: 1000, Period: officemodels.BudgetPeriodMonthly, AlertThresholdPct: 80,
		ActionOnExceed: "notify_only", CreatedAt: created, UpdatedAt: created, Revision: 1,
	}))
	monthStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, 0)
	budgetSpend, err := offices.SumCostsInWindow(ctx, "ws-int", monthStart, monthEnd)
	require.NoError(t, err)
	require.EqualValues(t, 500, budgetSpend)

	finishFixtureRetention(t, analytics)
	completeFixtureProjection(t, analytics)
	rowsBefore, err := analytics.ListCanonicalSessionUsageMeasurements(ctx, analyticsmodels.SessionUsageFilter{WorkspaceID: "ws-int", SessionIDs: []string{"session-int"}})
	require.NoError(t, err)
	var importedBefore, nativeBefore int64
	for _, row := range rowsBefore {
		if row.CostSubcents == nil {
			continue
		}
		if row.Source == "native" {
			nativeBefore += *row.CostSubcents
		} else {
			importedBefore += *row.CostSubcents
		}
	}
	require.EqualValues(t, 500, nativeBefore)
	require.EqualValues(t, 40, importedBefore)

	evidencePath := filepath.Join(t.TempDir(), "integrated.jsonl")
	line, err := json.Marshal(map[string]any{
		"id": "adjust-int-1", "target_event_id": "evt-int-1", "workspace_id": "ws-int",
		"task_id": "task-int", "session_id": "session-int", "turn_id": "turn-int",
		"agent_profile_id": "agent-int", "agent_type": "opencode-acp", "provider": "opencode",
		"model": "gpt-5", "tokens_in": 200, "tokens_cached_read": 0, "tokens_cached_write": 0,
		"tokens_out": 50, "cost_subcents": 300, "cost_source": "provider_reported",
		"occurred_at": created.Format(time.RFC3339Nano), "coverage": "complete",
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(evidencePath, append(line, '\n'), 0o600))
	opts := reconcile.Options{DBPath: dbPath, WorkspaceID: "ws-int", TaskID: "task-int",
		EvidencePath: evidencePath, Limit: 100, MaxBytes: 1 << 20, Now: func() time.Time { return created }}
	audit, err := reconcile.RunAudit(ctx, opts, false)
	require.NoError(t, err)
	require.Len(t, audit.Proposals, 1)
	backupPath := filepath.Join(t.TempDir(), "integrated-backup.db")
	require.NoError(t, dbutil.BackupSQLite(ctx, db.DB, backupPath))
	opts.ApplyDigest = audit.Digest
	opts.BackupPath = backupPath
	applied, err := reconcile.RunRepair(ctx, opts)
	require.NoError(t, err)
	require.Equal(t, 1, applied.AppliedCount)

	effective, err := tasks.ListTaskUsageEvents(ctx, "task-int", 0)
	require.NoError(t, err)
	require.Len(t, effective, 1)
	require.EqualValues(t, 300, effective[0].CostSubcents)
	taskTotals, err := tasks.GetTaskUsageTotals(ctx, "task-int")
	require.NoError(t, err)
	require.EqualValues(t, 300, taskTotals.CostSubcents)
	workflowSpend, err := tasks.SumUsageForTasks(ctx, []string{"task-int"}, created.Add(-time.Hour), created.Add(time.Hour))
	require.NoError(t, err)
	require.EqualValues(t, 300, workflowSpend.CostSubcents)
	turnSpend, err := tasks.SumUsageForTurn(ctx, "session-int", "turn-int", created.Add(time.Hour))
	require.NoError(t, err)
	require.EqualValues(t, 300, turnSpend)
	var sessionCost int64
	require.NoError(t, db.Get(&sessionCost, `SELECT cost_subcents FROM task_sessions WHERE id='session-int'`))
	require.EqualValues(t, 300, sessionCost)
	budgetSpend, err = offices.SumCostsInWindow(ctx, "ws-int", monthStart, monthEnd)
	require.NoError(t, err)
	require.EqualValues(t, 300, budgetSpend)
	rowsAfter, err := analytics.ListCanonicalSessionUsageMeasurements(ctx, analyticsmodels.SessionUsageFilter{WorkspaceID: "ws-int", SessionIDs: []string{"session-int"}})
	require.NoError(t, err)
	var importedAfter, nativeAfter int64
	for _, row := range rowsAfter {
		if row.CostSubcents == nil {
			continue
		}
		if row.Source == "native" {
			nativeAfter += *row.CostSubcents
		} else {
			importedAfter += *row.CostSubcents
		}
	}
	require.EqualValues(t, 300, nativeAfter)
	require.EqualValues(t, 40, importedAfter)

	undoDry, err := reconcile.RunUndo(ctx, reconcile.Options{
		DBPath: dbPath, WorkspaceID: "ws-int", TaskID: "task-int",
		ReceiptID: applied.ReceiptID, DryRun: true,
	})
	require.NoError(t, err)
	_, err = reconcile.RunUndo(ctx, reconcile.Options{
		DBPath: dbPath, WorkspaceID: "ws-int", TaskID: "task-int",
		ReceiptID: applied.ReceiptID, ApplyDigest: undoDry.InverseDigest, BackupPath: backupPath,
	})
	require.NoError(t, err)
	restoredTotals, err := tasks.GetTaskUsageTotals(ctx, "task-int")
	require.NoError(t, err)
	require.EqualValues(t, 500, restoredTotals.CostSubcents)
	budgetSpend, err = offices.SumCostsInWindow(ctx, "ws-int", monthStart, monthEnd)
	require.NoError(t, err)
	require.EqualValues(t, 500, budgetSpend)
}
