package org

import (
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestDeleteLogsCompletedOrganizationDeletion(t *testing.T) {
	raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "delete-log.db"))
	require.NoError(t, err)
	database := sqlx.NewDb(raw, "sqlite3")
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	store, err := NewStore(db.NewPool(database, database))
	require.NoError(t, err)
	accounts, closeAccounts, err := userstore.Provide(database, database)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeAccounts()) })
	core, observed := observer.New(zap.InfoLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	service := NewService(store, accounts, provisioningData{}, true, log)
	_, err = service.Create(t.Context(), "Kept", "kept")
	require.NoError(t, err)
	doomed, err := service.Create(t.Context(), "Doomed", "doomed")
	require.NoError(t, err)

	require.NoError(t, service.Delete(t.Context(), doomed.ID, doomed.Slug))

	entries := observed.FilterMessage("organization deleted").All()
	require.Len(t, entries, 1)
	fields := entries[0].ContextMap()
	require.Equal(t, doomed.ID, fields["org_id"])
	require.Equal(t, doomed.Slug, fields["slug"])
	_, err = store.Get(t.Context(), doomed.ID)
	require.ErrorIs(t, err, ErrOrgNotFound)
}
