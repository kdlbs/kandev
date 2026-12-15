package runtimeflags

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/common/config"
)

func TestConvergenceRetiredSwitchesAreInert(t *testing.T) {
	keys := []string{
		"features.dynamicProfileTiers",
		"features.officeAgentErrorSessionVerdict",
	}
	envByKey := map[string]string{
		"features.dynamicProfileTiers":            "KANDEV_FEATURES_DYNAMIC_PROFILE_TIERS",
		"features.officeAgentErrorSessionVerdict": "KANDEV_FEATURES_OFFICE_AGENT_ERROR_SESSION_VERDICT",
	}
	for _, key := range keys {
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
	store := &memoryStore{values: map[string]bool{
		keys[0]: true,
		keys[1]: true,
	}}
	svc := NewService(store, Options{
		DefaultValues: map[string]bool{keys[0]: true, keys[1]: true},
		RuntimeValues: map[string]bool{keys[0]: true, keys[1]: true},
		EnvValues: map[string]bool{
			envByKey[keys[0]]: true,
			envByKey[keys[1]]: true,
		},
		IsExplicitEnv: func(name string) bool {
			return name == envByKey[keys[0]] || name == envByKey[keys[1]]
		},
	})
	states, _, err := svc.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	values := ValuesFromConfig(&config.Config{})
	for _, key := range keys {
		for _, state := range states {
			if state.Key == key {
				t.Fatalf("retired switch %q appears in runtime states", key)
			}
		}
		if _, ok := values[key]; ok {
			t.Fatalf("retired switch %q appears in config values", key)
		}
	}
	cfg := &config.Config{}
	ApplyStatesToConfig(cfg, states)
	if _, ok := ValuesFromConfig(cfg)[keys[0]]; ok {
		t.Fatalf("retired switch %q restored a config field", keys[0])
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
	for _, key := range []string{"dynamicProfileTiers", "officeAgentErrorSessionVerdict"} {
		if _, ok := fields[key]; ok {
			t.Fatalf("retired feature %q remains in /api/v1/features shape", key)
		}
	}
}
