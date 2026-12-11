package orchestrator

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
)

// isLiveSessionState reports whether a session has clearly started and can
// take or is taking prompts. STARTING is excluded: the launch may still fail.
func isLiveSessionState(state models.TaskSessionState) bool {
	return state == models.TaskSessionStateRunning || state == models.TaskSessionStateWaitingForInput
}

// sessionIsDeadPrimary reports whether a primary session can no longer serve
// as the task's default conversation: it is terminal, it awaits a recovery
// decision, or it is parked in WAITING_FOR_INPUT behind a recorded error.
func (s *Service) sessionIsDeadPrimary(ctx context.Context, session *models.TaskSession) bool {
	return isTerminalSessionState(session.State) ||
		isErrorRecoveryState(session) ||
		s.sessionAwaitsRecoveryAction(ctx, session)
}

// sessionIsHealthyLive reports whether a session is live, has no recorded
// error, does not await recovery and is not parked by a workflow profile switch.
func (s *Service) sessionIsHealthyLive(ctx context.Context, session *models.TaskSession) bool {
	if !isLiveSessionState(session.State) || isErrorRecoveryState(session) {
		return false
	}
	if _, parked := models.LoadWorkflowParking(session.Metadata); parked {
		return false
	}
	return !s.sessionAwaitsRecoveryAction(ctx, session)
}

// findPrimaryAndSession returns the task's primary session and the session
// with sessionID; either is nil when absent.
func findPrimaryAndSession(sessions []*models.TaskSession, sessionID string) (primary, session *models.TaskSession) {
	for _, sess := range sessions {
		if sess == nil {
			continue
		}
		if sess.IsPrimary {
			primary = sess
		}
		if sess.ID == sessionID {
			session = sess
		}
	}
	return primary, session
}

// maybePromoteNewerLiveSession makes sessionID primary when it has just become
// live, started after the current primary, and the current primary is dead.
// A healthy primary keeps the role regardless of age.
func (s *Service) maybePromoteNewerLiveSession(ctx context.Context, taskID, sessionID string, newState models.TaskSessionState) {
	if !isLiveSessionState(newState) {
		return
	}
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return
	}
	primary, candidate := findPrimaryAndSession(sessions, sessionID)
	if primary == nil || candidate == nil || candidate.IsPrimary {
		return
	}
	if !candidate.StartedAt.After(primary.StartedAt) {
		return
	}
	if !s.sessionIsDeadPrimary(ctx, primary) || !s.sessionIsHealthyLive(ctx, candidate) {
		return
	}
	if err := s.authorizeSession(ctx, candidate.ID); err != nil {
		s.logger.Warn("cannot promote newer live session", zap.String("task_id", taskID), zap.Error(err))
		return
	}
	promoted, err := s.repo.SetSessionPrimaryIfAutomaticCandidate(ctx, taskID, candidate.ID, true, false, false)
	if err != nil {
		s.logger.Warn("failed to promote newer live session",
			zap.String("task_id", taskID), zap.String("session_id", candidate.ID), zap.Error(err))
		return
	}
	if !promoted {
		return
	}
	s.publishPrimarySessionUpdate(ctx, taskID, candidate.ID)
	s.logger.Info("auto-promoted primary session",
		zap.String("task_id", taskID),
		zap.String("old_primary", primary.ID),
		zap.String("new_primary", candidate.ID),
		zap.String("old_primary_state", string(primary.State)))
}
