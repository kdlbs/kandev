package lifecycle

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// @covers AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.4
func TestSSHLiveDeliveryRecoveryPreservesPendingPermission(t *testing.T) {
	pending := streams.PendingAgentPermission{
		SessionID: "session-ssh",
		RequestID: "original-request",
		PendingID: "original-pending",
		Status:    streams.PermissionStatusPending,
	}
	rt, record, _ := sshDeliveryRecoveryFixtureWithAgentStream(t, sshPendingPermissionStream(t, pending))
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	instances, _, err := rt.RecoverInstancesDetailed(ctx, []*models.ExecutorRunning{record})
	require.NoError(t, err)
	require.Len(t, instances, 1)
	prior := instances[0]
	original := listSSHPendingPermissions(t, ctx, prior.Client)
	require.Equal(t, []streams.PendingAgentPermission{pending}, original)

	rt.mu.Lock()
	old := rt.sessions[record.AgentExecutionID]
	rt.mu.Unlock()
	rt.transportTeardown(record.AgentExecutionID, old, "test_disconnect", 0)
	_, err = prior.Client.GetStatus(ctx)
	require.Error(t, err)

	refresh, err := rt.ReconnectDeliveryInstance(ctx, prior)
	require.NoError(t, err)
	require.NotNil(t, refresh)
	t.Cleanup(refresh.Abort)
	require.NoError(t, refresh.Commit(func() {}))
	require.False(t, refresh.ProcessRestarted)
	require.Equal(t, prior.InstanceID, refresh.Instance.InstanceID)
	require.Equal(t, original, listSSHPendingPermissions(t, ctx, refresh.Instance.Client))
}

func listSSHPendingPermissions(t *testing.T, ctx context.Context, client *agentctl.Client) []streams.PendingAgentPermission {
	t.Helper()
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
	t.Cleanup(client.CloseUpdatesStream)
	permissions, err := client.ListPendingPermissions(ctx)
	require.NoError(t, err)
	return permissions
}

func sshPendingPermissionStream(t *testing.T, pending streams.PendingAgentPermission) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, req *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, req, nil)
		if !assert.NoError(t, err) {
			return
		}
		defer func() { _ = conn.Close() }()

		for {
			var msg ws.Message
			if err := conn.ReadJSON(&msg); err != nil {
				return
			}
			if msg.Action != "agent.permissions.list" {
				t.Errorf("unexpected action on live permission stream: %q", msg.Action)
				return
			}
			resp, err := ws.NewResponse(msg.ID, msg.Action, streams.PermissionListResponse{
				Permissions: []streams.PendingAgentPermission{pending},
				Total:       1,
			})
			if !assert.NoError(t, err) || !assert.NoError(t, conn.WriteJSON(resp)) {
				return
			}
		}
	}
}
