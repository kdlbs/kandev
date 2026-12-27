package backendapp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/runtimeflags"
)

func loadLegacyTiersConfig(t *testing.T, yaml string) *config.Config {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := config.LoadWithPath(dir)
	if err != nil {
		t.Fatalf("LoadWithPath: %v", err)
	}
	return cfg
}

func newRuntimeFlagsStore(t *testing.T) *runtimeflags.SQLiteStore {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	store, err := runtimeflags.NewSQLiteStore(db, db)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	return store
}

func TestPriorDynamicProfileTiersSettingRecoversYAMLWithPrecedence(t *testing.T) {
	oldEnv, hadEnv := os.LookupEnv(retiredDynamicProfileTiersEnvVar)
	if err := os.Unsetenv(retiredDynamicProfileTiersEnvVar); err != nil {
		t.Fatalf("unset env: %v", err)
	}
	t.Cleanup(func() {
		if hadEnv {
			_ = os.Setenv(retiredDynamicProfileTiersEnvVar, oldEnv)
		} else {
			_ = os.Unsetenv(retiredDynamicProfileTiersEnvVar)
		}
	})
	cfg := loadLegacyTiersConfig(t, "features:\n  dynamic_profile_tiers: true\n")
	store := newRuntimeFlagsStore(t)
	repos := &Repositories{RuntimeFlags: store}
	ctx := context.Background()

	if enabled, known := priorDynamicProfileTiersSetting(ctx, cfg, repos, logger.Default()); !known || !enabled {
		t.Fatalf("YAML prior setting = (%v, %v), want (true, true)", enabled, known)
	}
	if err := store.SetOverride(ctx, retiredDynamicProfileTiersKey, false); err != nil {
		t.Fatalf("SetOverride: %v", err)
	}
	if enabled, known := priorDynamicProfileTiersSetting(ctx, cfg, repos, logger.Default()); !known || enabled {
		t.Fatalf("override prior setting = (%v, %v), want (false, true)", enabled, known)
	}
	t.Setenv(retiredDynamicProfileTiersEnvVar, "true")
	if enabled, known := priorDynamicProfileTiersSetting(ctx, cfg, repos, logger.Default()); !known || !enabled {
		t.Fatalf("environment prior setting = (%v, %v), want (true, true)", enabled, known)
	}
}
