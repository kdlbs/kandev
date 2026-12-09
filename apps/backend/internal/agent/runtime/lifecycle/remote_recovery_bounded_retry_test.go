package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

func boundedRetryManager(t *testing.T, sessionID string) (*Manager, *models.ExecutorRunning) {
	t.Helper()
	row := &models.ExecutorRunning{
		ID: sessionID, SessionID: sessionID, TaskID: "task-" + sessionID,
		AgentExecutionID: "execution-" + sessionID, Runtime: agentruntime.RuntimeSprites,
		Status: models.ExecutorRunningStatusReady,
	}
	snapshot := task08RemoteSnapshot(row)
	snapshot.EnvironmentStatus = "provisioning"
	provider := &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{row.SessionID: snapshot}}
	backend := &task08DetailedRecoveryBackend{
		MockExecutor:   &MockExecutor{name: executor.NameSprites},
		recoveryResult: task08UnknownOutcomes(agentruntime.RuntimeSprites),
	}
	mgr, _ := task08ManagerWithBackend(t, backend)
	mgr.SetExecutorRunningWriter(&task08ExecutorInventoryWriter{rows: []*models.ExecutorRunning{row}})
	mgr.workspaceInfoProvider = provider
	mgr.SetPassthroughLookup(alwaysNotPassthrough)
	mgr.SetRecoveryDeadline(time.Second)
	t.Cleanup(func() { require.NoError(t, mgr.Stop()) })
	require.NoError(t, mgr.Start(context.Background()))
	provider.snapshots[row.SessionID].EnvironmentStatus = "ready"
	return mgr, row
}

func TestRemoteRecoveryReleasesGuardAfterRepeatedFailures(t *testing.T) {
	mgr, row := boundedRetryManager(t, "session-bounded")
	ctx := context.Background()

	for attempt := 1; attempt < remoteRecoveryMaxFailures; attempt++ {
		mgr.retryPendingRemoteRecoveries(ctx)
		require.ErrorIs(t, mgr.recoveryGuard.CheckLaunchAllowed(row.SessionID), ErrSessionRecoveryGuarded,
			"attempt %d is below the failure limit and keeps the guard", attempt)
	}
	mgr.retryPendingRemoteRecoveries(ctx)

	require.NoError(t, mgr.recoveryGuard.CheckLaunchAllowed(row.SessionID),
		"the session becomes resumable once the failure limit is reached")
	require.Nil(t, mgr.pendingRemoteRecoveryForSession(row.SessionID))
}

func TestRemoteRecoveryUnavailableRuntimeDoesNotCountAsFailure(t *testing.T) {
	mgr, row := boundedRetryManager(t, "session-no-runtime")
	entry := mgr.pendingRemoteRecoveryForSession(row.SessionID)
	require.NotNil(t, entry)
	entry.record.Runtime = agentruntime.RuntimeSSH
	ctx := context.Background()

	for attempt := 0; attempt < remoteRecoveryMaxFailures+1; attempt++ {
		mgr.attachRemoteRecovery(ctx, entry, task08RemoteSnapshot(entry.record))
	}
	require.Zero(t, entry.failures)
	require.ErrorIs(t, mgr.recoveryGuard.CheckLaunchAllowed(row.SessionID), ErrSessionRecoveryGuarded)
}
