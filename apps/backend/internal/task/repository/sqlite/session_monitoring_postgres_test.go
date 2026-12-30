//go:build postgres_integration

package sqlite

import (
	"os"
	"testing"
)

func TestPostgresMonitoringProjectionWorktrees(t *testing.T) {
	dsn := os.Getenv("KANDEV_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Fatal("KANDEV_TEST_POSTGRES_DSN is required for explicit PostgreSQL verification")
	}
	db := openIsolatedPostgresMultiConn(t, dsn, 2)
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	exerciseSessionWatchProjection(t, repo)
}
