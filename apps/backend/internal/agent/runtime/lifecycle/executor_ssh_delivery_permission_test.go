package lifecycle

import (
	"context"
	"net/http"
	"sync/atomic"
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
	t.Run("original agent", func(t *testing.T) {
		testSSHLiveDeliveryPermissionRecovery(t, false)
	})
	t.Run("fresh agent has no original permission", func(t *testing.T) {
		testSSHLiveDeliveryPermissionRecovery(t, true)
	})
}

func testSSHLiveDeliveryPermissionRecovery(t *testing.T, replaceAgent bool) {
	t.Helper()
	pending := streams.PendingAgentPermission{
		SessionID: "session-ssh",
		RequestID: "original-request",
		PendingID: "original-pending",
		Status:    streams.PermissionStatusPending,
	}
	originalAgent := &sshPermissionAgent{}
	var currentAgent atomic.Pointer[sshPermissionAgent]
	currentAgent.Store(originalAgent)
	rt, record, _ := sshDeliveryRecoveryFixtureWithAgentStream(t, func(w http.ResponseWriter, req *http.Request) {
		currentAgent.Load().serveStream(t, w, req)
	})
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	instances, _, err := rt.RecoverInstancesDetailed(ctx, []*models.ExecutorRunning{record})
	require.NoError(t, err)
	require.Len(t, instances, 1)
	prior := instances[0]
	openSSHPermissionStream(t, ctx, prior.Client)
	require.Empty(t, listSSHPendingPermissions(t, ctx, prior.Client))
	originalAgent.pending.Store(&pending)
	original := listSSHPendingPermissions(t, ctx, prior.Client)
	require.Equal(t, []streams.PendingAgentPermission{pending}, original)

	rt.mu.Lock()
	old := rt.sessions[record.AgentExecutionID]
	rt.mu.Unlock()
	rt.transportTeardown(record.AgentExecutionID, old, "test_disconnect", 0)
	_, err = prior.Client.GetStatus(ctx)
	require.Error(t, err)

	if replaceAgent {
		// A fresh agent can answer on the same endpoint without owning the pending request.
		currentAgent.Store(&sshPermissionAgent{})
	}
	refresh, err := rt.ReconnectDeliveryInstance(ctx, prior)
	require.NoError(t, err)
	require.NotNil(t, refresh)
	t.Cleanup(refresh.Abort)
	require.NoError(t, refresh.Commit(func() {}))
	require.False(t, refresh.ProcessRestarted)
	require.Equal(t, prior.InstanceID, refresh.Instance.InstanceID)
	openSSHPermissionStream(t, ctx, refresh.Instance.Client)
	recovered := listSSHPendingPermissions(t, ctx, refresh.Instance.Client)
	if replaceAgent {
		require.Empty(t, recovered)
		return
	}
	require.Equal(t, original, recovered)
}

func openSSHPermissionStream(t *testing.T, ctx context.Context, client *agentctl.Client) {
	t.Helper()
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
	t.Cleanup(client.CloseUpdatesStream)
}

func listSSHPendingPermissions(t *testing.T, ctx context.Context, client *agentctl.Client) []streams.PendingAgentPermission {
	t.Helper()
	permissions, err := client.ListPendingPermissions(ctx)
	require.NoError(t, err)
	return permissions
}

type sshPermissionAgent struct {
	pending atomic.Pointer[streams.PendingAgentPermission]
}

func (a *sshPermissionAgent) serveStream(t *testing.T, w http.ResponseWriter, req *http.Request) {
	t.Helper()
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
		var permissions []streams.PendingAgentPermission
		if pending := a.pending.Load(); pending != nil {
			permissions = []streams.PendingAgentPermission{*pending}
		}
		resp, err := ws.NewResponse(msg.ID, msg.Action, streams.PermissionListResponse{
			Permissions: permissions,
			Total:       len(permissions),
		})
		if !assert.NoError(t, err) || !assert.NoError(t, conn.WriteJSON(resp)) {
			return
		}
	}
}
