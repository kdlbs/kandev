package persistence

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
)

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.4 AC-PLATFORM-SQLITE-SNAPSHOT-001.6
func TestProvideReusesRecentUpgradeBackup(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir data dir: %v", err)
	}
	dbPath := filepath.Join(dataDir, "kandev.db")
	seedV0DB(t, dbPath)
	cfg := &config.Config{HomeDir: dir}
	cfg.Database.Path = dbPath

	firstLog, _ := backupReuseTestLogger(t)
	_, firstCleanup, err := Provide(cfg, firstLog, "v1")
	if err != nil {
		t.Fatalf("first Provide: %v", err)
	}
	if err := firstCleanup(); err != nil {
		t.Fatalf("first cleanup: %v", err)
	}
	backupDir := filepath.Join(dataDir, "backups")
	firstEntries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatalf("read first backups: %v", err)
	}
	if len(firstEntries) != 1 || firstEntries[0].IsDir() {
		t.Fatalf("first backups = %#v, want one published backup", firstEntries)
	}
	backupPath := filepath.Join(backupDir, firstEntries[0].Name())

	writer := fileSQLiteDB(t, dbPath)
	if err := WriteVersion(writer, "v1"); err != nil {
		t.Fatalf("record first version: %v", err)
	}
	if _, err := writer.Exec(`INSERT INTO tasks (id, title, priority) VALUES ('after-backup', 'later row', 1)`); err != nil {
		t.Fatalf("insert post-backup row: %v", err)
	}
	receiptBefore, err := readKey(writer, "pre_migration_backup")
	if err != nil {
		t.Fatalf("read first backup receipt: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close source writer: %v", err)
	}

	secondLog, observed := backupReuseTestLogger(t)
	_, secondCleanup, err := Provide(cfg, secondLog, "v2")
	if err != nil {
		t.Fatalf("second Provide: %v", err)
	}
	if err := secondCleanup(); err != nil {
		t.Fatalf("second cleanup: %v", err)
	}
	afterEntries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatalf("read backups after second upgrade: %v", err)
	}
	if len(afterEntries) != len(firstEntries) {
		t.Fatalf("second upgrade backups = %v, want unchanged %d entries", backupEntryNames(afterEntries), len(firstEntries))
	}

	reader := fileSQLiteDB(t, dbPath)
	defer func() { _ = reader.Close() }()
	receiptAfter, err := readKey(reader, "pre_migration_backup")
	if err != nil {
		t.Fatalf("read reused backup receipt: %v", err)
	}
	if receiptBefore == "" {
		t.Fatal("first successful backup did not record a reuse receipt")
	}
	if receiptAfter != receiptBefore {
		t.Fatalf("receipt changed on reuse: before=%q after=%q", receiptBefore, receiptAfter)
	}
	var receipt preMigrationBackupReceipt
	if err := json.Unmarshal([]byte(receiptAfter), &receipt); err != nil {
		t.Fatalf("decode receipt: %v", err)
	}
	backupInfo, err := os.Stat(backupPath)
	if err != nil {
		t.Fatalf("stat reused backup: %v", err)
	}
	if receipt.FileName != filepath.Base(backupPath) || receipt.SizeBytes != backupInfo.Size() {
		t.Fatalf("receipt = %#v, want filename and size for %q", receipt, backupPath)
	}
	if _, offset := receipt.CompletedAt.Zone(); offset != 0 {
		t.Fatalf("receipt timestamp offset = %d, want UTC", offset)
	}

	reused := observed.FilterMessage("pre-migration backup reused").All()
	if len(reused) != 1 {
		t.Fatalf("reuse log count = %d, want 1", len(reused))
	}
	fields := reused[0].ContextMap()
	if got := fields["path"]; got != backupPath {
		t.Fatalf("reused path = %v, want %q", got, backupPath)
	}
	if _, ok := fields["age"]; !ok {
		t.Fatal("reuse log missing backup age")
	}

	backup := fileSQLiteDB(t, backupPath)
	defer func() { _ = backup.Close() }()
	var laterRow int
	if err := backup.Get(&laterRow, `SELECT COUNT(*) FROM tasks WHERE id = 'after-backup'`); err != nil {
		t.Fatalf("read reused backup: %v", err)
	}
	if laterRow != 0 {
		t.Fatal("reuse changed the backup restore point")
	}
}

