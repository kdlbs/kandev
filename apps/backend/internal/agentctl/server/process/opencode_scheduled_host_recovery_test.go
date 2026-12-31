package process

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type scheduledBindingAdapter struct {
	adapter.AgentAdapter
	binding opencodeplugin.ScheduledTurnBinding
}

func (a *scheduledBindingAdapter) OpenCodePluginScheduledBinding() (
	opencodeplugin.ScheduledTurnBinding, bool,
) {
	return a.binding, true
}

type scheduledHostFixture struct {
	host      *opencodeplugin.Host
	bootstrap opencodeplugin.Bootstrap
}

func startScheduledTurnHost(t *testing.T, committer opencodeplugin.Committer) scheduledHostFixture {
	t.Helper()
	host, err := opencodeplugin.NewHost(opencodeplugin.Options{
		HomeDir:        t.TempDir(),
		ArtifactDir:    t.TempDir(),
		ArtifactHash:   "artifact-hash",
		RuntimeFamily:  "opencode",
		RuntimeVersion: "2.5.1",
		Committer:      committer,
		LeaseID:        "lease-host-recovery",
		Credential:     "credential-host-recovery-0001",
	})
	require.NoError(t, err)
	require.NoError(t, host.Start(context.Background()))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = host.Close(ctx)
	})
	raw, err := os.ReadFile(host.BootstrapPath())
	require.NoError(t, err)
	var bootstrap opencodeplugin.Bootstrap
	require.NoError(t, json.Unmarshal(raw, &bootstrap))
	return scheduledHostFixture{host: host, bootstrap: bootstrap}
}

func scheduledHostHTTP(
	t *testing.T, bootstrap opencodeplugin.Bootstrap, method, path string, body any,
) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(method, bootstrap.Endpoint+path, reader)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer "+bootstrap.Credential)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return response.StatusCode, raw
}

func handshakeScheduledHost(t *testing.T, bootstrap opencodeplugin.Bootstrap) {
	t.Helper()
	status, raw := scheduledHostHTTP(t, bootstrap, http.MethodPost, "/v1/hello",
		opencodeplugin.HelloRequest{
			ProtocolVersion: opencodeplugin.ProtocolVersion,
			LeaseID:         bootstrap.LeaseID,
			ArtifactHash:    bootstrap.ArtifactHash,
			InstanceID:      processPluginInstanceID,
			ProcessID:       processPluginProcessID,
			Directory:       processPluginDirectory,
			Runtime:         opencodeplugin.RuntimeInfo{Family: "opencode", Version: "2.5.1"},
			Behaviors: []opencodeplugin.BehaviorRef{{
				ID: opencodeplugin.BehaviorScheduledTurns, Version: opencodeplugin.ScheduledTurnsVersion,
			}},
		})
	require.Equal(t, http.StatusOK, status, string(raw))
	status, raw = scheduledHostHTTP(t, bootstrap, http.MethodPost,
		"/v1/activate?lease="+bootstrap.LeaseID+"&instanceId="+processPluginInstanceID, nil)
	require.Equal(t, http.StatusOK, status, string(raw))
}

func scheduledHostConfig(t *testing.T, bootstrap opencodeplugin.Bootstrap) opencodeplugin.ConfigResponse {
	t.Helper()
	status, raw := scheduledHostHTTP(t, bootstrap, http.MethodGet,
		"/v1/config?lease="+bootstrap.LeaseID+"&revision=0&instanceId="+processPluginInstanceID, nil)
	require.Equal(t, http.StatusOK, status, string(raw))
	var response opencodeplugin.ConfigResponse
	require.NoError(t, json.Unmarshal(raw, &response))
	return response
}

