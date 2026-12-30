package orchestrator

import (
	"context"
	"errors"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

type cleanupFailureSnapshotUpdater interface {
	UpdateTaskSessionIfCurrentSnapshot(context.Context, *models.TaskSession, models.TaskSessionState, time.Time, map[string]interface{}) (bool, error)
}

// recordResumeCleanupFailure preserves the observed lifecycle state. The
// revision CAS includes the error metadata and refuses a newer session owner.
func (s *Service) recordResumeCleanupFailure(ctx context.Context, attempt *resumeAttempt, err error) bool {
	var failure *executor.ResumeCleanupFailure
	if !errors.As(err, &failure) {
		return false
	}
	if s.validateResumeAttempt(attempt) == nil {
		s.persistResumeCleanupFailure(ctx, attempt.identity(), failure)
	}
	return true
}

func (s *Service) persistResumeCleanupFailure(ctx context.Context, attemptID string, failure *executor.ResumeCleanupFailure) {
	observed := failure.ObservedSession
	if observed == nil {
		return
	}
	updater, ok := s.repo.(cleanupFailureSnapshotUpdater)
	if !ok {
		return
	}
	cause, ok := failure.SafeAgentErrorCause(models.AgentErrorCauseOperationResume)
	if !ok {
		return
	}
	now := time.Now().UTC()
	turnID, turnErr := s.peekActiveTurnID(ctx, observed.ID)
	if turnErr != nil {
		s.logger.Warn("failed to identify resume cleanup failure turn", zap.String("session_id", observed.ID), zap.Error(turnErr))
		return
	}
	errorValue := models.LastAgentError{
		Message: failure.SafeDetail(), Details: failure.SafeDetail(),
		Scope: models.ErrorScopeSession, Phase: models.LaunchErrorPhaseBootstrap,
		Code:       models.LaunchErrorCategoryGenericLaunchFailure,
		OccurredAt: now, AttemptID: attemptID, TurnID: turnID, Causes: []models.AgentErrorCause{cause},
		RecoveryActions: []string{models.RecoveryActionRetryLaunch},
		StampValue:      models.StableLaunchErrorStamp(observed.TaskID, observed.ID, attemptID, now.Format(time.RFC3339Nano)),
	}
	updated := *observed
	if round := startupRoundFromContext(ctx); round != nil && round.id == attemptID && observed.State == models.TaskSessionStateStarting {
		updated.State = models.TaskSessionStateFailed
	}
	updated.Metadata = cloneSessionMetadata(observed.Metadata)
	updated.Metadata[models.SessionMetaKeyLastAgentError] = errorValue
	updated.ErrorMessage = errorValue.Message
	changed, saveErr := updater.UpdateTaskSessionIfCurrentSnapshot(ctx, &updated, observed.State, observed.UpdatedAt, updated.Metadata)
	if saveErr != nil {
		s.logger.Warn("failed to persist resume cleanup failure", zap.String("session_id", observed.ID), zap.Error(saveErr))
		return
	}
	if !changed {
		return
	}
	if historyErr := s.persistBootstrapFailureMessage(ctx, observed.TaskID, observed.ID, "", errorValue); historyErr != nil {
		s.logger.Warn("failed to persist resume cleanup history", zap.String("session_id", observed.ID), zap.Error(historyErr))
	}
	s.publishTaskSessionStateChanged(ctx, observed.TaskID, observed.ID, observed.State, updated.State, updated.ErrorMessage, &updated.UpdatedAt, &updated)
}
