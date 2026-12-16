package service

import (
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func validateProjectWorkerRoot(root *models.Task, guard *ArchiveTaskCurrentGuard) error {
	if root.ArchivedAt != nil || root.WorkspaceID != guard.WorkspaceID ||
		root.AgentProjectID != guard.ProjectID || root.ParentID != guard.ParentID ||
		root.WorkflowID != "" || root.WorkflowStepID != "" ||
		root.ProjectID != "" || root.AgentProjectTier == models.AgentProjectTierCoordinator {
		return repoerrors.ErrTaskVersionConflict
	}
	return nil
}
