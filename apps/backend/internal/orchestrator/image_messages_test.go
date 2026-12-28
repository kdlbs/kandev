package orchestrator

import (
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestToolImagesLegacyOriginalTurn(t *testing.T) {
	fixture := newCancelledShellHistoryFixture(t)
	payload := &lifecycle.AgentStreamEventPayload{TaskID: "task1", SessionID: "session1", Data: &lifecycle.AgentStreamEventData{
		MessageID: "image-legacy", TurnID: "cancelled-turn", ContentBlocks: []streams.ContentBlock{{Type: "image", Data: "image-data", MimeType: "image/png"}},
	}}
	fixture.service.handleMessageStreamingEvent(fixture.ctx, payload)
	fixture.service.handleMessageStreamingEvent(fixture.ctx, payload)
	message, err := fixture.repo.GetMessage(fixture.ctx, "image-legacy")
	require.NoError(t, err)
	require.Equal(t, "cancelled-turn", message.TurnID)
	require.NotEmpty(t, message.Metadata["content_blocks"])
	var count int
	require.NoError(t, fixture.database.Get(&count, `SELECT COUNT(*) FROM task_session_messages WHERE id = 'image-legacy'`))
	require.Equal(t, 1, count)
}
