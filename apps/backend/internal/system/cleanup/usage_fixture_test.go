package cleanup

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	analyticsqlite "github.com/kandev/kandev/internal/analytics/repository/sqlite"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/system/dataretention"
	"github.com/kandev/kandev/internal/system/settings"
	"github.com/kandev/kandev/internal/system/toolretention"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

var fixtureOldTime = time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)

type cleanupFixture struct {
	t         testing.TB
	path      string
	pool      *db.Pool
	tasks     *tasksqlite.Repository
	analytics *analyticsqlite.Repository
}

func newCleanupFixture(t testing.TB) *cleanupFixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kandev.db")
	writer, err := db.OpenSQLite(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = writer.Close() })
	reader, err := db.OpenSQLiteReader(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })
	pool := db.NewPool(sqlx.NewDb(writer, "sqlite3"), sqlx.NewDb(reader, "sqlite3"))
	t.Cleanup(func() { _ = pool.Close() })
	taskRepo, err := tasksqlite.NewWithDB(pool.Writer(), pool.Reader(), nil)
	require.NoError(t, err)
	analyticsRepo, err := analyticsqlite.NewWithDB(pool.Writer(), pool.Reader())
	require.NoError(t, err)
	_, err = settings.NewStore(pool)
	require.NoError(t, err)
	f := &cleanupFixture{t: t, path: path, pool: pool, tasks: taskRepo, analytics: analyticsRepo}
	f.ensureSchedulingTables()
	require.NoError(t, f.tasks.CreateWorkspace(context.Background(), &models.Workspace{
		ID: "ws-1", Name: "Cleanup fixture", OrgID: "org-1",
	}))
	return f
}

func (f *cleanupFixture) ensureSchedulingTables() {
	f.t.Helper()
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS queued_messages(task_id TEXT, session_id TEXT, queued_at TIMESTAMP, queued_by TEXT)`,
		`CREATE TABLE IF NOT EXISTS pending_moves(task_id TEXT, session_id TEXT)`,
		`CREATE TABLE IF NOT EXISTS runs(status TEXT, payload TEXT, session_id TEXT, requested_at TIMESTAMP)`,
		`CREATE INDEX IF NOT EXISTS idx_run_status_requested ON runs(status, requested_at)`,
	} {
		_, err := f.pool.Writer().Exec(statement)
		require.NoError(f.t, err)
	}
}

func (f *cleanupFixture) reopen() *cleanupFixture {
	f.t.Helper()
	require.NoError(f.t, f.pool.Close())
	writer, err := db.OpenSQLite(f.path)
	require.NoError(f.t, err)
	f.t.Cleanup(func() { _ = writer.Close() })
	reader, err := db.OpenSQLiteReader(f.path)
	require.NoError(f.t, err)
	f.t.Cleanup(func() { _ = reader.Close() })
	pool := db.NewPool(sqlx.NewDb(writer, "sqlite3"), sqlx.NewDb(reader, "sqlite3"))
	f.t.Cleanup(func() { _ = pool.Close() })
	taskRepo, err := tasksqlite.NewWithDB(pool.Writer(), pool.Reader(), nil)
	require.NoError(f.t, err)
	analyticsRepo, err := analyticsqlite.NewWithDB(pool.Writer(), pool.Reader())
	require.NoError(f.t, err)
	_, err = settings.NewStore(pool)
	require.NoError(f.t, err)
	return &cleanupFixture{t: f.t, path: f.path, pool: pool, tasks: taskRepo, analytics: analyticsRepo}
}

func (f *cleanupFixture) seedTask(taskID, state string, archived bool) string {
	f.t.Helper()
	ctx := context.Background()
	sessionID := "session-" + taskID
	task := &models.Task{
		ID: taskID, WorkspaceID: "ws-1", Title: taskID, Priority: "medium",
		State: v1.TaskState(state),
	}
	if archived {
		archivedAt := fixtureOldTime
		task.ArchivedAt = &archivedAt
	}
	require.NoError(f.t, f.tasks.CreateTask(ctx, task))
	require.NoError(f.t, f.tasks.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID, QueueIncarnationID: "inc-" + taskID,
		State: models.TaskSessionStateCompleted,
	}))
	turnID := "turn-" + taskID
	turnCtx := authn.WithIdentity(ctx, authn.Identity{UserID: "user-1", Role: authn.RoleMember})
	require.NoError(f.t, f.tasks.CreateTurn(turnCtx, &models.Turn{
		ID: turnID, TaskID: taskID, TaskSessionID: sessionID,
		StartedAt: fixtureOldTime, CreatedAt: fixtureOldTime, UpdatedAt: fixtureOldTime,
		Metadata: map[string]any{},
	}))
	f.ageTaskRows(taskID, sessionID, turnID)
	return sessionID
}

func (f *cleanupFixture) ageTaskRows(taskID, sessionID, turnID string) {
	f.t.Helper()
	_, err := f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		UPDATE tasks SET created_at=?, updated_at=? WHERE id=?`),
		fixtureOldTime, fixtureOldTime, taskID)
	require.NoError(f.t, err)
	_, err = f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		UPDATE task_sessions SET started_at=?, completed_at=?, updated_at=? WHERE id=?`),
		fixtureOldTime, fixtureOldTime, fixtureOldTime, sessionID)
	require.NoError(f.t, err)
	_, err = f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		UPDATE task_session_turns SET started_at=?, completed_at=?, created_at=?, updated_at=?, metadata='{}' WHERE id=?`),
		fixtureOldTime, fixtureOldTime, fixtureOldTime, fixtureOldTime, turnID)
	require.NoError(f.t, err)
}

