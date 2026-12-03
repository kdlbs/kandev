package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kandev/kandev/internal/office/shared"
)

// EditableTaskProject resolves only cards shown on the ordinary Office board.
func (r *Repository) EditableTaskProject(ctx context.Context, workspaceID, taskID string) (string, error) {
	ph, hidden := systemTasksPlaceholders()
	q := `SELECT COALESCE(t.project_id,'') FROM tasks t ` + systemTasksJoin + ` WHERE t.id=? AND t.workspace_id=?
 AND t.archived_at IS NULL AND t.is_ephemeral=0 ` + andNotAutomationOriginT + ` AND COALESCE(w.workflow_template_id,'') NOT IN (` + ph + `)`
	var project string
	err := r.ro.GetContext(ctx, &project, r.db.Rebind(q), append([]interface{}{taskID, workspaceID}, hidden...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return "", shared.ErrForbidden
	}
	return project, err
}
