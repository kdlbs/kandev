package process

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type testScheduledGuard struct {
	*shared.ScheduledTurnOwnership
}

func (g *testScheduledGuard) BeginOpenCodePluginScheduledObservation(
	admission opencodeplugin.Admission,
) (func(), func(), func(), error) {
	return g.BeginScheduledObservation(admission)
}

func openRecoveryManager(t *testing.T, path string) (*Manager, *testScheduledGuard) {
	t.Helper()
	manager := openScheduledJournalManager(t, path)
	guard := &testScheduledGuard{ScheduledTurnOwnership: shared.NewScheduledTurnOwnership()}
	guard.BindSession("prior")
	guard.BindSession("ses-root")
	manager.openCodePluginScheduledFence = guard
	return manager, guard
}

func recoveredScheduledAdmission(
	eventID, kind string, sequence uint64,
	extras map[string]any,
) opencodeplugin.Admission {
	admission := scheduledAdmission(eventID, sequence, opencodeplugin.ScheduledTurnPayload{
		Kind: kind, AutomationID: "aut_1", Run: 1,
	})
	if kind == "scheduled.turn.started" {
		admission.Scheduled.InboxID = "inbox-1"
	}
	switch kind {
	case "scheduled.turn.completed":
		admission.Scheduled.StopReason = "end_turn"
	case "scheduled.turn.failed":
		admission.Scheduled.StopReason = "error"
		admission.Scheduled.Error = "provider failed"
	}
	if kind == "scheduled.text.delta" {
		admission.Scheduled.AssistantMessageID = "assistant-1"
		admission.Scheduled.Ordinal = 0
		admission.Scheduled.Offset = asInt(extras["offset"])
		admission.Scheduled.Delta = asString(extras["delta"])
	}
	return admission
}

func asInt(value any) int {
	if number, ok := value.(int); ok {
		return number
	}
	return 0
}

func asString(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

func scheduledJournalEvents(t *testing.T, manager *Manager) []streams.AgentEvent {
	t.Helper()
	events, _, err := manager.deliveryJournal.Replay(context.Background(), manager.DeliveryStreamID(), 0, 100)
	require.NoError(t, err)
	out := make([]streams.AgentEvent, 0, len(events))
	for _, stored := range events {
		var payload adapter.AgentEvent
		require.NoError(t, json.Unmarshal(stored.Payload, &payload))
		out = append(out, streams.AgentEvent{
			Type: payload.Type, Text: payload.Text, Data: payload.Data,
			OperationID: payload.OperationID,
		})
	}
	return out
}

func TestScheduledTurnPartialRestartRestoresOwnershipAndAppendsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	first, _ := openRecoveryManager(t, path)
	start := recoveredScheduledAdmission("sched-start", "scheduled.turn.started", 1, nil)
	prefix := recoveredScheduledAdmission("sched-prefix", "scheduled.text.delta", 2, map[string]any{
		"offset": 0, "delta": "Checking ",
	})
	require.NoError(t, commitScheduled(t, first, start))
	require.NoError(t, commitScheduled(t, first, prefix))
	require.NoError(t, first.closeDeliveryJournal())

	restarted, guard := openRecoveryManager(t, path)
	require.NoError(t, commitScheduled(t, restarted, start))
	require.True(t, guard.Active(), "replayed committed start must restore live ownership")
	require.NoError(t, commitScheduled(t, restarted, prefix))
	require.Len(t, scheduledJournalEvents(t, restarted), 2)

	suffix := recoveredScheduledAdmission("sched-suffix", "scheduled.text.delta", 3, map[string]any{
		"offset": 9, "delta": "CI.",
	})
	terminal := recoveredScheduledAdmission("sched-end", "scheduled.turn.completed", 4, nil)
	require.NoError(t, commitScheduled(t, restarted, suffix))
	require.NoError(t, commitScheduled(t, restarted, terminal))
	require.False(t, guard.Active())

	events := scheduledJournalEvents(t, restarted)
	require.Len(t, events, 4)
	require.Equal(t, []string{
		streams.EventTypeTurnStarted, streams.EventTypeMessageChunk,
		streams.EventTypeMessageChunk, streams.EventTypeComplete,
	}, []string{events[0].Type, events[1].Type, events[2].Type, events[3].Type})
	text := events[1].Text + events[2].Text
	require.Equal(t, "Checking CI.", text)
	require.Equal(t, "opencode-scheduled:aut_1:1", events[3].OperationID)
}

