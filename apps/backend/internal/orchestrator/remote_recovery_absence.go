package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
)

// SettleAbsentRemoteOwner makes an interrupted session promptable while the
// lifecycle manager still holds its launch guard.
func (s *Service) SettleAbsentRemoteOwner(ctx context.Context, owner *models.ExecutorRunning) error {
	if owner == nil {
		return errors.New("absent remote owner is required")
	}
	session, err := s.repo.GetTaskSession(ctx, owner.SessionID)
	if err != nil {
		return fmt.Errorf("load interrupted remote session: %w", err)
	}
	if session == nil || session.TaskID != owner.TaskID ||
		(session.AgentExecutionID != "" && session.AgentExecutionID != owner.AgentExecutionID) {
		return models.ErrExecutionRotated
	}
	if session.State != models.TaskSessionStateRunning && session.State != models.TaskSessionStateStarting {
		return nil
	}

	// Close the turn before changing the pinned session state so a failed
	// write can retry without treating our own change as a new owner.
	if err := s.abandonAbsentRemoteTurns(ctx, session.ID); err != nil {
		return err
	}
	const waiting = models.TaskSessionStateWaitingForInput
	changed, updatedAt, err := s.repo.UpdateTaskSessionStateIfCurrentIdentity(
		ctx, session.TaskID, session.ID, session.QueueIncarnationID, session.State, waiting, "",
	)
	if err != nil {
		return fmt.Errorf("move interrupted remote session to waiting: %w", err)
	}
	if !changed {
		return models.ErrExecutionRotated
	}

	s.releaseCeilingIfLeftPopulation(session.ID, session.State, waiting)
	s.publishAcceptedTaskSessionState(ctx, session.TaskID, session.ID, session.State, waiting, "",
		&updatedAt, taskSessionAfterStateWrite(session, waiting, "", updatedAt))
	s.onSessionStateChangedForParkedProjection(ctx, session.TaskID, session.ID, session.State, waiting)
	s.writeTaskReviewState(ctx, session.TaskID, session.ID)
	s.markTaskInterruptedAfterRestart(ctx, session.TaskID, session)
	return nil
}

func (s *Service) abandonAbsentRemoteTurns(ctx context.Context, sessionID string) error {
	if s.turnService == nil {
		return errors.New("turn service unavailable for remote recovery")
	}
	if err := s.turnService.AbandonOpenTurns(ctx, sessionID); err != nil {
		return fmt.Errorf("abandon interrupted remote turns: %w", err)
	}
	active, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil && !isNoActiveTurnError(err) {
		return fmt.Errorf("verify interrupted remote turn closure: %w", err)
	}
	if active != nil {
		return errors.New("interrupted remote turn remains open")
	}
	s.activeTurns.Delete(sessionID)
	return nil
}

func (s *Service) markTaskInterruptedAfterRestart(ctx context.Context, taskID string, session *models.TaskSession) {
	setter, supported := s.repo.(interface {
		SetTaskInterruptedSessionIfNotArchived(
			context.Context, string, string, models.InterruptedSessionMarker,
		) (bool, error)
	})
	if !supported {
		s.logger.Warn("task repository does not support scoped interruption markers",
			zap.String("task_id", taskID), zap.String("session_id", session.ID))
		return
	}
	marker := models.InterruptedSessionMarker{
		IncarnationID: session.QueueIncarnationID,
		InterruptedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Token:         uuid.NewString(),
	}
	changed, err := setter.SetTaskInterruptedSessionIfNotArchived(ctx, taskID, session.ID, marker)
	if err != nil {
		s.logger.Warn("failed to mark task interrupted after restart", zap.String("task_id", taskID), zap.Error(err))
		return
	}
	if !changed {
		return
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		s.logger.Warn("failed to load task after restart interruption marker",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	s.publishTaskUpdated(ctx, task)
}
