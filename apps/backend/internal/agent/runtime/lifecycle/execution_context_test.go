package lifecycle

import (
	"context"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/constants"
)

func TestCoalescedExecutionContextDoesNotConsumeLaunchBudgetDuringPreparation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := &Manager{stopCh: make(chan struct{})}
		sharedCtx, cancel := manager.coalescedExecutionContext(context.Background())
		defer cancel()

		if _, ok := sharedCtx.Deadline(); ok {
			t.Fatal("coalesced execution context must not have a launch deadline")
		}

		// Simulate environment creation before the runtime launch phase begins.
		<-time.After(constants.SetupScriptTimeout)
		launchCtx, launchCancel := withLaunchPhaseTimeout(sharedCtx)
		defer launchCancel()

		deadline, ok := launchCtx.Deadline()
		if !ok {
			t.Fatal("launch phase context must have a deadline")
		}
		if got := time.Until(deadline); got != constants.AgentLaunchTimeout {
			t.Fatalf("launch phase budget = %s, want %s", got, constants.AgentLaunchTimeout)
		}
	})
}

func TestPreparationContextRetainsItsIndependentBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		base := context.Background()
		launchCtx, launchCancel := withLaunchPhaseTimeout(base)
		defer launchCancel()

		prepareParent := preparationContext(launchCtx)
		if _, ok := prepareParent.Deadline(); ok {
			t.Fatal("preparation parent must not inherit the launch deadline")
		}

		prepareCtx, prepareCancel := context.WithTimeout(prepareParent, constants.SetupScriptTimeout)
		defer prepareCancel()
		deadline, ok := prepareCtx.Deadline()
		if !ok {
			t.Fatal("preparation context must have a deadline")
		}
		if got := time.Until(deadline); got != constants.SetupScriptTimeout {
			t.Fatalf("preparation budget = %s, want %s", got, constants.SetupScriptTimeout)
		}
	})
}

func TestFinishContextResetReturnsEventsBufferedDuringFinalization(t *testing.T) {
	execution := &AgentExecution{}
	require.NoError(t, execution.beginContextReset())

	buffered := agentctl.AgentEvent{
		Type:      streams.EventTypeSessionModels,
		SessionID: "new-session",
	}
	stale := agentctl.AgentEvent{
		Type:      streams.EventTypeSessionStatus,
		SessionID: "old-session",
	}
	require.True(t, execution.bufferOrDropContextResetEvent(buffered))
	require.True(t, execution.bufferOrDropContextResetEvent(stale))

	final, closed := execution.finishContextReset("new-session")
	require.True(t, closed)
	require.Equal(t, []agentctl.AgentEvent{buffered}, final)
	require.False(t, execution.bufferOrDropContextResetEvent(agentctl.AgentEvent{
		Type:      streams.EventTypeSessionStatus,
		SessionID: "new-session",
	}))
}

// @covers AC-AGENTS-BACKGROUND-WORK-011.8
// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestContextResetAcceptsRetiredWatchProjectionForCommittedSession(t *testing.T) {
	execution := &AgentExecution{}
	require.NoError(t, execution.beginContextReset())
	retired := agentctl.AgentEvent{
		Type:      streams.EventTypeBackgroundWorkUpdated,
		SessionID: "new-session",
		BackgroundWork: &streams.WorkloadRunObservation{
			WorkID: "watch-work", RunID: "watch-run", Kind: streams.WorkloadKindMonitor,
			State: streams.RunStateUnknown, SourceCallID: "watch-call",
		},
	}
	child := retired
	child.BackgroundWork = &streams.WorkloadRunObservation{
		Kind: streams.WorkloadKindSubagent, WorkID: "child", RunID: "child", State: streams.RunStateUnknown, SourceCallID: "launch",
	}
	require.True(t, execution.bufferOrDropContextResetEvent(child))
	shell := retired
	shell.BackgroundWork = &streams.WorkloadRunObservation{
		Kind: streams.WorkloadKindShell, WorkID: "job", RunID: "job", State: streams.RunStateUnknown, SourceCallID: "launch",
	}
	require.True(t, execution.bufferOrDropContextResetEvent(shell))
	stale := retired
	stale.SessionID = "old-session"
	stale.BackgroundWork = &streams.WorkloadRunObservation{
		WorkID: "stale-watch-work", RunID: "stale-watch-run", Kind: streams.WorkloadKindMonitor,
		State: streams.RunStateUnknown, SourceCallID: "watch-call",
	}
	require.True(t, execution.bufferOrDropContextResetEvent(retired))
	require.True(t, execution.bufferOrDropContextResetEvent(stale))

	accepted := execution.drainContextResetEvents("new-session")
	require.Equal(t, []agentctl.AgentEvent{child, shell, retired}, accepted,
		"the reset commit accepts the retirement update and excludes stale old-session events")
	execution.finishContextReset("new-session")
}

