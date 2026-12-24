package orchestrator

import (
	"context"
	"errors"
	"strings"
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

// @covers AC-PLATFORM-REMOTE-CONTINUITY-005.4, AC-PLATFORM-REMOTE-CONTINUITY-005.7
func TestRemoteContinuityProjectionStartupPreparation(t *testing.T) {
	ctx := context.Background()
	t.Run("created remote upload prepares with or without a start attempt id", func(t *testing.T) {
		for _, tagged := range []bool{false, true} {
			name := "untagged"
			if tagged {
				name = "tagged"
			}
			t.Run(name, func(t *testing.T) {
				fixture := newRecoveryProjectionFixture(t, "created-prepare-"+name)
				seedCreatedRemotePreparation(t, fixture, tagged, nil)

				service := &Service{repo: fixture.repo, logger: testLogger()}
				summary := service.RecoverySummary(ctx, fixture.sessionID)
				require.NotNil(t, summary)
				require.Equal(t, dto.RecoveryConnectionPreparing, summary.Connection)
			})
		}
	})

	t.Run("created remote upload excludes parked and completed markers", func(t *testing.T) {
		t.Run("parked without active preparation", func(t *testing.T) {
			fixture := newRecoveryProjectionFixture(t, "created-parked")
			seedCreatedRemotePreparation(t, fixture, false, nil)
			require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID, "prepare_attempt", nil))

			summary := (&Service{repo: fixture.repo, logger: testLogger()}).RecoverySummary(ctx, fixture.sessionID)
			require.NotNil(t, summary)
			require.NotEqual(t, dto.RecoveryConnectionPreparing, summary.Connection)
		})

		t.Run("matching completion", func(t *testing.T) {
			fixture := newRecoveryProjectionFixture(t, "created-prepare-complete")
			marker := seedCreatedRemotePreparation(t, fixture, false, nil)
			require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID, "prepare_result", marker))

			summary := (&Service{repo: fixture.repo, logger: testLogger()}).RecoverySummary(ctx, fixture.sessionID)
			require.NotNil(t, summary)
			require.NotEqual(t, dto.RecoveryConnectionPreparing, summary.Connection)
		})

		t.Run("obsolete attempt marker", func(t *testing.T) {
			fixture := newRecoveryProjectionFixture(t, "created-prepare-stale")
			completedAt := time.Date(2026, 12, 20, 17, 0, 1, 0, time.UTC).Format(time.RFC3339Nano)
			staleMarker := preparationAttemptMarker{
				PreparationID:        "obsolete-preparation",
				PreparationStartedAt: time.Date(2026, 12, 20, 17, 0, 0, 0, time.UTC).Format(time.RFC3339Nano),
			}
			seedCreatedRemotePreparation(t, fixture, false, &staleMarker)
			require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID, "prepare_result", preparationAttemptMarker{
				PreparationID:        "completed-preparation",
				PreparationStartedAt: completedAt,
			}))

			summary := (&Service{repo: fixture.repo, logger: testLogger()}).RecoverySummary(ctx, fixture.sessionID)
			require.NotNil(t, summary)
			require.NotEqual(t, dto.RecoveryConnectionPreparing, summary.Connection)
		})

		t.Run("missing remote workspace", func(t *testing.T) {
			fixture := newRecoveryProjectionFixture(t, "created-prepare-workspace-missing")
			seedCreatedRemotePreparation(t, fixture, false, nil)
			require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID,
				models.SessionMetaKeyRemoteResourceAbsent, map[string]interface{}{
					"execution_id": fixture.execution,
					"runtime":      string(runtimekind.RuntimeSprites),
				}))
			session, err := fixture.repo.GetTaskSession(ctx, fixture.sessionID)
			require.NoError(t, err)
			// The absence marker is execution-specific. A CREATED session has no
			// running row to project that identity, so exercise the guard with the
			// matching current identity directly.
			session.AgentExecutionID = fixture.execution

			require.False(t, isFreshRemotePreparation(
				session, nil, models.AgentDeliveryRecovery{}, nil, false, false,
			))
		})
	})

	t.Run("created remote upload fails closed on unknown running lookup", func(t *testing.T) {
		fixture := newRecoveryProjectionFixture(t, "created-prepare-lookup-failure")
		seedCreatedRemotePreparation(t, fixture, true, nil)
		service := &Service{
			repo:   newRepoDouble(recoveryRunningLookupFailure{Repository: fixture.repo}),
			logger: testLogger(),
		}

		summary := service.RecoverySummary(ctx, fixture.sessionID)
		require.NotNil(t, summary)
		require.NotEqual(t, dto.RecoveryConnectionPreparing, summary.Connection)
	})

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
			repo:   newRepoDouble(recoveryRunningLookupFailure{Repository: fixture.repo}),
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

