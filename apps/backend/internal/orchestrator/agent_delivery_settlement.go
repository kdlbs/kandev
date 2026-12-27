package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
)

func (s *Service) reconcileAgentDeliverySettlements(ctx context.Context, sessionID string) error {
	settlements, ok := s.repo.(repository.AgentDeliverySettlementRepository)
	if !ok {
		return nil
	}
	effects, err := s.pendingDeliverySettlements(ctx, settlements, sessionID)
	if err != nil {
		return fmt.Errorf("list pending delivery terminal settlements: %w", err)
	}
	submissions, ok := s.repo.(repository.AgentDeliveryRepository)
	if !ok && len(effects) > 0 {
		return errors.New("agent delivery submission repository is unavailable")
	}
	for _, effect := range effects {
		if effect != nil {
			if err := s.settleAgentDeliveryEffect(ctx, settlements, submissions, effect); err != nil {
				return err
			}
		}
	}
	if sessionID != "" {
		// Completed effects in older installations can still leave a stale
		// coarse row. The current persisted terminal binding is the only
		// candidate, so this never scans historical event payloads.
		return s.convergeSettledDeliverySessionState(ctx, sessionID, nil)
	}
	candidates, err := settlements.ListSettledAgentDeliverySessionStateCandidates(ctx, 200)
	if err != nil {
		return fmt.Errorf("list settled delivery session state candidates: %w", err)
	}
	for _, candidate := range candidates {
		if candidate == nil {
			continue
		}
		if err := s.convergeSettledDeliverySessionState(ctx, candidate.SessionID, candidate); err != nil {
			s.logger.Warn("failed to converge settled delivery session state",
				zap.String("session_id", candidate.SessionID), zap.Error(err))
		}
	}
	return nil
}

func (s *Service) settleQueuedDeliveryPredecessor(ctx context.Context, taskID, sessionID string, effect *models.AgentDeliveryEffect) error {
	ctx = withSettledDeliverySessionStateConvergenceSkipped(context.WithoutCancel(ctx))
	// The queue owns the successor, so this terminal intentionally has no workflow transition.
	if err := s.recordNotRequiredDeliveryWorkflowOutcome(ctx, taskID, effect); err != nil {
		return err
	}
	return s.reconcileAgentDeliverySettlements(ctx, sessionID)
}

func (s *Service) settleAgentDeliveryEffect(
	ctx context.Context,
	settlements repository.AgentDeliverySettlementRepository,
	submissions repository.AgentDeliveryRepository,
	effect *models.AgentDeliveryEffect,
) error {
	outcome := models.DeliverySubmissionState(effect.Outcome)
	if !validTerminalDeliveryOutcome(outcome) {
		return fmt.Errorf("terminal settlement %q has invalid outcome %q", effect.EffectKey, effect.Outcome)
	}
	settled, blocksChanged, err := settlements.SettleAgentDeliveryTerminalWithChanges(
		ctx, effect.StreamID, effect.Sequence, outcome, time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("settle delivery terminal %q: %w", effect.EffectKey, err)
	}
	if !settled {
		return nil
	}
	// A committed block change remains visible even if later claim cleanup fails.
	if blocksChanged {
		defer s.publishAgentDeliveryRecoveryState(ctx, effect.SessionID)
	}
	submission, err := submissions.GetAgentDeliverySubmission(ctx, effect.SubmissionID)
	if err != nil {
		return fmt.Errorf("load terminal submission %q: %w", effect.SubmissionID, err)
	}
	if submission.SessionID != effect.SessionID || submission.IncarnationID != effect.IncarnationID ||
		submission.HarnessGeneration != effect.HarnessGeneration {
		return fmt.Errorf("terminal submission %q owner changed before queue settlement", effect.SubmissionID)
	}
	if err := s.acknowledgeTerminalDeliveryClaims(ctx, effect, submission); err != nil {
		return fmt.Errorf("settle queue claim for terminal submission %q: %w", effect.SubmissionID, err)
	}
	noticeChanged, err := s.clearAgentDeliveryRecovery(
		ctx, effect.SessionID, effect.IncarnationID, effect.SubmissionID, effect.HarnessGeneration,
	)
	if err != nil {
		return fmt.Errorf("clear settled recovery notice for submission %q: %w", effect.SubmissionID, err)
	}
	if noticeChanged && !blocksChanged {
		s.publishAgentDeliveryRecoveryState(ctx, effect.SessionID)
	}
	if err := s.convergeSettledDeliverySessionState(
		ctx, effect.SessionID, deliverySessionStateRequestFromEffect(effect),
	); err != nil {
		return fmt.Errorf("converge settled session state for submission %q: %w", effect.SubmissionID, err)
	}
	if _, err := settlements.CompleteAgentDeliveryTerminalSettlement(ctx, effect.EffectKey, time.Now().UTC()); err != nil {
		return fmt.Errorf("complete delivery terminal outbox %q: %w", effect.EffectKey, err)
	}
	return nil
}

