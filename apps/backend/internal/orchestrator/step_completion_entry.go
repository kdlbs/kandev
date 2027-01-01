package orchestrator

import (
	"context"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"go.uber.org/zap"
)

func (s *Service) withWorkflowSessionOwnerGuardForCompletion(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
) (context.Context, bool) {
	if task == nil || session == nil || step == nil || task.WorkflowStepID != step.ID {
		return ctx, false
	}
	if task.Metadata == nil {
		return ctx, true
	}
	if _, exists := task.Metadata[models.MetaKeyWorkflowSessionRoute]; !exists {
		return ctx, true
	}
	route, valid := models.LoadWorkflowSessionRoute(task.Metadata)
	if !valid {
		return ctx, false
	}
	if route.DestinationStepID != step.ID {
		return ctx, true
	}
	return s.withCommittedWorkflowSessionOwnerGuard(ctx, task, session, step, route)
}

func (s *Service) withCommittedWorkflowSessionOwnerGuard(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	route models.WorkflowSessionRoute,
) (context.Context, bool) {
	entryID, valid := s.committedWorkflowOwnerEntry(ctx, task.ID, step.ID, session.ID, route)
	if !valid {
		return ctx, false
	}
	turnID := strings.TrimSpace(models.WorkflowCompletionTurnIDFromContext(ctx, task.ID, session.ID))
	if step.AutoAdvanceRequiresSignal {
		signalTurnID, validSignal := workflowSessionOwnerSignalTurn(session, step.ID, entryID, route.OwnerEpoch)
		if !validSignal {
			return ctx, false
		}
		turnID = signalTurnID
	}
	if turnID == "" {
		return ctx, false
	}
	if expected, guarded := models.WorkflowStepTransitionGuardFromContext(ctx, task.ID, step.ID); guarded {
		if expected != entryID {
			return ctx, false
		}
	} else {
		ctx = models.WithWorkflowStepTransitionGuard(ctx, task.ID, step.ID, entryID)
	}
	ctx = models.WithWorkflowSessionOwnerGuard(ctx, task.ID, step.ID, models.WorkflowSessionOwnerGuard{
		EntryID: entryID, OwnerEpoch: route.OwnerEpoch, SessionID: session.ID, TurnID: turnID,
	})
	return ctx, true
}

// committedWorkflowOwnerEntry returns the current step entry when sessionID is
// the committed owner of it.
func (s *Service) committedWorkflowOwnerEntry(
	ctx context.Context,
	taskID, stepID, sessionID string,
	route models.WorkflowSessionRoute,
) (int64, bool) {
	if route.Phase != workflowSessionRouteCommitted || route.OwnerEpoch == 0 ||
		!route.OwnerEntryIDSet || route.DestinationID == "" || route.DestinationID != sessionID {
		return 0, false
	}
	return s.currentWorkflowOwnerEntry(ctx, taskID, stepID, route)
}

// workflowOwnerLacksSignal reports whether the owner guard refuses this session
// only because it has no matching completion signal. Any other refusal is not a
// decision about the turn.
func (s *Service) workflowOwnerLacksSignal(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
) bool {
	if task == nil || task.WorkflowStepID != step.ID || !step.AutoAdvanceRequiresSignal {
		return false
	}
	route, valid := models.LoadWorkflowSessionRoute(task.Metadata)
	if !valid || route.DestinationStepID != step.ID {
		return false
	}
	entryID, owner := s.committedWorkflowOwnerEntry(ctx, task.ID, step.ID, session.ID, route)
	if !owner {
		return false
	}
	_, signaled := workflowSessionOwnerSignalTurn(session, step.ID, entryID, route.OwnerEpoch)
	return !signaled
}

func (s *Service) currentWorkflowOwnerEntry(ctx context.Context, taskID, stepID string, route models.WorkflowSessionRoute) (int64, bool) {
	entryReader, ok := s.repo.(workflowTaskStepEntryReader)
	if !ok {
		return 0, false
	}
	_, currentStepID, entryID, err := entryReader.GetTaskWorkflowStepEntry(ctx, taskID)
	return entryID, err == nil && currentStepID == stepID && entryID == route.OwnerEntryID
}

func workflowSessionOwnerSignalTurn(
	session *models.TaskSession,
	stepID string,
	entryID int64,
	ownerEpoch uint64,
) (string, bool) {
	signal, hasSignal := models.LoadPendingStepSignal(session.Metadata)
	if !hasSignal || !signal.MatchesWorkflowEntry(stepID, entryID) ||
		signal.WorkflowSessionOwnerEpoch != ownerEpoch || signal.SourceTurnID == "" {
		return "", false
	}
	return signal.SourceTurnID, true
}

func (s *Service) matchingStepCompletionSignal(ctx context.Context, taskID, stepID string, session *models.TaskSession) (*models.PendingStepCompletionSignal, bool) {
	return matchingWorkflowSignal(ctx, s.repo, taskID, stepID, session)
}

