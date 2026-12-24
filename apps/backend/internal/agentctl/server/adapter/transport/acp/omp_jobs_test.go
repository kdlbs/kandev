package acp

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// Every OMP frame in this file is synthetic. The shapes follow
// docs/plans/omp-background-work/protocol-evidence.md: OMP 19.0.0 observations
// (bg_1 job IDs), the OMP 19.8.11 source (job IDs named after the command), and
// OMP 19.8.11 frames recorded with a scripted model.

const (
	ompTestSession = "omp-session"
	ompTestCall    = "call-launch"
	ompTestCommand = "cd /repo\nmake e2e"
)

func newOMPJobsAdapter(t *testing.T) *Adapter {
	t.Helper()
	return newShellWatchTestAdapter(t, ompAgentID, true, ompTestSession, 1)
}

func ompLaunch(callID, title string, input map[string]any) acp.SessionUpdate {
	return acp.SessionUpdate{ToolCall: &acp.SessionUpdateToolCall{
		ToolCallId: acp.ToolCallId(callID), Title: title, Status: acp.ToolCallStatusPending, RawInput: input,
	}}
}

func ompBashLaunch(callID string) acp.SessionUpdate {
	launch := ompLaunch(callID, ompTestCommand, map[string]any{"command": ompTestCommand})
	launch.ToolCall.Kind = acp.ToolKindExecute
	return launch
}

func ompTaskLaunch(callID string, agents ...string) acp.SessionUpdate {
	tasks := make([]any, 0, len(agents))
	for _, agent := range agents {
		tasks = append(tasks, map[string]any{"agent": agent, "task": "do it"})
	}
	return ompLaunch(callID, "task", map[string]any{"tasks": tasks})
}

// ompJobFrame is one tool_call_update carrying `rawOutput.details.async`.
func ompJobFrame(
	callID string, status acp.ToolCallStatus, typ, jobID, state, text string, extra map[string]any,
) acp.SessionUpdate {
	details := map[string]any{"async": map[string]any{"state": state, "jobId": jobID, "type": typ}}
	for key, value := range extra {
		details[key] = value
	}
	return acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
		ToolCallId: acp.ToolCallId(callID), Status: &status,
		Content: []acp.ToolCallContent{acp.ToolContent(acp.TextBlock(text))},
		RawOutput: map[string]any{
			"content": []any{map[string]any{"type": "text", "text": text}},
			"details": details,
		},
	}}
}

func ompBashRunning(callID, jobID string) acp.SessionUpdate {
	return ompJobFrame(callID, acp.ToolCallStatusCompleted, "bash", jobID, "running", "Backgrounded as job "+jobID, nil)
}

type ompFrameResult struct {
	jobs []streams.WorkloadRunObservation
	card []AgentEvent
}

func feedOMP(a *Adapter, generation uint64, updates ...acp.SessionUpdate) ompFrameResult {
	return feedOMPSession(a, ompTestSession, generation, updates...)
}

func feedOMPSession(a *Adapter, sessionID string, generation uint64, updates ...acp.SessionUpdate) ompFrameResult {
	for _, update := range updates {
		a.handleACPUpdate(makeNotification(sessionID, update), generation)
	}
	return collectOMP(a)
}

func collectOMP(a *Adapter) ompFrameResult {
	events := drainEvents(a)
	result := ompFrameResult{jobs: backgroundObservations(events)}
	for _, event := range events {
		if event.Type == streams.EventTypeToolCall || event.Type == streams.EventTypeToolUpdate {
			result.card = append(result.card, event)
		}
	}
	return result
}

