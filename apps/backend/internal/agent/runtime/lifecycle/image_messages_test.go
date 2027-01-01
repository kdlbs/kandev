package lifecycle

import (
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestToolImagesPublishCommittedConversationReceipt(t *testing.T) {
	manager, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-1", "task-1", "session-1")
	receipt := canonicalTestReceipt(1, 2)
	blocks := []streams.ContentBlock{{Type: "image", MimeType: "image/png", Data: "image-data"}}
	manager.handleMessageChunkEvent(execution, agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, CanonicalProjection: true,
		CanonicalMessageID: "m", TurnID: "original-turn", ContentBlocks: blocks,
		CanonicalConversationReceipt: encodeCanonicalConversationReceipt(receipt),
	})
	published := eventBus.getStreamEvents()
	var message *AgentStreamEventData
	for _, event := range published {
		if event.Data.Type == agentEventMessageStreaming {
			require.Nil(t, message)
			message = event.Data
		}
	}
	require.NotNil(t, message)
	require.Equal(t, blocks, message.ContentBlocks)
	require.Equal(t, "original-turn", message.TurnID)
	require.Equal(t, receipt, message.ConversationReceipt,
		"image publication must carry the committed delta instead of forcing a conversation reset")
}
