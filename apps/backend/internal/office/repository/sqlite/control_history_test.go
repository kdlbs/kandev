package sqlite_test

import (
	"context"
	"testing"
	"time"
)

func TestControlTaskRowsCarryBoardDisplayFields(t *testing.T) {
	repo := newTestRepo(t)
	db := repo.ReaderDB()
	createControlMetricsTables(t, db)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	insertControlStep(t, db, "step-work", "Build", "work", false)
	insertControlTask(t, db, "task-a", "workspace-a", "IN_PROGRESS", "step-work", false, "manual", "")
	insertControlSession(t, db, "s-old", "task-a", "COMPLETED", true, now.Add(-2*time.Hour))
	insertControlSession(t, db, "s-primary", "task-a", "WAITING_FOR_INPUT", true, now.Add(-time.Hour))
	insertControlSession(t, db, "s-side", "task-a", "RUNNING", false, now)

	list, err := repo.ListControlTasks(context.Background(), "workspace-a", "all", 10, now)
	if err != nil {
		t.Fatalf("ListControlTasks: %v", err)
	}
	if len(list.Tasks) != 1 {
		t.Fatalf("rows = %d, want 1", len(list.Tasks))
	}
	row := list.Tasks[0]
	if row.WorkspaceID != "workspace-a" || row.StepName != "Build" || row.SessionID != "s-primary" ||
		row.SessionState != "WAITING_FOR_INPUT" || row.Running != 1 || row.WaitReason != nil {
		t.Fatalf("row = %+v, want workspace, step name, newest primary session, one running session and no reason", row)
	}
}

func TestControlHistoryReadsEachSourceInsideTheWindow(t *testing.T) {
	repo := newTestRepo(t)
	db := repo.ReaderDB()
	createControlMetricsTables(t, db)
	for _, statement := range []string{
		`ALTER TABLE tasks ADD COLUMN created_at TIMESTAMP`,
		`ALTER TABLE task_sessions ADD COLUMN completed_at TIMESTAMP`,
		`ALTER TABLE task_step_transitions ADD COLUMN id INTEGER`,
		`ALTER TABLE task_step_transitions ADD COLUMN session_id TEXT`,
		`CREATE TABLE IF NOT EXISTS office_activity_log (id TEXT PRIMARY KEY, workspace_id TEXT, actor_type TEXT, actor_id TEXT, action TEXT,
			target_type TEXT DEFAULT '', target_id TEXT DEFAULT '', session_id TEXT NOT NULL DEFAULT '', created_at TIMESTAMP)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("schema %q: %v", statement, err)
		}
	}
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	insertControlStep(t, db, "step-work", "Build", "work", false)
	insertControlStep(t, db, "step-done", "Done", "work", true)
	insertControlTask(t, db, "task-a", "workspace-a", "IN_PROGRESS", "step-work", false, "manual", "")
	insertControlTask(t, db, "task-old", "workspace-a", "IN_PROGRESS", "step-work", false, "manual", "")
	insertControlTask(t, db, "task-b", "workspace-b", "IN_PROGRESS", "step-work", false, "manual", "")
	insertControlSession(t, db, "s-a", "task-a", "COMPLETED", true, now.Add(-3*time.Hour))
	at := func(hour, minute int) time.Time { return time.Date(2026, 12, 3, hour, minute, 0, 0, time.UTC) }
	for _, seed := range []struct {
		statement string
		args      []any
	}{
		{`UPDATE tasks SET title='Task A', created_at=? WHERE id='task-a'`, []any{at(10, 0)}},
		{`UPDATE tasks SET created_at=? WHERE id='task-old'`, []any{now.Add(-48 * time.Hour)}},
		{`UPDATE tasks SET created_at=? WHERE id='task-b'`, []any{at(10, 0)}},
		{`UPDATE task_sessions SET completed_at=? WHERE id='s-a'`, []any{at(11, 0)}},
		{`INSERT INTO task_step_transitions (id,task_id,to_workflow_step_id,occurred_at,session_id) VALUES (1,'task-a','step-work',?,'s-a'),(2,'task-a','step-done',?,'s-a')`, []any{at(9, 30), at(11, 30)}},
		{`INSERT INTO office_activity_log (id,workspace_id,actor_type,actor_id,action,target_type,target_id,created_at) VALUES ('act-1','workspace-a','system','office','run_idle_skipped','task','task-a',?),('act-2','workspace-b','system','office','run_idle_skipped','','',?)`, []any{at(11, 45), at(11, 45)}},
	} {
		if _, err := db.Exec(seed.statement, seed.args...); err != nil {
			t.Fatalf("seed %q: %v", seed.statement, err)
		}
	}

	history, err := repo.ReadControlHistory(context.Background(), "workspace-a", now)
	if err != nil {
		t.Fatalf("ReadControlHistory: %v", err)
	}
	kinds := []string{}
	for _, event := range history.Events {
		kinds = append(kinds, event.Kind+":"+event.ID)
	}
	want := []string{
		"run_idle_skipped:activity:act-1",
		"task_completed:transition:2",
		"session_finished:session-end:s-a",
		"task_created:task:task-a",
		"task_moved:transition:1",
		"session_started:session:s-a",
	}
	if len(kinds) != len(want) {
		t.Fatalf("events = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("events = %v, want %v (newest first)", kinds, want)
		}
	}
	if !history.Since.Equal(now.Add(-24*time.Hour)) || history.Truncated {
		t.Fatalf("window since=%s truncated=%v", history.Since, history.Truncated)
	}
	if got := history.Sources["task_creation"]; got.State != "known" || got.Total == nil || *got.Total != 1 {
		t.Fatalf("task_creation coverage = %+v, want known with total 1", got)
	}
	// The test schema has no automation tables, so that source reports itself
	// unavailable instead of an empty list.
	if got := history.Sources["automation_run"]; got.State != "unavailable" || got.Reason != "source_read_failed" {
		t.Fatalf("automation_run coverage = %+v, want unavailable", got)
	}
}
