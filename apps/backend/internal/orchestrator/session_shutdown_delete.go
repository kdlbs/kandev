package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
)

// sessionDeletionRecheckInterval bounds how long an execution registered by an
// already admitted launch can stay unnoticed while deletion waits.
const sessionDeletionRecheckInterval = 50 * time.Millisecond

// waitForResetBeforeDeletion lets a context reset that is settling under the
// cancel guard finish, and refuses one that is still in progress afterwards.
func (s *Service) waitForResetBeforeDeletion(sessionID string) error {
	if !s.isSessionResetInProgress(sessionID) {
		return nil
	}
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	if s.isSessionResetInProgress(sessionID) {
		return ErrSessionResetInProgress
	}
	return nil
}

// stopActiveSessionForDeletion cancels startup work and stops a working agent.
// The caller owns the deletion claim, so no new launch can be admitted, and
// must not hold the cancel guard or lifecycle lock that a launch needs to end.
func (s *Service) stopActiveSessionForDeletion(ctx context.Context, sessionID string) error {
	ctx, cancel := context.WithTimeout(ctx, sessionShutdownOperationBudget)
	defer cancel()
	startedAt := time.Now()
	ticker := time.NewTicker(sessionDeletionRecheckInterval)
	defer ticker.Stop()
	stoppedExecutionID := ""
	for {
		s.cancelStartupRound(sessionID, "")
		s.invalidateResumeAttempt(sessionID)
		drained, launching := s.sessionAdmissions.deletionDrain(sessionID)
		if launching {
			executionID, err := s.stopExecutionForDeletion(ctx, sessionID, stoppedExecutionID)
			if err != nil {
				return err
			}
			stoppedExecutionID = executionID
		}
		select {
		case <-drained:
			return s.stopSettledSessionForDeletion(ctx, sessionID, stoppedExecutionID)
		case <-ctx.Done():
			err := fmt.Errorf("%w: wait for active session work: %w", ErrSessionShutdownUnconfirmed, ctx.Err())
			s.logSessionShutdownFailure("session.delete", sessionID, stoppedExecutionID, startedAt, "drain_wait_expired", err)
			return err
		case <-ticker.C:
		}
	}
}

// stopSettledSessionForDeletion stops an agent that is still working once no
// launch or stop owns the session. Idle runtimes are left to quiescence.
func (s *Service) stopSettledSessionForDeletion(ctx context.Context, sessionID, stoppedExecutionID string) error {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			return err
		}
		return fmt.Errorf("%w: reload session before deletion: %w", ErrSessionShutdownUnconfirmed, err)
	}
	if session.State != models.TaskSessionStateRunning && session.State != models.TaskSessionStateStarting {
		return nil
	}
	_, err = s.stopExecutionForDeletion(ctx, sessionID, stoppedExecutionID)
	return err
}

// stopExecutionForDeletion stops the live execution unless it was already
// stopped by this deletion, and returns the last execution it stopped.
func (s *Service) stopExecutionForDeletion(ctx context.Context, sessionID, stoppedExecutionID string) (string, error) {
	if s.agentManager == nil || s.executor == nil {
		return stoppedExecutionID, nil
	}
	liveID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	liveID = strings.TrimSpace(liveID)
	if err != nil || liveID == "" || liveID == stoppedExecutionID {
		// Quiescence classifies lookup failures before anything is removed.
		return stoppedExecutionID, nil
	}
	startedAt := time.Now()
	plan, err := s.executor.PrepareSessionStop(ctx, sessionID, agentruntime.StopReasonSessionRemoved, true)
	if err != nil {
		if errors.Is(err, agentruntime.ErrNoExecutionForSession) || executor.IsNoExecutionForSessionError(err) {
			return stoppedExecutionID, nil
		}
		return stoppedExecutionID, s.handleStopPreparationFailure(ctx, sessionID, startedAt, err)
	}
	s.applySessionStopSideEffects(ctx, sessionID)
	release := s.sessionAdmissions.retainDeletionStop(sessionID)
	if err := s.waitForSessionStopCompletion(ctx, sessionID, plan, startedAt, release); err != nil {
		return stoppedExecutionID, err
	}
	return plan.ExecutionID, nil
}
