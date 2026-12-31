package lifecycle

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestScheduleStreamReattachSkipsLegacyStreams(t *testing.T) {
	sm := newReattachTestManager(t)
	execution := &AgentExecution{ID: "exec", DeliveryMode: DurableDeliveryLegacy}
	require.False(t, sm.scheduleStreamReattach(execution, errStreamDrop, 0, streamRecoveryStarterDrop),
		"a legacy stream cannot replay a lost completion, so its drop must be reported at once")
}

func TestScheduleStreamReattachReportsDropTimePromptGeneration(t *testing.T) {
	var execution *AgentExecution
	execution, _ = newReattachTestExecution(t, func(int) (string, int) {
		// A new prompt is admitted while the re-attach is still retrying.
		execution.promptLifecycleMu.Lock()
		execution.promptGeneration = 8
		execution.promptLifecycleMu.Unlock()
		return "", http.StatusBadGateway
	})
	execution.promptGeneration = 7
	reported := make(chan uint64, 1)
	sm := NewStreamManager(newTestLogger(), StreamCallbacks{
		OnStreamDisconnect: func(_ *AgentExecution, _ error, promptGeneration uint64) { reported <- promptGeneration },
	}, nil, nil)
	t.Cleanup(sm.Wait)
	sm.reattachBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	require.True(t, sm.scheduleStreamReattach(execution, errStreamDrop, 0, streamRecoveryStarterDrop))
	select {
	case generation := <-reported:
		require.EqualValues(t, 7, generation, "the delayed report must not fail the prompt admitted after the drop")
	case <-time.After(5 * time.Second):
		t.Fatal("disconnect was not reported after re-attach exhaustion")
	}
}

func TestReattachDialDoesNotRunForSupersededStartup(t *testing.T) {
	execution, _ := newReattachTestExecution(t, func(int) (string, int) { return "running", http.StatusOK })
	execution.startupAttemptGeneration = 2
	err := newReattachTestManager(t).dialUpdatesStream(execution, nil,
		updatesStreamDialOptions{reattach: true, startupGeneration: 1})
	require.ErrorIs(t, err, errUpdatesStreamReattachSuperseded)
}

func TestStopLeftoverAgentReturnsContextErrorWhenLaunchIsCancelled(t *testing.T) {
	prev := leftoverAgentPollInterval
	leftoverAgentPollInterval = time.Millisecond
	t.Cleanup(func() { leftoverAgentPollInterval = prev })
	fake := &leftoverAgentctl{running: true, neverExits: true}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := newTestManager(t).configureAndStartAgent(ctx, newLeftoverExecution(t, fake))
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.False(t, errors.Is(err, errLeftoverAgentStopFailed),
		"a cancelled launch must not be reported as a process that could not be stopped")
}
