package database

import (
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
)

func fileSpaceExec(t *testing.T, conn *sqlx.DB, query string, args ...any) {
	t.Helper()
	if _, err := conn.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func fileSpacePageFacts(t *testing.T, conn *sqlx.DB) (pageSize, freelist int64) {
	t.Helper()
	if err := conn.QueryRowx("PRAGMA page_size").Scan(&pageSize); err != nil {
		t.Fatalf("pragma page_size: %v", err)
	}
	if err := conn.QueryRowx("PRAGMA freelist_count").Scan(&freelist); err != nil {
		t.Fatalf("pragma freelist_count: %v", err)
	}
	return pageSize, freelist
}

// @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1
func TestSQLiteFileSpaceReportsUnusedPagesUntilVacuum(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "kandev.db")
	writerRaw, err := db.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	readerRaw, err := db.OpenSQLiteReader(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLiteReader: %v", err)
	}
	writer := sqlx.NewDb(writerRaw, "sqlite3")
	reader := sqlx.NewDb(readerRaw, "sqlite3")
	t.Cleanup(func() {
		_ = writer.Close()
		_ = reader.Close()
	})
	svc := NewService(db.NewPool(writer, reader), dbPath, ResetDirs{}, nil, nil)
	t.Cleanup(svc.StopBackground)
	ctx := t.Context()

	fileSpaceExec(t, writer, `CREATE TABLE churn (id INTEGER PRIMARY KEY, payload BLOB)`)
	payload := make([]byte, 1024)
	for range 500 {
		fileSpaceExec(t, writer, `INSERT INTO churn (payload) VALUES (?)`, payload)
	}
	fileSpaceExec(t, writer, `DELETE FROM churn`)

	databaseBytes, reusable, err := svc.SQLiteFileSpace(ctx)
	if err != nil {
		t.Fatalf("SQLiteFileSpace after delete: %v", err)
	}
	pageSize, freelist := fileSpacePageFacts(t, reader)
	if freelist == 0 || reusable <= 0 {
		t.Fatalf("reusable = %d with freelist %d, want unused pages after delete", reusable, freelist)
	}
	if reusable != pageSize*freelist {
		t.Fatalf("reusable = %d, want page_size*freelist = %d", reusable, pageSize*freelist)
	}
	if databaseBytes <= 0 || reusable > databaseBytes {
		t.Fatalf("database bytes = %d, reusable = %d, want 0 < reusable <= database", databaseBytes, reusable)
	}

	fileSpaceExec(t, writer, `VACUUM`)
	_, afterVacuum, err := svc.SQLiteFileSpace(ctx)
	if err != nil {
		t.Fatalf("SQLiteFileSpace after vacuum: %v", err)
	}
	if afterVacuum >= reusable {
		t.Fatalf("reusable after vacuum = %d, want below %d", afterVacuum, reusable)
	}
}
