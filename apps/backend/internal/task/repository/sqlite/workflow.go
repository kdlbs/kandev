package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/steptelemetry"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// AddTaskToWorkflow adds a task to a workflow with placement. Wrapped in a
// transaction (it previously ran as a bare ExecContext) so the ledger row
// commits atomically with the UPDATE.
func (r *Repository) AddTaskToWorkflow(ctx context.Context, taskID, workflowID, workflowStepID string, position int) error {
	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{taskID}); err != nil {
		return err
	}
	if err := r.lockWorkflowStepsForAdmission(ctx, tx, workflowStepID, ""); err != nil {
		return err
	}
	fromWorkflowID, fromStepID, found, err := r.readTaskStepInTx(ctx, tx, taskID)
	if err != nil {
		return err
	}
	if !found {
		return tx.Commit()
	}
	current, err := r.readTaskCompletionMoveSourceTx(ctx, tx, taskID, fromWorkflowID, fromStepID)
	if err != nil {
		return err
	}
	candidate := models.Task{
		ID: taskID, State: current.State, WorkflowID: workflowID, WorkflowStepID: workflowStepID, WIPAdmitted: true,
	}
	if err := r.guardTaskCompletionTransitionTx(ctx, tx, &current, &candidate); err != nil {
		return err
	}

	updatedAt := time.Now().UTC()
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET workflow_id = ?, workflow_step_id = ?, position = ?, wip_admitted = 1, queued_for_step_id = '', queued_at = NULL, updated_at = ? WHERE id = ?
	`), workflowID, workflowStepID, position, updatedAt, taskID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	// A nonexistent taskID matches no row: a benign no-op, matching the bare
	// ExecContext this function used before the ledger was added. Skipping
	// recordStepTransition here also matters beyond the no-op case — without
	// it, fromWorkflowStepID="" (from readTaskStepInTx's not-found result)
	// paired with a non-empty toWorkflowStepID would bypass the same-value
	// no-op guard in recordStepTransition and attempt an INSERT whose task_id
	// violates the ledger's FK to tasks, turning a harmless no-op into a
	// transaction-failing error. Matches RemoveTaskFromWorkflow's guard.
	if rows == 0 {
		return tx.Commit()
	}

	transitionID, err := r.recordStepTransition(ctx, tx, stepTransitionInput{
		taskID:             taskID,
		fromWorkflowID:     fromWorkflowID,
		fromWorkflowStepID: fromStepID,
		toWorkflowID:       workflowID,
		toWorkflowStepID:   workflowStepID,
		occurredAt:         updatedAt,
	})
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	r.dispatchStepEntry(ctx, taskID, workflowID, workflowStepID, formatEntryID(transitionID), 0)
	return nil
}

// RemoveTaskFromWorkflow removes a task from a workflow. Wrapped in a
// transaction (it previously ran as a bare ExecContext) so the ledger row
// commits atomically with the UPDATE.
func (r *Repository) RemoveTaskFromWorkflow(ctx context.Context, taskID, workflowID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	fromWorkflowID, fromStepID, _, err := r.readTaskStepInTx(ctx, tx, taskID)
	if err != nil {
		return err
	}

	updatedAt := time.Now().UTC()
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET workflow_id = '', workflow_step_id = '', position = 0, wip_admitted = 1, queued_for_step_id = '', queued_at = NULL, updated_at = ? WHERE id = ? AND workflow_id = ?
	`), updatedAt, taskID, workflowID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return tx.Commit()
	}

	detachCtx := steptelemetry.WithAttribution(ctx, detachAttribution(ctx))
	if _, err := r.recordStepTransition(detachCtx, tx, stepTransitionInput{
		taskID:             taskID,
		fromWorkflowID:     fromWorkflowID,
		fromWorkflowStepID: fromStepID,
		occurredAt:         updatedAt,
	}); err != nil {
		return err
	}

	return tx.Commit()
}

// Workflow operations

// CreateWorkflow creates a new workflow
func (r *Repository) CreateWorkflow(ctx context.Context, workflow *models.Workflow) error {
	r.prepareWorkflow(workflow)
	workflow.CreatedByUserID = workflowCreator(ctx)
	return r.insertWorkflow(ctx, r.db, workflow)
}

