package runtimeflags

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/config"
)

type memoryStore struct {
	values map[string]bool
}

func (m *memoryStore) ListOverrides(context.Context) (map[string]bool, error) {
	out := make(map[string]bool, len(m.values))
	for k, v := range m.values {
		out[k] = v
	}
	return out, nil
}

func (m *memoryStore) SetOverride(_ context.Context, key string, value bool) error {
	if m.values == nil {
		m.values = map[string]bool{}
	}
	m.values[key] = value
	return nil
}

func (m *memoryStore) DeleteOverride(_ context.Context, key string) error {
	delete(m.values, key)
	return nil
}

func (m *memoryStore) ApplyOverrides(_ context.Context, set map[string]bool, remove []string) error {
	if m.values == nil {
		m.values = map[string]bool{}
	}
	for key, value := range set {
		m.values[key] = value
	}
	for _, key := range remove {
		delete(m.values, key)
	}
	return nil
}

func (m *memoryStore) SetOverrideValidated(
	_ context.Context, key string, value *bool, validate func(map[string]bool) error,
) error {
	proposed := make(map[string]bool, len(m.values)+1)
	for k, v := range m.values {
		proposed[k] = v
	}
	if value == nil {
		delete(proposed, key)
	} else {
		proposed[key] = *value
	}
	if validate != nil {
		if err := validate(proposed); err != nil {
			return err
		}
	}
	m.values = proposed
	return nil
}

func TestServiceOverrideWinsOverProfileDefault(t *testing.T) {
	svc := NewService(&memoryStore{values: map[string]bool{"features.office": true}}, Options{
		DefaultValues: map[string]bool{"features.office": false},
		RuntimeValues: map[string]bool{"features.office": false},
		IsExplicitEnv: func(string) bool { return false },
	})
	states, err := svc.ListStates(context.Background())
	if err != nil {
		t.Fatalf("ListStates: %v", err)
	}
	office := stateByKey(t, states, "features.office")
	if !office.EffectiveValue {
		t.Fatal("EffectiveValue = false, want true")
	}
	if office.Source != SourceOverride {
		t.Fatalf("Source = %q, want %q", office.Source, SourceOverride)
	}
	if !office.RequiresRestartToApply {
		t.Fatal("RequiresRestartToApply = false, want true")
	}
}

func TestServiceSetOverrideRequiresLocalSSOAuthorityForAuthBoundaries(t *testing.T) {
	store := &memoryStore{values: map[string]bool{"features.auth": true, "features.multiTenancy": false}}
	svc := NewService(store, Options{})
	svc.SetSSOControlGuard(func(context.Context, authn.Identity) (bool, bool, error) {
		return true, false, nil
	})
	ctx := authn.WithIdentity(context.Background(), authn.Identity{
		UserID: "mapped-admin", Role: authn.RoleAdmin, MappedOrgAdmin: true,
	})
	for _, key := range []string{"features.auth", "features.multiTenancy"} {
		value := false
		if _, _, err := svc.SetOverride(ctx, key, &value); err != ErrSSOControlDenied {
			t.Errorf("SetOverride(%q) = %v, want ErrSSOControlDenied", key, err)
		}
	}
	if !store.values["features.auth"] || store.values["features.multiTenancy"] {
		t.Fatalf("denied auth-boundary override changed persisted state: %v", store.values)
	}
}

