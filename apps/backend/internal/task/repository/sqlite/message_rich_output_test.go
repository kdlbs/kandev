package sqlite

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestRichOutputPublication(t *testing.T) {
	for name, open := range map[string]func(*testing.T) *Repository{"sqlite": newRepoForSessionTests, "postgres": openPostgresRepo} {
		t.Run(name, func(t *testing.T) {
			repo := open(t)
			seedCombinedDeliveryBatchSession(t, repo)
			ctx := t.Context()
			const id = "rich-output-one"
			text := func(content string) streams.AgentEvent {
				return streams.AgentEvent{Type: streams.EventTypeMessageChunk, Text: content, TurnID: "turn-combined-batch", CanonicalMessageBaseID: postedMessageTextID, CanonicalMessageID: postedMessageTextID}
			}
			card := text("Rich output")
			card.ProtocolMessageID = id
			card.CanonicalMessageBaseID = id
			card.CanonicalMessageID = id
			card.RichOutput = &streams.RichOutput{Input: map[string]any{"version": 2, "catalog_version": 1, "spec": map[string]any{"root": "preview"}}}
			batch := []*models.AgentDeliveryEvent{postedMessageDeliveryEvent(t, 1, text("before")), postedMessageDeliveryEvent(t, 2, card), postedMessageDeliveryEvent(t, 3, text("after"))}
			for _, event := range batch[:2] {
				_, err := repo.ReceiveAgentDeliveryEvent(ctx, event, 0)
				require.NoError(t, err)
			}
			for range 2 {
				_, err := repo.ReceiveAndProjectCanonicalAgentDeliveryEvents(ctx, batch, combinedDeliveryBatchEffects(batch), 0)
				require.NoError(t, err)
			}
			row, err := repo.GetMessage(ctx, id)
			require.NoError(t, err)
			require.Equal(t, models.MessageTypeToolCall, row.Type)
			require.Equal(t, streams.RichOutputTool, row.Metadata["tool_name"])
			require.NotEmpty(t, row.Metadata["normalized"])
			requireMessageContentOrder(t, repo, "before", "Rich output", "after")
		})
	}
}