func requireOMPStates(t *testing.T, jobs []streams.WorkloadRunObservation, want ...streams.RunState) {
	t.Helper()
	got := make([]streams.RunState, 0, len(jobs))
	for _, job := range jobs {
		got = append(got, job.State)
	}
	require.Equal(t, append([]streams.RunState{}, want...), got)
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.1
// @covers AC-AGENTS-BACKGROUND-WORK-012.3
// @covers AC-AGENTS-BACKGROUND-WORK-012.4
// @covers AC-AGENTS-BACKGROUND-WORK-012.7
// @covers AC-AGENTS-BACKGROUND-WORK-012.8
func TestOMPBashJobLifecycle(t *testing.T) {
	a := newOMPJobsAdapter(t)

	started := feedOMP(a, 41, ompBashLaunch(ompTestCall), ompBashRunning(ompTestCall, "bg_1"))
	require.Len(t, started.card, 2, "the launch and its result are ordinary tool activity")
	require.Equal(t, toolStatusComplete, started.card[1].ToolStatus)
	requireOMPStates(t, started.jobs, streams.RunStateRunning)
	running := started.jobs[0]
	require.Equal(t, streams.WorkloadKindShell, running.Kind)
	require.Equal(t, ompTestCommand, running.Command)
	require.Equal(t, "cd /repo", running.Title)
	require.Equal(t, ompTestCall, running.SourceCallID)
	require.NotEmpty(t, running.WorkID)
	require.Equal(t, running.WorkID, running.RunID)
	require.Equal(t, streams.WorkloadCapabilities{Discovery: "events_only", Output: "snapshot"}, running.Capabilities)

	progress := feedOMP(a, 41,
		ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "bash", "bg_1", "running", "half way", nil))
	require.Empty(t, progress.card, "progress must not reopen the finished card")
	require.Empty(t, progress.jobs)

	settled := feedOMP(a, 42,
		ompJobFrame(ompTestCall, acp.ToolCallStatusFailed, "bash", "bg_1", "failed", "boom\n[exit code 3]",
			map[string]any{"exitCode": float64(3)}))
	require.Empty(t, settled.card)
	requireOMPStates(t, settled.jobs, streams.RunStateFailed)
	failed := settled.jobs[0]
	require.Equal(t, running.WorkID, failed.WorkID)
	require.Equal(t, ompTestCommand, failed.Command)
	require.Equal(t, "boom\n[exit code 3]", failed.Output)
	require.NotNil(t, failed.ExitCode)
	require.Equal(t, 3, *failed.ExitCode)
	require.NotNil(t, failed.FinishedAt)
	require.False(t, failed.FinishedAt.Before(*failed.StartedAt))

	late := feedOMP(a, 42,
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_1", "completed", "other", nil),
		ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "bash", "bg_1", "running", "again", nil))
	require.Empty(t, late.card)
	require.Empty(t, late.jobs, "a settled job never changes")
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.1
func TestOMPJobObservationKeepsItsLaunchPrompt(t *testing.T) {
	a := newOMPJobsAdapter(t)
	a.handleACPUpdate(makeNotification(ompTestSession, ompBashLaunch(ompTestCall)), 41)
	a.handleACPUpdate(makeNotification(ompTestSession, ompBashRunning(ompTestCall, "bg_1")), 41)
	a.handleACPUpdate(makeNotification(ompTestSession,
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_1", "completed", "ok", nil)), 42)
	var generations []uint64
	for _, event := range drainEvents(a) {
		if event.Type == streams.EventTypeBackgroundWorkUpdated {
			generations = append(generations, event.PromptGeneration)
		}
	}
	require.Equal(t, []uint64{41, 41}, generations)
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.4
func TestOMPJobOutcomes(t *testing.T) {
	for state, want := range map[string]streams.RunState{
		"completed": streams.RunStateCompleted,
		"failed":    streams.RunStateFailed,
		"cancelled": streams.RunStateInterrupted,
	} {
		t.Run(state, func(t *testing.T) {
			a := newOMPJobsAdapter(t)
			result := feedOMP(a, 1, ompBashLaunch(ompTestCall), ompBashRunning(ompTestCall, "bg_1"),
				ompJobFrame(ompTestCall, acp.ToolCallStatusFailed, "bash", "bg_1", state, "text", nil))
			requireOMPStates(t, result.jobs, streams.RunStateRunning, want)
			require.Nil(t, result.jobs[1].ExitCode, "a missing exit code stays unavailable")
		})
	}
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.8
func TestOMPEvalJobTitle(t *testing.T) {
	for name, test := range map[string]struct {
		input map[string]any
		want  string
	}{
		"cell title":              {map[string]any{"title": "Load data", "language": "py", "code": "import os"}, "Load data"},
		"language and first line": {map[string]any{"language": "py", "code": "\nimport os\nprint(1)"}, "py: import os"},
		"code only":               {map[string]any{"code": "import os\nprint(1)"}, "import os"},
	} {
		t.Run(name, func(t *testing.T) {
			a := newOMPJobsAdapter(t)
			result := feedOMP(a, 1, ompLaunch(ompTestCall, "tool title", test.input),
				ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "eval", "bg_1", "running", "", nil),
				ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "eval", "bg_1", "completed", "42",
					map[string]any{"exitCode": float64(2), "cells": []any{map[string]any{"exitCode": float64(2)}}}))
			requireOMPStates(t, result.jobs, streams.RunStateRunning, streams.RunStateCompleted)
			require.Equal(t, streams.WorkloadKindShell, result.jobs[0].Kind)
			require.Equal(t, test.want, result.jobs[0].Title)
			require.Empty(t, result.jobs[0].Command)
			require.Equal(t, "42", result.jobs[1].Output)
			require.Nil(t, result.jobs[1].ExitCode, "an exit code belongs to one cell, not to the job")
		})
	}
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.2
func TestOMPTaskCallIsOneSubagentWorkload(t *testing.T) {
	a := newOMPJobsAdapter(t)
	// The provisional ID changes to the registered one, and two children share the call.
	result := feedOMP(a, 1, ompTaskLaunch(ompTestCall, "explore", "explore"),
		ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Explore", "running", "Spawning", nil),
		ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Explore-2", "running", "Spawned 2 agents", nil),
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Explore-2", "running", "2 agents", nil),
		ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Explore-2", "running", "one done", nil),
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Explore-2", "completed", "Background task complete.",
			map[string]any{"exitCode": float64(1)}))
	requireOMPStates(t, result.jobs, streams.RunStateRunning, streams.RunStateCompleted)
	require.Equal(t, streams.WorkloadKindSubagent, result.jobs[0].Kind)
	require.Equal(t, "explore", result.jobs[0].Title)
	require.Equal(t, streams.InspectionOnlyWorkloadCapabilities(), result.jobs[0].Capabilities)
	require.Empty(t, result.jobs[1].Output, "a task frame carries a status line, not the child's result")
	require.Nil(t, result.jobs[1].ExitCode, "several children have no single exit code")
	require.Len(t, result.card, 4, "launch, two progress frames before the result, and the result")

	// OMP 19.8.11 reuses the call for a later turn of a spawned agent.
	wake := feedOMP(a, 2,
		ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Explore-2-turn-2", "running", "working", nil),
		ompJobFrame(ompTestCall, acp.ToolCallStatusFailed, "task", "Explore-2-turn-2", "failed", "failed", nil))
	require.Empty(t, wake.jobs)
	require.Empty(t, wake.card)
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.4
func TestOMPTerminalBeforeLaunchResult(t *testing.T) {
	for name, launchJob := range map[string]string{"same job": "make-e2e", "other job ID": "make"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := newOMPJobsAdapter(t)
				early := feedOMP(a, 1, ompBashLaunch(ompTestCall),
					ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "make-e2e", "completed", "done",
						map[string]any{"exitCode": float64(17)}))
				require.Empty(t, early.jobs, "a result alone is not a launch")
				require.Len(t, early.card, 2)
				observed := time.Now()
				time.Sleep(time.Minute)

				duplicate := feedOMP(a, 1,
					ompJobFrame(ompTestCall, acp.ToolCallStatusFailed, "bash", "make-e2e", "failed", "later", nil))
				require.Empty(t, duplicate.jobs)
				require.Empty(t, duplicate.card)

				bound := feedOMP(a, 1,
					ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", launchJob, "running", "Backgrounded", nil))
				require.Empty(t, bound.card, "the card already closed")
				requireOMPStates(t, bound.jobs, streams.RunStateCompleted)
				require.Equal(t, 17, *bound.jobs[0].ExitCode, "the first result wins")
				require.True(t, bound.jobs[0].FinishedAt.Equal(observed),
					"finish time is when the result was observed, not when its launch arrived")
				require.False(t, bound.jobs[0].StartedAt.After(*bound.jobs[0].FinishedAt))
			})
		})
	}
}

