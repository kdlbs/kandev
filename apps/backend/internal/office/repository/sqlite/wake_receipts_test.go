package sqlite_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
)

// seedWakeCandidate creates a parent task with one non-archived, terminal
// (COMPLETED) child and a resolvable runner backed by a real agent_profiles
// row, so it satisfies every one of ListStuckParents' predicates on its
// own — including the assignee filter (R2-A), the INNER JOIN against
// agent_profiles (R3-B), and the authoritative-Office-task predicate
// (project_id set, matching scheduler_recovery_test.go's own
// 'office-project' marker) — and would actually be woken end-to-end by the
// full reconciler, not just accepted by this SQL layer in isolation.
// Returns the child_set_key ListStuckParents will compute for it.
func seedWakeCandidate(t *testing.T, repo *sqlite.Repository, ctx context.Context, wsID, parentID string) string {
	t.Helper()
	insertTask(t, repo, ctx, parentID, wsID, "Parent", "", "")
	if _, err := repo.ExecRaw(ctx,
		`UPDATE tasks SET project_id = 'office-project' WHERE id = ?`, parentID,
	); err != nil {
		t.Fatalf("mark parent as Office task: %v", err)
	}
	childID := parentID + "-child-0"
	insertTask(t, repo, ctx, childID, wsID, "Child", "", "")
	if _, err := repo.ExecRaw(ctx,
		`UPDATE tasks SET parent_id = ?, state = 'COMPLETED' WHERE id = ?`, parentID, childID,
	); err != nil {
		t.Fatalf("set child state: %v", err)
	}
	agentID := parentID + "-agent"
	seedWakeAgentProfile(t, repo, ctx, agentID, "idle")
	if _, err := repo.ExecRaw(ctx, `
		INSERT INTO workflow_step_participants (id, step_id, task_id, role, agent_profile_id)
		VALUES (?, '', ?, 'runner', ?)
	`, "p-runner-"+parentID, parentID, agentID); err != nil {
		t.Fatalf("seed runner: %v", err)
	}
	return childID + ":COMPLETED"
}

func TestRecordWorkflowChildrenCompletedWakeSuppressesReconcileForEvaluatedWave(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()
	parentID := "parent-state-path"
	waveSetKey := seedWakeCandidate(t, repo, ctx, "ws-1", parentID)
	_, waveGeneration, err := repo.GetChildSetKeyAndGeneration(ctx, parentID)
	if err != nil {
		t.Fatalf("get initial wave generation: %v", err)
	}

	// A non-wave child can change independently. The state path receipt must
	// validate the evaluated wave, then record the broader snapshot that the
	// reconciler uses for candidate detection.
	insertTask(t, repo, ctx, parentID+"-ephemeral", "ws-1", "Ephemeral", "", "")
	if _, err := repo.ExecRaw(ctx,
		"UPDATE tasks SET parent_id = ?, state = 'COMPLETED', is_ephemeral = 1, updated_at = datetime('now', '+5 seconds') WHERE id = ?",
		parentID, parentID+"-ephemeral"); err != nil {
		t.Fatalf("add non-wave child: %v", err)
	}

	if err := repo.RecordWorkflowChildrenCompletedWake(
		ctx, parentID, waveSetKey, waveGeneration, "on_children_completed:state-path",
	); err != nil {
		t.Fatalf("record state-path wake: %v", err)
	}

	rows, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("list stuck parents after state-path receipt: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("state-path receipt left a duplicate reconciler candidate: %#v", rows)
	}

	receipt, err := repo.GetWakeReceipt(ctx, parentID)
	if err != nil {
		t.Fatalf("read state-path receipt: %v", err)
	}
	childSetKey, childGeneration, err := repo.GetChildSetKeyAndGeneration(ctx, parentID)
	if err != nil {
		t.Fatalf("get broad child snapshot: %v", err)
	}
	if receipt == nil || receipt.ChildSetKey != childSetKey || receipt.ChildGeneration != childGeneration {
		t.Fatalf("state-path receipt = %+v, want current reconciler snapshot %q at %q",
			receipt, childSetKey, childGeneration)
	}
}

// seedWakeAgentProfile inserts (or, for a second call against the same
// agentID, replaces) an agent_profiles row with the given status, using
// the same columns TestListStuckParents_ExcludesUnresolvedOrPausedAssignee
// always has: agent_profiles is created by settingsstore.Provide (see
// newSearchTestRepo) with its full production schema and NOT NULL columns.
func seedWakeAgentProfile(t *testing.T, repo *sqlite.Repository, ctx context.Context, agentID, status string) {
	t.Helper()
	if _, err := repo.ExecRaw(ctx, `
		INSERT OR REPLACE INTO agent_profiles (id, agent_id, name, agent_display_name, status, created_at, updated_at)
		VALUES (?, '', ?, ?, ?, datetime('now'), datetime('now'))
	`, agentID, agentID, agentID, status); err != nil {
		t.Fatalf("seed agent profile %s: %v", agentID, err)
	}
}

