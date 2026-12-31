package opencodeplugin

import (
	"encoding/json"
	"testing"
)

func TestAutomaticControl(t *testing.T) {
	b, ok := ProductionRegistry().Get("automatic-control", 1)
	if !ok {
		t.Fatal("missing automatic control")
	}
	state, err := b.DecodeConfig(json.RawMessage(`{"nativeSessionId":"root","nativeGeneration":2,"revision":3,"mode":"paused"}`))
	if err != nil {
		t.Fatal(err)
	}
	e := ObservationEnvelope{NativeSessionID: "root", NativeGeneration: 2, Payload: json.RawMessage(`{"kind":"control.applied","result":"paused","revision":3,"ordinal":1}`)}
	if _, err = b.Admit(state, e); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*ObservationEnvelope){
		func(e *ObservationEnvelope) { e.NativeSessionID = "other" },
		func(e *ObservationEnvelope) { e.NativeGeneration = 1 },
		func(e *ObservationEnvelope) {
			e.Payload = json.RawMessage(`{"kind":"control.applied","result":"paused","revision":2,"ordinal":1}`)
		},
		func(e *ObservationEnvelope) {
			e.Payload = json.RawMessage(`{"kind":"control.applied","result":"enabled","revision":3,"ordinal":1}`)
		},
	} {
		bad := e
		change(&bad)
		if _, err = b.Admit(state, bad); err == nil {
			t.Fatal("invalid acknowledgement admitted")
		}
	}
}

func TestAutomaticControlWaitsForCurrentLease(t *testing.T) {
	committer := &fakeCommitter{}
	h, boot, _ := startTestHost(t, committer)
	helloHost(t, h, boot, BehaviorRef{ID: BehaviorAutomaticControl, Version: 1})
	activateHost(t, h, boot)
	done := make(chan string, 1)
	go func() {
		result, err := h.Control(t.Context(), AutomaticControlBinding{Mode: "paused", NativeSessionID: "root", NativeGeneration: 2})
		if err != nil {
			result = err.Error()
		}
		done <- result
	}()
	h.mu.Lock()
	epoch := h.instanceEpoch
	h.mu.Unlock()
	cfg, code, ok := h.waitForConfig(t.Context(), 0, testInstanceID, epoch)
	if !ok || code != "" {
		t.Fatalf("missing configuration: ok=%t code=%s", ok, code)
	}
	var binding AutomaticControlBinding
	if err := json.Unmarshal(cfg.Behaviors[BehaviorAutomaticControl].Data, &binding); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(AutomaticControlPayload{Kind: "control.applied", Revision: binding.Revision, Result: "paused", Ordinal: 1})
	event := ObservationEnvelope{EventID: "evt", BehaviorID: BehaviorAutomaticControl, BehaviorVersion: 1, Sequence: 1, NativeSessionID: "root", NativeGeneration: 2, Payload: payload}
	wrong := eventBody(boot, event)
	wrong.LeaseID = "old"
	doJSON(t, h, boot, "POST", "/v1/events", wrong, "")
	select {
	case <-done:
		t.Fatal("old lease acknowledged control")
	default:
	}
	doJSON(t, h, boot, "POST", "/v1/events", eventBody(boot, event), "")
	if result := <-done; result != "paused" || committer.count() != 0 {
		t.Fatalf("unexpected control result %s", result)
	}
}
