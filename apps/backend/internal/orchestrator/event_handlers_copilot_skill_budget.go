package orchestrator

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
)

// handleCopilotSkillBudgetWarning announces the committed session warning.
// Durable delivery already wrote the session value and marked the event with
// its committed snapshot; legacy delivery commits it here once.
func (s *Service) handleCopilotSkillBudgetWarning(
	ctx context.Context,
	taskID, sessionID, observedAt string,
	data any,
) {
	if sessionID == "" {
		return
	}
	fields, _ := data.(map[string]any)
	projected, _ := fields[streams.AgentEventDataCopilotSkillBudgetWarningProjected].(bool)
	if projected {
		changed, _ := fields[streams.AgentEventDataCopilotSkillBudgetWarningChanged].(bool)
		if !changed {
			return
		}
		at := readCopilotSkillBudgetWarningTime(
			copilotSkillBudgetWarningString(fields[streams.AgentEventDataCopilotSkillBudgetWarningAt]),
		)
		text := copilotSkillBudgetWarningString(fields[streams.AgentEventDataCopilotSkillBudgetWarningText])
		revision := copilotSkillBudgetWarningRevision(fields[streams.AgentEventDataCopilotSkillBudgetWarningRevision])
		if at.IsZero() || text == "" {
			session, err := s.repo.GetTaskSession(ctx, sessionID)
			if err != nil || session == nil || session.CopilotSkillBudgetWarningAt == nil {
				s.logger.Warn("failed to read committed Copilot skill budget warning",
					zap.String("task_id", taskID),
					zap.String("session_id", sessionID),
					zap.Error(err))
				return
			}
			at = session.CopilotSkillBudgetWarningAt.UTC()
			text = session.CopilotSkillBudgetWarningText
			revision = session.CopilotSkillBudgetWarningRevision
		}
		s.publishCopilotSkillBudgetWarning(ctx, taskID, sessionID, at, text, revision)
		return
	}

	text := copilotSkillBudgetWarningString(fields[streams.AgentEventDataCopilotSkillBudgetWarningText])
	if text == "" {
		return
	}
	observed := time.Now().UTC()
	if observedAt != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, observedAt); err == nil {
			observed = parsed.UTC()
		}
	}
	projection, err := s.repo.RecordTaskSessionCopilotSkillBudgetWarning(
		ctx, sessionID, observed, text,
	)
	if err != nil {
		s.logger.Warn("failed to record Copilot skill budget warning",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if !projection.Changed {
		return
	}
	s.publishCopilotSkillBudgetWarning(
		ctx, taskID, sessionID, projection.CommittedAt, projection.Text, projection.Revision,
	)
}

func (s *Service) publishCopilotSkillBudgetWarning(
	ctx context.Context,
	taskID, sessionID string,
	at time.Time,
	text string,
	revision int64,
) {
	if s.eventBus == nil || sessionID == "" || at.IsZero() || text == "" {
		return
	}
	data := map[string]interface{}{
		metaKeyTaskID:                           taskID,
		metaKeySessionID:                        sessionID,
		"copilot_skill_budget_warning_at":       at.UTC().Format(time.RFC3339Nano),
		"copilot_skill_budget_warning_text":     text,
		"copilot_skill_budget_warning_revision": revision,
	}
	if err := s.eventBus.Publish(ctx, events.BuildSessionCopilotSkillBudgetWarningSubject(sessionID), bus.NewEvent(
		events.SessionCopilotSkillBudgetWarning,
		"orchestrator",
		data,
	)); err != nil {
		s.logger.Warn("failed to publish Copilot skill budget warning",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

func copilotSkillBudgetWarningString(value any) string {
	text, _ := value.(string)
	return text
}

func copilotSkillBudgetWarningRevision(value any) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case int:
		return int64(typed)
	case float64:
		return int64(typed)
	default:
		return 0
	}
}

func readCopilotSkillBudgetWarningTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed.UTC()
}
