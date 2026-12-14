package lifecycle

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestRemoteRecoveryGuardLiftsOnFirstPollAfterProviderAnswers(t *testing.T) {
	ctx := context.Background()
	repo, _ := runOwnerTestRepository(t)
	row := seedRemoteAbsenceRecord(t, repo, agentruntime.RuntimeSprites, "auth-restored")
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
	manager, _ := task08ManagerWithBackend(t, backend)
	manager.SetExecutorRunningWriter(repo)
	manager.workspaceInfoProvider = &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
		row.SessionID: task08RemoteSnapshot(row),
	}}
	manager.SetPassthroughLookup(alwaysNotPassthrough)
	manager.SetRecoveryDeadline(time.Second)
	t.Cleanup(func() { require.NoError(t, manager.Stop()) })
	require.NoError(t, manager.Start(ctx))

	for attempt := 2; attempt < remoteRecoveryMaxFailures; attempt++ {
		manager.retryPendingRemoteRecoveries(ctx)
		require.ErrorIs(t, manager.recoveryGuard.CheckLaunchAllowed(row.SessionID), ErrSessionRecoveryGuarded,
			"attempt %d gets no answer from the provider and keeps the guard", attempt)
	}
	answering.Store(true)
	manager.retryPendingRemoteRecoveries(ctx)

	require.NoError(t, manager.recoveryGuard.CheckLaunchAllowed(row.SessionID),
		"the first answered attempt settles the session before the failure limit")
	require.Nil(t, manager.pendingRemoteRecoveryForSession(row.SessionID))
	current, err := repo.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	require.Equal(t, models.ExecutorRunningStatusStopped, current.Status)
	require.Equal(t, "resume-auth-restored", current.ResumeToken, "the stopped session stays resumable")
}
