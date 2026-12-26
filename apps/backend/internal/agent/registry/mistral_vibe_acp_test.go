package registry

import (
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
)

func TestRegistryLoadDefaultsIncludesMistralVibeACP(t *testing.T) {
	reg := NewRegistry(newTestLogger())
	reg.LoadDefaults()

	ag, ok := reg.Get("mistral-vibe-acp")
	if !ok {
		t.Fatal("expected default agent 'mistral-vibe-acp' to be loaded")
	}
	if ag.ID() != "mistral-vibe-acp" {
		t.Errorf("agent ID = %q, want mistral-vibe-acp", ag.ID())
	}
	if _, ok := ag.(agents.NativeRuntimeVersionAgent); !ok {
		t.Error("mistral-vibe-acp must expose native runtime version probing")
	}
}

func TestMistralVibeACPIsRoutableProvider(t *testing.T) {
	if !IsRoutableProviderID("mistral-vibe-acp") {
		t.Error("IsRoutableProviderID(mistral-vibe-acp) = false, want true")
	}

	// Every routable provider ID must resolve to a registered default agent so
	// office routing never points at an unlaunchable provider.
	reg := NewRegistry(newTestLogger())
	reg.LoadDefaults()
	for _, id := range RoutableProviderIDs {
		if !reg.Exists(id) {
			t.Errorf("routable provider %q has no registered default agent", id)
		}
	}
}
