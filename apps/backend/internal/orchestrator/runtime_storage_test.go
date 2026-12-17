package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	runtimekind "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

type recoveryProjectionFixture struct {
	repo        *tasksqlite.Repository
	taskID      string
	sessionID   string
	incarnation string
	execution   string
	streamID    string
}

func newRecoveryProjectionFixture(t *testing.T, suffix string) *recoveryProjectionFixture {
	t.Helper()
	repo := setupTestRepo(t)
	fixture := &recoveryProjectionFixture{
		repo:        repo,
		taskID:      "task-recovery-projection-" + suffix,
		sessionID:   "session-recovery-projection-" + suffix,
		incarnation: "incarnation-" + suffix,
		execution:   "exec-recovery-projection-" + suffix,
		streamID:    "stream-recovery-projection-" + suffix,
	}
	seedSession(t, repo, fixture.taskID, fixture.sessionID, "step-1", fixture.incarnation)
	ctx := context.Background()
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: fixture.sessionID, SessionID: fixture.sessionID, TaskID: fixture.taskID,
		AgentExecutionID: fixture.execution, Runtime: runtimekind.RuntimeSprites,
		Status: models.ExecutorRunningStatusReady,
		Metadata: map[string]interface{}{
			lifecycle.MetadataKeyDeliveryRetention:         lifecycle.DeliveryRetentionJournaled,
			lifecycle.MetadataKeyDurableJournalPath:        "/home/sprite/.kandev/agentctl-journals/owner/delivery.bbolt",
			lifecycle.MetadataKeyDurableJournalOwnerID:     "owner",
			lifecycle.MetadataKeyDeliveryStreamID:          fixture.streamID,
			lifecycle.MetadataKeyDeliveryHarnessGeneration: "1",
			lifecycle.MetadataKeyOfflineBudgetMinutes:      "30",
			lifecycle.MetadataKeySpriteName:                "kandev-test",
		},
	}))
	require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: fixture.sessionID, IncarnationID: fixture.incarnation,
		Generation: 1, NativeSessionID: "native-" + suffix, CreationReason: "test",
	}))
	return fixture
}

func (f *recoveryProjectionFixture) receiveReceipt(t *testing.T, sequence int64, receivedAt time.Time) {
	t.Helper()
	ctx := context.Background()
	if sequence == 1 {
		_, err := f.repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
			ID: "submission-" + f.sessionID, SessionID: f.sessionID,
			IncarnationID: f.incarnation, HarnessGeneration: 1,
			OwnerGeneration: 1, PayloadHash: "hash-" + f.sessionID,
			Payload: []byte("prompt"), State: models.DeliverySubmissionDispatching,
		})
		require.NoError(t, err)
	}
	event := models.AgentDeliveryEvent{
		SessionID: f.sessionID, IncarnationID: f.incarnation,
		TaskID: f.taskID, ExecutionID: f.execution, OwnerGeneration: 1,
		ExpectedStreamID:  f.streamID,
		HarnessGeneration: 1, StreamID: f.streamID, Sequence: sequence,
		SubmissionID: "submission-" + f.sessionID, EventType: "content",
		Payload: []byte(`{"type":"content","content":"saved"}`), ReceivedAt: receivedAt.UTC(),
	}
	_, err := f.repo.ReceiveAgentDeliveryEvent(ctx, &event, sequence)
	require.NoError(t, err)
	_, err = f.repo.ProjectAgentDeliveryEvent(ctx, &event, nil)
	require.NoError(t, err)
}

