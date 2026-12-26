package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
)

const currentSSOSchemaVersion = 3

const ssoSchemaLockKey int64 = 0x4b616e6465765353

func (s *Store) migrateSSOSchema() error {
	ctx := context.Background()
	version, exists, err := readExistingSSOSchemaVersion(ctx, s.db)
	if err != nil {
		return err
	}
	if exists {
		if err := validateSSOSchemaVersion(ctx, s.db, version); err != nil {
			return err
		}
		s.ssoSchemaVersion = version
		return nil
	}
	for _, table := range []string{"sso_unit_grant_schema_version", "sso_unit_grants", "sso_unit_link_authority", "sso_unit_user_grant_generations", "sso_unit_rule_targets"} {
		exists, err := db.TableExists(s.db, table)
		if err != nil {
			return fmt.Errorf("check SSO unit grants before auth initialization: %w", err)
		}
		if exists {
			return errors.New("auth SSO schema marker is missing while SSO unit grant schema exists")
		}
	}
	if err := rejectPartialSSOSchema(ctx, s.db); err != nil {
		return err
	}
	if err := s.initializeSSOSchemaV1(ctx); err != nil {
		return err
	}
	s.ssoSchemaVersion = 1
	return nil
}

func existingSSOSchemaIsCurrent(ctx context.Context, conn *sqlx.DB) (bool, error) {
	version, exists, err := readExistingSSOSchemaVersion(ctx, conn)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	if err := validateSSOSchemaVersion(ctx, conn, version); err != nil {
		return false, err
	}
	return true, nil
}

func readExistingSSOSchemaVersion(ctx context.Context, conn *sqlx.DB) (int, bool, error) {
	versionTableExists, err := db.TableExists(conn, "auth_sso_schema_version")
	if err != nil {
		return 0, false, fmt.Errorf("check SSO schema version table: %w", err)
	}
	if !versionTableExists {
		return 0, false, nil
	}
	version, err := readSSOSchemaVersion(ctx, conn)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, fmt.Errorf("SSO schema version marker has no id 1 row")
	}
	if err != nil {
		return 0, false, err
	}
	var markerRows int
	if err := conn.GetContext(ctx, &markerRows, `SELECT COUNT(*) FROM auth_sso_schema_version`); err != nil {
		return 0, false, fmt.Errorf("count SSO schema version rows: %w", err)
	}
	if markerRows != 1 {
		return 0, false, fmt.Errorf("SSO schema version marker row count is %d, want one", markerRows)
	}
	if version < 1 || version > currentSSOSchemaVersion {
		return 0, false, fmt.Errorf("unsupported SSO schema version %d", version)
	}
	return version, true, nil
}

func rejectPartialSSOSchema(ctx context.Context, conn db.ContextSchemaQuerier) error {
	for _, table := range []string{
		"auth_sso_mode", "auth_mutation_guard", "auth_sso_bindings", "auth_sso_binding_revisions",
		"auth_sso_browser_generations", "auth_sso_attempts", "auth_sso_links", "auth_sso_audit_events",
		"auth_sso_user_watermarks", "auth_sso_retired_subjects",
	} {
		exists, err := db.TableExistsContext(ctx, conn, table)
		if err != nil {
			return fmt.Errorf("check partial SSO schema table %s: %w", table, err)
		}
		if exists {
			return fmt.Errorf("SSO schema marker is missing while table %s exists", table)
		}
	}
	return nil
}

func (s *Store) initializeSSOSchemaV1(ctx context.Context) error {
	return s.prepareSSOSchema(ctx, 1)
}

func (s *Store) prepareLatestSSOSchema() error {
	return s.prepareSSOSchema(context.Background(), currentSSOSchemaVersion)
}

func (s *Store) prepareSSOSchema(ctx context.Context, targetVersion int) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin SSO schema preparation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := PrepareSSOSchemaInTransaction(ctx, tx, targetVersion); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit SSO schema preparation: %w", err)
	}
	s.ssoSchemaVersion = targetVersion
	return nil
}

