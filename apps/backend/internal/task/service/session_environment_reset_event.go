package service

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
)

// publishSessionEnvironmentReset tells the subscribers of the detached
// sessions that their environment no longer exists, so open Terminal and
// Files panes stop showing it until the session launches a new one.
func (s *Service) publishSessionEnvironmentReset(ctx context.Context, taskID, environmentID string, sessionIDs []string) {
	if s.eventBus == nil || len(sessionIDs) == 0 {
		return
	}
	payload := map[string]any{
		"task_id":        taskID,
		"environment_id": environmentID,
		"session_ids":    sessionIDs,
	}
	publishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := s.eventBus.Publish(publishCtx, events.SessionEnvironmentReset, bus.NewEvent(
		events.SessionEnvironmentReset, "task-service", payload,
	)); err != nil {
		s.logger.Warn("failed to publish environment reset notification",
			zap.String("env_id", environmentID), zap.Error(err))
	}
}
