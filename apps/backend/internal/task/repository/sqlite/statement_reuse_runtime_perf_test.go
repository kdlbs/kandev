//go:build runtimeperf

package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
)

// BenchmarkStatementReuseReaderBaseline compares one real session SELECT with
// an explicit prepared handle. It does not measure a driver statement cache.
func BenchmarkStatementReuseReaderBaseline(b *testing.B) {
	path := filepath.Join(b.TempDir(), "sessions.db")
	writerDB, err := db.OpenSQLite(path)
	if err != nil {
		b.Fatal(err)
	}
	writer := sqlx.NewDb(writerDB, "sqlite3")
	defer func() { _ = writer.Close() }()
	repo, err := NewWithDB(writer, writer, nil)
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{ID: "task", Title: "task"}); err != nil {
		b.Fatal(err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session", TaskID: "task", State: models.TaskSessionStateRunning}); err != nil {
		b.Fatal(err)
	}
	reader, err := db.OpenSQLiteReaderWithConns(path, 1)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	var foreignKeys int
	if err := reader.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil || foreignKeys != 1 {
		b.Fatalf("reader foreign keys are not enabled: %d, %v", foreignKeys, err)
	}
	query := `SELECT ` + taskSessionSelectCols + ` ` + taskSessionFromClause + ` WHERE ts.id = ?`
	prepared, err := reader.PrepareContext(ctx, query)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = prepared.Close() }()
	for _, usePrepared := range []bool{false, true} {
		name := "query"
		if usePrepared {
			name = "prepared-handle"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				var rows *sql.Rows
				var err error
				if usePrepared {
					rows, err = prepared.QueryContext(ctx, "session")
				} else {
					rows, err = reader.QueryContext(ctx, query, "session")
				}
				if err != nil {
					b.Fatal(err)
				}
				if !rows.Next() {
					_ = rows.Close()
					b.Fatal("session row missing")
				}
				if _, err := scanTaskSessionRow(rows); err != nil {
					_ = rows.Close()
					b.Fatal(err)
				}
				if err := rows.Close(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