func TestScheduledTurnFinishedReplayDoesNotReopenWithRealGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	first, _ := openRecoveryManager(t, path)
	start := recoveredScheduledAdmission("sched-start", "scheduled.turn.started", 1, nil)
	terminal := recoveredScheduledAdmission("sched-end", "scheduled.turn.completed", 2, nil)
	require.NoError(t, commitScheduled(t, first, start))
	require.NoError(t, commitScheduled(t, first, terminal))
	require.NoError(t, first.closeDeliveryJournal())

	restarted, guard := openRecoveryManager(t, path)
	require.NoError(t, commitScheduled(t, restarted, start))
	require.NoError(t, commitScheduled(t, restarted, terminal))
	require.False(t, guard.Active(), "finished replay must not reopen ownership")

	require.ErrorIs(t, commitScheduled(t, restarted, recoveredScheduledAdmission(
		"sched-new-start", "scheduled.turn.started", 3, nil,
	)), opencodeplugin.ErrAdmissionRevoked)
	require.ErrorIs(t, commitScheduled(t, restarted, recoveredScheduledAdmission(
		"sched-after-end", "scheduled.text.delta", 4, map[string]any{"offset": 0, "delta": "late"},
	)), opencodeplugin.ErrAdmissionRevoked)
	require.Len(t, scheduledJournalEvents(t, restarted), 2)
}

func TestScheduledTurnPartialReplayDoesNotTakeOverForegroundSuccessor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	first, _ := openRecoveryManager(t, path)
	require.NoError(t, commitScheduled(t, first, recoveredScheduledAdmission(
		"sched-start", "scheduled.turn.started", 1, nil,
	)))
	require.NoError(t, first.closeDeliveryJournal())

	restarted, guard := openRecoveryManager(t, path)
	release, reserved := guard.ReservePrompt()
	require.True(t, reserved)
	require.NoError(t, commitScheduled(t, restarted, recoveredScheduledAdmission(
		"sched-start", "scheduled.turn.started", 1, nil,
	)))
	require.False(t, guard.Active(), "successor prompt must keep admission ownership")
	require.ErrorIs(t, commitScheduled(t, restarted, recoveredScheduledAdmission(
		"sched-end", "scheduled.turn.completed", 2, nil,
	)), opencodeplugin.ErrAdmissionRevoked)
	require.False(t, guard.Active())
	release()
	require.Len(t, scheduledJournalEvents(t, restarted), 1)
}

func TestScheduledTurnLossWithoutReplayRecordsExplicitUncertainty(t *testing.T) {
	for _, directTerminal := range []bool{false, true} {
		name := "suffix-then-terminal"
		if directTerminal {
			name = "terminal-only"
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "delivery.bbolt")
			first, _ := openRecoveryManager(t, path)
			require.NoError(t, commitScheduled(t, first, recoveredScheduledAdmission(
				"sched-start", "scheduled.turn.started", 1, nil,
			)))
			require.NoError(t, first.closeDeliveryJournal())

			restarted, guard := openRecoveryManager(t, path)
			if !directTerminal {
				require.NoError(t, commitScheduled(t, restarted, recoveredScheduledAdmission(
					"sched-suffix", "scheduled.text.delta", 2,
					map[string]any{"offset": 0, "delta": "after restart"},
				)))
				require.True(t, guard.Active())
			}
			require.NoError(t, commitScheduled(t, restarted, recoveredScheduledAdmission(
				"sched-end", "scheduled.turn.completed", 3, nil,
			)))
			require.False(t, guard.Active())

			events := scheduledJournalEvents(t, restarted)
			require.Equal(t, streams.EventTypeTurnStarted, events[0].Type)
			require.Equal(t, streams.EventTypeScheduledTurnUncertain, events[1].Type)
			require.Equal(t, scheduledLostOwnershipReason, events[1].Data["reason"])
			terminal := events[len(events)-1]
			require.Equal(t, streams.EventTypeComplete, terminal.Type)
			require.Equal(t, true, terminal.Data[streams.AgentEventDataScheduledTurnUncertain])
			require.Equal(t, scheduledLostOwnershipReason,
				terminal.Data[streams.AgentEventDataScheduledTurnUncertainReason])
		})
	}
}
