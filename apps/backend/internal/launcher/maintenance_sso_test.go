package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/orgunit"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestSSOPrepareAtomic(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		for _, source := range []struct {
			name         string
			authVersion  int
			grantVersion int
		}{
			{name: "ordinary-1-1", authVersion: 1, grantVersion: 1},
			{name: "supported-legacy-2-2", authVersion: 2, grantVersion: 2},
		} {
			t.Run(engine+"/"+source.name, func(t *testing.T) {
				testSSOPrepareAtomicProfile(t, engine, source.authVersion, source.grantVersion)
			})
		}
	}
}

func testSSOPrepareAtomicProfile(t *testing.T, engine string, authVersion, grantVersion int) {
	t.Helper()
	database, _, _ := newSSOPrepareFixture(t, engine)
	ctx := context.Background()
	if authVersion == 2 {
		prepareSSOLegacyPairFixture(t, ctx, database)
	}
	beforeSchema, beforeRows, err := ssoprepareDatabaseDigest(ctx, database)
	if err != nil {
		t.Fatalf("digest initial database: %v", err)
	}
	before, err := readSSOPrepareProfile(ctx, database)
	if err != nil {
		t.Fatalf("read initial profile: %v", err)
	}
	if before.AuthVersion != authVersion || before.GrantVersion != grantVersion || before.Mode != "legacy" {
		t.Fatalf("initial SSO profile = %+v, want %d/%d legacy", before, authVersion, grantVersion)
	}
	for _, phase := range []string{"auth", "grants"} {
		t.Run("rollback-after-"+phase, func(t *testing.T) {
			err := prepareSSOPairInTransaction(ctx, database, beforeSchema, beforeRows, "", func(got string) error {
				if got == phase {
					return errors.New("injected precommit failure")
				}
				return nil
			})
			if err == nil || !strings.Contains(err.Error(), "injected precommit failure") {
				t.Fatalf("prepare result = %v, want injected rollback", err)
			}
			afterSchema, afterRows, err := ssoprepareDatabaseDigest(ctx, database)
			if err != nil {
				t.Fatalf("digest rolled-back database: %v", err)
			}
			if beforeSchema != afterSchema || beforeRows != afterRows {
				t.Fatal("precommit failure changed schema or rows")
			}
			after, err := readSSOPrepareProfile(ctx, database)
			if err != nil || after.AuthVersion != authVersion || after.GrantVersion != grantVersion || after.Mode != "legacy" {
				t.Fatalf("profile after rollback = %+v, err=%v", after, err)
			}
		})
	}
	if err := prepareSSOPairInTransaction(ctx, database, beforeSchema, beforeRows, "", nil); err != nil {
		t.Fatalf("prepare complete pair: %v", err)
	}
	prepared, err := readSSOPrepareProfile(ctx, database)
	if err != nil || prepared.AuthVersion != 3 || prepared.GrantVersion != 2 || prepared.Mode != "legacy" {
		t.Fatalf("prepared profile = %+v, err=%v", prepared, err)
	}
	preparedSchema, preparedRows, err := ssoprepareDatabaseDigest(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	if err := prepareSSOPairInTransaction(ctx, database, preparedSchema, preparedRows, "", nil); err != nil {
		t.Fatalf("retry prepared pair: %v", err)
	}
	finalSchema, finalRows, err := ssoprepareDatabaseDigest(ctx, database)
	if err != nil || finalSchema != preparedSchema || finalRows != preparedRows {
		t.Fatalf("prepared retry changed storage: schema=%v rows=%v err=%v", finalSchema != preparedSchema, finalRows != preparedRows, err)
	}
}

func prepareSSOLegacyPairFixture(t *testing.T, ctx context.Context, database *sqlx.DB) {
	t.Helper()
	tx, err := database.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("begin supported 2/2 fixture: %v", err)
	}
	if err := authstore.PrepareSSOSchemaInTransaction(ctx, tx, 2); err != nil {
		_ = tx.Rollback()
		t.Fatalf("prepare supported auth v2 fixture: %v", err)
	}
	if err := orgunit.PrepareUnitGrantSchemaInTransaction(ctx, tx, 2); err != nil {
		_ = tx.Rollback()
		t.Fatalf("prepare supported grant v2 fixture: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit supported 2/2 fixture: %v", err)
	}
}

