package orchestrator

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
)

const workflowVerificationSourceChanged = "verification:source_changed"

type workflowWaitVerificationReader interface {
	GetTaskCompletionGate(context.Context, string) (*models.TaskCompletionGateSnapshot, error)
}

func (s *Service) subscribeWorkflowVerificationEvents() {
	if s.eventBus == nil {
		return
	}
	if _, err := s.eventBus.Subscribe(events.WorkflowVerificationUpdated, s.handleWorkflowVerificationUpdated); err != nil {
		s.logger.Error("failed to subscribe to workflow verification updates", zap.Error(err))
	}
}

func (s *Service) handleWorkflowVerificationUpdated(ctx context.Context, event *bus.Event) error {
	if event == nil {
		return nil
	}
	data, ok := event.Data.(map[string]string)
	if !ok || strings.TrimSpace(data["task_id"]) == "" {
		return nil
	}
	store, ok := s.workflowWaitStore()
	if !ok {
		return nil
	}
	waits, err := store.ListActiveWorkflowWaitsForTaskByKind(ctx,
		data["task_id"], models.WorkflowWaitKindVerification, 128)
	if err != nil {
		return nil
	}
	for _, wait := range waits {
		if wait == nil || wait.TaskID != data["task_id"] || wait.Kind != models.WorkflowWaitKindVerification {
			continue
		}
		s.reconcileWorkflowVerificationHint(ctx, store, wait, data, event)
	}
	return nil
}

func (s *Service) reconcileWorkflowVerificationHint(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
	data map[string]string,
	event *bus.Event,
) {
	cursor, hasCursor := workflowVerificationHintCursor(data, wait.CandidateRef)
	if hasCursor && cursor == wait.SourceCursor {
		return
	}
	hintKey := workflowHintKey(event, models.WorkflowWaitKindVerification)
	keyAttempts := wait.EvaluationBudget()
	totalAttempts := wait.EvaluationBudget()
	if hasCursor {
		hintKey = models.WorkflowWaitKindVerification + ":cursor:" + cursor
		keyAttempts = 1
		totalAttempts = wait.EvaluationBudget() - 1
		if totalAttempts < 1 {
			totalAttempts = 1
		}
	}
	now := time.Now().UTC()
	claimed, acquired, err := store.ClaimWorkflowWaitHintObservation(ctx, wait.WaitID, now, hintKey, keyAttempts, totalAttempts)
	if err != nil || !acquired {
		return
	}
	release := func() {
		_ = store.ReleaseWorkflowWaitEvaluation(ctx, claimed.WaitID, claimed.Version)
	}
	reader, ok := s.repo.(workflowWaitVerificationReader)
	if !ok {
		release()
		s.relayPrecheckedWorkflowVerificationEvent(ctx, store, wait, "verification:unsupported")
		return
	}
	gate, err := reader.GetTaskCompletionGate(ctx, claimed.TaskID)
	if err != nil {
		release()
		_, _ = store.MarkWorkflowWaitEventPending(ctx, claimed.WaitID, now)
		return
	}
	coalesced, resultRef := workflowVerificationHintOutcome(claimed, gate)
	release()
	if coalesced {
		return
	}
	s.relayPrecheckedWorkflowVerificationEvent(ctx, store, wait, resultRef)
}

func workflowVerificationHintOutcome(
	claimed *models.WorkflowWait,
	gate *models.TaskCompletionGateSnapshot,
) (coalesced bool, resultRef string) {
	criterion, found := findWorkflowVerificationGateCriterion(gate, claimed.CandidateRef)
	if !found || models.WorkflowVerificationSourceGeneration(claimed.TaskID, criterion) != claimed.SourceGeneration {
		return false, workflowVerificationSourceChanged
	}
	if models.WorkflowCompletionCriterionVerified(&criterion) {
		return false, models.WorkflowVerificationResultRef(criterion.ID)
	}
	if models.WorkflowVerificationWaitCursor(gate.Revision, criterion) == claimed.SourceCursor {
		return true, ""
	}
	return false, workflowVerificationSourceChanged
}

func (s *Service) relayPrecheckedWorkflowVerificationEvent(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
	resultRef string,
) {
	if settled := s.reconcilePrecheckedWorkflowVerificationEvent(ctx, store, wait, resultRef); settled != nil {
		s.relayWorkflowWait(ctx, store, settled)
	}
}