func scheduledHostEvent(
	t *testing.T, eventID, kind string, sequence uint64, fields map[string]any,
) opencodeplugin.ObservationEnvelope {
	t.Helper()
	payload := map[string]any{"kind": kind}
	for key, value := range fields {
		payload[key] = value
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	return opencodeplugin.ObservationEnvelope{
		EventID:          eventID,
		BehaviorID:       opencodeplugin.BehaviorScheduledTurns,
		BehaviorVersion:  opencodeplugin.ScheduledTurnsVersion,
		Sequence:         sequence,
		NativeSessionID:  "ses-root",
		NativeGeneration: 2,
		Payload:          raw,
	}
}

func postScheduledHostEvents(
	t *testing.T, bootstrap opencodeplugin.Bootstrap, events ...opencodeplugin.ObservationEnvelope,
) opencodeplugin.EventResponse {
	t.Helper()
	status, raw := scheduledHostHTTP(t, bootstrap, http.MethodPost, "/v1/events",
		opencodeplugin.EventRequest{
			ProtocolVersion: opencodeplugin.ProtocolVersion,
			LeaseID:         bootstrap.LeaseID,
			InstanceID:      processPluginInstanceID,
			ProducerID:      "producer-1",
			Events:          events,
		})
	require.Equal(t, http.StatusOK, status, string(raw))
	var response opencodeplugin.EventResponse
	require.NoError(t, json.Unmarshal(raw, &response))
	return response
}

func scheduledHostStartRun(t *testing.T, path string) opencodeplugin.ScheduledTurnBinding {
	t.Helper()
	binding := opencodeplugin.ScheduledTurnBinding{NativeSessionID: "ses-root", NativeGeneration: 2}
	first, _ := openRecoveryManager(t, path)
	firstHost := startScheduledTurnHost(t, first)
	first.syncOpenCodePluginScheduledBinding(firstHost.host,
		&scheduledBindingAdapter{binding: binding})
	handshakeScheduledHost(t, firstHost.bootstrap)
	start := scheduledHostEvent(t, "sched-start", "scheduled.turn.started", 1, map[string]any{
		"automationId": "aut_1", "run": 1, "inboxId": "inbox-1",
	})
	prefix := scheduledHostEvent(t, "sched-prefix", "scheduled.text.delta", 2, map[string]any{
		"automationId": "aut_1", "run": 1,
		"assistantMessageId": "assistant-1", "ordinal": 0, "offset": 0, "delta": "Checking ",
	})
	response := postScheduledHostEvents(t, firstHost.bootstrap, start, prefix)
	require.Empty(t, response.Rejected)
	require.Len(t, response.Accepted, 2)
	require.NoError(t, firstHost.host.Close(context.Background()))
	require.NoError(t, first.closeDeliveryJournal())
	return binding
}

func TestScheduledTurnHostConfigRecoverySignalsAndSettlesOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	binding := scheduledHostStartRun(t, path)

	restarted, guard := openRecoveryManager(t, path)
	host := startScheduledTurnHost(t, restarted)
	handshakeScheduledHost(t, host.bootstrap)
	restarted.syncOpenCodePluginScheduledBinding(host.host,
		&scheduledBindingAdapter{binding: binding})

	events := scheduledJournalEvents(t, restarted)
	require.Len(t, events, 3, "binding recovery must signal uncertainty before any native event")
	require.Equal(t, streams.EventTypeScheduledTurnUncertain, events[2].Type)
	require.Equal(t, "opencode-scheduled:aut_1:1", events[2].OperationID)
	require.Equal(t, opencodeplugin.ScheduledLostOwnershipReason, events[2].Data["reason"])
	stored, _, err := restarted.deliveryJournal.Replay(
		context.Background(), restarted.DeliveryStreamID(), 0, 10,
	)
	require.NoError(t, err)
	require.Equal(t, scheduledRecoveryEventID("ses-root", "aut_1", 1), stored[2].Identity)

	config := scheduledHostConfig(t, host.bootstrap)
	var scheduledConfig opencodeplugin.ScheduledTurnBinding
	require.NoError(t, json.Unmarshal(
		config.Behaviors[opencodeplugin.BehaviorScheduledTurns].Data, &scheduledConfig,
	))
	require.Len(t, scheduledConfig.RecoveredRuns, 1)
	require.Equal(t, "aut_1", scheduledConfig.RecoveredRuns[0].AutomationID)
	require.Equal(t, int64(1), scheduledConfig.RecoveredRuns[0].Run)
	require.Equal(t, map[string]int{"assistant-1:0": 9}, scheduledConfig.RecoveredRuns[0].TextOffsets)
	require.Equal(t, 9, scheduledConfig.RecoveredRuns[0].TextBytes)

	unattributed := postScheduledHostEvents(t, host.bootstrap, scheduledHostEvent(t,
		"sched-unattributed", "scheduled.turn.completed", 3, map[string]any{
			"automationId": "aut_2", "run": 1, "stopReason": "end_turn",
		},
	))
	require.Empty(t, unattributed.Accepted)
	require.Len(t, unattributed.Rejected, 1)
	require.Equal(t, "invalid_observation", unattributed.Rejected[0].Code)
	require.False(t, guard.Active())
	require.Len(t, scheduledJournalEvents(t, restarted), 3)

	suffix := postScheduledHostEvents(t, host.bootstrap, scheduledHostEvent(t,
		"sched-suffix", "scheduled.text.delta", 4, map[string]any{
			"automationId": "aut_1", "run": 1,
			"assistantMessageId": "assistant-1", "ordinal": 0, "offset": 9, "delta": "CI.",
		},
	))
	require.Empty(t, suffix.Rejected)
	require.Len(t, suffix.Accepted, 1)
	require.True(t, guard.Active())

	terminal := postScheduledHostEvents(t, host.bootstrap, scheduledHostEvent(t,
		"sched-end", "scheduled.turn.completed", 5, map[string]any{
			"automationId": "aut_1", "run": 1, "stopReason": "end_turn",
		},
	))
	require.Empty(t, terminal.Rejected)
	require.Len(t, terminal.Accepted, 1)
	require.False(t, guard.Active())

	events = scheduledJournalEvents(t, restarted)
	require.Len(t, events, 5)
	require.Equal(t, []string{
		streams.EventTypeTurnStarted, streams.EventTypeMessageChunk,
		streams.EventTypeScheduledTurnUncertain, streams.EventTypeMessageChunk,
		streams.EventTypeComplete,
	}, []string{events[0].Type, events[1].Type, events[2].Type, events[3].Type, events[4].Type})
	text := events[1].Text + events[3].Text
	require.Equal(t, "Checking CI.", text)
	terminalEvent := events[4]
	require.Equal(t, "opencode-scheduled:aut_1:1", terminalEvent.OperationID)
	require.Equal(t, true, terminalEvent.Data[streams.AgentEventDataScheduledTurnUncertain])
	require.Equal(t, opencodeplugin.ScheduledLostOwnershipReason,
		terminalEvent.Data[streams.AgentEventDataScheduledTurnUncertainReason])

	replay := postScheduledHostEvents(t, host.bootstrap, scheduledHostEvent(t,
		"sched-end", "scheduled.turn.completed", 5, map[string]any{
			"automationId": "aut_1", "run": 1, "stopReason": "end_turn",
		},
	))
	require.Empty(t, replay.Rejected)
	require.Len(t, scheduledJournalEvents(t, restarted), 5)
}

