package orchestrator

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

func (s *Service) queueDrainBlockedByFixedProfile(ctx context.Context, sessionID string) bool {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || s.isDynamicPromptSession(session) {
		return false
	}
	suspension, known := s.fixedProfileSuspensionForSession(ctx, session)
	if !known || !suspension.Blocked() {
		return false
	}
	covered, claimed := s.fixedProfileAttemptState(session, suspension)
	if covered {
		// The permitted turn holds later entries without showing a new wait.
		return claimed
	}
	s.surfaceFixedProfileSuspension(ctx, sessionID, suspension)
	return true
}

func (s *Service) retainQueuedMessageForFixedProfile(
	ctx context.Context,
	callerSessionID string,
	queuedMsg *messagequeue.QueuedMessage,
	reservation *queuedDispatchReservation,
	userMessageRecorded bool,
	err error,
) bool {
	if queuedMsg == nil || !isFixedProfileSuspendedError(err) {
		return false
	}
	ctx = context.WithoutCancel(ctx)
	if userMessageRecorded {
		markQueuedUserMessageRecorded(queuedMsg)
	}
	switch {
	case queuedMsg.IsReservedDelivery():
		s.releaseFixedProfileQueuedDelivery(ctx, callerSessionID, queuedMsg, reservation)
	case reservation != nil && reservation.identity.SessionIncarnationID != "":
		s.restoreQueuedMessageForSession(ctx, reservation.identity, queuedMsg)
	default:
		s.restoreQueuedMessage(ctx, queuedMsg)
	}
	return true
}

func (s *Service) releaseFixedProfileQueuedDelivery(ctx context.Context, callerSessionID string, entry *messagequeue.QueuedMessage, reservation *queuedDispatchReservation) {
	if entry.IsDeliveryAttempted() || reservation == nil || reservation.identity.SessionIncarnationID == "" {
		return
	}
	if err := s.messageQueue.ReleaseQueuedDeliveryForSession(ctx, reservation.identity, entry); err != nil {
		if errors.Is(err, messagequeue.ErrSessionIdentityMismatch) {
			s.discardLifecycleReservationForReplacedSession(ctx, entry, reservation.identity)
			return
		}
		s.logger.Warn("could not release unattempted delivery after circuit refusal",
			zap.String("session_id", callerSessionID), zap.String("queue_id", entry.ID), zap.Error(err))
		return
	}
	s.publishQueueStatusEventForIdentity(ctx, reservation.identity)
}

// The existing admission sweep rechecks only recorded waits. No per-refusal
// timer or retry worker is created, and queue auto-run policy is unchanged.
func (s *Service) resumeFixedProfileWaits(ctx context.Context) {
	if s.messageQueue == nil || s.profileExecutionResolver == nil {
		return
	}
	s.reconcileFixedProfileAttempts(ctx)
	reader, ok := s.repo.(interface {
		ListFixedProfileWaitSessions(context.Context) ([]*models.TaskSession, error)
	})
	if !ok {
		return
	}
	sessions, err := reader.ListFixedProfileWaitSessions(ctx)
	if err != nil {
		return
	}
	for _, session := range sessions {
		s.resumeFixedProfileWait(ctx, session)
	}
}

func (s *Service) resumeFixedProfileWait(ctx context.Context, session *models.TaskSession) {
	resourceWait := fixedProfileWaitOf(session)
	automationWait, ok := session.Metadata[fixedProfileAutomationWaitKey].(map[string]interface{})
	if resourceWait == nil && (!ok || automationWait[waitIncarnationKey] != session.QueueIncarnationID) {
		if fixedProfileAttemptWaitOf(session) != nil {
			s.restoreDiscardedFixedAttempt(ctx, session)
		}
		return
	}
	suspension, known := s.fixedProfileSuspensionForSession(ctx, session)
	if known && suspension.Blocked() {
		// A permitted turn must not bring the notice back.
		if covered, _ := s.fixedProfileAttemptState(session, suspension); !covered && resourceWait != nil {
			s.surfaceFixedProfileSuspension(ctx, session.ID, suspension)
		}
		return
	}
	if owned, done := s.resumeFixedProfileAutomation(ctx, session); owned {
		if done {
			s.clearFinishedFixedProfileAutomationWait(ctx, session.ID)
		}
		return
	}
	if !s.clearFixedProfileQueueWait(ctx, session) {
		return
	}
	s.drainReleasedFixedProfileSession(ctx, session)
}

func (s *Service) clearFinishedFixedProfileAutomationWait(ctx context.Context, sessionID string) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || fixedProfileWaitOf(session) == nil {
		return
	}
	s.clearFixedProfileQueueWait(ctx, session)
}

func (s *Service) clearFixedProfileMetadataWait(ctx context.Context, sessionID, key string, wait interface{}) {
	remover, ok := s.repo.(interface {
		RemoveSessionMetadataKeyIfJSONValue(context.Context, string, string, interface{}) (bool, error)
	})
	if ok {
		_, _ = remover.RemoveSessionMetadataKeyIfJSONValue(ctx, sessionID, key, wait)
	}
}
