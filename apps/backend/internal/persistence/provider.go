package persistence

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/startup"
)

// Provide creates the database connection pool used by repositories.
// For SQLite it returns a Pool with a single-writer connection and a
// multi-reader connection pool (leveraging WAL for concurrent reads).
// For PostgreSQL both Writer and Reader point to the same *sqlx.DB.
//
// version is the current binary version string (e.g. "v0.43.0").  It is
// compared against the stored kandev_version to decide whether to take a
// pre-migration backup.  Pass "" in tests that do not care about snapshots.
func Provide(cfg *config.Config, log *logger.Logger, version string) (*db.Pool, func() error, error) {
	return ProvideContext(context.Background(), cfg, log, version)
}

// ProvideContext opens persistence for a cancellable backend initialization.
func ProvideContext(ctx context.Context, cfg *config.Config, log *logger.Logger, version string) (*db.Pool, func() error, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	startup.SetPhase(ctx, startup.OpeningDatabase)
	driver := cfg.Database.Driver
	if driver == "" {
		driver = "sqlite"
	}

	switch driver {
	case "sqlite":
		return provideSQLite(ctx, cfg, log, version)
	case "postgres":
		return providePostgres(cfg, log)
	default:
		return nil, nil, fmt.Errorf("unsupported database driver: %s", driver)
	}
}

func provideSQLite(ctx context.Context, cfg *config.Config, log *logger.Logger, version string) (*db.Pool, func() error, error) {
	selection, err := selectSQLiteDatabase(cfg, log)
	if err != nil {
		return nil, nil, fmt.Errorf("select sqlite database: %w", err)
	}
	dbPath := selection.path

	// Writer: single connection, owns WAL/journal_mode setup.
	writerConn, err := db.OpenSQLite(dbPath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open sqlite writer: %w", err)
	}
	writer := sqlx.NewDb(writerConn, "sqlite3")

	// Reader: multiple read-only connections for concurrent SELECTs.
	readerConn, err := db.OpenSQLiteReaderWithConns(dbPath, cfg.Database.SQLiteReaderConns)
	if err != nil {
		_ = writer.Close()
		return nil, nil, fmt.Errorf("failed to open sqlite reader: %w", err)
	}
	reader := sqlx.NewDb(readerConn, "sqlite3")

	pool := db.NewPool(writer, reader)
	var sourceHandle *os.File
	closePool := func() error {
		poolErr := pool.Close()
		if sourceHandle == nil {
			return poolErr
		}
		closeErr := sourceHandle.Close()
		sourceHandle = nil
		return errors.Join(poolErr, closeErr)
	}

	// --- meta + backup window ---
	// Runs before any repository touches the DB so the snapshot is a clean
	// pre-migration image.
	if err := ensureMetaTable(writer); err != nil {
		_ = closePool()
		return nil, nil, fmt.Errorf("ensure meta table: %w", err)
	}

	// Meta reads must succeed: if we cannot determine whether this is an
	// upgrade boot we must NOT charge ahead into migrations. The dominant
	// failure mode here is a partially-corrupt DB that opens but cannot
	// read sqlite_master / kandev_meta - exactly the case where a backup
	// would matter most.
	storedVersion, err := readKey(writer, "kandev_version")
	if err != nil {
		_ = closePool()
		return nil, nil, fmt.Errorf("read kandev_version: %w", err)
	}
	userTables, err := hasUserTables(writer)
	if err != nil {
		_ = closePool()
		return nil, nil, fmt.Errorf("inspect user tables: %w", err)
	}

	// Reclaim staging debris on every boot: a crash during a backup leaves the
	// stored version unchanged, and later boots need not be upgrade boots.
	backupDir := filepath.Join(filepath.Dir(dbPath), "backups")
	SweepStaleBootStaging(backupDir, log)

	if shouldBackup(storedVersion, version, userTables) {
		sourceHandle, err = ensurePreMigrationBackup(ctx, writer, dbPath, backupDir, storedVersion, version, log)
		if err != nil {
			_ = closePool()
			return nil, nil, err
		}
	} else if storedVersion == "" && !userTables {
		// Fresh DB - record first-boot timestamp.
		_ = writeKey(writer, "schema_initialized_at", time.Now().UTC().Format(time.RFC3339))
	}

	if log != nil {
		log.Info("Database initialized (single-writer pool)",
			zap.String("db_path", dbPath),
			zap.String("db_driver", "sqlite"),
		)
	}

	cleanup := func() error {
		// Run PRAGMA optimize before closing to update query planner
		// statistics for tables that need it.
		_, _ = writer.Exec("PRAGMA optimize")
		return closePool()
	}
	return pool, cleanup, nil
}