func TestScheduledTurnHostConfigRecoveryDeduplicatesPluginUncertainty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	binding := scheduledHostStartRun(t, path)

	restarted, guard := openRecoveryManager(t, path)
	host := startScheduledTurnHost(t, restarted)
	handshakeScheduledHost(t, host.bootstrap)
	restarted.syncOpenCodePluginScheduledBinding(host.host,
		&scheduledBindingAdapter{binding: binding})
	require.Len(t, scheduledJournalEvents(t, restarted), 3)

	marker := postScheduledHostEvents(t, host.bootstrap, opencodeplugin.ObservationEnvelope{
		EventID:          scheduledRecoveryEventID("ses-root", "aut_1", 1),
		BehaviorID:       opencodeplugin.BehaviorScheduledTurns,
		BehaviorVersion:  opencodeplugin.ScheduledTurnsVersion,
		Sequence:         2,
		NativeSessionID:  "ses-root",
		NativeGeneration: 2,
		Payload: mustJSON(t, map[string]any{
			"kind": "scheduled.turn.uncertain", "automationId": "aut_1", "run": 1,
			"reason": opencodeplugin.ScheduledLostOwnershipReason,
		}),
	})
	require.Empty(t, marker.Rejected)
	require.Len(t, marker.Accepted, 1)
	require.False(t, guard.Active())
	require.Len(t, scheduledJournalEvents(t, restarted), 3)

	terminal := postScheduledHostEvents(t, host.bootstrap, scheduledHostEvent(t,
		"sched-end", "scheduled.turn.completed", 3, map[string]any{
			"automationId": "aut_1", "run": 1, "stopReason": "end_turn",
		},
	))
	require.Empty(t, terminal.Rejected)
	require.Len(t, terminal.Accepted, 1)
	require.False(t, guard.Active())
	events := scheduledJournalEvents(t, restarted)
	require.Len(t, events, 4)
	require.Equal(t, streams.EventTypeComplete, events[3].Type)
	require.Equal(t, true, events[3].Data[streams.AgentEventDataScheduledTurnUncertain])
}

