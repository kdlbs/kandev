package service

import (
	"context"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
)

// checkProjectRead is the final same-project guard for a project already
// authorized by Office. It never uses a project ID from the tool arguments.
func (s *HandoffService) checkProjectRead(ctx context.Context, workspaceID, projectID, taskID string) error {
	if workspaceID == "" || projectID == "" || taskID == "" {
		return ErrAccessDenied
	}
	t, err := s.tasks.GetTask(ctx, taskID)
	if errors.Is(err, repository.ErrTaskNotFound) {
		return ErrAccessDenied
	}
	if err != nil {
		return err
	}
	if t == nil || t.WorkspaceID != workspaceID || t.ProjectID != projectID ||
		t.ArchivedAt != nil || t.IsEphemeral || t.Origin == models.TaskOriginOfficeAgentChat ||
		t.Origin == models.TaskOriginCoordinator || t.Origin == models.TaskOriginAutomationRun {
		return ErrAccessDenied
	}
	return nil
}

func (s *HandoffService) ListDocumentsForProject(ctx context.Context, workspaceID, projectID, taskID string) ([]*models.TaskDocument, error) {
	if err := s.checkProjectRead(ctx, workspaceID, projectID, taskID); err != nil {
		return nil, err
	}
	return s.listDocumentHeads(ctx, taskID)
}

func (s *HandoffService) GetDocumentForProject(ctx context.Context, workspaceID, projectID, taskID, key string) (*models.TaskDocument, error) {
	if err := s.checkProjectRead(ctx, workspaceID, projectID, taskID); err != nil {
		return nil, err
	}
	return s.docs.GetDocument(ctx, taskID, key)
}

func (s *HandoffService) ListCommentsForProject(ctx context.Context, workspaceID, projectID, taskID string, limit int) (*CommentWindow, error) {
	if err := s.checkProjectRead(ctx, workspaceID, projectID, taskID); err != nil {
		return nil, err
	}
	return s.commentWindow(ctx, taskID, limit)
}
