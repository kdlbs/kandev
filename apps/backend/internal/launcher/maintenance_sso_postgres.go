package launcher

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/orgunit"
)

func runPostgresSSOPrepare(ctx context.Context, cfg *config.Config, homeDir string, args maintenanceAuthPrepareSSOArgs, secret string) int {
	source, err := inspectPostgresSSOPrepareTarget(ctx, cfg, homeDir, args.RecoveryUser, secret)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] PostgreSQL SSO preparation inspection refused; database state was not changed")
		return 1
	}
	if !args.Execute {
		printSSOPrepareInspection(source)
		return 0
	}
	if err := validateSSOPrepareExecutionAck(args, source); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] target confirmation or compatibility acknowledgement failed; database state was not changed")
		return 1
	}
	if source.profile.Mode != ssoLegacyMode {
		fmt.Fprintln(os.Stderr, "[kandev] preparation is refused unless the validated SSO mode is legacy")
		return 1
	}
	if source.profile.AuthVersion == 3 && source.profile.GrantVersion == 2 {
		fmt.Println("SSO storage is already prepared as auth 3 / grants 2 in legacy mode; no database changes were made.")
		return 0
	}
	if err := preparePostgresSSOPair(ctx, source, args.RecoveryUser, secret, args.ControlDB); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] PostgreSQL SSO preparation did not complete; check ALLOW_CONNECTIONS from the control database and inspect the retained recovery evidence before retrying")
		return 1
	}
	fmt.Println("SSO storage prepared as auth 3 / grants 2 in legacy mode. Existing credentials and access were preserved.")
	return 0
}

func inspectPostgresSSOPrepareTarget(ctx context.Context, cfg *config.Config, homeDir, recoveryUser, secret string) (*ssoPrepareSource, error) {
	if cfg.Database.DBName == "" || strings.ContainsAny(cfg.Database.DBName, "=/") {
		return nil, errors.New("configured PostgreSQL database name is missing or ambiguous")
	}
	database, conn, err := openPinnedRecoveryDatabase(cfg.Database, recoveryUser, secret, cfg.Database.DBName)
	if err != nil {
		return nil, err
	}
	defer closePinnedRecoveryDatabase(database, conn)
	info, err := readPostgresRecoveryInfo(ctx, conn)
	if err != nil || !supportedSSOPreparePostgresVersion(info.ServerVersion) || info.InRecovery || !info.AllowConnect || !info.Superuser {
		return nil, errors.New("PostgreSQL maintenance connection did not prove a supported writable primary and superuser")
	}
	if err := validatePostgresApplicationRole(ctx, conn, cfg.Database.User); err != nil {
		return nil, err
	}
	var owned bool
	if err := conn.GetContext(ctx, &owned, `SELECT pg_get_userbyid(relowner)=$1 FROM pg_class WHERE oid='auth_sso_schema_version'::regclass`, cfg.Database.User); err != nil || !owned {
		return nil, errors.New("configured application role does not own the SSO schema")
	}
	if err := verifyPostgresNoPeers(ctx, conn, info); err != nil {
		return nil, err
	}
	profile, err := readSSOPrepareProfile(ctx, pinnedSSOPrepareConn{conn})
	if err != nil {
		return nil, err
	}
	profile.SchemaSHA256, profile.RowsSHA256, err = postgresSSOPrepareDigest(ctx, conn)
	if err != nil {
		return nil, err
	}
	identity := fmt.Sprintf("postgres|%s|%s|%d|%s|%s|%s|%d|%d|%d|%s", homeDir,
		cfg.Database.Host, cfg.Database.Port, cfg.Database.SSLMode, info.SystemID, info.Database, info.DatabaseOID,
		profile.AuthVersion, profile.GrantVersion, profile.Mode+"|"+profile.SchemaSHA256+"|"+profile.RowsSHA256)
	token := sha256.Sum256([]byte(identity))
	return &ssoPrepareSource{cfg: cfg, engine: postgresDriver, homeDir: homeDir, profile: profile,
		targetToken: hex.EncodeToString(token[:]), postgresInfo: info}, nil
}

func supportedSSOPreparePostgresVersion(version int) bool {
	major := version / 10000
	return major == 16 || major == 18
}

