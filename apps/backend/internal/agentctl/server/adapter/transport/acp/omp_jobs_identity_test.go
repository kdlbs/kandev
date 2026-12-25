package acp

import (
	"testing"
	"testing/synctest"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// These tests cover call IDs that repeat and sessions that are replaced.

// @covers AC-AGENTS-BACKGROUND-WORK-012.1
// @covers AC-AGENTS-BACKGROUND-WORK-012.4
func TestOMPReusedCallIDIsAmbiguous(t *testing.T) {
	a := newOMPJobsAdapter(t)
	first := feedOMP(a, 1, ompBashLaunch(ompTestCall), ompBashRunning(ompTestCall, "bg_1"))
	requireOMPStates(t, first.jobs, streams.RunStateRunning)

	second := feedOMP(a, 2, ompBashLaunch(ompTestCall),
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_1", "completed", "first job", nil))
	require.Len(t, second.card, 1, "the first job's result must not settle the second call's card")
	require.Empty(t, second.jobs, "the first job can no longer be identified")

	relaunched := feedOMP(a, 2, ompBashRunning(ompTestCall, "bg_2"),
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_2", "completed", "second job", nil))
	require.Len(t, relaunched.card, 1)
	require.Empty(t, relaunched.jobs, "a reused call ID creates no row")
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.3
func TestOMPReusedCallWithARepeatedJobNameStillFinishesItsCard(t *testing.T) {
	a := newOMPJobsAdapter(t)
	feedOMP(a, 1, ompBashLaunch(ompTestCall), ompBashRunning(ompTestCall, "make-e2e"),
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "make-e2e", "completed", "first", nil))
	second := feedOMP(a, 2, ompBashLaunch(ompTestCall), ompBashRunning(ompTestCall, "make-e2e"))
	require.Len(t, second.card, 2)
	require.Equal(t, toolStatusComplete, second.card[1].ToolStatus)
	require.Empty(t, second.jobs)
}

// OMP can deliver a call's return after a child has run again. The later run's
// reports also list the inline results.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.2
func TestOMPInlineResultFollowsALaterRun(t *testing.T) {
	for state, status := range map[string]acp.ToolCallStatus{
		"completed": acp.ToolCallStatusCompleted, "failed": acp.ToolCallStatusFailed,
	} {
		t.Run("first run "+state, func(t *testing.T) {
			a := newOMPJobsAdapter(t)
			made := func(elapsed float64, status acp.ToolCallStatus, state, text string, results ...any) acp.SessionUpdate {
				return ompJobFrame(ompTestCall, status, "task", "Detached", state, text,
					map[string]any{"totalDurationMs": elapsed, "results": results})
			}
			feedOMP(a, 1, ompTaskLaunch(ompTestCall, "detached", "blocking"),
				made(10, acp.ToolCallStatusInProgress, "running", "Running inline"),
				made(20, status, state, "Background task done"),
				made(40, acp.ToolCallStatusInProgress, "running", "Resumed", "inline"),
				made(50, acp.ToolCallStatusCompleted, "completed", "woken answer", "inline"))
			result := made(30, acp.ToolCallStatusCompleted, state, "inline answer", "inline")
			returned := feedOMP(a, 1, result)
			require.Len(t, returned.card, 1)
			require.Equal(t, "inline answer", returned.card[0].ToolCallContents[0].Content.Text)
			require.Empty(t, returned.jobs)
			require.Empty(t, feedOMP(a, 1, result).card, "the inline result is sent once")
		})
	}
	t.Run("untimed report after timed inline result is not treated as older", func(t *testing.T) {
		a := newOMPJobsAdapter(t)
		timed := ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "completed",
			"timed inline", map[string]any{"totalDurationMs": float64(30), "results": []any{map[string]any{"output": "inline"}}})
		untimed := ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "completed",
			"untimed repeat", ompInlineResult("inline"))
		feedOMP(a, 1, ompTaskLaunch(ompTestCall, "detached", "blocking"),
			ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Detached", "running", "Running inline", nil),
			timed)
		require.Empty(t, feedOMP(a, 1, untimed).card)
	})
}

// The background child finishes before the inline one, so the call returns with
// a final job state.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.2
func TestOMPReusedMixedTaskStillFinishesItsCard(t *testing.T) {
	a := newOMPJobsAdapter(t)
	launch := ompTaskLaunch(ompTestCall, "detached", "blocking")
	running := ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Detached", "running", "Running inline", nil)
	jobDone := ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "completed", "Done", nil)
	feedOMP(a, 1, launch, running, jobDone)

	require.Len(t, feedOMP(a, 2, launch, running, jobDone).card, 1, "job reports are ambiguous on a reused ID")
	result := ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "completed", "inline", ompInlineResult("inline"))
	returned := feedOMP(a, 2, result)
	require.Len(t, returned.card, 1)
	require.Equal(t, toolStatusComplete, returned.card[0].ToolStatus)
	require.Empty(t, returned.jobs)
	require.Empty(t, feedOMP(a, 2, result).card)
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestOMPContextResetRetiresOpenJobs(t *testing.T) {
	a, _ := newOMPPromptAdapter(t)
	prior := a.GetSessionID()
	open := startOMPJob(t, a, ompTestCall, "bg_1")
	startOMPJob(t, a, "call-done", "bg_2")
	feedOMPSession(a, prior, 1, ompJobFrame("call-done", acp.ToolCallStatusCompleted, "bash", "bg_2", "completed", "", nil))

	replacement, err := a.ResetSession(t.Context(), nil)
	require.NoError(t, err)
	require.NotEqual(t, prior, replacement)
	var retired []AgentEvent
	for _, event := range drainEvents(a) {
		if event.Type == streams.EventTypeBackgroundWorkUpdated {
			retired = append(retired, event)
		}
	}
	require.Len(t, retired, 1, "a finished job keeps its outcome")
	require.Equal(t, open.WorkID, retired[0].BackgroundWork.WorkID)
	require.Equal(t, streams.RunStateUnknown, retired[0].BackgroundWork.State)
	require.Equal(t, replacement, retired[0].SessionID, "the reset fence admits only the replacement session")

	late := feedOMPSession(a, prior, 2,
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_1", "completed", "", nil))
	require.Empty(t, late.jobs)
	require.Empty(t, late.card, "a replaced conversation's job is not foreground activity")
	successor := startOMPJob(t, a, ompTestCall, "bg_1")
	require.NotEqual(t, open.WorkID, successor.WorkID)
}

// The replaced session can still report between the start of its replacement and
// the moment the new session is bound.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestOMPFinalStateBeforeTheNewSessionIsBoundSettlesItsJob(t *testing.T) {
	a := newOMPJobsAdapter(t)
	job := startOMPJob(t, a, ompTestCall, "make-e2e")
	open := startOMPJob(t, a, "call-open", "make-lint")
	a.withNativeGenerationTransition("replacement", nil)
	settled := feedOMP(a, 1, ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "make-e2e", "completed", "done", nil))
	require.Empty(t, settled.card)
	requireOMPStates(t, settled.jobs, streams.RunStateCompleted)
	require.Equal(t, job.WorkID, settled.jobs[0].WorkID)
	require.Equal(t, "done", settled.jobs[0].Output)

	require.True(t, a.installNativeBindingBarrier("replacement", false, false))
	retired := collectOMP(a).jobs
	requireOMPStates(t, retired, streams.RunStateUnknown)
	require.Equal(t, open.WorkID, retired[0].WorkID)
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.6
// @covers AC-AGENTS-MCP-APPLY-001.6
func TestOMPReplacedSessionLeavesNoOpenCard(t *testing.T) {
	a, agent := newOMPPromptAdapter(t)
	feedOMPSession(a, a.GetSessionID(), 1, ompTaskLaunch(ompTestCall, "detached", "blocking"),
		ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Detached", "running", "Running inline", nil))
	_, err := a.ResetSession(t.Context(), nil)
	require.NoError(t, err)
	requireOMPStates(t, collectOMP(a).jobs, streams.RunStateUnknown)
	require.NoError(t, a.ProviderMCPReplacementReady(t.Context()))
	agent.steps <- endOMPPrompt(acp.StopReasonEndTurn)
	require.NoError(t, a.Prompt(t.Context(), "go", nil, 2))
	require.Empty(t, collectOMP(a).card, "the new session must not report the old card")
}

// Display output has no job state. It must not be added to a command of the
// new session that has the same call ID.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.3
// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestOMPReplacedSessionCannotChangeANewCard(t *testing.T) {
	display := func(text string) acp.SessionUpdate {
		return acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
			ToolCallId: ompTestCall,
			Meta:       map[string]any{"terminal_output": map[string]any{"terminal_id": "t1", "data": text}},
		}}
	}
	inProgress := acp.ToolCallStatusInProgress
	a := newOMPJobsAdapter(t)
	feedOMP(a, 1, ompBashLaunch(ompTestCall))
	require.Empty(t, feedOMPSession(a, "replaced", 1,
		ompLaunch(ompTestCall, "old", map[string]any{"command": "old"}), display("stale"),
		acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
			ToolCallId: ompTestCall, Status: &inProgress, Content: []acp.ToolCallContent{acp.ToolTerminalRef("t1")},
		}}).card)
	next := feedOMP(a, 1, display("next"))
	require.Len(t, next.card, 1)
	shell := next.card[0].NormalizedPayload.ShellExec()
	require.Equal(t, ompTestCommand, shell.Command)
	require.Equal(t, "next", shell.Output.Stdout)
}

