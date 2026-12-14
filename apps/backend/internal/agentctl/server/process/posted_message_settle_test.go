package process

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/adapter"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/deliverylimits"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func questionToolCall(id string) adapter.AgentEvent {
	return adapter.AgentEvent{Type: streams.EventTypeToolCall, ToolCallID: id, ToolName: "mcp__kandev__ask_user_question_kandev", PromptGeneration: 3}
}

func requireNotSettled(t *testing.T, settled <-chan struct{}, reason string) {
	t.Helper()
	select {
	case <-settled:
		t.Fatal(reason)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestSettlePostedMessagesWaitsForTheQuestionsToolCall(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	published := make(chan error, 1)
	go func() {
		_, err := h.manager.PublishPostedMessage(context.Background(), "explanation")
		published <- err
	}()
	settled := make(chan struct{})
	go func() {
		h.manager.SettlePostedMessages(context.Background())
		close(settled)
	}()
	requireNotSettled(t, settled, "settle returned before the batch's tool calls were observed")

	h.send(postToolCall("post"), questionToolCall("question"), textEvent("sync"))
	require.NoError(t, <-published)
	requireNotSettled(t, settled, "settle returned before the backend acknowledged the post")
	stream, err := h.manager.deliveryJournal.GetStream(context.Background(), "stream")
	require.NoError(t, err)
	require.NoError(t, h.manager.deliveryJournal.Acknowledge(context.Background(), "stream", stream.HighWater))
	select {
	case <-settled:
	case <-time.After(time.Second):
		t.Fatal("settle did not return after the post was acknowledged")
	}
	h.close()
}

func TestPostedMessageBarrierIgnoresARejectedQuestionCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var barrier postedMessageBarrier
		barrier.observe(questionToolCall("rejected"))
		barrier.observe(adapter.AgentEvent{
			Type: streams.EventTypeToolUpdate, ToolCallID: "rejected", ToolStatus: "error", PromptGeneration: 3,
		})

		settled := make(chan struct{})
		go func() {
			barrier.settle(t.Context(), time.Now().Add(time.Second))
			close(settled)
		}()
		synctest.Wait()
		select {
		case <-settled:
			t.Fatal("settle paired with a question call that never reached the tool")
		default:
		}

		barrier.observe(questionToolCall("retry"))
		synctest.Wait()
		select {
		case <-settled:
		default:
			t.Fatal("settle did not return after its own question call")
		}
	})
}

func TestPostedMessageBarrierKeepsTheLatestCommittedPosition(t *testing.T) {
	var b postedMessageBarrier
	b.recordCommitted(postedMessageCursor{streamID: "stream", sequence: 5})
	b.recordCommitted(postedMessageCursor{streamID: "stream", sequence: 4})
	require.Equal(t, postedMessageCursor{streamID: "stream", sequence: 5}, b.committed)

	b.recordCommitted(postedMessageCursor{streamID: "rotated", sequence: 2})
	require.Equal(t, postedMessageCursor{streamID: "rotated", sequence: 2}, b.committed)
}

func TestWaitForDeliveryAckDoesNotTreatAnUnknownStreamAsAcknowledged(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	deadline := time.Now().Add(30 * time.Millisecond)
	acknowledged := h.manager.waitForDeliveryAck(context.Background(), postedMessageCursor{streamID: "missing", sequence: 1}, deadline)
	require.False(t, acknowledged)
	require.False(t, time.Now().Before(deadline), "an unknown stream is polled until the deadline")
	h.close()
}

func TestPostedMessageBarrierExpireClaimHoldsSettleUntilPublished(t *testing.T) {
	var b postedMessageBarrier
	_, confirmed, err := b.expireClaim()
	require.NoError(t, err)
	require.False(t, confirmed)
	b.observe(questionToolCall("question"))

	got := make(chan postedMessageCursor, 1)
	go func() {
		got <- b.settle(context.Background(), time.Now().Add(time.Second))
	}()
	select {
	case cursor := <-got:
		t.Fatalf("settle returned %+v while an unconfirmed publish was still in flight", cursor)
	case <-time.After(50 * time.Millisecond):
	}
	want := postedMessageCursor{streamID: "stream", sequence: 7}
	b.published(want)
	select {
	case cursor := <-got:
		require.Equal(t, want, cursor)
	case <-time.After(time.Second):
		t.Fatal("settle did not return after the unconfirmed publish finished")
	}
}
