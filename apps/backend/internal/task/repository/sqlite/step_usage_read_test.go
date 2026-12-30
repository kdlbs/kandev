package sqlite

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/usagecorrection"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/stepusage"
)

func readStepUsageReport(t *testing.T, repo *Repository, taskID string, now time.Time) stepusage.Report {
	t.Helper()
	evidence, err := repo.ReadTaskStepUsage(context.Background(), taskID, "", now)
	if err != nil {
		t.Fatalf("ReadTaskStepUsage: %v", err)
	}
	report := stepusage.Build(evidence.Input, stepusage.Options{})
	if err := evidence.Reconcile(report); err != nil {
		t.Fatal(err)
	}
	totals, err := repo.GetTaskUsageTotals(context.Background(), taskID)
	if err != nil {
		t.Fatalf("GetTaskUsageTotals: %v", err)
	}
	usage := report.Totals.Usage
	if usage.Tokens.Total != totals.TokensTotal || usage.CostSum != totals.CostSubcents ||
		int64(usage.Events) != totals.EventCount {
		t.Fatalf("report tokens/cost/events = %d/%d/%d, task totals = %d/%d/%d",
			usage.Tokens.Total, usage.CostSum, usage.Events,
			totals.TokensTotal, totals.CostSubcents, totals.EventCount)
	}
	return report
}

func stepUsageRow(t *testing.T, report stepusage.Report, key string) stepusage.Row {
	t.Helper()
	for _, row := range report.Steps {
		if row.Step.Key == key {
			return row
		}
	}
	t.Fatalf("no row %q in %+v", key, report.Steps)
	return stepusage.Row{}
}

// placeStepUsageTimes pins a turn and the visit that holds it to known times.
func placeStepUsageTimes(t *testing.T, repo *Repository, turnID string, start time.Time, length time.Duration) {
	t.Helper()
	mustExec(t, repo, `UPDATE task_session_turns SET started_at = ?, completed_at = ? WHERE id = ?`,
		start, start.Add(length), turnID)
}

func acceptStepUsage(t *testing.T, repo *Repository, eventID, taskID, sessionID, turnID string) {
	t.Helper()
	event := newTestUsageEvent(eventID, taskID, sessionID)
	event.TurnID = turnID
	if _, err := repo.AcceptTaskUsageEvent(context.Background(), event); err != nil {
		t.Fatalf("AcceptTaskUsageEvent: %v", err)
	}
}

