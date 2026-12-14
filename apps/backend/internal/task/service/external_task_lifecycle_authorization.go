package service

import (
	"context"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskrepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository"
)

// ExternalTaskLifecycleAuthorizer checks the current native scope and token
// reach for one task at its stored workspace.
type ExternalTaskLifecycleAuthorizer func(ctx context.Context, taskID, workspaceID string) error

var ErrExternalTaskLifecycleAdmissionRequired = errors.New("external task lifecycle admission is required")

func (s *HandoffService) authorizeExternalLifecycleTargets(
	ctx context.Context,
	taskIDs []string,
	authorize ExternalTaskLifecycleAuthorizer,
) (map[string]string, error) {
	if authorize == nil {
		return nil, nil
	}
	if s.tasks == nil {
		return nil, errors.New("task repo not configured")
	}
	workspaces := make(map[string]string, len(taskIDs))
	for _, taskID := range taskIDs {
		task, err := s.tasks.GetTask(ctx, taskID)
		if err != nil {
			return nil, err
		}
		if task == nil || task.ID != taskID || task.WorkspaceID == "" {
			return nil, taskrepo.ErrTaskNotFound
		}
		if err := authorize(ctx, taskID, task.WorkspaceID); err != nil {
			return nil, err
		}
		workspaces[taskID] = task.WorkspaceID
	}
	return workspaces, nil
}

func (s *HandoffService) externalDeleteTargetIDs(
	ctx context.Context,
	rootID string,
	deleteIDs []string,
	cascade bool,
	authorize ExternalTaskLifecycleAuthorizer,
) ([]string, error) {
	if authorize == nil || cascade {
		return deleteIDs, nil
	}
	root, children, err := s.loadNoCascadeChildren(ctx, rootID)
	if err != nil {
		return nil, err
	}
	if err := validateNoCascadeChildWorkspaces(root, children); err != nil {
		return nil, err
	}
	ids := append([]string(nil), deleteIDs...)
	for _, child := range children {
		if child != nil && child.ID != "" {
			ids = append(ids, child.ID)
		}
	}
	return normalizeTaskDeletePreflightIDs(ids), nil
}

func (s *HandoffService) revalidateExternalDeleteTargets(
	ctx context.Context,
	rootID string,
	cascade bool,
	priorIDs []string,
	priorWorkspaces map[string]string,
	authorize ExternalTaskLifecycleAuthorizer,
) error {
	currentDeleteIDs, err := s.resolveDeleteSet(ctx, rootID, cascade)
	if err != nil {
		return err
	}
	currentIDs, err := s.externalDeleteTargetIDs(ctx, rootID, currentDeleteIDs, cascade, authorize)
	if err != nil {
		return err
	}
	if !sameExternalTaskIDSet(priorIDs, currentIDs) {
		return ErrTaskDeleteConfirmationStale
	}
	currentWorkspaces, err := s.authorizeExternalLifecycleTargets(ctx, currentIDs, authorize)
	if err != nil {
		return err
	}
	if !sameExternalTaskWorkspaceSet(priorWorkspaces, currentWorkspaces) {
		return ErrTaskDeleteConfirmationStale
	}
	return nil
}

func sameExternalTaskIDSet(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	ids := make(map[string]struct{}, len(left))
	for _, id := range left {
		ids[id] = struct{}{}
	}
	for _, id := range right {
		if _, ok := ids[id]; !ok {
			return false
		}
	}
	return true
}

func sameExternalTaskWorkspaceSet(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for taskID, workspaceID := range left {
		if right[taskID] != workspaceID {
			return false
		}
	}
	return true
}

func requireExternalLifecycleWorkspace(
	expected map[string]string,
	task *models.Task,
) error {
	if expected == nil {
		return nil
	}
	if task == nil || expected[task.ID] == "" || task.WorkspaceID != expected[task.ID] {
		return taskrepo.ErrTaskNotFound
	}
	return nil
}

func requireNoCascadeExpectedWorkspaces(
	expected map[string]string,
	root *models.Task,
	children []*models.Task,
) error {
	if expected == nil {
		return nil
	}
	if err := requireExternalLifecycleWorkspace(expected, root); err != nil {
		return err
	}
	for _, child := range children {
		if err := requireExternalLifecycleWorkspace(expected, child); err != nil {
			return err
		}
	}
	return nil
}
