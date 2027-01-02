package orchestrator

import (
	"context"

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
	block, err := s.GetOpenSessionRecoveryBlock(ctx, sessionID)
	if err != nil {
		return clarification.ErrClarificationSessionRecoveryRequired
	}
	if block == nil {
		return nil
	}
	if block.ConsumerReference != agentDeliveryConsumer {
		return clarification.ErrClarificationSessionRecoveryRequired
	}

	ownerCtx := s.recoveryLifecycleContext()
	store, ok := s.repo.(taskrepo.SilentRestoreRepository)
	if !ok || ownerCtx == nil || s.silentRestoreOwnerContext == nil {
		return clarification.ErrClarificationSessionRecoveryRequired
	}
	candidate, err := s.focusedRestartCandidate(ctx, &LaunchSessionRequest{TaskID: taskID, SessionID: sessionID})
	if err != nil || candidate == nil {
		return clarification.ErrClarificationSessionRecoveryRequired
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

	block, err = s.GetOpenSessionRecoveryBlock(ctx, sessionID)
	if err != nil || block != nil {
		return clarification.ErrClarificationSessionRecoveryRequired
	}
	return nil
}
