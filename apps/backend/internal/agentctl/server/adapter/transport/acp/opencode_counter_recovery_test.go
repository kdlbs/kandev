package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/coder/acp-go-sdk"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	dbutil "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/usage"
)

func runOpenCodeCounterRecovery(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "opencode-counter.db")
	openRepo := func() (*sqliterepo.Repository, *sqlx.DB) {
		conn, err := dbutil.OpenSQLite(dbPath)
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		db := sqlx.NewDb(conn, "sqlite3")
		repo, err := sqliterepo.NewWithDB(db, db, nil)
		if err != nil {
			t.Fatalf("init repo: %v", err)
		}
		return repo, db
	}
	repo, db := openRepo()
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-oc", WorkspaceID: "ws-oc", Title: "oc", Priority: "medium"}); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session-oc", TaskID: "task-oc", State: models.TaskSessionStateWaitingForInput}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	eb := bus.NewMemoryEventBus(logger.Default())
	var (
		writer  *usage.Writer
		adapter *Adapter
	)
	startWriter := func() {
		writer = usage.NewWriter(repo, nil, nil)
		writer.Start()
		if err := writer.Subscribe(eb); err != nil {
			t.Fatalf("subscribe writer: %v", err)
		}
	}
	// Derive the production provider scope from host configuration rather than
	// assigning adapter-only identity fields directly in the fixture.
	hostInstallHome := t.TempDir()
	hostEnv := []string{
		"HOME=" + t.TempDir(),
		"OPENCODE_CONFIG_DIR=" + t.TempDir(),
		"OPENAI_API_KEY=synthetic-opencode-account",
		"PATH=/usr/bin",
	}
	usageAccount, usageEpoch := shared.DeriveUsageIdentity(hostInstallHome, "ws-oc", openCodeAgentID, hostEnv)
	if usageAccount == "" || usageEpoch == "" {
		t.Fatal("host configuration produced no provider identity")
	}
	newAdapter := func() *Adapter {
		log, _ := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stderr"})
		return NewAdapter(&shared.Config{
			AgentID: openCodeAgentID, WorkDir: "/tmp/test",
			UsageAccountID: usageAccount, UsageCounterEpoch: usageEpoch,
		}, log)
	}
	startWriter()
	adapter = newAdapter()
	t.Cleanup(func() { _ = adapter.Close() })
	const sessionID = "session-oc"
	const taskID = "task-oc"
	samples := []struct {
		amount     float64
		restart    bool
		loadReplay bool
		reopen     bool
	}{
		{0.49644, false, false, false},
		{1.84198, true, false, false},
		{2.03955, false, false, false},
		{2.13326, false, false, true},
		{2.13326, true, true, false},
		{2.13326, false, false, false},
	}
	var lastReplaySample float64
	publishCompletion := func(seq int, sample usageSample, duplicate bool) {
		usagePayload := &streams.PromptUsage{
			InputTokens: 100, OutputTokens: 10, OutputTokensPresent: true,
			ProviderReportedCostCumulativeSubcents: sample.cumulativeSubcents,
			ProviderReportedCostCumulativePresent:  sample.cumulativePresent,
			CostCurrency:                           sample.costCurrency,
			CounterKey:                             adapter.usageCounterKey(sessionID, sample.costCurrency),
			CounterMode:                            "cumulative",
			CounterStartMode:                       sample.startMode,
			CounterBaselinePresent:                 sample.baselinePresent,
			CounterBaselineSubcents:                sample.baselineSubcents,
			UsageTransport:                         "acp",
			UsageLifecycle:                         "live",
		}
		data := map[string]any{
			"task_id": taskID, "session_id": sessionID,
			"usage_event_id": fmt.Sprintf("evt-oc-%d", seq),
			"model":          "gpt-5", "agent_type": openCodeAgentID,
			"usage": usagePayload,
		}
		event := bus.NewEvent(events.SessionPromptUsageUpdated, "test", data)
		if err := eb.Publish(ctx, events.BuildSessionPromptUsageSubject(sessionID), event); err != nil {
			t.Fatalf("publish: %v", err)
		}
		if duplicate {
			if err := eb.Publish(ctx, events.BuildSessionPromptUsageSubject(sessionID), event); err != nil {
				t.Fatalf("publish duplicate: %v", err)
			}
		}
	}
	for i, def := range samples {
		if def.restart {
			_ = adapter.Close()
			adapter = newAdapter()
		}
		if def.reopen {
			writer.Stop()
			if err := db.Close(); err != nil {
				t.Fatalf("close db: %v", err)
			}
			repo, db = openRepo()
			startWriter()
		}
		if def.loadReplay {
			// A resumed adapter may observe the last cumulative sample during
			// load replay. It seeds the restored baseline and is consumed
			// before the prompt's own completion sample.
			adapter.convertUsageUpdate(sessionID, usageUpdateWithCost(200_000, 120, lastReplaySample, "USD"))
			adapter.mu.Lock()
			adapter.consumeUsageBaselineLocked(sessionID)
			adapter.mu.Unlock()
		}
		adapter.convertUsageUpdate(sessionID, usageUpdateWithCost(200_000, int64(100+i*10), def.amount, "USD"))
		sample := adapter.consumeUsageSample(sessionID)
		if !sample.cumulativePresent {
			t.Fatalf("sample %d did not retain a cumulative USD reading", i)
		}
		lastReplaySample = def.amount
		publishCompletion(i, sample, i == 2)
	}
	// A loaded session keeps reporting restored starts for this adapter. Each
	// cumulative reading must become the next prompt's proved baseline.
	wantBaselines := []int64{21332, 22000}
	for i, amount := range []float64{2.2, 2.25} {
		adapter.convertUsageUpdate(sessionID, usageUpdateWithCost(200_000, int64(170+i), amount, "USD"))
		sample := adapter.consumeUsageSample(sessionID)
		if !sample.baselinePresent || sample.baselineSubcents != wantBaselines[i] {
			t.Fatalf("post-load sample %d baseline = %+v, want previous cumulative reading", i, sample)
		}
		publishCompletion(len(samples)+i, sample, false)
	}
	// Second monetary sequence on an independent counter.
	for i, amount := range []float64{0.26797612, 0.34175721} {
		adapter.convertUsageUpdate("session-oc-2", usageUpdateWithCost(200_000, int64(50+i), amount, "USD"))
		sample := adapter.consumeUsageSample("session-oc-2")
		usagePayload := &streams.PromptUsage{
			InputTokens: 100, OutputTokens: 5, OutputTokensPresent: true,
			ProviderReportedCostCumulativeSubcents: sample.cumulativeSubcents,
			ProviderReportedCostCumulativePresent:  true,
			CostCurrency:                           "USD",
			CounterKey:                             adapter.usageCounterKey("session-oc-2", "USD"),
			CounterMode:                            "cumulative",
			CounterStartMode:                       "fresh",
			UsageTransport:                         "acp",
		}
		data := map[string]any{
			"task_id": taskID, "session_id": sessionID,
			"usage_event_id": fmt.Sprintf("evt-oc2-%d", i),
			"model":          "gpt-5", "agent_type": openCodeAgentID, "usage": usagePayload,
		}
		if err := eb.Publish(ctx, events.BuildSessionPromptUsageSubject(sessionID), bus.NewEvent(events.SessionPromptUsageUpdated, "test", data)); err != nil {
			t.Fatalf("publish second sequence: %v", err)
		}
	}
	writer.Stop()
	_ = adapter.Close()
	rows, err := repo.ListTaskUsageEvents(ctx, taskID, 0)
	if err != nil {
		t.Fatalf("list rows: %v", err)
	}
	want := []int64{4964, 13455, 1976, 937, 0, 0, 668, 500, 2679, 738}
	if len(rows) != len(want) {
		t.Fatalf("row count = %d, want %d", len(rows), len(want))
	}
	for i, expected := range want {
		if rows[i].CostSubcents != expected {
			t.Fatalf("row %d cost = %d, want %d (all=%v)", i, rows[i].CostSubcents, expected, rowCosts(rows))
		}
	}
	if sum := int64(4964 + 13455 + 1976 + 937 + 668 + 500); sum != 22500 {
		t.Fatalf("sum arithmetic = %d, want last cumulative 22500", sum)
	}
	var highWater int64
	if err := db.Get(&highWater, `SELECT high_water FROM task_usage_counters WHERE counter_key = ?`, adapter.usageCounterKey(sessionID, "USD")); err != nil {
		t.Fatalf("counter row: %v", err)
	}
	if highWater != 22500 {
		t.Fatalf("high water = %d, want 22500", highWater)
	}
	// Deliver the accepted obligations through the real Office repository and
	// compare the independent Office projection with the ledger.
	officeRepo, err := officesqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init office repo: %v", err)
	}
	obligations, err := officeRepo.ListPendingUsageObligations(ctx, "ws-oc", 100)
	if err != nil || len(obligations) != len(want) {
		t.Fatalf("pending office obligations = %d err=%v want %d", len(obligations), err, len(want))
	}
	for _, obligation := range obligations {
		var payload sqliterepo.OfficeObligationPayload
		if err := json.Unmarshal([]byte(obligation.Payload), &payload); err != nil {
			t.Fatalf("decode obligation payload: %v", err)
		}
		occurred, err := time.Parse(time.RFC3339Nano, payload.OccurredAt)
		if err != nil {
			t.Fatalf("parse obligation occurrence: %v", err)
		}
		usageEventID := payload.UsageEventID
		turnID := payload.TurnID
		source := officemodels.CostSource(payload.CostSource)
		contract := int64(payload.ContractVersion)
		event := &officemodels.CostEvent{
			SessionID: payload.SessionID, TaskID: payload.TaskID, AgentProfileID: payload.AgentProfileID,
			Model: payload.Model, Provider: payload.Provider, TokensIn: payload.TokensIn,
			TokensCachedIn: payload.TokensCachedRead + payload.TokensCachedWrite,
			CostSubcents:   payload.CostSubcents, Estimated: payload.Estimated, OccurredAt: occurred,
			UsageEventID: &usageEventID, CostSource: &source, CostContractVersion: &contract,
		}
		if turnID != "" {
			event.TurnID = &turnID
		}
		receiptID, _, err := officeRepo.DeliverUsageObligation(ctx, event)
		if err != nil {
			t.Fatalf("deliver obligation: %v", err)
		}
		settled, err := officeRepo.SettleUsageObligation(ctx, obligation.ObligationID, receiptID)
		if err != nil || !settled {
			t.Fatalf("settle obligation = %v err=%v", settled, err)
		}
	}
	events, err := officeRepo.ListCostEvents(ctx, "ws-oc")
	if err != nil || len(events) != len(want) {
		t.Fatalf("office cost events = %d err=%v want %d", len(events), err, len(want))
	}
	var officeSum int64
	for _, event := range events {
		officeSum += event.CostSubcents
		if event.UsageEventID == nil || *event.UsageEventID == "" {
			t.Fatalf("office event lacks accepted usage identity: %#v", event)
		}
	}
	if officeSum != 25917 {
		t.Fatalf("office cost sum = %d, want 25917", officeSum)
	}
	repeat, err := officeRepo.ListPendingUsageObligations(ctx, "ws-oc", 100)
	if err != nil || len(repeat) != 0 {
		t.Fatalf("pending after delivery = %d err=%v want 0", len(repeat), err)
	}
}

