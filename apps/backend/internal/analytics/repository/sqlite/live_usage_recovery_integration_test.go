package sqlite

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
	"github.com/stretchr/testify/require"

	analyticsmodels "github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/costs/reconcile"
	dbutil "github.com/kandev/kandev/internal/db"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/kdlbs/kandev/pluginsdk"
)

func TestLiveUsageIntegratedWorkflowPreviewImportReconcileOfficeStats(t *testing.T) {
	runLiveUsageIntegratedWorkflowPreviewImportReconcileOfficeStats(t, false)
}

func TestPostgresLiveUsageIntegratedWorkflowPreviewImportReconcileOfficeStats(t *testing.T) {
	runLiveUsageIntegratedWorkflowPreviewImportReconcileOfficeStats(t, true)
}

func openIntegratedUsageDatabase(t *testing.T, postgres bool) (string, *sqlx.DB) {
	t.Helper()
	if !postgres {
		dbPath := filepath.Join(t.TempDir(), "integrated-usage.db")
		raw, err := dbutil.OpenSQLite(dbPath)
		require.NoError(t, err)
		db := sqlx.NewDb(raw, "sqlite3")
		t.Cleanup(func() { _ = db.Close() })
		return dbPath, db
	}
	baseDSN := testutil.PostgresDSNFromEnv(t)
	schema := "kandev_usage_int_" + uuid.NewString()[:8]
	base, err := sql.Open("pgx", baseDSN)
	require.NoError(t, err)
	_, err = base.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = base.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE")
		_ = base.Close()
	})
	scopedDSN := testutil.PostgresDSNWithSearchPath(t, baseDSN, schema)
	raw, err := dbutil.OpenPostgres(scopedDSN, 1, 1)
	require.NoError(t, err)
	db := sqlx.NewDb(raw, "pgx")
	t.Cleanup(func() { _ = db.Close() })
	return scopedDSN, db
}

