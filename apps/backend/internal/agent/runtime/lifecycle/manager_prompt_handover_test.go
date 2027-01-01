package lifecycle

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/executor"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// @covers AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.3
// @covers AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.4
func TestPromptHandoverBeforeDetach(t *testing.T) {
	for _, runtime := range []executor.Name{executor.NameStandalone, executor.NameRemoteDocker} {
		t.Run(string(runtime), func(t *testing.T) {
			sm, execution, _, _ := initialDeliveryPersistenceFixture(t)
			mgr, _ := newDetachTestManager(t, runtime == executor.NameStandalone)
			execution.RuntimeName = runtime
			require.NoError(t, mgr.executionStore.Add(execution))
			stopped := make(chan error, 1)
			reachedDispatch := make(chan struct{})
			releaseDispatch := make(chan struct{})
			sm.beforePromptDispatchHook = func() {
				close(reachedDispatch)
				<-releaseDispatch
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			sent := make(chan error, 1)
			go func() {
				_, err := sm.sendPrompt(
					ctx, execution, "keep me", false, nil, false, sendPromptCallbacks{},
				)
				sent <- err
			}()
			select {
			case <-reachedDispatch:
			case <-ctx.Done():
				t.Fatal("sender did not reach dispatch")
			}
			defer func() {
				select {
				case <-releaseDispatch:
				default:
					close(releaseDispatch)
				}
			}()
			go func() {
				stopped <- mgr.StopAgentWithReason(ctx, execution.ID, StopReasonBackendShutdown, false)
			}()
			awaitDetachFence(t, execution)
			select {
			case err := <-stopped:
				t.Fatalf("detached before dispatch: %v", err)
			default:
			}
			close(releaseDispatch)
			select {
			case err := <-stopped:
				require.NoError(t, err)
			case <-time.After(3 * time.Second):
				t.Fatal("detach waited for the reply")
			}
			select {
			case err := <-sent:
				t.Fatalf("sender returned before receiving a reply: %v", err)
			default:
			}
			cancel()
			require.ErrorIs(t, <-sent, context.Canceled)
			_, tracked := mgr.executionStore.Get(execution.ID)
			require.False(t, tracked)
		})
	}
}

func awaitDetachFence(t *testing.T, execution *AgentExecution) {
	t.Helper()
	h := &execution.promptHandover
	require.Eventually(t, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.detaching > 0
	}, 3*time.Second, time.Millisecond)
}

func TestPromptHandoverDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		done := make(chan struct{})
		start := time.Now()
		require.ErrorIs(t, waitForPromptHandover(t.Context(), done), context.DeadlineExceeded)
		require.Equal(t, 5*time.Second, time.Since(start))
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		start = time.Now()
		require.ErrorIs(t, waitForPromptHandover(ctx, done), context.DeadlineExceeded)
		require.Equal(t, time.Second, time.Since(start))
	})
}

func TestPromptHandoverCancellationAndReplacement(t *testing.T) {
	mgr, _ := newDetachTestManager(t, true)
	execution := newDetachTestExecution("active", "session")
	require.NoError(t, mgr.executionStore.Add(execution))
	finish, err := execution.promptHandover.begin(func() {})
	require.NoError(t, err)
	defer finish()
	stopped := make(chan error, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { stopped <- mgr.StopAgentWithReason(ctx, execution.ID, StopReasonBackendShutdown, false) }()
	awaitDetachFence(t, execution)
	_, _, release := execution.promptHandover.startDetach()
	cancel()
	require.ErrorIs(t, <-stopped, context.Canceled)
	_, err = execution.promptHandover.begin(func() {})
	require.Error(t, err, "a second stop still owns the fence")
	release()
	finish()
	next, err := execution.promptHandover.begin(func() {})
	require.NoError(t, err)
	defer next()
	go func() {
		stopped <- mgr.StopAgentWithReason(t.Context(), execution.ID, StopReasonBackendShutdown, false)
	}()
	awaitDetachFence(t, execution)
	mgr.executionStore.Remove(execution.ID)
	replacement := newDetachTestExecution(execution.ID, execution.SessionID)
	require.NoError(t, mgr.executionStore.Add(replacement))
	next()
	require.ErrorIs(t, <-stopped, ErrExecutionNotFound)
	current, ok := mgr.executionStore.Get(execution.ID)
	require.True(t, ok)
	require.Same(t, replacement, current)
}

func TestPromptHandoverRejectedAdmission(t *testing.T) {
	sm, execution, _, _ := initialDeliveryPersistenceFixture(t)
	reject := func(context.Context, string, []v1.MessageAttachment) error { return context.Canceled }
	_, err := sm.sendPrompt(
		t.Context(), execution, "reject", false, nil, true, sendPromptCallbacks{beforeAdmission: reject},
	)
	require.ErrorIs(t, err, context.Canceled)
	done, _, release := execution.promptHandover.startDetach()
	defer release()
	require.Nil(t, done)
	_, err = sm.sendPrompt(
		t.Context(), execution, "late", false, nil, true, sendPromptCallbacks{},
	)
	require.ErrorIs(t, err, ErrPromptNotDispatched)
}

func TestPromptHandoverCancelsUnacknowledgedDispatch(t *testing.T) {
	sm, execution, _, mock := initialDeliveryPersistenceFixture(t)
	mgr, _ := newDetachTestManager(t, true)
	execution.RuntimeName = executor.NameStandalone
	require.NoError(t, mgr.executionStore.Add(execution))

	received := make(chan struct{}, 1)
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.prompt" {
			received <- struct{}{}
			return nil
		}
		return mock.defaultHandler(msg)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	sent := make(chan error, 1)
	go func() {
		_, err := sm.sendPrompt(
			ctx, execution, "hold acknowledgement", false, nil, true, sendPromptCallbacks{},
		)
		sent <- err
	}()
	select {
	case <-received:
	case <-ctx.Done():
		t.Fatal("agentctl did not receive the prompt")
	}

	stopCtx, cancelStop := context.WithTimeout(t.Context(), 9*time.Second)
	defer cancelStop()
	stopped := make(chan error, 1)
	go func() {
		stopped <- mgr.StopAgentWithReason(stopCtx, execution.ID, StopReasonBackendShutdown, false)
	}()
	select {
	case err := <-stopped:
		require.NoError(t, err)
	case <-stopCtx.Done():
		t.Fatal("prompt kept the agentctl client lease after handover expired")
	}
	require.ErrorIs(t, <-sent, context.Canceled)
	actions := mock.getActionLog()
	require.Len(t, slices.DeleteFunc(actions, func(action string) bool { return action != "agent.prompt" }), 1)
	_, tracked := mgr.executionStore.Get(execution.ID)
	require.False(t, tracked)
}
