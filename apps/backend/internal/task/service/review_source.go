package service

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
)

// reviewSourceWriter persists a task review source and its approval together.
type reviewSourceWriter interface {
	MergeTaskReviewSource(context.Context, string, interface{}, *models.ReviewSourceApproval) error
}

// reviewSourceApprovalReader reads the approval saved with a task review source.
type reviewSourceApprovalReader interface {
	ReadReviewSourceApproval(context.Context, string) (*models.ReviewSourceApproval, error)
}

// AuthorizeReviewSourceOperator requires a current workspace and its management
// scope for a checkout outside the task's own repositories.
func (s *Service) AuthorizeReviewSourceOperator(ctx context.Context, taskID string) error {
	task, err := s.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task == nil || task.WorkspaceID == "" {
		return ErrForbidden
	}
	decision, err := s.WorkspaceDecisionByID(ctx, task.WorkspaceID)
	if err != nil {
		return err
	}
	if !decision.CanRead() || !decision.Has(authz.ScopeWorkspaceManage) {
		return ErrForbidden
	}
	return s.authorizeWorkspaceCollaboration(ctx, task.WorkspaceID, models.CollaborationControl)
}

// SetTaskReviewSource atomically writes the selection and its operator approval.
// A nil source clears both.
func (s *Service) SetTaskReviewSource(ctx context.Context, id string, source interface{}, approval *models.ReviewSourceApproval) (*models.Task, error) {
	if err := s.authorizeTaskScope(ctx, id, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	if approval != nil {
		if err := s.AuthorizeReviewSourceOperator(ctx, id); err != nil {
			return nil, err
		}
	}
	writer, ok := s.tasks.(reviewSourceWriter)
	if !ok {
		return nil, fmt.Errorf("review source persistence unavailable")
	}
	if err := writer.MergeTaskReviewSource(ctx, id, source, approval); err != nil {
		return nil, err
	}
	current, err := s.tasks.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	s.PublishTaskUpdated(ctx, current)
	return current, nil
}

// ReadReviewSourceApproval returns the operator approval saved with the task's
// review source, or nil when there is none.
func (s *Service) ReadReviewSourceApproval(ctx context.Context, id string) (*models.ReviewSourceApproval, error) {
	if err := s.authorizeTaskID(ctx, id); err != nil {
		return nil, err
	}
	reader, ok := s.tasks.(reviewSourceApprovalReader)
	if !ok {
		return nil, nil
	}
	return reader.ReadReviewSourceApproval(ctx, id)
}

// ReadExecutorType returns the authorized stored executor type without
// refreshing the plugin catalog.
func (s *Service) ReadExecutorType(ctx context.Context, id string) (models.ExecutorType, error) {
	executor, err := s.executors.GetExecutor(ctx, id)
	if err != nil {
		return "", err
	}
	if executor == nil || s.authorizeExecutorOwners(ctx, executor.OwnerUserID) != nil {
		return "", models.ErrExecutorNotFound
	}
	return executor.Type, nil
}
