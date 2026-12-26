package store

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/testutil"
)

func newLatestTestStore(t *testing.T) *Store {
	t.Helper()
	s := newTestStore(t)
	if err := s.prepareLatestSSOSchema(); err != nil {
		t.Fatalf("prepare latest SSO schema: %v", err)
	}
	return s
}

func TestOrdinarySSOStartupPreservesSupportedAuthVersions(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		for _, targetVersion := range []int{1, 2, 3} {
			t.Run(fmt.Sprintf("%s/v%d", engine, targetVersion), func(t *testing.T) {
				s := newOrdinaryStoreForEngine(t, engine)
				if targetVersion > 1 {
					if err := s.prepareSSOSchema(context.Background(), targetVersion); err != nil {
						t.Fatalf("prepare profile v%d: %v", targetVersion, err)
					}
				}
				if s.SSOSchemaVersion() != targetVersion {
					t.Fatalf("prepared auth schema = %d, want %d", s.SSOSchemaVersion(), targetVersion)
				}
				if _, err := s.db.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
					t.Fatal(err)
				}
				replayed, err := New(s.db, s.db)
				if err != nil {
					t.Fatalf("ordinary replay: %v", err)
				}
				if replayed.SSOSchemaVersion() != targetVersion {
					t.Fatalf("ordinary replay changed auth schema to %d, want %d", replayed.SSOSchemaVersion(), targetVersion)
				}
				var marker int
				var mode string
				if err := s.db.Get(&marker, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil {
					t.Fatal(err)
				}
				if err := s.db.Get(&mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil {
					t.Fatal(err)
				}
				if marker != targetVersion || mode != "active" {
					t.Fatalf("ordinary replay changed durable state: marker=%d mode=%s", marker, mode)
				}
			})
		}
	}
}

func TestSchemaInitializesSSOModeAsLegacy(t *testing.T) {
	s := newLatestTestStore(t)
	mode, err := s.GetSSOMode(context.Background())
	if err != nil {
		t.Fatalf("read SSO mode: %v", err)
	}
	if mode != SSOModeLegacy {
		t.Fatalf("SSO mode = %q, want legacy", mode)
	}
}

func TestSSOSchemaReplayPreservesSeededMode(t *testing.T) {
	s := newLatestTestStore(t)
	if _, err := s.db.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := s.initSchema(); err != nil {
		t.Fatalf("replay schema: %v", err)
	}
	var mode string
	var version int
	if err := s.db.Get(&mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Get(&version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if mode != "active" || version != currentSSOSchemaVersion {
		t.Fatalf("schema replay changed mode/version to %q/%d", mode, version)
	}
}

func TestSSOSchemaReplayInsideExistingTransaction(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			s := newTestStoreForEngine(t, engine)
			s.db.SetMaxOpenConns(1)
			if _, err := s.db.Exec(`BEGIN`); err != nil {
				t.Fatalf("begin caller transaction: %v", err)
			}
			transactionOpen := true
			t.Cleanup(func() {
				if transactionOpen {
					_, _ = s.db.Exec(`ROLLBACK`)
				}
			})
			if err := s.initSchema(); err != nil {
				t.Fatalf("replay initialized SSO schema in caller transaction: %v", err)
			}
			if _, err := s.db.Exec(`ROLLBACK`); err != nil {
				t.Fatalf("rollback caller transaction: %v", err)
			}
			transactionOpen = false
		})
	}
}

func TestSSOSchemaPreservesLegacySessionAsGenerationZero(t *testing.T) {
	s := newLatestTestStore(t)
	now := time.Now().UTC()
	if _, err := s.db.Exec(s.db.Rebind(`INSERT INTO auth_sessions
		(id, user_id, token_sha256, created_at, expires_at, last_seen_at, user_agent, ip)
		VALUES ('legacy-session', 'user-1', 'legacy-hash', ?, ?, ?, '', '')`), now, now, now); err != nil {
		t.Fatal(err)
	}
	if err := s.initSchema(); err != nil {
		t.Fatalf("replay SSO schema: %v", err)
	}
	var session Session
	if err := s.db.Get(&session, `SELECT * FROM auth_sessions WHERE id = 'legacy-session'`); err != nil {
		t.Fatal(err)
	}
	if session.UserID != "user-1" || session.TokenHash != "legacy-hash" || session.SSOBrowserSHA256 != "" || session.SSOGeneration != 0 {
		t.Fatalf("legacy session changed on expansion: %+v", session)
	}
}

