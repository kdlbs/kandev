package service

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/task/models"
)

var (
	ErrTaskInterruptionStampRequired = errors.New("task interruption stamp is required")
	ErrTaskInterruptionStale         = errors.New("task interruption stamp is stale")
	ErrTaskInterruptionNotFound      = errors.New("task interruption not found")
)

type taskInterruptionStore interface {
	DismissTaskInterruptionIfStamp(
		ctx context.Context,
		taskID, stamp string,
	) (models.TaskInterruptionDismissResult, error)
}

// DismissTaskInterruption acknowledges the exact warning identity observed in
// the task menu. A stale observation publishes the current projection so open
// clients can offer a retry against the replacement warning.
func (s *Service) DismissTaskInterruption(ctx context.Context, taskID, stamp string) error {
	if taskID == "" || stamp == "" {
		return ErrTaskInterruptionStampRequired
	}
	if err := s.authorizeTaskID(ctx, taskID); err != nil {
		return err
	}
	store, ok := s.tasks.(taskInterruptionStore)
	if !ok {
		return errors.New("task interruption store is unavailable")
	}
	result, err := store.DismissTaskInterruptionIfStamp(context.WithoutCancel(ctx), taskID, stamp)
	if err != nil {
		return err
	}
	switch result {
	case models.TaskInterruptionDismissed:
		s.PublishTaskUpdatedByID(context.WithoutCancel(ctx), taskID)
		return nil
	case models.TaskInterruptionDismissStale:
		s.PublishTaskUpdatedByID(context.WithoutCancel(ctx), taskID)
		return ErrTaskInterruptionStale
	default:
		// A missed dismissal event can leave clients with a warning that no
		// longer exists. Publish the authoritative task projection before
		// returning the not-found response so those clients can recover.
		s.PublishTaskUpdatedByID(context.WithoutCancel(ctx), taskID)
		return ErrTaskInterruptionNotFound
	}
}