func (f *cleanupFixture) seedMessage(id, taskID, sessionID, turnID, messageType string, metadata map[string]any) {
	f.t.Helper()
	ctx := context.Background()
	stored := make(map[string]any, len(metadata))
	for key, value := range metadata {
		stored[key] = value
	}
	if _, exists := stored["tool_call_id"]; exists {
		stored["tool_call_id"] = "tool-call-" + id
	}
	require.NoError(f.t, f.tasks.CreateMessage(ctx, &models.Message{
		ID: id, TaskID: taskID, TaskSessionID: sessionID, TurnID: turnID,
		AuthorType: models.MessageAuthorAgent, Type: models.MessageType(messageType),
		Content: "", Metadata: stored, CreatedAt: fixtureOldTime, UpdatedAt: fixtureOldTime,
	}))
	_, err := f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		UPDATE task_session_messages SET created_at=?, updated_at=?, task_id=?, author_type='agent', turn_id=? WHERE id=?`),
		fixtureOldTime, fixtureOldTime, taskID, turnID, id)
	require.NoError(f.t, err)
}

func (f *cleanupFixture) seedCleanupJob(id, taskID, snapshot string) {
	f.t.Helper()
	_, err := f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		INSERT INTO task_resource_cleanup_jobs
		(id, operation_id, task_id, trigger, state, completed_at, created_at, updated_at, resource_snapshot, workspace_protection)
		VALUES (?, ?, ?, 'manual', ?, ?, ?, ?, ?, 'cleanup')`),
		id, "op-"+id, taskID, models.TaskResourceCleanupStateSucceeded,
		fixtureOldTime, fixtureOldTime, fixtureOldTime, snapshot)
	require.NoError(f.t, err)
}

func (f *cleanupFixture) messageMetadata(id string) string {
	f.t.Helper()
	var raw string
	require.NoError(f.t, f.pool.Reader().Get(&raw, `SELECT metadata FROM task_session_messages WHERE id=?`, id))
	return raw
}

func (f *cleanupFixture) cleanupJobSnapshot(id string) string {
	f.t.Helper()
	var raw string
	require.NoError(f.t, f.pool.Reader().Get(&raw, `SELECT resource_snapshot FROM task_resource_cleanup_jobs WHERE id=?`, id))
	return raw
}

