package backendapp

import (
	"context"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/runtimeflags"
)

func TestStartupResolvesPersistedAuthBeforeValidatingExplicitOrganizations(t *testing.T) {
	clearOrganizationFlagEnv(t)
	cfg := &config.Config{}
	cfg.Features.MultiTenancy = true
	store := newStartupFlagStore(t)
	if err := store.SetOverride(context.Background(), "features.auth", true); err != nil {
		t.Fatalf("seed auth override: %v", err)
	}

	if !applyStartupRuntimeFlags(context.Background(), cfg, &Repositories{RuntimeFlags: store}, nil) {
		t.Fatal("applyStartupRuntimeFlags rejected persisted auth")
	}
	if !validateResolvedFeaturePair(cfg, testLogger(t)) {
		t.Fatal("resolved auth=true organizations=true must be valid")
	}
}

func TestStartupRejectsExplicitOrganizationsWithoutAuthentication(t *testing.T) {
	clearOrganizationFlagEnv(t)
	cfg := &config.Config{}
	cfg.Features.MultiTenancy = true
	store := newStartupFlagStore(t)

	if !applyStartupRuntimeFlags(context.Background(), cfg, &Repositories{RuntimeFlags: store}, nil) {
		t.Fatal("applyStartupRuntimeFlags failed")
	}
	if validateResolvedFeaturePair(cfg, testLogger(t)) {
		t.Fatal("organizations without authentication must be rejected at startup")
	}
}

func TestStartupRejectsPersistedOrganizationsWithoutAuthentication(t *testing.T) {
	clearOrganizationFlagEnv(t)
	cfg := &config.Config{}
	store := newStartupFlagStore(t)
	if err := store.SetOverride(context.Background(), "features.multiTenancy", true); err != nil {
		t.Fatalf("seed organizations override: %v", err)
	}

	if !applyStartupRuntimeFlags(context.Background(), cfg, &Repositories{RuntimeFlags: store}, nil) {
		t.Fatal("applyStartupRuntimeFlags failed")
	}
	if validateResolvedFeaturePair(cfg, testLogger(t)) {
		t.Fatal("persisted organizations without authentication must be rejected at startup")
	}
	if cfg.Features.Auth {
		t.Fatal("startup must not silently enable authentication")
	}
}

func newStartupFlagStore(t *testing.T) *runtimeflags.SQLiteStore {
	t.Helper()
	database, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })
	store, err := runtimeflags.NewSQLiteStore(database, database)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	return store
}

func clearOrganizationFlagEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"KANDEV_FEATURES_AUTH", "KANDEV_FEATURES_MULTI_TENANCY"} {
		previous, had := os.LookupEnv(name)
		if err := os.Unsetenv(name); err != nil {
			t.Fatalf("unset %s: %v", name, err)
		}
		t.Cleanup(func() {
			if had {
				_ = os.Setenv(name, previous)
			} else {
				_ = os.Unsetenv(name)
			}
		})
	}
}