func rowCosts(rows []*models.TaskUsageEvent) []int64 {
	out := make([]int64, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.CostSubcents)
	}
	return out
}

func TestOpenCodeCounterRestoreWithoutReplayTrackerAndQuantizerOverflow(t *testing.T) {
	a := newTestAdapterForAgent(openCodeAgentID)
	defer func() { _ = a.Close() }()
	a.consumeUsageBaselineLocked("review-restored")
	a.recordUsageAndMaxSize("review-restored", 1000, 11, &sdk.Cost{Amount: 19.75, Currency: "USD"})
	sample := a.consumeUsageSample("review-restored")
	if sample.startMode == "fresh" || !sample.cumulativePresent || sample.cumulativeSubcents != 197500 {
		t.Fatalf("restored sample = %+v, want restored cumulative 197500", sample)
	}
	if value, ok := quantizeAcpUSDSubcents(float64(math.MaxInt64) / 10000); ok {
		t.Fatalf("quantizer accepted overflow %d", value)
	}
}

func TestOpenCodeCounterIdentityGapWhenUnverified(t *testing.T) {
	a := newTestAdapterForAgent(openCodeAgentID)
	defer func() { _ = a.Close() }()
	a.recordUsageAndMaxSize("review-gap", 1000, 11, &sdk.Cost{Amount: 19.75, Currency: "USD"})
	if key := a.usageCounterKey("review-gap", "USD"); key != "" {
		t.Fatalf("unverified adapter produced shared counter key %q", key)
	}
	if _, _, ok := a.usageCounterIdentity("review-gap", "USD"); ok {
		t.Fatal("unverified adapter reported counter identity")
	}
}