// seedWakeReceipt records a legacy run-backed receipt for parentID as already
// delivered for childSetKey. It also seeds a backing 'finished' run for the
// receipt's delivered_run_id. Workflow-engine receipts use the operation-id
// column instead; this helper keeps the legacy shape covered because existing
// databases can still contain those rows.
func seedWakeReceipt(t *testing.T, repo *sqlite.Repository, ctx context.Context, parentID, childSetKey string) {
	t.Helper()
	runID := "prior-run-" + parentID
	seedWakeRun(t, repo, ctx, runID, parentID, "task_children_completed", "finished")
	if _, err := repo.ExecRaw(ctx, `
		INSERT INTO parent_child_wake_receipts (parent_task_id, child_set_key, delivered_run_id, delivered_at)
		VALUES (?, ?, ?, datetime('now'))
	`, parentID, childSetKey, runID); err != nil {
		t.Fatalf("seed receipt: %v", err)
	}
}

// seedWakeRun inserts a runs row for parentID the way CreateRunTx would,
// so tests can simulate a wake already queued/claimed/finished/failed for
// this parent without going through the full reconciler.
func seedWakeRun(t *testing.T, repo *sqlite.Repository, ctx context.Context, runID, parentID, reason, status string) {
	t.Helper()
	seedWakeRunAt(t, repo, ctx, runID, parentID, reason, status, "datetime('now')")
}

// seedWakeRunAt is seedWakeRun with an explicit requested_at expression
// (a SQL literal or expression, not a bound parameter — callers pass
// either "datetime('now')" or a quoted absolute timestamp literal), so
// tests can control a run's ordering relative to child updates without
// relying on wall-clock delay between statements.
func seedWakeRunAt(t *testing.T, repo *sqlite.Repository, ctx context.Context, runID, parentID, reason, status, requestedAtExpr string) {
	t.Helper()
	if _, err := repo.ExecRaw(ctx, fmt.Sprintf(`
		INSERT INTO runs (id, agent_profile_id, reason, payload, status, requested_at)
		VALUES (?, 'agent-x', ?, ?, ?, %s)
	`, requestedAtExpr), runID, reason, fmt.Sprintf(`{"task_id":%q}`, parentID), status); err != nil {
		t.Fatalf("seed run: %v", err)
	}
}

// seedWakeRunWithWave is seedWakeRunAt plus the two wave-identity columns,
// so tests can simulate a run recorded by a wave-identity-aware producer
// (Tasks 03-05) rather than a pre-upgrade run (wake_wave_key/wake_wave_string
// left empty).
func seedWakeRunWithWave(
	t *testing.T, repo *sqlite.Repository, ctx context.Context,
	runID, parentID, reason, status, requestedAtExpr, waveKey, waveString string,
) {
	t.Helper()
	if _, err := repo.ExecRaw(ctx, fmt.Sprintf(`
		INSERT INTO runs (id, agent_profile_id, reason, payload, status, requested_at, wake_wave_key, wake_wave_string)
		VALUES (?, 'agent-x', ?, ?, ?, %s, ?, ?)
	`, requestedAtExpr), runID, reason, fmt.Sprintf(`{"task_id":%q}`, parentID), status, waveKey, waveString); err != nil {
		t.Fatalf("seed wave run: %v", err)
	}
}

// insertTaskAt is insertTask with an explicit created_at/updated_at
// timestamp, so tests can control a child's ordering relative to a run's
// requested_at without relying on wall-clock delay between statements.
func insertTaskAt(t *testing.T, repo *sqlite.Repository, ctx context.Context, id, wsID, timestamp string) {
	t.Helper()
	if _, err := repo.ExecRaw(ctx, `
		INSERT INTO tasks (id, workspace_id, title, description, identifier, created_at, updated_at)
		VALUES (?, ?, 'Task', '', '', ?, ?)
	`, id, wsID, timestamp, timestamp); err != nil {
		t.Fatalf("insert task %s: %v", id, err)
	}
}