func createPreMigrationBackup(ctx context.Context, writer *sqlx.DB, dbPath, backupDir, storedVersion string) (preMigrationBackupResult, error) {
	result := preMigrationBackupResult{path: snapshotPath(backupDir, storedVersion)}
	stagingDir, err := os.MkdirTemp(backupDir, bootStagingDirPrefix+"*")
	if err != nil {
		return result, fmt.Errorf("create private backup staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	pageSize, compare, err := prepareSQLiteBackupComparison(ctx, writer, dbPath)
	if err != nil {
		return result, fmt.Errorf("prepare pre-migration backup verification: %w", err)
	}
	stagedPath := filepath.Join(stagingDir, filepath.Base(result.path))
	stopTracking := trackBackupProgress(ctx, stagedPath)
	copyStarted := time.Now()
	result.size, err = CopySQLiteSnapshotContext(ctx, writer, stagedPath)
	result.copyDuration = time.Since(copyStarted)
	stopTracking()
	if err != nil {
		return result, fmt.Errorf("pre-migration backup failed: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return result, fmt.Errorf("startup canceled after pre-migration backup: %w", err)
	}
	if err := os.Chmod(stagedPath, 0o600); err != nil {
		return result, fmt.Errorf("protect staged pre-migration backup: %w", err)
	}
	result.verification = "integrity_check"
	if compare {
		result.verification = "compare"
	}
	result.sourceHandle, result.verifyDuration, err = verifyAndInstallPreMigrationBackup(ctx, dbPath, stagedPath, result.path, pageSize, compare)
	if err != nil {
		return result, fmt.Errorf("verify staged pre-migration backup: %w", err)
	}
	return result, nil
}

func verifyAndInstallPreMigrationBackup(ctx context.Context, sourcePath, stagedPath, publishedPath string, pageSize int, compare bool) (*os.File, time.Duration, error) {
	started := time.Now()
	var sourceHandle *os.File
	var err error
	if compare {
		sourceHandle, err = compareSQLiteCopy(ctx, sourcePath, stagedPath, pageSize)
	}
	if err == nil {
		if compare {
			_, err = inspectSQLiteCandidateLightweight(stagedPath)
		} else {
			_, err = inspectSQLiteCandidate(stagedPath)
		}
	}
	verifyDuration := time.Since(started)
	if err != nil {
		return sourceHandle, verifyDuration, err
	}
	if err := ctx.Err(); err != nil {
		return sourceHandle, verifyDuration, fmt.Errorf("startup canceled before installing pre-migration backup: %w", err)
	}
	if err := installStagedSQLite(stagedPath, publishedPath); err != nil {
		return sourceHandle, verifyDuration, fmt.Errorf("install pre-migration backup: %w", err)
	}
	return sourceHandle, verifyDuration, nil
}

// backupProgressTickInterval is how often trackBackupProgress stats the
// staging file to report bytes written by the snapshot copy.
const backupProgressTickInterval = 250 * time.Millisecond

// trackBackupProgress polls stagedPath's size while the snapshot copy writes it
// and reports the increase to the database.backup step. The copy creates
// the file when admitted, so ENOENT before that point is
// expected and not a measurement failure; any other stat error degrades the
// step once, not on every tick. The returned stop function cancels the
// goroutine and waits for it to exit before returning.
func trackBackupProgress(ctx context.Context, stagedPath string) func() {
	tickerCtx, cancel := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(backupProgressTickInterval)
		defer ticker.Stop()
		var lastSize int64
		var degraded bool
		for {
			select {
			case <-tickerCtx.Done():
				return
			case <-ticker.C:
				lastSize, degraded = reportBackupProgress(ctx, stagedPath, lastSize, degraded)
			}
		}
	}()
	return func() {
		cancel()
		<-stopped
	}
}

// reportBackupProgress stats stagedPath once and advances the step by the
// size increase since lastSize, returning the updated size and degraded
// state for the next tick.
func reportBackupProgress(ctx context.Context, stagedPath string, lastSize int64, degraded bool) (int64, bool) {
	info, err := os.Stat(stagedPath)
	if err != nil {
		if !os.IsNotExist(err) && !degraded {
			startup.Degrade(ctx, startup.StepDatabaseBackup)
			degraded = true
		}
		return lastSize, degraded
	}
	if delta := info.Size() - lastSize; delta > 0 {
		startup.Advance(ctx, startup.StepDatabaseBackup, delta)
		lastSize = info.Size()
	}
	return lastSize, degraded
}

func providePostgres(cfg *config.Config, log *logger.Logger) (*db.Pool, func() error, error) {
	dsn := cfg.Database.DSN()
	dbConn, err := db.OpenPostgres(dsn, cfg.Database.MaxConns, cfg.Database.MinConns)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open postgres database: %w", err)
	}

	pgDB := sqlx.NewDb(dbConn, "pgx")
	// For Postgres, writer and reader share the same pool.
	pool := db.NewPool(pgDB, pgDB)
	if err := ensureMetaTable(pgDB); err != nil {
		_ = pool.Close()
		return nil, nil, fmt.Errorf("ensure meta table: %w", err)
	}

	if log != nil {
		log.Info("pre-migration backup skipped: postgres driver (use pg_dump)")
		log.Info("Database initialized", zap.String("db_driver", "postgres"))
	}
	cleanup := func() error {
		return pool.Close()
	}
	return pool, cleanup, nil
}
