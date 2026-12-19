package opencodeplugin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func contextWindowStateFor(t *testing.T, binding ContextWindowBinding) any {
	t.Helper()
	raw, err := MarshalContextWindowConfig(binding)
	if err != nil {
		t.Fatal(err)
	}
	state, err := (ContextWindowBehavior{}).DecodeConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func contextEnvelope(eventID string, payload ContextWindowPayload, sequence uint64) ObservationEnvelope {
	raw, _ := json.Marshal(payload)
	return ObservationEnvelope{
		EventID:          eventID,
		BehaviorID:       BehaviorContextWindow,
		BehaviorVersion:  ContextWindowVersion,
		Sequence:         sequence,
		NativeSessionID:  "session-1",
		NativeGeneration: 2,
		Payload:          raw,
	}
}

func validContextPayload() ContextWindowPayload {
	return ContextWindowPayload{
		Kind: ContextWindowKind, TurnID: "turn-1", StepID: "msg-1", StepOrdinal: 1,
		ProviderID: "openai", ModelID: "gpt", Size: 1000, Used: 137,
	}
}

func TestContextWindowBindingConfigAndDisabledState(t *testing.T) {
	behavior := ContextWindowBehavior{}
	state := contextWindowStateFor(t, ContextWindowBinding{
		NativeSessionID: "session-1", NativeGeneration: 2, TurnID: "turn-1",
	})
	encoded, err := behavior.EncodeConfig(state)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"turnId":"turn-1"`) ||
		!strings.Contains(string(encoded), `"nativeGeneration":2`) {
		t.Fatalf("encoded binding = %s", encoded)
	}
	disabled, err := behavior.DecodeConfig(json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := behavior.Admit(disabled, contextEnvelope("evt-1", validContextPayload(), 1)); err == nil {
		t.Fatal("disabled binding accepted a context observation")
	}
	for _, binding := range []ContextWindowBinding{
		{NativeSessionID: "session-1"},
		{NativeSessionID: "session-1", NativeGeneration: 2},
		{NativeSessionID: "session-1", TurnID: "turn-1"},
		{NativeGeneration: 2, TurnID: "turn-1"},
	} {
		if err := binding.Validate(); err == nil {
			t.Fatalf("partial binding accepted: %#v", binding)
		}
	}
}

func TestContextWindowAdmitsMonotonicStepAndRejectsStaleOrder(t *testing.T) {
	behavior := ContextWindowBehavior{}
	state := contextWindowStateFor(t, ContextWindowBinding{
		NativeSessionID: "session-1", NativeGeneration: 2, TurnID: "turn-1",
	})
	first := validContextPayload()
	admission, err := behavior.Admit(state, contextEnvelope("evt-1", first, 1))
	if err != nil {
		t.Fatal(err)
	}
	if admission.ContextWindow == nil || admission.ContextWindow.Used != 137 {
		t.Fatalf("admission = %#v", admission)
	}
	if _, changed := behavior.Retire(state, admission); !changed {
		t.Fatal("accepted context observation did not advance step order")
	}
	if _, err := behavior.Admit(state, contextEnvelope("evt-1b", first, 2)); err == nil {
		t.Fatal("duplicate step ordinal was accepted under a different event id")
	}
	second := validContextPayload()
	second.StepID = "msg-2"
	second.StepOrdinal = 2
	second.Used = 200
	if _, err := behavior.Admit(state, contextEnvelope("evt-2", second, 2)); err != nil {
		t.Fatalf("newer step rejected: %v", err)
	}
	older := validContextPayload()
	older.StepID = "msg-late"
	older.StepOrdinal = 1
	if _, err := behavior.Admit(state, contextEnvelope("evt-late", older, 3)); err == nil {
		t.Fatal("late older step was accepted")
	}
}

func TestContextWindowRejectsForeignTurnSessionAndMalformedCounts(t *testing.T) {
	behavior := ContextWindowBehavior{}
	state := contextWindowStateFor(t, ContextWindowBinding{
		NativeSessionID: "session-1", NativeGeneration: 2, TurnID: "turn-1",
	})
	for name, mutate := range map[string]func(*ObservationEnvelope){
		"foreign session": func(e *ObservationEnvelope) { e.NativeSessionID = "other" },
		"old generation":  func(e *ObservationEnvelope) { e.NativeGeneration = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			envelope := contextEnvelope("evt-foreign", validContextPayload(), 1)
			mutate(&envelope)
			if _, err := behavior.Admit(state, envelope); err == nil {
				t.Fatal("foreign observation was accepted")
			}
		})
	}
	for name, mutate := range map[string]func(*ContextWindowPayload){
		"wrong turn":    func(p *ContextWindowPayload) { p.TurnID = "turn-2" },
		"wrong kind":    func(p *ContextWindowPayload) { p.Kind = "other" },
		"empty step":    func(p *ContextWindowPayload) { p.StepID = " " },
		"zero ordinal":  func(p *ContextWindowPayload) { p.StepOrdinal = 0 },
		"negative size": func(p *ContextWindowPayload) { p.Size = -1 },
		"zero used":     func(p *ContextWindowPayload) { p.Used = 0 },
		"over limit":    func(p *ContextWindowPayload) { p.Used = 1001 },
		"overflow size": func(p *ContextWindowPayload) { p.Size = maxSafeContextCount + 1 },
	} {
		t.Run(name, func(t *testing.T) {
			payload := validContextPayload()
			mutate(&payload)
			if _, err := behavior.Admit(state, contextEnvelope("evt-invalid", payload, 1)); err == nil {
				t.Fatal("invalid context observation was accepted")
			}
		})
	}
}

func helloContextHost(t *testing.T, host *Host, bootstrap Bootstrap) {
	t.Helper()
	body := helloBody(bootstrap, BehaviorRef{ID: BehaviorContextWindow, Version: ContextWindowVersion})
	body.Runtime.Version = "2.5.1"
	status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/hello", body, "")
	if status != http.StatusOK {
		t.Fatalf("hello status = %d, want 200 (%#v)", status, response)
	}
	activateHost(t, host, bootstrap)
}

func TestOpenCodePluginContextWindowHostAcceptsAndRetiresOneObservation(t *testing.T) {
	behavior := ContextWindowBehavior{}
	committer := &fakeCommitter{}
	host, bootstrap, _ := startTestHostWithRegistry(t, committer,
		NewRegistry(behavior),
		func(options *Options) { options.RuntimeVersion = "2.5.1" },
	)
	helloContextHost(t, host, bootstrap)
	raw, err := MarshalContextWindowConfig(ContextWindowBinding{
		NativeSessionID: "session-1", NativeGeneration: 2, TurnID: "turn-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !host.SetBehaviorConfig(BehaviorContextWindow, raw) {
		t.Fatal("context-window config was rejected")
	}
	status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, contextEnvelope("ctx-evt-1", validContextPayload(), 1)), "")
	if status != http.StatusOK {
		t.Fatalf("event status = %d response = %#v", status, response)
	}
	if committer.count() != 1 {
		t.Fatalf("committed observations = %d, want 1", committer.count())
	}
	admissions := committer.snapshot()
	if admissions[0].ContextWindow == nil || admissions[0].ContextWindow.Used != 137 {
		t.Fatalf("admitted payload = %#v", admissions[0])
	}
	// A lost acknowledgement retry returns the receipt without a second commit.
	status, response = doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, contextEnvelope("ctx-evt-1", validContextPayload(), 1)), "")
	if status != http.StatusOK {
		t.Fatalf("retry status = %d response = %#v", status, response)
	}
	if committer.count() != 1 {
		t.Fatalf("retry committed again: %d", committer.count())
	}
	// The accepted step order is retained in behavior state after commit.
	rawState := host.behaviorConfigs[BehaviorContextWindow].state
	next := validContextPayload()
	next.StepID = "msg-2"
	next.StepOrdinal = 2
	next.Used = 200
	if _, err := behavior.Admit(rawState, contextEnvelope("ctx-evt-2", next, 2)); err != nil {
		t.Fatalf("next step rejected after receipt retry: %v", err)
	}
}

func (c *fakeCommitter) snapshot() []Admission {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Admission(nil), c.admissions...)
}

func TestOpenCodePluginContextWindowHostRejectsUnboundOrStalePayload(t *testing.T) {
	behavior := ContextWindowBehavior{}
	committer := &fakeCommitter{}
	host, bootstrap, _ := startTestHostWithRegistry(t, committer, NewRegistry(behavior),
		func(options *Options) { options.RuntimeVersion = "2.5.1" })
	helloContextHost(t, host, bootstrap)
	status, response := doJSON(t, host, bootstrap, http.MethodPost, "/v1/events",
		eventBody(bootstrap, contextEnvelope("ctx-unbound", validContextPayload(), 1)), "")
	if status != http.StatusOK {
		t.Fatalf("status = %d response = %#v", status, response)
	}
	if rejected, _ := response["rejected"].([]any); len(rejected) != 1 {
		t.Fatalf("unbound observation was not rejected once: %#v", response)
	}
	if committer.count() != 0 {
		t.Fatal("unbound observation reached the committer")
	}
}

func TestOpenCodePluginContextWindowConfigRoundTripNativeShape(t *testing.T) {
	raw, err := MarshalContextWindowConfig(ContextWindowBinding{})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "{}" {
		t.Fatalf("disabled binding = %s, want {}", raw)
	}
}