func preparePostgresSSOPair(ctx context.Context, source *ssoPrepareSource, recoveryUser, secret, controlName string) error {
	controlName = postgresRecoveryControlDatabase(controlName, source.cfg.Database.DBName)
	if controlName == source.cfg.Database.DBName {
		return errors.New("PostgreSQL control database must differ from the target database")
	}
	backupDir, err := newSSOPrepareBackupDir(source.homeDir)
	if err != nil {
		return err
	}
	if err := copySSOPrepareHostState(source.cfg, backupDir); err != nil {
		return err
	}
	controlPool, controlConn, err := openPinnedRecoveryDatabase(source.cfg.Database, recoveryUser, secret, controlName)
	if err != nil {
		return err
	}
	defer closePinnedRecoveryDatabase(controlPool, controlConn)
	if err := checkSSOPrepareControl(ctx, source, controlConn); err != nil {
		return err
	}
	if err := verifyPostgresSSOPrepareSource(ctx, source, recoveryUser, secret); err != nil {
		return err
	}

	backupPath := filepath.Join(backupDir, "database.pgdump")
	toolEnv := postgresSSOPrepareToolEnv(source.cfg.Database, recoveryUser, secret)
	if err := runSSOPrepareTool(ctx, "pg_dump", toolEnv, "--format=custom", "--no-owner", "--no-acl", "--file", backupPath, "--dbname", source.postgresInfo.Database); err != nil {
		return fmt.Errorf("create PostgreSQL recovery dump: %w", err)
	}
	if err := os.Chmod(backupPath, 0o600); err != nil {
		return err
	}
	backupDigest, err := privateStateDigest(backupPath)
	if err != nil {
		return err
	}
	if err := runSSOPrepareTool(ctx, "pg_restore", toolEnv, "--list", backupPath); err != nil {
		return errors.New("PostgreSQL custom-format recovery dump failed integrity listing")
	}
	if err := verifyPostgresSSOPrepareSource(ctx, source, recoveryUser, secret); err != nil {
		return err
	}

	return commitPostgresSSOPrepare(ctx, source, controlConn, recoveryUser, secret, backupDir, backupPath, backupDigest)
}

func verifyPostgresSSORestore(ctx context.Context, source *ssoPrepareSource, controlConn *sqlx.Conn, recoveryUser, secret, backupPath string) (result error) {
	toolEnv := postgresSSOPrepareToolEnv(source.cfg.Database, recoveryUser, secret)
	verifyDB := fmt.Sprintf("kdev_sso_verify_%d", time.Now().UTC().UnixNano())
	if _, err := controlConn.ExecContext(ctx, "CREATE DATABASE "+quotePostgresIdentifier(verifyDB)+" TEMPLATE template0 CONNECTION LIMIT 0 OWNER "+quotePostgresIdentifier(source.cfg.Database.User)); err != nil {
		return fmt.Errorf("create isolated PostgreSQL recovery target: %w", err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := controlConn.ExecContext(cleanup, "DROP DATABASE "+quotePostgresIdentifier(verifyDB)); err != nil {
			result = errors.Join(result, errors.New("cannot remove isolated verification database"))
		}
	}()
	if err := runSSOPrepareTool(ctx, "pg_restore", toolEnv, "--exit-on-error", "--role", source.cfg.Database.User, "--no-owner", "--no-acl", "--dbname", verifyDB, backupPath); err != nil {
		return errors.New("PostgreSQL recovery dump could not be restored into an isolated database")
	}
	verifyPool, verifyConn, err := openPinnedRecoveryDatabase(source.cfg.Database, recoveryUser, secret, verifyDB)
	if err != nil {
		return err
	}
	verified, verifyErr := readSSOPrepareProfile(ctx, pinnedSSOPrepareConn{verifyConn})
	if verifyErr == nil {
		verified.SchemaSHA256, verified.RowsSHA256, verifyErr = postgresSSOPrepareDigest(ctx, verifyConn)
	}
	closePinnedRecoveryDatabase(verifyPool, verifyConn)
	if verifyErr != nil || !sameSSOPrepareProfile(verified, source.profile) {
		return errors.New("isolated PostgreSQL restore did not match the frozen source schema and rows")
	}
	return nil
}

func commitPostgresSSOPrepare(ctx context.Context, source *ssoPrepareSource, controlConn *sqlx.Conn, recoveryUser, secret, backupDir, backupPath, backupDigest string) (result error) {
	targetPool, targetConn, err := openPinnedRecoveryDatabase(source.cfg.Database, recoveryUser, secret, source.postgresInfo.Database)
	if err != nil {
		return err
	}
	defer closePinnedRecoveryDatabase(targetPool, targetConn)
	currentInfo, err := readPostgresRecoveryInfo(ctx, targetConn)
	if err != nil || verifySSOPreparePostgresIdentity(currentInfo, source.postgresInfo) != nil {
		return errors.New("PostgreSQL target identity changed before preparation")
	}
	if err := verifyPostgresNoPeers(ctx, targetConn, currentInfo); err != nil {
		return err
	}
	if err := closeSSOTargetAdmission(ctx, controlConn, currentInfo); err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := verifyPostgresTargetCatalog(cleanup, controlConn, currentInfo, false); err != nil {
			result = errors.Join(result, errors.New("cannot verify closed target for reopening"))
			return
		}
		if _, err := controlConn.ExecContext(cleanup, "ALTER DATABASE "+quotePostgresIdentifier(currentInfo.Database)+" WITH ALLOW_CONNECTIONS TRUE"); err != nil {
			result = errors.Join(result, errors.New("DBA must restore the original ALLOW_CONNECTIONS setting"))
		}
	}()
	if err := verifyPostgresRecoveryGate(ctx, targetConn, controlConn, currentInfo); err != nil {
		return err
	}
	if err := verifyPostgresSSORestore(ctx, source, controlConn, recoveryUser, secret, backupPath); err != nil {
		return err
	}
	if err := verifySSOPrepareHostState(source.cfg, backupDir); err != nil {
		return err
	}
	if err := recordVerifiedSSOBackup(source, backupDir, backupPath, backupDigest); err != nil {
		return err
	}
	if err := prepareSSOPairInTransaction(ctx, targetConn, source.profile.SchemaSHA256, source.profile.RowsSHA256, source.cfg.Database.User, nil); err != nil {
		return err
	}
	return recordPostgresSSOPrepareResult(ctx, source, targetConn, backupDir)
}

