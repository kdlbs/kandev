package process

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/adapter"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/deliverylimits"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestIsPostMessageToolCallMatchesOnlyTheKandevTool(t *testing.T) {
	matching := []adapter.AgentEvent{
		{Type: streams.EventTypeToolCall, ToolName: "mcp__kandev__post_message_kandev"},
		{Type: streams.EventTypeToolCall, ToolTitle: "post_message_kandev"},
		{Type: streams.EventTypeToolCall, NormalizedPayload: streams.NewGeneric("mcp__kandev__post_message_kandev", nil)},
	}
	for _, event := range matching {
		require.True(t, isKandevToolCall(event, streams.PostMessageToolName), "%+v", event)
	}
	other := []adapter.AgentEvent{
		{Type: streams.EventTypeToolCall, ToolName: "mcp__kandev__ask_user_question_kandev"},
		{Type: streams.EventTypeToolCall, ToolName: "mcp__other__post_message_kandev"},
		{Type: streams.EventTypeToolCall, ToolTitle: `grep -rn "post_message_kandev" .`},
		{Type: streams.EventTypeToolUpdate, ToolName: "mcp__kandev__post_message_kandev"},
		{Type: streams.EventTypeToolCall, ToolName: "mcp__kandev__post_message_kandev", ParentToolCallID: "parent"},
	}
	for _, event := range other {
		require.False(t, isKandevToolCall(event, streams.PostMessageToolName), "%+v", event)
	}
}

func postToolCallInGeneration(id string, generation uint64) adapter.AgentEvent {
	event := postToolCall(id)
	event.PromptGeneration = generation
	return event
}

func requirePublishBlocks(t *testing.T, h *postedMessageHarness, content string) chan error {
	t.Helper()
	result := make(chan error, 1)
	go func() {
		_, err := h.manager.PublishPostedMessage(context.Background(), content)
		result <- err
	}()
	select {
	case err := <-result:
		t.Fatalf("publish paired with a call that is not its own: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	return result
}

func TestPublishPostedMessageIgnoresCallsFromAnEarlierGeneration(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	h.send(postToolCallInGeneration("stale", 3), adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "next turn", PromptGeneration: 4}, textEvent("sync"))

	// Pairing starts after forwardUpdates records the committed tool call.
	barrier := &h.manager.postedMessages
	barrier.mu.Lock()
	callObserved := barrier.waitChLocked()
	barrier.mu.Unlock()
	h.send(postToolCallInGeneration("current", 4))
	select {
	case <-callObserved:
	case <-time.After(10 * time.Second):
		h.close()
		t.Fatal("current tool call was not observed")
	}

	_, err := h.manager.PublishPostedMessage(context.Background(), "fresh")
	events := h.stop()
	require.NoError(t, err)
	require.Equal(t, []string{"tool:stale", "message_chunk:next turn", "message_chunk:sync", "tool:current", "post:fresh"}, eventSummary(events))
	require.Equal(t, uint64(4), events[4].PromptGeneration)
}

func TestPublishPostedMessageRetiresCallsWhenTheTurnEnds(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	h.manager.postedMessageClaimTimeout = 20 * time.Millisecond
	h.send(postToolCall("unfinished"), adapter.AgentEvent{Type: streams.EventTypeComplete, PromptGeneration: 3}, textEvent("sync"))

	_, err := h.manager.PublishPostedMessage(context.Background(), "after turn")
	require.NoError(t, err)

	events := h.stop()
	post := events[len(events)-1]
	require.Equal(t, streams.PostedOrderingUnconfirmed, streams.PostedMessageMetadata(post.Data)[streams.AgentEventDataPostedOrdering])
}

func TestPublishPostedMessageLateCallBelongsToTheTimedOutPost(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	h.manager.postedMessageClaimTimeout = 20 * time.Millisecond
	h.send(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "turn", PromptGeneration: 3}, textEvent("sync"))
	_, err := h.manager.PublishPostedMessage(context.Background(), "timed out")
	require.NoError(t, err)

	h.manager.postedMessageClaimTimeout = 2 * time.Second
	h.send(postToolCall("late"))
	result := requirePublishBlocks(t, h, "second")
	h.send(postToolCall("own"))
	require.NoError(t, <-result)

	events := h.stop()
	require.Equal(t, []string{"message_chunk:turn", "message_chunk:sync", "post:timed out", "tool:late", "tool:own", "post:second"}, eventSummary(events))
}

