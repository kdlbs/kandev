package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// SetManagedWriteTestHooks installs deterministic synchronization seams for
// protected-write authority tests. Nil in production.
func (r *Repository) SetManagedWriteTestHooks(beforeAdmission, beforeCommit func()) {
	r.managedWriteBeforeAdmissionHook = beforeAdmission
	r.managedWriteBeforeCommitHook = beforeCommit
}

func (r *Repository) withAuthorizedWrite(
	ctx context.Context, authorize func(context.Context) error, write func(*sqlx.Tx) error,
) error {
	if r.managedWriteBeforeAdmissionHook != nil {
		r.managedWriteBeforeAdmissionHook()
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockManagedWriteAuthority(ctx, tx); err != nil {
		return err
	}
	if authorize != nil {
		if err := authorize(db.WithAuthorityReader(ctx, r.ro, tx)); err != nil {
			return err
		}
	}
	if err := write(tx); err != nil {
		return err
	}
	if r.managedWriteBeforeCommitHook != nil {
		r.managedWriteBeforeCommitHook()
	}
	if authorize != nil {
		if err := authorize(db.WithAuthorityReader(ctx, r.ro, tx)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// lockManagedWriteAuthority serializes a protected write with policy and
// revocation commits on the shared auth mutation guard when that schema exists.
func (r *Repository) lockManagedWriteAuthority(ctx context.Context, tx *sqlx.Tx) error {
	exists, err := db.TableExistsContext(ctx, tx, "auth_mutation_guard")
	if err != nil || !exists {
		return err
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_mutation_guard SET id = id WHERE id = 1`))
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return errors.New("auth mutation guard row missing")
	}
	return nil
}

// CreateWorkflowAuthorized creates a workflow after rechecking authority under
// the shared auth mutation guard.
func (r *Repository) CreateWorkflowAuthorized(
	ctx context.Context, workflow *models.Workflow, authorize func(context.Context) error,
) error {
	return r.withAuthorizedWrite(ctx, authorize, func(tx *sqlx.Tx) error {
		r.prepareWorkflow(workflow)
		workflow.CreatedByUserID = workflowCreator(ctx)
		return r.insertWorkflow(ctx, tx, workflow)
	})
}

// CreateWorkflowIfWorkspaceUnchangedAuthorized is the exact-version variant of
// CreateWorkflowAuthorized.
func (r *Repository) CreateWorkflowIfWorkspaceUnchangedAuthorized(
	ctx context.Context, workflow *models.Workflow, expected time.Time, authorize func(context.Context) error,
) error {
	return r.withAuthorizedWrite(ctx, authorize, func(tx *sqlx.Tx) error {
		r.prepareWorkflow(workflow)
		workflow.CreatedByUserID = workflowCreator(ctx)
		result, err := tx.ExecContext(ctx, tx.Rebind(`
			INSERT INTO workflows (
				created_by_user_id, id, workspace_id, name, description, prompt, agent_profile_id, workflow_template_id,
				sort_order, hidden, style, source, source_path, auto_approve_fork_ci, created_at, updated_at
			)
			SELECT ?, ?, ?, ?, ?, ?, ?, ?,
				(SELECT COALESCE(MAX(sort_order), -1) + 1 FROM workflows WHERE workspace_id = ?),
				?, ?, ?, ?, ?, ?, ?
			WHERE EXISTS (SELECT 1 FROM workspaces WHERE id = ? AND updated_at = ?)
		`), workflow.CreatedByUserID, workflow.ID, workflow.WorkspaceID, workflow.Name, workflow.Description, workflow.Prompt,
			workflow.AgentProfileID, workflow.WorkflowTemplateID, workflow.WorkspaceID,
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
	})
}

// UpdateWorkflowFieldsAuthorized updates supplied workflow fields after
// rechecking authority under the shared auth mutation guard.
func (r *Repository) UpdateWorkflowFieldsAuthorized(
	ctx context.Context, id string, update models.WorkflowFieldUpdate, authorize func(context.Context) error,
) (*models.Workflow, error) {
	var workflow *models.Workflow
	err := r.withAuthorizedWrite(ctx, authorize, func(tx *sqlx.Tx) error {
		if err := r.ensurePromptSourceMutable(ctx, tx, id); err != nil {
			return err
		}
		assignments := []string{"updated_at = ?"}
		args := []any{time.Now().UTC()}
		appendString := func(column string, value *string) {
			if value != nil {
				assignments = append(assignments, column+" = ?")
				args = append(args, *value)
			}
		}
		appendString("name", update.Name)
		appendString("description", update.Description)
		appendString("prompt", update.Prompt)
		appendString("agent_profile_id", update.AgentProfileID)
		if update.Hidden != nil {
			assignments = append(assignments, "hidden = ?")
			args = append(args, dialect.BoolToInt(*update.Hidden))
		}
		if update.Source != nil {
			source := normalizeWorkflowSource(*update.Source)
			appendString("source", &source)
		}
		appendString("source_path", update.SourcePath)
		if update.AutoApproveForkCI != nil {
			assignments = append(assignments, "auto_approve_fork_ci = ?")
			args = append(args, *update.AutoApproveForkCI)
		}
		args = append(args, id)
		query := "UPDATE workflows SET " + strings.Join(assignments, ", ") + " WHERE id = ? RETURNING " + workflowSelectColumns
		scanned, err := scanWorkflowRow(tx.QueryRowContext(ctx, tx.Rebind(query), args...))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: %s", repoerrors.ErrWorkflowNotFound, id)
		}
		if err != nil {
			return err
		}
		workflow = scanned
		return nil
	})
	return workflow, err
}

// UpdateWorkflowIfUnchangedAuthorized is the exact-version variant of
// UpdateWorkflowFieldsAuthorized.
func (r *Repository) UpdateWorkflowIfUnchangedAuthorized(
	ctx context.Context, workflow *models.Workflow, expected time.Time, authorize func(context.Context) error,
) error {
	return r.withAuthorizedWrite(ctx, authorize, func(tx *sqlx.Tx) error {
		if err := r.ensurePromptSourceMutable(ctx, tx, workflow.ID); err != nil {
			return err
		}
		workflow.UpdatedAt = time.Now().UTC()
		result, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE workflows SET name = ?, description = ?, prompt = ?, agent_profile_id = ?, workflow_template_id = ?, hidden = ?, style = ?, source = ?, source_path = ?, auto_approve_fork_ci = ?, updated_at = ?
			WHERE id = ? AND updated_at = ?
		`), workflow.Name, workflow.Description, workflow.Prompt, workflow.AgentProfileID, workflow.WorkflowTemplateID,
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
		return nil
	})
}

// DeleteWorkflowAuthorized deletes a workflow after rechecking authority under
// the shared auth mutation guard.
func (r *Repository) DeleteWorkflowAuthorized(
	ctx context.Context, id string, authorize func(context.Context) error,
) error {
	return r.withAuthorizedWrite(ctx, authorize, func(tx *sqlx.Tx) error {
		if err := r.lockWorkflowCompletionPolicyTx(ctx, tx, id); err != nil {
			return err
		}
		if dialect.IsPostgres(r.db.DriverName()) {
			var lockedID string
			err := tx.QueryRowxContext(ctx, tx.Rebind(`SELECT id FROM workflows WHERE id = ? FOR UPDATE`), id).Scan(&lockedID)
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
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM task_workflow_session_bindings WHERE workflow_id = ?`), id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM workflow_steps WHERE workflow_id = ?`), id); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM workflows WHERE id = ?`), id)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if rows == 0 {
			return fmt.Errorf("workflow not found: %s", id)
		}
		return nil
	})
}

// ReorderWorkflowsAuthorized reorders workflows after rechecking authority
// under the shared auth mutation guard.
func (r *Repository) ReorderWorkflowsAuthorized(
	ctx context.Context, workspaceID string, workflowIDs []string, authorize func(context.Context) error,
) error {
	return r.withAuthorizedWrite(ctx, authorize, func(tx *sqlx.Tx) error {
		now := time.Now().UTC()
		for position, id := range workflowIDs {
			result, err := tx.ExecContext(ctx, tx.Rebind(
				`UPDATE workflows SET sort_order = ?, updated_at = ? WHERE id = ? AND workspace_id = ?`,
			), position, now, id, workspaceID)
			if err != nil {
				return fmt.Errorf("failed to update sort_order for workflow %s: %w", id, err)
			}
			rows, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if rows == 0 {
				return fmt.Errorf("workflow not found in workspace: %s", id)
			}
		}
		return nil
	})
}

// ReorderWorkflowsIfUnchangedAuthorized is the exact-version variant of
// ReorderWorkflowsAuthorized.
func (r *Repository) ReorderWorkflowsIfUnchangedAuthorized(
	ctx context.Context, workspaceID string, workflowIDs []string,
	expectedWorkspace time.Time, expectedByID map[string]time.Time, authorize func(context.Context) error,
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
	return r.withAuthorizedWrite(ctx, authorize, func(tx *sqlx.Tx) error {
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
		return nil
	})
}
