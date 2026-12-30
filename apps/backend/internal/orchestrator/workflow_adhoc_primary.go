package orchestrator

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"go.uber.org/zap"
)

// adHocPrimaryKeepsSelection reports whether step sends no prompt while an ad
// hoc conversation is primary. Such an entry assigns its workflow recipient
// without changing the primary the user chose.
func (s *Service) adHocPrimaryKeepsSelection(ctx context.Context, taskID string, step *wfmodels.WorkflowStep) (bool, error) {
	if step.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent) {
		return false, nil
	}
	reader, ok := s.repo.(interface {
		GetPrimarySessionByTaskID(context.Context, string) (*models.TaskSession, error)
	})
	if !ok {
		return false, nil
	}
	primary, err := reader.GetPrimarySessionByTaskID(ctx, taskID)
	if errors.Is(err, repoerrors.ErrNoPrimarySession) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return primary.IsAdHoc(), nil
}

// assignKeptWorkflowStepSession records session as the step's recipient,
// promoting it to primary unless the user's ad hoc conversation keeps it.
func (s *Service) assignKeptWorkflowStepSession(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	workflowRoute *models.WorkflowSessionRoute,
) error {
	keepSelection, err := s.adHocPrimaryKeepsSelection(ctx, taskID, step)
	if err != nil {
		return err
	}
	if workflowRoute != nil {
		return s.promoteKeptWorkflowStepSession(ctx, taskID, session, workflowRoute, keepSelection)
	}
	if keepSelection || session.IsPrimary {
		return nil
	}
	if err := s.SetPrimarySession(ctx, session.ID); err != nil {
		s.logger.Warn("failed to preserve session as primary for workflow step",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.String("step_id", step.ID),
			zap.Error(err))
		return nil
	}
	session.IsPrimary = true
	return nil
}

func (s *Service) commitWorkflowRouteKeepingPrimary(
	ctx context.Context,
	sessionID string,
	route *models.WorkflowSessionRoute,
) (bool, error) {
	committer, ok := s.repo.(interface {
		CommitWorkflowSessionRouteIfNonterminal(context.Context, string, models.WorkflowSessionRoute) (bool, error)
	})
	if !ok || route == nil {
		return false, errors.New("workflow session route cannot be committed without promotion")
	}
	committed := *route
	committed.DestinationID = sessionID
	committed.Phase = workflowSessionRouteCommitted
	return committer.CommitWorkflowSessionRouteIfNonterminal(ctx, sessionID, committed)
}
