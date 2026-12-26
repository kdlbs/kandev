package launcher

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/orgunit"
)

const (
	ssoPGXDriver  = "pgx"
	ssoLegacyMode = string(authstore.SSOModeLegacy)
)
const maintenanceAuthPrepareSSOHelp = `kandev maintenance auth prepare-sso — offline SSO schema preparation

Usage:
  kandev maintenance auth prepare-sso --home-dir <path>
  kandev maintenance auth prepare-sso --home-dir <path> --execute \
      --confirm-target <token> --confirm-offline \
      --accept-no-v0-110-rollback

Without --execute, the command only inspects the configured database and prints
the target token, current schema pair and mode. It never creates a backup or
writes to the database.

Preparation requires every Kandev host using this target to be stopped, exact
target confirmation, and acceptance that official v0.110.0 will refuse this
database even when Team SSO is not activated. It verifies an isolated restore
of a private current backup before a single transaction prepares both schemas.

Options:
  --home-dir <path>                Existing Kandev home (required).
  --execute                        Create and verify a recovery backup, then prepare.
  --confirm-target <token>         Exact token printed by a read-only inspection.
  --confirm-offline                Confirm every host using this database is stopped.
  --accept-no-v0-110-rollback      Acknowledge the released-binary boundary.
  --recovery-user <name>           Separate PostgreSQL superuser for PostgreSQL.
  --control-db <name>              PostgreSQL control database (default: postgres).
  --help, -h                       Print this help.
`

type maintenanceAuthPrepareSSOArgs struct {
	HomeDir               string
	ConfirmTarget         string
	RecoveryUser          string
	ControlDB             string
	Execute               bool
	ConfirmOffline        bool
	AcceptNoV0110Rollback bool
	ShowHelp              bool
}

func parseMaintenanceAuthPrepareSSOArgs(argv []string) (maintenanceAuthPrepareSSOArgs, error) {
	var out maintenanceAuthPrepareSSOArgs
	switches := map[string]*bool{"--execute": &out.Execute, "--confirm-offline": &out.ConfirmOffline, "--accept-no-v0-110-rollback": &out.AcceptNoV0110Rollback}
	values := map[string]*string{
		"--home-dir": &out.HomeDir, "--confirm-target": &out.ConfirmTarget,
		"--recovery-user": &out.RecoveryUser, "--control-db": &out.ControlDB,
	}
	seen := make(map[string]bool)
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == flagHelp || arg == "-h" {
			out.ShowHelp = true
			return out, nil
		}
		name, value, hasValue := strings.Cut(arg, "=")
		if flag, ok := switches[name]; ok {
			if hasValue || *flag {
				return out, fmt.Errorf("maintenance auth prepare-sso flag %q may be provided once without a value", name)
			}
			*flag = true
			continue
		}
		dest, ok := values[name]
		if !ok {
			return out, fmt.Errorf("unknown maintenance auth prepare-sso flag %q", arg)
		}
		if seen[name] {
			return out, fmt.Errorf("maintenance auth prepare-sso flag %q may be provided once", name)
		}
		seen[name] = true
		value, valueIndex, err := maintenanceAuthFlagValue(argv, i, name, value, hasValue)
		if err != nil {
			return out, err
		}
		i = valueIndex
		*dest = value
	}
	return out, validatePrepareFlags(out)
}

func validatePrepareFlags(out maintenanceAuthPrepareSSOArgs) error {
	if strings.TrimSpace(out.HomeDir) == "" {
		return errors.New("maintenance auth prepare-sso requires --home-dir")
	}
	if out.Execute && (out.ConfirmTarget == "" || !out.ConfirmOffline || !out.AcceptNoV0110Rollback) {
		return errors.New("maintenance auth prepare-sso --execute requires --confirm-target, --confirm-offline, and --accept-no-v0-110-rollback")
	}
	if !out.Execute && (out.ConfirmTarget != "" || out.ConfirmOffline || out.AcceptNoV0110Rollback) {
		return errors.New("maintenance auth prepare-sso acknowledgements require --execute")
	}
	return nil
}

type ssoPrepareProfile struct {
	AuthVersion  int    `json:"auth_version"`
	GrantVersion int    `json:"grant_version"`
	Mode         string `json:"mode"`
	RowsSHA256   string `json:"rows_sha256,omitempty"`
	SchemaSHA256 string `json:"schema_sha256,omitempty"`
}

type ssoPrepareQuerier interface {
	db.ContextSchemaQuerier
	GetContext(context.Context, any, string, ...any) error
}

type pinnedSSOPrepareConn struct{ *sqlx.Conn }