func deleteStepUsageSession(t *testing.T, repo *Repository, sessionID string) {
	t.Helper()
	session, err := repo.GetTaskSession(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if err := repo.DeleteTaskSession(context.Background(), session); err != nil {
		t.Fatalf("DeleteTaskSession: %v", err)
	}
}

func TestStepUsageReadDeletedSession(t *testing.T) {
	testStepUsageReadDeletedSession(t, newStepTransitionsTestRepo(t))
}

func testStepUsageReadDeletedSession(t *testing.T, repo *Repository) {
	t.Helper()
	task := seedStepUsageTask(t, repo, "task-read-del", "session-read-del")
	start := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	mustExec(t, repo, `UPDATE task_step_transitions SET occurred_at = ? WHERE task_id = ?`, start, task.ID)
	seedStampedTurn(t, repo, task.ID, "session-read-del", "turn-read-del")
	placeStepUsageTimes(t, repo, "turn-read-del", start.Add(time.Minute), 10*time.Minute)
	acceptStepUsage(t, repo, "evt-read-del", task.ID, "session-read-del", "turn-read-del")
	now := start.Add(30 * time.Minute)

	before := readStepUsageReport(t, repo, task.ID, now)
	deleteStepUsageSession(t, repo, "session-read-del")
	after := readStepUsageReport(t, repo, task.ID, now)

	for name, report := range map[string]stepusage.Report{"before": before, "after": after} {
		totals := report.Totals
		if totals.Turns != 1 || totals.AgentTime.Value != (10*time.Minute).Milliseconds() ||
			totals.AgentTime.IsPartial() {
			t.Fatalf("%s: turns=%d agent time=%+v", name, totals.Turns, totals.AgentTime)
		}
	}
}

func insertStepUsageCorrection(t *testing.T, repo *Repository, id string, entries []usagecorrection.Entry, stamps string) {
	t.Helper()
	payload, err := json.Marshal(entries)
	if err != nil {
		t.Fatalf("marshal correction: %v", err)
	}
	mustExec(t, repo, `INSERT INTO task_usage_corrections (correction_id, digest, payload, step_stamps, applied_at)
		VALUES (?, ?, ?, ?, ?)`, id, id, string(payload), stamps, time.Now().UTC())
}

func TestStepUsageReadCorrections(t *testing.T) {
	testStepUsageReadCorrections(t, newStepTransitionsTestRepo(t))
}

func testStepUsageReadCorrections(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	task := seedStepUsageTask(t, repo, "task-corr", "session-a")
	seedStampedTurn(t, repo, task.ID, "session-a", "turn-a")
	acceptStepUsage(t, repo, "evt-move", task.ID, "session-a", "turn-a")
	acceptStepUsage(t, repo, "evt-adjust", task.ID, "session-a", "turn-a")
	moveStepUsageTask(t, repo, task, "review")
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session-b", TaskID: task.ID, State: models.TaskSessionStateRunning}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	seedStampedTurn(t, repo, task.ID, "session-b", "turn-b")
	visitB, _ := repo.GetLatestTaskStepTransitionID(ctx, task.ID)

	values := usagecorrection.Values{TokensIn: 100, TokensCachedRead: 20, TokensCachedWrite: 5, TokensOut: 30, TokensTotal: 155, CostSubcents: 42}
	adjusted := values
	adjusted.CostSubcents = 50
	stamp, err := json.Marshal([]map[string]any{{"step_id": "review", "transition_id": visitB}})
	if err != nil {
		t.Fatalf("marshal stamp: %v", err)
	}
	insertStepUsageCorrection(t, repo, "corr-move", []usagecorrection.Entry{{
		TargetEventID: "evt-move", Kind: "move", TaskID: task.ID, SessionID: "session-b", TurnID: "turn-b",
		SourceTaskID: task.ID, SourceSessionID: "session-a", SourceTurnID: "turn-a",
		CostSource: "actual", Before: values, After: values, OccurredAt: time.Now().UTC(),
	}}, string(stamp))
	insertStepUsageCorrection(t, repo, "corr-add", []usagecorrection.Entry{{
		TargetEventID: "evt-add", Kind: "add", TaskID: task.ID, SessionID: "session-b", TurnID: "turn-b",
		CostSource: "actual", After: values, OccurredAt: time.Now().UTC(),
	}}, string(stamp))
	insertStepUsageCorrection(t, repo, "corr-adjust", []usagecorrection.Entry{{
		TargetEventID: "evt-adjust", Kind: "adjust", TaskID: task.ID, SessionID: "session-a", TurnID: "turn-a",
		CostSource: "actual", Before: values, After: adjusted, OccurredAt: time.Now().UTC(),
	}}, "")

	assertCost := func(label string, impl, review int64) {
		t.Helper()
		report := readStepUsageReport(t, repo, task.ID, time.Now().UTC())
		gotImpl := stepUsageRow(t, report, "impl").Measure.Usage.CostSum
		gotReview := stepUsageRow(t, report, "review").Measure.Usage.CostSum
		if gotImpl != impl || gotReview != review || report.Unattributed != nil {
			t.Fatalf("%s: impl=%d review=%d unattributed=%+v", label, gotImpl, gotReview, report.Unattributed)
		}
	}
	assertCost("applied", 50, 84)
	deleteStepUsageSession(t, repo, "session-b")
	assertCost("destination deleted", 50, 84)
	mustExec(t, repo, `UPDATE task_usage_corrections SET undone_at = ? WHERE correction_id = 'corr-move'`, time.Now().UTC())
	assertCost("move undone", 92, 42)
}

func TestStepUsageReadProvenance(t *testing.T) {
	testStepUsageReadProvenance(t, newStepTransitionsTestRepo(t))
}

func testStepUsageReadProvenance(t *testing.T, repo *Repository) {
	t.Helper()
	local := seedStepUsageTask(t, repo, "task-local", "session-local")
	moveStepUsageTask(t, repo, local, "review")
	acceptStepUsage(t, repo, "evt-local", local.ID, "session-local", "")

	foreign := createStepTransitionsTestTask(t, repo, "task-foreign", "wf-1", "impl")
	moveStepUsageTask(t, repo, foreign, "review")
	// The task arrived from another workspace: one visit records that owner and
	// one predates provenance.
	mustExec(t, repo, `UPDATE task_step_transitions SET to_workflow_id = 'wf-source', to_workflow_step_id = 'source-a',
		to_workspace_id = 'ws-source', to_workflow_name = 'Secret', to_workflow_step_name = 'Secret step'
		WHERE task_id = ? AND to_workflow_step_id = 'impl'`, foreign.ID)
	mustExec(t, repo, `UPDATE task_step_transitions SET to_workflow_id = 'wf-source', to_workflow_step_id = 'source-b',
		to_workspace_id = NULL, to_workflow_name = NULL, to_workflow_step_name = NULL
		WHERE task_id = ? AND to_workflow_step_id = 'review'`, foreign.ID)
	mustExec(t, repo, `DELETE FROM workflow_steps`)

	report := readStepUsageReport(t, repo, local.ID, time.Now().UTC())
	if got := stepUsageRow(t, report, "impl").Step.Name; got != "Implement" {
		t.Fatalf("local name = %q, want Implement", got)
	}
	if got := stepUsageRow(t, report, "review").Step.Name; got != "Review" {
		t.Fatalf("local name = %q, want Review", got)
	}

	report = readStepUsageReport(t, repo, foreign.ID, time.Now().UTC())
	if len(report.Steps) != 1 {
		t.Fatalf("rows = %d, want one generic row: %+v", len(report.Steps), report.Steps)
	}
	other := report.Steps[0]
	if other.Step.Key != stepusage.OtherStepKey || other.Step.Name != "" || other.Step.WorkflowID != "" ||
		other.Step.WorkflowName != "" || other.VisitCount != 2 {
		t.Fatalf("generic row = %+v visits=%d", other.Step, other.VisitCount)
	}
	for _, visit := range other.Visits {
		if visit.StepID != stepusage.OtherStepKey {
			t.Fatalf("foreign step ID exposed: %q", visit.StepID)
		}
	}
}

func TestStepUsageReadStampedStepNames(t *testing.T) {
	testStepUsageReadStampedStepNames(t, newStepTransitionsTestRepo(t))
}

// A step known only from a stamp is named when it belongs to the workspace.
func testStepUsageReadStampedStepNames(t *testing.T, repo *Repository) {
	t.Helper()
	task := seedStepUsageTask(t, repo, "task-stamp", "session-stamp")
	seedStampedTurn(t, repo, task.ID, "session-stamp", "turn-stamp")
	acceptStepUsage(t, repo, "evt-stamp", task.ID, "session-stamp", "turn-stamp")
	mustExec(t, repo, `DELETE FROM task_step_transitions WHERE task_id = ?`, task.ID)

	report := readStepUsageReport(t, repo, task.ID, time.Now().UTC())
	if got := stepUsageRow(t, report, "impl").Step.Name; got != "Implement" {
		t.Fatalf("name = %q, want Implement", got)
	}

	mustExec(t, repo, `INSERT INTO workspaces (id, name, created_at, updated_at)
		VALUES ('ws-2', 'Other', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	mustExec(t, repo, `UPDATE workflows SET workspace_id = 'ws-2' WHERE id = 'wf-1'`)
	report = readStepUsageReport(t, repo, task.ID, time.Now().UTC())
	if got := stepUsageRow(t, report, stepusage.OtherStepKey).Step.Name; got != "" {
		t.Fatalf("foreign name = %q", got)
	}
}

func TestStepUsageReadChainedMoves(t *testing.T) {
	testStepUsageReadChainedMoves(t, newStepTransitionsTestRepo(t))
}

func testStepUsageReadChainedMoves(t *testing.T, repo *Repository) {
	t.Helper()
	first := seedStepUsageTask(t, repo, "task-chain-a", "session-chain-a")
	second := seedStepUsageTask(t, repo, "task-chain-b", "session-chain-b")
	third := seedStepUsageTask(t, repo, "task-chain-c", "session-chain-c")
	acceptStepUsage(t, repo, "evt-chain", first.ID, "session-chain-a", "")

	values := usagecorrection.Values{TokensIn: 100, TokensTotal: 155, CostSubcents: 42}
	move := func(id, target, from, to string) {
		insertStepUsageCorrection(t, repo, id, []usagecorrection.Entry{{
			TargetEventID: target, Kind: "move", TaskID: to, SessionID: "session-" + to[len("task-"):],
			SourceTaskID: from, SourceSessionID: "session-" + from[len("task-"):],
			CostSource: "actual", Before: values, After: values, OccurredAt: time.Now().UTC(),
		}}, "")
	}
	move("corr-chain-1", "evt-chain", first.ID, second.ID)
	move("corr-chain-2", "evt-chain", second.ID, third.ID)

	// readStepUsageReport reconciles each task with its accepted totals.
	for _, taskID := range []string{first.ID, second.ID, third.ID} {
		readStepUsageReport(t, repo, taskID, time.Now().UTC())
	}
}

func TestStepUsageReadActivity(t *testing.T) {
	testStepUsageReadActivity(t, newStepTransitionsTestRepo(t))
}

// Agent time follows the session: it stops at an unanswered request and while
// the session waits, even with the turn still open.
func testStepUsageReadActivity(t *testing.T, repo *Repository) {
	t.Helper()
	task := seedStepUsageTask(t, repo, "task-act", "session-act")
	start := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	mustExec(t, repo, `UPDATE task_step_transitions SET occurred_at = ? WHERE task_id = ?`, start, task.ID)
	seedStampedTurn(t, repo, task.ID, "session-act", "turn-act")
	mustExec(t, repo, `UPDATE task_session_turns SET started_at = ?, completed_at = NULL WHERE id = 'turn-act'`, start)
	setState := func(state models.TaskSessionState) {
		mustExec(t, repo, `UPDATE task_sessions SET state = ? WHERE id = 'session-act'`, string(state))
	}
	assert := func(label string, minutes int, activity stepusage.Activity) {
		t.Helper()
		report := readStepUsageReport(t, repo, task.ID, start.Add(30*time.Minute))
		if report.Totals.AgentTime.Value != int64(minutes)*60_000 || report.Activity != activity {
			t.Fatalf("%s: agent time = %+v activity = %q", label, report.Totals.AgentTime, report.Activity)
		}
	}

	setState(models.TaskSessionStateRunning)
	assert("running", 30, stepusage.ActivityRunning)
	mustExec(t, repo, `INSERT INTO task_turn_pauses (turn_id, task_id, session_id, kind, pending_id, started_at)
		VALUES ('turn-act', ?, 'session-act', 'user_input', 'q', ?)`, task.ID, start.Add(10*time.Minute))
	assert("asking", 10, stepusage.ActivityWaitingForUser)
	setState(models.TaskSessionStateWaitingForInput)
	assert("waiting", 10, stepusage.ActivityWaitingForUser)
	setState(models.TaskSessionStateCreated)
	assert("queued", 0, "")
	mustExec(t, repo, `UPDATE tasks SET state = 'COMPLETED' WHERE id = ?`, task.ID)
	setState(models.TaskSessionStateWaitingForInput)
	assert("closed", 0, "")
}