func TestScheduledTurnHostConfigRejectsTerminalWithoutDurableOpenRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	manager, guard := openRecoveryManager(t, path)
	host := startScheduledTurnHost(t, manager)
	handshakeScheduledHost(t, host.bootstrap)
	manager.syncOpenCodePluginScheduledBinding(host.host, &scheduledBindingAdapter{
		binding: opencodeplugin.ScheduledTurnBinding{NativeSessionID: "ses-root", NativeGeneration: 2},
	})
	response := postScheduledHostEvents(t, host.bootstrap, scheduledHostEvent(t,
		"sched-unattributed", "scheduled.turn.completed", 1, map[string]any{
			"automationId": "aut_1", "run": 1, "stopReason": "end_turn",
		},
	))
	require.Empty(t, response.Accepted)
	require.Len(t, response.Rejected, 1)
	require.Equal(t, "admission_revoked", response.Rejected[0].Code)
	require.False(t, guard.Active())
	_, _, err := manager.deliveryJournal.Replay(
		context.Background(), manager.DeliveryStreamID(), 0, 10,
	)
	require.ErrorIs(t, err, journal.ErrStreamNotFound)
}

func TestScheduledTurnAckBeforeLiveTerminal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	manager, guard := openRecoveryManager(t, path)
	require.NoError(t, commitScheduled(t, manager, recoveredScheduledAdmission(
		"sched-start", "scheduled.turn.started", 1, nil,
	)))
	require.True(t, guard.Active())
	require.NoError(t, manager.deliveryJournal.Acknowledge(
		context.Background(), manager.DeliveryStreamID(), 1,
	))
	require.ErrorIs(t, commitScheduled(t, manager, scheduledAdmission(
		"sched-foreign", 2, opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.turn.completed", AutomationID: "aut_2", Run: 1, StopReason: "end_turn",
		},
	)), opencodeplugin.ErrAdmissionRevoked)
	require.True(t, guard.Active())
	require.NoError(t, commitScheduled(t, manager, recoveredScheduledAdmission(
		"sched-end", "scheduled.turn.completed", 2, nil,
	)))
	require.False(t, guard.Active())
	evidence, err := manager.deliveryJournal.OperationEvidence(
		context.Background(), manager.DeliveryStreamID(), "opencode-scheduled:aut_1:1",
	)
	require.NoError(t, err)
	require.True(t, evidence.Started)
	require.True(t, evidence.Terminal)
	events, _, err := manager.deliveryJournal.Replay(
		context.Background(), manager.DeliveryStreamID(), 1, 10,
	)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, streams.EventTypeComplete, events[0].Type)
}

