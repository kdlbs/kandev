package service

import (
	"context"
	"errors"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type workspaceOverviewTaskReader interface {
	ListWorkspaceOverviewTasks(context.Context, string, string, int, time.Time) (*models.WorkspaceOverviewTasks, error)
}

// GetWorkspaceOverviewTasks authorizes the workspace before reading task state.
func (s *Service) GetWorkspaceOverviewTasks(ctx context.Context, workspaceID, filter string, limit int) (*models.WorkspaceOverviewTasks, error) {
	ctx, cancel := context.WithTimeout(ctx, workspaceOverviewReadTimeout)
	defer cancel()

	workspace, err := s.GetWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if workspace.OfficeWorkflowID != "" {
		return nil, repoerrors.ErrWorkspaceNotFound
	}
	reader, ok := s.tasks.(workspaceOverviewTaskReader)
	if !ok {
		return nil, errors.New("workspace overview task reader is unavailable")
	}
	return reader.ListWorkspaceOverviewTasks(ctx, workspaceID, filter, limit, time.Now().UTC())
}
