package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	runtimekind "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

const (
	preparationExecutorID = "remote-sprites-preparation"
	preparationAttemptID  = "attempt-preparation"
)

// @covers AC-PLATFORM-REMOTE-CONTINUITY-005.4
func TestRemoteContinuityProjectionStartupPreparation(t *testing.T) {
	ctx := context.Background()
	t.Run("fresh start without a running row prepares", func(t *testing.T) {
		fixture := newRecoveryProjectionFixture(t, "preparing-no-row")
		prepareProjectionStart(t, fixture, true)

		service := &Service{repo: fixture.repo, logger: testLogger()}
		summary := service.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, summary)
		require.Equal(t, "preparing", summary.Connection)
	})

	t.Run("reserved runtime and stream without a cursor still prepare", func(t *testing.T) {
		fixture := newRecoveryProjectionFixture(t, "preparing-reserved-runtime")
		prepareProjectionStart(t, fixture, false)

		service := &Service{repo: fixture.repo, logger: testLogger()}
		summary := service.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, summary)
		require.Equal(t, "preparing", summary.Connection)
	})

	t.Run("saved stream recovery remains reconnecting during resume", func(t *testing.T) {
		fixture := newRecoveryProjectionFixture(t, "preparing-resume")
		prepareProjectionStart(t, fixture, false)
		fixture.receiveReceipt(t, 1, time.Now().UTC())
		recovery := models.AgentDeliveryRecovery{
			SessionID: fixture.sessionID, AgentExecutionID: fixture.execution,
			IncarnationID: fixture.incarnation, HarnessGeneration: 1,
			SubmissionID: "submission-" + fixture.sessionID, StreamID: fixture.streamID,
			Phase: models.AgentDeliveryRecoveryReconnecting, Revision: 1,
		}
		require.NoError(t, fixture.repo.SetSessionMetadataKey(
			ctx, fixture.sessionID, models.SessionMetaKeyAgentDeliveryRecovery, recovery,
		))

		service := &Service{repo: fixture.repo, logger: testLogger()}
		summary := service.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, summary)
		require.Equal(t, dto.RecoveryConnectionReconnecting, summary.Connection)
	})

	t.Run("missing attempt identity is not fresh launch proof", func(t *testing.T) {
		fixture := newRecoveryProjectionFixture(t, "preparing-no-attempt")
		prepareProjectionStart(t, fixture, true)
		_, err := fixture.repo.DB().ExecContext(
			ctx, `UPDATE task_sessions SET metadata = json_remove(metadata, '$.agent_start_attempt_id') WHERE id = ?`,
			fixture.sessionID,
		)
		require.NoError(t, err)

		service := &Service{repo: fixture.repo, logger: testLogger()}
		summary := service.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, summary)
		require.NotEqual(t, "preparing", summary.Connection)
	})

	t.Run("failed running lookup is not absence proof", func(t *testing.T) {
		fixture := newRecoveryProjectionFixture(t, "preparing-lookup-failure")
		prepareProjectionStart(t, fixture, true)
		service := &Service{
			repo:   recoveryRunningLookupFailure{Repository: fixture.repo},
			logger: testLogger(),
		}

		summary := service.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, summary)
		require.NotEqual(t, "preparing", summary.Connection)
	})

	t.Run("observed local runtime overrides selected remote profile", func(t *testing.T) {
		fixture := newRecoveryProjectionFixture(t, "local-runtime-remote-profile")
		seedExecutorRow(t, fixture.repo, preparationExecutorID, models.ExecutorTypeSprites)
		require.NoError(t, fixture.repo.CreateExecutorProfile(ctx, &models.ExecutorProfile{
			ID: "profile-local-runtime-remote", ExecutorID: preparationExecutorID,
			Name: "Sprites profile with local runtime",
		}))
		session, err := fixture.repo.GetTaskSession(ctx, fixture.sessionID)
		require.NoError(t, err)
		session.ExecutorID = preparationExecutorID
		session.ExecutorProfileID = "profile-local-runtime-remote"
		require.NoError(t, fixture.repo.UpdateTaskSession(ctx, session))
		running, err := fixture.repo.GetExecutorRunningBySessionID(ctx, fixture.sessionID)
		require.NoError(t, err)
		running.Runtime = runtimekind.RuntimeStandalone
		require.NoError(t, fixture.repo.UpsertExecutorRunning(ctx, running))

		service := &Service{repo: fixture.repo, logger: testLogger()}
		require.Nil(t, service.RecoverySummary(ctx, fixture.sessionID),
			"remote profile selection must not override the observed local runtime")
	})
}

func prepareProjectionStart(t *testing.T, fixture *recoveryProjectionFixture, removeRunning bool) {
	t.Helper()
	ctx := context.Background()
	seedExecutorRow(t, fixture.repo, preparationExecutorID, models.ExecutorTypeSprites)
	session, err := fixture.repo.GetTaskSession(ctx, fixture.sessionID)
	require.NoError(t, err)
	session.ExecutorID = preparationExecutorID
	session.AgentExecutionID = fixture.execution
	session.State = models.TaskSessionStateStarting
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	session.Metadata[models.SessionMetaKeyAgentStartAttemptID] = preparationAttemptID
	require.NoError(t, fixture.repo.UpdateTaskSession(ctx, session))
	require.NoError(t, fixture.repo.SetSessionMetadataKey(
		ctx, fixture.sessionID, models.SessionMetaKeyAgentStartAttemptID, preparationAttemptID,
	))
	persisted, err := fixture.repo.GetTaskSession(ctx, fixture.sessionID)
	require.NoError(t, err)
	require.Equal(t, preparationAttemptID,
		models.StringFromAny(persisted.Metadata[models.SessionMetaKeyAgentStartAttemptID]))
	if removeRunning {
		require.NoError(t, fixture.repo.DeleteExecutorRunningBySessionID(ctx, fixture.sessionID))
		return
	}
	require.NoError(t, fixture.repo.UpdateExecutorRunningStatus(
		ctx, fixture.sessionID, models.ExecutorRunningStatusStarting,
	))
}

type recoveryRunningLookupFailure struct {
	*tasksqlite.Repository
}

func (recoveryRunningLookupFailure) GetExecutorRunningBySessionID(
	context.Context,
	string,
) (*models.ExecutorRunning, error) {
	return nil, errors.New("executor running lookup unavailable")
}
