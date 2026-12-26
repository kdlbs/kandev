package lifecycle

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestOriginalConfigurationSnapshotExcludesProviderDefaultsForDifferentProfileModel(t *testing.T) {
	providerDefault := &CachedModelState{
		CurrentModelID: "mock-fast",
		Models:         []streams.SessionModelInfo{{ModelID: "mock-fast"}, {ModelID: "mock-smart"}},
		ConfigOptions: []streams.ConfigOption{
			{Type: "select", ID: "model", Category: "model", CurrentValue: "mock-fast"},
			{Type: "select", ID: "reasoning_effort", CurrentValue: "medium"},
		},
		ConfigOptionsSettled: true,
	}
	applied := &CachedModelState{
		CurrentModelID: "mock-fast",
		ConfigOptions: []streams.ConfigOption{
			{Type: "select", ID: "reasoning_effort", CurrentValue: "medium"},
		},
	}
	model, state := originalConfigurationSnapshot("mock-fast", "mock-fast", "mock-smart", providerDefault, applied)
	if model != "mock-smart" {
		t.Fatalf("original model = %q, want mock-smart", model)
	}
	if state == nil || state.CurrentModelID != "mock-smart" {
		t.Fatalf("original state = %+v, want mock-smart without provider-default options", state)
	}
	if len(state.ConfigOptions) != 0 || state.ConfigOptionsSettled || state.ConfigOptionsComplete {
		t.Fatalf("original options = %#v settled=%v complete=%v, want unverified provider defaults omitted", state.ConfigOptions, state.ConfigOptionsSettled, state.ConfigOptionsComplete)
	}
	if len(providerDefault.ConfigOptions) != 2 || providerDefault.CurrentModelID != "mock-fast" {
		t.Fatalf("pre-rule state mutated: %+v", providerDefault)
	}

	eventBus := &MockEventBusWithTracking{}
	log := newSessionTestLogger()
	publisher := NewEventPublisher(eventBus, log)
	sm := NewSessionManager(log, nil)
	sm.SetDependencies(publisher, nil, nil, nil)
	execution := &AgentExecution{ID: "exec-1", TaskID: "task-1", SessionID: "session-1"}
	sm.publishOriginalConfigOptionsWithState(execution, "acp-session-1", model, nil, state)
	events := eventBus.getStreamEvents()
	if len(events) != 1 || events[0].Data == nil {
		t.Fatalf("events = %#v, want one original snapshot event", events)
	}
	payload := events[0].Data
	if payload.CurrentModelID != "mock-smart" {
		t.Fatalf("event model = %q, want mock-smart", payload.CurrentModelID)
	}
	if got := configValueByID(payload.OriginalConfigCandidate, "reasoning_effort"); got != "" {
		t.Fatalf("event effort = %q, want unverified mock-fast default omitted", got)
	}
}

func TestOriginalConfigurationSnapshotKeepsProviderDefaultWhenProfileHasNoModel(t *testing.T) {
	providerDefault := &CachedModelState{
		CurrentModelID: "provider-default",
		Models:         []streams.SessionModelInfo{{ModelID: "provider-default"}},
		ConfigOptions: []streams.ConfigOption{
			{Type: "select", ID: "model", Category: "model", CurrentValue: "provider-default"},
			{Type: "select", ID: "reasoning_effort", CurrentValue: "medium"},
		},
		ConfigOptionsSettled: true,
	}
	applied := &CachedModelState{
		CurrentModelID: "runtime-model",
		ConfigOptions: []streams.ConfigOption{
			{Type: "select", ID: "reasoning_effort", CurrentValue: "high"},
		},
	}
	model, state := originalConfigurationSnapshot("runtime-model", "runtime-model", "", providerDefault, applied)
	if model != "" {
		t.Fatalf("original model = %q, want empty so publisher uses provider default", model)
	}
	if state == nil || state.CurrentModelID != "provider-default" ||
		configValueByID(state.ConfigOptions, "reasoning_effort") != "medium" {
		t.Fatalf("original state = %+v, want untouched provider-default state", state)
	}

	eventBus := &MockEventBusWithTracking{}
	log := newSessionTestLogger()
	publisher := NewEventPublisher(eventBus, log)
	sm := NewSessionManager(log, nil)
	sm.SetDependencies(publisher, nil, nil, nil)
	execution := &AgentExecution{ID: "exec-1", TaskID: "task-1", SessionID: "session-1"}
	sm.publishOriginalConfigOptionsWithState(execution, "acp-session-1", model, nil, state)
	event := eventBus.getStreamEvents()[0].Data
	if event.CurrentModelID != "provider-default" ||
		configValueByID(event.OriginalConfigCandidate, "reasoning_effort") != "medium" {
		t.Fatalf("event = %+v, want provider-default/medium", event)
	}
}

func TestOriginalConfigurationSnapshotKeepsAppliedStateWithoutRuntimeModelOverride(t *testing.T) {
	applied := &CachedModelState{
		CurrentModelID: "profile-model",
		ConfigOptions: []streams.ConfigOption{
			{Type: "select", ID: "model", Category: "model", CurrentValue: "profile-model"},
			{Type: "select", ID: "reasoning_effort", CurrentValue: "high"},
		},
		ConfigOptionsSettled: true,
	}
	model, state := originalConfigurationSnapshot("profile-model", "", "profile-model", nil, applied)
	if model != "profile-model" || state != applied {
		t.Fatalf("snapshot = %q %p, want applied profile state %p", model, state, applied)
	}
	if state.ConfigOptions[1].CurrentValue != "high" {
		t.Fatalf("options = %+v, want applied profile option retained", state.ConfigOptions)
	}
}

func TestOriginalConfigurationSnapshotKeepsObservedPreRuleOptionsForMatchingModel(t *testing.T) {
	preRule := &CachedModelState{
		CurrentModelID: "mock-smart",
		ConfigOptions: []streams.ConfigOption{
			{Type: "select", ID: "model", Category: "model", CurrentValue: "mock-smart"},
			{Type: "select", ID: "reasoning_effort", CurrentValue: "high"},
		},
	}
	model, state := originalConfigurationSnapshot("mock-fast", "mock-fast", "mock-smart", preRule, nil)
	if model != "mock-smart" || state == nil || state.CurrentModelID != "mock-smart" {
		t.Fatalf("snapshot = %q %+v, want mock-smart with observed pre-rule state", model, state)
	}
	if got := configValueByID(state.ConfigOptions, "reasoning_effort"); got != "high" {
		t.Fatalf("observed effort = %q, want high for matching pre-rule model", got)
	}
}
