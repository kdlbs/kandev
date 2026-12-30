package sqlite_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
)

func TestTaskBlocker_CRUD(t *testing.T) {
	repo, _ := newTestRepoWithTaskSchema(t)
	ctx := context.Background()

	blocker := &models.TaskBlocker{
		TaskID:        "task-1",
		BlockerTaskID: "task-2",
	}
	if err := repo.CreateTaskBlocker(ctx, blocker); err != nil {
		t.Fatalf("create: %v", err)
	}

	blockers, err := repo.ListTaskBlockers(ctx, "task-1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(blockers) != 1 {
		t.Fatalf("count = %d, want 1", len(blockers))
	}
	if blockers[0].BlockerTaskID != "task-2" {
		t.Errorf("blocker_task_id = %q, want %q", blockers[0].BlockerTaskID, "task-2")
	}

	if err := repo.DeleteTaskBlocker(ctx, "task-1", "task-2"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	blockers, _ = repo.ListTaskBlockers(ctx, "task-1")
	if len(blockers) != 0 {
		t.Errorf("count after delete = %d, want 0", len(blockers))
	}
}

func TestListTasksBlockedBy(t *testing.T) {
	repo, _ := newTestRepoWithTaskSchema(t)
	ctx := context.Background()

	// No edges yet: empty, non-nil result.
	ids, err := repo.ListTasksBlockedBy(ctx, "task-3")
	if err != nil {
		t.Fatalf("ListTasksBlockedBy: %v", err)
	}
	if ids == nil {
		t.Error("expected non-nil empty slice, got nil")
	}
	if len(ids) != 0 {
		t.Errorf("expected no blocked tasks, got %v", ids)
	}

	// task-1 and task-2 are blocked by task-3; task-2 is also blocked by task-4.
	for _, b := range []*models.TaskBlocker{
		{TaskID: "task-1", BlockerTaskID: "task-3"},
		{TaskID: "task-2", BlockerTaskID: "task-3"},
		{TaskID: "task-2", BlockerTaskID: "task-4"},
	} {
		if err := repo.CreateTaskBlocker(ctx, b); err != nil {
			t.Fatalf("create blocker: %v", err)
		}
	}

	// One blocked task.
	ids, err = repo.ListTasksBlockedBy(ctx, "task-4")
	if err != nil {
		t.Fatalf("ListTasksBlockedBy: %v", err)
	}
	if !slices.Equal(ids, []string{"task-2"}) {
		t.Errorf("blocked by task-4 = %v, want [task-2]", ids)
	}

	// Several blocked tasks, ordered by insertion time.
	ids, err = repo.ListTasksBlockedBy(ctx, "task-3")
	if err != nil {
		t.Fatalf("ListTasksBlockedBy: %v", err)
	}
	if !slices.Equal(ids, []string{"task-1", "task-2"}) {
		t.Errorf("blocked by task-3 = %v, want [task-1 task-2]", ids)
	}

	// A task that only appears on the blocked side blocks nothing.
	ids, err = repo.ListTasksBlockedBy(ctx, "task-1")
	if err != nil {
		t.Fatalf("ListTasksBlockedBy: %v", err)
	}
	if len(ids) != 0 {
		t.Errorf("blocked by task-1 = %v, want none", ids)
	}

	// Deleting an edge removes it from the reverse lookup.
	if err := repo.DeleteTaskBlocker(ctx, "task-1", "task-3"); err != nil {
		t.Fatalf("DeleteTaskBlocker: %v", err)
	}
	ids, _ = repo.ListTasksBlockedBy(ctx, "task-3")
	if !slices.Equal(ids, []string{"task-2"}) {
		t.Errorf("blocked by task-3 after delete = %v, want [task-2]", ids)
	}
}

func TestGetChildSummaries(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	// Create parent and children.
	insertTask(t, repo, ctx, "parent-1", "ws-1", "Parent Task", "", "")
	insertTask(t, repo, ctx, "child-1", "ws-1", "Auth service", "", "KAN-2")
	insertTask(t, repo, ctx, "child-2", "ws-1", "API gateway", "", "KAN-3")

	// Set parent_id and states.
	_, _ = repo.ExecRaw(ctx,
		`UPDATE tasks SET parent_id = 'parent-1', state = 'COMPLETED' WHERE id = 'child-1'`)
	_, _ = repo.ExecRaw(ctx,
		`UPDATE tasks SET parent_id = 'parent-1', state = 'CANCELLED' WHERE id = 'child-2'`)

	// Add a comment to child-1.
	_, _ = repo.ExecRaw(ctx,
		`INSERT INTO task_comments (id, task_id, author_type, author_id, body, source, created_at)
		 VALUES ('c1', 'child-1', 'agent', 'a1', 'Implemented JWT generation', 'agent', datetime('now'))`)

	summaries, truncated, err := repo.GetChildSummaries(ctx, "parent-1")
	if err != nil {
		t.Fatalf("GetChildSummaries: %v", err)
	}
	if truncated {
		t.Error("expected truncated=false for 2 children")
	}
	if len(summaries) != 2 {
		t.Fatalf("expected 2 summaries, got %d", len(summaries))
	}

	// child-1 should have its comment.
	if summaries[0].Title != "Auth service" {
		t.Errorf("child-1 title = %q", summaries[0].Title)
	}
	if summaries[0].LastComment != "Implemented JWT generation" {
		t.Errorf("child-1 last_comment = %q", summaries[0].LastComment)
	}
	if summaries[0].State != "COMPLETED" {
		t.Errorf("child-1 state = %q", summaries[0].State)
	}

	// child-2 should have no comment.
	if summaries[1].LastComment != "" {
		t.Errorf("child-2 should have no comment, got %q", summaries[1].LastComment)
	}
}

func TestGetChildSummaries_NoChildren(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	insertTask(t, repo, ctx, "lonely-parent", "ws-1", "No Kids", "", "")

	summaries, truncated, err := repo.GetChildSummaries(ctx, "lonely-parent")
	if err != nil {
		t.Fatalf("GetChildSummaries: %v", err)
	}
	if truncated {
		t.Error("expected truncated=false")
	}
	if len(summaries) != 0 {
		t.Errorf("expected 0 summaries, got %d", len(summaries))
	}
}

func TestListChildStates(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	insertTask(t, repo, ctx, "parent-1", "ws-1", "Parent Task", "", "")
	insertTask(t, repo, ctx, "child-z", "ws-1", "Child Z", "", "")
	insertTask(t, repo, ctx, "child-a", "ws-1", "Child A", "", "")
	insertTask(t, repo, ctx, "child-null", "ws-1", "Child Null", "", "")
	if _, err := repo.ExecRaw(ctx, `
		UPDATE tasks
		SET parent_id = 'parent-1', state = CASE id
			WHEN 'child-z' THEN 'CANCELLED'
			WHEN 'child-a' THEN 'COMPLETED'
			WHEN 'child-null' THEN NULL
		END
		WHERE id IN ('child-z', 'child-a', 'child-null')
	`); err != nil {
		t.Fatalf("set child states: %v", err)
	}

	states, err := repo.ListChildStates(ctx, "parent-1")
	if err != nil {
		t.Fatalf("ListChildStates: %v", err)
	}
	if len(states) != 3 {
		t.Fatalf("child state count = %d, want 3", len(states))
	}
	want := []struct {
		id    string
		state string
	}{
		{id: "child-a", state: "COMPLETED"},
		{id: "child-null", state: ""},
		{id: "child-z", state: "CANCELLED"},
	}
	for i, got := range states {
		if got.TaskID != want[i].id || got.State != want[i].state {
			t.Errorf("state[%d] = {%q, %q}, want {%q, %q}",
				i, got.TaskID, got.State, want[i].id, want[i].state)
		}
	}

	empty, err := repo.ListChildStates(ctx, "missing-parent")
	if err != nil {
		t.Fatalf("ListChildStates empty: %v", err)
	}
	if empty == nil {
		t.Fatal("empty child state result is nil")
	}
	if len(empty) != 0 {
		t.Fatalf("empty child state count = %d, want 0", len(empty))
	}
}

func TestListWaveMembers(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	insertTask(t, repo, ctx, "parent-1", "ws-1", "Parent Task", "", "")
	insertTask(t, repo, ctx, "child-ordinary", "ws-1", "Ordinary", "", "")
	insertTask(t, repo, ctx, "child-archived", "ws-1", "Archived", "", "")
	insertTask(t, repo, ctx, "child-ephemeral", "ws-1", "Ephemeral", "", "")
	insertTask(t, repo, ctx, "child-automation", "ws-1", "Automation", "", "")
	if _, err := repo.ExecRaw(ctx, `
		UPDATE tasks SET parent_id = 'parent-1', state = 'COMPLETED'
		WHERE id IN ('child-ordinary', 'child-archived', 'child-ephemeral', 'child-automation')
	`); err != nil {
		t.Fatalf("set parent: %v", err)
	}
	if _, err := repo.ExecRaw(ctx, `
		UPDATE tasks SET archived_at = datetime('now') WHERE id = 'child-archived'
	`); err != nil {
		t.Fatalf("archive child: %v", err)
	}
	if _, err := repo.ExecRaw(ctx, `
		UPDATE tasks SET is_ephemeral = 1 WHERE id = 'child-ephemeral'
	`); err != nil {
		t.Fatalf("mark ephemeral: %v", err)
	}
	if _, err := repo.ExecRaw(ctx, `
		UPDATE tasks SET origin = 'automation_run' WHERE id = 'child-automation'
	`); err != nil {
		t.Fatalf("mark automation origin: %v", err)
	}

	members, err := repo.ListWaveMembers(ctx, "parent-1")
	if err != nil {
		t.Fatalf("ListWaveMembers: %v", err)
	}
	if len(members) != 1 || members[0].TaskID != "child-ordinary" {
		t.Fatalf("ListWaveMembers = %+v, want only child-ordinary", members)
	}
	if members[0].State != "COMPLETED" {
		t.Errorf("state = %q, want COMPLETED", members[0].State)
	}

	empty, err := repo.ListWaveMembers(ctx, "missing-parent")
	if err != nil {
		t.Fatalf("ListWaveMembers empty: %v", err)
	}
	if empty == nil {
		t.Fatal("empty wave-member result is nil")
	}
	if len(empty) != 0 {
		t.Fatalf("empty wave-member count = %d, want 0", len(empty))
	}
}

func TestListWaveMembers_OrdersAscendingByID(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	insertTask(t, repo, ctx, "parent-1", "ws-1", "Parent Task", "", "")
	insertTask(t, repo, ctx, "child-z", "ws-1", "Child Z", "", "")
	insertTask(t, repo, ctx, "child-a", "ws-1", "Child A", "", "")
	if _, err := repo.ExecRaw(ctx, `
		UPDATE tasks SET parent_id = 'parent-1', state = 'COMPLETED'
		WHERE id IN ('child-z', 'child-a')
	`); err != nil {
		t.Fatalf("set parent: %v", err)
	}

	members, err := repo.ListWaveMembers(ctx, "parent-1")
	if err != nil {
		t.Fatalf("ListWaveMembers: %v", err)
	}
	if len(members) != 2 || members[0].TaskID != "child-a" || members[1].TaskID != "child-z" {
		t.Fatalf("ListWaveMembers = %+v, want [child-a child-z]", members)
	}
}

func TestListBlockersForTasks(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()

	// task-1 is blocked by task-3
	// task-2 is blocked by task-3 and task-4
	for _, b := range []*models.TaskBlocker{
		{TaskID: "task-1", BlockerTaskID: "task-3"},
		{TaskID: "task-2", BlockerTaskID: "task-3"},
		{TaskID: "task-2", BlockerTaskID: "task-4"},
	} {
		if err := repo.CreateTaskBlocker(ctx, b); err != nil {
			t.Fatalf("create blocker: %v", err)
		}
	}

	m, err := repo.ListBlockersForTasks(ctx, []string{"task-1", "task-2", "task-5"})
	if err != nil {
		t.Fatalf("ListBlockersForTasks: %v", err)
	}
	if len(m["task-1"]) != 1 || m["task-1"][0] != "task-3" {
		t.Errorf("task-1 blockers = %v, want [task-3]", m["task-1"])
	}
	if len(m["task-2"]) != 2 {
		t.Errorf("task-2 blockers = %v, want 2 entries", m["task-2"])
	}
	if len(m["task-5"]) != 0 {
		t.Errorf("task-5 blockers = %v, want none", m["task-5"])
	}

	// Empty input returns empty map.
	empty, err := repo.ListBlockersForTasks(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Errorf("empty input: err=%v map=%v", err, empty)
	}
}

// ListBlockersForTasks must order its result by edge creation time ascending,
// tiebroken by predecessor task id ascending, so depends_on has a total,
// repeatable order. Timestamps are set directly so the tiebreak is exercised
// deterministically rather than racing on time.Now() resolution.
func TestListBlockersForTasks_OrdersByCreatedAtThenBlockerID(t *testing.T) {
	repo, db := newTestRepoWithDB(t)
	ctx := context.Background()

	// Insertion order deliberately does not match the expected sorted order
	// (task-z, task-a, task-c) below, so a query missing its ORDER BY clause
	// would return rows in insertion/rowid order instead and fail this test.
	for _, b := range []*models.TaskBlocker{
		{TaskID: "task-1", BlockerTaskID: "task-c"}, // same time as task-a, higher id
		{TaskID: "task-1", BlockerTaskID: "task-z"}, // earliest, but higher id
		{TaskID: "task-1", BlockerTaskID: "task-a"}, // same time as task-c, lower id
	} {
		if err := repo.CreateTaskBlocker(ctx, b); err != nil {
			t.Fatalf("create blocker: %v", err)
		}
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for blockerID, ts := range map[string]time.Time{
		"task-z": base,
		"task-a": base.Add(time.Second),
		"task-c": base.Add(time.Second), // ties task-a: must tiebreak on blocker id
	} {
		if _, err := db.ExecContext(ctx,
			`UPDATE task_blockers SET created_at = ? WHERE task_id = 'task-1' AND blocker_task_id = ?`,
			ts, blockerID); err != nil {
			t.Fatalf("stamp created_at for %s: %v", blockerID, err)
		}
	}

	m, err := repo.ListBlockersForTasks(ctx, []string{"task-1"})
	if err != nil {
		t.Fatalf("ListBlockersForTasks: %v", err)
	}
	want := []string{"task-z", "task-a", "task-c"}
	if !slices.Equal(m["task-1"], want) {
		t.Errorf("task-1 blockers = %v, want %v (created_at asc, blocker id tiebreak)", m["task-1"], want)
	}
}

// A batched IN (...) query must stay below the database's bind-parameter
// ceiling by chunking its input. 501 distinct task ids exceed
// workspaceGroupMaxHostParams (500), so this must split into 2 chunks; that
// split is asserted directly via sqlite.ChunkTaskIDsCount rather than relying
// on the database to reject an unchunked query, since SQLite's own compiled
// host-parameter ceiling sits far above 501 and would not reject it anyway.
func TestListBlockersAndDependentsForTasks_ChunksPastHostParamCeiling(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()

	const n = 501
	taskIDs := make([]string, n)
	blockerIDs := make([]string, n)
	for i := 0; i < n; i++ {
		taskIDs[i] = fmt.Sprintf("dependent-%d", i)
		blockerIDs[i] = fmt.Sprintf("blocker-%d", i)
		if err := repo.CreateTaskBlocker(ctx, &models.TaskBlocker{
			TaskID: taskIDs[i], BlockerTaskID: blockerIDs[i],
		}); err != nil {
			t.Fatalf("create blocker %d: %v", i, err)
		}
	}

	if got := sqlite.ChunkTaskIDsCount(taskIDs); got != 2 {
		t.Fatalf("ChunkTaskIDsCount(%d ids) = %d chunks, want 2", n, got)
	}

	blockers, err := repo.ListBlockersForTasks(ctx, taskIDs)
	if err != nil {
		t.Fatalf("ListBlockersForTasks over %d ids: %v", n, err)
	}
	if len(blockers) != n {
		t.Fatalf("ListBlockersForTasks returned %d task entries, want %d", len(blockers), n)
	}

	dependents, err := repo.ListDependentsForTasks(ctx, blockerIDs)
	if err != nil {
		t.Fatalf("ListDependentsForTasks over %d ids: %v", n, err)
	}
	if len(dependents) != n {
		t.Fatalf("ListDependentsForTasks returned %d blocker entries, want %d", len(dependents), n)
	}
}

// TestGetTaskAssigneeTx_ReflectsCurrentRunner covers the primitive
// ParentWakeReconciler.recordReceipt (scheduler_wake_reconciler.go) uses to close the
// TOCTOU race between ListStuckParents' SELECT and its own transactional run
// insert: a runner reassignment committed on a separate connection before
// the transaction begins must be visible inside it, matching GetTaskAssignee
// (the non-transactional analog this method mirrors) rather than some stale
// snapshot taken before the reassignment.
func TestGetTaskAssigneeTx_ReflectsCurrentRunner(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	insertTask(t, repo, ctx, "parent-1", "ws-1", "Parent", "", "")
	seedWakeAgentProfile(t, repo, ctx, "agent-a", "idle")
	seedWakeAgentProfile(t, repo, ctx, "agent-b", "idle")
	if _, err := repo.ExecRaw(ctx, `
		INSERT INTO workflow_step_participants (id, step_id, task_id, role, agent_profile_id)
		VALUES ('p-runner-parent-1', '', 'parent-1', 'runner', 'agent-a')
	`); err != nil {
		t.Fatalf("seed runner: %v", err)
	}

	got, err := repo.GetTaskAssignee(ctx, "parent-1")
	if err != nil {
		t.Fatalf("GetTaskAssignee: %v", err)
	}
	if got != "agent-a" {
		t.Fatalf("GetTaskAssignee = %q, want agent-a", got)
	}

	// Reassign on a separate, already-committed statement, simulating a
	// reassignment that lands between a candidate's capture (the earlier
	// ListStuckParents SELECT) and the transaction recordReceipt() opens to record it.
	if _, err := repo.ExecRaw(ctx, `
		UPDATE workflow_step_participants SET agent_profile_id = 'agent-b'
		WHERE task_id = 'parent-1' AND role = 'runner'
	`); err != nil {
		t.Fatalf("reassign runner: %v", err)
	}

	tx, err := repo.Writer().BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	gotTx, err := repo.GetTaskAssigneeTx(ctx, tx, "parent-1")
	if err != nil {
		t.Fatalf("GetTaskAssigneeTx: %v", err)
	}
	if gotTx != "agent-b" {
		t.Fatalf("GetTaskAssigneeTx = %q, want agent-b (the reassigned runner, not the stale agent-a)", gotTx)
	}
}

func TestTaskBlocker_SelfReferenceBlocked(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()

	blocker := &models.TaskBlocker{
		TaskID:        "task-1",
		BlockerTaskID: "task-1",
	}
	if err := repo.CreateTaskBlocker(ctx, blocker); err == nil {
		t.Fatal("expected CHECK constraint error for self-reference")
	}
}

func TestReplaceTaskBlockers_ReplacesSetAndPreservesExistingEdges(t *testing.T) {
	repo, _ := newTestRepoWithTaskSchema(t)
	ctx := context.Background()

	for _, blocker := range []*models.TaskBlocker{
		{TaskID: "task-1", BlockerTaskID: "task-2"},
		{TaskID: "task-1", BlockerTaskID: "task-4"},
	} {
		if err := repo.CreateTaskBlocker(ctx, blocker); err != nil {
			t.Fatalf("create blocker: %v", err)
		}
	}
	before, err := repo.ListTaskBlockers(ctx, "task-1")
	if err != nil {
		t.Fatalf("list before replacement: %v", err)
	}
	if len(before) != 2 {
		t.Fatalf("before replacement count = %d, want 2", len(before))
	}
	var preservedCreatedAt = before[0].CreatedAt
	for _, blocker := range before {
		if blocker.BlockerTaskID == "task-2" {
			preservedCreatedAt = blocker.CreatedAt
		}
	}

	if err := repo.ReplaceTaskBlockers(ctx, "task-1", []string{"task-2", "task-3"}); err != nil {
		t.Fatalf("replace blockers: %v", err)
	}

	after, err := repo.ListTaskBlockers(ctx, "task-1")
	if err != nil {
		t.Fatalf("list after replacement: %v", err)
	}
	if len(after) != 2 {
		t.Fatalf("after replacement count = %d, want 2", len(after))
	}
	got := make(map[string]time.Time, len(after))
	for _, blocker := range after {
		got[blocker.BlockerTaskID] = blocker.CreatedAt
	}
	if _, ok := got["task-4"]; ok {
		t.Error("omitted blocker task-4 remains after replacement")
	}
	if got["task-2"] != preservedCreatedAt {
		t.Errorf("preserved task-2 timestamp changed from %v to %v", preservedCreatedAt, got["task-2"])
	}
	if got["task-3"].IsZero() {
		t.Error("new task-3 blocker has no created timestamp")
	}

	if err := repo.ReplaceTaskBlockers(ctx, "task-1", nil); err != nil {
		t.Fatalf("clear blockers: %v", err)
	}
	cleared, err := repo.ListTaskBlockers(ctx, "task-1")
	if err != nil {
		t.Fatalf("list after clear: %v", err)
	}
	if len(cleared) != 0 {
		t.Fatalf("after clear count = %d, want 0", len(cleared))
	}
}

func TestReplaceTaskBlockers_RollsBackPartialDiffOnWriteError(t *testing.T) {
	repo, _ := newTestRepoWithTaskSchema(t)
	ctx := context.Background()
	if err := repo.CreateTaskBlocker(ctx, &models.TaskBlocker{
		TaskID: "task-1", BlockerTaskID: "task-2",
	}); err != nil {
		t.Fatalf("create blocker: %v", err)
	}

	if err := repo.ReplaceTaskBlockers(ctx, "task-1", []string{"task-3", "task-1"}); err == nil {
		t.Fatal("expected self-reference write to fail")
	}

	blockers, err := repo.ListTaskBlockers(ctx, "task-1")
	if err != nil {
		t.Fatalf("list after failed replacement: %v", err)
	}
	if len(blockers) != 1 || blockers[0].BlockerTaskID != "task-2" {
		t.Fatalf("failed replacement changed the set: %+v", blockers)
	}
}
