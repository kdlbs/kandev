package lifecycle

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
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
	originalAgent := newSSHPendingPermissionProcess("native-execution-id")
	var currentAgent atomic.Pointer[sshPendingPermissionProcess]
	currentAgent.Store(originalAgent)
	agentStream := func(w http.ResponseWriter, req *http.Request) {
		currentAgent.Load().serveStream(t, w, req)
	}
	rt, record, server := sshDeliveryRecoveryFixtureWithAgentStreamAndSubmission(
		t,
		originalAgent.instanceID,
		agentStream,
		journal.Submission{
			ID: "prompt-ssh", SessionID: "session-ssh", IncarnationID: "incarnation-ssh",
			HarnessGeneration: 1, StreamID: "stream-ssh", State: journal.SubmissionDispatching,
		},
	)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	instances, _, err := rt.RecoverInstancesDetailed(ctx, []*models.ExecutorRunning{record})
	require.NoError(t, err)
	require.Len(t, instances, 1)
	prior := instances[0]
	disconnected := openSSHPermissionStream(t, ctx, prior.Client)
	require.Empty(t, listSSHPendingPermissions(t, ctx, prior.Client))
	originalAgent.pending.Store(&pending)
	original := listSSHPendingPermissions(t, ctx, prior.Client)
	require.Equal(t, []streams.PendingAgentPermission{pending}, original)
	require.Equal(t, originalAgent.instanceID, getMetadataString(prior.Metadata, MetadataKeySSHAgentctlInstanceID))

	rt.mu.Lock()
	old := rt.sessions[record.AgentExecutionID]
	rt.mu.Unlock()
	rt.transportTeardown(record.AgentExecutionID, old, "test_disconnect", 0)
	_, err = prior.Client.GetStatus(ctx)
	require.Error(t, err)
	select {
	case <-disconnected:
	case <-ctx.Done():
		t.Fatalf("waiting for the original agent stream to disconnect: %v", ctx.Err())
	}

	if replaceAgent {
		// A fresh agent can answer on the same endpoint without owning the pending request.
		currentAgent.Store(newSSHPendingPermissionProcess(originalAgent.instanceID))
	}
	manager := newTestManager(t)
	manager.executorRegistry = NewExecutorRegistry(newTestLogger())
	manager.executorRegistry.Register(rt)
	manager.secretStore = &mockSecretStore{store: map[string]string{kubernetesRuntimeSecretID(record.AgentExecutionID, runtimeAuthKind): "refreshed-auth-token"}}
	writer := &captureExecutorRunningWriter{prior: record}
	manager.SetExecutorRunningWriter(writer)
	execution := &AgentExecution{
		ID: record.AgentExecutionID, TaskID: record.TaskID, SessionID: record.SessionID,
		RuntimeName: record.Runtime, WorkspacePath: "/remote/task",
		agentctl: prior.Client, DeliveryMode: DurableDeliveryV1,
		DeliveryIncarnationID: "incarnation-ssh", DeliveryHarnessGeneration: 1,
		DeliveryStreamID: "stream-ssh", promptGeneration: 1,
	}
	execution.setACPSessionID("native-conversation-ssh")
	execution.metadata = cloneSSHMetadata(prior.Metadata)
	execution.setMetadataValue(MetadataKeyAuthTokenSecret, kubernetesRuntimeSecretID(record.AgentExecutionID, runtimeAuthKind))
	execution.setDeliverySubmissionID("prompt-ssh")
	require.NoError(t, manager.executionStore.Add(execution))

	identity := AgentDeliveryRecoveryIdentity{
		TaskID: record.TaskID, SessionID: record.SessionID, ExecutionID: record.AgentExecutionID,
		SubmissionID: "prompt-ssh", StreamID: "stream-ssh", IncarnationID: "incarnation-ssh",
		HarnessGeneration: 1, PromptGeneration: 1,
	}
	result := manager.RecoverAgentPromptStreamWithIdentity(ctx, identity)
	require.Equal(t, DeliveryReconciliationRunningAttached, result.Outcome, "%+v", result)

	recovered, err := manager.ListPendingPermissionsBySessionID(ctx, record.SessionID)
	require.NoError(t, err)
	if replaceAgent {
		require.Empty(t, recovered)
	} else {
		require.Equal(t, original, recovered)
	}
	require.Equal(t, originalAgent.instanceID, getMetadataString(execution.MetadataSnapshot(), MetadataKeySSHAgentctlInstanceID))
	require.Equal(t, record.AgentExecutionID, writer.running.AgentExecutionID)
	for _, command := range server.commands() {
		require.False(t, strings.Contains(command, "agentctl start"), command)
	}
}

func openSSHPermissionStream(t *testing.T, ctx context.Context, client *agentctl.Client) <-chan struct{} {
	t.Helper()
	disconnected := make(chan struct{})
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, func(error) {
		close(disconnected)
	}))
	t.Cleanup(client.CloseUpdatesStream)
	return disconnected
}

func listSSHPendingPermissions(t *testing.T, ctx context.Context, client *agentctl.Client) []streams.PendingAgentPermission {
	t.Helper()
	permissions, err := client.ListPendingPermissions(ctx)
	require.NoError(t, err)
	return permissions
}

type sshPendingPermissionProcess struct {
	instanceID string
	pending    atomic.Pointer[streams.PendingAgentPermission]
}

func newSSHPendingPermissionProcess(instanceID string) *sshPendingPermissionProcess {
	return &sshPendingPermissionProcess{instanceID: instanceID}
}

func (p *sshPendingPermissionProcess) serveStream(t *testing.T, w http.ResponseWriter, req *http.Request) {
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
		if pending := p.pending.Load(); pending != nil {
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