// A job that aged to unknown while the reset was in flight published nothing
// the fence admits, so retirement reports it again.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.5
func TestOMPContextResetRepeatsAnUnknownJob(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, agent := newOMPPromptAdapter(t)
		startOMPJob(t, a, ompTestCall, "bg_1")
		agent.steps <- endOMPPrompt(acp.StopReasonCancelled)
		require.NoError(t, a.Prompt(t.Context(), "go", nil, 1))
		time.Sleep(ompJobGrace)
		requireOMPStates(t, agedOMPJobs(a), streams.RunStateUnknown)
		_, err := a.ResetSession(t.Context(), nil)
		require.NoError(t, err)
		requireOMPStates(t, collectOMP(a).jobs, streams.RunStateUnknown)
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestOMPSameSessionTransitionKeepsJobs(t *testing.T) {
	a := newOMPJobsAdapter(t)
	job := startOMPJob(t, a, ompTestCall, "bg_1")
	require.Empty(t, a.withNativeGenerationTransition(ompTestSession, nil))
	require.True(t, a.installNativeBindingBarrier(ompTestSession, false, false))
	require.Empty(t, collectOMP(a).jobs)
	settled := feedOMP(a, 2, ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_1", "completed", "", nil))
	requireOMPStates(t, settled.jobs, streams.RunStateCompleted)
	require.Equal(t, job.WorkID, settled.jobs[0].WorkID)
	require.Empty(t, settled.card)
}
