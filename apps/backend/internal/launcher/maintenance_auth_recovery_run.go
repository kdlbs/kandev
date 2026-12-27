package launcher

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/backendapp/ownershiplock"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/runtimeflags"
	"golang.org/x/term"
)

const recoveryTableLockSQL = `LOCK TABLE auth_api_tokens, auth_external_agent_grants,
	auth_identities, auth_mutation_guard, auth_sso_audit_events, auth_sso_attempts,
	auth_sso_binding_revisions, auth_sso_bindings, auth_sso_browser_generations,
	auth_sso_links, auth_sso_mode, auth_sessions, orgs, runtime_flag_overrides,
	settings, users
	IN ACCESS EXCLUSIVE MODE NOWAIT`

// Autovacuum workers connect to the target without writing application data.
// Every other backend, including one with an unknown type, counts as a peer.
const postgresPeerFilterSQL = `backend_type IS DISTINCT FROM 'autovacuum worker'`

const postgresDriver = "postgres"

type postgresRecoveryInfo struct {
	Database      string `db:"database"`
	DatabaseOID   int64  `db:"database_oid"`
	SystemID      string `db:"system_id"`
	BackendPID    int    `db:"backend_pid"`
	ServerVersion int    `db:"server_version"`
	AllowConnect  bool   `db:"allow_connect"`
	InRecovery    bool   `db:"in_recovery"`
	Superuser     bool   `db:"superuser"`
}

func runMaintenanceAuthRecoveryCommand(args maintenanceAuthRecoveryArgs) int {
	cfg, err := loadBootstrapConfigWithHome(args.HomeDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] unable to load the Kandev configuration")
		return 1
	}
	applyMaintenanceHomeDirOverride(cfg, args.HomeDir)
	owner, err := acquireAuthRecoveryOwnership(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] Kandev host or database ownership is unavailable")
		return 1
	}
	defer func() { _ = owner.Close() }()
	return runConfiguredAuthRecovery(cfg, args)
}

func acquireAuthRecoveryOwnership(cfg *config.Config) (*ownershiplock.Owner, error) {
	targets, err := ownershiplock.Targets(resolveHomeDirForConfig(cfg), cfg.Database.Driver, resolveDatabasePathForConfig(cfg))
	if err != nil {
		return nil, err
	}
	return ownershiplock.Acquire(targets)
}

func runConfiguredAuthRecovery(cfg *config.Config, args maintenanceAuthRecoveryArgs) int {
	switch cfg.Database.Driver {
	case "sqlite":
		return runSQLiteAuthRecovery(cfg, args)
	case postgresDriver:
		return runPostgresAuthRecovery(cfg, args)
	default:
		fmt.Fprintln(os.Stderr, "[kandev] offline recovery supports only initialized SQLite or qualified PostgreSQL")
		return 1
	}
}

func runSQLiteAuthRecovery(cfg *config.Config, args maintenanceAuthRecoveryArgs) int {
	path, err := existingSQLiteRecoveryPath(resolveDatabasePathForConfig(cfg))
	if err != nil {
		return reportRecoveryPreflightFailure()
	}
	raw, err := db.OpenSQLite(path)
	if err != nil {
		return reportRecoveryPreflightFailure()
	}
	database := sqlx.NewDb(raw, "sqlite3")
	database.SetMaxOpenConns(1)
	defer func() { _ = database.Close() }()
	ctx := context.Background()
	features := offlineRecoveryFeatures(cfg)
	if err := preflightOfflineRecoveryTarget(ctx, database, args.UserID, features); err != nil {
		return reportRecoveryPreflightFailure()
	}
	passwordHash, err := readRecoveryPasswordHash()
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] password input must be private and interactive")
		return 1
	}
	return executeOfflineRecovery(ctx, database, args.UserID, passwordHash, features)
}

func existingSQLiteRecoveryPath(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("configured SQLite database is missing or not a regular file")
	}
	return filepath.EvalSymlinks(path)
}