// @covers AC-PLATFORM-REMOTE-CONTINUITY-005.2
func TestRemoteContinuityProjection(t *testing.T) {
	ctx := context.Background()
	t.Run("receipt facts and revisions", func(t *testing.T) {
		fixture := newRecoveryProjectionFixture(t, "receipts")
		firstReceipt := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
		fixture.receiveReceipt(t, 1, firstReceipt)
		cursor, err := fixture.repo.GetAgentDeliveryCursor(ctx, fixture.streamID)
		require.NoError(t, err)
		firstSync := cursor.UpdatedAt.UTC()
		service := &Service{repo: fixture.repo, logger: testLogger()}
		first := service.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, first)
		require.Equal(t, dto.WorkspaceLifetimeResource, first.WorkspaceLifetime)
		require.Equal(t, dto.OutputRecoveryJournaled, first.OutputRecovery)
		require.Equal(t, dto.OfflineCancellationSupported, first.OfflineCancellation)
		require.Equal(t, dto.RecoveryConnectionConnected, first.Connection)
		require.Equal(t, dto.RecoveryHistoryVerified, first.HistoryIntegrity)
		require.Equal(t, dto.RecoveryTurnRunning, first.TurnDisposition)
		require.Equal(t, dto.RecoveryActionNone, first.SafeAction)
		require.NotNil(t, first.OfflineBudgetMinutes)
		require.Equal(t, 30, *first.OfflineBudgetMinutes)
		require.NotNil(t, first.LastConfirmedSyncAt)
		require.Equal(t, firstSync, first.LastConfirmedSyncAt.UTC())
		require.GreaterOrEqual(t, first.Revision, uint64(1))
		require.Greater(t, first.Generation, uint64(0))

		secondReceipt := firstReceipt.Add(time.Minute)
		fixture.receiveReceipt(t, 2, secondReceipt)
		cursor, err = fixture.repo.GetAgentDeliveryCursor(ctx, fixture.streamID)
		require.NoError(t, err)
		secondSync := cursor.UpdatedAt.UTC()
		second := service.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, second)
		require.Equal(t, first.Generation, second.Generation, "one backend owner keeps its generation")
		require.Greater(t, second.Revision, first.Revision, "committed progress advances the revision")
		require.NotNil(t, second.LastConfirmedSyncAt)
		require.Equal(t, secondSync, second.LastConfirmedSyncAt.UTC())

		restarted := &Service{repo: fixture.repo, logger: testLogger()}
		afterRestart := restarted.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, afterRestart)
		require.Greater(t, afterRestart.Generation, second.Generation,
			"a restart supersedes older revisions with a higher generation")
		require.Equal(t, secondSync, afterRestart.LastConfirmedSyncAt.UTC())
		require.Equal(t, second.HistoryIntegrity, afterRestart.HistoryIntegrity)
	})

	t.Run("partial history and blocked storage are independent", func(t *testing.T) {
		fixture := newRecoveryProjectionFixture(t, "gaps")
		fixture.receiveReceipt(t, 1, time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC))
		require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID,
			models.SessionMetaKeyAgentDeliveryHistoryGaps, map[string]interface{}{
				fixture.streamID: models.AgentDeliveryHistoryGapRecord{
					StreamID: fixture.streamID, IncarnationID: "incarnation-gaps",
					HarnessGeneration: 1, SubmissionID: "submission-gaps",
					Gap: models.AgentDeliveryHistoryGap{
						FirstSequence: 2, LastSequence: 4, ReceivedSequence: 1, ProjectedSequence: 1,
					},
				},
			}))
		require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID,
			models.SessionMetaKeyLastAgentError, models.LastAgentError{
				Message: "storage unavailable", OccurredAt: time.Now().UTC(),
				Causes: []models.AgentErrorCause{{
					Operation: models.AgentErrorCauseOperationDelivery,
					Code:      models.AgentErrorCauseCodeDeliveryStorage,
					Storage:   &models.AgentErrorStorage{Reason: models.AgentStorageReasonWriteFailed},
				}},
			}))
		service := &Service{repo: fixture.repo, logger: testLogger()}
		summary := service.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, summary)
		require.Equal(t, dto.RecoveryHistoryIncomplete, summary.HistoryIntegrity)
		require.Equal(t, dto.OutputRecoveryUnavailable, summary.OutputRecovery)
		require.True(t, summary.SendBlocked)
		require.Equal(t, dto.RecoveryActionStorage, summary.SafeAction)
		require.NotNil(t, summary.LastConfirmedSyncAt,
			"the last committed receipt remains visible after a gap")
	})

	t.Run("confirmed Sprite loss requires an explicit fresh start", func(t *testing.T) {
		fixture := newRecoveryProjectionFixture(t, "missing-sprite")
		require.NoError(t, fixture.repo.UpdateExecutorRunningStatus(ctx, fixture.sessionID, models.ExecutorRunningStatusStopped))
		require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID,
			models.SessionMetaKeyRemoteResourceAbsent, map[string]interface{}{
				"execution_id": fixture.execution, "runtime": string(runtimekind.RuntimeSprites),
				"outcome": string(lifecycle.RecoveryOutcomeNoMatchingInstance),
			}))
		service := &Service{repo: fixture.repo, logger: testLogger()}
		summary := service.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, summary)
		require.True(t, summary.WorkspaceLost)
		require.Equal(t, dto.RecoveryConnectionStopped, summary.Connection)
		require.Equal(t, dto.RecoveryActionStartFresh, summary.SafeAction)
	})

	t.Run("offline budget pause projects a paused turn", func(t *testing.T) {
		fixture := newRecoveryProjectionFixture(t, "paused")
		fixture.receiveReceipt(t, 1, time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC))
		require.NoError(t, fixture.repo.UpdateTaskSessionState(
			ctx, fixture.sessionID, models.TaskSessionStateWaitingForInput, "",
		))
		require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID,
			models.SessionMetaKeyOfflineBudgetPause, models.OfflineBudgetPause{
				Episode:   fixture.streamID + ":1",
				DecidedAt: time.Date(2026, 12, 15, 10, 15, 0, 0, time.UTC),
			}))
		service := &Service{repo: fixture.repo, logger: testLogger()}
		summary := service.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, summary)
		require.Equal(t, dto.RecoveryTurnPaused, summary.TurnDisposition)
	})

	t.Run("local session without remote context has no recovery summary", func(t *testing.T) {
		repo := setupTestRepo(t)
		seedSession(t, repo, "task-local-summary", "session-local-summary", "step-1", "incarnation-local")
		service := &Service{repo: repo, logger: testLogger()}
		require.Nil(t, service.RecoverySummary(ctx, "session-local-summary"),
			"a local session without remote executor context must not show a remote recovery banner")
	})
}