// setChildStateAt sets a child's parent, state, and updated_at in one
// statement, mirroring production's state-transition writes (which always
// bump updated_at alongside state) rather than the plain
// `UPDATE tasks SET parent_id = ?, state = ?` other helpers in this package
// use — those are fine for tests that don't assert on timestamps, but a
// timestamp-comparison predicate needs a child's updated_at to actually
// move when its state does.
func setChildStateAt(t *testing.T, repo *sqlite.Repository, ctx context.Context, parentID, childID, state, timestamp string) {
	t.Helper()
	if _, err := repo.ExecRaw(ctx,
		`UPDATE tasks SET parent_id = ?, state = ?, updated_at = ? WHERE id = ?`,
		parentID, state, timestamp, childID,
	); err != nil {
		t.Fatalf("set child state: %v", err)
	}
}

// seedRunner inserts a workflow_step_participants runner row for parentID,
// the same shape seedWakeCandidate writes, factored out so callers that
// build up a candidate's children by hand can still get a resolvable
// runner without duplicating this insert.
func seedRunner(t *testing.T, repo *sqlite.Repository, ctx context.Context, parentID string) {
	t.Helper()
	if _, err := repo.ExecRaw(ctx, `
		INSERT INTO workflow_step_participants (id, step_id, task_id, role, agent_profile_id)
		VALUES (?, '', ?, 'runner', ?)
	`, "p-runner-"+parentID, parentID, parentID+"-agent"); err != nil {
		t.Fatalf("seed runner: %v", err)
	}
}

func TestGetChildSetKey_UsesActiveChildren(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	insertTask(t, repo, ctx, "parent-1", "ws-1", "Parent", "", "")
	insertTask(t, repo, ctx, "child-b", "ws-1", "Child B", "", "")
	insertTask(t, repo, ctx, "child-a", "ws-1", "Child A", "", "")
	if _, err := repo.ExecRaw(ctx, `
		UPDATE tasks SET parent_id = ?, state = ? WHERE id = ?
	`, "parent-1", "COMPLETED", "child-b"); err != nil {
		t.Fatalf("set child-b: %v", err)
	}
	if _, err := repo.ExecRaw(ctx, `
		UPDATE tasks SET parent_id = ?, state = ?, archived_at = CURRENT_TIMESTAMP WHERE id = ?
	`, "parent-1", "FAILED", "child-a"); err != nil {
		t.Fatalf("archive child-a: %v", err)
	}
	insertTask(t, repo, ctx, "child-c", "ws-1", "Child C", "", "")
	if _, err := repo.ExecRaw(ctx, `
		UPDATE tasks SET parent_id = ?, state = ? WHERE id = ?
	`, "parent-1", "CANCELLED", "child-c"); err != nil {
		t.Fatalf("set child-c: %v", err)
	}

	got, err := repo.GetChildSetKey(ctx, "parent-1")
	if err != nil {
		t.Fatalf("GetChildSetKey: %v", err)
	}
	if got != "child-b:COMPLETED,child-c:CANCELLED" {
		t.Fatalf("child set key = %q, want child-b:COMPLETED,child-c:CANCELLED", got)
	}
}

func TestGetChildSetKeyAndGeneration_UsesActiveChildren(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	const (
		parentID = "parent-1"
		wsID     = "ws-1"
		oldTime  = "2026-01-01 00:05:00"
		newTime  = "2026-01-01 00:10:00"
	)

	insertTaskAt(t, repo, ctx, parentID, wsID, oldTime)
	insertTaskAt(t, repo, ctx, "child-b", wsID, oldTime)
	setChildStateAt(t, repo, ctx, parentID, "child-b", "COMPLETED", oldTime)
	insertTaskAt(t, repo, ctx, "child-a", wsID, newTime)
	setChildStateAt(t, repo, ctx, parentID, "child-a", "CANCELLED", newTime)
	insertTaskAt(t, repo, ctx, "child-archived", wsID, newTime)
	setChildStateAt(t, repo, ctx, parentID, "child-archived", "FAILED", newTime)
	if _, err := repo.ExecRaw(ctx,
		`UPDATE tasks SET archived_at = ? WHERE id = ?`, newTime, "child-archived",
	); err != nil {
		t.Fatalf("archive child: %v", err)
	}

	key, generation, err := repo.GetChildSetKeyAndGeneration(ctx, parentID)
	if err != nil {
		t.Fatalf("GetChildSetKeyAndGeneration: %v", err)
	}
	if key != "child-a:CANCELLED,child-b:COMPLETED" {
		t.Fatalf("child set key = %q, want child-a:CANCELLED,child-b:COMPLETED", key)
	}
	if generation != newTime {
		t.Fatalf("child generation = %q, want %q", generation, newTime)
	}
}

