package persistence

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	sqliteComparisonBlockSize = 4 << 20
	sqliteLockByteOffset      = int64(1 << 30)
)

// prepareSQLiteBackupComparison checkpoints a file-backed WAL database so its
// main file can be compared with the completed page copy. A false result keeps
// the full integrity check as the verification path.
func prepareSQLiteBackupComparison(ctx context.Context, writer *sqlx.DB, dbPath string) (int, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	info, err := os.Stat(dbPath)
	if err != nil || !info.Mode().IsRegular() {
		return 0, false, nil
	}
	var journalMode string
	if err := writer.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, false, ctxErr
		}
		return 0, false, nil
	}
	if !strings.EqualFold(journalMode, "wal") {
		return 0, false, nil
	}
	var busy, logFrames, checkpointedFrames int
	if err := writer.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logFrames, &checkpointedFrames); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, false, ctxErr
		}
		return 0, false, nil
	}
	if busy != 0 {
		return 0, false, nil
	}
	var pageSize int
	if err := writer.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&pageSize); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, false, ctxErr
		}
		return 0, false, nil
	}
	if !validSQLitePageSize(pageSize) {
		return 0, false, nil
	}
	return pageSize, true, nil
}

func validSQLitePageSize(pageSize int) bool {
	return pageSize == 65536 || pageSize >= 512 && pageSize <= 32768 && pageSize&(pageSize-1) == 0
}

// compareSQLiteCopy compares one sequential read of each database file. The
// source descriptor is returned open because closing any descriptor for the
// database can release POSIX locks held by the SQLite pool in this process.
func compareSQLiteCopy(ctx context.Context, sourcePath, copyPath string, pageSize int) (*os.File, error) {
	source, err := os.Open(sourcePath)
	if err != nil {
		return nil, fmt.Errorf("open SQLite comparison source: %w", err)
	}
	copyFile, err := os.Open(copyPath)
	if err != nil {
		return source, fmt.Errorf("open SQLite comparison copy: %w", err)
	}
	defer func() { _ = copyFile.Close() }()
	if !validSQLitePageSize(pageSize) {
		return source, fmt.Errorf("invalid SQLite comparison page size: %d", pageSize)
	}
	sourceInfo, err := source.Stat()
	if err != nil {
		return source, fmt.Errorf("stat SQLite comparison source: %w", err)
	}
	copyInfo, err := copyFile.Stat()
	if err != nil {
		return source, fmt.Errorf("stat SQLite comparison copy: %w", err)
	}
	if sourceInfo.Size() != copyInfo.Size() {
		return source, fmt.Errorf("SQLite snapshot size differs from source: source=%d copy=%d", sourceInfo.Size(), copyInfo.Size())
	}
	sourceBlock := make([]byte, sqliteComparisonBlockSize)
	copyBlock := make([]byte, sqliteComparisonBlockSize)
	for offset := int64(0); offset < sourceInfo.Size(); offset += int64(sqliteComparisonBlockSize) {
		if err := ctx.Err(); err != nil {
			return source, fmt.Errorf("compare SQLite snapshot canceled: %w", err)
		}
		length := min(int64(sqliteComparisonBlockSize), sourceInfo.Size()-offset)
		if err := readSQLiteComparisonBlock(source, sourceBlock[:length], offset); err != nil {
			return source, fmt.Errorf("read SQLite comparison source at byte %d: %w", offset, err)
		}
		if err := readSQLiteComparisonBlock(copyFile, copyBlock[:length], offset); err != nil {
			return source, fmt.Errorf("read SQLite comparison copy at byte %d: %w", offset, err)
		}
		if bytes.Equal(sourceBlock[:length], copyBlock[:length]) {
			continue
		}
		if mismatch := firstSQLiteCopyDifference(sourceBlock[:length], copyBlock[:length], offset, pageSize); mismatch >= 0 {
			return source, fmt.Errorf("SQLite snapshot differs from source at byte %d", mismatch)
		}
	}
	if err := ctx.Err(); err != nil {
		return source, fmt.Errorf("compare SQLite snapshot canceled: %w", err)
	}
	return source, nil
}

func readSQLiteComparisonBlock(file *os.File, block []byte, offset int64) error {
	count, err := file.ReadAt(block, offset)
	if count != len(block) {
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		return err
	}
	if err != nil && err != io.EOF {
		return err
	}
	return nil
}

func firstSQLiteCopyDifference(source, copyBlock []byte, offset int64, pageSize int) int64 {
	lockPageStart := sqliteLockByteOffset - sqliteLockByteOffset%int64(pageSize)
	lockPageEnd := lockPageStart + int64(pageSize)
	for index := range source {
		position := offset + int64(index)
		if sqliteCopyDifferenceExempt(position, lockPageStart, lockPageEnd) {
			continue
		}
		if source[index] != copyBlock[index] {
			return position
		}
	}
	return -1
}

func sqliteCopyDifferenceExempt(position, lockPageStart, lockPageEnd int64) bool {
	return position >= 24 && position < 28 ||
		position >= 40 && position < 44 ||
		position >= 92 && position < 100 ||
		position >= lockPageStart && position < lockPageEnd
}

// createPreMigrationBackup transfers sourceHandle to the pool close hook, which
// releases it after both SQLite connection pools close.
type preMigrationBackupResult struct {
	path           string
	size           int64
	copyDuration   time.Duration
	verifyDuration time.Duration
	verification   string
	sourceHandle   *os.File
}
