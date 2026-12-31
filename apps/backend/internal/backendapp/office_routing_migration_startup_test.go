package backendapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
)

func clearOfficeMigrationFeatureEnv(t *testing.T) {
	t.Helper()
	const name = "KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING"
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

func officeMigrationStartupConfig(home string, enabled bool) *config.Config {
	return &config.Config{
		HomeDir:  home,
		Database: config.DatabaseConfig{Driver: "sqlite"},
		Features: config.FeaturesConfig{DynamicAgentRouting: enabled},
	}
}

func bootOfficeMigrationStorage(t *testing.T, cfg *config.Config) (*Repositories, error) {
	t.Helper()
	_, repos, cleanups, err := provideRepositories(context.Background(), cfg, newTestLogger(), "test")
	for i := len(cleanups) - 1; i >= 0; i-- {
		if cleanups[i] != nil {
			_ = cleanups[i]()
		}
	}
	return repos, err
}

func openStorageSQLite(t *testing.T, cfg *config.Config) *sqlx.DB {
	t.Helper()
	raw, err := db.OpenSQLite(filepath.Join(cfg.ResolvedDataDir(), "kandev.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn := sqlx.NewDb(raw, "sqlite3")
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func seedLegacyOfficeRoutingRow(t *testing.T, conn *sqlx.DB, profiles string) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}
	exec(`INSERT INTO workspaces (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		"ws-upgrade", "Upgrade", now, now)
	exec(`INSERT INTO agents (id, name, supports_mcp, created_at, updated_at) VALUES (?, ?, 0, ?, ?)`,
		"agent-claude", "claude-acp", now, now)
	exec(`INSERT INTO agents (id, name, supports_mcp, created_at, updated_at) VALUES (?, ?, 0, ?, ?)`,
		"dynamic", "dynamic", now, now)
	for _, profile := range []struct{ id, role, model string }{
		{"p-claude-balanced", "", "sonnet"},
		{"office-ceo", "ceo", ""},
	} {
		exec(`INSERT INTO agent_profiles (
			id, agent_id, name, agent_display_name, model, enabled, user_modified,
			created_at, updated_at, workspace_id, role, settings, permissions, status,
			execution_agent_profile_id
		) VALUES (?, 'agent-claude', ?, ?, ?, 1, 0, ?, ?, ?, ?, '{}', '{}', 'idle', '')`,
			profile.id, profile.id, profile.id, profile.model, now, now, "ws-upgrade", profile.role)
	}
	exec(`INSERT INTO office_workspace_routing
		(workspace_id, enabled, default_tier, provider_order, provider_profiles, tier_per_reason, role_tiers, updated_at)
		VALUES (?, 1, 'balanced', '["claude-acp"]', ?, '{}', '{}', ?)`,
		"ws-upgrade", profiles, now)
}

func TestProvideRepositoriesSkipsOfficeRoutingMigrationWhenDynamicRoutingDisabled(t *testing.T) {
	clearOfficeMigrationFeatureEnv(t)
	home := t.TempDir()
	if _, err := bootOfficeMigrationStorage(t, officeMigrationStartupConfig(home, false)); err != nil {
		t.Fatalf("initial boot: %v", err)
	}
	cfgFalse := officeMigrationStartupConfig(home, false)
	seed := openStorageSQLite(t, cfgFalse)
	seedLegacyOfficeRoutingRow(t, seed,
		`{"claude-acp":{"execution_profile_ids":{"balanced":"p-claude-balanced"}}}`)
	if err := seed.Close(); err != nil {
		t.Fatalf("close seed database: %v", err)
	}

	if _, err := bootOfficeMigrationStorage(t, cfgFalse); err != nil {
		t.Fatalf("flag-off upgrade boot: %v", err)
	}
	check := openStorageSQLite(t, cfgFalse)
	var binding string
	if err := check.Get(&binding, `SELECT execution_agent_profile_id FROM agent_profiles WHERE id = 'office-ceo'`); err != nil {
		t.Fatalf("read office binding: %v", err)
	}
	if binding != "" {
		t.Fatalf("flag-off upgrade rebound Office agent to %q", binding)
	}
	var migrated int
	if err := check.Get(&migrated, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'office_routing_migration'`); err != nil {
		t.Fatalf("inspect migration table: %v", err)
	}
	if migrated != 0 {
		var markers int
		if err := check.Get(&markers, `SELECT COUNT(*) FROM office_routing_migration`); err != nil {
			t.Fatalf("count migration markers: %v", err)
		}
		if markers != 0 {
			t.Fatalf("flag-off upgrade migration markers = %d, want 0", markers)
		}
	}

	if _, err := bootOfficeMigrationStorage(t, officeMigrationStartupConfig(home, true)); err != nil {
		t.Fatalf("flag-on upgrade boot: %v", err)
	}
	check = openStorageSQLite(t, officeMigrationStartupConfig(home, true))
	if err := check.Get(&binding, `SELECT execution_agent_profile_id FROM agent_profiles WHERE id = 'office-ceo'`); err != nil {
		t.Fatalf("read migrated binding: %v", err)
	}
	if binding == "" {
		t.Fatal("flag-on upgrade did not bind Office agent")
	}
	var markers int
	if err := check.Get(&markers, `SELECT COUNT(*) FROM office_routing_migration WHERE workspace_id = 'ws-upgrade'`); err != nil || markers != 1 {
		t.Fatalf("migration markers = %d, %v; want 1", markers, err)
	}
}

func TestProvideRepositoriesFailsVisiblyOnOfficeRoutingMigrationError(t *testing.T) {
	clearOfficeMigrationFeatureEnv(t)
	home := t.TempDir()
	if _, err := bootOfficeMigrationStorage(t, officeMigrationStartupConfig(home, false)); err != nil {
		t.Fatalf("initial boot: %v", err)
	}
	cfg := officeMigrationStartupConfig(home, true)
	seed := openStorageSQLite(t, cfg)
	seedLegacyOfficeRoutingRow(t, seed, `{invalid-json`)
	if err := seed.Close(); err != nil {
		t.Fatalf("close seed database: %v", err)
	}
	if _, err := bootOfficeMigrationStorage(t, cfg); err == nil || !strings.Contains(err.Error(), "legacy Office routing migration") {
		t.Fatalf("flag-on upgrade boot error = %v, want visible migration failure", err)
	}
}