// TestListStuckParents_LimitDoesNotStarveLaterCandidates is R1-A's
// regression test: candidates with an already-current receipt (nothing to
// do) must not consume LIMIT slots ahead of candidates that genuinely need
// a wake. Before the fix, the receipt comparison ran in Go after the SQL
// LIMIT, so the first 5 "resting" parents in id order permanently starved
// every parent past them.
func TestListStuckParents_LimitDoesNotStarveLaterCandidates(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	// p1..p5: already delivered for their current (unchanged) child set —
	// not actionable.
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("p%d", i)
		key := seedWakeCandidate(t, repo, ctx, "ws-1", id)
		seedWakeReceipt(t, repo, ctx, id, key)
	}
	// p6..p8: no receipt at all — genuinely stuck, need a wake.
	want := map[string]bool{}
	for i := 6; i <= 8; i++ {
		id := fmt.Sprintf("p%d", i)
		seedWakeCandidate(t, repo, ctx, "ws-1", id)
		want[id] = true
	}

	candidates, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("ListStuckParents: %v", err)
	}
	if len(candidates) != 3 {
		t.Fatalf("candidates = %d, want 3 (p6,p7,p8): %#v", len(candidates), candidates)
	}
	got := map[string]bool{}
	for _, c := range candidates {
		got[c.ParentTaskID] = true
	}
	for id := range want {
		if !got[id] {
			t.Errorf("expected %s among candidates, got %v", id, got)
		}
	}
}

// TestListStuckParents_ExcludesParentWithCoveredRun is R1-B's
// regression test: a parent whose wake was already delivered via the
// edge-triggered path (queueChildrenCompletedRun / cascadeChildrenCompleted)
// never gets a receipt written for it — those paths don't write one — so
// only a runs-backed check, not the receipt, can tell the sweep the wake was
// already delivered. Terminal failures are covered too: the runtime contract
// requires an explicit user retry, so the reconciler must not retry them.
func TestListStuckParents_ExcludesParentWithCoveredRun(t *testing.T) {
	const reason = "task_children_completed"

	blocking := []string{"queued", "claimed", "finished", "failed", "cancelled"}
	for _, status := range blocking {
		t.Run(status, func(t *testing.T) {
			repo := newSearchTestRepo(t)
			ctx := context.Background()

			seedWakeCandidate(t, repo, ctx, "ws-1", "parent-1")
			seedWakeRunAt(t, repo, ctx, "run-1", "parent-1", reason, status, "datetime('now', '+1 second')")

			candidates, err := repo.ListStuckParents(ctx, reason, 5)
			if err != nil {
				t.Fatalf("ListStuckParents: %v", err)
			}
			if len(candidates) != 0 {
				t.Fatalf("status %q: expected the already-delivered parent to be excluded, got %#v", status, candidates)
			}
		})
	}
}

// TestListStuckParents_TerminalRunDoesNotRetry verifies that a receipt whose
// delivered run failed or was cancelled still suppresses automatic retries.
// The Office runtime contract makes adapter failures terminal until an
// explicit user action starts a new run.
func TestListStuckParents_TerminalRunDoesNotRetry(t *testing.T) {
	const reason = "task_children_completed"

	terminal := []string{"failed", "cancelled"}
	for _, status := range terminal {
		t.Run(status, func(t *testing.T) {
			repo := newSearchTestRepo(t)
			ctx := context.Background()

			key := seedWakeCandidate(t, repo, ctx, "ws-1", "parent-1")
			seedWakeRun(t, repo, ctx, "run-1", "parent-1", reason, status)
			if _, err := repo.ExecRaw(ctx, `
				INSERT INTO parent_child_wake_receipts (parent_task_id, child_set_key, delivered_run_id, delivered_at)
				VALUES ('parent-1', ?, 'run-1', datetime('now'))
			`, key); err != nil {
				t.Fatalf("seed receipt: %v", err)
			}

			candidates, err := repo.ListStuckParents(ctx, reason, 5)
			if err != nil {
				t.Fatalf("ListStuckParents: %v", err)
			}
			if len(candidates) != 0 {
				t.Fatalf("status %q: terminal run must not be retried automatically: candidates = %#v", status, candidates)
			}
		})
	}

	// Control: a receipt whose referenced run actually finished must still
	// permanently exclude the parent for that unchanged child set.
	t.Run("finished_stays_excluded", func(t *testing.T) {
		repo := newSearchTestRepo(t)
		ctx := context.Background()

		key := seedWakeCandidate(t, repo, ctx, "ws-1", "parent-1")
		seedWakeRun(t, repo, ctx, "run-1", "parent-1", reason, "finished")
		if _, err := repo.ExecRaw(ctx, `
			INSERT INTO parent_child_wake_receipts (parent_task_id, child_set_key, delivered_run_id, delivered_at)
			VALUES ('parent-1', ?, 'run-1', datetime('now'))
		`, key); err != nil {
			t.Fatalf("seed receipt: %v", err)
		}

		candidates, err := repo.ListStuckParents(ctx, reason, 5)
		if err != nil {
			t.Fatalf("ListStuckParents: %v", err)
		}
		if len(candidates) != 0 {
			t.Fatalf("finished delivery: candidates = %#v, want none", candidates)
		}
	})

	// An edge-triggered terminal run has no reconciler receipt, but it still
	// represents an attempted wake for the current child set. It must not be
	// retried on every tick.
	for _, status := range terminal {
		t.Run("edge_"+status, func(t *testing.T) {
			repo := newSearchTestRepo(t)
			ctx := context.Background()

			seedWakeCandidate(t, repo, ctx, "ws-1", "parent-1")
			seedWakeRunAt(t, repo, ctx, "run-1", "parent-1", reason, status, "datetime('now', '+1 second')")

			candidates, err := repo.ListStuckParents(ctx, reason, 5)
			if err != nil {
				t.Fatalf("ListStuckParents: %v", err)
			}
			if len(candidates) != 0 {
				t.Fatalf("status %q: edge-triggered terminal run must not be retried: candidates = %#v", status, candidates)
			}
		})
	}
}