// PrepareSSOSchemaInTransaction applies the exact auth SSO expansion to the
// requested version inside the caller's transaction. Maintenance callers own
// database exclusion and commit or roll back the entire pair with grants.
func PrepareSSOSchemaInTransaction(ctx context.Context, tx *sqlx.Tx, targetVersion int) error {
	if targetVersion < 1 || targetVersion > currentSSOSchemaVersion {
		return fmt.Errorf("unsupported SSO schema version %d", targetVersion)
	}
	if err := LockSSOSchemaPreparationInTransaction(ctx, tx); err != nil {
		return err
	}
	versionTableExists, err := db.TableExists(tx, "auth_sso_schema_version")
	if err != nil {
		return fmt.Errorf("check SSO schema version table: %w", err)
	}
	markerCreated := !versionTableExists
	if markerCreated {
		if err := rejectPartialSSOSchema(ctx, tx); err != nil {
			return err
		}
		if err := createSSOVersionTable(ctx, tx); err != nil {
			return err
		}
	}
	version, err := readSSOSchemaVersion(ctx, tx)
	if err != nil {
		return err
	}
	if version > targetVersion {
		return fmt.Errorf("unsupported SSO schema version %d", version)
	}
	if version == targetVersion {
		return validateSSOSchemaVersion(ctx, tx, version)
	}
	if version == 0 {
		if !markerCreated {
			return errors.New("persisted SSO schema version 0 is invalid")
		}
		if err := applySSOSchemaV1(ctx, tx); err != nil {
			return err
		}
		if err := expandSSOSessionColumns(ctx, tx); err != nil {
			return err
		}
		version = 1
	}
	if targetVersion >= 2 && version < 2 {
		if err := applySSOSchemaV2(ctx, tx); err != nil {
			return err
		}
		version = 2
	}
	if targetVersion >= 3 && version < 3 {
		if err := applySSOSchemaV3(ctx, tx); err != nil {
			return err
		}
		version = 3
	}
	if version != targetVersion {
		return fmt.Errorf("unsupported SSO schema version %d", version)
	}
	if err := writeSSOSchemaVersion(ctx, tx, targetVersion); err != nil {
		return err
	}
	return validateSSOSchemaVersion(ctx, tx, targetVersion)
}

// LockSSOSchemaPreparationInTransaction takes the auth-first SSO preparation
// lock order before maintenance inspects or locks affected PostgreSQL tables.
func LockSSOSchemaPreparationInTransaction(ctx context.Context, tx *sqlx.Tx) error {
	if !dialect.IsPostgres(tx.DriverName()) {
		return nil
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`SELECT pg_advisory_xact_lock(?)`), ssoSchemaLockKey); err != nil {
		return fmt.Errorf("lock SSO schema preparation: %w", err)
	}
	return nil
}

// ValidateSSOSchemaInTransaction verifies one exact persisted SSO schema
// version without applying or recording a migration.
func ValidateSSOSchemaInTransaction(ctx context.Context, conn interface {
	db.ContextSchemaQuerier
	GetContext(context.Context, any, string, ...any) error
}, version int) error {
	return validateSSOSchemaVersion(ctx, conn, version)
}

func expandSSOSessionColumns(ctx context.Context, tx *sqlx.Tx) error {
	columns, err := db.TableColumns(tx, "auth_sessions")
	if err != nil {
		return fmt.Errorf("read auth session columns: %w", err)
	}
	for name, definition := range map[string]string{
		"sso_browser_sha256":    "TEXT NOT NULL DEFAULT ''",
		"sso_generation":        "BIGINT NOT NULL DEFAULT 0",
		"credential_provenance": "TEXT NOT NULL DEFAULT 'legacy'",
	} {
		if columns[name] {
			continue
		}
		if _, err := tx.ExecContext(ctx, "ALTER TABLE auth_sessions ADD COLUMN "+name+" "+definition); err != nil {
			return fmt.Errorf("add auth session column %s: %w", name, err)
		}
	}
	return nil
}

