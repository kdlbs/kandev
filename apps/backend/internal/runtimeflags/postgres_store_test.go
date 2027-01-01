package runtimeflags

import (
	"context"
	"errors"
	"sync"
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

	if _, _, err := svc.SetOverride(ctx, authFlagKey, boolPtr(true)); err != nil {
		t.Fatalf("enable auth through validated write: %v", err)
	}
	if _, _, err := svc.SetOverride(ctx, orgsFlagKey, boolPtr(true)); err != nil {
		t.Fatalf("enable organizations through validated write: %v", err)
	}
	if _, _, err := svc.SetOverride(ctx, authFlagKey, nil); !errors.Is(err, org.ErrTenancyRequiresAuth) {
		t.Fatalf("reset auth while organizations stay on: %v, want ErrTenancyRequiresAuth", err)
	}
	overrides, err := store.ListOverrides(ctx)
	if err != nil {
		t.Fatalf("ListOverrides: %v", err)
	}
	if !overrides[authFlagKey] || !overrides[orgsFlagKey] {
		t.Fatalf("rejected reset changed overrides: %#v", overrides)
	}

	if _, _, err := svc.SetOverride(ctx, orgsFlagKey, nil); err != nil {
		t.Fatalf("reset organizations through validated write: %v", err)
	}
	if _, _, err := svc.SetOverride(ctx, authFlagKey, nil); err != nil {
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

func TestPostgresValidatedWritesUseReadCommittedUnderRepeatableReadDefault(t *testing.T) {
	db := testutil.OpenRepeatableReadPostgres(t)
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(2)

	store, err := NewSQLiteStore(db, db)
	if err != nil {
		t.Fatalf("NewSQLiteStore postgres: %v", err)
	}
	svc := NewService(store, Options{
		DefaultValues: map[string]bool{authFlagKey: false, orgsFlagKey: false},
		RuntimeValues: map[string]bool{authFlagKey: false, orgsFlagKey: false},
	})
	ctx := context.Background()
	if err := store.SetOverride(ctx, authFlagKey, true); err != nil {
		t.Fatalf("seed auth override: %v", err)
	}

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
			t.Fatalf("unexpected write error: %v", err)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("succeeded=%d rejected=%d, want one of each under repeatable-read default", succeeded, rejected)
	}
	states, err := svc.ListStates(ctx)
	if err != nil {
		t.Fatalf("ListStates: %v", err)
	}
	auth := stateByKey(t, states, authFlagKey).EffectiveValue
	orgs := stateByKey(t, states, orgsFlagKey).EffectiveValue
	if orgs && !auth {
		t.Fatal("concurrent writes produced organizations without authentication")
	}
}
