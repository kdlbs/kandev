package lifecycle

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func boundedRetryManager(t *testing.T, sessionID string) (*Manager, *models.ExecutorRunning, *atomic.Bool, *observer.ObservedLogs) {
	t.Helper()
	repo, _ := runOwnerTestRepository(t)
	row := seedRemoteAbsenceRecord(t, repo, agentruntime.RuntimeSprites, sessionID)
	snapshot := task08RemoteSnapshot(row)
	snapshot.EnvironmentStatus = "provisioning"
	provider := &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{row.SessionID: snapshot}}
	var answering atomic.Bool
	backend := &task08DetailedRecoveryBackend{
		MockExecutor: &MockExecutor{name: executor.NameSprites},
		recoveryResult: func([]*models.ExecutorRunning) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error) {
			outcome := RecoveryOutcomeUnknown
			if answering.Load() {
				outcome = RecoveryOutcomeNoMatchingInstance
			}
			return nil, map[string]RecoveryCandidateOutcome{row.SessionID: outcome}, nil
		},
	}
	log, logs := newObservedRecoveryManagerLogger(t)
	registry := NewExecutorRegistry(log)
	registry.Register(backend)
	mgr := NewManager(newTestRegistry(), &MockEventBus{}, registry, &MockCredentialsManager{}, &MockProfileResolver{}, nil,
		ExecutorFallbackWarn, "", log)
	cleanupManagerStopCh(t, mgr)
	mgr.SetExecutorRunningWriter(repo)
	mgr.workspaceInfoProvider = provider
	mgr.SetPassthroughLookup(alwaysNotPassthrough)
	mgr.SetRecoveryDeadline(time.Second)
	t.Cleanup(func() { require.NoError(t, mgr.Stop()) })
	require.NoError(t, mgr.Start(context.Background()))
	provider.snapshots[row.SessionID].EnvironmentStatus = "ready"
	return mgr, row, &answering, logs
}

func TestRemoteRecoveryPreservesGuardAndStopOwnershipPastRepeatedFailures(t *testing.T) {
	mgr, row, answering, logs := boundedRetryManager(t, "bounded")
	ctx := context.Background()

	for attempt := 1; attempt <= remoteRecoveryMaxFailures+2; attempt++ {
		mgr.retryPendingRemoteRecoveries(ctx)
		require.ErrorIs(t, mgr.recoveryGuard.CheckLaunchAllowed(row.SessionID), ErrSessionRecoveryGuarded,
			"attempt %d must preserve the recovery guard while remote state is unknown", attempt)
		require.NotNil(t, mgr.pendingRemoteRecoveryForSession(row.SessionID),
			"attempt %d must retain the pending entry so explicit Stop remains reachable", attempt)
	}
	warnEntries := logs.FilterMessage("remote recovery still failing after repeated attempts; preserving owner guard").All()
	require.Len(t, warnEntries, 1, "repeated-failure warning must fire once at the threshold, not on every tick")

	answering.Store(true)
	mgr.retryPendingRemoteRecoveries(ctx)

	require.NoError(t, mgr.recoveryGuard.CheckLaunchAllowed(row.SessionID),
		"the session must still settle cleanly once the provider answers after more than 5 failed polls")
	require.Nil(t, mgr.pendingRemoteRecoveryForSession(row.SessionID))
}

func TestRemoteRecoveryNonAttachStagesDoNotCountAsFailure(t *testing.T) {
	mgr, row, _, _ := boundedRetryManager(t, "no-runtime")
	entry := mgr.pendingRemoteRecoveryForSession(row.SessionID)
	require.NotNil(t, entry)

	for _, stage := range []string{
		remoteRecoveryStageRuntimeAdmission,
		remoteRecoveryStagePendingStop,
		remoteRecoveryStageOwnerCheck,
		remoteRecoveryStageProviderUnavailable,
	} {
		mgr.recordRemoteRecoveryFailure(entry, stage, nil)
	}
	require.Zero(t, entry.failures)

	entry.record.Runtime = agentruntime.RuntimeSSH
	ctx := context.Background()
	for attempt := 0; attempt < remoteRecoveryMaxFailures+1; attempt++ {
		mgr.attachRemoteRecovery(ctx, entry, task08RemoteSnapshot(entry.record))
	}
	require.Zero(t, entry.failures)
	require.ErrorIs(t, mgr.recoveryGuard.CheckLaunchAllowed(row.SessionID), ErrSessionRecoveryGuarded)
}