func (r *Repository) CreateWorkflowIfWorkspaceUnchanged(ctx context.Context, workflow *models.Workflow, expected time.Time) error {
	r.prepareWorkflow(workflow)
	workflow.CreatedByUserID = workflowCreator(ctx)
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO workflows (
			created_by_user_id, id, workspace_id, name, description, prompt, agent_profile_id, require_explicit_agent_profile,
			workflow_template_id, sort_order, hidden, style, source, source_path, auto_approve_fork_ci, created_at, updated_at
		)
		SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?,
			(SELECT COALESCE(MAX(sort_order), -1) + 1 FROM workflows WHERE workspace_id = ?),
			?, ?, ?, ?, ?, ?, ?
		WHERE EXISTS (SELECT 1 FROM workspaces WHERE id = ? AND updated_at = ?)
	`), workflow.CreatedByUserID, workflow.ID, workflow.WorkspaceID, workflow.Name, workflow.Description, workflow.Prompt,
		workflow.AgentProfileID, dialect.BoolToInt(workflow.RequireExplicitAgentProfile), workflow.WorkflowTemplateID, workflow.WorkspaceID,
		dialect.BoolToInt(workflow.Hidden), normalizeWorkflowStyle(workflow.Style), normalizeWorkflowSource(workflow.Source),
		workflow.SourcePath, workflow.AutoApproveForkCI, workflow.CreatedAt, workflow.UpdatedAt,
		workflow.WorkspaceID, expected)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return repoerrors.ErrTaskVersionConflict
	}
	return nil
}

func (r *Repository) prepareWorkflow(workflow *models.Workflow) {
	if workflow.ID == "" {
		workflow.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	workflow.CreatedAt = now
	workflow.UpdatedAt = now
}

func (r *Repository) insertWorkflow(ctx context.Context, exec sqlx.ExtContext, workflow *models.Workflow) error {
	workflow.CreatedByUserID = workflowCreator(ctx)
	// Auto-assign sort_order as max+1 within the workspace.
	// The caller's transaction keeps the read and insert coherent.
	var maxOrder int
	err := exec.QueryRowxContext(ctx, r.db.Rebind(
		`SELECT COALESCE(MAX(sort_order), -1) FROM workflows WHERE workspace_id = ?`,
	), workflow.WorkspaceID).Scan(&maxOrder)
	if err != nil {
		return fmt.Errorf("failed to get max sort_order: %w", err)
	}
	workflow.SortOrder = maxOrder + 1

	_, err = exec.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO workflows (created_by_user_id, id, workspace_id, name, description, prompt, agent_profile_id, require_explicit_agent_profile, workflow_template_id, sort_order, hidden, style, source, source_path, auto_approve_fork_ci, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), workflow.CreatedByUserID, workflow.ID, workflow.WorkspaceID, workflow.Name, workflow.Description, workflow.Prompt, workflow.AgentProfileID, dialect.BoolToInt(workflow.RequireExplicitAgentProfile), workflow.WorkflowTemplateID, workflow.SortOrder, dialect.BoolToInt(workflow.Hidden), normalizeWorkflowStyle(workflow.Style), normalizeWorkflowSource(workflow.Source), workflow.SourcePath, workflow.AutoApproveForkCI, workflow.CreatedAt, workflow.UpdatedAt)

	return err
}

// normalizeWorkflowSource returns a value fit for the workflows.source column.
// Empty or unknown sources collapse to the manual default.
func normalizeWorkflowSource(source string) string {
	switch source {
	case models.WorkflowSourceManual, models.WorkflowSourceGitHub, models.WorkflowSourcePromptSource:
		return source
	}
	return models.WorkflowSourceManual
}

// normalizeWorkflowStyle returns a value fit for the workflows.style column.
// Empty or unknown styles collapse to the kanban default so existing callers
// stay schema-compliant without having to set the field explicitly.
func normalizeWorkflowStyle(style string) string {
	switch style {
	case models.WorkflowStyleKanban, models.WorkflowStyleOffice, models.WorkflowStyleCustom:
		return style
	}
	return models.WorkflowStyleKanban
}

const workflowSelectColumns = `
	created_by_user_id, id, workspace_id, name, description, prompt, agent_profile_id, require_explicit_agent_profile,
	workflow_template_id, sort_order, hidden, style, source, source_path, auto_approve_fork_ci,
	created_at, updated_at
`

type workflowScanner interface {
	Scan(dest ...interface{}) error
}

func scanWorkflowRow(scanner workflowScanner) (*models.Workflow, error) {
	workflow := &models.Workflow{}
	var workflowTemplateID, agentProfileID, style, source, sourcePath sql.NullString
	var autoApproveForkCI sql.NullBool
	var hidden, requireExplicitAgentProfile int
	if err := scanner.Scan(
		&workflow.CreatedByUserID,
		&workflow.ID,
		&workflow.WorkspaceID,
		&workflow.Name,
		&workflow.Description,
		&workflow.Prompt,
		&agentProfileID,
		&requireExplicitAgentProfile,
		&workflowTemplateID,
		&workflow.SortOrder,
		&hidden,
		&style,
		&source,
		&sourcePath,
		&autoApproveForkCI,
		&workflow.CreatedAt,
		&workflow.UpdatedAt,
	); err != nil {
		return nil, err
	}
	workflow.Hidden = hidden != 0
	workflow.RequireExplicitAgentProfile = requireExplicitAgentProfile != 0
	workflow.AutoApproveForkCI = autoApproveForkCI.Valid && autoApproveForkCI.Bool
	if agentProfileID.Valid {
		workflow.AgentProfileID = agentProfileID.String
	}
	if workflowTemplateID.Valid {
		workflow.WorkflowTemplateID = &workflowTemplateID.String
	}
	if style.Valid && style.String != "" {
		workflow.Style = style.String
	} else {
		workflow.Style = models.WorkflowStyleKanban
	}
	workflow.Source = normalizeWorkflowSource(source.String)
	if sourcePath.Valid {
		workflow.SourcePath = sourcePath.String
	}
	return workflow, nil
}

func scanWorkflowRows(rows *sql.Rows) ([]*models.Workflow, error) {
	var result []*models.Workflow
	for rows.Next() {
		workflow, err := scanWorkflowRow(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, workflow)
	}
	return result, rows.Err()
}

// GetWorkflow retrieves a workflow by ID
func (r *Repository) GetWorkflow(ctx context.Context, id string) (*models.Workflow, error) {
	workflow, err := scanWorkflowRow(r.ro.QueryRowContext(ctx, r.ro.Rebind(fmt.Sprintf(`
		SELECT %s
		FROM workflows WHERE id = ?
	`, workflowSelectColumns)), id))
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: %s", repoerrors.ErrWorkflowNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	return workflow, nil
}

// UpdateWorkflow updates an existing workflow
func (r *Repository) UpdateWorkflow(ctx context.Context, workflow *models.Workflow) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.ensurePromptSourceMutable(ctx, tx, workflow.ID); err != nil {
		return err
	}
	workflow.UpdatedAt = time.Now().UTC()
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE workflows SET name = ?, description = ?, prompt = ?, agent_profile_id = ?, require_explicit_agent_profile = ?, workflow_template_id = ?, hidden = ?, style = ?, source = ?, source_path = ?, auto_approve_fork_ci = ?, updated_at = ? WHERE id = ?
	`), workflow.Name, workflow.Description, workflow.Prompt, workflow.AgentProfileID, dialect.BoolToInt(workflow.RequireExplicitAgentProfile), workflow.WorkflowTemplateID, dialect.BoolToInt(workflow.Hidden), normalizeWorkflowStyle(workflow.Style), normalizeWorkflowSource(workflow.Source), workflow.SourcePath, workflow.AutoApproveForkCI, workflow.UpdatedAt, workflow.ID)
	if err != nil {
		return err
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("workflow not found: %s", workflow.ID)
	}
	return tx.Commit()
}

