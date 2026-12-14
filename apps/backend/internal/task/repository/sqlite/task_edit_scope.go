package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

// EditableTaskProject returns the project of an ordinary, visible Office card.
func EditableTaskProject(ctx context.Context, db *sqlx.DB, workspaceID, taskID string) (string, error) {
	return editableTaskProject(ctx, db, workspaceID, taskID, false)
}

func editableTaskProject(ctx context.Context, db sqlx.ExtContext, workspaceID, taskID string, lock bool) (string, error) {
	query, args, err := sqlx.In(`SELECT COALESCE(t.project_id,'') FROM tasks t
		WHERE t.id=? AND t.workspace_id=? AND t.archived_at IS NULL AND t.is_ephemeral=0
		AND COALESCE(t.origin,'')<>? AND NOT EXISTS (
			SELECT 1 FROM workflows w WHERE w.id=t.workflow_id AND w.workflow_template_id IN (?)
		)`, taskID, workspaceID, models.TaskOriginAutomationRun, SystemWorkflowTemplateIDs)
	if err != nil {
		return "", err
	}
	if lock && dialect.IsPostgres(db.DriverName()) {
		query += " FOR SHARE"
	}
	var project string
	err = sqlx.GetContext(ctx, db, &project, db.Rebind(query), args...)
	if errors.Is(err, sql.ErrNoRows) {
		return "", repoerrors.ErrOfficeTaskEditScope
	}
	return project, err
}

// Detaching can change workspace metadata. Read it back before applying the other fields.
func (r *Repository) prepareOfficeTaskEdit(ctx context.Context, tx *sqlx.Tx, task *models.Task, update models.TaskFieldUpdate) (*models.Task, bool, error) {
	if err := checkOfficeEditScope(ctx, tx, update.OfficeEditScope, task, update.ParentID); err != nil {
		return nil, false, err
	}
	if update.ParentID == nil || *update.ParentID != "" || task.ParentID == "" {
		return task, false, nil
	}
	detached, err := r.detachTaskTx(ctx, tx, task.ID)
	if err != nil || !detached {
		return task, false, err
	}
	task, err = r.readLockedTaskForUpdate(ctx, tx.Tx, task.ID)
	return task, true, err
}

func checkOfficeEditScope(ctx context.Context, tx *sqlx.Tx, scope *models.OfficeTaskEditScope, task *models.Task, parent *string) error {
	ids := []string{task.ID}
	if parent != nil {
		if task.ParentID != "" && task.ParentID != *parent {
			ids = append(ids, task.ParentID)
		}
		if *parent != "" {
			ids = append(ids, *parent)
		}
	}
	for _, id := range ids {
		project, err := editableTaskProject(ctx, tx, scope.WorkspaceID, id, true)
		if err != nil {
			return err
		}
		if project != scope.ProjectID {
			return repoerrors.ErrOfficeTaskEditScope
		}
	}
	return nil
}