func TestSSOPrepareHostState(t *testing.T) {
	_, cfg, home := newSSOPrepareFixture(t, "sqlite")
	key := filepath.Join(home, "data", "master.key")
	dir := t.TempDir()
	if err := copySSOPrepareHostState(cfg, dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if verifySSOPrepareHostState(cfg, dir) == nil {
		t.Fatal("accepted changed source key")
	}
	if copySSOPrepareHostState(cfg, t.TempDir()) == nil {
		t.Fatal("accepted malformed key")
	}
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	if copySSOPrepareHostState(cfg, t.TempDir()) == nil {
		t.Fatal("accepted missing key")
	}
}

func TestSSOPrepareBackup(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			database, cfg, home := newSSOPrepareFixture(t, engine)
			user, secret := cfg.Database.User, cfg.Database.Password
			if engine == "postgres" {
				if err := database.Close(); err != nil {
					t.Fatal(err)
				}
				if _, err := inspectPostgresSSOPrepareTarget(t.Context(), cfg, home, user, secret); err == nil {
					t.Fatal("accepted application-only maintenance")
				}
				maintenance := os.Getenv("KANDEV_TEST_POSTGRES_MAINTENANCE_DSN")
				if maintenance == "" {
					t.Skip("separate maintenance role required for restore rehearsal")
				}
				role, err := pgx.ParseConfig(maintenance)
				if err != nil || role.Host != cfg.Database.Host || int(role.Port) != cfg.Database.Port || role.User == user {
					t.Fatal("maintenance role must be separate on this test server")
				}
				user, secret = role.User, role.Password
			}
			ctx := context.Background()
			source, err := inspectSSOPrepareTarget(ctx, cfg, home, user, secret)
			if err != nil {
				t.Fatalf("inspect target: %v", err)
			}
			if source.profile.AuthVersion != 1 || source.profile.GrantVersion != 1 || source.profile.Mode != "legacy" {
				t.Fatalf("source profile = %+v", source.profile)
			}
			if engine == "sqlite" {
				if err := prepareSQLiteSSOPair(ctx, source, home); err != nil {
					t.Fatalf("prepare SQLite pair: %v", err)
				}
			} else {
				if err := preparePostgresSSOPair(ctx, source, user, secret, "postgres"); err != nil {
					t.Fatalf("prepare PostgreSQL pair: %v", err)
				}
			}
			entries, err := os.ReadDir(filepath.Join(home, "maintenance", "sso-preparation"))
			if err != nil || len(entries) != 1 {
				t.Fatalf("recovery backup entries = %v, err=%v", entries, err)
			}
			backupDir := filepath.Join(home, "maintenance", "sso-preparation", entries[0].Name())
			for _, name := range []string{"config.yaml", "master.key", "plugins", "verified.json", "receipt.json"} {
				if _, err := os.Stat(filepath.Join(backupDir, name)); err != nil {
					t.Errorf("verified recovery artifact %s: %v", name, err)
				}
			}
			if engine == "sqlite" {
				for _, name := range []string{"database.sqlite", "restore-check.sqlite"} {
					if _, err := os.Stat(filepath.Join(backupDir, name)); err != nil {
						t.Errorf("verified SQLite artifact %s: %v", name, err)
					}
				}
			} else if _, err := os.Stat(filepath.Join(backupDir, "database.pgdump")); err != nil {
				t.Errorf("verified PostgreSQL artifact: %v", err)
			}
			profileDatabase := database
			if engine == "postgres" {
				dsn, err := recoveryPostgresDSN(cfg.Database)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := db.OpenPostgres(dsn, 1, 1)
				if err != nil {
					t.Fatal(err)
				}
				profileDatabase = sqlx.NewDb(raw, "pgx")
				defer func() { _ = profileDatabase.Close() }()
			}
			profile, err := readSSOPrepareProfile(ctx, profileDatabase)
			if err != nil || profile.AuthVersion != 3 || profile.GrantVersion != 2 || profile.Mode != "legacy" {
				t.Fatalf("target after preparation = %+v, err=%v", profile, err)
			}
			receiptBytes, err := os.ReadFile(filepath.Join(backupDir, "receipt.json"))
			if err != nil {
				t.Fatalf("read preparation receipt: %v", err)
			}
			var receipt struct {
				After ssoPrepareProfile `json:"after"`
			}
			if err := json.Unmarshal(receiptBytes, &receipt); err != nil {
				t.Fatalf("decode preparation receipt: %v", err)
			}
			if receipt.After.AuthVersion != profile.AuthVersion || receipt.After.GrantVersion != profile.GrantVersion ||
				receipt.After.SchemaSHA256 == "" || receipt.After.RowsSHA256 == "" {
				t.Fatalf("receipt after profile is incomplete: %+v", receipt.After)
			}
			var schemaDigest, rowsDigest string
			if engine == "sqlite" {
				schemaDigest, rowsDigest, err = sqliteSSOPrepareDigest(ctx, profileDatabase)
			} else {
				schemaDigest, rowsDigest, err = postgresSSOPrepareDigest(ctx, profileDatabase)
			}
			if err != nil || receipt.After.SchemaSHA256 != schemaDigest || receipt.After.RowsSHA256 != rowsDigest {
				t.Fatalf("receipt after digests do not match prepared database: schema_match=%t rows_match=%t err=%v",
					receipt.After.SchemaSHA256 == schemaDigest, receipt.After.RowsSHA256 == rowsDigest, err)
			}
		})
	}
	t.Run("rejects-symbolic-plugin-state", func(t *testing.T) {
		database, cfg, home := newSSOPrepareFixture(t, "sqlite")
		pluginPath := filepath.Join(resolveDataDirForConfig(cfg), "plugins")
		if err := os.RemoveAll(pluginPath); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "plugins")
		if err := os.Mkdir(outside, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, pluginPath); err != nil {
			t.Fatal(err)
		}
		source, err := inspectSQLiteSSOPrepareTarget(cfg, home)
		if err != nil {
			t.Fatal(err)
		}
		if err := prepareSQLiteSSOPair(context.Background(), source, home); err == nil {
			t.Fatal("preparation accepted symbolic plugin state")
		}
		profile, err := readSSOPrepareProfile(context.Background(), database)
		if err != nil || profile.AuthVersion != 1 || profile.GrantVersion != 1 {
			t.Fatalf("target changed after backup refusal: %+v, err=%v", profile, err)
		}
	})
}