func TestServiceSetOverrideUsesTransactionalSSOControlGuard(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.SetOverride(ctx, "features.auth", true); err != nil {
		t.Fatalf("seed features.auth: %v", err)
	}
	svc := NewService(store, Options{})
	nonTxCalls := 0
	svc.SetSSOControlGuard(func(context.Context, authn.Identity) (bool, bool, error) {
		nonTxCalls++
		return true, true, nil
	})
	txCalls := 0
	svc.SetSSOControlTxGuard(func(_ context.Context, tx *sqlx.Tx, _ authn.Identity) (bool, bool, error) {
		if tx == nil {
			t.Fatal("expected active writer transaction in SSO control tx guard")
		}
		txCalls++
		return true, false, nil
	})
	authCtx := authn.WithIdentity(ctx, authn.Identity{UserID: "operator-1", Role: authn.RoleAdmin})
	disable := false
	if _, _, err := svc.SetOverride(authCtx, "features.auth", &disable); !errors.Is(err, ErrSSOControlDenied) {
		t.Fatalf("SetOverride with denied tx guard = %v, want ErrSSOControlDenied", err)
	}
	if txCalls != 1 || nonTxCalls != 0 {
		t.Fatalf("guard calls tx=%d nonTx=%d, want 1/0", txCalls, nonTxCalls)
	}
	overrides, err := store.ListOverrides(ctx)
	if err != nil {
		t.Fatalf("ListOverrides: %v", err)
	}
	if !overrides["features.auth"] {
		t.Fatalf("denied transactional override changed features.auth: %v", overrides)
	}
}

func TestServiceExplicitEnvLocksOverride(t *testing.T) {
	svc := NewService(&memoryStore{values: map[string]bool{"features.office": false}}, Options{
		DefaultValues: map[string]bool{"features.office": false},
		RuntimeValues: map[string]bool{"features.office": true},
		EnvValues:     map[string]bool{"KANDEV_FEATURES_OFFICE": true},
		IsExplicitEnv: func(name string) bool { return name == "KANDEV_FEATURES_OFFICE" },
	})
	states, err := svc.ListStates(context.Background())
	if err != nil {
		t.Fatalf("ListStates: %v", err)
	}
	office := stateByKey(t, states, "features.office")
	if !office.EffectiveValue {
		t.Fatal("EffectiveValue = false, want true")
	}
	if office.Source != SourceEnv {
		t.Fatalf("Source = %q, want %q", office.Source, SourceEnv)
	}
	if !office.EnvLocked {
		t.Fatal("EnvLocked = false, want true")
	}
}

func TestServiceIgnoresRetiredAgentDefaultOverridesAndEnv(t *testing.T) {
	ctx := t.Context()
	store := &memoryStore{values: map[string]bool{
		"features.acpV2":          false,
		"features.opencodePlugin": false,
	}}
	options := OptionsFromConfig(&config.Config{})
	options.IsExplicitEnv = func(string) bool { return false }
	states, err := NewService(store, options).ListStates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"features.acpV2", "features.opencodePlugin"} {
		for _, state := range states {
			if state.Key == key {
				t.Fatalf("retired %s remains in active runtime states", key)
			}
		}
	}
	options.IsExplicitEnv = func(name string) bool {
		return name == "KANDEV_FEATURES_ACP_V2" || name == "KANDEV_FEATURES_OPENCODE_PLUGIN"
	}
	options.EnvValues["KANDEV_FEATURES_ACP_V2"] = false
	options.EnvValues["KANDEV_FEATURES_OPENCODE_PLUGIN"] = false
	states, err = NewService(store, options).ListStates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	ApplyStatesToConfig(cfg, states)
	raw, err := json.Marshal(cfg.Features)
	if err != nil {
		t.Fatal(err)
	}
	var response map[string]bool
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"acpV2", "opencodePlugin"} {
		if _, ok := response[key]; ok {
			t.Fatalf("retired %s remains in the serialized feature response", key)
		}
	}
}

func TestServiceExplicitImpliedEnvLocksDebugMode(t *testing.T) {
	svc := NewService(&memoryStore{values: map[string]bool{"debug.devMode": false}}, Options{
		DefaultValues: map[string]bool{"debug.devMode": false},
		RuntimeValues: map[string]bool{"debug.devMode": false},
		EnvValues: map[string]bool{
			"KANDEV_DEBUG_DEV_MODE":      false,
			"KANDEV_DEBUG_PPROF_ENABLED": true,
		},
		IsExplicitEnv: func(name string) bool { return name == "KANDEV_DEBUG_PPROF_ENABLED" },
	})
	states, err := svc.ListStates(context.Background())
	if err != nil {
		t.Fatalf("ListStates: %v", err)
	}
	debug := stateByKey(t, states, "debug.devMode")
	if !debug.EffectiveValue {
		t.Fatal("EffectiveValue = false, want true")
	}
	if debug.Source != SourceEnv {
		t.Fatalf("Source = %q, want %q", debug.Source, SourceEnv)
	}
	if !debug.EnvLocked {
		t.Fatal("EnvLocked = false, want true")
	}
}

