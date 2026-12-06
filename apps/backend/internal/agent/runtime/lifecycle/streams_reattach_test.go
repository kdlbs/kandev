package lifecycle

import (
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

func newReattachTestExecution(t *testing.T, status func(call int) (string, int)) (*AgentExecution, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	client := ackTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/status" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		agentStatus, code := status(int(calls.Add(1)))
		w.WriteHeader(code)
		_, _ = fmt.Fprintf(w, `{"agent_status":%q}`, agentStatus)
	})
	return &AgentExecution{ID: "exec", SessionID: "session", DeliveryMode: DurableDeliveryV1, agentctl: client}, &calls
}

func newReattachTestManager() *StreamManager {
	sm := NewStreamManager(newTestLogger(), StreamCallbacks{}, nil, nil)
	sm.reattachBackoff = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	return sm
}

var errStreamDrop = &websocket.CloseError{Code: websocket.CloseAbnormalClosure, Text: "unexpected EOF"}

func TestReattachUpdatesStreamSucceedsAfterTransientAgentctlFailure(t *testing.T) {
	execution, statusCalls := newReattachTestExecution(t, func(call int) (string, int) {
		if call == 1 {
			return "", http.StatusBadGateway
		}
		return "running", http.StatusOK
	})
	connects := 0
	ok := newReattachTestManager().reattachUpdatesStream(execution, 0, errStreamDrop, func() bool {
		connects++
		return true
	})
	require.True(t, ok)
	require.Equal(t, 1, connects)
	require.EqualValues(t, 2, statusCalls.Load())
}

func TestReattachUpdatesStreamFailsWhenAgentNotRunning(t *testing.T) {
	execution, _ := newReattachTestExecution(t, func(int) (string, int) { return "stopped", http.StatusOK })
	ok := newReattachTestManager().reattachUpdatesStream(execution, 0, errStreamDrop, func() bool {
		t.Fatal("must not reconnect when agentctl reports no running agent")
		return false
	})
	require.False(t, ok)
}

func TestReattachUpdatesStreamFailsAfterBoundedAttempts(t *testing.T) {
	execution, statusCalls := newReattachTestExecution(t, func(int) (string, int) { return "", http.StatusBadGateway })
	ok := newReattachTestManager().reattachUpdatesStream(execution, 0, errStreamDrop, func() bool { return true })
	require.False(t, ok)
	require.EqualValues(t, 3, statusCalls.Load(), "one status probe per backoff entry, no more")
}

func TestScheduleStreamReattachReportsDisconnectWhenExhausted(t *testing.T) {
	execution, _ := newReattachTestExecution(t, func(int) (string, int) { return "", http.StatusBadGateway })
	reported := make(chan error, 1)
	sm := NewStreamManager(newTestLogger(), StreamCallbacks{
		OnStreamDisconnect: func(_ *AgentExecution, err error, _ uint64) { reported <- err },
	}, nil, nil)
	sm.reattachBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	require.True(t, sm.scheduleStreamReattach(execution, errStreamDrop, 0))
	select {
	case err := <-reported:
		require.ErrorIs(t, err, errStreamDrop)
	case <-time.After(5 * time.Second):
		t.Fatal("disconnect was not reported after re-attach exhaustion")
	}
}

func TestStreamDropReattachSkipsNonTransportCauses(t *testing.T) {
	sm := newReattachTestManager()
	execution := &AgentExecution{ID: "exec", DeliveryMode: DurableDeliveryV1}
	require.False(t, sm.scheduleStreamReattach(execution, nil, 0))
	require.False(t, sm.scheduleStreamReattach(execution, fmt.Errorf("%w: x", ErrUncertainPromptDelivery), 0))
	require.False(t, sm.scheduleStreamReattach(execution, errDeliveryReplayReconciled, 0))
	require.False(t, sm.scheduleStreamReattach(execution, errors.New("durable agent event processing failed"), 0))
}