func createSSOVersionTable(ctx context.Context, tx *sqlx.Tx) error {
	_, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS auth_sso_schema_version (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		version INTEGER NOT NULL
	)`)
	if err != nil {
		return fmt.Errorf("create SSO schema version table: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO auth_sso_schema_version (id, version)
		VALUES (1, 0) ON CONFLICT (id) DO NOTHING`)
	if err != nil {
		return fmt.Errorf("initialize SSO schema version: %w", err)
	}
	return nil
}

type ssoSchemaQuerier interface {
	db.ContextSchemaQuerier
	GetContext(context.Context, any, string, ...any) error
}

func readSSOSchemaVersion(ctx context.Context, conn ssoSchemaQuerier) (int, error) {
	var version int
	if err := conn.GetContext(ctx, &version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil {
		return 0, fmt.Errorf("read SSO schema version: %w", err)
	}
	return version, nil
}

func writeSSOSchemaVersion(ctx context.Context, tx *sqlx.Tx, version int) error {
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_schema_version SET version = ? WHERE id = 1`), version)
	if err != nil {
		return fmt.Errorf("record SSO schema version: %w", err)
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		return fmt.Errorf("record SSO schema version: affected %d rows", affected)
	}
	return nil
}

func applySSOSchemaV1(ctx context.Context, tx *sqlx.Tx) error {
	timestampType := "DATETIME"
	if dialect.IsPostgres(tx.DriverName()) {
		timestampType = "TIMESTAMPTZ"
	}
	for _, statement := range ssoSchemaV1Statements(timestampType) {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply SSO schema version 1: %w", err)
		}
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_mode (id, mode, revision, updated_at)
		VALUES (1, 'legacy', 1, ?) ON CONFLICT (id) DO NOTHING`), time.Now().UTC())
	if err != nil {
		return fmt.Errorf("initialize SSO mode: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO auth_mutation_guard (id) VALUES (1) ON CONFLICT (id) DO NOTHING`); err != nil {
		return fmt.Errorf("initialize auth mutation guard: %w", err)
	}
	return nil
}

func ssoSchemaV1Statements(timestampType string) []string {
	statements := ssoSchemaV1BaseStatements(timestampType)
	statements = append(statements, ssoSchemaV1AttemptStatements(timestampType)...)
	statements = append(statements, ssoSchemaV1LinkStatements(timestampType)...)
	return append(statements, ssoSchemaV1IndexStatements()...)
}

