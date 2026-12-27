package orchestrator

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
)

// settlePrompt leaves the session as it is when an agent starts its own turn:
// the dispatched prompt completed and its attempt record is gone.
func (f *midTurnFixture) settlePrompt() {
	f.t.Helper()
	f.observeOutput()
	f.svc.clearPromptAttemptEvidence(f.session, f.execution, 1)
}

func (f *midTurnFixture) deliverAgentStartedFailure(marked, output bool) {
	f.t.Helper()
	require.False(f.t, f.svc.routeDynamicAgentFailure(f.ctx, watcher.AgentEventData{
		TaskID: f.taskID, SessionID: f.session, AgentExecutionID: f.execution, PromptGeneration: 1,
		EvidenceKnown: true, OutputObserved: output, EffectObserved: output, NativeAsyncFailure: marked,
	}, rateLimited()), "the failed turn must keep its ordinary settlement")
	f.svc.dynamicSuccessorWorkers.Wait()
}

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.5
func TestMidTurnFailover_AgentStartedTurn(t *testing.T) {
	for name, output := range map[string]bool{"after output": true, "before output": false} {
		t.Run("hands off once "+name, func(t *testing.T) {
			f := newMidTurnFixture(t, "midturn-async", true)
			f.settlePrompt()
			f.deliverAgentStartedFailure(true, output)
			f.deliverAgentStartedFailure(true, output)
			require.Equal(t, 1, f.requestCount())
			require.Equal(t, "candidate-2", f.routeState().ExecutionProfileID)
		})
	}
	t.Run("needs the native terminal", func(t *testing.T) {
		f := newMidTurnFixture(t, "midturn-async-unmarked", true)
		f.settlePrompt()
		f.deliverAgentStartedFailure(false, true)
		require.Zero(t, f.requestCount())
	})
	t.Run("profile setting off", func(t *testing.T) {
		f := newMidTurnFixture(t, "midturn-async-off", false)
		f.settlePrompt()
		f.deliverAgentStartedFailure(true, true)
		require.Zero(t, f.requestCount())
	})
	t.Run("a newer prompt owns the session", func(t *testing.T) {
		f := newMidTurnFixture(t, "midturn-async-newer", true)
		f.settlePrompt()
		f.svc.beginPromptAttempt(f.session, f.execution, 2, true)
		f.deliverAgentStartedFailure(true, true)
		require.Zero(t, f.requestCount())
	})
	t.Run("a held session is not woken", func(t *testing.T) {
		f := newMidTurnFixture(t, "midturn-async-held", true)
		f.settlePrompt()
		require.NoError(t, f.repo.SetSessionMetadataKey(f.ctx, f.session, models.SessionMetaKeyWakeupHold,
			&models.WakeupHold{Revision: "held-after-stop", State: models.WakeupHoldStateHeld}))
		f.deliverAgentStartedFailure(true, true)
		require.Zero(t, f.requestCount(), "an agent-started turn failure must not trigger automatic Try next")
		require.Equal(t, "candidate-1", f.routeState().ExecutionProfileID)
	})
	t.Run("launches the successor without the completed request", func(t *testing.T) {
		f := newMidTurnFixture(t, "midturn-async-launch", true)
		launches := f.recordSuccessorLaunches()
		f.settlePrompt()
		f.failWithUsageLimit(true)
		require.Equal(t, 1, f.requestCount())
		require.NoError(t, f.launchErr)
		requireContinuationLaunch(t, *launches)
	})
}
