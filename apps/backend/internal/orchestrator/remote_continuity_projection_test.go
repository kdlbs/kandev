package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	runtimeapi "github.com/kandev/kandev/internal/agent/runtime"
	taskdto "github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
)

type recoveryProgressAgent struct {
	*mockAgentManager
	progress        *runtimeapi.RemoteRecoveryProgress
	foregroundCalls int
	foreground      runtimeapi.RemoteRecoveryForegroundResult
}

func (a *recoveryProgressAgent) RemoteRecoveryProgress(
	sessionID, executionID string,
) *runtimeapi.RemoteRecoveryProgress {
	if a.progress == nil || a.progress.SessionID != sessionID || a.progress.ExecutionID != executionID {
		return nil
	}
	copyProgress := *a.progress
	return &copyProgress
}

func (a *recoveryProgressAgent) RequestForegroundRemoteRecovery(
	context.Context, string,
) (runtimeapi.RemoteRecoveryForegroundResult, error) {
	a.foregroundCalls++
	return a.foreground, nil
}

func seedRecoveryProgressSession(t *testing.T, fixture *recoveryProjectionFixture) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID,
		models.SessionMetaKeyAgentDeliveryRecovery, models.AgentDeliveryRecovery{
			Phase: models.AgentDeliveryRecoveryReconnecting, Revision: 1,
			SessionID: fixture.sessionID, AgentExecutionID: fixture.execution,
			SubmissionID: "submission-" + fixture.sessionID, StreamID: fixture.streamID,
			IncarnationID: fixture.incarnation, HarnessGeneration: 1, PromptGeneration: 1,
		}))
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE task_sessions SET state = ? WHERE id = ?`,
		models.TaskSessionStateWaitingForInput, fixture.sessionID)
	require.NoError(t, err)
}

func TestRemoteRecoveryProgress(t *testing.T) {
	ctx := context.Background()
	fixture := newRecoveryProjectionFixture(t, "progress")
	seedRecoveryProgressSession(t, fixture)
	pending := true
	agent := &recoveryProgressAgent{mockAgentManager: &mockAgentManager{}}
	eventBus := &recordingEventBus{}
	service := &Service{repo: fixture.repo, agentManager: agent, eventBus: eventBus, logger: testLogger()}
	service.SetPendingRemoteRecoveryChecker(func(sessionID, executionID string) bool {
		return pending && sessionID == fixture.sessionID && executionID == fixture.execution
	})
	start := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	setProgress := func(stage, reason string, at time.Time) {
		agent.progress = &runtimeapi.RemoteRecoveryProgress{
			SessionID: fixture.sessionID, ExecutionID: fixture.execution,
			Stage: stage, Reason: reason, LastProgressAt: at, RecheckAllowed: true,
		}
	}

	setProgress(taskdto.RecoveryStageChecking, "", start)
	first := service.RecoverySummary(ctx, fixture.sessionID)
	require.NotNil(t, first)
	require.Equal(t, taskdto.RecoveryConnectionReconnecting, first.Connection)
	require.Equal(t, taskdto.RecoveryStageChecking, first.Stage)
	require.Empty(t, first.Reason)
	require.NotNil(t, first.LastProgressAt)
	require.True(t, first.LastProgressAt.Equal(start))
	require.True(t, first.RecheckAllowed)
	require.Equal(t, taskdto.RecoveryActionNone, first.SafeAction)
	service.RefreshRecoverySummary(fixture.sessionID)

	repeated := service.RecoverySummary(ctx, fixture.sessionID)
	require.Equal(t, first.Generation, repeated.Generation)
	require.Equal(t, first.Revision, repeated.Revision)
	require.True(t, repeated.LastProgressAt.Equal(start))
	service.RefreshRecoverySummary(fixture.sessionID)
	require.Len(t, eventBus.events, 1, "unchanged progress must not emit a repeated summary")

	timeoutAt := start.Add(15 * time.Second)
	setProgress(taskdto.RecoveryStageChecking, taskdto.RecoveryReasonProviderTimeout, timeoutAt)
	timedOut := service.RecoverySummary(ctx, fixture.sessionID)
	require.Equal(t, taskdto.RecoveryReasonProviderTimeout, timedOut.Reason)
	require.True(t, timedOut.LastProgressAt.Equal(timeoutAt))
	require.Greater(t, timedOut.Revision, first.Revision)
	service.RefreshRecoverySummary(fixture.sessionID)
	require.Len(t, eventBus.events, 2)

	setProgress(taskdto.RecoveryStageChecking, taskdto.RecoveryReasonControllerUnavailable, start.Add(20*time.Second))
	controllerLost := service.RecoverySummary(ctx, fixture.sessionID)
	require.Equal(t, taskdto.RecoveryReasonControllerUnavailable, controllerLost.Reason)
	require.Greater(t, controllerLost.Revision, timedOut.Revision)
	service.RefreshRecoverySummary(fixture.sessionID)
	require.Len(t, eventBus.events, 3)

	setProgress(taskdto.RecoveryStageChecking, taskdto.RecoveryReasonMissingSubmission, start.Add(25*time.Second))
	missingProof := service.RecoverySummary(ctx, fixture.sessionID)
	require.Equal(t, taskdto.RecoveryReasonMissingSubmission, missingProof.Reason)
	require.Greater(t, missingProof.Revision, controllerLost.Revision)
	service.RefreshRecoverySummary(fixture.sessionID)
	require.Len(t, eventBus.events, 4)

	time.Sleep(5 * time.Millisecond)
	repeatedBlocker := service.RecoverySummary(ctx, fixture.sessionID)
	require.Equal(t, missingProof.Revision, repeatedBlocker.Revision)
	require.True(t, repeatedBlocker.LastProgressAt.Equal(start.Add(25*time.Second)))

	// Raw private-looking values are outside the closed sanitized contract.
	setProgress("provider-error-Bearer secret", "token=private", start.Add(30*time.Second))
	sanitized := service.RecoverySummary(ctx, fixture.sessionID)
	require.Empty(t, sanitized.Stage)
	require.Empty(t, sanitized.Reason)
	encoded, err := json.Marshal(sanitized)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "Bearer")
	require.NotContains(t, string(encoded), "private")

	// Verified recovery clears the blocker and the notice fields.
	pending = false
	agent.progress = nil
	require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID,
		models.SessionMetaKeyAgentDeliveryRecovery, models.AgentDeliveryRecovery{
			Phase: models.AgentDeliveryRecoveryRecovered, Revision: 2,
			SessionID: fixture.sessionID, AgentExecutionID: fixture.execution,
			SubmissionID: "submission-" + fixture.sessionID, StreamID: fixture.streamID,
			IncarnationID: fixture.incarnation, HarnessGeneration: 1, PromptGeneration: 1,
		}))
	ready := service.RecoverySummary(ctx, fixture.sessionID)
	require.Equal(t, taskdto.RecoveryConnectionConnected, ready.Connection)
	require.Empty(t, ready.Stage)
	require.Empty(t, ready.Reason)
	require.Nil(t, ready.LastProgressAt)
	require.False(t, ready.RecheckAllowed)
	service.RefreshRecoverySummary(fixture.sessionID)
	require.Len(t, eventBus.events, 5)
	require.Greater(t, ready.Revision, sanitized.Revision)

	var previousRevision uint64
	for _, record := range eventBus.events {
		require.Equal(t, "task_session.recovery_summary_changed."+fixture.sessionID, record.subject)
		update, ok := record.event.Data.(taskdto.RecoverySummaryDTO)
		require.True(t, ok)
		require.Greater(t, update.Revision, previousRevision)
		previousRevision = update.Revision
	}
}

func TestRemoteRecoveryProgressPendingOwnershipBeatsStaleStoppedRow(t *testing.T) {
	ctx := context.Background()
	fixture := newRecoveryProjectionFixture(t, "stale-stopped")
	seedRecoveryProgressSession(t, fixture)
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE executors_running SET status = ? WHERE session_id = ?`,
		models.ExecutorRunningStatusStopped, fixture.sessionID)
	require.NoError(t, err)
	pending := true
	agent := &recoveryProgressAgent{
		mockAgentManager: &mockAgentManager{},
		progress: &runtimeapi.RemoteRecoveryProgress{
			SessionID: fixture.sessionID, ExecutionID: fixture.execution,
			Stage: taskdto.RecoveryStageWaking, Reason: taskdto.RecoveryReasonProviderAsleep,
			LastProgressAt: time.Now().UTC(), RecheckAllowed: true,
		},
	}
	service := &Service{repo: fixture.repo, agentManager: agent, logger: testLogger()}
	service.SetPendingRemoteRecoveryChecker(func(sessionID, executionID string) bool {
		return pending && sessionID == fixture.sessionID && executionID == fixture.execution
	})

	reconnecting := service.RecoverySummary(ctx, fixture.sessionID)
	require.NotNil(t, reconnecting)
	require.Equal(t, taskdto.RecoveryConnectionReconnecting, reconnecting.Connection,
		"pending ownership must project ahead of a stale stopped runtime row")
	require.Equal(t, taskdto.RecoveryStageWaking, reconnecting.Stage)
	require.Equal(t, taskdto.RecoveryReasonProviderAsleep, reconnecting.Reason)
	require.True(t, reconnecting.RecheckAllowed)
	require.Equal(t, taskdto.RecoveryActionNone, reconnecting.SafeAction)

	pending = false
	agent.progress = nil
	require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID,
		models.SessionMetaKeyAgentDeliveryRecovery, models.AgentDeliveryRecovery{
			Phase: models.AgentDeliveryRecoveryRecovered, Revision: 2,
			SessionID: fixture.sessionID, AgentExecutionID: fixture.execution,
			SubmissionID: "submission-" + fixture.sessionID, StreamID: fixture.streamID,
			IncarnationID: fixture.incarnation, HarnessGeneration: 1, PromptGeneration: 1,
		}))
	stopped := service.RecoverySummary(ctx, fixture.sessionID)
	require.Equal(t, taskdto.RecoveryConnectionStopped, stopped.Connection)
	require.Equal(t, taskdto.RecoveryActionResume, stopped.SafeAction)
	require.Empty(t, stopped.Stage)
	require.False(t, stopped.RecheckAllowed)
}

