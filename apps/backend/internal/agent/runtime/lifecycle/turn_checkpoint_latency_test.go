package lifecycle

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestTurnCheckpointLatencyDeadlineDispatchesOnce(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	promptAccepted := make(chan struct{}, 2)
	mock.handler = func(message ws.Message) *ws.Message {
		if message.Action == "agent.prompt" {
			promptAccepted <- struct{}{}
		}
		return mock.defaultHandler(message)
	}
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	require.NoError(t, client.StreamUpdates(streamCtx, func(_ agentctl.AgentEvent) {}, nil, nil))
	waitForWSConnected(t, mock)

	manager := newTestManager(t)
	execution := &AgentExecution{
		ID: "execution-checkpoint-deadline", TaskID: "task-checkpoint-deadline",
		SessionID: "session-checkpoint-deadline", TaskEnvironmentID: "env-checkpoint-deadline",
		Status: v1.AgentStatusRunning, agentctl: client, promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setPromptTurnID("turn-checkpoint-deadline")
	execution.promptLifecycleMu.Lock()
	beginTurnChangeCaptureLocked(execution, 1)
	finishTurnChangeCaptureLocked(execution, 1)
	execution.promptLifecycleMu.Unlock()
	handler := &turnCheckpointDeadlineHandler{}
	manager.SetTurnChangeCaptureHandler(handler)
	require.NoError(t, manager.executionStore.Add(execution))

	promptDone := make(chan error, 1)
	go func() {
		_, err := manager.PromptAgent(context.Background(), execution.ID, "prompt", nil, true)
		promptDone <- err
	}()
	select {
	case <-promptAccepted:
	case <-time.After(time.Second):
		t.Fatal("prompt was not dispatched after the checkpoint deadline")
	}
	select {
	case err := <-promptDone:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("prompt dispatch did not finish")
	}
	require.Equal(t, int32(1), handler.admissions.Load(), "the admitted turn should be captured once")
	require.Len(t, promptAccepted, 0, "checkpoint recovery must not dispatch the prompt twice")
}

type turnCheckpointDeadlineHandler struct {
	admissions atomic.Int32
}

func (h *turnCheckpointDeadlineHandler) AdmitTurnChanges(context.Context, TurnChangeAdmission, TurnChangeCheckpointClient) error {
	h.admissions.Add(1)
	return context.DeadlineExceeded
}

func (*turnCheckpointDeadlineHandler) FinishTurnChanges(context.Context, TurnChangeTerminal, TurnChangeCheckpointClient) error {
	return nil
}

var _ TurnChangeCaptureHandler = (*turnCheckpointDeadlineHandler)(nil)
