package process

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/types/deliverylimits"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

type postedMessageHarness struct {
	t       *testing.T
	manager *Manager
	updates chan adapter.AgentEvent
}

func newPostedMessageHarness(t *testing.T, eventLimit int64) *postedMessageHarness {
	t.Helper()
	manager := newAllToolManager(t, eventLimit)
	manager.publications = make(chan publicationRequest)
	manager.postedMessageClaimTimeout = 2 * time.Second
	h := &postedMessageHarness{t: t, manager: manager, updates: make(chan adapter.AgentEvent)}
	manager.wg.Add(1)
	go manager.forwardUpdates(&stubAdapter{updatesCh: h.updates}, make(chan struct{}))
	return h
}

func (h *postedMessageHarness) send(events ...adapter.AgentEvent) {
	for _, event := range events {
		h.updates <- event
	}
}

// waitForBarrierEvent waits until forwardUpdates has observed event. Sending on
// updates only hands the event to the consumer, so a following publish can
// otherwise overtake a chunk that was sent first.
func (h *postedMessageHarness) waitForBarrierEvent(event adapter.AgentEvent) {
	h.t.Helper()
	barrier := &h.manager.postedMessages
	require.Eventually(h.t, func() bool {
		barrier.mu.Lock()
		defer barrier.mu.Unlock()
		return barrier.last.Type == event.Type && barrier.last.Text == event.Text
	}, 10*time.Second, time.Millisecond)
}

// close ends the adapter stream and waits for forwardUpdates to return.
func (h *postedMessageHarness) close() {
	close(h.updates)
	h.manager.wg.Wait()
}

// stop closes the adapter stream and returns the committed journal events.
func (h *postedMessageHarness) stop() []streams.AgentEvent {
	h.t.Helper()
	h.close()
	stored, _, err := h.manager.deliveryJournal.Replay(context.Background(), "stream", 0, 50)
	require.NoError(h.t, err)
	events := make([]streams.AgentEvent, 0, len(stored))
	for _, record := range stored {
		var event streams.AgentEvent
		require.NoError(h.t, json.Unmarshal(record.Payload, &event))
		events = append(events, event)
	}
	return events
}

func postToolCall(id string) adapter.AgentEvent {
	return adapter.AgentEvent{Type: streams.EventTypeToolCall, ToolCallID: id, ToolName: "mcp__kandev__post_message_kandev", PromptGeneration: 3}
}

func textEvent(text string) adapter.AgentEvent {
	return adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, Text: text}
}

func eventSummary(events []streams.AgentEvent) []string {
	summary := make([]string, 0, len(events))
	for _, event := range events {
		switch {
		case streams.PostedMessageMetadata(event.Data) != nil:
			summary = append(summary, "post:"+event.Text)
		case event.Type == streams.EventTypeToolCall:
			summary = append(summary, "tool:"+event.ToolCallID)
		default:
			summary = append(summary, event.Type+":"+event.Text)
		}
	}
	return summary
}

func TestPublishPostedMessageFollowsItsToolCallAndPrecedesLaterOutput(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	h.send(textEvent("before"), postToolCall("call-1"))

	content := "  ## Options\n\n1. **Pin**  \n"
	messageID, err := h.manager.PublishPostedMessage(context.Background(), content)
	require.NoError(t, err)
	require.NotEmpty(t, messageID)
	h.send(textEvent("after"))

	events := h.stop()
	require.Equal(t, []string{"message_chunk:before", "tool:call-1", "post:" + content, "message_chunk:after"}, eventSummary(events))
	post := events[2]
	require.Equal(t, messageID, post.CanonicalMessageID)
	require.Equal(t, uint64(3), post.PromptGeneration)
	require.Equal(t, streams.PostedOrderingConfirmed, streams.PostedMessageMetadata(post.Data)[streams.AgentEventDataPostedOrdering])
}