func TestServiceIgnoresRetiredAppStatusBarOverrideAndEnv(t *testing.T) {
	svc := NewService(&memoryStore{values: map[string]bool{retiredAppStatusBarKey: false}}, Options{
		DefaultValues: map[string]bool{retiredAppStatusBarKey: true},
		RuntimeValues: map[string]bool{retiredAppStatusBarKey: true},
		EnvValues:     map[string]bool{retiredAppStatusBarEnvVar: true},
		IsExplicitEnv: func(name string) bool { return name == retiredAppStatusBarEnvVar },
	})
	states, err := svc.ListStates(context.Background())
	if err != nil {
		t.Fatalf("ListStates: %v", err)
	}
	for _, state := range states {
		if state.Key == retiredAppStatusBarKey {
			t.Fatal("retired features.appStatusBar remains in active runtime states")
		}
	}

	cfg := &config.Config{}
	ApplyStatesToConfig(cfg, states)
	raw, err := json.Marshal(cfg.Features)
	if err != nil {
		t.Fatalf("marshal feature response: %v", err)
	}
	var response map[string]bool
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatalf("decode feature response: %v", err)
	}
	if _, ok := response["appStatusBar"]; ok {
		t.Fatal("retired appStatusBar remains in the serialized feature response")
	}
}

func TestServiceNilStoreFailsFast(t *testing.T) {
	svc := NewService(nil, Options{})
	if _, err := svc.ListStates(context.Background()); !errors.Is(err, ErrStoreUnset) {
		t.Fatalf("ListStates error = %v, want %v", err, ErrStoreUnset)
	}
	if _, _, err := svc.SetOverride(context.Background(), "features.office", nil); !errors.Is(err, ErrStoreUnset) {
		t.Fatalf("SetOverride error = %v, want %v", err, ErrStoreUnset)
	}
}

func stateByKey(t *testing.T, states []RuntimeFlagState, key string) RuntimeFlagState {
	t.Helper()
	for _, state := range states {
		if state.Key == key {
			return state
		}
	}
	t.Fatalf("state %q missing", key)
	return RuntimeFlagState{}
}

func TestSavedFalseSurvivesUpgradeToDefaultOn(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{values: map[string]bool{"features.dynamicAgentRouting": false}}
	options := Options{
		DefaultValues: map[string]bool{"features.dynamicAgentRouting": true},
		RuntimeValues: map[string]bool{"features.dynamicAgentRouting": true},
		IsExplicitEnv: func(string) bool { return false },
	}
	assertOff := func(svc *Service) {
		t.Helper()
		states, err := svc.ListStates(ctx)
		if err != nil {
			t.Fatalf("ListStates: %v", err)
		}
		state := stateByKey(t, states, "features.dynamicAgentRouting")
		if state.EffectiveValue || state.Source != SourceOverride {
			t.Fatalf("dynamic routing state = %+v, want saved override false", state)
		}
	}
	assertOff(NewService(store, options))
	assertOff(NewService(store, options))

	if err := store.DeleteOverride(ctx, "features.dynamicAgentRouting"); err != nil {
		t.Fatalf("DeleteOverride: %v", err)
	}
	states, err := NewService(store, options).ListStates(ctx)
	if err != nil {
		t.Fatalf("ListStates after reset: %v", err)
	}
	state := stateByKey(t, states, "features.dynamicAgentRouting")
	if !state.EffectiveValue || state.Source != SourceProfile {
		t.Fatalf("reset dynamic routing state = %+v, want default true", state)
	}
}
