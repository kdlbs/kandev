package websocket

import (
	"context"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// automationRunCreatedFields are the only event fields forwarded to clients.
var automationRunCreatedFields = []string{"workspace_id", "automation_id", "run_id", "status"}

// automationChangedFields are the only event fields forwarded to clients.
var automationChangedFields = []string{"workspace_id", "automation_id"}

func (b *SystemEventBroadcaster) subscribeAutomationChanged(eventBus bus.EventBus) {
	b.subscribeWorkspaceFields(eventBus, events.AutomationChanged, ws.ActionAutomationChanged, automationChangedFields)
}

func (b *SystemEventBroadcaster) subscribeAutomationRunCreated(eventBus bus.EventBus) {
	b.subscribeWorkspaceFields(eventBus, events.AutomationRunCreated, ws.ActionAutomationRunCreated, automationRunCreatedFields)
}

// subscribeWorkspaceFields forwards only the listed string fields of an event to
// the clients of its workspace, and drops an event that names no workspace.
func (b *SystemEventBroadcaster) subscribeWorkspaceFields(
	eventBus bus.EventBus, subject, action string, fields []string,
) {
	sub, err := eventBus.Subscribe(subject, func(_ context.Context, event *bus.Event) error {
		data, ok := event.Data.(map[string]any)
		if !ok {
			return nil
		}
		workspaceID := extractWorkspaceID(data)
		if workspaceID == "" {
			return nil
		}
		payload := make(map[string]any, len(fields))
		for _, field := range fields {
			if value, ok := data[field].(string); ok {
				payload[field] = value
			}
		}
		msg, err := ws.NewNotification(action, payload)
		if err != nil {
			return err
		}
		b.hub.BroadcastToWorkspaceOrDrop(workspaceID, msg)
		return nil
	})
	if err != nil {
		b.logger.Error("failed to subscribe to workspace notifications", zap.String("subject", subject), zap.Error(err))
		return
	}
	b.subscriptions = append(b.subscriptions, sub)
}