func ssoSchemaV1BaseStatements(timestampType string) []string {
	return []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_sso_mode (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			mode TEXT NOT NULL CHECK (mode IN ('legacy', 'active')),
			revision BIGINT NOT NULL CHECK (revision > 0),
			updated_at %s NOT NULL
		)`, timestampType),
		`CREATE TABLE IF NOT EXISTS auth_mutation_guard (
			id INTEGER PRIMARY KEY CHECK (id = 1)
		)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_sso_bindings (
			id TEXT PRIMARY KEY,
			plugin_id TEXT NOT NULL,
			provider_id TEXT NOT NULL,
			issuer TEXT NOT NULL,
			authorization_endpoint TEXT NOT NULL,
			canonical_origin TEXT NOT NULL,
			client_id TEXT NOT NULL,
			group_claim TEXT NOT NULL,
			default_role TEXT NOT NULL,
			admission_domains_json TEXT NOT NULL,
			admission_groups_json TEXT NOT NULL,
			role_rules_json TEXT NOT NULL,
			trust_unverified_email BOOLEAN NOT NULL DEFAULT FALSE,
			sync_role BOOLEAN NOT NULL DEFAULT FALSE,
			client_secret_ref TEXT NOT NULL,
			org_id TEXT NOT NULL,
			scope_kind TEXT NOT NULL CHECK (scope_kind IN ('instance', 'organization')),
			package_digest TEXT NOT NULL,
			revision BIGINT NOT NULL CHECK (revision > 0),
			enabled BOOLEAN NOT NULL DEFAULT FALSE,
			created_at %s NOT NULL,
			updated_at %s NOT NULL
		)`, timestampType, timestampType),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_sso_binding_revisions (
			binding_id TEXT NOT NULL REFERENCES auth_sso_bindings(id) ON DELETE CASCADE,
			revision BIGINT NOT NULL CHECK (revision > 0),
			config_sha256 TEXT NOT NULL,
			approved_digest TEXT NOT NULL,
			created_at %s NOT NULL,
			PRIMARY KEY (binding_id, revision)
		)`, timestampType),
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_auth_sso_binding_revisions_pair ON auth_sso_binding_revisions(binding_id, revision)`,
	}
}

func ssoSchemaV1AttemptStatements(timestampType string) []string {
	return []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_sso_browser_generations (
			browser_id TEXT PRIMARY KEY,
			generation BIGINT NOT NULL CHECK (generation >= 0),
			updated_at %s NOT NULL
		)`, timestampType),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_sso_attempts (
			id TEXT PRIMARY KEY,
			binding_id TEXT NOT NULL REFERENCES auth_sso_bindings(id) ON DELETE CASCADE,
			state_sha256 TEXT NOT NULL,
			browser_sha256 TEXT NOT NULL,
			intent TEXT NOT NULL CHECK (intent IN ('signin', 'connect')),
			binding_revision BIGINT NOT NULL,
			package_digest TEXT NOT NULL DEFAULT '',
			runtime_generation BIGINT NOT NULL DEFAULT 0,
			nonce TEXT NOT NULL,
			expires_at %s NOT NULL,
			browser_generation BIGINT NOT NULL,
			predecessor_session_id TEXT NOT NULL DEFAULT '',
			predecessor_user_id TEXT NOT NULL DEFAULT '',
			credential_revision TEXT NOT NULL DEFAULT '',
			anonymous_marker TEXT NOT NULL DEFAULT '',
			consumed_at %s,
			status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'reserved', 'consumed', 'expired'))
		)`, timestampType, timestampType),
	}
}

func ssoSchemaV1LinkStatements(timestampType string) []string {
	return []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_sso_links (
			id TEXT PRIMARY KEY,
			binding_id TEXT NOT NULL REFERENCES auth_sso_bindings(id) ON DELETE CASCADE,
			issuer TEXT NOT NULL,
			subject TEXT NOT NULL,
			user_id TEXT NOT NULL,
			mapped_org_admin BOOLEAN NOT NULL DEFAULT FALSE,
			credential_provenance TEXT NOT NULL CHECK (credential_provenance IN ('sso', 'local_password')),
			created_at %s NOT NULL
		)`, timestampType),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_sso_audit_events (
			id TEXT PRIMARY KEY,
			operation_id TEXT NOT NULL UNIQUE,
			actor_user_id TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL,
			binding_id TEXT NOT NULL DEFAULT '',
			user_id TEXT NOT NULL DEFAULT '',
			outcome TEXT NOT NULL,
			created_at %s NOT NULL
		)`, timestampType),
	}
}

func ssoSchemaV1IndexStatements() []string {
	return []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_auth_sso_audit_operation ON auth_sso_audit_events(operation_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_auth_sso_bindings_provider ON auth_sso_bindings(plugin_id, provider_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_auth_sso_attempts_state ON auth_sso_attempts(state_sha256)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_sso_attempts_browser ON auth_sso_attempts(browser_sha256, expires_at)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_auth_sso_links_subject ON auth_sso_links(binding_id, issuer, subject)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_auth_sso_links_user ON auth_sso_links(binding_id, user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_sso_links_account ON auth_sso_links(user_id)`,
	}
}

type ssoSchemaV2Column struct {
	table      string
	name       string
	definition string
}