func recordPostgresSSOPrepareResult(ctx context.Context, source *ssoPrepareSource, targetConn *sqlx.Conn, backupDir string) error {
	final, err := readSSOPrepareProfile(ctx, pinnedSSOPrepareConn{targetConn})
	if err != nil {
		return err
	}
	final.SchemaSHA256, final.RowsSHA256, err = postgresSSOPrepareDigest(ctx, targetConn)
	if err != nil {
		return fmt.Errorf("digest prepared PostgreSQL profile: %w", err)
	}
	if final.AuthVersion != 3 || final.GrantVersion != 2 || final.Mode != ssoLegacyMode {
		return fmt.Errorf("prepared SSO pair is auth %d / grants %d in %s mode", final.AuthVersion, final.GrantVersion, final.Mode)
	}
	return writeSSOPrepareReceipt(backupDir, source, final)
}

func verifySSOPreparePostgresIdentity(current, expected postgresRecoveryInfo) error {
	if current.Database != expected.Database || current.DatabaseOID != expected.DatabaseOID || current.SystemID != expected.SystemID ||
		current.ServerVersion != expected.ServerVersion || current.InRecovery || !current.AllowConnect || !current.Superuser {
		return errors.New("PostgreSQL target identity did not match the inspected target")
	}
	return nil
}

func sameSSOPrepareProfile(left, right ssoPrepareProfile) bool {
	return left.AuthVersion == right.AuthVersion && left.GrantVersion == right.GrantVersion && left.Mode == right.Mode &&
		left.SchemaSHA256 == right.SchemaSHA256 && left.RowsSHA256 == right.RowsSHA256
}

func verifyPostgresSSOPrepareSource(ctx context.Context, source *ssoPrepareSource, recoveryUser, secret string) error {
	database, conn, err := openPinnedRecoveryDatabase(source.cfg.Database, recoveryUser, secret, source.postgresInfo.Database)
	if err != nil {
		return err
	}
	defer closePinnedRecoveryDatabase(database, conn)
	info, err := readPostgresRecoveryInfo(ctx, conn)
	if err == nil {
		err = verifySSOPreparePostgresIdentity(info, source.postgresInfo)
	}
	if err == nil {
		err = verifyPostgresNoPeers(ctx, conn, info)
	}
	if err != nil {
		return err
	}
	profile, err := readSSOPrepareProfile(ctx, pinnedSSOPrepareConn{conn})
	if err != nil {
		return err
	}
	profile.SchemaSHA256, profile.RowsSHA256, err = postgresSSOPrepareDigest(ctx, conn)
	if err != nil {
		return err
	}
	if !sameSSOPrepareProfile(profile, source.profile) {
		return errors.New("PostgreSQL target changed while the recovery copy was prepared")
	}
	return nil
}