// A job can finish just before its conversation is replaced. Its provider does
// not report the outcome again.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestContextResetKeepsAFinalJobStateFromTheReplacedSession(t *testing.T) {
	execution := &AgentExecution{}
	require.NoError(t, execution.beginContextReset())
	report := func(state streams.RunState) agentctl.AgentEvent {
		event := agentctl.AgentEvent{
			Type: streams.EventTypeBackgroundWorkUpdated, SessionID: "old-session",
			BackgroundWork: &streams.WorkloadRunObservation{
				Kind: streams.WorkloadKindShell, WorkID: "job", RunID: "job", State: state, SourceCallID: "launch",
			},
		}
		require.True(t, execution.bufferOrDropContextResetEvent(event))
		return event
	}
	report(streams.RunStateRunning)
	drained := report(streams.RunStateCompleted)
	require.Equal(t, []agentctl.AgentEvent{drained}, execution.drainContextResetEvents("new-session"))
	finished := report(streams.RunStateFailed)
	final, closed := execution.finishContextReset("new-session")
	require.Equal(t, []agentctl.AgentEvent{finished}, final)
	require.False(t, closed, "a newer report must wait until this one is published")
	newer := report(streams.RunStateCompleted)
	final, closed = execution.finishContextReset("new-session")
	require.Equal(t, []agentctl.AgentEvent{newer}, final)
	require.False(t, closed)
	final, closed = execution.finishContextReset("new-session")
	require.Empty(t, final)
	require.True(t, closed)
}

