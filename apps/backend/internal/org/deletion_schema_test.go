package org

import (
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/db"
)

func TestOrgDeletionsSchemaRequiresNonNullTenantKey(t *testing.T) {
	raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "org-deletions.db"))
	require.NoError(t, err)
	database := sqlx.NewDb(raw, "sqlite3")
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	_, err = NewStore(db.NewPool(database, database))
	require.NoError(t, err)
	columns, err := db.TableSchemaContext(t.Context(), database, "org_deletions")
	require.NoError(t, err)
	require.Len(t, columns, 3)
	byName := map[string]db.ColumnSchema{}
	for _, column := range columns {
		byName[column.Name] = column
	}
	require.Equal(t, db.ColumnSchema{
		Name: "org_id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1,
	}, byName["org_id"])
	for _, name := range []string{"started_at", "updated_at"} {
		require.False(t, byName[name].Nullable, name)
	}
}
