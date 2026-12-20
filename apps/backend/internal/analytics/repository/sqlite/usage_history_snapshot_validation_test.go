package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipSnapshotValidationReadsWhileWriterHeld(t *testing.T) {
	repo, writer, ctx := openSnapshotValidationFixture(t)
	page := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	require.NotEmpty(t, page.SnapshotID)

	var grantsBefore, snapshotGrantsBefore int64
	require.NoError(t, repo.ro.GetContext(ctx, &grantsBefore, repo.ro.Rebind(`SELECT COUNT(*) FROM usage_collection_grants WHERE source=?`), "plugin:"+ownershipTestCollector))
	require.NoError(t, repo.ro.GetContext(ctx, &snapshotGrantsBefore, repo.ro.Rebind(`SELECT COUNT(*) FROM usage_collection_snapshot_grants WHERE snapshot_id=?`), page.SnapshotID))
	writeTx, err := writer.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = writeTx.Rollback() }()

	readCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	validated, err := repo.ListUsageCollectionTargets(readCtx, ownershipTestCollector, pluginsdk.UsageCollectionTargetQueryV1{
		WorkspaceID: "ws-1", Limit: 1, SnapshotID: page.SnapshotID, ValidateSnapshotOnly: true,
	})
	require.NoError(t, err)
	require.Equal(t, page.SnapshotID, validated.SnapshotID)
	require.Equal(t, page.SnapshotUpperBound, validated.SnapshotUpperBound)
	require.Empty(t, validated.Targets)
	require.False(t, validated.HasMore)

	var grantsDuring, snapshotGrantsDuring int64
	require.NoError(t, repo.ro.GetContext(ctx, &grantsDuring, repo.ro.Rebind(`SELECT COUNT(*) FROM usage_collection_grants WHERE source=?`), "plugin:"+ownershipTestCollector))
	require.NoError(t, repo.ro.GetContext(ctx, &snapshotGrantsDuring, repo.ro.Rebind(`SELECT COUNT(*) FROM usage_collection_snapshot_grants WHERE snapshot_id=?`), page.SnapshotID))
	require.Equal(t, grantsBefore, grantsDuring, "snapshot-only validation must not create grants")
	require.Equal(t, snapshotGrantsBefore, snapshotGrantsDuring, "snapshot-only validation must not change snapshot grants")
}

func TestUsageOwnershipPostgresSnapshotValidationIsReadOnlyAndRechecksAuthorization(t *testing.T) {
	repo, _ := currentTargetDatabaseFixture(t, true)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	page := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	var snapshotGrantsBefore int64
	require.NoError(t, repo.db.GetContext(ctx, &snapshotGrantsBefore, repo.db.Rebind(`SELECT COUNT(*) FROM usage_collection_snapshot_grants WHERE snapshot_id=?`), page.SnapshotID))
	validated, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, snapshotValidationQuery(page.SnapshotID))
	require.NoError(t, err)
	require.Equal(t, page.SnapshotID, validated.SnapshotID)
	require.Equal(t, page.SnapshotUpperBound, validated.SnapshotUpperBound)
	require.Empty(t, validated.Targets)
	require.False(t, validated.HasMore)
	var snapshotGrantsAfter int64
	require.NoError(t, repo.db.GetContext(ctx, &snapshotGrantsAfter, repo.db.Rebind(`SELECT COUNT(*) FROM usage_collection_snapshot_grants WHERE snapshot_id=?`), page.SnapshotID))
	require.Equal(t, snapshotGrantsBefore, snapshotGrantsAfter)
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`DELETE FROM usage_collection_grants WHERE source=? AND scope_id=?`),
		"plugin:"+ownershipTestCollector, usageScopeID("ws-1", "org-a"))
	require.NoError(t, err)
	_, err = repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, snapshotValidationQuery(page.SnapshotID))
	require.ErrorIs(t, err, ErrUsageNotVisible)
}

func TestUsageOwnershipSnapshotValidationRequiresCurrentGrantAndActiveFence(t *testing.T) {
	t.Run("revoked grant", func(t *testing.T) {
		repo, writer, ctx := openSnapshotValidationFixture(t)
		page := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
		var err error
		_, err = writer.ExecContext(ctx, writer.Rebind(`DELETE FROM usage_collection_grants WHERE source=? AND scope_id=?`), "plugin:"+ownershipTestCollector, usageScopeID("ws-1", "org-a"))
		require.NoError(t, err)
		_, err = repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, snapshotValidationQuery(page.SnapshotID))
		require.ErrorIs(t, err, ErrUsageNotVisible)
	})

	t.Run("erasure fence", func(t *testing.T) {
		repo, _, ctx := openSnapshotValidationFixture(t)
		page := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
		var err error
		require.NoError(t, repo.BeginOrganizationUsageErasure(ctx, "org-a"))
		_, err = repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, snapshotValidationQuery(page.SnapshotID))
		require.ErrorIs(t, err, ErrUsageNotVisible)
	})
}

func snapshotValidationQuery(snapshotID string) pluginsdk.UsageCollectionTargetQueryV1 {
	return pluginsdk.UsageCollectionTargetQueryV1{
		WorkspaceID: "ws-1", Limit: 1, SnapshotID: snapshotID, ValidateSnapshotOnly: true,
	}
}

func openSnapshotValidationFixture(t *testing.T) (*Repository, *sqlx.DB, context.Context) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "snapshot.db")
	writerSQL, err := db.OpenSQLite(path)
	require.NoError(t, err)
	readerSQL, err := db.OpenSQLiteReader(path)
	require.NoError(t, err)
	writer := sqlx.NewDb(writerSQL, "sqlite3")
	reader := sqlx.NewDb(readerSQL, "sqlite3")
	t.Cleanup(func() { _ = writer.Close() })
	t.Cleanup(func() { _ = reader.Close() })
	tasks, err := tasksqlite.NewWithDB(writer, writer, nil)
	require.NoError(t, err)
	_, err = messagequeue.NewSQLiteRepository(writer, writer)
	require.NoError(t, err)
	repo, err := NewWithDB(writer, reader)
	require.NoError(t, err)
	tasks.SetUsageHistoryRetainer(repo)
	completeUsageSourceAdoptionForTest(t, repo)
	require.NoError(t, tasks.CreateWorkspace(t.Context(), &taskmodels.Workspace{ID: "ws-1", Name: "Snapshot", OrgID: "org-a"}))
	createCurrentTargetSession(t, tasks, "task-1", "session-1", "snapshot-transcript")
	return repo, writer, usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
}
