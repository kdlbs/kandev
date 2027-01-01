package automation

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
)

// publishAutomationChanged announces a committed automation definition or run
// history change to the automation's workspace. It carries identifiers only,
// and a failure never affects the write that triggered it.
func (s *Service) publishAutomationChanged(ctx context.Context, workspaceID, automationID string) {
	if workspaceID == "" || automationID == "" || s.eventBus == nil {
		return
	}
	data := map[string]any{
		"workspace_id":  workspaceID,
		"automation_id": automationID,
	}
	event := bus.NewEvent(events.AutomationChanged, "automation_service", data)
	if err := s.eventBus.Publish(ctx, events.AutomationChanged, event); err != nil && s.logger != nil {
		s.logger.Warn("failed to publish automation.changed",
			zap.String("workspace_id", workspaceID),
			zap.String("automation_id", automationID),
			zap.Error(err))
	}
}

func (s *Service) automationWorkspaceForChange(ctx context.Context, automationID string) string {
	workspaceID, err := s.store.automationWorkspaceID(ctx, automationID)
	if err != nil || workspaceID == "" {
		if s.logger != nil {
			s.logger.Warn("skipped automation.changed: workspace unknown",
				zap.String("automation_id", automationID),
				zap.Error(err))
		}
		return ""
	}
	return workspaceID
}

// DisableByAgentProfile disables every enabled automation bound to an agent
// profile and publishes one change event for each disabled automation.
func (s *Service) DisableByAgentProfile(ctx context.Context, agentProfileID string) ([]AgentProfileBinding, error) {
	bindings, err := s.store.DisableByAgentProfile(ctx, agentProfileID)
	if err != nil {
		return nil, err
	}
	for _, binding := range bindings {
		s.publishAutomationChanged(ctx, binding.WorkspaceID, binding.ID)
	}
	return bindings, nil
}
