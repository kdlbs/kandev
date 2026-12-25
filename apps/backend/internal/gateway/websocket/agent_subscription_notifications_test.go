package websocket

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestAgentSubscriptionChangedForwarding(t *testing.T) {
	hub := newAccessTestHub(t)
	hub.setAuthPolicy(AuthPolicy{
		Enforced: func() bool { return true },
		WorkspaceOwner: func(_ context.Context, workspaceID string) (string, error) {
			if workspaceID == "ws-a" {
				return "user-a", nil
			}
			return "", errors.New("unknown workspace")
		},
	})
	owner := registerAccessClient(t, hub, "owner", authn.Identity{UserID: "user-a", Role: authn.RoleMember})
	foreign := registerAccessClient(t, hub, "foreign", authn.Identity{UserID: "user-b", Role: authn.RoleMember})
	eventBus := bus.NewMemoryEventBus(testLogger())
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	RegisterTaskNotifications(ctx, eventBus, hub, testLogger())

	payload := map[string]interface{}{
		"workspace_id":          "ws-a",
		"subscription_id":       "subscription-1",
		"subscriber_task_id":    "task-1",
		"subscriber_session_id": "session-1",
		"target_task_id":        "task-2",
		"status":                "active",
		"revision":              3,
	}
	require.NoError(t, eventBus.Publish(ctx, events.AgentSubscriptionChanged,
		bus.NewEvent(events.AgentSubscriptionChanged, "test", payload),
	))

	require.Equal(t, []string{ws.ActionAgentSubscriptionChanged}, receivedActions(owner))
	require.Empty(t, receivedActions(foreign), "another workspace owner must not receive the subscription")
}
