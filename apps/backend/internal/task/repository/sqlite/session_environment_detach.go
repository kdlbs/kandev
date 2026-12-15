package sqlite

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// DetachTaskSessionsFromEnvironment clears the environment binding of every
// session that references environmentID, so the next launch of those sessions
// creates a new environment instead of resolving a deleted one. It returns the
// IDs of the detached sessions in ascending order.
func (r *Repository) DetachTaskSessionsFromEnvironment(ctx context.Context, environmentID string) ([]string, error) {
	var sessionIDs []string
	err := r.db.SelectContext(ctx, &sessionIDs, r.db.Rebind(`
		UPDATE task_sessions
		SET task_environment_id = '', workspace_path = '', updated_at = ?
		WHERE task_environment_id = ?
		RETURNING id`), time.Now().UTC(), environmentID)
	if err != nil {
		return nil, fmt.Errorf("detach task sessions from environment: %w", err)
	}
	sort.Strings(sessionIDs)
	return sessionIDs, nil
}