func postgresSSOPrepareToolEnv(database config.DatabaseConfig, user, secret string) []string {
	env := make([]string, 0, len(os.Environ())+8)
	for _, entry := range os.Environ() {
		key, _, ok := strings.Cut(entry, "=")
		key = strings.ToUpper(key)
		if ok && (!strings.HasPrefix(key, "PG") || key == "PGSSLROOTCERT" || key == "PGSSLCERT" || key == "PGSSLKEY") {
			env = append(env, entry)
		}
	}
	sslmode := database.SSLMode
	if sslmode == "" {
		sslmode = "prefer"
	}
	env = append(env, "PGHOST="+database.Host, fmt.Sprintf("PGPORT=%d", database.Port), "PGUSER="+user,
		"PGPASSWORD="+secret, "PGSSLMODE="+sslmode, "PGCONNECT_TIMEOUT=10", "PGAPPNAME=kandev-maintenance-sso")
	return env
}

func runSSOPrepareTool(ctx context.Context, executable string, env []string, args ...string) error {
	command := exec.CommandContext(ctx, executable, args...)
	command.Env = env
	if err := command.Run(); err != nil {
		return fmt.Errorf("%s failed", executable)
	}
	return nil
}

func quotePostgresIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func preparePostgresSSOPreflightLocks(ctx context.Context, tx *sqlx.Tx) error {
	for _, statement := range []string{
		`SET LOCAL lock_timeout = '2s'`,
		`SET LOCAL statement_timeout = '120s'`,
		`SET LOCAL idle_in_transaction_session_timeout = '30s'`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("bound PostgreSQL preparation transaction: %w", err)
		}
	}
	if err := authstore.LockSSOSchemaPreparationInTransaction(ctx, tx); err != nil {
		return err
	}
	if err := orgunit.LockUnitGrantSchemaPreparationInTransaction(ctx, tx); err != nil {
		return err
	}
	var schema string
	if err := tx.GetContext(ctx, &schema, `SELECT current_schema()`); err != nil || schema == "" {
		return errors.New("PostgreSQL preparation schema is unavailable")
	}
	var tables []string
	if err := tx.SelectContext(ctx, &tables, `SELECT table_name FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_type = 'BASE TABLE' ORDER BY table_name`); err != nil {
		return fmt.Errorf("list PostgreSQL tables for offline exclusion: %w", err)
	}
	for _, table := range tables {
		statement := "LOCK TABLE " + quotePostgresIdentifier(schema) + "." + quotePostgresIdentifier(table) + " IN ACCESS EXCLUSIVE MODE NOWAIT"
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("PostgreSQL target has table activity; no schema was changed")
		}
	}
	return checkSSOPrepareActivity(ctx, tx)
}

func checkSSOPrepareActivity(ctx context.Context, tx *sqlx.Tx) error {
	var active, prepared, subscriptions int
	if err := tx.GetContext(ctx, &active, `SELECT COUNT(*) FROM pg_stat_activity
		WHERE datid = (SELECT oid FROM pg_database WHERE datname = current_database()) AND pid <> pg_backend_pid()`); err != nil || active != 0 {
		return errors.New("PostgreSQL target still has other backend sessions")
	}
	if err := tx.GetContext(ctx, &prepared, `SELECT COUNT(*) FROM pg_prepared_xacts WHERE database = current_database()`); err != nil || prepared != 0 {
		return errors.New("PostgreSQL target has prepared transactions")
	}
	if err := tx.GetContext(ctx, &subscriptions, `SELECT COUNT(*) FROM pg_subscription
		WHERE subdbid = (SELECT oid FROM pg_database WHERE datname = current_database()) AND subenabled`); err != nil || subscriptions != 0 {
		return errors.New("PostgreSQL target has enabled logical subscriptions")
	}
	return nil
}

type ssoPrepareQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func ssoprepareDatabaseDigest(ctx context.Context, conn interface {
	ssoPrepareQueryer
	db.ContextSchemaQuerier
}) (string, string, error) {
	if conn.DriverName() == ssoPGXDriver {
		return postgresSSOPrepareDigest(ctx, conn)
	}
	return sqliteSSOPrepareDigest(ctx, conn)
}

