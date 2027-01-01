package workflowsync

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/authcircuit"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
)

func TestStoreBlockedWorkflowColumnUpgradeAndRoundTrip(t *testing.T) {
	rawDB, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	rawDB.SetMaxOpenConns(1)
	db := sqlx.NewDb(rawDB, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	store, err := NewStore(db, db)
	require.NoError(t, err)
	_, err = db.Exec(`ALTER TABLE workflow_sync_configs DROP COLUMN last_blocked_workflows`)
	require.NoError(t, err)

	upgraded, err := NewStore(db, db)
	require.NoError(t, err)
	var columnCount int
	require.NoError(t, db.Get(&columnCount,
		`SELECT COUNT(*) FROM pragma_table_info('workflow_sync_configs') WHERE name = 'last_blocked_workflows'`))
	assert.Equal(t, 1, columnCount)

	ctx := context.Background()
	_, err = upgraded.UpsertConfigForWorkspace(ctx, "ws-1", testRequest())
	require.NoError(t, err)
	at := time.Now().UTC().Truncate(time.Second)
	group := workflowmodels.SyncBlockerGroup{
		SyncBlockerRef: workflowmodels.SyncBlockerRef{
			WorkflowID: "wf-old", SourcePath: "old/build.yml", Name: "Build", WarningIndex: 1,
		},
		Tasks: []workflowmodels.SyncBlockerTask{{ID: "task-1", Title: "Review logs"}},
	}
	require.NoError(t, upgraded.RecordSyncStatus(
		ctx, "ws-1", true, "", []string{"parse warning", "retained workflow"}, []workflowmodels.SyncBlockerGroup{group},
		"hash-1", at, authcircuit.State{},
	))
	cfg, err := upgraded.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	require.Len(t, cfg.LastBlockedWorkflows, 1)
	assert.Equal(t, group.SyncBlockerRef, cfg.LastBlockedWorkflows[0].SyncBlockerRef)
	assert.Empty(t, cfg.LastBlockedWorkflows[0].Tasks, "task titles are never persisted")

	cfg, err = upgraded.UpsertConfigForWorkspace(ctx, "ws-1", testRequest())
	require.NoError(t, err)
	assert.Empty(t, cfg.LastBlockedWorkflows, "saving the source resets blockers with the other status")

	require.NoError(t, upgraded.RecordSyncStatus(
		ctx, "ws-1", true, "", []string{"retained workflow"}, []workflowmodels.SyncBlockerGroup{group},
		"hash-2", at, authcircuit.State{},
	))
	require.NoError(t, upgraded.RecordSyncFailure(ctx, "ws-1", "boom", failureDirective{}, at))
	cfg, err = upgraded.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	assert.Empty(t, cfg.LastBlockedWorkflows, "a failure clears references with its warnings")

	require.NoError(t, store.addBlockedWorkflowColumn())
}

func TestStoreBlockedWorkflowRefsClearWhenAbsentFromStatus(t *testing.T) {
	store := setupTestStore(t)
	ctx := context.Background()
	_, err := store.UpsertConfigForWorkspace(ctx, "ws-1", testRequest())
	require.NoError(t, err)
	at := time.Now().UTC()
	require.NoError(t, store.RecordSyncStatus(
		ctx, "ws-1", true, "", []string{"retained workflow"},
		[]workflowmodels.SyncBlockerGroup{{SyncBlockerRef: workflowmodels.SyncBlockerRef{
			WorkflowID: "wf-old", SourcePath: "old/build.yml", Name: "Build",
		}}},
		"hash", at, authcircuit.State{},
	))
	require.NoError(t, store.RecordSyncStatus(ctx, "ws-1", true, "", nil, nil, "hash", at, authcircuit.State{}))
	cfg, err := store.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	assert.Empty(t, cfg.LastBlockedWorkflows)
}
