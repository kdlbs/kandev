package lifecycle

import (
	"context"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/common/logger"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// A rejected cancel for the scheduled turn behind a stopped prompt must reach
// the caller. Reporting success would let Stop finalize while the turn runs.
func TestCancelScheduledTurnReturnsCancelFailure(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.cancel" {
			resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "cancel transport failed", nil)
			return resp
		}
		return mock.defaultHandler(msg)
	}
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	if err := client.StreamUpdates(streamCtx, func(agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-mock.wsConnected:
	case <-time.After(2 * time.Second):
		t.Fatal("mock server did not see the agent stream connection")
	}
	manager := &Manager{logger: logger.Default()}
	execution := &AgentExecution{
		ID: "execution-scheduled-cancel", TaskID: "task-1", SessionID: "session-1", agentctl: client,
	}
	if err := manager.cancelScheduledTurn(context.Background(), execution); err == nil {
		t.Fatal("cancelScheduledTurn returned nil after agentctl rejected the cancel")
	}
}
