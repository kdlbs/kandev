package lifecycle

import (
	"context"
	"net/http"
	"strings"
	"sync"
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
	pending := streams.PendingAgentPermission{
		SessionID: "session-ssh",
		RequestID: "original-request",
		PendingID: "original-pending",
		Status:    streams.PermissionStatusPending,
	}
	process := newSSHPendingPermissionProcess("native-execution-id", pending)
	rt, record, server := sshDeliveryRecoveryFixtureWithAgentStreamAndSubmission(
		t,
		process.instanceID,
		process.streamHandler(t),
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
	original := listSSHPendingPermissions(t, ctx, prior.Client)
	require.Equal(t, []streams.PendingAgentPermission{pending}, original)
	require.Equal(t, process.instanceID, getMetadataString(prior.Metadata, MetadataKeySSHAgentctlInstanceID))

	rt.mu.Lock()
	old := rt.sessions[record.AgentExecutionID]
	rt.mu.Unlock()
	rt.transportTeardown(record.AgentExecutionID, old, "test_disconnect", 0)
	_, err = prior.Client.GetStatus(ctx)
	require.Error(t, err)

	manager := newTestManager(t)
	manager.executorRegistry = NewExecutorRegistry(newTestLogger())
	manager.executorRegistry.Register(rt)
	manager.secretStore = &mockSecretStore{store: map[string]string{"test-auth": "refreshed-auth-token"}}
	writer := &captureExecutorRunningWriter{prior: record}
	manager.SetExecutorRunningWriter(writer)
	execution := &AgentExecution{
		ID: record.AgentExecutionID, TaskID: record.TaskID, SessionID: record.SessionID,
		RuntimeName: record.Runtime, WorkspacePath: "/remote/task", ACPSessionID: "native-conversation-ssh",
		agentctl: prior.Client, DeliveryMode: DurableDeliveryV1,
		DeliveryIncarnationID: "incarnation-ssh", DeliveryHarnessGeneration: 1,
		DeliveryStreamID: "stream-ssh", promptGeneration: 1,
	}
	execution.metadata = cloneSSHMetadata(prior.Metadata)
	execution.setMetadataValue(MetadataKeyAuthTokenSecret, "test-auth")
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
	require.Equal(t, original, recovered)
	require.Equal(t, process.instanceID, getMetadataString(execution.MetadataSnapshot(), MetadataKeySSHAgentctlInstanceID))
	require.Equal(t, record.AgentExecutionID, writer.running.AgentExecutionID)
	for _, command := range server.commands() {
		require.False(t, strings.Contains(command, "agentctl start"), command)
	}
}

func listSSHPendingPermissions(t *testing.T, ctx context.Context, client *agentctl.Client) []streams.PendingAgentPermission {
	t.Helper()
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
	t.Cleanup(client.CloseUpdatesStream)
	permissions, err := client.ListPendingPermissions(ctx)
	require.NoError(t, err)
	return permissions
}

type sshPendingPermissionProcess struct {
	instanceID string
	mu         sync.RWMutex
	pending    map[string]streams.PendingAgentPermission
}

func newSSHPendingPermissionProcess(instanceID string, pending streams.PendingAgentPermission) *sshPendingPermissionProcess {
	return &sshPendingPermissionProcess{
		instanceID: instanceID,
		pending:    map[string]streams.PendingAgentPermission{pending.PendingID: pending},
	}
}

func (p *sshPendingPermissionProcess) streamHandler(t *testing.T) http.HandlerFunc {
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
			p.mu.RLock()
			permissions := make([]streams.PendingAgentPermission, 0, len(p.pending))
			for _, permission := range p.pending {
				permissions = append(permissions, permission)
			}
			p.mu.RUnlock()
			resp, err := ws.NewResponse(msg.ID, msg.Action, streams.PermissionListResponse{
				Permissions: permissions,
				Total:       len(permissions),
			})
			if !assert.NoError(t, err) || !assert.NoError(t, conn.WriteJSON(resp)) {
				return
			}
		}
	}
}
