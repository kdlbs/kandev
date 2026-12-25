package sqlite

import (
	"context"
	"time"
)

// ClaimTaskCreationRollback reports whether a failed creation may still delete
// its task. A task that has moved belongs to the destination. Advancing the
// task's generation also invalidates every move prepared before the claim.
func (r *Repository) ClaimTaskCreationRollback(ctx context.Context, taskID, workspaceID string) (bool, error) {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(
		`UPDATE tasks SET updated_at = ? WHERE id = ? AND workspace_id = ?`), time.Now().UTC(), taskID, workspaceID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}