// TestListStuckParents_ExcludesNonOfficeParent is the fixup regression test
// for the missing authoritative-Office-task predicate: HasOfficeAdoption
// (the Tick-level gate in ParentWakeReconciler) only proves some workspace
// somewhere has adopted Office, not that this parent's own task is an
// Office task, so ListStuckParents must apply its own row-level check —
// mirroring ListUnstartedTasks (tasks.go), the sibling query this
// reconciler mirrors. Without it, an ordinary Kanban parent with terminal
// children and a resolvable runner would receive an unrequested autonomous
// run merely because Office happens to be adopted somewhere in the install.
func TestListStuckParents_ExcludesNonOfficeParent(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	// A Kanban-only parent: seedWakeCandidate's shape, minus the project_id
	// marker, so it satisfies every other ListStuckParents predicate.
	insertTask(t, repo, ctx, "parent-kanban", "ws-1", "Parent", "", "")
	childID := "parent-kanban-child-0"
	insertTask(t, repo, ctx, childID, "ws-1", "Child", "", "")
	if _, err := repo.ExecRaw(ctx,
		`UPDATE tasks SET parent_id = ?, state = 'COMPLETED' WHERE id = ?`, "parent-kanban", childID,
	); err != nil {
		t.Fatalf("set child state: %v", err)
	}
	seedWakeAgentProfile(t, repo, ctx, "parent-kanban-agent", "idle")
	seedRunner(t, repo, ctx, "parent-kanban")

	// Control: a genuine Office candidate, so an empty result can't be
	// mistaken for a broken query.
	seedWakeCandidate(t, repo, ctx, "ws-1", "parent-office")

	candidates, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("ListStuckParents: %v", err)
	}
	if len(candidates) != 1 || candidates[0].ParentTaskID != "parent-office" {
		t.Fatalf("candidates = %#v, want exactly [parent-office] (parent-kanban is not an Office task)", candidates)
	}
}

// TestListStuckParents_ExcludesArchivedOnlyChildren is R1-C's regression
// test: a parent whose only children are archived (including one that
// never reached a terminal state) must not be swept with a spurious empty
// child-set key.
func TestListStuckParents_ExcludesArchivedOnlyChildren(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	insertTask(t, repo, ctx, "parent-archived-only", "ws-1", "Parent", "", "")
	insertTask(t, repo, ctx, "parent-archived-only-child-0", "ws-1", "Child", "", "")
	if _, err := repo.ExecRaw(ctx, `
		UPDATE tasks SET parent_id = 'parent-archived-only', state = 'IN_PROGRESS', archived_at = datetime('now')
		WHERE id = 'parent-archived-only-child-0'
	`); err != nil {
		t.Fatalf("archive child: %v", err)
	}

	// Control: a normal candidate, so an empty result can't be mistaken
	// for a broken query.
	seedWakeCandidate(t, repo, ctx, "ws-1", "parent-normal")

	candidates, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("ListStuckParents: %v", err)
	}
	if len(candidates) != 1 || candidates[0].ParentTaskID != "parent-normal" {
		t.Fatalf("candidates = %#v, want exactly [parent-normal]", candidates)
	}
}

