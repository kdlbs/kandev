package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestCaptureInterruptedMarkerWithUnrelatedTaskMetadata(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-with-other-metadata", "recovery-session", "step1")
	require.NoError(t, repo.SetTaskMetadataKey(ctx, "task-with-other-metadata", "keep", true))
	recoveryAt := time.Now().UTC()
	settlement := models.InterruptedRecoverySettlement{
		Token:              "resume-settlement-token",
		ExpectedState:      models.TaskSessionStateRunning,
		RecoveredUpdatedAt: recoveryAt,
	}
	require.NoError(t, repo.SetSessionMetadataKey(
		ctx, "recovery-session", models.SessionMetaKeyInterruptedRecoveryPending, settlement.Token,
	))
	require.NoError(t, repo.SetSessionMetadataKey(
		ctx, "recovery-session", models.SessionMetaKeyRecoverySettlementPending, settlement,
	))

	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	registry := newResumeAttemptRegistry()
	svc.resumeAttemptsMu.Lock()
	svc.resumeAttempts = registry
	svc.resumeAttemptsMu.Unlock()
	attempt, owner := registry.begin(ctx, "task-with-other-metadata", "recovery-session")
	require.True(t, owner)

	svc.captureInterruptedMarkerForResumeAttempt(ctx, attempt)
	snapshot, known := svc.interruptedMarkerSnapshotForResumeAttempt("recovery-session", attempt.identity())
	require.True(t, known)
	require.True(t, snapshot.captured, "a successful read with no warning is still a recovery-owned snapshot")
	require.Empty(t, snapshot.value)

	session, err := repo.GetTaskSession(ctx, "recovery-session")
	require.NoError(t, err)
	require.True(t, models.HasInterruptedRecoveryPending(session.Metadata))
	_, hasSettlement := models.LoadInterruptedRecoverySettlement(session.Metadata)
	require.True(t, hasSettlement)
	require.NotNil(t, svc.markRecoveryResolvedForAttempt(
		ctx, "recovery-session", session, attempt.identity(), "", snapshot, known,
	))

	recovered, err := repo.GetTaskSession(ctx, "recovery-session")
	require.NoError(t, err)
	require.False(t, models.HasInterruptedRecoveryPending(recovered.Metadata), "metadata: %#v", recovered.Metadata)
	_, hasSettlement = models.LoadInterruptedRecoverySettlement(recovered.Metadata)
	require.False(t, hasSettlement, "acknowledging the warning must not strand the recovery settlement: %#v", recovered.Metadata)
}
