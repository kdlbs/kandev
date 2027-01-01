package process

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type lateTerminalFixture struct {
	*Manager
	store *journal.Journal
}

// newLateTerminalFixture tracks one dispatching submission for generation 1.
func newLateTerminalFixture(t *testing.T) lateTerminalFixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	store, err := journal.Open(journal.Config{Path: path})
	require.NoError(t, err)
	manager := &Manager{cfg: &config.InstanceConfig{
		DurableJournalPath: path, SessionID: "session-1", DeliveryStreamID: "stream-1",
		DeliveryIncarnationID: "incarnation-1", DeliveryHarnessGeneration: 1,
	}, logger: newTestLogger(t), deliveryJournal: store}
	t.Cleanup(func() { _ = manager.closeDeliveryJournal() })
	fixture := lateTerminalFixture{Manager: manager, store: store}
	fixture.dispatch(t, "stopped", 1)
	return fixture
}

func (f lateTerminalFixture) dispatch(t *testing.T, id string, generation uint64) {
	t.Helper()
	_, err := f.store.PutSubmission(t.Context(), journal.Submission{
		ID: id, SessionID: "session-1", IncarnationID: "incarnation-1",
		HarnessGeneration: 1, StreamID: "stream-1", Hash: "hash-" + id, State: journal.SubmissionDispatching,
	})
	require.NoError(t, err)
	f.TrackDeliverySubmission(id, generation)
}

func (f lateTerminalFixture) forward(update adapter.AgentEvent) (adapter.AgentEvent, error) {
	update.SessionID = "native-session"
	update.DeliverySubmissionID = f.deliverySubmissionIDForEvent(update)
	return f.persistDeliveryEvent(update)
}

func (f lateTerminalFixture) events(t *testing.T) []journal.Event {
	t.Helper()
	events, _, err := f.store.Replay(context.Background(), "stream-1", 0, 20)
	require.NoError(t, err)
	return events
}

func (f lateTerminalFixture) submission(t *testing.T, id string) journal.Submission {
	t.Helper()
	submission, err := f.store.GetSubmission(context.Background(), id)
	require.NoError(t, err)
	return submission
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.4
func TestLateTerminalAfterCancelledSubmission(t *testing.T) {
	for name, late := range map[string]adapter.AgentEvent{
		"complete": {Type: adapter.EventTypeComplete, PromptGeneration: 1, Data: map[string]any{"stop_reason": "end_turn"}},
		"error":    {Type: adapter.EventTypeError, PromptGeneration: 1, Error: "stopped too late"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newLateTerminalFixture(t)
			require.NoError(t, f.CancelDeliverySubmission(t.Context(), "stopped"))
			settled := f.submission(t, "stopped")
			_, err := f.forward(adapter.AgentEvent{Type: adapter.EventTypeMessageChunk, PromptGeneration: 1, Text: "late"})
			require.NoError(t, err)

			_, err = f.forward(late)
			require.NoError(t, err)

			events := f.events(t)
			require.Len(t, events, 3)
			end := events[2]
			require.True(t, end.Terminal)
			require.Equal(t, adapter.EventTypeComplete, end.Type)
			require.Empty(t, end.SubmissionID)
			var payload adapter.AgentEvent
			require.NoError(t, json.Unmarshal(end.Payload, &payload))
			require.Empty(t, payload.DeliverySubmissionID)
			require.Zero(t, payload.PromptGeneration)
			require.Equal(t, "native-session", payload.SessionID)
			require.Empty(t, payload.Error)
			require.Equal(t, stopReasonCancelled, payload.Data["stop_reason"])
			require.True(t, streams.IsCancelledPromptEnd(payload.Data))
			require.Equal(t, settled, f.submission(t, "stopped"), "the stored outcome changed")
			require.Nil(t, f.DeliveryHealth().Failure)
		})
	}
}

func TestLateTerminalKeepsRealConflict(t *testing.T) {
	f := newLateTerminalFixture(t)
	_, err := f.forward(adapter.AgentEvent{Type: adapter.EventTypeComplete, PromptGeneration: 1})
	require.NoError(t, err)
	require.Equal(t, journal.SubmissionCompleted, f.submission(t, "stopped").State)

	_, err = f.forward(adapter.AgentEvent{Type: adapter.EventTypeComplete, PromptGeneration: 1, Text: "conflict"})
	require.Error(t, err)
	require.NotNil(t, f.DeliveryHealth().Failure)
	require.Len(t, f.events(t), 1)
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.5
func TestLateTerminalDoesNotSettleSuccessor(t *testing.T) {
	late := adapter.AgentEvent{Type: adapter.EventTypeComplete, PromptGeneration: 1}
	t.Run("successor is active", func(t *testing.T) {
		f := newLateTerminalFixture(t)
		require.NoError(t, f.CancelDeliverySubmission(t.Context(), "stopped"))
		f.dispatch(t, "successor", 2)

		persisted, err := f.forward(late)
		require.NoError(t, err)
		require.Empty(t, persisted.Type, "the late end must be dropped")
		require.Len(t, f.events(t), 1)
		require.Equal(t, journal.SubmissionDispatching, f.submission(t, "successor").State)
		require.Nil(t, f.DeliveryHealth().Failure)

		_, err = f.forward(adapter.AgentEvent{Type: adapter.EventTypeComplete, PromptGeneration: 2})
		require.NoError(t, err)
		require.Equal(t, journal.SubmissionCompleted, f.submission(t, "successor").State)
	})
	t.Run("successor starts before the write", func(t *testing.T) {
		f := newLateTerminalFixture(t)
		require.NoError(t, f.CancelDeliverySubmission(t.Context(), "stopped"))
		late.DeliverySubmissionID = f.deliverySubmissionIDForEvent(late)
		resolved, drop := f.resolveCancelledPromptEnd(t.Context(), f.store, late)
		require.False(t, drop)
		f.dispatch(t, "successor", 2)
		f.deliveryActiveID = "successor"

		_, err := f.persistDeliveryBatch(t.Context(), []adapter.AgentEvent{resolved})
		require.NoError(t, err)
		events := f.events(t)
		require.Empty(t, events[len(events)-1].SubmissionID)
		require.Equal(t, journal.SubmissionDispatching, f.submission(t, "successor").State)
	})
}
