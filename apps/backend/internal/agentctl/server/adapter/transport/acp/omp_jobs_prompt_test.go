package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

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

// Restarting the provider would end the jobs that run inside its process.
//
// @covers AC-AGENTS-MCP-APPLY-001.6
func TestOMPUnsettledJobDefersProviderReplacement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, agent := newOMPPromptAdapter(t)
		require.NoError(t, a.ProviderMCPReplacementReady(t.Context()))
		startOMPJob(t, a, ompTestCall, "bg_1")
		agent.steps <- endOMPPrompt(acp.StopReasonEndTurn)
		require.NoError(t, a.Prompt(t.Context(), "go", nil, 1))
		require.Error(t, a.ProviderMCPReplacementReady(t.Context()), "running")

		time.Sleep(ompJobGrace)
		requireOMPStates(t, agedOMPJobs(a), streams.RunStateUnknown)
		require.Error(t, a.ProviderMCPReplacementReady(t.Context()), "unknown is not evidence that it stopped")

		feedOMPSession(a, a.GetSessionID(), 1,
			ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_1", "completed", "done", nil))
		require.NoError(t, a.ProviderMCPReplacementReady(t.Context()), "settled")
	})
}

// Work can run without a row of its own: a woken child of a settled task, or a
// job on a reused call ID.
//
// @covers AC-AGENTS-MCP-APPLY-001.6
func TestOMPWorkWithoutARowDefersProviderReplacement(t *testing.T) {
	bash, task := ompBashLaunch(ompTestCall), ompTaskLaunch(ompTestCall, "scout")
	completed := acp.ToolCallStatusCompleted
	foreground := acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: ompTestCall, Status: &completed}}
	returned := ompJobFrame(ompTestCall, completed, "task", "Scout", "running", "Spawned", nil)
	done := ompJobFrame(ompTestCall, completed, "task", "Scout", "completed", "Done", nil)
	wake := ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Scout-2", "running", "Running", nil)
	wakeDone := ompJobFrame(ompTestCall, completed, "task", "Scout-2", "completed", "Done", nil)
	// OMP states in each task report how long after the launch it was made.
	made := func(elapsed float64, status acp.ToolCallStatus, state string) acp.SessionUpdate {
		return ompJobFrame(ompTestCall, status, "task", "Scout", state, "Scout", map[string]any{"totalDurationMs": elapsed})
	}
	bashDone := ompJobFrame(ompTestCall, completed, "bash", "bg_1", "completed", "done", nil)
	bashProgress := ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "bash", "bg_1", "running", "", nil)
	wokenBeforeReturn := []acp.SessionUpdate{
		task, made(10, acp.ToolCallStatusInProgress, "running"), made(9000, completed, "completed"),
		made(10400, acp.ToolCallStatusInProgress, "running"), made(9800, completed, "completed"),
	}
	for name, test := range map[string]struct {
		updates []acp.SessionUpdate
		held    bool
	}{
		"woken child":                      {[]acp.SessionUpdate{task, returned, done, wake}, true},
		"woken child finished":             {[]acp.SessionUpdate{task, returned, done, wake, wakeDone}, false},
		"call returns after its job ended": {[]acp.SessionUpdate{task, done, returned}, false},
		"older return during a later run":  {wokenBeforeReturn, true},
		"older return, later run finished": {
			append(wokenBeforeReturn[:5:5], made(12000, completed, "completed")), false,
		},
		"finished task, older progress repeated": {[]acp.SessionUpdate{
			task, made(10, acp.ToolCallStatusInProgress, "running"), made(20, completed, "completed"),
			made(10, acp.ToolCallStatusInProgress, "running"),
		}, false},
		"finished bash job, progress repeated": {
			[]acp.SessionUpdate{bash, ompBashRunning(ompTestCall, "bg_1"), bashDone, bashProgress}, false,
		},
		"ID of a foreground call":                {[]acp.SessionUpdate{bash, foreground, task, returned}, true},
		"ID of a foreground call, job finished":  {[]acp.SessionUpdate{bash, foreground, task, returned, done}, false},
		"ID of a settled task":                   {[]acp.SessionUpdate{task, returned, done, task}, false},
		"ID of a settled task, one job finished": {[]acp.SessionUpdate{task, returned, done, task, returned, done}, true},
		"ID of a running job, one job finished":  {[]acp.SessionUpdate{bash, ompBashRunning(ompTestCall, "bg_1"), task, returned, done}, true},
	} {
		t.Run(name, func(t *testing.T) {
			a, agent := newOMPPromptAdapter(t)
			feedOMPSession(a, a.GetSessionID(), 1, test.updates...)
			agent.steps <- endOMPPrompt(acp.StopReasonCancelled)
			require.NoError(t, a.Prompt(t.Context(), "go", nil, 1))
			if !test.held {
				require.NoError(t, a.ProviderMCPReplacementReady(t.Context()))
				return
			}
			require.Error(t, a.ProviderMCPReplacementReady(t.Context()))
			_, err := a.ResetSession(t.Context(), nil)
			require.NoError(t, err)
			require.NoError(t, a.ProviderMCPReplacementReady(t.Context()), "a new session has no jobs")
		})
	}
}

