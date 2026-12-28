package process

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/deliverylimits"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestRichOutputPublicationWithoutEcho(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	m := h.manager
	m.cfg.RichOutputPublication = true
	m.TrackDeliverySubmission("s", 3)
	h.send(textEvent("before"))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	event := textEvent("Rich output")
	event.CanonicalMessageID = "rich-output-one"
	event.RichOutput = &streams.RichOutput{Input: map[string]any{"title": "Sign in"}}
	event.PromptGeneration = 3
	event.DeliverySubmissionID = "s"
	cursor, err := m.queuePublication(ctx, event)
	require.NoError(t, err)
	require.Equal(t, uint64(2), cursor.sequence)
	after := textEvent("after")
	after.PromptGeneration = 3
	after.ProtocolMessageID = "reused"
	h.send(after)
	m.TrackDeliverySubmission("other", 4)
	_, err = m.queuePublication(ctx, event)
	require.Error(t, err)
	events := h.stop()
	require.Len(t, events, 3)
	require.Equal(t, "before", events[0].Text)
	require.Equal(t, "Sign in", events[1].RichOutput.Input["title"])
	require.Equal(t, "after", events[2].Text)
	require.Equal(t, "rich-output-one/reused", events[2].ProtocolMessageID)
}

func TestRichOutputEcho(t *testing.T) {
	m := newAllToolManager(t, deliverylimits.MaxEventBytes)
	e := streams.AgentEvent{Type: streams.EventTypeToolCall, ToolName: streams.RichOutputTool, RichOutput: &streams.RichOutput{}}
	m.prepareProviderEvent(&e)
	require.Nil(t, e.RichOutput)
	require.Equal(t, streams.RichOutputTool, e.ToolName)
	m.cfg.RichOutputPublication = true
	m.prepareProviderEvent(&e)
	require.True(t, e.NormalizedPayload.Generic().PublicationEcho)
}

func TestRichOutputEchoRecognizesVerifiedGenericInputWithoutTitle(t *testing.T) {
	m := newAllToolManager(t, deliverylimits.MaxEventBytes)
	m.cfg.RichOutputPublication = true
	input := map[string]any{
		"kind": "other",
		"raw_input": map[string]any{
			"providerIdentifier": "kandev",
			"toolName":           "show_rich_output_kandev",
			"args":               map[string]any{"title": "Comparison"},
		},
	}
	for _, eventType := range []string{streams.EventTypeToolCall, streams.EventTypeToolUpdate} {
		t.Run(eventType, func(t *testing.T) {
			e := streams.AgentEvent{
				Type:              eventType,
				ToolCallID:        "echo",
				NormalizedPayload: streams.NewGeneric("other", input),
			}
			m.prepareProviderEvent(&e)
			require.True(t, e.NormalizedPayload.Generic().PublicationEcho)
		})
	}
}

func TestRichOutputPublicationOrdering(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	m := h.manager
	m.cfg.RichOutputPublication = true
	m.TrackDeliverySubmission("s", 3)
	before := textEvent("🌐 before")
	before.PromptGeneration = 3
	before.ProtocolMessageID = "same"
	h.send(before)
	card := textEvent("Rich output")
	card.CanonicalMessageID = "rich-output-card"
	card.PromptGeneration = 3
	card.DeliverySubmissionID = "s"
	card.RichOutput = &streams.RichOutput{}
	_, err := m.queuePublication(t.Context(), card)
	require.NoError(t, err)
	snapshot := before
	snapshot.ReplaceMessageContent = true
	snapshot.Text += " after"
	h.send(snapshot)
	events := h.stop()
	require.Len(t, events, 3)
	require.Equal(t, " after", events[2].Text)
	require.True(t, events[2].ReplaceMessageContent)
	require.Equal(t, "rich-output-card/same", events[2].ProtocolMessageID)
}