func preflightOfflineRecoveryTarget(
	ctx context.Context, database *sqlx.DB, userID string, features auth.OfflineRecoveryFeatures,
) error {
	tx, err := database.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	return auth.ValidateOfflineRecoveryTargetInTransaction(ctx, tx, userID, features)
}

func offlineRecoveryFeatures(cfg *config.Config) auth.OfflineRecoveryFeatures {
	options := runtimeflags.OptionsFromConfig(cfg)
	return auth.OfflineRecoveryFeatures{
		AuthValue: cfg.Features.Auth, OrganizationsValue: cfg.Features.MultiTenancy,
		AuthEnvLocked:          options.IsExplicitEnv("KANDEV_FEATURES_AUTH"),
		OrganizationsEnvLocked: options.IsExplicitEnv("KANDEV_FEATURES_MULTI_TENANCY"),
	}
}

func runPostgresAuthRecovery(cfg *config.Config, args maintenanceAuthRecoveryArgs) int {
	if args.RecoveryUser == "" || args.RecoveryUser == cfg.Database.User || !trustedRecoveryEndpoint(cfg.Database) {
		fmt.Fprintln(os.Stderr, "[kandev] PostgreSQL recovery requires a separate maintenance role and a trusted configured endpoint")
		return 1
	}
	secret, err := readTerminalSecret("PostgreSQL maintenance password: ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] PostgreSQL maintenance credentials require a private terminal")
		return 1
	}
	defer clear(secret)
	return runPostgresRecoveryWithSecret(cfg, args, string(secret))
}

func runPostgresRecoveryWithSecret(cfg *config.Config, args maintenanceAuthRecoveryArgs, secret string) int {
	controlName := postgresRecoveryControlDatabase(args.ControlDB, cfg.Database.DBName)
	if controlName == cfg.Database.DBName {
		fmt.Fprintln(os.Stderr, "[kandev] control database must differ from the configured target database")
		return 1
	}
	targetDB, target, err := openPinnedRecoveryDatabase(cfg.Database, args.RecoveryUser, secret, cfg.Database.DBName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] unable to open the direct PostgreSQL recovery connection")
		return 1
	}
	defer closePinnedRecoveryDatabase(targetDB, target)
	controlPool, control, err := openPinnedRecoveryDatabase(cfg.Database, args.RecoveryUser, secret, controlName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] unable to verify the configured PostgreSQL primary from a control database")
		return 1
	}
	defer closePinnedRecoveryDatabase(controlPool, control)
	ctx := context.Background()
	if err := setRecoverySessionTimeouts(ctx, target); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] unable to bound the direct PostgreSQL recovery session")
		return 1
	}
	if err := setRecoverySessionTimeouts(ctx, control); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] unable to bound the PostgreSQL control session")
		return 1
	}
	features := offlineRecoveryFeatures(cfg)
	info, err := preflightPostgresAuthRecovery(ctx, target, control, cfg.Database, controlName, args.UserID, features)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] PostgreSQL recovery preflight refused; database state was not changed")
		return 1
	}
	passwordHash, err := readRecoveryPasswordHash()
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] password input must be private and interactive")
		return 1
	}
	operationID := uuid.NewString()
	if _, err := fmt.Fprintf(os.Stdout, "Recovery operation ID: %s\n", operationID); err != nil {
		return 1
	}
	if _, err := fmt.Fprintf(os.Stdout, "Preflight passed for target database %q (OID %d). Original ALLOW_CONNECTIONS is true.\n", info.Database, info.DatabaseOID); err != nil {
		return 1
	}
	if err := requestDBAAdmissionClosure(info.Database); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] recovery stopped before database admission was verified; no credential mutation was attempted; if the DBA already closed admission, keep Kandev stopped and verify before restoring it")
		return 1
	}
	if err := verifyPostgresRecoveryGate(ctx, target, control, info); err != nil {
		fmt.Fprintf(os.Stderr, "[kandev] recovery gate proof failed; keep Kandev stopped and have the DBA verify the target before restoring admission (operation %s)\n", operationID)
		return 1
	}
	return executePostgresOfflineRecovery(ctx, target, args.UserID, passwordHash, features, info, operationID)
}

