package runtimeflags

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/testutil"
)

func TestPostgresStoreRoundTrip(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	store, err := NewSQLiteStore(db, db)
	if err != nil {
		t.Fatalf("NewSQLiteStore postgres: %v", err)
	}

	ctx := context.Background()
	if err := store.SetOverride(ctx, "features.office", true); err != nil {
		t.Fatalf("SetOverride true: %v", err)
	}
	if err := store.SetOverride(ctx, "features.office", false); err != nil {
		t.Fatalf("SetOverride false: %v", err)
	}

	overrides, err := store.ListOverrides(ctx)
	if err != nil {
		t.Fatalf("ListOverrides: %v", err)
	}
	value, ok := overrides["features.office"]
	if !ok {
		t.Fatal("features.office override missing after upsert")
	}
	if value {
		t.Fatal("features.office override = true, want false")
	}

	if err := store.DeleteOverride(ctx, "features.office"); err != nil {
		t.Fatalf("DeleteOverride: %v", err)
	}
	overrides, err = store.ListOverrides(ctx)
	if err != nil {
		t.Fatalf("ListOverrides after delete: %v", err)
	}
	if _, ok := overrides["features.office"]; ok {
		t.Fatal("features.office override still present after delete")
	}
}

func TestPostgresValidatedFlagWriteAndReset(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	store, err := NewSQLiteStore(db, db)
	if err != nil {
		t.Fatalf("NewSQLiteStore postgres: %v", err)
	}
	svc := NewService(store, Options{
		DefaultValues: map[string]bool{authFlagKey: false, orgsFlagKey: false},
		RuntimeValues: map[string]bool{authFlagKey: false, orgsFlagKey: false},
	})
	ctx := context.Background()

	if _, err := svc.SetOverride(ctx, authFlagKey, boolPtr(true)); err != nil {
		t.Fatalf("enable auth through validated write: %v", err)
	}
	if _, err := svc.SetOverride(ctx, orgsFlagKey, boolPtr(true)); err != nil {
		t.Fatalf("enable organizations through validated write: %v", err)
	}
	if _, err := svc.SetOverride(ctx, authFlagKey, nil); !errors.Is(err, org.ErrTenancyRequiresAuth) {
		t.Fatalf("reset auth while organizations stay on: %v, want ErrTenancyRequiresAuth", err)
	}
	overrides, err := store.ListOverrides(ctx)
	if err != nil {
		t.Fatalf("ListOverrides: %v", err)
	}
	if !overrides[authFlagKey] || !overrides[orgsFlagKey] {
		t.Fatalf("rejected reset changed overrides: %#v", overrides)
	}

	if _, err := svc.SetOverride(ctx, orgsFlagKey, nil); err != nil {
		t.Fatalf("reset organizations through validated write: %v", err)
	}
	if _, err := svc.SetOverride(ctx, authFlagKey, nil); err != nil {
		t.Fatalf("reset auth after organizations: %v", err)
	}
	overrides, err = store.ListOverrides(ctx)
	if err != nil {
		t.Fatalf("ListOverrides after resets: %v", err)
	}
	if _, ok := overrides[authFlagKey]; ok {
		t.Fatal("auth override still present after reset")
	}
	if _, ok := overrides[orgsFlagKey]; ok {
		t.Fatal("organizations override still present after reset")
	}
}
