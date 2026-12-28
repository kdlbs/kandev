package persistence

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
)

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.3 AC-PLATFORM-SQLITE-SNAPSHOT-001.5
func TestPreMigrationBackupComparison(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir data dir: %v", err)
	}
	dbPath := filepath.Join(dataDir, "kandev.db")
	seedV0DB(t, dbPath)

	core, observed := observer.New(zapcore.InfoLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	cfg := &config.Config{HomeDir: dir}
	cfg.Database.Path = dbPath
	_, cleanup, err := Provide(cfg, log, "vTEST")
	if err != nil {
		t.Fatalf("Provide: %v", err)
	}
	if err := cleanup(); err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	entries := observed.FilterMessage("pre-migration backup taken").All()
	if len(entries) != 1 {
		t.Fatalf("backup log count = %d, want 1", len(entries))
	}
	fields := entries[0].ContextMap()
	if got := fields["verification"]; got != "compare" {
		t.Errorf("verification = %v, want compare", got)
	}
	backupPath, ok := fields["path"].(string)
	if !ok || backupPath == "" {
		t.Fatalf("backup path = %v, want a published path", fields["path"])
	}
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("stat published backup: %v", err)
	}
	for _, key := range []string{"copy_duration", "verify_duration"} {
		if _, ok := fields[key]; !ok {
			t.Errorf("backup log missing %q", key)
		}
	}
}

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.5
func TestPreMigrationBackupComparisonFallsBackWhenCheckpointBusy(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir data dir: %v", err)
	}
	dbPath := filepath.Join(dataDir, "kandev.db")
	seedV0DB(t, dbPath)
	walWriter, err := db.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("open WAL writer: %v", err)
	}
	if err := walWriter.Ping(); err != nil {
		_ = walWriter.Close()
		t.Fatalf("initialize WAL database: %v", err)
	}
	if err := walWriter.Close(); err != nil {
		t.Fatalf("close WAL writer: %v", err)
	}
	blocker, err := db.OpenSQLiteReader(dbPath)
	if err != nil {
		t.Fatalf("open checkpoint-blocking reader: %v", err)
	}
	t.Cleanup(func() { _ = blocker.Close() })
	readTx, err := blocker.Begin()
	if err != nil {
		t.Fatalf("begin blocking read transaction: %v", err)
	}
	t.Cleanup(func() { _ = readTx.Rollback() })
	var taskCount int
	if err := readTx.QueryRow(`SELECT COUNT(*) FROM tasks`).Scan(&taskCount); err != nil {
		t.Fatalf("pin blocking read snapshot: %v", err)
	}

	core, observed := observer.New(zapcore.InfoLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	cfg := &config.Config{HomeDir: dir}
	cfg.Database.Path = dbPath
	_, cleanup, err := Provide(cfg, log, "vTEST")
	if err != nil {
		t.Fatalf("Provide: %v", err)
	}
	if err := cleanup(); err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	entries := observed.FilterMessage("pre-migration backup taken").All()
	if len(entries) != 1 {
		t.Fatalf("backup log count = %d, want 1", len(entries))
	}
	if got := entries[0].ContextMap()["verification"]; got != "integrity_check" {
		t.Fatalf("verification = %v, want integrity_check after busy checkpoint", got)
	}
}

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.3 AC-PLATFORM-SQLITE-SNAPSHOT-001.5 AC-PLATFORM-STARTUP-LIFECYCLE-001.7
func TestPreMigrationBackupMismatchDoesNotPublish(t *testing.T) {
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "source.db")
	source := fileSQLiteDB(t, sourcePath)
	source.MustExec(`CREATE TABLE items (id INTEGER PRIMARY KEY, value TEXT NOT NULL)`)
	source.MustExec(`INSERT INTO items VALUES (1, 'source value')`)
	var pageSize int
	if err := source.Get(&pageSize, `PRAGMA page_size`); err != nil {
		t.Fatalf("read source page size: %v", err)
	}
	stagedPath := filepath.Join(dir, "staged.db")
	if _, err := CopySQLiteSnapshotContext(context.Background(), source, stagedPath); err != nil {
		t.Fatalf("copy source: %v", err)
	}
	staged := fileSQLiteDB(t, stagedPath)
	staged.MustExec(`UPDATE items SET value = 'other value' WHERE id = 1`)
	if err := staged.Close(); err != nil {
		t.Fatalf("close changed staged copy: %v", err)
	}

	publishedPath := filepath.Join(dir, "published.db")
	sourceHandle, _, err := verifyAndInstallPreMigrationBackup(context.Background(), sourcePath, stagedPath, publishedPath, pageSize, true)
	if sourceHandle != nil {
		if closeErr := source.Close(); closeErr != nil {
			t.Fatalf("close source database: %v", closeErr)
		}
		if closeErr := sourceHandle.Close(); closeErr != nil {
			t.Fatalf("close retained source descriptor: %v", closeErr)
		}
	}
	if err == nil || !strings.Contains(err.Error(), "differs from source") {
		t.Fatalf("verification error = %v, want copy mismatch", err)
	}
	if _, err := os.Stat(publishedPath); !os.IsNotExist(err) {
		t.Fatalf("published backup stat error = %v, want not exist", err)
	}
	unchangedSource := fileSQLiteDB(t, sourcePath)
	var value string
	if err := unchangedSource.Get(&value, `SELECT value FROM items WHERE id = 1`); err != nil {
		t.Fatalf("read original source: %v", err)
	}
	if value != "source value" {
		t.Fatalf("source value = %q, want unchanged source value", value)
	}
}

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.5
func TestCompareSQLiteCopy(t *testing.T) {
	const pageSize = 4096
	sourcePath := filepath.Join(t.TempDir(), "source.db")
	copyPath := filepath.Join(t.TempDir(), "copy.db")
	fileSize := sqliteLockByteOffset + 2*pageSize
	createSparseSQLitePair(t, sourcePath, copyPath, fileSize, pageSize)

	for _, offset := range []int64{24, 40, 92, sqliteLockByteOffset} {
		if err := writeByteAt(sourcePath, offset, 0x31); err != nil {
			t.Fatalf("write source byte at %d: %v", offset, err)
		}
		if err := writeByteAt(copyPath, offset, 0x72); err != nil {
			t.Fatalf("write copy byte at %d: %v", offset, err)
		}
	}

	sourceHandle, err := compareSQLiteCopy(context.Background(), sourcePath, copyPath, pageSize)
	if sourceHandle != nil {
		if closeErr := sourceHandle.Close(); closeErr != nil {
			t.Fatalf("close source handle: %v", closeErr)
		}
	}
	if err != nil {
		t.Fatalf("compare matching SQLite copy with exempt differences: %v", err)
	}

	adjacentPageByte := sqliteLockByteOffset + pageSize
	if err := writeByteAt(copyPath, adjacentPageByte, 0x7f); err != nil {
		t.Fatalf("write adjacent page byte: %v", err)
	}
	sourceHandle, err = compareSQLiteCopy(context.Background(), sourcePath, copyPath, pageSize)
	if sourceHandle != nil {
		if closeErr := sourceHandle.Close(); closeErr != nil {
			t.Fatalf("close source handle after mismatch: %v", closeErr)
		}
	}
	if err == nil || !strings.Contains(err.Error(), "differs from source") {
		t.Fatalf("compare with adjacent-page difference error = %v, want mismatch", err)
	}

	copyFile, err := os.OpenFile(copyPath, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open copy for truncation: %v", err)
	}
	if err := copyFile.Truncate(fileSize - 1); err != nil {
		_ = copyFile.Close()
		t.Fatalf("truncate copy: %v", err)
	}
	if err := copyFile.Close(); err != nil {
		t.Fatalf("close truncated copy: %v", err)
	}
	sourceHandle, err = compareSQLiteCopy(context.Background(), sourcePath, copyPath, pageSize)
	if sourceHandle != nil {
		if closeErr := sourceHandle.Close(); closeErr != nil {
			t.Fatalf("close source handle after truncation: %v", closeErr)
		}
	}
	if err == nil || !strings.Contains(err.Error(), "size differs") {
		t.Fatalf("compare truncated copy error = %v, want size mismatch", err)
	}
}

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.5
func TestCompareSQLiteCopyCancellation(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "source.db")
	copyPath := filepath.Join(t.TempDir(), "copy.db")
	createSparseSQLitePair(t, sourcePath, copyPath, 2*sqliteComparisonBlockSize, 4096)

	ctx := &cancelAfterSQLiteComparisonBlock{Context: context.Background()}
	sourceHandle, err := compareSQLiteCopy(ctx, sourcePath, copyPath, 4096)
	if sourceHandle != nil {
		defer func() { _ = sourceHandle.Close() }()
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("compare canceled error = %v, want context.Canceled", err)
	}
}

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.3 AC-PLATFORM-SQLITE-SNAPSHOT-001.5
func TestCanceledPreMigrationBackupRemovesOwnedStaging(t *testing.T) {
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "source.db")
	source := fileSQLiteDB(t, sourcePath)
	source.MustExec(`CREATE TABLE items (id INTEGER PRIMARY KEY)`)
	backupDir := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		t.Fatalf("mkdir backup dir: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	databaseID, err := sqliteDatabaseID(sourcePath)
	if err != nil {
		t.Fatalf("identify source database: %v", err)
	}
	if _, err := createPreMigrationBackup(ctx, source, sourcePath, backupDir, "old", databaseID); !errors.Is(err, context.Canceled) {
		t.Fatalf("create canceled backup error = %v, want context.Canceled", err)
	}
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatalf("read backup dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("canceled backup left %d owned staging entries", len(entries))
	}
}

type cancelAfterSQLiteComparisonBlock struct {
	context.Context
	checks int
}

func (ctx *cancelAfterSQLiteComparisonBlock) Err() error {
	ctx.checks++
	if ctx.checks > 1 {
		return context.Canceled
	}
	return nil
}

func createSparseSQLitePair(t *testing.T, sourcePath, copyPath string, size int64, pageSize int) {
	t.Helper()
	for _, path := range []string{sourcePath, copyPath} {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
		if err != nil {
			t.Fatalf("create sparse comparison file: %v", err)
		}
		if err := file.Truncate(size); err != nil {
			_ = file.Close()
			t.Fatalf("truncate sparse comparison file: %v", err)
		}
		var pageSizeHeader [2]byte
		binary.BigEndian.PutUint16(pageSizeHeader[:], uint16(pageSize))
		if _, err := file.WriteAt(pageSizeHeader[:], 16); err != nil {
			_ = file.Close()
			t.Fatalf("write page size header: %v", err)
		}
		if err := file.Close(); err != nil {
			t.Fatalf("close sparse comparison file: %v", err)
		}
	}
}

func writeByteAt(path string, offset int64, value byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteAt([]byte{value}, offset)
	return errors.Join(writeErr, file.Close())
}
