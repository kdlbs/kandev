package sqlite

import (
	"context"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/db/dialect"
)

type ListTasksFilteredResult struct {
	Tasks      []*TaskRow
	NextCursor string // empty when this is the final page
	NextID     string // tail row id; pair with NextCursor
}

// ListTasksFiltered returns a single page of non-archived, non-ephemeral
// tasks for a workspace, optionally filtered by status / priority /
// assignee / project, sorted by an allow-listed column, with keyset
// pagination over (sort_value, id) (Stream E of office optimization).
//
// SQL safety: status / priority / cursor values are bound as ? parameters;
// the only interpolated value is the sort column expression, sourced
// from taskListSortColumns (allow-list).
func (r *Repository) ListTasksFiltered(
	ctx context.Context, workspaceID string, opts ListTasksOptions,
) (*ListTasksFilteredResult, error) {
	resolved, err := resolveListTasksOptions(opts, r.ro.DriverName())
	if err != nil {
		return nil, err
	}
	sysPh, sysArgs := systemTasksPlaceholders()
	args := []interface{}{}
	args = append(args, sysArgs...) // for the IS_SYSTEM projection
	whereParts, whereArgs := buildTaskWhereClause(workspaceID, opts, resolved)
	args = append(args, whereArgs...)
	if !opts.IncludeSystem && len(sysArgs) > 0 {
		whereParts = append(whereParts, "COALESCE(w.workflow_template_id,'') NOT IN ("+sysPh+")")
		args = append(args, sysArgs...)
	}
	args = append(args, resolved.limit+1) // fetch one extra to detect "has next"

	query := `SELECT t.id,
	                 COALESCE(t.workspace_id, '') AS workspace_id,
	                 COALESCE(t.identifier, '') AS identifier,
	                 COALESCE(t.title, '') AS title,
	                 COALESCE(t.description, '') AS description,
	                 COALESCE(t.state, '') AS status,
	                 COALESCE(t.priority, 'medium') AS priority,
	                 COALESCE(t.parent_id, '') AS parent_id,
	                 COALESCE(t.project_id, '') AS project_id,
	                 ` + RunnerProjection("t") + ` AS assignee_agent_profile_id,
	                 COALESCE(t.labels, '[]') AS labels,
	                 t.created_at,
	                 t.updated_at,
	                 ` + fmt.Sprintf(systemTasksProjection, sysPh) + `
	          FROM tasks t
	          ` + systemTasksJoin + `
	          WHERE ` + strings.Join(whereParts, " AND ") + `
	          ORDER BY ` + resolved.sortCol + ` ` + resolved.dir + `, t.id ` + resolved.dir + `
	          LIMIT ?`

	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, fmt.Errorf("list tasks filtered: %w", err)
	}
	defer func() { _ = rows.Close() }()
	tasks, err := scanSearchResults(rows)
	if err != nil {
		return nil, err
	}

	out := &ListTasksFilteredResult{Tasks: tasks}
	if len(tasks) > resolved.limit {
		out.Tasks = tasks[:resolved.limit]
		tail := out.Tasks[len(out.Tasks)-1]
		out.NextCursor = cursorValueForTask(tail, resolved.sortField)
		out.NextID = tail.ID
	}
	return out, nil
}

// resolvedListTasksOptions captures the validated, defaulted form of
// ListTasksOptions used by buildTaskWhereClause and the SQL builder.
type resolvedListTasksOptions struct {
	limit     int
	sortField TaskListSortField
	sortCol   string
	cursorCol string
	dir       string
}

func resolveListTasksOptions(opts ListTasksOptions, driver string) (resolvedListTasksOptions, error) {
	limit := opts.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	sortField := opts.SortField
	if sortField == "" {
		sortField = TaskSortUpdatedAt
	}
	sortCol, ok := taskListSortColumns[sortField]
	if !ok {
		return resolvedListTasksOptions{}, fmt.Errorf("invalid sort field: %s", sortField)
	}
	cursorCol := "?"
	if sortField == TaskSortUpdatedAt || sortField == TaskSortCreatedAt {
		sortCol = dialect.NormalizedMicrosecond(driver, sortCol)
		// Use the same canonical microsecond key for the bound cursor. The
		// SQLite expression repeats its input internally, so bind the value
		// once in a subquery and reference that alias instead of expanding
		// one placeholder per expression occurrence.
		if dialect.IsPostgres(driver) {
			cursorCol = "CAST(? AS timestamp)"
		} else {
			cursorCol = fmt.Sprintf(
				"(SELECT %s FROM (SELECT ? AS cursor_value) AS cursor_bind)",
				dialect.NormalizedMicrosecond(driver, "cursor_value"),
			)
		}
	}
	dir := "DESC"
	if !opts.SortDesc {
		dir = "ASC"
	}
	return resolvedListTasksOptions{
		limit:     limit,
		sortField: sortField,
		sortCol:   sortCol,
		cursorCol: cursorCol,
		dir:       dir,
	}, nil
}

func buildTaskWhereClause(
	workspaceID string, opts ListTasksOptions, resolved resolvedListTasksOptions,
) ([]string, []interface{}) {
	args := []interface{}{workspaceID}
	parts := []string{
		"t.workspace_id = ?",
		"t.archived_at IS NULL",
		"t.is_ephemeral = 0",
		notAutomationOriginT,
	}
	if len(opts.Status) > 0 {
		ph, vals := bindList(opts.Status)
		parts = append(parts, "t.state IN ("+ph+")")
		args = append(args, vals...)
	}
	if len(opts.Priority) > 0 {
		ph, vals := bindList(opts.Priority)
		parts = append(parts, "t.priority IN ("+ph+")")
		args = append(args, vals...)
	}
	if opts.AssigneeID != "" {
		parts = append(parts, RunnerProjection("t")+" = ?")
		args = append(args, opts.AssigneeID)
	}
	if opts.ProjectID != "" {
		parts = append(parts, "COALESCE(t.project_id,'') = ?")
		args = append(args, opts.ProjectID)
	}
	if opts.CursorValue != "" {
		// Keyset pagination: (sort_value, id) < (cursor_value, cursor_id)
		// for descending order, > for ascending. Equality on the sort
		// column tie-breaks by id so the cursor remains unique.
		op := "<"
		if resolved.dir == "ASC" {
			op = ">"
		}
		parts = append(parts, fmt.Sprintf(
			"(%s %s %s OR (%s = %s AND t.id %s ?))",
			resolved.sortCol, op, resolved.cursorCol,
			resolved.sortCol, resolved.cursorCol, op,
		))
		args = append(args, opts.CursorValue, opts.CursorValue, opts.CursorID)
	}
	return parts, args
}

// bindList returns "?,?,?" placeholders and the values cast to []interface{}
// for splatting into SelectContext args.
func bindList(vals []string) (string, []interface{}) {
	ph := make([]string, len(vals))
	args := make([]interface{}, len(vals))
	for i, v := range vals {
		ph[i] = "?"
		args[i] = v
	}
	return strings.Join(ph, ","), args
}

// cursorValueForTask extracts the sort-column value from a task row for
// the given sort field, used as the keyset cursor for pagination.
func cursorValueForTask(t *TaskRow, sortField TaskListSortField) string {
	switch sortField {
	case TaskSortCreatedAt:
		return t.CreatedAt
	case TaskSortPriority:
		return t.Priority
	default:
		return t.UpdatedAt
	}
}