// OMP takes a call off its open list when its job finishes, so a cancelled
// prompt sends no failure for it.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.2
// @covers AC-AGENTS-MCP-APPLY-001.6
func TestOMPCardWithoutAReturnClosesWithItsPrompt(t *testing.T) {
	const failure = "isolation setup failed"
	completed := acp.ToolCallStatusCompleted
	hang := make(chan struct{})
	defer close(hang)
	for name, answer := range map[string]func() (acp.PromptResponse, error){
		"cancelled": func() (acp.PromptResponse, error) {
			return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
		},
		"error": func() (acp.PromptResponse, error) {
			return acp.PromptResponse{}, acp.NewInternalError(nil)
		},
		"no answer": func() (acp.PromptResponse, error) {
			<-hang
			return acp.PromptResponse{}, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, agent := newOMPPromptAdapter(t)
			a.cancelJoinTimeout = 40 * time.Millisecond
			opened := make(chan struct{})
			agent.steps <- func(ctx context.Context) (acp.PromptResponse, error) {
				close(opened)
				if name != "error" {
					<-ctx.Done()
				}
				return answer()
			}
			feedOMPSession(a, a.GetSessionID(), 1, ompBashLaunch(ompTestCall),
				acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: ompTestCall, Status: &completed}},
				ompTaskLaunch(ompTestCall, "detached", "blocking"),
				ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Detached", "running", "Running inline", nil),
				ompJobFrame(ompTestCall, completed, "task", "Detached", "completed", "Done", nil))
			done := make(chan struct{})
			go func() {
				defer close(done)
				_ = a.Prompt(context.Background(), "go", nil, 1)
			}()
			<-opened
			if name != "error" {
				_ = a.Cancel(t.Context())
			}
			<-done
			card := collectOMP(a).card
			require.Len(t, card, 1)
			require.Equal(t, toolStatusCancelled, card[0].ToolStatus)
			require.NoError(t, a.ProviderMCPReplacementReady(t.Context()))

			late := ompJobFrame(ompTestCall, acp.ToolCallStatusFailed, "task", "Detached", "completed", failure, nil)
			late.ToolCallUpdate.RawOutput.(map[string]any)["isError"] = true
			card = feedOMPSession(a, a.GetSessionID(), 1, late).card
			require.Len(t, card, 1)
			require.Equal(t, toolStatusError, card[0].ToolStatus)
			require.Equal(t, failure, card[0].NormalizedPayload.SubagentTask().ResultText)
		})
	}
}

// Closing the cards of an abandoned prompt must not keep the next prompt waiting.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.3
func TestOMPAbandonedPromptIsReleasedWhileUpdatesAreStalled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, agent := newOMPPromptAdapter(t)
		hang, stalled := make(chan struct{}), make(chan struct{})
		defer close(hang)
		agent.steps <- func(context.Context) (acp.PromptResponse, error) {
			<-hang
			return acp.PromptResponse{}, nil
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = a.Prompt(context.Background(), "hang", nil, 1)
		}()
		synctest.Wait()
		a.enqueueACPUpdate(makeNotification(a.GetSessionID(), ompTaskLaunch("call-old", "scout")), 1)
		synctest.Wait()
		a.notifQueue <- notifWork{sync: make(chan struct{}), afterBarrier: func() { <-stalled }}
		require.Error(t, a.Cancel(t.Context()))
		time.Sleep(time.Second)
		synctest.Wait()
		select {
		case <-done:
		default:
			close(stalled)
			t.Fatal("the abandoned prompt still holds the turn")
		}

		a.enqueueACPUpdate(makeNotification(a.GetSessionID(), ompTaskLaunch("call-new", "scout")), 2)
		close(stalled)
		synctest.Wait()
		card := collectOMP(a).card
		require.Len(t, card, 3)
		require.Equal(t, "call-old", card[1].ToolCallID)
		require.Equal(t, toolStatusCancelled, card[1].ToolStatus)
		require.Equal(t, "call-new", card[2].ToolCallID, "a card of the next prompt stays open")
	})
}