func postgresRecoveryControlDatabase(controlName, targetName string) string {
	if controlName != "" {
		return controlName
	}
	if targetName == postgresDriver {
		return "template1"
	}
	return postgresDriver
}

func trustedRecoveryEndpoint(database config.DatabaseConfig) bool {
	host := strings.TrimSpace(database.Host)
	if host == "" || strings.ContainsAny(host, ", \t\r\n") || database.Port <= 0 || database.DBName == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	return strings.EqualFold(database.SSLMode, "verify-full")
}

func openPinnedRecoveryDatabase(
	database config.DatabaseConfig, user, password, name string,
) (*sqlx.DB, *sqlx.Conn, error) {
	endpoint := database
	endpoint.User, endpoint.Password, endpoint.DBName = user, password, name
	dsn, err := recoveryPostgresDSN(endpoint)
	if err != nil {
		return nil, nil, err
	}
	raw, err := db.OpenPostgres(dsn, 1, 1)
	if err != nil {
		return nil, nil, err
	}
	pool := sqlx.NewDb(raw, "pgx")
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	conn, err := pool.Connx(context.Background())
	if err != nil {
		_ = pool.Close()
		return nil, nil, err
	}
	return pool, conn, nil
}

func recoveryPostgresDSN(database config.DatabaseConfig) (string, error) {
	if database.Host == "" || database.User == "" || database.DBName == "" || database.Port <= 0 {
		return "", errors.New("incomplete PostgreSQL recovery endpoint")
	}
	endpoint := &url.URL{
		Scheme: postgresDriver,
		User:   url.UserPassword(database.User, database.Password),
		Host:   net.JoinHostPort(database.Host, strconv.Itoa(database.Port)),
		Path:   "/" + database.DBName,
	}
	query := endpoint.Query()
	query.Set("sslmode", database.SSLMode)
	query.Set("connect_timeout", "10")
	endpoint.RawQuery = query.Encode()
	return endpoint.String(), nil
}

func closePinnedRecoveryDatabase(pool *sqlx.DB, conn *sqlx.Conn) {
	if conn != nil {
		_ = conn.Close()
	}
	if pool != nil {
		_ = pool.Close()
	}
}

func readTerminalSecret(prompt string) ([]byte, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return nil, errors.New("private terminal input is required")
	}
	if _, err := fmt.Fprint(os.Stdout, prompt); err != nil {
		return nil, err
	}
	secret, readErr := term.ReadPassword(int(os.Stdin.Fd()))
	if _, err := fmt.Fprintln(os.Stdout); err != nil {
		clear(secret)
		return nil, err
	}
	if readErr != nil {
		clear(secret)
		return nil, readErr
	}
	return secret, nil
}

func readRecoveryPasswordHash() (string, error) {
	first, err := readTerminalSecret("New local password: ")
	if err != nil {
		return "", err
	}
	defer clear(first)
	second, err := readTerminalSecret("Confirm new local password: ")
	if err != nil {
		return "", err
	}
	defer clear(second)
	if string(first) != string(second) || len(first) < 8 {
		return "", errors.New("password confirmation or length was invalid")
	}
	return auth.HashPassword(string(first))
}

func requestDBAAdmissionClosure(database string) error {
	if _, err := fmt.Fprintf(os.Stdout, "A DBA must record the original ALLOW_CONNECTIONS=true setting, close admission only for %q from the separate control database, and wait for every other target connection to exit.\n", database); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(os.Stdout, "After the DBA completes that action, type CLOSE %s and press Enter: ", database); err != nil {
		return err
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return err
	}
	if strings.TrimSpace(line) != "CLOSE "+database {
		return errors.New("explicit target confirmation was not provided")
	}
	return nil
}