func TestSSOPrepareRecovery(t *testing.T) {
	cases := []struct {
		name         string
		authVersion  int
		grantVersion int
	}{
		{name: "auth-v2-grants-absent", authVersion: 2},
		{name: "auth-v3-grants-absent", authVersion: 3},
		{name: "auth-v2-grants-v1", authVersion: 2, grantVersion: 1},
		{name: "auth-v3-grants-v1", authVersion: 3, grantVersion: 1},
		{name: "auth-v1-grants-v2", authVersion: 1, grantVersion: 2},
		{name: "prepared-v2-v2", authVersion: 2, grantVersion: 2},
		{name: "already-prepared-v3-v2", authVersion: 3, grantVersion: 2},
	}
	for _, engine := range []string{"sqlite", "postgres"} {
		for _, profile := range cases {
			t.Run(engine+"/"+profile.name, func(t *testing.T) {
				database, _, _ := newSSOPrepareFixture(t, engine)
				ctx := context.Background()
				initial, err := readSSOPrepareProfile(ctx, database)
				if err != nil || initial.AuthVersion != 1 || initial.GrantVersion != 1 {
					t.Fatalf("fixture starts as %+v, err=%v", initial, err)
				}
				tx, err := database.BeginTxx(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				if profile.authVersion > 1 {
					err = authstore.PrepareSSOSchemaInTransaction(ctx, tx, profile.authVersion)
					if err != nil {
						_ = tx.Rollback()
						t.Fatalf("prepare auth schema %d: %v", profile.authVersion, err)
					}
				}
				if profile.grantVersion == 0 {
					for _, table := range []string{
						"sso_unit_rule_targets", "sso_unit_user_grant_generations", "sso_unit_link_authority",
						"sso_unit_grants", "sso_unit_grant_schema_version", "unit_members", "org_units",
					} {
						if _, err := tx.ExecContext(ctx, "DROP TABLE IF EXISTS "+table); err != nil {
							_ = tx.Rollback()
							t.Fatalf("remove grant fixture table %s: %v", table, err)
						}
					}
				} else if profile.grantVersion > 1 {
					err = orgunit.PrepareUnitGrantSchemaInTransaction(ctx, tx, profile.grantVersion)
					if err != nil {
						_ = tx.Rollback()
						t.Fatalf("prepare grant schema %d: %v", profile.grantVersion, err)
					}
				}
				if err := tx.Commit(); err != nil {
					t.Fatal(err)
				}
				before, err := readSSOPrepareProfile(ctx, database)
				if err != nil {
					t.Fatalf("read interrupted profile: %v", err)
				}
				if before.AuthVersion != profile.authVersion || before.GrantVersion != profile.grantVersion || before.Mode != "legacy" {
					t.Fatalf("interrupted profile = %+v, want auth %d / grants %d legacy", before, profile.authVersion, profile.grantVersion)
				}
				schema, rows, err := ssoprepareDatabaseDigest(ctx, database)
				if err != nil {
					t.Fatal(err)
				}
				if err := prepareSSOPairInTransaction(ctx, database, schema, rows, "", nil); err != nil {
					t.Fatalf("repair interrupted pair: %v", err)
				}
				final, err := readSSOPrepareProfile(ctx, database)
				if err != nil || final.AuthVersion != 3 || final.GrantVersion != 2 || final.Mode != "legacy" {
					t.Fatalf("repaired profile = %+v, err=%v", final, err)
				}
			})
		}
		t.Run(engine+"/active-refused", func(t *testing.T) {
			database, _, _ := newSSOPrepareFixture(t, engine)
			if _, err := database.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			schema, rows, err := ssoprepareDatabaseDigest(ctx, database)
			if err != nil {
				t.Fatal(err)
			}
			if err := prepareSSOPairInTransaction(ctx, database, schema, rows, "", nil); err == nil {
				t.Fatal("preparation accepted active SSO mode")
			}
			afterSchema, afterRows, err := ssoprepareDatabaseDigest(ctx, database)
			if err != nil || schema != afterSchema || rows != afterRows {
				t.Fatalf("active-mode refusal changed storage: schema=%v rows=%v err=%v", schema != afterSchema, rows != afterRows, err)
			}
		})
	}
}

func TestParseMaintenanceAuthPrepareSSOArgs(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "inspection", args: []string{"--home-dir", "/srv/kandev"}},
		{name: "write-needs-all-acknowledgements", args: []string{"--home-dir", "/srv/kandev", "--execute"}, want: "requires --confirm-target"},
		{name: "acknowledgements-need-write", args: []string{"--home-dir", "/srv/kandev", "--confirm-offline"}, want: "require --execute"},
		{name: "duplicate", args: []string{"--home-dir", "/srv/kandev", "--home-dir", "/tmp"}, want: "may be provided once"},
		{name: "unknown", args: []string{"--home-dir", "/srv/kandev", "--backup"}, want: "unknown"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := parseMaintenanceAuthPrepareSSOArgs(test.args)
			if test.want == "" {
				if err != nil {
					t.Fatalf("parse args: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("parse error = %v, want %q", err, test.want)
			}
		})
	}
}

