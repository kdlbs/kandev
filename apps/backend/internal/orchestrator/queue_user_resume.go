package orchestrator

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
)

// UserQueueResume identifies the Stop effects that existed when a user message
// arrived. A newer Stop changes both values, so it is never undone by an older
// message.
type UserQueueResume struct {
	StopID             string
	WakeupHoldRevision string
}

// CaptureUserQueueResume reads the Stop effects that the arriving user message
// may end. A failed read leaves the matching value empty, which keeps the pause.
func (s *Service) CaptureUserQueueResume(ctx context.Context, sessionID string) UserQueueResume {
	return UserQueueResume{
		StopID:             s.observedStopID(ctx, sessionID),
		WakeupHoldRevision: s.observedWakeupHoldRevision(ctx, sessionID),
	}
}

func (s *Service) observedStopID(ctx context.Context, sessionID string) string {
	if s.messageQueue == nil || sessionID == "" {
		return ""
	}
	stopID, err := s.messageQueue.GetAutoRunStopID(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to read queue Stop ID for user message",
			zap.String("session_id", sessionID), zap.Error(err))
		return ""
	}
	return stopID
}

// observedWakeupHoldRevision ignores a hold that is still arming: its Stop has
// not finished, so the message predates it.
func (s *Service) observedWakeupHoldRevision(ctx context.Context, sessionID string) string {
	if s.repo == nil || sessionID == "" {
		return ""
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || !sessionHasWakeupHold(session) {
		return ""
	}
	hold, err := decodeWakeupHoldMetadata(session.Metadata[models.SessionMetaKeyWakeupHold])
	if err != nil || hold.State == models.WakeupHoldStateArming || hold.ResumeRequested {
		return ""
	}
	return hold.Revision
}

// FinishUserQueueAdmission ends the wakeup hold that a newly queued user message
// observed. While Auto-run is OFF the message cannot run, so the hold stays.
// Call it only for a fresh admission, after its commit and before draining.
func (s *Service) FinishUserQueueAdmission(ctx context.Context, sessionID string, resume UserQueueResume) {
	if resume.WakeupHoldRevision == "" || s.messageQueue == nil {
		return
	}
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), promptFailureCleanupTimeout)
	defer cancel()
	if status := s.messageQueue.GetStatus(releaseCtx, sessionID); status == nil || !status.AutoRun {
		return
	}
	s.releaseWakeupHoldAfterPromptAccepted(releaseCtx, sessionID, resume.WakeupHoldRevision)
}

// releaseWakeupHoldForQueueSwitch ends the hold when the user turns Auto-run on.
// The session may not be able to dispatch yet, and later automatic drains skip
// held sessions.
func (s *Service) releaseWakeupHoldForQueueSwitch(ctx context.Context, sessionID string) {
	s.FinishUserQueueAdmission(ctx, sessionID, UserQueueResume{
		WakeupHoldRevision: s.observedWakeupHoldRevision(ctx, sessionID),
	})
}
