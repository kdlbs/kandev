// Package stepusagetest seeds the reference dataset that the step usage
// latency bounds are measured on.
package stepusagetest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
)

// The reference dataset: 5,000 tasks, 30,000 visits, 150,000 turns and
// 600,000 usage events over one year.
const (
	Tasks         = 5000
	ActiveTasks   = 500
	WaitingTasks  = 1000
	visitsPerTask = 6
	turnsPerVisit = 5
	eventsPerTurn = 4

	// WorkspaceID owns every seeded task and WorkflowID every step.
	WorkspaceID = "ws-bench"
	WorkflowID  = "wf-bench"
)

var steps = []string{"bench-spec", "bench-implement", "bench-review", "bench-test", "bench-ship", "bench-done"}

var models = []string{"model-a", "model-b", "model-c"}

// TaskID names the i-th task. Tasks below ActiveTasks have work in the last 30
// days, the next WaitingTasks only wait through it, and the rest closed before.
func TaskID(i int) string { return fmt.Sprintf("task-bench-%05d", i) }

type batch struct {
	tb      testing.TB
	tx      *sqlx.Tx
	table   string
	columns []string
	args    []any
	rows    int
}

func (b *batch) add(values ...any) {
	b.args = append(b.args, values...)
	b.rows++
	if len(b.args)+len(b.columns) > 30000 {
		b.flush()
	}
}

func (b *batch) flush() {
	if b.rows == 0 {
		return
	}
	row := "(" + strings.TrimSuffix(strings.Repeat("?,", len(b.columns)), ",") + ")"
	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES %s", b.table, strings.Join(b.columns, ","),
		strings.TrimSuffix(strings.Repeat(row+",", b.rows), ","))
	if _, err := b.tx.Exec(b.tx.Rebind(query), b.args...); err != nil {
		b.tb.Fatalf("seed %s: %v", b.table, err)
	}
	b.args, b.rows = b.args[:0], 0
}

// Seed writes the reference dataset into an initialized task schema, ending at
// now.
func Seed(tb testing.TB, db *sqlx.DB, now time.Time) {
	tb.Helper()
	tx, err := db.Beginx()
	if err != nil {
		tb.Fatalf("begin seed: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	exec := func(query string, args ...any) {
		if _, err := tx.Exec(tx.Rebind(query), args...); err != nil {
			tb.Fatalf("seed: %v", err)
		}
	}
	exec(`INSERT INTO workspaces (id, name, created_at, updated_at) VALUES (?, 'Bench', ?, ?)`, WorkspaceID, now, now)
	exec(`INSERT INTO workflows (id, workspace_id, name, created_at, updated_at) VALUES (?, ?, 'Bench', ?, ?)`,
		WorkflowID, WorkspaceID, now, now)
	for position, step := range steps {
		exec(`INSERT INTO workflow_steps (id, workflow_id, name, position) VALUES (?, ?, ?, ?)`,
			step, WorkflowID, step, position)
	}
	insert := func(table string, columns ...string) *batch {
		return &batch{tb: tb, tx: tx, table: table, columns: columns}
	}
	s := &seeder{
		now: now,
		tasks: insert("tasks", "id", "workspace_id", "workflow_id", "workflow_step_id", "title", "state",
			"created_at", "updated_at"),
		sessions: insert("task_sessions", "id", "task_id", "agent_profile_id", "state", "started_at", "updated_at"),
		moves: insert("task_step_transitions", "task_id", "to_workflow_id", "to_workflow_step_id", "trigger",
			"actor_kind", "contract_version", "to_workspace_id", "to_workflow_name", "to_workflow_step_name", "occurred_at"),
		turns: insert("task_session_turns", "id", "task_session_id", "task_id", "started_at", "completed_at",
			"metadata", "created_at", "updated_at"),
		events: insert("task_usage_events", "usage_event_id", "task_id", "session_id", "turn_id",
			"agent_profile_id", "agent_type", "model", "provider", "tokens_in", "tokens_out", "tokens_total",
			"cost_subcents", "cost_source", "contract_version", "workflow_step_id", "occurred_at", "created_at"),
		closures: insert("task_closure_events", "task_id", "kind", "occurred_at"),
	}
	for i := range Tasks {
		s.task(i)
	}
	// Parents are flushed before the rows that reference them.
	for _, b := range []*batch{s.tasks, s.sessions, s.moves, s.turns, s.events, s.closures} {
		b.flush()
	}
	if err := tx.Commit(); err != nil {
		tb.Fatalf("commit seed: %v", err)
	}
	if _, err := db.Exec("ANALYZE"); err != nil {
		tb.Fatalf("analyze: %v", err)
	}
}

type seeder struct {
	now                                             time.Time
	tasks, sessions, moves, turns, events, closures *batch
}

func (s *seeder) task(i int) {
	day := 24 * time.Hour
	taskID, sessionID := TaskID(i), fmt.Sprintf("session-bench-%05d", i)
	var start time.Time
	state := "COMPLETED"
	switch {
	case i < ActiveTasks:
		start, state = s.now.Add(-time.Duration(1+i%25)*day), "IN_PROGRESS"
	case i < ActiveTasks+WaitingTasks:
		start, state = s.now.Add(-time.Duration(40+i%200)*day), "REVIEW"
	default:
		start = s.now.Add(-time.Duration(45+i%300) * day)
	}
	s.tasks.add(taskID, WorkspaceID, WorkflowID, steps[visitsPerTask-1], taskID, state, start, start)
	s.tasks.flush()
	s.sessions.add(sessionID, taskID, fmt.Sprintf("profile-%d", i%4), "COMPLETED", start, start)
	s.sessions.flush()
	at := start
	for visit := range visitsPerTask {
		step := steps[visit]
		s.moves.add(taskID, WorkflowID, step, "manual", "user", 1, WorkspaceID, "Bench", step, at)
		for n := range turnsPerVisit {
			turnID := fmt.Sprintf("turn-%05d-%d-%d", i, visit, n)
			started := at.Add(time.Duration(n) * 10 * time.Minute)
			s.turns.add(turnID, sessionID, taskID, started, started.Add(5*time.Minute),
				fmt.Sprintf(`{"workflow_step_id_at_start":%q}`, step), started, started)
			for e := range eventsPerTurn {
				id := fmt.Sprintf("%s-%d", turnID, e)
				s.events.add(id, taskID, sessionID, turnID, fmt.Sprintf("profile-%d", i%4), "claude",
					models[(i+n)%len(models)], "anthropic", 1000, 200, 1200, 37, "actual", 1, step, started, started)
			}
		}
		at = at.Add(time.Hour)
	}
	if state == "COMPLETED" {
		s.closures.add(taskID, "completed", at)
	}
}
