package runtimeflags

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/common/config"
)

func TestConvergenceRetiredSwitchesAreInert(t *testing.T) {
	envByKey := map[string]string{
		"features.dynamicProfileTiers":            "KANDEV_FEATURES_DYNAMIC_PROFILE_TIERS",
		"features.agentBackgroundWork":            "KANDEV_FEATURES_AGENT_BACKGROUND_WORK",
		"features.officeAgentErrorSessionVerdict": "KANDEV_FEATURES_OFFICE_AGENT_ERROR_SESSION_VERDICT",
	}
	stored := make(map[string]bool)
	env := make(map[string]bool)
	for key, name := range envByKey {
		stored[key] = true
		env[name] = false
		if _, ok := DefinitionByKey(key); ok {
			t.Fatalf("retired switch %q is still registered", key)
		}
		found := false
		for _, identity := range retiredRuntimeFlagIdentities {
			if identity.key == key && identity.envVar == envByKey[key] {
				found = true
			}
		}
		if !found {
			t.Fatalf("retired identity %q / %q missing from retired list", key, envByKey[key])
		}
	}
	store := &memoryStore{values: stored}
	svc := NewService(store, Options{
		DefaultValues: stored,
		RuntimeValues: stored,
		EnvValues:     env,
		IsExplicitEnv: func(name string) bool { _, ok := env[name]; return ok },
	})
	states, _, err := svc.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	cfg := &config.Config{}
	ApplyStatesToConfig(cfg, states)
	values := ValuesFromConfig(cfg)
	for key := range envByKey {
		if _, _, err := svc.SetOverride(context.Background(), key, nil); !errors.Is(err, ErrUnknownFlag) || !store.values[key] {
			t.Fatalf("reset retired switch %q: err=%v, stored=%v", key, err, store.values[key])
		}
		for _, state := range states {
			if state.Key == key {
				t.Fatalf("retired switch %q appears in runtime states", key)
			}
		}
		if _, ok := values[key]; ok {
			t.Fatalf("retired switch %q appears in config values", key)
		}
	}
}

func TestConvergenceRetiredKeysStayAbsentFromFeaturesJSON(t *testing.T) {
	encoded, err := json.Marshal(config.FeaturesConfig{})
	if err != nil {
		t.Fatalf("marshal FeaturesConfig: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("unmarshal FeaturesConfig: %v", err)
	}
	for _, key := range []string{"agentBackgroundWork", "dynamicProfileTiers", "officeAgentErrorSessionVerdict"} {
		if _, ok := fields[key]; ok {
			t.Fatalf("retired feature %q remains in /api/v1/features shape", key)
		}
	}
}
