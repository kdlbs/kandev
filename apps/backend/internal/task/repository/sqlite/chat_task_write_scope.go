package sqlite

import (
	"context"
	"database/sql"
	"errors"

	internaldb "github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

const chatProjectShareLock = " FOR SHARE"

// checkChatTaskWrites runs inside the task write transaction with the workspace
// lock held. Step and task locks keep the runner projection stable until commit.
func (r *Repository) checkChatTaskWrites(ctx context.Context, tx *sql.Tx, scope models.ChatTaskWriteScope, ids []string) error {
	if scope.WorkspaceID == "" || scope.ProjectID == "" || scope.AgentID == "" {
		return repoerrors.ErrChatTaskWriteScope
	}
	query := "SELECT id FROM office_projects WHERE id = ? AND workspace_id = ? AND status <> 'archived'"
	if dialect.IsPostgres(r.db.DriverName()) {
		query += chatProjectShareLock
	}
	var project string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), scope.ProjectID, scope.WorkspaceID).Scan(&project); err != nil {
		return chatTaskWriteScopeError(err)
	}
	for _, id := range ids {
		if id == "" {
			continue
		}
		if err := r.lockTaskUpdateSteps(ctx, tx, &models.Task{ID: id}); err != nil {
			return chatTaskWriteScopeError(err)
		}
	}
	for _, id := range ids {
		if id == "" {
			continue
		}
		if err := r.checkChatTaskRunner(ctx, tx, scope, id); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) checkChatTaskRunner(ctx context.Context, tx *sql.Tx, scope models.ChatTaskWriteScope, id string) error {
	query := "SELECT t.id FROM tasks t WHERE t.id = ? AND t.workspace_id = ? AND t.project_id = ?" +
		" AND t.archived_at IS NULL AND t.is_ephemeral = 0 AND COALESCE(t.origin, '') <> ?" +
		" AND t.state NOT IN ('COMPLETED', 'FAILED', 'CANCELLED')" + andNotAutomationOriginT
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	var taskID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), id, scope.WorkspaceID, scope.ProjectID, models.TaskOriginCoordinator).Scan(&taskID); err != nil {
		return chatTaskWriteScopeError(err)
	}

	// Read the projection after locking the task so a concurrent assignment
	// committed while waiting for the lock is visible under READ COMMITTED.
	var runner string
	query = "SELECT " + internaldb.RunnerProjection("t") + " FROM tasks t WHERE t.id = ?"
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), taskID).Scan(&runner); err != nil {
		return chatTaskWriteScopeError(err)
	}
	if runner != scope.AgentID {
		return repoerrors.ErrChatTaskWriteScope
	}
	return nil
}

func chatTaskWriteScopeError(err error) error {
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, repoerrors.ErrTaskNotFound) {
		return repoerrors.ErrChatTaskWriteScope
	}
	return err
}
