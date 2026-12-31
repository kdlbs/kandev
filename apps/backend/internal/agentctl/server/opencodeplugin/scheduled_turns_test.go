package opencodeplugin

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func scheduledState(t *testing.T, binding ScheduledTurnBinding) any {
	t.Helper()
	raw, err := MarshalScheduledConfig(binding)
	if err != nil {
		t.Fatal(err)
	}
	state, err := (ScheduledTurnsBehavior{}).DecodeConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func scheduledEnvelope(
	eventID, kind string, payload map[string]any, sequence uint64,
) ObservationEnvelope {
	raw, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	if payload != nil {
		payload["kind"] = kind
		raw, _ = json.Marshal(payload)
	}
	return ObservationEnvelope{
		EventID:          eventID,
		BehaviorID:       BehaviorScheduledTurns,
		BehaviorVersion:  ScheduledTurnsVersion,
		Sequence:         sequence,
		NativeSessionID:  "session-1",
		NativeGeneration: 2,
		Payload:          raw,
	}
}

func scheduledStart(eventID string, sequence uint64) ObservationEnvelope {
	return scheduledEnvelope(eventID, scheduledTurnStarted, map[string]any{
		"automationId": "aut_1", "run": 1, "inboxId": "msg_aut_1_1",
	}, sequence)
}

func TestScheduledTurnsBindingConfigAndDisabledState(t *testing.T) {
	behavior := ScheduledTurnsBehavior{}
	raw, err := MarshalScheduledConfig(ScheduledTurnBinding{
		NativeSessionID: "session-1", NativeGeneration: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := behavior.DecodeConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := behavior.EncodeConfig(state)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"nativeSessionId":"session-1"`) ||
		!strings.Contains(string(encoded), `"nativeGeneration":2`) {
		t.Fatalf("encoded binding = %s", encoded)
	}
	disabled, err := behavior.DecodeConfig(json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := behavior.Admit(disabled, scheduledStart("evt-1", 1)); err == nil {
		t.Fatal("disabled binding accepted a scheduled observation")
	}
	if _, err := MarshalScheduledConfig(ScheduledTurnBinding{NativeSessionID: "session-1"}); err == nil {
		t.Fatal("partial binding was accepted")
	}
}

func TestScheduledTurnsAdmitOrderedRunAndRejectGaps(t *testing.T) {
	behavior := ScheduledTurnsBehavior{}
	state := scheduledState(t, ScheduledTurnBinding{NativeSessionID: "session-1", NativeGeneration: 2})
	steps := []ObservationEnvelope{
		scheduledStart("evt-1", 1),
		scheduledEnvelope("evt-2", scheduledTextDelta, map[string]any{
			"automationId": "aut_1", "run": 1, "assistantMessageId": "msg-1",
			"ordinal": 0, "offset": 0, "delta": "hello",
		}, 2),
		scheduledEnvelope("evt-3", scheduledTextDelta, map[string]any{
			"automationId": "aut_1", "run": 1, "assistantMessageId": "msg-1",
			"ordinal": 0, "offset": 5, "delta": " world",
		}, 3),
		scheduledEnvelope("evt-4", scheduledToolStarted, map[string]any{
			"automationId": "aut_1", "run": 1, "toolCallId": "tool-1",
			"name": "shell", "title": "run checks",
			"input": map[string]any{"command": "echo ok"},
		}, 4),
		// toolName/title keys align with the plugin wire contract below.
		scheduledEnvelope("evt-5", scheduledToolCompleted, map[string]any{
			"automationId": "aut_1", "run": 1, "toolCallId": "tool-1",
			"status": "completed", "output": "ok",
		}, 5),
		scheduledEnvelope("evt-6", scheduledTurnCompleted, map[string]any{
			"automationId": "aut_1", "run": 1, "stopReason": "end_turn",
		}, 6),
	}
	for _, envelope := range steps {
		admission, err := behavior.Admit(state, envelope)
		if err != nil {
			t.Fatalf("Admit(%s) error = %v", envelope.EventID, err)
		}
		if admission.Scheduled == nil {
			t.Fatalf("Admit(%s) omitted scheduled payload", envelope.EventID)
		}
		if envelope.BehaviorID == BehaviorScheduledTurns && envelope.EventID == "evt-5" &&
			(admission.Scheduled.ToolName != "shell" || admission.Scheduled.ToolTitle != "run checks") {
			t.Fatalf("terminal tool lost its identity: %#v", admission.Scheduled)
		}
		next, changed := behavior.Retire(state, admission)
		if !changed {
			t.Fatalf("Retire(%s) did not advance state", envelope.EventID)
		}
		state = next
	}
	if active := state.(*scheduledTurnsState).Active; active != nil {
		t.Fatalf("terminal run remained active: %#v", active)
	}
	gapState := scheduledState(t, ScheduledTurnBinding{NativeSessionID: "session-1", NativeGeneration: 2})
	_, err := behavior.Admit(gapState, scheduledStart("evt-gap-start", 1))
	if err != nil {
		t.Fatal(err)
	}
	gapState, _ = behavior.Retire(gapState, Admission{
		BehaviorID: BehaviorScheduledTurns, Sequence: 1,
		Scheduled: &ScheduledTurnPayload{
			Kind: scheduledTurnStarted, AutomationID: "aut_1", Run: 1, InboxID: "msg_aut_1_1",
		},
	})
	gapAdmission, err := behavior.Admit(gapState, scheduledEnvelope("evt-gap", scheduledTextDelta, map[string]any{
		"automationId": "aut_1", "run": 1, "assistantMessageId": "msg-1",
		"ordinal": 0, "offset": 4, "delta": "late",
	}, 2))
	if err != nil {
		t.Fatalf("offset gap must be admitted as uncertainty, got error = %v", err)
	}
	if gapAdmission.Scheduled == nil || gapAdmission.Scheduled.Kind != ScheduledTurnKindUncertain ||
		!strings.Contains(gapAdmission.Scheduled.Reason, "gap") {
		t.Fatalf("gap admission = %#v, want scheduled uncertainty with reason", gapAdmission.Scheduled)
	}
	gapState, changed := behavior.Retire(gapState, gapAdmission)
	if !changed || !gapState.(*scheduledTurnsState).Active.Uncertain {
		t.Fatalf("gap retirement did not mark active run uncertain: %#v", gapState)
	}
	// Later text/tool observations cannot bypass the gap and must not project.
	if _, err := behavior.Admit(gapState, scheduledEnvelope("evt-gap-after", scheduledTextDelta, map[string]any{
		"automationId": "aut_1", "run": 1, "assistantMessageId": "msg-1",
		"ordinal": 0, "offset": 0, "delta": "late",
	}, 3)); err == nil {
		t.Fatal("observation after an uncertain gap was accepted")
	}
	terminal, err := behavior.Admit(gapState, scheduledEnvelope("evt-gap-complete", scheduledTurnCompleted, map[string]any{
		"automationId": "aut_1", "run": 1, "stopReason": "end_turn",
	}, 4))
	if err != nil {
		t.Fatalf("terminal after gap error = %v", err)
	}
	if !terminal.Uncertain || terminal.UncertainReason == "" {
		t.Fatalf("terminal after gap lost uncertainty: %#v", terminal)
	}
}

func TestScheduledTurnsBoundTerminalTextByUTF8Bytes(t *testing.T) {
	behavior := ScheduledTurnsBehavior{}
	cases := []struct {
		name      string
		kind      string
		field     string
		value     string
		wantError bool
	}{
		{"error at host byte limit", scheduledTurnFailed, "error", strings.Repeat("é", 2048), false},
		{"error over host byte limit", scheduledTurnFailed, "error", strings.Repeat("é", 2048) + "a", true},
		{"reason at host byte limit", scheduledTurnInterrupted, "reason", strings.Repeat("é", 512), false},
		{"reason over host byte limit", scheduledTurnInterrupted, "reason", strings.Repeat("é", 512) + "a", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := scheduledState(t, ScheduledTurnBinding{NativeSessionID: "session-1", NativeGeneration: 2})
			start, err := behavior.Admit(state, scheduledStart("utf8-start", 1))
			if err != nil {
				t.Fatal(err)
			}
			state, _ = behavior.Retire(state, start)
			event := scheduledEnvelope("utf8-terminal", tc.kind, map[string]any{
				"automationId": "aut_1", "run": 1, tc.field: tc.value,
			}, 2)
			_, err = behavior.Admit(state, event)
			if tc.wantError && err == nil {
				t.Fatal("oversized terminal text was accepted")
			}
			if !tc.wantError && err != nil {
				t.Fatalf("bounded terminal text was rejected: %v", err)
			}
		})
	}
}

func TestScheduledTurnsRejectForeignMalformedAndUnauthorizedPayloads(t *testing.T) {
	behavior := ScheduledTurnsBehavior{}
	state := scheduledState(t, ScheduledTurnBinding{NativeSessionID: "session-1", NativeGeneration: 2})
	start := scheduledStart("evt-1", 1)
	start.NativeGeneration = 1
	if _, err := behavior.Admit(state, start); err == nil {
		t.Fatal("foreign natural generation was accepted")
	}
	start = scheduledStart("evt-2", 1)
	start.NativeSessionID = "other"
	if _, err := behavior.Admit(state, start); err == nil {
		t.Fatal("foreign session was accepted")
	}
	invalidKinds := []ObservationEnvelope{
		scheduledEnvelope("evt-3", "permission.request", map[string]any{
			"automationId": "aut_1", "run": 1,
		}, 1),
		scheduledEnvelope("evt-4", scheduledTextDelta, map[string]any{
			"automationId": "aut_1", "run": 1, "assistantMessageId": "msg",
			"ordinal": 0, "offset": 0, "delta": "x",
		}, 1),
		scheduledEnvelope("evt-5", scheduledTurnStarted, map[string]any{
			"automationId": "aut_1", "run": 1,
		}, 1),
	}
	for _, event := range invalidKinds {
		if _, err := behavior.Admit(state, event); err == nil {
			t.Fatalf("Admit(%s %s) accepted malformed payload", event.EventID, event.BehaviorID)
		}
	}
	admission, err := behavior.Admit(state, scheduledStart("evt-6", 1))
	if err != nil {
		t.Fatal(err)
	}
	state, _ = behavior.Retire(state, admission)
	if _, err := behavior.Admit(state, scheduledStart("evt-7", 2)); err == nil {
		t.Fatal("overlapping run start was accepted")
	}
	gapAdmission, err := behavior.Admit(state, scheduledEnvelope("evt-8", scheduledToolCompleted, map[string]any{
		"automationId": "aut_1", "run": 1, "toolCallId": "missing",
		"status": "completed", "output": "nope",
	}, 2))
	if err != nil {
		t.Fatalf("tool terminal without a started call error = %v", err)
	}
	if gapAdmission.Scheduled == nil || gapAdmission.Scheduled.Kind != ScheduledTurnKindUncertain ||
		!strings.Contains(gapAdmission.Scheduled.Reason, "tool terminal") {
		t.Fatalf("tool terminal without a started call admission = %#v", gapAdmission.Scheduled)
	}
}

func TestScheduledTurnsRecoveredBindingRestoresOpenRunState(t *testing.T) {
	behavior := ScheduledTurnsBehavior{}
	recoveredBinding := ScheduledTurnBinding{
		NativeSessionID: "session-1", NativeGeneration: 2,
		RecoveredRuns: []ScheduledRecoveredRun{{
			AutomationID: "aut_1", Run: 1,
			TextOffsets: map[string]int{"assistant-1:0": 9}, TextBytes: 9,
		}},
	}
	state := scheduledState(t, recoveredBinding)
	suffix := scheduledEnvelope("recovered-suffix", scheduledTextDelta, map[string]any{
		"automationId": "aut_1", "run": 1, "assistantMessageId": "assistant-1",
		"ordinal": 0, "offset": 9, "delta": "CI.",
	}, 2)
	admission, err := behavior.Admit(state, suffix)
	if err != nil {
		t.Fatalf("recovered suffix error = %v", err)
	}
	state, _ = behavior.Retire(state, admission)

	unattributed := scheduledEnvelope("recovered-unattributed", scheduledTurnCompleted, map[string]any{
		"automationId": "aut_2", "run": 1, "stopReason": "end_turn",
	}, 3)
	if _, err := behavior.Admit(state, unattributed); err == nil {
		t.Fatal("recovered binding accepted a terminal for an unrelated run")
	}

	terminal := scheduledEnvelope("recovered-end", scheduledTurnCompleted, map[string]any{
		"automationId": "aut_1", "run": 1, "stopReason": "end_turn",
	}, 3)
	admission, err = behavior.Admit(state, terminal)
	if err != nil {
		t.Fatalf("recovered terminal error = %v", err)
	}
	if !admission.Uncertain || admission.UncertainReason != ScheduledLostOwnershipReason {
		t.Fatalf("recovered terminal uncertainty = %t %q", admission.Uncertain, admission.UncertainReason)
	}
	state, _ = behavior.Retire(state, admission)
	raw, err := behavior.EncodeConfig(state)
	if err != nil {
		t.Fatalf("encode retired config: %v", err)
	}
	if strings.Contains(string(raw), "recoveredRuns") {
		t.Fatalf("retired recovered config still contains open runs: %s", raw)
	}

	fresh := scheduledState(t, ScheduledTurnBinding{NativeSessionID: "session-1", NativeGeneration: 2})
	freshAdmission, err := behavior.Admit(fresh, terminal)
	if err != nil {
		t.Fatalf("fresh terminal admission error = %v", err)
	}
	if !freshAdmission.Uncertain || freshAdmission.UncertainReason != ScheduledLostOwnershipReason {
		t.Fatalf("fresh terminal must stay uncertain until durable evidence: %#v", freshAdmission)
	}
	malformed := scheduledEnvelope("fresh-malformed", scheduledTurnCompleted, map[string]any{
		"run": 1, "stopReason": "end_turn",
	}, 4)
	if _, err := behavior.Admit(fresh, malformed); err == nil {
		t.Fatal("fresh binding accepted an unattributed terminal without automation identity")
	}
	foreign := scheduledEnvelope("fresh-foreign", scheduledTurnCompleted, map[string]any{
		"automationId": "aut_1", "run": 1, "stopReason": "end_turn",
	}, 4)
	foreign.NativeGeneration = 3
	if _, err := behavior.Admit(fresh, foreign); err == nil {
		t.Fatal("fresh binding accepted a terminal from a foreign native generation")
	}
}

func TestScheduledTurnsRecoveredBindingAcceptsUncertaintyWithoutNativeEvents(t *testing.T) {
	behavior := ScheduledTurnsBehavior{}
	recoveredBinding := ScheduledTurnBinding{
		NativeSessionID: "session-1", NativeGeneration: 2,
		RecoveredRuns: []ScheduledRecoveredRun{{AutomationID: "aut_1", Run: 1}},
	}
	state := scheduledState(t, recoveredBinding)
	marker := scheduledEnvelope("recovered-marker", ScheduledTurnKindUncertain, map[string]any{
		"automationId": "aut_1", "run": 1, "reason": ScheduledLostOwnershipReason,
	}, 1)
	admission, err := behavior.Admit(state, marker)
	if err != nil {
		t.Fatalf("recovered uncertainty marker error = %v", err)
	}
	state, _ = behavior.Retire(state, admission)

	lateText := scheduledEnvelope("recovered-late-text", scheduledTextDelta, map[string]any{
		"automationId": "aut_1", "run": 1, "assistantMessageId": "assistant-1",
		"ordinal": 0, "offset": 0, "delta": "late",
	}, 2)
	if _, err := behavior.Admit(state, lateText); err == nil {
		t.Fatal("uncertain recovered run accepted late text")
	}
	terminal := scheduledEnvelope("recovered-terminal", scheduledTurnCompleted, map[string]any{
		"automationId": "aut_1", "run": 1, "stopReason": "end_turn",
	}, 2)
	admission, err = behavior.Admit(state, terminal)
	if err != nil {
		t.Fatalf("recovered terminal after marker error = %v", err)
	}
	if !admission.Uncertain || admission.UncertainReason != ScheduledLostOwnershipReason {
		t.Fatalf("terminal after recovered marker uncertainty = %t %q",
			admission.Uncertain, admission.UncertainReason)
	}
}

func TestOpenCodePluginScheduledHostCommitsOnceAndRejectsInvalidEvents(t *testing.T) {
	committer := &fakeCommitter{}
	host, bootstrap, _ := startTestHost(t, committer)
	helloHost(t, host, bootstrap,
		BehaviorRef{ID: BehaviorShellOutcomes, Version: ShellOutcomesVersion},
		BehaviorRef{ID: BehaviorScheduledTurns, Version: ScheduledTurnsVersion},
	)
	activateHost(t, host, bootstrap)
	bindingRaw, err := MarshalScheduledConfig(ScheduledTurnBinding{
		NativeSessionID: "session-1", NativeGeneration: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !host.SetBehaviorConfig(BehaviorScheduledTurns, bindingRaw) {
		t.Fatal("scheduled binding config was not stored")
	}
	events := []ObservationEnvelope{
		scheduledStart("evt-1", 1),
		scheduledEnvelope("evt-2", scheduledTextDelta, map[string]any{
			"automationId": "aut_1", "run": 1, "assistantMessageId": "msg-1",
			"ordinal": 0, "offset": 0, "delta": "Checking CI",
		}, 2),
		scheduledEnvelope("evt-3", scheduledTurnCompleted, map[string]any{
			"automationId": "aut_1", "run": 1, "stopReason": "end_turn",
		}, 3),
	}
	status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, events...), "")
	if status != http.StatusOK || len(response["accepted"].([]any)) != 3 || committer.count() != 3 {
		t.Fatalf("scheduled batch status=%d response=%#v count=%d", status, response, committer.count())
	}
	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, events...), "")
	if status != http.StatusOK || len(response["accepted"].([]any)) != 3 || committer.count() != 3 {
		t.Fatalf("duplicate batch status=%d response=%#v count=%d", status, response, committer.count())
	}
	conflict := scheduledEnvelope("evt-1", scheduledTurnStarted, map[string]any{
		"automationId": "aut_1", "run": 9, "inboxId": "msg_aut_1_1",
	}, 1)
	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, conflict), "")
	if status != http.StatusOK || committer.count() != 3 {
		t.Fatalf("conflicting duplicate status=%d response=%#v count=%d", status, response, committer.count())
	}
	if rejected, _ := response["rejected"].([]any); len(rejected) != 1 {
		t.Fatalf("conflicting duplicate rejected = %#v", response["rejected"])
	}

	// Unauthorized credentials and malformed payloads have no effects.
	status, _ = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, scheduledStart("evt-auth", 4)), "wrong-credential-000")
	if status != http.StatusUnauthorized || committer.count() != 3 {
		t.Fatalf("unauthorized event status=%d count=%d", status, committer.count())
	}
	permission := scheduledEnvelope("evt-perm", "permission.request", map[string]any{
		"automationId": "aut_1", "run": 1,
	}, 4)
	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, permission), "")
	if status != http.StatusOK || committer.count() != 3 {
		t.Fatalf("permission payload status=%d response=%#v count=%d", status, response, committer.count())
	}
	if rejected, _ := response["rejected"].([]any); len(rejected) != 1 {
		t.Fatalf("permission payload rejected = %#v", response["rejected"])
	}
	startAnother := scheduledEnvelope("evt-start-2", scheduledTurnStarted, map[string]any{
		"automationId": "aut_2", "run": 1, "inboxId": "msg_aut_2_1",
	}, 4)
	status, _ = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, startAnother), "")
	if status != http.StatusOK {
		t.Fatalf("second scheduled start status = %d", status)
	}
	gap := scheduledEnvelope("evt-gap", scheduledTextDelta, map[string]any{
		"automationId": "aut_2", "run": 1, "assistantMessageId": "msg-gap",
		"ordinal": 0, "offset": 3, "delta": "late",
	}, 5)
	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, gap), "")
	if status != http.StatusOK || committer.count() != 5 {
		t.Fatalf("gap payload status=%d response=%#v count=%d", status, response, committer.count())
	}
	if rejected, _ := response["rejected"].([]any); len(rejected) != 0 {
		t.Fatalf("gap payload rejected = %#v", response["rejected"])
	}
	committer.mu.Lock()
	gapAdmission := committer.admissions[len(committer.admissions)-1]
	committer.mu.Unlock()
	if gapAdmission.Scheduled == nil || gapAdmission.Scheduled.Kind != ScheduledTurnKindUncertain {
		t.Fatalf("gap admission = %#v, want scheduled uncertainty", gapAdmission.Scheduled)
	}
	uncertainComplete := scheduledEnvelope("evt-gap-complete", scheduledTurnCompleted, map[string]any{
		"automationId": "aut_2", "run": 1, "stopReason": "end_turn",
	}, 6)
	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, uncertainComplete), "")
	if status != http.StatusOK || committer.count() != 6 {
		t.Fatalf("uncertain complete status=%d response=%#v count=%d", status, response, committer.count())
	}
	committer.mu.Lock()
	terminalAdmission := committer.admissions[len(committer.admissions)-1]
	committer.mu.Unlock()
	if !terminalAdmission.Uncertain {
		t.Fatalf("terminal after gap lost uncertainty: %#v", terminalAdmission)
	}

	status, config := doJSON(t, host, bootstrap, http.MethodGet,
		"/v1/config?lease="+bootstrap.LeaseID+"&revision=0&instanceId="+testInstanceID, nil, "")
	if status != http.StatusOK {
		t.Fatalf("config status = %d", status)
	}
	if revision, _ := config["revision"].(float64); revision != 1 {
		t.Fatalf("config revision = %v, want unchanged launch binding revision 1", config["revision"])
	}
}

func TestOpenCodePluginScheduledHostConfigRevocationStopsBinding(t *testing.T) {
	committer := &fakeCommitter{}
	host, bootstrap, _ := startTestHost(t, committer)
	helloHost(t, host, bootstrap,
		BehaviorRef{ID: BehaviorScheduledTurns, Version: ScheduledTurnsVersion},
	)
	activateHost(t, host, bootstrap)
	bindingRaw, _ := MarshalScheduledConfig(ScheduledTurnBinding{
		NativeSessionID: "session-1", NativeGeneration: 2,
	})
	if !host.SetBehaviorConfig(BehaviorScheduledTurns, bindingRaw) {
		t.Fatal("scheduled binding config was not stored")
	}
	disabledRaw, err := MarshalScheduledConfig(ScheduledTurnBinding{})
	if err != nil {
		t.Fatal(err)
	}
	host.RevokeBehaviorConfig(BehaviorScheduledTurns, disabledRaw)
	status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, scheduledStart("evt-1", 1)), "")
	if status != http.StatusOK || committer.count() != 0 {
		t.Fatalf("revoked binding accepted event: status=%d response=%#v count=%d", status, response, committer.count())
	}
	_ = context.Background()
}
