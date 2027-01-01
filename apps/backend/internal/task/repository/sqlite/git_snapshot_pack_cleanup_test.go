package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDuplicateSnapshotEstimateCountsPackedBytes(t *testing.T) {
	d := payloadScanFixture(t)
	_, err := d.Exec(`ALTER TABLE tasks ADD COLUMN archived_at TIMESTAMP`)
	require.NoError(t, err)
	_, err = d.Exec(`CREATE TABLE task_session_git_snapshots(
		id TEXT PRIMARY KEY, session_id TEXT, task_environment_id TEXT, metadata TEXT,
		content_digest TEXT, head_commit TEXT, files TEXT, files_packed BLOB, branch TEXT, remote_branch TEXT,
		base_commit TEXT, triggered_by TEXT, snapshot_type TEXT, created_at TIMESTAMP)`)
	require.NoError(t, err)
	insert := `INSERT INTO task_session_git_snapshots
		(id, session_id, task_environment_id, metadata, content_digest, head_commit, files, files_packed,
		 branch, remote_branch, base_commit, triggered_by, snapshot_type, created_at)
		VALUES (?, 'session', '', '{}', 'digest', 'head', ?, ?, '', '', '', '', 'status_update', ?)`
	filesText := `{"a":{"additions":1}}`
	_, err = d.Exec(insert, "old", filesText, []byte{1, 2, 3, 4}, "2020-01-01")
	require.NoError(t, err)
	_, err = d.Exec(insert, "new", "{}", nil, "2020-01-02")
	require.NoError(t, err)

	repo := &Repository{ro: d}
	state := &cleanupPageState{
		skipped: map[string]int64{}, limit: 10, byteLimit: 1 << 20,
		deadline: time.Now().Add(time.Minute),
	}
	cursor := &CleanupPreviewCursor{Category: cleanupCategoryDuplicateSnapshots}
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	done, err := repo.scanCleanupDuplicateSnapshots(context.Background(), CleanupPreviewRequest{
		Scope:   "finished_or_archived",
		Now:     now,
		Cutoffs: map[string]time.Time{cleanupCategoryDuplicateSnapshots: now.AddDate(0, 0, -30)},
	}, CleanupUpper{UpperSnapshotID: "zzz"}, cursor, state)
	require.NoError(t, err)
	require.True(t, done)
	require.Len(t, state.items, 1)
	expected := int64(len(filesText) + 4 + len("{}") + len("head") + 96)
	require.Equal(t, expected, state.items[0].Bytes)
}
