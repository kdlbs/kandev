package orchestrator

import (
	"context"

	"github.com/kandev/kandev/internal/task/models"
)

func (s *Service) retireContinuationForHumanDispatch(sessionID string) {
	state, release := s.acquireTransientRetryNoticeState(sessionID)
	state.mu.Lock()
	defer state.mu.Unlock()
	defer release()
	if value, ok := s.transientRetries.Load(sessionID); ok {
		if entry, ok := value.(*transientRetryEntry); ok && entry.mode == recoveryModeContinue {
			s.resetTransientRetryWithContextLocked(state, context.Background(), sessionID, true)
		}
	}
}

func (s *Service) recordContinuationAcceptance(sessionID string, entry *transientRetryEntry) {
	evidence, ok := s.promptAttemptForSession(sessionID)
	if !ok {
		return
	}
	evidence.mu.Lock()
	executionID, generation := evidence.executionID, evidence.promptGeneration
	evidence.mu.Unlock()
	entry.mu.Lock()
	entry.acceptedExecution = executionID
	entry.acceptedGeneration = generation
	taskID := entry.taskID
	entry.mu.Unlock()
	// Activity can arrive before the acceptance callback; reconcile the
	// captured evidence now so the first confirmed prompt publishes once.
	s.publishContinuationActivity(context.Background(), taskID, sessionID, entry)
}

func (s *Service) continuationCancellationOwnsTurn(ctx context.Context, sessionID string, entry *transientRetryEntry) bool {
	current, ok := s.transientRetries.Load(sessionID)
	if !ok || current != entry {
		return false
	}
	entry.mu.Lock()
	executionID, generation := entry.acceptedExecution, entry.acceptedGeneration
	restoredID := entry.restoredExecution
	started := entry.started
	retained := entry.retainedRuntime
	entry.mu.Unlock()
	if retained != nil {
		return s.retainedContinuationCancellationOwnsTurn(ctx, sessionID, executionID, generation, started)
	}
	if executionID == "" {
		if restoredID == "" {
			return true
		}
		liveID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
		return err == nil && liveID == restoredID
	}
	evidence, ok := s.promptAttemptForSession(sessionID)
	if !ok {
		return false
	}
	evidence.mu.Lock()
	defer evidence.mu.Unlock()
	return evidence.executionID == executionID && evidence.promptGeneration == generation
}

func (s *Service) retainedContinuationCancellationOwnsTurn(
	ctx context.Context,
	sessionID, executionID string,
	generation uint64,
	started int,
) bool {
	if executionID == "" || generation == 0 || started == 0 {
		return false
	}
	liveID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || liveID != executionID {
		return false
	}
	generationReader, ok := s.agentManager.(interface {
		GetPromptGenerationForSession(context.Context, string) (uint64, error)
	})
	if !ok {
		return false
	}
	liveGeneration, err := generationReader.GetPromptGenerationForSession(ctx, sessionID)
	if err != nil || liveGeneration != generation {
		return false
	}
	evidence, ok := s.promptAttemptForSession(sessionID)
	if !ok {
		return false
	}
	evidence.mu.Lock()
	defer evidence.mu.Unlock()
	return evidence.executionID == executionID && evidence.promptGeneration == generation
}

func (s *Service) cancelContinuationRetry(ctx context.Context, taskID, sessionID string, entry *transientRetryEntry) bool {
	ctx = context.WithValue(ctx, continuationCancelContextKey{}, entry)
	if err := s.CancelAgent(ctx, sessionID); err != nil {
		return false
	}
	s.settleCancelledContinuation(ctx, taskID, sessionID, entry)
	return true
}

// settleCancelledContinuation applies the recovery-specific cancellation
// outcome after the confirmed continuation's turn has stopped. The caller owns
// the cancellation operation; this only persists the episode disposition and
// settles the session.
func (s *Service) settleCancelledContinuation(ctx context.Context, taskID, sessionID string, entry *transientRetryEntry) {
	if entry.retainedRuntime != nil {
		s.finishRetainedRetryWithoutDispatch(context.WithoutCancel(ctx), taskID, sessionID, entry, stopReasonCancelled)
		return
	}
	s.finishContinuationManual(context.WithoutCancel(ctx), taskID, sessionID, "", entry, stopReasonCancelled)
}

// ownedConfirmedContinuationCancelTarget reports the continuation entry when a
// plain cancellation targets the still-running turn that the accepted prompt
// owns. Plain agent.cancel then reuses the recovery cancellation semantics
// instead of retiring the continuation and evaluating on_turn_complete.
func (s *Service) ownedConfirmedContinuationCancelTarget(ctx context.Context, sessionID string) (*transientRetryEntry, string, bool) {
	if s.repo == nil {
		return nil, "", false
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return nil, "", false
	}
	switch session.State {
	case models.TaskSessionStateRunning, models.TaskSessionStateStarting:
	default:
		return nil, "", false
	}
	value, ok := s.transientRetries.Load(sessionID)
	if !ok {
		return nil, "", false
	}
	entry, ok := value.(*transientRetryEntry)
	if !ok {
		return nil, "", false
	}
	entry.mu.Lock()
	confirmed := continuationActivityConfirmedLocked(entry)
	taskID := entry.taskID
	entry.mu.Unlock()
	if !confirmed || taskID == "" {
		return nil, "", false
	}
	if !s.continuationCancellationOwnsTurn(ctx, sessionID, entry) {
		return nil, "", false
	}
	return entry, taskID, true
}

func (s *Service) cancelRestoredContinuation(ctx context.Context, sessionID string, entry *transientRetryEntry) bool {
	entry.mu.Lock()
	executionID := entry.restoredExecution
	entry.mu.Unlock()
	if executionID == "" {
		return true
	}
	current, ok := s.transientRetries.Load(sessionID)
	if !ok || current != entry {
		return false
	}
	liveID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || liveID != executionID {
		return false
	}
	guard, release := s.acquireCancelInFlightGuard(sessionID)
	guard.Lock()
	liveID, err = s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	current, ok = s.transientRetries.Load(sessionID)
	owned := ok && current == entry && err == nil && liveID == executionID && !s.isCancelInFlight(sessionID)
	if owned {
		err = s.closeInterruptedTurn(ctx, sessionID)
	}
	guard.Unlock()
	release()
	if !owned || err != nil {
		return false
	}
	err = s.CancelAgent(context.WithValue(ctx, continuationCancelContextKey{}, entry), sessionID)
	return err == nil
}