func TestScheduledTurnAckBeforeRestartRebindingRecoversSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	binding := opencodeplugin.ScheduledTurnBinding{NativeSessionID: "ses-root", NativeGeneration: 2}
	first, _ := openRecoveryManager(t, path)
	firstHost := startScheduledTurnHost(t, first)
	first.syncOpenCodePluginScheduledBinding(firstHost.host,
		&scheduledBindingAdapter{binding: binding})
	handshakeScheduledHost(t, firstHost.bootstrap)
	start := scheduledHostEvent(t, "sched-start", "scheduled.turn.started", 1, map[string]any{
		"automationId": "aut_1", "run": 1, "inboxId": "inbox-1",
	})
	prefix := scheduledHostEvent(t, "sched-prefix", "scheduled.text.delta", 2, map[string]any{
		"automationId": "aut_1", "run": 1,
		"assistantMessageId": "assistant-1", "ordinal": 0, "offset": 0, "delta": "Checking ",
	})
	response := postScheduledHostEvents(t, firstHost.bootstrap, start, prefix)
	require.Empty(t, response.Rejected)
	require.NoError(t, first.deliveryJournal.Acknowledge(
		context.Background(), first.DeliveryStreamID(), 2,
	))
	require.NoError(t, firstHost.host.Close(context.Background()))
	require.NoError(t, first.closeDeliveryJournal())

	restarted, guard := openRecoveryManager(t, path)
	host := startScheduledTurnHost(t, restarted)
	handshakeScheduledHost(t, host.bootstrap)
	restarted.syncOpenCodePluginScheduledBinding(host.host,
		&scheduledBindingAdapter{binding: binding})
	config := scheduledHostConfig(t, host.bootstrap)
	var scheduledConfig opencodeplugin.ScheduledTurnBinding
	require.NoError(t, json.Unmarshal(
		config.Behaviors[opencodeplugin.BehaviorScheduledTurns].Data, &scheduledConfig,
	))
	require.Len(t, scheduledConfig.RecoveredRuns, 1)
	require.Equal(t, map[string]int{"assistant-1:0": 9}, scheduledConfig.RecoveredRuns[0].TextOffsets)
	require.Equal(t, 9, scheduledConfig.RecoveredRuns[0].TextBytes)
	evidence, err := restarted.deliveryJournal.OperationEvidence(
		context.Background(), restarted.DeliveryStreamID(), "opencode-scheduled:aut_1:1",
	)
	require.NoError(t, err)
	require.True(t, evidence.Started)
	require.True(t, evidence.Uncertain)
	events, _, err := restarted.deliveryJournal.Replay(
		context.Background(), restarted.DeliveryStreamID(), 2, 10,
	)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, streams.EventTypeScheduledTurnUncertain, events[0].Type)

	suffix := postScheduledHostEvents(t, host.bootstrap, scheduledHostEvent(
		t, "sched-suffix", "scheduled.text.delta", 4, map[string]any{
			"automationId": "aut_1", "run": 1,
			"assistantMessageId": "assistant-1", "ordinal": 0, "offset": 9, "delta": "CI.",
		},
	))
	require.Empty(t, suffix.Rejected)
	require.True(t, guard.Active())
	terminal := postScheduledHostEvents(t, host.bootstrap, scheduledHostEvent(
		t, "sched-end", "scheduled.turn.completed", 5, map[string]any{
			"automationId": "aut_1", "run": 1, "stopReason": "end_turn",
		},
	))
	require.Empty(t, terminal.Rejected)
	require.False(t, guard.Active())
	evidence, err = restarted.deliveryJournal.OperationEvidence(
		context.Background(), restarted.DeliveryStreamID(), "opencode-scheduled:aut_1:1",
	)
	require.NoError(t, err)
	require.True(t, evidence.Terminal)
	require.True(t, evidence.Uncertain)
	events, _, err = restarted.deliveryJournal.Replay(
		context.Background(), restarted.DeliveryStreamID(), 2, 10,
	)
	require.NoError(t, err)
	require.Len(t, events, 3)
	require.Equal(t, []string{
		streams.EventTypeScheduledTurnUncertain, streams.EventTypeMessageChunk, streams.EventTypeComplete,
	}, []string{events[0].Type, events[1].Type, events[2].Type})
}