func TestPublishPostedMessageWaitsForLateToolCall(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	h.send(textEvent("before"))

	result := make(chan error, 1)
	go func() {
		_, err := h.manager.PublishPostedMessage(context.Background(), "late")
		result <- err
	}()
	select {
	case err := <-result:
		t.Fatalf("publish returned before its tool call was committed: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	h.send(postToolCall("call-late"))
	require.NoError(t, <-result)

	events := h.stop()
	require.Equal(t, []string{"message_chunk:before", "tool:call-late", "post:late"}, eventSummary(events))
	require.Equal(t, streams.PostedOrderingConfirmed, streams.PostedMessageMetadata(events[2].Data)[streams.AgentEventDataPostedOrdering])
}

func TestPublishPostedMessageTimesOutAsUnconfirmed(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	h.manager.postedMessageClaimTimeout = 20 * time.Millisecond
	h.send(textEvent("before"))

	_, err := h.manager.PublishPostedMessage(context.Background(), "no tool call")
	require.NoError(t, err)

	events := h.stop()
	require.Equal(t, []string{"message_chunk:before", "post:no tool call"}, eventSummary(events))
	require.Equal(t, streams.PostedOrderingUnconfirmed, streams.PostedMessageMetadata(events[1].Data)[streams.AgentEventDataPostedOrdering])
}

func TestPublishPostedMessageDiscardsFinishedUnclaimedToolCall(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	h.manager.postedMessageClaimTimeout = 20 * time.Millisecond
	h.send(postToolCall("rejected"), adapter.AgentEvent{
		Type: streams.EventTypeToolUpdate, ToolCallID: "rejected", ToolStatus: "error",
	}, textEvent("processed"))

	_, err := h.manager.PublishPostedMessage(context.Background(), "later post")
	require.NoError(t, err)

	events := h.stop()
	post := events[len(events)-1]
	require.Equal(t, streams.PostedOrderingUnconfirmed, streams.PostedMessageMetadata(post.Data)[streams.AgentEventDataPostedOrdering])
}

func TestPublishPostedMessageRejectsInvalidContentAndConsumesItsCall(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	invalid := []string{"", " \n\t ", strings.Repeat("x", streams.MaxPostedMessageBytes+1)}
	for index, content := range invalid {
		h.send(postToolCall(fmt.Sprintf("invalid-%d", index)))
		_, err := h.manager.PublishPostedMessage(context.Background(), content)
		require.Error(t, err)
	}
	h.send(postToolCall("valid"))
	_, err := h.manager.PublishPostedMessage(context.Background(), "valid")
	require.NoError(t, err)

	events := h.stop()
	require.Equal(t, []string{"tool:invalid-0", "tool:invalid-1", "tool:invalid-2", "tool:valid", "post:valid"}, eventSummary(events))
	post := events[len(events)-1]
	require.Equal(t, streams.PostedOrderingConfirmed, streams.PostedMessageMetadata(post.Data)[streams.AgentEventDataPostedOrdering])
}

func TestPublishPostedMessageReturnsCommitFailure(t *testing.T) {
	h := newPostedMessageHarness(t, 4096)
	h.send(postToolCall("too-large"))

	_, err := h.manager.PublishPostedMessage(context.Background(), strings.Repeat("y", 8192))
	require.Error(t, err)

	events := h.stop()
	require.Equal(t, []string{"tool:too-large"}, eventSummary(events))
}

func TestSettlePostedMessagesWaitsForObservedPostToPublish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
		defer h.close()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		h.send(postToolCall("parallel"), questionToolCall("question"), textEvent("sync"))

		settled := make(chan struct{})
		go func() {
			h.manager.SettlePostedMessages(ctx)
			close(settled)
		}()
		synctest.Wait()
		select {
		case <-settled:
			t.Fatal("settle returned while an observed post was still unpublished")
		default:
		}
		_, err := h.manager.PublishPostedMessage(ctx, "explanation")
		require.NoError(t, err)
		synctest.Wait()
		select {
		case <-settled:
			t.Fatal("settle returned before the backend acknowledged the post")
		default:
		}
		stream, err := h.manager.deliveryJournal.GetStream(ctx, "stream")
		require.NoError(t, err)
		require.NoError(t, h.manager.deliveryJournal.Acknowledge(ctx, "stream", stream.HighWater))
		select {
		case <-settled:
		case <-time.After(time.Second):
			t.Fatal("settle did not return after the post was acknowledged")
		}
	})
}

func TestSettlePostedMessagesIsBoundedWithoutAPublish(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	h.manager.postedMessageClaimTimeout = 20 * time.Millisecond

	start := time.Now()
	h.manager.SettlePostedMessages(context.Background())
	require.GreaterOrEqual(t, time.Since(start), 20*time.Millisecond, "an unobserved question call waits")
	require.Less(t, time.Since(start), time.Second)

	h.send(questionToolCall("late"), questionToolCall("asked"), textEvent("sync"))
	start = time.Now()
	h.manager.SettlePostedMessages(context.Background())
	require.Less(t, time.Since(start), 20*time.Millisecond, "the late call belongs to the timed-out question")

	h.send(postToolCall("never-called"), questionToolCall("waiting"), textEvent("sync"))
	start = time.Now()
	h.manager.SettlePostedMessages(context.Background())
	require.GreaterOrEqual(t, time.Since(start), 20*time.Millisecond)
	require.Less(t, time.Since(start), time.Second)
	h.stop()
}
