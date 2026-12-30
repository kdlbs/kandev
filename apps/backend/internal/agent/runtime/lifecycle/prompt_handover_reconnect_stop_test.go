package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/common/logger"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const reconnectRetryLog = "agent stream not connected, reconnecting and retrying prompt once"

// reconnectHoldFixture leaves the agent updates stream down. A stopped stream
// manager ends each reconnect without connecting, so a sender that finds no
// stream stays in its retry loop until the test restores the stream.
type reconnectHoldFixture struct {
	mock      *mockAgentServer
	sm        *SessionManager
	logs      *observer.ObservedLogs
	client    *agentctl.Client
	execution *AgentExecution
}

func newReconnectHoldFixture(t *testing.T) *reconnectHoldFixture {
	t.Helper()
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	core, logs := observer.New(zapcore.WarnLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	sm := NewSessionManager(log, nil)
	sm.streamManager = NewStreamManager(newTestLogger(), StreamCallbacks{}, nil, nil)
	sm.streamManager.stopped = true
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	execution := &AgentExecution{
		ID: "execution-reconnect-stop", TaskID: "task-1", SessionID: "session-1",
		Status: v1.AgentStatusReady, agentctl: client,
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.SetACPSessionIDForTesting("test-session-123")
	return &reconnectHoldFixture{mock: mock, sm: sm, logs: logs, client: client, execution: execution}
}

// waitForReconnect blocks until the prompt has entered the stream reconnect.
func (f *reconnectHoldFixture) waitForReconnect(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool {
		return len(f.logs.FilterMessage(reconnectRetryLog).All()) == 1
	}, 2*time.Second, 5*time.Millisecond, "the prompt never reached the stream reconnect")
}

// restoreStream reconnects the agent updates stream and waits for agentctl to
// see it.
func (f *reconnectHoldFixture) restoreStream(t *testing.T) {
	t.Helper()
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	require.NoError(t, f.client.StreamUpdates(streamCtx, func(agentctl.AgentEvent) {}, nil, nil))
	select {
	case <-f.mock.wsConnected:
	case <-time.After(2 * time.Second):
		t.Fatal("mock server did not see the agent stream connection")
	}
}

func countMockPromptActions(mock *mockAgentServer) int {
	mock.mu.Lock()
	defer mock.mu.Unlock()
	count := 0
	for _, action := range mock.actionLog {
		if action == "agent.prompt" {
			count++
		}
	}
	return count
}

// Stop that arrives while a prompt waits to reconnect the updates stream must
// win the handover, and the stopped prompt must return before the reconnect
// window ends. A successor prompt must still reach agentctl exactly once.
func TestStopDuringStreamReconnectKeepsStoppedPromptUnsent(t *testing.T) {
	f := newReconnectHoldFixture(t)
	stoppedSend := make(chan error, 1)
	go func() {
		_, err := f.sm.sendPrompt(
			context.Background(), f.execution, "stopped prompt", false, nil, true, sendPromptCallbacks{}, false,
		)
		stoppedSend <- err
	}()
	f.waitForReconnect(t)

	_, won, _ := f.execution.promptHandover.claimCancel(0)
	require.True(t, won, "Stop must win the handover while the stream reconnects")
	f.restoreStream(t)

	select {
	case err := <-stoppedSend:
		require.ErrorIs(t, err, ErrPromptCancelledBeforeDispatch)
	case <-time.After(2 * time.Second):
		t.Fatal("the stopped prompt did not return after Stop")
	}
	require.Zero(t, countMockPromptActions(f.mock), "the stopped prompt reached agentctl")

	successor := make(chan error, 1)
	go func() {
		_, err := f.sm.sendPrompt(
			context.Background(), f.execution, "successor prompt", false, nil, true, sendPromptCallbacks{}, false,
		)
		successor <- err
	}()
	select {
	case err := <-successor:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the successor prompt did not dispatch")
	}
	require.Equal(t, 1, countMockPromptActions(f.mock), "only the successor prompt may reach agentctl")
}

// The retry must claim the handover again before it writes. A caller whose
// context stays live must not send a prompt that Stop already won.
func TestReconnectRetryReclaimsHandoverBeforeWrite(t *testing.T) {
	f := newReconnectHoldFixture(t)
	finishHandover, err := f.execution.promptHandover.begin(func() {})
	require.NoError(t, err)
	defer finishHandover()
	f.execution.promptHandover.admit(1)

	dispatched := make(chan error, 1)
	go func() {
		dispatched <- f.sm.dispatchAdmittedPrompt(
			context.Background(), f.execution, "stopped prompt", nil, 1, false, "",
		)
	}()
	f.waitForReconnect(t)

	_, won, _ := f.execution.promptHandover.claimCancel(0)
	require.True(t, won, "Stop must win the handover while the stream reconnects")
	f.restoreStream(t)

	select {
	case err := <-dispatched:
		require.ErrorIs(t, err, ErrPromptCancelledBeforeDispatch)
	case <-time.After(3 * time.Second):
		t.Fatal("the retry kept waiting after Stop won the handover")
	}
	require.Zero(t, countMockPromptActions(f.mock), "the retry wrote a prompt that Stop won")
}
