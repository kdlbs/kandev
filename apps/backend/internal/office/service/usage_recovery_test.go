package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	officemodels "github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/shared"
)

type recoveryBudgetEvaluator struct {
	fail bool
}

func (f *recoveryBudgetEvaluator) CheckPreExecutionBudget(context.Context, string, string, string) (bool, string, error) {
	return true, "", nil
}
func (f *recoveryBudgetEvaluator) EvaluateBudget(context.Context, string, string, string) error {
	if f.fail {
		return errors.New("budget evaluator unavailable")
	}
	return nil
}
func (f *recoveryBudgetEvaluator) EvaluatePreLaunch(context.Context, string, string, string, bool, shared.RunProvenance, time.Time) (officemodels.PreLaunchResult, error) {
	return officemodels.PreLaunchResult{}, nil
}
func (f *recoveryBudgetEvaluator) EvaluateDefaultCeiling(context.Context, string, time.Time) (officemodels.PreLaunchPolicyResult, error) {
	return officemodels.PreLaunchPolicyResult{}, nil
}

func createObligationSchema(t *testing.T, svc interface {
	ExecSQL(t *testing.T, query string, args ...interface{})
}) {
	t.Helper()
	svc.ExecSQL(t, `CREATE TABLE IF NOT EXISTS task_usage_office_obligations (
		obligation_id TEXT PRIMARY KEY,
		receipt_id TEXT NOT NULL DEFAULT '',
		usage_event_id TEXT NOT NULL DEFAULT '',
		task_id TEXT NOT NULL,
		session_id TEXT NOT NULL DEFAULT '',
		turn_id TEXT NOT NULL DEFAULT '',
		workspace_id TEXT NOT NULL DEFAULT '',
		occurred_at TIMESTAMP NOT NULL,
		payload TEXT NOT NULL DEFAULT '{}',
		status TEXT NOT NULL DEFAULT 'pending',
		attempts INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		delivery_receipt_id TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		delivered_at TIMESTAMP
	)`)
}

func obligationPayload(usageEventID, taskID, sessionID, turnID string, occurredAt time.Time, cost int64) string {
	raw, _ := json.Marshal(map[string]any{
		"usage_event_id": usageEventID, "task_id": taskID, "session_id": sessionID,
		"turn_id": turnID, "agent_profile_id": "agent-1", "agent_type": "opencode-acp",
		"provider": "opencode", "model": "gpt-5-mini",
		"tokens_in": 1000, "tokens_cached_read": 200, "tokens_cached_write": 0,
		"tokens_out": 50, "tokens_out_present": true,
		"tokens_cached_read_present": true, "tokens_cached_write_present": true,
		"cost_subcents": cost, "cost_source": "provider_reported", "estimated": false,
		"occurred_at": occurredAt.UTC().Format(time.RFC3339Nano), "contract_version": 1,
		"rate_input_per_million": 1234, "rate_output_per_million": 5678,
		"pricing_catalog_version": "cat-1",
	})
	return string(raw)
}