func postgresSSOPrepareDigest(ctx context.Context, conn ssoPrepareQueryer) (schemaDigest, rowsDigest string, err error) {
	hashSchema, hashRows := sha256.New(), sha256.New()
	for _, query := range []string{
		`SELECT table_name, column_name, ordinal_position::text, data_type, udt_name, is_nullable,
			COALESCE(column_default, ''), is_identity, COALESCE(identity_generation, '')
			FROM information_schema.columns WHERE table_schema = current_schema()
			ORDER BY table_name, ordinal_position`,
		`SELECT r.relname, c.conname, c.contype::text, pg_get_constraintdef(c.oid, true)
			FROM pg_constraint c JOIN pg_class r ON r.oid = c.conrelid
			JOIN pg_namespace n ON n.oid = r.relnamespace WHERE n.nspname = current_schema()
			ORDER BY r.relname, c.conname`,
		`SELECT indexname, indexdef FROM pg_indexes WHERE schemaname = current_schema() ORDER BY indexname`,
		`SELECT c.relname, c.relkind::text, CASE WHEN c.relkind IN ('v', 'm') THEN pg_get_viewdef(c.oid, true) ELSE '' END
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = current_schema() AND c.relkind IN ('r', 'p', 'v', 'm', 'S') ORDER BY c.relname`,
		`SELECT r.relname, t.tgname, pg_get_triggerdef(t.oid, true) FROM pg_trigger t
			JOIN pg_class r ON r.oid = t.tgrelid JOIN pg_namespace n ON n.oid = r.relnamespace
			WHERE n.nspname = current_schema() AND NOT t.tgisinternal ORDER BY r.relname, t.tgname`,
		`SELECT p.proname, pg_get_function_identity_arguments(p.oid), pg_get_functiondef(p.oid)
			FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
			WHERE n.nspname = current_schema() AND p.prokind IN ('f', 'p') ORDER BY p.proname, pg_get_function_identity_arguments(p.oid)`,
		`SELECT extname, extversion FROM pg_extension ORDER BY extname`,
	} {
		if err := writeSSOPrepareQueryDigest(ctx, conn, hashSchema, query); err != nil {
			return "", "", err
		}
	}
	var tables []string
	rows, err := conn.QueryContext(ctx, `SELECT table_name FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return "", "", err
	}
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			_ = rows.Close()
			return "", "", err
		}
		tables = append(tables, table)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return "", "", err
	}
	var schema string
	if err := conn.QueryRowContext(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		return "", "", err
	}
	for _, table := range tables {
		query := "SELECT to_jsonb(t)::text FROM " + quotePostgresIdentifier(schema) + "." + quotePostgresIdentifier(table) + " AS t"
		rows, err := conn.QueryContext(ctx, query)
		if err != nil {
			return "", "", err
		}
		encodedRows := make([]string, 0)
		for rows.Next() {
			var encoded string
			if err := rows.Scan(&encoded); err != nil {
				_ = rows.Close()
				return "", "", err
			}
			encodedRows = append(encodedRows, encoded)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return "", "", err
		}
		sort.Strings(encodedRows)
		writeDigestFields(hashRows, table)
		for _, encoded := range encodedRows {
			writeDigestFields(hashRows, encoded)
		}
	}
	if err := writeSSOPrepareQueryDigest(ctx, conn, hashRows, `SELECT sequencename, COALESCE(last_value::text, '')
		FROM pg_sequences WHERE schemaname = current_schema() ORDER BY sequencename`); err != nil {
		return "", "", err
	}
	return hex.EncodeToString(hashSchema.Sum(nil)), hex.EncodeToString(hashRows.Sum(nil)), nil
}

func writeSSOPrepareQueryDigest(ctx context.Context, conn ssoPrepareQueryer, target io.Writer, query string) error {
	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	columns, err := rows.Columns()
	if err != nil {
		_ = rows.Close()
		return err
	}
	for rows.Next() {
		values := make([]any, len(columns))
		destinations := make([]any, len(columns))
		for i := range values {
			destinations[i] = &values[i]
		}
		if err := rows.Scan(destinations...); err != nil {
			_ = rows.Close()
			return err
		}
		encoded, err := json.Marshal(values)
		if err != nil {
			_ = rows.Close()
			return err
		}
		writeDigestFields(target, string(encoded))
	}
	return errors.Join(rows.Err(), rows.Close())
}

func closeSSOTargetAdmission(ctx context.Context, control *sqlx.Conn, info postgresRecoveryInfo) error {
	if err := verifyPostgresTargetCatalog(ctx, control, info, true); err != nil {
		return err
	}
	_, err := control.ExecContext(ctx, "ALTER DATABASE "+quotePostgresIdentifier(info.Database)+" WITH ALLOW_CONNECTIONS FALSE")
	return err
}

func checkSSOPrepareControl(ctx context.Context, source *ssoPrepareSource, controlConn *sqlx.Conn) error {
	controlInfo, err := readPostgresControlInfo(ctx, controlConn)
	if err != nil || controlInfo.InRecovery || !controlInfo.Superuser || controlInfo.SystemID != source.postgresInfo.SystemID {
		return errors.New("PostgreSQL control connection did not prove the inspected primary")
	}
	if err := verifyPostgresTargetCatalog(ctx, controlConn, source.postgresInfo, true); err != nil {
		return errors.New("PostgreSQL target catalog identity changed after inspection")
	}

	return nil
}
