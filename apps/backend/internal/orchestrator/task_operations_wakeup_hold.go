package orchestrator

import (
	"context"

	"github.com/kandev/kandev/internal/task/models"
)

func (s *Service) finalizeWakeupHoldAfterStop(
	ctx context.Context,
	sessionID string,
	hold *models.WakeupHold,
) (*models.WakeupHold, error) {
	if hold == nil {
		return nil, nil
	}
	held := *hold
	held.State = models.WakeupHoldStateHeld
	if err := s.updateWakeupHoldWithFreshContext(ctx, sessionID, hold, &held); err == nil {
		return &held, nil
	} else {
		session, readErr := s.repo.GetTaskSession(context.WithoutCancel(ctx), sessionID)
		if readErr != nil || session == nil {
			return nil, err
		}
		raw, exists := session.Metadata[models.SessionMetaKeyWakeupHold]
		if !exists || raw == nil {
			return nil, nil
		}
		current, decodeErr := decodeWakeupHoldMetadata(raw)
		if decodeErr != nil || (current.Revision == hold.Revision &&
			(current.State != models.WakeupHoldStateBlocked || current.Blocked == nil)) {
			return nil, err
		}
		return current, nil
	}
}