func TestPublishPostedMessageSkipsTerminalAndDuplicateStarts(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	finished := postToolCall("finished")
	finished.ToolStatus = "success"
	h.send(finished, postToolCall("once"), postToolCall("once"), textEvent("sync"))

	_, err := h.manager.PublishPostedMessage(context.Background(), "first")
	require.NoError(t, err)
	result := requirePublishBlocks(t, h, "second")
	h.send(postToolCall("twice"))
	require.NoError(t, <-result)

	events := h.stop()
	require.Equal(t, []string{"tool:finished", "tool:once", "tool:once", "message_chunk:sync", "post:first", "tool:twice", "post:second"}, eventSummary(events))
}

func TestPublishPostedMessageRequiresDurableDelivery(t *testing.T) {
	manager := &Manager{logger: newTestLogger(t)}
	require.False(t, manager.PostedMessagesAvailable())
	_, err := manager.PublishPostedMessage(context.Background(), "content")
	require.ErrorIs(t, err, errPostedMessageNotDurable)
}

func TestPublishPostedMessageRejectedPostConsumesItsLateCall(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	h.manager.postedMessageClaimTimeout = 20 * time.Millisecond
	h.send(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "turn", PromptGeneration: 3}, textEvent("sync"))
	_, err := h.manager.PublishPostedMessage(context.Background(), " ")
	require.Error(t, err)

	h.manager.postedMessageClaimTimeout = 2 * time.Second
	h.send(postToolCall("rejected"))
	result := requirePublishBlocks(t, h, "valid")
	h.send(postToolCall("own"))
	require.NoError(t, <-result)

	events := h.stop()
	post := events[len(events)-1]
	require.Equal(t, []string{"message_chunk:turn", "message_chunk:sync", "tool:rejected", "tool:own", "post:valid"}, eventSummary(events))
	require.Equal(t, streams.PostedOrderingConfirmed, streams.PostedMessageMetadata(post.Data)[streams.AgentEventDataPostedOrdering])
}

func TestPublishPostedMessageRejectedPostInABatchKeepsTheNextPairing(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	h.send(postToolCall("rejected"), postToolCall("valid"), textEvent("sync"))
	h.waitForBarrierEvent(textEvent("sync"))

	_, err := h.manager.PublishPostedMessage(context.Background(), "")
	require.Error(t, err)
	_, err = h.manager.PublishPostedMessage(context.Background(), "valid")
	require.NoError(t, err)
	result := requirePublishBlocks(t, h, "next")
	h.send(postToolCall("next"))
	require.NoError(t, <-result)

	events := h.stop()
	require.Equal(t, []string{"tool:rejected", "tool:valid", "message_chunk:sync", "post:valid", "tool:next", "post:next"}, eventSummary(events))
}

func TestPublishPostedMessageIgnoresALateCallFromAnEarlierGeneration(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	h.send(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "next turn", PromptGeneration: 4},
		postToolCallInGeneration("stale", 3), textEvent("sync"))

	result := requirePublishBlocks(t, h, "fresh")
	h.send(postToolCallInGeneration("current", 4))
	require.NoError(t, <-result)

	events := h.stop()
	require.Equal(t, []string{"message_chunk:next turn", "tool:stale", "message_chunk:sync", "tool:current", "post:fresh"}, eventSummary(events))
}

func TestPostedMessageBarrierStaleEventDoesNotOverwriteTimeoutFallback(t *testing.T) {
	var b postedMessageBarrier
	b.observe(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "current", PromptGeneration: 4, DeliverySubmissionID: "sub-4"})
	b.observe(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: "stale", PromptGeneration: 3, DeliverySubmissionID: "sub-3"})

	fallback, confirmed, err := b.expireClaim()
	require.NoError(t, err)
	require.False(t, confirmed)
	require.Equal(t, uint64(4), fallback.PromptGeneration)
	require.Equal(t, "sub-4", fallback.DeliverySubmissionID)
}

func TestPostedMessageBarrierCancelClaimDropsConcurrentPendingCall(t *testing.T) {
	var b postedMessageBarrier
	b.observe(postToolCall("arrived"))
	b.cancelClaim()
	require.Empty(t, b.pending)
	require.Zero(t, b.orphans)

	b.cancelClaim()
	require.Equal(t, 1, b.orphans)
}