func newSSOPrepareFixture(t *testing.T, engine string) (*sqlx.DB, *config.Config, string) {
	t.Helper()
	home := canonicalTempDir(t)
	if err := os.MkdirAll(filepath.Join(home, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(configPath, []byte("homeDir: "+home+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "data", "plugins", ".host"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "data", "master.key"), make([]byte, 32), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "data", "plugins", ".host", "conversation-token.key"), []byte("fixture-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{HomeDir: home, Source: config.ConfigSource{FilePath: configPath}}
	var database *sqlx.DB
	if engine == "postgres" {
		database, cfg = newSSOPreparePostgresTarget(t, cfg, home)
	} else {
		path := filepath.Join(home, "data", "kandev.db")
		writer, err := db.OpenSQLite(path)
		if err != nil {
			t.Fatal(err)
		}
		database = sqlx.NewDb(writer, "sqlite3")
		database.SetMaxOpenConns(1)
		cfg.Database = config.DatabaseConfig{Driver: "sqlite", Path: path}
		t.Cleanup(func() { _ = database.Close() })
	}
	pool := db.NewPool(database, database)
	if _, cleanup, err := userstore.Provide(database, database); err != nil {
		t.Fatalf("initialize user store: %v", err)
	} else if cleanup != nil {
		t.Cleanup(func() { _ = cleanup() })
	}
	if _, err := org.NewStore(pool); err != nil {
		t.Fatalf("initialize organization store: %v", err)
	}
	if _, err := authstore.New(database, database); err != nil {
		t.Fatalf("initialize auth store: %v", err)
	}
	if _, err := orgunit.NewStore(pool); err != nil {
		t.Fatalf("initialize unit store: %v", err)
	}
	return database, cfg, home
}

func newSSOPreparePostgresTarget(t *testing.T, base *config.Config, home string) (*sqlx.DB, *config.Config) {
	t.Helper()
	dsn := os.Getenv("KANDEV_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set KANDEV_TEST_POSTGRES_DSN for PostgreSQL SSO preparation tests")
	}
	connection, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse PostgreSQL test DSN: %v", err)
	}
	databaseName := fmt.Sprintf("kdev_sso_test_%d", time.Now().UTC().UnixNano())
	adminConfig := connection.Copy()
	adminConfig.Database = "postgres"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	admin, err := pgx.ConnectConfig(ctx, adminConfig)
	cancel()
	if err != nil {
		t.Fatalf("connect PostgreSQL test service: %v", err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Second)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+quotePostgresIdentifier(databaseName)+" TEMPLATE template0"); err != nil {
		cancel()
		_ = admin.Close(context.Background())
		t.Fatalf("create PostgreSQL test database: %v", err)
	}
	cancel()
	if err := admin.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		cleanup, connectErr := pgx.ConnectConfig(cleanupCtx, adminConfig)
		if connectErr != nil {
			t.Errorf("connect PostgreSQL cleanup service: %v", connectErr)
			return
		}
		if _, dropErr := cleanup.Exec(cleanupCtx, "DROP DATABASE "+quotePostgresIdentifier(databaseName)+" WITH (FORCE)"); dropErr != nil {
			t.Errorf("drop PostgreSQL test database: %v", dropErr)
		}
		_ = cleanup.Close(cleanupCtx)
	})
	targetConfig := connection.Copy()
	targetConfig.Database = databaseName
	database := sqlx.NewDb(stdlib.OpenDB(*targetConfig), "pgx")
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })
	base.Database = config.DatabaseConfig{
		Driver: "postgres", Host: connection.Host, Port: int(connection.Port), User: connection.User,
		Password: connection.Password, DBName: databaseName,
	}
	base.Database.SSLMode = ssoFixtureSSLMode(dsn)
	base.HomeDir = home
	return database, base
}

func ssoFixtureSSLMode(dsn string) string {
	if parsed, err := url.Parse(dsn); err == nil && parsed.Scheme != "" {
		if mode := parsed.Query().Get("sslmode"); mode != "" {
			return mode
		}
	} else {
		for _, field := range strings.Fields(dsn) {
			if mode, ok := strings.CutPrefix(field, "sslmode="); ok {
				return strings.Trim(mode, "'\"")
			}
		}
	}
	return os.Getenv("PGSSLMODE")
}

func inspectSSOPrepareTarget(ctx context.Context, cfg *config.Config, home, user, secret string) (*ssoPrepareSource, error) {
	if cfg.Database.Driver == "postgres" {
		return inspectPostgresSSOPrepareTarget(ctx, cfg, home, user, secret)
	}
	return inspectSQLiteSSOPrepareTarget(cfg, home)
}