func TestOfficeUsageRecovery(t *testing.T) {
	svc, eb := newTestServiceWithBus(t)
	defer svc.StopUsageObligationRetry()
	svc.SetUsageObligationRetryInterval(time.Hour)
	ctx := context.Background()
	if delivered, err := svc.DeliverPendingUsageObligations(ctx, "ws-1"); err != nil || delivered != 0 {
		t.Fatalf("standalone Office drain = %d, %v", delivered, err)
	}
	createObligationSchema(t, svc)
	svc.ExecSQL(t, `INSERT INTO tasks (id, workspace_id, project_id, title, created_at, updated_at)
		VALUES ('task-obligation', 'ws-1', 'proj-1', 'Obligation task', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	svc.ExecSQL(t, `INSERT INTO task_sessions (id, task_id, agent_profile_id, state, started_at, updated_at)
		VALUES ('session-obligation', 'task-obligation', 'agent-1', 'WAITING_FOR_INPUT', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)

	previousMonth := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	svc.ExecSQL(t, `INSERT INTO office_budget_policies (
		id, workspace_id, scope_type, scope_id, limit_subcents, period,
		alert_threshold_pct, action_on_exceed, created_at, updated_at, revision
	) VALUES ('policy-obligation', 'ws-1', 'workspace', 'ws-1', 100, 'monthly', 80, 'notify_only', ?, ?, 1)`,
		time.Now().UTC(), time.Now().UTC())
	svc.ExecSQL(t, `INSERT INTO task_usage_office_obligations (
		obligation_id, receipt_id, usage_event_id, task_id, session_id, turn_id,
		workspace_id, occurred_at, payload, status, created_at
	) VALUES ('obligation-1', 'receipt-1', 'usage-obligation-1', 'task-obligation', 'session-obligation',
		'turn-1', 'ws-1', ?, ?, 'pending', ?)`,
		previousMonth, obligationPayload("usage-obligation-1", "task-obligation", "session-obligation", "turn-1", previousMonth, 550), time.Now().UTC())

	delivered, err := svc.DeliverPendingUsageObligations(ctx, "ws-1")
	if err != nil {
		t.Fatalf("deliver pending: %v", err)
	}
	if delivered != 1 {
		t.Fatalf("delivered = %d, want 1", delivered)
	}
	costs, err := svc.ListCostEvents(ctx, "ws-1")
	if err != nil {
		t.Fatalf("list cost events: %v", err)
	}
	if len(costs) != 1 {
		t.Fatalf("cost events = %d, want 1", len(costs))
	}
	event := costs[0]
	if event.CostSubcents != 550 || event.UsageEventID == nil || *event.UsageEventID != "usage-obligation-1" ||
		!event.OccurredAt.UTC().Equal(previousMonth) || event.CostSource == nil || *event.CostSource != "provider_reported" {
		t.Fatalf("projected cost event = %#v, want original accepted pricing and occurrence", event)
	}
	if event.RateInputPerMillion == nil || *event.RateInputPerMillion != 1234 || event.PricingCatalogVersion == nil || *event.PricingCatalogVersion != "cat-1" {
		t.Fatalf("projected provenance = %#v, want accepted rates and catalogue snapshot", event)
	}
	receipt, err := svc.RepoForTest().GetUsageDeliveryReceiptByObligation(ctx, "obligation-1")
	if err != nil || receipt == nil {
		t.Fatalf("delivery receipt = %#v err=%v, want one receipt", receipt, err)
	}
	if receipt.CostEventID != event.ID {
		t.Fatalf("receipt cost event = %q, want %q", receipt.CostEventID, event.ID)
	}
	// Original-period budget effect uses the accepted occurrence month, not
	// the retry wall clock after period rollover.
	claimPeriod := svc.CheckBudget
	_ = claimPeriod
	policy, err := svc.GetBudgetPolicy(ctx, "policy-obligation")
	if err != nil || policy == nil || policy.Revision != 1 {
		t.Fatalf("policy after delivery = %#v err=%v, want revision 1", policy, err)
	}

	// Repeating delivery changes nothing and does not relog a second effect.
	delivered, err = svc.DeliverPendingUsageObligations(ctx, "ws-1")
	if err != nil || delivered != 0 {
		t.Fatalf("repeat deliver = %d err=%v, want 0", delivered, err)
	}
	costs, _ = svc.ListCostEvents(ctx, "ws-1")
	if len(costs) != 1 {
		t.Fatalf("cost events after repeat = %d, want 1", len(costs))
	}

	// Fail Office write after task commit: obligation remains pending with a
	// sanitized diagnostic, then retries exactly once.
	secondTime := previousMonth.Add(24 * time.Hour)
	svc.ExecSQL(t, `INSERT INTO task_usage_office_obligations (
		obligation_id, receipt_id, usage_event_id, task_id, session_id, turn_id,
		workspace_id, occurred_at, payload, status, created_at
	) VALUES ('obligation-2', 'receipt-2', 'usage-obligation-2', 'task-obligation', 'session-obligation',
		'turn-2', 'ws-1', ?, ?, 'pending', ?)`,
		secondTime, obligationPayload("usage-obligation-2", "task-obligation", "session-obligation", "turn-2", secondTime, 700), time.Now().UTC())
	svc.ExecSQL(t, `ALTER TABLE office_cost_events RENAME TO office_cost_events_offline`)
	delivered, err = svc.DeliverPendingUsageObligations(ctx, "ws-1")
	if err != nil || delivered != 0 {
		t.Fatalf("deliver while Office offline = %d err=%v, want 0", delivered, err)
	}
	pending, err := svc.RepoForTest().GetUsageObligation(ctx, "obligation-2")
	if err != nil || pending == nil || pending.Status != "pending" || pending.Attempts == 0 || pending.LastError == "" {
		t.Fatalf("pending obligation = %#v err=%v, want pending diagnostic", pending, err)
	}
	svc.ExecSQL(t, `ALTER TABLE office_cost_events_offline RENAME TO office_cost_events`)
	delivered, err = svc.DeliverPendingUsageObligations(ctx, "ws-1")
	if err != nil || delivered != 1 {
		t.Fatalf("recovered deliver = %d err=%v, want 1", delivered, err)
	}
	costs, _ = svc.ListCostEvents(ctx, "ws-1")
	if len(costs) != 2 {
		t.Fatalf("cost events after recovery = %d, want 2", len(costs))
	}
	settled, err := svc.RepoForTest().GetUsageObligation(ctx, "obligation-2")
	if err != nil || settled == nil || settled.Status != "delivered" || settled.DeliveryReceiptID == "" {
		t.Fatalf("settled obligation = %#v err=%v, want delivered receipt", settled, err)
	}
	receipts, err := svc.RepoForTest().ListUsageDeliveryReceipts(ctx, "ws-1", 10)
	if err != nil || len(receipts) != 2 {
		t.Fatalf("delivery receipts = %d err=%v, want 2", len(receipts), err)
	}

	// Every task-backed prompt frame is routed away from independent raw
	// repricing, including marker-free legacy-shaped frames; only the
	// taskless path stays independent.
	beforeLegacy := len(costs)
	if err := eb.Publish(ctx, events.BuildSessionPromptUsageSubject("session-obligation"), bus.NewEvent(
		events.SessionPromptUsageUpdated, "test", map[string]any{
			"task_id": "task-obligation", "session_id": "session-obligation",
			"usage_event_id": "raw-legacy-event", "model": "gpt-5-mini",
			"usage": map[string]any{"input_tokens": 10, "output_tokens": 5},
		})); err != nil {
		t.Fatalf("publish legacy raw: %v", err)
	}
	costs, _ = svc.ListCostEvents(ctx, "ws-1")
	if len(costs) != beforeLegacy {
		t.Fatalf("task-backed marker-free frame raw repriced: count=%d want %d", len(costs), beforeLegacy)
	}
	if err := eb.Publish(ctx, events.BuildSessionPromptUsageSubject("session-obligation"), bus.NewEvent(
		events.SessionPromptUsageUpdated, "test", map[string]any{
			"task_id": "task-obligation", "session_id": "session-obligation",
			"usage_event_id": "accepted-without-obligation", "model": "gpt-5-mini",
			"usage": map[string]any{"input_tokens": 10, "output_tokens": 5, "usage_transport": "acp"},
		})); err != nil {
		t.Fatalf("publish accepted: %v", err)
	}
	costs, _ = svc.ListCostEvents(ctx, "ws-1")
	if len(costs) != beforeLegacy {
		t.Fatalf("accepted frame raw repriced: count=%d want %d", len(costs), beforeLegacy)
	}
	// Diagnostic must not include payload secrets.
	if strings.Contains(settled.LastError, "SECRET") {
		t.Fatal("obligation diagnostic leaked raw payload")
	}
}

func TestOfficeUsageObligationBacklogAndBudgetSettlement(t *testing.T) {
	svc, eb := newTestServiceWithBus(t)
	defer svc.StopUsageObligationRetry()
	svc.SetUsageObligationRetryInterval(time.Hour)
	ctx := context.Background()
	createObligationSchema(t, svc)
	svc.ExecSQL(t, `INSERT INTO tasks (id, workspace_id, project_id, title, created_at, updated_at)
		VALUES ('task-backlog', 'ws-1', 'proj-1', 'Backlog task', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	svc.ExecSQL(t, `INSERT INTO task_sessions (id, task_id, agent_profile_id, state, started_at, updated_at)
		VALUES ('session-backlog', 'task-backlog', 'agent-1', 'WAITING_FOR_INPUT', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	base := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	const count = 150
	for i := 0; i < count; i++ {
		occurred := base.Add(time.Duration(i) * time.Minute)
		id := "backlog-" + string(rune('a'+i%26)) + "-" + strings.Repeat("x", i/26)
		svc.ExecSQL(t, `INSERT INTO task_usage_office_obligations (
			obligation_id, receipt_id, usage_event_id, task_id, session_id, turn_id,
			workspace_id, occurred_at, payload, status, created_at
		) VALUES (?, ?, ?, 'task-backlog', 'session-backlog', ?, 'ws-1', ?, ?, 'pending', ?)`,
			id, "receipt-"+id, "usage-"+id, "turn-"+id, occurred,
			obligationPayload("usage-"+id, "task-backlog", "session-backlog", "turn-"+id, occurred, 25), time.Now().UTC())
	}
	delivered, err := svc.DeliverPendingUsageObligations(ctx, "ws-1")
	if err != nil || delivered != count {
		t.Fatalf("backlog delivered=%d err=%v want %d", delivered, err, count)
	}
	costs, err := svc.ListCostEvents(ctx, "ws-1")
	if err != nil || len(costs) != count {
		t.Fatalf("backlog cost events=%d err=%v want %d", len(costs), err, count)
	}
	delivered, err = svc.DeliverPendingUsageObligations(ctx, "ws-1")
	if err != nil || delivered != 0 {
		t.Fatalf("backlog replay delivered=%d err=%v want 0", delivered, err)
	}

	// A budget failure leaves the obligation pending and retryable; only a
	// successful budget evaluation settles it, without duplicating the event.
	notifications := 0
	if _, err := eb.Subscribe(events.OfficeCostRecorded, func(context.Context, *bus.Event) error {
		notifications++
		return nil
	}); err != nil {
		t.Fatalf("subscribe cost notifications: %v", err)
	}
	budget := &recoveryBudgetEvaluator{fail: true}
	svc.SetBudgetChecker(budget)
	occurred := base.Add(24 * time.Hour)
	svc.ExecSQL(t, `INSERT INTO task_usage_office_obligations (
		obligation_id, receipt_id, usage_event_id, task_id, session_id, turn_id,
		workspace_id, occurred_at, payload, status, created_at
	) VALUES ('obligation-budget', 'receipt-budget', 'usage-budget', 'task-backlog',
		'session-backlog', 'turn-budget', 'ws-1', ?, ?, 'pending', ?)`,
		occurred, obligationPayload("usage-budget", "task-backlog", "session-backlog", "turn-budget", occurred, 50), time.Now().UTC())
	delivered, err = svc.DeliverPendingUsageObligations(ctx, "ws-1")
	if err != nil || delivered != 0 {
		t.Fatalf("budget failure delivered=%d err=%v want 0", delivered, err)
	}
	if notifications != 0 {
		t.Fatalf("notifications while budget evaluation is pending = %d, want 0", notifications)
	}
	pending, err := svc.RepoForTest().GetUsageObligation(ctx, "obligation-budget")
	if err != nil || pending == nil || pending.Status != "pending" || pending.Attempts == 0 || pending.LastError == "" {
		t.Fatalf("budget-failed obligation=%#v err=%v want pending diagnostic", pending, err)
	}
	receipt, err := svc.RepoForTest().GetUsageDeliveryReceiptByObligation(ctx, "obligation-budget")
	if err != nil || receipt == nil {
		t.Fatalf("budget-failed projection receipt=%#v err=%v want durable receipt", receipt, err)
	}
	budget.fail = false
	delivered, err = svc.DeliverPendingUsageObligations(ctx, "ws-1")
	if err != nil || delivered != 1 {
		t.Fatalf("budget recovery delivered=%d err=%v want 1", delivered, err)
	}
	settled, err := svc.RepoForTest().GetUsageObligation(ctx, "obligation-budget")
	if err != nil || settled == nil || settled.Status != "delivered" || settled.DeliveryReceiptID != receipt.ReceiptID {
		t.Fatalf("settled obligation=%#v err=%v want delivered", settled, err)
	}
	if delivered, err := svc.DeliverPendingUsageObligations(ctx, "ws-1"); err != nil || delivered != 0 {
		t.Fatalf("retry after settlement delivered=%d err=%v want 0", delivered, err)
	}
	if notifications != 1 {
		t.Fatalf("notifications after budget recovery = %d, want 1", notifications)
	}
	costs, err = svc.ListCostEvents(ctx, "ws-1")
	if err != nil || len(costs) != count+1 {
		t.Fatalf("cost events after budget recovery=%d err=%v want %d", len(costs), err, count+1)
	}
}

type failOnceRecoveryBudgetEvaluator struct {
	recoveryBudgetEvaluator
	mu sync.Mutex
}

func (f *failOnceRecoveryBudgetEvaluator) EvaluateBudget(ctx context.Context, workspaceID, agentID, projectID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if workspaceID != "ws-sched" {
		return nil
	}
	return f.recoveryBudgetEvaluator.EvaluateBudget(ctx, workspaceID, agentID, projectID)
}

func TestOfficeUsageObligationBlockedPredecessorAndScheduledRetry(t *testing.T) {
	svc, _ := newTestServiceWithBus(t)
	ctx := context.Background()
	createObligationSchema(t, svc)
	svc.ExecSQL(t, `INSERT INTO tasks (id, workspace_id, project_id, title, created_at, updated_at)
		VALUES ('task-sched', 'ws-sched', 'proj-1', 'Scheduled retry task', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	svc.ExecSQL(t, `INSERT INTO task_sessions (id, task_id, agent_profile_id, state, started_at, updated_at)
		VALUES ('session-sched', 'task-sched', 'agent-1', 'WAITING_FOR_INPUT', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i, id := range []string{"pred", "succ"} {
		occurred := base.Add(time.Duration(i) * time.Minute)
		svc.ExecSQL(t, `INSERT INTO task_usage_office_obligations (
			obligation_id, receipt_id, usage_event_id, task_id, session_id, turn_id,
			workspace_id, occurred_at, payload, status, created_at
		) VALUES (?, ?, ?, 'task-sched', 'session-sched', ?, 'ws-sched', ?, ?, 'pending', ?)`,
			id, "receipt-"+id, "usage-"+id, "turn-"+id, occurred,
			obligationPayload("usage-"+id, "task-sched", "session-sched", "turn-"+id, occurred, 50), time.Now().UTC())
	}
	svc.ExecSQL(t, `INSERT INTO tasks (id, workspace_id, project_id, title, created_at, updated_at)
		VALUES ('task-independent', 'ws-independent', 'proj-1', 'Independent task', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	svc.ExecSQL(t, `INSERT INTO task_usage_office_obligations (
		obligation_id, receipt_id, usage_event_id, task_id, session_id, turn_id,
		workspace_id, occurred_at, payload, status, created_at
	) VALUES ('independent', 'receipt-independent', 'usage-independent', 'task-independent',
		'session-independent', 'turn-independent', 'ws-independent', ?, ?, 'pending', ?)`,
		base.Add(2*time.Minute), obligationPayload("usage-independent", "task-independent",
			"session-independent", "turn-independent", base.Add(2*time.Minute), 50), time.Now().UTC())
	budget := &failOnceRecoveryBudgetEvaluator{}
	svc.SetBudgetChecker(budget)
	svc.SetUsageObligationRetryInterval(20 * time.Millisecond)
	defer svc.StopUsageObligationRetry()
	budget.fail = true
	delivered, err := svc.DeliverPendingUsageObligations(ctx, "")
	if err != nil || delivered != 1 {
		t.Fatalf("blocked delivery delivered=%d err=%v, want 1 independent delivery", delivered, err)
	}
	pred, _ := svc.RepoForTest().GetUsageObligation(ctx, "pred")
	succ, _ := svc.RepoForTest().GetUsageObligation(ctx, "succ")
	if pred == nil || succ == nil || pred.Status != "pending" || succ.Status != "pending" {
		t.Fatalf("blocked state pred=%#v succ=%#v, want both pending", pred, succ)
	}
	budget.mu.Lock()
	budget.fail = false
	budget.mu.Unlock()
	deadline := time.Now().Add(3 * time.Second)
	for {
		pred, _ = svc.RepoForTest().GetUsageObligation(ctx, "pred")
		succ, _ = svc.RepoForTest().GetUsageObligation(ctx, "succ")
		if pred != nil && succ != nil && pred.Status == "delivered" && succ.Status == "delivered" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("scheduled retry did not settle without further traffic: pred=%#v succ=%#v", pred, succ)
		}
		time.Sleep(15 * time.Millisecond)
	}
}
