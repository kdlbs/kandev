package sqlite

import (
	"context"
	"fmt"
	"time"
)

// DetachTaskSessionsFromEnvironment clears the environment binding of every
// session that references environmentID, so the next launch of those sessions
// creates a new environment instead of resolving a deleted one.
func (r *Repository) DetachTaskSessionsFromEnvironment(ctx context.Context, environmentID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions
		SET task_environment_id = '', workspace_path = '', updated_at = ?
		WHERE task_environment_id = ?`), time.Now().UTC(), environmentID)
	if err != nil {
		return fmt.Errorf("detach task sessions from environment: %w", err)
	}
	return nil
}
