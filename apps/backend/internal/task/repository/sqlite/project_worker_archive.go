package sqlite

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// ArchiveAgentProjectWorkerIfCurrent atomically stamps a project worker leaf as
// archived only while it still matches empty workflow, workspace, project,
// direct parent, accepted handoff, generation and cleanup epoch, and has no
// descendants. It shares the archive queue purge with the normal archive path.
func (r *Repository) ArchiveAgentProjectWorkerIfCurrent(
	ctx context.Context,
	id, cascadeID, workspaceID, projectID, parentID, reportID string,
	generation, cleanupEpoch int64,
) (bool, error) {
	if slices.Contains([]string{id, workspaceID, projectID, parentID, reportID}, "") || generation <= 0 || cleanupEpoch < 0 {
		return false, errors.New("project worker archive guard is incomplete")
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{id}); err != nil {
		return false, err
	}
	if err := r.lockTaskStepForWrite(ctx, tx, id); err != nil {
		return false, err
	}
	recordClosure, err := r.trackTaskClosureTx(ctx, tx, id)
	if err != nil {
		return false, err
	}
	now := time.Now().UTC()
	query := r.db.Rebind(`
		UPDATE tasks AS t
		SET archived_at = ?, archived_by_cascade_id = ?, updated_at = ?
		WHERE t.id = ? AND t.archived_at IS NULL
			AND COALESCE(t.workflow_id, '') = ''
			AND COALESCE(t.workflow_step_id, '') = ''
			AND COALESCE(t.project_id, '') = ''
			AND t.workspace_id = ?
			AND t.agent_project_id = ?
			AND COALESCE(t.parent_id, '') = ?
			AND t.agent_project_tier IN ('economy', 'frontier')
			AND NOT EXISTS (SELECT 1 FROM tasks c WHERE c.parent_id = t.id)
			AND EXISTS (
				SELECT 1 FROM tasks p
				JOIN agent_projects ap ON ap.id = p.agent_project_id
				WHERE p.id = ? AND p.workspace_id = t.workspace_id
					AND p.agent_project_id = t.agent_project_id
					AND p.agent_project_tier = 'coordinator' AND COALESCE(p.parent_id, '') = ''
					AND p.archived_at IS NULL AND ap.main_task_id = p.id
					AND ap.workspace_id = p.workspace_id AND ap.archived_at IS NULL
			)
			AND EXISTS (
				SELECT 1 FROM project_worker_reviews r
				WHERE r.worker_task_id = t.id AND r.project_id = t.agent_project_id
					AND r.generation = ? AND r.latest_report_id = ?
					AND r.cleanup_epoch = ? AND r.auto_archive = TRUE
					AND r.state IN ('archive_pending', 'archive_blocked')
			)
			AND EXISTS (
				SELECT 1 FROM project_worker_handoffs h
				WHERE h.report_id = ? AND h.project_id = t.agent_project_id
					AND h.worker_task_id = t.id AND h.generation = ?
					AND h.archive_state IN ('pending', 'blocked')
			)
	`)
	result, err := tx.ExecContext(ctx, query, now, cascadeID, now, id, workspaceID, projectID, parentID,
		parentID, generation, reportID, cleanupEpoch, reportID, generation)
	if err != nil {
		return false, fmt.Errorf("archive project worker leaf: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if rows == 0 {
		return false, tx.Commit()
	}
	if err := recordClosure(); err != nil {
		return false, err
	}
	sessions, err := r.taskQueueSessionsInTx(ctx, tx, id)
	if err != nil {
		return false, err
	}
	if err := r.purgeTaskQueueInTx(ctx, tx, id, sessions, false); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	r.notifyTaskQueuePurged(ctx, id)
	return true, nil
}
