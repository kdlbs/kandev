package lifecycle

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

const handoverCancelWait = 5 * time.Second

func acknowledgeCancel(mock *mockAgentServer) {
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.cancel" {
			response, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{"success": true})
			return response
		}
		return mock.defaultHandler(msg)
	}
}

func promptActions(mock *mockAgentServer) []string {
	return slices.DeleteFunc(mock.getActionLog(), func(action string) bool {
		return action != "agent.prompt" && action != "agent.cancel"
	})
}

func receiveWithin[T any](t *testing.T, ch <-chan T, message string) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(handoverCancelWait):
		t.Fatal(message)
		panic("unreachable")
	}
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.1
// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.2
func TestPromptHandoverCancelBeforeDispatch(t *testing.T) {
	for name, dispatchOnly := range map[string]bool{"waiting": false, "dispatch only": true} {
		t.Run(name, func(t *testing.T) {
			sm, execution, repo, mock := initialDeliveryPersistenceFixture(t)
			acknowledgeCancel(mock)
			mgr, _ := newDetachTestManager(t, true)
			require.NoError(t, mgr.executionStore.Add(execution))
			execution.setMetadataValue(initialDeliverySubmissionIDMetadataKey, "stopped")

			reached := make(chan struct{})
			checkpointEnded := make(chan error, 1)
			sm.turnChangeAdmitted = func(ctx context.Context, _ *AgentExecution, _ uint64) error {
				close(reached)
				select {
				case <-ctx.Done():
				case <-time.After(handoverCancelWait):
				}
				checkpointEnded <- ctx.Err()
				return ctx.Err()
			}
			var rejected, failed int
			callbacks := sendPromptCallbacks{
				deliverySubmissionID: "stopped",
				onAdmissionRejected:  func(InitialPromptFailure) { rejected++ },
				onFailure:            func(InitialPromptFailure) { failed++ },
			}
			sent := make(chan error, 1)
			go func() {
				_, err := sm.sendPrompt(t.Context(), execution, "stop me", false, nil, dispatchOnly, callbacks, false)
				sent <- err
			}()
			receiveWithin(t, reached, "sender did not reach the checkpoint")

			started := time.Now()
			require.NoError(t, mgr.CancelAgent(t.Context(), execution.ID))
			require.Less(t, time.Since(started), time.Second)

			err := receiveWithin(t, sent, "sender did not return")
			require.ErrorIs(t, err, ErrPromptCancelledBeforeDispatch)
			require.ErrorAs(t, err, new(*agentctl.RequestNotSentError))
			require.ErrorIs(t, <-checkpointEnded, context.Canceled)
			require.Empty(t, promptActions(mock))
			require.Equal(t, 1, rejected, "the owner learns that admission was withdrawn")
			require.Zero(t, failed, "a user stop is not an agent failure")

			require.Equal(t, v1.AgentStatusReady, execution.Status)
			require.Equal(t, execution.promptGeneration, execution.promptCompletionGeneration)
			require.Empty(t, execution.deliverySubmissionIDSnapshot())
			stored, err := repo.GetAgentDeliverySubmission(t.Context(), "prompt:stopped")
			require.NoError(t, err)
			require.Equal(t, models.DeliverySubmissionFailed, stored.State)

			sm.turnChangeAdmitted = nil
			_, err = sm.sendPrompt(t.Context(), execution, "next", false, nil, true, sendPromptCallbacks{}, false)
			require.NoError(t, err)
			require.Equal(t, []string{"agent.prompt"}, promptActions(mock))
		})
	}
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.3
func TestPromptHandoverCancelAfterDispatchClaim(t *testing.T) {
	sm, execution, _, mock := initialDeliveryPersistenceFixture(t)
	mgr, _ := newDetachTestManager(t, true)
	require.NoError(t, mgr.executionStore.Add(execution))
	previousWait := cancelWaitTimeout
	cancelWaitTimeout = 50 * time.Millisecond
	t.Cleanup(func() { cancelWaitTimeout = previousWait })

	// The mock keeps reading while it withholds the prompt reply, so an early
	// cancel would be recorded. A later probe frame releases that reply.
	received := make(chan struct{})
	var held ws.Message
	mock.handler = func(msg ws.Message) *ws.Message {
		switch msg.Action {
		case "agent.prompt":
			held = msg
			close(received)
			return nil
		case "agent.stderr":
			return mock.defaultHandler(held)
		case "agent.cancel":
			response, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{"success": true})
			return response
		}
		return mock.defaultHandler(msg)
	}
	sent := make(chan error, 1)
	go func() {
		_, err := sm.sendPrompt(t.Context(), execution, "accepted", false, nil, true, sendPromptCallbacks{}, false)
		sent <- err
	}()
	receiveWithin(t, received, "agentctl did not receive the prompt")
	cancelled := make(chan error, 1)
	go func() { cancelled <- mgr.CancelAgent(t.Context(), execution.ID) }()
	select {
	case err := <-cancelled:
		t.Fatalf("Stop finished before the prompt was acknowledged: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	require.Equal(t, []string{"agent.prompt"}, promptActions(mock))
	go func() { _, _ = execution.agentctl.GetAgentStderr(t.Context()) }()
	require.NoError(t, receiveWithin(t, sent, "sender did not return"), "Stop interrupted an accepted write")
	require.ErrorIs(t, receiveWithin(t, cancelled, "Stop did not return"), ErrCancelEscalated)
	require.Equal(t, []string{"agent.prompt", "agent.cancel"}, promptActions(mock))
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.3
func TestPromptHandoverClaimRace(t *testing.T) {
	h := &promptHandover{}
	for range 200 {
		cancelledCtx := make(chan struct{})
		finish, err := h.begin(sync.OnceFunc(func() { close(cancelledCtx) }))
		require.NoError(t, err)
		start := make(chan struct{})
		var dispatched bool
		var run *handoverRun
		var stopped bool
		var both sync.WaitGroup
		both.Go(func() { <-start; dispatched = h.claimDispatch() })
		both.Go(func() { <-start; run, stopped, _ = h.claimCancel(0) })
		close(start)
		both.Wait()
		require.NotEqual(t, dispatched, stopped, "exactly one side owns the prompt")
		require.NotNil(t, run)
		select {
		case <-cancelledCtx:
			require.True(t, stopped)
		default:
			require.True(t, dispatched, "a lost claim must leave the write alone")
		}
		_, _, release := h.startDetach()
		release()
		finish()
		<-run.done
		late, _, _ := h.claimCancel(0)
		require.Nil(t, late, "a finished handover cannot be stopped")
	}
}

func TestPromptHandoverClaimIgnoresAnotherGeneration(t *testing.T) {
	h := &promptHandover{}
	finish, err := h.begin(func() { t.Error("a stale cancel stopped a newer prompt") })
	require.NoError(t, err)
	defer finish()
	run, _, _ := h.claimCancel(6)
	require.Nil(t, run)
	h.admit(7)
	run, _, _ = h.claimCancel(6)
	require.Nil(t, run)
	require.True(t, h.claimDispatch())
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.3
func TestPromptHandoverStopReclaimsAfterScheduledDeferral(t *testing.T) {
	h := &promptHandover{}
	finish, err := h.begin(func() {})
	require.NoError(t, err)
	defer finish()
	require.True(t, h.claimDispatch())
	run, won, reopened := h.claimCancel(0)
	require.NotNil(t, run)
	require.False(t, won, "the sender owns the write")
	require.NotNil(t, reopened)
	h.reopenDispatch(true)
	select {
	case <-reopened:
	default:
		t.Fatal("a scheduled-turn deferral did not wake the waiting Stop")
	}
	run, won, _ = h.claimCancel(0)
	require.NotNil(t, run)
	require.True(t, won, "Stop must claim the reopened handover")
	require.False(t, h.claimDispatch(), "the sender's retry must not write the stopped prompt")
}