func workflowVerificationHintCursor(data map[string]string, candidateRef string) (string, bool) {
	raw := strings.TrimSpace(data["criterion_cursors"])
	if raw == "" {
		return "", false
	}
	var cursors map[string]string
	if err := json.Unmarshal([]byte(raw), &cursors); err != nil {
		return "", false
	}
	cursor, ok := cursors[candidateRef]
	return cursor, ok && strings.TrimSpace(cursor) != ""
}

func (s *Service) reconcilePrecheckedWorkflowVerificationEvent(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
	resultRef string,
) *models.WorkflowWait {
	now := time.Now().UTC()
	claimed, acquired, exhausted, err := claimWorkflowWaitForMode(ctx, store, wait.WaitID, now, workflowWaitClaimEvent)
	if err != nil {
		return nil
	}
	if exhausted {
		return settleWorkflowVerificationWait(ctx, store, wait.WaitID, claimed.Version, "verification:observation_budget_exhausted")
	}
	if !acquired {
		return s.retryWorkflowWaitEventPending(ctx, store, wait.WaitID, claimed, now,
			func(ctx context.Context, store workflowWaitRecoveryStore, current *models.WorkflowWait) *models.WorkflowWait {
				return s.reconcileWorkflowVerificationWait(ctx, store, current, workflowWaitClaimEvent)
			})
	}
	return settleWorkflowVerificationWait(ctx, store, wait.WaitID, claimed.Version, resultRef)
}

func (s *Service) reconcileActiveWorkflowVerificationWaits(ctx context.Context, store workflowWaitRecoveryStore) {
	waits, err := store.ListActiveWorkflowWaitsByKind(ctx, models.WorkflowWaitKindVerification, 128)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to list active verification waits", zap.Error(err))
		}
		return
	}
	for _, wait := range waits {
		if ctx.Err() != nil {
			return
		}
		if wait == nil {
			continue
		}
		if !wait.Deadline.After(time.Now().UTC()) {
			s.settleWorkflowWaitAndRelay(ctx, store, wait, models.WorkflowWaitStateExpired, "timeout", time.Now().UTC())
			continue
		}
		mode := workflowWaitClaimRestart
		if wait.PendingTerminalRefresh {
			mode = workflowWaitClaimEvent
		}
		if settled := s.reconcileWorkflowVerificationWait(ctx, store, wait, mode); settled != nil {
			s.relayWorkflowWait(ctx, store, settled)
		}
	}
}

func (s *Service) reconcileScheduledWorkflowVerificationWaits(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	now time.Time,
) {
	waits, err := store.ListDueWorkflowWaitsByKind(ctx, models.WorkflowWaitKindVerification, now, 128)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to list due verification waits", zap.Error(err))
		}
		return
	}
	for _, wait := range waits {
		if ctx.Err() != nil {
			return
		}
		if wait == nil {
			continue
		}
		mode := workflowWaitClaimScheduled
		if wait.PendingTerminalRefresh {
			mode = workflowWaitClaimEvent
		}
		if settled := s.reconcileWorkflowVerificationWait(ctx, store, wait, mode); settled != nil {
			s.relayWorkflowWait(ctx, store, settled)
		}
	}
}

