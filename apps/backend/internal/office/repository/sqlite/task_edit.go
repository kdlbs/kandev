package sqlite

import (
	"context"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskrepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

// EditableTaskProject resolves only cards shown on the ordinary Office board.
func (r *Repository) EditableTaskProject(ctx context.Context, workspaceID, taskID string) (string, error) {
	project, err := taskrepo.EditableTaskProject(ctx, r.ro, workspaceID, taskID)
	if errors.Is(err, repoerrors.ErrOfficeTaskEditScope) {
		return "", shared.ErrForbidden
	}
	return project, err
}
