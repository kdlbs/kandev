package orchestrator

import (
	"context"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"

	"go.uber.org/zap"
)

const completedExecutionCleanupReason = "agent completed"

// cleanupAgentExecutionWithReason reports whether teardown is complete and
// workflow recovery may proceed, including a previously completed exact claim.
func (s *Service) cleanupAgentExecutionWithReason(ctx context.Context, executionID, taskID, sessionID, reason string) bool {
	if ctx.Err() != nil {
		return false
	}
	if executionID == "" {
		return true
	}
	if reason == completedExecutionCleanupReason && s.lspLeases != nil && s.lspLeases.HasActiveLSPLeaseForExecution(executionID) {
		s.logger.Debug("deferring execution teardown while its language server lease is active",
			zap.String("execution_id", executionID),
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID))
		return false
	}
	claim, claimed := s.claimExecutionCleanup(sessionID, executionID, reason)
	if !claimed {
		s.logger.Debug("skipping duplicate execution teardown",
			zap.String("execution_id", executionID),
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID))
		existing, ok := s.executionTeardownClaimFor(sessionID, executionID)
		return ok && existing.cleanupCompleted
	}
	claimKey := terminalExecutionKey(sessionID, executionID)
	hasClaim := !claim.expiresAt.IsZero()
	if !s.isExecutionCompleted(sessionID, executionID) {
		// Direct crash/forced-cleanup callers may reach this boundary without a
		// preceding lifecycle event. Preserve an existing completed marker (and
		// its allowed terminal stream), otherwise tombstone trailing frames.
		s.markExecutionFailed(sessionID, executionID)
	}
	// Defensive terminal-boundary retirement. Normal lifecycle events run this
	// first; the repeated forced-cleanup call is idempotent.
	s.retireExecutionActivityAndPublish(ctx, taskID, sessionID, executionID)
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForExecution(executionID)
	}
	if err := s.stopCleanupExecution(ctx, executionID, sessionID, reason); err != nil && !agentruntime.IsNotFound(err) {
		s.logger.Debug("agent execution cleanup after terminal state",
			zap.String("execution_id", executionID),
			zap.String("task_id", taskID),
			zap.Error(err))
		if hasClaim && (reason == agentruntime.StopReasonRecoverableAgentFailure || reason == agentruntime.StopReasonAgentBootstrapFailed) {
			// A failed teardown remains retryable without releasing a newer claim.
			s.executionTeardownClaims.CompareAndDelete(claimKey, claim)
		}
		return false
	}
	if hasClaim {
		s.completeExecutionTeardownClaim(sessionID, executionID, claim)
	}
	if reason != completedExecutionCleanupReason {
		s.settleBackgroundWorkAfterTeardown(ctx, sessionID, "")
	}
	return true
}

// stopCleanupExecution routes teardown through the conductor for dynamic
// sessions so the conductor releases active ownership for the exact failed
// execution. Clearing it here keeps a later route action from fencing its
// stop against a predecessor the cleanup already removed.
func (s *Service) stopCleanupExecution(ctx context.Context, executionID, sessionID, reason string) error {
	if s.profileExecutionResolver != nil && sessionID != "" {
		session, err := s.repo.GetTaskSession(ctx, sessionID)
		if err == nil && s.isDynamicPromptSession(session) {
			if conductor := s.dynamicConductorRuntime(); conductor != nil {
				return conductor.Stop(ctx, dynamicruntime.ConductorStop{
					SessionID: sessionID, ExecutionID: executionID,
					Reason: reason, Force: true, ExecutionOnly: true,
				})
			}
		}
	}
	return s.executor.StopExecution(ctx, executionID, reason, true)
}

// claimExecutionCleanup claims the teardown for a cleanup and returns the
// exact token captured under the session guard. For recoverable failures it
// sets failureCleanup before releasing the guard, so a replacement launch
// never observes an unmarked claim and failure rollback never captures a
// later takeover's claim.
func (s *Service) claimExecutionCleanup(sessionID, executionID, reason string) (executionTeardownClaim, bool) {
	var markedClaim executionTeardownClaim
	var hasMarked bool
	var onClaimed func()
	if reason == agentruntime.StopReasonRecoverableAgentFailure {
		onClaimed = func() {
			claim, ok := s.executionTeardownClaimFor(sessionID, executionID)
			if !ok {
				return
			}
			marked := claim
			marked.failureCleanup = true
			if s.executionTeardownClaims.CompareAndSwap(terminalExecutionKey(sessionID, executionID), claim, marked) {
				markedClaim = marked
				hasMarked = true
			}
		}
	}
	claim, claimed := s.claimForcedExecutionCleanupWithValidationAndClaimed(sessionID, executionID, nil, onClaimed)
	if claimed && hasMarked {
		return markedClaim, true
	}
	return claim, claimed
}

// startAgentFailureRecovery shares shutdown ownership with dynamic fallback
// launches. The worker must leave the failure publisher before stopping an
// execution, because that publisher can still hold the lifecycle prompt lock.
func (s *Service) startAgentFailureRecovery(recoverFailure func(context.Context)) {
	s.dynamicSuccessorMu.Lock()
	if s.dynamicSuccessorStopped {
		s.dynamicSuccessorMu.Unlock()
		return
	}
	if s.dynamicSuccessorCtx == nil {
		s.dynamicSuccessorCtx, s.dynamicSuccessorCancel = context.WithCancel(context.Background())
	}
	workerCtx := s.dynamicSuccessorCtx
	s.dynamicSuccessorWorkers.Add(1)
	s.dynamicSuccessorMu.Unlock()
	go func() {
		defer s.dynamicSuccessorWorkers.Done()
		ctx, cancel := context.WithTimeout(workerCtx, dynamicSuccessorDetachedTimeout)
		defer cancel()
		recoverFailure(ctx)
	}()
}

// completeExecutionTeardownClaim records successful cleanup while keeping any
// concurrent turn-protection or requested-stop updates on the same claim.
func (s *Service) completeExecutionTeardownClaim(sessionID, executionID string, claim executionTeardownClaim) {
	key := terminalExecutionKey(sessionID, executionID)
	for {
		value, ok := s.executionTeardownClaims.Load(key)
		current, valid := value.(executionTeardownClaim)
		if !ok || !valid || !sameExecutionTeardownClaim(current, claim) || current.cleanupCompleted {
			return
		}
		completed := current
		completed.cleanupCompleted = true
		if s.executionTeardownClaims.CompareAndSwap(key, current, completed) {
			return
		}
	}
}

func sameExecutionTeardownClaim(current, owned executionTeardownClaim) bool {
	return current.intent == owned.intent && current.expiresAt.Equal(owned.expiresAt)
}
