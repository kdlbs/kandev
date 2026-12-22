package orchestrator

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
)

func (s *Service) subscribeWorkflowCompletionEvents() {
	if s.eventBus == nil {
		return
	}
	if _, err := s.eventBus.Subscribe(events.WorkflowCompletionRetryRequested, s.handleWorkflowCompletionRetryRequested); err != nil {
		s.logger.Error("failed to subscribe to workflow completion retry requests", zap.Error(err))
	}
}

func (s *Service) handleWorkflowCompletionRetryRequested(ctx context.Context, event *bus.Event) error {
	if event == nil {
		return nil
	}
	data, ok := event.Data.(map[string]string)
	if !ok || data["task_id"] == "" {
		return nil
	}
	taskID := data["task_id"]
	if s.workflowCompletionStateStore == nil {
		return nil
	}
	state, err := s.workflowCompletionStateStore.GetWorkflowCompletionEvaluation(ctx, taskID)
	if err != nil {
		return err
	}
	if state == nil || state.State != models.WorkflowCompletionStateReserved || state.OwnerSessionID == "" {
		return nil
	}
	go s.runWorkflowCompletionRetry(context.WithoutCancel(ctx), taskID, state)
	return nil
}

func (s *Service) runWorkflowCompletionRetry(ctx context.Context, taskID string, requested *models.WorkflowCompletionEvaluation) {
	session, current := s.currentWorkflowCompletionRetrySession(ctx, taskID, requested)
	if !current {
		return
	}
	if requested.OwnerTurnID != "" {
		ctx = models.WithWorkflowCompletionTurnID(ctx, taskID, session.ID, requested.OwnerTurnID)
	}
	cause := turnCompletionCauseAgentTurn
	if requested.Cause == string(turnCompletionCauseUserCancellation) {
		cause = turnCompletionCauseUserCancellation
	}
	if !s.processOnTurnCompleteViaEngineWithCause(ctx, taskID, session, cause) {
		s.logger.Info("workflow completion retry remains pending", zap.String("task_id", taskID))
	}
}

func (s *Service) currentWorkflowCompletionRetrySession(
	ctx context.Context,
	taskID string,
	requested *models.WorkflowCompletionEvaluation,
) (*models.TaskSession, bool) {
	if requested == nil || s.workflowStepGetter == nil {
		return nil, false
	}
	if !s.workflowCompletionRetryTaskMatches(ctx, taskID, requested) {
		return nil, false
	}
	session, current := s.workflowCompletionRetrySession(ctx, taskID, requested.OwnerSessionID)
	if !current || !s.workflowCompletionRetryEntryMatches(ctx, taskID, requested) ||
		!s.workflowCompletionRetryPolicyMatches(ctx, requested) {
		return nil, false
	}
	return session, true
}

func (s *Service) workflowCompletionRetryTaskMatches(
	ctx context.Context,
	taskID string,
	requested *models.WorkflowCompletionEvaluation,
) bool {
	task, err := s.repo.GetTask(ctx, taskID)
	return err == nil && task != nil && task.WorkflowID == requested.WorkflowID && task.WorkflowStepID == requested.StepID
}

func (s *Service) workflowCompletionRetrySession(
	ctx context.Context,
	taskID, sessionID string,
) (*models.TaskSession, bool) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != taskID {
		return nil, false
	}
	return session, true
}

func (s *Service) workflowCompletionRetryEntryMatches(
	ctx context.Context,
	taskID string,
	requested *models.WorkflowCompletionEvaluation,
) bool {
	entryReader, ok := s.repo.(workflowTaskStepEntryReader)
	if !ok {
		return false
	}
	workflowID, stepID, entryID, err := entryReader.GetTaskWorkflowStepEntry(ctx, taskID)
	return err == nil && workflowID == requested.WorkflowID && stepID == requested.StepID && entryID == requested.EntryID
}

func (s *Service) workflowCompletionRetryPolicyMatches(
	ctx context.Context,
	requested *models.WorkflowCompletionEvaluation,
) bool {
	step, err := s.workflowStepGetter.GetStep(ctx, requested.StepID)
	return err == nil && step != nil && step.UpdatedAt.Equal(requested.PolicyUpdatedAt)
}