func (r *Repository) UpdateWorkflowIfUnchanged(ctx context.Context, workflow *models.Workflow, expected time.Time) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.ensurePromptSourceMutable(ctx, tx, workflow.ID); err != nil {
		return err
	}
	workflow.UpdatedAt = time.Now().UTC()
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE workflows SET name = ?, description = ?, prompt = ?, agent_profile_id = ?, require_explicit_agent_profile = ?, workflow_template_id = ?, hidden = ?, style = ?, source = ?, source_path = ?, auto_approve_fork_ci = ?, updated_at = ?
		WHERE id = ? AND updated_at = ?
	`), workflow.Name, workflow.Description, workflow.Prompt, workflow.AgentProfileID, dialect.BoolToInt(workflow.RequireExplicitAgentProfile), workflow.WorkflowTemplateID,
		dialect.BoolToInt(workflow.Hidden), normalizeWorkflowStyle(workflow.Style), normalizeWorkflowSource(workflow.Source),
		workflow.SourcePath, workflow.AutoApproveForkCI, workflow.UpdatedAt, workflow.ID, expected)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return repoerrors.ErrTaskVersionConflict
	}
	return tx.Commit()
}

// DeleteWorkflowsByWorkspace deletes all workflows for a workspace except the excluded IDs (E2E cleanup).
// It deletes their workflow_steps explicitly: the table the task repository
// creates first has no foreign key, so no CASCADE removes them.
func (r *Repository) DeleteWorkflowsByWorkspace(ctx context.Context, workspaceID string, excludeIDs []string) (int64, error) {
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskHierarchy(ctx, tx, []string{workspaceID}, nil); err != nil {
		return 0, err
	}

	var query string
	var args []interface{}
	if len(excludeIDs) == 0 {
		query = `DELETE FROM workflows WHERE workspace_id = ?`
		args = []interface{}{workspaceID}
	} else {
		query, args, err = sqlx.In(`DELETE FROM workflows WHERE workspace_id = ? AND id NOT IN (?)`, workspaceID, excludeIDs)
		if err != nil {
			return 0, err
		}
	}
	if dialect.IsPostgres(r.db.DriverName()) {
		lockQuery := `SELECT id FROM workflows WHERE ` + query[len("DELETE FROM workflows WHERE "):] + ` ORDER BY id FOR UPDATE`
		var lockedIDs []string
		if err := tx.SelectContext(ctx, &lockedIDs, tx.Rebind(lockQuery), args...); err != nil {
			return 0, err
		}
	}
	cleanupQuery := `
		DELETE FROM task_workflow_session_bindings
		WHERE workflow_id IN (SELECT id FROM workflows WHERE ` + query[len("DELETE FROM workflows WHERE "):] + `)
	`
	if _, err := tx.ExecContext(ctx, r.db.Rebind(cleanupQuery), args...); err != nil {
		return 0, err
	}
	stepsQuery := `
		DELETE FROM workflow_steps
		WHERE workflow_id IN (SELECT id FROM workflows WHERE ` + query[len("DELETE FROM workflows WHERE "):] + `)
	`
	if _, err := tx.ExecContext(ctx, r.db.Rebind(stepsQuery), args...); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return 0, err
	}
	rows, _ := result.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return rows, nil
}

// DeleteWorkflow deletes a workflow by ID together with its workflow_steps.
// The steps are deleted explicitly rather than through ON DELETE CASCADE: the
// task repository initializes before the workflow repository and creates
// workflow_steps without the foreign key, so in a real database no cascade
// exists. Where the foreign key does exist, the cascade finds nothing left.
func (r *Repository) DeleteWorkflow(ctx context.Context, id string) error {
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockWorkflowCompletionPolicyTx(ctx, tx, id); err != nil {
		return err
	}
	if dialect.IsPostgres(r.db.DriverName()) {
		var lockedID string
		err := tx.QueryRowxContext(ctx, tx.Rebind(`
			SELECT id FROM workflows WHERE id = ? FOR UPDATE
		`), id).Scan(&lockedID)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("workflow not found: %s", id)
		}
		if err != nil {
			return err
		}
	}
	if err := r.ensurePromptSourceMutable(ctx, tx, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM task_workflow_session_bindings WHERE workflow_id = ?
	`), id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM workflow_steps WHERE workflow_id = ?
	`), id); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM workflows WHERE id = ?`), id)
	if err != nil {
		return err
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("workflow not found: %s", id)
	}
	return tx.Commit()
}

