package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	"go.uber.org/zap"
)

const (
	taskDeleteInspectionComplete = "complete"
	taskDeleteInspectionUnknown  = "unknown"
)

// ErrTaskDeletePreflightInvalid identifies a malformed delete selection.
var ErrTaskDeletePreflightInvalid = errors.New("invalid task delete preflight")

// ErrTaskDeletePreflightUnavailable identifies an inspection dependency or
// read failure. Callers must not interpret this error as a clean workspace.
var ErrTaskDeletePreflightUnavailable = errors.New("task delete preflight unavailable")

// TaskDeletePreflightResult contains the current local-change requirement for
// the exact task scope requested by the caller.
type TaskDeletePreflightResult struct {
	WorkspaceInspection    string                      `json:"workspace_inspection"`
	WorkspaceCleanup       models.WorkspaceCleanupMode `json:"workspace_cleanup"`
	RequiresDiscardConsent bool                        `json:"requires_discard_consent"`
	ConfirmationID         string                      `json:"confirmation_id"`
	Scope                  TaskDeletePreflightScope    `json:"scope"`
}

// TaskDeletePreflight inspects all worktrees that a delete would remove and
// records a short-lived Human-bound ticket for the exact task-tree snapshot.
// It does not prepare cleanup, stop execution, or mutate task rows.
func (s *Service) TaskDeletePreflight(
	ctx context.Context, taskIDs []string, cascade bool, discardConsent ...bool,
) (TaskDeletePreflightResult, error) {
	options := DeleteTaskOptions{DiscardWorktreeChanges: len(discardConsent) > 0 && discardConsent[0]}
	return s.TaskDeletePreflightWithOptions(ctx, taskIDs, cascade, options)
}

func (s *Service) TaskDeletePreflightWithOptions(ctx context.Context, taskIDs []string, cascade bool, options DeleteTaskOptions) (TaskDeletePreflightResult, error) {
	return s.taskDeletePreflightWithCredential(ctx, taskIDs, cascade, options, "", nil)
}

func (s *Service) taskDeletePreflightWithCredential(
	ctx context.Context,
	taskIDs []string,
	cascade bool,
	options DeleteTaskOptions,
	credentialID string,
	authorizeTarget TaskDeleteTargetAuthorizer,
) (TaskDeletePreflightResult, error) {
	roots, err := s.validateTaskDeletePreflightInput(ctx, taskIDs, options)
	if err != nil {
		return TaskDeletePreflightResult{}, err
	}
	targets, err := s.resolveTaskDeletePreflightTargets(ctx, roots, cascade)
	if err != nil {
		return TaskDeletePreflightResult{}, err
	}
	if authorizeTarget != nil {
		if err := s.authorizeTaskDeletePreviewTargets(ctx, roots, cascade, authorizeTarget); err != nil {
			return TaskDeletePreflightResult{}, err
		}
	}
	scope, inventory, err := s.buildTaskDeletePreflightScope(ctx, roots, targets)
	if err != nil {
		return TaskDeletePreflightResult{}, err
	}
	if options.retainsWorkspace() {
		ticket, ticketErr := s.issueTaskDeletePreflightPreview(
			ctx, roots, targets, cascade, options, credentialID, authorizeTarget,
		)
		return TaskDeletePreflightResult{ConfirmationID: ticket, WorkspaceCleanup: options.WorkspaceCleanup, WorkspaceInspection: "not_requested", Scope: scope}, ticketErr
	}
	inspection, requiresDiscardConsent, err := s.inspectTaskDeletePreflight(
		ctx, roots, targets, inventory.worktreesByTaskID,
	)
	if err != nil {
		return TaskDeletePreflightResult{}, err
	}
	confirmationID, err := s.issueTaskDeletePreflightPreview(
		ctx, roots, targets, cascade, options, credentialID, authorizeTarget,
	)
	if err != nil {
		return TaskDeletePreflightResult{}, err
	}
	return TaskDeletePreflightResult{
		WorkspaceInspection: inspection, RequiresDiscardConsent: requiresDiscardConsent,
		ConfirmationID: confirmationID, WorkspaceCleanup: models.WorkspaceCleanupDelete, Scope: scope,
	}, nil
}

func (s *Service) issueTaskDeletePreflightPreview(
	ctx context.Context,
	roots, targetSnapshot []string,
	cascade bool,
	options DeleteTaskOptions,
	credentialID string,
	authorizeTarget TaskDeleteTargetAuthorizer,
) (string, error) {
	confirmationID, err := s.issueTaskDeletePreviewWithCredential(
		ctx, roots, cascade, options, credentialID, authorizeTarget,
	)
	if err != nil {
		return "", err
	}
	currentTargets, err := s.resolveTaskDeletePreflightTargets(ctx, roots, cascade)
	if err != nil {
		s.discardTaskDeletePreview(confirmationID)
		return "", err
	}
	if !sameTaskDeleteTargetSet(targetSnapshot, currentTargets) {
		s.discardTaskDeletePreview(confirmationID)
		return "", ErrTaskDeleteConfirmationStale
	}
	return confirmationID, nil
}

func sameTaskDeleteTargetSet(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	targets := make(map[string]struct{}, len(left))
	for _, targetID := range left {
		targets[targetID] = struct{}{}
	}
	for _, targetID := range right {
		if _, ok := targets[targetID]; !ok {
			return false
		}
	}
	return true
}

