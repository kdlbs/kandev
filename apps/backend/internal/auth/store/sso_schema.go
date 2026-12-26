package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
)

const currentSSOSchemaVersion = 3

const ssoSchemaLockKey int64 = 0x4b616e6465765353

func (s *Store) migrateSSOSchema() error {
	ctx := context.Background()
	current, err := existingSSOSchemaIsCurrent(ctx, s.db)
	if err != nil || current {
		return err
	}
	return s.runSSOSchemaMigration(ctx)
}

func existingSSOSchemaIsCurrent(ctx context.Context, conn *sqlx.DB) (bool, error) {
	versionTableExists, err := db.TableExists(conn, "auth_sso_schema_version")
	if err != nil {
		return false, fmt.Errorf("check SSO schema version table: %w", err)
	}
	if !versionTableExists {
		return false, nil
	}
	version, err := readSSOSchemaVersion(ctx, conn)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if version > currentSSOSchemaVersion {
		return false, fmt.Errorf("unsupported SSO schema version %d", version)
	}
	if version != currentSSOSchemaVersion {
		return false, nil
	}
	return true, validateSSOSchema(ctx, conn)
}

func (s *Store) runSSOSchemaMigration(ctx context.Context) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin SSO schema migration: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if dialect.IsPostgres(tx.DriverName()) {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`SELECT pg_advisory_xact_lock(?)`), ssoSchemaLockKey); err != nil {
			return fmt.Errorf("lock SSO schema migration: %w", err)
		}
	}
	if err := createSSOVersionTable(ctx, tx); err != nil {
		return err
	}
	version, err := readSSOSchemaVersion(ctx, tx)
	if err != nil {
		return err
	}
	if version > currentSSOSchemaVersion {
		return fmt.Errorf("unsupported SSO schema version %d", version)
	}
	if version == 0 {
		if err := applySSOSchemaV1(ctx, tx); err != nil {
			return err
		}
		if err := expandSSOSessionColumns(ctx, tx); err != nil {
			return err
		}
		version = 1
	}
	if version < 2 {
		if err := applySSOSchemaV2(ctx, tx); err != nil {
			return err
		}
		version = 2
	}
	if version < 3 {
		if err := applySSOSchemaV3(ctx, tx); err != nil {
			return err
		}
		version = 3
	}
	if version != currentSSOSchemaVersion {
		return fmt.Errorf("unsupported SSO schema version %d", version)
	}
	if err := writeSSOSchemaVersion(ctx, tx, currentSSOSchemaVersion); err != nil {
		return err
	}
	if err := validateSSOSchema(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit SSO schema migration: %w", err)
	}
	return nil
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
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_schema_version SET version = ? WHERE id = 1`), version)
	if err != nil {
		return fmt.Errorf("record SSO schema version: %w", err)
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

func validateSSOSchema(ctx context.Context, conn ssoSchemaQuerier) error {
	for table, required := range map[string][]string{
		"auth_sessions":                {"id", "user_id", "token_sha256", "sso_browser_sha256", "sso_generation", "credential_provenance"},
		"auth_sso_mode":                {"id", "mode", "revision", "updated_at"},
		"auth_mutation_guard":          {"id", "sequence"},
		"auth_sso_bindings":            {"id", "plugin_id", "provider_id", "issuer", "canonical_origin", "admission_groups_json", "revision", "enabled", "suspended", "pending_write_id", "pending_write_revision"},
		"auth_sso_binding_revisions":   {"binding_id", "revision", "config_sha256", "approved_digest", "slot_revision", "coverage_sha256"},
		"auth_sso_browser_generations": {"browser_id", "generation"},
		"auth_sso_attempts":            {"id", "binding_id", "state_sha256", "browser_sha256", "intent", "binding_revision", "package_digest", "runtime_generation", "nonce", "expires_at", "browser_generation", "predecessor_session_id", "predecessor_user_id", "credential_revision", "anonymous_marker", "consumed_at", "status", "start_sequence"},
		"auth_sso_links":               {"id", "binding_id", "issuer", "subject", "user_id", "mapped_org_admin", "credential_provenance", "link_generation", "last_sequence"},
		"auth_sso_audit_events":        {"id", "operation_id", "kind", "outcome", "created_at", "binding_revision", "sequence", "tenant_id", "reason_code", "source_ids_json", "role_changes_json"},
		"auth_sso_user_watermarks":     {"user_id", "generation", "last_sequence"},
		"auth_sso_retired_subjects":    {"binding_id", "issuer", "subject", "retired_at"},
	} {
		if err := requireSSOColumns(conn, table, required); err != nil {
			return err
		}
	}
	for index, expected := range map[string]string{
		"idx_auth_sso_bindings_provider":      "plugin_id, provider_id",
		"idx_auth_sso_attempts_state":         "state_sha256",
		"idx_auth_sso_links_subject":          "binding_id, issuer, subject",
		"idx_auth_sso_links_user":             "binding_id, user_id",
		"idx_auth_sso_binding_revisions_pair": "binding_id, revision",
		"idx_auth_sso_audit_operation":        "operation_id",
	} {
		definition, err := db.IndexDefinitionContext(ctx, conn, index)
		if err != nil {
			return fmt.Errorf("validate SSO index %s: %w", index, err)
		}
		normalized := strings.ToLower(strings.Join(strings.Fields(definition), " "))
		if !strings.Contains(normalized, "unique") || !ssoIndexColumnsMatch(normalized, expected) {
			return fmt.Errorf("SSO index %s has incompatible definition", index)
		}
	}
	definition, err := db.IndexDefinitionContext(ctx, conn, "idx_auth_sso_audit_binding_sequence")
	if err != nil {
		return fmt.Errorf("validate SSO index idx_auth_sso_audit_binding_sequence: %w", err)
	}
	if !ssoIndexColumnsMatch(strings.ToLower(strings.Join(strings.Fields(definition), " ")), "binding_id, sequence") {
		return fmt.Errorf("SSO index idx_auth_sso_audit_binding_sequence has incompatible definition")
	}
	var modeRows int
	if err := conn.GetContext(ctx, &modeRows, `SELECT COUNT(1) FROM auth_sso_mode`); err != nil {
		return fmt.Errorf("validate SSO mode row: %w", err)
	}
	if modeRows != 1 {
		return fmt.Errorf("SSO mode row count is %d, want one", modeRows)
	}
	var guardRows int
	if err := conn.GetContext(ctx, &guardRows, `SELECT COUNT(1) FROM auth_mutation_guard`); err != nil {
		return fmt.Errorf("validate auth mutation guard: %w", err)
	}
	if guardRows != 1 {
		return fmt.Errorf("auth mutation guard row count is %d, want one", guardRows)
	}
	return validateSSOSchemaV2Shape(ctx, conn)
}

func validateSSOSchemaV2Shape(ctx context.Context, conn ssoSchemaQuerier) error {
	if err := validateSSOSchemaV3Shape(ctx, conn); err != nil {
		return err
	}
	for _, table := range []string{"auth_sso_user_watermarks", "auth_sso_retired_subjects"} {
		columns, err := db.TableSchemaContext(ctx, conn, table)
		if err != nil {
			return fmt.Errorf("read SSO table %s: %w", table, err)
		}
		expected := map[string]map[string]bool{
			"auth_sso_user_watermarks": {
				"user_id": true, "generation": true, "last_sequence": true,
			},
			"auth_sso_retired_subjects": {
				"binding_id": true, "issuer": true, "subject": true, "retired_at": true,
			},
		}[table]
		if len(columns) != len(expected) {
			return fmt.Errorf("SSO table %s has %d columns, want %d", table, len(columns), len(expected))
		}
		for _, column := range columns {
			if !expected[column.Name] {
				return fmt.Errorf("SSO table %s has unexpected column %s", table, column.Name)
			}
		}
	}
	return nil
}

func validateSSOSchemaV3Shape(ctx context.Context, conn ssoSchemaQuerier) error {
	columns, err := db.TableColumns(conn, "auth_sso_binding_revisions")
	if err != nil {
		return fmt.Errorf("read SSO binding revisions columns: %w", err)
	}
	if !columns["coverage_sha256"] {
		return fmt.Errorf("SSO binding revisions are missing coverage_sha256")
	}
	return nil
}

func requireSSOColumns(conn db.SchemaQuerier, table string, required []string) error {
	columns, err := db.TableColumns(conn, table)
	if err != nil {
		return fmt.Errorf("read SSO table %s: %w", table, err)
	}
	for _, name := range required {
		if !columns[name] {
			return fmt.Errorf("SSO table %s is missing column %s", table, name)
		}
	}
	return nil
}

func ssoIndexColumnsMatch(definition, columns string) bool {
	compactDefinition := strings.NewReplacer(" ", "", "`", "", "\"", "").Replace(definition)
	compactColumns := strings.NewReplacer(" ", "", "`", "", "\"", "").Replace(columns)
	return strings.Contains(compactDefinition, "("+compactColumns+")")
}
