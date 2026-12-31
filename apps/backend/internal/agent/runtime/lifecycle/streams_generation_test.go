package lifecycle

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestStreamRecoveryStateBelongsToTheNewestStartup(t *testing.T) {
	execution := &AgentExecution{}
	for range streamProcessingFailureLimit {
		execution.recordStreamProcessingFailure(2, 5, 6)
	}

	require.False(t, execution.streamRecoveryBlockedForStartup(1))
	execution.noteStreamProjectionProgress(1, 9)
	execution.clearStreamRecoveryStateForStartup(1)
	failures, _, _ := execution.recordStreamProcessingFailure(1, 5, 6)

	require.Zero(t, failures)
	require.True(t, execution.streamRecoveryBlockedForStartup(2))
}

func TestStreamReattachHandsOverToNewerStartup(t *testing.T) {
	execution := &AgentExecution{}
	execution.startOrQueueStreamReattach(streamReattachRequest{startupGeneration: 1})
	execution.startOrQueueStreamReattach(streamReattachRequest{startupGeneration: 2})

	_, ok := execution.takeSupersedingStreamReattach(2)
	require.False(t, ok, "a request of the same startup stays queued")
	next, ok := execution.takeSupersedingStreamReattach(1)
	require.True(t, ok)
	require.Equal(t, uint64(2), next.startupGeneration)
}

func TestSetupFramesDoNotMoveReplayOrderingFloor(t *testing.T) {
	processor := &streamEventProcessor{}
	receivedAt := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	processor.stampEventTime(agentctl.AgentEvent{Type: streams.EventTypeAgentCapabilities}, receivedAt)
	replayed := processor.stampEventTime(agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, DeliveryAgeMS: time.Hour.Milliseconds(),
	}, receivedAt)

	require.Equal(t, receivedAt.Add(-time.Hour), replayed.EventTime)
}