// @covers AC-PLATFORM-REMOTE-CONTINUITY-005.7, AC-EXECUTORS-SPRITE-RUNTIME-001.4
func TestRemoteContinuityFreshPreAttachmentFailureProjection(t *testing.T) {
	ctx := context.Background()
	startCause := []models.AgentErrorCause{{
		Operation: models.AgentErrorCauseOperationStart,
		Code:      models.AgentErrorCauseCodeUnknown,
		Reason:    models.AgentErrorCauseReasonUnclassified,
	}}
	resumeCause := []models.AgentErrorCause{{
		Operation: models.AgentErrorCauseOperationResume,
		Code:      models.AgentErrorCauseCodeUnknown,
		Reason:    models.AgentErrorCauseReasonUnclassified,
	}}
	for _, tc := range []struct {
		name               string
		agentExecutionID   string
		keepRunning        bool
		runningStatus      string
		runningResumeToken string
		sessionMetadata    map[string]interface{}
		wantHistory        string
		wantAction         string
		wantConnection     string
	}{
		{
			name:           "fresh pre-attachment failure does not claim unverified history or resume",
			wantHistory:    dto.RecoveryHistoryUnknown,
			wantAction:     dto.RecoveryActionNone,
			wantConnection: dto.RecoveryConnectionStopped,
		},
		{
			name:             "stopped post-execution initial start failure stays fresh",
			agentExecutionID: "exec-initial-start",
			keepRunning:      true,
			runningStatus:    models.ExecutorRunningStatusStopped,
			sessionMetadata: map[string]interface{}{
				models.SessionMetaKeyLastAgentError: models.LastAgentError{
					Message:    "The agent could not start.",
					OccurredAt: time.Now().UTC(),
					Phase:      models.LaunchErrorPhaseBootstrap,
					Scope:      models.ErrorScopeSession,
					Causes:     startCause,
				},
			},
			wantHistory:    dto.RecoveryHistoryUnknown,
			wantAction:     dto.RecoveryActionNone,
			wantConnection: dto.RecoveryConnectionStopped,
		},
		{
			name:             "post-execution resume failure keeps unverified history and resume",
			agentExecutionID: "exec-resume-failure",
			keepRunning:      true,
			runningStatus:    models.ExecutorRunningStatusStopped,
			sessionMetadata: map[string]interface{}{
				models.SessionMetaKeyLastAgentError: models.LastAgentError{
					Message:    "The agent could not resume.",
					OccurredAt: time.Now().UTC(),
					Phase:      models.LaunchErrorPhaseBootstrap,
					Scope:      models.ErrorScopeSession,
					Causes:     resumeCause,
				},
			},
			wantHistory:    dto.RecoveryHistoryUnverified,
			wantAction:     dto.RecoveryActionResume,
			wantConnection: dto.RecoveryConnectionStopped,
		},
		{
			name:               "conversation resume token keeps recovery even after stopped start failure",
			agentExecutionID:   "exec-resume-token",
			keepRunning:        true,
			runningStatus:      models.ExecutorRunningStatusStopped,
			runningResumeToken: "native-session-1",
			sessionMetadata: map[string]interface{}{
				models.SessionMetaKeyLastAgentError: models.LastAgentError{
					Message:    "The agent could not start.",
					OccurredAt: time.Now().UTC(),
					Phase:      models.LaunchErrorPhaseBootstrap,
					Scope:      models.ErrorScopeSession,
					Causes:     startCause,
				},
			},
			wantHistory:    dto.RecoveryHistoryUnverified,
			wantAction:     dto.RecoveryActionResume,
			wantConnection: dto.RecoveryConnectionStopped,
		},
		{
			name:             "persisted provider session token keeps recovery",
			agentExecutionID: "exec-provider-token",
			keepRunning:      true,
			runningStatus:    models.ExecutorRunningStatusStopped,
			sessionMetadata: map[string]interface{}{
				"acp": map[string]interface{}{"session_id": "native-session-2"},
				models.SessionMetaKeyLastAgentError: models.LastAgentError{
					Message:    "The agent could not start.",
					OccurredAt: time.Now().UTC(),
					Phase:      models.LaunchErrorPhaseBootstrap,
					Scope:      models.ErrorScopeSession,
					Causes:     startCause,
				},
			},
			wantHistory:    dto.RecoveryHistoryUnverified,
			wantAction:     dto.RecoveryActionResume,
			wantConnection: dto.RecoveryConnectionStopped,
		},
		{
			name:             "previously attached failure keeps unverified history and resume",
			agentExecutionID: "exec-previously-attached",
			keepRunning:      true,
			runningStatus:    models.ExecutorRunningStatusStopped,
			wantHistory:      dto.RecoveryHistoryUnverified,
			wantAction:       dto.RecoveryActionResume,
			wantConnection:   dto.RecoveryConnectionStopped,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newRecoveryProjectionFixture(t, "failed-projection-"+strings.ReplaceAll(tc.name, " ", "-"))
			seedExecutorRow(t, fixture.repo, preparationExecutorID, models.ExecutorTypeSprites)
			session, err := fixture.repo.GetTaskSession(ctx, fixture.sessionID)
			require.NoError(t, err)
			session.ExecutorID = preparationExecutorID
			session.State = models.TaskSessionStateFailed
			session.AgentExecutionID = tc.agentExecutionID
			require.NoError(t, fixture.repo.UpdateTaskSession(ctx, session))
			for key, value := range tc.sessionMetadata {
				require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID, key, value))
			}
			if !tc.keepRunning {
				require.NoError(t, fixture.repo.DeleteExecutorRunningBySessionID(ctx, fixture.sessionID))
			} else {
				status := tc.runningStatus
				if status == "" {
					status = models.ExecutorRunningStatusStopped
				}
				require.NoError(t, fixture.repo.UpdateExecutorRunningStatus(ctx, fixture.sessionID, status))
				if tc.runningResumeToken != "" {
					_, err := fixture.repo.DB().ExecContext(
						ctx,
						`UPDATE executors_running SET resume_token = ? WHERE session_id = ?`,
						tc.runningResumeToken, fixture.sessionID,
					)
					require.NoError(t, err)
				}
			}

			summary := (&Service{repo: fixture.repo, logger: testLogger()}).RecoverySummary(ctx, fixture.sessionID)
			require.NotNil(t, summary)
			require.Equal(t, tc.wantConnection, summary.Connection)
			require.Equal(t, tc.wantHistory, summary.HistoryIntegrity)
			require.Equal(t, tc.wantAction, summary.SafeAction)
		})
	}
}

