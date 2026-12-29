package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/usagecorrection"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/steptelemetry"
	"github.com/kandev/kandev/internal/task/stepusage"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// workflowUsageBatch is the number of tasks whose evidence is read at once.
const workflowUsageBatch = 200

// StepUsageSource opens the task repository's evidence reader on a snapshot.
type StepUsageSource func(ctx context.Context, tx *sqlx.Tx, workspaceID string, now time.Time) (
	func(ctx context.Context, taskIDs []string) (map[string]*stepusage.Evidence, error), error)

// SetStepUsageSource wires the reader behind workflow statistics.
func (r *Repository) SetStepUsageSource(source StepUsageSource) {
	r.stepUsage = source
}

type workflowUsageTask struct {
	stepusage.TaskInfo
	inRepository bool
}

// GetWorkflowUsage folds every selected task's report in one read snapshot.
func (r *Repository) GetWorkflowUsage(
	ctx context.Context, query models.WorkflowUsageQuery,
) (result *models.WorkflowUsage, err error) {
	if r.stepUsage == nil {
		return nil, errors.New("step usage source is not configured")
	}
	parentCtx := ctx
	operationCtx, release, err := r.beginAnalyticsOperation(parentCtx)
	if err != nil {
		return nil, err
	}
	defer func() {
		err = normalizeAnalyticsOperationError(parentCtx, operationCtx, err)
		release()
	}()
	ctx = rowContext(r.ro.DriverName(), operationCtx)

	tx, err := r.ro.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin workflow usage snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	publication, err := r.workflowUsagePublication(ctx, tx, query.WorkspaceID)
	if err != nil {
		return nil, err
	}
	tasks, err := selectWorkflowUsageTasks(ctx, tx, query, publication)
	if err != nil {
		return nil, err
	}
	aggregate, unreconciled, err := r.foldWorkflowUsage(operationCtx, tx, query, tasks, publication)
	if err != nil {
		return nil, err
	}
	result = &models.WorkflowUsage{AsOf: query.Now, Aggregate: aggregate, UnreconciledTasks: unreconciled}
	if result.ExcludedCompleted, err = countUndatedCompletions(ctx, tx, query); err != nil {
		return nil, err
	}
	if result.Repositories, err = workflowUsageRepositories(ctx, tx, query.WorkspaceID); err != nil {
		return nil, err
	}
	return result, nil
}

// rowContext is the context rows are read with. go-sqlite3 hands every row
// across goroutines while its context can be cancelled, which doubles this
// read, so SQLite reads are detached and the budget is checked between batches.
// PostgreSQL keeps cancellation so a blocked query releases its connection.
func rowContext(driver string, ctx context.Context) context.Context {
	if dialect.IsPostgres(driver) {
		return ctx
	}
	return context.WithoutCancel(ctx)
}

// foldWorkflowUsage also counts the tasks left out because their breakdown does
// not reconcile with their accepted usage.
func (r *Repository) foldWorkflowUsage(
	ctx context.Context, tx *sqlx.Tx, query models.WorkflowUsageQuery, tasks []workflowUsageTask, publication workflowUsagePublication,
) (stepusage.Aggregate, int, error) {
	aggregator := stepusage.NewAggregator(query.Scope)
	rowCtx := rowContext(tx.DriverName(), ctx)
	unreconciled := 0
	read, err := r.stepUsage(rowCtx, tx, query.WorkspaceID, query.Now)
	if err != nil {
		return stepusage.Aggregate{}, 0, err
	}
	for start := 0; start < len(tasks); start += workflowUsageBatch {
		batch := tasks[start:min(start+workflowUsageBatch, len(tasks))]
		ids := make([]string, len(batch))
		for i, task := range batch {
			ids[i] = task.ID
		}
		if err := ctx.Err(); err != nil {
			return stepusage.Aggregate{}, 0, err
		}
		evidence, err := read(rowCtx, ids)
		if err != nil {
			return stepusage.Aggregate{}, 0, err
		}
		if err := publication.selectBatch(rowCtx, tx, ids, evidence, query.Scope.Window); err != nil {
			return stepusage.Aggregate{}, 0, err
		}
		unreconciled += foldWorkflowUsageBatch(aggregator, batch, evidence)
	}
	return aggregator.Result(), unreconciled, nil
}

