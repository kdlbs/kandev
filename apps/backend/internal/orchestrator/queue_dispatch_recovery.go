package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"go.uber.org/zap"
)

const unknownQueueDispatchRecoveryReason = "unknown_queue_dispatch_outcome"

func (s *Service) reconcilePendingQueueDispatchesOnStartup(ctx context.Context) error {
	if s.messageQueue == nil || !s.messageQueue.PendingQueueDispatchPersistenceAvailable() {
		return nil
	}
	pending, err := s.messageQueue.ListPendingQueueDispatches(ctx)
	if err != nil {
		return fmt.Errorf("list pending queue dispatches: %w", err)
	}
	for i := range pending {
		dispatch := &pending[i]
		msg := &dispatch.Message
		settled, err := s.settleConfirmedQueueClaim(ctx, dispatch)
		if err != nil {
			return err
		}
		if settled {
			continue
		}
		_, findErr := s.messageQueue.FindEntryByID(ctx, msg.ID)
		switch {
		case findErr == nil:
			if err := s.messageQueue.DeletePendingQueueDispatch(ctx, msg); err != nil {
				return fmt.Errorf("acknowledge restored queue dispatch %s: %w", msg.ID, err)
			}
		case errors.Is(findErr, messagequeue.ErrEntryNotFound):
			handled, recoverErr := s.recoverAutomaticUnsentClaim(ctx, dispatch)
			if recoverErr != nil {
				s.logger.Debug("automatic queued request recovery remains parked", zap.String("session_id", msg.SessionID), zap.Error(recoverErr))
			}
			if handled {
				continue
			}
			if _, supported := s.repo.(sessionRecoveryBlockStore); !supported {
				// Focused legacy compositions do not own the canonical task
				// repository. Preserve their historical recovery behavior, while
				// production wiring remains fail-closed through the block below.
				if _, restoreErr := s.messageQueue.RestoreMessage(context.WithoutCancel(ctx), msg); restoreErr != nil {
					return fmt.Errorf("restore pending queue dispatch %s: %w", msg.ID, restoreErr)
				}
				continue
			}
			if err := s.blockUnknownQueueDispatch(ctx, msg.SessionID); err != nil {
				return fmt.Errorf("park pending queue dispatch %s for recovery: %w", msg.ID, err)
			}
			s.logger.Warn("parked queued dispatch with unknown pre-crash delivery outcome",
				zap.String("entry_id", msg.ID),
				zap.String("session_id", msg.SessionID),
				zap.String("task_id", msg.TaskID))
		default:
			return fmt.Errorf("locate pending queue dispatch %s: %w", msg.ID, findErr)
		}
	}
	return nil
}

