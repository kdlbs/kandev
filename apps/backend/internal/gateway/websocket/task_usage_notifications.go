package websocket

import (
	"context"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// changesTaskUsage reports whether a broadcast event can change a task's
// workflow usage breakdown: turn boundaries, pauses and session removal. Step
// moves and closure reach clients as task events, which they already follow.
func changesTaskUsage(action string, data interface{}) bool {
	switch action {
	case ws.ActionSessionTurnStarted, ws.ActionSessionTurnCompleted, ws.ActionSessionTurnRemoved,
		ws.ActionSessionRemoved:
		return true
	case ws.ActionSessionMessageAdded, ws.ActionSessionMessageUpdated:
		switch models.MessageType(extractStringField(data, "type")) {
		case models.MessageTypePermissionRequest, models.MessageTypeClarificationRequest:
			return true
		}
	}
	return false
}

// subscribeTaskUsageWrites relays committed usage writes to task subscribers.
func (b *TaskEventBroadcaster) subscribeTaskUsageWrites(eventBus bus.EventBus) {
	subject := events.BuildSessionUsageUpdatedWildcardSubject()
	sub, err := eventBus.Subscribe(subject, func(_ context.Context, event *bus.Event) error {
		b.notifyTaskUsage(event.Data)
		return nil
	})
	if err != nil {
		b.logger.Error("failed to subscribe to events", zap.String("subject", subject), zap.Error(err))
		return
	}
	b.keepSubscription(sub)
}

// notifyTaskUsage tells a task's subscribers to refetch. The payload carries
// only the task ID.
func (b *TaskEventBroadcaster) notifyTaskUsage(data interface{}) {
	taskID := extractTaskID(data)
	if taskID == "" {
		return
	}
	msg, err := ws.NewNotification(ws.ActionTaskUsageUpdated, map[string]string{"task_id": taskID})
	if err != nil {
		b.logger.Error("failed to build task usage notification", zap.Error(err))
		return
	}
	b.hub.BroadcastToTask(taskID, msg)
}
