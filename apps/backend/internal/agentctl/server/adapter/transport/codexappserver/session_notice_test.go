package codexappserver

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/adapter/transport/shared"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/stretchr/testify/require"
)

func TestSessionNoticeThreadScope(t *testing.T) {
	server := newProtocolServer(t, func(request map[string]json.RawMessage, write func(any) error) error {
		for _, params := range []map[string]string{
			{"threadId": "child-thread", "message": "Foreign warning"},
			{"message": "Process warning"},
			{"threadId": "root-thread", "message": "Root warning", "turnId": "not-a-turn"},
		} {
			if err := write(map[string]any{"jsonrpc": "2.0", "method": "warning", "params": params}); err != nil {
				return err
			}
		}
		return write(resultFrame(request["id"], map[string]any{"thread": map[string]string{"id": "root-thread"}}))
	})
	t.Cleanup(server.close)
	adapter := NewAdapter(&shared.Config{AgentID: "codex-app-server", SessionNotices: true}, logger.Default())
	t.Cleanup(func() { _ = adapter.Close() })
	require.NoError(t, adapter.Connect(server.clientWriter, server.clientReader))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	threadID, err := adapter.NewSession(ctx, nil)
	require.NoError(t, err)
	require.Equal(t, "root-thread", threadID)
	require.NoError(t, adapter.getClient().FlushInbound(ctx))

	var notices []streams.AgentEvent
	for len(adapter.Updates()) > 0 {
		if event := <-adapter.Updates(); event.Type == streams.EventTypeSessionNotice {
			notices = append(notices, event)
		}
	}
	require.Len(t, notices, 1)
	require.Equal(t, threadID, notices[0].SessionID)
	require.Equal(t, &streams.SessionNotice{
		AgentType: "codex-app-server", Severity: "warning", Title: "Root warning",
	}, notices[0].SessionNotice)
	require.Empty(t, adapter.turnID)
}