// A provider can report a final state again, for example when output arrives
// after the exit. Only the newest report of each job is kept, in the position of
// its first one.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestContextResetKeepsTheNewestFinalStateOfEachJob(t *testing.T) {
	event := func(session string, kind streams.WorkloadKind, work, run string, state streams.RunState, output string) agentctl.AgentEvent {
		return agentctl.AgentEvent{
			Type: streams.EventTypeBackgroundWorkUpdated, SessionID: session,
			BackgroundWork: &streams.WorkloadRunObservation{
				Kind: kind, WorkID: work, RunID: run, State: state, Output: output, SourceCallID: "launch",
			},
		}
	}
	const oldSession, newSession = "old-session", "new-session"
	shell, completed := streams.WorkloadKindShell, streams.RunStateCompleted
	first := event(oldSession, shell, "job", "run-1", completed, "a")
	newest := event(oldSession, shell, "job", "run-1", streams.RunStateFailed, "abc")
	repeats := []agentctl.AgentEvent{event(oldSession, shell, "job", "run-1", completed, "ab"), newest}
	otherJob := event(oldSession, shell, "other-job", "run-1", completed, "other")
	otherRun := event(oldSession, shell, "job", "run-2", completed, "second run")
	otherSession := event(newSession, shell, "job", "run-1", completed, "new session")
	// Claude reports a subagent without a run ID.
	subagent := event(oldSession, streams.WorkloadKindSubagent, "agent", "", completed, "")
	monitor := event(oldSession, streams.WorkloadKindMonitor, "watch", "watch", streams.RunStateEnded, "")
	retired := event(newSession, shell, "job", "run-1", streams.RunStateUnknown, "")
	setup := agentctl.AgentEvent{Type: streams.EventTypeSessionModels, SessionID: newSession}

	for name, test := range map[string]struct{ events, want []agentctl.AgentEvent }{
		"repeats":             {append([]agentctl.AgentEvent{first}, repeats...), []agentctl.AgentEvent{newest}},
		"two jobs":            {append([]agentctl.AgentEvent{first, otherJob}, repeats...), []agentctl.AgentEvent{newest, otherJob}},
		"two runs of one job": {append([]agentctl.AgentEvent{first, otherRun}, repeats...), []agentctl.AgentEvent{newest, otherRun}},
		"two sessions":        {[]agentctl.AgentEvent{first, otherSession, newest}, []agentctl.AgentEvent{newest, otherSession}},
		"other kinds of work": {[]agentctl.AgentEvent{subagent, monitor, subagent}, []agentctl.AgentEvent{subagent, monitor}},
		"unknown and setup events": {
			[]agentctl.AgentEvent{retired, setup, first, retired, setup, newest, otherSession},
			[]agentctl.AgentEvent{retired, setup, newest, retired, setup, otherSession},
		},
	} {
		t.Run(name, func(t *testing.T) {
			execution := &AgentExecution{}
			require.NoError(t, execution.beginContextReset())
			for _, buffered := range test.events {
				require.True(t, execution.bufferOrDropContextResetEvent(buffered))
			}
			require.Equal(t, test.want, execution.drainContextResetEvents(newSession))
		})
	}
}

func TestContextResetRetainsWatchRetirementsBeyondSetupBufferLimit(t *testing.T) {
	execution := &AgentExecution{}
	require.NoError(t, execution.beginContextReset())

	for i := 0; i < maxContextResetSetupEvents; i++ {
		require.True(t, execution.bufferOrDropContextResetEvent(agentctl.AgentEvent{
			Type: streams.EventTypeSessionModels, SessionID: "new-session", OperationID: strconv.Itoa(i),
		}))
	}
	require.True(t, execution.bufferOrDropContextResetEvent(agentctl.AgentEvent{
		Type: streams.EventTypeSessionModels, SessionID: "new-session", OperationID: "setup-overflow",
	}))

	const watchCount = maxContextResetSetupEvents + 7
	for i := 0; i < watchCount; i++ {
		id := strconv.Itoa(i)
		require.True(t, execution.bufferOrDropContextResetEvent(agentctl.AgentEvent{
			Type: streams.EventTypeBackgroundWorkUpdated, SessionID: "new-session",
			BackgroundWork: &streams.WorkloadRunObservation{
				WorkID: "watch-work-" + id, RunID: "watch-run-" + id,
				Kind: streams.WorkloadKindMonitor, State: streams.RunStateUnknown,
				SourceCallID: "watch-call-" + id,
			},
		}))
	}

	accepted := execution.drainContextResetEvents("new-session")
	require.Equal(t, maxContextResetSetupEvents+watchCount, len(accepted))
	setupCount := 0
	retiredWorkIDs := make(map[string]struct{}, watchCount)
	for _, event := range accepted {
		switch event.Type {
		case streams.EventTypeSessionModels:
			setupCount++
			require.NotEqual(t, "setup-overflow", event.OperationID)
		case streams.EventTypeBackgroundWorkUpdated:
			require.NotNil(t, event.BackgroundWork)
			retiredWorkIDs[event.BackgroundWork.WorkID] = struct{}{}
		}
	}
	require.Equal(t, maxContextResetSetupEvents, setupCount)
	require.Len(t, retiredWorkIDs, watchCount)

	execution.finishContextReset("new-session")
}