// A result received before a cancel decides the card, not the cancel.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.2
func TestOMPCancelComesAfterAResultAlreadyReceived(t *testing.T) {
	const failure = "isolation setup failed"
	for _, title := range []string{"task", "Check the build"} {
		t.Run(title, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a, agent := newOMPPromptAdapter(t)
				agent.steps <- func(ctx context.Context) (acp.PromptResponse, error) {
					<-ctx.Done()
					return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
				}
				done := make(chan struct{})
				go func() {
					defer close(done)
					_ = a.Prompt(context.Background(), "go", nil, 1)
				}()
				synctest.Wait()
				launch := ompNamedLaunch("task", ompTestCall, acp.ToolKindOther, map[string]any{"tasks": []any{}})
				launch.ToolCall.Title = title
				feedOMPSession(a, a.GetSessionID(), 1, launch,
					ompJobFrame(ompTestCall, acp.ToolCallStatusInProgress, "task", "Detached", "running", "Running inline", nil))

				stalled := make(chan struct{})
				a.notifQueue <- notifWork{sync: make(chan struct{}), afterBarrier: func() { <-stalled }}
				failed := ompJobFrame(ompTestCall, acp.ToolCallStatusFailed, "task", "Detached", "running", failure, nil)
				failed.ToolCallUpdate.RawOutput.(map[string]any)["isError"] = true
				a.enqueueACPUpdate(makeNotification(a.GetSessionID(), failed), 1)
				go func() { _ = a.Cancel(context.Background()) }()
				synctest.Wait()
				close(stalled)
				<-done
				synctest.Wait()

				card := collectOMP(a).card
				require.Len(t, card, 1)
				require.Equal(t, toolStatusError, card[0].ToolStatus)
				output, err := json.Marshal(card[0].NormalizedPayload)
				require.NoError(t, err)
				require.Contains(t, string(output), failure)
			})
		})
	}
}

// The cleanup of a cancel can outlast the prompt that the user cancelled.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.3
func TestOMPCancelLeavesTheNextPromptAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, agent := newOMPPromptAdapter(t)
		a.cancelJoinTimeout = 40 * time.Millisecond
		stall := func() chan struct{} {
			release := make(chan struct{})
			a.notifQueue <- notifWork{sync: make(chan struct{}), afterBarrier: func() { <-release }}
			return release
		}
		prompt := func(generation uint64) chan error {
			done := make(chan error, 1)
			go func() { done <- a.Prompt(context.Background(), "go", nil, generation) }()
			synctest.Wait()
			return done
		}

		beforeEnd := stall()
		agent.steps <- endOMPPrompt(acp.StopReasonEndTurn)
		first := prompt(1)
		beforeCleanup := stall()
		cancelled := make(chan error, 1)
		go func() { cancelled <- a.Cancel(context.Background()) }()
		synctest.Wait()
		close(beforeEnd)
		require.NoError(t, <-first)

		answer := make(chan struct{})
		agent.steps <- func(context.Context) (acp.PromptResponse, error) {
			<-answer
			return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
		}
		second := prompt(2)
		close(beforeCleanup)
		time.Sleep(time.Second)
		close(answer)
		require.NoError(t, <-second)
		require.NoError(t, <-cancelled)
	})
}

// pausedContext holds its first user until it is released.
type pausedContext struct {
	context.Context
	once             sync.Once
	reached, release chan struct{}
}

func (c *pausedContext) Done() <-chan struct{} {
	c.once.Do(func() {
		close(c.reached)
		<-c.release
	})
	return c.Context.Done()
}