func (f *cleanupFixture) seedNativeUsage(
	taskID, sessionID, turnID, eventID, model, costSource string,
	costSubcents int64, priced bool,
) {
	f.t.Helper()
	ctx := context.Background()
	var bindingID string
	require.NoError(f.t, f.pool.Reader().Get(&bindingID, `SELECT COALESCE(usage_binding_id,'') FROM task_session_turns WHERE id=?`, turnID))
	tokensIn, cachedRead, cachedWrite, tokensOut, thought := int64(100), int64(20), int64(5), int64(30), int64(8)
	reasoningOutput, reportedCacheWrite, reportedTotal := int64(4), int64(15), int64(180)
	event := &models.TaskUsageEvent{
		UsageEventID: eventID, TaskID: taskID, SessionID: sessionID, TurnID: turnID,
		UsageBindingID: bindingID, AgentProfileID: "profile-1", AgentType: "claude",
		Model: model, Provider: "provider-" + model,
		ProviderThreadID: "thread-" + eventID, ProviderTurnID: "pturn-" + eventID,
		ProviderResponseID: "resp-" + eventID, NativeScope: "direct",
		MeasurementSource: "response", UsageCompleteness: "exact", UsageSchemaVersion: 1,
		TokensIn: tokensIn, TokensCachedRead: &cachedRead, TokensCachedWrite: &cachedWrite,
		TokensOut: &tokensOut, TokensThought: &thought,
		ReasoningOutputTokens: &reasoningOutput, ReportedCacheWriteTokens: &reportedCacheWrite,
		ReportedTotalTokens: &reportedTotal, TokensTotal: 163,
		CostSubcents: costSubcents, CostSource: costSource, Estimated: !priced,
		RateInputPerMillion: int64Ptr(300), RateCachedReadPerMillion: int64Ptr(30),
		RateCachedWritePerMillion: int64Ptr(375), RateOutputPerMillion: int64Ptr(1500),
		PricingCatalogVersion: "catalog-2026-12",
		ContractVersion:       1, OccurredAt: fixtureOldTime, CreatedAt: fixtureOldTime,
	}
	require.NoError(f.t, f.tasks.CreateTaskUsageEvent(ctx, event))
}

func int64Ptr(value int64) *int64 { return &value }

func (f *cleanupFixture) seedImportedUsage() {
	f.t.Helper()
	now := fixtureOldTime
	_, err := f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		INSERT INTO session_usage_measurements
		(id, workspace_id, task_id, session_id, scope_id, subject_id, source, source_record_id,
		 usage_identity, model, provider, revision, payload_digest, observed_at, collected_at,
		 input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens,
		 total_tokens, cost_subcents, currency, cost_basis, cost_coverage, coverage, source_date, coverage_key)
		VALUES ('imported-1', 'ws-1', 'task-parity', 'session-task-parity', 'scope-1', 'subject-1',
		 'plugin:kandev-session-cost', 'session-cost-record', 'lifetime:session-cost-record', 'imported-model', 'import-provider',
		 2, 'digest-1', ?, ?, 500, 250, 100, 50, 25, 900, 77, 'USD', 'reported', 'complete', 'complete',
		 '', '')`), now, now)
	require.NoError(f.t, err)
	_, err = f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		INSERT INTO session_usage_buckets
		(id, workspace_id, task_id, session_id, scope_id, subject_id, source, source_record_id,
		 usage_identity, model, provider, revision, payload_digest, observed_at, collected_at,
		 input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens,
		 total_tokens, cost_subcents, currency, cost_basis, cost_coverage, coverage, source_date, coverage_key)
		VALUES ('imported-bucket-1', 'ws-1', 'task-parity', 'session-task-parity', 'scope-1', 'subject-1',
		 'plugin:kandev-session-cost', 'session-cost-record', 'date:session-cost-record:2020-01-02', 'imported-model', 'import-provider',
		 2, 'digest-1', ?, ?, 300, 140, 20, 4, 10, 474, 31, 'USD', 'reported', 'complete', 'complete',
		 '2020-01-02', '2020-01-02')`), now, now)
	require.NoError(f.t, err)
}

type accountingEvidence struct {
	ledger              []string
	measurements        []string
	buckets             []string
	taskTotals          map[string]string
	sessionTotals       map[string]string
	daily               []string
	workspace           []string
	bySession           []string
	byModel             []string
	retained            []string
	dailySummaries      []string
	legacySessionTotals []string
}