func ompInlineResult(text string) map[string]any {
	return map[string]any{"results": []any{map[string]any{"id": "Inline", "output": text}}}
}

// These cases check the tool event. The task card does not show a successful
// inline result.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.2
// @covers AC-AGENTS-BACKGROUND-WORK-012.3
func TestOMPMixedTaskEventCarriesInlineResultOnce(t *testing.T) {
	const inline = "inline child result"
	launch := ompTaskLaunch(ompTestCall, "detached", "blocking")
	running := ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Detached", "running", "Running inline", nil)
	requireInlineEvent := func(t *testing.T, events []AgentEvent) {
		t.Helper()
		require.Len(t, events, 1)
		require.Len(t, events[0].ToolCallContents, 1)
		require.Equal(t, inline, events[0].ToolCallContents[0].Content.Text)
	}

	t.Run("detached child finishes first", func(t *testing.T) {
		a := newOMPJobsAdapter(t)
		// Unrelated results that never get a launch must not displace this call's evidence.
		for _, other := range []string{"other-1", "other-2", "other-3"} {
			feedOMP(a, 1, ompTaskLaunch(other, "x"),
				ompJobFrame(other, acp.ToolCallStatusFailed, "task", other, "failed", "not scheduled", nil))
		}
		first := feedOMP(a, 1, launch, running,
			ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "completed", "Background task complete.", nil))
		requireOMPStates(t, first.jobs, streams.RunStateRunning, streams.RunStateCompleted)
		require.Empty(t, feedOMP(a, 1,
			ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "completed", "Running inline", nil)).card)
		result := ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "completed", inline, ompInlineResult(inline))
		returned := feedOMP(a, 1, result)
		requireInlineEvent(t, returned.card)
		require.Empty(t, returned.jobs)
		require.Empty(t, feedOMP(a, 1, result).card, "the inline result is sent once")
	})

	t.Run("inline child finishes first", func(t *testing.T) {
		a := newOMPJobsAdapter(t)
		feedOMP(a, 1, launch, running)
		requireInlineEvent(t, feedOMP(a, 1,
			ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "running", inline, ompInlineResult(inline))).card)
		done := feedOMP(a, 1,
			ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "completed", "Background task complete.", ompInlineResult(inline)))
		require.Empty(t, done.card, "the job's status line must not follow the inline result")
		requireOMPStates(t, done.jobs, streams.RunStateCompleted)
	})

	t.Run("one update carries the job's end and the inline result", func(t *testing.T) {
		a := newOMPJobsAdapter(t)
		feedOMP(a, 1, launch, running)
		combined := ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "completed", inline, ompInlineResult(inline))
		returned := feedOMP(a, 1, combined)
		requireInlineEvent(t, returned.card)
		requireOMPStates(t, returned.jobs, streams.RunStateCompleted)
		require.Empty(t, feedOMP(a, 1, combined).card, "the inline result is sent once")

		failure := ompJobFrame(ompTestCall, acp.ToolCallStatusFailed, "task", "Detached", "completed", "one child failed", ompInlineResult(inline))
		failure.ToolCallUpdate.RawOutput.(map[string]any)["isError"] = true
		failed := feedOMP(a, 1, failure)
		require.Len(t, failed.card, 1, "the call can still fail after a job update carried its results")
		require.Equal(t, toolStatusError, failed.card[0].ToolStatus)
		require.Equal(t, "one child failed", failed.card[0].NormalizedPayload.SubagentTask().ResultText)
	})

	t.Run("the job ends just before the call returns", func(t *testing.T) {
		a := newOMPJobsAdapter(t)
		// The job's update already lists the results, but its text is a status line.
		// The call's return was prepared earlier, so it still says running.
		status := ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "completed",
			"Background task Detached complete.", ompInlineResult(inline))
		first := feedOMP(a, 1, launch, running, status)
		requireOMPStates(t, first.jobs, streams.RunStateRunning, streams.RunStateCompleted)
		result := ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "running", inline, ompInlineResult(inline))
		returned := feedOMP(a, 1, result)
		requireInlineEvent(t, returned.card)
		require.Empty(t, returned.jobs)
		require.Empty(t, feedOMP(a, 1, result, status).card, "the inline result is sent once")
	})

	t.Run("no child was scheduled", func(t *testing.T) {
		a := newOMPJobsAdapter(t)
		feedOMP(a, 1, launch,
			ompJobFrame(ompTestCall, acp.ToolCallStatusFailed, "task", "Detached", "failed", "Running inline", nil))
		returned := feedOMP(a, 1,
			ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "failed", inline, ompInlineResult(inline)))
		requireInlineEvent(t, returned.card)
		require.Empty(t, returned.jobs, "nothing ran in the background")
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.3
func TestOMPOnlyTheCallsOwnFailureReachesAClosedCard(t *testing.T) {
	failed := acp.ToolCallStatusFailed
	closeCard := func(t *testing.T, state string) *Adapter {
		t.Helper()
		a := newOMPJobsAdapter(t)
		status := acp.ToolCallStatusCompleted
		if state != "completed" {
			status = failed
		}
		feedOMP(a, 1, ompTaskLaunch(ompTestCall, "detached", "blocking"),
			ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Detached", "running", "Running inline", nil),
			ompJobFrame(ompTestCall, status, "task", "Detached", state, "Background task done", nil))
		return a
	}
	callError := func(state string) acp.SessionUpdate {
		update := ompJobFrame(ompTestCall, failed, "task", "Detached", state, "isolation setup failed", nil)
		update.ToolCallUpdate.RawOutput.(map[string]any)["isError"] = true
		return update
	}

	for _, state := range []string{"completed", "failed", "running"} {
		t.Run("call error with job "+state, func(t *testing.T) {
			a := closeCard(t, "completed")
			returned := feedOMP(a, 1, callError(state))
			require.Len(t, returned.card, 1)
			require.Equal(t, toolStatusError, returned.card[0].ToolStatus)
			require.Equal(t, "isolation setup failed", returned.card[0].NormalizedPayload.SubagentTask().ResultText)
			require.Empty(t, returned.jobs, "the job keeps its own outcome")

			require.Empty(t, feedOMP(a, 1, callError(state),
				ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Woken", "running", "Resumed", ompInlineResult("x")),
				ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Woken", "completed", "Done", ompInlineResult("x")),
			).card, "later job reports leave the failed card alone")
		})
	}
	t.Run("failure without details", func(t *testing.T) {
		a := closeCard(t, "completed")
		returned := feedOMP(a, 1,
			acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: ompTestCall, Status: &failed}})
		require.Len(t, returned.card, 1)
		require.Equal(t, toolStatusError, returned.card[0].ToolStatus)
		require.Empty(t, returned.jobs)
	})
	t.Run("repeated job failure", func(t *testing.T) {
		a := closeCard(t, "failed")
		require.Empty(t, feedOMP(a, 1,
			ompJobFrame(ompTestCall, failed, "task", "Detached", "failed", "Background task done", ompInlineResult("x"))).card)
	})
	t.Run("woken child with inline results", func(t *testing.T) {
		a := closeCard(t, "completed")
		require.Empty(t, feedOMP(a, 1,
			ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Woken", "running", "Resumed", ompInlineResult("x"))).card)
	})
	t.Run("inline child fails first", func(t *testing.T) {
		a := newOMPJobsAdapter(t)
		first := feedOMP(a, 1, ompTaskLaunch(ompTestCall, "detached", "blocking"),
			ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Detached", "running", "Running inline", nil), callError("running"))
		card := first.card[len(first.card)-1]
		require.Equal(t, toolStatusError, card.ToolStatus)
		require.Equal(t, "isolation setup failed", card.NormalizedPayload.SubagentTask().ResultText)
		done := feedOMP(a, 1, ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Detached", "completed", "Done", nil))
		require.Empty(t, done.card)
		requireOMPStates(t, done.jobs, streams.RunStateCompleted)
	})
	t.Run("reused call", func(t *testing.T) {
		a := closeCard(t, "completed")
		returned := feedOMP(a, 2, ompTaskLaunch(ompTestCall, "detached", "blocking"), callError("completed"))
		require.Len(t, returned.card, 2)
		require.Equal(t, toolStatusError, returned.card[1].ToolStatus)
		require.Empty(t, returned.jobs)
	})
}

func ompNamedLaunch(name, callID string, kind acp.ToolKind, input map[string]any) acp.SessionUpdate {
	launch := ompLaunch(callID, name, input)
	launch.ToolCall.Name, launch.ToolCall.Kind = &name, kind
	return launch
}

// Only the names bash, eval, and task can start a job. Other launches must not
// accumulate for the life of the session.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.1
func TestOMPOnlyJobToolsAreTracked(t *testing.T) {
	t.Run("other tools leave no entry", func(t *testing.T) {
		a := newOMPJobsAdapter(t)
		for name, kind := range map[string]acp.ToolKind{
			"read": acp.ToolKindRead, "edit": acp.ToolKindEdit, "grep": acp.ToolKindSearch,
			"write": acp.ToolKindExecute, "mcp__docs_search": acp.ToolKindOther,
		} {
			done := acp.ToolCallStatusCompleted
			result := feedOMP(a, 1, ompNamedLaunch(name, name, kind, map[string]any{"path": "README.md"}),
				acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: acp.ToolCallId(name), Status: &done}})
			require.Len(t, result.card, 2, "the card of %s is unchanged", name)
		}
		require.Empty(t, a.ompCalls)
	})
	t.Run("job tools and unnamed launches start jobs", func(t *testing.T) {
		for name, launch := range map[string]acp.SessionUpdate{
			"bash": ompNamedLaunch("bash", ompTestCall, acp.ToolKindExecute, map[string]any{"command": ompTestCommand}),
			"eval": ompNamedLaunch("eval", ompTestCall, acp.ToolKindExecute, map[string]any{"code": "1"}),
			"task": ompNamedLaunch("task", ompTestCall, acp.ToolKindOther, nil),
			"":     ompNamedLaunch("", ompTestCall, "", map[string]any{"command": ompTestCommand}),
			"none": ompBashLaunch(ompTestCall),
		} {
			kind := name
			if name == "" || name == "none" {
				kind = "bash"
			}
			a := newOMPJobsAdapter(t)
			result := feedOMP(a, 1, launch,
				ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, kind, "bg_1", "running", "", nil))
			requireOMPStates(t, result.jobs, streams.RunStateRunning)
		}
	})
	t.Run("another tool reusing a job's call ID keeps its own card", func(t *testing.T) {
		done := acp.ToolCallStatusCompleted
		for name, late := range map[string][]acp.SessionUpdate{
			"first result": {
				ompJobFrame(ompTestCall, done, "task", "scout", "completed", "first job", nil)},
			"first result with inline results": {
				ompJobFrame(ompTestCall, done, "task", "scout", "completed", "first job", ompInlineResult("x"))},
			"woken child": {
				ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "scout-turn-2", "running", "Resumed", nil),
				ompJobFrame(ompTestCall, acp.ToolCallStatusFailed, "task", "scout-turn-2", "failed", "Child failed", nil)},
		} {
			t.Run(name, func(t *testing.T) {
				a := newOMPJobsAdapter(t)
				requireOMPStates(t, feedOMP(a, 1, ompTaskLaunch(ompTestCall, "scout"),
					ompJobFrame(ompTestCall, done, "task", "scout", "running", "Spawned", nil)).jobs, streams.RunStateRunning)
				feedOMP(a, 2, ompNamedLaunch("read", ompTestCall, acp.ToolKindRead, map[string]any{"path": "README.md"}))
				reports := feedOMP(a, 2, late...)
				require.Empty(t, reports.card, "a report of the earlier job must not change the new card")
				require.Empty(t, reports.jobs)
				returned := feedOMP(a, 2, acp.SessionUpdate{
					ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: ompTestCall, Status: &done}})
				require.Len(t, returned.card, 1)
				require.Equal(t, toolStatusComplete, returned.card[0].ToolStatus)
				require.Empty(t, feedOMP(a, 2, late...).card, "nor reopen it")
			})
		}
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.1
// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestOMPJobRequiresALiveLaunch(t *testing.T) {
	t.Run("history replay", func(t *testing.T) {
		a := newOMPJobsAdapter(t)
		a.isLoadingSession, a.loadingSessionID = true, ompTestSession
		replayed := feedOMP(a, 0, ompBashLaunch(ompTestCall), ompBashRunning(ompTestCall, "bg_1"))
		require.Empty(t, replayed.jobs)
		a.isLoadingSession, a.loadingSessionID = false, ""
		live := feedOMP(a, 1, ompBashRunning(ompTestCall, "bg_1"),
			ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_1", "completed", "", nil))
		require.Empty(t, live.jobs)
	})
	t.Run("invalid evidence", func(t *testing.T) {
		for _, frame := range []acp.SessionUpdate{
			ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "", "running", "", nil),
			ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "other", "bg_1", "running", "", nil),
			ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_1", "queued", "", nil),
		} {
			a := newOMPJobsAdapter(t)
			result := feedOMP(a, 1, ompBashLaunch(ompTestCall), frame)
			require.Empty(t, result.jobs)
			require.Len(t, result.card, 2)
		}
	})
	t.Run("other agent or feature off", func(t *testing.T) {
		for _, a := range []*Adapter{
			newShellWatchTestAdapter(t, claudeAgentID, true, ompTestSession, 1),
			newShellWatchTestAdapter(t, ompAgentID, false, ompTestSession, 1),
		} {
			require.Empty(t, feedOMP(a, 1, ompBashLaunch(ompTestCall), ompBashRunning(ompTestCall, "bg_1")).jobs)
		}
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.7
func TestOMPJobOutputKeepsTheTailWithinItsLimit(t *testing.T) {
	a := newOMPJobsAdapter(t)
	text := strings.Repeat("é", ompOutputLimit) + "end"
	result := feedOMP(a, 1, ompBashLaunch(ompTestCall), ompBashRunning(ompTestCall, "bg_1"),
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_1", "completed", text, nil))
	output := result.jobs[1].Output
	require.LessOrEqual(t, len(output), ompOutputLimit)
	require.True(t, strings.HasPrefix(output, "é"))
	require.True(t, strings.HasSuffix(output, "end"))
	require.True(t, result.jobs[1].OutputTruncated)
}

// ompPromptAgent answers each prompt with the next scripted step.
type ompPromptAgent struct {
	sessionRequestCaptureAgent
	steps chan func(context.Context) (acp.PromptResponse, error)
}

func (a *ompPromptAgent) Prompt(ctx context.Context, _ acp.PromptRequest) (acp.PromptResponse, error) {
	return (<-a.steps)(ctx)
}

func newOMPPromptAdapter(t *testing.T) (*Adapter, *ompPromptAgent) {
	t.Helper()
	agent := &ompPromptAgent{steps: make(chan func(context.Context) (acp.PromptResponse, error), 1)}
	a := connectTestAgent(t, ompAgentID, agent)
	a.backgroundWorkEnabled = true
	initializeTestAgent(t, a)
	_, err := a.NewSession(t.Context(), nil)
	require.NoError(t, err)
	drainEvents(a)
	return a, agent
}

func endOMPPrompt(reason acp.StopReason) func(context.Context) (acp.PromptResponse, error) {
	return func(context.Context) (acp.PromptResponse, error) {
		return acp.PromptResponse{StopReason: reason}, nil
	}
}

func startOMPJob(t *testing.T, a *Adapter, callID, jobID string) streams.WorkloadRunObservation {
	t.Helper()
	started := feedOMPSession(a, a.GetSessionID(), 1, ompBashLaunch(callID), ompBashRunning(callID, jobID))
	requireOMPStates(t, started.jobs, streams.RunStateRunning)
	return started.jobs[0]
}

// agedOMPJobs lets every timer due now finish before collecting its reports.
func agedOMPJobs(a *Adapter) []streams.WorkloadRunObservation {
	synctest.Wait()
	return collectOMP(a).jobs
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.4
// @covers AC-AGENTS-BACKGROUND-WORK-012.5
func TestOMPJobBecomesUnknownAfterItsPromptEnds(t *testing.T) {
	for _, reason := range []acp.StopReason{acp.StopReasonEndTurn, acp.StopReasonCancelled} {
		t.Run(string(reason), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a, agent := newOMPPromptAdapter(t)
				job := startOMPJob(t, a, ompTestCall, "bg_1")
				agent.steps <- endOMPPrompt(reason)
				require.NoError(t, a.Prompt(t.Context(), "go", nil, 1))
				require.Empty(t, agedOMPJobs(a), "the end of a prompt does not end its jobs")

				time.Sleep(ompJobGrace - time.Second)
				require.Empty(t, agedOMPJobs(a))
				time.Sleep(time.Second)
				aged := agedOMPJobs(a)
				requireOMPStates(t, aged, streams.RunStateUnknown)
				require.Equal(t, job.WorkID, aged[0].WorkID)
				require.Nil(t, aged[0].FinishedAt)

				revived := feedOMPSession(a, a.GetSessionID(), 2,
					ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "bash", "bg_1", "running", "", nil),
					ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_1", "completed", "done", nil))
				requireOMPStates(t, revived.jobs, streams.RunStateRunning, streams.RunStateCompleted)
				require.Equal(t, job.WorkID, revived.jobs[1].WorkID)

				time.Sleep(2 * ompJobGrace)
				require.Empty(t, agedOMPJobs(a), "a settled job does not age")
			})
		})
	}
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.5
func TestOMPJobStaysRunningWhileAPromptIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, agent := newOMPPromptAdapter(t)
		startOMPJob(t, a, ompTestCall, "bg_1")
		agent.steps <- endOMPPrompt(acp.StopReasonCancelled)
		require.NoError(t, a.Prompt(t.Context(), "first", nil, 1))
		time.Sleep(ompJobGrace / 2)

		release := make(chan struct{})
		agent.steps <- func(context.Context) (acp.PromptResponse, error) {
			<-release
			return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
		}
		done := make(chan error, 1)
		go func() { done <- a.Prompt(context.Background(), "second", nil, 2) }()
		time.Sleep(10 * ompJobGrace)
		require.Empty(t, agedOMPJobs(a), "OMP keeps the prompt open for as long as its jobs run")

		close(release)
		require.NoError(t, <-done)
		time.Sleep(ompJobGrace)
		requireOMPStates(t, agedOMPJobs(a), streams.RunStateUnknown)
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.5
func TestOMPNextPromptEndsTheGracePeriodAsSoonAsItOwnsTheTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, agent := newOMPPromptAdapter(t)
		startOMPJob(t, a, ompTestCall, "bg_1")
		agent.steps <- endOMPPrompt(acp.StopReasonCancelled)
		require.NoError(t, a.Prompt(t.Context(), "first", nil, 1))
		time.Sleep(ompJobGrace - time.Second)

		_, next := newPromptTurnState(t.Context(), 2, false)
		require.NoError(t, a.acquirePromptTurn(t.Context(), next, true))
		time.Sleep(ompJobGrace)
		require.Empty(t, agedOMPJobs(a))

		a.finishPromptTurn(next)
		a.expireOMPGrace()
		time.Sleep(ompJobGrace - time.Second)
		require.Empty(t, agedOMPJobs(a), "the end of a prompt grants a full grace period")
		time.Sleep(time.Second)
		requireOMPStates(t, agedOMPJobs(a), streams.RunStateUnknown)
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.5
func TestOMPGracePeriodStartsWhenAPromptLosesItsTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, agent := newOMPPromptAdapter(t)
		startOMPJob(t, a, ompTestCall, "bg_1")
		release := make(chan struct{})
		agent.steps <- func(context.Context) (acp.PromptResponse, error) {
			<-release
			return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
		}
		done := make(chan error, 1)
		go func() { done <- a.Prompt(context.Background(), "replaced", nil, 1) }()
		synctest.Wait()

		// Restoring the same session takes the turn from a prompt that is still open.
		a.invalidatePromptTurnOwnership(a.currentPromptTurn())
		time.Sleep(ompJobGrace - time.Second)
		close(release)
		require.NoError(t, <-done)
		require.Empty(t, agedOMPJobs(a))
		time.Sleep(time.Second)
		requireOMPStates(t, agedOMPJobs(a), streams.RunStateUnknown)
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.5
func TestOMPJobEvidenceAfterAnAbandonedPromptAges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, agent := newOMPPromptAdapter(t)
		startOMPJob(t, a, ompTestCall, "bg_1")
		release := make(chan struct{})
		defer close(release)
		agent.steps <- func(context.Context) (acp.PromptResponse, error) {
			<-release
			return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
		}
		done := make(chan error, 1)
		go func() { done <- a.Prompt(context.Background(), "hang", nil, 1) }()
		synctest.Wait()
		require.Error(t, a.Cancel(t.Context()), "the agent never answers the cancel")
		require.Error(t, <-done)
		time.Sleep(ompJobGrace)
		requireOMPStates(t, agedOMPJobs(a), streams.RunStateUnknown)

		progress := ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "bash", "bg_1", "running", "", nil)
		requireOMPStates(t, feedOMPSession(a, a.GetSessionID(), 0, progress).jobs, streams.RunStateRunning)
		time.Sleep(ompJobGrace / 2)
		require.Empty(t, feedOMPSession(a, a.GetSessionID(), 0, progress).jobs)
		a.expireOMPGrace()
		require.Empty(t, agedOMPJobs(a), "an expiry that fired before the evidence is out of date")
		time.Sleep(ompJobGrace / 2)
		require.Empty(t, agedOMPJobs(a), "fresh evidence restarts the grace period")
		time.Sleep(ompJobGrace / 2)
		requireOMPStates(t, agedOMPJobs(a), streams.RunStateUnknown)
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.1
// @covers AC-AGENTS-BACKGROUND-WORK-012.3
// @covers AC-AGENTS-BACKGROUND-WORK-012.4
func TestOMPPromotedBashWithDisplayUpdates(t *testing.T) {
	// OMP 19.8.11 starts the command in the foreground, streams its display in
	// _meta without rawOutput, and then promotes it.
	display := func(status *acp.ToolCallStatus) acp.SessionUpdate {
		return acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
			ToolCallId: ompTestCall, Status: status,
			Meta: map[string]any{"terminal_output": map[string]any{"terminal_id": "t1", "data": "line"}},
		}}
	}
	inProgress, failed := acp.ToolCallStatusInProgress, acp.ToolCallStatusFailed
	a := newOMPJobsAdapter(t)
	foreground := feedOMP(a, 1, ompBashLaunch(ompTestCall), display(&inProgress))
	require.Empty(t, foreground.jobs)
	promoted := feedOMP(a, 1, ompBashRunning(ompTestCall, "make-e2e"))
	requireOMPStates(t, promoted.jobs, streams.RunStateRunning)
	require.Equal(t, ompTestCommand, promoted.jobs[0].Command)

	closed := feedOMP(a, 1, display(&inProgress), display(nil), display(&failed),
		acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: ompTestCall, Status: &failed}})
	require.Empty(t, closed.card, "a display update must not reopen or fail the finished card")
	require.Empty(t, closed.jobs, "only a final job state settles the job")

	settled := feedOMP(a, 2,
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "make-e2e", "completed", "ok", nil))
	requireOMPStates(t, settled.jobs, streams.RunStateCompleted)
}