// A cancel can be delayed until the prompt or session it was meant for is gone.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.3
func TestOMPDelayedCancelLeavesLaterCardsOpen(t *testing.T) {
	for _, reset := range []bool{false, true} {
		t.Run(fmt.Sprintf("session replaced %t", reset), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a, agent := newOMPPromptAdapter(t)
				prompt := func(generation uint64) (answer chan struct{}, done chan error) {
					answer, done = make(chan struct{}), make(chan error, 1)
					agent.steps <- func(context.Context) (acp.PromptResponse, error) {
						<-answer
						return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
					}
					go func() { done <- a.Prompt(context.Background(), "go", nil, generation) }()
					synctest.Wait()
					return answer, done
				}
				var answer chan struct{}
				var first chan error
				if !reset {
					answer, first = prompt(1)
				}
				ctx := &pausedContext{Context: context.Background(), reached: make(chan struct{}), release: make(chan struct{})}
				cancelled := make(chan error, 1)
				go func() { cancelled <- a.Cancel(ctx) }()
				<-ctx.reached
				if reset {
					_, err := a.ResetSession(t.Context(), nil)
					require.NoError(t, err)
				} else {
					close(answer)
					require.NoError(t, <-first)
				}

				answer, second := prompt(2)
				a.enqueueACPUpdate(makeNotification(a.GetSessionID(), ompBashLaunch(ompTestCall)), 1)
				synctest.Wait()
				close(ctx.release)
				require.NoError(t, <-cancelled)
				a.enqueueACPUpdate(makeNotification(a.GetSessionID(), ompBashRunning(ompTestCall, "bg_1")), 1)
				synctest.Wait()
				card := collectOMP(a).card
				close(answer)
				require.NoError(t, <-second)
				require.Len(t, card, 2)
				require.Equal(t, toolStatusComplete, card[1].ToolStatus)
			})
		})
	}
}

// Resuming the same session takes the turn from a prompt but keeps its cards.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.3
func TestOMPCancelDuringAResumeClosesTheOpenCard(t *testing.T) {
	for _, successor := range []bool{false, true} {
		t.Run(fmt.Sprintf("next prompt open %t", successor), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a, agent := newOMPPromptAdapter(t)
				a.capabilities.SessionCapabilities.Resume = &acp.SessionResumeCapabilities{}
				hang := make(chan struct{})
				defer close(hang)
				wait := func(until chan struct{}) func(context.Context) (acp.PromptResponse, error) {
					return func(context.Context) (acp.PromptResponse, error) {
						<-until
						return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
					}
				}
				agent.steps <- wait(hang)
				go func() { _ = a.Prompt(context.Background(), "hang", nil, 1) }()
				synctest.Wait()
				feedOMPSession(a, a.GetSessionID(), 1, ompBashLaunch("call-old"))
				ctx := &pausedContext{Context: context.Background(), reached: make(chan struct{}), release: make(chan struct{})}
				cancelled := make(chan error, 1)
				go func() { cancelled <- a.Cancel(ctx) }()
				<-ctx.reached
				loaded := a.LoadSession(t.Context(), a.GetSessionID(), nil)

				answer, second := make(chan struct{}), make(chan error, 1)
				if successor {
					agent.steps <- wait(answer)
					go func() { second <- a.Prompt(context.Background(), "go", nil, 2) }()
					synctest.Wait()
					feedOMPSession(a, a.GetSessionID(), 2, ompBashLaunch("call-new"))
				}
				close(ctx.release)
				cancelErr := <-cancelled
				var later []AgentEvent
				if successor {
					later = feedOMPSession(a, a.GetSessionID(), 2, ompBashRunning("call-new", "bg_1")).card
					close(answer)
					require.NoError(t, <-second)
				}
				synctest.Wait()
				require.NoError(t, loaded)
				require.NoError(t, cancelErr)
				if successor {
					require.Len(t, later, 1)
					require.Equal(t, "call-new", later[0].ToolCallID)
					require.Equal(t, toolStatusComplete, later[0].ToolStatus)
				}
				card := collectOMP(a).card
				require.Len(t, card, 1)
				require.Equal(t, "call-old", card[0].ToolCallID)
				require.Equal(t, toolStatusCancelled, card[0].ToolStatus)
			})
		})
	}
}

