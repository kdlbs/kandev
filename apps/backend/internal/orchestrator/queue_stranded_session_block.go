package orchestrator

import (
	"context"
	"errors"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

// strandedWaitingSessionKind names why a promptable session has no launch owner.
type strandedWaitingSessionKind int

const (
	strandedWaitingNotStranded strandedWaitingSessionKind = iota
	strandedWaitingNoLaunchOwner
)

// strandedWaitingSession reports whether a promptable session has no durable
// evidence of a future launch that could drain its queue. It applies only to
// WAITING_FOR_INPUT, IDLE and COMPLETED — the promptable states in
// checkSessionPromptable. A missing executors_running row alone is not enough:
// each of these facts proves a launch is still coming and keeps retrying the
// queued dispatch:
//
//   - a ceiling deferral whose destination is this session (a sweep will replay it)
//   - a resume attempt currently in flight (another caller owns startup)
//   - a starting dynamic route claim the orphan sweep has not released yet
//   - a stopped-sandbox activation requirement (an explicit activation
//     relaunches the session) — including any task whose destination cannot be
//     identified, which autoResumeEligibility fails closed on
//
// A stopped sandbox is excluded before the row lookup so the guard keeps the
// explicit-activation requirement visible — the queue stays parked behind the
// sandbox banner, never reserved into the ensure loop. Read errors fail open
// (not stranded) so a transient lookup failure cannot park a live launch.
func (s *Service) strandedWaitingSession(ctx context.Context, session *models.TaskSession) strandedWaitingSessionKind {
	if session == nil {
		return strandedWaitingNotStranded
	}
	switch session.State {
	case models.TaskSessionStateWaitingForInput,
		models.TaskSessionStateIdle,
		models.TaskSessionStateCompleted:
	default:
		return strandedWaitingNotStranded
	}
	if s == nil || s.repo == nil {
		return strandedWaitingNotStranded
	}

	_, lookupErr := s.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	if lookupErr == nil {
		return strandedWaitingNotStranded
	}
	if !errors.Is(lookupErr, models.ErrExecutorRunningNotFound) {
		return strandedWaitingNotStranded
	}

	if s.stoppedSandboxRequiresActivation(ctx, session) {
		return strandedWaitingNotStranded
	}

	task, err := s.repo.GetTask(ctx, session.TaskID)
	if err != nil || task == nil {
		return strandedWaitingNotStranded
	}
	if _, blocked := s.autoResumeEligibility(ctx, task, session); blocked != "" {
		return strandedWaitingNotStranded
	}

	if _, active := s.resumeAttemptStore().current(session.ID); active {
		return strandedWaitingNotStranded
	}

	if isStartingRouteClaim(session) {
		return strandedWaitingNotStranded
	}

	return strandedWaitingNoLaunchOwner
}

// queueDrainBlockedByStrandedSession reports whether an automatic queue drain
// must leave the head entry in place because the session has no launch owner.
// Leaving the entry queued keeps it visible with the session's recovery
// surfaces; a later explicit relaunch or route action drains it again.
func (s *Service) queueDrainBlockedByStrandedSession(ctx context.Context, sessionID string) bool {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return false
	}
	if s.strandedWaitingSession(ctx, session) == strandedWaitingNotStranded {
		return false
	}
	s.logger.Info("skipping queue drain: session has no launch owner",
		zap.String("session_id", sessionID),
		zap.String("session_state", string(session.State)))
	return true
}

// retainQueuedMessageForStrandedSession settles a queued dispatch that failed
// in ensureSessionRunning because the session has no executor record and no
// launch owner. The entry is restored at its original FIFO position and made
// visible for the session's recovery surfaces instead of being requeued into
// the reserve→fail→requeue loop. Every other failure returns false so the
// existing retry path keeps handling it.
func (s *Service) retainQueuedMessageForStrandedSession(
	ctx context.Context,
	callerSessionID string,
	queuedMsg *messagequeue.QueuedMessage,
	reservation *queuedDispatchReservation,
	userMessageRecorded bool,
	err error,
) bool {
	if queuedMsg == nil || !errors.Is(err, errSessionAwaitingRuntimeLaunch) {
		return false
	}
	session, readErr := s.repo.GetTaskSession(ctx, queuedMsg.SessionID)
	if readErr != nil || session == nil {
		return false
	}
	if !reservation.matchesSessionIdentity(session.TaskID, session.ID, session.QueueIncarnationID) {
		return false
	}
	if s.strandedWaitingSession(ctx, session) == strandedWaitingNotStranded {
		return false
	}
	if userMessageRecorded {
		markQueuedUserMessageRecorded(queuedMsg)
	}
	s.logger.Warn("queued message retained: session has no launch owner",
		zap.String("session_id", callerSessionID),
		zap.String("task_id", queuedMsg.TaskID),
		zap.String("queue_id", queuedMsg.ID),
		zap.String("session_state", string(session.State)))
	if queuedMsg.IsReservedDelivery() {
		return s.releaseRetainedStrandedDelivery(ctx, callerSessionID, queuedMsg, reservation)
	}
	if reservation != nil && reservation.identity.SessionIncarnationID != "" {
		s.restoreQueuedMessageForSession(ctx, reservation.identity, queuedMsg)
	} else {
		s.restoreQueuedMessage(ctx, queuedMsg)
	}
	return true
}

func (s *Service) releaseRetainedStrandedDelivery(
	ctx context.Context,
	callerSessionID string,
	queuedMsg *messagequeue.QueuedMessage,
	reservation *queuedDispatchReservation,
) bool {
	if queuedMsg.IsDeliveryAttempted() || s.messageQueue == nil ||
		reservation == nil || reservation.identity.SessionIncarnationID == "" {
		return false
	}
	if releaseErr := s.messageQueue.ReleaseQueuedDeliveryForSession(
		ctx, reservation.identity, queuedMsg,
	); releaseErr != nil {
		if errors.Is(releaseErr, messagequeue.ErrSessionIdentityMismatch) {
			s.discardLifecycleReservationForReplacedSession(ctx, queuedMsg, reservation.identity)
			return true
		}
		s.logger.Warn("failed to release queued delivery for stranded session",
			zap.String("session_id", callerSessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Error(releaseErr))
		return false
	}
	s.publishQueueStatusEventForIdentity(ctx, reservation.identity)
	return true
}
