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
		current, running, err := s.confirmResumedTurnRunning(launch, current)
		if err != nil {
			return nil, fmt.Errorf("session not ready after resume: failed to reload session after liveness check: %w", err)
		}
		if running {
			return current, nil
		}
		ready, err := s.sessionReadyState(launch, current)
		if err != nil {
			return nil, fmt.Errorf("session not ready after resume: %w", err)
		}
		if !ready {
			continue
		}
		session, err = s.waitForResumedIdleAgent(ctx, sessionID)
		if session != nil || err != nil {
			return session, err
		}
	}
}

func (s *Service) resumedTurnRunning(ctx context.Context, session *models.TaskSession) bool {
	return session.State == models.TaskSessionStateRunning && s.agentManager != nil &&
		s.agentManager.IsAgentRunningForSession(ctx, session.ID)
}

func (s *Service) confirmResumedTurnRunning(ctx context.Context, session *models.TaskSession) (*models.TaskSession, bool, error) {
	if !s.resumedTurnRunning(ctx, session) {
		return session, false, nil
	}
	current, err := s.repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		return nil, false, err
	}
	return current, current.State == models.TaskSessionStateRunning, nil
}

// Return to launch polling if the session leaves idle. Recheck the row at
// expiry before allowing duplicate recovery to reap an unresponsive agent.
func (s *Service) waitForResumedIdleAgent(ctx context.Context, sessionID string) (*models.TaskSession, error) {
	idle, cancel := context.WithTimeout(ctx, agentPromptReadyTimeout)
	defer cancel()
	ticker := time.NewTicker(agentPromptReadyInterval)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if idle.Err() != nil {
			return nil, resumedIdleTimeoutError(idle)
		}
		ready := s.agentManager == nil || (idle.Err() == nil && s.agentManager.IsAgentReadyForPrompt(idle, sessionID))
		current, err := s.repo.GetTaskSession(idle, sessionID)
		if err != nil {
			return nil, resumedIdleCheckError(ctx, idle, fmt.Errorf("failed to reload session after resume: %w", err))
		}
		current, running, err := s.confirmResumedTurnRunning(idle, current)
		if err != nil {
			return nil, resumedIdleCheckError(ctx, idle, fmt.Errorf("failed to reload session after resume: %w", err))
		}
		if running || (current.State == models.TaskSessionStateWaitingForInput && ready) {
			return current, nil
		}
		if current.State != models.TaskSessionStateWaitingForInput {
			return nil, nil
		}
		select {
		case <-idle.Done():
		case <-ticker.C:
		}
	}
}

func resumedIdleCheckError(resume, idle context.Context, cause error) error {
	if err := resume.Err(); err != nil {
		return err
	}
	if idle.Err() != nil {
		return resumedIdleTimeoutError(idle)
	}
	return cause
}

func resumedIdleTimeoutError(idle context.Context) error {
	failure := fmt.Errorf("agent not ready after resume: %w: %w", ErrAgentNotReadyForPrompt, idle.Err())
	return markSessionRuntimeWaitExpiry(idle, failure)
}
