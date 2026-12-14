package orchestrator

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
)

// handleCopilotManagedPluginsWarning commits the first warning for legacy
// delivery and announces the committed timestamp once. Durable delivery already
// commits the session value with its inbox cursor, and marks the first
// projection on the event.
func (s *Service) handleCopilotManagedPluginsWarning(
	ctx context.Context,
	taskID, sessionID, observedAt string,
	data any,
) {
	if sessionID == "" {
		return
	}
	firstProjection, firstAt := copilotManagedPluginsWarningProjection(data)
	if firstProjection {
		committedAt := readCopilotManagedPluginsWarningFirstAt(firstAt)
		if committedAt.IsZero() {
			session, err := s.repo.GetTaskSession(ctx, sessionID)
			if err != nil || session == nil || session.CopilotManagedPluginsWarningAt == nil {
				s.logger.Warn("failed to read committed Copilot managed plugin warning",
					zap.String("task_id", taskID),
					zap.String("session_id", sessionID),
					zap.Error(err))
				return
			}
			committedAt = session.CopilotManagedPluginsWarningAt.UTC()
		}
		s.publishCopilotManagedPluginsWarning(ctx, taskID, sessionID, committedAt)
		return
	}

	observed := time.Now().UTC()
	if observedAt != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, observedAt); err == nil {
			observed = parsed.UTC()
		}
	}
	committedAt, created, err := s.repo.RecordTaskSessionCopilotManagedPluginsWarning(
		ctx, sessionID, observed,
	)
	if err != nil {
		s.logger.Warn("failed to record Copilot managed plugin warning",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if !created {
		return
	}
	s.publishCopilotManagedPluginsWarning(ctx, taskID, sessionID, committedAt)
}

func copilotManagedPluginsWarningProjection(data any) (bool, string) {
	fields, ok := data.(map[string]any)
	if !ok {
		return false, ""
	}
	first, _ := fields[streams.AgentEventDataCopilotManagedPluginsWarningFirst].(bool)
	firstAt, _ := fields[streams.AgentEventDataCopilotManagedPluginsWarningFirstAt].(string)
	return first, firstAt
}

func readCopilotManagedPluginsWarningFirstAt(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed.UTC()
}

func (s *Service) publishCopilotManagedPluginsWarning(
	ctx context.Context,
	taskID, sessionID string,
	committedAt time.Time,
) {
	if s.eventBus == nil || sessionID == "" || committedAt.IsZero() {
		return
	}
	data := map[string]interface{}{
		metaKeyTaskID:                        taskID,
		metaKeySessionID:                     sessionID,
		"copilot_managed_plugins_warning_at": committedAt.UTC().Format(time.RFC3339Nano),
	}
	if err := s.eventBus.Publish(ctx, events.BuildSessionCopilotManagedPluginsWarningSubject(sessionID), bus.NewEvent(
		events.SessionCopilotManagedPluginsWarning,
		"orchestrator",
		data,
	)); err != nil {
		s.logger.Warn("failed to publish Copilot managed plugin warning",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}
