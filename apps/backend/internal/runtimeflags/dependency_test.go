package runtimeflags

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
)

const (
	authFlagKey = "features.auth"
	orgsFlagKey = "features.multiTenancy"
)

func TestOrganizationRequiresAuthenticationForAllPairs(t *testing.T) {
	tests := []struct {
		name    string
		orgs    bool
		auth    bool
		wantErr bool
	}{
		{name: "both off", orgs: false, auth: false},
		{name: "auth only", orgs: false, auth: true},
		{name: "both on", orgs: true, auth: true},
		{name: "organizations only", orgs: true, auth: false, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := org.ValidateStartup(tt.orgs, tt.auth)
			if tt.wantErr && !errors.Is(err, org.ErrTenancyRequiresAuth) {
				t.Fatalf("error = %v, want ErrTenancyRequiresAuth", err)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("error = %v, want nil", err)
			}
		})
	}
}

func TestServiceRejectsInvalidOrganizationOverrideWithoutWriting(t *testing.T) {
	store := &memoryStore{values: map[string]bool{}}
	svc := newDependencyService(store, nil)

	if _, _, err := svc.SetOverride(context.Background(), orgsFlagKey, boolPtr(true)); !errors.Is(err, org.ErrTenancyRequiresAuth) {
		t.Fatalf("enable organizations without auth: %v, want ErrTenancyRequiresAuth", err)
	}
	if _, ok := store.values[orgsFlagKey]; ok {
		t.Fatal("rejected organizations override was persisted")
	}
	states, err := svc.ListStates(context.Background())
	if err != nil {
		t.Fatalf("ListStates: %v", err)
	}
	if stateByKey(t, states, orgsFlagKey).EffectiveValue {
		t.Fatal("organizations became effective after a rejected write")
	}
}

func TestServiceRejectsResettingAuthWhileOrganizationsStayOn(t *testing.T) {
	store := &memoryStore{values: map[string]bool{authFlagKey: true, orgsFlagKey: true}}
	svc := newDependencyService(store, nil)

	if _, _, err := svc.SetOverride(context.Background(), authFlagKey, nil); !errors.Is(err, org.ErrTenancyRequiresAuth) {
		t.Fatalf("reset auth with organizations on: %v, want ErrTenancyRequiresAuth", err)
	}
	if !store.values[authFlagKey] || !store.values[orgsFlagKey] {
		t.Fatalf("rejected reset changed overrides: %#v", store.values)
	}
}

func TestServiceUsesResolvedEnvironmentPrecedence(t *testing.T) {
	t.Run("environment auth satisfies an organizations override", func(t *testing.T) {
		store := &memoryStore{values: map[string]bool{}}
		svc := newDependencyService(store, map[string]bool{"KANDEV_FEATURES_AUTH": true})
		if _, _, err := svc.SetOverride(context.Background(), orgsFlagKey, boolPtr(true)); err != nil {
			t.Fatalf("enable organizations with environment auth: %v", err)
		}
	})

	t.Run("environment organizations block an auth reset", func(t *testing.T) {
		store := &memoryStore{values: map[string]bool{authFlagKey: true}}
		svc := newDependencyService(store, map[string]bool{
			"KANDEV_FEATURES_MULTI_TENANCY": true,
		})
		if _, _, err := svc.SetOverride(context.Background(), authFlagKey, boolPtr(false)); !errors.Is(err, org.ErrTenancyRequiresAuth) {
			t.Fatalf("disable auth under environment organizations: %v, want ErrTenancyRequiresAuth", err)
		}
	})

	t.Run("environment auth rejection blocks a persisted organizations enable", func(t *testing.T) {
		store := &memoryStore{values: map[string]bool{}}
		svc := newDependencyService(store, map[string]bool{"KANDEV_FEATURES_AUTH": false})
		if _, _, err := svc.SetOverride(context.Background(), orgsFlagKey, boolPtr(true)); !errors.Is(err, org.ErrTenancyRequiresAuth) {
			t.Fatalf("enable organizations under environment auth=false: %v, want ErrTenancyRequiresAuth", err)
		}
	})
}

