package backendapp

import (
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/testutil"
)

func openSSOTestDatabase(t *testing.T) *sqlx.DB {
	t.Helper()
	engine := os.Getenv("KANDEV_SSO_TEST_ENGINE")
	if engine == "" {
		engine = "sqlite"
	}
	switch engine {
	case "sqlite":
		database, err := sqlx.Open("sqlite3", ":memory:")
		if err != nil {
			t.Fatalf("open SQLite SSO test database: %v", err)
		}
		database.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = database.Close() })
		return database
	case "postgres":
		return testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	default:
		t.Fatalf("unsupported SSO test engine %q", engine)
		return nil
	}
}
