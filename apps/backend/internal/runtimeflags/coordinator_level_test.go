package runtimeflags

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/config"
)

func TestCoordinatorLevelOfAllSixteenMasks(t *testing.T) {
	want := []CoordinatorLevel{
		CoordinatorLevelDisabled,
		CoordinatorLevelProposals,
		CoordinatorLevelControl,
		CoordinatorLevelAutonomy,
		CoordinatorLevelMeasured,
	}
	for mask := 0; mask < 16; mask++ {
		a, b, c, d := mask&1 != 0, mask&2 != 0, mask&4 != 0, mask&8 != 0
		count := 0
		for _, bit := range []bool{a, b, c, d} {
			if !bit {
				break
			}
			count++
		}
		if got := CoordinatorLevelOf(a, b, c, d); got != want[count] {
			t.Fatalf("mask %d -> %q, want %q", mask, got, want[count])
		}
		caps := CoordinatorCapabilitiesFor(a, b, c, d)
		if caps.Level != want[count] || (count >= 2 && !caps.Phase2) || (count < 2 && caps.Phase2) {
			t.Fatalf("mask %d capabilities = %+v", mask, caps)
		}
		if (count >= 4) != caps.Phase31 {
			t.Fatalf("mask %d phase31 = %v", mask, caps.Phase31)
		}
	}
	if got := CoordinatorLevelOf(true, false, true, true); got != CoordinatorLevelProposals {
		t.Fatalf("1011 = %q, want proposals", got)
	}
	if _, ok := ParseCoordinatorLevel("superuser"); ok {
		t.Fatal("unknown coordinator level parsed")
	}
}

func TestNormalizeCoordinatorFeaturesDerivesCumulativeBits(t *testing.T) {
	cfg := &config.Config{}
	cfg.Features.Coordinator = true
	cfg.Features.CoordinatorPhase2 = false
	cfg.Features.CoordinatorPhase3 = true
	cfg.Features.CoordinatorPhase31 = true
	caps := NormalizeCoordinatorFeatures(&cfg.Features)
	if caps.Level != CoordinatorLevelProposals || !cfg.Features.Coordinator ||
		cfg.Features.CoordinatorPhase2 || cfg.Features.CoordinatorPhase3 || cfg.Features.CoordinatorPhase31 {
		t.Fatalf("normalized level/caps = %+v / %+v", cfg.Features, caps)
	}
}

type nonBatchStore struct {
	values map[string]bool
}

func (s *nonBatchStore) ListOverrides(context.Context) (map[string]bool, error) {
	out := make(map[string]bool, len(s.values))
	for key, value := range s.values {
		out[key] = value
	}
	return out, nil
}

func (s *nonBatchStore) SetOverride(_ context.Context, key string, value bool) error {
	s.values[key] = value
	return nil
}

func (s *nonBatchStore) DeleteOverride(_ context.Context, key string) error {
	delete(s.values, key)
	return nil
}

