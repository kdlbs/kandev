package process

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func openScheduledJournalManager(t *testing.T, path string) *Manager {
	t.Helper()
	store, err := journal.Open(journal.Config{Path: path})
	require.NoError(t, err)
	manager := &Manager{
		cfg: &config.InstanceConfig{
			DurableJournalPath: path, SessionID: "session", DeliveryStreamID: "stream",
			DeliveryIncarnationID: "incarnation", DeliveryHarnessGeneration: 1,
		},
		logger: newTestLogger(t), deliveryJournal: store,
	}
	t.Cleanup(func() { _ = manager.closeDeliveryJournal() })
	return manager
}

type scheduledAdmissionValidator struct {
	mu    sync.Mutex
	valid bool
}

func (v *scheduledAdmissionValidator) ValidateOpenCodePluginAdmission(admission opencodeplugin.Admission) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.valid &&
		admission.BehaviorID == opencodeplugin.BehaviorScheduledTurns &&
		admission.NativeSessionID == "ses-root" && admission.NativeGeneration == 2
}

func (v *scheduledAdmissionValidator) setValid(valid bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.valid = valid
}

func scheduledAdmission(
	eventID string, sequence uint64, payload opencodeplugin.ScheduledTurnPayload,
) opencodeplugin.Admission {
	return opencodeplugin.Admission{
		EventID:          eventID,
		BehaviorID:       opencodeplugin.BehaviorScheduledTurns,
		NativeSessionID:  "ses-root",
		NativeGeneration: 2,
		Sequence:         sequence,
		Scheduled:        &payload,
		ClaimKey:         "aut_1:1",
	}
}

func commitScheduled(t *testing.T, manager *Manager, admission opencodeplugin.Admission) error {
	t.Helper()
	publish, err := manager.CommitOpenCodePluginObservation(context.Background(), admission)
	if err == nil && publish != nil {
		publish()
	}
	return err
}

func TestScheduledTurnOwnership(t *testing.T) {
	manager := newIncrementalShellManager(t)
	validator := &scheduledAdmissionValidator{valid: true}
	manager.openCodePluginValidator = validator
	steps := []opencodeplugin.Admission{
		scheduledAdmission("sched-evt-1", 1, opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.turn.started", AutomationID: "aut_1", Run: 1, InboxID: "msg_aut_1_1",
		}),
		scheduledAdmission("sched-evt-2", 2, opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.text.delta", AutomationID: "aut_1", Run: 1,
			AssistantMessageID: "msg_assistant", Ordinal: 0, Offset: 0, Delta: "Checking CI",
		}),
		scheduledAdmission("sched-evt-3", 3, opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.tool.started", AutomationID: "aut_1", Run: 1,
			ToolCallID: "tool_1", ToolName: "shell", ToolTitle: "Check review threads",
			Input: json.RawMessage(`{"command":"gh pr checks"}`),
		}),
		scheduledAdmission("sched-evt-4", 4, opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.tool.completed", AutomationID: "aut_1", Run: 1,
			ToolCallID: "tool_1", Status: "completed", Output: "all green",
			ToolName: "shell", ToolTitle: "Check review threads",
			Input: json.RawMessage(`{"command":"gh pr checks"}`),
		}),
		scheduledAdmission("sched-evt-5", 5, opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.turn.completed", AutomationID: "aut_1", Run: 1,
			StopReason: "end_turn",
		}),
	}
	for _, step := range steps {
		require.NoError(t, commitScheduled(t, manager, step), step.EventID)
	}
	// A lost-ack retry returns the committed receipt without another projection.
	require.NoError(t, commitScheduled(t, manager, steps[1]))
	err := commitScheduled(t, manager, scheduledAdmission("sched-evt-2", 2, opencodeplugin.ScheduledTurnPayload{
		Kind: "scheduled.text.delta", AutomationID: "aut_1", Run: 1,
		AssistantMessageID: "msg_assistant", Ordinal: 0, Offset: 0, Delta: "changed",
	}))
	require.ErrorIs(t, err, journal.ErrEventIdentityConflict)

	events, _, err := manager.deliveryJournal.Replay(context.Background(), "stream", 0, 20)
	require.NoError(t, err)
	require.Len(t, events, len(steps))
	wantTypes := []string{
		streams.EventTypeTurnStarted, streams.EventTypeMessageChunk,
		streams.EventTypeToolCall, streams.EventTypeToolUpdate, streams.EventTypeComplete,
	}
	for index, stored := range events {
		require.Equal(t, wantTypes[index], stored.Type)
		require.Equal(t, "sched-evt-"+string(rune('1'+index)), stored.Identity)
		require.Empty(t, stored.SubmissionID, "scheduled observations never claim a user submission")
		var payload adapter.AgentEvent
		require.NoError(t, json.Unmarshal(stored.Payload, &payload))
		require.Equal(t, "ses-root", payload.SessionID)
		require.Zero(t, payload.PromptGeneration)
		require.Equal(t, "sched-evt-"+string(rune('1'+index)), payload.DeliveryEventID)
		require.True(t, streams.IsOpencodeScheduledTurnData(payload.Data), "event %s lacks scheduled marker", stored.Type)
		switch index {
		case 1:
			require.Equal(t, "Checking CI", payload.Text)
			require.Equal(t, "msg_assistant", payload.ProtocolMessageID)
		case 2:
			require.Equal(t, "tool_1", payload.ToolCallID)
			require.Equal(t, "running", payload.ToolStatus)
			require.Equal(t, "shell", payload.ToolName)
		case 3:
			require.Equal(t, "completed", payload.ToolStatus)
			require.NotNil(t, payload.NormalizedPayload)
			require.Equal(t, "all green", payload.NormalizedPayload.Generic().Output)
		case 4:
			require.Equal(t, "end_turn", payload.Data["stop_reason"])
			isError, _ := payload.Data["is_error"].(bool)
			require.False(t, isError, "failed execution state must stay alive for scheduled runs")
		}
	}

	// Revoking the native session generation leaves no further effects.
	validator.setValid(false)
	err = commitScheduled(t, manager, scheduledAdmission("sched-evt-stale", 6, opencodeplugin.ScheduledTurnPayload{
		Kind: "scheduled.turn.started", AutomationID: "aut_1", Run: 2, InboxID: "inbox_2",
	}))
	require.ErrorIs(t, err, opencodeplugin.ErrAdmissionRevoked)
	events, _, err = manager.deliveryJournal.Replay(context.Background(), "stream", 0, 20)
	require.NoError(t, err)
	require.Len(t, events, len(steps))

	// Commit failures do not acknowledge and preserve the retry boundary.
	validator.setValid(true)
	require.NoError(t, manager.deliveryJournal.Close())
	manager.deliveryJournalMu.Lock()
	manager.deliveryJournal = nil
	manager.deliveryJournalErr = errors.New("journal offline")
	manager.deliveryJournalMu.Unlock()
	err = commitScheduled(t, manager, scheduledAdmission("sched-evt-retry", 7, opencodeplugin.ScheduledTurnPayload{
		Kind: "scheduled.turn.started", AutomationID: "aut_3", Run: 1, InboxID: "inbox_3",
	}))
	require.Error(t, err)
}

