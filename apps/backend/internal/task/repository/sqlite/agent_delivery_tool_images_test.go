package sqlite

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestToolImagesCanonicalPersistenceAndReplay(t *testing.T) {
	ctx := context.Background()
	repo := newRepoForSessionTests(t)
	seedCombinedDeliveryBatchSession(t, repo)
	image := streams.AgentEvent{Type: streams.EventTypeMessageChunk, TurnID: "turn-combined-batch", ProtocolMessageID: "image-1", CanonicalMessageID: "image-1", CanonicalMessageBaseID: "image-1", ContentBlocks: []streams.ContentBlock{{Type: "image", Data: "image-data", MimeType: "image/png"}}}
	for _, sequence := range []int64{1, 1, 2} {
		events := []*models.AgentDeliveryEvent{postedMessageDeliveryEvent(t, sequence, image)}
		_, err := repo.ReceiveAndProjectCanonicalAgentDeliveryEvents(ctx, events, combinedDeliveryBatchEffects(events), 0)
		require.NoError(t, err)
	}
	stored, err := repo.GetMessage(ctx, "image-1")
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Equal(t, "turn-combined-batch", stored.TurnID)
	require.Empty(t, stored.Content)
	require.NotEmpty(t, stored.Metadata["content_blocks"])
	require.Equal(t, 1, countCombinedDeliveryRows(t, repo, `SELECT COUNT(*) FROM task_session_messages WHERE id = ?`, "image-1"))
}
