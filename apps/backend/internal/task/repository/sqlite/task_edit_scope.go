package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func (r *Repository) checkOfficeEditScope(ctx context.Context, tx *sql.Tx, scope *models.OfficeTaskEditScope, task *models.Task, parent *string) error {
	if task.WorkspaceID != scope.WorkspaceID || task.ProjectID != scope.ProjectID || task.ArchivedAt != nil || task.IsEphemeral || task.Origin == models.TaskOriginAutomationRun {
		return repoerrors.ErrOfficeTaskEditScope
	}
	if parent == nil || *parent == "" {
		return nil
	}
	query := `SELECT id FROM tasks WHERE id=? AND workspace_id=? AND COALESCE(project_id,'')=? AND archived_at IS NULL AND is_ephemeral=0 AND COALESCE(origin,'')<>?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += " FOR SHARE"
	}
	var id string
	err := tx.QueryRowContext(ctx, r.db.Rebind(query), *parent, scope.WorkspaceID, scope.ProjectID, models.TaskOriginAutomationRun).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return repoerrors.ErrOfficeTaskEditScope
	}
	return err
}