// TestListStuckParents_ExcludesUnresolvedOrPausedAssignee is R2-A's SQL-layer
// regression test: a candidate with no resolvable runner, or whose runner is
// paused/stopped/pending_approval, must never be returned at all — those
// states are sticky (nothing about the row changes on the next tick), so
// returning them lets them permanently occupy a LIMIT slot. See
// TestParentWakeReconciler_UnresolvedAndPausedDoNotStarveHealthyParent
// (scheduler_wake_reconciler_test.go) for the end-to-end version of this
// same defect.
func TestListStuckParents_ExcludesUnresolvedOrPausedAssignee(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	// No runner at all.
	insertTask(t, repo, ctx, "parent-no-runner", "ws-1", "Parent", "", "")
	insertTask(t, repo, ctx, "parent-no-runner-child-0", "ws-1", "Child", "", "")
	if _, err := repo.ExecRaw(ctx,
		`UPDATE tasks SET parent_id = 'parent-no-runner', state = 'COMPLETED' WHERE id = 'parent-no-runner-child-0'`,
	); err != nil {
		t.Fatalf("set child state: %v", err)
	}

	// Runner resolves, but the agent_profiles row says paused. seedWakeCandidate
	// already inserted an 'idle' row for parent-paused-agent; seedWakeAgentProfile's
	// INSERT OR REPLACE overwrites it with 'paused'.
	seedWakeCandidate(t, repo, ctx, "ws-1", "parent-paused")
	seedWakeAgentProfile(t, repo, ctx, "parent-paused-agent", "paused")

	// Runner resolves to an agent_profile_id with no matching agent_profiles
	// row at all (R3-B): a dangling reference, not merely a paused one.
	insertTask(t, repo, ctx, "parent-dangling", "ws-1", "Parent", "", "")
	insertTask(t, repo, ctx, "parent-dangling-child-0", "ws-1", "Child", "", "")
	if _, err := repo.ExecRaw(ctx,
		`UPDATE tasks SET parent_id = 'parent-dangling', state = 'COMPLETED' WHERE id = 'parent-dangling-child-0'`,
	); err != nil {
		t.Fatalf("set child state: %v", err)
	}
	if _, err := repo.ExecRaw(ctx, `
		INSERT INTO workflow_step_participants (id, step_id, task_id, role, agent_profile_id)
		VALUES ('p-runner-parent-dangling', '', 'parent-dangling', 'runner', 'parent-dangling-nonexistent-agent')
	`); err != nil {
		t.Fatalf("seed dangling runner: %v", err)
	}

	// Control: a normal, healthy candidate.
	seedWakeCandidate(t, repo, ctx, "ws-1", "parent-normal")

	candidates, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("ListStuckParents: %v", err)
	}
	if len(candidates) != 1 || candidates[0].ParentTaskID != "parent-normal" {
		t.Fatalf("candidates = %#v, want exactly [parent-normal]", candidates)
	}
}

// TestListStuckParents_RecoversAfterChildSetChangesPastFinishedRun is R3-A's
// regression test: a parent whose task_children_completed wake was already
// delivered by a finished run must become a candidate again once its child
// set changes afterward. Before this fix, the NOT EXISTS against runs
// treated any 'finished' run for the parent+reason as permanent evidence of
// delivery, regardless of which child set it was requested for, so a
// second child completing after that run finished could never re-trigger
// the sweep — the exact "lost wake, no recovery path" failure mode this
// reconciler exists to fix, but for a wake it delivered itself.
func TestListStuckParents_RecoversAfterChildSetChangesPastFinishedRun(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	const (
		parentID = "parent-1"
		wsID     = "ws-1"
		oldTime  = "2026-01-01 00:00:00"
		runTime  = "2026-01-01 00:05:00"
		newTime  = "2026-01-01 00:10:00"
	)

	insertTaskAt(t, repo, ctx, parentID, wsID, oldTime)
	if _, err := repo.ExecRaw(ctx,
		`UPDATE tasks SET project_id = 'office-project' WHERE id = ?`, parentID,
	); err != nil {
		t.Fatalf("mark parent as Office task: %v", err)
	}
	child0 := parentID + "-child-0"
	insertTaskAt(t, repo, ctx, child0, wsID, oldTime)
	setChildStateAt(t, repo, ctx, parentID, child0, "COMPLETED", oldTime)
	seedWakeAgentProfile(t, repo, ctx, parentID+"-agent", "idle")
	seedRunner(t, repo, ctx, parentID)

	seedWakeRunAt(t, repo, ctx, "run-1", parentID, "task_children_completed", "finished", fmt.Sprintf("'%s'", runTime))

	before, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("ListStuckParents (before child set changed): %v", err)
	}
	if len(before) != 0 {
		t.Fatalf("before child set changed: candidates = %#v, want none (the finished run already reflects this child set)", before)
	}

	// A second child completes after the run finished: the child set has
	// changed, and no run reflects it yet.
	child1 := parentID + "-child-1"
	insertTaskAt(t, repo, ctx, child1, wsID, newTime)
	setChildStateAt(t, repo, ctx, parentID, child1, "COMPLETED", newTime)

	after, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("ListStuckParents (after child set changed): %v", err)
	}
	if len(after) != 1 || after[0].ParentTaskID != parentID {
		t.Fatalf("LOST WAKE NOT RECOVERABLE: after the child set changed, ListStuckParents returned %#v; want exactly [%s]", after, parentID)
	}
}

