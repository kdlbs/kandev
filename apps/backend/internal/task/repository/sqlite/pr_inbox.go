package sqlite

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
)

// LoadPRInboxTaskState reads only eligibility fields, without hydrating session histories.
func (r *Repository) LoadPRInboxTaskState(ctx context.Context, taskIDs []string) (map[string]models.PRInboxTaskState, error) {
	result := make(map[string]models.PRInboxTaskState, len(taskIDs))
	for _, chunk := range chunkIDs(taskIDs, sqliteMaxHostParams) {
		placeholders, args := buildInPlaceholders(chunk)
		rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
			SELECT t.id, t.workspace_id, t.title, t.archived_at IS NOT NULL, t.is_ephemeral,
				 EXISTS (SELECT 1 FROM task_sessions s WHERE s.task_id = t.id AND s.state IN ('STARTING', 'RUNNING')),
				 COALESCE((SELECT CASE WHEN s.state IN ('COMPLETED', 'FAILED', 'CANCELLED') THEN '' ELSE s.id END
					FROM task_sessions s WHERE s.task_id = t.id AND s.is_primary = 1
					ORDER BY s.updated_at DESC, s.id ASC LIMIT 1), ''),
				 COALESCE((SELECT turn.id FROM task_session_turns turn
					WHERE turn.completed_at IS NOT NULL AND turn.task_session_id = (
						SELECT s.id FROM task_sessions s WHERE s.task_id = t.id AND s.is_primary = 1
						ORDER BY s.updated_at DESC, s.id ASC LIMIT 1)
					ORDER BY turn.completed_at DESC, turn.id DESC LIMIT 1), '')
			FROM tasks t WHERE t.id IN (`+placeholders+`)`), args...)
		if err != nil {
			return nil, fmt.Errorf("read PR inbox task state: %w", err)
		}
		for rows.Next() {
			var value models.PRInboxTaskState
			if err := rows.Scan(&value.TaskID, &value.WorkspaceID, &value.Title, &value.Archived, &value.Ephemeral, &value.Running, &value.FixSessionID, &value.FixSessionTurnID); err != nil {
				_ = rows.Close()
				return nil, err
			}
			result[value.TaskID] = value
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}