func matchingWorkflowSignal(ctx context.Context, repo sessionExecutorStore, taskID, stepID string, session *models.TaskSession) (*models.PendingStepCompletionSignal, bool) {
	signal, has := models.LoadPendingStepSignal(session.Metadata)
	if !has || signal.StepID != stepID {
		return nil, false
	}
	if guard, completion := models.WorkflowStepCompletionGuardFromContext(ctx, taskID, stepID); completion {
		return &signal, completionSignalMatchesGuard(ctx, signal, guard, taskID, stepID)
	}
	if expected, guarded := models.WorkflowStepTransitionGuardFromContext(ctx, taskID, stepID); guarded {
		return &signal, signal.MatchesWorkflowEntry(stepID, expected)
	}
	reader, ok := repo.(workflowTaskStepEntryReader)
	if !ok {
		return &signal, signal.WorkflowStepTransitionID == nil
	}
	_, currentStep, entry, err := reader.GetTaskWorkflowStepEntry(ctx, taskID)
	if err != nil {
		return nil, false
	}
	return &signal, currentStep == stepID && signal.MatchesWorkflowEntry(stepID, entry)
}

// completionSignalMatchesGuard keeps the entry fence and adds exact accepted-
// signal identity when the guard carries one.
func completionSignalMatchesGuard(ctx context.Context, signal models.PendingStepCompletionSignal, guard models.WorkflowStepCompletionGuard, taskID, stepID string) bool {
	if expected, guarded := models.WorkflowStepTransitionGuardFromContext(ctx, taskID, stepID); guarded && !signal.MatchesWorkflowEntry(stepID, expected) {
		return false
	}
	if guard.ExpectedTurnID != "" && signal.SourceTurnID != guard.ExpectedTurnID {
		return false
	}
	return guard.SignalID == "" || signal.SignalID == guard.SignalID
}

func (s *Service) withStepCompletionEntryGuard(ctx context.Context, taskID string, session *models.TaskSession, step *wfmodels.WorkflowStep, cause turnCompletionCause) context.Context {
	if cause == turnCompletionCauseUserCancellation || !step.AutoAdvanceRequiresSignal {
		return ctx
	}
	if authorization, ok := nativeAsyncStepCompletionAuthorizationFromContext(ctx); ok &&
		authorization.taskID == taskID && authorization.stepID == step.ID {
		return models.WithWorkflowStepCompletionSignalAndTurnGuard(
			ctx, taskID, step.ID, authorization.entryID, authorization.sessionID,
			authorization.signalID, authorization.closedTurnID,
		)
	}
	signal, ok := models.LoadPendingStepSignal(session.Metadata)
	if !ok {
		return ctx
	}
	entry := int64(0)
	if signal.WorkflowStepTransitionID != nil {
		entry = *signal.WorkflowStepTransitionID
	}
	if signal.SignalID != "" && session.ID != "" {
		return models.WithWorkflowStepCompletionSignalGuard(ctx, taskID, step.ID, entry, session.ID, signal.SignalID)
	}
	return models.WithWorkflowStepCompletionGuard(ctx, taskID, step.ID, entry)
}

// clearConsumedStepSignal only removes the observed bag value. A delayed source
// transition must leave a successor entry's completion signal untouched.
func (s *Service) clearConsumedStepSignal(ctx context.Context, session *models.TaskSession) {
	expected, present := session.Metadata[models.SessionMetaKeyPendingStepCompletion]
	if !present || expected == nil {
		return
	}
	setter, ok := s.repo.(interface {
		SetSessionMetadataKeyIfJSONValue(context.Context, string, string, interface{}, interface{}) (bool, error)
	})
	if !ok {
		return
	}
	removed, err := setter.SetSessionMetadataKeyIfJSONValue(ctx, session.ID, models.SessionMetaKeyPendingStepCompletion, expected, nil)
	if err != nil {
		s.logger.Warn("failed to clear consumed completion signal", zap.String("session_id", session.ID), zap.Error(err))
		return
	}
	if removed {
		delete(session.Metadata, models.SessionMetaKeyPendingStepCompletion)
	}
}

func guardedStepCompletionMove(ctx context.Context, repo sessionExecutorStore, task *models.Task, fromStepID string, target *wfmodels.WorkflowStep) (bool, error) {
	if target == nil {
		return false, fmt.Errorf("completion target step is unavailable")
	}
	if effect := workflowEffectFromContext(ctx); effect != nil {
		writer, ok := repo.(workflowMoveAdmissionCASEffectRepository)
		if !ok {
			return false, fmt.Errorf("entry-aware delivery transition is unavailable")
		}
		return writer.UpdateTaskWithWorkflowStepAdmissionIfAtStepAndEffect(ctx, task, fromStepID, target.ID, target.WIPLimit, effect)
	}
	writer, ok := repo.(workflowMoveAdmissionCASRepository)
	if !ok {
		return false, fmt.Errorf("entry-aware workflow transition is unavailable")
	}
	return writer.UpdateTaskWithWorkflowStepAdmissionIfAtStep(ctx, task, fromStepID, target.ID, target.WIPLimit)
}