// ListWorkflows returns workflows for the given workspace, excluding hidden by default.
// Pass includeHidden=true to also return system-only workflows like Improve Kandev.
func (r *Repository) ListWorkflows(ctx context.Context, workspaceID string, includeHidden bool) ([]*models.Workflow, error) {
	query := fmt.Sprintf(`
		SELECT %s
		FROM workflows
	`, workflowSelectColumns)
	var args []interface{}
	var conditions []string
	if workspaceID != "" {
		conditions = append(conditions, "workspace_id = ?")
		args = append(args, workspaceID)
	}
	if !includeHidden {
		conditions = append(conditions, "hidden = 0")
	}
	for i, c := range conditions {
		if i == 0 {
			query += " WHERE " + c
		} else {
			query += " AND " + c
		}
	}
	query += " ORDER BY sort_order ASC, created_at ASC"

	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return scanWorkflowRows(rows)
}

// ReorderWorkflows updates sort_order for workflows within a workspace using a transaction.
func (r *Repository) ReorderWorkflows(ctx context.Context, workspaceID string, workflowIDs []string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	for i, id := range workflowIDs {
		result, err := tx.ExecContext(ctx, r.db.Rebind(
			`UPDATE workflows SET sort_order = ?, updated_at = ? WHERE id = ? AND workspace_id = ?`,
		), i, now, id, workspaceID)
		if err != nil {
			return fmt.Errorf("failed to update sort_order for workflow %s: %w", id, err)
		}
		rows, _ := result.RowsAffected()
		if rows == 0 {
			return fmt.Errorf("workflow not found in workspace: %s", id)
		}
	}
	return tx.Commit()
}

