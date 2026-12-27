package storeconformance

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/persistence/requiredstores"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
	testconformance "github.com/kandev/kandev/internal/testutil/storeconformance"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.9

// A table without a rule would be found only by the first task that cannot move.
func TestTransferClassifiesEveryRepositoryTable(t *testing.T) {
	connection, err := db.OpenSQLite(t.TempDir() + "/transfer-catalog.db")
	if err != nil {
		t.Fatal(err)
	}
	database := sqlx.NewDb(connection, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	assertTransferTablesClassified(t, testconformance.EngineSQLite, database)
}

func TestPostgresTransferClassifiesEveryRepositoryTable(t *testing.T) {
	assertTransferTablesClassified(t, testconformance.EnginePostgres,
		testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t)))
}

func assertTransferTablesClassified(t *testing.T, engine testconformance.EngineName, database *sqlx.DB) {
	t.Helper()
	ctx := context.Background()
	for _, descriptor := range requiredstores.Catalog() {
		if err := schemaInitializerFor(descriptor)(testconformance.ScenarioContext{
			Context: ctx, Engine: engine, StoreID: descriptor.ID, DB: database}); err != nil {
			t.Fatalf("initialize %s: %v", descriptor.ID, err)
		}
	}
	repository, err := tasksqlite.NewWithDB(database, database, logger.Default())
	if err != nil {
		t.Fatal(err)
	}
	tables, err := repository.UnclassifiedTransferTables(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 0 {
		t.Fatalf("classify these tables for workspace transfers in task_transfer_repositories.go: %v", tables)
	}
}
