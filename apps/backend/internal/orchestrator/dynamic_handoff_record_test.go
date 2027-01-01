package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

// newHandoffFixture stores messages and turns through the real task service, so
// a handoff waits until the failed turn has settled.
func newHandoffFixture(t *testing.T, name string, enabled bool) (*midTurnFixture, *taskservice.Service) {
	t.Helper()
	f := newMidTurnFixture(t, name, enabled)
	taskSvc := taskservice.NewService(taskservice.Repos{
		Workspaces: f.repo, Tasks: f.repo, TaskRepos: f.repo, Workflows: f.repo, Messages: f.repo,
		Turns: f.repo, Sessions: f.repo, GitSnapshots: f.repo, RepoEntities: f.repo, Executors: f.repo,
		Environments: f.repo, TaskEnvironments: f.repo, Reviews: f.repo,
	}, &recordingEventBus{}, testLogger(), taskservice.RepositoryDiscoveryConfig{})
	f.svc.messageCreator = &serviceBackedMessageCreator{svc: taskSvc}
	f.svc.SetTransientRetryMessageService(taskSvc)
	f.svc.turnService = taskSvc
	return f, taskSvc
}

// failActiveTurn ends a running turn that already produced output.
func (f *midTurnFixture) failActiveTurn() {
	f.t.Helper()
	_, err := f.svc.turnService.StartTurn(f.ctx, f.session)
	require.NoError(f.t, err)
	f.observeOutput()
	f.failWithUsageLimit(false)
}

func (f *midTurnFixture) lastError() models.LastAgentError {
	f.t.Helper()
	session, err := f.repo.GetTaskSession(f.ctx, f.session)
	require.NoError(f.t, err)
	lastError, ok := models.LoadLastAgentError(session.Metadata)
	require.True(f.t, ok, "the error record must be kept")
	return lastError
}

// replayDeferredLaunch replays the ceiling-deferred launch of profileID.
func (f *midTurnFixture) replayDeferredLaunch(profileID string) ceilingReplayResult {
	f.t.Helper()
	task, err := f.repo.GetTask(f.ctx, f.taskID)
	require.NoError(f.t, err)
	return f.svc.replayCeilingLaunchDynamicRelaunch(f.ctx, task, seam5DynamicRelaunchPayload(
		watcher.AgentEventData{TaskID: f.taskID, SessionID: f.session, AgentExecutionID: f.execution}, profileID,
	))
}

// claimAutomaticRetry turns the claimed generation into a failed-route retry
// that selected profileID.
func (f *midTurnFixture) claimAutomaticRetry(profileID string) {
	f.t.Helper()
	session, err := f.repo.GetTaskSession(f.ctx, f.session)
	require.NoError(f.t, err)
	session.RouteReason = agentruntime.RouteReasonAutoFailedRouteRetry
	session.ExecutionProfileID = profileID
	require.NoError(f.t, f.repo.UpdateTaskSession(f.ctx, session))
}

// recoveryMessages returns the session's recovery messages, oldest first.
func (f *midTurnFixture) recoveryMessages() []*models.Message {
	f.t.Helper()
	messages, err := f.repo.ListMessages(f.ctx, f.session)
	require.NoError(f.t, err)
	var recovery []*models.Message
	for _, message := range messages {
		if message.Metadata["recovery_actions"] == true {
			recovery = append(recovery, message)
		}
	}
	return recovery
}