func TestServiceResetAllowsDisablingDependentFeaturesInSafeOrder(t *testing.T) {
	store := &memoryStore{values: map[string]bool{authFlagKey: true, orgsFlagKey: true}}
	svc := newDependencyService(store, nil)

	if _, _, err := svc.SetOverride(context.Background(), orgsFlagKey, nil); err != nil {
		t.Fatalf("reset organizations first: %v", err)
	}
	if _, _, err := svc.SetOverride(context.Background(), authFlagKey, nil); err != nil {
		t.Fatalf("reset auth after organizations: %v", err)
	}
	states, err := svc.ListStates(context.Background())
	if err != nil {
		t.Fatalf("ListStates: %v", err)
	}
	if stateByKey(t, states, authFlagKey).EffectiveValue || stateByKey(t, states, orgsFlagKey).EffectiveValue {
		t.Fatal("both flags must resolve off after the safe-order resets")
	}
}

func TestConcurrentOppositeWritesCannotCreateInvalidPair(t *testing.T) {
	for attempt := 0; attempt < 20; attempt++ {
		ctx := context.Background()
		store := newSQLiteDependencyStore(t)
		if err := store.SetOverride(ctx, authFlagKey, true); err != nil {
			t.Fatalf("seed auth override: %v", err)
		}
		svc := newDependencyService(store, nil)

		var wg sync.WaitGroup
		start := make(chan struct{})
		results := make(chan error, 2)
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, _, err := svc.SetOverride(ctx, orgsFlagKey, boolPtr(true))
			results <- err
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _, err := svc.SetOverride(ctx, authFlagKey, boolPtr(false))
			results <- err
		}()
		close(start)
		wg.Wait()
		close(results)

		succeeded, rejected := 0, 0
		for err := range results {
			switch {
			case err == nil:
				succeeded++
			case errors.Is(err, org.ErrTenancyRequiresAuth):
				rejected++
			default:
				t.Fatalf("attempt %d: unexpected error: %v", attempt, err)
			}
		}
		if succeeded != 1 || rejected != 1 {
			t.Fatalf("attempt %d: succeeded=%d rejected=%d, want one of each", attempt, succeeded, rejected)
		}
		states, err := svc.ListStates(ctx)
		if err != nil {
			t.Fatalf("attempt %d: ListStates: %v", attempt, err)
		}
		auth := stateByKey(t, states, authFlagKey).EffectiveValue
		orgs := stateByKey(t, states, orgsFlagKey).EffectiveValue
		if orgs && !auth {
			t.Fatalf("attempt %d: concurrent writes produced organizations without auth", attempt)
		}
	}
}

func TestHandlersRejectInvalidOrganizationPairWithStableCode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := newDependencyService(&memoryStore{values: map[string]bool{}}, nil)
	router := newAdminTestRouter()
	RegisterRoutes(router, svc)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/runtime-flags/"+orgsFlagKey,
		strings.NewReader(`{"override":true}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusConflict, rec.Body.String())
	}
	var payload struct {
		Error     string `json:"error"`
		ErrorCode string `json:"error_code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, rec.Body.String())
	}
	if payload.ErrorCode != organizationRequiresAuthCode {
		t.Fatalf("error_code = %q, want %q", payload.ErrorCode, organizationRequiresAuthCode)
	}
	if payload.Error != org.ErrTenancyRequiresAuth.Error() {
		t.Fatalf("error = %q, want %q", payload.Error, org.ErrTenancyRequiresAuth)
	}
}

func newDependencyService(store Store, env map[string]bool) *Service {
	envValues := map[string]bool{
		"KANDEV_FEATURES_AUTH":          false,
		"KANDEV_FEATURES_MULTI_TENANCY": false,
	}
	for name, value := range env {
		envValues[name] = value
	}
	return NewService(store, Options{
		DefaultValues: map[string]bool{authFlagKey: false, orgsFlagKey: false},
		RuntimeValues: map[string]bool{authFlagKey: false, orgsFlagKey: false},
		EnvValues:     envValues,
		IsExplicitEnv: func(name string) bool {
			_, ok := env[name]
			return ok
		},
	})
}

func newSQLiteDependencyStore(t *testing.T) *SQLiteStore {
	t.Helper()
	raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "runtime-flags.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	database := sqlx.NewDb(raw, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	store, err := NewSQLiteStore(database, database)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	return store
}

func boolPtr(value bool) *bool { return &value }