// Giving up on a prompt that lost its turn makes the SDK cancel the session
// again, which would stop the prompt that is open by then.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.3
func TestOMPCancelDuringAResumeDoesNotStopTheNextPrompt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, agent := newOMPPromptAdapter(t)
		a.capabilities.SessionCapabilities.Resume = &acp.SessionResumeCapabilities{}
		hang, answer := make(chan struct{}), make(chan struct{})
		defer close(hang)
		peers := make(chan context.Context, 2)
		wait := func(until chan struct{}) func(context.Context) (acp.PromptResponse, error) {
			return func(ctx context.Context) (acp.PromptResponse, error) {
				peers <- ctx
				<-until
				return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
			}
		}
		agent.steps <- wait(hang)
		go func() { _ = a.Prompt(context.Background(), "hang", nil, 1) }()
		peer := <-peers
		ctx := &pausedContext{Context: context.Background(), reached: make(chan struct{}), release: make(chan struct{})}
		cancelled := make(chan error, 1)
		go func() { cancelled <- a.Cancel(ctx) }()
		<-ctx.reached
		loaded := a.LoadSession(t.Context(), a.GetSessionID(), nil)
		close(ctx.release)
		synctest.Wait()
		firstCancelled := peer.Err()

		agent.steps <- wait(answer)
		second := make(chan error, 1)
		go func() { second <- a.Prompt(context.Background(), "go", nil, 2) }()
		peer = <-peers
		time.Sleep(2 * promptCancelJoinTimeout)
		secondCancelled := peer.Err()
		close(answer)
		require.NoError(t, <-second)
		<-cancelled
		require.NoError(t, loaded)
		require.Error(t, firstCancelled)
		require.NoError(t, secondCancelled)
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.3
func TestOMPFailedPromptLeavesTheNextPromptsCardOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, agent := newOMPPromptAdapter(t)
		stalled, answer := make(chan struct{}), make(chan struct{})
		a.notifQueue <- notifWork{sync: make(chan struct{}), afterBarrier: func() { <-stalled }}
		agent.steps <- func(context.Context) (acp.PromptResponse, error) {
			return acp.PromptResponse{}, acp.NewInternalError(nil)
		}
		first, second := make(chan error, 1), make(chan error, 1)
		go func() { first <- a.Prompt(context.Background(), "fail", nil, 1) }()
		synctest.Wait()
		a.invalidatePromptTurnOwnership(a.currentPromptTurn())
		agent.steps <- func(context.Context) (acp.PromptResponse, error) {
			<-answer
			return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
		}
		go func() { second <- a.Prompt(context.Background(), "go", nil, 2) }()
		synctest.Wait()
		feedOMPSession(a, a.GetSessionID(), 2, ompBashLaunch(ompTestCall))
		close(stalled)
		require.Error(t, <-first)
		card := feedOMPSession(a, a.GetSessionID(), 2, ompBashRunning(ompTestCall, "bg_1")).card
		close(answer)
		require.NoError(t, <-second)
		require.Len(t, card, 1)
		require.Equal(t, toolStatusComplete, card[0].ToolStatus)
	})
}

// An abandoned prompt can end while an update that starts a job is still queued.
//
// @covers AC-AGENTS-MCP-APPLY-001.6
func TestOMPQueuedLaunchDefersProviderReplacement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, agent := newOMPPromptAdapter(t)
		hang, stalled := make(chan struct{}), make(chan struct{})
		defer close(hang)
		agent.steps <- func(context.Context) (acp.PromptResponse, error) {
			<-hang
			return acp.PromptResponse{}, nil
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = a.Prompt(context.Background(), "hang", nil, 1)
		}()
		synctest.Wait()
		feedOMPSession(a, a.GetSessionID(), 1, ompBashLaunch(ompTestCall))
		a.notifQueue <- notifWork{sync: make(chan struct{}), afterBarrier: func() { <-stalled }}
		a.enqueueACPUpdate(makeNotification(a.GetSessionID(), ompBashRunning(ompTestCall, "bg_1")), 1)
		require.Error(t, a.Cancel(t.Context()))
		<-done
		require.Error(t, a.ProviderMCPReplacementReady(t.Context()), "the launch is received but not processed")
		close(stalled)
		requireOMPStates(t, agedOMPJobs(a), streams.RunStateRunning)
		require.Error(t, a.ProviderMCPReplacementReady(t.Context()))
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.4
func TestOMPJobTimesAreWhenItsUpdatesWereReceived(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := newOMPPromptAdapter(t)
		release := make(chan struct{})
		a.notifQueue <- notifWork{sync: make(chan struct{}), afterBarrier: func() { <-release }}
		received := time.Now().UTC()
		enqueue := func(update acp.SessionUpdate) {
			a.enqueueACPUpdate(makeNotification(a.GetSessionID(), update), 1)
		}
		enqueue(ompBashLaunch(ompTestCall))
		time.Sleep(time.Second)
		enqueue(ompBashRunning(ompTestCall, "bg_1"))
		enqueue(ompJobFrame(ompTestCall, acp.ToolCallStatusCompleted, "bash", "bg_1", "completed", "done", nil))
		time.Sleep(5 * time.Second)
		close(release)

		jobs := agedOMPJobs(a)
		requireOMPStates(t, jobs, streams.RunStateRunning, streams.RunStateCompleted)
		require.Equal(t, received, *jobs[1].StartedAt)
		require.Equal(t, received.Add(time.Second), *jobs[1].FinishedAt)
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