func (pinnedSSOPrepareConn) DriverName() string { return ssoPGXDriver }

func (p pinnedSSOPrepareConn) Query(query string, args ...any) (*sql.Rows, error) {
	return p.QueryContext(context.Background(), query, args...)
}

func (p pinnedSSOPrepareConn) QueryRow(query string, args ...any) *sql.Row {
	return p.QueryRowContext(context.Background(), query, args...)
}

type ssoPrepareSource struct {
	cfg          *config.Config
	engine       string
	homeDir      string
	databasePath string
	profile      ssoPrepareProfile
	targetToken  string
	fileDevice   uint64
	fileInode    uint64
	postgresInfo postgresRecoveryInfo
}

func runMaintenanceAuthPrepareSSOCommand(args maintenanceAuthPrepareSSOArgs) int {
	cfg, err := loadBootstrapConfigWithHome(args.HomeDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] unable to load the selected Kandev home")
		return 1
	}
	applyMaintenanceHomeDirOverride(cfg, args.HomeDir)
	homeDir, err := canonicalExistingDirectory(resolveHomeDirForConfig(cfg))
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] selected Kandev home is missing or unsafe")
		return 1
	}
	owner, err := acquireAuthRecoveryOwnership(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] Kandev host or database ownership is unavailable")
		return 1
	}
	defer func() { _ = owner.Close() }()
	ctx := context.Background()
	if cfg.Database.Driver == postgresDriver {
		if args.RecoveryUser == "" || args.RecoveryUser == cfg.Database.User || !trustedRecoveryEndpoint(cfg.Database) {
			fmt.Fprintln(os.Stderr, "[kandev] PostgreSQL preparation requires a separate maintenance role and a trusted configured endpoint")
			return 1
		}
		secret, readErr := readTerminalSecret("PostgreSQL maintenance password: ")
		if readErr != nil {
			fmt.Fprintln(os.Stderr, "[kandev] PostgreSQL maintenance credentials require a private terminal")
			return 1
		}
		defer clear(secret)
		return runPostgresSSOPrepare(ctx, cfg, homeDir, args, string(secret))
	}
	if cfg.Database.Driver != "sqlite" {
		fmt.Fprintln(os.Stderr, "[kandev] SSO preparation supports only initialized SQLite or qualified PostgreSQL")
		return 1
	}
	return runSQLiteSSOPrepare(ctx, cfg, homeDir, args)
}

func runSQLiteSSOPrepare(ctx context.Context, cfg *config.Config, homeDir string, args maintenanceAuthPrepareSSOArgs) int {
	source, err := inspectSQLiteSSOPrepareTarget(cfg, homeDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] SSO preparation inspection refused; database state was not changed")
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
	if err := prepareSQLiteSSOPair(ctx, source, homeDir); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] SSO preparation did not complete; inspect the retained recovery evidence before retrying")
		return 1
	}
	fmt.Println("SSO storage prepared as auth 3 / grants 2 in legacy mode. Existing credentials and access were preserved.")
	return 0
}

func printSSOPrepareInspection(source *ssoPrepareSource) {
	if source.engine == postgresDriver {
		fmt.Printf("Target: PostgreSQL %s at %s:%d (cluster %s, database OID %d)\n", source.postgresInfo.Database,
			source.cfg.Database.Host, source.cfg.Database.Port, source.postgresInfo.SystemID, source.postgresInfo.DatabaseOID)
	} else {
		fmt.Printf("Target: SQLite %s (device %d, inode %d)\n", source.databasePath, source.fileDevice, source.fileInode)
	}
	fmt.Printf("Schema pair: auth %d / grants %d; mode: %q\n", source.profile.AuthVersion, source.profile.GrantVersion, source.profile.Mode)
	switch {
	case source.profile.Mode != ssoLegacyMode:
		fmt.Println("Unsupported mode. Keep the host stopped and preserve this target for investigation.")
		return
	case source.profile.AuthVersion == 3 && source.profile.GrantVersion == 2:
		fmt.Println("Already prepared. No storage change is needed. Official v0.110.0 cannot open this database.")
	case source.profile.AuthVersion != source.profile.GrantVersion:
		fmt.Println("Interrupted expansion. Keep hosts stopped and complete offline preparation before restarting.")
	default:
		fmt.Println("Ordinary startup is supported. Preparation is optional and enables staging only.")
	}
	fmt.Printf("Target confirmation: %s\n", source.targetToken)
	fmt.Println("Inspection only. Preparation will make official v0.110.0 refuse this database, even without Team SSO activation.")
}

