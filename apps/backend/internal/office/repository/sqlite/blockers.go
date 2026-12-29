package sqlite

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/office/models"
)

// CreateTaskBlocker creates a blocker relationship between two tasks.
func (r *Repository) CreateTaskBlocker(ctx context.Context, blocker *models.TaskBlocker) error {
	blocker.CreatedAt = time.Now().UTC()
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_blockers (task_id, blocker_task_id, created_at)
		VALUES (?, ?, ?)
	`), blocker.TaskID, blocker.BlockerTaskID, blocker.CreatedAt)
	return err
}

// ListTaskBlockers returns all blockers for a task.
func (r *Repository) ListTaskBlockers(ctx context.Context, taskID string) ([]*models.TaskBlocker, error) {
	var blockers []*models.TaskBlocker
	err := r.ro.SelectContext(ctx, &blockers, r.ro.Rebind(
		`SELECT * FROM task_blockers WHERE task_id = ? ORDER BY created_at`), taskID)
	if err != nil {
		return nil, err
	}
	if blockers == nil {
		blockers = []*models.TaskBlocker{}
	}
	return blockers, nil
}

// DeleteTaskBlocker removes a blocker relationship.
func (r *Repository) DeleteTaskBlocker(ctx context.Context, taskID, blockerTaskID string) error {
	return r.removeDependencyEdges(ctx, taskID, blockerTaskID, false)
}

// Record manual unblocking on the saved intent in the same transaction as
// the removal. Otherwise startup cannot distinguish a deleted predecessor
// from a chain whose surviving predecessors all finished successfully.
func markManualUnblock(ctx context.Context, tx *sqlx.Tx, taskID, predecessor string, allDependents bool) error {
	update := `json_set(metadata, '$.deferred_launch.skip_dependency_recovery', json('true'))`
	intent := dependencyIntentPredicate(tx.DriverName())
	if dialect.IsPostgres(tx.DriverName()) {
		update = `jsonb_set(metadata::jsonb, '{deferred_launch,skip_dependency_recovery}', 'true'::jsonb)::text`
	}
	filter := " AND b.task_id = ?"
	args := []any{predecessor, taskStateCompleted}
	if allDependents {
		filter = ""
	} else {
		args = append(args, taskID)
	}
	args = append(args, taskStateCompleted)
	_, err := tx.ExecContext(ctx, tx.Rebind(`
  UPDATE tasks SET metadata = `+update+`
  WHERE id IN (
    SELECT b.task_id FROM task_blockers b
    LEFT JOIN tasks p ON p.id = b.blocker_task_id
    WHERE b.blocker_task_id = ? AND COALESCE(p.state, '') <> ?`+filter+`
      AND NOT EXISTS (
        SELECT 1 FROM task_blockers other
        JOIN tasks remaining ON remaining.id = other.blocker_task_id
        WHERE other.task_id = b.task_id AND other.blocker_task_id <> b.blocker_task_id
          AND remaining.state <> ?
      )
  ) AND `+intent), args...)
	return err
}

func (r *Repository) removeDependencyEdges(ctx context.Context, taskID, predecessor string, allDependents bool) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := markManualUnblock(ctx, tx, taskID, predecessor, allDependents); err != nil {
		return err
	}
	query := `DELETE FROM task_blockers WHERE task_id = ? AND blocker_task_id = ?`
	if allDependents {
		query = `DELETE FROM task_blockers WHERE task_id = ? OR blocker_task_id = ?`
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(query), taskID, predecessor); err != nil {
		return err
	}
	return tx.Commit()
}

// ReplaceTaskBlockers atomically replaces the direct blockers for taskID.
// Existing edges stay in place so their creation timestamps remain stable;
// only omitted edges are deleted and new edges are inserted.
func (r *Repository) ReplaceTaskBlockers(ctx context.Context, taskID string, blockerTaskIDs []string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var existing []string
	if err := tx.SelectContext(ctx, &existing, tx.Rebind(
		`SELECT blocker_task_id FROM task_blockers WHERE task_id = ?`), taskID); err != nil {
		return err
	}
	existingSet := make(map[string]struct{}, len(existing))
	for _, blockerTaskID := range existing {
		existingSet[blockerTaskID] = struct{}{}
	}
	desiredSet := make(map[string]struct{}, len(blockerTaskIDs))
	for _, blockerTaskID := range blockerTaskIDs {
		desiredSet[blockerTaskID] = struct{}{}
	}

	for _, blockerTaskID := range blockerTaskIDs {
		if _, alreadyExists := existingSet[blockerTaskID]; alreadyExists {
			continue
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(`
			INSERT INTO task_blockers (task_id, blocker_task_id, created_at)
			VALUES (?, ?, ?)
		`), taskID, blockerTaskID, time.Now().UTC()); err != nil {
			return err
		}
		existingSet[blockerTaskID] = struct{}{}
	}
	for blockerTaskID := range existingSet {
		if _, keep := desiredSet[blockerTaskID]; keep {
			continue
		}
		if err := markManualUnblock(ctx, tx, taskID, blockerTaskID, false); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(
			`DELETE FROM task_blockers WHERE task_id = ? AND blocker_task_id = ?`),
			taskID, blockerTaskID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

// ListTasksBlockedBy returns task IDs that are blocked by the given task.
// This is the reverse direction of ListTaskBlockers; results are ordered by
// insertion time so callers see a stable list.
func (r *Repository) ListTasksBlockedBy(ctx context.Context, blockerTaskID string) ([]string, error) {
	var ids []string
	err := r.ro.SelectContext(ctx, &ids, r.ro.Rebind(
		`SELECT task_id FROM task_blockers WHERE blocker_task_id = ? ORDER BY created_at, task_id`),
		blockerTaskID)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, nil
}

// ListBlockedTaskIDsInSteps returns the active tasks in the given workflow steps
// that have at least one predecessor in any state other than COMPLETED. It is
// the set form of the per-task dependency gate: an edge whose predecessor row
// no longer exists does not block.
func (r *Repository) ListBlockedTaskIDsInSteps(ctx context.Context, stepIDs []string) ([]string, error) {
	ids := []string{}
	if len(stepIDs) == 0 {
		return ids, nil
	}
	query, args, err := sqlx.In(`
		SELECT DISTINCT t.id
		FROM tasks t
		JOIN task_blockers b ON b.task_id = t.id
		JOIN tasks p ON p.id = b.blocker_task_id
		WHERE t.workflow_step_id IN (?)
		  AND t.archived_at IS NULL
		  AND COALESCE(p.state, '') <> ?`, stepIDs, taskStateCompleted)
	if err != nil {
		return nil, err
	}
	if err := r.ro.SelectContext(ctx, &ids, r.ro.Rebind(query), args...); err != nil {
		return nil, err
	}
	return ids, nil
}

// ListBlockersForTasks returns a map of task ID → list of blocker IDs for a set
// of tasks, ordered by edge creation time ascending and tiebroken by blocker
// task id ascending, so depends_on has a total, repeatable order. Input is
// chunked at sqliteMaxHostParams so the IN clause stays legal past the
// database's bind-parameter ceiling; every paginated flow caps at 200 task
// ids, well under the chunk size, so chunking only engages on the unpaginated
// preview flow.
func (r *Repository) ListBlockersForTasks(ctx context.Context, taskIDs []string) (map[string][]string, error) {
	result := make(map[string][]string, len(taskIDs))
	if len(taskIDs) == 0 {
		return result, nil
	}
	type row struct {
		TaskID        string `db:"task_id"`
		BlockerTaskID string `db:"blocker_task_id"`
	}
	for _, chunk := range chunkTaskIDs(taskIDs) {
		query, args, err := sqlx.In(
			`SELECT task_id, blocker_task_id FROM task_blockers
			 WHERE task_id IN (?) ORDER BY created_at, blocker_task_id`, chunk)
		if err != nil {
			return nil, err
		}
		query = r.ro.Rebind(query)
		var rows []row
		if err := r.ro.SelectContext(ctx, &rows, query, args...); err != nil {
			return nil, err
		}
		for _, rw := range rows {
			result[rw.TaskID] = append(result[rw.TaskID], rw.BlockerTaskID)
		}
	}
	return result, nil
}

// ListDependentsForTasks returns a map of blocker task ID → list of task IDs
// blocked by it, for a set of blocker task IDs. This is the batched reverse of
// ListBlockersForTasks and backs the "blocks" direction of the dependency
// payload; a per-task query would add one round trip per card to a board read.
// Chunked at sqliteMaxHostParams for the same reason as ListBlockersForTasks.
func (r *Repository) ListDependentsForTasks(ctx context.Context, blockerTaskIDs []string) (map[string][]string, error) {
	result := make(map[string][]string, len(blockerTaskIDs))
	if len(blockerTaskIDs) == 0 {
		return result, nil
	}
	type row struct {
		TaskID        string `db:"task_id"`
		BlockerTaskID string `db:"blocker_task_id"`
	}
	for _, chunk := range chunkTaskIDs(blockerTaskIDs) {
		query, args, err := sqlx.In(
			`SELECT task_id, blocker_task_id FROM task_blockers WHERE blocker_task_id IN (?) ORDER BY created_at, task_id`,
			chunk)
		if err != nil {
			return nil, err
		}
		query = r.ro.Rebind(query)
		var rows []row
		if err := r.ro.SelectContext(ctx, &rows, query, args...); err != nil {
			return nil, err
		}
		for _, rw := range rows {
			result[rw.BlockerTaskID] = append(result[rw.BlockerTaskID], rw.TaskID)
		}
	}
	return result, nil
}

func dependencyIntentPredicate(driver string) string {
	if dialect.IsPostgres(driver) {
		return `NULLIF(metadata,'')::jsonb #>> '{deferred_launch,start_when_unblocked}' = 'true'`
	}
	return `json_extract(NULLIF(metadata,''), '$.deferred_launch.start_when_unblocked') = 1`
}

