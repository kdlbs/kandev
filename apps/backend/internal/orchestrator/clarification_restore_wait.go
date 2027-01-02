package orchestrator

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/clarification"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository"
)

// WaitForDetachedClarification joins the shared silent restore for an open
// agent-delivery block before the resolver claims a detached answer.
func (s *Service) WaitForDetachedClarification(ctx context.Context, taskID, sessionID string) error {
	if taskID == "" || sessionID == "" {
		return clarification.ErrClarificationSessionRecoveryRequired
	}
	err := s.detachedAnswerReady(ctx, sessionID)
	if !errors.Is(err, clarification.ErrClarificationSessionRecoveryRequired) {
		return err
	}

	ownerCtx := s.recoveryLifecycleContext()
	store, ok := s.repo.(taskrepo.SilentRestoreRepository)
	if !ok || ownerCtx == nil || s.silentRestoreOwnerContext == nil {
		return clarification.ErrClarificationSessionRecoveryRequired
	}
	candidate, err := s.focusedRestartCandidate(ctx, &LaunchSessionRequest{TaskID: taskID, SessionID: sessionID})
	if err != nil {
		return err
	}
	if candidate == nil {
		// A restore may resolve the block between the readiness check and this lookup.
		return s.detachedAnswerReady(ctx, sessionID)
	}

	queue := s.restartRestoreScheduler(ownerCtx)
	queue.prioritize(candidate.SessionID)
	job := queue.submit(*candidate, func(opCtx context.Context, candidate models.SilentRestoreCandidate) error {
		return s.restoreSilentRestartCandidate(opCtx, store, candidate)
	})
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-job.done:
	}

	return s.detachedAnswerReady(ctx, sessionID)
}

// detachedAnswerReady applies prompt admission's own block check.
func (s *Service) detachedAnswerReady(ctx context.Context, sessionID string) error {
	err := s.checkSessionRecoveryBlock(ctx, sessionID)
	if errors.Is(err, ErrSessionRecoveryRequired) {
		return clarification.ErrClarificationSessionRecoveryRequired
	}
	return err
}
