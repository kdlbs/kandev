package executor

import (
	"context"
	"errors"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

// SetOnStaleExecutionCleanup runs after cleanup succeeds and before a successor
// launches. The resume caller holds the session lifecycle lock during the call.
func (e *Executor) SetOnStaleExecutionCleanup(fn func(context.Context, string)) {
	e.onStaleExecutionCleanup = fn
}

func (e *Executor) cleanupStaleExecutionBeforeResume(ctx context.Context, sessionID string) error {
	if err := e.agentManager.CleanupStaleExecutionBySessionID(ctx, sessionID); err != nil {
		return err
	}
	if e.onStaleExecutionCleanup != nil {
		e.onStaleExecutionCleanup(ctx, sessionID)
	}
	return nil
}

// A round may replace only the stale execution observed before dispatch.
func (e *Executor) cleanupResumeConflict(ctx context.Context, sessionID string, retained *models.ExecutorRunning) error {
	if !inStartupRecoveryRound(ctx) {
		return e.cleanupStaleExecutionBeforeResume(ctx, sessionID)
	}
	cleaner, ok := e.agentManager.(interface {
		CleanupStaleExecutionBySessionIDIfCurrentResult(context.Context, string, string, time.Time) (bool, error)
	})
	if !ok || retained == nil || retained.AgentExecutionID == "" || retained.UpdatedAt.IsZero() {
		return ErrExecutionAlreadyRunning
	}
	cleaned, err := cleaner.CleanupStaleExecutionBySessionIDIfCurrentResult(ctx, sessionID, retained.AgentExecutionID, retained.UpdatedAt)
	if err != nil {
		return err
	}
	if !cleaned {
		return ErrExecutionAlreadyRunning
	}
	if e.onStaleExecutionCleanup != nil {
		e.onStaleExecutionCleanup(ctx, sessionID)
	}
	return nil
}

func (e *Executor) reconcileLiveResumeConflict(
	ctx context.Context, taskID, sessionID, attemptID string,
	priorState models.TaskSessionState, priorError string,
	credentials *resumeCredentialSnapshotBackup,
) error {
	if priorState != models.TaskSessionStateWaitingForInput || !e.agentManager.IsAgentReadyForPrompt(ctx, sessionID) {
		// The live process owns the STARTING transition.
		e.restoreResumeCredentialSnapshotIfStarting(ctx, sessionID, attemptID, credentials)
		return nil
	}

	// An idle runtime has no new boot event to clear our STARTING claim.
	err := e.rollbackResumeStateForInspectionContention(ctx, taskID, sessionID, attemptID, priorState, priorError, credentials)
	if errors.Is(err, ErrSessionStateSuperseded) {
		return errors.Join(ErrExecutionAlreadyRunning, err)
	}
	return err
}
