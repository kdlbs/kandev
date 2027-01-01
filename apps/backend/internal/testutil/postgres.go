package testutil

import (
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	internaldb "github.com/kandev/kandev/internal/db"
)

// OpenIsolatedPostgres opens dsn with a unique schema on every pooled connection.
// It lets package tests share one Postgres database without racing on
// DROP SCHEMA public when Go runs packages in parallel.
func OpenIsolatedPostgres(t testing.TB, dsn string) *sqlx.DB {
	t.Helper()

	schema := "kandev_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	scopedDSN, err := isolatedPostgresDSN(dsn, schema)
	if err != nil {
		t.Fatalf("scope postgres connection: %v", err)
	}
	raw, err := internaldb.OpenPostgres(scopedDSN, 1, 1)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	db := sqlx.NewDb(raw, "pgx")
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		_ = db.Close()
		t.Fatalf("create postgres schema %s: %v", schema, err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE")
		_ = db.Close()
	})

	return db
}

func PostgresDSNFromEnv(t testing.TB) string {
	t.Helper()
	dsn := os.Getenv("KANDEV_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set KANDEV_TEST_POSTGRES_DSN to run Postgres tests")
	}
	return dsn
}

// PostgresDSNWithSearchPath retains schema scope on every replacement connection.
func PostgresDSNWithSearchPath(t testing.TB, dsn, schema string) string {
	t.Helper()
	scopedDSN, err := isolatedPostgresDSN(dsn, schema)
	if err != nil {
		t.Fatal("scope PostgreSQL test connection")
	}
	return scopedDSN
}

// OpenRepeatableReadPostgres uses a strict session default on every connection
// so tests can verify that reads after an advisory lock see committed writes.
func OpenRepeatableReadPostgres(t testing.TB) *sqlx.DB {
	t.Helper()
	dsn := PostgresDSNFromEnv(t)
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		parsed, err := url.Parse(dsn)
		if err != nil {
			t.Fatal("invalid PostgreSQL connection URL")
		}
		query := parsed.Query()
		query.Set("default_transaction_isolation", "repeatable read")
		parsed.RawQuery = query.Encode()
		dsn = parsed.String()
	} else {
		dsn += " default_transaction_isolation='repeatable read'"
	}
	db := OpenIsolatedPostgres(t, dsn)
	var isolation string
	if err := db.QueryRow("SHOW default_transaction_isolation").Scan(&isolation); err != nil {
		t.Fatalf("read default transaction isolation: %v", err)
	}
	if isolation != "repeatable read" {
		t.Fatalf("default transaction isolation = %q, want repeatable read", isolation)
	}
	return db
}
