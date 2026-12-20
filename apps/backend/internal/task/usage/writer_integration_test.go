package usage

// End-to-end coverage through the real bus -> Writer -> *sqlite.Repository
// path (docs/specs/task-cost-ledger/spec.md AC-16, AC-34), as opposed to the
// fakeUsageRepo test double used everywhere else in this package.

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kandev/kandev/internal/common/logger"
	dbutil "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// TestWriter_EndToEnd_RealRepoPreservesArrivalOrder pins AC-16 (occurred_at
// ascending, id as tiebreak) together with AC-34 (the bus callback hands off
// to a single serial worker, off the publisher's own goroutine). occurred_at
// is acquired by the worker at processing time (buildRow), not carried on
// the payload, so fast back-to-back events can legitimately collide on that
// column; proving arrival order survives end to end through a real
// repository also proves the id tiebreak is doing its job, not just that
// the column exists in isolation.
func TestWriter_EndToEnd_RealRepoPreservesArrivalOrder(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "writer-e2e.db")
	dbConn, err := dbutil.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })

	repo, err := sqliterepo.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init schema: %v", err)
	}
	if err := repo.CreateTask(context.Background(), &models.Task{
		ID: "task-e2e", WorkspaceID: "ws-1", Title: "e2e", Priority: "medium",
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := repo.CreateTaskSession(context.Background(), &models.TaskSession{
		ID: "session-e2e", TaskID: "task-e2e", State: models.TaskSessionStateWaitingForInput,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}

	w := NewWriter(repo, nil, nil)
	w.Start()

	eb := bus.NewMemoryEventBus(logger.Default())
	if err := w.Subscribe(eb); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	subject := events.BuildSessionPromptUsageSubject("session-e2e")
	const n = 8
	for i := 0; i < n; i++ {
		payload := map[string]any{
			"task_id":        "task-e2e",
			"session_id":     "session-e2e",
			"usage_event_id": fmt.Sprintf("evt-e2e-%d", i),
			"usage":          map[string]any{"input_tokens": int64(i)},
		}
		if err := eb.Publish(context.Background(), subject, &bus.Event{Data: payload}); err != nil {
			t.Fatalf("Publish %d: %v", i, err)
		}
	}

	w.Stop()

	got, err := repo.ListTaskUsageEvents(context.Background(), "task-e2e", 0)
	if err != nil {
		t.Fatalf("ListTaskUsageEvents: %v", err)
	}
	if len(got) != n {
		t.Fatalf("row count = %d, want %d", len(got), n)
	}
	for i, row := range got {
		want := fmt.Sprintf("evt-e2e-%d", i)
		if row.UsageEventID != want {
			t.Errorf("row %d usage_event_id = %q, want %q (arrival order must survive the occurred_at+id ordering)", i, row.UsageEventID, want)
		}
	}
}

func openLiveAcceptanceRepo(t *testing.T) (*sqliterepo.Repository, *sqlx.DB) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "live-acceptance.db")
	dbConn, err := dbutil.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	repo, err := sqliterepo.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init schema: %v", err)
	}
	return repo, db
}

func seedLiveAcceptanceScope(t *testing.T, repo *sqliterepo.Repository, taskID, sessionID string) {
	t.Helper()
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: "ws-live", Title: "live", Priority: "medium",
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID, State: models.TaskSessionStateWaitingForInput,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
}

func liveAcceptanceEvent(taskID, sessionID, eventID, correlationID string) map[string]any {
	return map[string]any{
		"task_id":        taskID,
		"session_id":     sessionID,
		"usage_event_id": eventID,
		"correlation_id": correlationID,
		"transport":      "acp",
		"model":          "gpt-5-mini",
		"agent_type":     "opencode-acp",
		"usage": map[string]any{
			"input_tokens":          100,
			"output_tokens":         30,
			"output_tokens_present": true,
			"cached_read_tokens":    25,
		},
	}
}