func (s *Service) discardTaskDeletePreview(confirmationID string) {
	s.taskDeletePreviewMu.Lock()
	delete(s.taskDeletePreviews, confirmationID)
	s.taskDeletePreviewMu.Unlock()
}

func (s *Service) validateTaskDeletePreflightInput(
	ctx context.Context,
	taskIDs []string,
	options DeleteTaskOptions,
) ([]string, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	roots := normalizeTaskDeletePreflightIDs(taskIDs)
	if len(roots) == 0 {
		return nil, fmt.Errorf("%w: task_ids is required", ErrTaskDeletePreflightInvalid)
	}
	if _, ok := taskDeletePreviewUserID(ctx); !ok {
		return nil, ErrTaskDeleteConfirmationIdentity
	}
	if s.tasks == nil {
		return nil, fmt.Errorf("%w: task repository is not configured", ErrTaskDeletePreflightUnavailable)
	}
	return roots, nil
}

func (s *Service) inspectTaskDeletePreflight(
	ctx context.Context,
	roots, targets []string,
	worktreesByTaskID map[string][]*worktree.Worktree,
) (string, bool, error) {
	_, inspector, err := s.taskDeletePreflightInspector()
	if err != nil {
		return "", false, err
	}
	var worktrees []*worktree.Worktree
	for _, taskID := range targets {
		worktrees = append(worktrees, worktreesByTaskID[taskID]...)
	}
	dirty, err := inspector.InspectDirtyWorktrees(ctx, worktrees)
	inspection := taskDeleteInspectionComplete
	if err != nil {
		if !recoverableDeleteInspection(ctx, err) {
			return "", false, fmt.Errorf("%w: inspect worktrees before delete: %w", ErrTaskDeletePreflightUnavailable, err)
		}
		inspection = taskDeleteInspectionUnknown
		s.logUnknownDeleteInspection(err, len(roots))
	}
	return inspection, len(dirty) > 0 || inspection == taskDeleteInspectionUnknown, nil
}

func (s *Service) authorizeTaskDeletePreviewTargets(
	ctx context.Context,
	roots []string,
	cascade bool,
	authorizeTarget TaskDeleteTargetAuthorizer,
) error {
	if authorizeTarget == nil {
		return nil
	}
	ids, err := s.taskDeletePreviewTargetIDs(ctx, roots, cascade)
	if err != nil {
		return err
	}
	for _, taskID := range ids {
		if err := authorizeTarget(ctx, taskID); err != nil {
			return err
		}
	}
	return nil
}

func normalizeTaskDeletePreflightIDs(taskIDs []string) []string {
	seen := make(map[string]struct{}, len(taskIDs))
	ids := make([]string, 0, len(taskIDs))
	for _, taskID := range taskIDs {
		taskID = strings.TrimSpace(taskID)
		if taskID == "" {
			continue
		}
		if _, ok := seen[taskID]; ok {
			continue
		}
		seen[taskID] = struct{}{}
		ids = append(ids, taskID)
	}
	return ids
}

func (s *Service) taskDeletePreflightInspector() (WorktreeProvider, WorktreeDirtyInspector, error) {
	if s.worktreeCleanup == nil {
		return nil, nil, fmt.Errorf("%w: worktree cleanup is not configured", ErrTaskDeletePreflightUnavailable)
	}
	provider, ok := s.worktreeCleanup.(WorktreeProvider)
	if !ok {
		return nil, nil, fmt.Errorf("%w: worktree inventory is not configured", ErrTaskDeletePreflightUnavailable)
	}
	inspector, ok := s.worktreeCleanup.(WorktreeDirtyInspector)
	if !ok {
		return nil, nil, fmt.Errorf("%w: worktree inspection is not configured", ErrTaskDeletePreflightUnavailable)
	}
	return provider, inspector, nil
}

func (s *Service) resolveTaskDeletePreflightTargets(
	ctx context.Context, roots []string, cascade bool,
) ([]string, error) {
	targets := make([]string, 0, len(roots))
	seen := make(map[string]struct{}, len(roots))
	queue := append([]string(nil), roots...)
	for len(queue) > 0 {
		taskID := strings.TrimSpace(queue[0])
		queue = queue[1:]
		if taskID == "" {
			continue
		}
		if _, ok := seen[taskID]; ok {
			continue
		}
		seen[taskID] = struct{}{}
		if err := s.authorizeTaskScope(ctx, taskID, authz.ScopeTaskWrite); err != nil {
			return nil, err
		}
		if _, scoped := callerScope(ctx); !scoped {
			if _, err := s.tasks.GetTask(ctx, taskID); err != nil {
				return nil, err
			}
		}
		targets = append(targets, taskID)
		if !cascade {
			continue
		}
		children, err := s.tasks.ListChildrenIncludingArchived(ctx, taskID)
		if err != nil {
			return nil, fmt.Errorf("%w: list delete descendants of %s: %v", ErrTaskDeletePreflightUnavailable, taskID, err)
		}
		for _, child := range children {
			if child != nil && strings.TrimSpace(child.ID) != "" {
				queue = append(queue, child.ID)
			}
		}
	}
	return targets, nil
}

func (s *Service) logUnknownDeleteInspection(err error, count int) {
	var inspection *worktree.CleanupInspectionError
	if errors.As(err, &inspection) {
		s.logger.Warn("task delete preflight inspection failed", zap.String("stage", inspection.Stage), zap.String("reason", inspection.Reason), zap.Int("task_count", count))
	}
}
