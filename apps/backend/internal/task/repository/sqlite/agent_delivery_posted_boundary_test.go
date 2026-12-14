package sqlite

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// An unconfirmed post has no tool call ahead of it, so the post itself must
// split the surrounding streamed text into separate rows.
func TestUnconfirmedPostSplitsSurroundingText(t *testing.T) {
	batchings := map[string][][]int{
		"one batch":     {{0, 1, 2}},
		"split batches": {{0, 1}, {2}},
	}
	for name, batching := range batchings {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := newRepoForSessionTests(t)
			seedCombinedDeliveryBatchSession(t, repo)
			text := func(sequence int64, value string) *models.AgentDeliveryEvent {
				return postedMessageDeliveryEvent(t, sequence, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: value, TurnID: "turn-combined-batch",
					CanonicalMessageBaseID: postedMessageTextID, CanonicalMessageID: postedMessageTextID,
				})
			}
			post := streams.NewPostedMessageEvent(postedMessagePostID, "posted", streams.PostedOrderingUnconfirmed)
			post.TurnID = "turn-combined-batch"
			events := []*models.AgentDeliveryEvent{text(1, "before"), postedMessageDeliveryEvent(t, 2, post), text(3, "after")}
			for _, indexes := range batching {
				batch := make([]*models.AgentDeliveryEvent, 0, len(indexes))
				for _, index := range indexes {
					batch = append(batch, events[index])
				}
				if _, err := repo.ReceiveAndProjectCanonicalAgentDeliveryEvents(ctx, batch, combinedDeliveryBatchEffects(batch), 0); err != nil {
					t.Fatalf("project batch %v: %v", indexes, err)
				}
			}

			before, err := repo.GetMessage(ctx, postedMessageTextID)
			if err != nil {
				t.Fatalf("read text before post: %v", err)
			}
			if before.Content != "before" {
				t.Fatalf("text before post = %q, want later text kept out of this row", before.Content)
			}
			if got := countCombinedDeliveryRows(t, repo, `SELECT COUNT(*) FROM task_session_messages
				WHERE task_session_id = ? AND content = ?`, combinedDeliverySessionID, "after"); got != 1 {
				t.Fatalf("rows for text after post = %d, want a separate row", got)
			}
			posted, err := repo.GetMessage(ctx, postedMessagePostID)
			if err != nil {
				t.Fatalf("read posted message: %v", err)
			}
			if posted.Content != "posted" ||
				posted.Metadata[streams.AgentEventDataPostedOrdering] != streams.PostedOrderingUnconfirmed {
				t.Fatalf("posted message = %+v, want the unconfirmed post persisted", posted)
			}
			requireMessageContentOrder(t, repo, "before", "posted", "after")
		})
	}
}