func preflightPostgresAuthRecovery(
	ctx context.Context, target, control *sqlx.Conn, database config.DatabaseConfig,
	controlDB, userID string, features auth.OfflineRecoveryFeatures,
) (postgresRecoveryInfo, error) {
	info, err := preflightPostgresIdentity(ctx, target, control, database, controlDB)
	if err != nil {
		return postgresRecoveryInfo{}, err
	}
	if err := verifyPostgresTargetCatalog(ctx, control, info, true); err != nil {
		return postgresRecoveryInfo{}, err
	}
	if err := verifyPostgresNoPeers(ctx, target, info); err != nil {
		return postgresRecoveryInfo{}, err
	}
	tx, err := target.BeginTxx(ctx, nil)
	if err != nil {
		return postgresRecoveryInfo{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := preflightPostgresTargetState(ctx, tx, info, userID, features); err != nil {
		return postgresRecoveryInfo{}, err
	}
	return info, nil
}

func preflightPostgresIdentity(
	ctx context.Context, target, control *sqlx.Conn, database config.DatabaseConfig, controlDB string,
) (postgresRecoveryInfo, error) {
	info, err := readPostgresRecoveryInfo(ctx, target)
	if err != nil || info.Database != database.DBName || !info.AllowConnect || info.InRecovery || !info.Superuser {
		return postgresRecoveryInfo{}, errors.New("target identity or maintenance privilege was not proved")
	}
	if err := validatePostgresApplicationRole(ctx, target, database.User); err != nil {
		return postgresRecoveryInfo{}, err
	}
	controlInfo, err := readPostgresControlInfo(ctx, control)
	if err != nil || controlInfo.Database != controlDB || controlInfo.InRecovery ||
		!controlInfo.Superuser || controlInfo.SystemID != info.SystemID {
		return postgresRecoveryInfo{}, errors.New("control connection did not prove the configured primary")
	}
	return info, nil
}

func validatePostgresApplicationRole(ctx context.Context, target *sqlx.Conn, role string) error {
	var privileged bool
	if err := target.GetContext(ctx, &privileged,
		`SELECT COALESCE((SELECT rolsuper FROM pg_catalog.pg_roles WHERE rolname = $1), TRUE)`, role); err != nil || privileged {
		return errors.New("configured application database role must remain unprivileged")
	}
	return nil
}

func preflightPostgresTargetState(
	ctx context.Context, tx *sqlx.Tx, info postgresRecoveryInfo, userID string, features auth.OfflineRecoveryFeatures,
) error {
	if err := setRecoveryTransactionTimeouts(ctx, tx); err != nil {
		return err
	}
	if err := preflightPostgresRecoveryLocks(ctx, tx, info); err != nil {
		return err
	}
	return auth.ValidateOfflineRecoveryTargetInTransaction(ctx, tx, userID, features)
}

func readPostgresRecoveryInfo(ctx context.Context, conn *sqlx.Conn) (postgresRecoveryInfo, error) {
	var info postgresRecoveryInfo
	err := conn.GetContext(ctx, &info, `SELECT current_database() AS database, d.oid::bigint AS database_oid,
		d.datallowconn AS allow_connect, pg_is_in_recovery() AS in_recovery,
		(SELECT system_identifier::text FROM pg_control_system()) AS system_id,
		pg_backend_pid() AS backend_pid, current_setting('server_version_num')::integer AS server_version,
		EXISTS (SELECT 1 FROM pg_roles WHERE rolname = current_user AND rolsuper) AS superuser
		FROM pg_catalog.pg_database d WHERE d.datname = current_database()`)
	return info, err
}

func readPostgresControlInfo(ctx context.Context, conn *sqlx.Conn) (postgresRecoveryInfo, error) {
	var info postgresRecoveryInfo
	err := conn.GetContext(ctx, &info, `SELECT current_database() AS database,
		pg_is_in_recovery() AS in_recovery,
		(SELECT system_identifier::text FROM pg_control_system()) AS system_id,
		EXISTS (SELECT 1 FROM pg_roles WHERE rolname = current_user AND rolsuper) AS superuser`)
	return info, err
}

func verifyPostgresTargetCatalog(ctx context.Context, control *sqlx.Conn, info postgresRecoveryInfo, allow bool) error {
	var oid int64
	var actualAllow bool
	if err := control.QueryRowxContext(ctx, `SELECT oid::bigint, datallowconn FROM pg_catalog.pg_database WHERE datname = $1`, info.Database).Scan(&oid, &actualAllow); err != nil {
		return err
	}
	if oid != info.DatabaseOID || actualAllow != allow {
		return errors.New("target catalog row did not match the direct connection")
	}
	return nil
}

func verifyPostgresNoPeers(ctx context.Context, conn *sqlx.Conn, info postgresRecoveryInfo) error {
	var active, prepared, subscriptions int
	if err := conn.GetContext(ctx, &active, `SELECT COUNT(*) FROM pg_stat_activity WHERE datid = $1 AND pid <> $2 AND `+postgresPeerFilterSQL, info.DatabaseOID, info.BackendPID); err != nil || active != 0 {
		return errors.New("target database still has backend activity")
	}
	if err := conn.GetContext(ctx, &prepared, `SELECT COUNT(*) FROM pg_catalog.pg_prepared_xacts WHERE database = $1`, info.Database); err != nil || prepared != 0 {
		return errors.New("target database has prepared transactions")
	}
	if err := conn.GetContext(ctx, &subscriptions, `SELECT COUNT(*) FROM pg_catalog.pg_subscription WHERE subdbid = $1 AND subenabled`, info.DatabaseOID); err != nil || subscriptions != 0 {
		return errors.New("target database has enabled logical subscriptions")
	}
	return nil
}

func setRecoveryTransactionTimeouts(ctx context.Context, tx *sqlx.Tx) error {
	statements := []string{
		`SET LOCAL lock_timeout = '2s'`,
		`SET LOCAL statement_timeout = '10s'`,
		`SET LOCAL idle_in_transaction_session_timeout = '30s'`,
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func preflightPostgresRecoveryLocks(ctx context.Context, tx *sqlx.Tx, info postgresRecoveryInfo) error {
	var allow bool
	if err := tx.QueryRowContext(ctx, `SELECT datallowconn FROM pg_catalog.pg_database
		WHERE oid = $1 AND datname = $2 FOR UPDATE NOWAIT`, info.DatabaseOID, info.Database).Scan(&allow); err != nil || !allow {
		return errors.New("target catalog row cannot be locked")
	}
	_, err := tx.ExecContext(ctx, recoveryTableLockSQL)
	return err
}

func verifyPostgresRecoveryGate(ctx context.Context, target, control *sqlx.Conn, before postgresRecoveryInfo) error {
	if err := verifyPostgresTargetCatalog(ctx, control, before, false); err != nil {
		return err
	}
	var startupPending bool
	if err := control.GetContext(ctx, &startupPending, `SELECT EXISTS (
		SELECT 1 FROM pg_catalog.pg_locks WHERE locktype = 'object' AND database = 0
		AND classid = 'pg_catalog.pg_database'::regclass AND objid = $1::oid AND objsubid = 0
		AND pid IS NOT NULL AND pid <> $2
	)`, before.DatabaseOID, before.BackendPID); err != nil || startupPending {
		return errors.New("target database startup remains in flight after admission closed")
	}
	controlAfter, err := readPostgresControlInfo(ctx, control)
	if err != nil || controlAfter.SystemID != before.SystemID || controlAfter.InRecovery || controlAfter.Database == before.Database {
		return errors.New("control connection no longer proves the same primary")
	}
	after, err := readPostgresRecoveryInfo(ctx, target)
	if err != nil || after.Database != before.Database || after.DatabaseOID != before.DatabaseOID ||
		after.SystemID != before.SystemID || after.BackendPID != before.BackendPID || after.InRecovery || after.AllowConnect {
		return errors.New("pinned primary, target, PID, or closed admission proof changed")
	}
	return nil
}

func setRecoverySessionTimeouts(ctx context.Context, conn *sqlx.Conn) error {
	for _, statement := range []string{
		`SET lock_timeout = '2s'`,
		`SET statement_timeout = '10s'`,
		`SET idle_in_transaction_session_timeout = '30s'`,
	} {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func executePostgresOfflineRecovery(
	ctx context.Context, conn *sqlx.Conn, userID, passwordHash string, features auth.OfflineRecoveryFeatures,
	info postgresRecoveryInfo, operationID string,
) int {
	tx, err := conn.BeginTxx(ctx, nil)
	if err != nil {
		return reportRecoveryFencedFailure(operationID)
	}
	if err := setRecoveryTransactionTimeouts(ctx, tx); err != nil {
		_ = tx.Rollback()
		return reportRecoveryFencedFailure(operationID)
	}
	if err := lockPostgresRecoveryFence(ctx, tx, info); err != nil {
		_ = tx.Rollback()
		return reportRecoveryFencedFailure(operationID)
	}
	return finishOfflineRecovery(ctx, tx, userID, passwordHash, features, operationID, true)
}

func lockPostgresRecoveryFence(ctx context.Context, tx *sqlx.Tx, info postgresRecoveryInfo) error {
	if err := lockClosedPostgresTarget(ctx, tx, info); err != nil {
		return err
	}
	if err := verifyNoConcurrentPostgresStartup(ctx, tx, info); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_stat_clear_snapshot()`); err != nil {
		return err
	}
	if err := verifyPostgresNoPeersInTransaction(ctx, tx, info); err != nil {
		return err
	}
	if err := verifyPinnedPostgresRecoveryIdentity(ctx, tx, info); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, recoveryTableLockSQL)
	return err
}

func lockClosedPostgresTarget(ctx context.Context, tx *sqlx.Tx, info postgresRecoveryInfo) error {
	var databaseName string
	var databaseOID int64
	var allow bool
	if err := tx.QueryRowContext(ctx, `SELECT current_database(), oid::bigint, datallowconn FROM pg_catalog.pg_database
		WHERE oid = $1 AND datname = $2 FOR UPDATE NOWAIT`, info.DatabaseOID, info.Database).Scan(&databaseName, &databaseOID, &allow); err != nil ||
		databaseName != info.Database || databaseOID != info.DatabaseOID || allow {
		return errors.New("target database admission is not closed under catalog lock")
	}
	return nil
}

func verifyNoConcurrentPostgresStartup(ctx context.Context, tx *sqlx.Tx, info postgresRecoveryInfo) error {
	var concurrentStartup bool
	if err := tx.GetContext(ctx, &concurrentStartup, `SELECT EXISTS (
		SELECT 1 FROM pg_catalog.pg_locks WHERE locktype = 'object' AND database = 0
		AND classid = 'pg_catalog.pg_database'::regclass AND objid = $1::oid AND objsubid = 0
		AND pid IS NOT NULL AND pid <> pg_backend_pid()
	)`, info.DatabaseOID); err != nil || concurrentStartup {
		return errors.New("another database startup or object lock remains")
	}
	return nil
}

func verifyPinnedPostgresRecoveryIdentity(ctx context.Context, tx *sqlx.Tx, info postgresRecoveryInfo) error {
	var current postgresRecoveryInfo
	if err := tx.GetContext(ctx, &current, `SELECT current_database() AS database, d.oid::bigint AS database_oid,
		d.datallowconn AS allow_connect, pg_is_in_recovery() AS in_recovery,
		(SELECT system_identifier::text FROM pg_control_system()) AS system_id,
		pg_backend_pid() AS backend_pid FROM pg_catalog.pg_database d WHERE d.datname = current_database()`); err != nil {
		return err
	}
	if current.Database != info.Database || current.DatabaseOID != info.DatabaseOID || current.SystemID != info.SystemID ||
		current.BackendPID != info.BackendPID || current.InRecovery || current.AllowConnect {
		return errors.New("pinned recovery connection identity changed")
	}
	return nil
}

func verifyPostgresNoPeersInTransaction(ctx context.Context, tx *sqlx.Tx, info postgresRecoveryInfo) error {
	var active, prepared, subscriptions int
	if err := tx.GetContext(ctx, &active, `SELECT COUNT(*) FROM pg_stat_activity WHERE datid = $1 AND pid <> pg_backend_pid() AND `+postgresPeerFilterSQL, info.DatabaseOID); err != nil || active != 0 {
		return errors.New("active target connection is still present")
	}
	if err := tx.GetContext(ctx, &prepared, `SELECT COUNT(*) FROM pg_catalog.pg_prepared_xacts WHERE database = $1`, info.Database); err != nil || prepared != 0 {
		return errors.New("prepared target transaction is still present")
	}
	if err := tx.GetContext(ctx, &subscriptions, `SELECT COUNT(*) FROM pg_catalog.pg_subscription WHERE subdbid = $1 AND subenabled`, info.DatabaseOID); err != nil || subscriptions != 0 {
		return errors.New("logical subscription can write to the target")
	}
	return nil
}

func executeOfflineRecovery(
	ctx context.Context, database *sqlx.DB, userID, passwordHash string, features auth.OfflineRecoveryFeatures,
) int {
	operationID := uuid.NewString()
	if _, err := fmt.Fprintf(os.Stdout, "Recovery operation ID: %s\n", operationID); err != nil {
		return 1
	}
	tx, err := database.BeginTxx(ctx, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] offline recovery could not start a transaction")
		return 1
	}
	return finishOfflineRecovery(ctx, tx, userID, passwordHash, features, operationID, false)
}

func finishOfflineRecovery(
	ctx context.Context, tx *sqlx.Tx, userID, passwordHash string, features auth.OfflineRecoveryFeatures,
	operationID string, postgres bool,
) int {
	if err := auth.ResetLocalAccountCredentialInTransaction(ctx, tx, userID, passwordHash, operationID, features); err != nil {
		_ = tx.Rollback()
		if postgres {
			return reportRecoveryFencedFailure(operationID)
		}
		fmt.Fprintln(os.Stderr, "[kandev] offline recovery was refused or rolled back; the selected account was not confirmed as changed")
		return 1
	}
	if err := tx.Commit(); err != nil {
		fmt.Fprintf(os.Stderr, "[kandev] recovery commit outcome is uncertain for operation %s; keep Kandev stopped and keep PostgreSQL admission closed until the DBA verifies the audit outcome\n", operationID)
		return 1
	}
	var outputErr error
	if postgres {
		_, outputErr = fmt.Fprintf(os.Stdout, "Credential reset committed for operation %s. The DBA must restore the recorded PostgreSQL admission setting before Kandev starts.\n", operationID)
	} else {
		_, outputErr = fmt.Fprintf(os.Stdout, "Credential reset committed for operation %s.\n", operationID)
	}
	if outputErr != nil {
		fmt.Fprintln(os.Stderr, "[kandev] credential reset committed, but its confirmation could not be written to stdout")
	}
	return 0
}

func reportRecoveryFencedFailure(operationID string) int {
	fmt.Fprintf(os.Stderr, "[kandev] recovery stopped before confirmed commit for operation %s; keep Kandev stopped and have the DBA verify the transaction outcome before restoring the recorded admission setting\n", operationID)
	return 1
}

func reportRecoveryPreflightFailure() int {
	fmt.Fprintln(os.Stderr, "[kandev] recovery preflight refused; no password or account data was changed")
	return 1
}