// ReorderWorkflowsIfUnchanged applies a complete manual-workflow reorder only
// while the workspace and all listed workflows retain their observed versions.
func (r *Repository) ReorderWorkflowsIfUnchanged(
	ctx context.Context, workspaceID string, workflowIDs []string, expectedWorkspace time.Time, expectedByID map[string]time.Time,
) error {
	if len(workflowIDs) == 0 || len(workflowIDs) != len(expectedByID) {
		return repoerrors.ErrTaskVersionConflict
	}
	seen := make(map[string]struct{}, len(workflowIDs))
	for _, id := range workflowIDs {
		if _, duplicate := seen[id]; duplicate {
			return repoerrors.ErrTaskVersionConflict
		}
		if _, ok := expectedByID[id]; !ok {
			return repoerrors.ErrTaskVersionConflict
		}
		seen[id] = struct{}{}
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var workspaceVersion time.Time
	if err := tx.QueryRowContext(ctx, tx.Rebind(`SELECT updated_at FROM workspaces WHERE id = ?`), workspaceID).Scan(&workspaceVersion); err != nil {
		return repoerrors.ErrTaskVersionConflict
	}
	if !workspaceVersion.Equal(expectedWorkspace) {
		return repoerrors.ErrTaskVersionConflict
	}
	var total int
	if err := tx.QueryRowContext(ctx, tx.Rebind(`SELECT COUNT(*) FROM workflows WHERE workspace_id = ?`), workspaceID).Scan(&total); err != nil {
		return err
	}
	if total != len(workflowIDs) {
		return repoerrors.ErrTaskVersionConflict
	}

	now := time.Now().UTC()
	for position, id := range workflowIDs {
		result, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE workflows SET sort_order = ?, updated_at = ?
			WHERE id = ? AND workspace_id = ? AND updated_at = ? AND hidden = FALSE
				AND (source = '' OR source = 'manual')
				AND EXISTS (SELECT 1 FROM workspaces WHERE id = ? AND updated_at = ?)
		`), position, now, id, workspaceID, expectedByID[id], workspaceID, expectedWorkspace)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if rows != 1 {
			return repoerrors.ErrTaskVersionConflict
		}
	}
	return tx.Commit()
}

func workflowCreator(ctx context.Context) string {
	return models.ExecutorSourceCreator(ctx)
}