func (f *cleanupFixture) captureAccounting(t *testing.T) accountingEvidence {
	t.Helper()
	ctx := context.Background()
	evidence := accountingEvidence{
		ledger:              dumpQuery(t, f.pool.Reader(), `SELECT * FROM task_usage_events ORDER BY id`),
		measurements:        dumpQuery(t, f.pool.Reader(), `SELECT * FROM session_usage_measurements ORDER BY id`),
		buckets:             dumpQuery(t, f.pool.Reader(), `SELECT * FROM session_usage_buckets ORDER BY id`),
		taskTotals:          map[string]string{},
		sessionTotals:       map[string]string{},
		daily:               dumpQuery(t, f.pool.Reader(), `SELECT substr(CAST(occurred_at AS TEXT),1,10) AS day, model, COUNT(*), SUM(tokens_in), SUM(tokens_cached_read), SUM(tokens_cached_write), SUM(tokens_out), SUM(tokens_thought), SUM(tokens_total), SUM(cost_subcents) FROM task_usage_events GROUP BY day, model ORDER BY day, model`),
		workspace:           dumpQuery(t, f.pool.Reader(), `SELECT t.workspace_id, e.model, COUNT(*), SUM(e.tokens_in), SUM(e.tokens_total), SUM(e.cost_subcents) FROM task_usage_events e JOIN tasks t ON t.id=e.task_id GROUP BY t.workspace_id, e.model ORDER BY 1,2`),
		bySession:           dumpQuery(t, f.pool.Reader(), `SELECT session_id, model, COUNT(*), SUM(tokens_in), SUM(tokens_total), SUM(cost_subcents) FROM task_usage_events GROUP BY session_id, model ORDER BY 1,2`),
		byModel:             dumpQuery(t, f.pool.Reader(), `SELECT model, COUNT(*), SUM(tokens_in), SUM(tokens_cached_read), SUM(tokens_cached_write), SUM(tokens_out), SUM(tokens_thought), SUM(tokens_total), SUM(cost_subcents) FROM task_usage_events GROUP BY model ORDER BY model`),
		retained:            dumpQuery(t, f.pool.Reader(), `SELECT source, model, COUNT(*), COALESCE(SUM(total_tokens),0), COALESCE(SUM(cost_subcents),0) FROM session_usage_buckets GROUP BY source, model ORDER BY source, model`),
		dailySummaries:      dumpQuery(t, f.pool.Reader(), `SELECT * FROM usage_daily_summaries ORDER BY scope_id, generation, summary_key`),
		legacySessionTotals: dumpQuery(t, f.pool.Reader(), `SELECT id, tokens_in, tokens_out, tokens_cached_in, cost_subcents FROM task_sessions ORDER BY id`),
	}
	for _, taskID := range []string{"task-parity", "task-other"} {
		totals, err := f.tasks.GetTaskUsageTotals(ctx, taskID)
		require.NoError(t, err)
		evidence.taskTotals[taskID] = formatTotals(totals)
	}
	for _, sessionID := range []string{"session-task-parity", "session-task-other"} {
		totals, err := f.tasks.GetSessionUsageTotals(ctx, sessionID)
		require.NoError(t, err)
		evidence.sessionTotals[sessionID] = formatTotals(totals)
	}
	return evidence
}

func formatTotals(totals *models.TaskUsageTotals) string {
	if totals == nil {
		return "<nil>"
	}
	first, last := "<nil>", "<nil>"
	if totals.FirstEventAt != nil {
		first = totals.FirstEventAt.UTC().Format(time.RFC3339Nano)
	}
	if totals.LastEventAt != nil {
		last = totals.LastEventAt.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%+v|%s|%s", *totals, first, last)
}

func dumpQuery(t *testing.T, q *sqlx.DB, query string) []string {
	t.Helper()
	rows, err := q.Queryx(query)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	columns, err := rows.Columns()
	require.NoError(t, err)
	var out []string
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		require.NoError(t, rows.Scan(pointers...))
		parts := make([]string, len(columns))
		for i, value := range values {
			parts[i] = fmt.Sprintf("%s=%T:%v", columns[i], value, normalizedSQLValue(value))
		}
		out = append(out, joinParts(parts))
	}
	require.NoError(t, rows.Err())
	sort.Strings(out)
	return out
}