func TestProvideReuseReceiptIsScopedToDatabaseInSharedBackupDirectory(t *testing.T) {
	dir := t.TempDir()
	backupDir := filepath.Join(dir, "backups")
	firstPath := filepath.Join(dir, "first.db")
	secondPath := filepath.Join(dir, "second.db")
	firstDatabaseID, err := sqliteDatabaseID(firstPath)
	if err != nil {
		t.Fatalf("identify first database: %v", err)
	}
	seedV0DB(t, firstPath)
	seedV0DB(t, secondPath)

	firstConfig := &config.Config{HomeDir: dir}
	firstConfig.Database.Path = firstPath
	firstConfig.Source = config.ConfigSource{Values: map[string]config.SettingSource{
		"database.path": config.SourceConfiguration,
	}}
	firstLog, _ := backupReuseTestLogger(t)
	_, firstCleanup, err := Provide(firstConfig, firstLog, "v-first-1")
	if err != nil {
		t.Fatalf("first database initial Provide: %v", err)
	}
	if err := firstCleanup(); err != nil {
		t.Fatalf("first database initial cleanup: %v", err)
	}

	firstWriter := fileSQLiteDB(t, firstPath)
	if err := WriteVersion(firstWriter, "v-first-1"); err != nil {
		t.Fatalf("record first database version: %v", err)
	}
	firstReceiptValue, err := readKey(firstWriter, preMigrationBackupReceiptKey)
	if err != nil {
		t.Fatalf("read first database receipt: %v", err)
	}
	if err := firstWriter.Close(); err != nil {
		t.Fatalf("close first database writer: %v", err)
	}
	var firstReceipt preMigrationBackupReceipt
	if err := json.Unmarshal([]byte(firstReceiptValue), &firstReceipt); err != nil {
		t.Fatalf("decode first database receipt: %v", err)
	}
	firstBackupPath := filepath.Join(backupDir, firstReceipt.FileName)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(firstBackupPath, old, old); err != nil {
		t.Fatalf("age first database backup: %v", err)
	}

	secondWriter := fileSQLiteDB(t, secondPath)
	if err := EnsureMetaTable(secondWriter); err != nil {
		t.Fatalf("ensure second database metadata: %v", err)
	}
	if err := WriteVersion(secondWriter, "v-second-1"); err != nil {
		t.Fatalf("seed second database version: %v", err)
	}
	if err := secondWriter.Close(); err != nil {
		t.Fatalf("close second database seed writer: %v", err)
	}
	secondConfig := &config.Config{HomeDir: dir}
	secondConfig.Database.Path = secondPath
	secondConfig.Source = config.ConfigSource{Values: map[string]config.SettingSource{
		"database.path": config.SourceConfiguration,
	}}
	secondLog, _ := backupReuseTestLogger(t)
	_, secondCleanup, err := Provide(secondConfig, secondLog, "v-second-2")
	if err != nil {
		t.Fatalf("second database initial Provide: %v", err)
	}
	if err := secondCleanup(); err != nil {
		t.Fatalf("second database initial cleanup: %v", err)
	}

	secondWriter = fileSQLiteDB(t, secondPath)
	if err := WriteVersion(secondWriter, "v-second-2"); err != nil {
		t.Fatalf("record second database version: %v", err)
	}
	if err := clearPreMigrationBackupReceipt(secondWriter); err != nil {
		t.Fatalf("clear second database receipt: %v", err)
	}
	if err := secondWriter.Close(); err != nil {
		t.Fatalf("close second database writer: %v", err)
	}
	secondLog, _ = backupReuseTestLogger(t)
	_, secondCleanup, err = Provide(secondConfig, secondLog, "v-second-3")
	if err != nil {
		t.Fatalf("second database replacement Provide: %v", err)
	}
	if err := secondCleanup(); err != nil {
		t.Fatalf("second database replacement cleanup: %v", err)
	}

	if _, err := os.Stat(firstBackupPath); err != nil {
		t.Fatalf("second database rotation removed first database backup: %v", err)
	}
	firstWriter = fileSQLiteDB(t, firstPath)
	defer func() { _ = firstWriter.Close() }()
	got, _, reason, err := reusablePreMigrationBackup(firstWriter, backupDir, firstDatabaseID, time.Now().UTC())
	if err != nil {
		t.Fatalf("check first database receipt after second database rotation: %v", err)
	}
	if got != firstBackupPath {
		t.Fatalf("first database reusable backup = %q, reason=%q; want %q", got, reason, firstBackupPath)
	}
}

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.6
func TestProvideReusesBackupAfterUnrecordedVersion(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir data dir: %v", err)
	}
	dbPath := filepath.Join(dataDir, "kandev.db")
	seedV0DB(t, dbPath)
	cfg := &config.Config{HomeDir: dir}
	cfg.Database.Path = dbPath
	firstLog, _ := backupReuseTestLogger(t)
	_, cleanup, err := Provide(cfg, firstLog, "v1")
	if err != nil {
		t.Fatalf("first Provide: %v", err)
	}
	if err := cleanup(); err != nil {
		t.Fatalf("first cleanup: %v", err)
	}

	secondLog, observed := backupReuseTestLogger(t)
	_, cleanup, err = Provide(cfg, secondLog, "v1")
	if err != nil {
		t.Fatalf("retry Provide: %v", err)
	}
	if err := cleanup(); err != nil {
		t.Fatalf("retry cleanup: %v", err)
	}
	backupDir := filepath.Join(dataDir, "backups")
	if got := len(publishedBackupFiles(t, backupDir)); got != 1 {
		t.Fatalf("retry backup count = %d, want original backup reused", got)
	}
	if got := observed.FilterMessage("pre-migration backup reused").Len(); got != 1 {
		t.Fatalf("retry reuse log count = %d, want 1", got)
	}
}

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.4 AC-PLATFORM-SQLITE-SNAPSHOT-001.6 AC-PLATFORM-STARTUP-LIFECYCLE-001.7
func TestProvideReplacesIneligibleUpgradeBackups(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*testing.T, *sqlx.DB, string, *preMigrationBackupReceipt)
	}{
		{name: "missing receipt", mutate: func(t *testing.T, writer *sqlx.DB, _ string, _ *preMigrationBackupReceipt) {
			if err := clearPreMigrationBackupReceipt(writer); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "malformed receipt", mutate: func(t *testing.T, writer *sqlx.DB, _ string, _ *preMigrationBackupReceipt) {
			if err := writeKey(writer, preMigrationBackupReceiptKey, "{"); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "path-like name", mutate: func(t *testing.T, writer *sqlx.DB, _ string, receipt *preMigrationBackupReceipt) {
			receipt.FileName = "../kandev-elsewhere.db"
			saveTestBackupReceipt(t, writer, *receipt)
		}},
		{name: "missing backup", mutate: func(t *testing.T, _ *sqlx.DB, path string, _ *preMigrationBackupReceipt) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "changed size", mutate: func(t *testing.T, _ *sqlx.DB, path string, _ *preMigrationBackupReceipt) {
			if err := os.WriteFile(path, []byte("changed size"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "unreadable backup", mutate: func(t *testing.T, _ *sqlx.DB, path string, receipt *preMigrationBackupReceipt) {
			if err := os.WriteFile(path, make([]byte, receipt.SizeBytes), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "expired receipt", mutate: func(t *testing.T, writer *sqlx.DB, _ string, receipt *preMigrationBackupReceipt) {
			receipt.CompletedAt = time.Now().UTC().Add(-24 * time.Hour)
			saveTestBackupReceipt(t, writer, *receipt)
		}},
		{name: "future receipt", mutate: func(t *testing.T, writer *sqlx.DB, _ string, receipt *preMigrationBackupReceipt) {
			receipt.CompletedAt = time.Now().UTC().Add(time.Minute)
			saveTestBackupReceipt(t, writer, *receipt)
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			dataDir := filepath.Join(dir, "data")
			if err := os.MkdirAll(dataDir, 0o755); err != nil {
				t.Fatalf("mkdir data dir: %v", err)
			}
			dbPath := filepath.Join(dataDir, "kandev.db")
			seedV0DB(t, dbPath)
			cfg := &config.Config{HomeDir: dir}
			cfg.Database.Path = dbPath
			firstLog, _ := backupReuseTestLogger(t)
			_, cleanup, err := Provide(cfg, firstLog, "v1")
			if err != nil {
				t.Fatalf("first Provide: %v", err)
			}
			if err := cleanup(); err != nil {
				t.Fatalf("first cleanup: %v", err)
			}
			backupDir := filepath.Join(dataDir, "backups")
			backupPaths := publishedBackupFiles(t, backupDir)
			if len(backupPaths) != 1 {
				t.Fatalf("initial backup count = %d, want 1", len(backupPaths))
			}
			backupPath := backupPaths[0]

			writer := fileSQLiteDB(t, dbPath)
			if err := WriteVersion(writer, "v1"); err != nil {
				t.Fatalf("record first version: %v", err)
			}
			raw, err := readKey(writer, preMigrationBackupReceiptKey)
			if err != nil {
				t.Fatalf("read receipt: %v", err)
			}
			var receipt preMigrationBackupReceipt
			if err := json.Unmarshal([]byte(raw), &receipt); err != nil {
				t.Fatalf("decode receipt: %v", err)
			}
			test.mutate(t, writer, backupPath, &receipt)
			if err := writer.Close(); err != nil {
				t.Fatalf("close source writer: %v", err)
			}

			secondLog, observed := backupReuseTestLogger(t)
			retryStarted := time.Now().UTC()
			_, cleanup, err = Provide(cfg, secondLog, "v2")
			if err != nil {
				t.Fatalf("second Provide: %v", err)
			}
			if err := cleanup(); err != nil {
				t.Fatalf("second cleanup: %v", err)
			}
			if got := len(publishedBackupFiles(t, backupDir)); got < 1 || got > 2 {
				t.Fatalf("backup count after ineligible receipt = %d, want one or two published backups", got)
			}
			taken := observed.FilterMessage("pre-migration backup taken").All()
			if len(taken) != 1 {
				t.Fatalf("new backup log count = %d, want 1", len(taken))
			}
			fields := taken[0].ContextMap()
			backupPath, ok := fields["path"].(string)
			if !ok || backupPath == "" {
				t.Fatalf("new backup path = %v, want a path", fields["path"])
			}
			if verification, ok := fields["verification"].(string); !ok || (verification != "compare" && verification != "integrity_check") {
				t.Fatalf("new backup verification = %v, want compare or integrity_check", fields["verification"])
			}
			if _, err := os.Stat(backupPath); err != nil {
				t.Fatalf("stat new verified backup: %v", err)
			}
			writer = fileSQLiteDB(t, dbPath)
			rawAfter, err := readKey(writer, preMigrationBackupReceiptKey)
			if err != nil {
				t.Fatalf("read refreshed receipt: %v", err)
			}
			var refreshed preMigrationBackupReceipt
			if err := json.Unmarshal([]byte(rawAfter), &refreshed); err != nil {
				t.Fatalf("decode refreshed receipt: %v", err)
			}
			if refreshed.FileName != filepath.Base(backupPath) || refreshed.CompletedAt.Before(retryStarted) {
				t.Fatalf("refreshed receipt = %#v, want newly published backup %q after %s", refreshed, backupPath, retryStarted)
			}
			backupInfo, err := os.Stat(backupPath)
			if err != nil {
				t.Fatalf("stat receipt backup: %v", err)
			}
			if refreshed.SizeBytes != backupInfo.Size() {
				t.Fatalf("refreshed receipt size = %d, backup size = %d", refreshed.SizeBytes, backupInfo.Size())
			}
			if err := writer.Close(); err != nil {
				t.Fatalf("close refreshed receipt reader: %v", err)
			}
			if got := observed.FilterMessage("pre-migration backup reused").Len(); got != 0 {
				t.Fatalf("reuse log count = %d, want 0", got)
			}
		})
	}
}

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.6
func TestProvideContinuesAfterReceiptWriteFailureAndBacksUpAgain(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir data dir: %v", err)
	}
	dbPath := filepath.Join(dataDir, "kandev.db")
	seedV0DB(t, dbPath)
	seed := fileSQLiteDB(t, dbPath)
	if err := ensureMetaTable(seed); err != nil {
		t.Fatalf("ensure meta table: %v", err)
	}
	seed.MustExec(`CREATE TRIGGER reject_backup_receipt BEFORE INSERT ON kandev_meta
		WHEN NEW.key = 'pre_migration_backup' BEGIN SELECT RAISE(FAIL, 'receipt disabled'); END`)
	if err := seed.Close(); err != nil {
		t.Fatalf("close seeded database: %v", err)
	}
	cfg := &config.Config{HomeDir: dir}
	cfg.Database.Path = dbPath
	firstLog, firstObserved := backupReuseTestLogger(t)
	_, cleanup, err := Provide(cfg, firstLog, "v1")
	if err != nil {
		t.Fatalf("first Provide: %v", err)
	}
	if err := cleanup(); err != nil {
		t.Fatalf("first cleanup: %v", err)
	}
	if got := firstObserved.FilterMessage("pre-migration backup receipt write failed").Len(); got != 1 {
		t.Fatalf("receipt failure warnings = %d, want 1", got)
	}

	writer := fileSQLiteDB(t, dbPath)
	value, err := readKey(writer, preMigrationBackupReceiptKey)
	if err != nil || value != "" {
		t.Fatalf("receipt after failed write = %q, err=%v; want absent", value, err)
	}
	if err := WriteVersion(writer, "v1"); err != nil {
		t.Fatalf("record first version: %v", err)
	}
	writer.MustExec(`DROP TRIGGER reject_backup_receipt`)
	if err := writer.Close(); err != nil {
		t.Fatalf("close source writer: %v", err)
	}

	secondLog, observed := backupReuseTestLogger(t)
	_, cleanup, err = Provide(cfg, secondLog, "v2")
	if err != nil {
		t.Fatalf("second Provide: %v", err)
	}
	if err := cleanup(); err != nil {
		t.Fatalf("second cleanup: %v", err)
	}
	backupDir := filepath.Join(dataDir, "backups")
	if got := len(publishedBackupFiles(t, backupDir)); got != 2 {
		t.Fatalf("backup count after receipt failure = %d, want 2", got)
	}
	if got := observed.FilterMessage("pre-migration backup taken").Len(); got != 1 {
		t.Fatalf("new backup log count = %d, want 1", got)
	}
	if got := observed.FilterMessage("pre-migration backup reused").Len(); got != 0 {
		t.Fatalf("reuse log count = %d, want 0", got)
	}
}

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.4 AC-PLATFORM-SQLITE-SNAPSHOT-001.6 AC-PLATFORM-STARTUP-LIFECYCLE-001.7
func TestReusablePreMigrationBackupEligibility(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		mutate     func(*testing.T, string, *preMigrationBackupReceipt)
		rawValue   string
		wantReason string
		wantReuse  bool
	}{
		{name: "recent", wantReuse: true},
		{name: "missing receipt", wantReason: "receipt_missing"},
		{name: "malformed receipt", rawValue: "{", wantReason: "receipt_invalid"},
		{name: "path-like name", mutate: func(_ *testing.T, _ string, receipt *preMigrationBackupReceipt) {
			receipt.FileName = "../kandev-valid.db"
		}, wantReason: "receipt_invalid"},
		{name: "another database receipt", mutate: func(_ *testing.T, _ string, receipt *preMigrationBackupReceipt) {
			receipt.DatabaseID = strings.Repeat("b", snapshotDatabaseIDHexChars)
		}, wantReason: "receipt_database_mismatch"},
		{name: "missing backup", mutate: func(t *testing.T, path string, _ *preMigrationBackupReceipt) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}, wantReason: "backup_missing"},
		{name: "changed size", mutate: func(_ *testing.T, _ string, receipt *preMigrationBackupReceipt) { receipt.SizeBytes++ }, wantReason: "backup_size_changed"},
		{name: "non-regular backup", mutate: func(t *testing.T, path string, _ *preMigrationBackupReceipt) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
		}, wantReason: "backup_not_regular"},
		{name: "unreadable backup", mutate: func(t *testing.T, path string, receipt *preMigrationBackupReceipt) {
			data := make([]byte, receipt.SizeBytes)
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
		}, wantReason: "backup_unreadable"},
		{name: "exactly 24 hours old", mutate: func(_ *testing.T, _ string, receipt *preMigrationBackupReceipt) {
			receipt.CompletedAt = now.Add(-24 * time.Hour)
		}, wantReason: "receipt_expired"},
		{name: "future dated", mutate: func(_ *testing.T, _ string, receipt *preMigrationBackupReceipt) {
			receipt.CompletedAt = now.Add(time.Second)
		}, wantReason: "receipt_from_future"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			backupDir := filepath.Join(dir, "backups")
			databasePath := filepath.Join(dir, "state.db")
			databaseID, err := sqliteDatabaseID(databasePath)
			if err != nil {
				t.Fatalf("identify test database: %v", err)
			}
			if err := os.MkdirAll(backupDir, 0o755); err != nil {
				t.Fatalf("mkdir backup dir: %v", err)
			}
			backupPath := filepath.Join(backupDir, automaticBackupPrefix(databaseID)+"valid.db")
			backup := fileSQLiteDB(t, backupPath)
			backup.MustExec(`CREATE TABLE tasks (id TEXT PRIMARY KEY)`)
			if err := backup.Close(); err != nil {
				t.Fatalf("close backup fixture: %v", err)
			}
			info, err := os.Stat(backupPath)
			if err != nil {
				t.Fatalf("stat backup fixture: %v", err)
			}
			receipt := preMigrationBackupReceipt{FileName: filepath.Base(backupPath), DatabaseID: databaseID, SizeBytes: info.Size(), CompletedAt: now.Add(-time.Hour)}
			if test.mutate != nil {
				test.mutate(t, backupPath, &receipt)
			}
			writer := fileSQLiteDB(t, databasePath)
			defer func() { _ = writer.Close() }()
			if err := ensureMetaTable(writer); err != nil {
				t.Fatalf("ensure meta table: %v", err)
			}
			value := test.rawValue
			if test.name != "missing receipt" && value == "" {
				encoded, err := json.Marshal(receipt)
				if err != nil {
					t.Fatalf("marshal receipt: %v", err)
				}
				value = string(encoded)
			}
			if value != "" {
				if err := writeKey(writer, preMigrationBackupReceiptKey, value); err != nil {
					t.Fatalf("write receipt: %v", err)
				}
			}

			path, age, reason, err := reusablePreMigrationBackup(writer, backupDir, databaseID, now)
			if test.wantReuse {
				if err != nil || path != backupPath || age != time.Hour || reason != "" {
					t.Fatalf("reuse result = (%q, %s, %q, %v), want eligible backup", path, age, reason, err)
				}
				if _, err := os.Stat(backupPath + "-wal"); !os.IsNotExist(err) {
					t.Fatalf("immutable reuse check created WAL sidecar: %v", err)
				}
				if _, err := os.Stat(backupPath + "-shm"); !os.IsNotExist(err) {
					t.Fatalf("immutable reuse check created SHM sidecar: %v", err)
				}
				return
			}
			if err == nil && (path != "" || reason != test.wantReason) {
				t.Fatalf("reuse result = (%q, %s, %q), want reason %q", path, age, reason, test.wantReason)
			}
			if err != nil && test.wantReason != "backup_unreadable" {
				t.Fatalf("reuse check error = %v, want no error and reason %q", err, test.wantReason)
			}
			if err != nil && !strings.Contains(reason, "unreadable") {
				t.Fatalf("reuse check reason = %q, want unreadable", reason)
			}
		})
	}
}

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.6
func TestWritePreMigrationBackupReceiptClearsStaleValueOnFailure(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "state.db")
	databaseID, err := sqliteDatabaseID(databasePath)
	if err != nil {
		t.Fatalf("identify test database: %v", err)
	}
	writer := fileSQLiteDB(t, databasePath)
	defer func() { _ = writer.Close() }()
	if err := ensureMetaTable(writer); err != nil {
		t.Fatalf("ensure meta table: %v", err)
	}
	if err := writeKey(writer, preMigrationBackupReceiptKey, `{"file_name":"kandev-old.db"}`); err != nil {
		t.Fatalf("write stale receipt: %v", err)
	}
	writer.MustExec(`CREATE TRIGGER reject_backup_receipt BEFORE INSERT ON kandev_meta
		WHEN NEW.key = 'pre_migration_backup' BEGIN SELECT RAISE(FAIL, 'receipt disabled'); END`)
	err = writePreMigrationBackupReceipt(writer, filepath.Join(t.TempDir(), automaticBackupPrefix(databaseID)+"new.db"), databaseID, 100, time.Now())
	if err == nil {
		t.Fatal("receipt write succeeded despite trigger")
	}
	value, err := readKey(writer, preMigrationBackupReceiptKey)
	if err != nil {
		t.Fatalf("read receipt after failed write: %v", err)
	}
	if value != "" {
		t.Fatalf("stale receipt remains after write failure: %q", value)
	}
}

func backupReuseTestLogger(t *testing.T) (*logger.Logger, *observer.ObservedLogs) {
	t.Helper()
	core, observed := observer.New(zapcore.InfoLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	return log, observed
}

func backupEntryNames(entries []os.DirEntry) []string {
	names := make([]string, len(entries))
	for index, entry := range entries {
		names[index] = entry.Name()
	}
	return names
}

func saveTestBackupReceipt(t *testing.T, writer *sqlx.DB, receipt preMigrationBackupReceipt) {
	t.Helper()
	encoded, err := json.Marshal(receipt)
	if err != nil {
		t.Fatalf("marshal receipt: %v", err)
	}
	if err := writeKey(writer, preMigrationBackupReceiptKey, string(encoded)); err != nil {
		t.Fatalf("write receipt: %v", err)
	}
}

func publishedBackupFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read backups directory: %v", err)
	}
	var paths []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), snapshotFilenamePrefix) || !strings.HasSuffix(entry.Name(), snapshotFilenameSuffix) {
			continue
		}
		paths = append(paths, filepath.Join(dir, entry.Name()))
	}
	return paths
}
