package sqlite

import (
	"context"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

const overviewTaskVisibility = `t.archived_at IS NULL AND t.is_ephemeral = 0` + andNotAutomationOriginT
const overviewTerminalStates = "'" + string(v1.TaskStateCompleted) + "','" + string(v1.TaskStateCancelled) + "','" + string(v1.TaskStateFailed) + "'"
const overviewWIPQueue = `t.queued_for_step_id <> '' AND t.workflow_step_id = t.queued_for_step_id AND t.wip_admitted = 0`

func overviewPrimarySessionJoin(driver string) string {
	return fmt.Sprintf(`
		LEFT JOIN task_sessions ts ON ts.id = (
			SELECT primary_session.id
			FROM task_sessions primary_session
			WHERE primary_session.task_id = t.id
			  AND primary_session.is_primary = 1
			ORDER BY primary_session.started_at DESC, %s DESC
			LIMIT 1
		)
	`, dialect.ByteOrderedText(driver, "primary_session.id"))
}

// CountWorkspaceRunningTasks counts visible tasks with at least one running
// session, once per task, for each requested workspace.
func (r *Repository) CountWorkspaceRunningTasks(ctx context.Context, workspaceIDs []string) (map[string]int, error) {
	counts := make(map[string]int)
	if len(workspaceIDs) == 0 {
		return counts, nil
	}

	placeholders, args := buildInPlaceholders(workspaceIDs)
	args = append(args, string(models.TaskSessionStateRunning))

	query := fmt.Sprintf(`
		SELECT t.workspace_id, COUNT(t.id)
		FROM tasks t
		WHERE t.workspace_id IN (%s)
		  AND `+overviewTaskVisibility+`
		  AND EXISTS (
			SELECT 1 FROM task_sessions running_session
			WHERE running_session.task_id = t.id
			  AND running_session.state = ?
		  )
		GROUP BY t.workspace_id
	`, placeholders)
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

// CountWorkspaceWaitingTasks counts input waits and WIP queue entries from recorded task state.
func (r *Repository) CountWorkspaceWaitingTasks(ctx context.Context, workspaceIDs []string) (map[string]models.WorkspaceWaitingCounts, error) {
	counts := make(map[string]models.WorkspaceWaitingCounts)
	if len(workspaceIDs) == 0 {
		return counts, nil
	}

	placeholders, args := buildInPlaceholders(workspaceIDs)
	args = append([]any{string(models.TaskSessionStateWaitingForInput)}, args...)

	query := fmt.Sprintf(`
		SELECT t.workspace_id,
			COUNT(CASE WHEN ts.state = ? THEN 1 END),
			COUNT(CASE WHEN `+overviewWIPQueue+` AND %s THEN 1 END)
		FROM tasks t
		%s
		WHERE t.workspace_id IN (%s)
		  AND `+overviewTaskVisibility+`
		  AND t.state NOT IN (`+overviewTerminalStates+`)
		GROUP BY t.workspace_id
	`, excludeConfigModePredicate(r.ro.DriverName(), "t.metadata"), overviewPrimarySessionJoin(r.ro.DriverName()), placeholders)
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var workspaceID string
		var count models.WorkspaceWaitingCounts
		if err := rows.Scan(&workspaceID, &count.Input, &count.WIP); err != nil {
			return nil, err
		}
		counts[workspaceID] = count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return counts, nil
}