func TestScheduledTurnRestartReplayDeduplicatesCommittedRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	manager := openScheduledJournalManager(t, path)
	manager.openCodePluginValidator = &scheduledAdmissionValidator{valid: true}
	steps := []opencodeplugin.Admission{
		scheduledAdmission("scheduled-turns:1:conversation:aut_1:1:turn:started", 1, opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.turn.started", AutomationID: "aut_1", Run: 1, InboxID: "msg_aut_1_1",
		}),
		scheduledAdmission("scheduled-turns:1:conversation:aut_1:1:text:msg_assistant:0:0", 2, opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.text.delta", AutomationID: "aut_1", Run: 1,
			AssistantMessageID: "msg_assistant", Ordinal: 0, Offset: 0, Delta: "Checking CI",
		}),
		scheduledAdmission("scheduled-turns:1:conversation:aut_1:1:turn:completed", 3, opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.turn.completed", AutomationID: "aut_1", Run: 1, StopReason: "end_turn",
		}),
	}
	for _, step := range steps {
		require.NoError(t, commitScheduled(t, manager, step), step.EventID)
	}
	before, _, err := manager.deliveryJournal.Replay(context.Background(), "stream", 0, 20)
	require.NoError(t, err)
	require.Len(t, before, len(steps))
	require.NoError(t, manager.closeDeliveryJournal())

	restarted := openScheduledJournalManager(t, path)
	// The replay arrives under a fresh launch identity; ownership validation is
	// intentionally invalid to prove committed identities deduplicate before
	// any new turn or ownership transition can project.
	restarted.openCodePluginValidator = &scheduledAdmissionValidator{valid: false}
	for _, step := range steps {
		require.NoError(t, commitScheduled(t, restarted, step), step.EventID)
	}
	after, _, err := restarted.deliveryJournal.Replay(context.Background(), "stream", 0, 20)
	require.NoError(t, err)
	require.Len(t, after, len(before), "restart replay must not duplicate committed scheduled events")
	for i := range before {
		require.Equal(t, before[i].Identity, after[i].Identity)
		require.Equal(t, before[i].Sequence, after[i].Sequence)
		require.Equal(t, before[i].Type, after[i].Type)
	}

	stale := scheduledAdmission("scheduled-turns:1:conversation:aut_1:1:turn:stale", 4, opencodeplugin.ScheduledTurnPayload{
		Kind: "scheduled.turn.started", AutomationID: "aut_1", Run: 1, InboxID: "msg_aut_1_1",
	})
	require.ErrorIs(t, commitScheduled(t, restarted, stale), opencodeplugin.ErrAdmissionRevoked)
}