func (s *Service) reconcileWorkflowVerificationWait(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
	mode workflowWaitClaimMode,
) *models.WorkflowWait {
	if wait == nil || wait.Kind != models.WorkflowWaitKindVerification {
		return nil
	}
	now := time.Now().UTC()
	claimed, acquired, exhausted, err := claimWorkflowWaitForMode(ctx, store, wait.WaitID, now, mode)
	if err != nil {
		return nil
	}
	if exhausted {
		return settleWorkflowVerificationWait(ctx, store, wait.WaitID, claimed.Version, "verification:observation_budget_exhausted")
	}
	if !acquired {
		if mode == workflowWaitClaimEvent {
			return s.retryWorkflowWaitEventPending(ctx, store, wait.WaitID, claimed, now,
				func(ctx context.Context, store workflowWaitRecoveryStore, current *models.WorkflowWait) *models.WorkflowWait {
					return s.reconcileWorkflowVerificationWait(ctx, store, current, workflowWaitClaimEvent)
				})
		}
		return nil
	}
	reader, ok := s.repo.(workflowWaitVerificationReader)
	if !ok {
		return settleWorkflowVerificationWait(ctx, store, wait.WaitID, claimed.Version, "verification:unsupported")
	}
	consumedEvent := mode == workflowWaitClaimEvent
	gate, err := reader.GetTaskCompletionGate(ctx, claimed.TaskID)
	if err != nil {
		releaseWorkflowWaitEvaluation(ctx, store, claimed.WaitID, claimed.Version, consumedEvent)
		return s.retryPendingWorkflowVerificationWait(ctx, store, claimed)
	}
	criterion, found := findWorkflowVerificationGateCriterion(gate, claimed.CandidateRef)
	if !found || models.WorkflowVerificationSourceGeneration(claimed.TaskID, criterion) != claimed.SourceGeneration {
		return settleWorkflowVerificationWait(ctx, store, wait.WaitID, claimed.Version, workflowVerificationSourceChanged)
	}
	if models.WorkflowCompletionCriterionVerified(&criterion) {
		return settleWorkflowVerificationWait(ctx, store, wait.WaitID, claimed.Version,
			models.WorkflowVerificationResultRef(criterion.ID))
	}
	currentCursor := models.WorkflowVerificationWaitCursor(gate.Revision, criterion)
	if currentCursor == claimed.SourceCursor {
		releaseWorkflowWaitEvaluation(ctx, store, wait.WaitID, claimed.Version, consumedEvent)
		return s.retryPendingWorkflowVerificationWait(ctx, store, claimed)
	}
	return settleWorkflowVerificationWait(ctx, store, wait.WaitID, claimed.Version, workflowVerificationSourceChanged)
}

func (s *Service) retryPendingWorkflowVerificationWait(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	claimed *models.WorkflowWait,
) *models.WorkflowWait {
	return s.retryPendingWorkflowWaitRecheck(ctx, store, claimed,
		func(ctx context.Context, store workflowWaitRecoveryStore, wait *models.WorkflowWait) *models.WorkflowWait {
			return s.reconcileWorkflowVerificationWait(ctx, store, wait, workflowWaitClaimEvent)
		})
}

func findWorkflowVerificationGateCriterion(
	gate *models.TaskCompletionGateSnapshot,
	criterionID string,
) (models.TaskCompletionCriterion, bool) {
	if gate == nil {
		return models.TaskCompletionCriterion{}, false
	}
	for _, criterion := range gate.Criteria {
		criterion.ID = strings.TrimSpace(criterion.ID)
		criterion.Description = strings.TrimSpace(criterion.Description)
		criterion.EvidenceSubject.Kind = strings.TrimSpace(criterion.EvidenceSubject.Kind)
		criterion.EvidenceSubject.ID = strings.TrimSpace(criterion.EvidenceSubject.ID)
		if criterion.ID == criterionID {
			return criterion, true
		}
	}
	return models.TaskCompletionCriterion{}, false
}

func settleWorkflowVerificationWait(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	waitID string,
	version int64,
	resultRef string,
) *models.WorkflowWait {
	settled, changed, err := store.SettleWorkflowWait(ctx, waitID, version,
		models.WorkflowWaitStateReady, resultRef, time.Now().UTC())
	if err == nil && changed {
		return settled
	}
	return nil
}

func verificationWorkflowWaitWakeMessage(wait *models.WorkflowWait) string {
	label := strings.TrimSpace(wait.SourceLabel)
	if label == "" {
		label = "the trusted verification source"
	}
	const suffix = " This event does not complete the workflow step."
	switch strings.TrimPrefix(wait.ResultRef, "verification:") {
	case workflowResultUnsupported:
		return label + " cannot be observed because trusted verification observation is unavailable on this runtime. Verify the criterion manually." + suffix
	case "observation_budget_exhausted":
		return label + " could not be observed within its bounded read budget. Check the verification evidence manually." + suffix
	case "source_changed":
		return label + " changed after discovery. Discover the current verification source and recheck evidence manually." + suffix
	default:
		return label + " has submitted verification evidence. Recheck the current criterion evidence before taking action." + suffix
	}
}
