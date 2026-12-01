package store

import (
	"fmt"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
)

// initSchema creates the auth tables. The DDL is shared between SQLite and
// Postgres with per-driver timestamp-type substitution (same pattern as
// internal/runtimeflags). All statements are replay-safe (ADR 0027).
func (s *Store) initSchema() error {
	timestampType := "DATETIME"
	if dialect.IsPostgres(s.db.DriverName()) {
		timestampType = "TIMESTAMPTZ"
	}
	statements := []string{
		`CREATE TABLE IF NOT EXISTS auth_mutation_guard (id INTEGER PRIMARY KEY CHECK (id = 1))`,
		`INSERT INTO auth_mutation_guard (id) VALUES (1) ON CONFLICT (id) DO NOTHING`,
		`CREATE TABLE IF NOT EXISTS auth_setup_state (id INTEGER PRIMARY KEY CHECK (id = 1), completed BOOLEAN NOT NULL)`,
		`INSERT INTO auth_setup_state (id, completed) VALUES (1, FALSE) ON CONFLICT (id) DO NOTHING`,
		`CREATE TABLE IF NOT EXISTS auth_login_settings (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			local_login TEXT NOT NULL CHECK (local_login IN ('all', 'admins', 'none'))
		)`,
		`INSERT INTO auth_login_settings (id, local_login) VALUES (1, 'all') ON CONFLICT (id) DO NOTHING`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_identities (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			provider TEXT NOT NULL DEFAULT 'local',
			subject TEXT NOT NULL DEFAULT '',
			password_hash TEXT NOT NULL DEFAULT '',
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (user_id, provider),
			UNIQUE (provider, subject)
		)`, timestampType, timestampType),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_sso_identities (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			plugin_id TEXT NOT NULL,
			provider_id TEXT NOT NULL,
			issuer TEXT NOT NULL,
			subject TEXT NOT NULL,
			created_at %s NOT NULL,
			UNIQUE (plugin_id, provider_id, subject),
			UNIQUE (user_id, plugin_id, provider_id)
		)`, timestampType),
		`CREATE TABLE IF NOT EXISTS auth_sso_login_evidence (
			identity_id TEXT PRIMARY KEY REFERENCES auth_sso_identities(id) ON DELETE CASCADE,
			fence BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS auth_sso_provider_policies (
			plugin_id TEXT NOT NULL,
			provider_id TEXT NOT NULL,
			issuer TEXT NOT NULL,
			authorization_endpoint TEXT NOT NULL,
			label TEXT NOT NULL,
			org_id TEXT NOT NULL,
			setup_default_org BOOLEAN NOT NULL,
			enabled BOOLEAN NOT NULL,
			adapter_revision TEXT NOT NULL,
			default_role TEXT NOT NULL,
			admission_rules TEXT NOT NULL,
			revision BIGINT NOT NULL,
			fence BIGINT NOT NULL,
			PRIMARY KEY (plugin_id, provider_id)
		)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_sessions (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			token_sha256 TEXT NOT NULL UNIQUE,
			created_at %s NOT NULL,
			expires_at %s NOT NULL,
			last_seen_at %s NOT NULL,
			user_agent TEXT NOT NULL DEFAULT '',
			ip TEXT NOT NULL DEFAULT ''
		)`, timestampType, timestampType, timestampType),
		`CREATE INDEX IF NOT EXISTS idx_auth_sessions_user ON auth_sessions(user_id)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_browser_owners (
			id TEXT PRIMARY KEY,
			revision BIGINT NOT NULL DEFAULT 0,
			session_id TEXT NOT NULL DEFAULT '',
			lease_until %s NOT NULL,
			revoked BOOLEAN NOT NULL DEFAULT FALSE,
			cleanup_id TEXT NOT NULL DEFAULT '',
			cleanup_until %s
		)`, timestampType, timestampType),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_browser_leases (
			id TEXT PRIMARY KEY,
			owner_id TEXT NOT NULL REFERENCES auth_browser_owners(id),
			confirm_until %s NOT NULL,
			delivery_until %s NOT NULL
		)`, timestampType, timestampType),
		`CREATE INDEX IF NOT EXISTS idx_auth_browser_leases_owner ON auth_browser_leases(owner_id, confirm_until)`,
		`CREATE TABLE IF NOT EXISTS auth_browser_slots (
			owner_id TEXT NOT NULL REFERENCES auth_browser_owners(id),
			revision BIGINT NOT NULL,
			name TEXT NOT NULL UNIQUE,
			session_id TEXT NOT NULL UNIQUE,
			token_sha256 TEXT NOT NULL,
			observed BOOLEAN NOT NULL DEFAULT FALSE,
			cleanup_id TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (owner_id, revision)
		)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_api_tokens (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			name TEXT NOT NULL,
			prefix TEXT NOT NULL,
			token_sha256 TEXT NOT NULL UNIQUE,
			created_at %s NOT NULL,
			last_used_at %s,
			expires_at %s
		)`, timestampType, timestampType, timestampType),
		`CREATE INDEX IF NOT EXISTS idx_auth_api_tokens_user ON auth_api_tokens(user_id)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_invites (
			id TEXT PRIMARY KEY,
			token_sha256 TEXT NOT NULL UNIQUE,
			email TEXT NOT NULL DEFAULT '',
			role TEXT NOT NULL DEFAULT 'member',
			created_by TEXT NOT NULL,
			created_at %s NOT NULL,
			expires_at %s NOT NULL,
			used_by TEXT,
			used_at %s
		)`, timestampType, timestampType, timestampType),
	}
	for _, stmt := range statements {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("auth schema: %w", err)
		}
	}
	// An invite mints a member of exactly one organization, so it carries the
	// minting admin's org. CREATE TABLE IF NOT EXISTS is a no-op on an
	// existing database, so the column also needs an ADD COLUMN (ADR 0027).
	migrate := db.NewRequiredMigrateLogger(s.db, nil)
	if err := migrate.Apply(
		"auth_invites.org_id",
		`ALTER TABLE auth_invites ADD COLUMN org_id TEXT NOT NULL DEFAULT ''`,
	); err != nil {
		return fmt.Errorf("auth schema migration: %w", err)
	}
	if err := migrate.Err(); err != nil {
		return fmt.Errorf("auth schema migration: %w", err)
	}
	return nil
}
