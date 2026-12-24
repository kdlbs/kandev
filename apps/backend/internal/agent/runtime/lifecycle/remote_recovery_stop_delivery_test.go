package lifecycle

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestRemoteContinuityStopDoesNotRequireJournalRead(t *testing.T) {
	ctx := context.Background()
	repo, _ := runOwnerTestRepository(t)
	row := seedRemoteAbsenceRecord(t, repo, agentruntime.RuntimeSprites, "stop-without-journal")
	const incarnation = "incarnation-stop"
	snapshot := task08RemoteSnapshot(row)
	snapshot.RecoveryPhase = models.AgentDeliveryRecoveryReconnecting
	snapshot.RecoverySourcePresent = true
	snapshot.RecoveryIncarnationID = incarnation
	snapshot.RecoveryHarnessGeneration = 2
	var stops atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/agent/session":
			_ = json.NewEncoder(w).Encode(agentctl.AgentSessionAssociation{
				InstanceID: row.AgentExecutionID, SessionID: row.SessionID, IncarnationID: incarnation,
				HarnessGeneration: 2, AgentStatus: agentProcessStatusRunning, NativeSessionID: "original-native-session",
			})
		case "/api/v1/stop":
			stops.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	host, rawPort, err := net.SplitHostPort(server.Listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(rawPort)
	require.NoError(t, err)
	backend := &MockExecutor{name: executor.NameSprites}
	manager, _ := task08ManagerWithBackend(t, backend)
	manager.SetExecutorRunningWriter(repo)
	manager.workspaceInfoProvider = &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
		row.SessionID: snapshot,
	}}
	instance := &ExecutorInstance{
		InstanceID: row.AgentExecutionID, SessionID: row.SessionID, TaskID: row.TaskID, RuntimeName: row.Runtime,
		Metadata: row.Metadata, Client: agentctl.NewClient(host, port, newTestLogger()),
	}
	entry := manager.queueRemoteRecovery(row, snapshot)
	stopped, err := manager.stopAttachedRemoteOwner(ctx, backend, entry, instance, "user", false, nil)
	require.NoError(t, err)
	require.True(t, stopped)
	require.EqualValues(t, 1, stops.Load())
}
