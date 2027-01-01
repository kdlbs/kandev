package runtimeflags

import (
	"testing"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/profiles"
)

// @covers AC-PLATFORM-ROLLOUT-001.1
func TestInboxRollout(t *testing.T) {
	for _, profile := range []struct{ name, dev, e2e, want string }{
		{"prod", "false", "false", "false"}, {"dev", "true", "false", "true"}, {"e2e", "false", "true", "true"},
	} {
		t.Run(profile.name, func(t *testing.T) {
			t.Setenv("KANDEV_DEBUG_DEV_MODE", profile.dev)
			t.Setenv("KANDEV_E2E_MOCK", profile.e2e)
			defaults, err := profiles.FeatureFlagDefaults()
			if err != nil || defaults["needs_you_inbox"] != profile.want {
				t.Fatalf("needs_you_inbox default = %q, err = %v; want %q", defaults["needs_you_inbox"], err, profile.want)
			}
		})
	}
}

// @covers AC-PLATFORM-ROLLOUT-001.2
func TestInboxOverrides(t *testing.T) {
	assertOverrideLifecycle(t, "features.needsYouInbox", "KANDEV_FEATURES_NEEDS_YOU_INBOX", false)
}

// @covers AC-PLATFORM-ROLLOUT-003.1, AC-PLATFORM-ROLLOUT-003.2
func TestInstallationControlsOverrides(t *testing.T) {
	for _, tc := range []struct {
		key, envVar string
		defaultOn   bool
	}{
		{"features.auth", "KANDEV_FEATURES_AUTH", false},
		{"features.sshConnectionManager", "KANDEV_FEATURES_SSH_CONNECTION_MANAGER", true},
		{"features.canvases", "KANDEV_FEATURES_CANVASES", true},
	} {
		t.Run(tc.key, func(t *testing.T) {
			assertOverrideLifecycle(t, tc.key, tc.envVar, tc.defaultOn)
		})
	}
}

func assertDefaultOnEverywhere(t *testing.T, name string) {
	t.Helper()
	for _, profile := range []struct{ name, dev, e2e string }{
		{"prod", "false", "false"}, {"dev", "true", "false"}, {"e2e", "false", "true"},
	} {
		t.Run(profile.name, func(t *testing.T) {
			t.Setenv("KANDEV_DEBUG_DEV_MODE", profile.dev)
			t.Setenv("KANDEV_E2E_MOCK", profile.e2e)
			defaults, err := profiles.FeatureFlagDefaults()
			if err != nil || defaults[name] != "true" {
				t.Fatalf("%s default = %q, err = %v", name, defaults[name], err)
			}
		})
	}
}

// assertOverrideLifecycle pins the precedence a saved choice and an
// environment lock keep over the shipped default, and that reset restores it.
func assertOverrideLifecycle(t *testing.T, key, envVar string, defaultOn bool) {
	t.Helper()
	ctx := t.Context()
	store := newTestStore(t)
	preserveEnv(t, envVar)
	opts := func(env map[string]bool) Options {
		cfg := &config.Config{}
		ApplyStatesToConfig(cfg, []RuntimeFlagState{{Key: key, EffectiveValue: defaultOn}})
		options := OptionsFromConfig(cfg)
		options.EnvValues = env
		options.IsExplicitEnv = func(name string) bool {
			_, ok := env[name]
			return ok
		}
		return options
	}
	state := func(env map[string]bool) RuntimeFlagState {
		states, err := NewService(store, opts(env)).ListStates(ctx)
		if err != nil {
			t.Fatalf("list states: %v", err)
		}
		for _, s := range states {
			if s.Key == key {
				return s
			}
		}
		t.Fatalf("flag %q missing", key)
		return RuntimeFlagState{}
	}

	if got := state(nil); got.EffectiveValue != defaultOn {
		t.Fatalf("clean effective = %v, want %v", got.EffectiveValue, defaultOn)
	}
	if err := store.SetOverride(ctx, key, !defaultOn); err != nil {
		t.Fatalf("save override: %v", err)
	}
	if got := state(nil); got.EffectiveValue == defaultOn {
		t.Fatal("saved choice did not override the default")
	}
	if got := state(map[string]bool{envVar: defaultOn}); got.EffectiveValue != defaultOn || !got.EnvLocked {
		t.Fatalf("locked state = %+v, want the locked env value", got)
	}
	if err := store.DeleteOverride(ctx, key); err != nil {
		t.Fatalf("reset override: %v", err)
	}
	if got := state(nil); got.EffectiveValue != defaultOn {
		t.Fatalf("reset effective = %v, want %v", got.EffectiveValue, defaultOn)
	}
}

func TestWorkbenchShipsOffEverywhere(t *testing.T) {
	for _, profile := range []struct{ name, dev, e2e string }{
		{"prod", "false", "false"}, {"dev", "true", "false"}, {"e2e", "false", "true"},
	} {
		t.Run(profile.name, func(t *testing.T) {
			t.Setenv("KANDEV_DEBUG_DEV_MODE", profile.dev)
			t.Setenv("KANDEV_E2E_MOCK", profile.e2e)
			defaults, err := profiles.FeatureFlagDefaults()
			if err != nil || defaults["workbench"] != "false" {
				t.Fatalf("workbench default = %q, err = %v", defaults["workbench"], err)
			}
		})
	}
	assertOverrideLifecycle(t, "features.workbench", "KANDEV_FEATURES_WORKBENCH", false)
}
