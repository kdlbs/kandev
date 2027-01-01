package sqlite

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
)

// ListOpenWorkspaceRecoveryBlocks returns the current open recovery blocks in
// one workspace, matching the task chat card's session projection. It retains
// blocks for archived tasks and terminal sessions. Results use a stable
// creation-time and block-ID cursor, and hasMore reports a row beyond limit.
func (r *Repository) ListOpenWorkspaceRecoveryBlocks(
	ctx context.Context,
	options models.ListWorkspaceRecoveryBlocksOptions,
) (blocks []models.WorkspaceRecoveryBlockSummary, hasMore bool, err error) {
	if options.Limit < 1 {
		return nil, false, fmt.Errorf("ListOpenWorkspaceRecoveryBlocks: limit must be >= 1, got %d", options.Limit)
	}
	if (options.CursorBlockID == "") != options.CursorCreatedAt.IsZero() {
		return nil, false, fmt.Errorf("ListOpenWorkspaceRecoveryBlocks: cursor time and block ID must be set together")
	}
	query := `
		SELECT b.id, b.session_id, ts.state, ts.task_id, t.title, b.reason,
		       b.consumer_reference, b.created_at, b.updated_at
		FROM session_recovery_blocks b
		JOIN task_sessions ts ON ts.id = b.session_id
		JOIN tasks t ON t.id = ts.task_id
		WHERE t.workspace_id = ?
		  AND b.state = ?
		  AND b.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)
		  AND b.expected_generation >= 1
		  AND b.expected_generation = (
			SELECT MAX(g.generation)
			FROM harness_session_generations g
			WHERE g.session_id = b.session_id AND g.incarnation_id = b.incarnation_id
		  )
	`
	args := []interface{}{options.WorkspaceID, models.RecoveryBlockOpen}
	if options.ExcludeArchivedTasks {
		query += " AND t.archived_at IS NULL"
	}
	if len(options.BlockIDs) > 0 {
		placeholders, ids := buildInPlaceholders(options.BlockIDs)
		query += " AND b.id IN (" + placeholders + ")"
		args = append(args, ids...)
	}
	if options.CursorBlockID != "" {
		query += `
		  AND (b.created_at > ? OR (b.created_at = ? AND b.id > ?))`
		args = append(args, options.CursorCreatedAt, options.CursorCreatedAt, options.CursorBlockID)
	}
	query += `
		ORDER BY b.created_at ASC, b.id ASC
		LIMIT ?`
	args = append(args, options.Limit+1)
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rows.Close() }()
	blocks = make([]models.WorkspaceRecoveryBlockSummary, 0)
	for rows.Next() {
		var block models.WorkspaceRecoveryBlockSummary
		if err := rows.Scan(&block.BlockID, &block.SessionID, &block.SessionState, &block.TaskID,
			&block.TaskTitle, &block.Reason, &block.ConsumerReference, &block.CreatedAt, &block.UpdatedAt); err != nil {
			return nil, false, err
		}
		blocks = append(blocks, block)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(blocks) > options.Limit {
		return blocks[:options.Limit], true, nil
	}
	return blocks, false, nil
}