func TestSSOSchemaRejectsUnknownVersion(t *testing.T) {
	s := newLatestTestStore(t)
	if _, err := s.db.Exec(`UPDATE auth_sso_schema_version SET version = 99 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := s.initSchema(); err == nil || !strings.Contains(err.Error(), "unsupported SSO schema version 99") {
		t.Fatalf("schema replay error = %v, want unknown version refusal", err)
	}
}

func TestOrdinarySSOStartupRejectsCoverageVersionMismatches(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		for _, test := range []struct {
			name     string
			marker   int
			removeV3 bool
		}{
			{name: "v2-with-coverage", marker: 2},
			{name: "v3-without-coverage", marker: 3, removeV3: true},
		} {
			t.Run(engine+"/"+test.name, func(t *testing.T) {
				s := newTestStoreForEngine(t, engine)
				if test.removeV3 {
					if _, err := s.db.Exec(`ALTER TABLE auth_sso_binding_revisions DROP COLUMN coverage_sha256`); err != nil {
						t.Fatalf("remove v3 coverage: %v", err)
					}
				}
				if _, err := s.db.Exec(s.db.Rebind(`UPDATE auth_sso_schema_version SET version = ? WHERE id = 1`), test.marker); err != nil {
					t.Fatalf("set auth marker: %v", err)
				}
				if _, err := New(s.db, s.db); err == nil {
					t.Fatal("ordinary startup accepted a marker and shape from different profiles")
				}
				var marker int
				if err := s.db.Get(&marker, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil || marker != test.marker {
					t.Fatalf("refusal changed auth marker to %d: %v", marker, err)
				}
			})
		}
	}
}

func TestSSOSchemaRejectsIncompleteVersionOneWithoutRepair(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		for _, missingTable := range []string{"auth_sso_mode", "auth_mutation_guard"} {
			t.Run(engine+"/"+missingTable, func(t *testing.T) {
				s := newTestStoreForEngine(t, engine)
				if _, err := s.db.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
					t.Fatal(err)
				}
				if _, err := s.db.Exec(`DROP TABLE ` + missingTable); err != nil {
					t.Fatalf("remove required table: %v", err)
				}
				if err := s.initSchema(); err == nil {
					t.Fatal("version 1 with a missing required table was accepted")
				}
				var version int
				if err := s.db.Get(&version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil || version != currentSSOSchemaVersion {
					t.Fatalf("schema version after refusal = %d err=%v, want unchanged version 1", version, err)
				}
				exists, err := db.TableExists(s.db, missingTable)
				if err != nil || exists {
					t.Fatalf("missing table after refusal exists=%v err=%v; schema was silently repaired", exists, err)
				}
				if missingTable == "auth_mutation_guard" {
					var mode string
					if err := s.db.Get(&mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil || mode != "active" {
						t.Fatalf("mode after guard refusal = %q err=%v, want unchanged active mode", mode, err)
					}
				}
			})
		}
	}
}

func TestSSOSchemaRejectsBrokenVersionOneIndexWithoutRepair(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			s := newTestStoreForEngine(t, engine)
			if _, err := s.db.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.db.Exec(`DROP INDEX idx_auth_sso_links_user`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.db.Exec(`CREATE INDEX idx_auth_sso_links_user ON auth_sso_links(user_id)`); err != nil {
				t.Fatal(err)
			}
			brokenBefore, err := db.IndexDefinitionContext(context.Background(), s.db, "idx_auth_sso_links_user")
			if err != nil {
				t.Fatal(err)
			}
			if err := s.initSchema(); err == nil || !strings.Contains(err.Error(), "idx_auth_sso_links_user") {
				t.Fatalf("replay error = %v, want incompatible-index refusal", err)
			}
			var version int
			var mode string
			if err := s.db.Get(&version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil {
				t.Fatal(err)
			}
			if err := s.db.Get(&mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil {
				t.Fatal(err)
			}
			brokenAfter, err := db.IndexDefinitionContext(context.Background(), s.db, "idx_auth_sso_links_user")
			if err != nil {
				t.Fatal(err)
			}
			if version != currentSSOSchemaVersion || mode != "active" || brokenAfter != brokenBefore {
				t.Fatalf("refusal repaired or reset schema: version=%d mode=%q index-before=%q index-after=%q", version, mode, brokenBefore, brokenAfter)
			}
		})
	}
}

func TestSSOSchemaCatalogReadFailureIsNotTreatedAsAbsence(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			s := newTestStoreForEngine(t, engine)
			if err := s.db.Close(); err != nil {
				t.Fatalf("close schema database: %v", err)
			}
			version, err := s.preflightSSOSchema(context.Background())
			if err == nil || version != 0 {
				t.Fatalf("closed-catalog read version=%d err=%v, want an explicit catalog error", version, err)
			}
		})
	}
}

func TestAuthSSOStartupRejectsGrantSchemaWithoutAuthSchema(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			s := newTestStoreForEngine(t, engine)
			for _, table := range []string{
				"auth_sso_attempts", "auth_sso_links", "auth_sso_retired_subjects", "auth_sso_user_watermarks",
				"auth_sso_binding_revisions", "auth_sso_audit_events",
				"auth_sso_browser_generations", "auth_sso_bindings", "auth_sso_mode", "auth_mutation_guard",
				"auth_sso_schema_version",
			} {
				if _, err := s.db.Exec("DROP TABLE " + table); err != nil {
					t.Fatalf("drop %s: %v", table, err)
				}
			}
			if _, err := s.db.Exec(`CREATE TABLE sso_unit_grant_schema_version (
				id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1), version INTEGER NOT NULL)`); err != nil {
				t.Fatalf("create unit grant marker: %v", err)
			}
			if err := s.initSchema(); err == nil || !strings.Contains(err.Error(), "unit grant schema exists") {
				t.Fatalf("auth startup error = %v, want mixed-pair refusal", err)
			}
			for _, table := range []string{"auth_sso_schema_version", "auth_sso_mode", "auth_mutation_guard"} {
				exists, err := db.TableExists(s.db, table)
				if err != nil || exists {
					t.Fatalf("refusal created %s: exists=%v err=%v", table, exists, err)
				}
			}
		})
	}
}

func newTestStoreForEngine(t *testing.T, engine string) *Store {
	t.Helper()
	var conn *sqlx.DB
	if engine == "postgres" {
		conn = testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	} else {
		var err error
		conn, err = sqlx.Open("sqlite3", ":memory:")
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		conn.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = conn.Close() })
	}
	if _, err := conn.Exec(`CREATE TABLE users (
		id TEXT PRIMARY KEY, email TEXT NOT NULL, role TEXT NOT NULL DEFAULT 'admin',
		status TEXT NOT NULL DEFAULT 'active')`); err != nil {
		t.Fatalf("create users: %v", err)
	}
	s, err := NewWithLatestSSOSchema(conn, conn)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return s
}

func newOrdinaryStoreForEngine(t *testing.T, engine string) *Store {
	t.Helper()
	var conn *sqlx.DB
	if engine == "postgres" {
		conn = testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	} else {
		var err error
		conn, err = sqlx.Open("sqlite3", ":memory:")
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		conn.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = conn.Close() })
	}
	if _, err := conn.Exec(`CREATE TABLE users (
		id TEXT PRIMARY KEY, email TEXT NOT NULL, role TEXT NOT NULL DEFAULT 'admin',
		status TEXT NOT NULL DEFAULT 'active')`); err != nil {
		t.Fatalf("create users: %v", err)
	}
	s, err := New(conn, conn)
	if err != nil {
		t.Fatalf("new ordinary store: %v", err)
	}
	return s
}

func TestSSOSchemaV3AddsEmptyCoverageWithoutBackfill(t *testing.T) {
	s := newLatestTestStore(t)
	now := time.Now().UTC()
	if _, err := s.db.Exec(s.db.Rebind(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id, group_claim,
		 default_role, admission_domains_json, admission_groups_json, role_rules_json, trust_unverified_email,
		 sync_role, client_secret_ref, org_id, scope_kind, package_digest, revision, enabled, created_at, updated_at)
		VALUES ('binding-v2', 'plugin', 'provider', 'https://idp.example', 'https://idp.example/auth',
		 'https://team.example', 'client', 'groups', 'member', '["example.com"]', '[]', '[]', ?, ?,
		 'secret', '', 'instance', 'package', 1, TRUE, ?, ?)`), false, false, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(s.db.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, coverage_sha256, created_at)
		VALUES ('binding-v2', 1, 'config', 'approved', 'slot', ?, ?)`), SSOCoverageSHA256([]string{}, nil), now); err != nil {
		t.Fatal(err)
	}
	// Recreate the pre-v3 revision shape and marker, then replay the migration.
	if _, err := s.db.Exec(`DROP TABLE auth_sso_binding_revisions`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`CREATE TABLE auth_sso_binding_revisions (
		binding_id TEXT NOT NULL REFERENCES auth_sso_bindings(id) ON DELETE CASCADE,
		revision BIGINT NOT NULL CHECK (revision > 0),
		config_sha256 TEXT NOT NULL,
		approved_digest TEXT NOT NULL,
		slot_revision TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		PRIMARY KEY (binding_id, revision))`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`CREATE UNIQUE INDEX idx_auth_sso_binding_revisions_pair
		ON auth_sso_binding_revisions(binding_id, revision)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(s.db.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, created_at)
		VALUES ('binding-v2', 1, 'config', 'approved', 'slot', ?)`), now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE auth_sso_schema_version SET version = 2 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := s.prepareLatestSSOSchema(); err != nil {
		t.Fatalf("prepare v2 to v3: %v", err)
	}
	var version int
	var coverage string
	if err := s.db.Get(&version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil || version != 3 {
		t.Fatalf("schema version = %d err=%v, want 3", version, err)
	}
	if err := s.db.Get(&coverage, `SELECT coverage_sha256 FROM auth_sso_binding_revisions WHERE binding_id = 'binding-v2'`); err != nil || coverage != "" {
		t.Fatalf("migrated coverage = %q err=%v, want empty default without backfill", coverage, err)
	}
}

func TestSSOSchemaV3RollbackKeepsVersionTwoAfterDDL(t *testing.T) {
	s := newLatestTestStore(t)
	if _, err := s.db.Exec(`DROP TABLE auth_sso_binding_revisions`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`CREATE TABLE auth_sso_binding_revisions (
		binding_id TEXT NOT NULL REFERENCES auth_sso_bindings(id) ON DELETE CASCADE,
		revision BIGINT NOT NULL CHECK (revision > 0),
		config_sha256 TEXT NOT NULL,
		approved_digest TEXT NOT NULL,
		slot_revision TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		PRIMARY KEY (binding_id, revision))`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`CREATE UNIQUE INDEX idx_auth_sso_binding_revisions_pair
		ON auth_sso_binding_revisions(binding_id, revision)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE auth_sso_schema_version SET version = 2 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`CREATE TRIGGER auth_sso_v3_version_failure
		BEFORE UPDATE ON auth_sso_schema_version
		WHEN NEW.version = 3
		BEGIN SELECT RAISE(ABORT, 'injected SSO v3 version failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.prepareLatestSSOSchema(); err == nil {
		t.Fatal("v3 migration succeeded despite injected post-DDL failure")
	}
	var version, coverageColumns int
	if err := s.db.Get(&version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil || version != 2 {
		t.Fatalf("schema version after rollback = %d err=%v, want 2", version, err)
	}
	if err := s.db.Get(&coverageColumns, `SELECT COUNT(*) FROM pragma_table_info('auth_sso_binding_revisions')
		WHERE name = 'coverage_sha256'`); err != nil || coverageColumns != 0 {
		t.Fatalf("coverage column count after rollback = %d err=%v, want 0", coverageColumns, err)
	}
	if _, err := s.db.Exec(`DROP TRIGGER auth_sso_v3_version_failure`); err != nil {
		t.Fatal(err)
	}
	if err := s.prepareLatestSSOSchema(); err != nil {
		t.Fatalf("retry v3 preparation: %v", err)
	}
	if err := s.db.Get(&version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil || version != 3 {
		t.Fatalf("schema version after retry = %d err=%v, want 3", version, err)
	}
	if err := s.db.Get(&coverageColumns, `SELECT COUNT(*) FROM pragma_table_info('auth_sso_binding_revisions')
		WHERE name = 'coverage_sha256'`); err != nil || coverageColumns != 1 {
		t.Fatalf("coverage column count after retry = %d err=%v, want 1", coverageColumns, err)
	}
}

func TestSSOSchemaRejectsMisplacedIndex(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			s := newOrdinaryStoreForEngine(t, engine)
			for _, statement := range []string{
				`DROP INDEX idx_auth_sessions_user`,
				`DROP INDEX idx_auth_sso_audit_operation`,
				`CREATE TABLE unrelated_audit (operation_id TEXT)`,
				`CREATE UNIQUE INDEX idx_auth_sso_audit_operation ON unrelated_audit(operation_id)`,
			} {
				if _, err := s.db.Exec(statement); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := New(s.db, s.db); err == nil || !strings.Contains(err.Error(), "idx_auth_sso_audit_operation") {
				t.Errorf("ordinary replay with misplaced index = %v, want index refusal", err)
			}
			ctx := context.Background()
			if exists, err := db.IndexExistsContext(ctx, s.db, "idx_auth_sessions_user"); err != nil || exists {
				t.Errorf("base schema changed before index refusal: exists=%v err=%v", exists, err)
			}
			tx, err := s.db.BeginTxx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if err := PrepareSSOSchemaInTransaction(ctx, tx, 3); err == nil || !strings.Contains(err.Error(), "idx_auth_sso_audit_operation") {
				t.Errorf("preparation with misplaced index = %v, want index refusal", err)
			}
			// Inspect the caller's transaction before rollback so late validation cannot mask writes.
			if version, err := readSSOSchemaVersion(ctx, tx); err != nil || version != 1 {
				t.Errorf("marker after refusal = %d, err=%v", version, err)
			}
			if exists, err := db.TableExists(tx, "auth_sso_user_watermarks"); err != nil || exists {
				t.Errorf("v2 table after refusal exists=%v, err=%v", exists, err)
			}
		})
	}
}