func TestScheduledTurnAckOfUncertaintyBeforeTerminal(t *testing.T) {
	for _, restart := range []bool{false, true} {
		name := "live"
		if restart {
			name = "restart"
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "delivery.bbolt")
			first, guard := openRecoveryManager(t, path)
			require.NoError(t, commitScheduled(t, first, recoveredScheduledAdmission(
				"sched-start", "scheduled.turn.started", 1, nil,
			)))
			marker := scheduledAdmission("sched-uncertain", 2, opencodeplugin.ScheduledTurnPayload{
				Kind:         opencodeplugin.ScheduledTurnKindUncertain,
				AutomationID: "aut_1", Run: 1, Reason: "initial uncertainty",
			})
			require.NoError(t, commitScheduled(t, first, marker))
			require.NoError(t, first.deliveryJournal.Acknowledge(
				context.Background(), first.DeliveryStreamID(), 2,
			))
			require.True(t, guard.Active())
			manager := first
			if restart {
				require.NoError(t, first.closeDeliveryJournal())
				manager, guard = openRecoveryManager(t, path)
			}
			require.NoError(t, commitScheduled(t, manager, recoveredScheduledAdmission(
				"sched-end", "scheduled.turn.completed", 3, nil,
			)))
			require.False(t, guard.Active())
			evidence, err := manager.deliveryJournal.OperationEvidence(
				context.Background(), manager.DeliveryStreamID(), "opencode-scheduled:aut_1:1",
			)
			require.NoError(t, err)
			require.True(t, evidence.Terminal)
			require.True(t, evidence.Uncertain)
			require.Equal(t, "initial uncertainty", evidence.UncertainReason)
			events, _, err := manager.deliveryJournal.Replay(
				context.Background(), manager.DeliveryStreamID(), 2, 10,
			)
			require.NoError(t, err)
			require.Len(t, events, 1)
			var terminal adapter.AgentEvent
			require.NoError(t, json.Unmarshal(events[0].Payload, &terminal))
			require.Equal(t, true, terminal.Data[streams.AgentEventDataScheduledTurnUncertain])
			require.Equal(t, "initial uncertainty",
				terminal.Data[streams.AgentEventDataScheduledTurnUncertainReason])
		})
	}
}

func TestScheduledTurnFinishedReplayAfterAck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	first, guard := openRecoveryManager(t, path)
	start := recoveredScheduledAdmission("sched-start", "scheduled.turn.started", 1, nil)
	terminal := recoveredScheduledAdmission("sched-end", "scheduled.turn.completed", 2, nil)
	require.NoError(t, commitScheduled(t, first, start))
	require.NoError(t, commitScheduled(t, first, terminal))
	require.False(t, guard.Active())
	require.NoError(t, first.deliveryJournal.Acknowledge(
		context.Background(), first.DeliveryStreamID(), 2,
	))
	require.NoError(t, first.closeDeliveryJournal())

	restarted, guard := openRecoveryManager(t, path)
	require.NoError(t, commitScheduled(t, restarted, start))
	require.False(t, guard.Active())
	require.NoError(t, commitScheduled(t, restarted, terminal))
	require.False(t, guard.Active())
	stream, err := restarted.deliveryJournal.GetStream(
		context.Background(), restarted.DeliveryStreamID(),
	)
	require.NoError(t, err)
	require.EqualValues(t, 2, stream.HighWater)
	require.EqualValues(t, 2, stream.Acknowledged)
	require.EqualValues(t, 0, stream.Bytes)
	require.ErrorIs(t, commitScheduled(t, restarted, recoveredScheduledAdmission(
		"sched-reopen", "scheduled.turn.started", 3, nil,
	)), opencodeplugin.ErrAdmissionRevoked)
	require.False(t, guard.Active())
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	return raw
}
