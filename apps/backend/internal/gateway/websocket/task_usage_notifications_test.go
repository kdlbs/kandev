package websocket

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestTaskEventBroadcaster_TellsTaskSubscribersUsageChanged(t *testing.T) {
	log := testLogger()
	eventBus := bus.NewMemoryEventBus(log)
	hub := newTestHub(t)
	client := newTestClient("task-usage")
	registerTestClient(hub, client)
	hub.SubscribeToTask(client, "task-usage-1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = RegisterTaskNotifications(ctx, eventBus, hub, log)

	publish := func(subject, eventType string, data map[string]interface{}) {
		require.NoError(t, eventBus.Publish(ctx, subject, bus.NewEvent(eventType, "test", data)))
	}
	data := map[string]interface{}{"task_id": "task-usage-1", "session_id": "session-1", "turn_id": "turn-1"}
	publish(events.BuildSessionUsageUpdatedSubject("session-1"), events.SessionUsageUpdated, data)
	publish(events.TurnStarted, events.TurnStarted, data)
	publish(events.MessageAdded, events.MessageAdded, map[string]interface{}{
		"task_id": "task-usage-1", "session_id": "session-1", "type": "permission_request",
	})
	publish(events.MessageAdded, events.MessageAdded, map[string]interface{}{
		"task_id": "task-usage-1", "session_id": "session-1", "type": "message",
	})

	var notified int
	for {
		select {
		case sent := <-client.send:
			var message ws.Message
			require.NoError(t, json.Unmarshal(sent.data, &message))
			if message.Action != ws.ActionTaskUsageUpdated {
				continue
			}
			require.JSONEq(t, `{"task_id":"task-usage-1"}`, string(message.Payload))
			notified++
		default:
			require.Equal(t, 3, notified)
			return
		}
	}
}