func seedCreatedRemotePreparation(
	t *testing.T,
	fixture *recoveryProjectionFixture,
	tagged bool,
	markerOverride *preparationAttemptMarker,
) preparationAttemptMarker {
	t.Helper()
	ctx := context.Background()
	seedExecutorRow(t, fixture.repo, preparationExecutorID, models.ExecutorTypeSprites)
	session, err := fixture.repo.GetTaskSession(ctx, fixture.sessionID)
	require.NoError(t, err)
	session.ExecutorID = preparationExecutorID
	session.AgentExecutionID = fixture.execution
	session.State = models.TaskSessionStateCreated
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	if tagged {
		session.Metadata[models.SessionMetaKeyAgentStartAttemptID] = preparationAttemptID
	}
	require.NoError(t, fixture.repo.UpdateTaskSession(ctx, session))
	require.NoError(t, fixture.repo.DeleteExecutorRunningBySessionID(ctx, fixture.sessionID))

	marker := preparationAttemptMarker{
		PreparationID:        "active-preparation-" + fixture.sessionID,
		PreparationStartedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	if markerOverride != nil {
		marker = *markerOverride
	}
	require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID, "prepare_attempt", marker))
	return marker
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
	Repository *tasksqlite.Repository
}

func (recoveryRunningLookupFailure) GetExecutorRunningBySessionID(
	context.Context,
	string,
) (*models.ExecutorRunning, error) {
	return nil, errors.New("executor running lookup unavailable")
}
