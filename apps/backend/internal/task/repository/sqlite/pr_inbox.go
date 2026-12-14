package sqlite

import (
	"context"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// LoadPRInboxTaskState reads only eligibility fields, without hydrating session histories.
func (r *Repository) LoadPRInboxTaskState(ctx context.Context, taskIDs []string) (map[string]models.PRInboxTaskState, error) {
	result := make(map[string]models.PRInboxTaskState, len(taskIDs))
	for _, chunk := range chunkIDs(taskIDs, sqliteMaxHostParams) {
		placeholders, args := buildInPlaceholders(chunk)
		rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
			SELECT t.id, t.workspace_id, t.title, t.archived_at IS NOT NULL, t.is_ephemeral,
			 EXISTS (SELECT 1 FROM task_sessions s WHERE s.task_id = t.id AND s.state IN ('STARTING', 'RUNNING'))
			FROM tasks t WHERE t.id IN (`+placeholders+`)`), args...)
		if err != nil {
			return nil, fmt.Errorf("read PR inbox task state: %w", err)
		}
		for rows.Next() {
			var value models.PRInboxTaskState
			if err := rows.Scan(&value.TaskID, &value.WorkspaceID, &value.Title, &value.Archived, &value.Ephemeral, &value.Running); err != nil {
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