// ssoSchemaV2Columns is ordered so the physical column order is deterministic
// across restarts and engines for the upgrade comparator.
var ssoSchemaV2Columns = []ssoSchemaV2Column{
	{"auth_mutation_guard", "sequence", "BIGINT NOT NULL DEFAULT 0"},
	{"auth_sso_attempts", "start_sequence", "BIGINT NOT NULL DEFAULT 0"},
	{"auth_sso_links", "link_generation", "BIGINT NOT NULL DEFAULT 0"},
	{"auth_sso_links", "last_sequence", "BIGINT NOT NULL DEFAULT 0"},
	{"auth_sso_audit_events", "binding_revision", "BIGINT NOT NULL DEFAULT 0"},
	{"auth_sso_audit_events", "sequence", "BIGINT NOT NULL DEFAULT 0"},
	{"auth_sso_audit_events", "tenant_id", "TEXT NOT NULL DEFAULT ''"},
	{"auth_sso_audit_events", "reason_code", "TEXT NOT NULL DEFAULT ''"},
	{"auth_sso_audit_events", "source_ids_json", "TEXT NOT NULL DEFAULT '[]'"},
	{"auth_sso_audit_events", "role_changes_json", "TEXT NOT NULL DEFAULT '{}'"},
	{"auth_sso_bindings", "suspended", "BOOLEAN NOT NULL DEFAULT FALSE"},
	{"auth_sso_bindings", "pending_write_id", "TEXT NOT NULL DEFAULT ''"},
	{"auth_sso_bindings", "pending_write_revision", "BIGINT NOT NULL DEFAULT 0"},
	{"auth_sso_binding_revisions", "slot_revision", "TEXT NOT NULL DEFAULT ''"},
}

func applySSOSchemaV3(ctx context.Context, tx *sqlx.Tx) error {
	columns, err := db.TableColumns(tx, "auth_sso_binding_revisions")
	if err != nil {
		return fmt.Errorf("read auth_sso_binding_revisions columns for SSO schema v3: %w", err)
	}
	if !columns["coverage_sha256"] {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE auth_sso_binding_revisions
			ADD COLUMN coverage_sha256 TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("add SSO schema v3 coverage column: %w", err)
		}
	}
	return nil
}

func applySSOSchemaV2(ctx context.Context, tx *sqlx.Tx) error {
	timestampType := "DATETIME"
	if dialect.IsPostgres(tx.DriverName()) {
		timestampType = "TIMESTAMPTZ"
	}
	existing := map[string]map[string]bool{}
	for _, column := range ssoSchemaV2Columns {
		columns, ok := existing[column.table]
		if !ok {
			var err error
			columns, err = db.TableColumns(tx, column.table)
			if err != nil {
				return fmt.Errorf("read %s columns for SSO schema v2: %w", column.table, err)
			}
			existing[column.table] = columns
		}
		if columns[column.name] {
			continue
		}
		if _, err := tx.ExecContext(ctx, "ALTER TABLE "+column.table+" ADD COLUMN "+column.name+" "+column.definition); err != nil {
			return fmt.Errorf("add SSO schema v2 column %s.%s: %w", column.table, column.name, err)
		}
	}
	statements := []string{
		`CREATE TABLE IF NOT EXISTS auth_sso_user_watermarks (
			user_id TEXT NOT NULL PRIMARY KEY,
			generation BIGINT NOT NULL DEFAULT 0,
			last_sequence BIGINT NOT NULL DEFAULT 0
		)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS auth_sso_retired_subjects (
			binding_id TEXT NOT NULL REFERENCES auth_sso_bindings(id) ON DELETE CASCADE,
			issuer TEXT NOT NULL,
			subject TEXT NOT NULL,
			retired_at %s NOT NULL,
			PRIMARY KEY (binding_id, issuer, subject)
		)`, timestampType),
		`CREATE INDEX IF NOT EXISTS idx_auth_sso_audit_binding_sequence ON auth_sso_audit_events(binding_id, sequence)`,
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply SSO schema version 2: %w", err)
		}
	}
	return nil
}