// ListDependencyLaunchCandidates limits startup reads to active tasks with
// a saved dependency start and at least one surviving edge.
func (r *Repository) ListDependencyLaunchCandidates(ctx context.Context) ([]string, error) {
	var ids []string
	err := r.ro.SelectContext(ctx, &ids,
		`SELECT t.id FROM tasks t WHERE t.archived_at IS NULL AND t.is_ephemeral = 0
         AND EXISTS (SELECT 1 FROM task_blockers b WHERE b.task_id = t.id)
         AND `+dependencyIntentPredicate(r.ro.DriverName())+` ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, nil
}

// DeleteTaskBlockersForTask removes every dependency edge touching taskID, in
// both directions. Called when a task is deleted: task_blockers predates the
// tasks foreign key, so there is no ON DELETE CASCADE to rely on and orphaned
// edges would keep dependents blocked on a task that no longer exists.
func (r *Repository) DeleteTaskBlockersForTask(ctx context.Context, taskID string) error {
	return r.removeDependencyEdges(ctx, taskID, taskID, true)
}

// Task lifecycle state values as stored in the shared `tasks` table,
// shared by every office-repo reader of terminal task state
// (GetBlockerStatus, IsTaskInTerminalState, GetTaskTerminalStatus).
const (
	taskStateCompleted = "COMPLETED"
	taskStateFailed    = "FAILED"
	taskStateCancelled = "CANCELLED"
)

// GetBlockerStatus classifies taskID as a blocker from its persisted state.
// Archival does not change the classification. A missing row returns
// sql.ErrNoRows so callers can apply their unknown-read rule.
func (r *Repository) GetBlockerStatus(ctx context.Context, taskID string) (models.BlockerStatus, error) {
	state, err := r.taskLifecycleState(ctx, taskID)
	if err != nil {
		return models.BlockerPending, err
	}
	return blockerStatusForState(state), nil
}

// IsTaskInTerminalState reports whether taskID has a terminal lifecycle state.
func (r *Repository) IsTaskInTerminalState(ctx context.Context, taskID string) (bool, error) {
	state, err := r.taskLifecycleState(ctx, taskID)
	if err != nil {
		return false, err
	}
	return state == taskStateCompleted || state == taskStateFailed || state == taskStateCancelled, nil
}

func (r *Repository) taskLifecycleState(ctx context.Context, taskID string) (string, error) {
	var state string
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(
		`SELECT COALESCE(state, '') FROM tasks WHERE id = ?`), taskID).Scan(&state)
	if err != nil {
		return "", err
	}
	return state, nil
}

func blockerStatusForState(state string) models.BlockerStatus {
	switch state {
	case taskStateCompleted:
		return models.BlockerSatisfied
	case taskStateFailed, taskStateCancelled:
		return models.BlockerFailed
	default:
		return models.BlockerPending
	}
}

// GetTaskAssignee returns the agent currently driving a task. Resolves
// through the runner participant projection (ADR 0005 Wave F): per-task
// runner row > step's primary > "".
func (r *Repository) GetTaskAssignee(ctx context.Context, taskID string) (string, error) {
	var assignee string
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(
		`SELECT `+RunnerProjection("tasks")+` FROM tasks WHERE id = ?`), taskID).Scan(&assignee)
	if err != nil {
		return "", err
	}
	return assignee, nil
}

// GetTaskParentID returns the task's parent ID, or "" for a top-level task.
func (r *Repository) GetTaskParentID(ctx context.Context, taskID string) (string, error) {
	var parentID string
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(
		`SELECT COALESCE(parent_id, '') FROM tasks WHERE id = ?`), taskID).Scan(&parentID)
	if err != nil {
		return "", err
	}
	return parentID, nil
}

// GetTaskUpdatedAt returns the task row's last committed update time.
func (r *Repository) GetTaskUpdatedAt(ctx context.Context, taskID string) (time.Time, error) {
	var updatedAt time.Time
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(
		`SELECT updated_at FROM tasks WHERE id = ?`), taskID).Scan(&updatedAt)
	if err != nil {
		return time.Time{}, err
	}
	return updatedAt, nil
}

// GetTaskAssigneeTx is GetTaskAssignee scoped to a caller-owned transaction,
// for a caller that must read the effective runner immediately before an
// insert whose validity depends on it not having changed since an earlier,
// separate read (ParentWakeReconciler.recordReceipt, scheduler_wake_reconciler.go:
// closing the race between ListStuckParents' SELECT and this transaction's
// run insert, where a reassignment in between would otherwise queue a run
// for a runner that is no longer this parent's assignee).
func (r *Repository) GetTaskAssigneeTx(ctx context.Context, tx *sqlx.Tx, taskID string) (string, error) {
	var assignee string
	err := tx.QueryRowxContext(ctx, tx.Rebind(
		`SELECT `+RunnerProjection("tasks")+` FROM tasks WHERE id = ?`), taskID).Scan(&assignee)
	if err != nil {
		return "", err
	}
	return assignee, nil
}

// AreAllChildrenTerminal checks if all child tasks of a parent are in
// terminal state. Unlike ListStuckParents (wake_receipts.go), this counts
// every child regardless of archived_at, so an archived child stuck
// mid-flight can block it forever — that divergence is intentional on the
// reconciler's side (see ListStuckParents), not a bug here; do not add an
// archived_at filter to this query to "match" it.
func (r *Repository) AreAllChildrenTerminal(ctx context.Context, parentID string) (bool, error) {
	var nonTerminal int
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(`
		SELECT COUNT(*) FROM tasks
		WHERE parent_id = ? AND state NOT IN ('COMPLETED', 'CANCELLED')
	`), parentID).Scan(&nonTerminal)
	if err != nil {
		return false, err
	}
	return nonTerminal == 0, nil
}

// ChildState is a minimal id+state pair over a parent's child tasks.
type ChildState struct {
	TaskID string `db:"id"`
	State  string `db:"state"`
}

// ListChildStates returns id+state for every child of a parent task,
// ordered by id. Callers that wake a parent once AreAllChildrenTerminal
// reports true use this to build a wake-idempotency key that changes
// across delegation waves — a parent that fans out again after one wave
// completes gets a distinct child set (and therefore a distinct key), so
// it can be woken again instead of colliding with the permanently-unique
// {reason}:{taskID}:{agentID} key QueueRunCtx mints by default.
func (r *Repository) ListChildStates(ctx context.Context, parentID string) ([]ChildState, error) {
	var rows []ChildState
	err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(`
		SELECT id, COALESCE(state, '') AS state FROM tasks
		WHERE parent_id = ?
		ORDER BY id
	`), parentID)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []ChildState{}
	}
	return rows, nil
}

// ListWaveMembers returns id+state for the parent's wave members, ordered
// by id: direct children that are not archived, not ephemeral, and not
// automation-origin. This is the predicate
// task/repository/sqlite.ListChildCompletionRows already applies
// (andNotAutomationOrigin) — the one predicate all four
// task_children_completed producers can share (docs/specs/office/
// system-design/parent-wake-wave-identity.md, "Which children count").
// Unlike ListChildStates, this excludes ephemeral and automation-origin
// children as well as archived ones, so its result set is a subset of
// ListChildStates' for the same parent.
func (r *Repository) ListWaveMembers(ctx context.Context, parentID string) ([]ChildState, error) {
	var rows []ChildState
	err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(`
		SELECT id, COALESCE(state, '') AS state FROM tasks
		WHERE parent_id = ? AND archived_at IS NULL AND is_ephemeral = 0
		  AND COALESCE(origin, '') != 'automation_run'
		ORDER BY id
	`), parentID)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []ChildState{}
	}
	return rows, nil
}

// ChildSummary holds summary data for a completed child task.
type ChildSummary struct {
	TaskID      string `db:"id" json:"id"`
	Identifier  string `db:"identifier" json:"identifier"`
	Title       string `db:"title" json:"title"`
	State       string `db:"state" json:"state"`
	LastComment string `db:"last_comment" json:"last_comment,omitempty"`
}

// maxChildSummaries is the maximum number of child summaries returned.
const maxChildSummaries = 20

// maxCommentChars is the display limit for a last-comment summary, counted in
// Unicode code points. The query reads one code point beyond it so a caller can
// tell a body that was cut from one that happens to end exactly at the limit.
const maxCommentChars = 500

// childSummaryRow carries the per-parent live-child count alongside each row.
// The count rides on the rows rather than being a second statement so both come
// from one snapshot: a child archived between two statements would otherwise
// leave a total above the cap while the capped select already covered every
// live child.
type childSummaryRow struct {
	ChildSummary
	LiveChildCount int `db:"live_child_count"`
}

// GetChildSummaries returns summary data for a parent's live direct children,
// ordered by creation time then id, at most maxChildSummaries rows, with a flag
// reporting whether live children were left out.
//
// Membership is not filtered by state: a child that left a terminal state is
// still the parent's child and is reported with the state it now holds.
// Archived children are excluded from both the rows and the count. A parent id
// with no tasks row yields no rows, because parent_id carries no foreign key
// and child rows outlive a deleted parent.
func (r *Repository) GetChildSummaries(ctx context.Context, parentID string) ([]ChildSummary, bool, error) {
	var rows []childSummaryRow
	err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(`
		SELECT
			t.id,
			COALESCE(t.identifier, '') AS identifier,
			COALESCE(t.title, '') AS title,
			COALESCE(t.state, '') AS state,
			COALESCE((
				SELECT SUBSTR(c.body, 1, ?) FROM task_comments c
				WHERE c.task_id = t.id
				ORDER BY c.created_at DESC, c.id DESC LIMIT 1
			), '') AS last_comment,
			(
				SELECT COUNT(*) FROM tasks lc
				WHERE lc.parent_id = ? AND lc.archived_at IS NULL
			) AS live_child_count
		FROM tasks t
		WHERE t.parent_id = ?
			AND t.archived_at IS NULL
			AND EXISTS (SELECT 1 FROM tasks p WHERE p.id = ?)
		ORDER BY t.created_at ASC, t.id ASC
		LIMIT ?
	`), maxCommentChars+1, parentID, parentID, parentID, maxChildSummaries)
	if err != nil {
		return nil, false, err
	}

	summaries := make([]ChildSummary, 0, len(rows))
	for _, row := range rows {
		summaries = append(summaries, row.ChildSummary)
	}
	// No rows means nothing to truncate, including when the parent is gone.
	truncated := len(rows) > 0 && rows[0].LiveChildCount > maxChildSummaries
	return summaries, truncated, nil
}
