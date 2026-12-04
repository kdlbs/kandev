package sqlite_test

import (
	"context"
	"database/sql/driver"
	"testing"
	"time"
)

func TestControlWaitReasonsAndWipWaitingCount(t *testing.T) {
	repo := newTestRepo(t)
	db := repo.ReaderDB()
	createControlMetricsTables(t, db)
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	insertControlStep(t, db, "step-work", "Build", "work", false)
	insertControlStep(t, db, "step-hold", "Hold", "hold", false)
	insertControlStep(t, db, "step-approval", "Approve", "approval", false)
	for _, task := range []struct{ id, state, step string }{
		{"running", "IN_PROGRESS", "step-work"},
		{"failed", "IN_PROGRESS", "step-work"},
		{"hold-stage", "IN_PROGRESS", "step-hold"},
		{"tree-hold", "IN_PROGRESS", "step-work"},
		{"approval", "REVIEW", "step-approval"},
		{"blocked", "BLOCKED", "step-work"},
		{"wip", "TODO", "step-work"},
		{"input", "IN_PROGRESS", "step-work"},
		{"queued", "IN_PROGRESS", "step-work"},
		{"idle", "TODO", "step-work"},
		{"done", "COMPLETED", "step-work"},
		{"config", "TODO", "step-work"},
	} {
		insertControlTask(t, db, task.id, "workspace-a", task.state, task.step, false, "manual", "")
	}
	insertControlTask(t, db, "foreign-wip", "workspace-b", "TODO", "step-work", false, "manual", "")
	for _, statement := range []string{
		`UPDATE tasks SET queued_for_step_id='step-work', wip_admitted=0 WHERE id IN ('wip','config','foreign-wip')`,
		`UPDATE tasks SET metadata='{"config_mode":true}' WHERE id='config'`,
		`INSERT INTO office_task_tree_holds (id,workspace_id,root_task_id,mode,created_at) VALUES ('h1','workspace-a','tree-hold','pause',CURRENT_TIMESTAMP)`,
		`INSERT INTO office_task_tree_holds (id,workspace_id,root_task_id,mode,released_at,created_at) VALUES ('h2','workspace-a','idle','pause',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
		`INSERT INTO office_task_tree_hold_members (hold_id,task_id,depth) VALUES ('h1','tree-hold',0),('h2','idle',0)`,
		`INSERT INTO queued_messages (task_id) VALUES ('queued'),('running'),('done')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed %q: %v", statement, err)
		}
	}
	insertControlSession(t, db, "s-running", "running", "RUNNING", true, now)
	insertControlSession(t, db, "s-failed", "failed", "FAILED", true, now)
	insertControlSession(t, db, "s-blocked", "blocked", "WAITING_FOR_INPUT", true, now)
	insertControlSession(t, db, "s-input", "input", "WAITING_FOR_INPUT", true, now)
	insertControlSession(t, db, "s-done", "done", "WAITING_FOR_INPUT", true, now)

	metrics, err := repo.ReadControlMetrics(ctx, "workspace-a", now)
	if err != nil {
		t.Fatalf("ReadControlMetrics: %v", err)
	}
	if metrics.WipWaitingTasks != 1 {
		t.Errorf("wip waiting tasks = %d, want 1 (config-mode and foreign tasks excluded)", metrics.WipWaitingTasks)
	}

	list, err := repo.ListControlTasks(ctx, "workspace-a", "all", 50, now)
	if err != nil {
		t.Fatalf("ListControlTasks: %v", err)
	}
	want := map[string]string{
		"running": "", "failed": "failed", "hold-stage": "hold", "tree-hold": "hold",
		"approval": "approval", "blocked": "blocked", "wip": "wip_queue",
		"input": "waiting_input", "queued": "queued_messages", "idle": "", "done": "",
	}
	if list.Total != len(want) || len(list.Tasks) != len(want) || list.Truncated {
		t.Fatalf("list total=%d rows=%d truncated=%v, want %d rows", list.Total, len(list.Tasks), list.Truncated, len(want))
	}
	for _, task := range list.Tasks {
		got := ""
		if task.WaitReason != nil {
			got = *task.WaitReason
		}
		expected, ok := want[task.ID]
		if !ok || got != expected {
			t.Errorf("task %s wait reason = %q, want %q (listed=%v)", task.ID, got, expected, ok)
		}
	}

	waiting, err := repo.ListControlTasks(ctx, "workspace-a", "waiting", 2, now)
	if err != nil {
		t.Fatalf("ListControlTasks waiting: %v", err)
	}
	if waiting.Total != 8 || len(waiting.Tasks) != 2 || !waiting.Truncated {
		t.Fatalf("waiting total=%d rows=%d truncated=%v, want 8 total, 2 rows, truncated", waiting.Total, len(waiting.Tasks), waiting.Truncated)
	}
	for _, task := range waiting.Tasks {
		if task.WaitReason == nil {
			t.Errorf("waiting filter returned task %s without a reason", task.ID)
		}
	}

	empty, err := repo.ListControlTasks(ctx, "workspace-empty", "waiting", 2, now)
	if err != nil {
		t.Fatalf("ListControlTasks empty workspace: %v", err)
	}
	if empty.Total != 0 || empty.Tasks == nil || len(empty.Tasks) != 0 || empty.Truncated {
		t.Fatalf("empty workspace = %+v, want zero total and an empty task list", empty)
	}
}

func TestListControlTasksKeepsCountAndPageInOneSnapshot(t *testing.T) {
	counter := &taskQueryCounter{}
	repo := newCountingTaskReadRepo(t, counter)
	db := repo.ReaderDB()
	createControlMetricsTables(t, db)
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	insertControlTask(t, db, "blocked-task", "workspace-a", "BLOCKED", "", false, "manual", "")
	secondRead := counter.load() + 2
	counter.beforeQuery = func(ctx context.Context, execer driver.ExecerContext, readNumber int32) error {
		if readNumber != secondRead {
			return nil
		}
		// Simulate a state change after the first statement sees the blocked task.
		_, err := execer.ExecContext(ctx, `UPDATE tasks SET state = 'TODO' WHERE id = 'blocked-task'`, nil)
		return err
	}

	got, err := repo.ListControlTasks(ctx, "workspace-a", "waiting", 1, now)
	if err != nil {
		t.Fatalf("ListControlTasks: %v", err)
	}
	if got.Total != 1 || got.Truncated || len(got.Tasks) != 1 || got.Tasks[0].ID != "blocked-task" {
		t.Fatalf("ListControlTasks = %+v, want the same snapshot for total and blocked task", got)
	}
}