// waitForNextWholeSecond blocks until the wall clock crosses into a new
// second, so a CURRENT_TIMESTAMP write taken after it is guaranteed to
// produce different text than one taken before it. Used to reproduce R1-F1:
// the original bug was a same-wall-clock-second collision between a bound
// time.Time (microsecond precision) and a CURRENT_TIMESTAMP write (second
// precision) — a real gap is needed on one side of the comparison for the
// collision on the other side to be observable at all.
//
// testing/synctest cannot be used here because the gap is needed in
// SQLite's own CURRENT_TIMESTAMP writer — fake-time advancement only
// applies to Go's time package, not to the database's clock.
func waitForNextWholeSecond(t *testing.T) {
	t.Helper()
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(1100 * time.Millisecond)))
}

// TestListStuckParents_ReadmitsAfterChildReopenedAndRecompleted is the
// reopened-child regression test: a child that completes, is moved back to a
// non-terminal state, and completes again (a supported board action)
// produces a byte-identical child_set_key (it encodes "id:state" only), so
// neither the receipt-mismatch arm nor the missing-delivery-evidence arm
// admits the parent. Only a receipt whose child_generation no longer matches
// the child's fresh updated_at can tell the two completions apart.
//
// Both sides of that comparison are driven through their real production
// writers — UpsertWakeReceiptTx for the receipt, UpdateTaskState's
// CURRENT_TIMESTAMP write for the child — with the reopen landing in the
// same wall-clock second as the receipt's delivered_at, reproducing R1-F1:
// a receipt whose delivered_at (a bound time.Time, microsecond precision)
// falls in the same second as a reopen's tasks.updated_at (CURRENT_TIMESTAMP,
// second precision) previously made `newest_child_updated_at > delivered_at`
// false — the shorter string sorts lower than the longer one for an equal
// second — even though the reopen was chronologically later and represents a
// genuinely new generation. Hand-written literals in one format cannot
// surface this: the bug is specifically about two producers disagreeing on
// text format, not about elapsed wall-clock time.
func TestListStuckParents_ReadmitsAfterChildReopenedAndRecompleted(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	const (
		parentID = "parent-1"
		wsID     = "ws-1"
	)

	insertTask(t, repo, ctx, parentID, wsID, "Parent", "", "")
	if _, err := repo.ExecRaw(ctx,
		`UPDATE tasks SET project_id = 'office-project' WHERE id = ?`, parentID,
	); err != nil {
		t.Fatalf("mark parent as Office task: %v", err)
	}
	childID := parentID + "-child-0"
	insertTask(t, repo, ctx, childID, wsID, "Child", "", "")
	if _, err := repo.ExecRaw(ctx,
		`UPDATE tasks SET parent_id = ? WHERE id = ?`, parentID, childID,
	); err != nil {
		t.Fatalf("attach child to parent: %v", err)
	}
	seedWakeAgentProfile(t, repo, ctx, parentID+"-agent", "idle")
	seedRunner(t, repo, ctx, parentID)

	if _, err := repo.ExecRaw(ctx, `UPDATE tasks SET state = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, "COMPLETED", childID); err != nil {
		t.Fatalf("complete child fixture: %v", err)
	}

	preDelivery, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("ListStuckParents (pre-delivery): %v", err)
	}
	if len(preDelivery) != 1 || preDelivery[0].ParentTaskID != parentID {
		t.Fatalf("ListStuckParents (pre-delivery) = %#v, want exactly [%s]", preDelivery, parentID)
	}

	// A real gap between the original completion and delivery: without it,
	// the reopen below (which lands in the same second as delivery) would
	// also land in the same second as the original completion, making the
	// two generations indistinguishable by construction rather than by bug.
	waitForNextWholeSecond(t)

	// Record the delivery receipt the way recordReceipt does: through
	// UpsertWakeReceiptTx, carrying the generation the sweep observed
	// (never re-read at commit time).
	tx, err := repo.Writer().BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	if err := repo.UpsertWakeReceiptTx(
		ctx, tx, parentID, preDelivery[0].ChildSetKey, "", "op-1",
		preDelivery[0].NewestChildUpdatedAt, time.Now().UTC(),
	); err != nil {
		t.Fatalf("upsert wake receipt: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit receipt tx: %v", err)
	}

	// Control: no child mutation since the receipt was delivered, so the
	// parent must still be excluded.
	afterDelivery, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("ListStuckParents (after delivery): %v", err)
	}
	if len(afterDelivery) != 0 {
		t.Fatalf("after delivery: candidates = %#v, want none (receipt already covers this child set)", afterDelivery)
	}

	// The child is reopened and re-completed immediately after delivery,
	// landing in the same wall-clock second as delivered_at. The resulting
	// child_set_key is byte-identical to before (same "id:state").
	if _, err := repo.ExecRaw(ctx, `UPDATE tasks SET state = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, "IN_PROGRESS", childID); err != nil {
		t.Fatalf("reopen child fixture: %v", err)
	}
	if _, err := repo.ExecRaw(ctx, `UPDATE tasks SET state = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, "COMPLETED", childID); err != nil {
		t.Fatalf("recomplete child fixture: %v", err)
	}

	after, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("ListStuckParents (after reopen): %v", err)
	}
	if len(after) != 1 || after[0].ParentTaskID != parentID {
		t.Fatalf("LOST WAKE NOT RECOVERABLE: after reopen+recomplete, ListStuckParents returned %#v; want exactly [%s]", after, parentID)
	}
}

// TestListStuckParents_OrdersDeterministically is R2-C's regression test:
// the capped query must not depend on incidental scan order.
func TestListStuckParents_OrdersDeterministically(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	ids := []string{"p-z", "p-a", "p-m"}
	for _, id := range ids {
		seedWakeCandidate(t, repo, ctx, "ws-1", id)
	}

	candidates, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("ListStuckParents: %v", err)
	}
	if len(candidates) != 3 {
		t.Fatalf("candidates = %d, want 3: %#v", len(candidates), candidates)
	}
	want := []string{"p-a", "p-m", "p-z"}
	for i, c := range candidates {
		if c.ParentTaskID != want[i] {
			t.Fatalf("candidates[%d] = %q, want %q (candidates not ordered): %#v", i, c.ParentTaskID, want[i], candidates)
		}
	}
}

// TestListStuckParents_ThirdTierOrdersByCreatedAtNotID is RunnerProjection's
// third-tier regression test: when no participant matches the parent's
// current step and the step has no primary agent, the pick among the
// task's other runner rows must follow created_at, not the row identifier.
// created_at and id are set in opposite order here, so a pick driven by id
// (or by insertion order) returns the wrong agent.
func TestListStuckParents_ThirdTierOrdersByCreatedAtNotID(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()

	const parentID = "parent-tier3"
	insertTask(t, repo, ctx, parentID, "ws-1", "Parent", "", "")
	if _, err := repo.ExecRaw(ctx, `
		UPDATE tasks SET project_id = 'office-project', workflow_step_id = 'step-parent' WHERE id = ?
	`, parentID); err != nil {
		t.Fatalf("mark parent: %v", err)
	}
	childID := parentID + "-child-0"
	insertTask(t, repo, ctx, childID, "ws-1", "Child", "", "")
	if _, err := repo.ExecRaw(ctx,
		`UPDATE tasks SET parent_id = ?, state = 'COMPLETED' WHERE id = ?`, parentID, childID,
	); err != nil {
		t.Fatalf("set child state: %v", err)
	}

	seedWakeAgentProfile(t, repo, ctx, "agent-recent", "idle")
	seedWakeAgentProfile(t, repo, ctx, "agent-old", "idle")

	if _, err := repo.ExecRaw(ctx, `
		INSERT INTO workflow_step_participants (id, step_id, task_id, role, agent_profile_id, created_at)
		VALUES
			('aa-tier3-1', 'other-step-1', ?, 'runner', 'agent-recent', '2024-06-01 00:00:00'),
			('zz-tier3-2', 'other-step-2', ?, 'runner', 'agent-old',    '2024-01-01 00:00:00')
	`, parentID, parentID); err != nil {
		t.Fatalf("seed tier-3 runners: %v", err)
	}

	candidates, err := repo.ListStuckParents(ctx, "task_children_completed", 5)
	if err != nil {
		t.Fatalf("ListStuckParents: %v", err)
	}
	if len(candidates) != 1 || candidates[0].ParentTaskID != parentID {
		t.Fatalf("candidates = %#v, want exactly [%s]", candidates, parentID)
	}
	if candidates[0].AssigneeAgentProfileID != "agent-recent" {
		t.Fatalf("assignee = %q, want %q (latest created_at, not largest id)", candidates[0].AssigneeAgentProfileID, "agent-recent")
	}
}
