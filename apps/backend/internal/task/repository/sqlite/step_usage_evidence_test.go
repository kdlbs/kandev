package sqlite

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// seedStepUsageTask creates workspace ws-1, workflow wf-1 with steps "impl"
// and "review", a task on impl and one session.
func seedStepUsageTask(t *testing.T, repo *Repository, taskID, sessionID string) *models.Task {
	t.Helper()
	ctx := context.Background()
	mustExec(t, repo, `INSERT INTO workspaces (id, name, created_at, updated_at)
		VALUES ('ws-1', 'Workspace', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT(id) DO NOTHING`)
	mustExec(t, repo, `INSERT INTO workflows (id, workspace_id, name, created_at, updated_at)
		VALUES ('wf-1', 'ws-1', 'Feature', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT(id) DO NOTHING`)
	mustExec(t, repo, `INSERT INTO workflow_steps (id, workflow_id, name, position)
		VALUES ('impl', 'wf-1', 'Implement', 0), ('review', 'wf-1', 'Review', 1) ON CONFLICT(id) DO NOTHING`)
	task := createStepTransitionsTestTask(t, repo, taskID, "wf-1", "impl")
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID, State: models.TaskSessionStateRunning}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	return task
}

func mustExec(t *testing.T, repo *Repository, query string, args ...any) {
	t.Helper()
	if _, err := repo.db.ExecContext(context.Background(), repo.db.Rebind(query), args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func queryCount(t *testing.T, repo *Repository, query string, args ...any) int {
	t.Helper()
	var count int
	if err := repo.db.QueryRowContext(context.Background(), repo.db.Rebind(query), args...).Scan(&count); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return count
}

func seedStampedTurn(t *testing.T, repo *Repository, taskID, sessionID, turnID string) *models.Turn {
	t.Helper()
	turn := &models.Turn{ID: turnID, TaskID: taskID, TaskSessionID: sessionID}
	stamped, err := repo.CreateTurnWithStepStamp(context.Background(), turn)
	if err != nil || !stamped {
		t.Fatalf("CreateTurnWithStepStamp: stamped=%v err=%v", stamped, err)
	}
	return turn
}

func moveStepUsageTask(t *testing.T, repo *Repository, task *models.Task, stepID string) {
	t.Helper()
	task.WorkflowStepID = stepID
	if err := repo.UpdateTask(context.Background(), task); err != nil {
		t.Fatalf("UpdateTask: %v", err)
	}
}

func usageStamp(t *testing.T, repo *Repository, eventID string) (string, int64) {
	t.Helper()
	var step sql.NullString
	var transition sql.NullInt64
	if err := repo.db.QueryRowContext(context.Background(), repo.db.Rebind(
		`SELECT workflow_step_id, workflow_transition_id FROM task_usage_events WHERE usage_event_id = ?`), eventID,
	).Scan(&step, &transition); err != nil {
		t.Fatalf("read usage stamp: %v", err)
	}
	return step.String, transition.Int64
}

func TestUsageStepAttribution(t *testing.T) {
	testUsageStepAttribution(t, newStepTransitionsTestRepo(t))
}

func testUsageStepAttribution(t *testing.T, repo *Repository) {
	t.Helper()
	task := seedStepUsageTask(t, repo, "task-attr", "session-attr")
	seedStampedTurn(t, repo, task.ID, "session-attr", "turn-attr")
	implVisit, _ := repo.GetLatestTaskStepTransitionID(context.Background(), task.ID)
	moveStepUsageTask(t, repo, task, "review")

	for range 2 {
		event := newTestUsageEvent("evt-late", task.ID, "session-attr")
		event.TurnID = "turn-attr"
		if _, err := repo.AcceptTaskUsageEvent(context.Background(), event); err != nil {
			t.Fatalf("AcceptTaskUsageEvent: %v", err)
		}
	}
	if got := queryCount(t, repo, `SELECT COUNT(*) FROM task_usage_events WHERE task_id = ?`, task.ID); got != 1 {
		t.Fatalf("rows = %d, want 1", got)
	}
	if step, visit := usageStamp(t, repo, "evt-late"); step != "impl" || visit != implVisit {
		t.Fatalf("stamp = (%q, %d), want (impl, %d)", step, visit, implVisit)
	}
}

func TestUsageStepAttributionSurvivesDeletion(t *testing.T) {
	testUsageStepAttributionSurvivesDeletion(t, newStepTransitionsTestRepo(t))
}

func testUsageStepAttributionSurvivesDeletion(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	task := seedStepUsageTask(t, repo, "task-del", "session-del")
	seedStampedTurn(t, repo, task.ID, "session-del", "turn-del")
	event := newTestUsageEvent("evt-del", task.ID, "session-del")
	event.TurnID = "turn-del"
	if _, err := repo.AcceptTaskUsageEvent(ctx, event); err != nil {
		t.Fatalf("AcceptTaskUsageEvent: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, "session-del")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if err := repo.DeleteTaskSession(ctx, session); err != nil {
		t.Fatalf("DeleteTaskSession: %v", err)
	}
	mustExec(t, repo, `DELETE FROM workflow_steps WHERE id = 'impl'`)

	if step, visit := usageStamp(t, repo, "evt-del"); step != "impl" || visit == 0 {
		t.Fatalf("stamp = (%q, %d), want impl with a visit", step, visit)
	}
	if got := queryCount(t, repo, `SELECT COUNT(*) FROM task_step_transitions
		WHERE task_id = ? AND to_workflow_step_name = 'Implement'`, task.ID); got != 1 {
		t.Fatalf("named transitions = %d, want 1", got)
	}
}

func TestStepTransitionNames(t *testing.T) { testStepTransitionNames(t, newStepTransitionsTestRepo(t)) }

func testStepTransitionNames(t *testing.T, repo *Repository) {
	t.Helper()
	task := seedStepUsageTask(t, repo, "task-names", "session-names")
	moveStepUsageTask(t, repo, task, "review")
	mustExec(t, repo, `UPDATE workflows SET name = 'Renamed', workspace_id = 'ws-2' WHERE id = 'wf-1'`)
	mustExec(t, repo, `DELETE FROM workflow_steps`)

	if got := queryCount(t, repo, `SELECT COUNT(*) FROM task_step_transitions
		WHERE task_id = ? AND to_workspace_id = 'ws-1' AND to_workflow_name = 'Feature'
		AND to_workflow_step_name IN ('Implement', 'Review')`, task.ID); got != 2 {
		t.Fatalf("snapshotted transitions = %d, want 2", got)
	}
}

func closureKinds(t *testing.T, repo *Repository, taskID string) []string {
	t.Helper()
	rows, err := repo.db.QueryContext(context.Background(), repo.db.Rebind(
		`SELECT kind FROM task_closure_events WHERE task_id = ? ORDER BY id`), taskID)
	if err != nil {
		t.Fatalf("query closures: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var kinds []string
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			t.Fatalf("scan closure: %v", err)
		}
		kinds = append(kinds, kind)
	}
	return kinds
}

func TestTaskClosureEvents(t *testing.T) { testTaskClosureEvents(t, newStepTransitionsTestRepo(t)) }

func testTaskClosureEvents(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	task := seedStepUsageTask(t, repo, "task-close", "session-close")

	steps := []func() error{
		func() error { return repo.UpdateTaskState(ctx, task.ID, v1.TaskStateCompleted) },
		// Already closed: archiving and unarchiving change nothing.
		func() error { return repo.ArchiveTask(ctx, task.ID) },
		func() error { _, err := repo.UnarchiveTask(ctx, task.ID); return err },
		func() error {
			_, _, err := repo.UpdateTaskStateIfNotArchived(ctx, task.ID, v1.TaskStateInProgress)
			return err
		},
		func() error { return repo.UpdateTaskState(ctx, task.ID, v1.TaskStateFailed) },
		func() error { return repo.ArchiveTask(ctx, task.ID) },
		func() error { _, err := repo.UnarchiveTask(ctx, task.ID); return err },
		func() error {
			current, err := repo.GetTask(ctx, task.ID)
			if err != nil {
				return err
			}
			current.State = v1.TaskStateCancelled
			return repo.UpdateTask(ctx, current)
		},
		// A change of closure kind is recorded without a reopening.
		func() error { return repo.UpdateTaskState(ctx, task.ID, v1.TaskStateCompleted) },
		func() error { return repo.UpdateTaskState(ctx, task.ID, v1.TaskStateCancelled) },
	}
	for index, step := range steps {
		if err := step(); err != nil {
			t.Fatalf("step %d: %v", index, err)
		}
	}
	want := []string{"completed", "reopened", "archived", "reopened", "cancelled", "completed", "cancelled"}
	got := closureKinds(t, repo, task.ID)
	if len(got) != len(want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("kinds = %v, want %v", got, want)
		}
	}
}

func TestTaskTurnPauses(t *testing.T) { testTaskTurnPauses(t, newStepTransitionsTestRepo(t)) }

func testTaskTurnPauses(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	task := seedStepUsageTask(t, repo, "task-pause", "session-pause")
	seedStampedTurn(t, repo, task.ID, "session-pause", "turn-pause")

	messages := map[models.MessageType]*models.Message{}
	for messageType, pendingID := range map[models.MessageType]string{
		models.MessageTypeClarificationRequest: "question",
		models.MessageTypePermissionRequest:    "permission",
	} {
		message := &models.Message{
			TaskSessionID: "session-pause", TaskID: task.ID, TurnID: "turn-pause", Type: messageType,
			AuthorType: models.MessageAuthorAgent, Content: "ask",
			Metadata: map[string]interface{}{"pending_id": pendingID, "status": "pending"},
		}
		if err := repo.CreateMessage(ctx, message); err != nil {
			t.Fatalf("CreateMessage: %v", err)
		}
		messages[messageType] = message
	}
	answered := messages[models.MessageTypeClarificationRequest]
	answered.Metadata["status"] = "answered"
	var endedAt [2]string
	for i := range endedAt {
		if err := repo.UpdateMessage(ctx, answered); err != nil {
			t.Fatalf("UpdateMessage: %v", err)
		}
		if err := repo.db.QueryRowContext(ctx, `SELECT ended_at FROM task_turn_pauses WHERE pending_id = 'question'`).Scan(&endedAt[i]); err != nil {
			t.Fatalf("read pause: %v", err)
		}
	}
	if endedAt[0] != endedAt[1] {
		t.Fatalf("a repeated answer moved the end: %v", endedAt)
	}
	if got := queryCount(t, repo, `SELECT COUNT(*) FROM task_turn_pauses WHERE ended_at IS NULL`); got != 1 {
		t.Fatalf("open pauses = %d, want 1", got)
	}
	if err := repo.CompleteTurn(ctx, "turn-pause"); err != nil {
		t.Fatalf("CompleteTurn: %v", err)
	}
	if got := queryCount(t, repo, `SELECT COUNT(*) FROM task_turn_pauses WHERE ended_at IS NOT NULL`); got != 2 {
		t.Fatalf("closed pauses = %d, want 2", got)
	}
}

func TestDeletedSessionIntervals(t *testing.T) {
	testDeletedSessionIntervals(t, newStepTransitionsTestRepo(t))
}

func testDeletedSessionIntervals(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	task := seedStepUsageTask(t, repo, "task-ivl", "session-ivl")
	seedStampedTurn(t, repo, task.ID, "session-ivl", "turn-a")
	if err := repo.CompleteTurn(ctx, "turn-a"); err != nil {
		t.Fatalf("CompleteTurn: %v", err)
	}
	seedStampedTurn(t, repo, task.ID, "session-ivl", "turn-b")
	now := time.Now().UTC()
	mustExec(t, repo, `INSERT INTO task_session_subagents (id, task_session_id, task_id, turn_id, agent_execution_id, tool_call_id, observed_at, settled_at, updated_at)
		VALUES ('sub-ivl', 'session-ivl', ?, 'turn-b', 'exec', 'tool', ?, ?, ?)`, task.ID, now, now, now)
	session, err := repo.GetTaskSession(ctx, "session-ivl")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}

	dropFailure := failRetainedIntervalCopy(t, repo)
	if err := repo.DeleteTaskSession(ctx, session); err == nil {
		t.Fatal("deletion succeeded although the interval copy failed")
	}
	if got := queryCount(t, repo, `SELECT COUNT(*) FROM task_sessions WHERE id = 'session-ivl'`); got != 1 {
		t.Fatalf("session rows after failed copy = %d, want 1", got)
	}
	dropFailure()
	if err := repo.DeleteTaskSession(ctx, session); err != nil {
		t.Fatalf("DeleteTaskSession: %v", err)
	}
	if got := queryCount(t, repo, `SELECT COUNT(*) FROM task_deleted_session_intervals
		WHERE task_id = ? AND workflow_step_id = 'impl'`, task.ID); got != 3 {
		t.Fatalf("retained intervals = %d, want two turns and a child", got)
	}
}

// failRetainedIntervalCopy rejects interval inserts until the returned
// function runs.
func failRetainedIntervalCopy(t *testing.T, repo *Repository) func() {
	t.Helper()
	if repo.db.DriverName() != "pgx" {
		mustExec(t, repo, `CREATE TRIGGER fail_interval_copy BEFORE INSERT ON task_deleted_session_intervals
			BEGIN SELECT RAISE(ABORT, 'injected'); END`)
		return func() { mustExec(t, repo, `DROP TRIGGER fail_interval_copy`) }
	}
	mustExec(t, repo, `CREATE FUNCTION fail_interval_copy() RETURNS trigger LANGUAGE plpgsql
		AS $$ BEGIN RAISE EXCEPTION 'injected'; END $$`)
	mustExec(t, repo, `CREATE TRIGGER fail_interval_copy BEFORE INSERT ON task_deleted_session_intervals
		FOR EACH ROW EXECUTE FUNCTION fail_interval_copy()`)
	return func() { mustExec(t, repo, `DROP TRIGGER fail_interval_copy ON task_deleted_session_intervals`) }
}

func TestAbandonTurnMarksUnknownEnd(t *testing.T) {
	testAbandonTurnMarksUnknownEnd(t, newStepTransitionsTestRepo(t))
}

func testAbandonTurnMarksUnknownEnd(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	task := seedStepUsageTask(t, repo, "task-abandon", "session-abandon")
	seedStampedTurn(t, repo, task.ID, "session-abandon", "turn-abandon")
	if err := repo.AbandonTurn(ctx, "turn-abandon"); err != nil {
		t.Fatalf("AbandonTurn: %v", err)
	}
	turn, err := repo.GetTurn(ctx, "turn-abandon")
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if turn.Metadata[models.TurnMetaKeyEndUnknown] != true ||
		turn.Metadata[models.TurnMetaKeyWorkflowStepIDAtStart] != "impl" {
		t.Fatalf("metadata = %v", turn.Metadata)
	}
}