func TestScheduledTurnGapProjectsUncertaintyAndSingleTerminal(t *testing.T) {
	manager := openScheduledJournalManager(t, filepath.Join(t.TempDir(), "delivery.bbolt"))
	manager.openCodePluginValidator = &scheduledAdmissionValidator{valid: true}
	require.NoError(t, commitScheduled(t, manager, scheduledAdmission(
		"scheduled-turns:1:conversation:aut_gap:1:turn:started", 1,
		opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.turn.started", AutomationID: "aut_gap", Run: 1, InboxID: "msg_aut_gap_1",
		},
	)))
	require.NoError(t, commitScheduled(t, manager, scheduledAdmission(
		"scheduled-turns:1:conversation:aut_gap:1:turn:uncertain", 2,
		opencodeplugin.ScheduledTurnPayload{
			Kind:         opencodeplugin.ScheduledTurnKindUncertain,
			AutomationID: "aut_gap", Run: 1, Reason: "text offset gap: expected 0, got 4",
		},
	)))
	terminal := scheduledAdmission(
		"scheduled-turns:1:conversation:aut_gap:1:turn:completed", 3,
		opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.turn.completed", AutomationID: "aut_gap", Run: 1, StopReason: "end_turn",
		},
	)
	terminal.Uncertain = true
	terminal.UncertainReason = "text offset gap: expected 0, got 4"
	require.NoError(t, commitScheduled(t, manager, terminal))

	events, _, err := manager.deliveryJournal.Replay(context.Background(), "stream", 0, 20)
	require.NoError(t, err)
	require.Len(t, events, 3)
	require.Equal(t, streams.EventTypeTurnStarted, events[0].Type)
	require.Equal(t, streams.EventTypeScheduledTurnUncertain, events[1].Type)
	require.Equal(t, streams.EventTypeComplete, events[2].Type)
	var uncertain adapter.AgentEvent
	require.NoError(t, json.Unmarshal(events[1].Payload, &uncertain))
	require.True(t, streams.IsOpencodeScheduledTurnData(uncertain.Data))
	require.Equal(t, "text offset gap: expected 0, got 4", uncertain.Data["reason"])

	var completed adapter.AgentEvent
	require.NoError(t, json.Unmarshal(events[2].Payload, &completed))
	require.Equal(t, "opencode-scheduled:aut_gap:1", completed.OperationID)
	require.Equal(t, true, completed.Data[streams.AgentEventDataScheduledTurnUncertain])
	require.Equal(t, "text offset gap: expected 0, got 4",
		completed.Data[streams.AgentEventDataScheduledTurnUncertainReason])
	isError, _ := completed.Data["is_error"].(bool)
	require.False(t, isError, "an uncertain automatic terminal must not fail the execution")
}

func TestScheduledTurnFailureKeepsExecutionAvailable(t *testing.T) {
	manager := newIncrementalShellManager(t)
	manager.openCodePluginValidator = &scheduledAdmissionValidator{valid: true}
	require.NoError(t, commitScheduled(t, manager,
		scheduledAdmission("fail-1", 1, opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.turn.started", AutomationID: "aut_fail", Run: 1, InboxID: "inbox_fail",
		})))
	require.NoError(t, commitScheduled(t, manager,
		scheduledAdmission("fail-2", 2, opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.turn.failed", AutomationID: "aut_fail", Run: 1,
			StopReason: "error", Error: "provider failed",
		})))
	events, _, err := manager.deliveryJournal.Replay(context.Background(), "stream", 0, 10)
	require.NoError(t, err)
	require.Len(t, events, 2)
	var terminal adapter.AgentEvent
	require.NoError(t, json.Unmarshal(events[1].Payload, &terminal))
	require.Equal(t, streams.EventTypeComplete, terminal.Type)
	require.Equal(t, "error", terminal.Data["stop_reason"])
	require.Equal(t, "provider failed", terminal.Data["error"])
	isError, _ := terminal.Data["is_error"].(bool)
	require.False(t, isError)
}
