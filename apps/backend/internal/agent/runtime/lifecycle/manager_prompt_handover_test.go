package lifecycle

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/executor"
	v1 "github.com/kandev/kandev/pkg/api/v1"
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
			sm.beforePromptDispatchHook = func() {
				go func() {
					stopped <- mgr.StopAgentWithReason(t.Context(), execution.ID, StopReasonBackendShutdown, false)
				}()
				awaitDetachFence(t, execution)
				select {
				case err := <-stopped:
					t.Fatalf("detached before dispatch: %v", err)
				default:
				}
			}
			_, err := sm.sendPrompt(context.Background(), execution, "keep me", false, nil, true, sendPromptCallbacks{}, false)
			require.NoError(t, err)
			select {
			case err := <-stopped:
				require.NoError(t, err)
			case <-time.After(3 * time.Second):
				t.Fatal("detach waited for the reply")
			}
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
	finish, err := execution.promptHandover.begin()
	require.NoError(t, err)
	defer finish()
	stopped := make(chan error, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { stopped <- mgr.StopAgentWithReason(ctx, execution.ID, StopReasonBackendShutdown, false) }()
	awaitDetachFence(t, execution)
	_, release := execution.promptHandover.startDetach()
	cancel()
	require.ErrorIs(t, <-stopped, context.Canceled)
	_, err = execution.promptHandover.begin()
	require.Error(t, err, "a second stop still owns the fence")
	release()
	finish()
	next, err := execution.promptHandover.begin()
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
	_, err := sm.sendPrompt(t.Context(), execution, "reject", false, nil, true, sendPromptCallbacks{beforeAdmission: reject}, false)
	require.ErrorIs(t, err, context.Canceled)
	done, release := execution.promptHandover.startDetach()
	defer release()
	require.Nil(t, done)
	_, err = sm.sendPrompt(t.Context(), execution, "late", false, nil, true, sendPromptCallbacks{}, false)
	require.ErrorIs(t, err, ErrPromptNotDispatched)
}