func foldWorkflowUsageBatch(
	aggregator *stepusage.Aggregator, batch []workflowUsageTask, evidence map[string]*stepusage.Evidence,
) (unreconciled int) {
	for _, task := range batch {
		found := evidence[task.ID]
		switch {
		case found == nil:
		case !task.inRepository:
			aggregator.Options(found)
		default:
			// Add fails only on reconciliation and changes nothing when it does.
			if err := aggregator.Add(task.TaskInfo, found); err != nil {
				steptelemetry.RecordStepUsageMismatch(logger.Default(), "workspace",
					fmt.Errorf("task %s: %w", task.ID, err))
				unreconciled++
			}
		}
	}
	return unreconciled
}

// selectWorkflowUsageTasks returns the workspace tasks with usage, a transition
// or a closure in range, or an agent interval that overlaps it. The calculator
// decides what each one contributes.
func selectWorkflowUsageTasks(
	ctx context.Context, tx *sqlx.Tx, query models.WorkflowUsageQuery, publication workflowUsagePublication,
) ([]workflowUsageTask, error) {
	corrected, err := correctedTaskIDs(ctx, tx, query.WorkspaceID)
	if err != nil {
		return nil, err
	}
	statement, args, err := workflowUsageSelection(tx.DriverName(), query, corrected, publication)
	if err != nil {
		return nil, fmt.Errorf("build workflow usage selection: %w", err)
	}
	rows, err := tx.QueryContext(ctx, tx.Rebind(statement), args...)
	if err != nil {
		return nil, fmt.Errorf("select workflow usage tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var tasks []workflowUsageTask
	for rows.Next() {
		var task workflowUsageTask
		var inRepository int
		if err := rows.Scan(&task.ID, &task.Title, &inRepository); err != nil {
			return nil, fmt.Errorf("scan workflow usage task: %w", err)
		}
		task.inRepository = inRepository == 1
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

// workflowUsageSelection builds the query for the tasks a report reads.
func workflowUsageSelection(
	driver string, query models.WorkflowUsageQuery, corrected []string, publications ...workflowUsagePublication,
) (string, []any, error) {
	var start *time.Time
	if !query.Scope.Window.From.IsZero() {
		start = &query.Scope.Window.From
	}
	startArg := rangeStartArg(start)
	args := []any{query.RepositoryID, query.RepositoryID, query.WorkspaceID}
	// Each activity table contributes one indexed existence probe.
	probes := make([]string, 0, 9)
	for _, source := range [][2]string{
		{"task_session_turns", "started_at"},
		{"task_session_turns", "completed_at"},
		{"task_session_subagents", "settled_at"},
		{"task_usage_events", "occurred_at"},
		{"task_step_transitions", "occurred_at"},
		{"task_closure_events", "occurred_at"},
		{"task_deleted_session_intervals", "started_at"},
		{"task_deleted_session_intervals", "ended_at"},
	} {
		probes = append(probes, fmt.Sprintf("EXISTS (SELECT 1 FROM %s x WHERE x.task_id = t.id AND %s)",
			source[0], rangeStartPredicate(driver, "x."+source[1])))
		args = append(args, startArg, startArg)
	}
	// An open turn can still be running, however long ago it started.
	probes = append(probes, "EXISTS (SELECT 1 FROM task_session_turns x WHERE x.task_id = t.id AND x.completed_at IS NULL)")
	if len(corrected) > 0 {
		probes = append(probes, "t.id IN (?)")
		args = append(args, corrected)
	}
	if len(publications) > 0 && publications[0].generation != "" {
		p := publications[0]
		probe := `EXISTS (SELECT 1 FROM usage_canonical_facts f JOIN usage_projection_applied a
			ON a.scope_id=f.scope_id AND a.generation=f.generation AND a.work_key=f.work_key AND a.build_id=f.build_id
			WHERE f.scope_id=? AND f.generation=? AND f.task_id=t.id`
		args = append(args, p.scope, p.generation)
		if start != nil {
			probe += ` AND (f.coverage_start>=? OR f.coverage_end>?)`
			args = append(args, *start, *start)
		}
		probes = append(probes, probe+")")
	}
	return sqlx.In(`
		SELECT t.id, t.title, CASE WHEN ? = '' OR EXISTS (
			SELECT 1 FROM task_repositories tr WHERE tr.task_id = t.id AND tr.repository_id = ?
		) THEN 1 ELSE 0 END
		FROM tasks t
		WHERE t.workspace_id = ? AND t.is_ephemeral = 0`+andNotAutomationOriginT+`
			AND (`+strings.Join(probes, " OR ")+`)
		ORDER BY t.id`, args...)
}

// correctedTaskIDs lists tasks in the workspace whose usage an active correction
// touches. A correction can add usage to a task with no other activity in range.
// Rows from before workspace_id was recorded carry an empty value and are read
// for every workspace, since their owner cannot be recovered here.
func correctedTaskIDs(ctx context.Context, tx *sqlx.Tx, workspaceID string) ([]string, error) {
	var payloads []string
	err := tx.SelectContext(ctx, &payloads, tx.Rebind(
		`SELECT payload FROM task_usage_corrections WHERE undone_at IS NULL AND (workspace_id = ? OR workspace_id = '')`),
		workspaceID)
	if err != nil {
		return nil, fmt.Errorf("read corrected tasks: %w", err)
	}
	seen := map[string]bool{}
	var ids []string
	for _, payload := range payloads {
		var entries []usagecorrection.Entry
		if err := json.Unmarshal([]byte(payload), &entries); err != nil {
			steptelemetry.RecordStepUsageMismatch(logger.Default(), "correction",
				fmt.Errorf("unreadable correction payload: %w", err))
			continue
		}
		for _, entry := range entries {
			for _, id := range []string{entry.TaskID, entry.SourceTaskID} {
				if id != "" && !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
	}
	return ids, nil
}

func countUndatedCompletions(ctx context.Context, tx *sqlx.Tx, query models.WorkflowUsageQuery) (int, error) {
	var count int
	err := tx.GetContext(ctx, &count, tx.Rebind(`
		SELECT COUNT(*) FROM tasks t
		WHERE t.workspace_id = ? AND t.is_ephemeral = 0`+andNotAutomationOriginT+` AND t.state = ?
			AND (? = '' OR t.workflow_id = ?)
			AND (? = '' OR EXISTS (
				SELECT 1 FROM task_repositories tr WHERE tr.task_id = t.id AND tr.repository_id = ?))
			AND NOT EXISTS (
				SELECT 1 FROM task_closure_events c WHERE c.task_id = t.id AND c.kind = 'completed')`),
		query.WorkspaceID, v1.TaskStateCompleted, query.Scope.WorkflowID, query.Scope.WorkflowID,
		query.RepositoryID, query.RepositoryID)
	if err != nil {
		return 0, fmt.Errorf("count undated completions: %w", err)
	}
	return count, nil
}

func workflowUsageRepositories(ctx context.Context, tx *sqlx.Tx, workspaceID string) ([]models.NamedOption, error) {
	rows, err := tx.QueryContext(ctx, tx.Rebind(`
		SELECT r.id, r.name FROM repositories r
		WHERE r.workspace_id = ? AND (r.deleted_at IS NULL OR EXISTS (
			SELECT 1 FROM task_repositories tr WHERE tr.repository_id = r.id))
		ORDER BY r.name, r.id`), workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list workflow usage repositories: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []models.NamedOption
	for rows.Next() {
		var option models.NamedOption
		if err := rows.Scan(&option.ID, &option.Name); err != nil {
			return nil, fmt.Errorf("scan workflow usage repository: %w", err)
		}
		out = append(out, option)
	}
	return out, rows.Err()
}
