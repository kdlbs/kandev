package lifecycle

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/startup"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func seedSSHAbsenceRecord(t *testing.T, repo *tasksqlite.Repository, suffix string) *models.ExecutorRunning {
	t.Helper()
	row := seedRemoteAbsenceRecord(t, repo, agentruntime.RuntimeSSH, suffix)
	owner := testSSHLaunchOwner()
	owner.TaskID, owner.SessionID = row.TaskID, row.SessionID
	row.PID = 4242
	row.Metadata = testSSHLaunchMetadata(testSSHLaunchReceipt(t, owner, row.PID))
	require.NoError(t, repo.UpsertExecutorRunning(t.Context(), row))
	return row
}

// @covers AC-EXECUTORS-SSH-EXECUTOR-001.9
func TestRemoteRecoverySettlesReceiptVerifiedSSHAbsence(t *testing.T) {
	ctx := context.Background()
	repo, _ := runOwnerTestRepository(t)
	row := seedSSHAbsenceRecord(t, repo, "ssh-verified-absence")
	manager, _ := task08ManagerWithBackend(t, remoteRecoveryOutcomeBackend(row, RecoveryOutcomeRecordedResourceAbsent))
	manager.SetExecutorRunningWriter(repo)
	manager.workspaceInfoProvider = &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
		row.SessionID: task08RemoteSnapshot(row),
	}}
	manager.SetPassthroughLookup(alwaysNotPassthrough)
	manager.SetRecoveryDeadline(time.Second)
	t.Cleanup(func() { require.NoError(t, manager.Stop()) })

	require.NoError(t, manager.Start(ctx))

	require.NoError(t, manager.recoveryGuard.CheckLaunchAllowed(row.SessionID),
		"a proven absent controller must not keep the session guarded")
	current, err := repo.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	require.Equal(t, models.ExecutorRunningStatusStopped, current.Status)
	require.Equal(t, row.ResumeToken, current.ResumeToken, "the session must stay resumable")
}

// @covers AC-EXECUTORS-SSH-EXECUTOR-001.9
func TestDeferredSSHRecoveryHandsOverInterruptedSession(t *testing.T) {
	ctx := startup.WithReporter(context.Background(), startup.New(nil))
	repo, _ := runOwnerTestRepository(t)
	row := seedSSHAbsenceRecord(t, repo, "ssh-interrupted-turn")
	manager, _ := task08ManagerWithBackend(t, remoteRecoveryOutcomeBackend(row, RecoveryOutcomeRecordedResourceAbsent))
	manager.SetExecutorRunningWriter(repo)
	snapshot := task08RemoteSnapshot(row)
	snapshot.SessionState = models.TaskSessionStateRunning
	manager.workspaceInfoProvider = &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
		row.SessionID: snapshot,
	}}
	manager.SetPassthroughLookup(alwaysNotPassthrough)
	manager.SetRecoveryDeadline(time.Second)
	var settled []string
	manager.SetAbsentRemoteOwnerHandler(func(_ context.Context, owner *models.ExecutorRunning) error {
		settled = append(settled, owner.AgentExecutionID)
		require.ErrorIs(t, manager.recoveryGuard.CheckLaunchAllowed(owner.SessionID), ErrSessionRecoveryGuarded,
			"no launch may start before the interrupted turn is settled")
		if len(settled) == 1 {
			return errors.New("temporary session settlement failure")
		}
		return nil
	})
	t.Cleanup(func() { require.NoError(t, manager.Stop()) })

	require.NoError(t, manager.StartDeferredRemoteRecovery(ctx))
	require.Empty(t, settled, "the owner is still pending when startup reconciliation runs")
	manager.pollRemoteStatuses(ctx)
	require.Equal(t, []string{row.AgentExecutionID}, settled)
	require.ErrorIs(t, manager.recoveryGuard.CheckLaunchAllowed(row.SessionID), ErrSessionRecoveryGuarded)
	current, err := repo.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	require.Equal(t, models.ExecutorRunningStatusStopped, current.Status)

	manager.pollRemoteStatuses(ctx)
	require.Equal(t, []string{row.AgentExecutionID, row.AgentExecutionID}, settled)
	require.NoError(t, manager.recoveryGuard.CheckLaunchAllowed(row.SessionID))
}

// @covers AC-EXECUTORS-SSH-EXECUTOR-001.24
func TestDeferredSSHRecoveryRejectsAbsenceForAnotherLaunch(t *testing.T) {
	ctx := startup.WithReporter(t.Context(), startup.New(nil))
	repo, _ := runOwnerTestRepository(t)
	row := seedSSHAbsenceRecord(t, repo, "changed-launch")
	manager, _ := task08ManagerWithBackend(t, remoteRecoveryOutcomeBackend(row, RecoveryOutcomeRecordedResourceAbsent))
	manager.SetExecutorRunningWriter(repo)
	manager.workspaceInfoProvider = &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
		row.SessionID: task08RemoteSnapshot(row),
	}}
	manager.SetPassthroughLookup(alwaysNotPassthrough)
	t.Cleanup(func() { require.NoError(t, manager.Stop()) })
	require.NoError(t, manager.StartDeferredRemoteRecovery(ctx))

	// A refreshed row can have the same execution ID and PID but a different launch generation.
	replacement := cloneRemoteRecoveryRecord(row)
	owner, ok := expectedSSHLaunchOwner(row.Metadata, row.TaskID, row.SessionID)
	require.True(t, ok)
	replacement.Metadata = testSSHLaunchMetadata(testSSHLaunchReceipt(t, owner, row.PID))
	require.NoError(t, repo.UpsertExecutorRunning(ctx, replacement))
	manager.pollRemoteStatuses(ctx)

	require.ErrorIs(t, manager.recoveryGuard.CheckLaunchAllowed(row.SessionID), ErrSessionRecoveryGuarded)
	current, err := repo.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	require.Equal(t, models.ExecutorRunningStatusRunning, current.Status)
}