func TestRichOutputPublicationOrderingAfterShrunkenSnapshot(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	m := h.manager
	m.cfg.RichOutputPublication = true
	m.TrackDeliverySubmission("s", 3)
	before := textEvent("abcdef")
	before.PromptGeneration = 3
	before.ProtocolMessageID = "same"
	h.send(before)
	h.waitForBarrierEvent(before)

	card := textEvent("Rich output")
	card.CanonicalMessageID = "rich-output-card"
	card.PromptGeneration = 3
	card.DeliverySubmissionID = "s"
	card.RichOutput = &streams.RichOutput{}
	_, err := m.queuePublication(t.Context(), card)
	require.NoError(t, err)

	snapshot := before
	snapshot.ReplaceMessageContent = true
	snapshot.Text = "abc"
	h.send(snapshot)
	second := card
	second.CanonicalMessageID = "rich-output-second-card"
	_, err = m.queuePublication(t.Context(), second)
	require.NoError(t, err)
	delta := before
	delta.Text = "defXYZ"
	h.send(delta)
	events := h.stop()
	require.Len(t, events, 5)
	require.Equal(t, "abcdef", events[0].Text)
	require.NotNil(t, events[1].RichOutput)
	require.Empty(t, events[2].Text)
	require.Equal(t, "XYZ", events[4].Text)
}

func TestRichOutputFailureSettlesPendingPublication(t *testing.T) {
	req := &publicationRequest{done: make(chan publicationResult, 1)}
	pending := req
	remaining := 2

	rejectPendingPublication(&pending, &remaining)

	require.Nil(t, pending)
	require.Zero(t, remaining)
	result := <-req.done
	require.Error(t, result.err)
}

func TestRichOutputBackgroundPublication(t *testing.T) {
	h := newPostedMessageHarness(t, deliverylimits.MaxEventBytes)
	m := h.manager
	m.cfg.RichOutputPublication = true
	m.TrackDeliverySubmission("s", 3)
	terminal := streams.AgentEvent{Type: streams.EventTypeComplete, PromptGeneration: 3}
	m.deliverySubmissionIDForEvent(terminal)
	card := textEvent("Rich output")
	card.CanonicalMessageID = "rich-output-background"
	card.RichOutput = &streams.RichOutput{}
	var err error
	card.PromptGeneration, card.DeliverySubmissionID, err = m.RichOutputBinding()
	require.NoError(t, err)
	require.Empty(t, card.DeliverySubmissionID)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = m.queuePublication(ctx, card)
	require.ErrorIs(t, err, context.Canceled)
	results := make(chan error, 2)
	for _, id := range []string{"rich-output-a", "rich-output-b"} {
		e := card
		e.CanonicalMessageID = id
		go func() { _, err := m.queuePublication(t.Context(), e); results <- err }()
	}
	for range 2 {
		require.NoError(t, <-results)
	}
	m.deliverySubmissionIDForEvent(streams.AgentEvent{Type: streams.EventTypeComplete,
		Data: map[string]any{streams.AgentEventDataSyntheticReason: streams.SyntheticReasonAsyncTurnIdle}})
	_, err = m.queuePublication(t.Context(), card)
	require.Error(t, err)
	card.PromptGeneration, card.DeliverySubmissionID, err = m.RichOutputBinding()
	require.NoError(t, err)
	m.TrackDeliverySubmission("next", 4)
	_, err = m.queuePublication(t.Context(), card)
	require.Error(t, err)
	events := h.stop()
	require.Len(t, events, 2)
	require.NotEqual(t, events[0].CanonicalMessageID, events[1].CanonicalMessageID)
	require.Zero(t, events[0].PromptGeneration)
	require.Empty(t, events[0].DeliverySubmissionID)
}

func TestRichOutputStopEcho(t *testing.T) {
	m := newAllToolManager(t, deliverylimits.MaxEventBytes)
	m.cfg.RichOutputPublication = true
	updates := make(chan streams.AgentEvent, 1)
	updates <- streams.AgentEvent{Type: streams.EventTypeToolCall, ToolName: streams.RichOutputTool, ToolCallID: "echo", RichOutput: &streams.RichOutput{}}
	close(updates)
	m.drainDeliveryUpdates(updates, nil)
	rows, _, err := m.deliveryJournal.Replay(t.Context(), "stream", 0, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	var e streams.AgentEvent
	require.NoError(t, json.Unmarshal(rows[0].Payload, &e))
	require.Nil(t, e.RichOutput)
	require.True(t, e.NormalizedPayload.Generic().PublicationEcho)
}