func TestForegroundRemoteRecoveryRespectsAccessAndAutoStart(t *testing.T) {
	ctx := context.Background()
	fixture := newRecoveryProjectionFixture(t, "foreground-gating")
	agent := &recoveryProgressAgent{
		mockAgentManager: &mockAgentManager{},
		foreground: runtimeapi.RemoteRecoveryForegroundResult{
			Checked: true, Attached: false, Reason: taskdto.RecoveryReasonProviderMissing,
		},
	}
	service := &Service{repo: fixture.repo, agentManager: agent, logger: testLogger()}
	service.SetPendingRemoteRecoveryChecker(func(sessionID, executionID string) bool {
		return sessionID == fixture.sessionID && executionID == fixture.execution
	})
	// Passive projection never initiates a foreground check or wake.
	service.RecoverySummary(ctx, fixture.sessionID)
	require.Zero(t, agent.foregroundCalls)

	service.sessionControlCheck = func(context.Context, string) error { return errors.New("denied") }
	_, err := service.RetrySessionDelivery(ctx, fixture.taskID, fixture.sessionID)
	require.Error(t, err)
	require.Zero(t, agent.foregroundCalls, "denied access must not wake compute")
	service.sessionControlCheck = nil

	_, err = fixture.repo.DB().ExecContext(ctx, `UPDATE tasks SET origin = ? WHERE id = ?`,
		models.TaskOriginCoordinator, fixture.taskID)
	require.NoError(t, err)
	blocked := service.RecoverySummary(ctx, fixture.sessionID)
	require.NotNil(t, blocked)
	response, err := service.RetrySessionDelivery(ctx, fixture.taskID, fixture.sessionID)
	require.NoError(t, err)
	require.Equal(t, SessionDeliveryRecoveryBlocked, response.Outcome)
	require.Zero(t, agent.foregroundCalls, "restricted auto-start must not wake compute")

	_, err = fixture.repo.DB().ExecContext(ctx, `UPDATE tasks SET origin = ? WHERE id = ?`,
		models.TaskOriginManual, fixture.taskID)
	require.NoError(t, err)
	response, err = service.RetrySessionDelivery(ctx, fixture.taskID, fixture.sessionID)
	require.NoError(t, err)
	require.Equal(t, SessionDeliveryRecoveryBlocked, response.Outcome)
	require.Equal(t, 1, agent.foregroundCalls, "authorized recheck must request one foreground evaluation")

	agent.foreground = runtimeapi.RemoteRecoveryForegroundResult{Checked: true, Attached: true}
	response, err = service.RetrySessionDelivery(ctx, fixture.taskID, fixture.sessionID)
	require.NoError(t, err)
	require.Equal(t, SessionDeliveryRecoveryAttached, response.Outcome)
	require.Equal(t, 2, agent.foregroundCalls)
}

func TestGuardedResumeRoutesThroughForegroundRecovery(t *testing.T) {
	ctx := context.Background()
	fixture := newRecoveryProjectionFixture(t, "guarded-resume")
	seedRecoveryProgressSession(t, fixture)
	agent := &recoveryProgressAgent{
		mockAgentManager: &mockAgentManager{},
		foreground: runtimeapi.RemoteRecoveryForegroundResult{
			Checked: true, Attached: true,
		},
	}
	service := &Service{repo: fixture.repo, agentManager: agent, logger: testLogger()}
	service.SetPendingRemoteRecoveryChecker(func(sessionID, executionID string) bool {
		return sessionID == fixture.sessionID && executionID == fixture.execution
	})
	response, err := service.RecoverSessionWithOptions(ctx, fixture.taskID, fixture.sessionID,
		recoveryActionResume, RecoverSessionOptions{})
	require.NoError(t, err)
	require.NotNil(t, response)
	require.True(t, response.Success)
	require.Equal(t, fixture.sessionID, response.SessionID)
	require.NotEqual(t, string(models.TaskSessionStateStarting), response.State,
		"guarded resume must route through retry_connection before claiming STARTING")
	require.Equal(t, 1, agent.foregroundCalls)
}
