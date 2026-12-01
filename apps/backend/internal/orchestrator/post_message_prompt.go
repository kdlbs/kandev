package orchestrator

import (
	"context"
)

// TaskSessionPostMessageGuidance reports whether the session's launch offers
// post_message_kandev, so its prompt routes pre-question context through that
// tool.
func (s *Service) TaskSessionPostMessageGuidance(ctx context.Context, taskID, sessionID string) (bool, error) {
	if err := s.authorizeTaskSessionPair(ctx, taskID, sessionID); err != nil {
		return false, err
	}
	if s.executor == nil {
		return false, nil
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return false, err
	}
	return s.executor.PromptOffersPostMessage(ctx, taskID, session)
}

func (s *Service) postMessageGuidance(ctx context.Context, taskID, sessionID string) bool {
	if s == nil || s.executor == nil || s.repo == nil || taskID == "" || sessionID == "" {
		return false
	}
	enabled, err := s.TaskSessionPostMessageGuidance(ctx, taskID, sessionID)
	return err == nil && enabled
}
