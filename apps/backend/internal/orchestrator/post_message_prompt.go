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
	if s.executor == nil || s.repo == nil {
		return false, nil
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return false, err
	}
	offered, err := s.executor.PromptOffersPostMessage(ctx, taskID, session)
	if err != nil || !offered {
		return false, err
	}
	return !s.executionLacksDurableDelivery(ctx, sessionID), nil
}

// executionLacksDurableDelivery reports whether the session's running
// execution cannot register post_message_kandev because its agentctl has no
// durable delivery journal. Before an execution exists the launch profile
// alone decides.
func (s *Service) executionLacksDurableDelivery(ctx context.Context, sessionID string) bool {
	if s.agentManager == nil {
		return false
	}
	executionID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || executionID == "" {
		return false
	}
	reader, ok := s.agentManager.(durableDeliveryCapabilityReader)
	if !ok {
		return false
	}
	capability, advertised := reader.DurableDeliveryCapabilityForExecution(ctx, executionID)
	return !advertised || !capability.Durable
}

func (s *Service) postMessageGuidance(ctx context.Context, taskID, sessionID string) bool {
	if s == nil || s.executor == nil || s.repo == nil || taskID == "" || sessionID == "" {
		return false
	}
	enabled, err := s.TaskSessionPostMessageGuidance(ctx, taskID, sessionID)
	return err == nil && enabled
}
