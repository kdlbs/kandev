package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/startup"
)

const (
	preMigrationBackupReceiptKey = "pre_migration_backup"
	preMigrationBackupReuseAge   = 24 * time.Hour
)

// PreMigrationBackupReceiptKey names the upgrade-backup receipt invalidated by
// Factory Reset before it drops user tables.
const PreMigrationBackupReceiptKey = preMigrationBackupReceiptKey

type preMigrationBackupReceipt struct {
	FileName    string    `json:"file_name"`
	DatabaseID  string    `json:"database_id"`
	SizeBytes   int64     `json:"size_bytes"`
	CompletedAt time.Time `json:"completed_at"`
}

func ensurePreMigrationBackup(ctx context.Context, writer *sqlx.DB, dbPath, backupDir, storedVersion, version string, log *logger.Logger) (*os.File, error) {
	databaseID, err := sqliteDatabaseID(dbPath)
	if err != nil {
		return nil, err
	}
	reusedPath, age, reason, receiptErr := reusablePreMigrationBackup(writer, backupDir, databaseID, time.Now().UTC())
	if reusedPath != "" {
		if log != nil {
			log.Info("pre-migration backup reused", zap.String("path", reusedPath), zap.Duration("age", age))
		}
		return nil, nil
	}
	if log != nil {
		if receiptErr != nil {
			log.Warn("pre-migration backup reuse check failed", zap.String("reason", reason), zap.Error(receiptErr))
		} else {
			log.Info("pre-migration backup reuse skipped", zap.String("reason", reason))
		}
	}

	startup.SetPhase(ctx, startup.BackingUpDatabase)
	started := time.Now()
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return nil, fmt.Errorf("create backup dir: %w", err)
	}
	startup.BeginStep(ctx, startup.StepDatabaseBackup)
	backup, err := createPreMigrationBackup(ctx, writer, dbPath, backupDir, storedVersion)
	startup.EndStep(ctx, startup.StepDatabaseBackup)
	if err != nil {
		return backup.sourceHandle, err
	}
	if err := writePreMigrationBackupReceipt(writer, backup.path, databaseID, backup.size, time.Now().UTC()); err != nil {
		if log != nil {
			log.Warn("pre-migration backup receipt write failed", zap.String("path", backup.path), zap.Error(err))
		}
	}
	if log != nil {
		log.Info("pre-migration backup taken",
			zap.String("from_version", fallback(storedVersion, "pre-meta")),
			zap.String("to_version", version),
			zap.String("path", backup.path),
			zap.Int64("size_bytes", backup.size),
			zap.Duration("copy_duration", backup.copyDuration),
			zap.Duration("verify_duration", backup.verifyDuration),
			zap.String("verification", backup.verification),
			zap.Duration("duration", time.Since(started)),
		)
	}
	_ = pruneBackups(backupDir, 2)
	return backup.sourceHandle, nil
}

func reusablePreMigrationBackup(writer *sqlx.DB, backupDir, databaseID string, now time.Time) (string, time.Duration, string, error) {
	value, err := readKey(writer, preMigrationBackupReceiptKey)
	if err != nil {
		return "", 0, "receipt_read_failed", err
	}
	if value == "" {
		return "", 0, "receipt_missing", nil
	}
	var receipt preMigrationBackupReceipt
	if err := json.Unmarshal([]byte(value), &receipt); err != nil {
		return "", 0, "receipt_invalid", nil
	}
	if !validPreMigrationBackupName(receipt.FileName) || receipt.SizeBytes <= 0 || receipt.CompletedAt.IsZero() {
		return "", 0, "receipt_invalid", nil
	}
	if !receiptMatchesDatabase(receipt, databaseID) {
		return "", 0, "receipt_database_mismatch", nil
	}
	age := now.Sub(receipt.CompletedAt)
	if age < 0 {
		return "", 0, "receipt_from_future", nil
	}
	if age >= preMigrationBackupReuseAge {
		return "", 0, "receipt_expired", nil
	}
	path := filepath.Join(backupDir, receipt.FileName)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", 0, "backup_missing", nil
	}
	if err != nil {
		return "", 0, "backup_stat_failed", err
	}
	if !info.Mode().IsRegular() {
		return "", 0, "backup_not_regular", nil
	}
	if info.Size() != receipt.SizeBytes {
		return "", 0, "backup_size_changed", nil
	}
	if _, err := inspectSQLiteBackupCandidateLightweight(path); err != nil {
		return "", 0, "backup_unreadable", err
	}
	return path, age, "", nil
}

func receiptMatchesDatabase(receipt preMigrationBackupReceipt, databaseID string) bool {
	return receipt.DatabaseID == databaseID && validPreMigrationBackupName(receipt.FileName)
}

func validPreMigrationBackupName(name string) bool {
	if filepath.Base(name) != name || strings.ContainsAny(name, `/\`) ||
		!strings.HasPrefix(name, snapshotFilenamePrefix) || !strings.HasSuffix(name, snapshotFilenameSuffix) {
		return false
	}
	if strings.HasPrefix(name, "kandev-pre-reset-") || strings.HasPrefix(name, "kandev-pre-maintenance-") {
		return false
	}
	stem := strings.TrimSuffix(strings.TrimPrefix(name, snapshotFilenamePrefix), snapshotFilenameSuffix)
	timestampStart := len(stem) - len(snapshotFilenameTimestampFormat)
	if timestampStart <= 1 || stem[timestampStart-1] != snapshotFilenameSeparator[0] {
		return false
	}
	_, err := time.Parse(snapshotFilenameTimestampFormat, stem[timestampStart:])
	return err == nil
}

func writePreMigrationBackupReceipt(writer *sqlx.DB, path, databaseID string, size int64, completedAt time.Time) error {
	receipt := preMigrationBackupReceipt{
		FileName:    filepath.Base(path),
		DatabaseID:  databaseID,
		SizeBytes:   size,
		CompletedAt: completedAt.UTC(),
	}
	value, err := json.Marshal(receipt)
	if err != nil {
		return fmt.Errorf("encode pre-migration backup receipt: %w", err)
	}
	if err := writeKey(writer, preMigrationBackupReceiptKey, string(value)); err != nil {
		clearErr := clearPreMigrationBackupReceipt(writer)
		return errors.Join(fmt.Errorf("write pre-migration backup receipt: %w", err), clearErr)
	}
	return nil
}

func clearPreMigrationBackupReceipt(writer *sqlx.DB) error {
	if _, err := writer.Exec(writer.Rebind(`DELETE FROM kandev_meta WHERE key = ?`), preMigrationBackupReceiptKey); err != nil {
		return fmt.Errorf("clear stale pre-migration backup receipt: %w", err)
	}
	return nil
}
