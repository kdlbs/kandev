package runtimeflags

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func TestSQLiteStoreRoundTripsFalseOverride(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	if err := store.SetOverride(ctx, "features.office", false); err != nil {
		t.Fatalf("SetOverride false: %v", err)
	}
	overrides, err := store.ListOverrides(ctx)
	if err != nil {
		t.Fatalf("ListOverrides: %v", err)
	}
	value, ok := overrides["features.office"]
	if !ok {
		t.Fatal("features.office override missing")
	}
	if value {
		t.Fatal("features.office override = true, want false")
	}
}

func TestSQLiteStoreDeleteOverrideRestoresMissing(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	if err := store.SetOverride(ctx, "features.office", true); err != nil {
		t.Fatalf("SetOverride true: %v", err)
	}
	if err := store.DeleteOverride(ctx, "features.office"); err != nil {
		t.Fatalf("DeleteOverride: %v", err)
	}
	overrides, err := store.ListOverrides(ctx)
	if err != nil {
		t.Fatalf("ListOverrides: %v", err)
	}
	if _, ok := overrides["features.office"]; ok {
		t.Fatal("features.office override still present after delete")
	}
}

func newTestStore(t *testing.T) *SQLiteStore {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	store, err := NewSQLiteStore(db, db)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	return store
}

func TestSQLiteStoreApplyOverridesRollsBackAllRowsOnFailure(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.writer.Exec(`CREATE TRIGGER fail_coordinator_phase31
		BEFORE INSERT ON runtime_flag_overrides
		WHEN NEW.key = 'features.coordinatorPhase31'
		BEGIN SELECT RAISE(FAIL, 'injected failure'); END`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	err := store.ApplyOverrides(ctx, map[string]bool{
		"features.coordinator":        true,
		"features.coordinatorPhase2":  true,
		"features.coordinatorPhase3":  false,
		"features.coordinatorPhase31": false,
	}, nil)
	if err == nil {
		t.Fatal("ApplyOverrides succeeded despite injected failure")
	}
	overrides, err := store.ListOverrides(ctx)
	if err != nil {
		t.Fatalf("ListOverrides: %v", err)
	}
	if len(overrides) != 0 {
		t.Fatalf("partial overrides remained after rollback: %v", overrides)
	}
}
