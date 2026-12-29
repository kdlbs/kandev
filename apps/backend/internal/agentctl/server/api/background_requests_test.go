package api

import (
	"context"
	"testing"

	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

type backgroundBlockAdapter struct {
	promptErrorAdapter
	blocked int
}

func (a *backgroundBlockAdapter) BlockBackgroundRequests() { a.blocked++ }

// @covers AC-AGENTS-ACP-V2-002.7
func TestBlockBackgroundRequestsAction(t *testing.T) {
	s := newTestServer(t)
	msg, err := ws.NewRequest("req-1", agentActionBackgroundBlock, nil)
	require.NoError(t, err)

	blocker := &backgroundBlockAdapter{}
	s.procMgr.SetAdapterForTest(blocker)
	require.Equal(t, ws.MessageTypeResponse, s.handleAgentStreamRequest(context.Background(), msg).Type)
	require.Equal(t, 1, blocker.blocked)

	s.procMgr.SetAdapterForTest(&promptErrorAdapter{})
	require.Equal(t, ws.MessageTypeResponse, s.handleAgentStreamRequest(context.Background(), msg).Type)
}