func (s *nonBatchStore) SetOverrideValidated(
	_ context.Context, key string, value *bool, validate func(map[string]bool) error,
) error {
	proposed := make(map[string]bool, len(s.values)+1)
	for k, v := range s.values {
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
	s.values = proposed
	return nil
}

func TestServiceSetCoordinatorLevelFailsClosedWithoutBatchStore(t *testing.T) {
	store := &nonBatchStore{values: map[string]bool{
		"features.coordinator":        true,
		"features.coordinatorPhase2":  true,
		"features.coordinatorPhase3":  true,
		"features.coordinatorPhase31": true,
		"features.office":             true,
	}}
	before := map[string]bool{}
	for key, value := range store.values {
		before[key] = value
	}
	svc := NewService(store, Options{})
	level := CoordinatorLevelControl
	if _, _, err := svc.SetCoordinatorLevel(context.Background(), &level); !errors.Is(err, ErrBatchStoreUnsupported) {
		t.Fatalf("set error = %v, want batch store unsupported", err)
	}
	if _, _, err := svc.SetCoordinatorLevel(context.Background(), nil); !errors.Is(err, ErrBatchStoreUnsupported) {
		t.Fatalf("reset error = %v, want batch store unsupported", err)
	}
	if len(store.values) != len(before) {
		t.Fatalf("values changed after failed atomic update: got %v, want %v", store.values, before)
	}
	for key, value := range before {
		if store.values[key] != value {
			t.Fatalf("%s = %v after failed atomic update, want %v", key, store.values[key], value)
		}
	}
}

func TestServiceSetCoordinatorLevelWritesCanonicalPrefixAndResets(t *testing.T) {
	store := &memoryStore{values: map[string]bool{
		"features.coordinator":        true,
		"features.coordinatorPhase2":  true,
		"features.coordinatorPhase3":  true,
		"features.coordinatorPhase31": true,
	}}
	svc := NewService(store, Options{
		DefaultValues: map[string]bool{"features.office": false},
		RuntimeValues: map[string]bool{
			"features.coordinator":        true,
			"features.coordinatorPhase2":  false,
			"features.coordinatorPhase3":  false,
			"features.coordinatorPhase31": false,
		},
	})
	level := CoordinatorLevelControl
	states, state, err := svc.SetCoordinatorLevel(context.Background(), &level)
	if err != nil {
		t.Fatalf("SetCoordinatorLevel: %v", err)
	}
	if state.Requested != CoordinatorLevelControl || state.Running != CoordinatorLevelProposals ||
		!state.RequiresRestartToApply {
		t.Fatalf("state after set = %+v", state)
	}
	for _, key := range CoordinatorFlagKeys() {
		want := key == "features.coordinator" || key == "features.coordinatorPhase2"
		if store.values[key] != want {
			t.Fatalf("%s override = %v, want %v", key, store.values[key], want)
		}
	}
	found := false
	for _, flag := range states {
		if flag.Key == "features.coordinator" && flag.EffectiveValue {
			found = true
		}
	}
	if !found {
		t.Fatal("canonical states did not include enabled coordinator bit")
	}
	_, state, err = svc.SetCoordinatorLevel(context.Background(), nil)
	if err != nil {
		t.Fatalf("reset coordinator level: %v", err)
	}
	if state.Requested != CoordinatorLevelDisabled || state.Running != CoordinatorLevelProposals ||
		!state.RequiresRestartToApply {
		t.Fatalf("state after reset = %+v", state)
	}
	for _, key := range CoordinatorFlagKeys() {
		if _, ok := store.values[key]; ok {
			t.Fatalf("%s override survived reset", key)
		}
	}
}

func TestServiceSetCoordinatorLevelLockedByAnyConstituentEnvironment(t *testing.T) {
	svc := NewService(&memoryStore{}, Options{
		EnvValues: map[string]bool{"KANDEV_FEATURES_COORDINATOR_PHASE31": true},
		IsExplicitEnv: func(name string) bool {
			return name == "KANDEV_FEATURES_COORDINATOR_PHASE31"
		},
	})
	level := CoordinatorLevelControl
	if _, _, err := svc.SetCoordinatorLevel(context.Background(), &level); !errors.Is(err, ErrEnvLocked) {
		t.Fatalf("set error = %v, want env locked", err)
	}
	if _, _, err := svc.SetCoordinatorLevel(context.Background(), nil); !errors.Is(err, ErrEnvLocked) {
		t.Fatalf("reset error = %v, want env locked", err)
	}
	states, state, err := svc.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if !state.EnvLocked || len(state.LockingEnvVars) != 1 ||
		state.LockingEnvVars[0] != "KANDEV_FEATURES_COORDINATOR_PHASE31" {
		t.Fatalf("locking state = %+v", state)
	}
	for _, flag := range states {
		if flag.Key == "features.coordinatorPhase31" && !flag.EnvLocked {
			t.Fatalf("locking flag not env-locked: %+v", flag)
		}
	}
}

func TestServiceSetOverrideRejectsIndividualCoordinatorWrites(t *testing.T) {
	svc := NewService(&memoryStore{}, Options{})
	value := true
	if _, _, err := svc.SetOverride(context.Background(), "features.coordinatorPhase2", &value); !errors.Is(err, ErrCoordinatorLevelKey) {
		t.Fatalf("SetOverride error = %v, want coordinator level guidance", err)
	}
	if !strings.Contains(ErrCoordinatorLevelKey.Error(), "/api/v1/runtime-flags/coordinator-level") {
		t.Fatalf("migration guidance missing coordinator-level path: %v", ErrCoordinatorLevelKey)
	}
}

func TestHandlersPatchReturnsCommittedSnapshotWithoutSecondRead(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &singleSnapshotStore{
		memoryStore: &memoryStore{},
	}
	svc := NewService(store, Options{DefaultValues: map[string]bool{"features.coordinator": true}})
	_, wantLevel, err := svc.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	store.listCalls = 0
	router := newAdminTestRouter()
	RegisterRoutes(router, svc)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/runtime-flags/features.office", strings.NewReader(`{"override":true}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d body=%s", rec.Code, rec.Body.String())
	}
	if store.listCalls != 1 {
		t.Fatalf("override snapshot reads = %d, want 1", store.listCalls)
	}
	var response struct {
		Flags            []RuntimeFlagState    `json:"flags"`
		CoordinatorLevel CoordinatorLevelState `json:"coordinator_level"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.CoordinatorLevel.Running != wantLevel.Running ||
		response.CoordinatorLevel.Requested != wantLevel.Requested ||
		response.CoordinatorLevel.EnvLocked != wantLevel.EnvLocked ||
		response.CoordinatorLevel.RequiresRestartToApply != wantLevel.RequiresRestartToApply ||
		strings.Join(response.CoordinatorLevel.LockingEnvVars, ",") != strings.Join(wantLevel.LockingEnvVars, ",") {
		t.Fatalf("coordinator level = %+v, want committed snapshot %+v", response.CoordinatorLevel, wantLevel)
	}
	office := false
	for _, flag := range response.Flags {
		if flag.Key == "features.office" && flag.OverrideValue != nil && *flag.OverrideValue {
			office = true
		}
	}
	if !office {
		t.Fatalf("PATCH response missing committed office override: %+v", response.Flags)
	}
}

type singleSnapshotStore struct {
	*memoryStore
	listCalls int
}

func (s *singleSnapshotStore) ListOverrides(ctx context.Context) (map[string]bool, error) {
	s.listCalls++
	if s.listCalls > 1 {
		return nil, errors.New("unexpected second snapshot read")
	}
	return s.memoryStore.ListOverrides(ctx)
}

func TestHandlersPutCoordinatorLevelValidatesAndPersists(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &memoryStore{}
	svc := NewService(store, Options{})
	router := newAdminTestRouter()
	RegisterRoutes(router, svc)

	put := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/runtime-flags/coordinator-level", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	for _, body := range []string{`{}`, `{"level":"bogus"}`, `{"level":3}`, `{`} {
		if rec := put(body); rec.Code != http.StatusBadRequest {
			t.Fatalf("PUT %s status = %d, want 400; body=%s", body, rec.Code, rec.Body.String())
		}
	}
	rec := put(`{"level":"measured"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT measured status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response struct {
		Flags            []RuntimeFlagState    `json:"flags"`
		CoordinatorLevel CoordinatorLevelState `json:"coordinator_level"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.CoordinatorLevel.Requested != CoordinatorLevelMeasured ||
		!response.CoordinatorLevel.RequiresRestartToApply {
		t.Fatalf("coordinator level = %+v", response.CoordinatorLevel)
	}
	if store.values["features.coordinatorPhase31"] != true {
		t.Fatal("canonical measured prefix not written")
	}
	rec = put(`{"level":null}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT reset status = %d body=%s", rec.Code, rec.Body.String())
	}
	for _, key := range CoordinatorFlagKeys() {
		if _, ok := store.values[key]; ok {
			t.Fatalf("%s survived reset", key)
		}
	}
}

func TestHandlersPatchCoordinatorKeyReturnsMigrationGuidance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewService(&memoryStore{}, Options{})
	router := newAdminTestRouter()
	RegisterRoutes(router, svc)
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/runtime-flags/features.coordinatorPhase3", strings.NewReader(`{"override":true}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	assertJSONError(t, rec.Body.String(), ErrCoordinatorLevelKey.Error())
}

func TestHandlersPutCoordinatorLevelRequiresOrgSettingsScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewService(&memoryStore{}, Options{})
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, authn.Identity{UserID: "member-1", Role: authn.RoleMember})
		c.Next()
	})
	RegisterRoutes(router, svc)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/runtime-flags/coordinator-level", strings.NewReader(`{"level":"control"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body=%s", rec.Code, rec.Body.String())
	}

	unauthenticated := gin.New()
	RegisterRoutes(unauthenticated, svc)
	req = httptest.NewRequest(http.MethodPut, "/api/v1/runtime-flags/coordinator-level", strings.NewReader(`{"level":"control"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	unauthenticated.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401; body=%s", rec.Code, rec.Body.String())
	}
}

func TestServiceCoordinatorLevelResolvesMixedSourcesSeparately(t *testing.T) {
	store := &memoryStore{values: map[string]bool{
		"features.coordinatorPhase3":  true,
		"features.coordinatorPhase31": true,
	}}
	svc := NewService(store, Options{
		DefaultValues: map[string]bool{
			"features.coordinator":        true,
			"features.coordinatorPhase2":  true,
			"features.coordinatorPhase3":  false,
			"features.coordinatorPhase31": false,
		},
		RuntimeValues: map[string]bool{
			"features.coordinator":        true,
			"features.coordinatorPhase2":  true,
			"features.coordinatorPhase3":  true,
			"features.coordinatorPhase31": false,
		},
		EnvValues: map[string]bool{"KANDEV_FEATURES_COORDINATOR_PHASE2": false},
		IsExplicitEnv: func(name string) bool {
			return name == "KANDEV_FEATURES_COORDINATOR_PHASE2"
		},
	})
	states, state, err := svc.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	// Explicit environment false breaks the prefix despite later overrides.
	if state.Requested != CoordinatorLevelProposals || state.Running != CoordinatorLevelAutonomy {
		t.Fatalf("levels requested/running = %s/%s, want proposals/autonomy", state.Requested, state.Running)
	}
	if !state.RequiresRestartToApply || !state.EnvLocked ||
		len(state.LockingEnvVars) != 1 || state.LockingEnvVars[0] != "KANDEV_FEATURES_COORDINATOR_PHASE2" {
		t.Fatalf("lock/restart state = %+v", state)
	}
	byKey := map[string]RuntimeFlagState{}
	for _, flag := range states {
		byKey[flag.Key] = flag
	}
	if byKey["features.coordinator"].Source != SourceProfile ||
		byKey["features.coordinatorPhase2"].Source != SourceEnv ||
		byKey["features.coordinatorPhase2"].EffectiveValue ||
		byKey["features.coordinatorPhase3"].Source != SourceOverride ||
		byKey["features.coordinatorPhase31"].Source != SourceOverride {
		t.Fatalf("mixed source states = %+v", byKey)
	}
}

func TestServiceMixedLegacyPrefixNormalizedStartupHasNoLevelRestart(t *testing.T) {
	store := &memoryStore{values: map[string]bool{
		"features.coordinator":        true,
		"features.coordinatorPhase2":  false,
		"features.coordinatorPhase3":  true,
		"features.coordinatorPhase31": true,
	}}
	svc := NewService(store, Options{
		RuntimeValues: map[string]bool{
			"features.coordinator":        true,
			"features.coordinatorPhase2":  false,
			"features.coordinatorPhase3":  false,
			"features.coordinatorPhase31": false,
		},
	})
	states, state, err := svc.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if state.Running != CoordinatorLevelProposals || state.Requested != CoordinatorLevelProposals ||
		state.RequiresRestartToApply {
		t.Fatalf("mixed legacy prefix level state = %+v, want proposals/proposals without restart", state)
	}
	byKey := map[string]RuntimeFlagState{}
	for _, flag := range states {
		byKey[flag.Key] = flag
	}
	if !byKey["features.coordinatorPhase3"].RequiresRestartToApply ||
		!byKey["features.coordinatorPhase31"].RequiresRestartToApply {
		t.Fatalf("test needs raw orphan flags to report restart: %+v / %+v",
			byKey["features.coordinatorPhase3"], byKey["features.coordinatorPhase31"])
	}
}