// OMP 19.8.11 repeats a terminal reference while a bash job runs, without
// rawOutput or _meta.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.3
func TestOMPTerminalReferenceUpdatesLeaveAFinishedCardAlone(t *testing.T) {
	inProgress := acp.ToolCallStatusInProgress
	reference := acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
		ToolCallId: ompTestCall, Status: &inProgress,
		Content: []acp.ToolCallContent{acp.ToolTerminalRef("t1")},
	}}
	a := newOMPJobsAdapter(t)
	require.Empty(t, feedOMP(a, 1, ompBashLaunch(ompTestCall), reference).jobs)
	requireOMPStates(t, feedOMP(a, 1, ompBashRunning(ompTestCall, "sh-1")).jobs, streams.RunStateRunning)
	a.handleACPUpdate(makeNotification(ompTestSession, reference), 1)
	require.Empty(t, drainEvents(a))
	settled := feedOMP(a, 1, ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "sh-1", "completed", "ok", nil))
	requireOMPStates(t, settled.jobs, streams.RunStateCompleted)
	require.Empty(t, settled.card)
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.2
func TestOMPEmptyInlineResultsAreNotAFailure(t *testing.T) {
	none := map[string]any{"results": []any{}}
	a := newOMPJobsAdapter(t)
	progress := feedOMP(a, 1, ompTaskLaunch(ompTestCall, "detached", "blocking"),
		ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Background", "running", "Running inline", none),
		ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Background", "running", "Running inline", none))
	requireOMPStates(t, progress.jobs, streams.RunStateRunning)
	for _, event := range progress.card {
		require.NotEqual(t, toolStatusError, event.ToolStatus)
	}
	returned := feedOMP(a, 1,
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Background", "running", "inline", ompInlineResult("inline")))
	require.Len(t, returned.card, 1)
	require.Equal(t, toolStatusComplete, returned.card[0].ToolStatus)
	done := feedOMP(a, 1,
		ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Background", "running", "Working", ompInlineResult("inline")),
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Background", "completed", "Done", ompInlineResult("inline")))
	require.Empty(t, done.card)
	requireOMPStates(t, done.jobs, streams.RunStateCompleted)
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.4
func TestOMPBareFailureOnAnOpenCardDoesNotSettleItsJob(t *testing.T) {
	a := newOMPJobsAdapter(t)
	started := feedOMP(a, 1, ompTaskLaunch(ompTestCall, "explore"),
		ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Explore", "running", "Spawning", nil))
	requireOMPStates(t, started.jobs, streams.RunStateRunning)
	failed := acp.ToolCallStatusFailed
	cancelled := feedOMP(a, 1,
		acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: ompTestCall, Status: &failed}})
	require.Len(t, cancelled.card, 1)
	require.Equal(t, toolStatusError, cancelled.card[0].ToolStatus)
	require.Empty(t, cancelled.jobs)
	settled := feedOMP(a, 2,
		ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "task", "Explore", "completed", "done", nil))
	requireOMPStates(t, settled.jobs, streams.RunStateCompleted)
	require.Empty(t, settled.card)
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.4
func TestOMPJobReportsProviderTruncation(t *testing.T) {
	for name, test := range map[string]struct {
		meta map[string]any
		want bool
	}{
		"window":       {map[string]any{"truncation": map[string]any{"direction": "tail", "truncatedBy": "lines"}}, true},
		"long lines":   {map[string]any{"limits": map[string]any{"columnTruncated": map[string]any{"maxColumn": float64(500)}}}, true},
		"summarized":   {map[string]any{"minimized": map[string]any{"filter": "go-test", "inputBytes": float64(900), "outputBytes": float64(90)}}, true},
		"reformatted":  {map[string]any{"minimized": map[string]any{"filter": "json", "inputBytes": float64(90), "outputBytes": float64(120)}}, false},
		"other limits": {map[string]any{"limits": map[string]any{"matchLimit": map[string]any{"reached": float64(1)}}}, false},
		"none":         {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			a := newOMPJobsAdapter(t)
			result := feedOMP(a, 1, ompBashLaunch(ompTestCall), ompBashRunning(ompTestCall, "make-e2e"),
				ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "make-e2e", "completed", "tail",
					map[string]any{"meta": test.meta}))
			require.Equal(t, "tail", result.jobs[1].Output)
			require.Equal(t, test.want, result.jobs[1].OutputTruncated)
		})
	}
	for name, test := range map[string]struct {
		details map[string]any
		want    bool
	}{
		"lost tail": {map[string]any{"outputIncomplete": true}, true},
		"spotlight cut": {map[string]any{"spotlight": map[string]any{
			"inChars": float64(5010), "outChars": float64(225)}}, true},
		"spotlight cut held out": {map[string]any{"spotlight": map[string]any{
			"inChars": float64(5010), "outChars": float64(225), "holdout": true}}, false},
		"spotlight kept": {map[string]any{"spotlight": map[string]any{
			"inChars": float64(5010), "outChars": float64(5010)}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			a := newOMPJobsAdapter(t)
			result := feedOMP(a, 1, ompBashLaunch(ompTestCall), ompBashRunning(ompTestCall, "make-e2e"),
				ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "make-e2e", "completed", "text", test.details))
			require.Equal(t, test.want, result.jobs[1].OutputTruncated)
		})
	}
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.1
func TestOMPOtherProcessDetailsAreNotJobs(t *testing.T) {
	completed := acp.ToolCallStatusCompleted
	for name, details := range map[string]map[string]any{
		"shell child":    {"backgroundJobs": []any{map[string]any{"id": "sleep-60"}}},
		"named service":  {"service": map[string]any{"name": "web"}},
		"foreground job": {"job": map[string]any{"id": "make-e2e"}},
	} {
		t.Run(name, func(t *testing.T) {
			a := newOMPJobsAdapter(t)
			result := feedOMP(a, 1, ompBashLaunch(ompTestCall), acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
				ToolCallId: ompTestCall, Status: &completed, RawOutput: map[string]any{"details": details},
			}})
			require.Empty(t, result.jobs)
			require.Len(t, result.card, 2)
		})
	}
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestOMPCloseReportsUnfinishedJobs(t *testing.T) {
	a := newOMPJobsAdapter(t)
	open := startOMPJob(t, a, ompTestCall, "make-e2e")
	startOMPJob(t, a, "call-done", "make-lint")
	feedOMP(a, 1, ompJobFrame("call-done", acp.ToolCallStatusCompleted, "bash", "make-lint", "completed", "", nil))
	require.NoError(t, a.Close())
	var reported []streams.WorkloadRunObservation
	for event := range a.updatesCh {
		if event.BackgroundWork != nil {
			reported = append(reported, *event.BackgroundWork)
		}
	}
	requireOMPStates(t, reported, streams.RunStateUnknown)
	require.Equal(t, open.WorkID, reported[0].WorkID)
}
