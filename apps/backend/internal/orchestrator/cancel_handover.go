package orchestrator

import (
	"context"

	"go.uber.org/zap"
)

// promptHandoverStopper is implemented by agent managers that can stop a prompt
// before the agent receives it. It reports false when no unsent prompt was stopped.
type promptHandoverStopper interface {
	StopPromptBeforeDispatch(ctx context.Context, sessionID string) (bool, error)
}

// lockGuardForExplicitCancellation takes the session guard for a user Stop. A
// guarded sender keeps that guard until the agent accepts its prompt, so waiting
// for it first would let the prompt go out. A busy guard therefore makes Stop
// resolve the handover before it waits. The returned preparation is non-nil when
// the prompt was stopped, and describes the turn as it was before the sender
// rolled it back.
func (s *Service) lockGuardForExplicitCancellation(
	ctx context.Context,
	sessionID string,
	operation *cancelOperation,
) (*lockedCancelInFlightGuard, *cancelAgentPreparation, error) {
	mutex, release := s.acquireCancelInFlightGuard(sessionID)
	if mutex.TryLock() {
		return &lockedCancelInFlightGuard{mutex: mutex, releaseRef: release, locked: true}, nil, nil
	}
	defer release()
	stopped, err := s.stopGuardedPromptHandover(ctx, sessionID, operation)
	if err != nil {
		return nil, nil, err
	}
	guard, err := s.lockCancelInFlightGuardWithContext(ctx, sessionID)
	if err != nil {
		return nil, nil, err
	}
	return guard, stopped, nil
}

func (s *Service) stopGuardedPromptHandover(
	ctx context.Context,
	sessionID string,
	operation *cancelOperation,
) (*cancelAgentPreparation, error) {
	stopper, ok := s.agentManager.(promptHandoverStopper)
	if !ok {
		return nil, nil
	}
	if err := s.verifyCancelTarget(ctx, sessionID); err != nil {
		return nil, err
	}
	prepared, err := s.prepareCancelAgent(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	stopped, err := stopper.StopPromptBeforeDispatch(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if !stopped {
		return nil, nil
	}
	s.setCancellationProviderOutcome(sessionID, operation, nil)
	s.logger.Info("stopped a prompt before dispatch", zap.String("session_id", sessionID))
	return &prepared, nil
}

func (s *Service) prepareExplicitCancellation(
	ctx context.Context,
	sessionID string,
	stopped *cancelAgentPreparation,
) (cancelAgentPreparation, error) {
	if stopped != nil {
		return *stopped, nil
	}
	return s.prepareCancelAgent(ctx, sessionID)
}

// cancelProviderTurn interrupts the turn that the agent already received, or
// stops the startup that has not accepted one yet.
func (s *Service) cancelProviderTurn(
	ctx context.Context,
	sessionID string,
	operation *cancelOperation,
	attempt *resumeAttempt,
	guard *lockedCancelInFlightGuard,
) error {
	stoppedStartup, err := s.stopCancelledResumeStartup(ctx, attempt, guard.unlock, guard.relockWithContext)
	if err != nil || stoppedStartup {
		return err
	}
	return s.cancelAgentWhileUnlocked(ctx, sessionID, operation, guard.unlock, guard.relockWithContext)
}