// A previous startup may have parked the entire session. Resolve its queue
// block before deleting the last proven claim so a crash can repeat cleanup.
func (s *Service) resolveCompletedQueueBlock(ctx context.Context, claim *messagequeue.PendingQueueDispatch) error {
	msg := &claim.Message
	store, ok := s.repo.(sessionRecoveryBlockStore)
	if !ok {
		return nil
	}
	blocks, err := s.listHistoryContinuationBlocks(ctx, msg.SessionID)
	if err != nil {
		return err
	}
	for _, block := range blocks {
		if block.Reason != unknownQueueDispatchRecoveryReason || block.ConsumerReference != "queue_dispatch" {
			continue
		}
		last, err := s.lastPendingQueueClaim(ctx, claim)
		if err != nil || !last {
			return err
		}
		if _, err := store.ResolveSessionRecoveryBlock(ctx, block.ID, "delivery_completed", time.Now().UTC()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) lastPendingQueueClaim(ctx context.Context, claim *messagequeue.PendingQueueDispatch) (bool, error) {
	pending, err := s.messageQueue.ListPendingQueueDispatches(ctx)
	if err != nil {
		return false, err
	}
	found := false
	for _, other := range pending {
		if other.Message.SessionID != claim.Message.SessionID || other.Accepted {
			continue
		}
		if other.Message.ID != claim.Message.ID || other.SubmissionID != claim.SubmissionID ||
			other.Protocol != claim.Protocol || other.PayloadHash != claim.PayloadHash {
			return false, nil
		}
		found = true
	}
	return found, nil
}

// A completed RPC can outlive its terminal effect and queue cleanup.
func (s *Service) completedQueueDispatch(ctx context.Context, claim *messagequeue.PendingQueueDispatch) (bool, error) {
	if claim.Protocol != messagequeue.DeliveryProtocolV1 || claim.SubmissionID == "" || claim.PayloadHash == "" {
		return false, nil
	}
	store, ok := s.repo.(repository.AgentDeliveryRepository)
	if !ok {
		return false, nil
	}
	msg := &claim.Message
	runtime := agentDeliverySubmissionRuntime{store: store, id: normalizeDeliverySubmissionID(claim.SubmissionID)}
	sub, err := runtime.submissionMetadata(ctx)
	if errors.Is(err, repository.ErrAgentDeliverySubmissionNotFound) || errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !matchesTerminalQueueDispatch(claim, sub) || sub.State != models.DeliverySubmissionCompleted || sub.Outcome != "completed" {
		return false, nil
	}
	session, err := s.repo.GetTaskSession(ctx, msg.SessionID)
	if errors.Is(err, models.ErrTaskSessionNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if session == nil || session.TaskID != msg.TaskID {
		return false, nil
	}
	incarnation := session.QueueIncarnationID
	if incarnation == "" {
		incarnation = session.ID
	}
	if sub.IncarnationID != incarnation {
		return false, nil
	}
	generation, err := s.currentDeliveryGeneration(ctx, session, incarnation)
	return generation == sub.HarnessGeneration && generation == sub.OwnerGeneration, err
}

// restorePendingQueueDispatchesForRecovery releases queue claims only after an
// operator has completed an explicit session recovery action. Startup never
// calls this helper: an unknown pre-crash outcome remains parked until that
// action provides the authorization to make the original queue entry visible.
func (s *Service) restorePendingQueueDispatchesForRecovery(ctx context.Context, sessionID string) error {
	if s.messageQueue == nil || sessionID == "" {
		return nil
	}
	if s.messageQueue.PendingQueueDispatchPersistenceAvailable() {
		pending, err := s.messageQueue.ListPendingQueueDispatches(ctx)
		if err != nil {
			return fmt.Errorf("list pending queue dispatches for recovery: %w", err)
		}
		for i := range pending {
			if err := s.restoreOneQueueDispatchForRecovery(ctx, sessionID, &pending[i]); err != nil {
				return err
			}
		}
	}
	if err := s.restorePendingSendNowClaimsForRecovery(ctx, sessionID); err != nil {
		return fmt.Errorf("release parked Send Now work after session recovery: %w", err)
	}
	s.PublishQueueStatusEvent(ctx, sessionID)
	return nil
}

func (s *Service) restoreOneQueueDispatchForRecovery(
	ctx context.Context,
	sessionID string,
	claim *messagequeue.PendingQueueDispatch,
) error {
	if claim == nil || claim.Message.SessionID != sessionID {
		return nil
	}
	if claim.Accepted {
		if err := s.messageQueue.DeletePendingQueueDispatch(ctx, &claim.Message); err != nil {
			return fmt.Errorf("acknowledge recovered queue dispatch %s: %w", claim.Message.ID, err)
		}
		return nil
	}
	_, findErr := s.messageQueue.FindEntryByID(ctx, claim.Message.ID)
	if findErr == nil {
		if err := s.messageQueue.DeletePendingQueueDispatch(ctx, &claim.Message); err != nil {
			return fmt.Errorf("clear duplicate recovered queue dispatch %s: %w", claim.Message.ID, err)
		}
		return nil
	}
	if !errors.Is(findErr, messagequeue.ErrEntryNotFound) {
		return fmt.Errorf("locate recovered queue dispatch %s: %w", claim.Message.ID, findErr)
	}
	if _, err := s.messageQueue.RestoreMessage(context.WithoutCancel(ctx), &claim.Message); err != nil {
		return fmt.Errorf("restore recovered queue dispatch %s: %w", claim.Message.ID, err)
	}
	return nil
}

func (s *Service) settleConfirmedQueueClaim(ctx context.Context, claim *messagequeue.PendingQueueDispatch) (bool, error) {
	msg := &claim.Message
	if claim.Accepted {
		if err := s.messageQueue.DeletePendingQueueDispatch(ctx, msg); err != nil {
			return false, fmt.Errorf("acknowledge accepted queue dispatch %s: %w", msg.ID, err)
		}
		return true, nil
	}
	completed, err := s.completedQueueDispatch(ctx, claim)
	if err != nil {
		return false, fmt.Errorf("verify queue dispatch %s: %w", msg.ID, err)
	}
	if !completed {
		return false, nil
	}
	if err := s.resolveCompletedQueueBlock(ctx, claim); err != nil {
		return false, fmt.Errorf("resolve completed queue dispatch %s: %w", msg.ID, err)
	}
	if err := s.messageQueue.AcknowledgeDurablePendingQueueDispatch(ctx, msg); err != nil {
		return false, fmt.Errorf("acknowledge completed queue dispatch %s: %w", msg.ID, err)
	}
	return true, nil
}

func (s *Service) blockUnknownQueueDispatch(ctx context.Context, sessionID string) error {
	return s.recordSessionRecoveryBlock(ctx, sessionID, "queue_dispatch", &sessionRecoveryRequiredError{
		Block: &models.SessionRecoveryBlock{Reason: unknownQueueDispatchRecoveryReason},
	})
}
