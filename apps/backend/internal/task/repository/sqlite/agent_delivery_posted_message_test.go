package sqlite

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const (
	postedMessageTextID   = "posted-message-text"
	postedMessagePostID   = "posted-message-post"
	postedMessageToolCall = "toolu_post_message"
	postedMessageContent  = "\n## Two ways to fix the import\n\n1. **Pin**\n2. **Upgrade**  \n"
)

func TestPostedMessageProjectsVerbatimTaggedRowInStreamOrder(t *testing.T) {
	repositories := map[string]func(*testing.T) *Repository{
		"sqlite":   newRepoForSessionTests,
		"postgres": openPostgresRepo,
	}
	for name, open := range repositories {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := open(t)
			seedCombinedDeliveryBatchSession(t, repo)
			post := streams.NewPostedMessageEvent(postedMessagePostID, postedMessageContent, streams.PostedOrderingConfirmed)
			post.TurnID = "turn-combined-batch"
			events := []*models.AgentDeliveryEvent{
				postedMessageDeliveryEvent(t, 1, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: "Let me check.", TurnID: "turn-combined-batch",
					CanonicalMessageBaseID: postedMessageTextID, CanonicalMessageID: postedMessageTextID,
				}),
				postedMessageDeliveryEvent(t, 2, streams.AgentEvent{
					Type: streams.EventTypeToolCall, ToolCallID: postedMessageToolCall,
					ToolName: "mcp__kandev__post_message_kandev", TurnID: "turn-combined-batch",
				}),
				postedMessageDeliveryEvent(t, 3, post),
				postedMessageDeliveryEvent(t, 4, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: "After the post.", TurnID: "turn-combined-batch",
					CanonicalMessageBaseID: postedMessageTextID, CanonicalMessageID: postedMessageTextID,
				}),
			}
			for _, event := range events {
				batch := []*models.AgentDeliveryEvent{event}
				if _, err := repo.ReceiveAndProjectCanonicalAgentDeliveryEvents(ctx, batch, combinedDeliveryBatchEffects(batch), 0); err != nil {
					t.Fatalf("project sequence %d: %v", event.Sequence, err)
				}
			}

			posted, err := repo.GetMessage(ctx, postedMessagePostID)
			if err != nil {
				t.Fatalf("read posted message: %v", err)
			}
			if posted.Type != models.MessageTypeMessage || posted.AuthorType != models.MessageAuthorAgent ||
				posted.Content != postedMessageContent || posted.TurnID != "turn-combined-batch" {
				t.Fatalf("posted message = %+v, want verbatim agent message in the turn", posted)
			}
			if posted.Metadata[streams.AgentEventDataPostedVia] != streams.PostedViaPostMessageTool ||
				posted.Metadata[streams.AgentEventDataPostedOrdering] != streams.PostedOrderingConfirmed ||
				posted.Metadata["delivery_sequence"] != float64(3) {
				t.Fatalf("posted metadata = %+v, want route, ordering, and sequence tags", posted.Metadata)
			}

			before, err := repo.GetMessage(ctx, postedMessageTextID)
			if err != nil {
				t.Fatalf("read text before post: %v", err)
			}
			if before.Content != "Let me check." || before.Metadata[streams.AgentEventDataPostedVia] != nil {
				t.Fatalf("text before post = %+v, want untouched untagged row", before)
			}
			if got := countCombinedDeliveryRows(t, repo, `SELECT COUNT(*) FROM task_session_messages
				WHERE task_session_id = ? AND content = ?`, combinedDeliverySessionID, "After the post."); got != 1 {
				t.Fatalf("rows for text after post = %d, want a separate row", got)
			}
			requireMessageContentOrder(t, repo, "Let me check.", postedMessageContent, "After the post.")
		})
	}
}

// requireMessageContentOrder asserts that the session's rows with the given
// contents are listed in that order.
func requireMessageContentOrder(t *testing.T, repo *Repository, contents ...string) {
	t.Helper()
	messages, err := repo.ListMessages(context.Background(), combinedDeliverySessionID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	listed := make([]string, 0, len(contents))
	for _, message := range messages {
		for _, content := range contents {
			if message.Content == content {
				listed = append(listed, content)
			}
		}
	}
	if len(listed) != len(contents) {
		t.Fatalf("listed contents = %q, want each of %q once", listed, contents)
	}
	for index := range contents {
		if listed[index] != contents[index] {
			t.Fatalf("listed contents = %q, want %q", listed, contents)
		}
	}
}

func postedMessageDeliveryEvent(t *testing.T, sequence int64, agentEvent streams.AgentEvent) *models.AgentDeliveryEvent {
	t.Helper()
	payload, err := json.Marshal(agentEvent)
	if err != nil {
		t.Fatalf("encode delivery event: %v", err)
	}
	event := combinedDeliveryBatchEvent(t, sequence, "")
	event.EventType = agentEvent.Type
	event.Payload = payload
	return event
}
