package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
)

func TestStreamCatchUpWaitsForReplayOnReattachedStream(t *testing.T) {
	previous := streamCatchUpTimeout
	streamCatchUpTimeout = 100 * time.Millisecond
	t.Cleanup(func() { streamCatchUpTimeout = previous })

	peer := newCatchUpPeer(t, nil, 2)
	attachedCtx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	require.NoError(t, peer.client.StreamUpdates(attachedCtx, func(agentctl.AgentEvent) {}, nil, nil))
	manager := newCatchUpTestManager(t, newRecoveryStreamRepository())
	execution := newCatchUpExecution(peer)
	require.NoError(t, manager.executionStore.Add(execution))
	// A recovery worker attached the socket and left; its replay is still queued.
	execution.startOrQueueStreamReattach(streamReattachRequest{})
	execution.releaseStreamReattach()

	err := manager.CatchUpAgentPromptStream(context.Background(), execution.SessionID)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	execution.streamProjectionTracker().advanceProcessed(2)
	require.NoError(t, manager.CatchUpAgentPromptStream(context.Background(), execution.SessionID))
	require.NoError(t, manager.CatchUpAgentPromptStream(context.Background(), execution.SessionID))

	delivery, _, connections := peer.counts()
	require.Equal(t, 2, delivery, "a confirmed replay needs no further journal reads")
	require.Equal(t, 1, connections)
}
