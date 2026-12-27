package org

import (
	"context"
	"path/filepath"
	"testing"
	"time"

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

func TestHasDeletionIntentUsesAuthorityReader(t *testing.T) {
	raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "org-deletions-reader.db"))
	require.NoError(t, err)
	database := sqlx.NewDb(raw, "sqlite3")
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	store, err := NewStore(db.NewPool(database, database))
	require.NoError(t, err)
	org, err := store.Create(t.Context(), "Doomed", "doomed", false)
	require.NoError(t, err)
	tx, err := database.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	now := time.Now().UTC()
	_, err = tx.ExecContext(t.Context(), tx.Rebind(`INSERT INTO org_deletions (org_id, started_at, updated_at)
		VALUES (?, ?, ?)`), org.ID, now, now)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	marked, err := store.HasDeletionIntent(db.WithAuthorityReader(ctx, database, tx), org.ID)
	require.NoError(t, err)
	require.True(t, marked, "guarded transaction must observe its own delete intent without a pool wait")
}
