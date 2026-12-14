package websocket

import (
	"encoding/json"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestTaskEventBroadcasterOmitsWindowsJobName(t *testing.T) {
	const published = `{
		"session_id": "session-1",
		"workspace_id": "workspace-1",
		"session_metadata": {
			"agent_delivery_recovery": {
				"phase": "uncertain",
				"revision": 7,
				"original_runtime": {"pid": 42, "windows_job_name": "Local\\kandev-agentctl-fixture"}
			}
		}
	}`
	const want = `{
		"session_id": "session-1",
		"workspace_id": "workspace-1",
		"session_metadata": {
			"agent_delivery_recovery": {
				"phase": "uncertain",
				"revision": 7,
				"original_runtime": {"pid": 42}
			}
		}
	}`
	var eventData map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(published), &eventData))
	log := testLogger()
	hub := NewHub(nil, log)
	broadcaster := &TaskEventBroadcaster{hub: hub, logger: log}
	event := bus.NewEvent(events.TaskSessionStateChanged, "orchestrator", eventData)

	require.NoError(t, broadcaster.broadcastEvent(t.Context(), event, ws.ActionSessionStateChanged))
	select {
	case notification := <-hub.broadcast:
		require.Equal(t, ws.ActionSessionStateChanged, notification.Action)
		require.JSONEq(t, want, string(notification.Payload))
	default:
		t.Fatal("no session state notification was broadcast")
	}

	metadata, err := json.Marshal(event.Data)
	require.NoError(t, err)
	require.JSONEq(t, published, string(metadata))
}