func validateSSOPrepareExecutionAck(args maintenanceAuthPrepareSSOArgs, source *ssoPrepareSource) error {
	if !args.Execute || !args.ConfirmOffline || !args.AcceptNoV0110Rollback || args.ConfirmTarget != source.targetToken {
		return errors.New("target confirmation or compatibility acknowledgement did not match")
	}
	return nil
}

func inspectSQLiteSSOPrepareTarget(cfg *config.Config, homeDir string) (*ssoPrepareSource, error) {
	path, err := existingSQLiteRecoveryPath(resolveDatabasePathForConfig(cfg))
	if err != nil {
		return nil, err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := rejectSymlinkComponents(path); err != nil {
		return nil, err
	}
	device, inode, ok := stableFileIdentity(path)
	if !ok {
		return nil, errors.New("SQLite file identity is unavailable")
	}
	raw, err := openProductionSnapshotReader(path)
	if err != nil {
		return nil, err
	}
	database := sqlx.NewDb(raw, "sqlite3")
	database.SetMaxOpenConns(1)
	defer func() { _ = database.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	profile, err := readSSOPrepareProfile(ctx, database)
	if err != nil {
		return nil, err
	}
	profile.SchemaSHA256, profile.RowsSHA256, err = sqliteSSOPrepareDigest(ctx, database)
	if err != nil {
		return nil, err
	}
	identity := fmt.Sprintf("sqlite|%s|%s|%d|%d|%d|%d|%s|%s|%s", homeDir, path, device, inode,
		profile.AuthVersion, profile.GrantVersion, profile.Mode, profile.SchemaSHA256, profile.RowsSHA256)
	token := sha256.Sum256([]byte(identity))
	return &ssoPrepareSource{cfg: cfg, engine: "sqlite", homeDir: homeDir, databasePath: path, profile: profile,
		targetToken: hex.EncodeToString(token[:]), fileDevice: device, fileInode: inode}, nil
}

func readSSOPrepareProfile(ctx context.Context, conn ssoPrepareQuerier) (ssoPrepareProfile, error) {
	var profile ssoPrepareProfile
	authMarker, err := db.TableExistsContext(ctx, conn, "auth_sso_schema_version")
	if err != nil {
		return profile, err
	}
	grantMarker, err := db.TableExistsContext(ctx, conn, "sso_unit_grant_schema_version")
	if err != nil {
		return profile, err
	}
	if !authMarker {
		if grantMarker {
			return profile, errors.New("grant schema exists without the auth SSO version marker")
		}
		return profile, errors.New("auth SSO schema is not initialized; start the compatible binary before preparation")
	}
	if err := conn.GetContext(ctx, &profile.AuthVersion, `SELECT version FROM auth_sso_schema_version WHERE id = 1`); err != nil {
		return profile, fmt.Errorf("read auth SSO version: %w", err)
	}
	if err := authstore.ValidateSSOSchemaInTransaction(ctx, conn, profile.AuthVersion); err != nil {
		return profile, err
	}
	if err := conn.GetContext(ctx, &profile.Mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil {
		return profile, fmt.Errorf("read validated SSO mode: %w", err)
	}
	return readSSOPrepareGrantProfile(ctx, conn, profile, grantMarker)
}

func readSSOPrepareGrantProfile(ctx context.Context, conn ssoPrepareQuerier, profile ssoPrepareProfile, grantMarker bool) (ssoPrepareProfile, error) {
	if !grantMarker && profile.AuthVersion == 1 {
		return profile, errors.New("finish ordinary startup before SSO preparation")
	}
	if grantMarker {
		var count int
		if err := conn.GetContext(ctx, &count, "SELECT COUNT(*) FROM sso_unit_grant_schema_version"); err != nil || count != 1 {
			return profile, errors.New("expected a single grant version marker")
		}
		if err := conn.GetContext(ctx, &profile.GrantVersion, `SELECT version FROM sso_unit_grant_schema_version WHERE id = 1`); err != nil {
			return profile, fmt.Errorf("read unit grant SSO version: %w", err)
		}
		if err := orgunit.ValidateUnitGrantSchemaInTransaction(ctx, conn, profile.GrantVersion); err != nil {
			return profile, err
		}
		return profile, nil
	}
	for _, table := range []string{"sso_unit_grants", "sso_unit_link_authority", "sso_unit_user_grant_generations", "sso_unit_rule_targets"} {
		exists, checkErr := db.TableExistsContext(ctx, conn, table)
		if checkErr != nil {
			return profile, checkErr
		}
		if exists {
			return profile, fmt.Errorf("unit grant marker is missing while table %s exists", table)
		}
	}
	return profile, nil
}

func prepareSQLiteSSOPair(ctx context.Context, source *ssoPrepareSource, homeDir string) error {
	if err := verifySQLiteSourceIdentity(source); err != nil {
		return err
	}
	backupDir, err := newSSOPrepareBackupDir(homeDir)
	if err != nil {
		return err
	}
	backupPath := filepath.Join(backupDir, "database.sqlite")
	if err := copyProductionSnapshot(ctx, source.databasePath, backupPath); err != nil {
		return fmt.Errorf("copy SQLite recovery snapshot: %w", err)
	}
	backupDigest, err := privateStateDigest(backupPath)
	if err != nil {
		return err
	}
	if err := verifySQLiteSSOBackup(ctx, source, backupPath, backupDir); err != nil {
		return err
	}
	if err := copySSOPrepareHostState(source.cfg, backupDir); err != nil {
		return err
	}
	if err := verifySQLiteSourceIdentity(source); err != nil {
		return err
	}
	return commitSQLiteSSOPrepare(ctx, source, backupDir, backupPath, backupDigest)
}

func commitSQLiteSSOPrepare(ctx context.Context, source *ssoPrepareSource, backupDir, backupPath, backupDigest string) error {
	database, err := openExistingSQLiteSSOPrepare(source.databasePath)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()
	if err := verifySSOPrepareHostState(source.cfg, backupDir); err != nil {
		return err
	}
	if err := recordVerifiedSSOBackup(source, backupDir, backupPath, backupDigest); err != nil {
		return err
	}
	if err := prepareSSOPairInTransaction(ctx, database, source.profile.SchemaSHA256, source.profile.RowsSHA256, "", nil); err != nil {
		return err
	}
	final, err := readSSOPrepareProfile(ctx, database)
	if err != nil {
		return err
	}
	final.SchemaSHA256, final.RowsSHA256, err = sqliteSSOPrepareDigest(ctx, database)
	if err != nil {
		return fmt.Errorf("digest prepared SQLite profile: %w", err)
	}
	if final.AuthVersion != 3 || final.GrantVersion != 2 || final.Mode != ssoLegacyMode {
		return fmt.Errorf("prepared SSO pair is auth %d / grants %d in %s mode", final.AuthVersion, final.GrantVersion, final.Mode)
	}
	return writeSSOPrepareReceipt(backupDir, source, final)
}

type ssoPrepareBeginner interface {
	BeginTxx(context.Context, *sql.TxOptions) (*sqlx.Tx, error)
}

func prepareSSOPairInTransaction(ctx context.Context, database ssoPrepareBeginner, expectedSchema, expectedRows, applicationRole string, afterPhase func(string) error) error {
	tx, err := database.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin atomic SSO preparation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if tx.DriverName() == ssoPGXDriver {
		if err := preparePostgresSSOPreflightLocks(ctx, tx); err != nil {
			return err
		}
	}
	profile, err := readSSOPrepareProfile(ctx, tx)
	if err != nil {
		return err
	}
	if profile.Mode != ssoLegacyMode {
		return fmt.Errorf("refuse SSO preparation in %q mode", profile.Mode)
	}
	if err := verifySSOSnapshotDigest(ctx, tx, expectedSchema, expectedRows); err != nil {
		return err
	}
	if profile.AuthVersion == 3 && profile.GrantVersion == 2 {
		return nil
	}
	if err := expandSSOPair(ctx, tx, applicationRole, afterPhase); err != nil {
		return err
	}
	final, err := readSSOPrepareProfile(ctx, tx)
	if err != nil {
		return err
	}
	if final.AuthVersion != 3 || final.GrantVersion != 2 || final.Mode != ssoLegacyMode {
		return fmt.Errorf("prepared SSO pair is auth %d / grants %d in %s mode", final.AuthVersion, final.GrantVersion, final.Mode)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit atomic SSO preparation: %w", err)
	}
	return nil
}

func verifySQLiteSourceIdentity(source *ssoPrepareSource) error {
	path, err := existingSQLiteRecoveryPath(source.databasePath)
	if err != nil || path != source.databasePath {
		return errors.New("configured SQLite target path changed after inspection")
	}
	device, inode, ok := stableFileIdentity(path)
	if !ok || device != source.fileDevice || inode != source.fileInode {
		return errors.New("configured SQLite target file identity changed after inspection")
	}
	return nil
}

func openExistingSQLiteSSOPrepare(path string) (*sqlx.DB, error) {
	if _, err := existingSQLiteRecoveryPath(path); err != nil {
		return nil, err
	}
	raw, err := sql.Open("sqlite3", "file:"+db.EscapeSQLiteURIPath(path)+"?mode=rw&_foreign_keys=on&_txlock=immediate&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	database := sqlx.NewDb(raw, "sqlite3")
	database.SetMaxOpenConns(1)
	return database, nil
}

func openSQLiteSnapshotSSOPrepare(path string) (*sqlx.DB, error) {
	if _, err := existingSQLiteRecoveryPath(path); err != nil {
		return nil, err
	}
	raw, err := openProductionSnapshotReader(path)
	if err != nil {
		return nil, err
	}
	database := sqlx.NewDb(raw, "sqlite3")
	database.SetMaxOpenConns(1)
	return database, nil
}

func quoteSQLiteIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func verifySQLiteSnapshotAndForeignKeys(ctx context.Context, path string) error {
	if err := verifyProductionSnapshot(ctx, path); err != nil {
		return fmt.Errorf("verify SQLite recovery snapshot integrity: %w", err)
	}
	database, err := sql.Open("sqlite3", "file:"+db.EscapeSQLiteURIPath(path)+"?mode=ro&_foreign_keys=on")
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()
	rows, err := database.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		return errors.New("SQLite recovery snapshot contains foreign key violations")
	}
	return rows.Err()
}

func verifySQLiteSSOBackup(ctx context.Context, source *ssoPrepareSource, backupPath, backupDir string) error {
	if err := verifySQLiteSnapshotAndForeignKeys(ctx, backupPath); err != nil {
		return err
	}
	restorePath := filepath.Join(backupDir, "restore-check.sqlite")
	if err := copyPrivateRegularFile(backupPath, restorePath); err != nil {
		return fmt.Errorf("stage isolated SQLite restore check: %w", err)
	}
	backupDB, err := openSQLiteSnapshotSSOPrepare(backupPath)
	if err != nil {
		return err
	}
	backupProfile, err := readSSOPrepareProfile(ctx, backupDB)
	if err == nil {
		backupProfile.SchemaSHA256, backupProfile.RowsSHA256, err = sqliteSSOPrepareDigest(ctx, backupDB)
	}
	_ = backupDB.Close()
	if err != nil || !sameSSOPrepareProfile(backupProfile, source.profile) {
		return errors.New("SQLite recovery snapshot did not match the inspected source")
	}
	restoreDB, err := openSQLiteSnapshotSSOPrepare(restorePath)
	if err != nil {
		return err
	}
	restored, restoreErr := readSSOPrepareProfile(ctx, restoreDB)
	if restoreErr == nil {
		restored.SchemaSHA256, restored.RowsSHA256, restoreErr = sqliteSSOPrepareDigest(ctx, restoreDB)
	}
	_ = restoreDB.Close()
	if restoreErr != nil || !sameSSOPrepareProfile(restored, source.profile) {
		return errors.New("isolated SQLite restore did not match the frozen source schema and rows")
	}
	return nil
}

func expandSSOPair(ctx context.Context, tx *sqlx.Tx, applicationRole string, afterPhase func(string) error) error {
	if tx.DriverName() == ssoPGXDriver && applicationRole != "" {
		// New tables and indexes must be usable by the application after restart.
		if _, err := tx.ExecContext(ctx, "SET LOCAL ROLE "+quotePostgresIdentifier(applicationRole)); err != nil {
			return errors.New("cannot assume the configured application role")
		}
	}
	if err := authstore.LockAuthMutation(ctx, tx); err != nil {
		return fmt.Errorf("lock existing auth mutation guard: %w", err)
	}
	if err := authstore.PrepareSSOSchemaInTransaction(ctx, tx, 3); err != nil {
		return fmt.Errorf("prepare auth SSO schema: %w", err)
	}
	if afterPhase != nil {
		if err := afterPhase("auth"); err != nil {
			return err
		}
	}
	if err := orgunit.PrepareUnitGrantSchemaInTransaction(ctx, tx, 2); err != nil {
		return fmt.Errorf("prepare unit grant SSO schema: %w", err)
	}
	if afterPhase != nil {
		if err := afterPhase("grants"); err != nil {
			return err
		}
	}
	return nil
}

func verifySSOSnapshotDigest(ctx context.Context, tx *sqlx.Tx, expectedSchema, expectedRows string) error {
	if expectedSchema != "" || expectedRows != "" {
		schema, rows, err := ssoprepareDatabaseDigest(ctx, tx)
		if err != nil {
			return err
		}
		if schema != expectedSchema || rows != expectedRows {
			return errors.New("database changed after its recovery snapshot was verified")
		}
	}
	return nil
}