func validTerminalDeliveryOutcome(outcome models.DeliverySubmissionState) bool {
	return outcome == models.DeliverySubmissionCompleted || outcome == models.DeliverySubmissionFailed ||
		outcome == models.DeliverySubmissionCancelled
}

func (s *Service) acknowledgeTerminalDeliveryClaims(
	ctx context.Context,
	effect *models.AgentDeliveryEffect,
	submission *models.AgentDeliverySubmission,
) error {
	dispatchAttemptID := submission.DispatchAttemptID
	if s.messageQueue == nil || dispatchAttemptID == "" {
		return nil
	}
	queueChanged, err := s.acknowledgeTerminalQueueDispatches(ctx, submission)
	if err != nil {
		return err
	}
	sendNowChanged, err := s.acknowledgeTerminalSendNowClaims(ctx, effect.SessionID, dispatchAttemptID)
	if err != nil {
		return err
	}
	if queueChanged || sendNowChanged {
		s.PublishQueueStatusEvent(ctx, effect.SessionID)
	}
	return nil
}

func (s *Service) acknowledgeTerminalQueueDispatches(
	ctx context.Context,
	submission *models.AgentDeliverySubmission,
) (bool, error) {
	if !s.messageQueue.PendingQueueDispatchPersistenceAvailable() {
		return false, nil
	}
	pending, err := s.messageQueue.ListPendingQueueDispatches(ctx)
	if err != nil {
		return false, err
	}
	changed := false
	for i := range pending {
		claim := &pending[i]
		if !matchesTerminalQueueDispatch(claim, submission) {
			continue
		}
		if err := s.messageQueue.AcknowledgeDurablePendingQueueDispatch(ctx, &claim.Message); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}

func matchesTerminalQueueDispatch(claim *messagequeue.PendingQueueDispatch, sub *models.AgentDeliverySubmission) bool {
	return sub != nil && claim.Protocol == messagequeue.DeliveryProtocolV1 &&
		claim.SubmissionID != "" && claim.SubmissionID == sub.DispatchAttemptID &&
		normalizeDeliverySubmissionID(claim.SubmissionID) == sub.ID && claim.Message.SessionID == sub.SessionID &&
		claim.PayloadHash != "" && claim.PayloadHash == sub.PayloadHash
}

func (s *Service) acknowledgeTerminalSendNowClaims(
	ctx context.Context,
	sessionID, dispatchAttemptID string,
) (bool, error) {
	if !s.messageQueue.PendingSendNowClaimPersistenceAvailable() {
		return false, nil
	}
	pending, err := s.messageQueue.ListPendingSendNowClaims(ctx)
	if err != nil {
		return false, err
	}
	changed := false
	for i := range pending {
		claim := &pending[i].Claim
		if claim.Identity.SessionID != sessionID || claim.DeliverySubmissionID != dispatchAttemptID {
			continue
		}
		if err := s.acknowledgeSendNowClaim(ctx, claim); err != nil {
			return false, err
		}
		changed = true
	}
	if changed {
		return true, nil
	}
	return false, nil
}

func (s *Service) pendingDeliverySettlements(
	ctx context.Context, settlements repository.AgentDeliverySettlementRepository, sessionID string,
) ([]*models.AgentDeliveryEffect, error) {
	if sessionID != "" {
		return settlements.ListPendingAgentDeliverySettlements(ctx, sessionID)
	}

	// A crash can leave a claim after the terminal's blocks have been resolved.
	// These identities only select candidates. ACKs recheck the persisted claims.
	claims := make(map[models.DeliveryDispatch]struct{})
	if s.messageQueue != nil && s.messageQueue.PendingQueueDispatchPersistenceAvailable() {
		pending, err := s.messageQueue.ListPendingQueueDispatches(ctx)
		if err != nil {
			return nil, fmt.Errorf("list pending queue dispatches: %w", err)
		}
		for i := range pending {
			c := &pending[i]
			if c.Protocol == messagequeue.DeliveryProtocolV1 && c.SubmissionID != "" {
				claims[models.DeliveryDispatch{SessionID: c.Message.SessionID, AttemptID: c.SubmissionID}] = struct{}{}
			}
		}
	}
	if s.messageQueue != nil && s.messageQueue.PendingSendNowClaimPersistenceAvailable() {
		pending, err := s.messageQueue.ListPendingSendNowClaims(ctx)
		if err != nil {
			return nil, fmt.Errorf("list pending Send Now claims: %w", err)
		}
		for i := range pending {
			c := &pending[i].Claim
			if c.DeliverySubmissionID != "" {
				claims[models.DeliveryDispatch{SessionID: c.Identity.SessionID, AttemptID: c.DeliverySubmissionID}] = struct{}{}
			}
		}
	}
	return settlements.ListStartupAgentDeliverySettlements(ctx, claims)
}
