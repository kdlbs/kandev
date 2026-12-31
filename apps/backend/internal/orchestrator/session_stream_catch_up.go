package orchestrator

import "context"

type agentPromptStreamCatchUp interface {
	CatchUpAgentPromptStream(ctx context.Context, sessionID string) error
}

// CatchUpSessionStream gives delayed agent output a bounded chance to finish
// before a user message opens its own turn. Errors are returned for logging;
// callers admit the message regardless.
func (s *Service) CatchUpSessionStream(ctx context.Context, sessionID string) error {
	if s == nil || s.agentManager == nil || sessionID == "" {
		return nil
	}
	catchUp, ok := s.agentManager.(agentPromptStreamCatchUp)
	if !ok {
		return nil
	}
	return catchUp.CatchUpAgentPromptStream(ctx, sessionID)
}
