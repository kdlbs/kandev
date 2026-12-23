package orchestrator

import (
	"context"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/task/models"
)

const sessionReadyPollInterval = 500 * time.Millisecond

// A queued turn can consume the idle interval before the first poll or
// while the agent reconnects. Only a resume without a pending continuation
// can finish while that turn is running.
func (s *Service) waitForResumedSessionStarted(ctx context.Context, sessionID string) (session *models.TaskSession, waitErr error) {
	launch, cancel := context.WithTimeout(ctx, constants.AgentLaunchTimeout)
	defer cancel()
	defer func() { waitErr = markSessionRuntimeWaitExpiry(launch, waitErr) }()

	ticker := time.NewTicker(sessionReadyPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-launch.Done():
			return nil, fmt.Errorf("session not ready after resume: %w", launch.Err())
		case <-ticker.C:
		}
		current, err := s.repo.GetTaskSession(launch, sessionID)
		if err != nil {
			return nil, fmt.Errorf("session not ready after resume: failed to check session state: %w", err)
		}
		if s.resumedTurnRunning(launch, current) {
			return current, nil
		}
		ready, err := s.sessionReadyState(launch, current)
		if err != nil {
			return nil, fmt.Errorf("session not ready after resume: %w", err)
		}
		if !ready {
			continue
		}
		session, err = s.waitForResumedIdleAgent(launch, sessionID)
		if session != nil || err != nil {
			return session, err
		}
	}
}

func (s *Service) resumedTurnRunning(ctx context.Context, session *models.TaskSession) bool {
	return session.State == models.TaskSessionStateRunning && s.agentManager != nil &&
		s.agentManager.IsAgentRunningForSession(ctx, session.ID)
}

// Return to launch polling if the session leaves idle. Recheck the row at
// expiry before allowing duplicate recovery to reap an unresponsive agent.
func (s *Service) waitForResumedIdleAgent(ctx context.Context, sessionID string) (*models.TaskSession, error) {
	idle, cancel := context.WithTimeout(ctx, agentPromptReadyTimeout)
	defer cancel()
	ticker := time.NewTicker(agentPromptReadyInterval)
	defer ticker.Stop()
	for {
		ready := s.agentManager == nil || (idle.Err() == nil && s.agentManager.IsAgentReadyForPrompt(idle, sessionID))
		current, err := s.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			return nil, fmt.Errorf("failed to reload session after resume: %w", err)
		}
		if s.resumedTurnRunning(ctx, current) || (current.State == models.TaskSessionStateWaitingForInput && ready) {
			return current, nil
		}
		if current.State != models.TaskSessionStateWaitingForInput {
			return nil, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if idle.Err() != nil {
			failure := fmt.Errorf("agent not ready after resume: %w: %w", ErrAgentNotReadyForPrompt, idle.Err())
			return nil, markSessionRuntimeWaitExpiry(idle, failure)
		}
		select {
		case <-idle.Done():
		case <-ticker.C:
		}
	}
}