func TestRecoveryStorageBlockedDistinguishesCapacityFromDelivery(t *testing.T) {
	health := &dto.RuntimeStorageHealthDTO{State: dto.RuntimeStorageStateUnavailable}
	require.False(t, recoveryStorageBlocked(nil, health), "an absent capacity sample does not indicate a failed write")
	health.WritePressure = true
	require.True(t, recoveryStorageBlocked(nil, health))
	health.WritePressure = false
	health.FailureStorage = &models.AgentErrorStorage{Reason: models.AgentStorageReasonWriteFailed}
	require.True(t, recoveryStorageBlocked(nil, health))
}

func TestRecoveryStorageBlockedIgnoresDismissedErrors(t *testing.T) {
	ctx := context.Background()
	fixture := newRecoveryProjectionFixture(t, "dismissed-storage")
	now := time.Now().UTC()
	storageError := models.LastAgentError{
		Message: "storage unavailable", OccurredAt: now, DismissedAt: &now,
		Causes: []models.AgentErrorCause{{
			Operation: models.AgentErrorCauseOperationDelivery,
			Code:      models.AgentErrorCauseCodeDeliveryStorage,
		}},
	}
	require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID,
		models.SessionMetaKeyLastAgentError, storageError))
	service := &Service{repo: fixture.repo, logger: testLogger()}
	require.False(t, service.RecoverySummary(ctx, fixture.sessionID).SendBlocked)
}