func counterAcceptanceEvent(taskID, sessionID, eventID, key string, amount int64, startMode string) map[string]any {
	return map[string]any{
		"task_id":        taskID,
		"session_id":     sessionID,
		"usage_event_id": eventID,
		"model":          "gpt-5-mini",
		"agent_type":     "opencode-acp",
		"usage": map[string]any{
			"input_tokens":          100,
			"output_tokens":         30,
			"output_tokens_present": true,
			"provider_reported_cost_cumulative_subcents": amount,
			"provider_reported_cost_cumulative_present":  true,
			"cost_currency":      "USD",
			"counter_key":        key,
			"counter_mode":       "cumulative",
			"counter_start_mode": startMode,
			"usage_transport":    "acp",
			"usage_lifecycle":    "live",
		},
	}
}

func publishLiveAcceptance(t *testing.T, eb bus.EventBus, sessionID string, payload any) {
	t.Helper()
	if err := eb.Publish(context.Background(), events.BuildSessionPromptUsageSubject(sessionID),
		bus.NewEvent(events.SessionPromptUsageUpdated, "test", payload)); err != nil {
		t.Fatalf("publish: %v", err)
	}
}

func TestWriter_EndToEnd_LiveAcceptance(t *testing.T) {
	repo, db := openLiveAcceptanceRepo(t)
	ctx := context.Background()
	seedLiveAcceptanceScope(t, repo, "task-live", "session-live")
	observedCore, observedLogs := observer.New(zapcore.InfoLevel)
	log, err := logger.NewFromZap(zap.New(observedCore))
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	w := NewWriter(repo, nil, log)
	w.Start()
	eb := bus.NewMemoryEventBus(logger.Default())
	if err := w.Subscribe(eb); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	beforeDecode := expvarMapValue(eventsDroppedTotal, usageMetricLabel("reason", "decode_error"))
	_ = eb.Publish(ctx, events.BuildSessionPromptUsageSubject("session-live"),
		&bus.Event{Data: map[string]any{"bad": make(chan int)}})
	publishLiveAcceptance(t, eb, "session-live",
		liveAcceptanceEvent("task-live", "session-live", "evt-live-1", "corr-live-1"))

	// Injected transactional write failure must roll back everything and then
	// accept the redelivered event exactly once.
	if _, err := db.Exec(`CREATE TRIGGER fail_live_usage BEFORE INSERT ON task_usage_events
		WHEN NEW.usage_event_id = 'evt-live-fail' BEGIN SELECT RAISE(ABORT, 'injected write failure'); END`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	publishLiveAcceptance(t, eb, "session-live",
		liveAcceptanceEvent("task-live", "session-live", "evt-live-fail", "corr-live-fail"))
	publishLiveAcceptance(t, eb, "session-live",
		liveAcceptanceEvent("task-live", "session-live", "evt-live-2", "corr-live-2"))
	// Duplicate completion redelivery.
	publishLiveAcceptance(t, eb, "session-live",
		liveAcceptanceEvent("task-live", "session-live", "evt-live-2", "corr-live-2"))
	w.Stop()

	if _, err := db.Exec(`DROP TRIGGER fail_live_usage`); err != nil {
		t.Fatalf("drop trigger: %v", err)
	}
	w2 := NewWriter(repo, nil, log)
	w2.Start()
	if err := w2.Subscribe(eb); err != nil {
		t.Fatalf("subscribe second writer: %v", err)
	}
	publishLiveAcceptance(t, eb, "session-live",
		liveAcceptanceEvent("task-live", "session-live", "evt-live-fail", "corr-live-fail"))
	w2.Stop()

	rows, err := repo.ListTaskUsageEvents(ctx, "task-live", 0)
	if err != nil {
		t.Fatalf("list live rows: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("accepted rows = %d, want 3 (evt-live-1, evt-live-2, recovered evt-live-fail)", len(rows))
	}
	var receiptCount, obligationCount int
	if err := db.Get(&receiptCount, `SELECT COUNT(*) FROM task_usage_receipts WHERE task_id = 'task-live' AND status = 'accepted'`); err != nil {
		t.Fatalf("receipts: %v", err)
	}
	if err := db.Get(&obligationCount, `SELECT COUNT(*) FROM task_usage_office_obligations WHERE task_id = 'task-live' AND status = 'pending'`); err != nil {
		t.Fatalf("obligations: %v", err)
	}
	if receiptCount != 3 || obligationCount != 3 {
		t.Fatalf("receipts/obligations = %d/%d, want 3/3", receiptCount, obligationCount)
	}
	var sessionCost int64
	if err := db.Get(&sessionCost, `SELECT cost_subcents FROM task_sessions WHERE id = 'session-live'`); err != nil {
		t.Fatalf("session rollup: %v", err)
	}
	if sessionCost != 0 {
		t.Fatalf("unpriced session cost = %d, want 0", sessionCost)
	}

	// The bounded queue is a wakeup; queued work is staged durably before
	// admission and never dropped on a full channel.
	beforeOverflow := expvarMapValue(eventsDroppedTotal, usageMetricLabel("reason", "overflow"))
	blocked := NewWriter(repo, nil, log)
	for i := 0; i < 3; i++ {
		_ = blocked.admit(&usageEventPayload{TaskID: "task-live", UsageEventID: fmt.Sprintf("overflow-%d", i),
			Usage: &promptUsagePayload{}})
	}
	if got := expvarMapValue(eventsDroppedTotal, usageMetricLabel("reason", "overflow")) - beforeOverflow; got != 0 {
		t.Fatalf("overflow drop delta = %d, want 0 with durable staging", got)
	}
	var staged int
	if err := db.Get(&staged, `SELECT COUNT(*) FROM task_usage_pending_writes WHERE task_id='task-live'`); err != nil {
		t.Fatalf("staged count: %v", err)
	}
	if staged != 3 {
		t.Fatalf("staged overflow rows = %d, want 3", staged)
	}
	if _, err := db.Exec(`DELETE FROM task_usage_pending_writes WHERE task_id='task-live'`); err != nil {
		t.Fatalf("cleanup staged: %v", err)
	}
	blocked.cancelWork()

	afterDecode := expvarMapValue(eventsDroppedTotal, usageMetricLabel("reason", "decode_error"))
	if afterDecode-beforeDecode != 1 {
		t.Fatalf("decode drop delta = %d, want 1", afterDecode-beforeDecode)
	}
	logText := ""
	var sawCorrelationWrite bool
	for _, entry := range observedLogs.All() {
		ctx := entry.ContextMap()
		if ctx["correlation_id"] != nil {
			logText += fmt.Sprint(ctx["correlation_id"], ctx["stage"], ctx["reason"])
		}
		if ctx["correlation_id"] == "corr-live-1" && ctx["stage"] == "write" {
			sawCorrelationWrite = true
		}
	}
	if !sawCorrelationWrite {
		t.Fatalf("structured log missing correlation/stage outcome: %s", logText)
	}
	if strings.Contains(logText, "SECRET-RAW-PAYLOAD") {
		t.Fatal("raw payload leaked into logs")
	}
}

func TestWriter_EndToEnd_CounterBoundaries(t *testing.T) {
	repo, db := openLiveAcceptanceRepo(t)
	ctx := context.Background()
	seedLiveAcceptanceScope(t, repo, "task-counter", "session-counter")
	w := NewWriter(repo, nil, nil)
	w.Start()
	eb := bus.NewMemoryEventBus(logger.Default())
	if err := w.Subscribe(eb); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	const key = "opencode-acp:acp:thread-1:usd_cost:USD"
	steps := []struct {
		id     string
		amount int64
		key    string
		mode   string
	}{
		{"c1", 20000, key, "fresh"},
		{"c2", 10000, key, "fresh"},                                         // stale decrease -> monetary gap
		{"c3", 20000, key, "fresh"},                                         // equal -> measured zero row
		{"c4", 25000, key, "fresh"},                                         // growth 5000
		{"c5", 10000, "opencode-acp:acp:thread-2:usd_cost:USD", "restored"}, // missing baseline gap
		{"c6", 12000, "opencode-acp:acp:thread-2:usd_cost:USD", "fresh"},    // accepted 2000 from baseline? gap restored recorded high water 10000, so 2000
		{"c7", 5000, "opencode-acp:acp:thread-3:usd_cost:USD", "fresh"},     // new counter isolated
	}
	for _, step := range steps {
		publishLiveAcceptance(t, eb, "session-counter",
			counterAcceptanceEvent("task-counter", "session-counter", "evt-"+step.id, step.key, step.amount, step.mode))
	}
	// Unsupported currency is rejected, not converted to USD.
	eur := counterAcceptanceEvent("task-counter", "session-counter", "evt-eur", "opencode-acp:acp:thread-4:usd_cost:EUR", 1000, "fresh")
	usage := eur["usage"].(map[string]any)
	usage["cost_currency"] = "EUR"
	publishLiveAcceptance(t, eb, "session-counter", eur)
	// Legacy incremental prompt usage stays unchanged and unpriced when no cost sample exists.
	legacy := liveAcceptanceEvent("task-counter", "session-counter", "evt-legacy", "corr-legacy")
	legacy["usage"].(map[string]any)["provider_reported_cost_present"] = true
	legacy["usage"].(map[string]any)["provider_reported_cost_subcents"] = 0
	publishLiveAcceptance(t, eb, "session-counter", legacy)
	w.Stop()

	rows, err := repo.ListTaskUsageEvents(ctx, "task-counter", 0)
	if err != nil {
		t.Fatalf("list rows: %v", err)
	}
	got := make([]int64, 0, len(rows))
	for _, row := range rows {
		got = append(got, row.CostSubcents)
	}
	want := []int64{20000, 0, 0, 5000, 0, 2000, 5000, 0}
	if len(got) != len(want) {
		t.Fatalf("accepted costs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("accepted costs = %v, want %v", got, want)
		}
	}
	var gapCount int
	if err := db.Get(&gapCount, `SELECT COUNT(*) FROM task_usage_receipts WHERE task_id='task-counter' AND status='gap'`); err != nil {
		t.Fatalf("gap receipts: %v", err)
	}
	if gapCount != 2 {
		t.Fatalf("gap receipts = %d, want 2 (stale decrease and missing restored baseline)", gapCount)
	}
	for _, row := range rows {
		if row.UsageEventID == "evt-c2" || row.UsageEventID == "evt-c5" {
			if row.CostSource != CostSourceUnpriced || row.TokensTotal == 0 {
				t.Fatalf("counter gap did not preserve independent tokens: %+v", row)
			}
		}
	}
	var highWater int64
	if err := db.Get(&highWater, `SELECT high_water FROM task_usage_counters WHERE counter_key = ?`, key); err != nil {
		t.Fatalf("counter checkpoint: %v", err)
	}
	if highWater != 25000 {
		t.Fatalf("counter high water = %d, want 25000", highWater)
	}
	var legacySource string
	if err := db.Get(&legacySource, `SELECT cost_source FROM task_usage_events WHERE usage_event_id='evt-legacy'`); err != nil {
		t.Fatalf("legacy row: %v", err)
	}
	if legacySource != CostSourceProviderReported {
		t.Fatalf("legacy explicit zero cost source = %q, want provider_reported", legacySource)
	}
}

func TestWriterMissingEndpointFencesCumulativeSpend(t *testing.T) {
	repo, _ := openLiveAcceptanceRepo(t)
	seedLiveAcceptanceScope(t, repo, "task-gap", "session-gap")
	writer := NewWriter(repo, nil, nil)
	writer.Start()
	t.Cleanup(writer.Stop)
	const key = "opencode:counter"
	for _, step := range []struct {
		id     string
		amount int64
		gap    bool
	}{
		{"initial", 10000, false}, {"missing", 0, true}, {"reanchor", 13000, false}, {"next", 14000, false},
	} {
		payload := counterAcceptanceEvent("task-gap", "session-gap", step.id, key, step.amount, "fresh")
		if step.gap {
			usage := payload["usage"].(map[string]any)
			delete(usage, "provider_reported_cost_cumulative_present")
			delete(usage, "provider_reported_cost_cumulative_subcents")
			usage["counter_gap_reason"] = "missing_counter_endpoint"
		}
		if err := writer.AdmitUsage(t.Context(), bus.NewEvent(events.SessionPromptUsageUpdated, "test", payload)); err != nil {
			t.Fatal(err)
		}
	}
	writer.Stop()
	rows, err := repo.ListTaskUsageEvents(t.Context(), "task-gap", 0)
	if err != nil || len(rows) != 4 {
		t.Fatalf("rows = %d, error = %v", len(rows), err)
	}
	want := map[string]int64{"initial": 10000, "missing": 0, "reanchor": 0, "next": 1000}
	for _, row := range rows {
		if row.CostSubcents != want[row.UsageEventID] || row.TokensTotal == 0 {
			t.Fatalf("usage row %q: cost=%d tokens=%d", row.UsageEventID, row.CostSubcents, row.TokensTotal)
		}
	}
}

func waitForCount(t *testing.T, db *sqlx.DB, query string, args []interface{}, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var got int
		if err := db.Get(&got, query, args...); err == nil && got == want {
			return
		}
		if time.Now().After(deadline) {
			var got int
			_ = db.Get(&got, query, args...)
			t.Fatalf("waitForCount query=%q got=%d want=%d", query, got, want)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestWriterDurableStagingRecoveryAndLostWakeup(t *testing.T) {
	repo, db := openLiveAcceptanceRepo(t)
	ctx := context.Background()
	seedLiveAcceptanceScope(t, repo, "task-staged", "session-staged")
	if _, err := db.Exec(`CREATE TRIGGER fail_staged_retry BEFORE INSERT ON task_usage_events
		WHEN NEW.usage_event_id = 'evt-staged-retry' BEGIN SELECT RAISE(ABORT, 'injected staged failure'); END`); err != nil {
		t.Fatalf("trigger: %v", err)
	}
	w := NewWriter(repo, nil, nil)
	w.Start()
	eb := bus.NewMemoryEventBus(logger.Default())
	if err := w.Subscribe(eb); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	publishLiveAcceptance(t, eb, "session-staged",
		liveAcceptanceEvent("task-staged", "session-staged", "evt-staged-retry", "corr-staged"))
	waitForCount(t, db, `SELECT COUNT(*) FROM task_usage_pending_writes WHERE task_id = ?`, []interface{}{"task-staged"}, 1)
	if _, err := db.Exec(`DROP TRIGGER fail_staged_retry`); err != nil {
		t.Fatalf("drop trigger: %v", err)
	}
	waitForCount(t, db, `SELECT COUNT(*) FROM task_usage_events WHERE usage_event_id = 'evt-staged-retry'`, nil, 1)
	waitForCount(t, db, `SELECT COUNT(*) FROM task_usage_pending_writes WHERE task_id = ?`, []interface{}{"task-staged"}, 0)
	w.Stop()

	// A staged row written before a crash must drain without any new bus event.
	raw, err := json.Marshal(liveAcceptanceEvent("task-staged", "session-staged", "evt-lost-wakeup", "corr-wake"))
	if err != nil {
		t.Fatalf("marshal staged payload: %v", err)
	}
	if err := repo.StageTaskUsageWrite(ctx, "staged-lost-wakeup", "evt-lost-wakeup", "task-staged",
		raw, time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatalf("stage lost wakeup: %v", err)
	}
	w2 := NewWriter(repo, nil, nil)
	w2.Start()
	waitForCount(t, db, `SELECT COUNT(*) FROM task_usage_events WHERE usage_event_id = 'evt-lost-wakeup'`, nil, 1)
	waitForCount(t, db, `SELECT COUNT(*) FROM task_usage_pending_writes WHERE pending_id = 'staged-lost-wakeup'`, nil, 0)
	w2.Stop()
}

func TestWriterTrustedBaselineBoundsFirstObservation(t *testing.T) {
	repo, db := openLiveAcceptanceRepo(t)
	seedLiveAcceptanceScope(t, repo, "task-baseline", "session-baseline")
	w := NewWriter(repo, nil, nil)
	w.Start()
	eb := bus.NewMemoryEventBus(logger.Default())
	if err := w.Subscribe(eb); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	first := counterAcceptanceEvent("task-baseline", "session-baseline", "evt-base-1", "oc:review-restored", 197500, "fresh")
	publishLiveAcceptance(t, eb, "session-baseline", first)
	second := counterAcceptanceEvent("task-baseline", "session-baseline", "evt-base-2", "oc:review-restored", 197800, "fresh")
	usage := second["usage"].(map[string]any)
	usage["counter_baseline_present"] = true
	usage["counter_baseline_subcents"] = 197750
	publishLiveAcceptance(t, eb, "session-baseline", second)
	w.Stop()
	var cost int64
	if err := db.Get(&cost, `SELECT cost_subcents FROM task_usage_events WHERE usage_event_id = 'evt-base-2'`); err != nil {
		t.Fatalf("baseline event: %v", err)
	}
	if cost != 50 {
		t.Fatalf("trusted baseline event cost = %d, want 50", cost)
	}
}

func TestWriterStagedRetryPreservesOccurrenceAndFIFOOrder(t *testing.T) {
	repo, db := openLiveAcceptanceRepo(t)
	ctx := context.Background()
	seedLiveAcceptanceScope(t, repo, "task-fifo", "session-fifo")
	if _, err := db.Exec(`CREATE TRIGGER fail_fifo_head BEFORE INSERT ON task_usage_events
		WHEN NEW.usage_event_id = 'fifo-1' BEGIN SELECT RAISE(ABORT, 'injected head failure'); END`); err != nil {
		t.Fatal(err)
	}
	oldOccurred := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	first := counterAcceptanceEvent("task-fifo", "session-fifo", "fifo-1", "oc-fifo", 1000, "fresh")
	first["staged_occurred_at"] = oldOccurred.Format(time.RFC3339Nano)
	firstRaw, _ := json.Marshal(first)
	if err := repo.StageTaskUsageWrite(ctx, "fifo-pending-1", "fifo-1", "task-fifo", firstRaw, time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	w := NewWriter(repo, nil, nil)
	w.Start()
	eb := bus.NewMemoryEventBus(logger.Default())
	if err := w.Subscribe(eb); err != nil {
		t.Fatal(err)
	}
	second := counterAcceptanceEvent("task-fifo", "session-fifo", "fifo-2", "oc-fifo", 2000, "fresh")
	publishLiveAcceptance(t, eb, "session-fifo", second)
	time.Sleep(150 * time.Millisecond)
	if _, err := db.Exec(`DROP TRIGGER fail_fifo_head`); err != nil {
		t.Fatal(err)
	}
	waitForCount(t, db, `SELECT COUNT(*) FROM task_usage_events WHERE task_id = 'task-fifo'`, nil, 2)
	w.Stop()
	rows, err := repo.ListTaskUsageEvents(ctx, "task-fifo", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].UsageEventID != "fifo-1" || rows[1].UsageEventID != "fifo-2" {
		t.Fatalf("FIFO order rows = %#v", rows)
	}
	if !rows[0].OccurredAt.UTC().Equal(oldOccurred) {
		t.Fatalf("staged retry occurrence = %s, want preserved %s", rows[0].OccurredAt.UTC(), oldOccurred)
	}
	if rows[0].CostSubcents != 1000 || rows[1].CostSubcents != 1000 {
		t.Fatalf("counter costs = %d/%d, want 1000/1000", rows[0].CostSubcents, rows[1].CostSubcents)
	}
}

func TestWriterCounterIdentityGapPreservesTypedTokens(t *testing.T) {
	repo, db := openLiveAcceptanceRepo(t)
	seedLiveAcceptanceScope(t, repo, "task-gap", "session-gap")
	w := NewWriter(repo, nil, nil)
	w.Start()
	eb := bus.NewMemoryEventBus(logger.Default())
	if err := w.Subscribe(eb); err != nil {
		t.Fatal(err)
	}
	payload := liveAcceptanceEvent("task-gap", "session-gap", "evt-gap", "corr-gap")
	payload["usage"].(map[string]any)["counter_gap_reason"] = "missing_counter_identity"
	publishLiveAcceptance(t, eb, "session-gap", payload)
	w.Stop()
	var got struct {
		TokensIn     int64  `db:"tokens_in"`
		CachedRead   int64  `db:"tokens_cached_read"`
		TokensOut    int64  `db:"tokens_out"`
		TokensTotal  int64  `db:"tokens_total"`
		CostSubcents int64  `db:"cost_subcents"`
		CostSource   string `db:"cost_source"`
	}
	if err := db.Get(&got, `SELECT tokens_in, COALESCE(tokens_cached_read,0) AS tokens_cached_read,
		COALESCE(tokens_out,0) AS tokens_out, tokens_total, cost_subcents, cost_source
		FROM task_usage_events WHERE task_id = 'task-gap' AND usage_event_id = 'evt-gap'`); err != nil {
		t.Fatalf("gap token row: %v", err)
	}
	if got.TokensIn != 100 || got.CachedRead != 25 || got.TokensOut != 30 || got.TokensTotal != 155 ||
		got.CostSubcents != 0 || got.CostSource != "unpriced" {
		t.Fatalf("gap token row = %+v, want typed tokens with unpriced zero cost", got)
	}
	var reason, status string
	if err := db.QueryRow(`SELECT reason, status FROM task_usage_receipts WHERE task_id = 'task-gap' ORDER BY created_at DESC LIMIT 1`).Scan(&reason, &status); err != nil || reason != "missing_counter_identity" || status != "gap" {
		t.Fatalf("gap receipt reason=%q status=%q err=%v", reason, status, err)
	}
	var obligationPayload string
	if err := db.QueryRow(`SELECT payload FROM task_usage_office_obligations
		WHERE usage_event_id = 'evt-gap' AND task_id = 'task-gap'`).Scan(&obligationPayload); err != nil {
		t.Fatalf("gap office obligation: %v", err)
	}
	var obligation struct {
		TokensIn         int64  `json:"tokens_in"`
		TokensCachedRead int64  `json:"tokens_cached_read"`
		TokensOut        int64  `json:"tokens_out"`
		CostSubcents     int64  `json:"cost_subcents"`
		CostSource       string `json:"cost_source"`
	}
	if err := json.Unmarshal([]byte(obligationPayload), &obligation); err != nil {
		t.Fatalf("decode gap obligation payload: %v", err)
	}
	if obligation.TokensIn != 100 || obligation.TokensCachedRead != 25 || obligation.TokensOut != 30 ||
		obligation.CostSubcents != 0 || obligation.CostSource != "unpriced" {
		t.Fatalf("gap obligation payload = %+v, want typed tokens with unpriced zero cost", obligation)
	}
}