func quotaHandoff(outcome, from, to string) map[string]interface{} {
	return map[string]interface{}{
		"outcome": outcome, "failure_code": "quota_limited", "from_name": from, "to_name": to,
	}
}

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.6
func TestDynamicHandoff_RetiresPrecedingError(t *testing.T) {
	t.Run("successor launched", func(t *testing.T) {
		f, _ := newHandoffFixture(t, "handoff-launched", true)
		f.recordSuccessorLaunches()
		f.failActiveTurn()
		require.NoError(t, f.launchErr)
		require.True(t, f.lastError().IsDismissed())
		require.Contains(t, f.lastError().Message, "5-hour limit")
	})
	t.Run("deferred launch replayed", func(t *testing.T) {
		f, _ := newHandoffFixture(t, "handoff-deferred", true)
		f.recordSuccessorLaunches()
		f.launch = false
		f.failActiveTurn()
		require.False(t, f.lastError().IsDismissed(), "a deferred launch keeps the controls")
		require.Equal(t, ceilingReplaySucceededResult(), f.replayDeferredLaunch("candidate-2"))
		require.True(t, f.lastError().IsDismissed())
	})
	t.Run("failed route retry", func(t *testing.T) {
		f, _ := newHandoffFixture(t, "handoff-retry", true)
		f.recordSuccessorLaunches()
		f.launch = false
		f.failActiveTurn()
		f.claimAutomaticRetry("candidate-1")
		f.svc.lastTurnPrompt.Store(f.session, capturedPrompt{text: midTurnUserRequest})
		require.Equal(t, ceilingReplaySucceededResult(), f.replayDeferredLaunch("candidate-1"))
		require.True(t, f.lastError().IsDismissed())
	})
	t.Run("successor launch failed", func(t *testing.T) {
		f, _ := newHandoffFixture(t, "handoff-failed", true)
		f.recordSuccessorLaunches()
		launched := false
		f.svc.agentManager.(*mockAgentManager).launchAgentFunc = func(
			context.Context, *executor.LaunchAgentRequest,
		) (*executor.LaunchAgentResponse, error) {
			launched = true
			return nil, errors.New("launch failed")
		}
		f.failActiveTurn()
		require.True(t, launched)
		require.False(t, f.lastError().IsDismissed())
	})
	t.Run("no handoff", func(t *testing.T) {
		f, _ := newHandoffFixture(t, "handoff-off", false)
		launches := f.recordSuccessorLaunches()
		f.failActiveTurn()
		require.Empty(t, *launches)
		require.False(t, f.lastError().IsDismissed())
	})
	t.Run("newer failure", func(t *testing.T) {
		f, _ := newHandoffFixture(t, "handoff-newer", true)
		f.recordSuccessorLaunches()
		f.svc.agentManager.(*mockAgentManager).launchAgentFunc = func(
			context.Context, *executor.LaunchAgentRequest,
		) (*executor.LaunchAgentResponse, error) {
			require.NoError(t, f.repo.SetSessionMetadataKey(f.ctx, f.session, models.SessionMetaKeyLastAgentError,
				models.LastAgentError{Message: "newer", OccurredAt: time.Now().UTC(), StampValue: "later"}))
			return &executor.LaunchAgentResponse{AgentExecutionID: "execution-successor"}, nil
		}
		f.failActiveTurn()
		require.NoError(t, f.launchErr)
		require.Equal(t, "later", f.lastError().Stamp())
		require.False(t, f.lastError().IsDismissed())
		require.Len(t, f.recoveryMessages(), 1)
		require.NotContains(t, f.recoveryMessages()[0].Metadata, "automatic_handoff")
	})
}

// failingMessageUpdates rejects every update of a persisted message.
type failingMessageUpdates struct {
	TransientRetryMessageService
	attempts int
}

func (s *failingMessageUpdates) UpdateMessage(context.Context, *models.Message) error {
	s.attempts++
	return errors.New("message store is unavailable")
}

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.7
func TestDynamicHandoff_RecordsHandoffOnMessage(t *testing.T) {
	const first, second = "Name of candidate-1", "Name of candidate-2"
	t.Run("switched, then a second handoff keeps the first", func(t *testing.T) {
		f, _ := newHandoffFixture(t, "record-switched", true)
		f.recordSuccessorLaunches()
		f.failActiveTurn()
		require.Len(t, f.recoveryMessages(), 1)
		require.Equal(t, quotaHandoff("switched", first, second), f.recoveryMessages()[0].Metadata["automatic_handoff"])

		f.project(dynamicruntime.RouteDecision{ExecutionProfileID: "candidate-2", Generation: 2}, "execution-successor")
		require.NoError(t, f.engine.MarkActive(f.ctx, f.session, 2))
		require.NoError(t, f.repo.UpsertExecutorRunning(f.ctx, &models.ExecutorRunning{
			ID: f.session, SessionID: f.session, TaskID: f.taskID, AgentExecutionID: f.execution,
			ExecutionProfileID: "candidate-2", Status: "ready", Resumable: true,
		}))
		f.failActiveTurn()

		messages := f.recoveryMessages()
		require.Len(t, messages, 2)
		require.Equal(t, quotaHandoff("switched", first, second), messages[0].Metadata["automatic_handoff"])
		require.Equal(t, quotaHandoff("switched", second, first), messages[1].Metadata["automatic_handoff"])
	})
	t.Run("retried", func(t *testing.T) {
		f, _ := newHandoffFixture(t, "record-retried", true)
		f.recordSuccessorLaunches()
		f.launch = false
		f.failActiveTurn()
		f.claimAutomaticRetry("candidate-1")
		f.svc.lastTurnPrompt.Store(f.session, capturedPrompt{text: midTurnUserRequest})
		require.Equal(t, ceilingReplaySucceededResult(), f.replayDeferredLaunch("candidate-1"))
		require.Equal(t, quotaHandoff("retried", first, first), f.recoveryMessages()[0].Metadata["automatic_handoff"])
	})
	t.Run("message update fails", func(t *testing.T) {
		f, taskSvc := newHandoffFixture(t, "record-fails", true)
		updates := &failingMessageUpdates{TransientRetryMessageService: taskSvc}
		f.svc.SetTransientRetryMessageService(updates)
		launches := f.recordSuccessorLaunches()
		f.failActiveTurn()
		require.Equal(t, 1, updates.attempts)
		require.NoError(t, f.launchErr)
		requireContinuationLaunch(t, *launches)
		require.True(t, f.lastError().IsDismissed())
	})
}
