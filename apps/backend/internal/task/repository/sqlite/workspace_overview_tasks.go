package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

// ListWorkspaceOverviewTasks reads the page and filtered count in one statement.
func (r *Repository) ListWorkspaceOverviewTasks(
	ctx context.Context, workspaceID, filter string, limit int, now time.Time,
) (*models.WorkspaceOverviewTasks, error) {
	hasTreeHolds, err := r.workspaceOverviewHasTreeHolds(ctx)
	if err != nil {
		return nil, err
	}

	rows := []struct {
		models.WorkspaceOverviewTask
		Reason string `db:"reason"`
		Total  int    `db:"total"`
	}{}
	query := workspaceOverviewTaskQuery(r.ro.DriverName(), filter, hasTreeHolds)
	if err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(query), workspaceID, limit); err != nil {
		return nil, err
	}

	page := &models.WorkspaceOverviewTasks{
		Kind: "tasks", Filter: filter, GeneratedAt: now,
		Tasks: make([]models.WorkspaceOverviewTask, 0, len(rows)),
	}
	if len(rows) > 0 {
		page.Total = rows[0].Total
	}
	for _, row := range rows {
		task := row.WorkspaceOverviewTask
		if row.Reason != "" {
			task.WaitReason = &row.Reason
		}
		page.Tasks = append(page.Tasks, task)
	}
	page.Truncated = page.Total > len(page.Tasks)
	return page, nil
}

func workspaceOverviewTaskQuery(driver, filter string, hasTreeHolds bool) string {
	where := ""
	switch filter {
	case "waiting":
		where = "WHERE overview.reason <> ''"
	case sidebarRunningSortField:
		where = `WHERE EXISTS (
			SELECT 1 FROM task_sessions running_session
			WHERE running_session.task_id = overview.id AND running_session.state = 'RUNNING'
		)`
	}
	return fmt.Sprintf(`
		SELECT overview.*, COUNT(*) OVER () AS total
		FROM (
			SELECT t.id, t.title, COALESCE(t.state, '') AS state, COALESCE(w.id, '') AS step_id,
				COALESCE(w.stage_type, '') AS stage_type, COALESCE(ts.state, '') AS session_state, t.updated_at,
				%s AS reason
			FROM tasks t
			LEFT JOIN workflow_steps w ON w.id = t.workflow_step_id
			%s
			WHERE t.workspace_id = ? AND `+overviewTaskVisibility+` AND %s
		) overview
		%s
		ORDER BY overview.updated_at DESC, %s DESC
		LIMIT ?
	`, workspaceOverviewReason(hasTreeHolds), overviewPrimarySessionJoin(driver),
		excludeConfigModePredicate(driver, "t.metadata"), where, dialect.ByteOrderedText(driver, "overview.id"))
}

func workspaceOverviewReason(hasTreeHolds bool) string {
	hold := `w.stage_type = 'hold'`
	if hasTreeHolds {
		hold += ` OR EXISTS (
			SELECT 1 FROM office_task_tree_hold_members m JOIN office_task_tree_holds h ON h.id = m.hold_id
			WHERE m.task_id = t.id AND h.workspace_id = t.workspace_id AND h.released_at IS NULL
		)`
	}
	return `CASE
		WHEN t.state IN (` + overviewTerminalStates + `) THEN ''
		WHEN EXISTS (SELECT 1 FROM task_sessions r WHERE r.task_id = t.id AND r.state = 'RUNNING') THEN ''
		WHEN ts.state = 'FAILED' THEN 'failed'
		WHEN ` + hold + ` THEN 'hold'
		WHEN w.stage_type = 'approval' THEN 'approval'
		WHEN t.state = 'BLOCKED' THEN 'blocked'
		WHEN ` + overviewWIPQueue + ` THEN 'wip_queue'
		WHEN ts.state = 'WAITING_FOR_INPUT' THEN 'waiting_input'
		WHEN EXISTS (SELECT 1 FROM queued_messages q WHERE q.task_id = t.id) THEN 'queued_messages'
		ELSE '' END`
}

// Office can be disabled on a database that has never initialized its tables.
func (r *Repository) workspaceOverviewHasTreeHolds(ctx context.Context) (bool, error) {
	members, err := r.relationHasColumns(ctx, "office_task_tree_hold_members", "task_id", "hold_id")
	if err != nil || !members {
		return false, err
	}
	return r.relationHasColumns(ctx, "office_task_tree_holds", "id", "workspace_id", "released_at")
}