func runLiveUsageIntegratedWorkflowPreviewImportReconcileOfficeStats(t *testing.T, postgres bool) {
	ctx := context.Background()
	dbPath, db := openIntegratedUsageDatabase(t, postgres)
	tasks, err := tasksqlite.NewWithDB(db, db, nil)
	require.NoError(t, err)
	analytics, err := NewWithDB(db, db)
	require.NoError(t, err)
	offices, err := officesqlite.NewWithDB(db, db, nil)
	require.NoError(t, err)
	tasks.SetUsageHistoryRetainer(analytics)

	created := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	require.NoError(t, tasks.CreateWorkspace(ctx, &taskmodels.Workspace{ID: "ws-int", Name: "Integrated"}))
	require.NoError(t, tasks.CreateWorkspace(ctx, &taskmodels.Workspace{ID: "ws-off", Name: "History Off"}))

	// History-off / absent phase: live acceptance, Office and budgets work
	// while no retained history exists or is fabricated.
	tasks.SetUsageHistoryEnabled(false)
	analytics.SetUsageHistoryEnabled(false)
	require.NoError(t, tasks.CreateTask(ctx, &taskmodels.Task{
		ID: "task-off", WorkspaceID: "ws-off", WorkflowID: "wf-off", WorkflowStepID: "step-off",
		Title: "History off task", CreatedAt: created, UpdatedAt: created,
	}))
	require.NoError(t, tasks.CreateTaskSession(ctx, &taskmodels.TaskSession{
		ID: "session-off", TaskID: "task-off", AgentProfileID: "agent-off",
		State: taskmodels.TaskSessionStateWaitingForInput, StartedAt: created,
	}))
	zero, out := int64(0), int64(50)
	offEvent := &taskmodels.TaskUsageEvent{
		UsageEventID: "evt-off-1", TaskID: "task-off", SessionID: "session-off", TurnID: "turn-off",
		AgentProfileID: "agent-off", AgentType: "opencode-acp", Model: "gpt-5", Provider: "opencode",
		ProviderThreadID: "thread-off", ProviderTurnID: "native-off", ProviderResponseID: "resp-off",
		NativeScope: "direct", MeasurementSource: "response", UsageCompleteness: "exact", UsageSchemaVersion: 1,
		TokensIn: 20, TokensCachedRead: &zero, TokensCachedWrite: &zero, TokensOut: &out, TokensTotal: 70,
		CostSubcents: 100, CostSource: "provider_reported", ContractVersion: 1, OccurredAt: created, CreatedAt: created,
	}
	offAcceptance, err := tasks.AcceptTaskUsageEvent(ctx, offEvent)
	require.NoError(t, err)
	require.Equal(t, taskmodels.UsageAcceptanceAccepted, offAcceptance.Status)
	offReport, err := analytics.ListSessionUsage(ctx, analyticsmodels.SessionUsageFilter{
		WorkspaceID: "ws-off", SessionIDs: []string{"session-off"}, GroupBy: "session",
	})
	require.NoError(t, err)
	require.Empty(t, offReport.Rows, "history off must not fabricate retained rows")
	require.Nil(t, offReport.Totals.TotalTokens)

	// Enable history and run the actual legacy import + source adoption.
	tasks.SetUsageHistoryEnabled(true)
	analytics.SetUsageHistoryEnabled(true)
	require.NoError(t, tasks.CreateTask(ctx, &taskmodels.Task{
		ID: "task-int", WorkspaceID: "ws-int", WorkflowID: "wf-int", WorkflowStepID: "step-build",
		Title: "Integrated workflow usage", CreatedAt: created, UpdatedAt: created,
	}))
	require.NoError(t, tasks.CreateTaskSession(ctx, &taskmodels.TaskSession{
		ID: "session-int", TaskID: "task-int", AgentProfileID: "agent-int",
		State: taskmodels.TaskSessionStateWaitingForInput, StartedAt: created,
	}))
	tx, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, analytics.CaptureUsageCollectionSessionTx(ctx, tx, "task-int", "session-int"))
	require.NoError(t, tx.Commit())
	completeUsageSourceAdoptionForTest(t, analytics)

	// Native accepted ledger row + Office obligation and budget-period spend.
	event := &taskmodels.TaskUsageEvent{
		UsageEventID: "evt-int-1", TaskID: "task-int", SessionID: "session-int", TurnID: "turn-int",
		AgentProfileID: "agent-int", AgentType: "opencode-acp", Model: "gpt-5", Provider: "opencode",
		ProviderThreadID: "thread-int", ProviderTurnID: "native-int", ProviderResponseID: "resp-int",
		NativeScope: "direct", MeasurementSource: "response", UsageCompleteness: "exact", UsageSchemaVersion: 1,
		TokensIn: 200, TokensCachedRead: &zero, TokensCachedWrite: &zero, TokensOut: &out, TokensTotal: 250,
		CostSubcents: 500, CostSource: "provider_reported", ContractVersion: 1,
		OccurredAt: created, CreatedAt: created,
	}
	require.NoError(t, tasks.UpsertTaskUsageTurnBinding(ctx, &taskmodels.TaskUsageTurnBinding{
		BindingID: "binding-int", TaskID: "task-int", SessionID: "session-int", TurnID: "turn-int",
		Provider: "openai", ProviderThreadID: "thread-int", ProviderTurnID: "native-int",
		ProviderResponseID: "resp-int", Model: "gpt-5", Scope: "direct", AgentProfileID: "agent-int",
		WorkflowStepID: "step-build",
	}))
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
	// Repeat import is idempotent.
	finishFixtureRetention(t, analytics)
	completeFixtureProjection(t, analytics)
	rowsBefore, err := analytics.ListCanonicalSessionUsageMeasurements(ctx, analyticsmodels.SessionUsageFilter{WorkspaceID: "ws-int", SessionIDs: []string{"session-int"}})
	require.NoError(t, err)
	require.Len(t, rowsBefore, 1)
	require.EqualValues(t, 250, *rowsBefore[0].TotalTokens)
	require.EqualValues(t, 500, *rowsBefore[0].CostSubcents)

	// Real plugin collector import (namespace plugin:kandev-plugin-e2e) that
	// attaches reported cost to the exact native provider event, with an
	// explicit repeat/unchanged reconciliation and revision update.
	page, err := analytics.ListUsageCollectionTargets(ctx, "kandev-plugin-e2e", pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "ws-int", Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, page.Targets)
	binding := ""
	for _, target := range page.Targets {
		if target.TaskID == "task-int" && target.SessionID != nil && *target.SessionID == "session-int" {
			binding = target.SubjectBinding
			break
		}
	}
	require.NotEmpty(t, binding)
	imported := contractObservation(t, binding, "imported-int", 1, "gpt-5-mini", 100)
	imported.SourceRecordID = "plugin-import-int"
	imported.ModelProvider = stringPtr("opencode")
	imported.Cost = &pluginsdk.UsageCostV1{Amount: analyticsmodels.Int64(300), Currency: stringPtr("USD"), Basis: pluginsdk.UsageCostBasisReported}
	imported.Quality.CostCoverageComplete = true
	imported.Coverage = &pluginsdk.UsageCoverageV1{OccurrenceAt: stringPtr(created.Format(time.RFC3339Nano))}
	sealContractObservation(t, &imported)
	require.Equal(t, "accepted", reportContractObservation(t, analytics, "kandev-plugin-e2e", imported).Status)
	require.Equal(t, "unchanged", reportContractObservation(t, analytics, "kandev-plugin-e2e", imported).Status)
	imported.Revision = 2
	imported.Tokens = &pluginsdk.UsageTokenAmountsV1{InputTokens: analyticsmodels.Int64(120), TotalTokens: analyticsmodels.Int64(120)}
	imported.Cost = &pluginsdk.UsageCostV1{Amount: analyticsmodels.Int64(320), Currency: stringPtr("USD"), Basis: pluginsdk.UsageCostBasisReported}
	sealContractObservation(t, &imported)
	require.Equal(t, "accepted", reportContractObservation(t, analytics, "kandev-plugin-e2e", imported).Status)
	require.Equal(t, "unchanged", reportContractObservation(t, analytics, "kandev-plugin-e2e", imported).Status)
	finishFixtureRetention(t, analytics)
	completeFixtureProjection(t, analytics)
	reportBefore, err := analytics.ListSessionUsage(ctx, analyticsmodels.SessionUsageFilter{
		WorkspaceID: "ws-int", SessionIDs: []string{"session-int"}, GroupBy: "model", IncludeUndated: true,
	})
	require.NoError(t, err)
	require.EqualValues(t, 370, *reportBefore.Totals.TotalTokens)
	require.EqualValues(t, 820, *reportBefore.Totals.CostSubcents)
	beforeRows := map[string]analyticsmodels.TokenUsageRow{}
	for _, row := range reportBefore.Rows {
		beforeRows[row.Model] = row
	}
	require.Equal(t, "native", beforeRows["gpt-5"].TokenSource.Source)
	require.Equal(t, "native", beforeRows["gpt-5"].CostSource.Source)
	require.Equal(t, "plugin:kandev-plugin-e2e", beforeRows["gpt-5-mini"].TokenSource.Source)
	require.Equal(t, "plugin:kandev-plugin-e2e", beforeRows["gpt-5-mini"].CostSource.Source)
	require.EqualValues(t, 120, *beforeRows["gpt-5-mini"].TotalTokens)
	require.EqualValues(t, 320, *beforeRows["gpt-5-mini"].CostSubcents)

	evidencePath := filepath.Join(t.TempDir(), "integrated.jsonl")
	line, err := json.Marshal(map[string]any{
		"id": "adjust-int-1", "target_event_id": "evt-int-1", "workspace_id": "ws-int",
		"task_id": "task-int", "session_id": "session-int", "turn_id": "turn-int",
		"agent_profile_id": "agent-int", "agent_type": "opencode-acp", "provider": "opencode",
		"model": "gpt-5", "provider_thread_id": "thread-int", "provider_turn_id": "native-int",
		"provider_response_id": "resp-int", "native_scope": "direct",
		"measurement_source": "response", "usage_completeness": "exact",
		"tokens_in": 200, "tokens_cached_read": 0, "tokens_cached_write": 0,
		"tokens_out": 50, "cost_subcents": 300, "cost_source": "provider_reported",
		"derivation": "cumulative", "provider_cumulative_before_subcents": 10000,
		"provider_cumulative_after_subcents": 10300,
		"occurred_at":                        created.Format(time.RFC3339Nano), "coverage": "complete",
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(evidencePath, append(line, '\n'), 0o600))
	opts := reconcile.Options{DBPath: dbPath, WorkspaceID: "ws-int", TaskID: "task-int",
		EvidencePath: evidencePath, Limit: 100, MaxBytes: 1 << 20, Now: func() time.Time { return created },
		RetainedCorrection: ApplyReviewedNativeCorrectionTx}
	audit, err := reconcile.RunAudit(ctx, opts, false)
	require.NoError(t, err)
	require.Len(t, audit.Proposals, 1)
	require.Empty(t, audit.Rejected)
	backupPath := filepath.Join(t.TempDir(), "integrated-backup")
	if postgres {
		require.NoError(t, os.WriteFile(backupPath, []byte("postgres logical backup confirmation"), 0o600))
	} else {
		require.NoError(t, dbutil.BackupSQLite(ctx, db.DB, backupPath))
	}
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
	completeFixtureProjection(t, analytics)
	reportAfter, err := analytics.ListSessionUsage(ctx, analyticsmodels.SessionUsageFilter{
		WorkspaceID: "ws-int", SessionIDs: []string{"session-int"}, GroupBy: "model", IncludeUndated: true,
	})
	require.NoError(t, err)
	require.EqualValues(t, 370, *reportAfter.Totals.TotalTokens)
	require.EqualValues(t, 620, *reportAfter.Totals.CostSubcents)
	afterRows := map[string]analyticsmodels.TokenUsageRow{}
	for _, row := range reportAfter.Rows {
		afterRows[row.Model] = row
	}
	require.Equal(t, "native", afterRows["gpt-5"].TokenSource.Source)
	require.Equal(t, "native", afterRows["gpt-5"].CostSource.Source)
	require.EqualValues(t, 300, *afterRows["gpt-5"].CostSubcents)
	require.Equal(t, "plugin:kandev-plugin-e2e", afterRows["gpt-5-mini"].CostSource.Source)
	require.EqualValues(t, 320, *afterRows["gpt-5-mini"].CostSubcents)

	undoDry, err := reconcile.RunUndo(ctx, reconcile.Options{
		DBPath: dbPath, WorkspaceID: "ws-int", TaskID: "task-int",
		ReceiptID: applied.ReceiptID, DryRun: true,
	})
	require.NoError(t, err)
	_, err = reconcile.RunUndo(ctx, reconcile.Options{
		DBPath: dbPath, WorkspaceID: "ws-int", TaskID: "task-int",
		ReceiptID: applied.ReceiptID, ApplyDigest: undoDry.InverseDigest, BackupPath: backupPath,
		RetainedCorrection: ApplyReviewedNativeCorrectionTx,
	})
	require.NoError(t, err)
	restoredTotals, err := tasks.GetTaskUsageTotals(ctx, "task-int")
	require.NoError(t, err)
	require.EqualValues(t, 500, restoredTotals.CostSubcents)
	budgetSpend, err = offices.SumCostsInWindow(ctx, "ws-int", monthStart, monthEnd)
	require.NoError(t, err)
	require.EqualValues(t, 500, budgetSpend)
}
