package orchestrator

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"go.uber.org/zap"
)

func (s *Service) recordCompletionGateRefusal(ctx context.Context, taskID, fromStepID, sessionID string, err error) {
	if !errors.Is(err, repoerrors.ErrTaskCompletionGateBlocked) {
		return
	}
	s.markStepCompletionBlocked(ctx, taskID, fromStepID, sessionID, models.StepCompletionReasonTransitionRefused)

	// A refused move has no committed transition to settle its delivery.
	// Record the no-op against the original turn and source policy.
	effect := workflowEffectFromContext(ctx)
	if !isBoundAgentDeliveryWorkflowEffect(effect) || effect.WorkflowPolicyUpdatedAt == nil ||
		effect.TaskID != taskID || effect.SessionID != sessionID || effect.WorkflowStepID != fromStepID {
		return
	}
	source := &models.Task{ID: taskID, WorkflowID: effect.WorkflowID, WorkflowStepID: fromStepID}
	s.recordDeliveryWorkflowNoOp(ctx, source, effect, models.DeliveryWorkflowOutcomeNoAutomaticTransition)
}

// stepCompletionReceiptOutcomeWriter persists a bounded receipt outcome for one
// exact accepted signal. The SQLite repository implements it.
type stepCompletionReceiptOutcomeWriter interface {
	SetStepCompletionReceiptOutcome(ctx context.Context, sessionID, signalID, outcome, reason string) (bool, error)
}

// markStepCompletionBlocked records a safe refusal on the completion receipt
// that owns this source step. A missing guard or legacy signal without
// identity stays silent; only the accepted source can be marked.
func (s *Service) markStepCompletionBlocked(ctx context.Context, taskID, fromStepID, sessionID, reason string) {
	guard, ok := models.WorkflowStepCompletionGuardFromContext(ctx, taskID, fromStepID)
	if !ok || guard.SignalID == "" || guard.SessionID == "" {
		return
	}
	writer, ok := s.repo.(stepCompletionReceiptOutcomeWriter)
	if !ok {
		return
	}
	if _, err := writer.SetStepCompletionReceiptOutcome(ctx, guard.SessionID, guard.SignalID, models.StepCompletionOutcomeBlocked, reason); err != nil {
		s.logger.Warn("failed to record blocked step-completion outcome",
			zap.String("task_id", taskID),
			zap.String("session_id", guard.SessionID),
			zap.Error(err))
	}
}

// recordMissingSignalOutcome settles the delivery of a turn that ended on a
// signal-gated step without a matching completion signal. The turn caused no automatic
// transition. A later signal is evaluated without this turn's delivery effect,
// so the receipt cannot suppress it.
//
// The effect is keyed by turn. It is recorded only for a closed turn, because
// an open turn can still be completed by a native asynchronous terminal.
func (s *Service) recordMissingSignalOutcome(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
) {
	s.recordWorkflowEarlyStop(ctx, task, session, step)
	effect := workflowEffectFromContext(ctx)
	if !isBoundAgentDeliveryWorkflowEffect(effect) || effect.SessionID != session.ID ||
		!s.deliveryTurnClosedOnStep(ctx, effect, task, step) || s.workflowEntryPromptPendingForStep(ctx, task, step.ID) {
		return
	}
	guarded := workflowEffectFromContext(withWorkflowPolicy(ctx, task, step.UpdatedAt))
	s.recordDeliveryWorkflowNoOp(ctx, task, guarded, models.DeliveryWorkflowOutcomeNoAutomaticTransition)
}

// deliveryTurnClosedOnStep verifies the turn ended on the exact workflow step
// that it started on. A turn from another step, including an earlier visit to
// the same step, must stay unsettled.
func (s *Service) deliveryTurnClosedOnStep(
	ctx context.Context,
	effect *models.AgentDeliveryEffect,
	task *models.Task,
	step *wfmodels.WorkflowStep,
) bool {
	if s.turnService == nil || task == nil || step == nil {
		return false
	}
	turn, err := s.turnService.GetTurn(ctx, effect.TurnID)
	if err != nil || turn == nil || turn.CompletedAt == nil ||
		turn.TaskSessionID != effect.SessionID ||
		models.StringFromAny(turn.Metadata[models.TurnMetaKeyWorkflowStepIDAtStart]) != step.ID {
		return false
	}
	reader, ok := s.repo.(workflowTaskStepEntryReader)
	if !ok {
		return false
	}
	workflowID, currentStep, currentEntry, err := reader.GetTaskWorkflowStepEntry(ctx, task.ID)
	if err != nil || workflowID != task.WorkflowID || currentStep != step.ID {
		return false
	}
	raw, present := turn.Metadata[models.TurnMetaKeyWorkflowStepTransitionIDAtStart]
	if !present {
		return currentEntry == 0
	}
	turnEntry, valid := models.WorkflowEntryIDFromAny(raw)
	return valid && currentEntry == turnEntry
}

// hasPendingStepSignal reports a stored signal for stepID. When matching
// returns no signal although one is stored, the step entry could not be read
// and the signal is unverified.
func hasPendingStepSignal(session *models.TaskSession, stepID string) bool {
	signal, ok := models.LoadPendingStepSignal(session.Metadata)
	return ok && signal.StepID == stepID
}
