package sqlite

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// CountWorkspaceWaitingInput counts tasks whose selected primary session waits for input.
func (r *Repository) CountWorkspaceWaitingInput(ctx context.Context, workspaceIDs []string) (map[string]int, error) {
	counts := make(map[string]int)
	if len(workspaceIDs) == 0 {
		return counts, nil
	}

	placeholders, args := buildInPlaceholders(workspaceIDs)
	args = append(args,
		string(v1.TaskStateCompleted),
		string(v1.TaskStateCancelled),
		string(v1.TaskStateFailed),
		string(models.TaskSessionStateWaitingForInput),
	)

	query := fmt.Sprintf(`
		SELECT t.workspace_id, COUNT(*)
		FROM tasks t
		JOIN task_sessions ts ON ts.id = (
			SELECT primary_session.id
			FROM task_sessions primary_session
			WHERE primary_session.task_id = t.id
			  AND primary_session.is_primary = 1
			ORDER BY primary_session.started_at DESC, %s DESC
			LIMIT 1
		)
		WHERE t.workspace_id IN (%s)
		  AND t.archived_at IS NULL
		  AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
		  AND t.state NOT IN (?, ?, ?)
		  AND ts.state = ?
		GROUP BY t.workspace_id
	`, dialect.ByteOrderedText(r.ro.DriverName(), "primary_session.id"), placeholders)
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var workspaceID string
		var count int
		if err := rows.Scan(&workspaceID, &count); err != nil {
			return nil, err
		}
		counts[workspaceID] = count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return counts, nil
}