func normalizedSQLValue(value any) any {
	switch typed := value.(type) {
	case []byte:
		return string(typed)
	case time.Time:
		return typed.UTC().Format(time.RFC3339Nano)
	default:
		return typed
	}
}

func joinParts(parts []string) string {
	result := ""
	for _, part := range parts {
		result += part + ";"
	}
	return result
}

func (f *cleanupFixture) runToolRetention(ctx context.Context, now time.Time) toolretention.Status {
	f.t.Helper()
	svc := toolretention.New(f.pool, toolretention.Options{
		Now:          func() time.Time { return now },
		CreateBackup: func(context.Context) (string, error) { return "verified-receipt", nil },
		VerifyBackup: func(context.Context, string) error { return nil },
	})
	svc.Start(ctx)
	defer svc.Stop()
	cur, err := svc.Get(ctx)
	require.NoError(f.t, err)
	approvedAlready := cur.Policy.Enabled && cur.Preparation.State == "ready"
	saved, err := svc.Save(ctx, toolretention.Update{
		Enabled: true, Age: toolretention.Age{Value: 3, Unit: "months"},
		Revision: cur.Policy.Revision, BackupChoice: "skip",
	})
	require.NoError(f.t, err)
	if approvedAlready {
		id, runErr := svc.Run(ctx, saved.Policy.Revision)
		require.NoError(f.t, runErr)
		waitFor(f.t, ctx, func() bool {
			got, getErr := svc.Get(ctx)
			return getErr == nil && got.Operation != nil && got.Operation.ID == id && got.Operation.State != "running"
		})
	} else {
		waitFor(f.t, ctx, func() bool {
			got, getErr := svc.Get(ctx)
			return getErr == nil && got.Policy.Enabled && got.Preparation.State == "ready" &&
				got.Operation != nil && got.Operation.State != "running"
		})
	}
	got, err := svc.Get(ctx)
	require.NoError(f.t, err)
	return got
}

func (f *cleanupFixture) runDataRetention(ctx context.Context, now time.Time) dataretention.Status {
	f.t.Helper()
	svc := dataretention.New(f.pool, dataretention.Options{
		Now:          func() time.Time { return now },
		CreateBackup: func(context.Context) (string, error) { return "verified-receipt", nil },
		VerifyBackup: func(context.Context, string) error { return nil },
	})
	svc.Start(ctx)
	defer svc.Stop()
	cur, err := svc.Get(ctx)
	require.NoError(f.t, err)
	approvedAlready := cur.Active
	autoStarted := cur.Operation != nil && cur.Operation.State == "running"
	policy := dataretention.DefaultPolicy()
	policy.CleanupSnapshots.Enabled = true
	policy.CleanupSnapshots.Age = dataretention.Age{Days: 7}
	policy.Messages.Enabled = true
	policy.Messages.Age = dataretention.Age{Days: 30}
	policy.Revision = cur.Policy.Revision
	saved, err := svc.Save(ctx, dataretention.Update{Policy: policy, BackupChoice: "skip"})
	require.NoError(f.t, err)
	if approvedAlready || autoStarted {
		id, runErr := svc.Run(ctx, saved.Policy.Revision)
		if autoStarted && runErr != nil {
			// The preparation already queued a cleanup pass; wait for that one.
			waitFor(f.t, ctx, func() bool {
				got, getErr := svc.Get(ctx)
				return getErr == nil && got.Operation != nil && got.Operation.State != "running"
			})
		} else {
			require.NoError(f.t, runErr)
			waitFor(f.t, ctx, func() bool {
				got, getErr := svc.Get(ctx)
				return getErr == nil && got.Operation != nil && got.Operation.ID == id && got.Operation.State != "running"
			})
		}
	} else {
		waitFor(f.t, ctx, func() bool {
			got, getErr := svc.Get(ctx)
			return getErr == nil && got.Active && got.Preparation.State == "ready" &&
				got.Operation != nil && got.Operation.State != "running"
		})
	}
	got, err := svc.Get(ctx)
	require.NoError(f.t, err)
	return got
}

func waitFor(t testing.TB, ctx context.Context, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Fatal("condition was not satisfied before deadline")
}
